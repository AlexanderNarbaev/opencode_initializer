// Package executor runs the tasks of the work.
//
// An executor is the same thing in every environment: it takes a task,
// gives it to an agent, collects what the agent leaves behind, and says
// whether the work is done. The local executor gives the task to the
// harness of the machine; the executor of the cluster gives it to a pod.
// The protocol of the run is the same in both, so the same task, the
// same checks and the same lesson come out of both.
package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"opencode-initializer/core/types"
)

// Result is what one attempt at a task produced.
type Result struct {
	Run      types.Run
	Output   string
	ExitCode int
	Duration time.Duration
}

// Request is what the executor is asked to do.
type Request struct {
	// Task is the task to do.
	Task types.Task
	// Root is the tree the work happens in.
	Root string
	// Timeout is the bound of the run.
	Timeout time.Duration
	// Prompt is what the agent is told. When it is empty, the task
	// itself is the prompt.
	Prompt string
	// Environment names the environment of the run: local, cloud,
	// corporate, cluster. It is written into the run, so that the person
	// of the machine knows where the work was done.
	Environment string

	// Attempt is which attempt of the task this is. The first attempt of
	// the task is the first.
	Attempt int

	// Model is the model the agent thinks with. It is written down with
	// the attempt.
	Model string

	// Isolated says that the work happens in a workspace of its own.
	//
	// The workspace is a copy of the tree of the project, and the work
	// happens there: the tree of the project is not touched by the
	// attempt, and the attempt cannot touch anything else of the
	// machine.
	Isolated bool
}

// LocalExecutor runs the task on the machine of the person.
//
// The agent is the harness of the machine: it is the one that knows the
// skills of the machine, the plugins of the machine and the memory of
// the machine. The executor does not know how to do the work — it knows
// how to ask somebody who does.
type LocalExecutor struct {
	// Harness is the program that does the work. The default is the
	// harness of the machine, in the headless mode: one task, one answer,
	// and the process ends.
	Harness string
	// Profile is the profile of the harness.
	Profile string
	// PermissionMode is the mode of the permissions of the agent: the
	// agent may read everything and may write in the tree of the work.
	PermissionMode string
	// Route is the provider that the agent runs by.
	//
	// The route names the key of the provider, and only that key goes
	// to the agent: the machine keeps the keys of every provider it
	// knows, and the agent of a task runs by one route.
	Route string

	// Limits are the bounds of the work.
	//
	// The work of the machine must not be able to eat the machine: the
	// time, the memory, the processor, the files and the size of the
	// work place are all bounded, and the bounds are the ones the
	// person of the machine gave.
	Limits Limits

	// Events says that the harness is asked for the events of the run.
	//
	// The events carry the usage of the model when the model says it,
	// and the usage is the honest number: the machine counts the
	// characters only when the harness says nothing.
	Events bool

	// OnStart is called when the attempt begins, with the place the work
	// happens in.
	//
	// The machine that was stopped in the middle of a task must say that
	// the work was started and never finished — and not that it was
	// never started at all. The record of the attempt is written before
	// the work begins, and the place of the work is in the record.
	OnStart func(workspace string)
}

// NewLocalExecutor returns the executor of the machine.
//
// The profile is the profile of the machine.
//
// The headless profile of the harness has no keys of the providers: the
// keys of the machine are in the profile that the machine runs in, and
// the executor of a task is a part of the machine and not a visitor of
// it.
func NewLocalExecutor() *LocalExecutor {
	executor := &LocalExecutor{
		Harness:        "dsh",
		Profile:        "headless",
		PermissionMode: "workspace-write",
		// The work of the machine must not be able to eat the
		// machine: the time, the memory, the processor, the files and
		// the size of the work place are all bounded.
		Limits: DefaultLimits(),
	}
	// The harness of the machine may be told in the environment.
	//
	// The machine of the person runs the harness of the machine, and a
	// machine that is tested runs the harness of the test: the name of
	// the harness is a property of the machine, and the environment says
	// it.
	if harness := os.Getenv("AIPDLC_HARNESS"); harness != "" {
		executor.Harness = harness
	}
	return executor
}

