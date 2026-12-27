package measure

import (
	"strings"
	"testing"
)

// The machine says that it did not pay.
//
// The point of measuring at all: a system that can only report success
// is a system that reports nothing. The machine must be able to say
// that the work it made was not worth making.
func TestTheMachineSaysThatItDidNotPay(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: false, CycleSeconds: 100},
		{Accepted: false, CycleSeconds: 120},
		{Accepted: true, CycleSeconds: 90},
	})

	if report.Paid {
		t.Fatalf("the machine must not say that it paid: %+v", report)
	}
	if !strings.Contains(report.Reason, "not good enough") {
		t.Fatalf("the reason must say why the machine did not pay, got %q", report.Reason)
	}
	if !strings.Contains(Say(report), "did not pay") {
		t.Fatal("the report must say that the machine did not pay")
	}
}

// The machine does not say that it paid when it does not know what the
// work cost.
//
// The honesty comes before the good news: a machine that says it paid
// without knowing its cost is a machine that says nothing.
func TestTheMachineDoesNotSayThatItPaidWithoutTheCost(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: true, CycleSeconds: 100},
		{Accepted: true, CycleSeconds: 120},
	})

	if report.Paid {
		t.Fatalf("the machine must not say that it paid without the cost: %+v", report)
	}
	if !strings.Contains(report.Reason, "cost of the work is not written down") {
		t.Fatalf("the reason must say that the cost is unknown, got %q", report.Reason)
	}
}

// The machine says that it paid when the work was accepted and the cost
// is known.
func TestTheMachineSaysThatItPaid(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: true, CycleSeconds: 100, Cost: Cost{Money: 1.5, Currency: "USD"}},
		{Accepted: true, CycleSeconds: 120, Cost: Cost{Money: 2.0, Currency: "USD"}},
	})

	if !report.Paid {
		t.Fatalf("the machine must say that it paid: %+v", report)
	}
	if !strings.Contains(Say(report), "the machine paid") {
		t.Fatal("the report must say that the machine paid")
	}
}

// The work that had to be done again is the work that was paid for
// twice.
//
// The rework is the measure that says the machine produced work that
// did not hold.
func TestTheWorkThatWasDoneAgainWasPaidForTwice(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: true, Reworked: true, Cost: Cost{Money: 1}},
		{Accepted: true, Reworked: true, Cost: Cost{Money: 1}},
		{Accepted: true, Reworked: true, Cost: Cost{Money: 1}},
	})

	if report.Paid {
		t.Fatalf("the machine must not say that it paid: %+v", report)
	}
	if !strings.Contains(report.Reason, "paid for the work twice") {
		t.Fatalf("the reason must say about the rework, got %q", report.Reason)
	}
}

// The forecast of the machine is built on the median, and not on the
// average.
//
// The work that took a day does not decide what the work of the week
// costs, and a forecast that is built on the average is a forecast that
// lies.
func TestTheMedianIsNotTheAverage(t *testing.T) {
	report := Of([]Outcome{
		{CycleSeconds: 10},
		{CycleSeconds: 10},
		{CycleSeconds: 10},
		{CycleSeconds: 100000},
	})

	if report.CycleSeconds != 10 {
		t.Fatalf("the cycle time must be the median, got %d", report.CycleSeconds)
	}
}

// The defects that came out of the work are counted.
//
// The defect escape rate is the measure that says whether the work was
// good — and the work that was accepted and came back as a defect was
// not good.
func TestTheDefectsAreCounted(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: true, Defects: []string{"INC-001"}, Cost: Cost{Money: 1}},
		{Accepted: true, Defects: []string{"INC-002", "INC-003"}, Cost: Cost{Money: 1}},
	})

	if report.Defects != 3 {
		t.Fatalf("the defects must be counted, got %d", report.Defects)
	}
}

// The report says what the work cost in three things at once.
//
// The tokens of the model, the seconds of the machine and the money.
func TestTheReportSaysWhatTheWorkCost(t *testing.T) {
	report := Of([]Outcome{
		{Accepted: true, Cost: Cost{TokensIn: 1000, TokensOut: 500, Seconds: 30, Money: 0.5}},
		{Accepted: true, Cost: Cost{TokensIn: 2000, TokensOut: 700, Seconds: 40, Money: 0.7}},
	})

	if report.Cost.TokensIn != 3000 || report.Cost.TokensOut != 1200 {
		t.Fatalf("the tokens must be counted, got %+v", report.Cost)
	}
	if report.Cost.Seconds != 70 {
		t.Fatalf("the seconds must be counted, got %d", report.Cost.Seconds)
	}
	if report.Cost.Money < 1.19 || report.Cost.Money > 1.21 {
		t.Fatalf("the money must be counted, got %f", report.Cost.Money)
	}
}

// The report of nothing says that there is nothing to judge.
//
// An empty report that says the machine paid is a report that says
// nothing.
func TestTheReportOfNothingSaysNothing(t *testing.T) {
	report := Of(nil)

	if report.Paid {
		t.Fatal("the machine must not say that it paid about nothing")
	}
	if !strings.Contains(report.Reason, "no work") {
		t.Fatalf("the reason must say that there is no work, got %q", report.Reason)
	}
}
