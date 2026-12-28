package planner

import (
	"encoding/json"
	"testing"

	"opencode-initializer/core/types"
)

func task(id string, priority int, walls ...string) types.Task {
	return types.Task{
		ID:        id,
		Title:     "the task " + id,
		Priority:  priority,
		Status:    "proposed",
		DependsOn: walls,
	}
}

func TestInvalidDependenciesBlockWithoutInventingTasks(t *testing.T) {
	for _, deps := range [][]string{{"T-missing"}, {"T-missing", "T-active"}} {
		plan := Build([]types.Task{task("T-active", 20), task("T-child", 1, deps...)}, nil)
		p := plan.Positions[1]
		if p.Task.ID != "T-child" || !p.Blocked || len(p.WaitingFor) != len(deps)-1 {
			t.Fatalf("invalid dependency treated as real or runnable: %+v", p)
		}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var view struct {
			Invalid []string `json:"invalid_dependencies"`
		}
		if err := json.Unmarshal(raw, &view); err != nil || len(view.Invalid) != 1 || view.Invalid[0] != "T-missing" {
			t.Fatalf("missing diagnostic in plan %s", raw)
		}
	}
}

func TestIncompleteDependenciesAndUnrelatedHistory(t *testing.T) {
	for _, status := range []string{"cancelled", "awaiting_approval"} {
		prerequisite := task("T-parent", 2)
		prerequisite.Status = status
		child := task("T-child", 1, "T-parent")
		child.Labels = []string{"docs"}
		plan := Build([]types.Task{prerequisite, child}, []types.HistoryEntry{{TaskRef: "T-other", Seconds: 60, Labels: []string{"code"}}})
		p := plan.Positions[len(plan.Positions)-1]
		if p.Task.ID != child.ID || !p.Blocked || p.Known || plan.Complete {
			t.Errorf("dependency %s, unrelated history: %+v", status, plan)
		}
	}
}

func TestThePriorityIsTheOrder(t *testing.T) {
	tasks := []types.Task{
		task("T-001", 50),
		task("T-002", 10),
		task("T-003", 30),
	}
	plan := Build(tasks, nil)
	if len(plan.Positions) != 3 {
		t.Fatalf("expected three positions, got %d", len(plan.Positions))
	}
	if plan.Positions[0].Task.ID != "T-002" {
		t.Fatalf("the task with the smallest priority must come first, got %s", plan.Positions[0].Task.ID)
	}
	if plan.Positions[2].Task.ID != "T-001" {
		t.Fatalf("the task with the largest priority must come last, got %s", plan.Positions[2].Task.ID)
	}
}

func TestTheWallHoldsTheTaskBack(t *testing.T) {
	tasks := []types.Task{
		task("T-001", 50),
		task("T-002", 10, "T-001"),
	}
	plan := Build(tasks, nil)
	if len(plan.Positions) != 2 {
		t.Fatalf("expected two positions, got %d", len(plan.Positions))
	}
	if !plan.Positions[1].Blocked {
		t.Fatal("the task that waits for a wall must be marked as blocked")
	}
	if len(plan.Positions[1].WaitingFor) != 1 || plan.Positions[1].WaitingFor[0] != "T-001" {
		t.Fatalf("the wall must be named, got %v", plan.Positions[1].WaitingFor)
	}
	if plan.Positions[0].Blocked {
		t.Fatal("the task that waits for nothing is not blocked")
	}
}

func TestTheDoneTasksAreNotInThePlan(t *testing.T) {
	done := task("T-001", 10)
	done.Status = "done"
	tasks := []types.Task{done, task("T-002", 20)}
	plan := Build(tasks, nil)
	if len(plan.Positions) != 1 || plan.Positions[0].Task.ID != "T-002" {
		t.Fatalf("the work that is done is not in the plan, got %v", plan.Positions)
	}
}

func TestAWallThatIsDoneIsNotAWall(t *testing.T) {
	done := task("T-001", 50)
	done.Status = "done"
	tasks := []types.Task{done, task("T-002", 10, "T-001")}
	plan := Build(tasks, nil)
	if plan.Positions[0].Blocked {
		t.Fatal("a wall that is already taken is not a wall")
	}
}

func TestTheChangeOfThePriorityIsTheChangeOfTheOrder(t *testing.T) {
	tasks := []types.Task{task("T-001", 50), task("T-002", 10)}
	before := Build(tasks, nil)
	if before.Positions[0].Task.ID != "T-002" {
		t.Fatalf("the first must be T-002, got %s", before.Positions[0].Task.ID)
	}

	// The person of the machine pushes the task that matters forward.
	for i := range tasks {
		if tasks[i].ID == "T-001" {
			tasks[i].Priority = 1
		}
	}
	after := Build(tasks, nil)
	if after.Positions[0].Task.ID != "T-001" {
		t.Fatalf("the order must follow the priority, got %s", after.Positions[0].Task.ID)
	}
}

