package main

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
	"opencode-initializer/core/verifier"
)

// The task is not done before the checks said so.
//
// The old way of this was to write the task down as "done" when the
// agent of the task finished, and to check the acceptance of the task
// afterwards: a task that the agent did not do was written down as done,
// and the person of the machine saw a plan that lied.
//
// The status of the task is the answer of the question "is the work
// done", and the work is done when the checks said so.
func TestTheTaskIsNotDoneBeforeTheChecksSaidSo(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}

	// The task promises a file, and the file is not there: the
	// acceptance of the task is not met.
	task := types.Task{
		ID:         "T-200",
		Title:      "the task",
		Priority:   10,
		Status:     "proposed",
		Acceptance: []string{"the file is there"},
		Artifacts:  []string{"the-answer.txt"},
	}

	// The verdict of the task is made by the checks of the project, and
	// the tree of the test has no gates: the work is not proved.
	verdict := verifier.Verify(verifier.Request{Task: task, Root: root})
	if verdict.Status == "pass" {
		t.Fatalf("the work that nobody checked must not pass: %+v", verdict.Checks)
	}

	// The status of the task follows the verdict.
	status := statusAfter(task, "rejected", verdict.Status)
	if status == "done" {
		t.Fatal("the task must not be done when the checks did not pass")
	}
	if status != "failed" {
		t.Fatalf("the task must be failed, got %s", status)
	}
}

// The work that is proved is written down as done.
func TestTheWorkThatIsProvedIsDone(t *testing.T) {
	task := types.Task{ID: "T-201", Title: "the task"}
	if status := statusAfter(task, "succeeded", "pass"); status != "done" {
		t.Fatalf("the task must be done, got %s", status)
	}
}

// The history carries the work that was really done.
//
// The forecast of the machine is built out of the history, and a history
// that carries the failed attempts is a forecast that says every task
// takes as long as the slowest thing that ever went wrong.
func TestTheHistoryCarriesOnlyTheWorkThatWasDone(t *testing.T) {
	if historyIsWritten("succeeded", "pass") != true {
		t.Fatal("the work that was done belongs in the history")
	}
	if historyIsWritten("succeeded", "fail") != false {
		t.Fatal("the work that was not proved does not belong in the history")
	}
	if historyIsWritten("rejected", "pass") != false {
		t.Fatal("the work that was refused does not belong in the history")
	}
}
