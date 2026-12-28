package types

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// A prepared record is the commit point. Replay is idempotent, including
// after a crash between the last rename and the directory sync.
const journal = ".aipdlc-transaction"

var tableName = regexp.MustCompile(`^[a-z][a-z0-9-]*\.jsonl$`)
var afterPublish = func() {}

type transaction struct {
	Files  map[string][]byte
	Digest [32]byte
}

func recoverGroup(dir string) error {
	if _, err := os.Lstat(filepath.Join(dir, journal)); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return Group(dir, nil, nil)
}

// Group locks the requested tables in lexical order. The callback only
// operates on the supplied copies. It must not call registry functions.
func Group(dir string, names []string, change func(map[string][]byte) error) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, journal)
	release, err := lockOf(path)
	if err != nil {
		return err
	}
	defer release()
	var tx transaction
	if st, e := os.Lstat(path); e == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("invalid transaction file")
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if json.Unmarshal(raw, &tx) != nil || len(tx.Files) == 0 {
			return fmt.Errorf("damaged transaction")
		}
		data, _ := json.Marshal(tx.Files)
		if sha256.Sum256(data) != tx.Digest {
			return fmt.Errorf("transaction mismatch")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	keys := slices.Clone(names)
	for k := range tx.Files {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if !tableName.MatchString(k) {
			return fmt.Errorf("invalid table %q", k)
		}
		unlock, e := lockOf(filepath.Join(dir, k))
		if e != nil {
			return e
		}
		defer unlock()
	}
	apply := func(files map[string][]byte) error {
		order := make([]string, 0, len(files))
		for k, raw := range files {
			if _, err := parseJSONL(k, raw); err != nil {
				return err
			}
			order = append(order, k)
		}
		slices.Sort(order)
		for _, k := range order {
			if err := writeLocked(filepath.Join(dir, k), func([]byte) ([]byte, error) { return files[k], nil }); err != nil {
				return err
			}
			afterPublish()
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		d, e := os.Open(dir)
		if e != nil {
			return e
		}
		defer d.Close()
		return d.Sync()
	}
	if tx.Files != nil {
		if e := apply(tx.Files); e != nil {
			return e
		}
	}
	if change == nil {
		return nil
	}
	files := map[string][]byte{}
	before := map[string][]byte{}
	for _, k := range names {
		p := filepath.Join(dir, k)
		if st, e := os.Lstat(p); e == nil && !st.Mode().IsRegular() {
			return fmt.Errorf("unsafe table %s", k)
		}
		raw, e := os.ReadFile(p)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if _, e = parseJSONL(k, raw); e != nil {
			return e
		}
		before[k] = bytes.Clone(raw)
		files[k] = raw
	}
	if err := change(files); err != nil {
		return err
	}
	for k, raw := range files {
		old, ok := before[k]
		if !ok {
			return fmt.Errorf("unlocked table %s", k)
		}
		if bytes.Equal(raw, old) {
			delete(files, k)
			continue
		}
		if _, e := parseJSONL(k, raw); e != nil {
			return e
		}
	}
	if len(files) == 0 {
		return nil
	}
	data, e := json.Marshal(files)
	if e != nil {
		return e
	}
	record, e := json.Marshal(transaction{files, sha256.Sum256(data)})
	if e != nil {
		return e
	}
	if err := writeLocked(path, func([]byte) ([]byte, error) { return record, nil }); err != nil {
		return err
	}
	return apply(files)
}

// UpdateTables validates identities both before and after the update.
func UpdateTables(root string, names []string, change func(map[string][]map[string]any) error) error {
	return Group(filepath.Join(root, "knowledge"), names, func(files map[string][]byte) error {
		tables := map[string][]map[string]any{}
		for k, raw := range files {
			rows, e := parseJSONL(k, raw)
			if e != nil {
				return e
			}
			tables[k] = rows
		}
		if err := change(tables); err != nil {
			return err
		}
		for k, rows := range tables {
			var b bytes.Buffer
			for _, row := range rows {
				if err := json.NewEncoder(&b).Encode(withVersion(row)); err != nil {
					return err
				}
			}
			files[k] = b.Bytes()
		}
		return nil
	})
}
