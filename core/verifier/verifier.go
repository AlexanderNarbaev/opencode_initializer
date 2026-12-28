// Package verifier runs the checks of a task and says whether the work is
// good enough.
//
// The checks are the checks of the project: the gates that are already
// written, that already run in the pipeline, and that already catch what
// they catch. The verifier does not write checks of its own — it runs the
// ones that are there and says what they said.
//
// The verdict is made by the machine and not by the model that did the
// work. The model says what it believes about its own work; the checks
// say what is true about it. A person who trusts the verdict of the
// model trusts the wrong thing.
package verifier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"opencode-initializer/core/cycle"
	"opencode-initializer/core/executor"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

// Request is what the verifier is asked to do.
type Request struct {
	Context       context.Context
	Pod           bool
	Requirement   *types.Requirement
	PolicyRoot    string
	DeferCriteria bool
	Task          types.Task
	// RunRef is the run that is verified. It is empty when the checks
	// are run for the sake of the task alone.
	RunRef string
	// Root is the tree the checks run in.
	Root string
	// Timeout is the bound of one check. A check that never ends is a
	// check that says nothing.
	Timeout time.Duration
}

// gate is one check of the project that the machine runs.
type gate struct {
	// Name is what the check is called.
	Name string
	// Script is the file of the check, relative to the tree.
	Script string
	// Arg is what the check is asked.
	Arg string
	// Needed says whether the check must pass for the verdict to pass.
	// A check of the house of the project is needed; a check that the
	// machine may not have — the tools of the language, the mirror — is
	// not: a machine that has no mirror has not failed anything.
	Needed bool
	// Needs is what the check needs to be there.
	Needs string
}

// GatesPath is where the checks of the project are written down.
//
// The checks of the project are a property of the project, and not of
// the core: the core of the machine runs the checks that the project
// names, and a project that names no checks has no checks.
//
// The gates of the machine were in the code, and the core of the machine
// was then bound to the project of the machine: the same core in
// another tree ran the checks of this project, and every one of them
// was missing there, and every one of them made the work unproved. The
// checks are a configuration now.
const GatesPath = "src/data/gates.json"

// gatesOf reads the checks of the project.
//
// The tree that names no checks has no checks: the machine runs the
// checks of the task and the checks that the task names, and nothing
// else. The tree that names them runs them in the order it wrote them.
func gatesOf(root string) ([]gate, error) {
	raw, err := os.ReadFile(filepath.Join(root, GatesPath))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var registry struct {
		Gates []struct {
			Name   string `json:"name"`
			Script string `json:"script"`
			Needed bool   `json:"needed"`
			Needs  string `json:"needs"`
		} `json:"gates"`
	}
	if err := json.Unmarshal(stripComments(string(raw)), &registry); err != nil {
		return nil, err
	}
	if registry.Gates == nil {
		return nil, fmt.Errorf("missing gates array")
	}
	out := make([]gate, 0, len(registry.Gates))
	for _, item := range registry.Gates {
		if item.Name == "" || !filepath.IsLocal(item.Script) {
			return nil, fmt.Errorf("invalid gate name or script")
		}
		out = append(out, gate{
			Name:   item.Name,
			Script: item.Script,
			Needed: item.Needed,
			Needs:  item.Needs,
		})
	}
	return out, nil
}

// stripComments takes the comments of the JSON away.
//
// The registries of the machine are written for the person to read, and
// the person writes comments in them.
func stripComments(raw string) []byte {
	var out strings.Builder
	inString := false
	escaped := false

	for i := 0; i < len(raw); i++ {
		char := raw[i]

		if inString {
			out.WriteByte(char)
			switch {
			case escaped:
				escaped = false
			case char == 92:
				escaped = true
			case char == '"':
				inString = false
			}
			continue
		}

		if char == '"' {
			inString = true
			out.WriteByte(char)
			continue
		}

		if char == '/' && i+1 < len(raw) && raw[i+1] == '/' {
			before := byte(' ')
			if i > 0 {
				before = raw[i-1]
			}
			if before != ':' {
				for i < len(raw) && raw[i] != 10 {
					i++
				}
				out.WriteByte(10)
				continue
			}
		}

		out.WriteByte(char)
	}
	return []byte(out.String())
}