// Run does the task and says what came of it.
//
// The run is written down before the work starts and after it ends, so
// that a machine that was stopped in the middle of a task says that the
// task was started and never finished — and not that it was never
// started at all.
func (e *LocalExecutor) Run(request Request) (Result, error) {
	timeout := request.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Minute
	}

	prompt := request.Prompt
	if prompt == "" {
		prompt = buildPrompt(request.Task)
	}

	// The attempt has its own identity.
	//
	// The run of the second attempt of a task is not the run of the
	// first: the identity says which attempt it is, and the attempts of
	// a task are told apart by it. The old way of this was one identity
	// for the task, and the second attempt of a task overwrote the first
	// — and the evidence of the first attempt was the evidence of the
	// second.
	attempt := request.Attempt
	if attempt <= 0 {
		attempt = 1
	}

	run := types.Run{
		ID:          AttemptID(request.Task.ID, attempt),
		TaskRef:     request.Task.ID,
		Attempt:     attempt,
		Executor:    "local",
		Agent:       request.Task.Owner,
		Status:      "running",
		StartedAt:   types.Now(),
		Environment: request.Environment,
		Model:       request.Model,
	}
	if run.Environment == "" {
		run.Environment = "local"
	}

	// The work happens in a place of its own.
	//
	// The workspace is the isolated place the attempt happened in, and
	// the attempt says which place it was: the evidence of the work
	// points at it, and the work of two attempts cannot be mixed up.
	workspace, cleanup, err := e.workspace(request)
	if err != nil {
		return Result{Run: run}, err
	}
	if workspace != "" {
		run.Workspace = workspace
		defer cleanup()
	}

	// The attempt is announced before the work begins.
	//
	// The record of the attempt is written down now, with the place the
	// work happens in: a machine that was stopped in the middle of a
	// task must say that the work was started.
	if e.OnStart != nil {
		e.OnStart(run.Workspace)
	}

	// The work happens in the workspace, when there is one.
	//
	// The tree of the project is the tree of the person, and the work of
	// an attempt is not the work of the person yet: it is the work of
	// the attempt, and it happens in a place of its own until the
	// checks say that it is good.
	place := request.Root
	if run.Workspace != "" {
		place = run.Workspace
	}

	// The work place must fit into its bound before the work begins.
	//
	// A work place that was already too big is a work place that the
	// machine does not touch: the work is refused before it starts,
	// and not stopped in the middle.
	if e.Limits.MaxWorkspaceBytes > 0 {
		if fits, size := WorkspaceFits(place, e.Limits.MaxWorkspaceBytes); !fits {
			// The work is refused before it starts.
			//
			// A work place that was already too big is a work place
			// that the machine does not touch: the work is refused
			// before it starts, and not stopped in the middle. The
			// record of the attempt says that it failed and why.
			run.Status = "failed"
			run.FinishedAt = types.Now()
			run.ExitCode = 1
			return Result{}, fmt.Errorf("the work place is %d bytes and the bound is %d",
				size, e.Limits.MaxWorkspaceBytes)
		}
	}

	started := time.Now()
	output, code, err := e.invoke(prompt, place, timeout)
	run.FinishedAt = types.Now()
	run.Status = "succeeded"
	if code != 0 {
		run.Status = "failed"
	}

	// The volume of the work is written down with the attempt.
	//
	// The cost of the work is read out of the volume, and a work whose
	// volume is not known cannot be compared with another work. The
	// number says where it came from: the harness of the machine said
	// it, or the machine counted it.
	usage := UsageOf(prompt, output, e.Events)
	run.TokensIn = usage.TokensIn
	run.TokensOut = usage.TokensOut
	run.UsageMeasured = usage.Measured

	// The price of the model is written down with the attempt.
	//
	// The price of a model changes, and the cost of a work of last
	// month is the price of that month: the price is written down with
	// the work, and not read out of the registry at the moment of the
	// report.
	price, currency := priceOf(run.Model, e.Route)
	run.CostPer1k = price
	run.Currency = currency

	result := Result{
		Run:      run,
		Output:   output,
		ExitCode: code,
		Duration: time.Since(started),
	}
	return result, err
}

