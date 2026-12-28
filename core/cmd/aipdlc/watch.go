package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	action := flags.String("action", "watch", "watch, probe, monitor, confirm, list")
	samples := flags.Int("samples", 3, "number of live monitor samples")
	interval := flags.Duration("interval", time.Second, "delay between live samples")
	proposal := flags.String("proposal", "", "proposed incident ID")
	by := flags.String("by", "", "person confirming the incident")
	owner := flags.String("owner", "", "person responsible for the alarm task")
	signal := flags.String("signal", "", "the name of the signal that was watched")
	kind := flags.String("kind", "availability", "the kind of the signal: availability, latency, error-rate, saturation, correctness")
	observed := flags.String("observed", "", "one reported sample (no live probe or duration check)")
	expected := flags.String("expected", "", "what was expected")
	threshold := flags.String("threshold", "", "the threshold that was crossed")
	releaseRef := flags.String("release", "", "the release that was watched")
	asJSON := flags.Bool("json", false, "print as JSON")
	flags.Parse(args)

	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		*action = words[0]
	}

	s := openStore()

	switch *action {
	case "probe", "confirm", "monitor":
		if *observed != "" || *expected != "" || *threshold != "" {
			return failCycle(fmt.Errorf("pilot probes do not accept manual readings"))
		}
		if *action == "monitor" {
			reg, err := readAlarms(s.Root)
			if err != nil {
				return failCycle(err)
			}
			rule, found := watch.RuleOf(reg, *signal)
			gap, err := time.ParseDuration(rule.MaxGap)
			if !found || err != nil || *interval < time.Second || *interval >= gap || *samples < 2 || *samples > 86400 {
				return failCycle(fmt.Errorf("monitor needs 2..86400 samples, interval >= 1s and below max_gap"))
			}
			for i := 0; i < *samples; i++ {
				if i > 0 {
					time.Sleep(*interval)
				}
				if code := pilotWatch(s.Root, "probe", *releaseRef, *signal, "", "", "", *asJSON); code != 0 {
					return code
				}
			}
			return 0
		}
		return pilotWatch(s.Root, *action, *releaseRef, *signal, *proposal, strings.TrimSpace(*by), strings.TrimSpace(*owner), *asJSON)
	case "watch":
		return watchSignal(s, *signal, *kind, *observed, *expected, *threshold, *releaseRef, *asJSON)
	case "list":
		return listIncidents(s, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: use watch, probe, confirm or list")
		return 2
	}
}

// watchSignal watches one signal and says what came of it.
func watchSignal(s *store.Store, signal, kind, observed, expected, threshold, releaseRef string, asJSON bool) int {
	signal, observed, releaseRef = strings.TrimSpace(signal), strings.TrimSpace(observed), strings.TrimSpace(releaseRef)
	if signal == "" || observed == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say the signal and what was seen with --signal and --observed")
		return 2
	}

	// The rule of the alarm is read out of the registry.
	//
	// The rules of the alarms are written by the person of the machine:
	// the expectation and the threshold of the signal are in the file
	// where they belong, and the command line only names the signal.
	registry, err := readAlarms(s.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: cannot read alarm rules: %v\n", err)
		return 1
	}
	rule, hasRule := watch.RuleOf(registry, signal)
	if hasRule {
		if rule.Probe != "" || rule.Duration != "" {
			return failCycle(fmt.Errorf("live rule requires watch probe"))
		}
		if !rule.Enabled {
			fmt.Fprintf(os.Stderr, "aipdlc: alarm %s is disabled\n", signal)
			return 2
		}
		if rule.ReleaseRequired && releaseRef == "" {
			fmt.Fprintf(os.Stderr, "aipdlc: alarm %s requires --release\n", signal)
			return 2
		}
		if rule.Expected != "" {
			expected = rule.Expected
		}
		threshold = rule.Threshold
		if rule.Kind != "" {
			kind = rule.Kind
		}
	}
	if releaseRef != "" {
		if r, ok := lastRelease(s.Root, releaseRef); isPilot(r) {
			return failCycle(fmt.Errorf("manual reports are disabled for pilot releases"))
		} else if !ok {
			fmt.Fprintf(os.Stderr, "aipdlc: release %s is not in the registry\n", releaseRef)
			return 1
		}
	}
	if strings.TrimSpace(expected) == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: specify an expected value or configure an alarm rule")
		return 2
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
	degraded, err := observation.Evaluate()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		return 2
	}
	if !degraded {
		if asJSON {
			encoded, _ := json.MarshalIndent(map[string]any{
				"signal": signal, "degraded": false,
			}, "", "  ")
			fmt.Println(string(encoded))
			return 0
		}
		fmt.Printf("reported sample for %s is %s — nothing happened\n", signal, observed)
		return 0
	}

	// The degradation opens the incident.
	incident := watch.Incident(observation)
	if rule.Severity != "" {
		incident.Severity = rule.Severity
	}
	task := watch.Task(observation, incident)
	if err := appendAlarm(s.Root, &incident, &task); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: cannot record the alarm: %v\n", err)
		return 1
	}

	if asJSON {
		encoded, _ := json.MarshalIndent(map[string]any{
			"degraded": true, "incident": incident, "task": task,
		}, "", "  ")
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("reported sample for %s is %s and it was expected to be %s\n", signal, observed, expected)
	fmt.Printf("  %s: %s\n", incident.ID, incident.Title)
	if incident.ReleaseRef != "" {
		fmt.Printf("  the incident names the release: %s\n", incident.ReleaseRef)
	}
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
func readAlarms(root string) (*watch.Registry, error) {
	raw, err := os.ReadFile(filepath.Join(root, watch.RegistryPath))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var registry watch.Registry
	if err := json.Unmarshal(raw, &registry); err != nil {
		return nil, err
	}
	return &registry, nil
}

// appendAlarm commits both records under one recovery journal.
func appendAlarm(root string, incident *types.Incident, task *types.Task) error {
	return types.UpdateTables(root, []string{"incidents.jsonl", "tasks.jsonl"}, func(t map[string][]map[string]any) error {
		return addAlarm(t, incident, task)
	})
}
func addAlarm(t map[string][]map[string]any, incident *types.Incident, task *types.Task) error {
	incidents, tasks := t["incidents.jsonl"], t["tasks.jsonl"]
	used := make(map[string]bool)
	for _, rows := range [][]map[string]any{incidents, tasks} {
		for _, row := range rows {
			id, _ := row["id"].(string)
			used[id] = true
		}
	}
	incidentID, taskID := incident.ID, task.ID
	for n := 2; used[incident.ID] || used[task.ID]; n++ {
		incident.ID = fmt.Sprintf("%s-%d", incidentID, n)
		task.ID = fmt.Sprintf("%s-%d", taskID, n)
	}
	incident.TaskRefs = []string{task.ID}
	task.IncidentRef = incident.ID
	incidentRow, err := types.ToMap(incident)
	if err != nil {
		return err
	}
	taskRow, err := types.ToMap(task)
	t["incidents.jsonl"] = append(incidents, incidentRow)
	t["tasks.jsonl"] = append(tasks, taskRow)
	return err
}
