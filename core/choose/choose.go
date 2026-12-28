// Package choose chooses the executor by the result.
//
// The system does not choose the way of working by habit and not by the
// opinion of a person: it chooses by **what came of it**. The way that
// made more good work, at the same risk, wins — and the way that lost is
// remembered, so that the machine does not repeat it.
//
// The choice is a fact of the work and it is written down with the
// attempt: the cost and the quality of the work are read out of it.
//
// Three rules govern the choice, and they are in this order:
//
//   - the **risk** comes first: a way that does more harm than another
//     way is not chosen, whatever it brought;
//   - the **result** comes second: the way that made more good work wins;
//   - the **cost** comes last: between two ways that brought the same,
//     the cheaper one wins.
//
// A way that was never tried is not chosen: the machine does not guess,
// and the person of the machine says which way is worth trying.
package choose

import (
	"fmt"
	"sort"
	"strings"
)

// Way is one way of doing the work.
//
// The way is the whole of it: the model that thinks, the executor that
// runs, the harness that does.
type Way struct {
	// ID is the identity of the way.
	ID string `json:"id"`

	// Name is the name of the way, as the person wrote it.
	Name string `json:"name"`

	// Model is the model that thinks.
	Model string `json:"model,omitempty"`

	// Executor is the place the work is done: local or k8s.
	Executor string `json:"executor,omitempty"`

	// Harness is the program that does the work.
	Harness string `json:"harness,omitempty"`
}

// Score is what one way brought.
//
// The score is not an opinion: every field of it is a number that was
// measured.
type Score struct {
	// WayRef is the way the score is of.
	WayRef string `json:"way_ref"`

	// Tried is how many of the cases were tried by this way.
	Tried int `json:"tried"`

	// Accepted is how many of the cases were accepted by a person.
	Accepted int `json:"accepted"`

	// Risk is the risk the way carries.
	//
	// The risk is the greatest risk of the work it did: a way that once
	// did something risky is a risky way, even if it also did good
	// work.
	Risk int `json:"risk"`

	// Money is what the way cost.
	Money float64 `json:"money"`

	// Seconds is the time the way took.
	Seconds int `json:"seconds"`
}

// AcceptRate says the share of the work that was accepted.
//
// The share is the share of the **tried** work: a way that was tried
// once and accepted is not better than a way that was tried ten times
// and accepted nine.
func (s Score) AcceptRate() float64 {
	if s.Tried == 0 {
		return 0
	}
	return float64(s.Accepted) / float64(s.Tried)
}

// Cost says what one accepted outcome cost.
//
// The cost of an outcome is the cost of the work divided by the number
// of the outcomes that were accepted: the cost of a way that throws
// away most of its work is the cost of one good result.
func (s Score) Cost() float64 {
	if s.Accepted == 0 {
		return 0
	}
	return s.Money / float64(s.Accepted)
}

// Decision is what the choice came to.
type Decision struct {
	// Way is the way that was chosen.
	Way string `json:"way,omitempty"`

	// Reason is why this way and not another one.
	Reason string `json:"reason,omitempty"`

	// Considered are the ways that were weighed.
	Considered []string `json:"considered,omitempty"`

	// Candidates are the ways that could be chosen.
	//
	// A way that was never tried is a candidate, and not a choice: the
	// machine does not guess.
	Candidates []string `json:"candidates,omitempty"`
}

