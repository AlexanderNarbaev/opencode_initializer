package executor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCancelStopsSandbox(t *testing.T) {
	e, req := localFixture(t, "sleep 300 &\nwait")
	started := make(chan string, 1)
	e.OnStart = func(workspace string) { started <- workspace }
	cancelErr := make(chan error, 1)
	go func() {
		select {
		case path := <-started:
			time.Sleep(120 * time.Millisecond)
			cancelErr <- Cancel(path)
		case <-time.After(time.Second):
			cancelErr <- errors.New("missing start notification")
		}
	}()
	result, err := e.Run(req)
	if e := <-cancelErr; e != nil {
		t.Fatal(e)
	}
	if !errors.Is(err, context.Canceled) || result.ExitCode != 130 || result.Run.ExitCode != 130 ||
		result.Run.Status != "cancelled" || IsRunning(result.Run.Workspace) {
		t.Fatalf("unexpected cancellation: %+v, %v", result, err)
	}
}

func TestNoStalePIDCancellation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".aipdlc-run.pid"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if IsRunning(root) || Cancel(root) == nil {
		t.Fatal("untrusted PID accepted")
	}
}

func TestRunningMarkerIsPrivate(t *testing.T) {
	root := t.TempDir()
	if err := WritePID(root, 4242); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".aipdlc-run.pid"))
	if err != nil || string(raw) != "4242" || IsRunning(root) {
		t.Fatal("invalid process marker")
	}
}
