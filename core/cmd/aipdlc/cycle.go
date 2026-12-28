package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"opencode-initializer/core/cycle"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
	"opencode-initializer/core/verifier"
)

// runCycle carries out the engineering cycle of one task.
//
// The cycle is the path from a requirement to a result that a person
// accepted:
//
//	requirement ──► plan ──► execution ──► verification ──► evidence ──► approval
//
// The command does everything up to the approval: it runs the task, it
// runs the checks, it collects the evidence, and it leaves the task
// waiting for a person. The approval is a separate command, because the
// approval is the decision of a person and it is not the machine's.
func runCycle(args []string) int {
	flags := flag.NewFlagSet("cycle", flag.ExitOnError)
	taskID := flags.String("task", "", "the task the cycle is for")
	timeout := flags.Int("timeout", 3600, "the bound of the run, in seconds")
	route := flags.String("route", "",
		"the provider that the agent runs by — only the key of that provider goes to the agent")
	environment := flags.String("environment", "local", "where the work is done")
	isolated := flags.Bool("isolated", true,
		"the work happens in a workspace of its own, and the tree of the project is not touched")
	dryRun := flags.Bool("dry-run", false, "say what would be done, and do nothing")
	asJSON := flags.Bool("json", false, "print the result as JSON")
	network := flags.Bool("network", false, "allow an owner-configured provider broker")
	way := flags.String("way", "", "explicit owner-configured way")
	flags.Parse(args)
	if !*isolated || *timeout <= 0 {
		return failCycle(fmt.Errorf("a positive timeout and isolated workspace are required"))
	}

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task the cycle is for with --task")
		return 2
	}

	s := openStore()
	if !*dryRun {
		if err := pullCycleSources(s); err != nil {
			return failCycle(err)
		}
	}
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}

	var task *types.Task
	for i := range tasks {
		if tasks[i].ID == *taskID {
			task = &tasks[i]
			break
		}
	}
	if task == nil {
		fmt.Fprintf(os.Stderr, "aipdlc: no task %s\n", *taskID)
		return 1
	}

	for _, dep := range task.DependsOn {
		if !slices.ContainsFunc(tasks, func(t types.Task) bool { return t.ID == dep && t.Status == "done" }) {
			return failCycle(fmt.Errorf("waiting for %s", dep))
		}
	}
	requirement, err := requirementFor(s, *task)
	if err != nil {
		return failCycle(err)
	}
	if (strings.HasPrefix(task.ID, "T-GH-") || strings.HasPrefix(task.ID, "T-TS-WORK-")) && requirement == nil {
		return failCycle(fmt.Errorf("imported proposal needs an approved requirement"))
	}
	if requirement != nil && ((requirement.Status != "approved" && requirement.Status != "in_progress") || len(requirement.Criteria) == 0 || requirement.ApprovedBy == "") {
		return failCycle(fmt.Errorf("requirement %s needs approval and runnable criteria", requirement.ID))
	}
	rights, err := readRights(s.Root)
	if err != nil {
		return failCycle(err)
	}
	run := types.Run{Version: types.ContractVersion, TaskRef: task.ID, Executor: "local", Agent: task.Owner, Status: "running", StartedAt: types.Now(), Environment: *environment}
	request := cycle.Request{Root: s.Root, Task: *task, Requirement: requirement, Rights: rights, Run: run, Timeout: time.Duration(*timeout) * time.Second}
	decision := cycle.Authorize(request)
	if !decision.Allowed {
		return failCycle(fmt.Errorf("policy refused execution: %s", decision.Reason))
	}
	input, scripts, err := inputs(s.Root, *task, requirement)
	if err != nil {
		return failCycle(err)
	}
	trusted, err := fileSet(s.Root, scripts)
	if err != nil {
		return failCycle(err)
	}
	plan, err := selectWay(s, *task, *environment, *route, *way, *network, decision.Risk)
	if err != nil {
		return failCycle(err)
	}
	if *dryRun {
		fmt.Printf("%s: %s (%s)\n", task.ID, plan.primary.ID, plan.reason)
		return 0
	}
	plan.snapshot = s.Root
	if plan.contender != nil {
		snapshot, cleanup, err := executor.Snapshot(s.Root)
		if err != nil {
			return failCycle(err)
		}
		defer cleanup()
		plan.snapshot = snapshot
	}
	run.WayDigest = digest(plan.primary)
	run.InputsDigest = input
	run.Way = plan.primary.ID
	run.SelectionReason = plan.reason
	run.Model = plan.primary.Model
	err = s.UpdateTask(task.ID, func(current *types.Task) error {
		if current.Status == "running" || current.Status == "verifying" || current.Status == "done" || current.Status == types.TaskAwaitingApproval {
			return fmt.Errorf("task %s is %s", task.ID, current.Status)
		}
		if digest(current) != digest(task) {
			return fmt.Errorf("task changed before dispatch")
		}
		if err := reserveRun(s, &run); err != nil {
			return err
		}
		current.Status = "running"
		current.StartedAt = run.StartedAt
		current.FinishedAt = ""
		current.ApprovalRef = ""
		current.UpdatedAt = types.Now()
		return nil
	})
	if err != nil {
		return failCycle(err)
	}
	result, outcome, err := executeAttempt(s, request, run, plan, scripts, trusted)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		outcome.Status = "failed"
	}
	err = s.UpdateTask(task.ID, func(current *types.Task) error {
		if current.Status == "cancelled" {
			outcome.Status = "cancelled"
			return nil
		}
		if current.Status != "running" || current.StartedAt != run.StartedAt {
			return fmt.Errorf("attempt is no longer current")
		}
		if outcome.Status == types.TaskAwaitingApproval {
			fresh, err := requirementFor(s, *current)
			if err != nil || (fresh != nil && (fresh.ApprovedBy == "" || (fresh.Status != "approved" && fresh.Status != "in_progress"))) {
				current.Status = "failed"
				outcome.Status = "failed"
				current.UpdatedAt = types.Now()
				fmt.Fprintln(os.Stderr, "aipdlc: requirement approval is no longer valid")
				return nil
			}
			now, _, err := inputs(s.Root, *current, fresh)
			if err != nil || now != input {
				outcome.Status = "failed"
				fmt.Fprintln(os.Stderr, "aipdlc: check inputs changed during execution")
			}
			if outcome.Status == types.TaskAwaitingApproval && len(result.Run.ChangedFiles) > 0 {
				if _, err := executor.DeliverVerified(result.Run.Workspace, s.Root, result.Run.DiffDigest); err != nil {
					outcome.Status = "failed"
					fmt.Fprintf(os.Stderr, "aipdlc: delivery failed: %v\n", err)
				}
			}
		}
		current.Status = outcome.Status
		current.UpdatedAt = types.Now()
		current.FinishedAt = current.UpdatedAt
		return nil
	})
	if err != nil {
		return failCycle(err)
	}
	if requirement != nil {
		if err := moveRequirement(s, requirement.ID, outcome.Status); err != nil {
			return failCycle(err)
		}
	}
	if *asJSON {
		encoded, err := json.MarshalIndent(map[string]any{
			"task":    task.ID,
			"run":     result.Run,
			"verdict": outcome.Verdict,
			"status":  outcome.Status,
			"policy":  outcome.Policy,
		}, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		if outcome.Status != types.TaskAwaitingApproval {
			return 1
		}
		return 0
	}

	fmt.Printf("%s: %s\n", outcome.Verdict.ID, outcome.Verdict.Status)
	for _, check := range outcome.Verdict.Checks {
		fmt.Printf("  %-6s %-30s %s\n", check.Status, check.Name, check.Detail)
	}
	fmt.Printf("  the task %s is %s\n", task.ID, outcome.Status)
	if outcome.Status == types.TaskAwaitingApproval {
		fmt.Printf("  a person must approve it: aipdlc approve --task %s --by <person>\n", task.ID)
	}
	if outcome.Status != types.TaskAwaitingApproval {
		return 1
	}
	return 0
}

