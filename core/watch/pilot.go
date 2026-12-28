package watch

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Episode represents one continuous degradation on one deployment.
// A proposal is kept separate from confirmed incidents.
type Episode struct {
	ID          string      `json:"id"`
	Scope       string      `json:"scope"`
	Deployment  string      `json:"deployment"`
	Rule        Rule        `json:"rule"`
	FirstAt     string      `json:"first_at"`
	Last        Observation `json:"last"`
	Count       int         `json:"count"`
	Status      string      `json:"status"`
	ConfirmedBy string      `json:"confirmed_by,omitempty"`
	IncidentRef string      `json:"incident_ref,omitempty"`
	TaskRef     string      `json:"task_ref,omitempty"`
}

var signalName = regexp.MustCompile("^[A-Za-z0-9._-]+$")

func (r Rule) Sample(ref string, healthy bool, at time.Time) (Observation, error) {
	o := Observation{Kind: r.Kind, Signal: r.Signal, Expected: r.Expected, Threshold: r.Threshold, ReleaseRef: ref, WatchedAt: at.UTC().Format(time.RFC3339Nano), Observed: "0%"}
	if healthy {
		o.Observed = "100%"
	}
	if r.ID == "" || !signalName.MatchString(r.Signal) || r.Probe != "docker-http" || !r.Enabled || !r.ReleaseRequired || ref == "" || r.Kind != "availability" || r.Expected == "" {
		return o, fmt.Errorf("expected an enabled Docker availability rule with a release")
	}
	switch r.Severity {
	case "", "critical", "high", "medium", "low":
	default:
		return o, fmt.Errorf("invalid pilot severity")
	}
	limit, err := strconv.ParseFloat(strings.TrimSuffix(r.Threshold, "%"), 64)
	if err != nil || !strings.HasSuffix(r.Threshold, "%") || !(limit > 0 && limit <= 100) {
		return o, fmt.Errorf("expected availability threshold in (0%%, 100%%]")
	}
	return o, nil
}

func (e *Episode) Record(rule Rule, o Observation) error {
	duration, err := time.ParseDuration(rule.Duration)
	if err != nil || duration <= 0 {
		return fmt.Errorf("missing or invalid alarm duration")
	}
	gap, err := time.ParseDuration(rule.MaxGap)
	if err != nil || gap <= 0 {
		return fmt.Errorf("missing or invalid observation gap")
	}
	at, err := time.Parse(time.RFC3339Nano, o.WatchedAt)
	if err != nil {
		return err
	}
	failed, err := o.Evaluate()
	if err != nil {
		return err
	}
	if e.Count > 0 {
		last, err := time.Parse(time.RFC3339Nano, e.Last.WatchedAt)
		if err != nil || !at.After(last) || e.Last.ReleaseRef != o.ReleaseRef || e.Rule != rule {
			return fmt.Errorf("inconsistent or stale sample")
		}
		if at.Sub(last) > gap && e.Status != "confirmed" {
			e.Count = 0
		}
	}
	if !failed || e.Count == 0 || e.Status == "healthy" {
		e.FirstAt, e.Count, e.Status = o.WatchedAt, 0, "pending"
	}
	e.Last, e.Rule = o, rule
	e.Count++
	first, err := time.Parse(time.RFC3339Nano, e.FirstAt)
	if err != nil || first.After(at) {
		return fmt.Errorf("invalid failure window")
	}
	if !failed {
		e.Status = "healthy"
	} else if e.Status == "pending" && e.Count >= 2 && at.Sub(first) >= duration {
		e.Status = "proposed"
	}
	return nil
}
