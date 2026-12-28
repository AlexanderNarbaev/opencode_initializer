package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/measure"
	"opencode-initializer/core/types"
)

func TestOutcomeSheetBoundToApprovalAndAttempt(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	if err := s.AppendTask(types.Task{ID: "T-A", Title: "work", Status: "proposed", Checks: []string{"scripts/green.sh"}}); err != nil {
		t.Fatal(err)
	}
	runCycleWithHarness(t, root, "T-A")
	old := captureOutput(t, func() {
		if runOutcomes([]string{"--template"}) != 0 {
			t.Fatal("cannot generate template")
		}
	})
	var sheet measure.Worksheet
	if err := json.Unmarshal([]byte(old), &sheet); err != nil || len(sheet.Cases) != 1 || len(sheet.Cases[0].Binding) != 64 || strings.Contains(old, "reviewer-name") {
		t.Fatal(err, old)
	}
	sheet.Currency = "USD"
	data, _ := json.Marshal(sheet)
	path := filepath.Join(t.TempDir(), "value.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	report := captureOutput(t, func() {
		if runOutcomes([]string{"--assessment", path, "--json"}) != 0 {
			t.Fatal("cannot evaluate")
		}
	})
	var r struct {
		Impact measure.Impact `json:"impact"`
	}
	if err := json.Unmarshal([]byte(report), &r); err != nil || r.Impact.Decision != "unknown" || r.Impact.Gaps["review"] != 1 {
		t.Fatal(report, err)
	}
	if runApprove([]string{"--task", "T-A", "--by", "reviewer-name"}) != 0 {
		t.Fatal("cannot approve")
	}
	if runOutcomes([]string{"--assessment", path, "--json"}) == 0 {
		t.Fatal("read a stale assessment")
	}
	approved, err := measurementReport(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask("T-A", func(task *types.Task) error {
		task.StartedAt = "2000-01-01T00:00:00Z"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	changed, err := measurementReport(s)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Outcomes[0].AssessmentKey == changed.Outcomes[0].AssessmentKey {
		t.Error("retained stale worksheet after timing correction")
	}
	current := captureOutput(t, func() {
		if runOutcomes([]string{"--json"}) != 0 {
			t.Fatal("summary")
		}
	})
	if strings.Contains(current, "reviewer-name") || strings.Contains(current, "T-A") || strings.Contains(current, root) {
		t.Fatal("leaked details", current)
	}
}

func TestMeasureValidatesFailedRunAndTotal(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	s := openStore()
	if err := s.AppendTask(types.Task{ID: "T-A", Title: "work", Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	for _, run := range []types.Run{
		{ID: "R-A", TaskRef: "T-A", Status: "failed", TokensIn: 1, ProofDigest: "invalid"},
		{ID: "R-B", TaskRef: "T-A", Status: "cancelled", TokensIn: math.MaxInt, TokensOut: 1},
	} {
		data, err := json.Marshal(run)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(types.KnowledgePath(root, "runs.jsonl"), append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := measurementReport(s); err == nil {
			t.Errorf("accepted %s", run.ID)
		}
	}
}
