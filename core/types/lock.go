package types

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// UpdateJSONL changes the records of a file of the registry without
// losing the update of another writer.
//
// The registry of the machine has several writers: the local process,
// the agents, the operator of the cluster and the synchronisation. They
// write into the same files, and a writer that read the file and then
// wrote it back would lose whatever was written in between.
//
// The change is therefore made **under a lock**: the file is locked, the
// records are read, the change is applied to what is there now, and the
// file is written in one step. The lock is the file beside the registry
// — the name is of the registry itself, so that two writers of the same
// registry do not lock two different files.
func UpdateJSONL(path string, update func(rows []map[string]any) ([]map[string]any, error)) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	unlock, err := lockOf(path)
	if err != nil {
		return err
	}
	defer unlock()

	rows, err := LoadJSONL(path)
	if err != nil {
		return err
	}

	rows, err = update(rows)
	if err != nil {
		return err
	}

	return SaveJSONL(path, rows)
}

// lockOf takes the lock of the registry and says how to release it.
//
// The lock is an exclusive lock on the file beside the registry: the
// lock of the file itself would be lost when the file is replaced, and
// the file is replaced in one step.
func lockOf(path string) (func(), error) {
	lockPath := path + ".lock"

	handle, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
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
