package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The sources of the work fit the contract.
//
// The contract of the source is the promise that the machine can ask
// any source for tasks: the shape of the answer does not depend on the
// system the source is.
func TestTheSourcesFitTheContract(t *testing.T) {
	root := projectRootForTest(t)
	registry, err := readSources(root)
	if err != nil {
		t.Fatalf("the sources cannot be read: %v", err)
	}
	if len(registry.Sources) == 0 {
		t.Fatal("there must be at least one source of the work")
	}

	schemaPath := filepath.Join(root, "contracts", "tasksource.schema.json")
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("the contract of the source is not there: %v", err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}

	required := schema["required"].([]any)
	for _, source := range registry.Sources {
		values := map[string]string{
			"id":       source.ID,
			"name":     source.Name,
			"kind":     source.Kind,
			"protocol": source.Protocol,
		}
		for _, key := range required {
			name := key.(string)
			if values[name] == "" {
				t.Fatalf("the source %s has no %s", source.ID, name)
			}
		}
	}
}

// The manual source is always on.
//
// The person of the machine writes the tasks down, and that is not
// switched off by anything.
func TestTheManualSourceIsAlwaysOn(t *testing.T) {
	root := projectRootForTest(t)
	registry, err := readSources(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, source := range registry.Sources {
		if source.Kind != "manual" {
			continue
		}
		found = true
		if !source.Enabled {
			t.Fatalf("the manual source %s is switched off", source.ID)
		}
	}
	if !found {
		t.Fatal("the manual source of the work is not there")
	}
}

// projectRootForTest finds the tree of the project.
func projectRootForTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := os.Stat(filepath.Join(dir, "contracts", "tasksource.schema.json")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("the tree of the project is not here")
	return ""
}
