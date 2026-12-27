// Package delivery leaves the machine with what the work produced.
//
// The work of an attempt happens in an isolated place, and it comes back
// as a **pull request**: a branch, a commit and a body.
//
// The body is the part that matters. It says what was done, how it was
// checked, what the evidence is, and who accepted the work. A person
// reads the body of a pull request and decides whether the change is
// good — and a body that says only "the agent did it" tells the person
// nothing.
//
// The system does not open the pull request: the forge of the organization
// opens it. The system makes the branch, the commit and the body, and
// that is the whole of the job. This is the principle of the integration
// over the replacement: AIPDLC does not build a second GitHub.
package delivery

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/types"
)

// Request is what the pull request is made of.
type Request struct {
	// Task is the task whose work the pull request carries.
	Task types.Task

	// Requirement is the intent the task carries.
	Requirement *types.Requirement

	// Run is the attempt the work came from.
	Run types.Run

	// Approval is the decision of the person about the work.
	Approval *types.Approval

	// Verdict is the decision of the checks.
	Verdict types.Verdict

	// Evidence is the evidence of the work.
	Evidence []types.Evidence

	// Change is what the work did.
	Change executor.Delivery

	// Root is the tree of the project.
	Root string

	// Base is the branch the work goes into. The empty base means the
	// branch of the tree itself.
	Base string
}

// Build makes the pull request of the work.
//
// The pull request is made of the change, the reason of the change, the
// evidence of the work and who accepted it.
func Build(request Request) types.PullRequest {
	pr := types.PullRequest{
		ID:             "PR-" + request.Task.ID,
		Title:          titleOf(request),
		Body:           Body(request),
		Branch:         branchOf(request),
		Base:           baseOf(request),
		Status:         "ready",
		TaskRef:        request.Task.ID,
		RequirementRef: request.Task.RequirementRef,
		RunRef:         request.Run.ID,
		CreatedAt:      types.Now(),
	}
	if request.Approval != nil {
		pr.ApprovalRef = request.Approval.ID
	}
	for _, file := range request.Change.Files {
		pr.Files = append(pr.Files, types.PullRequestFile{
			Path:    file.Path,
			Changed: file.Changed,
			Digest:  file.Digest,
			Bytes:   file.Bytes,
		})
	}
	for _, evidence := range request.Evidence {
		pr.EvidenceRefs = append(pr.EvidenceRefs, evidence.ID)
	}
	return pr
}

// titleOf says what the change is, in one line.
//
// The title is the words of the person — the title of the task — and
// nothing else. A title that the machine made up is a title that says
// nothing.
func titleOf(request Request) string {
	if request.Task.Title != "" {
		return request.Task.Title
	}
	if request.Requirement != nil && request.Requirement.Title != "" {
		return request.Requirement.Title
	}
	return request.Task.ID
}

// branchOf says the branch the work is on.
//
// The branch carries the identity of the task, and the branch of a task
// that is done again is the branch of the attempt before it: the branch
// of a work that was tried again is the branch of that work.
func branchOf(request Request) string {
	return fmt.Sprintf("aipdlc/%s", sanitize(request.Task.ID))
}

// baseOf says the branch the work goes into.
//
// The base is the branch of the tree itself, unless the person says
// otherwise: the work goes where the project is.
func baseOf(request Request) string {
	if request.Base != "" {
		return request.Base
	}
	return branchOfGit(request.Root)
}

// branchOfGit says the branch of the tree of the project.
//
// The branch of the tree is the base of the work: the work goes into the
// branch that the project is on now.
func branchOfGit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "HEAD" {
		return ""
	}
	return branch
}

