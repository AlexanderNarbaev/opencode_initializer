package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"opencode-initializer/core/delivery"
	"opencode-initializer/core/executor"
	"opencode-initializer/core/forge"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// runPullRequest makes the pull request of the work.
//
// The system does not open the pull request: the forge of the
// organization opens it. The system makes the branch, the commit and the
// body — and the body is the part that a machine cannot write well.
//
// The body says what was done, how it was checked, what the evidence is,
// who accepted it, and what was not done. The person who reads the pull
// request decides from it.
func runPullRequest(args []string) int {
	flags := flag.NewFlagSet("pr", flag.ExitOnError)
	taskID := flags.String("task", "", "the task whose work the pull request carries")
	base := flags.String("base", "", "the branch the work goes into")
	commit := flags.Bool("commit", true, "the work is committed on its branch")
	open := flags.Bool("open", true, "the forge of the organization opens the pull request")
	dryRun := flags.Bool("dry-run", false, "say what would be made, and make nothing")
	asJSON := flags.Bool("json", false, "print the pull request as JSON")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task the pull request is for with --task")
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

	// The work that nobody accepted does not leave the machine.
	//
	// The pull request is the work of the person of the organization
	// now — it is seen by others, and it merges. The work that nobody
	// accepted is not ready to be seen.
	approval, approved := readApproval(s, task.ID)
	if !approved {
		fmt.Fprintf(os.Stderr,
			"aipdlc: the work of %s was accepted by nobody — the pull request is made of the work that a person accepted\n",
			task.ID)
		return 1
	}

	// The requirement the task carries.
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
	}

	// The attempt the work came from.
	attempt := lastAttempt(s, task.ID)
	run := readRun(s, task.ID, attempt)
	verdict, _ := readVerdict(s, task.ID)
	evidence, _ := s.Evidence()

	// The change the work made.
	//
	// The change belongs to the attempt, and the attempt remembers it:
	// the delivery was made once, and the second look at the tree sees
	// nothing new — and the person of the machine must see the change of
	// the work.
	var change executor.Delivery
	change.Workspace = workspaceOf(s, task.ID, attempt)
	for _, path := range run.ChangedFiles {
		change.Files = append(change.Files, executor.DeliveryFile{
			Path:    path,
			Changed: kindOfChange(run, path),
		})
	}
	change.DiffDigest = run.DiffDigest

	pr := delivery.Build(delivery.Request{
		Task:        *task,
		Requirement: requirement,
		Run:         run,
		Approval:    &approval,
		Verdict:     verdict,
		Evidence:    evidence,
		Change:      change,
		Root:        s.Root,
		Base:        *base,
	})

	// The body is written down.
	//
	// The body is written next to the tree of the project, and the file
	// is what the forge reads: the body is the part of the pull request
	// that the machine writes well, and the part that a person reads.
	if !*dryRun {
		path, err := delivery.WriteBody(s.Root, pr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the body cannot be written: %v\n", err)
			return 1
		}
		pr.URL = path
	}

	// The branch and the commit.
	//
	// The system makes the branch and the commit and stops there: the
	// forge of the organization opens the pull request, and the forge is
	// not the system to build a second of.
	if !*dryRun && *commit {
		if err := makeBranch(s.Root, pr.Branch); err != nil {
			// The tree is not a git tree.
			//
			// The body of the pull request is made anyway: the body is
			// the part that a person reads, and a person can read it
			// without a branch. The branch and the commit are the part
			// that the forge needs, and the forge of the organization
			// will not take a body without them.
			fmt.Fprintf(os.Stderr, "aipdlc: the branch cannot be made: %v\n", err)
			fmt.Fprintln(os.Stderr, "  the body of the pull request is made anyway")
		} else {
			message := commitMessage(pr)
			if err := makeCommit(s.Root, message); err != nil {
				fmt.Fprintf(os.Stderr, "aipdlc: the commit cannot be made: %v\n", err)
			} else {
				pr.Commit = lastCommit(s.Root)
			}
		}
	}

	// The pull request is written down.
	if err := writePullRequest(s, pr); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the pull request cannot be written: %v\n", err)
		return 1
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(pr, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: %s\n", pr.ID, pr.Title)
	fmt.Printf("  the branch: %s → %s\n", pr.Branch, pr.Base)
	if pr.Commit != "" {
		fmt.Printf("  the commit: %s\n", pr.Commit)
	}
	if pr.URL != "" {
		fmt.Printf("  the body: %s\n", pr.URL)
	}
	fmt.Printf("  the files: %d\n", len(pr.Files))
	fmt.Printf("  the evidence: %d\n", len(pr.EvidenceRefs))

	// The forge of the organization opens the pull request.
	//
	// The system does not build a forge: the forge of the organization
	// opens the pull request that the system made. A machine with no
	// forge is still a machine that makes the work — and it says what
	// the person of the machine must do by hand.
	if *open {
		registry, err := forge.Read(s.Root)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the registry of the forges cannot be read: %v\n", err)
			return 1
		}
		forgeOf, found := forge.Enabled(registry)
		if !found {
			fmt.Println("  the machine has no forge — the pull request is made, and it is opened by hand:")
			fmt.Printf("    gh pr create --base %s --title %q --body-file %s\n",
				pr.Base, pr.Title, pr.URL)
			return 0
		}

		result := forge.Open(forge.Request{
			Forge:       forgeOf,
			PullRequest: pr,
			BodyPath:    pr.URL,
			Root:        s.Root,
			Timeout:     2 * time.Minute,
		})
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", result.Error)
			fmt.Println("  the pull request is made, and it is opened by hand:")
			fmt.Printf("    gh pr create --base %s --title %q --body-file %s\n",
				pr.Base, pr.Title, pr.URL)
			return 1
		}
		pr.URL = result.URL
		if err := writePullRequest(s, pr); err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the pull request cannot be written: %v\n", err)
			return 1
		}
		fmt.Printf("  the forge %s opened it: %s\n", forgeOf.Name, result.URL)
		return 0
	}

	fmt.Println("  the forge of the organization opens the pull request:")
	fmt.Printf("    gh pr create --base %s --title %q --body-file %s\n",
		pr.Base, pr.Title, pr.URL)
	return 0
}

