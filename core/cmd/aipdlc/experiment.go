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

	byID := map[string]experiment.Experiment{}
	var order []string
	for _, row := range rows {
		value, err := types.FromMap[experiment.Experiment](row)
		if err != nil {
			continue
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

// addVariant adds a way of working to the experiment.
func addVariant(root, name, variantID string, asJSON bool) int {
	if name == "" || variantID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say the name and the identity of the way with --name and --variant")
		return 2
	}

	experiments, err := readExperiments(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the experiments cannot be read: %v\n", err)
		return 1
	}

	value := experiment.Experiment{
		ID:        "EXP-" + variantID,
		Name:      name,
		CreatedAt: types.Now(),
		Variants: []experiment.Variant{{
			ID:   variantID,
			Name: variantID,
		}},
	}
	for i := range experiments {
		if experiments[i].ID == value.ID {
			// The way is added to the experiment that is already there.
			for _, existing := range experiments[i].Variants {
				if existing.ID == variantID {
					fmt.Printf("the way %s is already in the experiment\n", variantID)
					return 0
				}
			}
			experiments[i].Variants = append(experiments[i].Variants, value.Variants[0])
			if err := writeExperiment(root, experiments[i]); err != nil {
				fmt.Fprintf(os.Stderr, "aipdlc: the experiment cannot be written: %v\n", err)
				return 1
			}
			fmt.Printf("the way %s is in the experiment %s\n", variantID, experiments[i].ID)
			return 0
		}
	}

	if err := writeExperiment(root, value); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the experiment cannot be written: %v\n", err)
		return 1
	}
	fmt.Printf("the experiment %s holds the way %s\n", value.ID, variantID)
	return 0
}

// recordRun writes down what came of one case in one way.
func recordRun(root, variantID, caseRef, taskRef string, accepted bool, asJSON bool) int {
	if variantID == "" || caseRef == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say the way and the case with --variant and --case")
		return 2
	}

	experiments, err := readExperiments(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the experiments cannot be read: %v\n", err)
		return 1
	}

	for i := range experiments {
		if !holdsVariant(experiments[i], variantID) {
			continue
		}
		experiments[i].Runs = append(experiments[i].Runs, experiment.Run{
			CaseRef:    caseRef,
			VariantRef: variantID,
			Outcome:    outcomeOf(root, taskRef, accepted),
		})
		if err := writeExperiment(root, experiments[i]); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the experiment cannot be written: %v\n", err)
			return 1
		}
		fmt.Printf("the run of %s in %s is written down\n", caseRef, variantID)
		return 0
	}

	fmt.Fprintf(os.Stderr, "aipdlc: no experiment holds the way %s\n", variantID)
	return 1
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

// outcomeOf reads the outcome of the task out of the machine.
//
// The outcome of the task is the outcome of the work: the duration of
// the work, the volume it took and what it cost.
func outcomeOf(root, taskRef string, accepted bool) measure.Outcome {
	outcome := measure.Outcome{TaskRef: taskRef, Accepted: accepted}

	rows, err := types.LoadJSONL(types.KnowledgePath(root, "runs.jsonl"))
	if err != nil {
		return outcome
	}
	for _, row := range rows {
		run, err := types.FromMap[types.Run](row)
		if err != nil {
			continue
		}
		if run.TaskRef != taskRef {
			continue
		}
		outcome.CycleSeconds = secondsBetween(run.StartedAt, run.FinishedAt)
		outcome.Cost.TokensIn += run.TokensIn
		outcome.Cost.TokensOut += run.TokensOut
		if run.CostPer1k > 0 {
			outcome.Cost.Money += float64(run.TokensIn+run.TokensOut) / 1000.0 * run.CostPer1k
			outcome.Cost.Currency = run.Currency
		}
	}
	return outcome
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
