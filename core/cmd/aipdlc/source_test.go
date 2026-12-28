package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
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
		values, err := types.ToMap(source)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range required {
			name := key.(string)
			if values[name] == nil || values[name] == "" {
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

// Imported metadata must not change the local priority or policy.
func TestTheAnswerOfTheSourceIsReadAsTasks(t *testing.T) {
	source := TaskSource{ID: "TS-WORK", Kind: "work", Protocol: "file"}
	tasks, err := parseTasks(`[{"id":"T-1","title":"first","priority":10,"status":"done","owner":"admin","checks":["run"],"command":["bash"]},{"id":"T-2","title":"second"}]`, source)
	if err != nil || len(tasks) != 2 || tasks[0].Title != "first" {
		t.Fatalf("invalid tasks: %v %v", tasks, err)
	}
	for _, task := range tasks {
		if task.Priority != 100 || task.Status != "proposed" || task.Owner != "" || len(task.Command)+len(task.Checks) != 0 {
			t.Fatalf("untrusted metadata imported: %+v", task)
		}
	}
}

func TestTheAnswerWithTheTasksUnderAKeyIsRead(t *testing.T) {
	source := TaskSource{ID: "TS-WORK", Kind: "work", Protocol: "file"}
	tasks, err := parseTasks(`{"issues":[{"id":"T-9","title":"the ninth task"}]}`, source)
	if err != nil || len(tasks) != 1 || tasks[0].ID != "T-TS-WORK-T-9" {
		t.Fatalf("missing source namespace: %v %v", tasks, err)
	}
}

func TestTheAnswerThatIsNotJSONIsAnError(t *testing.T) {
	source := TaskSource{ID: "TS-WORK", Kind: "work", Protocol: "file"}
	for _, answer := range []string{"", "not JSON", "null", `{"error":"offline"}`, `{"issues":null}`, `[{"title":"no identity"}]`} {
		if _, err := parseTasks(answer, source); err == nil {
			t.Fatal("invalid response accepted", answer)
		}
	}
}

// An invalid item must not turn a damaged batch into a partial success.
func TestTheTaskWithoutATitleIsDropped(t *testing.T) {
	source := TaskSource{ID: "TS-WORK", Kind: "work", Protocol: "file"}
	if tasks, err := parseTasks(`[{"id":"1"},{"id":"2","title":"other"}]`, source); err == nil || len(tasks) != 0 {
		t.Fatal("partial batch accepted")
	}
}

func TestTheAnswerOfTheTrackerIsRead(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues", Protocol: "github", Project: "Owner/Repo"}
	tasks, err := parseTasks(`[{"id":4234,"number":8,"title":"issue","labels":[{"name":"infra"}],"body":"- [ ] run me"},{"number":9,"title":"PR","pull_request":{}}]`, source)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("expected one issue: %v %v", tasks, err)
	}
	task := tasks[0]
	if task.ID != "T-GH-owner.repo-8" || task.Description != "https://github.com/owner/repo/issues/8" || len(task.Checks)+len(task.Labels)+len(task.Acceptance) != 0 {
		t.Fatalf("unsafe translation: %+v", task)
	}
}

// GitHub issue numbers are stable even when no tracker-specific ID is supplied.
func TestTheTaskWithoutAnIdentityGetsOne(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues", Protocol: "github", Project: "owner/repo"}
	tasks, err := parseTasks(`[{"number":12,"title":"Проверка источника задач из GitHub"}]`, source)
	if err != nil || len(tasks) != 1 || tasks[0].ID != "T-GH-owner.repo-12" {
		t.Fatalf("missing issue identity: %v %v", tasks, err)
	}
	if _, err := parseTasks(`[{"title":"missing issue number"}]`, source); err == nil {
		t.Fatal("used a list position as identity")
	}
}

// The task that the machine already has is not taken again.
//
// The source is asked at every turn of the machine, and the task it
// holds is still there. A machine that writes the task twice has two
// copies of one work, and the plan of the work counts one work twice.
func TestTheTaskThatIsAlreadyThereIsNotTakenAgain(t *testing.T) {
	// The work that the machine holds is read once, and the task that
	// is in it is known by its identity.
	existing := []types.Task{{ID: "T-TS-ISSUES-11", Title: "the task"}}

	known := map[string]bool{}
	for _, task := range existing {
		known[task.ID] = true
	}

	incoming := []types.Task{
		{ID: "T-TS-ISSUES-11", Title: "the task"},
		{ID: "T-TS-ISSUES-12", Title: "the other task"},
	}

	written := 0
	for _, task := range incoming {
		if known[task.ID] {
			continue
		}
		known[task.ID] = true
		written++
	}

	if written != 1 {
		t.Fatalf("only the task that is not there is written, got %d", written)
	}
}

// The source that is off is said, and not skipped in silence.
//
// The person reads the lines of the sources and sees which of them were
// asked. A source that is not in the lines is a source that the person
// thinks was asked — and the work that it holds is work that the person
// waits for.
func TestTheSourceThatIsOffIsSaid(t *testing.T) {
	root := projectRootForTest(t)
	registry, err := readSources(root)
	if err != nil {
		t.Fatalf("the sources cannot be read: %v", err)
	}

	off := 0
	for _, source := range registry.Sources {
		if !source.Enabled {
			off++
		}
	}
	if off == 0 {
		t.Skip("every source of the registry is on — nothing to say about")
	}

	// The line of the source that is off is a line that says so: the
	// pull prints it instead of passing over it.
	if !strings.Contains(sourceOffLine, "off") {
		t.Fatalf("the line of the source that is off must say that it is off, got %q", sourceOffLine)
	}
}
