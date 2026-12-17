package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"opencode-initializer/core/types"
)

// TaskSource is where the work of the machine comes from.
//
// The source is one protocol and many systems: the tracker of the
// issues, the tracker of the work, the queue of the builds. The machine
// asks the source for the tasks, and the source answers with tasks of
// the contract of the task.
//
// The sources are in the tree of the project: the list of the sources is
// the same on every machine, and every machine decides which of them are
// switched on.
type TaskSource struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Protocol      string   `json:"protocol"`
	Endpoint      string   `json:"endpoint,omitempty"`
	Server        string   `json:"server,omitempty"`
	Tool          string   `json:"tool,omitempty"`
	Project       string   `json:"project,omitempty"`
	Enabled       bool     `json:"enabled"`
	Labels        []string `json:"labels,omitempty"`
	PriorityOfSrc int      `json:"priority_of_source,omitempty"`
}

// sourceRegistry is the file of the sources.
type sourceRegistry struct {
	Version string       `json:"version"`
	Sources []TaskSource `json:"sources"`
}

// readSources reads the sources of the project.
func readSources(root string) (sourceRegistry, error) {
	var registry sourceRegistry
	path := filepath.Join(root, "src", "data", "task-sources.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return registry, err
	}
	if err := json.Unmarshal(raw, &registry); err != nil {
		return registry, err
	}
	return registry, nil
}

// runSource shows the sources of the work and pulls the tasks from them.
//
// The sources are asked in their order: the smaller the number of the
// order, the earlier the source is asked. The tasks of the sources do
// not overwrite the tasks of the person of the machine — the person
// writes the tasks down, and the person decides.
func runSource(args []string) int {
	flags := flag.NewFlagSet("source", flag.ExitOnError)
	pull := flags.Bool("pull", false, "ask the sources for the tasks and write them down")
	asJSON := flags.Bool("json", false, "print the sources as JSON")
	flags.Parse(args)

	s := openStore()
	registry, err := readSources(s.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the sources of the work cannot be read: %v\n", err)
		return 1
	}

	if *asJSON {
		printJSON(registry)
		return 0
	}

	if !*pull {
		for _, source := range registry.Sources {
			state := "off"
			if source.Enabled {
				state = "on"
			}
			how := source.Protocol
			if source.Tool != "" {
				how = fmt.Sprintf("%s (%s/%s)", source.Protocol, source.Server, source.Tool)
			}
			fmt.Printf("%-12s %-8s %-28s %s\n", source.ID, state, source.Kind, how)
		}
		return 0
	}

	// The sources are asked in their order.
	ordered := append([]TaskSource{}, registry.Sources...)
	for i := range ordered {
		for j := i + 1; j < len(ordered); j++ {
			if ordered[j].PriorityOfSrc < ordered[i].PriorityOfSrc {
				ordered[i], ordered[j] = ordered[j], ordered[i]
			}
		}
	}

	pulled := 0
	for _, source := range ordered {
		if !source.Enabled {
			continue
		}
		tasks, err := pullFromSource(source, s.Root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the source %s cannot be read: %v\n", source.ID, err)
			continue
		}
		written := 0
		for _, task := range tasks {
			if err := s.AppendTask(task); err != nil {
				fmt.Fprintf(os.Stderr, "aipdlc: the task cannot be written: %v\n", err)
				continue
			}
			written++
		}
		pulled += written
		fmt.Printf("%-12s %d task(s)\n", source.ID, written)
	}

	fmt.Printf("pulled: %d task(s)\n", pulled)
	return 0
}

// pullFromSource asks one source for the tasks.
//
// A source that is reached through the MCP is asked with the tool of
// the source, and the answer is the tasks of the contract of the task.
// A source that is a file is read.
//
// The source that cannot be reached is not a failure of the machine: the
// person is told that the source did not answer, and the work goes on.
func pullFromSource(source TaskSource, root string) ([]types.Task, error) {
	switch source.Protocol {
	case "file":
		path := filepath.Join(root, "knowledge", "tasks.jsonl")
		return readTasksFile(path)
	case "mcp":
		if source.Tool == "" {
			return nil, fmt.Errorf("the source has no tool — nothing to ask")
		}
		return nil, fmt.Errorf("the tool %s of the server %s is not reachable from here",
			source.Tool, source.Server)
	default:
		return nil, fmt.Errorf("the protocol %s is not known", source.Protocol)
	}
}

// readTasksFile reads the tasks out of a file.
func readTasksFile(path string) ([]types.Task, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []types.Task
	for _, line := range splitJSONLines(string(raw)) {
		if line == "" {
			continue
		}
		var task types.Task
		if err := json.Unmarshal([]byte(line), &task); err != nil {
			continue
		}
		out = append(out, task)
	}
	return out, nil
}

// splitJSONLines splits the text into the lines that hold something.
func splitJSONLines(text string) []string {
	var out []string
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	if start < len(text) {
		out = append(out, text[start:])
	}
	return out
}