// Verify runs the checks of a task and returns the verdict.
func Verify(request Request) types.Verdict {
	timeout := request.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}

	verdict := types.Verdict{
		ID:        "V-" + request.Task.ID,
		RunRef:    request.RunRef,
		DecidedAt: types.Now(),
		DecidedBy: "machine",
	}

	// The checks of the task are asked first: the task says what has to
	// be true of it, and the checks of the project come after.
	for _, check := range taskChecks(request.Task) {
		result := runCheck(request, check, timeout)
		verdict.Checks = append(verdict.Checks, result)
	}

	policyRoot := request.PolicyRoot
	if policyRoot == "" {
		policyRoot = request.Root
	}
	gates, err := gatesOf(policyRoot)
	if err != nil {
		verdict.Checks = append(verdict.Checks, types.CheckResult{Name: GatesPath, Status: "unverified", Detail: err.Error()})
	}
	for _, check := range gates {
		path := filepath.Join(request.Root, check.Script)
		if _, err := os.Stat(path); err != nil {
			verdict.Checks = append(verdict.Checks, types.CheckResult{
				Name:   check.Name,
				Status: statusOfSkip(check),
				Detail: detailOfSkip(check, "the check is not in this tree"),
			})
			continue
		}
		if check.Needs != "" {
			if _, err := exec.LookPath(check.Needs); err != nil {
				verdict.Checks = append(verdict.Checks, types.CheckResult{
					Name:   check.Name,
					Status: statusOfSkip(check),
					Detail: detailOfSkip(check, fmt.Sprintf(
						"the check needs %s, and the machine has no %s", check.Needs, check.Needs)),
				})
				continue
			}
		}
		result := runCheck(request, check, timeout)
		verdict.Checks = append(verdict.Checks, result)
	}

	// The rules of the machine are checked.
	//
	// The rule is a lesson that a person confirmed, and the rule says
	// what has to be true from now on. The rule is a file of the tree
	// when it can be one — and a rule that cannot be run is a rule that
	// is not applied, and a lesson that is not applied is a lesson that
	// was written down and forgot.
	if _, err := types.LoadJSONL(filepath.Join(policyRoot, "knowledge", "rules.jsonl")); err != nil {
		verdict.Checks = append(verdict.Checks, types.CheckResult{Name: "rules", Status: "unverified", Detail: err.Error()})
	}
	seen := map[string]bool{}
	for _, rule := range append(rulesFromEnvironment(), rulesFromTree(policyRoot)...) {
		if rule.Script == "" || seen[rule.Script] {
			continue
		}
		seen[rule.Script] = true
		result := runCheck(request, gate{
			Name: rule.Name, Needed: true,
			Script: rule.Script,
		}, timeout)
		verdict.Checks = append(verdict.Checks, result)
	}

	// The acceptance of the task is checked.
	//
	// The acceptance says what "done" means, and the checks say whether
	// the gates of the project are green. A task whose acceptance cannot
	// be checked is a task whose "done" is a word without a meaning —
	// and a verdict that says "pass" for it is a verdict that says
	// nothing.
	//
	// The acceptance is checked by the artifacts of the task: the files
	// that the task says it leaves behind. A task that leaves what it
	// promised has met its acceptance; a task that does not has not.
	if len(request.Task.Artifacts) > 0 {
		verdict.Checks = append(verdict.Checks, checkAcceptance(request))
	}

	if !request.DeferCriteria {
		req := cycle.Request{Context: request.Context, Root: request.Root, Task: request.Task, Requirement: request.Requirement, Timeout: timeout}
		if request.Pod {
			req.PodCheck = func(ctx context.Context, root, script string) ([]byte, error) {
				return podCheck(ctx, root, filepath.Join(root, script))
			}
		}
		verdict.Checks = append(verdict.Checks, cycle.CheckCriteria(req)...)
	}

	// The verdict says what the work left behind.
	//
	// The checks see the files of the work, and the verdict carries the
	// names of them: the person of the machine reads the verdict and
	// sees what the work left.
	for _, artifact := range request.Task.Artifacts {
		if artifactExists(request, artifact) {
			verdict.Artifacts = append(verdict.Artifacts, artifact)
		}
	}

	verdict.Status = decide(verdict.Checks)
	return verdict
}

