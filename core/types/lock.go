package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// UpdateJSONL runs the callback on the latest state while holding the same
// exclusive sidecar lock as scripts/aipdlc.py. An error aborts the update.
func UpdateJSONL(path string, update func(rows []map[string]any) ([]map[string]any, error)) error {
	return UpdateFile(path, func(raw []byte) ([]byte, error) {
		rows, err := parseJSONL(path, raw)
		if err != nil {
			return nil, err
		}
		rows, err = update(rows)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		encoder := json.NewEncoder(&buf)
		seen := make(map[string]bool)
		for i, row := range rows {
			if row == nil {
				return nil, fmt.Errorf("%s:%d: expected a JSON object", path, i+1)
			}
			if err := checkIdentity(path, row, seen); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
			}
			if err := encoder.Encode(withVersion(row)); err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, i+1, err)
			}
		}
		return buf.Bytes(), nil
	})
}

// UpdateFile publishes a complete file, including checklists, with an
// atomic rename. Keep the lock file across writes so waiters always lock
// the same inode. Sync the file and its directory before returning.
func UpdateFile(path string, change func([]byte) ([]byte, error)) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := recoverGroup(dir); err != nil {
		return err
	}
	unlock, err := lockOf(path)
	if err != nil {
		return err
	}
	defer unlock()

	if _, err := os.Lstat(filepath.Join(dir, journal)); !os.IsNotExist(err) {
		return fmt.Errorf("pending grouped transaction, retry")
	}
	return writeLocked(path, change)
}

func writeLocked(path string, change func([]byte) ([]byte, error)) error {
	dir := filepath.Dir(path)
	mode := os.FileMode(0o600)
	var raw []byte
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s: expected a regular registry file", path)
		}
		mode = info.Mode().Perm()
		raw, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := change(raw)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Chmod(mode)
	}
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}

// lockOf takes the lock of the registry and says how to release it.
//
// The lock is an exclusive lock on the file beside the registry: the
// lock of the file itself would be lost when the file is replaced, and
// the file is replaced in one step.
func lockOf(path string) (func(), error) {
	lockPath := path + ".lock"

	handle, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("the lock of the registry cannot be opened: %w", err)
	}

	// The wait is bounded: a writer that waits forever is a machine
	// that hangs, and a machine that hangs is worse than a machine that
	// says it could not take the lock.
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := syscall.Flock(int(handle.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() {
				_ = syscall.Flock(int(handle.Fd()), syscall.LOCK_UN)
				_ = handle.Close()
			}, nil
		}
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR {
			_ = handle.Close()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if time.Now().After(deadline) {
			_ = handle.Close()
			return nil, fmt.Errorf("the lock of the registry is taken by another writer: %s", path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Merge keeps the records that the writer did not touch.
//
// The merge is by the identity of the record: the record that the writer
// brought replaces the record of the same identity, and the records that
// the writer did not bring stay where they were.
//
// This is what "two writers of the same registry do not lose an update"
// means: the second writer brings one task, and the task that the first
// writer changed in the meantime is still there.
func Merge(current, incoming []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(current)+len(incoming))

	// The records of the writer are placed by their identity.
	incomingByID := map[string]map[string]any{}
	var order []string
	for _, row := range incoming {
		id, _ := row["id"].(string)
		if id == "" {
			// The record without an identity has no place in the
			// merge: it goes at the end, and it is kept.
			out = append(out, row)
			continue
		}
		if _, seen := incomingByID[id]; !seen {
			order = append(order, id)
		}
		incomingByID[id] = row
	}

	// The records that are there now are kept, and the ones that the
	// writer brought replace them.
	for _, row := range current {
		id, _ := row["id"].(string)
		if id == "" {
			out = append(out, row)
			continue
		}
		if replacement, taken := incomingByID[id]; taken {
			out = append(out, replacement)
			delete(incomingByID, id)
			continue
		}
		out = append(out, row)
	}

	// The records that are new go at the end.
	for _, id := range order {
		if row, still := incomingByID[id]; still {
			out = append(out, row)
			delete(incomingByID, id)
		}
	}

	return out
}
