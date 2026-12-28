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
}
func TestFailedProcessCannotEnterHistory(t *testing.T) {
	root := treeOf(t)
	task := taskOf(t, root)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_HARNESS", "/bin/false")
	if runCycle([]string{"--task", task.ID, "--json"}) == 0 {
		t.Fatal("failed command passed")
	}
	if readTasks(t, root)[0].Status != "failed" {
		t.Fatal("task did not fail")
	}
	if rows, err := types.LoadJSONL(types.KnowledgePath(root, "history.jsonl")); err != nil || len(rows) != 0 {
		t.Fatal("unapproved history", err)
	}
}
