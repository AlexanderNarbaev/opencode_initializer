package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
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
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task the cycle is for with --task")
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

	// The requirement the task carries.
	//
	// The task says how the work is done, and the requirement says why.
	// The criteria of the requirement are proved by the work of the
	// task, and the requirement is what the work is for.
	var requirement *types.Requirement
	if task.RequirementRef != "" {
		requirements, err := s.Requirements()
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the requirements cannot be read: %v\n", err)
			return 1
		}
		for i := range requirements {
			if requirements[i].ID == task.RequirementRef {
				requirement = &requirements[i]
				break
			}
		}
		if requirement == nil {
			fmt.Fprintf(os.Stderr, "aipdlc: no requirement %s\n", task.RequirementRef)
			return 1
		}
		if requirement.Status != "approved" && requirement.Status != "in_progress" {
			fmt.Fprintf(os.Stderr,
				"aipdlc: the requirement %s is %s — the machine does not work on a requirement that nobody approved\n",
				requirement.ID, requirement.Status)
			return 1
		}
	}

	if *dryRun {
		fmt.Printf("the task %s would go through the cycle\n", task.ID)
		fmt.Printf("  %s\n", task.Title)
		return 0
	}

	// The attempt has its own identity.
	//
	// The second attempt of a task is not the first attempt again: the
	// attempts of a task are told apart by their identity, and the
	// evidence of each of them belongs to it.
	attempt := nextAttempt(tasks, task.ID)

	local := executor.NewLocalExecutor()
	local.Route = *route

	// The run of the attempt is written down before the work begins.
	//
	// The machine that was stopped in the middle of a task must say that
	// the work was started and never finished — and not that it was
	// never started at all. The place of the attempt is written down
	// with it, so that the person of the machine can stop the work and
	// find it afterwards.
	attemptRun := types.Run{
		ID:          executor.AttemptID(task.ID, attempt),
		TaskRef:     task.ID,
		Attempt:     attempt,
		Executor:    "local",
		Agent:       task.Owner,
		Status:      "running",
		StartedAt:   types.Now(),
		Environment: *environment,
	}
	local.OnStart = func(workspace string) {
		attemptRun.Workspace = workspace
		if err := writeRun(s, attemptRun); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the run cannot be written: %v\n", err)
		}
	}

	result, err := local.Run(executor.Request{
		Task:        *task,
		Root:        s.Root,
		Timeout:     time.Duration(*timeout) * time.Second,
		Environment: *environment,
		Attempt:     attempt,
		Isolated:    *isolated,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the run failed: %v\n", err)
	}

	// The change the work made is said before the checks run.
	//
	// The change is the evidence of the work, and the files come back
	// into the tree of the project only when the checks say that the
	// work is good. The diff is written down now, and the copy happens
	// after the verdict.
	var delivery *executor.Delivery
	if result.Run.Workspace != "" {
		found, err := executor.Deliver(result.Run.Workspace, s.Root, false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the change cannot be said: %v\n", err)
		} else {
			delivery = &found
		}
	}

	// The rights of the machine.
	//
	// The rights are what the person of the machine wrote, and they
	// outrank the matrix of the core: the matrix is the default of the
	// machine, and the rights are the rule of the people who own it.
	rights, err := readRights(s.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rights cannot be read: %v\n", err)
	}

	// The cycle runs the checks and collects the evidence.
	outcome, err := cycle.Run(cycle.Request{
		Task:        *task,
		Requirement: requirement,
		Rights:      rights,
		Root:        s.Root,
		Run:         result.Run,
		Output:      result.Output,
		ExitCode:    result.ExitCode,
		Delivery:    delivery,
		Timeout:     10 * time.Minute,
		Verifier: func(request cycle.VerifierRequest) types.Verdict {
			return verifier.Verify(verifier.Request{
				Task:    request.Task,
				RunRef:  request.RunRef,
				Root:    request.Root,
				Timeout: request.Timeout,
			})
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
	}

	// The evidence is written down.
	//
	// The evidence of a failed work is kept: it says what was tried and
	// what the machine found, and it is the most valuable thing the
	// system has when the work did not succeed.
	for _, evidence := range outcome.Evidence {
		evidence.ID = nextEvidenceID(s, evidence.ID)
		if err := s.AppendEvidence(evidence); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the evidence cannot be written: %v\n", err)
		}
	}

	// The verdict is written down.
	if err := writeVerdict(s, outcome.Verdict); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the verdict cannot be written: %v\n", err)
	}

	// The change the work made is written down with the attempt.
	//
	// The delivery of the work is made once, and the second look at the
	// tree sees nothing new: the change of the work belongs to the
	// attempt, and the attempt is the thing that is written down.
	if delivery != nil {
		result.Run.DiffDigest = delivery.DiffDigest
		for _, file := range delivery.Files {
			result.Run.ChangedFiles = append(result.Run.ChangedFiles, file.Path)
		}
	}

	// The run of the attempt is written down again, with what came of it.
	//
	// The run was written down before the work began — the machine that
	// was stopped in the middle of a task must say that the work was
	// started and never finished — and it is written down again with the
	// change the work made.
	if err := writeRun(s, result.Run); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the run cannot be written: %v\n", err)
	}

	// The files of the work come back into the tree of the project.
	//
	// Only when the work is proved: the files of a work that nobody
	// checked would land in the tree of the person as the work of the
	// person.
	if outcome.Verdict.Status == "pass" && delivery != nil && len(delivery.Files) > 0 {
		if _, err := executor.Deliver(result.Run.Workspace, s.Root, true); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the delivery cannot be made: %v\n", err)
		} else {
			fmt.Printf("  the work brought %d file(s) into the tree of the project\n",
				len(delivery.Files))
		}
	}

	// The task waits for a person.
	//
	// The work that the checks proved is not done until a person has
	// accepted it: the task is "awaiting_approval", the forecast of the
	// machine does not count it, and the history of the machine does not
	// learn its time.
	// The tasks are read again before they are written.
	//
	// The work took time, and the person of the machine did things
	// while it took: the work was stopped, a task was added, the
	// priority of a task was changed. The state of the machine is read
	// at the moment of the write, and not at the moment the work began.
	fresh, err := s.Tasks()
	if err == nil {
		tasks = fresh
	}
	for i := range tasks {
		if tasks[i].ID != task.ID {
			continue
		}
		// The work that was stopped stays stopped.
		//
		// The person of the machine stopped the work, and the cycle that
		// comes back from it does not have the right to say that the
		// work failed or that it waits for a person: the work was
		// stopped, and that is what happened.
		if tasks[i].Status == "cancelled" {
			continue
		}
		tasks[i].Status = outcome.Status
		tasks[i].UpdatedAt = types.Now()
		if outcome.Status == types.TaskAwaitingApproval {
			tasks[i].FinishedAt = types.Now()
		}
	}
	if err := s.SaveTasks(tasks); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be written: %v\n", err)
	}

	// The requirement moves with the task.
	if requirement != nil {
		if err := moveRequirement(s, requirement.ID, outcome.Status); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the requirement cannot be written: %v\n", err)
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
	verdict, found := readVerdict(s, task.ID)
	if found && verdict.Status != "pass" {
		fmt.Fprintf(os.Stderr,
			"aipdlc: the work of %s is not proved — the verdict is %s, and a person cannot approve what nobody proved\n",
			task.ID, verdict.Status)
		return 1
	}

	decision := "approved"
	if *refuse {
		decision = "rejected"
		if *reason == "" {
			fmt.Fprintln(os.Stderr, "aipdlc: say why the work is refused with --reason")
			return 2
		}
	}

	approval := types.Approval{
		ID:          nextApprovalID(s),
		SubjectRef:  task.ID,
		SubjectKind: "task",
		Decision:    decision,
		By:          *by,
		Reason:      *reason,
		DecidedAt:   types.Now(),
	}
	if err := s.AppendApproval(approval); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the approval cannot be written: %v\n", err)
		return 1
	}

	// The task becomes done, and only then.
	for i := range tasks {
		if tasks[i].ID == task.ID {
			tasks[i].ApprovalRef = approval.ID
			tasks[i].UpdatedAt = types.Now()
			if decision == "approved" {
				tasks[i].Status = "done"
			} else {
				tasks[i].Status = "failed"
			}
		}
	}
	if err := s.SaveTasks(tasks); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be written: %v\n", err)
		return 1
	}

	// The history of the machine learns the time of the work — only now.
	//
	// The history is what the forecast of the machine is built out of,
	// and a forecast that counts the work that nobody accepted is a
	// forecast of the work that was thrown away.
	if decision == "approved" {
		_ = s.AppendHistory(types.HistoryEntry{
			TaskRef:    task.ID,
			Labels:     task.Labels,
			Seconds:    secondsBetween(task.StartedAt, task.FinishedAt),
			ExecutedAt: types.Now(),
		})
	}

	// The requirement moves with the task.
	//
	// The requirement is done when the work that carries it was
	// accepted, and it is not done when the work was refused.
	if task.RequirementRef != "" {
		state := "failed"
		if decision == "approved" {
			state = "done"
		}
		if err := moveRequirement(s, task.RequirementRef, state); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the requirement cannot be written: %v\n", err)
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

// nextAttempt says which attempt of the task comes next.
//
// The attempts of a task are counted, and the number is the identity of
// the attempt: the second attempt of a task is not the first attempt
// again, and the evidence of each of them belongs to it.
func nextAttempt(tasks []types.Task, taskID string) int {
	attempt := 1
	for _, task := range tasks {
		if task.ID != taskID {
			continue
		}
		// The number of the attempts is in the name of the run that the
		// task carries, and it is in the identity of the attempts.
		if task.ApprovalRef != "" || task.Status == types.TaskAwaitingApproval {
			attempt++
		}
	}
	return attempt
}

// nextEvidenceID says the identity of the evidence.
//
// The evidence of the machine is one registry, and the identity says
// where the evidence stands in it.
func nextEvidenceID(s *store.Store, wanted string) string {
	evidence, err := s.Evidence()
	if err != nil {
		return wanted
	}
	count := len(evidence) + 1
	for {
		candidate := fmt.Sprintf("EV-%03d", count)
		taken := false
		for _, item := range evidence {
			if item.ID == candidate {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
		count++
	}
}

// nextApprovalID says the identity of the decision.
func nextApprovalID(s *store.Store) string {
	approvals, err := s.Approvals()
	if err != nil {
		return "AP-001"
	}
	count := len(approvals) + 1
	for {
		candidate := fmt.Sprintf("AP-%03d", count)
		taken := false
		for _, item := range approvals {
			if item.ID == candidate {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
		count++
	}
}

// writeVerdict writes the verdict of the work into the registry.
func writeVerdict(s *store.Store, verdict types.Verdict) error {
	path := filepath.Join(s.Root, "knowledge", "verdicts.jsonl")
	row, err := types.ToMap(verdict)
	if err != nil {
		return err
	}
	return types.AppendJSONL(path, row)
}

// readVerdict reads the verdict of the work out of the registry.
func readVerdict(s *store.Store, taskID string) (types.Verdict, bool) {
	path := filepath.Join(s.Root, "knowledge", "verdicts.jsonl")
	rows, err := types.LoadJSONL(path)
	if err != nil {
		return types.Verdict{}, false
	}
	for i := len(rows) - 1; i >= 0; i-- {
		verdict, err := types.FromMap[types.Verdict](rows[i])
		if err != nil {
			continue
		}
		if verdict.ID == "V-"+taskID {
			return verdict, true
		}
	}
	return types.Verdict{}, false
}

// moveRequirement moves the requirement with the work.
//
// The requirement is done when the work that carries it is accepted, and
// it is not done when the work was refused.
func moveRequirement(s *store.Store, requirementID, status string) error {
	requirements, err := s.Requirements()
	if err != nil {
		return err
	}
	for i := range requirements {
		if requirements[i].ID != requirementID {
			continue
		}
		switch status {
		case types.TaskAwaitingApproval:
			requirements[i].Status = "in_progress"
		case "done":
			requirements[i].Status = "done"
		case "failed":
			requirements[i].Status = "approved"
		}
		requirements[i].UpdatedAt = types.Now()
	}
	return s.SaveRequirements(requirements)
}

// secondsBetween says how many seconds there are between two moments.
//
// The moments that are not there give no history: a work that has no
// time has no time to learn from.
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
func writeRun(s *store.Store, run types.Run) error {
	row, err := types.ToMap(run)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "runs.jsonl"), row)
}
