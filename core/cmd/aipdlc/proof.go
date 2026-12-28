package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	promptctx "opencode-initializer/core/context"
	"opencode-initializer/core/cycle"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
	"opencode-initializer/core/verifier"
)

func digest(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// fileSet binds paths as well as content, including removals. Do not follow
// symlinks out of the tree when examining a candidate change.
func fileSet(root string, paths []string) (string, error) {
	tree, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer tree.Close()
	files := map[string]string{}
	for _, name := range paths {
		if !filepath.IsLocal(name) {
			return "", fmt.Errorf("invalid project path %q", name)
		}
		info, err := tree.Lstat(name)
		if os.IsNotExist(err) {
			files[name] = "absent"
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("expected a regular file: %s", name)
		}
		data, err := tree.ReadFile(name)
		if err != nil {
			return "", err
		}
		files[name] = fmt.Sprintf("%o:%x", info.Mode().Perm(), sha256.Sum256(data))
	}
	return digest(files), nil
}

func requirementFor(s *store.Store, task types.Task) (*types.Requirement, error) {
	if task.RequirementRef == "" {
		return nil, nil
	}
	rows, err := s.Requirements()
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.ID == task.RequirementRef {
			return &r, nil
		}
	}
	return nil, fmt.Errorf("unknown requirement %s", task.RequirementRef)
}

func inputs(root string, task types.Task, req *types.Requirement) (string, []string, error) {
	scripts, err := verifier.Scripts(root, task)
	if err != nil {
		return "", nil, err
	}
	criteria := cycle.Criteria(cycle.Request{Task: task, Requirement: req})
	for _, c := range criteria {
		if c.Check != "" {
			scripts = append(scripts, c.Check)
		}
	}
	guard := append(slices.Clone(scripts), "src/data/rights.json", "knowledge/rules.jsonl")
	hash, err := fileSet(root, guard)
	if err != nil {
		return "", nil, err
	}
	return digest([]any{task.ID, task.Title, task.Description, task.DependsOn, task.Labels, task.Acceptance, task.Artifacts, task.RequirementRef, criteria, hash}), scripts, nil
}

// Claim while the task is locked. The run lock orders attempts across processes.
func reserveRun(s *store.Store, r *types.Run) error {
	return types.UpdateJSONL(types.KnowledgePath(s.Root, "runs.jsonl"), func(rows []map[string]any) ([]map[string]any, error) {
		r.Attempt = 1
		used := map[string]bool{}
		for _, row := range rows {
			prior, err := types.FromMap[types.Run](row)
			if err != nil {
				return nil, err
			}
			used[prior.ID] = true
			if prior.TaskRef == r.TaskRef && prior.Attempt >= r.Attempt {
				r.Attempt = prior.Attempt + 1
			}
		}
		for {
			r.ID = executor.AttemptID(r.TaskRef, r.Attempt)
			if !used[r.ID] {
				break
			}
			r.Attempt++
		}
		r.OperationRef = "OP-" + r.ID
		record, err := types.ToMap(*r)
		return append(rows, record), err
	})
}

func writeRun(s *store.Store, run types.Run) error {
	return types.UpdateJSONL(types.KnowledgePath(s.Root, "runs.jsonl"), func(rows []map[string]any) ([]map[string]any, error) {
		for i, row := range rows {
			if row["id"] == run.ID && row["status"] == "running" {
				record, err := types.ToMap(run)
				rows[i] = record
				return rows, err
			}
		}
		return nil, fmt.Errorf("attempt %s is no longer running", run.ID)
	})
}

func appendRecord(s *store.Store, name string, v any) error {
	row, err := types.ToMap(v)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, name+".jsonl"), row)
}

