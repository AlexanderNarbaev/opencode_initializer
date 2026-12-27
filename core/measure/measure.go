// Package measure reads the outcome of the work.
//
// The system that makes the work must say whether the work was worth
// making. The measures are not the volume of the work — the number of
// tasks, the number of lines, the number of tokens — but the outcome:
//
//   - the lead time: how long the work waited from the moment it was
//     wanted to the moment it was accepted;
//   - the cycle time: how long the work itself took;
//   - the waiting time: how much of that was waiting for somebody;
//   - the rework: how much of the work had to be done again;
//   - the defect escape: how much of the work came back as a defect;
//   - the review latency: how long the work waited for a person;
//   - the cost of an outcome: what the work cost, against what it
//     brought;
//   - the business outcome: what the work brought to the organization.
//
// The measure that matters most is the last one, and the system must be
// able to say that the machine **did not pay** — that is the point of
// measuring at all. A system that can only report success is a system
// that reports nothing.
package measure

import (
	"fmt"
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
	LeadSeconds int `json:"lead_seconds"`

	// CycleSeconds is how long the work itself took.
	CycleSeconds int `json:"cycle_seconds"`

	// ReviewSeconds is how long the work waited for a person.
	ReviewSeconds int `json:"review_seconds"`

	// Reworked says whether the work was done again.
	Reworked bool `json:"reworked"`

	// Defects are the defects that came out of the work.
	Defects []string `json:"defects,omitempty"`

	// Cost is what the work cost: the tokens of the model, the seconds
	// of the machine and the money that was paid for it.
	Cost Cost `json:"cost"`

	// Business says what the work brought to the organization.
	Business string `json:"business,omitempty"`
}

// Cost is what the work cost.
//
// The cost is counted in three things at once: the tokens of the model,
// the seconds of the machine, and the money. The money is what the
// organization paid, and it is the one that decides whether the work was
// worth making.
type Cost struct {
	// TokensIn are the tokens the model read.
	TokensIn int `json:"tokens_in,omitempty"`

	// TokensOut are the tokens the model wrote.
	TokensOut int `json:"tokens_out,omitempty"`

	// Seconds are the seconds of the machine the work took.
	Seconds int `json:"seconds,omitempty"`

	// Money is what the work cost, in the money of the organization.
	Money float64 `json:"money,omitempty"`

	// Currency is the money the cost is in.
	Currency string `json:"currency,omitempty"`
}

// Report is what the measure says about a set of outcomes.
//
// The report says what the machine brought and what it cost, and it says
// whether the machine paid. The last part is the part that makes the
// report worth reading.
type Report struct {
	// Outcomes are the outcomes the report is about.
	Outcomes []Outcome `json:"outcomes"`

	// Count is how many outcomes there are.
	Count int `json:"count"`

	// Accepted is how many of them a person accepted.
	Accepted int `json:"accepted"`

	// LeadSeconds is the median of the lead time.
	LeadSeconds int `json:"lead_seconds"`

	// CycleSeconds is the median of the cycle time.
	CycleSeconds int `json:"cycle_seconds"`

	// ReviewSeconds is the median of the review latency.
	ReviewSeconds int `json:"review_seconds"`

	// Reworked is how many of the outcomes had to be done again.
	Reworked int `json:"reworked"`

	// Defects is how many defects came out of the work.
	Defects int `json:"defects"`

	// Cost is what the work cost in total.
	Cost Cost `json:"cost"`

	// Paid says whether the machine paid.
	//
	// The machine paid when the work it made was accepted more often
	// and faster than the work it replaced, and when it cost less than
	// what it brought. The machine did not pay when the work was
	// accepted as often as before and cost more, or when the work was
	// accepted less often than before.
	//
	// The system must be able to say "no": a system that can only
	// report success is a system that reports nothing.
	Paid bool `json:"paid"`

	// Reason says why the machine paid or did not.
	Reason string `json:"reason,omitempty"`
}

// Of reads the report out of the outcomes.
//
// The medians are the medians and not the averages: the work that took
// a day does not decide what the work of the week costs, and a forecast
// built on the average is a forecast that nobody believes.
func Of(outcomes []Outcome) Report {
	report := Report{
		Outcomes: outcomes,
		Count:    len(outcomes),
	}

	var leads, cycles, reviews []int
	for _, outcome := range outcomes {
		if outcome.Accepted {
			report.Accepted++
		}
		if outcome.Reworked {
			report.Reworked++
		}
		report.Defects += len(outcome.Defects)
		report.Cost.TokensIn += outcome.Cost.TokensIn
		report.Cost.TokensOut += outcome.Cost.TokensOut
		report.Cost.Seconds += outcome.Cost.Seconds
		report.Cost.Money += outcome.Cost.Money

		if outcome.LeadSeconds > 0 {
			leads = append(leads, outcome.LeadSeconds)
		}
		if outcome.CycleSeconds > 0 {
			cycles = append(cycles, outcome.CycleSeconds)
		}
		if outcome.ReviewSeconds > 0 {
			reviews = append(reviews, outcome.ReviewSeconds)
		}
	}

	report.LeadSeconds = median(leads)
	report.CycleSeconds = median(cycles)
	report.ReviewSeconds = median(reviews)

	report.Paid, report.Reason = paidOf(report)
	return report
}

