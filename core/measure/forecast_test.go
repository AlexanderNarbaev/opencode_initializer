package measure

import (
	"testing"

	"opencode-initializer/core/types"
)

func TestSyntheticForecast(t *testing.T) {
	if Eligible(types.HistoryEntry{TaskRef: "T-1", Seconds: 70}, types.Task{ID: "T-1", Status: "done"}, types.Run{TaskRef: "T-1", Status: "succeeded"}, types.Approval{}) {
		t.Fatal("synthetic duration accepted")
	}
}

func TestBoundIntervalsAndUnpricedEstimates(t *testing.T) {
	task := types.Task{ID: "T-1", Status: "done", ApprovalRef: "AP-1", StartedAt: "2026-12-01T00:00:00Z", FinishedAt: "2026-12-01T00:01:00Z"}
	run := types.Run{ID: "R-1", TaskRef: task.ID, ContextDigest: "digest", Status: "succeeded", VerdictRef: "V-1", TokensIn: 100, TokensOut: 150, Currency: "USD", CostPer1k: 2, UsageMeasured: "estimated"}
	a := types.Approval{ID: task.ApprovalRef, Decision: "approved", SubjectKind: "task", SubjectRef: task.ID, RunRef: run.ID, VerdictRef: run.VerdictRef, By: "reviewer"}
	h := types.HistoryEntry{RunRef: run.ID, TaskRef: task.ID, Seconds: 60, ExecutedAt: task.FinishedAt}
	if !Eligible(h, task, run, a) {
		t.Fatal("bound interval refused")
	}
	h.Seconds = 999
	if Eligible(h, task, run, a) {
		t.Fatal("altered interval accepted")
	}
	for _, place := range []string{"local", "k8s"} {
		run.Executor = place
		cost := AttemptCost(run)
		if cost.Money != 0 || cost.EstimatedMoney == nil || *cost.EstimatedMoney != .5 {
			t.Fatalf("incorrect %s estimate: %+v", place, cost)
		}
		actual := run
		actual.UsageMeasured = "harness"
		mixed := TotalCost([]Cost{cost, AttemptCost(actual)})
		if mixed.Money != 0 || mixed.EstimatedMoney != nil || mixed.UsageMeasured != "mixed" {
			t.Fatal("mixed price turned into actual spend")
		}
	}
}
