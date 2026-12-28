package main

import (
	"testing"

	"opencode-initializer/core/types"
)

func TestHistoricalProofRequiresRecordedMeasurements(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	task := types.Task{ID: "T-MEASURE", Title: "report", Status: "proposed", Checks: []string{"scripts/green.sh"}}
	if err := s.AppendTask(task); err != nil {
		t.Fatal(err)
	}
	runCycleWithHarness(t, root, task.ID)
	run := readRun(s, task.ID, 1)
	if _, err := historicalProof(s, run); err != nil {
		t.Fatal(err)
	}
	for field, change := range map[string]func(*types.Run){
		"usage":    func(r *types.Run) { r.UsageMeasured = "harness" },
		"currency": func(r *types.Run) { r.Currency = "EUR" },
		"start":    func(r *types.Run) { r.StartedAt = "2020-01-01T00:00:00Z" },
		"finish":   func(r *types.Run) { r.FinishedAt = "2030-01-01T00:00:00Z" },
		"executor": func(r *types.Run) { r.Executor = "k8s" },
		"reason":   func(r *types.Run) { r.SelectionReason = "different selection" },
	} {
		t.Run(field, func(t *testing.T) {
			copy := run
			change(&copy)
			if _, err := historicalProof(s, copy); err == nil {
				t.Fatalf("accepted %s that differs from the recorded operation", field)
			}
		})
	}
}
