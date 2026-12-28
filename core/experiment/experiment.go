// Package experiment compares two ways of working.
//
// The system that makes the work must say whether the way it works is
// better than the way it did before. The comparison is not a feeling
// and not an anecdote: it is the same work, done two ways, measured the
// same way, with the difference written down.
//
// The experiment has three parts:
//
//   - the **variants** — the ways the work is done: the model, the
//     executor, the harness, the profile;
//   - the **cases** — the work itself, and the criteria that say whether
//     the work was good;
//   - the **runs** — what came of every case in every variant.
//
// The verdict of an experiment says which variant won and by how much,
// and it says when the difference is not worth anything: a difference
// that is inside the noise is not a difference, and an experiment that
// calls noise a win is a machine that flatters itself.
package experiment

import (
	"fmt"
	"sort"
	"strings"

	"opencode-initializer/core/measure"
)

// Variant is one way of doing the work.
//
// The variant is the whole of the way: the model that thinks, the
// executor that runs, the harness that does, and the profile it runs by.
type Variant struct {
	// ID is the identity of the variant.
	ID string `json:"id"`

	// Name is the name of the way, as the person wrote it.
	Name string `json:"name"`

	// Model is the model that thinks.
	Model string `json:"model,omitempty"`

	// Executor is the place the work is done: local or k8s.
	Executor string `json:"executor,omitempty"`

	// Harness is the program that does the work.
	Harness string `json:"harness,omitempty"`

	// Profile is the profile of the harness.
	Profile string `json:"profile,omitempty"`
}

// Case is one work that every variant does.
//
// The case is the same work for every variant: the same title, the same
// description, the same criteria. The cases are the ones the history
// of the machine already knows, or the ones the person writes down.
type Case struct {
	// ID is the identity of the case.
	ID string `json:"id"`

	// Title is what the work is.
	Title string `json:"title"`

	// Description is the whole of it.
	Description string `json:"description,omitempty"`

	// Acceptance says what "done" means.
	Acceptance []string `json:"acceptance,omitempty"`

	// Checks are the verifications that guard the work.
	Checks []string `json:"checks,omitempty"`
}

// Run is what came of one case in one variant.
type Run struct {
	// CaseRef is the case the run is of.
	CaseRef string `json:"case_ref"`

	// VariantRef is the variant the run is of.
	VariantRef string `json:"variant_ref"`

	// Outcome is what came of the work.
	Outcome measure.Outcome `json:"outcome"`
}

// Experiment is the comparison of the ways of working.
type Experiment struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	// ID is the identity of the experiment.
	ID string `json:"id"`

	// Name is the name of the experiment, as the person wrote it.
	Name string `json:"name"`

	// Variants are the ways the work is done.
	Variants []Variant `json:"variants"`

	// Cases are the work itself.
	Cases []Case `json:"cases"`

	// Runs are what came of every case in every variant.
	Runs []Run `json:"runs"`

	// CreatedAt is when the experiment was written down.
	CreatedAt string `json:"created_at,omitempty"`
}

// Result is what the comparison came to.
type Result struct {
	// Experiment is the experiment the result is of.
	Experiment string `json:"experiment"`

	// Variants are the ways, with what each of them brought.
	Variants []VariantResult `json:"variants"`

	// Winner is the variant that brought the most value.
	Winner string `json:"winner,omitempty"`

	// Reason says why the winner won — or why nobody won.
	Reason string `json:"reason,omitempty"`

	// Decisive says whether the difference is worth anything.
	//
	// A difference that is inside the noise is not a difference: the
	// experiment says "no difference" and the person decides what to do
	// with it.
	Decisive bool `json:"decisive"`
}

// VariantResult is what one way of working brought.
type VariantResult struct {
	// ID is the identity of the way.
	ID string `json:"id"`

	// Name is the name of the way.
	Name string `json:"name"`

	// Accepted is how many of the cases were accepted.
	Accepted int `json:"accepted"`

	// Total is how many of the cases were tried.
	Total int `json:"total"`

	// AcceptRate is the share of the cases that were accepted.
	AcceptRate float64 `json:"accept_rate"`

	// CycleSeconds is the median of the time of the work.
	CycleSeconds int `json:"cycle_seconds"`

	// Money is what the way cost.
	Money float64 `json:"money"`

	// Cost is what one accepted outcome cost.
	//
	// The cost of an outcome is the cost of the work divided by the
	// number of the outcomes that were accepted: the cost of a way that
	// throws away most of its work is the cost of one good result.
	Cost float64 `json:"cost_per_outcome"`
}