// runApprove is the decision of a person about the result of the work.
//
// The approval is the last step of the cycle and the only one that a
// person alone can do. Until the approval exists, the result is not the
// result of the requirement.
func runApprove(args []string) int {
	flags := flag.NewFlagSet("approve", flag.ExitOnError)
	taskID := flags.String("task", "", "the task that is approved")
	by := flags.String("by", "", "who approves")
	reason := flags.String("reason", "", "why, when the work is refused")
	refuse := flags.Bool("refuse", false, "refuse the work instead of approving it")
	asJSON := flags.Bool("json", false, "print the approval as JSON")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task is approved with --task")
		return 2
	}
	if *by == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say who approves with --by")
		return 2
	}

	s := openStore()
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}

	var task *types.Task
	for i := range tasks {
		if tasks[i].ID == *taskID {
			task = &tasks[i]
			break
		}
	}
	if task == nil {
		fmt.Fprintf(os.Stderr, "aipdlc: no task %s\n", *taskID)
		return 1
	}

	// The work that is not proved cannot be approved.
	//
	// The approval is the decision of a person about the result of the
	// work, and a person cannot approve what nobody proved. The verdict
	// of the work is read out of the registry of the verdicts.
	if strings.TrimSpace(*by) == "" || (*refuse && strings.TrimSpace(*reason) == "") {
		return failCycle(fmt.Errorf("a reviewer and a reason for refusal are required"))
	}
	approval := types.Approval{Version: types.ContractVersion, SubjectRef: task.ID, SubjectKind: "task", Decision: "approved", By: *by, Reason: *reason, DecidedAt: types.Now()}
	if *refuse {
		approval.Decision = "rejected"
	}
	err = s.UpdateTask(task.ID, func(current *types.Task) error {
		if current.Status != types.TaskAwaitingApproval {
			return fmt.Errorf("%s is not awaiting approval", current.ID)
		}
		proof, err := verified(s, *current)
		if err != nil {
			return err
		}
		approval.RunRef = proof.run.ID
		approval.VerdictRef = proof.verdict.ID
		approval.ID = "AP-" + proof.run.ID
		if err := s.AppendApproval(approval); err != nil {
			return err
		}
		current.ApprovalRef = approval.ID
		current.Status = "done"
		if *refuse {
			current.Status = "failed"
		}
		current.UpdatedAt = types.Now()
		*task = *current
		return nil
	})
	if err != nil {
		return failCycle(err)
	}
	if task.RequirementRef != "" {
		if err := moveRequirement(s, task.RequirementRef, task.Status); err != nil {
			return failCycle(err)
		}
	}
	if !*refuse {
		if err := s.AppendHistory(types.HistoryEntry{RunRef: approval.RunRef, TaskRef: task.ID, Labels: task.Labels, Seconds: secondsBetween(task.StartedAt, task.FinishedAt), ExecutedAt: task.FinishedAt}); err != nil {
			return failCycle(err)
		}
	}
	if *asJSON {
		encoded, err := json.MarshalIndent(approval, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: %s by %s\n", approval.ID, approval.Decision, approval.By)
	if approval.Reason != "" {
		fmt.Printf("  %s\n", approval.Reason)
	}
	return 0
}

func moveRequirement(s *store.Store, id, status string) error {
	return s.UpdateRequirement(id, func(req *types.Requirement) error {
		switch status {
		case types.TaskAwaitingApproval:
			req.Status = "in_progress"
		case "done":
			tasks, err := s.Tasks()
			if err != nil {
				return err
			}
			req.Status = "done"
			for _, t := range tasks {
				if t.RequirementRef == id && t.Status != "done" {
					req.Status = "in_progress"
				}
			}
		case "failed", "cancelled":
			req.Status = "approved"
		}
		req.UpdatedAt = types.Now()
		return nil
	})
}

func failCycle(err error) int {
	fmt.Fprintln(os.Stderr, "aipdlc:", err)
	return 1
}

func executeAttempt(s *store.Store, request cycle.Request, run types.Run, plan executionPlan, scripts []string, trusted string) (executor.Result, cycle.Result, error) {
	local := executor.NewLocalExecutor()
	local.Events = os.Getenv("AIPDLC_HARNESS") == "" || plan.primary.Harness != ""
	if plan.primary.Harness != "" {
		local.Harness = plan.primary.Harness
	}
	local.Route = plan.primary.Route
	local.Broker = plan.broker
	local.BeforeStart = func(workspace string) error {
		run.Workspace = workspace
		return writeRun(s, run)
	}
	executionTask := request.Task
	executionTask.Criteria = cycle.Criteria(request)
	execReq := executor.Request{Root: plan.snapshot, PolicyRoot: s.Root, Task: executionTask, Attempt: run.Attempt, Environment: run.Environment, Isolated: true, Timeout: request.Timeout, Model: run.Model, Network: plan.primary.Network, MaxCostUSD: plan.primary.MaxCostUSD, MaxInputBytes: plan.primary.Window}
	result, err := local.Run(execReq)
	if result.Run.ID == "" {
		result.Run = run
	}
	r := &result.Run
	r.ID = run.ID
	r.Version = types.ContractVersion
	r.InputsDigest = run.InputsDigest
	r.OperationRef = run.OperationRef
	r.Way = run.Way
	r.WayDigest = run.WayDigest
	r.SelectionReason = run.SelectionReason
	r.ExitCode = result.ExitCode
	finalized := false
	defer func() {
		if !finalized {
			r.Status = "failed"
			r.FinishedAt = types.Now()
			if err := writeRun(s, *r); err != nil {
				fmt.Fprintln(os.Stderr, "aipdlc: finalize attempt:", err)
			}
		}
	}()
	if err != nil || r.Status != "succeeded" || r.Workspace == "" {
		if err != nil {
			fmt.Fprintln(os.Stderr, "aipdlc:", err)
		}
		if r.Status != "cancelled" {
			r.Status = "failed"
		}
		if r.ExitCode == 0 {
			r.ExitCode = 1
		}
	} else {
		if hash, e := fileSet(r.Workspace, scripts); e != nil || hash != trusted {
			r.Status = "failed"
			r.ExitCode = 1
			fmt.Fprintln(os.Stderr, "aipdlc: the attempt changed a check or gate")
		}
	}
	request.Run = *r
	request.Output = result.Output
	request.ExitCode = r.ExitCode
	if r.Status == "succeeded" {
		delivery, e := executor.Deliver(r.Workspace, s.Root, false)
		if e != nil {
			return result, cycle.Result{}, e
		}
		request.Delivery = &delivery
		r.DiffDigest = delivery.DiffDigest
		for _, f := range delivery.Files {
			r.ChangedFiles = append(r.ChangedFiles, f.Path)
		}
		r.ResultDigest, e = fileSet(r.Workspace, append(slices.Clone(r.ChangedFiles), request.Task.Artifacts...))
		if e != nil {
			return result, cycle.Result{}, e
		}
	}
	request.Verifier = func(v cycle.VerifierRequest) types.Verdict {
		return verifier.Verify(verifier.Request{Root: v.Root, PolicyRoot: s.Root, Task: v.Task, RunRef: v.RunRef, Timeout: v.Timeout, DeferCriteria: true, Context: request.Context})
	}
	if r.Status == "succeeded" {
		ctx, cleanup, e := executor.PrepareChecks(executor.WithKnowledge(context.Background(), s.Root), r.Workspace)
		if e != nil {
			return result, cycle.Result{}, e
		}
		defer cleanup()
		request.Context = ctx
	}
	out, err := cycle.Run(request)
	if e := saveProof(s, r, &out); e != nil {
		return result, out, e
	}
	finalized = true
	if err == nil && plan.contender != nil {
		if e := runComparison(s, request, *r, plan, scripts, trusted, out); e != nil {
			fmt.Fprintln(os.Stderr, "aipdlc: comparison:", e)
		}
	}
	return result, out, err
}

func secondsBetween(from, to string) int {
	if from == "" || to == "" {
		return 0
	}
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return 0
	}
	end, err := time.Parse(time.RFC3339, to)
	if err != nil {
		return 0
	}
	seconds := int(end.Sub(start).Seconds())
	if seconds < 0 {
		return 0
	}
	return seconds
}

// writeRun writes the run of the attempt into the registry.
//
// The attempt is a thing of its own, and the record of it says which
// attempt it was, where it worked and what it left behind.