func saveProof(s *store.Store, run *types.Run, out *cycle.Result) error {
	v := &out.Verdict
	v.Version = types.ContractVersion
	v.ID = "V-" + run.ID
	v.RunRef = run.ID
	run.VerdictRef = v.ID
	run.Artifacts = v.Artifacts
	for i := range out.Evidence {
		item := &out.Evidence[i]
		item.ID = fmt.Sprintf("EV-%s-%03d", run.ID, i+1)
		item.Version = types.ContractVersion
		v.EvidenceRefs = append(v.EvidenceRefs, item.ID)
	}
	run.EvidenceRefs = v.EvidenceRefs
	if err := types.UpdateJSONL(types.KnowledgePath(s.Root, "evidence.jsonl"), func(rows []map[string]any) ([]map[string]any, error) {
		for _, item := range out.Evidence {
			row, err := types.ToMap(item)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		return rows, nil
	}); err != nil {
		return err
	}
	if err := appendRecord(s, "verdicts", v); err != nil {
		return err
	}
	op := types.Operation{ContextDigest: run.ContextDigest, Version: types.ContractVersion, ID: run.OperationRef, RunRef: run.ID, Capability: types.CapabilityCode, Environment: run.Environment, Executor: run.Executor, Model: run.Model, Way: run.Way, Reason: run.SelectionReason, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt, Status: run.Status, Currency: run.Currency, CostPer1k: run.CostPer1k, TokensIn: run.TokensIn, TokensOut: run.TokensOut, UsageMeasured: run.UsageMeasured, Risk: out.Policy.Risk}
	if run.Status == "succeeded" && os.Getenv("AIPDLC_PUBLIC_CONTEXT") == "1" && os.Getenv("AIPDLC_CONTEXT_PLAN") == "" {
		trace, err := promptctx.Load(s.Root, run.ContextDigest)
		if err != nil || len(trace.Steps) != 1 {
			return fmt.Errorf("cannot bind public context for %s", run.ID)
		}
		op.PublicContext = &types.PublicContext{DurationMS: trace.Steps[0].Duration, Synthetic: trace.Synthetic}
	}
	if err := appendRecord(s, "operations", op); err != nil {
		return err
	}
	run.ProofDigest = digest([]any{op, v, out.Evidence, run.InputsDigest, run.ResultDigest, run.DiffDigest, run.WayDigest, run.TaskRef})
	return writeRun(s, *run)
}

type proof struct {
	synthetic bool
	run       types.Run
	verdict   types.Verdict
	evidence  []types.Evidence
}

func verified(s *store.Store, task types.Task) (proof, error) {
	var p proof
	run := readRun(s, task.ID, lastAttempt(s, task.ID))
	if run.ID == "" || run.Status != "succeeded" || run.ExitCode != 0 || run.VerdictRef == "" || len(run.EvidenceRefs) == 0 {
		return p, fmt.Errorf("no successful attempt with evidence for %s", task.ID)
	}
	req, err := requirementFor(s, task)
	if err != nil {
		return p, err
	}
	if req != nil && (req.ApprovedBy == "" || (req.Status != "approved" && req.Status != "in_progress" && !(task.Status == "done" && req.Status == "done"))) {
		return p, fmt.Errorf("requirement approval is no longer valid")
	}
	in, _, err := inputs(s.Root, task, req)
	if err != nil || in != run.InputsDigest {
		return p, fmt.Errorf("the acceptance conditions changed since %s", run.ID)
	}
	result, err := fileSet(s.Root, append(slices.Clone(run.ChangedFiles), task.Artifacts...))
	if err != nil || result != run.ResultDigest {
		return p, fmt.Errorf("the result changed since %s", run.ID)
	}
	p, err = historicalProof(s, run)
	if err == nil && p.verdict.Status != "pass" {
		err = fmt.Errorf("the attempt did not pass")
	}
	return p, err
}

func historicalProof(s *store.Store, run types.Run) (proof, error) {
	var p proof
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "verdicts.jsonl"))
	if err != nil {
		return p, err
	}
	for _, row := range rows {
		if row["id"] == run.VerdictRef {
			p.verdict, err = types.FromMap[types.Verdict](row)
			if err != nil {
				return p, err
			}
		}
	}
	v := p.verdict
	if v.RunRef != run.ID || !slices.Equal(v.EvidenceRefs, run.EvidenceRefs) || len(v.Checks) == 0 {
		return p, fmt.Errorf("missing or inconsistent verdict for %s", run.ID)
	}
	rows, err = types.LoadJSONL(types.KnowledgePath(s.Root, "operations.jsonl"))
	if err != nil {
		return p, err
	}
	var op types.Operation
	for _, row := range rows {
		if row["id"] == run.OperationRef {
			op, err = types.FromMap[types.Operation](row)
			if err != nil {
				return p, err
			}
		}
	}
	all, err := s.Evidence()
	if err != nil {
		return p, err
	}
	for _, item := range all {
		if item.RunRef == run.ID {
			p.evidence = append(p.evidence, item)
		}
	}
	// The digest binds the operation. Verify all duplicated measurement fields
	// before using the run for route selection or outcome reporting.
	if op.ContextDigest != run.ContextDigest || op.RunRef != run.ID || op.Status != run.Status || op.Model != run.Model || op.Way != run.Way ||
		op.Environment != run.Environment || op.Executor != run.Executor || op.Reason != run.SelectionReason ||
		op.StartedAt != run.StartedAt || op.FinishedAt != run.FinishedAt ||
		op.TokensIn != run.TokensIn || op.TokensOut != run.TokensOut || op.UsageMeasured != run.UsageMeasured ||
		op.CostPer1k != run.CostPer1k || op.Currency != run.Currency ||
		len(p.evidence) != len(run.EvidenceRefs) || run.ProofDigest == "" ||
		digest([]any{op, v, p.evidence, run.InputsDigest, run.ResultDigest, run.DiffDigest, run.WayDigest, run.TaskRef}) != run.ProofDigest {
		return p, fmt.Errorf("missing or altered proof for %s", run.ID)
	}
	// Legacy records have no context field. Preserve their historical
	// checks, but only traced attempts can teach the forecast.
	if run.ContextDigest != "" && run.Status == "succeeded" {
		err := executor.CheckTrace(s.Root, run)
		if errors.Is(err, os.ErrNotExist) && op.PublicContext != nil {
			if err := replayPublicContext(s, run, *op.PublicContext); err != nil {
				return p, err
			}
			p.synthetic = op.PublicContext.Synthetic
		} else if err != nil {
			return p, err
		} else {
			trace, err := promptctx.Load(s.Root, run.ContextDigest)
			if err != nil {
				return p, err
			}
			p.synthetic = trace.Synthetic
		}
	}
	p.run = run
	return p, nil
}

// Rebuild only a deliberately public, single-step input. If a rule or the
// task has changed, the original private trace is still required.
func replayPublicContext(s *store.Store, run types.Run, receipt types.PublicContext) error {
	tasks, err := s.Tasks()
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if t.ID != run.TaskRef {
			continue
		}
		req, err := requirementFor(s, t)
		if err != nil {
			return err
		}
		t.Criteria = cycle.Criteria(cycle.Request{Task: t, Requirement: req})
		trace, err := executor.ReplayDefault(s.Root, t, run, receipt)
		if err != nil {
			return err
		}
		if digest(trace) == run.ContextDigest {
			return nil
		}
		break
	}
	return fmt.Errorf("missing or changed public context for %s", run.ID)
}
