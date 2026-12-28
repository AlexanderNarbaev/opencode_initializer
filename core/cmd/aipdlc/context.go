package main

import (
	stdctx "context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"opencode-initializer/core/context"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// runContext says what the context of a step is made of.
//
// The context of a step is the part of the memory that matters for that
// step and nothing else. The manifest says what was taken, why it was
// taken, and what was left behind — a compaction that does not say what
// it dropped cannot be checked.
func runContext(args []string) int {
	if len(args) > 0 && args[0] == "preview" {
		return previewContext(args[1:])
	}
	if len(args) > 0 && args[0] == "pod" {
		if len(args) < 2 || args[1] != "--" {
			return 2
		}
		task := taskFromEnvironment()
		if task == nil {
			return failCycle(fmt.Errorf("missing pod task"))
		}
		run, err := executor.RunPod(stdctx.Background(), executor.Request{Root: openStore().Root, Task: *task, ClusterRules: os.Getenv("AIPDLC_RULES")}, args[2:], os.TempDir())
		data, _ := json.Marshal(run)
		fmt.Printf("\nAIPDLC_MEASUREMENT=%s\n", data)
		if err != nil {
			return failCycle(err)
		}
		return 0
	}
	if len(args) > 0 && args[0] == "restore" {
		flags := flag.NewFlagSet("context restore", flag.ExitOnError)
		hash := flags.String("digest", "", "private trace SHA-256")
		part := flags.String("part", "", "original fragment ID")
		flags.Parse(args[1:])
		trace, err := context.Load(openStore().Root, *hash)
		if err != nil {
			return failCycle(err)
		}
		if *part == "" {
			if err := json.NewEncoder(os.Stdout).Encode(trace); err != nil {
				return failCycle(err)
			}
			return 0
		}
		for _, f := range trace.Plan.Parts {
			if f.ID == *part {
				if _, err := fmt.Print(f.Text); err != nil {
					return failCycle(err)
				}
				return 0
			}
		}
		return failCycle(fmt.Errorf("unknown context fragment"))
	}
	flags := flag.NewFlagSet("context", flag.ExitOnError)
	action := flags.String("action", "show", "what to do: show")
	step := flags.String("step", "the work", "what the step is")
	refs := flags.String("refs", "", "the things the step is about, separated by commas")
	tags := flags.String("tags", "", "the words that matter for the step, separated by commas")
	kind := flags.String("kind", "", "the kind of the work")
	budget := flags.Int("budget", 4000, "the most weight the step may carry")
	asJSON := flags.Bool("json", false, "print as JSON")
	flags.Parse(args)

	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		switch words[0] {
		case "show":
			*action = words[0]
		}
	}

	if *action != "show" {
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the context? show")
		return 2
	}

	s := openStore()
	parts := partsOfMemory(s)

	manifest := context.Build(context.Request{
		Step:   *step,
		Kind:   *kind,
		Tags:   splitList(*tags),
		Refs:   splitList(*refs),
		Budget: *budget,
		Now:    types.Now(),
	}, parts)

	if *budget <= 0 || manifest.TakenWeight > *budget {
		return failCycle(fmt.Errorf("mandatory context exceeds the budget"))
	}
	// The manifest is written down.
	//
	// The manifest of a step is the record of the choice, and a record
	// that is not written down is a record that nobody can check.
	if err := writeManifest(s.Root, manifest); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the manifest cannot be written: %v\n", err)
		return 1
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Print(context.Say(manifest))
	return 0
}

