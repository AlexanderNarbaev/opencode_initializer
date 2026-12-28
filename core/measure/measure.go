// Package measure summarizes task timelines, retries, linked incidents and
// recorded run costs. A financial return also requires an owner valuation.
package measure

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

// Outcome is what the measure reads out of the machine.
//
// The outcome is of one task, and it is the answer of three questions:
// how long it took, what it cost, and what it brought.
type Outcome struct {
	// Private comparison keys are omitted from the public measurement report.
	AssessmentKey string `json:"-"`
	Reviewed      bool   `json:"-"`

	// TaskRef is the task the outcome is of.
	TaskRef string `json:"task_ref"`

	// Labels are the words that group the tasks.
	Labels []string `json:"labels,omitempty"`

	// RequirementRef is the requirement the work carried.
	RequirementRef string `json:"requirement_ref,omitempty"`

	// Model is the model that did the work.
	Model string `json:"model,omitempty"`

	// Accepted says whether a person accepted the work.
	Accepted bool `json:"accepted"`

	// LeadSeconds is how long the work waited from the moment it was
	// wanted to the moment it was accepted.
	LeadSeconds *int `json:"lead_seconds"`

	// CycleSeconds is the final task cycle duration, or -1 when unknown.
	CycleSeconds int `json:"cycle_seconds"`

	// ReviewSeconds is how long the work waited for a person.
	ReviewSeconds *int `json:"review_seconds"`

	Status   string `json:"status,omitempty"`
	Attempts int    `json:"attempts,omitempty"`

	// Reworked says whether the work was done again.
	Reworked bool `json:"reworked"`

	// Defects are linked incident IDs. Links alone do not imply a production escape.
	Defects []string `json:"defects,omitempty"`

	// Cost is what the work cost: the tokens of the model, the seconds
	// of the machine and the money that was paid for it.
	Cost Cost `json:"cost"`

	// Business says what the work brought to the organization.
	Business string `json:"business,omitempty"`
	// BusinessValue is an optional owner valuation in the same currency as Cost.
	BusinessValue *float64 `json:"business_value,omitempty"`
}

// Cost holds recorded usage. Money is the marginal token cost at the run's
// unit price, excluding any fixed subscription or infrastructure costs.
type Cost struct {
	// TokensIn are the tokens the model read.
	TokensIn int `json:"tokens_in,omitempty"`

	// TokensOut are the tokens the model wrote.
	TokensOut int `json:"tokens_out,omitempty"`

	// Seconds are the seconds of the machine the work took.
	Seconds int `json:"seconds,omitempty"`

	// Money is what the work cost, in the money of the organization.
	Money          float64  `json:"money,omitempty"`
	EstimatedMoney *float64 `json:"estimated_money,omitempty"`

	// Currency is the money the cost is in.
	Currency      string   `json:"currency,omitempty"`
	CostPer1k     *float64 `json:"cost_per_1k,omitempty"`
	UsageMeasured string   `json:"usage_measured,omitempty"`
}

// Experiment outcomes use integer cycle times. The report also needs to
// distinguish a missing interval from work completed in the same second.
func (o Outcome) MarshalJSON() ([]byte, error) {
	type data Outcome
	var cycle *int
	if o.CycleSeconds >= 0 {
		cycle = &o.CycleSeconds
	}
	return json.Marshal(struct {
		data
		Cycle *int `json:"cycle_seconds"`
	}{data(o), cycle})
}

type Report struct {
	Outcomes        []Outcome `json:"outcomes"`
	Count           int       `json:"count"`
	Accepted        int       `json:"accepted"`
	LeadSeconds     *float64  `json:"lead_seconds"`
	CycleSeconds    *float64  `json:"cycle_seconds"`
	ReviewSeconds   *float64  `json:"review_seconds"`
	Reworked        int       `json:"reworked"`
	Defects         int       `json:"defects"`
	Cost            Cost      `json:"cost"`
	CostPerAccepted *float64  `json:"cost_per_accepted,omitempty"`
	Paid            *bool     `json:"paid"`
	Reason          string    `json:"reason"`
}