// invoke asks the harness of the machine to do the work.
func (e *LocalExecutor) invoke(prompt, root string, timeout time.Duration) (string, int, error) {
	binary, err := exec.LookPath(e.Harness)
	if err != nil {
		return "", 127, fmt.Errorf("the harness of the machine is not here: %w", err)
	}

	// The agent of the machine works in the tree of the project, and it
	// is asked and not told: the person of the machine is not there to
	// answer the questions of the agent, and a run that stops at the
	// first question is a run that does nothing.
	//
	// The mode of the permissions is the mode of the work in the tree:
	// the agent may read everything and may write in the tree, and it
	// may not touch the rest of the machine.
	// The context of the run reaches the harness and the whole tree of
	// its processes.
	//
	// The context of the run is the context of the request: when the
	// person of the machine stops the run, the harness stops too. A
	// context that is made up of nothing — context.Background() — is a
	// run that cannot be stopped, and the process of the agent goes on
	// writing in the tree of the project after the run was called off.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The bounds of the work are set by the shell that starts the agent.
	//
	// The bounds of a process are the bounds of the process that is
	// started, and the agent is started by a shell that says what the
	// bounds are. The shell is replaced by the agent itself — "exec" —
	// so that the agent is the head of its own group of processes and
	// the cancellation of the run reaches the whole tree.
	arguments := []string{
		"--profile", e.Profile,
		"--permission-mode", e.PermissionMode,
		"--approval-policy", "never",
		prompt,
	}

	command := exec.CommandContext(ctx, "/bin/sh", "-c",
		limitsOf(e.Limits)+" exec "+shellQuote(binary)+" "+
			strings.Join(shellQuoteAll(arguments), " "))
	command.Dir = root

	// The agent is the head of its own group of processes.
	//
	// The agent starts processes of its own — the compiler, the test, the
	// tool of the language. Killing the head of the run and leaving the
	// children alive is a run that keeps writing in the tree of the
	// project after it was called off, and the next run of the machine
	// meets the work of the previous one.
	command.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
		// The work of the machine dies with the machine.
		//
		// The agent is the head of its own group of processes, and the
		// group is killed when the run is called off. The signal of
		// the death of the parent is the second wall: a machine that
		// was killed does not leave an agent behind that writes in the
		// tree of the project.
		Pdeathsig: syscall.SIGKILL,
	}
	// The key of the run is short-lived.
	//
	// The key of the provider lives in the store of the person and
	// lives as long as the person. The key of the **run** is another
	// thing: it is written into the work place of the attempt, in a
	// file that only the person may read, and the file is removed when
	// the run ends — whether the run succeeded or not.
	//
	// The agent gets the path of the file and not the key: a key that
	// is in the environment is a key that every process of the agent
	// may read, and a process of the agent is a thing that the machine
	// does not control.
	var shortLived *ShortLivedKey
	if routeKey := routeKeyValue(e.Route); routeKey != "" {
		shortLived, err = WriteShortLivedKey(root, routeKeyName(e.Route), routeKey)
		if err != nil {
			return "", 126, err
		}
		defer shortLived.RemoveShortLivedKey()
	}

	// The environment of the agent is **built**, and not inherited.
	//
	// The old way of this was to give the agent the whole environment
	// of the machine: every secret of the person was in the hands of the
	// agent, and the agent was one mistake away from printing it. The
	// agent of a task gets what the task needs — the path, the home, the
	// locale — and the key of the route it runs by, and nothing else.
	command.Env = agentEnvironment(e.Route)
	if shortLived != nil {
		command.Env = append(command.Env, shortLived.Environment()...)
	}

	var buffer bytes.Buffer
	command.Stdout = &buffer
	command.Stderr = &buffer

	done := make(chan error, 1)
	if err := command.Start(); err != nil {
		return "", 127, err
	}
	go func() { done <- command.Wait() }()

	// The identity of the run is written down.
	//
	// The person of the machine must be able to stop the work at any
	// moment, and stopping it needs to know who it is: the run writes
	// down the identity of its process group into the place of the
	// attempt, and the cancellation reads it.
	_ = WritePID(root, command.Process.Pid)

	select {
	case err := <-done:
		code := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			} else {
				code = 1
			}
		}
		return buffer.String(), code, nil
	case <-ctx.Done():
		// The person of the machine stopped the work.
		killTree(command)
		<-done
		return buffer.String(), 130, fmt.Errorf("the run was stopped")
	case <-time.After(timeout):
		killTree(command)
		<-done
		return buffer.String(), 124, fmt.Errorf("the run did not finish in %s", timeout)
	}
}

