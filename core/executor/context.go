package executor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	promptctx "opencode-initializer/core/context"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// Read only the approved registry. Store.Lessons also returns candidates.
func Rules(root string) (string, error) {
	// A project must not turn a registry link into a prompt containing
	// unrelated files from the machine.
	tree, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer tree.Close()
	for _, name := range []string{"knowledge", "knowledge/rules", "knowledge/rules/default.checklist.json", "knowledge/entries.jsonl", "knowledge/rules.jsonl"} {
		info, err := tree.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		dir := name == "knowledge" || name == "knowledge/rules"
		if dir && !info.IsDir() || !dir && !info.Mode().IsRegular() {
			return "", fmt.Errorf("invalid context source %s", name)
		}
	}
	s := store.Store{Root: root}
	var blocks []string
	list, err := s.Checklist("default")
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err == nil {
		if list.Name != "default" || list.Items == nil {
			return "", errors.New("invalid default checklist")
		}
		blocks = append(blocks, list.Items...)
	}
	entries, err := types.LoadJSONL(types.KnowledgePath(root, "entries.jsonl"))
	if err != nil {
		return "", err
	}
	for _, row := range entries {
		l, err := types.FromMap[types.Lesson](row)
		if err != nil || l.Status != "approved" || strings.TrimSpace(l.ApprovedBy) == "" {
			return "", errors.New("invalid confirmed lesson")
		}
		blocks = append(blocks, l.Title, l.Lesson)
		blocks = append(blocks, l.Checklist...)
		blocks = append(blocks, l.Rules...)
		if l.Script != "" {
			blocks = append(blocks, l.Script)
		}
	}
	rules, err := s.Rules()
	if err != nil {
		return "", err
	}
	for _, r := range rules {
		blocks = append(blocks, r.Text)
		if r.Script != "" {
			blocks = append(blocks, r.Script)
		}
	}
	return strings.Join(blocks, "\n"), nil
}

// Preflight every step before starting a broker or invoking the first tool.
// Extra steps require an explicit plan and are restricted to offline work.
func PrepareContext(request Request, run types.Run) (promptctx.Trace, error) {
	return prepareContext(request, run, os.Getenv("AIPDLC_CONTEXT_PLAN"))
}

func ReplayDefault(root string, task types.Task, run types.Run, receipt types.PublicContext) (promptctx.Trace, error) {
	trace, err := prepareContext(Request{Root: root, Task: task}, run, "")
	if err != nil {
		return trace, err
	}
	trace.Synthetic = receipt.Synthetic
	step := &trace.Steps[0]
	step.Duration = receipt.DurationMS
	step.TokensIn, step.TokensOut, step.Source = run.TokensIn, run.TokensOut, run.UsageMeasured
	return trace, nil
}

func prepareContext(request Request, run types.Run, path string) (promptctx.Trace, error) {
	root := request.PolicyRoot
	if root == "" {
		root = request.Root
	}
	rules, err := Rules(root)
	if err != nil {
		return promptctx.Trace{}, err
	}
	required := buildPrompt(request.Task)
	for _, block := range []string{request.Prompt, request.ClusterRules, rules} {
		if block != "" {
			required = block + "\n\n" + required
		}
	}
	plan := promptctx.Plan{Budget: 16384, Steps: []promptctx.Instruction{{ID: "execute"}}}
	if path != "" {
		if request.Network {
			return promptctx.Trace{}, errors.New("custom context plans are offline only")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return promptctx.Trace{}, err
		}
		plan = promptctx.Plan{}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if !json.Valid(data) || !utf8.Valid(data) || dec.Decode(&plan) != nil || len(plan.Steps) == 0 {
			return promptctx.Trace{}, errors.New("invalid context plan")
		}
	}
	trace := promptctx.Trace{Synthetic: os.Getenv("AIPDLC_HARNESS") != "" || plan.Full, RunRef: run.ID, Executor: run.Executor, Plan: plan}
	for i := range plan.Steps {
		step, err := plan.Prepare(i, required)
		if request.MaxInputBytes > 0 && len(step.Prompt) > request.MaxInputBytes {
			return promptctx.Trace{}, errors.New("step exceeds owner input limit")
		}
		if err != nil {
			return promptctx.Trace{}, err
		}
		trace.Steps = append(trace.Steps, step)
	}
	return trace, nil
}

func RecordStep(run *types.Run, step *promptctx.Step, start time.Time, exit int, output string, events bool) {
	u := UsageOf(step.Prompt, output, events)
	step.Duration = time.Since(start).Milliseconds()
	step.ExitCode = exit
	step.TokensIn, step.TokensOut, step.Source = u.TokensIn, u.TokensOut, u.Measured
	run.TokensIn += u.TokensIn
	run.TokensOut += u.TokensOut
	if run.UsageMeasured == "" {
		run.UsageMeasured = u.Measured
	}
	if run.UsageMeasured != u.Measured {
		run.UsageMeasured = "mixed"
	}
}

// CheckTrace binds the private record to the same invocation and token totals.
func CheckTrace(root string, run types.Run) error {
	trace, err := promptctx.Load(root, run.ContextDigest)
	if err != nil {
		return fmt.Errorf("context trace: %w", err)
	}
	if trace.RunRef != run.ID || trace.Executor != run.Executor || len(trace.Steps) == 0 || len(trace.Plan.Steps) != len(trace.Steps) {
		return errors.New("missing context steps")
	}
	var in, out int
	source := trace.Steps[0].Source
	for i, s := range trace.Steps {
		if s.ID != trace.Plan.Steps[i].ID || s.ExitCode != 0 || s.Bytes != len(s.Prompt) || s.Bytes > trace.Plan.Budget || s.TokensIn < 0 || s.TokensOut < 0 || (s.Source != UsageHarness && s.Source != UsageEstimated) {
			return errors.New("invalid context step")
		}
		if s.Source != source {
			source = "mixed"
		}
		in += s.TokensIn
		out += s.TokensOut
	}
	if in != run.TokensIn || out != run.TokensOut || source != run.UsageMeasured {
		return errors.New("inconsistent context usage")
	}
	return nil
}
