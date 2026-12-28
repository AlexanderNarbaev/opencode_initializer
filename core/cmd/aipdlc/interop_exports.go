package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"opencode-initializer/core/types"
	"opencode-initializer/core/watch"
)

// The standard JSON decoder accepts repeated object keys and overwrites
// earlier fields. Reject ambiguous exports before decoding typed fields.
func uniqueExportKeys(raw []byte) bool {
	if !json.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	var visit func(int) bool
	visit = func(depth int) bool {
		tok, err := d.Token()
		if err != nil || depth > 64 {
			return false
		}
		if tok != json.Delim('{') && tok != json.Delim('[') {
			return true
		}
		seen := map[string]bool{}
		for d.More() {
			if tok == json.Delim('{') {
				token, err := d.Token()
				key, ok := token.(string)
				key = strings.ToUpper(key)
				if err != nil || !ok || seen[key] {
					return false
				}
				seen[key] = true
			}
			if !visit(depth + 1) {
				return false
			}
		}
		_, err = d.Token()
		return err == nil
	}
	return visit(0)
}

type exportProposal struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (r *importReceipt) proposals(root string, data []byte) ([]types.Task, error) {
	if r.Kind != "junit" && !uniqueExportKeys(data) {
		return nil, errors.New("invalid or ambiguous export JSON")
	}
	if (r.Kind == "junit") != (r.TaskRef != "") || (r.Kind == "prometheus") != (r.ReleaseRef != "") ||
		(r.Kind == "prometheus") != (r.ReleaseDigest != "") {
		return nil, errors.New("unexpected or missing import subject")
	}
	var items []exportProposal
	var err error
	switch r.Kind {
	case "jira", "youtrack":
		items, err = r.tracker(data)
		r.Status = "proposed"
	case "junit":
		r.junitCounts, err = readJUnit(data)
		r.Status = "pass"
		if r.Failures+r.Errors > 0 {
			r.Status = "fail"
		} else if r.Skipped > 0 {
			r.Status = "incomplete"
		}
		if r.Status != "pass" {
			items = append(items, exportProposal{"junit-" + r.Project + "-" + r.Event,
				"Investigate " + r.Status + " JUnit result for " + r.TaskRef})
		}
	case "prometheus":
		err = r.sample(root, data)
		if r.Status == "degraded" {
			items = append(items, exportProposal{"prometheus-" + r.Project + "-" + r.Event,
				"Investigate " + r.Signal + " on " + r.ReleaseRef})
		}
	}
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, nil
	}
	// Keep the existing inbox validation, identity scope and approved
	// requirement guard. Only stable IDs and one-line titles cross over.
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	tasks, err := parseTasks(string(raw), TaskSource{ID: "TS-WORK", Protocol: "file"})
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		tasks[i].ReleaseRef = r.ReleaseRef
	}
	return tasks, nil
}

var exportIssueKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,31}-[1-9][0-9]{0,18}$`)

func (r *importReceipt) tracker(raw []byte) ([]exportProposal, error) {
	var proposals []exportProposal
	seen := map[string]bool{}
	add := func(key, project, summary string) bool {
		if seen[key] || !exportIssueKey.MatchString(key) || !strings.HasPrefix(key, r.Project+"-") ||
			project != "" && project != r.Project {
			return false
		}
		seen[key] = true
		proposals = append(proposals, exportProposal{r.Kind + "-" + key, summary})
		return true
	}
	invalid := errors.New("incomplete, conflicting or invalid tracker export")
	if r.Kind == "jira" {
		var page struct {
			StartAt       int
			Total         *int
			IsLast        *bool
			NextPageToken string
			Issues        []struct {
				Key    string
				Fields struct {
					Summary string
					Project struct{ Key string }
				}
			}
		}
		if json.Unmarshal(raw, &page) != nil || page.Issues == nil || len(page.Issues) > 100 || page.StartAt != 0 ||
			page.Total != nil && *page.Total != len(page.Issues) || page.IsLast != nil && !*page.IsLast || page.NextPageToken != "" {
			return nil, invalid
		}
		for _, issue := range page.Issues {
			if !add(issue.Key, issue.Fields.Project.Key, issue.Fields.Summary) {
				return nil, invalid
			}
		}
	} else {
		var issues []struct {
			IDReadable string
			Summary    string
			Project    struct{ ShortName string }
		}
		if json.Unmarshal(raw, &issues) != nil || issues == nil || len(issues) > 100 {
			return nil, invalid
		}
		for _, issue := range issues {
			if !add(issue.IDReadable, issue.Project.ShortName, issue.Summary) {
				return nil, invalid
			}
		}
	}
	return proposals, nil
}

// Require a single, explicitly labelled instant vector. Values are already
// scaled by the query, so no guess about fractions or time units is needed.
func (r *importReceipt) sample(root string, raw []byte) error {
	var reply struct {
		Status   string
		Warnings []string
		Data     struct {
			ResultType string
			Result     []struct {
				Metric    map[string]string
				Value     []json.RawMessage
				Histogram json.RawMessage
			}
		}
	}
	invalid := errors.New("expected one current labelled Prometheus sample for this release")
	if json.Unmarshal(raw, &reply) != nil || reply.Status != "success" || len(reply.Warnings) > 0 ||
		reply.Data.ResultType != "vector" || len(reply.Data.Result) != 1 {
		return invalid
	}
	sample := reply.Data.Result[0]
	labels := sample.Metric
	if labels["project"] != r.Project || labels["revision"] != r.Revision || labels["release"] != r.ReleaseRef ||
		len(sample.Value) != 2 || sample.Histogram != nil {
		return invalid
	}
	var stamp float64
	var value string
	if json.Unmarshal(sample.Value[0], &stamp) != nil || json.Unmarshal(sample.Value[1], &value) != nil ||
		stamp <= 0 || stamp > 1e10 {
		return invalid
	}
	sampled := time.Unix(0, int64(stamp*1e9)).UTC()
	r.SampledAt = sampled.Format(time.RFC3339Nano)
	if olderExport(r.ExportedAt, r.SampledAt) {
		return invalid
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return invalid
	}
	registry, err := readAlarms(root)
	if err != nil {
		return errors.New("invalid alarm registry")
	}
	rule, ok := watch.RuleOf(registry, labels["__name__"])
	if !ok || !rule.Enabled || rule.Probe != "" || rule.Duration != "" || rule.Threshold == "" || rule.Expected == "" {
		return errors.New("a non-live enabled alarm rule is required")
	}
	r.Signal, r.Threshold = rule.Signal, rule.Threshold
	switch rule.Kind {
	case "availability", "error-rate", "saturation":
		number, percent := strings.CutSuffix(rule.Threshold, "%")
		limit, err := strconv.ParseFloat(number, 64)
		if labels["unit"] != "percent" || v > 100 || !percent ||
			err != nil || limit < 0 || limit > 100 || math.IsNaN(limit) {
			return invalid
		}
		r.Observed = fmt.Sprintf("%g%%", v)
	case "latency":
		if bound, err := time.ParseDuration(rule.Threshold); labels["unit"] != "milliseconds" || err != nil || bound < 0 {
			return invalid
		}
		r.Observed = strconv.FormatFloat(v, 'f', -1, 64) + "ms"
	default:
		return invalid
	}
	observation := watch.Observation{Signal: r.Signal, Kind: rule.Kind, Observed: r.Observed,
		Expected: rule.Expected, Threshold: rule.Threshold, ReleaseRef: r.ReleaseRef, WatchedAt: r.SampledAt}
	degraded, err := observation.Evaluate()
	if err != nil {
		return invalid
	}
	r.Status = "healthy"
	if degraded {
		r.Status = "degraded"
	}
	return nil
}
