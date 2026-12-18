package mcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The client talks to the server of the tools.
//
// The test starts a server that is not a server of the tools: it is a
// program that speaks the protocol, and it answers. The client does not
// care which server it is talking to — it cares that the handshake is
// answered and that the answer of the tool comes back.
func TestTheClientTalksToTheServer(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "server.sh")

	// A server that speaks the protocol: it answers the hello and it
	// answers the list of the tools.
	body := testServerBody(`
    *'"initialize"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05","capabilities":{}}}\n' "$id"
      ;;
    *'"tools/list"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"list-tasks","description":"the tasks of the tracker"}]}}\n' "$id"
      ;;
    *'"tools/call"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"the first task"}]}}\n' "$id"
      ;;
  esac
done
`)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := New("bash", []string{script}, dir, os.Environ())
	if err := client.Start(ctx); err != nil {
		t.Fatalf("the server of the tools did not answer the hello: %v", err)
	}
	defer client.Stop()

	tools, err := client.Tools(ctx)
	if err != nil {
		t.Fatalf("the tools cannot be read: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "list-tasks" {
		t.Fatalf("the tools of the server must be read, got %v", tools)
	}

	answer, err := client.Call(ctx, "list-tasks", map[string]any{})
	if err != nil {
		t.Fatalf("the tool did not answer: %v", err)
	}
	if !strings.Contains(answer, "the first task") {
		t.Fatalf("the answer of the tool must come back, got %q", answer)
	}
}

// The answer of the server that says it cannot is an error, and not an
// empty answer.
//
// An empty answer and an answer that says "I cannot" are different
// things, and the machine has to know which one it got.
func TestTheErrorOfTheServerIsAnError(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "server.sh")

	// The server answers with the number that was asked for: the
	// client matches the answer to the request by its number, and the
	// server that answers with another number is not heard.
	body := testServerBody(`
    *'"initialize"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05"}}\n' "$id"
      ;;
    *'"tools/call"'*)
      printf '{"jsonrpc":"2.0","id":%s,"error":{"code":-32000,"message":"the tracker is closed"}}\n' "$id"
      ;;
    *'"tools/list"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"list-tasks"}]}}\n' "$id"
      ;;
  esac
done
`)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := New("bash", []string{script}, dir, os.Environ())
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop()

	_, err := client.Call(ctx, "list-tasks", map[string]any{})
	if err == nil {
		t.Fatal("the error of the server must be an error")
	}
	if !strings.Contains(err.Error(), "the tracker is closed") {
		t.Fatalf("the error must say what the server said, got %v", err)
	}
}

// The message of the protocol is the message of the protocol.
//
// The fields of the message are named by the protocol and not by the
// program: a server of another language has to understand it.
func TestTheMessageOfTheProtocolIsTheMessageOfTheProtocol(t *testing.T) {
	encoded, err := json.Marshal(Request{
		JSONRPC: "2.0",
		Method:  "tools/list",
		Params:  map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, wanted := range []string{`"jsonrpc":"2.0"`, `"method":"tools/list"`} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("the message must carry %s, got %s", wanted, text)
		}
	}
}

// The client that was never started does not answer.
//
// A client that has no server behind it is a client that says so, and
// not a client that hangs.
func TestTheClientThatWasNeverStartedDoesNotAnswer(t *testing.T) {
	client := New("", nil, "", nil)
	if _, err := client.Tools(context.Background()); err == nil {
		t.Fatal("the client without a server must say so")
	}
}

// The server that cannot be started is said plainly.
func TestTheServerThatCannotStartIsSaidPlainly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := New("this-program-does-not-exist", nil, "", nil)
	err := client.Start(ctx)
	if err == nil {
		t.Fatal("the server that cannot start must be an error")
	}
	if !strings.Contains(err.Error(), "did not start") {
		t.Fatalf("the error must say that the server did not start, got %v", err)
	}
}

// The program of the server is run as it is written.
func TestTheProgramOfTheServerIsRunAsItIsWritten(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	script := filepath.Join(dir, "server.sh")

	body := `#!/usr/bin/env bash
touch "` + marker + `"
while IFS= read -r line; do
  id="$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')"
  case "$line" in
    *'"initialize"'*)
      printf '{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05"}}\n' "$id"
      ;;
  esac
done
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := New("bash", []string{script}, dir, os.Environ())
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer client.Stop()

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the program of the server must be run: %v", err)
	}
}

// The command of the server is looked for before it is run.
func TestTheCommandOfTheServerIsLookedFor(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("the shell of the machine is not here")
	}
	client := New("bash", []string{"-c", "true"}, "", os.Environ())
	if client.command != "bash" {
		t.Fatalf("the command of the server must be kept, got %s", client.command)
	}
}

// testServerBody makes the body of a server that speaks the protocol.
//
// The server answers with the number that was asked for, and the client
// matches the answer to the request by its number.
func testServerBody(cases string) string {
	return `#!/usr/bin/env bash
while IFS= read -r line; do
  # The number of the answer is the number of the question: the client
  # matches the answer to the request by it.
  id="$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')"
  case "$line" in
    *'"notifications/initialized"'*)
      :
      ;;
` + cases + `
  esac
done
`
}
