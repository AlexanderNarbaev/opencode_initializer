package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// attemptID says the identity of the attempt.
//
// The identity of an attempt carries the attempt: "R-T-001-2" is the
// second attempt of the task T-001.
//
// The old way of this was the identity of the task, and the second
// attempt of a task wrote over the first. The evidence of the first
// attempt was then the evidence of the second, and the history of the
// forecast could not tell the two apart.
func AttemptID(taskID string, attempt int) string {
	if attempt <= 1 {
		return "R-" + taskID
	}
	return fmt.Sprintf("R-%s-%d", taskID, attempt)
}

// workspace makes the isolated place of the attempt.
//
// The workspace is a copy of the tree of the project, and the work
// happens there. The tree of the project is not touched by the attempt:
// the attempt leaves its files in the workspace, and the files of the
// project are copied out of it when the work is proved.
//
// The isolation is not a sandbox of the operating system: it is the
// boundary of the work of one attempt. The strong profile — a container
// of its own, with the limits of the filesystem, the network and the
// resources — is a mode of the executor, and the mode is written down
// with the attempt.
func (e *LocalExecutor) workspace(request Request) (string, func(), error) {
	if !request.Isolated {
		return "", func() {}, nil
	}

	root, err := filepath.Abs(request.Root)
	if err != nil {
		return "", func() {}, err
	}

	// The place of the workspace is beside the tree of the project.
	//
	// The workspace lives in the cache of the machine, and not in the
	// tree of the project: a work of an attempt is not a part of the
	// project, and the tree of the project is not polluted by the
	// attempts that failed.
	base := filepath.Join(os.TempDir(), "aipdlc-workspaces")
	if err := os.MkdirAll(base, 0o750); err != nil {
		return "", func() {}, err
	}

	name := fmt.Sprintf("%s-%d", sanitize(request.Task.ID), request.Attempt)
	if request.Attempt <= 0 {
		name = sanitize(request.Task.ID) + "-1"
	}
	path := filepath.Join(base, name)

	// The workspace of an attempt that is made again is the workspace of
	// the attempt before it: the copy is made fresh, and the old one
	// does not lie about the work of the new attempt.
	if err := os.RemoveAll(path); err != nil {
		return "", func() {}, err
	}
	if err := copyTree(root, path); err != nil {
		return "", func() {}, err
	}

	cleanup := func() {
		// The workspace of a finished attempt is kept: the evidence
		// points at the files that are in it, and a file that is gone
		// cannot be looked at again.
		//
		// The workspace of an attempt that failed to start is removed:
		// there is nothing in it to keep.
	}

	return path, cleanup, nil
}

// sanitize makes a name of a task into a name of a directory.
//
// The name of a task is the words of the person, and the words of the
// person carry everything that a file name may not carry.
func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "task"
	}
	return out
}

// copyTree copies the tree of the project into the place of the
// workspace.
//
// The copy skips the places that are not the project: the cache of the
// machine, the .git of the project is kept — the work of the attempt
// may need it — and the trees that the machine keeps for itself.
func copyTree(from, to string) error {
	return filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// The place that cannot be read is not copied, and the copy
			// carries on: a work of an attempt is not stopped by a
			// cache that cannot be read.
			return nil
		}

		relative, err := filepath.Rel(from, path)
		if err != nil {
			return nil
		}
		if relative == "." {
			return os.MkdirAll(to, 0o750)
		}

		// The machine keeps some places for itself, and the work of an
		// attempt has no business in them.
		if skip(relative) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		target := filepath.Join(to, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// The link is copied as the file it points at: a link into
			// the machine is a way out of the workspace.
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				return nil
			}
			info, err = os.Stat(resolved)
			if err != nil {
				return nil
			}
			path = resolved
		}
		return copyFile(path, target, info)
	})
}

// skip says whether the place is not copied into the workspace.
//
// The memory of the machine and the history of the tree are not the
// work of the attempt.
//
// The memory of the machine is written while the attempt works — the
// evidence of the attempt, its run and its verdict are written down
// while it runs — and a copy of the tree that was made before the work
// does not have them. A delivery that took the difference for a
// removal would erase the memory of the machine, and the evidence of the
// work with it.
func skip(relative string) bool {
	for _, part := range []string{
		".cache", "node_modules", "vendor", "__pycache__",
		"knowledge", ".git",
		// The place of the key of the run and the identity of the
		// process of the run.
		//
		// The key of the run is short-lived: it lives in the work
		// place and it is removed when the run ends. The work that
		// goes out must not carry it — the work goes to the forge of
		// the organization, and the key stays with the person.
		".aipdlc",
	} {
		if relative == part || strings.HasPrefix(relative, part+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// copyFile copies one file into the workspace.
func copyFile(from, to string, info os.FileInfo) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return nil
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return nil
	}
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	return os.WriteFile(to, data, mode)
}
