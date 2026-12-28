package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

func TestAuthorizedCapabilityHandoff(t *testing.T) {
	root := treeOf(t)
	s := &store.Store{Root: root}
	task := types.Task{ID: "T-NEW", Labels: []string{"data"}, Title: "Inspect query"}
	path := filepath.Join(t.TempDir(), "policy")
	t.Setenv("AIPDLC_EXECUTION_POLICY", path)
	cfg := selectionPolicy{Project: root, Default: "small", Minimum: 2, RiskBound: 25, Required: map[string][]string{"data": {"sql"}}, Ways: []wayConfig{
		{ID: "small", Harness: "/usr/bin/true"},
		{ID: "future", Model: "owner/new-local", Harness: "/usr/bin/true", Capabilities: []string{"sql"}, Window: 32000},
	}}
	choose := func(forced string) (executionPlan, error) {
		b, _ := json.Marshal(cfg)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		return selectWay(s, task, "local", "", forced, false, 0)
	}
	if p, e := choose(""); e != nil || p.primary.ID != "future" {
		t.Fatal(p, e)
	}
	if _, e := choose("small"); e == nil {
		t.Fatal("forced route bypassed capability requirement")
	}
	w := &cfg.Ways[1]
	for _, field := range []string{"price", "network", "risk", "window", "missing"} {
		old := *w
		switch field {
		case "price":
			w.MaxCostUSD = 1
		case "network":
			w.Network = true
		case "risk":
			w.Risk = 26
		case "window":
			w.Window = 1
		case "missing":
			w.Capabilities = nil
		}
		if _, err := choose(""); err == nil {
			t.Errorf("allowed %s", field)
		}
		*w = old
	}
}

func TestRouteWindowCountsRequirementCriteriaAndProtectedContext(t *testing.T) {
	root := treeOf(t)
	s := &store.Store{Root: root}
	task := types.Task{ID: "T-EDIT", Title: "Edit the function.", RequirementRef: "REQ-TYPE", Checks: []string{"scripts/green.sh"}, Status: "proposed"}
	req := types.Requirement{ID: task.RequirementRef, Status: "approved", ApprovedBy: "fixture", Criteria: []types.AcceptanceCriterion{
		{ID: "AC-TYPE", Text: strings.Repeat("Keep Ω. ", 25), Check: "scripts/green.sh", Required: true},
	}}
	if err := s.AppendRequirement(req); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendTask(task); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	planPath := filepath.Join(dir, "context.json")
	t.Setenv("AIPDLC_EXECUTION_POLICY", path)
	t.Setenv("AIPDLC_CONTEXT_PLAN", planPath)
	if err := os.WriteFile(planPath, []byte(`{"budget_bytes":2048,"parts":[{"id":"edit","text":"change","requires":["type"]},{"id":"type","text":"Labels []string","required":true}],"steps":[{"id":"check"},{"id":"code","refs":["edit"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	payload := task
	payload.Criteria = req.Criteria
	trace, err := executor.PrepareContext(executor.Request{Root: root, Task: payload}, types.Run{})
	if err != nil {
		t.Fatal(err)
	}
	limit := trace.Steps[1].Bytes
	cfg := selectionPolicy{Project: root, Default: "narrow", Minimum: 1, RiskBound: 80, Compare: true, Ways: []wayConfig{
		{ID: "narrow", Harness: "/usr/bin/true", Window: limit - 1},
		{ID: "fits", Harness: "/usr/bin/true", Window: limit},
	}}
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := selectWay(s, task, "local", "", "", false, 0)
	if err != nil || got.primary.ID != "fits" || got.contender != nil {
		t.Fatalf("expected handoff to the exact-fit route only: %+v %v", got, err)
	}
	if _, err := selectWay(s, task, "local", "", "narrow", false, 0); err == nil {
		t.Fatal("forced route ignored required bytes")
	}
}
