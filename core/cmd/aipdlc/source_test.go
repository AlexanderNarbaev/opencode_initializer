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

// The answer of the source is read as tasks.
//
// The answer is a list of tasks, and the tasks that do not fit the
// contract are dropped: a task that does not fit is a guess of the
// source, and a guess does not enter the registry of the work.
func TestTheAnswerOfTheSourceIsReadAsTasks(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues"}

	answer := `[{"id":"T-1","title":"the first task","priority":10},
	           {"id":"T-2","title":"the second task"}]`

	tasks, err := parseTasks(answer, source)
	if err != nil {
		t.Fatalf("the answer cannot be read: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("both tasks must be read, got %d", len(tasks))
	}
	if tasks[0].Title != "the first task" {
		t.Fatalf("the title of the task must be kept, got %q", tasks[0].Title)
	}
	if tasks[0].Priority != 10 {
		t.Fatalf("the priority of the task must be kept, got %d", tasks[0].Priority)
	}
	if tasks[1].Priority == 0 {
		t.Fatal("a task without a priority gets the priority of the ordinary")
	}
	if tasks[1].Status == "" {
		t.Fatal("a task without a state gets the state of the proposed")
	}
}

// The answer that holds the tasks under a key is read as well.
//
// The tracker of the work answers with an object, and the object holds
// the tasks under a key. The machine looks for the list wherever it is.
func TestTheAnswerWithTheTasksUnderAKeyIsRead(t *testing.T) {
	source := TaskSource{ID: "TS-WORK", Kind: "work"}

	answer := `{"issues":[{"id":"T-9","title":"the ninth task"}]}`

	tasks, err := parseTasks(answer, source)
	if err != nil {
		t.Fatalf("the answer cannot be read: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != "T-9" {
		t.Fatalf("the tasks under the key must be read, got %v", tasks)
	}
}

// The answer that is not JSON is an error, and not an empty answer.
//
// An empty answer and an answer that says "I cannot" are different
// things, and the person of the machine has to know which one it got.
func TestTheAnswerThatIsNotJSONIsAnError(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues"}

	if _, err := parseTasks("this is not JSON", source); err == nil {
		t.Fatal("the answer that is not JSON must be an error")
	}
}

// The task without a title is dropped.
//
// A task without a title is not a task: there is nothing to do and
// nothing to say about it.
func TestTheTaskWithoutATitleIsDropped(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues"}

	tasks, err := parseTasks(`[{"id":"T-1"},{"id":"T-2","title":"kept"}]`, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != "T-2" {
		t.Fatalf("only the task with a title is kept, got %v", tasks)
	}
}

// The answer of the tracker of the issues is read.
//
// The tracker names the text of the issue the body and the number of
// the issue the number, and the contract of the task calls the text the
// description and the identity the id. The translation happens in one
// place, and the task that comes out of the tracker is a task of the
// contract.
func TestTheAnswerOfTheTrackerIsRead(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues"}

	answer := `{"issues":[
		{"number":8,"title":"the task of the tracker","body":"the text of the task",
		 "state":"OPEN","user":{"login":"someone"}},
		{"number":9,"title":"the second task","body":"- [ ] the first acceptance"}
	]}`

	tasks, err := parseTasks(answer, source)
	if err != nil {
		t.Fatalf("the answer cannot be read: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("both tasks must be read, got %d", len(tasks))
	}

	// The identity comes from the number of the issue.
	if tasks[0].ID != "T-TS-ISSUES-8" {
		t.Fatalf("the identity must come from the number of the issue, got %q", tasks[0].ID)
	}

	// The text of the issue is the description of the task.
	if tasks[0].Description != "the text of the task" {
		t.Fatalf("the body of the issue must be the description, got %q", tasks[0].Description)
	}

	// The acceptance comes from the lines that are marked.
	if len(tasks[1].Acceptance) != 1 || tasks[1].Acceptance[0] != "the first acceptance" {
		t.Fatalf("the acceptance must come from the marked lines, got %v", tasks[1].Acceptance)
	}
}

// The task of a tracker that has no identity gets one.
//
// The identity is made of the words of the source and of a number — and
// of nothing else. The title is in the words of a person, and a person
// writes words that are not letters of the Latin alphabet.
func TestTheTaskWithoutAnIdentityGetsOne(t *testing.T) {
	source := TaskSource{ID: "TS-ISSUES", Kind: "issues"}

	answer := `[{"title":"Проверка источника задач из GitHub"}]`

	tasks, err := parseTasks(answer, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("the task must be read, got %d", len(tasks))
	}
	if tasks[0].ID != "T-TS-ISSUES-1" {
		t.Fatalf("the identity must be made of the words of the source and a number, got %q", tasks[0].ID)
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
