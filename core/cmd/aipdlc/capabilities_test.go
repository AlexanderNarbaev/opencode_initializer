package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