// Elapsed preserves measured zero durations and rejects unavailable intervals.
func Elapsed(from, to string) *int {
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return nil
	}
	end, err := time.Parse(time.RFC3339, to)
	if err != nil || end.Before(start) {
		return nil
	}
	// Sub can saturate on long intervals. A floating-point conversion
	// can also round the last nanosecond up to the next whole second.
	whole := end.Unix() - start.Unix()
	if end.Nanosecond() < start.Nanosecond() {
		whole--
	}
	seconds := int(whole)
	if int64(seconds) != whole {
		return nil
	}
	return &seconds
}

func AttemptCost(run types.Run) Cost {
	c := Cost{TokensIn: run.TokensIn, TokensOut: run.TokensOut, UsageMeasured: run.UsageMeasured}
	if elapsed := Elapsed(run.StartedAt, run.FinishedAt); elapsed != nil {
		c.Seconds = *elapsed
	}
	if run.Currency != "" {
		c.Currency = run.Currency
		c.CostPer1k = &run.CostPer1k
		amount := (float64(run.TokensIn) + float64(run.TokensOut)) * run.CostPer1k / 1000
		switch run.UsageMeasured {
		case "harness":
			c.Money = amount
		case "estimated":
			c.EstimatedMoney = &amount
		}
	}
	return c
}

// A sum is reportable only when every component is measured in one currency.
// Preserve the common unit price, including an explicit zero for prepaid usage.
func TotalCost(costs []Cost) Cost {
	if len(costs) == 0 {
		return Cost{UsageMeasured: "unknown"}
	}
	total := Cost{Currency: costs[0].Currency, CostPer1k: costs[0].CostPer1k, UsageMeasured: costs[0].UsageMeasured}
	var estimated float64
	completeEstimate := true
	for _, c := range costs {
		if c.EstimatedMoney == nil {
			completeEstimate = false
		} else {
			estimated += *c.EstimatedMoney
		}
		total.TokensIn += c.TokensIn
		total.TokensOut += c.TokensOut
		total.Seconds += c.Seconds
		total.Money += c.Money
		if c.UsageMeasured != total.UsageMeasured {
			total.UsageMeasured = "mixed"
		}
		if c.Currency != total.Currency {
			total.Currency = ""
		}
		if c.CostPer1k == nil || total.CostPer1k == nil || *c.CostPer1k != *total.CostPer1k {
			total.CostPer1k = nil
		}
	}
	if total.UsageMeasured == "" {
		total.UsageMeasured = "unknown"
	}
	if total.Currency == "" {
		total.CostPer1k = nil
	}
	if total.Currency == "" || total.UsageMeasured != "harness" {
		total.Money = 0
	}
	if total.Currency != "" && total.UsageMeasured == "estimated" && completeEstimate {
		total.EstimatedMoney = &estimated
	}
	return total
}

