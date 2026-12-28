package main

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

func TestPublicContextReplaysOnlyExactRegisteredInputs(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_PUBLIC_CONTEXT", "1")
	t.Setenv("AIPDLC_CONTEXT_PLAN", "")
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	task := types.Task{ID: "T-PORTABLE", Title: "Public task", Status: "proposed", Checks: []string{"scripts/green.sh"}}
	if err := s.AppendTask(task); err != nil {
		t.Fatal(err)
	}
	runCycleWithHarness(t, root, task.ID)
	r := readRun(s, task.ID, 1)
	if err := os.Remove(filepath.Join(root, ".aipdlc/context", r.ContextDigest+".json")); err != nil {
		t.Fatal(err)
	}
	if _, err := historicalProof(s, r); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendRule(types.Rule{ID: "R-1", Text: "A changed rule."}); err != nil {
		t.Fatal(err)
	}
	if _, err := historicalProof(s, r); err == nil {
		t.Fatal("changed public input accepted")
	}
}

func TestForecastRejectsSyntheticApprovedAttempt(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_PUBLIC_CONTEXT", "")
	t.Setenv("AIPDLC_CONTEXT_PLAN", "")
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	task := types.Task{ID: "T-SYNTHETIC", Title: "Runtime test", Status: "proposed", Checks: []string{"scripts/green.sh"}}
	if err := s.AppendTask(task); err != nil {
		t.Fatal(err)
	}
	runCycleWithHarness(t, root, task.ID)
	if err := s.UpdateTask(task.ID, func(current *types.Task) error {
		current.StartedAt = "2026-01-01T00:00:00Z"
		current.FinishedAt = "2026-01-01T00:01:00Z"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if runApprove([]string{"--task", task.ID, "--by", "fixture"}) != 0 {
		t.Fatal("review failed")
	}
	raw, err := s.History()
	if err != nil || len(raw) != 1 || raw[0].Seconds != 60 {
		t.Fatalf("missing history fixture: %+v %v", raw, err)
	}
	forecast, err := forecastHistory(s)
	if err != nil || len(forecast) != 0 {
		t.Fatalf("synthetic history consumed: %+v %v", forecast, err)
	}
}
