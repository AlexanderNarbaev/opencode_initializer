// Package watch watches what went out.
//
// The system that releases software watches what the release does in the
// world. The watch is the same work of the machine as everything else:
// a signal is watched, an answer is compared with what was expected, and
// a degradation opens an **incident** that names the release.
//
// Three things are here:
//
//   - the **observation** — what was watched, what was seen, and what
//     was expected. An incident that says nothing about what was watched
//     is a story, and a story does not become a lesson;
//   - the **degradation** — the thing that is worse now than it was
//     before. The symptom is what the person noticed, and the
//     degradation is what is actually wrong;
//   - the **alarm as a task** — the watch that opens an incident opens a
//     task too. The work of the fix is the same work of the machine as
//     everything else, and it is in the plan with the other work.
package watch

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

// Observation is what was watched, and what was seen.
//
// The observation is the whole of what the watch knows: the signal, the
// answer of it, and what the answer was supposed to be.
type Observation struct {
	// Kind is the kind of the signal: availability, latency, error-rate,
	// saturation, correctness.
	Kind string `json:"kind"`

	// Signal is the name of the signal that was watched.
	Signal string `json:"signal"`

	// Observed is what was seen.
	Observed string `json:"observed"`

	// Expected is what was expected.
	Expected string `json:"expected"`

	// Threshold is the threshold that was crossed.
	Threshold string `json:"threshold,omitempty"`

	// ReleaseRef is the release that was watched.
	ReleaseRef string `json:"release_ref,omitempty"`

	// WatchedAt is when the signal was watched.
	WatchedAt string `json:"watched_at,omitempty"`
}

// Degraded reports a confirmed degradation. Use Evaluate to distinguish
// an invalid measurement from a healthy one.
func (o Observation) Degraded() bool {
	degraded, err := o.Evaluate()
	return err == nil && degraded
}

// Evaluate compares a single reported sample. Availability is a floor,
// latency, error rate and saturation are ceilings. "Under" is strict.
// A named state, such as "none", is compared as text.
func (o Observation) Evaluate() (bool, error) {
	expected := strings.ToLower(strings.TrimSpace(o.Expected))
	observed := strings.TrimSpace(o.Observed)
	limit := strings.TrimSpace(o.Threshold)
	strict := strings.HasPrefix(expected, "under ")
	if limit == "" {
		limit = strings.TrimPrefix(expected, "under ")
	}
	if limit == "" || o.Kind == "correctness" {
		return expected != "" && !strings.EqualFold(observed, expected), nil
	}
	if o.Kind == "latency" {
		if bound, err := time.ParseDuration(limit); err == nil {
			sample, err := time.ParseDuration(observed)
			if err != nil || sample < 0 || bound < 0 {
				return false, fmt.Errorf("invalid latency %q for threshold %q", observed, limit)
			}
			return sample > bound || strict && sample == bound, nil
		}
	}
	if o.Kind == "availability" || o.Kind == "error-rate" || o.Kind == "saturation" || o.Kind == "latency" {
		bound, err := strconv.ParseFloat(strings.TrimSuffix(limit, "%"), 64)
		if err == nil {
			if strict && strings.EqualFold(observed, expected) && strings.TrimPrefix(expected, "under ") == limit {
				return false, nil
			}
			sample, err := strconv.ParseFloat(strings.TrimSuffix(observed, "%"), 64)
			if err != nil || math.IsNaN(sample) || math.IsInf(sample, 0) || math.IsNaN(bound) || math.IsInf(bound, 0) ||
				sample < 0 || bound < 0 || strings.HasSuffix(observed, "%") != strings.HasSuffix(limit, "%") {
				return false, fmt.Errorf("invalid measurement %q for threshold %q", observed, limit)
			}
			if o.Kind == "availability" {
				return sample < bound, nil
			}
			return sample > bound || strict && sample == bound, nil
		}
	}
	return expected != "" && !strings.EqualFold(observed, expected), nil
}