// Preview the actual local plan without dispatch, private text or a new
// manifest. Execution still requires the owner's route and rights checks.
func previewContext(args []string) int {
	flags := flag.NewFlagSet("context preview", flag.ContinueOnError)
	id := flags.String("task", "", "registered task")
	asJSON := flags.Bool("json", false, "print fragment IDs and byte counts")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *id == "" {
		return 2
	}
	s := openStore()
	tasks, err := s.Tasks()
	if err != nil {
		return failCycle(err)
	}
	for _, task := range tasks {
		if task.ID != *id {
			continue
		}
		trace, err := prepareTaskContext(s, task)
		if err != nil {
			return failCycle(err)
		}
		type entry struct {
			ID       string   `json:"id"`
			Taken    []string `json:"taken,omitempty"`
			Omitted  []string `json:"omitted,omitempty"`
			Bytes    int      `json:"bytes"`
			Relevant int      `json:"relevant_bytes"`
			Full     int      `json:"full_bytes"`
		}
		var steps []entry
		for _, step := range trace.Steps {
			steps = append(steps, entry{step.ID, step.Taken, step.Omitted, step.Bytes, step.Relevant, step.FullBytes})
			if !*asJSON {
				fmt.Printf("%s  %d/%d bytes, required %d, full %d, included %q, omitted %q\n",
					step.ID, step.Bytes, trace.Plan.Budget, step.Relevant, step.FullBytes, step.Taken, step.Omitted)
			}
		}
		if *asJSON {
			if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"budget_bytes": trace.Plan.Budget, "steps": steps}); err != nil {
				return failCycle(err)
			}
		}
		return 0
	}
	return failCycle(fmt.Errorf("unknown task"))
}

// partsOfMemory reads the parts of the memory of the machine.
//
// The weight of a part is measured, and not guessed: the length of the
// text of the part is what it costs to carry it.
func partsOfMemory(s *store.Store) []context.Part {
	var parts []context.Part

	// The tasks of the machine.
	if tasks, err := s.Tasks(); err == nil {
		for _, task := range tasks {
			weight := len(task.Title) + len(task.Description) +
				len(task.Acceptance)*20
			parts = append(parts, context.Part{
				ID:     task.ID,
				Kind:   "task",
				Title:  task.Title,
				Weight: weight,
				Ref:    task.ID,
				Tags:   task.Labels,
			})
		}
	}

	// The requirements of the machine.
	if requirements, err := s.Requirements(); err == nil {
		for _, requirement := range requirements {
			weight := len(requirement.Title) + len(requirement.Description) +
				len(requirement.Criteria)*20
			parts = append(parts, context.Part{
				ID:     requirement.ID,
				Kind:   "requirement",
				Title:  requirement.Title,
				Weight: weight,
				Ref:    requirement.ID,
			})
		}
	}

	// The incidents of the machine.
	if incidents, err := s.Incidents(); err == nil {
		for _, incident := range incidents {
			weight := len(incident.Title) + len(incident.Symptom) +
				len(incident.Analysis) + len(incident.Scenario)
			parts = append(parts, context.Part{
				ID:     incident.ID,
				Kind:   "incident",
				Title:  incident.Title,
				Weight: weight,
				Ref:    incident.ID,
				Tags:   []string{incident.Severity, incident.Source},
			})
		}
	}

	// The rules of the machine — the checklist and the confirmed
	// lessons.
	//
	// These parts are **required**: they are never dropped, whatever
	// the budget says. A rule that is dropped is a lesson that is
	// forgotten, and the measured configurations lose the constraints
	// of the task in most of the compactions.
	if checklist, err := s.Checklist("default"); err == nil {
		weight := len(checklist.Name)
		for _, item := range checklist.Items {
			weight += len(item)
		}
		parts = append(parts, context.Part{
			ID:       "CHECKLIST-default",
			Kind:     "checklist",
			Title:    checklist.Name,
			Weight:   weight,
			Ref:      "default",
			Required: true,
		})
	}

	if lessons, err := s.Lessons(); err == nil {
		for _, lesson := range lessons {
			if lesson.Status != "approved" || lesson.ApprovedBy == "" {
				continue
			}
			parts = append(parts, context.Part{
				ID:       lesson.ID,
				Kind:     "lesson",
				Title:    lesson.Title,
				Weight:   len(lesson.Title) + len(lesson.Lesson) + len(lesson.Checklist)*20,
				Ref:      lesson.ID,
				Tags:     lesson.AppliesTo,
				Required: true,
			})
		}
	}

	return parts
}

// manifestsPath says where the manifests of the machine are.
func manifestsPath(root string) string {
	return filepath.Join(root, "knowledge", "manifests.jsonl")
}

// writeManifest writes the manifest into the registry.
func writeManifest(root string, manifest context.Manifest) error {
	row, err := types.ToMap(manifest)
	if err != nil {
		return err
	}
	return types.AppendJSONL(manifestsPath(root), row)
}
