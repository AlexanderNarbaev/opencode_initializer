package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The tree of the test.
func mcpTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	for _, dir := range []string{"knowledge", "contracts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "contracts", "task.schema.json"),
		[]byte(`{"type":"object"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	task := types.Task{
		ID: "T-MCP-001", Title: "the work of the test",
		Priority: 10, Status: "proposed", Owner: "the agent",
		Acceptance: []string{"the work is done"},
		CreatedAt:  types.Now(), UpdatedAt: types.Now(),
	}
	row, err := types.ToMap(task)
	if err != nil {
		t.Fatal(err)
	}
	if err := types.AppendJSONL(types.KnowledgePath(root, "tasks.jsonl"), row); err != nil {
		t.Fatal(err)
	}
	return root
}

// The answer of the machine carries the number of the question.
//
// The question of the client carries its own number, and the answer
// belongs to that question: an answer without the number of the
// question is not an answer to anything.
func TestTheAnswerCarriesTheNumberOfTheQuestion(t *testing.T) {
	root := mcpTree(t)

	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}

	var buffer strings.Builder
	writer := bufio.NewWriter(&buffer)

	for _, message := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	} {
		answerMCP(s, writer, message)
	}
	writer.Flush()

	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("the machine must answer both questions, got %d answers", len(lines))
	}
	for i, want := range []string{`"id":1`, `"id":2`} {
		if !strings.Contains(lines[i], want) {
			t.Fatalf("the answer %d must carry %s, got %s", i, want, lines[i])
		}
	}
}

// The notice is answered with nothing.
//
// The client is told that the machine heard it, and the machine does not
// talk about itself.
func TestTheNoticeIsAnsweredWithNothing(t *testing.T) {
	root := mcpTree(t)

	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}

	var buffer strings.Builder
	writer := bufio.NewWriter(&buffer)

	answerMCP(s, writer, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	writer.Flush()

	if buffer.String() != "" {
		t.Fatalf("the notice must be answered with nothing, got %q", buffer.String())
	}
}

// The machine says what it can be asked.
//
// The tools are the same work of the machine: what the command line says
// to the person, the tool says to the agent.
func TestTheMachineSaysWhatItCanBeAsked(t *testing.T) {
	tools := mcpTools()
	if len(tools) == 0 {
		t.Fatal("the machine must have tools")
	}

	names := map[string]bool{}
	for _, tool := range tools {
		name, _ := tool["name"].(string)
		if name == "" {
			t.Fatal("every tool must have a name")
		}
		if tool["description"] == "" {
			t.Fatalf("the tool %s must say what it does", name)
		}
		if tool["inputSchema"] == nil {
			t.Fatalf("the tool %s must say what it takes", name)
		}
		names[name] = true
	}

	for _, want := range []string{
		"aipdlc_plan", "aipdlc_tasks", "aipdlc_requirements",
		"aipdlc_rights", "aipdlc_measure", "aipdlc_incidents", "aipdlc_releases",
	} {
		if !names[want] {
			t.Fatalf("the machine must have the tool %s", want)
		}
	}
}

// The tool answers with what the machine knows.
//
// The plan of the tool is the plan of the command line, and the tasks of
// the tool are the tasks of the command line.
func TestTheToolAnswersWithWhatTheMachineKnows(t *testing.T) {
	root := mcpTree(t)

	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}

	answer, err := callMCPTool(s, "aipdlc_tasks", nil)
	if err != nil {
		t.Fatalf("the tool must answer: %v", err)
	}
	if !strings.Contains(answer, "T-MCP-001") {
		t.Fatalf("the answer must name the task, got %s", answer)
	}

	answer, err = callMCPTool(s, "aipdlc_plan", nil)
	if err != nil {
		t.Fatalf("the tool must answer: %v", err)
	}
	if !strings.Contains(answer, "T-MCP-001") {
		t.Fatalf("the plan must name the task, got %s", answer)
	}
}

// The tool that is not known is said.
//
// The machine does not answer with silence about a tool it does not
// have: the agent must know that it asked wrong.
func TestTheToolThatIsNotKnownIsSaid(t *testing.T) {
	root := mcpTree(t)

	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}

	_, err = callMCPTool(s, "aipdlc_nothing", nil)
	if err == nil {
		t.Fatal("the tool that is not known must be said")
	}
	if !strings.Contains(err.Error(), "not known") {
		t.Fatalf("the reason must say that the tool is not known, got %v", err)
	}
}

// The answer of the machine is a JSON.
//
// The agent reads the answer of the machine with the same reader it reads
// everything else with.
func TestTheAnswerIsAJSON(t *testing.T) {
	root := mcpTree(t)

	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}

	answer, err := callMCPTool(s, "aipdlc_tasks", nil)
	if err != nil {
		t.Fatal(err)
	}

	var parsed []types.Task
	if err := json.Unmarshal([]byte(answer), &parsed); err != nil {
		t.Fatalf("the answer must be a JSON: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("the answer must hold the task, got %d", len(parsed))
	}
}

func TestMCPResultIncludesCompletedPlan(t *testing.T) {
	root := mcpTree(t)
	t.Setenv("AIPDLC_KUBECTL", "/bin/false")
	file := filepath.Join(root, "knowledge", "tasks.jsonl")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte(strings.Replace(string(data), "proposed", "done", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	answerMCP(s, bufio.NewWriter(&b), `{"jsonrpc":"2.0","method":"tools/call","id":"q","params":{"name":"aipdlc_plan"}}`)
	var msg struct {
		Result struct{ Content []struct{ Text string } }
	}
	if err = json.Unmarshal([]byte(b.String()), &msg); err != nil || len(msg.Result.Content) != 1 {
		t.Fatal(b.String(), err)
	}
	var plan map[string]json.RawMessage
	if err = json.Unmarshal([]byte(msg.Result.Content[0].Text), &plan); err != nil || !strings.Contains(string(plan["positions"]), "T-MCP-001") {
		t.Fatal(plan, err)
	}
}