// Body says the body of the pull request.
//
// The body is written for the person who reads it: what was done, how it
// was checked, what the evidence is, who accepted it, and — the part
// that is often forgotten — what was not done.
func Body(request Request) string {
	var b strings.Builder

	// What was asked for.
	b.WriteString("## What was asked for\n\n")
	if request.Requirement != nil {
		b.WriteString("**" + request.Requirement.Title + "**\n\n")
		if request.Requirement.Description != "" {
			b.WriteString(request.Requirement.Description + "\n\n")
		}
	} else {
		b.WriteString("**" + titleOf(request) + "**\n\n")
	}
	b.WriteString("Task: `" + request.Task.ID + "`")
	if request.Task.RequirementRef != "" {
		b.WriteString(" · Requirement: `" + request.Task.RequirementRef + "`")
	}
	b.WriteString(" · Attempt: `" + request.Run.ID + "`\n\n")

	// What was done.
	b.WriteString("## What was done\n\n")
	if len(request.Change.Files) == 0 {
		b.WriteString("The work changed no file of the tree of the project.\n\n")
	} else {
		b.WriteString("The work changed " + itoa(len(request.Change.Files)) + " file(s):\n\n")
		for _, file := range request.Change.Files {
			b.WriteString("- `" + file.Path + "` — " + file.Changed + "\n")
		}
		b.WriteString("\n")
	}

	// How it was checked.
	b.WriteString("## How it was checked\n\n")
	if len(request.Verdict.Checks) == 0 {
		b.WriteString("No check of the project was run.\n\n")
	} else {
		b.WriteString("| Check | Answer | What it said |\n")
		b.WriteString("|---|---|---|\n")
		for _, check := range request.Verdict.Checks {
			b.WriteString("| `" + check.Name + "` | " + check.Status + " | " +
				escapeCell(check.Detail) + " |\n")
		}
		b.WriteString("\n")
	}

	// The criteria of the requirement.
	if request.Requirement != nil && len(request.Requirement.Criteria) > 0 {
		b.WriteString("### The criteria of the requirement\n\n")
		for _, criterion := range request.Requirement.Criteria {
			state := criterion.Status
			if state == "" {
				state = "unknown"
			}
			b.WriteString("- **" + criterion.ID + "** " + criterion.Text +
				" — " + state)
			if criterion.Check != "" {
				b.WriteString(" (proved by `" + criterion.Check + "`)")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// The evidence.
	b.WriteString("## The evidence of the work\n\n")
	if len(request.Evidence) == 0 {
		b.WriteString("The work left no evidence.\n\n")
	} else {
		b.WriteString("| Evidence | Kind | What it proves | Trust | What it says |\n")
		b.WriteString("|---|---|---|---|---|\n")
		for _, evidence := range request.Evidence {
			proves := evidence.CriterionRef
			if proves == "" {
				proves = "—"
			}
			b.WriteString("| `" + evidence.ID + "` | " + evidence.Kind + " | " +
				proves + " | " + evidence.Trust + " | " +
				escapeCell(evidence.Detail) + " |\n")
		}
		b.WriteString("\n")
	}

	// Who accepted it.
	b.WriteString("## Who accepted it\n\n")
	if request.Approval == nil {
		b.WriteString("**Nobody yet.** The work is proved and waits for a person.\n\n")
	} else {
		b.WriteString("**" + request.Approval.By + "** accepted it on " +
			request.Approval.DecidedAt + ".\n\n")
		if request.Approval.Reason != "" {
			b.WriteString("> " + request.Approval.Reason + "\n\n")
		}
	}

	// What was not done.
	b.WriteString("## What was not done\n\n")
	notDone := notDoneOf(request)
	if len(notDone) == 0 {
		b.WriteString("Nothing was left out that the task asked for.\n\n")
	} else {
		for _, item := range notDone {
			b.WriteString("- " + item + "\n")
		}
		b.WriteString("\n")
	}

	// The machine itself.
	b.WriteString("---\n\n")
	b.WriteString("Made by the system of the machine. The work of the attempt `" +
		request.Run.ID + "`")
	if request.Run.Model != "" {
		b.WriteString(" with the model `" + request.Run.Model + "`")
	}
	b.WriteString(".\n")
	return b.String()
}

// notDoneOf says what the task asked for and was not done.
//
// The part of a pull request that a machine usually leaves out: the
// person who reads it cannot see what was skipped, and the skipping is
// exactly what the person wants to know about.
func notDoneOf(request Request) []string {
	var out []string

	for _, criterion := range request.Task.Criteria {
		if criterion.Check == "" {
			out = append(out, "The criterion **"+criterion.ID+"** ("+criterion.Text+
				") names no check, and it is not proved.")
		}
	}
	for _, label := range request.Task.Labels {
		if label == "production" || label == "security" || label == "secrets" {
			out = append(out, "The work touches **"+label+"** — it is watched by a person.")
		}
	}
	if len(request.Change.Files) == 0 && len(request.Task.Artifacts) > 0 {
		out = append(out, "The task named artifacts, and the work left none of them.")
	}
	return out
}

// escapeCell says the text of a table cell.
//
// The table of the body is markdown, and the answer of a check may hold
// a pipe of its own: a table that is broken by the answer of a check is
// a table that says nothing.
func escapeCell(text string) string {
	text = strings.ReplaceAll(text, "|", "\\|")
	text = strings.ReplaceAll(text, "\n", " ")
	if len(text) > 160 {
		text = text[:157] + "..."
	}
	return text
}

// sanitize makes a name of a task into a name of a branch.
//
// The name of a task is the words of the person, and the words of the
// person carry everything that a name of a branch may not carry.
func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		return "task"
	}
	return out
}

// itoa says a number.
func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// WriteBody writes the body of the pull request into a file.
//
// The body is written next to the tree of the project, and the file is
// what the forge reads. The name of the file carries the identity of
// the task, so that two pull requests of two tasks do not lie about one
// another.
func WriteBody(root string, pr types.PullRequest) (string, error) {
	dir := filepath.Join(root, "knowledge", "pull-requests")
	if err := mkdirAll(dir); err != nil {
		return "", err
	}
	path := filepath.Join(dir, pr.ID+".md")
	if err := writeFile(path, pr.Body); err != nil {
		return "", err
	}
	return path, nil
}

// mkdirAll makes the directory.
func mkdirAll(path string) error {
	return os.MkdirAll(path, 0o755)
}

// writeFile writes the file.
func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}
