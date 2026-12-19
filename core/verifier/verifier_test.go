package verifier

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

// The acceptance of the task is checked by the artifacts of the task.
//
// The acceptance says what "done" means, and the artifacts say what the
// work leaves behind. A task that leaves what it promised has met its
// acceptance; a task that does not has not.
func TestTheAcceptanceIsCheckedByTheArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "the-work.txt"), []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}

	task := types.Task{
		ID:         "T-001",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
		Artifacts:  []string{"the-work.txt"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "pass" {
		t.Fatalf("the task leaves what it promised, got %s: %s", result.Status, result.Detail)
	}
}

// The task that does not leave what it promised has not met its
// acceptance.
//
// A verdict that says "pass" for a task that left nothing is a verdict
// that says nothing.
func TestTheTaskThatLeavesNothingHasNotMetItsAcceptance(t *testing.T) {
	root := t.TempDir()

	task := types.Task{
		ID:         "T-002",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
		Artifacts:  []string{"the-work.txt"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "fail" {
		t.Fatalf("the task left nothing, got %s: %s", result.Status, result.Detail)
	}
}

// The task that promises nothing and leaves nothing is not a failure.
//
// It is a task with nothing to say, and the check says so — a check
// that fails a task that has nothing to say is a check that is wrong.
func TestTheTaskWithNothingToSayIsNotAFailure(t *testing.T) {
	root := t.TempDir()

	task := types.Task{
		ID:         "T-003",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "skip" {
		t.Fatalf("the task has nothing to check, got %s: %s", result.Status, result.Detail)
	}
}
