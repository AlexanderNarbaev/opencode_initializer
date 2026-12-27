package types

import (
	"io"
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
		if entry.Name() != "registry.jsonl" {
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

// The record that cannot be read is said.
//
// The line that was half-written when the machine was stopped is not
// the end of the world, and the line that is not JSON is skipped — but
// the person of the machine must be able to know that the memory of the
// machine is not whole.
func TestTheRecordThatCannotBeReadIsSaid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := os.WriteFile(path,
		[]byte("{\"id\":\"T-001\"}\n{not json at all}\n{\"id\":\"T-003\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The damage is said, and not skipped in silence.
	//
	// A registry with a hole in it is a registry that lies about what
	// it knows: the machine reads it, and it is short one record, and
	// nobody knows. The name of the file and the number of the line are
	// said, so that a person can look.
	stderr := captureStderr(t, func() {
		loaded, err := LoadJSONL(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(loaded) != 2 {
			t.Fatalf("the two whole records must be read, got %d", len(loaded))
		}
	})

	if !strings.Contains(stderr, "damaged") {
		t.Fatalf("the damage must be said, got %q", stderr)
	}
	if !strings.Contains(stderr, "2") {
		t.Fatalf("the number of the line must be said, got %q", stderr)
	}
}

// captureStderr says what the work wrote into the error stream.
func captureStderr(t *testing.T, work func()) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = writer

	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		_, _ = io.Copy(&b, reader)
		done <- b.String()
	}()

	work()

	os.Stderr = previous
	_ = writer.Close()
	out := <-done
	_ = reader.Close()
	return out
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
