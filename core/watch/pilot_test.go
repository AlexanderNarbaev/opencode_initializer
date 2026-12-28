package watch

import (
	"testing"
	"time"
)

func TestSustainedFailureAndDuplicate(t *testing.T) {
	rule := Rule{ID: "P", Enabled: true, ReleaseRequired: true, Signal: "pilot_http", Kind: "availability", Expected: "100%", Threshold: "100%", Probe: "docker-http", Duration: "2s", MaxGap: "4s"}
	now := time.Now().UTC()
	var e Episode
	sample := func(second int, healthy bool) string {
		t.Helper()
		observation, err := rule.Sample("REL-test", healthy, now.Add(time.Duration(second)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Record(rule, observation); err != nil {
			t.Fatal(err)
		}
		return e.Status
	}
	if sample(0, false) != "pending" || sample(1, true) != "healthy" {
		t.Fatal("transient failure produced an alarm")
	}
	if sample(2, false) != "pending" || sample(9, false) != "pending" {
		t.Fatal("gap did not break the failure window")
	}
	if sample(12, false) != "proposed" {
		t.Fatal("sustained failure did not propose an incident")
	}
	if sample(13, false) != "proposed" || e.Count != 3 {
		t.Fatal("repeated sample created a second episode")
	}
	e.Status = "confirmed"
	if sample(14, false) != "confirmed" {
		t.Fatal("reopened a confirmed incident")
	}
}
