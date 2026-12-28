package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// runRequirement writes down the requirements and their criteria.
//
// The requirement is the intent of the work, in the words of the person.
// It carries the criteria that say what "done" means, and every criterion
// names a check that can be run.
//
// The requirement is approved by the person who writes it: the author is
// the approver, and the author is written down. The machine does not
// decide what the organization wants.
func runRequirement(args []string) int {
	flags := flag.NewFlagSet("requirement", flag.ExitOnError)
	action := flags.String("action", "add", "what to do: add, list, show")
	title := flags.String("title", "", "what is wanted, in one line")
	description := flags.String("description", "", "the whole of it")
	priority := flags.Int("priority", 50, "the order of the requirements among themselves")
	author := flags.String("by", "", "who writes it — the author approves it")
	requirementID := flags.String("id", "", "the requirement to look at")
	criterion := flags.String("criterion", "", "the condition, in the words of the person")
	criterionCheck := flags.String("check", "", "what proves the criterion — a script or a test of the tree")
	criterionExpected := flags.String("expected", "", "what the check must say for the criterion to be met")
	criterionRequired := flags.Bool("required", true, "whether the criterion must be met for the verdict to pass")
	asJSON := flags.Bool("json", false, "print as JSON")
	// The words of the person come first, and the flags come after.
	//
	// The standard library of the flags stops at the first argument that
	// is not a flag, and the person writes "requirement add Отчёт за
	// неделю --by человек". The arguments are taken apart first: the
	// flags and their values go to the flags, and the words that are
	// left are the title.
	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)

	// The action may be the first word.
	//
	// The person writes "requirement list" and means the list of the
	// requirements, and not a requirement that is called "list".
	if len(words) > 0 {
		switch words[0] {
		case "add", "list", "show":
			if *action == "add" {
				*action = words[0]
			}
			words = words[1:]
		}
	}

	s := openStore()

	switch *action {
	case "list":
		return listRequirements(s, *asJSON)
	case "show":
		return showRequirement(s, *requirementID, *asJSON)
	case "add":
	default:
		fmt.Fprintf(os.Stderr, "aipdlc: what to do with the requirement? add, list or show\n")
		return 2
	}

	// The title may come as a positional argument.
	//
	// The words of the person come first, and the flags come after: the
	// person writes "requirement add Отчёт за неделю" and does not
	// learn that the flags of the system come before the words.
	if *title == "" && len(words) > 0 {
		*title = strings.Join(words, " ")
	}
	// The action is not the title.
	//
	// The person writes "requirement add Отчёт за неделю", and the word
	// "add" says what to do and not what is wanted.
	if strings.HasPrefix(*title, *action+" ") {
		*title = strings.TrimPrefix(*title, *action+" ")
	}
	if strings.TrimSpace(*title) == "" || strings.TrimSpace(*author) == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: specify a nonempty --title and --by")
		return 2
	}
	if strings.TrimSpace(*criterion) == "" || strings.TrimSpace(*criterionExpected) == "" ||
		strings.TrimSpace(*criterionCheck) == "" || !filepath.IsLocal(*criterionCheck) ||
		filepath.Clean(*criterionCheck) != *criterionCheck || *criterionCheck == "." {
		fmt.Fprintln(os.Stderr, "aipdlc: specify --criterion, a project-relative --check and a nonempty --expected")
		return 2
	}

	requirement := types.Requirement{
		Version:     types.ContractVersion,
		Title:       *title,
		Description: *description,
		Priority:    *priority,
		Status:      "approved",
		ApprovedBy:  *author,
		ApprovedAt:  types.Now(),
		CreatedAt:   types.Now(),
		UpdatedAt:   types.Now(),
		Criteria: []types.AcceptanceCriterion{{
			ID:       "AC-001",
			Text:     *criterion,
			Check:    *criterionCheck,
			Expected: *criterionExpected,
			Required: *criterionRequired,
			Status:   "pending",
		}},
	}

	path := types.KnowledgePath(s.Root, "requirements.jsonl")
	err := types.UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		requirement.ID = store.NextIdentity(rows, "REQ")
		row, err := types.ToMap(requirement)
		if err != nil {
			return nil, err
		}
		return append(rows, row), nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the requirements cannot be written: %v\n", err)
		return 1
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(requirement, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s %s (priority %d)\n", requirement.ID, requirement.Title, requirement.Priority)
	for _, item := range requirement.Criteria {
		fmt.Printf("  %s %s: %s (expected %q)\n", item.ID, item.Text, item.Check, item.Expected)
	}
	return 0
}

// splitWordsAndFlags takes the arguments apart.
//
// The flags and their values go to the flags, and the words that are
// left are the title of the requirement. A flag with "=" in it carries
// its own value, and a flag without one takes the argument that stands
// after it.
func splitWordsAndFlags(args []string) ([]string, []string) {
	words := []string{}
	flagsOf := []string{}
	waiting := false

	for _, argument := range args {
		if waiting {
			flagsOf = append(flagsOf, argument)
			waiting = false
			continue
		}
		if strings.HasPrefix(argument, "-") {
			flagsOf = append(flagsOf, argument)
			// The flag with "=" in it carries its own value, and the flag
			// without one takes the argument that stands after it.
			if !strings.Contains(argument, "=") && !isBooleanFlag(argument) {
				waiting = true
			}
			continue
		}
		words = append(words, argument)
	}
	return words, flagsOf
}

// isBooleanFlag says whether the flag carries no value.
//
// The flags that carry no value are the ones that are asked for their
// own sake: the refusal, the printing as JSON, the dry run.
func isBooleanFlag(argument string) bool {
	switch argument {
	case "--network", "--json", "-json", "--refuse", "-refuse", "--dry-run", "-dry-run",
		"--required", "-required":
		return true
	}
	return false
}

// listRequirements prints the requirements of the machine.
func listRequirements(s *store.Store, asJSON bool) int {
	requirements, err := s.Requirements()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the requirements cannot be read: %v\n", err)
		return 1
	}
	if asJSON {
		encoded, err := json.MarshalIndent(requirements, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	if len(requirements) == 0 {
		fmt.Println("the machine has no requirements yet")
		return 0
	}
	for _, requirement := range requirements {
		fmt.Printf("%-10s p%-4d %-14s %s\n", requirement.ID, requirement.Priority,
			requirement.Status, requirement.Title)
	}
	return 0
}

// showRequirement prints one requirement with its criteria.
func showRequirement(s *store.Store, id string, asJSON bool) int {
	if id == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which requirement with --id")
		return 2
	}
	requirements, err := s.Requirements()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the requirements cannot be read: %v\n", err)
		return 1
	}
	for _, requirement := range requirements {
		if requirement.ID != id {
			continue
		}
		if asJSON {
			encoded, err := json.MarshalIndent(requirement, "", "  ")
			if err != nil {
				fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
				return 1
			}
			fmt.Println(string(encoded))
			return 0
		}
		fmt.Printf("%s %s (%s)\n", requirement.ID, requirement.Title, requirement.Status)
		if requirement.Description != "" {
			fmt.Printf("  %s\n", requirement.Description)
		}
		for _, item := range requirement.Criteria {
			check := item.Check
			if check == "" {
				check = "names no check"
			}
			fmt.Printf("  %s %s — %s\n", item.ID, item.Text, check)
		}
		return 0
	}
	fmt.Fprintf(os.Stderr, "aipdlc: no requirement %s\n", id)
	return 1
}
