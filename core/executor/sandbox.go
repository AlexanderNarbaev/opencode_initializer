package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const bubblewrap = "/usr/bin/bwrap"

// Expose individual command files instead of the host's entire binary tree.
// These tools support the project checks. No host PATH entries are inherited.
const tools = `bash sh env prlimit awk basename cat chmod cmp cp cut date diff dirname echo false
find git grep head id jq ln ls mkdir mktemp mv printf python3 readlink realpath rm rmdir sed
seq sha256sum sleep sort stat tail tee test touch tr true uname uniq wc xargs yes`

type sandbox struct {
	limits       Limits
	source       string
	workspace    string
	outputDir    string
	continuation bool
	harness      string
	socket       string
	env          []string
}

func (s sandbox) command(ctx context.Context, argv []string) *exec.Cmd {
	args := []string{
		"--unshare-all", "--unshare-user", "--disable-userns", "--die-with-parent", "--new-session",
		"--cap-drop", "ALL", "--hostname", "aipdlc",
		"--ro-bind-try", "/usr/lib64", "/usr/lib64",
		"--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64",
		"--proc", "/proc", "--dev", "/dev", "--remount-ro", "/dev",
		"--size", "67108864", "--tmpfs", "/tmp", "--dir", "/tmp/home",
	}
	// Bind the dynamic loader, system libraries and Python runtime only.
	// On Debian-based systems /usr/lib also contains entire applications.
	for _, pattern := range []string{"/usr/lib/*-linux-gnu*", "/usr/lib/ld-linux-*.so.*", "/usr/lib/python3.[0-9]*", "/usr/lib/locale"} {
		paths, _ := filepath.Glob(pattern)
		for _, path := range paths {
			args = append(args, "--ro-bind", path, path)
		}
	}
	for _, tool := range strings.Fields(tools) {
		path := "/usr/bin/" + tool
		args = append(args, "--ro-bind-try", path, path)
	}
	if s.harness == "" {
		args = append(args, "--ro-bind", s.source, "/work")
	} else {
		args = append(args, "--info-fd", "3", "--ro-bind", s.harness, "/run/harness",
			"--size", strconv.FormatInt(s.limits.MaxWorkspaceBytes, 10), "--tmpfs", "/work")
	}
	if s.socket != "" {
		args = append(args, "--ro-bind", s.socket, "/run/provider.sock")
	}
	args = append(args, "--chdir", "/work", "--remount-ro", "/", "--")
	args = append(args, s.limits.command()...)
	if s.harness != "" {
		// The bootstrap starts only after all mounts and resource limits exist.
		// No untrusted code runs until the parent has seeded the private tmpfs.
		const bootstrap = `printf R >&4; exec 4>&-; read -r start; [[ "$start" == go ]]; exec "$@"`
		args = append(args, "/bin/bash", "--noprofile", "--norc", "-ec", bootstrap, "sandbox")
	}
	cmd := exec.CommandContext(ctx, bubblewrap, append(args, argv...)...)
	cmd.Dir = "/"
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append([]string{
		"PATH=/usr/bin:/bin", "HOME=/tmp/home", "TMPDIR=/tmp", "LANG=C.UTF-8", "LC_ALL=C.UTF-8",
		"TERM=dumb", "AIPDLC_ROOT=/work", "OPENCODE_NO_UPDATE=1", "PYTHONDONTWRITEBYTECODE=1",
	}, s.env...)
	return cmd
}

type boundedLog struct {
	buf       bytes.Buffer
	truncated bool
}

func (b *boundedLog) Write(p []byte) (int, error) {
	const maxLog = 1 << 20
	remaining := maxLog - b.buf.Len()
	if len(p) > remaining {
		b.truncated = true
	}
	if remaining > 0 {
		_, _ = b.buf.Write(p[:min(len(p), remaining)])
	}
	return len(p), nil
}

// Keep an open descriptor to the bounded tmpfs. It remains valid after the
// sandbox exits, so no live, untrusted process can race output collection.
func (s sandbox) start(ctx context.Context, cmd *exec.Cmd) (*os.Root, error) {
	if s.harness == "" {
		return nil, cmd.Start()
	}
	info, status, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer info.Close()
	defer status.Close()
	ready, signal, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer ready.Close()
	defer signal.Close()
	start, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	defer start.Close()
	cmd.ExtraFiles = []*os.File{status, signal}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	_ = status.Close()
	_ = signal.Close()
	var child struct {
		PID int `json:"child-pid"`
	}
	if err := json.NewDecoder(info).Decode(&child); err != nil || child.PID < 1 {
		return nil, errors.New("sandbox did not report a child process")
	}
	var ok [1]byte
	if _, err := io.ReadFull(ready, ok[:]); err != nil || ok[0] != 'R' {
		return nil, errors.New("sandbox isolation or resource setup failed")
	}
	work, err := os.OpenRoot(fmt.Sprintf("/proc/%d/root/work", child.PID))
	if err != nil {
		return nil, fmt.Errorf("open sandbox tmpfs: %w", err)
	}
	source, err := openTree(s.source)
	if err != nil {
		return work, err
	}
	defer source.Close()
	if err := copySnapshot(ctx, source, work, s.limits.MaxWorkspaceBytes, false); err != nil {
		return work, err
	}
	if !s.continuation {
		files, err := filesIn(work, true)
		if err != nil {
			return work, err
		}
		if err := writePrivate(s.workspace, ".aipdlc-base", []byte(fingerprint(files))); err != nil {
			return work, err
		}
	}
	if err := WritePID(s.workspace, cmd.Process.Pid); err != nil {
		return work, err
	}
	_, err = io.WriteString(start, "go\n")
	return work, err
}

func (s sandbox) run(ctx context.Context, argv []string) ([]byte, int, error) {
	if runtime.GOOS != "linux" {
		return nil, 126, errors.New("Linux isolation is required")
	}
	cmd := s.command(ctx, argv)
	var log boundedLog
	cmd.Stdout, cmd.Stderr = &log, &log
	work, startErr := s.start(ctx, cmd)
	if work != nil {
		defer work.Close()
		defer os.Remove(filepath.Join(s.workspace, ".aipdlc-run.pid"))
	}
	var err error
	if cmd.Process != nil {
		if startErr != nil {
			_ = cmd.Process.Kill()
		}
		err = cmd.Wait()
	}
	if ctx.Err() != nil {
		return log.buf.Bytes(), 126, context.Cause(ctx)
	}
	if startErr != nil {
		return log.buf.Bytes(), 126, startErr
	}
	code := 0
	if err != nil {
		var failure *exec.ExitError
		if !errors.As(err, &failure) || failure.ExitCode() < 0 {
			return log.buf.Bytes(), 126, err
		}
		code = failure.ExitCode()
	}
	if log.truncated {
		return nil, 126, errors.New("sandbox output exceeded the evidence size limit")
	}
	if work != nil {
		dir := s.outputDir
		if dir == "" {
			dir = s.workspace
		}
		dst, err := openTree(dir)
		if err != nil {
			return log.buf.Bytes(), 126, err
		}
		defer dst.Close()
		if err := copySnapshot(ctx, work, dst, s.limits.MaxWorkspaceBytes, true); err != nil {
			return log.buf.Bytes(), 126, err
		}
	}
	return log.buf.Bytes(), code, nil
}
