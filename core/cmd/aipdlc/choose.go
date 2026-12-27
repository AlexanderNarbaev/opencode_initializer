package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"opencode-initializer/core/choose"
	"opencode-initializer/core/model"
	"opencode-initializer/core/store"
)

// runChoose chooses the way of working by what came of it.
//
// The machine does not choose by habit and not by the opinion of a
// person: it chooses by the result. The way that made more good work, at
// the same risk, wins — and the way that was never tried is named as a
// candidate, because the machine does not guess.
func runChoose(args []string) int {
	flags := flag.NewFlagSet("choose", flag.ExitOnError)
	action := flags.String("action", "show", "what to do: show, model")
	kind := flags.String("kind", "code_generation", "the kind of the work")
	complexity := flags.String("complexity", "", "the complexity of the work")
	riskBound := flags.Int("risk-bound", 70, "the greatest risk a way may carry")
	asJSON := flags.Bool("json", false, "print as JSON")
	flags.Parse(args)

	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		switch words[0] {
		case "show", "model":
			*action = words[0]
		}
	}

	s := openStore()

	switch *action {
	case "show":
		return showChoice(s, *riskBound, *asJSON)
	case "model":
		return showModel(s, *kind, *complexity, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the choice? show or model")
		return 2
	}
}

// showChoice says which way the machine would take.
//
// The scores of the ways come out of the experiments of the machine: the
// comparison of the ways of working is what the choice is read out of.
func showChoice(s *store.Store, riskBound int, asJSON bool) int {
	experiments, err := readExperiments(s.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the experiments cannot be read: %v\n", err)
		return 1
	}
	if len(experiments) == 0 {
		if asJSON {
			fmt.Println("[]")
			return 0
		}
		fmt.Println("the machine has no experiments yet — there is nothing to choose by")
		return 0
	}

	value := experiments[len(experiments)-1]

	// The ways of the experiment.
	ways := make([]choose.Way, 0, len(value.Variants))
	for _, variant := range value.Variants {
		ways = append(ways, choose.Way{
			ID:       variant.ID,
			Name:     variant.Name,
			Model:    variant.Model,
			Executor: variant.Executor,
			Harness:  variant.Harness,
		})
	}

	// The scores of the ways.
	scores := make([]choose.Score, 0, len(value.Variants))
	for _, variant := range value.Variants {
		score := choose.Score{WayRef: variant.ID}
		for _, run := range value.Runs {
			if run.VariantRef != variant.ID {
				continue
			}
			score.Tried++
			if run.Outcome.Accepted {
				score.Accepted++
			}
			score.Money += run.Outcome.Cost.Money
			score.Seconds += run.Outcome.CycleSeconds
		}
		scores = append(scores, score)
	}

	decision := choose.Choose(ways, scores, riskBound)

	if asJSON {
		encoded, err := json.MarshalIndent(decision, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Print(choose.Say(decision))
	if decision.Way == "" {
		return 1
	}
	return 0
}

// showModel says which model answers, and why.
//
// The model is read out of the registry of the machine, and the registry
// is a data file that the person of the machine writes: a new model is
// usable by the change of a configuration.
func showModel(s *store.Store, kind, complexity string, asJSON bool) int {
	choice, err := model.Pick(s.Root, kind, complexity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		return 1
	}

	if asJSON {
		encoded, err := json.MarshalIndent(choice, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("the model: %s\n", choice.Model)
	if choice.Provider != "" {
		fmt.Printf("  the provider: %s\n", choice.Provider)
	}
	if choice.CostPer1k > 0 {
		fmt.Printf("  the price: %.5f %s for a thousand tokens\n", choice.CostPer1k, choice.Currency)
	} else if choice.CostPer1k == 0 {
		fmt.Println("  the price: prepaid — the work is paid for in advance")
	}
	return 0
}
