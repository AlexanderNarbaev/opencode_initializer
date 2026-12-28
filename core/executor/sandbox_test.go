package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opencode-initializer/core/types"
)

func localFixture(t *testing.T, body string) (*LocalExecutor, Request) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AIPDLC_ROOT", root)
	harness := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(harness, []byte("#!/usr/bin/env bash\nset -euo pipefail\n"+body+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	e := &LocalExecutor{Harness: harness}
	e.BeforeStart = func(path string) error { t.Cleanup(func() { _ = os.RemoveAll(path) }); return nil }
	return e, Request{Root: root, Task: types.Task{ID: "T-01", Title: "offline"}, Timeout: 4 * time.Second}
}

func TestSandboxIsolation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_TOKEN", "ambient-private")
	t.Setenv("OPENCODE_TOKEN", "ambient-private")
	t.Setenv("MINIMAX_API_KEY", "ambient-private")
	fake := filepath.Join(home, ".config", "opencode", "secrets.env")
	if err := os.MkdirAll(filepath.Dir(fake), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fake, []byte("MINIMAX_API_KEY=ambient-private"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENCODE_SECRETS_FILE", fake)
	network, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	e, req := localFixture(t, fmt.Sprintf(`
test "$HOME" = /tmp/home
test "$PWD" = /work
test ! -e %q
test ! -e .env
test ! -e leaked
test ! -e /usr/bin/ssh
test ! -e /usr/bin/curl
test "$(readlink /proc/self/ns/net)" != %q
if env | grep -q 'ambient-private'; then exit 17; fi
test "$(ulimit -v)" = 262144
test "$(ulimit -n)" = 128
test "$(ulimit -u)" = 32
test "$(ulimit -t)" = 5
echo safe > answer
echo "$AIPDLC_MODEL"
`, fake, network))
	e.Limits = Limits{MemoryBytes: 256 << 20, MaxFiles: 128, MaxProcesses: 32, CPUSeconds: 5}
	req.Model = "offline/example"
	if err := os.WriteFile(filepath.Join(req.Root, ".env"), []byte("dummy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fake, filepath.Join(req.Root, "leaked")); err != nil {
		t.Fatal(err)
	}
	result, err := e.Run(req)
	if err != nil || result.ExitCode != 0 || result.Output != "offline/example\n" {
		t.Fatalf("%+v %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(req.Root, "answer")); !os.IsNotExist(err) {
		t.Fatal("host project changed")
	}
	if _, err := os.Stat(filepath.Join(result.Run.Workspace, "answer")); err != nil {
		t.Fatal(err)
	}
}

func TestSandboxCheck(t *testing.T) {
	root, project := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "knowledge"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "knowledge", "rules"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(project, "knowledge", "link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_TOKEN", "private")
	body := `set -eu
test "$AIPDLC_CHECK" = 1
test -z "${DSH_TOKEN:-}"
test ! -e knowledge/link
test "$(cat knowledge/rules)" = original
if touch workspace-write 2>/dev/null; then exit 1; fi
touch /tmp/check
python3 -c 'print("ok")'
echo "$1"
`
	if err := os.WriteFile(filepath.Join(root, "check.sh"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cleanup, err := PrepareChecks(WithKnowledge(context.Background(), project), root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	output, err := RunCheck(ctx, root, "check.sh", "arg with spaces")
	if err != nil || string(output) != "ok\narg with spaces\n" {
		t.Fatalf("check: %s (%v)", output, err)
	}
	if _, err := RunCheck(ctx, root, "../outside"); err == nil {
		t.Fatal("accepted path traversal")
	}
}

func TestSandboxTimeout(t *testing.T) {
	e, req := localFixture(t, "sleep 30 & wait")
	e.Limits.Timeout = 120 * time.Millisecond
	result, err := e.Run(req)
	if !errors.Is(err, context.DeadlineExceeded) || result.Run.Status != "failed" || result.Run.ExitCode != 124 || result.ExitCode != 124 {
		t.Fatalf("timeout: %+v %v", result, err)
	}
}

func TestSandboxRefusal(t *testing.T) {
	for _, kind := range []string{"oversize", "output", "missing", "veto", "link"} {
		t.Run(kind, func(t *testing.T) {
			e, req := localFixture(t, "echo started; echo x > result")
			switch kind {
			case "oversize":
				e.Limits.MaxWorkspaceBytes = 4
				if err := os.WriteFile(filepath.Join(req.Root, "big"), []byte("large"), 0600); err != nil {
					t.Fatal(err)
				}
			case "output":
				e.Limits.MaxWorkspaceBytes = 4
				if err := os.WriteFile(e.Harness, []byte("#!/bin/bash\nprintf 'abc' > a; printf 'abc' > b"), 0755); err != nil {
					t.Fatal(err)
				}
			case "missing":
				e.Harness = filepath.Join(t.TempDir(), "missing")
			case "veto":
				e.BeforeStart = func(path string) error { t.Cleanup(func() { os.RemoveAll(path) }); return errors.New("cannot journal") }
			case "link":
				if err := os.WriteFile(e.Harness, []byte("#!/bin/bash\nln -s /etc/passwd bad"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			result, err := e.Run(req)
			if result.ExitCode == 0 || result.Run.ExitCode != result.ExitCode || result.Run.Status != "failed" || result.Run.FinishedAt == "" || result.Run.ID != "R-T-01" || strings.Contains(result.Output, "started") {
				t.Fatalf("refusal: %+v %v", result, err)
			}
		})
	}
}

func TestChecksCannotExceedTheirDeadlineOrForgeLongOutput(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "check")
	if err := os.WriteFile(file, []byte("sleep 30 & wait"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	if _, err := RunCheck(ctx, root, "check"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("check timeout: %v", err)
	}
	if err := os.WriteFile(file, []byte("echo PASS; head -c 1100000 /dev/zero"), 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := RunCheck(context.Background(), root, "check"); err == nil || len(output) > 0 {
		t.Fatalf("oversized evidence accepted: len=%d %v", len(output), err)
	}
}

func TestLimitFailurePreventsStartingWork(t *testing.T) {
	e, req := localFixture(t, "echo reached")
	e.Limits.MaxFiles = 2
	result, err := e.Run(req)
	if err == nil || result.Run.Status != "failed" || result.ExitCode == 0 || strings.Contains(result.Output, "reached") {
		t.Fatalf("invalid resource ceiling ignored: %+v %v", result, err)
	}
}
