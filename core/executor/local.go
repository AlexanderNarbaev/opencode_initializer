// Package executor runs tasks and checks in private Linux sandboxes.
package executor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

type Result struct {
	Run      types.Run
	Output   string
	ExitCode int
	Duration time.Duration
}

type Request struct {
	MaxInputBytes int
	Task          types.Task
	Root          string
	Timeout       time.Duration
	Prompt        string
	PolicyRoot    string
	ClusterRules  string
	Environment   string
	Attempt       int
	Model         string
	// Retained for callers of the old API. All attempts are now isolated.
	Isolated bool
	// Network enables a single brokered provider session. It never enables host networking.
	Network    bool
	MaxCostUSD float64
}

type LocalExecutor struct {
	Harness        string
	Profile        string
	PermissionMode string
	Route          string
	// Broker must be a trusted absolute executable configured outside the task.
	Broker  string
	Limits  Limits
	Events  bool
	OnStart func(workspace string)
	// BeforeStart can veto execution, e.g. if the run could not be recorded.
	BeforeStart func(workspace string) error
}

func NewLocalExecutor() *LocalExecutor {
	e := &LocalExecutor{
		Harness: "dsh", Profile: "headless", PermissionMode: "workspace-write",
		Limits: DefaultLimits(),
	}
	if harness := os.Getenv("AIPDLC_HARNESS"); harness != "" {
		e.Harness = harness
	}
	return e
}

func (e *LocalExecutor) Run(request Request) (Result, error) {
	return e.RunContext(context.Background(), request)
}

// RunContext records a terminal result on every path, including a refusal before exec.
func (e *LocalExecutor) RunContext(parent context.Context, request Request) (result Result, err error) {
	started := time.Now()
	attempt := max(1, request.Attempt)
	result.ExitCode = 126
	run := &result.Run
	*run = types.Run{
		ID: AttemptID(request.Task.ID, attempt), TaskRef: request.Task.ID, Attempt: attempt,
		Executor: "local", Agent: request.Task.Owner, Status: "running",
		StartedAt: types.Now(), Environment: request.Environment, Model: request.Model,
	}
	if run.Environment == "" {
		run.Environment = "local"
	}
	defer func() {
		run.Status = "failed"
		switch {
		case errors.Is(err, context.Canceled):
			run.Status, result.ExitCode = "cancelled", 130
		case errors.Is(err, context.DeadlineExceeded):
			result.ExitCode = 124
		case err != nil && result.ExitCode == 0:
			result.ExitCode = 126
		case err == nil && result.ExitCode == 0:
			run.Status = "succeeded"
		}
		run.FinishedAt = types.Now()
		run.ExitCode = result.ExitCode
		result.Duration = time.Since(started)
	}()

	limits := e.Limits.effective()
	if request.Timeout > 0 {
		limits.Timeout = min(limits.Timeout, request.Timeout)
	}
	if request.Network {
		limits.Timeout = min(limits.Timeout, sessionTTL)
	}
	ctx, cancel := context.WithTimeout(parent, limits.Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	run.Workspace, err = newWorkspace(request)
	if err != nil {
		return result, err
	}
	pending := filepath.Join(run.Workspace, ".aipdlc-pending")
	if err := writePrivate(run.Workspace, ".aipdlc-pending", nil); err != nil {
		return result, err
	}
	stop, err := listenForCancel(run.Workspace, cancel)
	if err != nil {
		return result, err
	}
	defer stop()
	if e.BeforeStart != nil {
		if err := e.BeforeStart(run.Workspace); err != nil {
			return result, err
		}
	}
	if e.OnStart != nil {
		e.OnStart(run.Workspace)
	}

	binary, err := exec.LookPath(e.Harness)
	if err != nil {
		result.ExitCode = 127
		return result, fmt.Errorf("harness unavailable: %w", err)
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		return result, err
	}
	if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
		return result, errors.New("the harness must be a regular executable file")
	}

	trace, err := PrepareContext(request, *run)
	if err != nil {
		return result, err
	}
	argv := []string{"/run/harness", "--profile", e.Profile, "--permission-mode", e.PermissionMode, "--approval-policy", "never"}
	if request.Model != "" {
		argv = append(argv, "--model", request.Model)
	}

	box := sandbox{
		limits: limits, source: request.Root, workspace: run.Workspace, harness: binary,
		env: []string{"AIPDLC_ROUTE=" + e.Route, "AIPDLC_MODEL=" + request.Model},
	}
	if request.Network {
		session, err := e.startSession(ctx, request, run.ID)
		if err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			return result, err
		}
		defer session.close()
		ctx = session.ctx
		box.socket = session.socket
		box.env = append(box.env, "AIPDLC_PROVIDER_SOCKET=/run/provider.sock",
			fmt.Sprintf("AIPDLC_MAX_COST_USD=%g", request.MaxCostUSD))
	}
	for i := range trace.Steps {
		step := &trace.Steps[i]
		box.outputDir = run.Workspace
		if i < len(trace.Steps)-1 {
			next, err := newWorkspace(request)
			if err != nil {
				return result, err
			}
			defer os.RemoveAll(next)
			box.outputDir = next
		}
		startedStep := time.Now()
		output, code, stepErr := box.run(ctx, append(argv, step.Prompt))
		result.Output, result.ExitCode, err = string(output), code, stepErr
		RecordStep(run, step, startedStep, code, result.Output, e.Events)
		if err != nil || code != 0 {
			trace.Steps = trace.Steps[:i+1]
			break
		}
		box.source = box.outputDir
		box.continuation = true
	}
	root := request.PolicyRoot
	if root == "" {
		root = request.Root
	}
	var saveErr error
	run.ContextDigest, saveErr = trace.Save(root)
	if saveErr != nil {
		return result, errors.Join(err, saveErr)
	}
	if err == nil && result.ExitCode == 0 {
		err = os.Remove(pending)
	}
	run.CostPer1k, run.Currency = priceOf(run.Model, e.Route)
	return result, err
}

