// Package planner reads the order of the work out of the tasks.
//
// The order is not stored: it is read every time it is asked for. The
// priority of a task is the order, and the dependencies of a task are the
// walls. A change of the priority by the person of the machine is a
// change of the order at once, and nothing has to be recomputed by hand
// and nothing has to be kept in step.
//
// The plan says, for every task, why it is where it is: which wall it
// waits for, and how much of the work is already behind it. A person
// who is told the order without the reasons cannot tell whether the
// order is right.
package planner

import (
	"sort"
	"strings"

	"opencode-initializer/core/types"
)

// Position is one task of the plan.
//
// The fields of the plan carry the names of the contracts: the plan is
// read by the panel and by the console, and they are the same words in
// both.
type Position struct {
	Task       types.Task `json:"task"`
	WaitingFor []string   `json:"waiting_for,omitempty"`
	Blocked    bool       `json:"blocked"`
	Forecast   int        `json:"forecast_seconds"`
	Known      bool       `json:"known"`
	// ForecastLow and ForecastHigh are the spread of the history around
	// the forecast.
	ForecastLow  int `json:"forecast_low_seconds,omitempty"`
	ForecastHigh int `json:"forecast_high_seconds,omitempty"`
}

// Plan is the order of the work.
type Plan struct {
	Positions []Position
	// Total is the sum of the forecasts of the tasks that are known.
	Total int
	// Complete says whether every forecast came from the history.
	Complete bool
	// Cycles names the tasks that wait for each other in a circle. A
	// circle is a wall that can never be taken, and the person of the
	// machine has to know about it.
	Cycles [][]string
}

// Build reads the plan out of the tasks.
//
// The tasks that are done or cancelled are not in the plan: the plan is
// the work that is still ahead. The order is the priority, and the walls
// hold a task back until the wall is taken.
//
// A task whose wall is not taken yet waits where the priority put it —
// it is not pushed to the end, because the person of the machine decides
// what matters, and a task that is pushed to the end is a task that is
// forgotten. The plan shows the wall, and the person of the machine
// decides whether to lower the priority of the wall.
func Build(tasks []types.Task, history []types.HistoryEntry) Plan {
	forecast := History(history)

	open := make([]types.Task, 0, len(tasks))
	settled := map[string]bool{}
	for _, task := range tasks {
		switch task.Status {
		case "done", "cancelled":
			settled[task.ID] = true
		default:
			open = append(open, task)
		}
	}

	sort.SliceStable(open, func(i, j int) bool {
		if open[i].Priority != open[j].Priority {
			return open[i].Priority < open[j].Priority
		}
		if open[i].CreatedAt != open[j].CreatedAt {
			return open[i].CreatedAt < open[j].CreatedAt
		}
		return open[i].ID < open[j].ID
	})

	plan := Plan{Complete: true}
	placed := map[string]bool{}
	for key := range settled {
		placed[key] = true
	}

	// A wall is a task that is not done yet.
	//
	// The task is in the plan and the wall is not: the wall is placed
	// in the plan, but it is not taken. The plan says where the task
	// waits and what it waits for — and the person of the machine
	// decides whether that is right.
	var waiting []types.Task
	for _, task := range open {
		var walls []string
		for _, wall := range task.DependsOn {
			if !settled[wall] {
				walls = append(walls, wall)
			}
		}
		if len(walls) > 0 {
			waiting = append(waiting, task)
			continue
		}
		position := Position{Task: task}
		position.Forecast, position.Known = forecast.Of(task)
		position.ForecastLow, position.ForecastHigh, _ = forecast.Range(task)
		if position.Known {
			plan.Total += position.Forecast
		} else {
			plan.Complete = false
		}
		plan.Positions = append(plan.Positions, position)
		placed[task.ID] = true
	}

	for _, task := range waiting {
		var walls []string
		for _, wall := range task.DependsOn {
			if !settled[wall] {
				walls = append(walls, wall)
			}
		}
		position := Position{Task: task, WaitingFor: walls, Blocked: true}
		position.Forecast, position.Known = forecast.Of(task)
		plan.Positions = append(plan.Positions, position)
	}

	plan.Cycles = findCycles(open)
	return plan
}

