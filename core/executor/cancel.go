package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Cancel stops the run of an attempt.
//
// The person of the machine must be able to stop the work at any moment:
// a work that runs for an hour and is not the work the person wants is a
// work that costs an hour.
//
// The run of the attempt is a process group of its own — the agent is the
// head of it, and every process it started is in it. The cancellation is
// the killing of the group: the compiler that outlives the run keeps the
// files of the project open, and the test that outlives the run keeps the
// port.
func Cancel(workspace string) error {
	if workspace == "" {
		return fmt.Errorf("the attempt worked nowhere — there is nothing to stop")
	}

	pidFile := filepath.Join(workspace, ".aipdlc-run.pid")
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		return fmt.Errorf("the run of the attempt is not here: %w", err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return fmt.Errorf("the run of the attempt has no identity")
	}

	// The group is killed first, and the head is killed after it.
	//
	// The group holds every process of the attempt, and the head is the
	// agent itself: the group is the whole of the work.
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}

	// The file of the identity is removed: the run is not there to be
	// stopped a second time.
	_ = os.Remove(pidFile)
	return nil
}

// WritePID writes the identity of the run into the place of the attempt.
//
// The identity of the process is written into the work of the attempt, so
// that the person of the machine can stop it from anywhere: the run
// writes down who it is, and the cancellation reads it.
func WritePID(workspace string, pid int) error {
	if workspace == "" {
		return nil
	}
	path := filepath.Join(workspace, ".aipdlc-run.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		return err
	}
	return nil
}

// IsRunning says whether the run of the attempt is still there.
//
// The person of the machine asks before the work is started again: a
// work that is still running and a work that is made again are two works
// in the same tree.
func IsRunning(workspace string) bool {
	if workspace == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".aipdlc-run.pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}
