package measure

import (
	"strings"
	"testing"
)

func sampleImpact() (Worksheet, []Observation) {
	ptr := func(n int64) *int64 { return &n }
	yes, no := true, false
	snap := strings.Repeat("a", 64)
	w := Effort{Snapshot: snap, Author: ptr(20), Review: ptr(10), Rework: ptr(5), Mentor: ptr(5), Rate: ptr(6000), Provider: ptr(10), Allocation: ptr(100), DefectCost: ptr(0), Value: ptr(10000), Defects: ptr(0), Independent: &yes}
	b := w
	b.Author = ptr(40)
	b.Provider = ptr(0)
	b.Independent = &no
	rows := []Observation{{Task: "T-A", Binding: "proof", Attempts: 2, Accepted: true, Reviewed: true, Tokens: 15}}
	sheet := NewWorksheet(rows)
	sheet.Currency = "RUB"
	sheet.Cases[0].Work = w
	sheet.Cases[0].Control = b
	sheet.Cases[0].ControlAccepted = &yes
	sheet.Cases[0].SameChecks = &yes
	return sheet, rows
}

func TestImpactCountsReviewMentoringAndRetries(t *testing.T) {
	sheet, rows := sampleImpact()
	result, err := CompareImpact(sheet, rows)
	if err != nil || result.Work.Cost != 4110 || result.Control.Cost != 6100 || result.NetDelta == nil || *result.NetDelta != 1990 || result.Attempts != 2 || result.Work.Independent != 1 || result.Control.Independent != 0 || result.Decision != "review" {
		t.Fatal(result, err)
	}
	one := int64(1)
	sheet.Cases[0].Work.Defects = &one
	result, err = CompareImpact(sheet, rows)
	if err != nil || result.Decision != "do_not_expand" {
		t.Fatal("quality regression hidden", result, err)
	}
}
func TestImpactRequiresCompleteMatchedEvidence(t *testing.T) {
	for _, part := range []string{"input", "amount", "review", "repeat", "checks"} {
		sheet, rows := sampleImpact()
		c := &sheet.Cases[0]
		switch part {
		case "input":
			c.Control.Snapshot = strings.Repeat("b", 64)
		case "amount":
			c.Work.Provider = nil
		case "review":
			rows[0].Reviewed = false
		case "repeat":
			c.Work.Independent = nil
		case "checks":
			c.SameChecks = nil
		}
		result, err := CompareImpact(sheet, rows)
		if err != nil || result.Decision != "unknown" || result.NetDelta != nil || result.Matched != 0 {
			t.Fatalf("%s: %+v %v", part, result, err)
		}
	}
}
func TestImpactRefusesStaleOrUnapprovedWork(t *testing.T) {
	for _, part := range []string{"stale", "missing", "negative", "unapproved", "control", "duplicate"} {
		sheet, rows := sampleImpact()
		switch part {
		case "stale":
			rows[0].Binding = "other"
		case "missing":
			sheet.Cases = nil
		case "negative":
			n := int64(-1)
			sheet.Cases[0].Work.Rework = &n
		case "unapproved":
			rows[0].Accepted = false
		case "control":
			n := int64(1)
			sheet.Cases[0].Control.Provider = &n
		case "duplicate":
			rows = append(rows, rows[0])
			sheet.Cases = append(sheet.Cases, sheet.Cases[0])
		}
		if _, err := CompareImpact(sheet, rows); err == nil {
			t.Fatal("accepted", part)
		}
	}
}
func TestImpactKeepsFailedCostsAndRefusesOffsettingQualityLoss(t *testing.T) {
	sheet, rows := sampleImpact()
	r := rows[0]
	r.Task = "T-B"
	r.Accepted = false
	r.Attempts = 1
	c := sheet.Cases[0]
	c.Task = r.Task
	zero := int64(0)
	c.Work.Value = &zero
	sheet.Cases = append(sheet.Cases, c)
	report, err := CompareImpact(sheet, append(rows, r))
	if err != nil || report.Work.Cost != 8220 || report.Work.Accepted != 1 || report.Decision != "do_not_expand" {
		t.Fatal(report, err)
	}
}
