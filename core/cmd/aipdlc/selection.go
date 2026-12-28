package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"opencode-initializer/core/choose"
	"opencode-initializer/core/cycle"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/experiment"
	"opencode-initializer/core/measure"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
	"opencode-initializer/core/verifier"
)

type wayConfig struct {
	Capabilities []string `json:"capabilities,omitempty"`
	Labels       []string `json:"task_labels,omitempty"`
	Window       int      `json:"max_input_bytes,omitempty"`
	ID           string   `json:"id"`
	Route        string   `json:"route"`
	Model        string   `json:"model"`
	Harness      string   `json:"harness"`
	Network      bool     `json:"network"`
	MaxCostUSD   float64  `json:"max_cost_usd"`
	Risk         int      `json:"risk"`
}
type selectionPolicy struct {
	Required  map[string][]string `json:"require_capabilities,omitempty"`
	Project   string              `json:"project"`
	Broker    string              `json:"broker"`
	Default   string              `json:"default"`
	RiskBound int                 `json:"risk_bound"`
	Minimum   int                 `json:"min_samples"`
	Noise     float64             `json:"noise"`
	Compare   bool                `json:"compare"`
	Budget    float64             `json:"comparison_budget_usd"`
	Ways      []wayConfig         `json:"ways"`
}
type executionPlan struct {
	primary                          wayConfig
	contender                        *wayConfig
	reason, broker, ledger, snapshot string
	budget                           float64
}

func externalPath(root, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("expected absolute owner path")
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || filepath.IsLocal(rel) {
		return "", fmt.Errorf("owner configuration and programs must live outside the project")
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return "", fmt.Errorf("invalid or writable owner file %s", target)
	}
	return target, nil
}

func selectWay(s *store.Store, task types.Task, env, route, forced string, network bool, risk int) (executionPlan, error) {
	plan := executionPlan{primary: wayConfig{ID: "local", Route: route}, reason: "offline harness, no owner selection policy"}
	path := os.Getenv("AIPDLC_EXECUTION_POLICY")
	if path == "" {
		if network || forced != "" {
			return plan, fmt.Errorf("network or --way requires AIPDLC_EXECUTION_POLICY")
		}
		return plan, nil
	}
	path, err := externalPath(s.Root, path)
	if err != nil {
		return plan, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return plan, err
	}
	var cfg selectionPolicy
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&cfg) != nil || cfg.Project != s.Root || cfg.RiskBound < 0 || cfg.RiskBound > 100 || cfg.Minimum < 1 || cfg.Noise < 0 || cfg.Noise > 1 || cfg.Budget < 0 || cfg.Budget > 1e6 {
		return plan, fmt.Errorf("invalid execution policy for this project")
	}
	plan.ledger = path + ".reservations.jsonl"
	plan.budget = cfg.Budget
	if network {
		plan.broker, err = externalPath(s.Root, cfg.Broker)
		if err != nil {
			return plan, err
		}
	}
	candidates := map[string]wayConfig{}
	seen := map[string]bool{}
	var ways []choose.Way
	var preferred *wayConfig
	for i := range cfg.Ways {
		if cfg.Ways[i].ID == cfg.Default {
			preferred = &cfg.Ways[i]
		}
	}
	if preferred == nil {
		return plan, fmt.Errorf("unknown default route")
	}
	trace, err := prepareTaskContext(s, task)
	if err != nil {
		return plan, err
	}
	maxStepBytes := 0
	for _, step := range trace.Steps {
		maxStepBytes = max(maxStepBytes, step.Bytes)
	}
	customContext := os.Getenv("AIPDLC_CONTEXT_PLAN") != ""
	handoff := false
	for _, w := range cfg.Ways {
		if w.ID == "" || seen[w.ID] || w.Risk < 0 || w.Risk > 100 || w.MaxCostUSD < 0 || w.MaxCostUSD > 1e6 {
			return plan, fmt.Errorf("invalid or duplicate way %q", w.ID)
		}
		seen[w.ID] = true
		if max(w.Risk, risk) > cfg.RiskBound || w.Network && (!network || customContext) || route != "" && w.Route != route {
			continue
		}
		if w.Network && (w.MaxCostUSD <= 0 || w.Model == "" || w.Route == "") {
			return plan, fmt.Errorf("unbounded provider way %s", w.ID)
		}
		allowed, e := capable(cfg, w, task, maxStepBytes)
		if e != nil {
			return plan, e
		}
		if !allowed {
			if w.ID == cfg.Default {
				handoff = true
			}
			continue
		}
		w.Harness, err = externalPath(s.Root, w.Harness)
		if err != nil {
			return plan, err
		}
		candidates[w.ID] = w
		ways = append(ways, choose.Way{ID: w.ID, Name: w.ID, Model: w.Model, Harness: w.Harness, Executor: "local"})
	}
	id := cfg.Default
	plan.reason = "owner default: insufficient comparable accepted work"
	if forced != "" {
		id = forced
		plan.reason = "explicit owner-authorized way"
	} else if handoff {
		id = ""
		for _, way := range ways {
			alternate := candidates[way.ID]
			if alternate.Network == preferred.Network && alternate.MaxCostUSD <= preferred.MaxCostUSD {
				id = way.ID
				plan.reason = "authorized handoff: task capability, label or input limit"
				break
			}
		}
		if id == "" {
			return plan, fmt.Errorf("no capable executor within the approved budget and network scope, owner review required")
		}
	} else {
		scores, err := observations(s, task, env, candidates, cfg.Minimum)
		if err != nil {
			return plan, err
		}
		if len(scores) > 0 {
			decision := choose.Choose(ways, scores, cfg.RiskBound)
			if decision.Way != "" {
				winner := scoreFor(scores, decision.Way)
				incumbent := scoreFor(scores, cfg.Default)
				if decision.Way == id || (incumbent.Tried >= cfg.Minimum && improves(winner, incumbent, cfg.Noise)) {
					id = decision.Way
					plan.reason = decision.Reason
				} else {
					plan.reason = "owner default: measured difference within noise"
				}
			}
		}
	}
	primary, ok := candidates[id]
	if !ok {
		return plan, fmt.Errorf("way %q is outside the authorized risk, route or network scope", id)
	}
	plan.primary = primary
	if cfg.Compare {
		for _, w := range ways {
			if w.ID != id {
				other := candidates[w.ID]
				plan.contender = &other
				break
			}
		}
	}
	return plan, nil
}

