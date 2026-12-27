package forge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The command of the forge opens the pull request.
//
// The placeholders of the command are filled in with the work: the title
// of the pull request, the file of the body, the branch and the base.
func TestTheCommandOfTheForgeOpensThePullRequest(t *testing.T) {
	root := t.TempDir()
	body := filepath.Join(root, "body.md")
	if err := os.WriteFile(body, []byte("the body"), 0o644); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(root, "opened")
	script := filepath.Join(root, "forge.sh")
	if err := os.WriteFile(script,
		[]byte("#!/usr/bin/env bash\necho \"$@\" > \""+mark+"\"\necho https://forge.example/pull/1\n"),
		0o755); err != nil {
		t.Fatal(err)
	}

	result := Open(Request{
		Forge: types.Forge{
			ID: "FG-TEST", Name: "The forge of the test", Protocol: "command",
			Command: script + " {title} {body} {base} {branch}",
			Enabled: true,
		},
		PullRequest: types.PullRequest{
			ID: "PR-T-001", Title: "The report of the week",
			Branch: "aipdlc/T-001", Base: "main",
		},
		BodyPath: body,
		Root:     root,
	})
	if result.Error != nil {
		t.Fatalf("the forge must open the pull request: %v", result.Error)
	}
	if !result.Opened {
		t.Fatal("the pull request must be opened")
	}
	if result.URL != "https://forge.example/pull/1" {
		t.Fatalf("the address of the pull request must be read, got %q", result.URL)
	}

	// The command got the work.
	raw, err := os.ReadFile(mark)
	if err != nil {
		t.Fatal(err)
	}
	given := string(raw)
	for _, needle := range []string{"The report of the week", "body.md", "main", "aipdlc/T-001"} {
		if !strings.Contains(given, needle) {
			t.Fatalf("the command must get %q, got %q", needle, given)
		}
	}
}

// The title of the pull request is the words of the person, and the
// words carry everything a shell carries.
//
// A title with a quote in it must not break the command of the forge.
func TestTheTitleWithAQuoteDoesNotBreakTheCommand(t *testing.T) {
	root := t.TempDir()
	mark := filepath.Join(root, "opened")
	script := filepath.Join(root, "forge.sh")
	if err := os.WriteFile(script,
		[]byte("#!/usr/bin/env bash\necho \"$1\" > \""+mark+"\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	result := Open(Request{
		Forge: types.Forge{
			ID: "FG-TEST", Name: "The forge", Protocol: "command",
			Command: script + " {title}", Enabled: true,
		},
		PullRequest: types.PullRequest{
			ID: "PR-T-002", Title: "The report of the 'week'", Base: "main",
		},
		Root: root,
	})
	if result.Error != nil {
		t.Fatalf("the forge must open the pull request: %v", result.Error)
	}

	raw, err := os.ReadFile(mark)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "The report of the 'week'") {
		t.Fatalf("the title must reach the command whole, got %q", string(raw))
	}
}

// The forge that is not there is not a failure of the work.
//
// The work is made and the pull request is printed, and the person of
// the machine opens it by hand.
func TestTheForgeThatIsNotThereIsNotAFailure(t *testing.T) {
	root := t.TempDir()

	registry, err := Read(root)
	if err != nil {
		t.Fatalf("the registry of the forges must be read: %v", err)
	}
	if registry != nil {
		t.Fatal("the registry of the forges must be nothing when the file is not there")
	}
	if _, found := Enabled(registry); found {
		t.Fatal("there must be no forge when the file is not there")
	}
}

// The first forge that is enabled is the forge of the organization.
//
// A forge that is disabled is not a problem of the machine: it is a
// choice of the organization.
func TestTheFirstEnabledForgeIsTheForgeOfTheOrganization(t *testing.T) {
	registry := &types.Forges{
		Version: "1.0.0",
		Forges: []types.Forge{
			{ID: "FG-OFF", Name: "The disabled one", Protocol: "command", Enabled: false},
			{ID: "FG-ON", Name: "The enabled one", Protocol: "command", Enabled: true},
		},
	}

	found, ok := Enabled(registry)
	if !ok {
		t.Fatal("the forge of the organization must be found")
	}
	if found.ID != "FG-ON" {
		t.Fatalf("the enabled forge must be the one, got %q", found.ID)
	}
}

// The registry of the forges is read from the data of the project.
//
// The registry is a data file of the project: the organization writes it,
// and the system reads it.
func TestTheRegistryOfTheForgesIsRead(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"version":"1.0.0","forges":[{"id":"FG-GITHUB","name":"GitHub","protocol":"command","command":"gh pr create","enabled":true}]}`
	if err := os.WriteFile(filepath.Join(dir, "forges.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	registry, err := Read(root)
	if err != nil {
		t.Fatalf("the registry must be read: %v", err)
	}
	if registry == nil || len(registry.Forges) != 1 {
		t.Fatalf("the registry must hold the forge, got %v", registry)
	}
	if registry.Forges[0].Command != "gh pr create" {
		t.Fatalf("the command of the forge must be read, got %q", registry.Forges[0].Command)
	}
}