func TestTheForecastIsTheMedianOfTheHistory(t *testing.T) {
	tasks := []types.Task{
		{ID: "T-001", Title: "x", Priority: 10, Status: "proposed", Labels: []string{"plugins"}},
	}
	history := []types.HistoryEntry{
		{TaskRef: "T-001", Labels: []string{"plugins"}, Seconds: 60},
		{TaskRef: "T-002", Labels: []string{"plugins"}, Seconds: 120},
		{TaskRef: "T-003", Labels: []string{"plugins"}, Seconds: 600},
	}
	plan := Build(tasks, history)
	if !plan.Positions[0].Known {
		t.Fatal("the forecast must be known when the history has the kind of the task")
	}
	if plan.Positions[0].Forecast != 120 {
		t.Fatalf("the forecast must be the median, got %d", plan.Positions[0].Forecast)
	}
	if plan.Total != 120 {
		t.Fatalf("the total must be the sum of the forecasts, got %d", plan.Total)
	}
	if !plan.Complete {
		t.Fatal("the plan is complete when every forecast is known")
	}
}

func TestTheForecastIsUnknownWithoutHistory(t *testing.T) {
	tasks := []types.Task{
		{ID: "T-001", Title: "x", Priority: 10, Status: "proposed", Labels: []string{"plugins"}},
	}
	plan := Build(tasks, nil)
	if plan.Positions[0].Known {
		t.Fatal("the forecast must be unknown when the machine has no history")
	}
	if plan.Complete {
		t.Fatal("the plan is not complete when a forecast is unknown")
	}
}

func TestTheCircleIsFound(t *testing.T) {
	tasks := []types.Task{
		task("T-001", 10, "T-002"),
		task("T-002", 20, "T-001"),
	}
	plan := Build(tasks, nil)
	if len(plan.Cycles) == 0 {
		t.Fatal("the circle must be found")
	}
	found := false
	for _, cycle := range plan.Cycles {
		if len(cycle) == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("the circle must name both tasks, got %v", plan.Cycles)
	}
}

func TestTheOrderIsStableForTheSamePriority(t *testing.T) {
	tasks := []types.Task{
		{ID: "T-003", Title: "x", Priority: 10, Status: "proposed", CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "T-001", Title: "x", Priority: 10, Status: "proposed", CreatedAt: "2026-01-01T00:00:00Z"},
	}
	plan := Build(tasks, nil)
	if plan.Positions[0].Task.ID != "T-001" {
		t.Fatalf("the order of the same priority is the identity, got %s", plan.Positions[0].Task.ID)
	}
}

// The forecast says how wide the history is around it.
//
// A forecast without a spread is a promise that the machine cannot
// keep, and a person who was told only the middle would believe that
// the work always takes exactly that long.
func TestTheForecastSaysHowWideTheHistoryIs(t *testing.T) {
	history := []types.HistoryEntry{
		{Seconds: 120, Labels: []string{"documents"}},
		{Seconds: 300, Labels: []string{"documents"}},
		{Seconds: 180, Labels: []string{"documents"}},
		{Seconds: 900, Labels: []string{"documents"}},
		{Seconds: 240, Labels: []string{"documents"}},
	}

	forecast := History(history)
	task := types.Task{ID: "T-001", Labels: []string{"documents"}}

	middle, known := forecast.Of(task)
	if !known {
		t.Fatal("the forecast must be known")
	}
	if middle != 240 {
		t.Fatalf("the forecast must be the middle of the history, got %d", middle)
	}

	low, high, known := forecast.Range(task)
	if !known {
		t.Fatal("the spread must be known")
	}
	if low >= middle || high <= middle {
		t.Fatalf("the spread must hold the forecast, got %d..%d around %d", low, high, middle)
	}
}

// The task of a kind that the machine has never done has no forecast
// and no spread.
func TestTheTaskWithoutHistoryHasNoSpread(t *testing.T) {
	forecast := History(nil)
	task := types.Task{ID: "T-001", Labels: []string{"documents"}}

	if _, known := forecast.Of(task); known {
		t.Fatal("there is no history, and the forecast must not be known")
	}
	if _, _, known := forecast.Range(task); known {
		t.Fatal("there is no history, and the spread must not be known")
	}
}