// Choose chooses the way by what came of it.
//
// The risk comes first: a way that carries more risk than the bound is
// not chosen, whatever it brought. The result comes second, and the
// cost comes last.
func Choose(ways []Way, scores []Score, riskBound int) Decision {
	decision := Decision{}

	// The ways that carry too much risk are not weighed.
	byID := map[string]Way{}
	for _, way := range ways {
		byID[way.ID] = way
	}

	eligible := make([]Score, 0, len(scores))
	for _, score := range scores {
		decision.Considered = append(decision.Considered, score.WayRef)
		if _, known := byID[score.WayRef]; !known || score.Risk < 0 || score.Risk > riskBound || score.Accepted <= 0 || score.Accepted > score.Tried || score.Money < 0 || score.Seconds < 0 {
			continue
		}
		if score.Tried == 0 {
			continue
		}
		eligible = append(eligible, score)
	}

	// The way that was never tried is a candidate, and not a choice.
	for _, way := range ways {
		tried := false
		for _, score := range scores {
			if score.WayRef == way.ID && score.Tried > 0 {
				tried = true
				break
			}
		}
		if !tried {
			decision.Candidates = append(decision.Candidates, way.ID)
		}
	}

	if len(eligible) == 0 {
		decision.Reason = "no way was tried within the bound of the risk"
		return decision
	}

	// The ways are told apart.
	//
	// The result comes first: the way that made more good work wins.
	// The cost comes between two ways that brought the same.
	sorted := make([]Score, len(eligible))
	copy(sorted, eligible)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].AcceptRate() != sorted[j].AcceptRate() {
			return sorted[i].AcceptRate() > sorted[j].AcceptRate()
		}
		if sorted[i].Cost() != sorted[j].Cost() {
			return sorted[i].Cost() < sorted[j].Cost()
		}
		return sorted[i].Duration() < sorted[j].Duration()
	})

	best := sorted[0]
	decision.Way = best.WayRef

	if len(sorted) == 1 {
		decision.Reason = fmt.Sprintf(
			"%s is the only way within the bound of the risk: %d of %d accepted",
			nameOf(byID, best.WayRef), best.Accepted, best.Tried)
		return decision
	}

	second := sorted[1]
	switch {
	case best.AcceptRate() > second.AcceptRate():
		decision.Reason = fmt.Sprintf(
			"%s was accepted %d of %d and %s was accepted %d of %d",
			nameOf(byID, best.WayRef), best.Accepted, best.Tried,
			nameOf(byID, second.WayRef), second.Accepted, second.Tried)
	case best.Cost() < second.Cost():
		decision.Reason = fmt.Sprintf(
			"both ways were accepted equally often, and %s cost %.4f against %.4f for one accepted outcome",
			nameOf(byID, best.WayRef), best.Cost(), second.Cost())
	case best.Duration() < second.Duration():
		decision.Reason = fmt.Sprintf("same acceptance and cost, %.2f versus %.2f seconds per accepted outcome", best.Duration(), second.Duration())
	default:
		decision.Reason = "the ways are the same"
	}
	return decision
}

// Say writes the decision in words.
//
// The person of the machine reads the decision before it is acted on, and
// the decision needs the reasons in words.
func Say(decision Decision) string {
	var b strings.Builder

	if decision.Way == "" {
		b.WriteString("The machine did not choose.\n")
		if decision.Reason != "" {
			b.WriteString("  " + decision.Reason + "\n")
		}
		if len(decision.Candidates) > 0 {
			b.WriteString("  the ways that were never tried: " +
				strings.Join(decision.Candidates, ", ") + "\n")
			b.WriteString("  the machine does not guess: a way must be tried once\n")
		}
		return b.String()
	}

	b.WriteString("The machine chose: " + decision.Way + "\n")
	if decision.Reason != "" {
		b.WriteString("  " + decision.Reason + "\n")
	}
	if len(decision.Candidates) > 0 {
		b.WriteString("  the ways that were never tried: " +
			strings.Join(decision.Candidates, ", ") + "\n")
		b.WriteString("  the machine does not guess: a way must be tried once\n")
	}
	return b.String()
}

// nameOf says the name of the way.
func nameOf(ways map[string]Way, id string) string {
	if way, found := ways[id]; found && way.Name != "" {
		return way.Name
	}
	return id
}

// Duration includes time spent on rework, normalized per accepted outcome.
func (s Score) Duration() float64 {
	if s.Accepted == 0 {
		return 0
	}
	return float64(s.Seconds) / float64(s.Accepted)
}
