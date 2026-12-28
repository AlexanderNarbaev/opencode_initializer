package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"opencode-initializer/core/experiment"
	"opencode-initializer/core/measure"
	"opencode-initializer/core/types"
)

// runExperiment compares two ways of working.
//
// The comparison is the same work, done two ways, measured the same
// way, with the difference written down. The verdict says which way
// won and by how much — and it says when the difference is inside the
// noise, because a difference that is inside the noise is not a
// difference.
func runExperiment(args []string) int {
	flags := flag.NewFlagSet("experiment", flag.ExitOnError)
	action := flags.String("action", "show", "what to do: add, record, show, compare")
	name := flags.String("name", "", "the name of the experiment")
	variantID := flags.String("variant", "", "the variant of the run")
	caseRef := flags.String("case", "", "the case of the run")
	taskRef := flags.String("task", "", "the task whose outcome the run is of")
	accepted := flags.Bool("accepted", false, "the work of the run was accepted by a person")
	asJSON := flags.Bool("json", false, "print as JSON")

	// The action may be the first word.
	//
	// The person writes "aipdlc experiment add --name ..." and does not
	// learn that the flags of the system come before the words.
	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		switch words[0] {
		case "add", "record", "show", "compare":
			*action = words[0]
		}
	}

	s := openStore()
	root := s.Root

	switch *action {
	case "show", "compare":
		return showExperiment(root, *asJSON)
	case "add":
		return addVariant(root, *name, *variantID, *asJSON)
	case "record":
		return recordRun(root, *variantID, *caseRef, *taskRef, *accepted, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the experiment? add, record, show or compare")
		return 2
	}
}

// experimentPath says where the experiments of the machine are.
func experimentPath(root string) string {
	return filepath.Join(root, "knowledge", "experiments.jsonl")
}

// readExperiments reads the experiments of the machine.
//
// The last experiment of the identity is the experiment itself: the
// experiments are a history, and the history is the last one of each.
func readExperiments(root string) ([]experiment.Experiment, error) {
	rows, err := types.LoadJSONL(experimentPath(root))
	if err != nil {
		return nil, err
	}

	return latestExperiments(rows)
}

func latestExperiments(rows []map[string]any) ([]experiment.Experiment, error) {
	byID := map[string]experiment.Experiment{}
	var order []string
	for _, row := range rows {
		value, err := types.FromMap[experiment.Experiment](row)
		if err != nil {
			return nil, err
		}
		if _, seen := byID[value.ID]; !seen {
			order = append(order, value.ID)
		}
		byID[value.ID] = value
	}

	out := make([]experiment.Experiment, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, nil
}

// writeExperiment writes the experiment into the registry.
func writeExperiment(root string, value experiment.Experiment) error {
	row, err := types.ToMap(value)
	if err != nil {
		return err
	}
	return types.AppendJSONL(experimentPath(root), row)
}

// Keep history, but derive each new revision from the latest locked state.
func updateExperiment(root string, edit func([]experiment.Experiment) (experiment.Experiment, error)) error {
	return types.UpdateJSONL(experimentPath(root), func(rows []map[string]any) ([]map[string]any, error) {
		latest, err := latestExperiments(rows)
		if err != nil {
			return nil, err
		}
		value, err := edit(latest)
		if err != nil {
			return nil, err
		}
		if value.ID == "" {
			return rows, nil
		}
		row, err := types.ToMap(value)
		if err != nil {
			return nil, err
		}
		return append(rows, row), nil
	})
}

const pairedName = "paired verification (no human acceptance)"

func addVariant(root, name, variantID string, asJSON bool) int {
	if name == "" || variantID == "" || name == pairedName {
		fmt.Fprintln(os.Stderr, "aipdlc: provide a manual experiment name and variant")
		return 2
	}
	id := "EXP-" + variantID
	err := updateExperiment(root, func(latest []experiment.Experiment) (experiment.Experiment, error) {
		value := experiment.Experiment{ID: id, Name: name, CreatedAt: types.Now(), Cases: []experiment.Case{}, Runs: []experiment.Run{}}
		for _, e := range latest {
			if e.ID == value.ID && e.Name != name {
				return experiment.Experiment{}, fmt.Errorf("duplicate experiment %s", e.ID)
			}
			if e.Name == pairedName {
				continue
			}
			if holdsVariant(e, variantID) {
				if e.Name != name {
					return experiment.Experiment{}, fmt.Errorf("variant %s belongs to %s", variantID, e.ID)
				}
				id = e.ID
				return experiment.Experiment{}, nil
			}
			if e.Name == name {
				value = e
			}
		}
		id = value.ID
		value.Variants = append(value.Variants, experiment.Variant{ID: variantID, Name: variantID})
		return value, nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "aipdlc:", err)
		return 1
	}
	fmt.Printf("the experiment %s holds the way %s\n", id, variantID)
	return 0
}

func recordRun(root, variantID, caseRef, taskRef string, accepted bool, asJSON bool) int {
	if variantID == "" || caseRef == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: provide --variant and --case")
		return 2
	}
	outcome := measure.Outcome{Status: "unverified", TaskRef: taskRef}
	if accepted || taskRef != "" {
		var err error
		outcome, err = reviewedOutcome(root, taskRef, variantID)
		if err != nil {
			return failCycle(err)
		}
		if accepted && !outcome.Accepted {
			return failCycle(fmt.Errorf("--accepted requires an approved attempt"))
		}
	}
	err := updateExperiment(root, func(latest []experiment.Experiment) (experiment.Experiment, error) {
		for _, e := range latest {
			if e.Name == pairedName || !holdsVariant(e, variantID) {
				continue
			}
			for _, prior := range e.Runs {
				if prior.Outcome.Business != "" && prior.Outcome.Business == outcome.Business {
					return e, fmt.Errorf("duplicate attempt")
				}
				if prior.CaseRef == caseRef && prior.Outcome.TaskRef != taskRef {
					return e, fmt.Errorf("case has a different task")
				}
			}
			found := false
			for _, c := range e.Cases {
				if c.ID == caseRef {
					found = true
				}
			}
			if !found {
				e.Cases = append(e.Cases, experiment.Case{ID: caseRef, Title: caseRef})
			}
			e.Runs = append(e.Runs, experiment.Run{CaseRef: caseRef, VariantRef: variantID, Outcome: outcome})
			return e, nil
		}
		return experiment.Experiment{}, fmt.Errorf("no manual experiment holds %s", variantID)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "aipdlc:", err)
		return 1
	}
	fmt.Printf("the run of %s in %s is written down\n", caseRef, variantID)
	return 0
}