func improves(candidate, current choose.Score, noise float64) bool {
	if candidate.AcceptRate() != current.AcceptRate() {
		return candidate.AcceptRate()-current.AcceptRate() > noise
	}
	if candidate.Cost() != current.Cost() {
		return candidate.Cost() < current.Cost()*(1-noise)
	}
	return candidate.Duration() < current.Duration()*(1-noise)
}

func scoreFor(scores []choose.Score, id string) choose.Score {
	for _, v := range scores {
		if v.WayRef == id {
			return v
		}
	}
	return choose.Score{}
}

// Use only finalized attempts with matching domain labels and environment.
// A passing shadow check is never a human acceptance.
func observations(s *store.Store, task types.Task, env string, ways map[string]wayConfig, minimum int) ([]choose.Score, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return nil, err
	}
	tasks, err := s.Tasks()
	if err != nil {
		return nil, err
	}
	comparable := map[string]bool{}
	for _, t := range tasks {
		if slices.Equal(task.Labels, t.Labels) && (len(t.Labels) > 0 || task.ID == t.ID) {
			comparable[t.ID] = true
		}
	}
	reviews, err := s.Approvals()
	if err != nil {
		return nil, err
	}
	decisions := map[string]types.Approval{}
	for _, a := range reviews {
		if a.SubjectKind == "task" && a.By != "" {
			decisions[a.RunRef] = a
		}
	}
	scores := map[string]choose.Score{}
	for _, row := range rows {
		r, err := types.FromMap[types.Run](row)
		if err != nil {
			return nil, err
		}
		w, ok := ways[r.Way]
		if !ok || r.Environment != env || !comparable[r.TaskRef] || r.Model != w.Model || r.WayDigest != digest(w) || r.ProofDigest == "" {
			continue
		}
		proof, err := historicalProof(s, r)
		if err != nil {
			continue
		}
		a, reviewed := decisions[r.ID]
		if proof.verdict.Status == "pass" && r.Status != "failed" && (!reviewed || a.SubjectRef != r.TaskRef || a.VerdictRef != r.VerdictRef) {
			continue
		}
		if w.Network && (r.Currency != "USD" || r.CostPer1k <= 0 || r.UsageMeasured != executor.UsageHarness) {
			continue
		}
		score := scores[w.ID]
		score.WayRef = w.ID
		score.Risk = w.Risk
		score.Tried++
		if proof.verdict.Status == "pass" && r.Status == "succeeded" && a.Decision == "approved" {
			score.Accepted++
		}
		score.Seconds += secondsBetween(r.StartedAt, r.FinishedAt)
		score.Money += measure.AttemptCost(r).Money
		scores[w.ID] = score
	}
	var out []choose.Score
	for _, v := range scores {
		if v.Tried >= minimum {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b choose.Score) int { return strings.Compare(a.WayRef, b.WayRef) })
	return out, nil
}

