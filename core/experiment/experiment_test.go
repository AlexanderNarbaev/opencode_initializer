package experiment

import (
	"strings"
	"testing"

	"opencode-initializer/core/measure"
)

// The experiment of the test.
func experimentOf(runs []Run) Experiment {
	return Experiment{
		ID:   "EXP-TEST",
		Name: "The comparison of the test",
		Variants: []Variant{
			{ID: "V-OLD", Name: "The old way", Model: "the-old-model"},
			{ID: "V-NEW", Name: "The new way", Model: "the-new-model"},
		},
		Cases: []Case{{ID: "CASE-001", Title: "the work of the test"}},
		Runs:  runs,
	}
}

// The way that makes more good work wins.
//
// The acceptance comes first: a way that makes more good work is better,
// whatever it cost.
func TestTheWayThatMakesMoreGoodWorkWins(t *testing.T) {
	result := Compare(experimentOf([]Run{
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: false, CycleSeconds: 100}},
		{CaseRef: "CASE-001", VariantRef: "V-NEW",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100}},
	}))

	if result.Winner != "V-NEW" {
		t.Fatalf("the way that was accepted must win, got %q", result.Winner)
	}
	if !result.Decisive {
		t.Fatal("the difference must be decisive")
	}
}

// The ways that make equally good work are told apart by the cost.
//
// The cost of one accepted outcome is the cost of the work divided by
// the number of the outcomes that were accepted.
func TestTheWaysThatMakeEquallyGoodWorkAreToldApartByTheCost(t *testing.T) {
	result := Compare(experimentOf([]Run{
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 2.0}}},
		{CaseRef: "CASE-001", VariantRef: "V-NEW",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 0.5}}},
	}))

	if result.Winner != "V-NEW" {
		t.Fatalf("the cheaper way must win, got %q", result.Winner)
	}
	if !result.Decisive {
		t.Fatal("the difference in the cost must be decisive")
	}
}

// The difference that is inside the noise is not a difference.
//
// An experiment that calls noise a win is a machine that flatters
// itself, and the person who reads the report must be able to see that
// the ways are the same.
func TestTheDifferenceInsideTheNoiseIsNotADifference(t *testing.T) {
	result := Compare(experimentOf([]Run{
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.0}}},
		{CaseRef: "CASE-001", VariantRef: "V-NEW",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.02}}},
	}))

	if result.Decisive {
		t.Fatal("the difference inside the noise must not be decisive")
	}
	if !strings.Contains(Say(result), "inside the noise") {
		t.Fatalf("the report must say that the difference is noise:\n%s", Say(result))
	}
}

// The way that throws away most of its work is costly.
//
// The cost of a way is the cost of one accepted outcome, and the way
// that throws away its work pays for every attempt.
func TestTheWayThatThrowsAwayItsWorkIsCostly(t *testing.T) {
	result := Compare(experimentOf([]Run{
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: false, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.0}}},
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: false, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.0}}},
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.0}}},
		{CaseRef: "CASE-001", VariantRef: "V-NEW",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 100,
				Cost: measure.Cost{Money: 1.0}}},
	}))

	for _, variant := range result.Variants {
		if variant.ID != "V-OLD" {
			continue
		}
		if variant.AcceptRate != 1.0/3.0 {
			t.Fatalf("the share of the accepted must be counted, got %f", variant.AcceptRate)
		}
		if variant.Cost < 2.9 || variant.Cost > 3.1 {
			t.Fatalf("the cost of one accepted outcome must be three, got %f", variant.Cost)
		}
	}
}

// The experiment with one way compares nothing.
//
// There is nothing to compare, and the report says so.
func TestTheExperimentWithOneWayComparesNothing(t *testing.T) {
	result := Compare(Experiment{
		ID:       "EXP-TEST",
		Variants: []Variant{{ID: "V-ONLY", Name: "The only way"}},
	})
	if result.Decisive {
		t.Fatal("one way is not a comparison")
	}
	if !strings.Contains(result.Reason, "nothing was compared") {
		t.Fatalf("the reason must say that nothing was compared, got %q", result.Reason)
	}
}

// The experiment with no ways says that nobody won.
func TestTheExperimentWithNoWaysSaysThatNobodyWon(t *testing.T) {
	result := Compare(Experiment{ID: "EXP-TEST"})
	if result.Winner != "" {
		t.Fatalf("nobody must win, got %q", result.Winner)
	}
}

// The report says the numbers and the verdict.
//
// The person who reads the report decides what to do with it, and the
// decision needs both.
func TestTheReportSaysTheNumbersAndTheVerdict(t *testing.T) {
	result := Compare(experimentOf([]Run{
		{CaseRef: "CASE-001", VariantRef: "V-OLD",
			Outcome: measure.Outcome{Accepted: false, CycleSeconds: 100}},
		{CaseRef: "CASE-001", VariantRef: "V-NEW",
			Outcome: measure.Outcome{Accepted: true, CycleSeconds: 60}},
	}))

	report := Say(result)
	for _, needle := range []string{"The old way", "The new way", "1 of 1 accepted", "the winner"} {
		if !strings.Contains(report, needle) {
			t.Fatalf("the report must say %q:\n%s", needle, report)
		}
	}
}

func TestUnmatchedCasesNeverChooseAWinner(t *testing.T) {
	for _, other := range []string{"unlisted", "CASE-002"} {
		e := experimentOf([]Run{{CaseRef: "CASE-001", VariantRef: "V-OLD"}, {CaseRef: other, VariantRef: "V-NEW", Outcome: measure.Outcome{Accepted: true}}})
		e.Cases = append(e.Cases, Case{ID: "CASE-002"})
		if r := Compare(e); r.Decisive || r.Winner != "" {
			t.Errorf("incomparable: %+v", r)
		}
	}
}
