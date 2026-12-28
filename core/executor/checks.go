package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type knowledgeKey struct{}
type snapshotKey struct{}
type checkSnapshot struct{ root, project, dir string }

// WithKnowledge selects the authoritative project history for the checker.
// The agent never gets access to this directory.
func WithKnowledge(ctx context.Context, projectRoot string) context.Context {
	return context.WithValue(ctx, knowledgeKey{}, projectRoot)
}

// PrepareChecks makes a filtered snapshot once for all checks of this verdict.
func PrepareChecks(ctx context.Context, root string) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return ctx, nil, err
	}
	project, _ := ctx.Value(knowledgeKey{}).(string)
	if project == "" {
		project = root
	}
	dir, cleanup, err := (&LocalExecutor{}).workspaceContext(ctx, Request{Root: root})
	if err != nil {
		return ctx, nil, err
	}
	path := filepath.Join(project, "knowledge")
	if info, err := os.Lstat(path); err == nil {
		if !info.IsDir() {
			cleanup()
			return ctx, nil, errors.New("invalid knowledge directory")
		}
		if err := copyTreeContext(ctx, path, filepath.Join(dir, "knowledge"), DefaultLimits().MaxWorkspaceBytes); err != nil {
			cleanup()
			return ctx, nil, err
		}
	} else if !os.IsNotExist(err) {
		cleanup()
		return ctx, nil, err
	}
	return context.WithValue(ctx, snapshotKey{}, checkSnapshot{root, project, dir}), cleanup, nil
}

// RunCheck runs a project-relative Bash script in a read-only offline sandbox.
func RunCheck(ctx context.Context, root, script string, args ...string) ([]byte, error) {
	if !filepath.IsLocal(script) || filepath.Clean(script) != script || script == "." {
		return nil, errors.New("check must be a project-relative file")
	}
	limits := DefaultLimits()
	ctx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	view, ok := ctx.Value(snapshotKey{}).(checkSnapshot)
	if !ok {
		prepared, cleanup, err := PrepareChecks(ctx, root)
		if err != nil {
			return nil, err
		}
		defer cleanup()
		view = prepared.Value(snapshotKey{}).(checkSnapshot)
	}
	project, _ := ctx.Value(knowledgeKey{}).(string)
	if view.root != root || (project != "" && view.project != project) {
		return nil, errors.New("check snapshot belongs to a different project")
	}
	info, err := os.Lstat(filepath.Join(view.dir, script))
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("check unavailable in sandbox: %q", script)
	}
	box := sandbox{limits: limits, source: view.dir, env: []string{"AIPDLC_CHECK=1"}}
	output, code, err := box.run(ctx, append([]string{"/bin/bash", "--", "/work/" + script}, args...))
	if err == nil && code != 0 {
		err = fmt.Errorf("check exited with status %d", code)
	}
	return output, err
}
