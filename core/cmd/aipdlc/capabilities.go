package main

import (
	"fmt"
	"slices"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/types"
)

// The task can narrow the owner's grant. A label never grants a tool,
// a new endpoint, extra money or authority to skip a check.
func capable(s selectionPolicy, w wayConfig, task types.Task) (bool, error) {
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
	if w.Window > 0 {
		trace, err := executor.PrepareContext(executor.Request{Root: s.Project, Task: task, Network: w.Network}, types.Run{})
		if err != nil {
			return false, err
		}
		for _, step := range trace.Steps {
			if len(step.Prompt) > w.Window {
				return false, nil
			}
		}
	}
	return true, nil
}
