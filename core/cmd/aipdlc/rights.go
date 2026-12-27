package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"opencode-initializer/core/types"
)

// The place of the rights of the machine.
//
// The rights are a file of the project, and the file is written by the
// person of the machine: the machine reads it and keeps it.
func rightsPath(root string) string {
	return filepath.Join(root, "src", "data", "rights.json")
}

// readRights reads the rights of the machine.
//
// The file that is not there means that the matrix of the core decides —
// the default of the machine is a good default, and the file is written
// when it is not good enough.
func readRights(root string) (*types.Rights, error) {
	raw, err := os.ReadFile(rightsPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var rights types.Rights
	if err := json.Unmarshal(raw, &rights); err != nil {
		return nil, fmt.Errorf("the rights of the machine are not readable: %w", err)
	}
	return &rights, nil
}

// runRights shows and writes the rights of the machine.
//
// The rights of the machine are what the person of the machine writes
// when the default is not the right one for their organization: the
// capability, the decision, and the reason.
func runRights(args []string) int {
	flags := flag.NewFlagSet("rights", flag.ExitOnError)
	action := flags.String("action", "show", "what to do: show, set, allow, ask, refuse")
	capability := flags.String("capability", "", "the capability the rule is about")
	decision := flags.String("decision", "", "the decision: allow, ask or refuse")
	reason := flags.String("reason", "", "why the rule is there")
	labels := flags.String("labels", "", "the labels of the task the rule is about, separated by commas")
	floor := flags.Int("risk-floor", 0, "the risk that the operation has whatever else says about it")
	asJSON := flags.Bool("json", false, "print as JSON")

	// The action may be the first word.
	//
	// The person writes "aipdlc rights ask --capability deploy" and does
	// not learn that the flags of the system come before the words.
	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		switch words[0] {
		case "show", "set", "allow", "ask", "refuse":
			*action = words[0]
		}
	}

	s := openStore()
	root := s.Root

	switch *action {
	case "show":
		return showRights(root, *asJSON)
	case "set":
		if *capability == "" || *decision == "" {
			fmt.Fprintln(os.Stderr, "aipdlc: say the capability and the decision: --capability and --decision")
			return 2
		}
		return setRight(root, *capability, *decision, *reason, *labels, *floor, *asJSON)
	case "allow", "ask", "refuse":
		if *capability == "" {
			fmt.Fprintln(os.Stderr, "aipdlc: say the capability with --capability")
			return 2
		}
		return setRight(root, *capability, *action, *reason, *labels, *floor, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the rights? show, set, allow, ask or refuse")
		return 2
	}
}

// showRights prints the rights of the machine.
func showRights(root string, asJSON bool) int {
	rights, err := readRights(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rights cannot be read: %v\n", err)
		return 1
	}
	if rights == nil {
		if asJSON {
			fmt.Println("{}")
			return 0
		}
		fmt.Println("the machine runs by the matrix of its core — no rule of the organization")
		fmt.Println("write one with: aipdlc rights ask --capability deploy --reason \"...\"")
		return 0
	}
	if asJSON {
		encoded, err := json.MarshalIndent(rights, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	fmt.Printf("the rights of the machine (version %d)\n", rights.Version)
	if rights.Default != "" {
		fmt.Printf("  the capabilities that no rule names: %s\n", rights.Default)
	}
	for _, right := range rights.Rules {
		fmt.Printf("  %-14s %-8s", right.Capability, right.Decision)
		if right.RiskFloor > 0 {
			fmt.Printf(" (the risk is at least %d)", right.RiskFloor)
		}
		if len(right.Labels) > 0 {
			fmt.Printf(" [%s]", joinLabels(right.Labels))
		}
		if right.Reason != "" {
			fmt.Printf(" — %s", right.Reason)
		}
		fmt.Println()
	}
	return 0
}

// setRight writes one rule of the rights of the machine.
//
// The rule replaces the rule about the same capability and the same
// labels: the rights of a machine are a state and not a history, and the
// history is in the commits of the project.
func setRight(root, capability, decision, reason, labels string, floor int, asJSON bool) int {
	rights, err := readRights(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rights cannot be read: %v\n", err)
		return 1
	}
	if rights == nil {
		rights = &types.Rights{Version: 1}
	}
	rights.Version++

	wanted := splitLabels(labels)
	rule := types.Right{
		Capability: capability,
		Decision:   decision,
		Reason:     reason,
		RiskFloor:  floor,
		Labels:     wanted,
	}

	replaced := false
	for i := range rights.Rules {
		if rights.Rules[i].Capability == capability &&
			joinLabels(rights.Rules[i].Labels) == joinLabels(wanted) {
			rights.Rules[i] = rule
			replaced = true
			break
		}
	}
	if !replaced {
		rights.Rules = append(rights.Rules, rule)
	}

	encoded, err := json.MarshalIndent(rights, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		return 1
	}
	path := rightsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the place of the rights cannot be made: %v\n", err)
		return 1
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rights cannot be written: %v\n", err)
		return 1
	}

	if asJSON {
		fmt.Println(string(encoded))
		return 0
	}
	fmt.Printf("%s: %s\n", capability, decision)
	if reason != "" {
		fmt.Printf("  %s\n", reason)
	}
	fmt.Printf("  the rights are written in %s\n", path)
	return 0
}

// splitLabels reads the labels of the rule.
func splitLabels(value string) []string {
	if value == "" {
		return nil
	}
	var out []string
	current := ""
	for _, r := range value {
		if r == ',' {
			if current != "" {
				out = append(out, current)
			}
			current = ""
			continue
		}
		current += string(r)
	}
	if current != "" {
		out = append(out, current)
	}
	return out
}

// joinLabels says the labels of the rule.
func joinLabels(labels []string) string {
	out := ""
	for i, label := range labels {
		if i > 0 {
			out += ","
		}
		out += label
	}
	return out
}