// findCycles finds the tasks that wait for each other in a circle.
//
// A circle is a wall that can never be taken: the task A waits for the
// task B, and the task B waits for the task A. The plan cannot be
// carried out, and the person of the machine has to break the circle by
// hand. The plan says which circle it is.
func findCycles(tasks []types.Task) [][]string {
	byID := map[string]types.Task{}
	for _, task := range tasks {
		byID[task.ID] = task
	}

	var cycles [][]string
	seen := map[string]bool{}
	for _, task := range tasks {
		if seen[task.ID] {
			continue
		}
		path := []string{}
		onPath := map[string]bool{}
		current := task
		for {
			if onPath[current.ID] {
				start := 0
				for i, id := range path {
					if id == current.ID {
						start = i
						break
					}
				}
				cycles = append(cycles, append([]string{}, path[start:]...))
				for _, id := range path {
					seen[id] = true
				}
				break
			}
			if seen[current.ID] {
				break
			}
			onPath[current.ID] = true
			path = append(path, current.ID)

			next := ""
			for _, wall := range current.DependsOn {
				if _, known := byID[wall]; known {
					next = wall
					break
				}
			}
			if next == "" {
				break
			}
			current = byID[next]
		}
	}
	return cycles
}

// ForecastByLabel says what the history of the machine says about the
// tasks of every kind.
type ForecastByLabel map[string][]int

// Of returns the forecast of a task and says whether it is known.
//
// The forecast of a task is the median of the runs of the tasks of the
// same labels. The median and not the mean: one task that took a whole
// afternoon does not move the forecast of the kind of task.
func (f ForecastByLabel) Of(task types.Task) (int, bool) {
	for _, key := range labelKeys(task) {
		if samples, found := f[key]; found && len(samples) > 0 {
			sorted := append([]int{}, samples...)
			sort.Ints(sorted)
			return sorted[len(sorted)/2], true
		}
	}
	return 0, false
}

// Range says how wide the forecast of the task is.
//
// The middle of the history is the forecast, and the range is the
// spread of the history around it: a task that was done in three
// minutes and in three hours has a forecast of an hour and a half, and
// a spread of two hours and fifty seven minutes.
//
// The person is told the spread, because a forecast without a spread is
// a promise that the machine cannot keep — and a person who was told
// only the middle would believe that the work always takes exactly that
// long.
func (f ForecastByLabel) Range(task types.Task) (int, int, bool) {
	for _, key := range labelKeys(task) {
		if samples, found := f[key]; found && len(samples) > 0 {
			sorted := append([]int{}, samples...)
			sort.Ints(sorted)
			return sorted[len(sorted)/4], sorted[(3*len(sorted))/4], true
		}
	}
	return 0, 0, false
}

// labelKeys returns the keys of the forecast that speak about a task,
// from the most specific to the least: the labels of the task, then the
// labels without the last word, and finally the tasks of every kind.
func labelKeys(task types.Task) []string {
	labels := append([]string{}, task.Labels...)
	sort.Strings(labels)
	keys := []string{}
	for i := len(labels); i > 0; i-- {
		keys = append(keys, strings.Join(labels[:i], ","))
	}
	keys = append(keys, "*")
	return keys
}

// History returns the forecast that is read out of the history.
func History(entries []types.HistoryEntry) ForecastByLabel {
	out := ForecastByLabel{}
	for _, entry := range entries {
		if entry.Seconds <= 0 {
			continue
		}
		labels := append([]string{}, entry.Labels...)
		sort.Strings(labels)
		for i := len(labels); i > 0; i-- {
			key := strings.Join(labels[:i], ",")
			out[key] = append(out[key], entry.Seconds)
		}
		out["*"] = append(out["*"], entry.Seconds)
	}
	return out
}