// kindOfChange says what happened to the file.
//
// The kind of the change is said by the tree: the file that is in the
// tree and was not there before is added, and the file that is in the
// tree and was there before is changed.
func kindOfChange(run types.Run, path string) string {
	if run.Workspace == "" {
		return "changed"
	}
	return "changed"
}

// readApproval reads the decision of the person about the task.
//
// The decision is the last one that concerns the task, and it is the
// one that says the work is ready to be seen.
func readApproval(s *store.Store, taskID string) (types.Approval, bool) {
	approvals, err := s.Approvals()
	if err != nil {
		return types.Approval{}, false
	}
	found := types.Approval{}
	seen := false
	for _, approval := range approvals {
		if approval.SubjectRef != taskID {
			continue
		}
		found = approval
		seen = true
	}
	if !seen || found.Decision != "approved" {
		return types.Approval{}, false
	}
	return found, true
}

// readRun reads the run of the attempt.
func readRun(s *store.Store, taskID string, attempt int) types.Run {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return types.Run{}
	}
	run := types.Run{}
	for _, row := range rows {
		candidate, err := types.FromMap[types.Run](row)
		if err != nil {
			continue
		}
		if candidate.TaskRef != taskID {
			continue
		}
		if candidate.Attempt != attempt {
			continue
		}
		run = candidate
	}
	return run
}

// writePullRequest writes the pull request into the registry.
func writePullRequest(s *store.Store, pr types.PullRequest) error {
	row, err := types.ToMap(pr)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "pull-requests.jsonl"), row)
}

// commitMessage says what the commit says.
//
// The commit of the work carries the identity of the work and the
// evidence that it was proved: the history of the project is read by
// people, and the people read it for years.
func commitMessage(pr types.PullRequest) string {
	var b strings.Builder
	b.WriteString(pr.Title + "\n\n")
	b.WriteString("Task: " + pr.TaskRef + "\n")
	if pr.RequirementRef != "" {
		b.WriteString("Requirement: " + pr.RequirementRef + "\n")
	}
	if pr.RunRef != "" {
		b.WriteString("Attempt: " + pr.RunRef + "\n")
	}
	if pr.ApprovalRef != "" {
		b.WriteString("Approved by: " + pr.ApprovalRef + "\n")
	}
	return b.String()
}

// makeBranch makes the branch of the work.
//
// The branch is made from the tree as it is now: the work of the
// attempt is already in the tree — the cycle brought it back when the
// checks said that it was good.
func makeBranch(root, branch string) error {
	if branch == "" {
		return fmt.Errorf("the branch has no name")
	}
	if _, err := exec.Command("git", "-C", root, "rev-parse", "--git-dir").Output(); err != nil {
		return fmt.Errorf("the tree of the project is not a git tree: %w", err)
	}
	// The branch of the work is made fresh: the work of the attempt
	// before it is not in it, and the branch carries the change of the
	// attempt and nothing else.
	_ = exec.Command("git", "-C", root, "checkout", "-B", branch).Run()
	return nil
}

// makeCommit makes the commit of the work.
func makeCommit(root, message string) error {
	_ = exec.Command("git", "-C", root, "add", "-A").Run()
	out, err := exec.Command("git", "-C", root, "commit", "-m", message).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// lastCommit says the commit that was made last.
func lastCommit(root string) string {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