// Reserve an upper bound in integer microdollars. Keep the reservation even
// when the run is interrupted, since a partial request may be billable.
func (plan executionPlan) reserve(id string) error {
	amount := int64(math.Ceil(plan.contender.MaxCostUSD * 1e6))
	if !plan.contender.Network {
		return nil
	}
	if amount <= 0 {
		return fmt.Errorf("comparison requires an enforced spending cap")
	}
	return types.UpdateJSONL(plan.ledger, func(rows []map[string]any) ([]map[string]any, error) {
		remaining := int64(math.Floor(plan.budget * 1e6))
		for _, row := range rows {
			n, ok := row["micro_usd"].(json.Number)
			v, err := n.Int64()
			if !ok || err != nil || v <= 0 || v > 1e12 || row["id"] == id {
				return nil, fmt.Errorf("invalid or duplicate reservation")
			}
			remaining -= int64(v)
		}
		if remaining < amount {
			return nil, fmt.Errorf("comparison budget exhausted")
		}
		return append(rows, map[string]any{"id": id, "micro_usd": amount, "created_at": types.Now()}), nil
	})
}

func runComparison(s *store.Store, req cycle.Request, primary types.Run, plan executionPlan, scripts []string, trusted string, out cycle.Result) error {
	w := *plan.contender
	if primary.Status == "cancelled" {
		return nil
	}
	if err := plan.reserve(primary.ID); err != nil {
		return err
	}
	local := executor.NewLocalExecutor()
	local.Events = true
	local.Harness = w.Harness
	local.Route = w.Route
	local.Broker = plan.broker
	executionTask := req.Task
	executionTask.Criteria = cycle.Criteria(req)
	result, err := local.Run(executor.Request{Task: executionTask, PolicyRoot: s.Root, Root: plan.snapshot, Environment: primary.Environment, Attempt: primary.Attempt, Timeout: req.Timeout, Isolated: true, Model: w.Model, Network: w.Network, MaxCostUSD: w.MaxCostUSD, MaxInputBytes: w.Window})
	if result.Run.Workspace != "" {
		defer os.RemoveAll(result.Run.Workspace)
	}
	if err != nil {
		return err
	}
	hash, err := fileSet(result.Run.Workspace, scripts)
	if err != nil || hash != trusted {
		return fmt.Errorf("comparison changed trusted inputs")
	}
	req.Run = result.Run
	req.Delivery = nil
	req.Output = result.Output
	req.ExitCode = result.ExitCode
	req.Context = executor.WithKnowledge(context.Background(), s.Root)
	req.Verifier = func(v cycle.VerifierRequest) types.Verdict {
		return verifier.Verify(verifier.Request{Root: v.Root, PolicyRoot: s.Root, Task: v.Task, RunRef: v.RunRef, Timeout: v.Timeout, DeferCriteria: true, Context: req.Context})
	}
	control, err := cycle.Run(req)
	if err != nil {
		return err
	}
	exp := experiment.Experiment{ID: "EXP-" + primary.ID, Name: pairedName, CreatedAt: types.Now(), Cases: []experiment.Case{{ID: primary.ID, Title: req.Task.Title, Checks: req.Task.Checks, Acceptance: req.Task.Acceptance}}}
	for i, arm := range []types.Run{primary, result.Run} {
		way := []wayConfig{plan.primary, w}[i]
		verdict := []types.Verdict{out.Verdict, control.Verdict}[i]
		exp.Variants = append(exp.Variants, experiment.Variant{ID: way.ID, Name: way.ID, Model: way.Model, Executor: "local", Harness: way.Harness, Profile: primary.Environment})
		outcome := measure.Outcome{TaskRef: arm.TaskRef, Model: arm.Model, CycleSeconds: secondsBetween(arm.StartedAt, arm.FinishedAt), Business: "verification: " + verdict.Status, Cost: measure.AttemptCost(arm)}
		exp.Runs = append(exp.Runs, experiment.Run{CaseRef: primary.ID, VariantRef: way.ID, Outcome: outcome})
	}
	return writeExperiment(s.Root, exp)
}