// checkAcceptance checks the acceptance of the task by its artifacts.
//
// The acceptance of the task says what has to be true when the work is
// done, and the artifacts of the task say what the work leaves behind.
// A task that leaves what it promised has met its acceptance.
//
// A task that promises nothing and leaves nothing is not a failure: it
// is a task with nothing to say, and the check says so.
func checkAcceptance(request Request) types.CheckResult {
	result := types.CheckResult{
		Name: "acceptance",
	}

	if len(request.Task.Artifacts) == 0 {
		result.Status = "skip"
		result.Detail = "the task names no artifacts — there is nothing to check the acceptance by"
		return result
	}

	var missing []string
	for _, artifact := range request.Task.Artifacts {
		if artifactExists(request, artifact) {
			continue
		}
		missing = append(missing, artifact)
	}

	if len(missing) == 0 {
		result.Status = "pass"
		result.Detail = fmt.Sprintf("the task leaves the %d artifact(s) it promised", len(request.Task.Artifacts))
		return result
	}

	result.Status = "fail"
	result.Detail = fmt.Sprintf("the task promised %d artifact(s) and %d of them are not there: %v",
		len(request.Task.Artifacts), len(missing), missing)
	return result
}

// PrintJSON writes the verdict in the format of the contract.
//
// The verdict is written as one line of JSON, and the line is the last
// line of the output of the checks: the pod of the checks prints it,
// and the controller of the cluster reads it from the log of the pod.
// The person of the machine sees the same verdict that the controller
// reads, and the controller does not have to guess what the checks
// said.
func PrintJSON(verdict types.Verdict) {
	encoded, err := json.Marshal(verdict)
	if err != nil {
		return
	}
	fmt.Println(string(encoded))
}

// VerdictPrefix is the mark of the line of the verdict.
//
// The line of the verdict is told from the rest of the output of the
// checks by the mark, and not by the hope that it is the last line: the
// checks say a lot, and the verdict is somewhere in the middle of it.
const VerdictPrefix = "AIPDLC-VERDICT: "

// PrintJSONMarked writes the verdict as one line, with the mark.
func PrintJSONMarked(verdict types.Verdict) {
	encoded, err := json.Marshal(verdict)
	if err != nil {
		return
	}
	fmt.Println(VerdictPrefix + string(encoded))
}

// decide says what the checks mean.
//
// A check that failed and is needed fails the verdict. A check that was
// skipped says nothing: a machine that has no mirror has not failed
// anything, and a verdict that fails because a check could not run is a
// verdict that the person of the machine learns to ignore.
func decide(checks []types.CheckResult) string {
	ran, missing := false, false
	for _, c := range checks {
		switch c.Status {
		case "fail", "error", "timeout":
			return "fail"
		case "pass":
			if c.Name != "acceptance" {
				ran = true
			}
		case "skip":
		default:
			missing = true
		}
	}
	if !ran || missing {
		return "unverified"
	}
	return "pass"
}

// statusOfSkip says what a check that did not run means.
//
// A check of the house of the project is needed: without it the work is
// not proved, and the verdict says "unverified" — not "pass". A check
// that the machine may not have is skipped and says so.
//
// The difference between the two is the whole difference between a
// verdict that means something and a verdict that is a formality.
func statusOfSkip(check gate) string {
	if check.Needed {
		return "unverified"
	}
	return "skip"
}

// detailOfSkip says why the check did not run, and whether that matters.
func detailOfSkip(check gate, reason string) string {
	if check.Needed {
		return reason + " — the check is needed, so the work is not proved"
	}
	return reason
}

// taskChecks returns the checks that the task names.
func taskChecks(task types.Task) []gate {
	var out []gate
	for _, name := range task.Checks {
		out = append(out, gate{Name: name, Script: name, Needed: true})
	}
	return out
}

// runCheck runs one check and says what it said.
func runCheck(request Request, check gate, timeout time.Duration) types.CheckResult {
	root := request.Root
	result := types.CheckResult{Name: check.Name}
	script := filepath.Join(root, check.Script)
	if info, err := os.Lstat(script); !filepath.IsLocal(check.Script) || err != nil || !info.Mode().IsRegular() {
		result.Status = statusOfSkip(check)
		result.Detail = "missing or invalid check script"
		return result
	}
	parent := request.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var output []byte
	var err error
	var args []string
	if check.Arg != "" {
		args = append(args, check.Arg)
	}
	if request.Pod {
		output, err = podCheck(ctx, root, script, args...)
	} else {
		output, err = executor.RunCheck(ctx, root, check.Script, args...)
	}
	switch {
	case err == nil:
		result.Status = "pass"
		result.Detail = lastLine(output)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.Status = "fail"
		result.Detail = fmt.Sprintf("the check did not finish in %s", timeout)
	default:
		result.Status = "fail"
		result.Detail = lastLine(output)
		if result.Detail == "" {
			result.Detail = err.Error()
		}
	}
	return result
}

