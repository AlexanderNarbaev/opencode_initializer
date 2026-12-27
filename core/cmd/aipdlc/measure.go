package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"opencode-initializer/core/measure"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// runMeasure says what the work brought and what it cost.
//
// The system that makes the work must say whether the work was worth
// making. The measures are not the volume of the work — the number of
// tasks, the number of lines, the number of tokens — but the outcome:
// how long it took, what it cost, and what it brought.
//
// The system must be able to say that the machine **did not pay**. That
// is the point of measuring at all: a system that can only report
// success is a system that reports nothing.
func runMeasure(args []string) int {
	flags := flag.NewFlagSet("measure", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the report as JSON")
	flags.Parse(args)

	s := openStore()

	history, err := s.History()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the history cannot be read: %v\n", err)
		return 1
	}

	approvals, err := s.Approvals()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the decisions cannot be read: %v\n", err)
		return 1
	}

	// The work that a person accepted.
	//
	// The measure is of the work that was accepted: the work that was
	// thrown away is not in the measure of the value of the work.
	accepted := map[string]bool{}
	for _, approval := range approvals {
		if approval.Decision == "approved" {
			accepted[approval.SubjectRef] = true
		}
	}

	// The cost of the work.
	//
	// The cost is in the run of the attempt: the tokens of the model and
	// the seconds of the machine. The money is what the organization
	// paid, and it is the one that decides whether the work was worth
	// making — and it is not written down by the machine, because the
	// machine does not know the price of the model of the person.
	costs := costsOf(s)

	outcomes := make([]measure.Outcome, 0, len(history))
	for _, entry := range history {
		outcome := measure.Outcome{
			TaskRef:  entry.TaskRef,
			Labels:   entry.Labels,
			Accepted: accepted[entry.TaskRef],
			Cost:     costs[entry.TaskRef],
		}
		// The duration of the work is in the history.
		//
		// The history holds the time the work took, and it holds it only
		// for the work that was accepted: the work that nobody took is
		// not in the history of the machine, and the measure of the
		// value of the work is of the work that was taken.
		outcome.CycleSeconds = entry.Seconds
		outcomes = append(outcomes, outcome)
	}

	report := measure.Of(outcomes)

	if *asJSON {
		encoded, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Print(measure.Say(report))

	// The machine that did not pay is not a failure of the machine.
	//
	// It is the reason to change what the machine does, and the report
	// says it in words.
	if !report.Paid {
		return 1
	}
	return 0
}

// costsOf reads the cost of the work out of the runs of the attempts.
//
// The tokens of the model and the seconds of the machine are written
// down with the attempt. The money is not: the machine does not know the
// price of the model of the person, and a number that nobody wrote down
// is not a number.
func costsOf(s *store.Store) map[string]measure.Cost {
	out := map[string]measure.Cost{}

	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return out
	}
	for _, row := range rows {
		run, err := types.FromMap[types.Run](row)
		if err != nil {
			continue
		}
		cost := out[run.TaskRef]
		cost.Seconds += secondsBetween(run.StartedAt, run.FinishedAt)
		cost.TokensIn += run.TokensIn
		cost.TokensOut += run.TokensOut

		// The money is the volume of the work times the price of the
		// model.
		//
		// The price is written down with the attempt: the price of a
		// model changes, and the cost of a work of last month is the
		// price of that month.
		if run.CostPer1k > 0 {
			tokens := float64(run.TokensIn+run.TokensOut) / 1000.0
			cost.Money += tokens * run.CostPer1k
			cost.Currency = run.Currency
		}
		out[run.TaskRef] = cost
	}
	return out
}