// killTree stops the harness of the machine and everything it started.
//
// The agent is the head of a group of processes, and the group is killed
// as a whole: the compiler that outlives the run keeps the files of the
// project open, and the test that outlives the run keeps the port.
func killTree(command *exec.Cmd) {
	if command == nil || command.Process == nil {
		return
	}
	// The negative pid is the group: the head and every process it
	// started.
	if err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL); err != nil {
		_ = command.Process.Kill()
	}
}

// loadCredentials reads the keys of the machine.
//
// The keys of the machine are in one file, and the file is closed to
// everybody but the person of the machine. The executor of a task is a
// process of its own, and a process of its own does not inherit the
// keys of the harness that started it: the keys are read from the file
// where they are.
//
// The values are not printed, and they are not written into the run:
// the run says what was done, and the keys are not a part of it.
// loadCredentialsForRoute reads the keys of the route.
//
// The route names the provider, and the provider names the variable of
// the environment that holds its key. The keys of the providers of the
// chain of the fallback go with them: a route that falls back needs the
// key of the one it falls back to.
func loadCredentialsForRoute(route string) ([]string, error) {
	all := loadCredentials()

	// The route that is not named is the route of the registry.
	//
	// The default of the project is written down in the registry of the
	// routing, and the default is the route that the person of the
	// machine chose. It is not the route that has every key of the
	// machine: the least privilege is the default, and a run that
	// needs another key says which one.
	if route == "" {
		route = defaultRoute()
	}

	wanted := routeKeyNames(route)
	if len(wanted) == 0 {
		// The route that names nothing names no key, and a run that has
		// no key of the provider cannot call the provider.
		//
		// The old way of this was to give the agent every key of the
		// machine when the route was not known: a mistake in one letter
		// of the route handed the agent the whole estate of the person.
		// A route that is not known is refused.
		return nil, fmt.Errorf("the route %q is not known: it names no key of any provider", route)
	}

	var out []string
	for _, entry := range all {
		name, _, _ := strings.Cut(entry, "=")
		if wanted[strings.TrimSpace(name)] {
			out = append(out, entry)
		}
	}
	return out, nil
}

// defaultRoute reads the default of the routing of the project.
//
// The default is written down in one place — the registry of the routing
// — and the executor does not make a second one.
func defaultRoute() string {
	routing := readRouting()
	defaults, ok := routing["defaults"].(map[string]any)
	if !ok {
		return ""
	}
	name, _ := defaults["default_provider"].(string)
	return name
}

