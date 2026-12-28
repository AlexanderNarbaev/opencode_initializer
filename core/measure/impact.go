package measure

import (
	"errors"
	"regexp"
)

// Observation is reconstructed from the current registry, never supplied by the reviewer.
type Observation struct {
	Task, Binding      string
	Attempts, Tokens   int
	Accepted, Reviewed bool
}

// Effort is private, covers all attempts for a task and uses currency minor units.
// The four time categories are disjoint person-minutes, not wall-clock latency.
type Effort struct {
	Snapshot    string `json:"source_sha256"`
	Author      *int64 `json:"author_minutes"`
	Review      *int64 `json:"review_minutes"`
	Rework      *int64 `json:"rework_minutes"`
	Mentor      *int64 `json:"mentor_minutes"`
	Rate        *int64 `json:"hourly_minor"`
	Provider    *int64 `json:"provider_minor"`
	Allocation  *int64 `json:"allocated_minor"`
	DefectCost  *int64 `json:"defect_minor"`
	Value       *int64 `json:"value_minor"`
	Defects     *int64 `json:"escaped_defects"`
	Independent *bool  `json:"independent_repeat"`
}
type Pair struct {
	Task            string `json:"task"`
	Binding         string `json:"receipt_sha256"`
	SameChecks      *bool  `json:"same_checks"`
	ControlAccepted *bool  `json:"control_accepted"`
	Work            Effort `json:"work"`
	Control         Effort `json:"without_ai"`
}
type Worksheet struct {
	Currency string `json:"currency"`
	Cases    []Pair `json:"cases"`
}

func NewWorksheet(rows []Observation) Worksheet {
	sheet := Worksheet{Cases: make([]Pair, len(rows))}
	for i, r := range rows {
		sheet.Cases[i] = Pair{Task: r.Task, Binding: r.Binding}
	}
	return sheet
}

type Totals struct {
	Accepted    int   `json:"accepted"`
	Independent int   `json:"accepted_independent_repeats"`
	Minutes     int64 `json:"person_minutes"`
	Mentor      int64 `json:"mentor_minutes"`
	Review      int64 `json:"review_minutes"`
	Rework      int64 `json:"rework_minutes"`
	Defects     int64 `json:"escaped_defects"`
	Cost        int64 `json:"cost_minor"`
	Value       int64 `json:"value_minor"`
}
type Impact struct {
	Currency string         `json:"currency"`
	Cases    int            `json:"cases"`
	Attempts int            `json:"attempts"`
	Tokens   int            `json:"reported_tokens"`
	Matched  int            `json:"matched"`
	Work     Totals         `json:"matched_work"`
	Control  Totals         `json:"matched_without_ai"`
	NetDelta *int64         `json:"net_delta_minor"`
	Decision string         `json:"decision"`
	Gaps     map[string]int `json:"gaps"`
}

var snapshotSHA = regexp.MustCompile("^[0-9a-f]{64}$")
var currencyCode = regexp.MustCompile("^[A-Z]{3}$")

func (e Effort) complete() (bool, error) {
	if e.Snapshot != "" && !snapshotSHA.MatchString(e.Snapshot) {
		return false, errors.New("expected a source SHA-256")
	}
	valid := e.Snapshot != "" && e.Independent != nil
	for _, amount := range []*int64{e.Author, e.Review, e.Rework, e.Mentor, e.Rate, e.Provider, e.Allocation, e.DefectCost, e.Value, e.Defects} {
		if amount == nil {
			valid = false
			continue
		}
		if *amount < 0 || *amount > 1_000_000_000 {
			return false, errors.New("invalid cost or duration")
		}
	}
	// Bound totals before multiplication, including a maximum of 10,000 cases.
	for _, m := range []*int64{e.Author, e.Review, e.Rework, e.Mentor} {
		if m != nil && *m > 1_000_000 {
			return false, errors.New("invalid person-minutes")
		}
	}
	return valid, nil
}

func (t *Totals) add(e Effort, accepted bool) {
	if accepted {
		t.Accepted++
		if *e.Independent {
			t.Independent++
		}
	}
	minutes := *e.Author + *e.Review + *e.Rework + *e.Mentor
	t.Minutes += minutes
	t.Mentor += *e.Mentor
	t.Review += *e.Review
	t.Rework += *e.Rework
	t.Defects += *e.Defects
	t.Cost += (minutes**e.Rate+30)/60 + *e.Provider + *e.Allocation + *e.DefectCost
	t.Value += *e.Value
}

func CompareImpact(sheet Worksheet, rows []Observation) (Impact, error) {
	report := Impact{Currency: sheet.Currency, Cases: len(rows), Decision: "unknown", Gaps: map[string]int{}}
	if len(rows) > 10000 || len(rows) != len(sheet.Cases) || !currencyCode.MatchString(sheet.Currency) {
		return report, errors.New("expected a three-letter currency and a matching worksheet for up to 10000 tasks")
	}
	seen := map[string]bool{}
	regression := false
	for i, row := range rows {
		c := sheet.Cases[i]
		if row.Task == "" || seen[row.Task] || row.Binding == "" || row.Binding != c.Binding || row.Task != c.Task {
			return report, errors.New("stale, duplicate or mismatched assessment")
		}
		seen[row.Task] = true
		report.Attempts += row.Attempts
		report.Tokens += row.Tokens
		a, err := c.Work.complete()
		if err != nil {
			return report, err
		}
		b, err := c.Control.complete()
		if err != nil {
			return report, err
		}
		if c.Control.Provider != nil && *c.Control.Provider != 0 {
			return report, errors.New("the control must exclude AI charges")
		}
		if (!row.Accepted && c.Work.Value != nil && *c.Work.Value > 0) ||
			(c.ControlAccepted != nil && !*c.ControlAccepted && c.Control.Value != nil && *c.Control.Value > 0) {
			return report, errors.New("value requires accepted work")
		}
		switch {
		case !row.Reviewed || c.ControlAccepted == nil:
			report.Gaps["review"]++
		case c.SameChecks == nil || !*c.SameChecks || c.Work.Snapshot != c.Control.Snapshot:
			report.Gaps["comparability"]++
		case !a || !b:
			report.Gaps["measurement"]++
		default:
			report.Matched++
			report.Work.add(c.Work, row.Accepted)
			report.Control.add(c.Control, *c.ControlAccepted)
			if (*c.ControlAccepted && !row.Accepted) || *c.Work.Defects > *c.Control.Defects ||
				(*c.ControlAccepted && *c.Control.Independent && !*c.Work.Independent) {
				regression = true
			}
		}
	}
	if report.Matched == 0 || report.Matched != len(rows) {
		return report, nil
	}
	net := report.Work.Value - report.Work.Cost
	delta := net - (report.Control.Value - report.Control.Cost)
	report.NetDelta = &delta
	report.Decision = "do_not_expand"
	if !regression && report.Work.Accepted > 0 && delta > 0 && net > 0 {
		report.Decision = "review"
	}
	return report, nil
}
