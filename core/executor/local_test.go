package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opencode-initializer/core/types"
)

func TestThePromptTellsWhatDoneMeans(t *testing.T) {
	task := types.Task{
		ID:          "T-001",
		Title:       "Починить загрузку",
		Description: "Плагин грузится дважды.",
		Acceptance:  []string{"Плагин грузится один раз"},
		Checks:      []string{"scripts/check-doc-counts.sh"},
	}
	prompt := buildPrompt(task)

	for _, wanted := range []string{"Починить загрузку", "Плагин грузится дважды", "Плагин грузится один раз", "check-doc-counts"} {
		if !strings.Contains(prompt, wanted) {
			t.Fatalf("the prompt must tell %q, got:\n%s", wanted, prompt)
		}
	}
}

func TestThePromptOfAnEmptyTaskIsTheTitle(t *testing.T) {
	prompt := buildPrompt(types.Task{ID: "T-001", Title: "Только заголовок"})
	if prompt != "Только заголовок" {
		t.Fatalf("the prompt of an empty task is the title, got %q", prompt)
	}
}

// The run gives the task to the harness and tells what came of it.
//
// The harness of the test is a program that writes a file and stops:
// the run has to say that the work was done, and it has to say where the
// work was done — the person of the machine knows where the work was
// done.
func TestTheRunGivesTheTaskToTheHarness(t *testing.T) {
	root := t.TempDir()

	// The harness of the test.
	harness := filepath.Join(root, "harness.sh")
	body := "#!/usr/bin/env bash\n" +
		"echo \"the work was done\"\n" +
		"exit 0\n"
	if err := os.WriteFile(harness, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{
		Harness:        harness,
		Profile:        "headless",
		PermissionMode: "workspace-write",
	}

	result, err := executor.Run(Request{
		Task: types.Task{
			ID:         "T-001",
			Title:      "the task",
			Acceptance: []string{"the work is done"},
		},
		Root:        root,
		Timeout:     30 * time.Second,
		Environment: "local",
	})
	if result.Run.Workspace != "" {
		defer os.RemoveAll(result.Run.Workspace)
	}
	if err != nil {
		t.Log(result.Output)
		t.Fatalf("the run failed: %v", err)
	}

	if result.ExitCode != 0 {
		t.Fatalf("the harness must have succeeded, got the code %d", result.ExitCode)
	}
	if result.Run.ID != "R-T-001" {
		t.Fatalf("the run must be named after the task, got %q", result.Run.ID)
	}
	if result.Run.TaskRef != "T-001" {
		t.Fatalf("the run must say which task it was, got %q", result.Run.TaskRef)
	}
	if result.Run.Executor != "local" {
		t.Fatalf("the run must say where the work was done, got %q", result.Run.Executor)
	}
	if result.Run.Status == "" {
		t.Fatal("the run must say what happened to it")
	}
}

// The harness that fails is a run that failed.
//
// The run that says nothing about the failure is a run that the person
// of the machine reads as a success.
func TestTheHarnessThatFailsIsARunThatFailed(t *testing.T) {
	root := t.TempDir()

	harness := filepath.Join(root, "harness.sh")
	body := "#!/usr/bin/env bash\n" +
		"echo 'the work could not be done' >&2\n" +
		"exit 3\n"
	if err := os.WriteFile(harness, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{
		Harness:        harness,
		Profile:        "headless",
		PermissionMode: "workspace-write",
	}

	result, err := executor.Run(Request{
		Task: types.Task{ID: "T-002", Title: "the task"},
		Root: root,
	})
	if result.Run.Workspace != "" {
		defer os.RemoveAll(result.Run.Workspace)
	}
	if err != nil {
		t.Log(result.Output)
		t.Fatalf("the run must not fail by itself: %v", err)
	}
	if result.ExitCode != 3 {
		t.Fatalf("the code of the harness must be kept, got %d", result.ExitCode)
	}
	if result.Run.Status == "succeeded" {
		t.Fatalf("the run that failed must not say that it succeeded, got %q", result.Run.Status)
	}
}
