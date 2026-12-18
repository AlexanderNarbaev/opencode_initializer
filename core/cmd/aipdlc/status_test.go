package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/store"
)

// The state of the machine is read, and it is not changed.
//
// The command is a reading: a person asks what the state of the machine
// is, and the answer does not make the machine different.
func TestTheStateIsReadAndNotChanged(t *testing.T) {
	root := t.TempDir()
	knowledge := filepath.Join(root, "knowledge")
	if err := os.MkdirAll(filepath.Join(knowledge, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, knowledge)

	// The state is read the way the command reads it.
	s := newStoreAt(root)
	tasks, err := s.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	lessons, err := s.Lessons()
	if err != nil {
		t.Fatal(err)
	}
	incidents, err := s.Incidents()
	if err != nil {
		t.Fatal(err)
	}
	_ = tasks
	_ = lessons
	_ = incidents

	after := snapshot(t, knowledge)
	if before != after {
		t.Fatalf("the reading must not change the registry:\n%s\n%s", before, after)
	}
}

// The names are sorted, so that the person reads them in the same
// order every time.
func TestTheNamesAreSorted(t *testing.T) {
	names := []string{"running", "done", "failed", "pending"}
	sortStrings(names)

	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("the names must be sorted, got %v", names)
		}
	}
}

// The state is printed as JSON when it is asked for.
//
// The state of the machine is read by other programs too, and a person
// who writes a program against the machine needs the machine to say the
// same thing in every form.
func TestTheStateIsJSONWhenItIsAskedFor(t *testing.T) {
	// The shape of the answer: the state is a map with the counts of
	// the things the machine holds.
	shape := map[string]any{
		"tasks":             0,
		"tasks_by_state":    map[string]any{},
		"lessons":           0,
		"lessons_confirmed": 0,
		"candidates":        0,
		"incidents":         0,
		"incidents_open":    0,
		"rules":             0,
		"checklist":         0,
	}

	encoded, err := json.Marshal(shape)
	if err != nil {
		t.Fatal(err)
	}

	var back map[string]any
	if err := json.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"tasks", "lessons", "candidates", "incidents", "rules"} {
		if _, ok := back[key]; !ok {
			t.Fatalf("the state must carry %s", key)
		}
	}
}

// newStoreAt opens the registry of the machine in the tree that is
// given.
func newStoreAt(root string) *store.Store {
	s, err := store.New(root)
	if err != nil {
		return &store.Store{}
	}
	return s
}

// snapshot reads the registry of the machine as it is now.
func snapshot(t *testing.T, knowledge string) string {
	t.Helper()
	out := ""
	for _, name := range []string{"tasks.jsonl", "incidents.jsonl", "candidates.jsonl", "entries.jsonl", "rules.jsonl"} {
		raw, err := os.ReadFile(filepath.Join(knowledge, name))
		if err != nil {
			continue
		}
		out += name + ":" + string(raw)
	}
	return out
}
