package main

import (
	"fmt"
	"slices"

	"opencode-initializer/core/context"
	"opencode-initializer/core/cycle"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// Resolve the same requirement-bound input that the executor receives.
// The preview and all candidate windows use a single prepared plan.
func prepareTaskContext(s *store.Store, task types.Task) (context.Trace, error) {
	req, err := requirementFor(s, task)
	if err != nil {
		return context.Trace{}, err
	}
	task.Criteria = cycle.Criteria(cycle.Request{Task: task, Requirement: req})
	return executor.PrepareContext(executor.Request{Root: s.Root, Task: task}, types.Run{})
}

// The task can narrow the owner's grant. A label never grants a tool,
// a new endpoint, extra money or authority to skip a check.
func capable(s selectionPolicy, w wayConfig, task types.Task, maxStepBytes int) (bool, error) {
	if w.Window < 0 {
		return false, fmt.Errorf("negative input limit on %s", w.ID)
	}
	if len(w.Labels) > 0 && !slices.ContainsFunc(task.Labels, func(l string) bool { return slices.Contains(w.Labels, l) }) {
		return false, nil
	}
	for _, label := range append([]string{"*"}, task.Labels...) {
		for _, need := range s.Required[label] {
			if need == "" || !slices.Contains(w.Capabilities, need) {
				return false, nil
			}
		}
	}
	return w.Window == 0 || maxStepBytes <= w.Window, nil
}
