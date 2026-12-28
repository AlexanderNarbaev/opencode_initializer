package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"opencode-initializer/core/types"
)

// Read the same registry through both public reporting paths.
func measuredJSON(t *testing.T) map[string]any {
	t.Helper()
	output := captureOutput(t, func() {
		if runMeasure([]string{"--json"}) != 0 {
			t.Error("measurement failed")
		}
	})
	rpc, err := mcpMeasure(openStore())
	if err != nil || strings.TrimSpace(output) != rpc {
		t.Fatalf("CLI and MCP reports differ: %v\n%s\n%s", err, output, rpc)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestMeasureJoinsDecisionsAndAllAttempts(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	for _, id := range []string{"T-A", "T-B"} {
		if err := s.AppendTask(types.Task{ID: id, Title: id, Status: "proposed", Checks: []string{"scripts/green.sh"}}); err != nil {
			t.Fatal(err)
		}
		runCycleWithHarness(t, root, id)
		if runApprove([]string{"--task", id, "--by", "reviewer", "--refuse", "--reason", "retry"}) != 0 {
			t.Fatal("refusal failed")
		}
	}
	runCycleWithHarness(t, root, "T-A")
	if runApprove([]string{"--task", "T-A", "--by", "reviewer"}) != 0 {
		t.Fatal("approval failed")
	}
	start, err := time.Parse(time.RFC3339, readRun(s, "T-A", 2).StartedAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask("T-A", func(task *types.Task) error {
		task.CreatedAt = start.Add(-20 * time.Second).Format(time.RFC3339)
		task.StartedAt = start.Format(time.RFC3339)
		task.FinishedAt = start.Add(10 * time.Second).Format(time.RFC3339)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := types.UpdateJSONL(types.KnowledgePath(root, "approvals.jsonl"), func(rows []map[string]any) ([]map[string]any, error) {
		rows[2]["decided_at"] = start.Add(40 * time.Second).Format(time.RFC3339)
		return rows, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendIncident(types.Incident{ID: "INC-1", TaskRefs: []string{"T-A", "T-B"}}); err != nil {
		t.Fatal(err)
	}
	report := measuredJSON(t)
	if report["count"] != 2.0 || report["accepted"] != 1.0 || report["reworked"] != 1.0 || report["defects"] != 1.0 {
		t.Fatalf("lost a refusal or counted an incident twice: %+v", report)
	}
	first := report["outcomes"].([]any)[0].(map[string]any)
	if first["task_ref"] != "T-A" || first["lead_seconds"] != 60.0 || first["review_seconds"] != 30.0 || first["cycle_seconds"] != 10.0 {
		t.Fatalf("wrong task timeline: %+v", first)
	}
	if first["attempts"] != 2.0 || report["paid"] != nil || report["cost"].(map[string]any)["usage_measured"] != "estimated" {
		t.Fatalf("unknown cost or usage misrepresented: %+v", report)
	}
}

func TestMeasurePreservesMeasuredZeroAndRejectsUnboundApproval(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	s := openStore()
	ts := "2026-01-01T00:00:00Z"
	if err := s.AppendTask(types.Task{ID: "T-A", Status: "failed", StartedAt: ts, FinishedAt: ts}); err != nil {
		t.Fatal(err)
	}
	if err := appendRecord(s, "runs", types.Run{ID: "R-A", TaskRef: "T-A", Attempt: 1, Status: "failed", Currency: "USD", CostPer1k: 2, TokensIn: 1000, UsageMeasured: "harness"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendApproval(types.Approval{ID: "AP-1", SubjectKind: "task", SubjectRef: "T-A", RunRef: "R-OTHER", Decision: "approved", By: "tester"}); err != nil {
		t.Fatal(err)
	}
	report := measuredJSON(t)
	if report["accepted"] != 0.0 || report["cycle_seconds"] != 0.0 || report["lead_seconds"] != nil || report["review_seconds"] != nil {
		t.Fatalf("unknown times, zero duration or stale review misreported: %+v", report)
	}
	if c := report["cost"].(map[string]any); c["money"] != 2.0 || c["currency"] != "USD" || c["usage_measured"] != "harness" {
		t.Fatalf("missing cost of unsuccessful work: %+v", report)
	}
}

func TestMeasureRejectsDamagedRunData(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	for _, row := range []string{"{", `{"id":"R-A","tokens_in":"broken"}`} {
		if err := os.WriteFile(filepath.Join(root, "knowledge", "runs.jsonl"), []byte(row), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := mcpMeasure(openStore()); err == nil {
			t.Error("MCP silently accepted a damaged run")
		}
		if runMeasure([]string{"--json"}) == 0 {
			t.Error("CLI silently accepted a damaged run")
		}
	}
}
