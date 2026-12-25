package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/mcp"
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
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Kind          string         `json:"kind"`
	Protocol      string         `json:"protocol"`
	Endpoint      string         `json:"endpoint,omitempty"`
	Server        string         `json:"server,omitempty"`
	Tool          string         `json:"tool,omitempty"`
	Arguments     map[string]any `json:"arguments,omitempty"`
	Project       string         `json:"project,omitempty"`
	Enabled       bool           `json:"enabled"`
	Labels        []string       `json:"labels,omitempty"`
	PriorityOfSrc int            `json:"priority_of_source,omitempty"`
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

// sourceOffLine is what the pull says about a source that is off.
//
// The source that is off is said, and not skipped in silence: the person
// reads the lines of the sources and sees which of them were asked.
const sourceOffLine = "off — it is not asked"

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

	// The work that the machine already holds.
	existing, err := s.Tasks()
	if err != nil {
		existing = nil
	}

	pulled := 0
	for _, source := range ordered {
		if !source.Enabled {
			// The source that is off is said, and not skipped in silence.
			//
			// The person reads the lines of the sources and sees which
			// of them were asked. A source that is not in the lines is a
			// source that the person thinks was asked — and the work
			// that it holds is work that the person waits for.
			fmt.Printf("%-12s %s\n", source.ID, sourceOffLine)
			continue
		}
		tasks, err := pullFromSource(source, s.Root)
		if err != nil {
			// The source that did not answer is said in the line of the
			// source, and not only in the error.
			//
			// The person reads the lines of the sources and sees
			// which of them answered and which of them did not — and
			// the source that did not answer is not a failure of the
			// machine: the work goes on, and the source is asked again
			// at the next turn.
			fmt.Printf("%-12s did not answer — %v\n", source.ID, err)
			continue
		}
		// The task that the machine already has is not taken again.
		//
		// The source is asked at every turn of the machine, and the
		// task it holds is still there. A machine that writes the task
		// twice has two copies of one work, and the plan of the work
		// counts one work twice.
		known := map[string]bool{}
		for _, task := range existing {
			known[task.ID] = true
		}

		written := 0
		for _, task := range tasks {
			if known[task.ID] {
				continue
			}
			known[task.ID] = true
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
		return pullFromMCP(source, root)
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

// pullFromMCP asks the server of the source for the tasks.
//
// The server of the source is a program of the machine, and it is
// started for the asking and stopped after it. The answer of the tool
// is the tasks of the contract of the task — and the tasks that do not
// fit the contract are dropped: a task that does not fit is a guess of
// the server, and a guess does not enter the registry of the work.
func pullFromMCP(source TaskSource, root string) ([]types.Task, error) {
	server, found := findMCPServer(root, source.Server)
	if !found {
		return nil, fmt.Errorf("the server %s is not in the configuration of the machine", source.Server)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// The token of the server.
	//
	// A server of a system that has a token of its own wants the token:
	// the server of the issues of the project on GitHub wants the token
	// of the person, and without it the server asks the person to
	// authorize it in a browser — and a machine that cannot open a
	// browser does not get the work.
	//
	// The token is taken from the command line of GitHub and it is
	// given to the server in its environment. The token is not printed
	// and it is not written anywhere.
	env := os.Environ()
	if token := serverToken(); token != "" {
		env = append(env, "GITHUB_PERSONAL_ACCESS_TOKEN="+token)
	}

	client := mcp.New(server.Command, server.Args, root, env)
	if err := client.Start(ctx); err != nil {
		return nil, fmt.Errorf("the server %s did not start: %w", source.Server, err)
	}
	defer client.Stop()

	tools, err := client.Tools(ctx)
	if err != nil {
		return nil, fmt.Errorf("the tools of the server %s cannot be read: %w", source.Server, err)
	}

	hasTool := false
	for _, tool := range tools {
		if tool.Name == source.Tool {
			hasTool = true
			break
		}
	}
	if !hasTool {
		return nil, fmt.Errorf("the server %s has no tool %s", source.Server, source.Tool)
	}

	answer, err := client.Call(ctx, source.Tool, source.Arguments)
	if err != nil {
		return nil, fmt.Errorf("the tool %s did not answer: %w", source.Tool, err)
	}

	return parseTasks(answer, source)
}

// mcpServer is a server of tools of the machine.
type mcpServer struct {
	Name    string
	Command string
	Args    []string
}

// findMCPServer finds the server of the source in the configuration of
// the machine.
//
// The configuration of the agent is the configuration of the machine:
// the servers of the tools of the machine are written down there, and
// the source of the work is one of them.
func findMCPServer(root, name string) (mcpServer, bool) {
	if name == "" {
		return mcpServer{}, false
	}

	for _, path := range []string{
		filepath.Join(root, "opencode.json"),
		filepath.Join(os.Getenv("HOME"), ".config", "opencode", "opencode.json"),
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var config struct {
			MCP map[string]struct {
				Command any   `json:"command"`
				Args    []any `json:"args"`
				Enabled *bool `json:"enabled"`
			} `json:"mcp"`
		}
		if err := json.Unmarshal([]byte(stripJSONComments(string(raw))), &config); err != nil {
			continue
		}
		entry, found := config.MCP[name]
		if !found {
			continue
		}
		if entry.Enabled != nil && !*entry.Enabled {
			continue
		}

		server := mcpServer{Name: name}
		switch command := entry.Command.(type) {
		case string:
			server.Command = command
		case []any:
			if len(command) > 0 {
				server.Command, _ = command[0].(string)
				for _, item := range command[1:] {
					if text, ok := item.(string); ok {
						server.Args = append(server.Args, text)
					}
				}
			}
		}
		if server.Command == "" {
			continue
		}
		return server, true
	}
	return mcpServer{}, false
}

// stripJSONComments takes the comments of the JSON out.
//
// The configuration of the agent is JSON with comments, and the machine
// reads it.
func stripJSONComments(raw string) string {
	var out strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	return out.String()
}

// sourceTask is a task as a tracker gives it.
//
// The trackers name the parts of a task differently: GitHub calls the
// text of the issue the body and the number of the issue the number,
// and the contract of the task calls the text the description and the
// identity the id. The source is a system, and the contract is ours —
// the translation happens here, in one place.
type sourceTask struct {
	ID          string   `json:"id"`
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Description string   `json:"description"`
	State       string   `json:"state"`
	Status      string   `json:"status"`
	Priority    int      `json:"priority"`
	Owner       string   `json:"owner"`
	Labels      []string `json:"labels"`
	Acceptance  []string `json:"acceptance"`
	Checks      []string `json:"checks"`
	DependsOn   []string `json:"depends_on"`
	Assignees   []struct {
		Login string `json:"login"`
	} `json:"assignees"`
}

// toTask turns the task of a tracker into the task of the contract.
func (s sourceTask) toTask(source TaskSource) types.Task {
	task := types.Task{
		ID:          s.ID,
		Title:       s.Title,
		Description: s.Description,
		Owner:       s.Owner,
		Priority:    s.Priority,
		Status:      s.Status,
		Acceptance:  s.Acceptance,
		Checks:      s.Checks,
		DependsOn:   s.DependsOn,
		Labels:      s.Labels,
	}
	if task.Description == "" {
		task.Description = s.Body
	}
	if task.Owner == "" && len(s.Assignees) > 0 {
		task.Owner = s.Assignees[0].Login
	}
	if task.ID == "" && s.Number > 0 {
		task.ID = fmt.Sprintf("T-%s-%d", source.ID, s.Number)
	}
	return task
}

// parseTasks reads the tasks out of the answer of the tool.
//
// The answer is JSON, and it is either a list of tasks or an object
// with the tasks under a key. The tasks that do not fit the contract of
// the task are dropped: a task that does not fit is a guess, and a guess
// does not enter the registry of the work.
func parseTasks(answer string, source TaskSource) ([]types.Task, error) {
	var tasks []types.Task

	trimmed := strings.TrimSpace(answer)
	if trimmed == "" {
		return nil, nil
	}

	if strings.HasPrefix(trimmed, "[") {
		var raw []sourceTask
		if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
			return nil, fmt.Errorf("the answer of the source is not a list of tasks: %w", err)
		}
		for _, item := range raw {
			tasks = append(tasks, item.toTask(source))
		}
	} else if strings.HasPrefix(trimmed, "{") {
		// The answer of a tracker is often an object with the issues
		// under a key.
		var wrapper map[string]json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &wrapper); err != nil {
			return nil, fmt.Errorf("the answer of the source is not JSON: %w", err)
		}
		for _, value := range wrapper {
			var list []sourceTask
			if err := json.Unmarshal(value, &list); err == nil && len(list) > 0 {
				for _, item := range list {
					tasks = append(tasks, item.toTask(source))
				}
			}
		}
	} else {
		var wrapper map[string]any
		if err := json.Unmarshal([]byte(trimmed), &wrapper); err != nil {
			return nil, fmt.Errorf("the answer of the source is not JSON: %w", err)
		}
		for _, value := range wrapper {
			list, ok := value.([]any)
			if !ok {
				continue
			}
			encoded, err := json.Marshal(list)
			if err != nil {
				continue
			}
			var found []types.Task
			if err := json.Unmarshal(encoded, &found); err == nil {
				tasks = append(tasks, found...)
			}
		}
	}

	var kept []types.Task
	for _, task := range tasks {
		if task.ID == "" {
			// The identity of a task that came from a source is made of
			// the words of the source and of a number — and of nothing
			// else.
			//
			// The title of the task is not a part of the identity: the
			// title is in the words of a person, and a person writes
			// words that are not letters of the Latin alphabet.
			task.ID = fmt.Sprintf("T-%s-%d", source.ID, len(kept)+1)
		}
		if task.Title == "" {
			continue
		}
		if task.Status == "" {
			task.Status = "proposed"
		}
		if task.Priority == 0 {
			task.Priority = 100
		}
		// The acceptance of the task comes from the source.
		//
		// A source says what has to be true when the work is done, and
		// the machine checks that. The lines of the body of the issue
		// that begin with a check mark are the acceptance — and the
		// lines that begin with a dash are the checks.
		if len(task.Acceptance) == 0 {
			task.Acceptance = markedLines(task.Description, "- [ ] ")
		}
		if len(task.Checks) == 0 {
			task.Checks = markedLines(task.Description, "- [ ] ")
		}
		kept = append(kept, task)
	}
	return kept, nil
}

// serverToken reads the token of the person out of the command line of
// GitHub.
//
// The token is not printed and it is not written to a file: it is taken
// from the place where GitHub keeps it and it is given to the server
// that needs it. A machine that has no token of GitHub says so and
// asks the person for the authorization.
func serverToken() string {
	command := exec.Command("gh", "auth", "token")
	output, err := command.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

// markedLines takes the lines of the text that begin with the mark.
//
// The mark is the way the source says "this has to be true": the lines
// that begin with it are the acceptance of the task, and the lines that
// do not are the prose of the source.
func markedLines(text string, mark string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, mark) {
			continue
		}
		cleaned := strings.TrimSpace(strings.TrimPrefix(trimmed, mark))
		if cleaned == "" {
			continue
		}
		out = append(out, cleaned)
	}
	return out
}
