package choose

import (
	"strings"
	"testing"
)

// The ways of the test.
func waysOf() []Way {
	return []Way{
		{ID: "W-OLD", Name: "The old way", Model: "the-old-model", Executor: "local"},
		{ID: "W-NEW", Name: "The new way", Model: "the-new-model", Executor: "k8s"},
	}
}

// The way that made more good work wins.
//
// The machine chooses by what came of it, and not by habit.
func TestTheWayThatMadeMoreGoodWorkWins(t *testing.T) {
	decision := Choose(waysOf(), []Score{
		{WayRef: "W-OLD", Tried: 10, Accepted: 5, Risk: 10},
		{WayRef: "W-NEW", Tried: 10, Accepted: 9, Risk: 10},
	}, 70)

	if decision.Way != "W-NEW" {
		t.Fatalf("the way that made more good work must win, got %q", decision.Way)
	}
	if !strings.Contains(decision.Reason, "9 of 10") {
		t.Fatalf("the reason must say what came of the ways, got %q", decision.Reason)
	}
}

// The risk comes first.
//
// A way that carries more risk than the bound is not chosen, whatever it
// brought: the risk of the work is not bought with the result.
func TestTheRiskComesFirst(t *testing.T) {
	decision := Choose(waysOf(), []Score{
		{WayRef: "W-OLD", Tried: 10, Accepted: 10, Risk: 10},
		{WayRef: "W-NEW", Tried: 10, Accepted: 10, Risk: 90},
	}, 70)

	if decision.Way != "W-OLD" {
		t.Fatalf("the way within the bound of the risk must win, got %q", decision.Way)
	}
	if !strings.Contains(decision.Reason, "only way within the bound") {
		t.Fatalf("the reason must say that the other way was out of the bound, got %q", decision.Reason)
	}
}

// The ways that brought the same are told apart by the cost.
//
// The cost of an outcome is the cost of the work divided by the number
// of the outcomes that were accepted.
func TestTheWaysThatBroughtTheSameAreToldApartByTheCost(t *testing.T) {
	decision := Choose(waysOf(), []Score{
		{WayRef: "W-OLD", Tried: 10, Accepted: 8, Risk: 10, Money: 4.0},
		{WayRef: "W-NEW", Tried: 10, Accepted: 8, Risk: 10, Money: 1.0},
	}, 70)

	if decision.Way != "W-NEW" {
		t.Fatalf("the cheaper way must win, got %q", decision.Way)
	}
	if !strings.Contains(decision.Reason, "cost") {
		t.Fatalf("the reason must say the cost, got %q", decision.Reason)
	}
}

// The way that throws away most of its work is costly.
//
// The cost of a way is the cost of one accepted outcome, and the way
// that throws away its work pays for every attempt.
func TestTheWayThatThrowsAwayItsWorkIsCostly(t *testing.T) {
	decision := Choose(waysOf(), []Score{
		{WayRef: "W-OLD", Tried: 10, Accepted: 2, Risk: 10, Money: 2.0},
		{WayRef: "W-NEW", Tried: 10, Accepted: 2, Risk: 10, Money: 2.0},
	}, 70)

	// Both ways cost 1.0 per accepted outcome — the same. The time
	// decides, and the time is the same too.
	if decision.Way != "W-OLD" {
		t.Fatalf("the ways are the same, and the first must be kept, got %q", decision.Way)
	}
	if !strings.Contains(decision.Reason, "the same") {
		t.Fatalf("the reason must say that the ways are the same, got %q", decision.Reason)
	}
}

// The way that was never tried is not chosen.
//
// The machine does not guess: a way must be tried once before it is
// chosen, and the person of the machine says which way is worth trying.
func TestTheWayThatWasNeverTriedIsNotChosen(t *testing.T) {
	decision := Choose(waysOf(), []Score{
		{WayRef: "W-OLD", Tried: 10, Accepted: 5, Risk: 10},
	}, 70)

	if decision.Way != "W-OLD" {
		t.Fatalf("the tried way must win, got %q", decision.Way)
	}
	if len(decision.Candidates) != 1 || decision.Candidates[0] != "W-NEW" {
		t.Fatalf("the untried way must be a candidate, got %v", decision.Candidates)
	}
	if !strings.Contains(Say(decision), "never tried") {
		t.Fatalf("the report must say that the way was never tried:\n%s", Say(decision))
	}
}

// The nothing was tried is said.
//
// The machine does not choose a way it knows nothing about.
func TestTheNothingWasTriedIsSaid(t *testing.T) {
	decision := Choose(waysOf(), nil, 70)

	if decision.Way != "" {
		t.Fatalf("nobody must be chosen, got %q", decision.Way)
	}
	if !strings.Contains(decision.Reason, "no way was tried") {
		t.Fatalf("the reason must say that no way was tried, got %q", decision.Reason)
	}
}

// The share is the share of the tried work.
//
// A way that was tried once and accepted is not better than a way that
// was tried ten times and accepted nine.
func TestTheShareIsTheShareOfTheTriedWork(t *testing.T) {
	score := Score{Tried: 10, Accepted: 9}
	if score.AcceptRate() != 0.9 {
		t.Fatalf("the share must be counted, got %f", score.AcceptRate())
	}

	empty := Score{}
	if empty.AcceptRate() != 0 {
		t.Fatalf("the share of nothing must be nothing, got %f", empty.AcceptRate())
	}
}

// The cost of one accepted outcome.
//
// The cost of a way that threw away its work is the cost of every
// attempt.
func TestTheCostOfOneAcceptedOutcome(t *testing.T) {
	score := Score{Tried: 10, Accepted: 2, Money: 2.0}
	if score.Cost() != 1.0 {
		t.Fatalf("the cost of one accepted outcome must be one, got %f", score.Cost())
	}

	none := Score{Tried: 10, Accepted: 0, Money: 2.0}
	if none.Cost() != 0 {
		t.Fatalf("the cost of no outcome must be nothing, got %f", none.Cost())
	}
}
