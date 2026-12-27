package main

import (
	"flag"
	"fmt"
	"os"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/types"
)

// runCancel stops the work of an attempt.
//
// The person of the machine must be able to stop the work at any moment:
// a work that runs for an hour and is not the work the person wants is a
// work that costs an hour.
//
// The cancellation stops the whole group of processes of the attempt: the
// agent and everything it started. The work of the attempt is left as it
// was, and the attempt that is made again is a new attempt with its own
// identity.
func runCancel(args []string) int {
	flags := flag.NewFlagSet("cancel", flag.ExitOnError)
	taskID := flags.String("task", "", "the task whose work is stopped")
	attempt := flags.Int("attempt", 0, "which attempt of the task — the last one, when it is not said")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task is stopped with --task")
		return 2
	}

	s := openStore()

	which := *attempt
	if which <= 0 {
		which = lastAttempt(s, *taskID)
	}

	workspace := workspaceOf(s, *taskID, which)
	if workspace == "" {
		fmt.Fprintf(os.Stderr, "aipdlc: the attempt %d of %s left no workspace\n", which, *taskID)
		return 1
	}

	if !executor.IsRunning(workspace) {
		fmt.Printf("the work of %s is not running — there is nothing to stop\n", *taskID)
		return 0
	}

	if err := executor.Cancel(workspace); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the work cannot be stopped: %v\n", err)
		return 1
	}

	// The task says that the work was stopped.
	//
	// The state of the task is the state of the work, and the work that
	// was stopped is not done and not failed: it was stopped, and the
	// person of the machine stopped it.
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}
	for i := range tasks {
		if tasks[i].ID != *taskID {
			continue
		}
		tasks[i].Status = "cancelled"
		tasks[i].UpdatedAt = types.Now()
		tasks[i].FinishedAt = types.Now()
	}
	if err := s.SaveTasks(tasks); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be written: %v\n", err)
		return 1
	}

	fmt.Printf("the work of %s is stopped\n", *taskID)
	fmt.Printf("  the attempt %d of %s was cancelled — the attempt that is made again is a new attempt\n",
		which, *taskID)
	return 0
}

// runRunning says whether the work of a task is still running.
//
// The person of the machine asks before the work is started again: a work
// that is still running and a work that is made again are two works in
// the same tree.
func runRunning(args []string) int {
	flags := flag.NewFlagSet("running", flag.ExitOnError)
	taskID := flags.String("task", "", "the task whose work is asked about")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task is asked about with --task")
		return 2
	}

	s := openStore()
	attempt := lastAttempt(s, *taskID)
	workspace := workspaceOf(s, *taskID, attempt)
	if workspace == "" {
		fmt.Println("the work was not isolated — it was not running on its own")
		return 0
	}
	if executor.IsRunning(workspace) {
		fmt.Printf("the work of %s is running\n", *taskID)
		return 0
	}
	fmt.Printf("the work of %s is not running\n", *taskID)
	return 0
}