// lastLine says the last thing the check said that is worth reading.
//
// The checks say a lot: the whole log of the machine goes through them.
// The verdict wants the reason, and the reason is the last line.
func lastLine(output []byte) string {
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		return truncate(line, 160)
	}
	return ""
}

// truncate shortens a line so that the verdict stays readable.
func truncate(line string, limit int) string {
	if len(line) <= limit {
		return line
	}
	return line[:limit-1] + "…"
}

// artifactExists says whether the artifact of the task is there.
//
// The artifact is looked for in the tree of the work, and in the
// working directory of the agent. The agent of a task works in a tree
// that it may not change, and the file it leaves is often in the
// directory it was given to work in.
func artifactExists(request Request, artifact string) bool {
	if !filepath.IsLocal(artifact) {
		return false
	}
	roots := []string{request.Root}
	if request.Pod {
		roots = append(roots, "/tmp")
	}
	for _, root := range roots {
		if info, err := os.Lstat(filepath.Join(root, artifact)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// Scripts identifies trusted check inputs before entering the workspace.
func Scripts(root string, task types.Task) ([]string, error) {
	gates, err := gatesOf(root)
	if err != nil {
		return nil, err
	}
	if _, err := types.LoadJSONL(filepath.Join(root, "knowledge", "rules.jsonl")); err != nil {
		return nil, err
	}
	paths := append([]string{GatesPath}, task.Checks...)
	for _, g := range gates {
		paths = append(paths, g.Script)
	}
	for _, r := range append(rulesFromEnvironment(), rulesFromTree(root)...) {
		if r.Script != "" {
			paths = append(paths, r.Script)
		}
	}
	return paths, nil
}

// rule is a rule of the machine that can be run.
//
// The rule says what has to be true, and the rule is a program when it
// can be one: a rule of the machine that is a check of the project is
// run with every verdict.
type rule struct {
	Name   string
	Script string
}

// rulesFromEnvironment reads the rules that travel with the checks.
//
// The rules of the cluster travel in the environment of the pod of the
// checks: a rule that a person confirmed in the cluster is a rule that
// the cluster applies, even when the image of the agent was built
// before the rule was confirmed.
func rulesFromEnvironment() []rule {
	raw := os.Getenv("AIPDLC_RULES")
	if raw == "" {
		return nil
	}

	var out []rule
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// The rule travels with the check it names:
		//
		//     the words of the rule | scripts/check-the-rule.sh
		//
		// The words are what the person read, and the check is what the
		// machine runs.
		name := line
		script := ""
		if parts := strings.SplitN(line, "|", 2); len(parts) == 2 {
			name = strings.TrimSpace(parts[0])
			script = strings.TrimSpace(parts[1])
		}
		if len(name) > 60 {
			name = name[:60]
		}
		out = append(out, rule{Name: name, Script: script})
	}
	return out
}

// rulesFromTree reads the rules of the machine out of the tree.
//
// The rules live in the file of the rules of the project, and the file
// is written by the person who confirmed the lesson. The rule that names
// a check of the project is a rule that the machine runs.
func rulesFromTree(root string) []rule {
	path := filepath.Join(root, "knowledge", "rules.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var out []rule
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var record struct {
			Text      string   `json:"text"`
			Script    string   `json:"script"`
			AppliesTo []string `json:"applies_to"`
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		if record.Script == "" {
			continue
		}
		name := record.Text
		if len(name) > 60 {
			name = name[:60]
		}
		out = append(out, rule{Name: name, Script: record.Script})
	}
	return out
}

func podCheck(ctx context.Context, root, script string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "bash", append([]string{script}, args...)...)
	command.Dir = root
	command.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "AIPDLC_CHECK=1", "AIPDLC_ROOT=" + root}
	return command.CombinedOutput()
}