func repoRoot() string {
	if root := os.Getenv("AIPDLC_ROOT"); root != "" {
		return root
	}
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "src", "data", "providers.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "."
}

// buildPrompt says to the agent what the task is.
//
// The task is told in the words of the person, and the acceptance of the
// task is told with it: the agent has to know what "done" means before
// it starts, and not after.
func buildPrompt(task types.Task) string {
	var b strings.Builder
	b.WriteString(task.Title)
	if task.Description != "" {
		b.WriteString("\n\n")
		b.WriteString(task.Description)
	}
	if len(task.Acceptance) > 0 {
		b.WriteString("\n\nThe work is done when:")
		for _, item := range task.Acceptance {
			b.WriteString("\n- ")
			b.WriteString(item)
		}
	}
	if len(task.Checks) > 0 {
		b.WriteString("\n\nThe work is verified by:")
		for _, item := range task.Checks {
			b.WriteString("\n- ")
			b.WriteString(item)
		}
	}
	for _, criterion := range task.Criteria {
		b.WriteString("\n\n" + criterion.ID + "\n" + criterion.Text + "\n" + criterion.Check + "\n" + criterion.Expected)
	}
	return b.String()
}

// ArtifactPath returns the path where an artifact of the run is written.
func ArtifactPath(root, runID, kind string) string {
	for _, name := range []string{runID, kind} {
		if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name {
			return ""
		}
	}
	tree, err := openTree(root)
	if err != nil {
		return ""
	}
	defer tree.Close()
	file := filepath.Join("knowledge", "artifacts", runID, kind+".txt")
	if validateTarget(tree, file) != nil || tree.MkdirAll(filepath.Dir(file), 0755) != nil {
		return ""
	}
	return filepath.Join(root, file)
}
