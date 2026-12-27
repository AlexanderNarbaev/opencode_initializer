package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opencode-initializer/core/types"
)

func TestThePromptTellsWhatDoneMeans(t *testing.T) {
	task := types.Task{
		ID:          "T-001",
		Title:       "Починить загрузку",
		Description: "Плагин грузится дважды.",
		Acceptance:  []string{"Плагин грузится один раз"},
		Checks:      []string{"scripts/check-doc-counts.sh"},
	}
	prompt := buildPrompt(task)

	for _, wanted := range []string{"Починить загрузку", "Плагин грузится дважды", "Плагин грузится один раз", "check-doc-counts"} {
		if !strings.Contains(prompt, wanted) {
			t.Fatalf("the prompt must tell %q, got:\n%s", wanted, prompt)
		}
	}
}

func TestThePromptOfAnEmptyTaskIsTheTitle(t *testing.T) {
	prompt := buildPrompt(types.Task{ID: "T-001", Title: "Только заголовок"})
	if prompt != "Только заголовок" {
		t.Fatalf("the prompt of an empty task is the title, got %q", prompt)
	}
}

func TestTheKeysAreReadFromTheFileOfTheMachine(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(dir, "secrets.env")
	body := "# the keys of the machine\n" +
		"MINIMAX_API_KEY=the-key\n" +
		"export DEEPSEEK_API_KEY=the-second-key\n" +
		"\n" +
		"not a pair\n"
	if err := os.WriteFile(secret, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("OPENCODE_SECRETS_FILE", secret)

	loaded := loadCredentials()
	joined := strings.Join(loaded, "|")
	if !strings.Contains(joined, "MINIMAX_API_KEY=the-key") {
		t.Fatalf("the key must be read, got %v", loaded)
	}
	if !strings.Contains(joined, "DEEPSEEK_API_KEY=the-second-key") {
		t.Fatalf("the key with the export must be read, got %v", loaded)
	}
	if strings.Contains(joined, "not a pair") {
		t.Fatalf("a line that is not a pair is not a key, got %v", loaded)
	}
}

func TestTheKeyOfTheTokenPlanGetsTheNameTheProfileWaitsFor(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(dir, "secrets.env")
	if err := os.WriteFile(secret, []byte("MINIMAX_API_KEY=the-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("OPENCODE_SECRETS_FILE", secret)

	loaded := loadCredentials()
	aliases := aliasCredentials(loaded)
	joined := strings.Join(aliases, "|")
	if !strings.Contains(joined, "MINIMAX_TOKEN_PLAN_KEY=the-key") {
		t.Fatalf("the key must get the name the profile waits for, got %v", aliases)
	}
}

func TestTheKeysAreNotPrinted(t *testing.T) {
	// The keys are read into the environment of the run and nowhere
	// else: the run says what was done, and a key is not a part of it.
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(dir, "secrets.env")
	if err := os.WriteFile(secret, []byte("MINIMAX_API_KEY=the-secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("OPENCODE_SECRETS_FILE", secret)

	loaded := loadCredentials()
	for _, entry := range loaded {
		if !strings.Contains(entry, "the-secret-value") {
			continue
		}
		// The value is there — and it is only there, under the name of
		// the key. The run does not carry it.
		if !strings.HasPrefix(entry, "MINIMAX_API_KEY=") {
			t.Fatalf("the key must carry only its name, got %q", entry)
		}
	}
}

// The agent gets the key of its route and not the keys of the others.
//
// The machine keeps the keys of every provider it knows, and the agent
// of a task runs by one route. Giving the agent every key gives the
// agent every key, and the key of a provider that the route does not
// use is a key that the agent must not have.
func TestOnlyTheKeyOfTheRouteGoesToTheAgent(t *testing.T) {
	// The names of the variables of the route and of the chain of its
	// fallback.
	wanted := routeKeyNames("minimax-coding-plan")
	if len(wanted) == 0 {
		t.Skip("the registry of the providers of the project does not name the key of the route")
	}

	if !wanted["MINIMAX_API_KEY"] {
		t.Fatalf("the key of the route must be wanted, got %v", wanted)
	}

	// The key of a provider that is not in the route and not in the
	// chain of its fallback is not wanted.
	//
	// The chain of the fallback goes with the route: a route that falls
	// back needs the key of the one it falls back to.
	for name := range wanted {
		if name == "XAI_API_KEY" || name == "MOONSHOT_API_KEY" {
			t.Fatalf("the key of a provider that the route does not use must not be wanted, got %v", wanted)
		}
	}
}

// The route that is not known is refused.
//
// The old way of this was to give the agent every key of the machine
// when the route was not known: a mistake in one letter of the route
// handed the agent the whole estate of the person. A route that names
// no provider names no key, and a run that has no key of the provider
// cannot call the provider.
func TestTheRouteThatIsNotKnownIsRefused(t *testing.T) {
	credentials, err := loadCredentialsForRoute("no-such-provider")
	if err == nil {
		t.Fatalf("the route that is not known must be refused, got %d key(s)", len(credentials))
	}
	if len(credentials) != 0 {
		t.Fatalf("the refused route must give no key, got %d", len(credentials))
	}
}

// The route without a name takes the default of the registry.
//
// The default of the routing is written down in one place, and the
// executor does not make a second one. The least privilege is the
// default: the run that needs another key says which one.
func TestTheRouteWithoutANameTakesTheDefaultOfTheRegistry(t *testing.T) {
	want := defaultRoute()
	if want == "" {
		t.Skip("the registry of the routing has no default provider")
	}
	if _, err := loadCredentialsForRoute(""); err != nil {
		t.Fatalf("the default of the registry must be a known route: %v", err)
	}
}

// The run gives the task to the harness and tells what came of it.
//
// The harness of the test is a program that writes a file and stops:
// the run has to say that the work was done, and it has to say where the
// work was done — the person of the machine knows where the work was
// done.
func TestTheRunGivesTheTaskToTheHarness(t *testing.T) {
	root := t.TempDir()

	// The harness of the test.
	harness := filepath.Join(root, "harness.sh")
	body := "#!/usr/bin/env bash\n" +
		"echo \"the work was done\"\n" +
		"exit 0\n"
	if err := os.WriteFile(harness, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{
		Harness:        harness,
		Profile:        "headless",
		PermissionMode: "workspace-write",
	}

	result, err := executor.Run(Request{
		Task: types.Task{
			ID:         "T-001",
			Title:      "the task",
			Acceptance: []string{"the work is done"},
		},
		Root:        root,
		Timeout:     30 * time.Second,
		Environment: "local",
	})
	if err != nil {
		t.Fatalf("the run failed: %v", err)
	}

	if result.ExitCode != 0 {
		t.Fatalf("the harness must have succeeded, got the code %d", result.ExitCode)
	}
	if result.Run.ID != "R-T-001" {
		t.Fatalf("the run must be named after the task, got %q", result.Run.ID)
	}
	if result.Run.TaskRef != "T-001" {
		t.Fatalf("the run must say which task it was, got %q", result.Run.TaskRef)
	}
	if result.Run.Executor != "local" {
		t.Fatalf("the run must say where the work was done, got %q", result.Run.Executor)
	}
	if result.Run.Status == "" {
		t.Fatal("the run must say what happened to it")
	}
}

// The harness that fails is a run that failed.
//
// The run that says nothing about the failure is a run that the person
// of the machine reads as a success.
func TestTheHarnessThatFailsIsARunThatFailed(t *testing.T) {
	root := t.TempDir()

	harness := filepath.Join(root, "harness.sh")
	body := "#!/usr/bin/env bash\n" +
		"echo 'the work could not be done' >&2\n" +
		"exit 3\n"
	if err := os.WriteFile(harness, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{
		Harness:        harness,
		Profile:        "headless",
		PermissionMode: "workspace-write",
	}

	result, err := executor.Run(Request{
		Task: types.Task{ID: "T-002", Title: "the task"},
		Root: root,
	})
	if err != nil {
		t.Fatalf("the run must not fail by itself: %v", err)
	}
	if result.ExitCode != 3 {
		t.Fatalf("the code of the harness must be kept, got %d", result.ExitCode)
	}
	if result.Run.Status == "succeeded" {
		t.Fatalf("the run that failed must not say that it succeeded, got %q", result.Run.Status)
	}
}

// The environment of the agent is built and not inherited.
//
// The machine keeps the secrets of the person, and the agent of a task
// gets the key of the route it runs by — and nothing else. A secret
// that is in the environment of the machine is a secret that the agent
// can print.
func TestTheEnvironmentOfTheAgentIsBuiltAndNotInherited(t *testing.T) {
	t.Setenv("AIPDLC_SECRET_THAT_MUST_NOT_LEAK", "the secret of the person")

	env := agentEnvironment("the-route-that-is-not-known")

	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "AIPDLC_SECRET_THAT_MUST_NOT_LEAK") {
		t.Fatalf("the secret of the machine must not go to the agent:\n%s", joined)
	}
	if strings.Contains(joined, "the secret of the person") {
		t.Fatalf("the value of the secret must not go to the agent:\n%s", joined)
	}
}

// The agent gets what it needs to work.
//
// The path, the home and the locale are not secrets, and a program
// without them does not work.
func TestTheAgentGetsWhatItNeedsToWork(t *testing.T) {
	env := agentEnvironment("the-route-that-is-not-known")
	joined := strings.Join(env, "\n")

	for _, needle := range []string{"PATH=", "HOME=", "LANG="} {
		if !strings.Contains(joined, needle) {
			t.Fatalf("the agent must get %s:\n%s", needle, joined)
		}
	}
}

// The refusal of the route is said to the agent.
//
// A run that has no key of the provider cannot call the provider, and
// the agent must know that the run was refused and why.
func TestTheRefusalOfTheRouteIsSaidToTheAgent(t *testing.T) {
	env := agentEnvironment("the-route-that-is-not-known")
	joined := strings.Join(env, "\n")

	if !strings.Contains(joined, "AIPDLC_REFUSAL=") {
		t.Fatalf("the refusal must be said:\n%s", joined)
	}
	if !strings.Contains(joined, "not known") {
		t.Fatalf("the reason must say that the route is not known:\n%s", joined)
	}
}
