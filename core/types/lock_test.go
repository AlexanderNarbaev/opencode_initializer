package types

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The update of one writer does not lose the update of another.
//
// The registry of the machine has several writers, and a writer that
// read the file and wrote it back would lose whatever was written in
// between.
func TestTheUpdateOfOneWriterDoesNotLoseTheUpdateOfAnother(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := SaveJSONL(path, []map[string]any{
		{"id": "T-001", "title": "the first"},
	}); err != nil {
		t.Fatal(err)
	}

	// The first writer changes the task it knows.
	err := UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		for _, row := range rows {
			if row["id"] == "T-001" {
				row["title"] = "the first, changed"
			}
		}
		return rows, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The second writer brings a task of its own.
	err = UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		return append(rows, map[string]any{"id": "T-002", "title": "the second"}), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadJSONL(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 {
		t.Fatalf("both tasks must be there, got %d", len(loaded))
	}

	titles := map[string]string{}
	for _, row := range loaded {
		titles[row["id"].(string)] = row["title"].(string)
	}
	if titles["T-001"] != "the first, changed" {
		t.Fatalf("the change of the first writer must survive, got %q", titles["T-001"])
	}
	if titles["T-002"] != "the second" {
		t.Fatalf("the task of the second writer must be there, got %q", titles["T-002"])
	}
}

// The merge keeps the record that the writer did not touch.
//
// The record that the writer brought replaces the record of the same
// identity, and the records that the writer did not bring stay.
func TestTheMergeKeepsTheRecordThatTheWriterDidNotTouch(t *testing.T) {
	current := []map[string]any{
		{"id": "T-001", "status": "done"},
		{"id": "T-002", "status": "proposed"},
	}
	incoming := []map[string]any{
		{"id": "T-002", "status": "awaiting_approval"},
	}

	merged := Merge(current, incoming)
	if len(merged) != 2 {
		t.Fatalf("the merge must keep both records, got %d", len(merged))
	}

	statuses := map[string]string{}
	for _, row := range merged {
		statuses[row["id"].(string)] = row["status"].(string)
	}
	if statuses["T-001"] != "done" {
		t.Fatalf("the record that the writer did not touch must stay, got %q", statuses["T-001"])
	}
	if statuses["T-002"] != "awaiting_approval" {
		t.Fatalf("the record that the writer brought must replace, got %q", statuses["T-002"])
	}
}

// The record that is new goes at the end.
//
// The order of the registry is the order of the work, and a record that
// was just written down is the last of the work.
func TestTheRecordThatIsNewGoesAtTheEnd(t *testing.T) {
	current := []map[string]any{{"id": "T-001"}}
	incoming := []map[string]any{{"id": "T-002"}}

	merged := Merge(current, incoming)
	if merged[len(merged)-1]["id"] != "T-002" {
		t.Fatalf("the new record must be the last, got %v", merged[len(merged)-1]["id"])
	}
}

// Two writers at the same time do not lose the update of one another.
//
// The lock of the registry is the file beside the registry, and the
// change is made under it.
func TestTwoWritersAtTheSameTimeDoNotLoseTheUpdateOfOneAnother(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := SaveJSONL(path, []map[string]any{}); err != nil {
		t.Fatal(err)
	}

	var group sync.WaitGroup
	var lock sync.Mutex
	written := map[string]bool{}

	for i := 0; i < 8; i++ {
		group.Add(1)
		go func(number int) {
			defer group.Done()
			id := string(rune('A' + number))

			err := UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
				return append(rows, map[string]any{"id": id}), nil
			})
			if err != nil {
				t.Errorf("the writer %s failed: %v", id, err)
				return
			}
			lock.Lock()
			written[id] = true
			lock.Unlock()
		}(i)
	}
	group.Wait()

	loaded, err := LoadJSONL(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 8 {
		t.Fatalf("all eight records must be there, got %d", len(loaded))
	}
}

// The lock of the registry is released.
//
// A lock that is not released is a machine that waits forever, and a
// machine that waits forever is worse than a machine that says it could
// not take the lock.
func TestTheLockOfTheRegistryIsReleased(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	for i := 0; i < 3; i++ {
		err := UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
			return rows, nil
		})
		if err != nil {
			t.Fatalf("the lock must be released after the change, got %v", err)
		}
	}
}

// The lock of the registry is not the registry itself.
//
// The lock of the file would be lost when the file is replaced, and the
// file is replaced in one step.
func TestTheLockOfTheRegistryIsNotTheRegistryItself(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "registry.jsonl")

	if err := UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		return rows, nil
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Fatalf("the lock must be a file beside the registry, got %v", err)
	}
}

func TestReplacementPreservesModeAndRejectsDuplicateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks.jsonl")
	if err := os.WriteFile(path, []byte("{\"id\":\"T-A\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AppendJSONL(path, map[string]any{"id": "T-B"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendJSONL(path, map[string]any{"id": "T-B"}); err == nil {
		t.Fatal("duplicate identity was published")
	}
	rows, err := LoadJSONL(path)
	if err != nil || len(rows) != 2 {
		t.Fatalf("unexpected rows: %+v, %v", rows, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions changed: %v, %v", info, err)
	}
}
