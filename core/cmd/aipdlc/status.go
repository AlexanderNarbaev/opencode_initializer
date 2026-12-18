package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"opencode-initializer/core/types"
)

// runStatus says what the state of the machine is.
//
// The command is one place where the person of the machine sees
// everything: the work that is going to be done, the lessons that were
// confirmed, the candidates that wait for a person, the incidents that
// are open, and the rules the machine works by.
//
// The command reads the registry and it does not change it: the state
// is read, and a reading that changes what it reads is not a reading.
func runStatus(args []string) int {
	flags := flag.NewFlagSet("status", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the state as JSON")
	flags.Parse(args)

	s := openStore()

	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the work cannot be read: %v\n", err)
		return 1
	}
	lessons, err := s.Lessons()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the lessons cannot be read: %v\n", err)
		return 1
	}
	incidents, err := s.Incidents()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the incidents cannot be read: %v\n", err)
		return 1
	}
	rules, err := s.Rules()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rules cannot be read: %v\n", err)
		return 1
	}
	checklist, err := s.Checklist("default")
	if err != nil {
		checklist = types.Checklist{Name: "default"}
	}

	// The work is counted by its state.
	byState := map[string]int{}
	for _, task := range tasks {
		state := task.Status
		if state == "" {
			state = "unknown"
		}
		byState[state]++
	}

	// The candidates are the lessons that wait for a person, and the
	// candidates are in the file of the candidates — and the lessons
	// are in the file of the lessons.
	candidates, err := s.Candidates()
	if err != nil {
		candidates = nil
	}

	confirmed := 0
	for _, lesson := range lessons {
		if lesson.Status == "approved" {
			confirmed++
		}
	}

	openIncidents := 0
	for _, incident := range incidents {
		if incident.Status != "resolved" {
			openIncidents++
		}
	}

	state := map[string]any{
		"tasks":             len(tasks),
		"tasks_by_state":    byState,
		"lessons":           len(lessons),
		"lessons_confirmed": confirmed,
		"candidates":        len(candidates),
		"incidents":         len(incidents),
		"incidents_open":    openIncidents,
		"rules":             len(rules),
		"checklist":         len(checklist.Items),
	}

	if *asJSON {
		printJSON(state)
		return 0
	}

	fmt.Println("The state of the machine:")
	fmt.Printf("  the work        %d task(s)\n", len(tasks))
	if len(tasks) > 0 {
		states := make([]string, 0, len(byState))
		for name := range byState {
			states = append(states, name)
		}
		sortStrings(states)
		parts := make([]string, 0, len(states))
		for _, name := range states {
			parts = append(parts, fmt.Sprintf("%s %d", name, byState[name]))
		}
		fmt.Printf("                 %s\n", strings.Join(parts, ", "))
	}
	fmt.Printf("  the lessons     %d confirmed, %d waiting for a person\n", confirmed, len(candidates))
	fmt.Printf("  the incidents   %d, %d open\n", len(incidents), openIncidents)
	fmt.Printf("  the rules       %d rule(s), %d item(s) of the checklist\n", len(rules), len(checklist.Items))

	if len(candidates) > 0 {
		fmt.Println()
		fmt.Println("The lessons that wait for a person:")
		for _, candidate := range candidates {
			fmt.Printf("  %-8s %s\n", candidate.ID, candidate.Title)
		}
		fmt.Println("  Confirm one with: aipdlc lesson approve <ID> --by <person>")
	}

	return 0
}

// sortStrings sorts the names in place.
//
// The names are the states of the work, and the person reads them in
// the same order every time.
func sortStrings(names []string) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

// ensure the encoding is used — the state may be printed as JSON.
var _ = json.Marshal