// Incident opens the incident of the degradation.
//
// The incident names the release: the incident of a thing that went wrong
// is the incident of that thing, and not of the machine in general. The
// severity is said by the kind of the signal and by how far the answer
// is from what was expected — the machine does not decide the severity
// of an incident for the person of the machine.
func Incident(observation Observation) types.Incident {
	incident := types.Incident{
		ID:       "INC-" + observation.Signal,
		Title:    fmt.Sprintf("The release %s degraded: %s", observation.ReleaseRef, observation.Signal),
		Status:   "open",
		Severity: severityOf(observation),
		Source:   observation.Signal,
		Symptom: fmt.Sprintf("the signal %s is %s and it was expected to be %s",
			observation.Signal, observation.Observed, observation.Expected),
		ReleaseRef: observation.ReleaseRef,
		Degradation: fmt.Sprintf("the signal %s crossed the threshold %s",
			observation.Signal, observation.Threshold),
		DetectedAt: observation.WatchedAt,
		Observation: &types.Observation{
			Kind:      observation.Kind,
			Signal:    observation.Signal,
			Observed:  observation.Observed,
			Expected:  observation.Expected,
			Threshold: observation.Threshold,
			WatchedAt: observation.WatchedAt,
		},
		TaskRefs: []string{TaskOf(observation)},
	}
	return incident
}

// TaskOf says the task the alarm becomes.
//
// The alarm is a task of the machine like every other task: it is in the
// plan with the other work, it has an owner, and it is done only when
// the checks say that it is done.
func TaskOf(observation Observation) string {
	return "T-ALARM-" + strings.ReplaceAll(strings.ToLower(observation.Signal), "_", "-")
}

// Task makes the task of the alarm.
//
// The task of the alarm carries the incident it came from and the
// release that degraded: the work of the fix is tied to the thing that
// broke.
func Task(observation Observation, incident types.Incident) types.Task {
	return types.Task{
		ID:       TaskOf(observation),
		Title:    fmt.Sprintf("The release %s degraded: %s", observation.ReleaseRef, observation.Signal),
		Priority: 5,
		Status:   "proposed",
		Labels:   []string{"aipdlc", "alarm", observation.Kind},
		Acceptance: []string{
			fmt.Sprintf("the signal %s is %s again", observation.Signal, observation.Expected),
			"the incident is resolved",
		},
		AcceptanceNotes: []string{
			"The alarm became a task: the work of the fix is the same work of the machine as everything else.",
		},
		IncidentRef: incident.ID,
		ReleaseRef:  observation.ReleaseRef,
	}
}

// severityOf says how bad the degradation is.
//
// The kind of the signal says the severity, and the machine does not
// decide more than that: the person of the machine decides the rest.
func severityOf(observation Observation) string {
	switch observation.Kind {
	case "availability", "correctness":
		return "critical"
	case "error-rate":
		return "high"
	case "latency", "saturation":
		return "medium"
	}
	return "medium"
}

// Rule is one rule of the alarms.
//
// The rules of the alarms are in the registry of the machine, and they
// are written by the person of the machine: the machine watches the
// signals they named, and it opens the incidents they asked for.
type Rule struct {
	// Live probes require a duration and a bound on gaps between observations.
	Probe    string `json:"probe,omitempty"`
	Duration string `json:"duration,omitempty"`
	MaxGap   string `json:"max_gap,omitempty"`

	// ID is the identity of the rule.
	ID string `json:"id"`

	// Name is the name of the rule, as the person wrote it.
	Name string `json:"name"`

	// Kind is the kind of the signal the rule watches.
	Kind string `json:"kind"`

	// Signal is the name of the signal that was watched.
	Signal string `json:"signal"`

	// Expected is what was expected.
	Expected string `json:"expected"`

	// Threshold is the threshold that was crossed.
	Threshold string `json:"threshold,omitempty"`

	// Severity is how bad the degradation is.
	Severity string `json:"severity,omitempty"`

	// ReleaseRequired says that the signal is watched only for the
	// releases that are named.
	ReleaseRequired bool `json:"release_required,omitempty"`

	// Enabled says whether the rule is used.
	Enabled bool `json:"enabled"`
}

// Registry is the file of the rules of the alarms.
type Registry struct {
	Version string `json:"version"`
	Alarms  []Rule `json:"alarms"`
}

// The place of the rules of the alarms.
const RegistryPath = "src/data/alarms.json"

// RuleOf says the rule that watches the signal.
//
// The rule that watches the signal is the rule of the machine: the
// person of the machine wrote it, and the machine keeps it.
func RuleOf(registry *Registry, signal string) (Rule, bool) {
	if registry == nil {
		return Rule{}, false
	}
	for _, rule := range registry.Alarms {
		if rule.Signal == signal {
			return rule, true
		}
	}
	return Rule{}, false
}
