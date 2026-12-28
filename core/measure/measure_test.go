package measure

import (
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

func TestTheMachineSaysThatItDidNotPay(t *testing.T) {
	value := 1.0
	report := Of([]Outcome{
		{Accepted: true, BusinessValue: &value, Cost: Cost{Money: 1.5, Currency: "USD", UsageMeasured: "harness"}},
	})
	if report.Paid == nil || *report.Paid || !strings.Contains(Say(report), "did not pay") {
		t.Fatalf("loss hidden: %+v", report)
	}
}

func TestTheMachineDoesNotSayThatItPaidWithoutTheCost(t *testing.T) {
	report := Of([]Outcome{{Accepted: true, CycleSeconds: 100}})
	if report.Paid != nil || !strings.Contains(Say(report), "return unknown") {
		t.Fatalf("unpriced outcome treated as a financial result: %+v", report)
	}
}

func TestTheMachineSaysThatItPaid(t *testing.T) {
	value := 3.0
	report := Of([]Outcome{
		{Accepted: true, BusinessValue: &value, Cost: Cost{Money: 1.5, Currency: "USD", UsageMeasured: "harness"}},
	})
	if report.Paid == nil || !*report.Paid || !strings.Contains(Say(report), "the machine paid") {
		t.Fatalf("owner value and measured cost ignored: %+v", report)
	}
}

func TestTheWorkThatWasDoneAgainWasPaidForTwice(t *testing.T) {
	unit := Cost{Money: 1, Currency: "USD", UsageMeasured: "harness"}
	report := Of([]Outcome{
		{Accepted: true, Reworked: true, Cost: TotalCost([]Cost{unit, unit})},
		{Accepted: false, Cost: unit},
	})
	if report.Reworked != 1 || report.CostPerAccepted == nil || *report.CostPerAccepted != 3 {
		t.Fatalf("missing retry or failed work in unit cost: %+v", report)
	}
	if report.Paid != nil {
		t.Fatal("a measured cost does not establish business value")
	}
}

func TestMeasureRejectsIncompleteCosts(t *testing.T) {
	measured := AttemptCost(types.Run{TokensIn: 1000, UsageMeasured: "harness", Currency: "USD", CostPer1k: 3})
	for _, other := range []types.Run{
		{TokensOut: 10, UsageMeasured: "estimated", Currency: "USD", CostPer1k: 1},
		{TokensOut: 10, UsageMeasured: "harness", Currency: "EUR", CostPer1k: 1},
		{TokensOut: 10, UsageMeasured: "harness"},
	} {
		o := Of([]Outcome{{Accepted: true, Cost: measured}, {Cost: AttemptCost(other)}})
		if o.CostPerAccepted != nil || o.Paid != nil || o.Cost.Money != 0 {
			t.Fatalf("partial cost reported as measured: %+v", o)
		}
	}
}

func TestMeasureSeparatesPrepaidAndUnknownRates(t *testing.T) {
	o := Of([]Outcome{{Accepted: true, Cost: AttemptCost(types.Run{TokensOut: 10, UsageMeasured: "harness", Currency: "USD"})}})
	if o.CostPerAccepted == nil || *o.CostPerAccepted != 0 || o.Paid != nil || o.Cost.CostPer1k == nil {
		t.Fatalf("prepaid marginal cost lost or mistaken for a return: %+v", o)
	}
}

func TestMeasureHistoryPreservesDuration(t *testing.T) {
	got := FromHistory([]types.HistoryEntry{{TaskRef: "T-1", Seconds: 12, ExecutedAt: "2026-01-01T00:00:00Z"}}, nil)
	if len(got) != 1 || got[0].CycleSeconds != 12 {
		t.Fatalf("wrong forecast duration: %+v", got)
	}
}

func TestMeasureMedianIncludesZeroAndRetainsHalfSeconds(t *testing.T) {
	report := Of([]Outcome{{CycleSeconds: -1}, {CycleSeconds: 0}, {CycleSeconds: 5}})
	if report.CycleSeconds == nil || *report.CycleSeconds != 2.5 {
		t.Fatalf("missing interval or rounded median changed the result: %s", Say(report))
	}
}

func TestMeasureDisplaysPriceBasisWithoutClaimingEstimatedSpend(t *testing.T) {
	out := Say(Of([]Outcome{{Cost: AttemptCost(types.Run{
		TokensIn: 200, UsageMeasured: "estimated", Currency: "USD", CostPer1k: 0.25,
	})}}))
	if !strings.Contains(out, "estimated") || !strings.Contains(out, "0.25 USD") || strings.Contains(out, "usage cost:") {
		t.Fatalf("estimated usage and known rate misreported: %s", out)
	}
	if out := Say(Of(nil)); strings.Contains(out, "0 in, 0 out") {
		t.Fatalf("absent token data reported as zero: %s", out)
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

	if report.CycleSeconds == nil || *report.CycleSeconds != 10 {
		t.Fatalf("the cycle time must be the median, got %+v", report)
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
		{Accepted: true, Cost: Cost{TokensIn: 1000, TokensOut: 500, Seconds: 30, Money: 0.5, Currency: "USD", UsageMeasured: "harness"}},
		{Accepted: true, Cost: Cost{TokensIn: 2000, TokensOut: 700, Seconds: 40, Money: 0.7, Currency: "USD", UsageMeasured: "harness"}},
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

	if report.Paid != nil {
		t.Fatal("the machine must not say that it paid about nothing")
	}
	if !strings.Contains(report.Reason, "no work") {
		t.Fatalf("the reason must say that there is no work, got %q", report.Reason)
	}
}
