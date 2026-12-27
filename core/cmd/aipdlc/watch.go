package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
	"opencode-initializer/core/watch"
)

// runWatch watches what went out.
//
// The watch is the same work of the machine as everything else: a signal
// is watched, an answer is compared with what was expected, and a
// degradation opens an incident that names the release — and a task that
// is in the plan with the other work.
func runWatch(args []string) int {
	flags := flag.NewFlagSet("watch", flag.ExitOnError)
	action := flags.String("action", "watch", "what to do: watch, list")
	signal := flags.String("signal", "", "the name of the signal that was watched")
	kind := flags.String("kind", "availability", "the kind of the signal: availability, latency, error-rate, saturation, correctness")
	observed := flags.String("observed", "", "what was seen")
	expected := flags.String("expected", "", "what was expected")
	threshold := flags.String("threshold", "", "the threshold that was crossed")
	releaseRef := flags.String("release", "", "the release that was watched")
	asJSON := flags.Bool("json", false, "print as JSON")
	flags.Parse(args)

	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		switch words[0] {
		case "watch", "list":
			*action = words[0]
		}
	}

	s := openStore()

	switch *action {
	case "watch":
		return watchSignal(s, *signal, *kind, *observed, *expected, *threshold, *releaseRef, *asJSON)
	case "list":
		return listIncidents(s, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the watch? watch or list")
		return 2
	}
}

// watchSignal watches one signal and says what came of it.
func watchSignal(s *store.Store, signal, kind, observed, expected, threshold, releaseRef string, asJSON bool) int {
	if signal == "" || observed == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say the signal and what was seen with --signal and --observed")
		return 2
	}

	// The rule of the alarm is read out of the registry.
	//
	// The rules of the alarms are written by the person of the machine:
	// the expectation and the threshold of the signal are in the file
	// where they belong, and the command line only names the signal.
	rule, hasRule := watch.RuleOf(readAlarms(s.Root), signal)
	if hasRule {
		if expected == "" {
			expected = rule.Expected
		}
		if threshold == "" {
			threshold = rule.Threshold
		}
		if kind == "" || kind == "availability" {
			kind = rule.Kind
		}
	}

	observation := watch.Observation{
		Kind:       kind,
		Signal:     signal,
		Observed:   observed,
		Expected:   expected,
		Threshold:  threshold,
		ReleaseRef: releaseRef,
		WatchedAt:  types.Now(),
	}

	// The answer that is the expected one is nothing to report.
	if !observation.Degraded() {
		if asJSON {
			encoded, _ := json.MarshalIndent(map[string]any{
				"signal": signal, "degraded": false,
			}, "", "  ")
			fmt.Println(string(encoded))
			return 0
		}
		fmt.Printf("the signal %s is %s — nothing happened\n", signal, observed)
		return 0
	}

	// The degradation opens the incident.
	incident := watch.Incident(observation)
	if err := appendIncident(s.Root, incident); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the incident cannot be written: %v\n", err)
		return 1
	}

	// The alarm becomes a task.
	task := watch.Task(observation, incident)
	if err := appendTask(s.Root, task); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the task cannot be written: %v\n", err)
		return 1
	}

	if asJSON {
		encoded, _ := json.MarshalIndent(map[string]any{
			"degraded": true, "incident": incident, "task": task,
		}, "", "  ")
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("the signal %s is %s and it was expected to be %s\n", signal, observed, expected)
	fmt.Printf("  %s: %s\n", incident.ID, incident.Title)
	fmt.Printf("  the incident names the release: %s\n", incident.ReleaseRef)
	fmt.Printf("  the alarm became the task %s\n", task.ID)
	fmt.Println("  the task is in the plan with the other work")
	return 0
}

// listIncidents says what is known about the incidents of the machine.
func listIncidents(s *store.Store, asJSON bool) int {
	incidents, err := s.Incidents()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the incidents cannot be read: %v\n", err)
		return 1
	}
	if asJSON {
		encoded, _ := json.MarshalIndent(incidents, "", "  ")
		fmt.Println(string(encoded))
		return 0
	}
	if len(incidents) == 0 {
		fmt.Println("the machine has no incidents yet")
		return 0
	}
	for _, incident := range incidents {
		release := incident.ReleaseRef
		if release == "" {
			release = "—"
		}
		fmt.Printf("%-12s %-10s %-14s %s\n", incident.ID, incident.Severity,
			incident.Status, incident.Title)
		if incident.ReleaseRef != "" {
			fmt.Printf("  the release: %s\n", release)
		}
	}
	return 0
}

// readAlarms reads the rules of the alarms.
//
// The rules are in the data of the project: the person of the machine
// writes them, and the machine reads them.
func readAlarms(root string) *watch.Registry {
	raw, err := os.ReadFile(filepath.Join(root, watch.RegistryPath))
	if err != nil {
		return nil
	}
	var registry watch.Registry
	if err := json.Unmarshal(raw, &registry); err != nil {
		return nil
	}
	return &registry
}

// appendIncident writes the incident into the registry.
func appendIncident(root string, incident types.Incident) error {
	row, err := types.ToMap(incident)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(root, "incidents.jsonl"), row)
}

// appendTask writes the task into the registry.
//
// The task of the alarm is written into the registry of the tasks, and
// it is in the plan with the other work from that moment.
func appendTask(root string, task types.Task) error {
	row, err := types.ToMap(task)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(root, "tasks.jsonl"), row)
}
