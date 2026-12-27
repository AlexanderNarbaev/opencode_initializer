package watch

import (
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The answer that is not the expected one is a degradation.
//
// The symptom is what the person noticed, and the degradation is what is
// actually wrong.
func TestTheAnswerThatIsNotExpectedIsADegradation(t *testing.T) {
	observation := Observation{
		Kind:       "error-rate",
		Signal:     "http_error_rate",
		Observed:   "3.1%",
		Expected:   "under 1%",
		ReleaseRef: "REL-the-release",
	}

	if !observation.Degraded() {
		t.Fatal("the answer that is not the expected one must be a degradation")
	}

	// The answer that is the expected one is not a degradation.
	observation.Observed = "under 1%"
	if observation.Degraded() {
		t.Fatal("the answer that is the expected one must not be a degradation")
	}
}

// The watch without an expectation does not accuse anybody.
//
// The machine does not invent a degradation where nobody said what was
// expected.
func TestTheWatchWithoutAnExpectationDoesNotAccuse(t *testing.T) {
	observation := Observation{
		Kind:     "latency",
		Signal:   "http_latency_p99",
		Observed: "800ms",
	}
	if observation.Degraded() {
		t.Fatal("the watch without an expectation must not open an incident")
	}
}

// The degradation opens an incident that names the release.
//
// The incident of a thing that went wrong is the incident of that thing,
// and not of the machine in general.
func TestTheDegradationOpensAnIncidentThatNamesTheRelease(t *testing.T) {
	observation := Observation{
		Kind:       "availability",
		Signal:     "http_availability",
		Observed:   "97.2%",
		Expected:   "99.9%",
		Threshold:  "99.9%",
		ReleaseRef: "REL-the-release",
		WatchedAt:  "2026-12-27T20:00:00Z",
	}

	incident := Incident(observation)

	if incident.ReleaseRef != "REL-the-release" {
		t.Fatalf("the incident must name the release, got %q", incident.ReleaseRef)
	}
	if incident.Status != "open" {
		t.Fatalf("the incident must be open, got %q", incident.Status)
	}
	if incident.Severity != "critical" {
		t.Fatalf("the severity must be said by the kind of the signal, got %q", incident.Severity)
	}
	if incident.Observation == nil {
		t.Fatal("the incident must carry the observation that opened it")
	}
	if incident.Observation.Signal != "http_availability" {
		t.Fatalf("the observation must name the signal, got %q", incident.Observation.Signal)
	}
	if !strings.Contains(incident.Symptom, "97.2%") {
		t.Fatalf("the symptom must say what was seen, got %q", incident.Symptom)
	}
	if !strings.Contains(incident.Degradation, "99.9%") {
		t.Fatalf("the degradation must say the threshold, got %q", incident.Degradation)
	}
}

// The alarm becomes a task.
//
// The work of the fix is the same work of the machine as everything else,
// and it is in the plan with the other work.
func TestTheAlarmBecomesATask(t *testing.T) {
	observation := Observation{
		Kind:       "error-rate",
		Signal:     "http_error_rate",
		Observed:   "3.1%",
		Expected:   "under 1%",
		ReleaseRef: "REL-the-release",
	}
	incident := Incident(observation)
	task := Task(observation, incident)

	if task.ID != "T-ALARM-http-error-rate" {
		t.Fatalf("the task must have the identity of the alarm, got %q", task.ID)
	}
	if task.IncidentRef != incident.ID {
		t.Fatalf("the task must name the incident, got %q", task.IncidentRef)
	}
	if task.ReleaseRef != "REL-the-release" {
		t.Fatalf("the task must name the release, got %q", task.ReleaseRef)
	}
	if len(task.Acceptance) == 0 {
		t.Fatal("the task must say what is done when")
	}
	if len(task.Labels) == 0 {
		t.Fatal("the task must carry the labels of the work")
	}
}

// The observation is what makes the incident a lesson.
//
// An incident that says nothing about what was watched is a story, and a
// story does not become a lesson.
func TestTheObservationIsWhatMakesTheIncidentALesson(t *testing.T) {
	observation := Observation{
		Kind:     "latency",
		Signal:   "http_latency_p99",
		Observed: "800ms",
		Expected: "200ms",
	}
	incident := Incident(observation)

	if incident.Observation == nil {
		t.Fatal("the incident must carry the observation")
	}
	if incident.Observation.Kind != "latency" {
		t.Fatalf("the kind of the observation must be kept, got %q", incident.Observation.Kind)
	}
	if incident.Observation.Expected != "200ms" {
		t.Fatalf("the expectation must be kept, got %q", incident.Observation.Expected)
	}
}

// The severity is said by the kind of the signal.
//
// The machine does not decide more than that: the person of the machine
// decides the rest.
func TestTheSeverityIsSaidByTheKindOfTheSignal(t *testing.T) {
	for kind, want := range map[string]string{
		"availability": "critical",
		"correctness":  "critical",
		"error-rate":   "high",
		"latency":      "medium",
		"saturation":   "medium",
	} {
		incident := Incident(Observation{Kind: kind, Signal: "the-signal"})
		if incident.Severity != want {
			t.Fatalf("the severity of %s must be %q, got %q", kind, want, incident.Severity)
		}
	}
}

// The incident of the degradation is the incident of the core.
func TestTheIncidentCarriesTheShapeOfTheCore(t *testing.T) {
	incident := Incident(Observation{Kind: "availability", Signal: "the-signal"})

	if incident.ID == "" {
		t.Fatal("the incident must have an identity")
	}
	if incident.Title == "" {
		t.Fatal("the incident must have a title")
	}
	var _ types.Incident = incident
}
