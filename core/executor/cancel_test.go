package executor

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"opencode-initializer/core/types"
)

// The work that is stopped leaves nothing running.
//
// The person of the machine must be able to stop the work at any moment,
// and the work that is stopped leaves no process of its own behind: the
// compiler that outlives the run keeps the files of the project open, and
// the test that outlives the run keeps the port.
func TestTheWorkThatIsStoppedLeavesNothingRunning(t *testing.T) {
	root := t.TempDir()

	// The harness of the test: it starts a child of its own and waits.
	harness := filepath.Join(root, "harness.sh")
	script := "#!/usr/bin/env bash\n" +
		"sleep 300 &\n" +
		"echo $! > " + root + "/child.pid\n" +
		"sleep 300\n"
	if err := os.WriteFile(harness, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{Harness: harness}
	go func() {
		// The run is stopped from the outside.
		time.Sleep(700 * time.Millisecond)
		_ = Cancel(root)
	}()

	result, err := executor.Run(Request{
		Task:     types.Task{ID: "T-CANCEL-001", Title: "the work that is stopped"},
		Root:     root,
		Attempt:  1,
		Isolated: false,
		Timeout:  30 * time.Second,
	})
	if err == nil && result.ExitCode == 0 {
		t.Fatal("the run that was stopped must not end as a success")
	}

	// The child of the harness is not running any more.
	//
	// The child is the process that outlives the run: it is the one that
	// keeps the port and the files.
	raw, err := os.ReadFile(filepath.Join(root, "child.pid"))
	if err != nil {
		t.Fatalf("the child of the harness must be known: %v", err)
	}
	pid := 0
	for _, r := range strings.TrimSpace(string(raw)) {
		if r >= '0' && r <= '9' {
			pid = pid*10 + int(r-'0')
		}
	}
	if pid <= 0 {
		t.Fatalf("the identity of the child must be read, got %q", string(raw))
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the child of the harness is still running — the cancellation did not kill the tree")
}

// The work that is not running has nothing to stop.
//
// The cancellation of a work that already ended is not an error: the
// person of the machine asked, and the answer is that there is nothing.
func TestTheWorkThatIsNotRunningHasNothingToStop(t *testing.T) {
	root := t.TempDir()

	if IsRunning(root) {
		t.Fatal("the place of a work that never ran must not say that it runs")
	}
	if err := Cancel(root); err == nil {
		t.Fatal("the cancellation of a work that never ran must be said")
	}
}

// The identity of the run is written into the place of the attempt.
//
// The cancellation needs to know who it is, and the run is the one who
// knows.
func TestTheIdentityOfTheRunIsWritten(t *testing.T) {
	root := t.TempDir()

	if err := WritePID(root, 4242); err != nil {
		t.Fatalf("the identity cannot be written: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".aipdlc-run.pid"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "4242" {
		t.Fatalf("the identity must be written, got %q", string(raw))
	}
}