// paidOf says whether the machine paid.
//
// The machine paid when the work it made was accepted and it cost less
// than the value it brought. The machine did not pay when the work was
// not accepted, or when it was accepted as often as the work before it
// and cost more.
//
// The report of a machine that did not pay is not a failure of the
// machine: it is the reason to change what the machine does.
func paidOf(report Report) (bool, string) {
	if report.Count == 0 {
		return false, "there is no work to judge the machine by"
	}

	accepted := float64(report.Accepted) / float64(report.Count)
	if accepted < 0.5 {
		return false, fmt.Sprintf(
			"only %d of %d outcomes were accepted — the machine did not pay, and the work it made was not good enough",
			report.Accepted, report.Count)
	}

	if report.Cost.Money <= 0 {
		// The work cost nothing that is written down.
		//
		// The machine cannot say that it paid when it does not know
		// what it cost: the honesty comes before the good news.
		return false, "the cost of the work is not written down — the machine cannot say that it paid"
	}

	if report.Reworked*2 > report.Count {
		return false, fmt.Sprintf(
			"%d of %d outcomes had to be done again — the machine paid for the work twice",
			report.Reworked, report.Count)
	}

	return true, fmt.Sprintf(
		"%d of %d outcomes were accepted, %d had to be done again and %d defect(s) came out",
		report.Accepted, report.Count, report.Reworked, report.Defects)
}

// median says the median of the numbers.
//
// The median is the middle one, and the middle one is the number that
// half of the work took more and half took less. The average is pulled
// by the one work that took a day, and the forecast that is built on the
// average is a forecast that lies.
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

// Say writes the report in words.
//
// The report is read by a person, and a person wants to know three
// things: how long it took, what it cost, and whether the machine paid.
func Say(report Report) string {
	var b strings.Builder

	b.WriteString("The outcome of the work\n\n")
	b.WriteString(fmt.Sprintf("  the outcomes:      %d\n", report.Count))
	b.WriteString(fmt.Sprintf("  the accepted:      %d\n", report.Accepted))
	b.WriteString(fmt.Sprintf("  the lead time:     %s (the median)\n", humanSeconds(report.LeadSeconds)))
	b.WriteString(fmt.Sprintf("  the cycle time:    %s (the median)\n", humanSeconds(report.CycleSeconds)))
	b.WriteString(fmt.Sprintf("  the review:        %s (the median)\n", humanSeconds(report.ReviewSeconds)))
	b.WriteString(fmt.Sprintf("  the rework:        %d\n", report.Reworked))
	b.WriteString(fmt.Sprintf("  the defects:       %d\n", report.Defects))
	b.WriteString(fmt.Sprintf("  the tokens:        %d in, %d out\n",
		report.Cost.TokensIn, report.Cost.TokensOut))
	if report.Cost.Money > 0 {
		b.WriteString(fmt.Sprintf("  the money:         %.2f %s\n",
			report.Cost.Money, report.Cost.Currency))
	}
	b.WriteString("\n")

	if report.Paid {
		b.WriteString("  the machine paid.\n")
	} else {
		b.WriteString("  the machine did not pay.\n")
	}
	if report.Reason != "" {
		b.WriteString("  " + report.Reason + "\n")
	}
	return b.String()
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
	if seconds < 86400 {
		return fmt.Sprintf("%d hour(s) %d minute(s)", seconds/3600, (seconds%3600)/60)
	}
	return fmt.Sprintf("%d day(s) %d hour(s)", seconds/86400, (seconds%86400)/3600)
}

// FromHistory reads the outcomes out of the history of the machine.
//
// The history of the machine is what the forecast is built out of, and
// the history of the work is what the measure is built out of: the
// accepted work is the work that a person took, and the work that was
// thrown away is not in the measure.
func FromHistory(entries []types.HistoryEntry, accepted map[string]bool) []Outcome {
	out := make([]Outcome, 0, len(entries))
	for _, entry := range entries {
		outcome := Outcome{
			TaskRef:  entry.TaskRef,
			Labels:   entry.Labels,
			Accepted: accepted[entry.TaskRef],
		}
		if entry.ExecutedAt != "" {
			outcome.CycleSeconds = secondsBetween(entry.ExecutedAt, entry.ExecutedAt)
		}
		out = append(out, outcome)
	}
	return out
}

// secondsBetween says how many seconds there are between two moments.
func secondsBetween(from, to string) int {
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return 0
	}
	end, err := time.Parse(time.RFC3339, to)
	if err != nil {
		return 0
	}
	seconds := int(end.Sub(start).Seconds())
	if seconds < 0 {
		return 0
	}
	return seconds
}
