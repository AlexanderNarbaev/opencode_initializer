// Package mcp is a client of the servers of tools.
//
// The machine reaches the sources of the work through the protocol of
// the tools: the source is a server of tools, the machine asks it for
// the tasks, and the server answers with the tasks of the contract of
// the task.
//
// The client is written here and not taken from a library for three
// reasons: the machine of the person may have no network and no
// registry, the protocol is a small part of it — initialize, list the
// tools, call one of them — and the answer of the source has to be
// checked against the contract of the task before it is written down.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Request is one message of the protocol.
type Request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      *int   `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// Response is the answer of the server.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int            `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is the answer of the server that says it cannot.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Tool is a tool of the server.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"inputSchema,omitempty"`
}

// ToolsResult is the answer of the server to the request of the list of
// the tools.
type ToolsResult struct {
	Tools []Tool `json:"tools"`
}

// CallResult is the answer of the server to the call of a tool.
type CallResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

// Content is a piece of the answer of a tool.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// Client is a client of one server of tools.
type Client struct {
	command string
	args    []string
	env     []string
	dir     string

	process *exec.Cmd
	stdin   io.WriteCloser
	reader  *bufio.Scanner
	nextID  int
	timeout time.Duration
}

// New returns a client of the server.
//
// The server is a program of the machine: it is started when the machine
// asks the source, and it is stopped when the source has answered.
func New(command string, args []string, dir string, env []string) *Client {
	return &Client{
		command: command,
		args:    args,
		dir:     dir,
		env:     env,
		nextID:  1,
		timeout: 60 * time.Second,
	}
}

// Start starts the server and says hello to it.
//
// The hello is the handshake of the protocol: without it the server
// does not answer, and the machine does not know whether the server is
// there.
func (c *Client) Start(ctx context.Context) error {
	if c.command == "" {
		return fmt.Errorf("the server of the tools has no program")
	}

	command := exec.CommandContext(ctx, c.command, c.args...)
	command.Dir = c.dir
	command.Env = c.env

	stdin, err := command.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	command.Stderr = io.Discard

	if err := command.Start(); err != nil {
		return fmt.Errorf("the server of the tools did not start: %w", err)
	}
	c.process = command
	c.stdin = stdin
	c.reader = bufio.NewScanner(stdout)
	c.reader.Buffer(make([]byte, 4096), 4<<20)

	// The handshake.
	result, err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "opencode-initializer",
			"version": "1.0.0",
		},
	})
	if err != nil {
		c.Stop()
		return fmt.Errorf("the server of the tools did not answer the hello: %w", err)
	}
	var hello struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if json.Unmarshal(result, &hello) != nil || hello.ProtocolVersion != "2024-11-05" {
		c.Stop()
		return fmt.Errorf("unsupported MCP protocol version")
	}

	// The server is told that the hello is over.
	if err := c.notify(ctx, "notifications/initialized", map[string]any{}); err != nil {
		c.Stop()
		return err
	}
	return nil
}

// Stop stops the server.
func (c *Client) Stop() {
	if c.process == nil {
		return
	}
	if c.process.Process != nil {
		_ = c.process.Process.Kill()
	}
	_ = c.process.Wait()
	c.process = nil
}

// Tools asks the server for the tools it has.
func (c *Client) Tools(ctx context.Context) ([]Tool, error) {
	raw, err := c.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var result ToolsResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

// Call calls one tool of the server and returns what it answered.
//
// The answer of the tool is the text of the answer. A tool that answers
// with a picture or with a table has no text, and the machine does not
// guess what it meant.
func (c *Client) Call(ctx context.Context, name string, arguments map[string]any) (string, error) {
	raw, err := c.call(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return "", err
	}
	var result CallResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", err
	}

	var text strings.Builder
	for _, piece := range result.Content {
		if piece.Type == "text" {
			text.WriteString(piece.Text)
			text.WriteString("\n")
		}
	}
	if result.IsError {
		return text.String(), fmt.Errorf("the tool %s said it cannot", name)
	}
	return text.String(), nil
}

// call sends one request and waits for the answer.
func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if c.process == nil {
		return nil, fmt.Errorf("the server of the tools is not started")
	}

	id := c.nextID
	c.nextID++

	request := Request{
		JSONRPC: "2.0",
		ID:      &id,
		Method:  method,
		Params:  params,
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	encoded = append(encoded, '\n')

	if c.stdin == nil {
		return nil, fmt.Errorf("the server of the tools is not started")
	}
	if _, err := c.stdin.Write(encoded); err != nil {
		return nil, fmt.Errorf("the request cannot be written: %w", err)
	}

	// The answer comes on the line of the server. The lines that are
	// not the answer are skipped: a server may write what it is doing
	// on the same stream.
	deadline := time.Now().Add(c.timeout)
	for time.Now().Before(deadline) {
		if !c.reader.Scan() {
			return nil, fmt.Errorf("missing or oversized MCP response")
		}
		line := strings.TrimSpace(c.reader.Text())
		if line == "" {
			continue
		}

		var response Response
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			continue
		}
		if response.ID == nil || *response.ID != id {
			continue
		}
		if response.JSONRPC != "2.0" {
			return nil, fmt.Errorf("invalid JSON-RPC version")
		}
		if response.Error != nil {
			return nil, fmt.Errorf("%s: %s", method, response.Error.Message)
		}
		return response.Result, nil
	}
	return nil, fmt.Errorf("the server of the tools did not answer in %s", c.timeout)
}

// notify sends a message that expects no answer.
func (c *Client) notify(ctx context.Context, method string, params any) error {
	request := Request{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	if c.stdin == nil {
		return fmt.Errorf("the server of the tools is not started")
	}
	_, err = c.stdin.Write(encoded)
	return err
}