func Of(outcomes []Outcome) Report {
	r := Report{Outcomes: outcomes, Count: len(outcomes)}
	var leads, cycles, reviews []int
	var costs []Cost
	incidents := map[string]bool{}
	valued := true
	var value float64
	for _, o := range outcomes {
		if o.Accepted {
			r.Accepted++
		}
		if o.Reworked {
			r.Reworked++
		}
		for _, id := range o.Defects {
			incidents[id] = true
		}
		if o.LeadSeconds != nil {
			leads = append(leads, *o.LeadSeconds)
		}
		if o.CycleSeconds >= 0 {
			cycles = append(cycles, o.CycleSeconds)
		}
		if o.ReviewSeconds != nil {
			reviews = append(reviews, *o.ReviewSeconds)
		}
		if o.BusinessValue == nil {
			valued = false
		} else {
			value += *o.BusinessValue
		}
		costs = append(costs, o.Cost)
	}
	r.Defects = len(incidents)
	r.LeadSeconds = median(leads)
	r.CycleSeconds = median(cycles)
	r.ReviewSeconds = median(reviews)
	r.Cost = TotalCost(costs)
	priced := r.Cost.Currency != "" && r.Cost.UsageMeasured == "harness"
	if priced && r.Accepted > 0 {
		price := r.Cost.Money / float64(r.Accepted)
		r.CostPerAccepted = &price
	}
	switch {
	case r.Count == 0:
		r.Reason = "there is no work to assess"
	case !priced:
		r.Reason = "measured usage and a common price currency are required for all attempts"
	case !valued:
		r.Reason = "business value has not been supplied for all outcomes"
	default:
		paid := value > r.Cost.Money
		r.Paid = &paid
		r.Reason = fmt.Sprintf("owner valuation %.4f, measured usage cost %.4f %s", value, r.Cost.Money, r.Cost.Currency)
		if !paid {
			r.Reason += ". Consider a manual workflow"
		}
	}
	return r
}

func median(values []int) *float64 {
	if len(values) == 0 {
		return nil
	}
	sort.Ints(values)
	middle := len(values) / 2
	v := float64(values[middle])
	if len(values)%2 == 0 {
		// The sum can require an extra bit. Converting the operands
		// separately can also erase a small difference across zero.
		sum := big.NewInt(int64(values[middle-1]))
		sum.Add(sum, big.NewInt(int64(values[middle])))
		v, _ = sum.Float64()
		v /= 2
	}
	return &v
}

func Say(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The outcome of the work\n\n  tasks: %d, accepted: %d, reworked: %d, linked incidents: %d\n", r.Count, r.Accepted, r.Reworked, r.Defects)
	fmt.Fprintf(&b, "  medians in seconds: lead %s, cycle %s, review %s\n", duration(r.LeadSeconds), duration(r.CycleSeconds), duration(r.ReviewSeconds))
	if r.Cost.UsageMeasured == "unknown" {
		b.WriteString("  token usage unknown\n")
	} else {
		fmt.Fprintf(&b, "  tokens (%s): %d in, %d out\n", r.Cost.UsageMeasured, r.Cost.TokensIn, r.Cost.TokensOut)
	}
	if r.Cost.CostPer1k != nil {
		fmt.Fprintf(&b, "  unit price: %g %s per 1,000 tokens\n", *r.Cost.CostPer1k, r.Cost.Currency)
	}
	if r.Cost.Currency != "" && r.Cost.UsageMeasured == "harness" {
		fmt.Fprintf(&b, "  usage cost: %.6f %s\n", r.Cost.Money, r.Cost.Currency)
	}
	if r.Cost.EstimatedMoney != nil {
		fmt.Fprintf(&b, "  estimated token charge: %.6f %s\n", *r.Cost.EstimatedMoney, r.Cost.Currency)
	}
	if r.CostPerAccepted != nil {
		fmt.Fprintf(&b, "  usage cost per accepted task: %.6f %s\n", *r.CostPerAccepted, r.Cost.Currency)
	}
	switch {
	case r.Paid == nil:
		b.WriteString("  return unknown. ")
	case *r.Paid:
		b.WriteString("  the machine paid. ")
	default:
		b.WriteString("  the machine did not pay. ")
	}
	b.WriteString(r.Reason + "\n")
	return b.String()
}

func duration(seconds *float64) string {
	if seconds == nil {
		return "unknown"
	}
	return fmt.Sprint(*seconds)
}

// FromHistory retains the original duration for imported forecast entries.
func FromHistory(entries []types.HistoryEntry, accepted map[string]bool) []Outcome {
	out := make([]Outcome, 0, len(entries))
	for _, entry := range entries {
		out = append(out, Outcome{TaskRef: entry.TaskRef, Labels: entry.Labels, Accepted: accepted[entry.TaskRef], CycleSeconds: entry.Seconds})
	}
	return out
}
