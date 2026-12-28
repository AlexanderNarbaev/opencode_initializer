package main

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

func TestWatchEnforcesReleaseAndRegistryThreshold(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	registry := `{"alarms":[{"signal":"p99","kind":"latency","expected":"200ms","threshold":"200ms","release_required":true,"enabled":true}]}`
	if err := os.WriteFile(filepath.Join(root, "src/data/alarms.json"), []byte(registry), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeRelease(root, types.Release{ID: "REL-test", Status: "released"}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"", "REL-absent"} {
		if runWatch([]string{"--signal", "p99", "--observed", "300ms", "--release", ref}) == 0 {
			t.Errorf("accepted invalid release %q", ref)
		}
	}
	if runWatch([]string{"--signal", "p99", "--observed", "150ms", "--release", "REL-test"}) != 0 {
		t.Fatal("healthy latency rejected")
	}
	s := openStore()
	if incidents, err := s.Incidents(); err != nil || len(incidents) != 0 {
		t.Fatalf("unexpected incidents: %+v %v", incidents, err)
	}
	for i := 0; i < 2; i++ {
		if runWatch([]string{"--signal", "p99", "--observed", "300ms", "--release", "REL-test", "--threshold", "1s"}) != 0 {
			t.Fatal("valid repeat failed")
		}
	}
	incidents, err := s.Incidents()
	if err != nil || len(incidents) != 2 {
		t.Fatalf("missing repeated incidents: %+v %v", incidents, err)
	}
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 2 {
		t.Fatalf("missing repeated tasks: %+v %v", tasks, err)
	}
	for i, incident := range incidents {
		if incident.ReleaseRef != "REL-test" || incident.Observation.Threshold != "200ms" ||
			len(incident.TaskRefs) != 1 || incident.TaskRefs[0] != tasks[i].ID ||
			tasks[i].IncidentRef != incident.ID || tasks[i].ReleaseRef != incident.ReleaseRef {
			t.Fatalf("unlinked alarm: %+v %+v", incident, tasks[i])
		}
	}
}

func TestWatchRejectsInvalidReadingsBeforeWriting(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	registry := `{"alarms":[
		{"signal":"p99","kind":"latency","expected":"200ms","threshold":"200ms","enabled":true},
		{"signal":"paused","kind":"availability","expected":"99%","threshold":"99%","enabled":false}
	]}`
	path := filepath.Join(root, "src/data/alarms.json")
	if err := os.WriteFile(path, []byte(registry), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--signal", "p99", "--observed", "10%"},
		{"--signal", "paused", "--observed", "20%"},
		{"--signal", "p99", "--observed", "300ms", "--release", "REL-missing"},
	} {
		if runWatch(args) == 0 {
			t.Errorf("accepted invalid observation %v", args)
		}
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if runWatch([]string{"--signal", "p99", "--observed", "500ms", "--expected", "200ms"}) == 0 {
		t.Error("ignored unreadable rules")
	}
	if incidents, err := openStore().Incidents(); err != nil || len(incidents) != 0 {
		t.Fatalf("unexpected incidents: %+v %v", incidents, err)
	}
}

func TestPilotCannotBeReportedManually(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	registry := `{"alarms":[{"signal":"pilot_http","kind":"availability","expected":"100%","threshold":"100%","enabled":true,"probe":"docker-http","duration":"2s"}]}`
	if err := os.WriteFile(filepath.Join(root, "src/data/alarms.json"), []byte(registry), 0600); err != nil {
		t.Fatal(err)
	}
	if runWatch([]string{"--signal", "pilot_http", "--observed", "0%"}) == 0 {
		t.Fatal("opened an incident from a manual observation")
	}
}