// Compare says what the comparison came to.
//
// The comparison is by the value of the outcome: the share of the work
// that was accepted, the time it took and what it cost. The ways are
// told apart by the acceptance first — a way that makes more good work
// is better, whatever it cost — and the cost decides between the ways
// that make equally good work.
func Compare(experiment Experiment) Result {
	result := Result{Experiment: experiment.ID}

	for _, variant := range experiment.Variants {
		outcome := VariantResult{ID: variant.ID, Name: variant.Name}

		var cycles []int
		for _, run := range experiment.Runs {
			if run.VariantRef != variant.ID {
				continue
			}
			outcome.Total++
			if run.Outcome.Accepted {
				outcome.Accepted++
			}
			if run.Outcome.CycleSeconds > 0 {
				cycles = append(cycles, run.Outcome.CycleSeconds)
			}
			outcome.Money += run.Outcome.Cost.Money
		}

		if outcome.Total > 0 {
			outcome.AcceptRate = float64(outcome.Accepted) / float64(outcome.Total)
		}
		outcome.CycleSeconds = median(cycles)
		if outcome.Accepted > 0 {
			outcome.Cost = outcome.Money / float64(outcome.Accepted)
		}
		result.Variants = append(result.Variants, outcome)
	}

	if len(result.Variants) == 0 {
		result.Reason = "the experiment has no variants — nothing was compared"
		return result
	}

	if len(experiment.Variants) > 1 && !matched(experiment) {
		result.Reason = "insufficient evidence: compare the same reviewed cases with equal replication"
		return result
	}

	// The ways are told apart.
	//
	// The best is the one that was accepted most often; the ways that
	// were accepted equally often are told apart by the cost of one
	// accepted outcome, and the fastest of the rest is the third.
	sorted := make([]VariantResult, len(result.Variants))
	copy(sorted, result.Variants)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].AcceptRate != sorted[j].AcceptRate {
			return sorted[i].AcceptRate > sorted[j].AcceptRate
		}
		if sorted[i].Cost != sorted[j].Cost {
			return sorted[i].Cost < sorted[j].Cost
		}
		return sorted[i].CycleSeconds < sorted[j].CycleSeconds
	})

	best := sorted[0]

	if len(sorted) == 1 {
		result.Reason = "there is only one way — nothing was compared"
		result.Decisive = false
		return result
	}

	second := sorted[1]
	switch {
	case best.AcceptRate > second.AcceptRate:
		result.Reason = fmt.Sprintf(
			"%s was accepted %d of %d and %s was accepted %d of %d",
			best.Name, best.Accepted, best.Total,
			second.Name, second.Accepted, second.Total)
		result.Decisive = true
	case best.Cost < second.Cost:
		result.Reason = fmt.Sprintf(
			"both ways were accepted equally often, and %s cost %.4f against %.4f for one accepted outcome",
			best.Name, best.Cost, second.Cost)
		result.Decisive = best.Cost < second.Cost*0.9
	default:
		result.Reason = fmt.Sprintf(
			"the ways are the same: %d of %d against %d of %d, and the cost of one accepted outcome is the same",
			best.Accepted, best.Total, second.Accepted, second.Total)
		result.Decisive = false
	}
	if result.Decisive {
		result.Winner = best.ID
	}
	return result
}

// Every declared case must be represented equally in every arm.
func matched(e Experiment) bool {
	counts := map[string]map[string]int{}
	for _, v := range e.Variants {
		if v.ID == "" || counts[v.ID] != nil {
			return false
		}
		counts[v.ID] = map[string]int{}
		for _, c := range e.Cases {
			if _, ok := counts[v.ID][c.ID]; ok || c.ID == "" {
				return false
			}
			counts[v.ID][c.ID] = 0
		}
	}
	for _, r := range e.Runs {
		if _, ok := counts[r.VariantRef][r.CaseRef]; !ok || r.Outcome.Status == "unverified" {
			return false
		}
		counts[r.VariantRef][r.CaseRef]++
	}
	for _, c := range e.Cases {
		n := counts[e.Variants[0].ID][c.ID]
		for _, m := range counts {
			if n == 0 || m[c.ID] != n {
				return false
			}
		}
	}
	return len(e.Cases) > 0
}

// Say writes the result in words.
//
// The result is read by a person who decides what to do with it, and
// the decision needs the numbers and the verdict in words.
func Say(result Result) string {
	var b strings.Builder

	b.WriteString("The comparison of the ways of working\n\n")
	for _, variant := range result.Variants {
		b.WriteString(fmt.Sprintf("  %-24s %d of %d accepted, %s, %.4f per outcome\n",
			variant.Name, variant.Accepted, variant.Total,
			humanSeconds(variant.CycleSeconds), variant.Cost))
	}
	b.WriteString("\n")

	if result.Winner == "" {
		b.WriteString("  nobody won.\n")
	} else {
		b.WriteString("  the winner: " + result.Winner + "\n")
	}
	if result.Reason != "" {
		b.WriteString("  " + result.Reason + "\n")
	}
	if !result.Decisive && len(result.Variants) > 1 && !strings.HasPrefix(result.Reason, "insufficient evidence") {
		b.WriteString("  the difference is inside the noise — it is not a difference.\n")
	}
	return b.String()
}

// median says the median of the numbers.
func median(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int, len(values))
	copy(sorted, values)
	sort.Ints(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// humanSeconds says a time in seconds as a person reads it.
func humanSeconds(seconds int) string {
	if seconds <= 0 {
		return "no history"
	}
	if seconds < 60 {
		return fmt.Sprintf("%d second(s)", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d minute(s)", seconds/60)
	}
	return fmt.Sprintf("%d hour(s)", seconds/3600)
}
