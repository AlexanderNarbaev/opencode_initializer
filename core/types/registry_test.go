package types

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The registry is written in one step.
//
// The write of the registry used to be a write into the file where the
// registry lies, and a machine that was stopped in the middle of the
// write left a registry that was half of the old one and half of the new
// one. The registry of the machine is the memory of the machine, and a
// memory that is torn in half is not a memory.
func TestTheRegistryIsWrittenInOneStep(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	rows := []map[string]any{{"id": "T-001"}, {"id": "T-002"}}
	if err := SaveJSONL(path, rows); err != nil {
		t.Fatalf("the registry cannot be written: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("the registry must hold two records, got %d", len(lines))
	}

	// The file of the write does not stay beside the registry.
	//
	// The temporary file is the thing that is being written, and it is
	// moved into the place of the registry: a file that lies beside the
	// registry is a file that nobody looks at and nobody cleans.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "registry.jsonl" && entry.Name() != "registry.jsonl.lock" {
			t.Fatalf("the file %s must not stay beside the registry", entry.Name())
		}
	}
}

// The registry that is written again is whole.
//
// The old registry is there until the new one is in its place: a machine
// that was stopped between the two keeps the memory it had.
func TestTheRegistryThatIsWrittenAgainIsWhole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := SaveJSONL(path, []map[string]any{{"id": "T-001"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveJSONL(path, []map[string]any{{"id": "T-002"}, {"id": "T-003"}}); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadJSONL(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 {
		t.Fatalf("the registry must hold two records, got %d", len(loaded))
	}
	if loaded[0]["id"] != "T-002" {
		t.Fatalf("the registry must hold the new records, got %v", loaded[0])
	}
}

func TestDamagedRegistryRejectsAllWrites(t *testing.T) {
	for _, bad := range []string{"{invalid}", "null", "[]", "{}", "{\"id\":4}", "{\"id\":\"T-001\"}", "{\"id\":\"a\"} {}"} {
		t.Run(bad, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.jsonl")
			raw := "{\"id\":\"T-001\"}\n" + bad + "\n"
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			if rows, err := LoadJSONL(path); err == nil || !strings.Contains(err.Error(), path+":2") || rows != nil {
				t.Fatalf("expected a line-specific error without partial state, got %v, %v", rows, err)
			}
			if err := AppendJSONL(path, map[string]any{"id": "T-002"}); err == nil {
				t.Fatal("appending to a damaged file succeeded")
			}
			if err := SaveJSONL(path, nil); err == nil {
				t.Fatal("replacing a damaged file succeeded")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != raw {
				t.Fatalf("damaged file changed: %q, %v", data, err)
			}
		})
	}
}

// The record that is added is added whole.
//
// The record is written in one step, and a line that was half-written
// would be a record that nobody can read.
func TestTheRecordThatIsAddedIsAddedWhole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := AppendJSONL(path, map[string]any{"id": "T-001"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendJSONL(path, map[string]any{"id": "T-002"}); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadJSONL(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 {
		t.Fatalf("the registry must hold two records, got %d", len(loaded))
	}
}
