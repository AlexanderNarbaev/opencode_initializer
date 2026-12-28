package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func AttemptID(taskID string, attempt int) string {
	if attempt <= 1 {
		return "R-" + taskID
	}
	return fmt.Sprintf("R-%s-%d", taskID, attempt)
}

func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		if b.Len() >= 24 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "task"
	}
	return out
}

// MkdirTemp uses mode 0700 and never reuses another attempt's directory.
func newWorkspace(request Request) (string, error) {
	if request.Root == "" {
		return "", errors.New("empty project root")
	}
	base := os.TempDir()
	// Keep space for the Linux Unix-domain socket name.
	if len(base) > 44 {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "aipdlc-"+sanitize(request.Task.ID)+"-")
	if err != nil {
		return "", err
	}
	project, err := filepath.Abs(request.Root)
	if err == nil {
		rel, relErr := filepath.Rel(project, dir)
		if relErr != nil || filepath.IsLocal(rel) {
			err = errors.New("workspace would be inside the project")
		}
	}
	if err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	return dir, nil
}

// workspace prepares an independent input snapshot for read-only checks.
func (e *LocalExecutor) workspace(request Request) (string, func(), error) {
	return e.workspaceContext(context.Background(), request)
}

func (e *LocalExecutor) workspaceContext(ctx context.Context, request Request) (string, func(), error) {
	path, err := newWorkspace(request)
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(path) }
	if err := copyTreeContext(ctx, request.Root, path, e.Limits.effective().MaxWorkspaceBytes); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// Use exactly the same exclusions for the input and the delivery. An
// excluded file in the project must never be interpreted as a deletion.
func skip(relative string) bool {
	for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
		switch part {
		case ".git", ".aipdlc", ".aipdlc-stop", ".aipdlc-base", ".aipdlc-pending", ".aipdlc-run.pid", ".cache", ".pytest_cache",
			".dsh", ".dsh-project-memory", ".config", ".opencode-test-home", ".local", ".ssh",
			".gnupg", ".aws", ".netrc", ".npmrc", ".pypirc", ".kube", ".docker", "secrets.env",
			"auth.json", ".credentials.yaml", ".env", "node_modules", "vendor", "__pycache__":
			return true
		}
		if strings.HasPrefix(part, ".venv") || (strings.HasPrefix(part, ".env.") && part != ".env.example") {
			return true
		}
	}
	top, _, _ := strings.Cut(filepath.ToSlash(relative), "/")
	switch top {
	case "knowledge", "upstream", ".swarm", ".swarm-worktrees", ".codegraph", "site", "dist":
		return true
	}
	return false
}

func openTree(path string) (*os.Root, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	current := string(filepath.Separator)
	for _, part := range strings.Split(absolute, string(filepath.Separator)) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("not a directory: %q", current)
		}
	}
	return os.OpenRoot(absolute)
}

func copyTree(from, to string) error {
	return copyTreeContext(context.Background(), from, to, DefaultLimits().MaxWorkspaceBytes)
}

func copyTreeContext(ctx context.Context, from, to string, limit int64) error {
	parent, err := openTree(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := parent.Mkdir(filepath.Base(to), 0700); err != nil && !os.IsExist(err) {
		return err
	}
	src, err := openTree(from)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := openTree(to)
	if err != nil {
		return err
	}
	defer dst.Close()
	return copySnapshot(ctx, src, dst, limit, false)
}

// Only regular files cross the sandbox boundary. Copy only after the process
// tree is gone. Reject malicious output instead of silently accepting it.
func copySnapshot(ctx context.Context, src, dst *os.Root, remaining int64, output bool) error {
	return fs.WalkDir(src.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		if skip(path) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return dst.Mkdir(path, 0755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			if output {
				return fmt.Errorf("unsupported sandbox output: %q", path)
			}
			return nil
		}
		if info.Size() > remaining {
			return errors.New("workspace size limit exceeded")
		}
		remaining -= info.Size()
		return copyRegular(src, dst, path, path, info)
	})
}

// Root constrains parent traversal even if a directory changes during the copy.
// O_EXCL and O_NOFOLLOW prevent following final links or overwriting a hardlink.
func copyRegular(src, dst *os.Root, from, to string, info os.FileInfo) error {
	f, err := src.OpenFile(from, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(info, current) || current.Size() != info.Size() {
		return fmt.Errorf("source changed during copy: %q", from)
	}
	out, err := dst.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.CopyN(out, f, info.Size())
	if err == nil {
		err = out.Chmod(info.Mode().Perm())
	}
	if err = errors.Join(err, out.Close()); err != nil {
		_ = dst.Remove(to)
	}
	return err
}

func writePrivate(workspace, name string, data []byte) error {
	dst, err := openTree(workspace)
	if err != nil {
		return err
	}
	defer dst.Close()
	f, err := dst.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
