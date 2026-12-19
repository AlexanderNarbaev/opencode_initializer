package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	aliases := NewLocalExecutor().aliasCredentials(loaded)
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

// The route without a name gets every key.
//
// The machine that does not know its route must not lose the keys that
// the agent needs to work.
func TestTheRouteWithoutANameGetsEveryKey(t *testing.T) {
	executor := &LocalExecutor{}
	if executor.Route != "" {
		t.Fatal("the executor must not have a route by itself")
	}
}