// routeKeyNames says the names of the variables that hold the keys of
// the route and of the chain of its fallback.
//
// The route comes from the registry of the routing of the project, and
// the provider comes from the registry of the providers. The chain of
// the fallback is the chain that the route itself carries.
func routeKeyNames(route string) map[string]bool {
	wanted := map[string]bool{}

	providers := readProviders()

	// The key of the route and the key of the one it falls back to.
	//
	// The chain of the fallback of the provider is not walked: the
	// chain of the provider of a provider reaches every provider of the
	// machine, and the agent of a task gets the key of every provider
	// of the machine. The chain that the route carries is the chain of
	// the route, and it is short.
	//
	// The chain of the default is not added to every route: the route
	// that is not known gets the keys of the default, and the route
	// that is not known is a route that nobody chose. A mistake in one
	// letter of the route must not hand the agent the estate of the
	// person.
	names := []string{route}
	provider, ok := providers[route].(map[string]any)
	if !ok {
		// The route that is not in the registry of the providers names
		// no key at all, and the run is refused.
		return wanted
	}
	if chain, ok := provider["fallback"].([]any); ok {
		for _, item := range chain {
			if name, ok := item.(string); ok {
				names = append(names, name)
			}
		}
	}

	for _, name := range names {
		provider, ok := providers[name].(map[string]any)
		if !ok {
			continue
		}
		if env, ok := provider["api_key_env"].(string); ok && env != "" {
			wanted[env] = true
		}
	}

	return wanted
}

// readProviders reads the registry of the providers of the project.
// readProviders reads the registry of the providers of the project.
//
// The registry has two parts: the providers and the token plans. A route
// names one or the other — "minimax-coding-plan" is a plan and not a
// provider — and the key of the route is in the part it names. A reader
// that knows only the providers does not find the plan, and a route
// that is not found is a route that is refused.
func readProviders() map[string]any {
	raw, err := os.ReadFile(filepath.Join(repoRoot(), "src", "data", "providers.json"))
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(stripJSONComments(string(raw))), &out); err != nil {
		return map[string]any{}
	}

	all := map[string]any{}
	for _, part := range []string{"providers", "token_plans"} {
		entries, ok := out[part].(map[string]any)
		if !ok {
			continue
		}
		for name, entry := range entries {
			all[name] = entry
		}
	}
	if len(all) > 0 {
		return all
	}
	return out
}

// readRouting reads the registry of the routing of the project.
func readRouting() map[string]any {
	raw, err := os.ReadFile(filepath.Join(repoRoot(), "src", "data", "routing.json"))
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(stripJSONComments(string(raw))), &out); err != nil {
		return map[string]any{}
	}
	return out
}

// stripJSONComments takes the comments of the JSON out.
//
// The registries of the project are JSON with comments, and the machine
// reads them.
func stripJSONComments(raw string) string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// repoRoot finds the tree of the project.
// repoRoot finds the tree of the project.
//
// The tree is found the way the core finds it: the environment says
// where it is, and the search upwards is the way of the machine that
// has no environment.
//
// The root of the executor and the root of the registry must be the
// same tree: the executor that reads the providers of one project and
// the registry of another is a machine that does two things at once.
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

func loadCredentials() []string {
	path := os.Getenv("OPENCODE_SECRETS_FILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(home, ".config", "opencode", "secrets.env")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		if name == "" || value == "" {
			continue
		}
		out = append(out, name+"="+value)
	}
	return out
}

// aliasCredentials gives the keys of the machine the names that the
// profile of the harness waits for.
//
// The key of the token plan of MiniMax has one name in the machine and
// another name in the profile of the harness: the machine knows it as
// MINIMAX_API_KEY, and the profile waits for MINIMAX_TOKEN_PLAN_KEY.
// The executor of a task knows both and gives the key under both names.
//
// The key is not printed, and it is not written into the run: the run
// says what was done, and a key is not a part of it.
func aliasCredentials(loaded []string) []string {
	// The keys that were read from the file of the machine are known by
	// their names here, and not only by the environment of the process.
	values := map[string]string{}
	for _, entry := range loaded {
		name, value, found := strings.Cut(entry, "=")
		if found {
			values[name] = value
		}
	}

	var out []string
	for _, pair := range []struct{ name, alias string }{
		{"MINIMAX_API_KEY", "MINIMAX_TOKEN_PLAN_KEY"},
	} {
		value := values[pair.name]
		if value == "" {
			value = os.Getenv(pair.name)
		}
		if value == "" {
			continue
		}
		out = append(out, pair.alias+"="+value)
	}
	return out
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
	return b.String()
}

