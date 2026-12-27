package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"opencode-initializer/core/measure"
	"opencode-initializer/core/planner"
	"opencode-initializer/core/store"
)

// The protocol of the tools of the machine.
//
// The server speaks the protocol of the tools: initialize, then
// notifications/initialized, then tools/list, then tools/call. The
// answer of the server carries the number of the question, and the
// question of the client carries its own number.
const (
	mcpProtocolVersion = "2024-11-05"
)

// runMCPServer answers the machine through the protocol of the tools.
//
// The machine is not only a command line. The agents of the person — and
// the trackers of the organization — ask the machine through the same
// protocol they ask everything else, and the machine answers with what
// it knows: the plan, the tasks, the rights, the outcome of the work.
//
// The tools are the same work of the machine: what the command line says
// to the person, the tool says to the agent.
func runMCPServer(args []string) int {
	flags := flag.NewFlagSet("mcp-server", flag.ExitOnError)
	if err := flags.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, "aipdlc: the arguments are not readable")
		return 2
	}

	s := openStore()
	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()

	for {
		line, err := reader.ReadString('\n')
		if strings.TrimSpace(line) != "" {
			if !answerMCP(s, writer, line) {
				return 0
			}
		}
		if err != nil {
			return 0
		}
	}
}

// answerMCP answers one message of the protocol.
//
// The message is a question or a notice. A notice is answered with
// nothing, and a question is answered with the answer of the machine.
func answerMCP(s *store.Store, writer *bufio.Writer, line string) bool {
	var message struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}

	if err := json.Unmarshal([]byte(line), &message); err != nil {
		return true
	}

	// The notice is answered with nothing: the client is told that the
	// machine heard it, and the machine does not talk about itself.
	if len(message.ID) == 0 {
		return true
	}

	switch message.Method {
	case "initialize":
		writeMCP(writer, message.ID, map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "aipdlc",
				"version": coreVersion,
			},
		})
	case "tools/list":
		writeMCP(writer, message.ID, map[string]any{
			"tools": mcpTools(),
		})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(message.Params, &params)

		text, err := callMCPTool(s, params.Name, params.Arguments)
		if err != nil {
			writeMCP(writer, message.ID, map[string]any{
				"content": []map[string]any{{
					"type": "text",
					"text": "aipdlc: " + err.Error(),
				}},
				"isError": true,
			})
			return true
		}
		writeMCP(writer, message.ID, map[string]any{
			"content": []map[string]any{{
				"type": "text",
				"text": text,
			}},
		})
	default:
		writeMCP(writer, message.ID, map[string]any{
			"error": map[string]any{
				"code":    -32601,
				"message": "the method is not known: " + message.Method,
			},
		})
	}
	return true
}

// writeMCP writes the answer of the machine.
//
// The answer carries the number of the question, and the question of the
// client carries its own number: the answer belongs to the question.
func writeMCP(writer *bufio.Writer, id json.RawMessage, payload map[string]any) {
	payload["jsonrpc"] = "2.0"
	payload["id"] = json.RawMessage(id)

	encoded, err := json.Marshal(payload)
	if err != nil {
		return
	}
	writer.Write(encoded)
	writer.WriteByte('\n')
	writer.Flush()
}

// mcpTools says what the machine can be asked.
//
// The tools are the same work of the machine: what the command line says
// to the person, the tool says to the agent. The tool that gives the
// plan is the plan, and the tool that gives the rights is the rights.
func mcpTools() []map[string]any {
	return []map[string]any{
		{
			"name":        "aipdlc_plan",
			"description": "The order of the work, with the walls and the forecast of every task.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_tasks",
			"description": "The tasks of the work, with their state, their owner and their criteria.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_requirements",
			"description": "The requirements of the work, with the criteria that say what done means.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_rights",
			"description": "The rights of the machine: what it may do on its own, and why.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_measure",
			"description": "The outcome of the work, and whether the machine paid.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_incidents",
			"description": "The incidents of the machine, with the observation that opened each of them.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "aipdlc_releases",
			"description": "The releases of the machine, with the attestation and the way back.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

// callMCPTool calls the tool that was asked for.
//
// The tool is the work of the machine, and the answer is the answer of
// the same work that the command line does.
func callMCPTool(s *store.Store, name string, arguments map[string]any) (string, error) {
	switch name {
	case "aipdlc_plan":
		return mcpPlan(s)
	case "aipdlc_tasks":
		return mcpTasks(s)
	case "aipdlc_requirements":
		return mcpRequirements(s)
	case "aipdlc_rights":
		return mcpRights(s)
	case "aipdlc_measure":
		return mcpMeasure(s)
	case "aipdlc_incidents":
		return mcpIncidents(s)
	case "aipdlc_releases":
		return mcpReleases(s)
	}
	return "", fmt.Errorf("the tool is not known: %s", name)
}

// mcpPlan says the order of the work.
func mcpPlan(s *store.Store) (string, error) {
	tasks, err := s.Tasks()
	if err != nil {
		return "", err
	}
	history, err := s.History()
	if err != nil {
		history = nil
	}
	plan := planner.Build(tasks, history)

	encoded, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpTasks says the tasks of the work.
func mcpTasks(s *store.Store) (string, error) {
	tasks, err := s.Tasks()
	if err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpRequirements says the requirements of the work.
func mcpRequirements(s *store.Store) (string, error) {
	requirements, err := s.Requirements()
	if err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(requirements, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpRights says the rights of the machine.
func mcpRights(s *store.Store) (string, error) {
	rights, err := readRights(s.Root)
	if err != nil {
		return "", err
	}
	if rights == nil {
		return "the machine runs by the matrix of its core — no rule of the organization", nil
	}
	encoded, err := json.MarshalIndent(rights, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpMeasure says the outcome of the work.
func mcpMeasure(s *store.Store) (string, error) {
	history, err := s.History()
	if err != nil {
		return "", err
	}
	approvals, err := s.Approvals()
	if err != nil {
		return "", err
	}
	accepted := map[string]bool{}
	for _, approval := range approvals {
		if approval.Decision == "approved" {
			accepted[approval.SubjectRef] = true
		}
	}
	costs := costsOf(s)

	outcomes := make([]measure.Outcome, 0, len(history))
	for _, entry := range history {
		outcomes = append(outcomes, measure.Outcome{
			TaskRef:      entry.TaskRef,
			Labels:       entry.Labels,
			Accepted:     accepted[entry.TaskRef],
			CycleSeconds: entry.Seconds,
			Cost:         costs[entry.TaskRef],
		})
	}

	encoded, err := json.MarshalIndent(measure.Of(outcomes), "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpIncidents says the incidents of the machine.
func mcpIncidents(s *store.Store) (string, error) {
	incidents, err := s.Incidents()
	if err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(incidents, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// mcpReleases says the releases of the machine.
func mcpReleases(s *store.Store) (string, error) {
	releases, err := readReleases(s.Root)
	if err != nil {
		return "", err
	}
	encoded, err := json.MarshalIndent(releases, "", "  ")
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
