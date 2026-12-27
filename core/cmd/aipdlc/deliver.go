package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// runDeliver brings the work of the attempt back into the tree of the
// project.
//
// The work happens in an isolated place, and the files come back into the
// tree of the project here. The command says what will change before it
// changes it: the change is the evidence of the work, and the person of
// the machine must be able to see it.
//
// The work that is not proved cannot be delivered: the files of a work
// that nobody checked would land in the tree of the person as the work
// of the person.
func runDeliver(args []string) int {
	flags := flag.NewFlagSet("deliver", flag.ExitOnError)
	taskID := flags.String("task", "", "the task whose work is delivered")
	attempt := flags.Int("attempt", 0, "which attempt of the task — the last one, when it is not said")
	dryRun := flags.Bool("dry-run", false, "say what would change, and change nothing")
	asJSON := flags.Bool("json", false, "print the delivery as JSON")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task is delivered with --task")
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

	// The work that nobody proved cannot be delivered.
	verdict, found := readVerdict(s, task.ID)
	if found && verdict.Status != "pass" {
		fmt.Fprintf(os.Stderr,
			"aipdlc: the work of %s is not proved — the verdict is %s, and the files of a work that nobody checked do not land in the tree of the person\n",
			task.ID, verdict.Status)
		return 1
	}

	// The attempt of the work.
	which := *attempt
	if which <= 0 {
		which = lastAttempt(s, task.ID)
	}

	workspace := workspaceOf(s, task.ID, which)
	if workspace == "" {
		fmt.Fprintf(os.Stderr,
			"aipdlc: the attempt %d of %s left no workspace — the work was not isolated\n",
			which, task.ID)
		return 1
	}

	delivery, err := executor.Deliver(workspace, s.Root, !*dryRun)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the delivery cannot be made: %v\n", err)
		return 1
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(delivery, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	if len(delivery.Files) == 0 {
		fmt.Printf("the work of %s changed nothing\n", task.ID)
		return 0
	}

	verb := "would change"
	if !*dryRun {
		verb = "changed"
	}
	fmt.Printf("the work of %s %s %d file(s):\n", task.ID, verb, len(delivery.Files))
	for _, file := range delivery.Files {
		fmt.Printf("  %-8s %s\n", file.Changed, file.Path)
	}
	fmt.Printf("  the change is %d byte(s), digest %s\n", len(delivery.Diff), delivery.DiffDigest)

	if *dryRun {
		fmt.Println("  (nothing was changed — the delivery was not made)")
	}
	return 0
}

// lastAttempt says which attempt of the task was the last one.
//
// The attempt is the last one whose run was written down, and the runs
// of the task are the attempts of the task.
func lastAttempt(s *store.Store, taskID string) int {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return 1
	}
	attempt := 1
	for _, row := range rows {
		run, err := types.FromMap[types.Run](row)
		if err != nil {
			continue
		}
		if run.TaskRef != taskID {
			continue
		}
		if run.Attempt > attempt {
			attempt = run.Attempt
		}
	}
	return attempt
}

// workspaceOf says the place the attempt worked in.
//
// The place is read out of the run of the attempt: the attempt says
// where it worked, and the run of the attempt is the record of it.
func workspaceOf(s *store.Store, taskID string, attempt int) string {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return ""
	}
	workspace := ""
	for _, row := range rows {
		run, err := types.FromMap[types.Run](row)
		if err != nil {
			continue
		}
		if run.TaskRef != taskID {
			continue
		}
		if run.Attempt != attempt {
			continue
		}
		if run.Workspace != "" {
			workspace = run.Workspace
		}
	}
	return workspace
}