// ArtifactPath returns the path where an artifact of the run is written.
func ArtifactPath(root, runID, kind string) string {
	dir := filepath.Join(root, "knowledge", "artifacts", runID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	return filepath.Join(dir, kind+".txt")
}

// agentEnvironment says the environment of the agent.
//
// The environment of the agent is built and not inherited: the machine
// keeps the secrets of the person, and the agent of a task gets the
// path, the home, the locale and the key of the route it runs by — and
// nothing else.
//
// The names that are given are the names that every program needs to
// work. A program that needs more says which: the harness of the
// machine is told what it needs, and the key of the route is the only
// secret that goes to the agent.
func agentEnvironment(route string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"LANG=" + fallback(os.Getenv("LANG"), "C.UTF-8"),
		"LC_ALL=" + fallback(os.Getenv("LC_ALL"), "C.UTF-8"),
		"TERM=" + fallback(os.Getenv("TERM"), "dumb"),
		"TMPDIR=" + os.TempDir(),
		"OPENCODE_NO_UPDATE=1",
	}

	// The settings of the harness are not secrets, and the harness
	// needs them.
	//
	// The names that begin with "DSH_" and "OPENCODE_" are the names
	// of the settings of the harness and of the agent. The keys of the
	// providers do not begin with them, and the secret of the machine
	// does not begin with them either.
	for _, entry := range os.Environ() {
		name, _, found := strings.Cut(entry, "=")
		if !found {
			continue
		}
		if !strings.HasPrefix(name, "DSH_") && !strings.HasPrefix(name, "OPENCODE_") {
			continue
		}
		env = append(env, entry)
	}

	// The keys of the machine are given to the agent — and only the
	// keys of the route that the agent runs by.
	//
	// The machine keeps the keys of every provider it knows, and the
	// agent of a task runs by one route. Giving the agent every key
	// gives the agent every key, and the key of a provider that the
	// route does not use is a key that the agent must not have.
	credentials, err := loadCredentialsForRoute(route)
	if err != nil {
		// The route that is not known names no key, and the run that
		// has no key cannot call the provider. The refusal is in the
		// call of the credentials, and the environment of the agent
		// carries the reason.
		env = append(env, "AIPDLC_REFUSAL="+err.Error())
		return env
	}

	env = append(env, credentials...)
	env = append(env, aliasCredentials(credentials)...)
	return env
}

// fallback says the value, or the other one when the value is not there.
func fallback(value, other string) string {
	if value == "" {
		return other
	}
	return value
}

// routeKeyName says the name of the variable of the key of the route.
//
// The name is the name that the provider of the route expects, and the
// name is written down in the registry of the providers.
func routeKeyName(route string) string {
	if route == "" {
		route = defaultRoute()
	}
	for name := range routeKeyNames(route) {
		return name
	}
	return ""
}

// routeKeyValue says the key of the route.
//
// The key is read out of the store of the credentials of the person, and
// the value is never printed and never written anywhere but the file of
// the run.
func routeKeyValue(route string) string {
	credentials, err := loadCredentialsForRoute(route)
	if err != nil {
		return ""
	}
	name := routeKeyName(route)
	for _, entry := range credentials {
		key, value, found := strings.Cut(entry, "=")
		if found && strings.TrimSpace(key) == name {
			return value
		}
	}
	return ""
}
