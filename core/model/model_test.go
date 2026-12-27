package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tree of the test with the routing and the providers.
func treeOf(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	routing := `{
  "version": "1.1.0",
  "defaults": {"default_provider": "the-default"},
  "complexity_rules": {
    "simple": {
      "provider": "the-simple",
      "model": "the-simple/the-cheap-model",
      "cost_per_1k": 0.0
    }
  },
  "task_routing": {
    "code_generation": {
      "provider": "the-strong",
      "model": "the-strong/the-good-model"
    },
    "documentation": {
      "provider": "the-simple",
      "model": "the-simple/the-cheap-model"
    }
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "routing.json"), []byte(routing), 0o644); err != nil {
		t.Fatal(err)
	}

	providers := `{
  "providers": {
    "the-strong": {"model": "the-good-model", "cost_per_1k": 0.5},
    "the-simple": {"model": "the-cheap-model", "cost_per_1k": 0.1}
  },
  "token_plans": {
    "the-default": {"model": "the-default-model", "cost_per_1k": 0.0}
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "providers.json"), []byte(providers), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The kind of the work chooses the model.
//
// The choice is read out of the registry, and the registry is a data
// file that the person of the machine writes.
func TestTheKindOfTheWorkChoosesTheModel(t *testing.T) {
	root := treeOf(t)

	choice, err := Pick(root, "code_generation", "")
	if err != nil {
		t.Fatalf("the model must be chosen: %v", err)
	}
	if choice.Model != "the-strong/the-good-model" {
		t.Fatalf("the model must be chosen by the kind of the work, got %q", choice.Model)
	}
	if choice.Provider != "the-strong" {
		t.Fatalf("the provider must be said, got %q", choice.Provider)
	}
	if choice.CostPer1k != 0.5 {
		t.Fatalf("the price of the model must be said, got %f", choice.CostPer1k)
	}
}

// The complexity of the work chooses between the rules.
//
// The rules of the complexity are in the routing, and the routing is
// where the person of the machine wrote them.
func TestTheComplexityChoosesBetweenTheRules(t *testing.T) {
	root := treeOf(t)

	choice, err := Pick(root, "code_generation", "simple")
	if err != nil {
		t.Fatalf("the model must be chosen: %v", err)
	}
	if choice.Model != "the-simple/the-cheap-model" {
		t.Fatalf("the complexity must choose the model, got %q", choice.Model)
	}
}

// The kind of the work that nobody wrote about is said.
//
// The machine does not make up a model for a kind of work it does not
// know.
func TestTheKindOfTheWorkThatNobodyWroteAboutIsSaid(t *testing.T) {
	root := treeOf(t)

	_, err := Pick(root, "the-nothing", "")
	if err == nil {
		t.Fatal("the kind of the work that is not in the routing must be said")
	}
	if !strings.Contains(err.Error(), "not in the routing") {
		t.Fatalf("the reason must say that the kind is not in the routing, got %v", err)
	}
}

// The new model is usable by the change of a configuration.
//
// The replacement of the model must not be a rewrite of the system: the
// registry is changed, and the system picks the new model.
func TestTheNewModelIsUsableByTheChangeOfAConfiguration(t *testing.T) {
	root := treeOf(t)

	path := filepath.Join(root, "src", "data", "routing.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(raw), "the-strong/the-good-model", "the-new/the-new-model", 1)
	changed = strings.Replace(changed, `"provider": "the-strong"`, `"provider": "the-new"`, 1)
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}

	choice, err := Pick(root, "code_generation", "")
	if err != nil {
		t.Fatalf("the model must be chosen: %v", err)
	}
	if choice.Model != "the-new/the-new-model" {
		t.Fatalf("the new model must be usable without a change of the code, got %q", choice.Model)
	}
}

// The default of the machine is the route of the registry.
//
// The route names the key of the provider, and only that key goes to the
// agent.
func TestTheDefaultOfTheMachineIsTheRouteOfTheRegistry(t *testing.T) {
	root := treeOf(t)

	choice, err := Default(root)
	if err != nil {
		t.Fatalf("the default must be read: %v", err)
	}
	if choice.Route != "the-default" {
		t.Fatalf("the route must be the default of the registry, got %q", choice.Route)
	}
	if choice.CostPer1k != 0 {
		t.Fatalf("the price of a prepaid plan is zero, got %f", choice.CostPer1k)
	}
}

// The comments of the registries do not break the reading.
//
// The registries are written for the person to read, and the person
// writes comments in them.
func TestTheCommentsOfTheRegistriesDoNotBreakTheReading(t *testing.T) {
	root := treeOf(t)

	path := filepath.Join(root, "src", "data", "providers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The comment goes inside the object, and not before it: the file
	// must stay a JSON.
	commented := strings.Replace(string(raw), "{", "{\n  // the providers of the machine", 1)
	if err := os.WriteFile(path, []byte(commented), 0o644); err != nil {
		t.Fatal(err)
	}

	choice, err := Pick(root, "code_generation", "")
	if err != nil {
		t.Fatalf("the model must be chosen: %v", err)
	}
	if choice.CostPer1k != 0.5 {
		t.Fatalf("the price must be read through the comments, got %f", choice.CostPer1k)
	}
}
