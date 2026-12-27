// Package forge opens the pull request of the work in the place of the
// organization.
//
// The system makes the branch, the commit and the body. The forge opens
// the pull request, and the forge is not the system's to build: it is
// the place where the organization sees its work — a GitHub, a GitLab, a
// Gerrit, whatever the organization uses.
//
// Two protocols are spoken:
//
//   - **command** — the command of the organization opens the pull
//     request, and the placeholders {title}, {body}, {base} and {branch}
//     are filled in with the work;
//   - **mcp** — a tool of an MCP server opens it.
//
// The third protocol is the one that matters most: **nothing**. The
// system can make the pull request and print what the person of the
// machine must do by hand, and a machine that has no forge is still a
// machine that makes the work.
package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"opencode-initializer/core/mcp"
	"opencode-initializer/core/types"
)

// Registry is the file of the forges of the organization.
//
// The file is `src/data/forges.json`, and the registry of the forges is
// a data file of the project: the organization writes it, and the system
// reads it.
const Registry = "src/data/forges.json"

// Request is what the forge is asked to do.
type Request struct {
	// Forge is the forge the pull request is opened in.
	Forge types.Forge

	// PullRequest is the pull request the system made.
	PullRequest types.PullRequest

	// BodyPath is where the body of the pull request is written.
	BodyPath string

	// Root is the tree of the project.
	Root string

	// Timeout is the bound of the opening.
	Timeout time.Duration
}

// Result is what the forge answered.
type Result struct {
	// Opened says whether the pull request was opened.
	Opened bool

	// URL is where the pull request is, when the forge says.
	URL string

	// Output is what the forge answered.
	Output string

	// Error is the failure of the opening, when there is one.
	Error error
}

// Open opens the pull request in the forge.
//
// The forge is asked, and the answer of the forge is returned: the
// address of the pull request, or the failure of the opening. The system
// does not build a forge, and the absence of one is not a failure of the
// work: the pull request is made either way.
func Open(request Request) Result {
	switch request.Forge.Protocol {
	case "command":
		return openByCommand(request)
	case "mcp":
		return openByMCP(request)
	default:
		return Result{Error: fmt.Errorf("the protocol of the forge is not known: %s", request.Forge.Protocol)}
	}
}

// openByCommand asks the command of the organization.
//
// The placeholders of the command are filled in with the work: the
// title of the pull request, the file of the body, the branch and the
// base. The command runs in the tree of the project, and the answer of
// it is the answer of the opening.
func openByCommand(request Request) Result {
	command := request.Forge.Command
	if command == "" {
		return Result{Error: fmt.Errorf("the forge %s names no command", request.Forge.ID)}
	}

	filled := strings.NewReplacer(
		"{title}", shellQuote(request.PullRequest.Title),
		"{body}", shellQuote(request.BodyPath),
		"{base}", shellQuote(request.PullRequest.Base),
		"{branch}", shellQuote(request.PullRequest.Branch),
		"{id}", shellQuote(request.PullRequest.ID),
	).Replace(command)

	bound := request.Timeout
	if bound <= 0 {
		bound = 2 * time.Minute
	}

	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()

	out, err := exec.CommandContext(ctx, "sh", "-c", filled).CombinedOutput()
	result := Result{Output: strings.TrimSpace(string(out))}
	if err != nil {
		result.Error = fmt.Errorf("the forge %s did not open the pull request: %s",
			request.Forge.ID, result.Output)
		return result
	}
	result.Opened = true
	result.URL = urlOf(result.Output)
	return result
}

// openByMCP asks the tool of the server.
//
// The server of the organization is asked through the protocol of the
// tools: the arguments of the tool are the work, and the answer of the
// server is the address of the pull request.
func openByMCP(request Request) Result {
	if request.Forge.Server == "" || request.Forge.Tool == "" {
		return Result{Error: fmt.Errorf("the forge %s names no server or no tool", request.Forge.ID)}
	}

	client := mcp.New("mcp", []string{"run", "-m", request.Forge.Server}, request.Root, nil)
	if err := client.Start(context.Background()); err != nil {
		return Result{Error: fmt.Errorf("the server of the forge %s is not here: %w", request.Forge.ID, err)}
	}
	defer client.Stop()

	arguments := map[string]any{
		"title": request.PullRequest.Title,
		"body":  request.PullRequest.Body,
		"base":  request.PullRequest.Base,
		"head":  request.PullRequest.Branch,
	}
	for name, value := range request.Forge.Arguments {
		arguments[name] = value
	}

	out, err := client.Call(context.Background(), request.Forge.Tool, arguments)
	if err != nil {
		return Result{Error: fmt.Errorf("the forge %s did not open the pull request: %w", request.Forge.ID, err)}
	}
	result := Result{Opened: true, Output: strings.TrimSpace(out)}
	result.URL = urlOf(out)
	return result
}

// urlOf says the address of the pull request in the answer of the forge.
//
// The answer of a forge is a text, and the address of the pull request
// is in it: the answer of the command of GitHub is the address, and the
// answer of the tool of the server is a JSON with the address in it.
func urlOf(output string) string {
	for _, field := range []string{"\"url\"", "\"html_url\""} {
		index := strings.Index(output, field)
		if index < 0 {
			continue
		}
		rest := output[index+len(field):]
		colon := strings.Index(rest, ":")
		if colon < 0 {
			continue
		}
		rest = strings.TrimSpace(rest[colon+1:])
		rest = strings.TrimLeft(rest, " ")
		if strings.HasPrefix(rest, "\"") {
			rest = rest[1:]
			end := strings.Index(rest, "\"")
			if end > 0 {
				return rest[:end]
			}
		}
	}
	// The answer is the address itself.
	fields := strings.Fields(output)
	for _, field := range fields {
		if strings.HasPrefix(field, "http://") || strings.HasPrefix(field, "https://") {
			return strings.TrimRight(field, ".,")
		}
	}
	return ""
}

// shellQuote says the text as the shell sees it.
//
// The title of the pull request is the words of the person, and the
// words of the person carry everything that a shell carries.
func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// Read reads the registry of the forges.
//
// The file that is not there means that the machine has no forge: the
// work is made, and the pull request is printed for the person of the
// machine to open by hand.
func Read(root string) (*types.Forges, error) {
	raw, err := os.ReadFile(root + "/" + Registry)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var registry types.Forges
	if err := unmarshal(raw, &registry); err != nil {
		return nil, fmt.Errorf("the registry of the forges is not readable: %w", err)
	}
	return &registry, nil
}

// Enabled says which forge is the one of the organization.
//
// The first forge that is enabled is the forge of the organization. A
// registry with no enabled forge is a registry with no forge: the work
// is made, and the pull request is printed.
func Enabled(registry *types.Forges) (types.Forge, bool) {
	if registry == nil {
		return types.Forge{}, false
	}
	for _, item := range registry.Forges {
		if item.Enabled {
			return item, true
		}
	}
	return types.Forge{}, false
}

// unmarshal reads the JSON of the registry.
func unmarshal(raw []byte, into any) error {
	return json.Unmarshal(raw, into)
}
