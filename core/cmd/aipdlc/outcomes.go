package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"opencode-initializer/core/measure"
)

var errSheet = errors.New("expected one private outcome worksheet with unique fields")

func validateSheetKeys(d *json.Decoder, depth int) error {
	if depth > 5 {
		return errSheet
	}
	tok, err := d.Token()
	if err != nil {
		return errSheet
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if tok == json.Delim('{') {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || name != strings.ToLower(name) || seen[name] {
				return errSheet
			}
			seen[name] = true
		}
		if err := validateSheetKeys(d, depth+1); err != nil {
			return err
		}
	}
	if _, err = d.Token(); err != nil {
		return errSheet
	}
	return nil
}

func readAssessment(name string) (measure.Worksheet, error) {
	var sheet measure.Worksheet
	const limit = 16 << 20
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return sheet, errSheet
	}
	f, err := os.Open(name)
	if err != nil {
		return sheet, errSheet
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit || !json.Valid(data) || validateSheetKeys(json.NewDecoder(bytes.NewReader(data)), 0) != nil {
		return sheet, errSheet
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&sheet) != nil {
		return sheet, errSheet
	}
	return sheet, nil
}

// The panel can access only the aggregate. Assessment data stays in a file
// chosen by the operator and never enters the shared project registry.
func runOutcomes(args []string) int {
	f := flag.NewFlagSet("outcomes", flag.ContinueOnError)
	asJSON := f.Bool("json", false, "print aggregates as JSON")
	template := f.Bool("template", false, "emit an empty, receipt-bound worksheet")
	file := f.String("assessment", "", "local complete worksheet")
	if f.Parse(args) != nil || f.NArg() != 0 || (*template && *file != "") {
		return 2
	}
	s := openStore()
	report, err := measurementReport(s)
	if err != nil {
		return failCycle(err)
	}
	rows := make([]measure.Observation, 0, report.Count)
	attempts, reviewed, firstPass := 0, 0, 0
	for _, o := range report.Outcomes {
		attempts += o.Attempts
		if o.Reviewed {
			reviewed++
		}
		if o.Accepted && o.Attempts == 1 {
			firstPass++
		}
		rows = append(rows, measure.Observation{Task: o.TaskRef, Binding: o.AssessmentKey, Attempts: o.Attempts,
			Tokens: o.Cost.TokensIn + o.Cost.TokensOut, Reviewed: o.Reviewed, Accepted: o.Accepted})
	}
	if *template {
		printJSON(measure.NewWorksheet(rows))
		return 0
	}
	lessons, err := s.Lessons()
	if err != nil {
		return failCycle(err)
	}
	candidates, err := s.Candidates()
	if err != nil {
		return failCycle(err)
	}
	rules, err := s.Rules()
	if err != nil {
		return failCycle(err)
	}
	confirmed := 0
	for _, l := range lessons {
		if l.Status == "approved" && strings.TrimSpace(l.ApprovedBy) != "" {
			confirmed++
		}
	}
	result := map[string]any{"tasks": len(rows), "attempts": attempts, "reviewed": reviewed,
		"accepted": report.Accepted, "accepted_first_attempt": firstPass, "reworked": report.Reworked,
		"linked_incidents": report.Defects, "confirmed_lessons": confirmed, "candidate_lessons": len(candidates),
		"rules": len(rules), "usage_source": report.Cost.UsageMeasured, "impact": nil}
	if !*asJSON {
		fmt.Printf("Tasks %d, attempts %d, reviewed %d, accepted %d, first attempt %d, reworked %d\nLessons confirmed %d, pending %d, rules %d\n", len(rows), attempts, reviewed, report.Accepted, firstPass, report.Reworked, confirmed, len(candidates), len(rules))
	}
	if *file != "" {
		sheet, err := readAssessment(*file)
		if err != nil {
			return failCycle(err)
		}
		impact, err := measure.CompareImpact(sheet, rows)
		if err != nil {
			return failCycle(err)
		}
		result["impact"] = impact
		if !*asJSON {
			fmt.Printf("Comparable %d/%d, decision %s\n", impact.Matched, impact.Cases, impact.Decision)
			if impact.NetDelta != nil {
				fmt.Printf("Net change in %s minor units: %d\n", impact.Currency, *impact.NetDelta)
			}
		}
	} else if !*asJSON {
		fmt.Println("Impact unknown. Use --template and complete a private assessment.")
	}
	if *asJSON {
		printJSON(result)
	}
	return 0
}