// holdsVariant says whether the experiment holds the way.
func holdsVariant(value experiment.Experiment, variantID string) bool {
	for _, variant := range value.Variants {
		if variant.ID == variantID {
			return true
		}
	}
	return false
}

// Only a reviewed, proof-bound attempt can supply a manual comparison.
func reviewedOutcome(root, taskID, way string) (measure.Outcome, error) {
	var empty measure.Outcome
	s, err := openStoreAt(root)
	if err != nil {
		return empty, err
	}
	reviews, err := s.Approvals()
	if err != nil {
		return empty, err
	}
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "runs.jsonl"))
	if err != nil {
		return empty, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		r, err := types.FromMap[types.Run](rows[i])
		if err != nil {
			return empty, err
		}
		if taskID == "" || r.TaskRef != taskID || r.Way != way {
			continue
		}
		proof, err := historicalProof(s, r)
		if err != nil {
			return empty, err
		}
		for j := len(reviews) - 1; j >= 0; j-- {
			a := reviews[j]
			if a.By == "" || a.SubjectKind != "task" || a.SubjectRef != taskID || a.RunRef != r.ID || a.VerdictRef != r.VerdictRef {
				continue
			}
			accepted := a.Decision == "approved" && r.Status == "succeeded" && proof.verdict.Status == "pass"
			if !accepted && a.Decision != "rejected" {
				break
			}
			return measure.Outcome{TaskRef: taskID, Accepted: accepted, Status: "reviewed", Business: r.ID,
				CycleSeconds: secondsBetween(r.StartedAt, r.FinishedAt), Model: r.Model,
				Cost: measure.AttemptCost(r)}, nil
		}
		break
	}
	return empty, fmt.Errorf("no reviewed attempt for this task and variant")
}

// showExperiment says what the comparison came to.
func showExperiment(root string, asJSON bool) int {
	experiments, err := readExperiments(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the experiments cannot be read: %v\n", err)
		return 1
	}
	if len(experiments) == 0 {
		if asJSON {
			fmt.Println("[]")
			return 0
		}
		fmt.Println("the machine has no experiments yet")
		return 0
	}

	// The last experiment is the one that is being run.
	value := experiments[len(experiments)-1]
	if value.Name == pairedName {
		if asJSON {
			if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
				return 1
			}
		} else {
			fmt.Println(value.Name)
			for _, r := range value.Runs {
				fmt.Printf("%s: %s\n", r.VariantRef, r.Outcome.Business)
			}
		}
		return 0
	}
	result := experiment.Compare(value)

	if asJSON {
		encoded, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Print(experiment.Say(result))
	if !result.Decisive {
		return 1
	}
	return 0
}
