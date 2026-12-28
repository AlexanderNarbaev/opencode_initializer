// Command aipdlc is the console of the system.
//
// The same program runs in every environment: on the machine of the
// person, in a pod of the cluster, and in the pipeline. It reads the
// registry of the machine and writes the plan, the verdict and the
// forecast.
//
// The commands:
//
//	plan          — the order of the work, with the forecast
//	              (--explain says why every task is where it is)
//	tasks         — the tasks of the work
//	verify        — run the checks of a task and write the verdict
//	              (--from-cluster reads the task out of the cluster)
//	run           — give the task to the harness of the machine
//	source        — the sources the work comes from (--pull asks them)
//	sync          — the memory between the machine and the cluster
//	              (--direction pull or push)
//	status        — the state of the machine, in one place
//	history       — what the finished runs taught the forecast
//	checklist     — the checklist of the machine
//	rules         — the rules of the machine
//	version       — the version of the core
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/planner"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
	"opencode-initializer/core/verifier"
)

const coreVersion = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	command := os.Args[1]
	args := os.Args[2:]
	if err := guardExtensions(command); err != nil {
		fmt.Fprintln(os.Stderr, "aipdlc:", err)
		os.Exit(1)
	}

	switch command {
	case "interop":
		os.Exit(runInterop(args))
	case "extension":
		os.Exit(runExtension(args))
	case "site":
		os.Exit(runSite(args))
	case "team":
		os.Exit(runTeam(args))
	case "plan":
		os.Exit(runPlan(args))
	case "tasks":
		os.Exit(runTasks(args))
	case "verify":
		os.Exit(runVerify(args))
	case "run", "cycle":
		os.Exit(runCycle(args))
	case "requirement":
		os.Exit(runRequirement(args))
	case "approve":
		os.Exit(runApprove(args))
	case "deliver":
		os.Exit(runDeliver(args))
	case "pr":
		os.Exit(runPullRequest(args))
	case "cancel":
		os.Exit(runCancel(args))
	case "running":
		os.Exit(runRunning(args))
	case "rights":
		os.Exit(runRights(args))
	case "readiness":
		os.Exit(runReadiness(args))
	case "outcomes":
		os.Exit(runOutcomes(args))
	case "measure":
		os.Exit(runMeasure(args))
	case "experiment":
		os.Exit(runExperiment(args))
	case "release":
		os.Exit(runRelease(args))
	case "watch":
		os.Exit(runWatch(args))
	case "mcp-server":
		os.Exit(runMCPServer(args))
	case "choose":
		os.Exit(runChoose(args))
	case "context":
		os.Exit(runContext(args))
	case "sync":
		os.Exit(runSync(args))
	case "source":
		os.Exit(runSource(args))
	case "status":
		os.Exit(runStatus(args))
	case "history":
		os.Exit(runHistory(args))
	case "checklist":
		os.Exit(runChecklist(args))
	case "rules":
		os.Exit(runRules(args))
	case "version":
		fmt.Printf("aipdlc-core %s\n", coreVersion)
		return
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "aipdlc: unknown command %q\n", command)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `aipdlc — the console of the system of the machine

  extension     list | check | migrate [--github OWNER/REPO] | offline
  site          record | status --kit-sha256 DIGEST (C1 owner decisions)
  interop       jira | youtrack | junit | prometheus --manifest FILE --sha256 DIGEST --input FILE [--apply]
  team          identity | history | pull [--replace SHA256] | push --revision N
  plan          the order of the work, with the forecast
                (--explain says why every task is where it is)
  tasks         the tasks of the work
  verify        run the checks of a task and write the verdict
                (--from-cluster reads the task out of the cluster)
  requirement   add or inspect a requirement with --criterion --check --expected
  cycle, run    execute --task in isolation and verify the result
  approve       accept --task --by reviewer, or --refuse --reason text
  running       inspect the active attempt
  cancel        stop the active attempt
  deliver, pr   inspect delivery or prepare a reviewed pull request
  choose        replay --study FILE --json or explain a selection, use --task for the execution policy
  readiness     show readiness evidence and missing checks by profile
  measure       report outcomes and costs
  outcomes      aggregate learning and paired costs [--template | --assessment FILE] [--json]
  experiment    compare measured alternatives
  rights        inspect policy
  release       prepare or inspect releases
  watch         check a release
  context       inspect context
  mcp-server    answer tool requests
  source        the sources the work comes from (--pull asks them)
  sync          the memory between the machine and the cluster
                (--direction pull or push)
  status        the state of the machine, in one place
  history       what the finished runs taught the forecast
  checklist     the checklist of the machine
  rules         the rules of the machine
  version       the version of the core
`)
}

// openStore finds the tree of the project and opens the registry.
func openStore() *store.Store {
	start, err := os.Getwd()
	if err != nil {
		start = "."
	}
	if root := os.Getenv("AIPDLC_ROOT"); root != "" {
		start = root
	}
	s, err := store.New(start)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tree of the project is not here: %v\n", err)
		os.Exit(1)
	}
	return s
}

// runPlan prints the order of the work.
func completePlan(tasks []types.Task, history []types.HistoryEntry) planner.Plan {
	plan := planner.Build(tasks, history)
	// The work that is done is in the plan too.
	//
	// The plan is what will be, and the person has to see what was: a
	// machine whose plan shows nothing when everything is done is a
	// machine that looks as if it never worked. The work that is done is
	// at the end of the plan, and the plan says so.
	byLabel := planner.History(history)
	for _, task := range tasks {
		if task.Status != "done" && task.Status != "cancelled" {
			continue
		}
		position := planner.Position{
			Task:  task,
			Known: false,
		}
		// The work that is done says what it took: the history of the
		// machine knows the time of the work that was done, and the
		// person of the machine sees it.
		if seconds, ok := byLabel.Of(task); ok {
			position.Forecast = seconds
			position.Known = true
			if low, high, ok := byLabel.Range(task); ok {
				position.ForecastLow = low
				position.ForecastHigh = high
			}
		}
		plan.Positions = append(plan.Positions, position)
	}
	return plan
}

func planJSON(plan planner.Plan) map[string]any {
	return map[string]any{"positions": plan.Positions, "total": plan.Total, "complete": plan.Complete, "cycles": plan.Cycles}
}

func runPlan(args []string) int {
	flags := flag.NewFlagSet("plan", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the plan as JSON")
	explain := flags.Bool("explain", false,
		"say why every task is where it is — the order, the walls and the forecast")
	fromCluster := flags.Bool("from-cluster", false,
		"read the work out of the cluster — the work of the cluster is not in the file")
	flags.Parse(args)

	s := openStore()
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}

	// The plan of the cluster.
	//
	// The work of the cluster is the work of the machine, and the plan
	// of the cluster is read from the cluster: a plan that is built from
	// the file of the machine and is about the cluster is a plan about
	// a work that is not there.
	//
	// The plan is one plan: the work of the machine and the work of the
	// cluster are in it together, and the plan says which is which. The
	// person of the machine does not plan one work and then learn of
	// another one.
	if *fromCluster {
		clusterTasks, err := tasksFromCluster()
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the tasks of the cluster cannot be read: %v\n", err)
			return 1
		}
		tasks = clusterTasks
	} else if clusterTasks, err := tasksFromCluster(); err == nil && len(clusterTasks) > 0 {
		tasks = mergeTasks(tasks, clusterTasks)
	}

	history, err := forecastHistory(s)
	if err != nil {
		return failCycle(err)
	}
	plan := completePlan(tasks, history)

	if *explain {
		printPlanExplained(plan)
		return 0
	}

	if *asJSON {
		payload := planJSON(plan)
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	if len(plan.Positions) == 0 {
		fmt.Println("no tasks")
		return 0
	}

	fmt.Println("order")
	for number, position := range plan.Positions {
		forecast := "no history"
		if position.Known {
			forecast = humanDuration(position.Forecast)
		}
		mark := " "
		if position.Blocked {
			mark = "!"
		}
		fmt.Printf(" %s %2d. %-10s p%-5d %-12s %s", mark, number+1,
			position.Task.ID, position.Task.Priority, forecast, position.Task.Title)
		if len(position.InvalidDependencies) > 0 {
			fmt.Printf("  (missing %s)", strings.Join(position.InvalidDependencies, ", "))
		}
		if len(position.WaitingFor) > 0 {
			fmt.Printf("  (after %s)", strings.Join(position.WaitingFor, ", "))
		}
		fmt.Println()
	}

	if plan.Complete {
		fmt.Printf("total: %s\n", humanDuration(plan.Total))
	} else {
		fmt.Println("total: unknown — the machine has no history of every kind of task yet")
	}

	for _, cycle := range plan.Cycles {
		fmt.Printf("warning: the tasks %s wait for each other — the plan cannot be carried out until the circle is broken\n",
			strings.Join(cycle, " → "))
	}
	return 0
}

// runTasks prints the tasks of the work.
func runTasks(args []string) int {
	flags := flag.NewFlagSet("tasks", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the tasks as JSON")
	flags.Parse(args)

	s := openStore()
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}

	// The work of the cluster is the work of the machine.
	//
	// The list of the work holds both places: the person of the machine
	// does not keep a list of the machine and another list of the
	// cluster, and a list of one place hides the work of the other.
	if clusterTasks, err := tasksFromCluster(); err == nil && len(clusterTasks) > 0 {
		tasks = mergeTasks(tasks, clusterTasks)
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(tasks, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	for _, task := range tasks {
		fmt.Printf("%-10s p%-5d %-10s %s\n", task.ID, task.Priority, task.Status, task.Title)
	}
	return 0
}

// runVerify runs the checks of a task and writes the verdict.
//
// The verdict is made by the checks and by the machine, and not by the
// model that did the work: the model says what it believes, and the
// checks say what is true.
func runVerify(args []string) int {
	flags := flag.NewFlagSet("verify", flag.ExitOnError)
	taskID := flags.String("task", "", "the task to verify")
	runID := flags.String("run", "", "the run that is verified")
	project := flags.String("project", "", "the tree the checks run in")
	asJSON := flags.Bool("json", false, "print the verdict as JSON")
	emit := flags.Bool("emit", false,
		"print the verdict as one marked line — the form the pod of the checks answers in")
	fromCluster := flags.Bool("from-cluster", false,
		"read the task out of the cluster — the task is a resource of the cluster, not a file")
	flags.Parse(args)

	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say which task is verified with --task")
		return 2
	}

	s := openStore()
	tasks, err := s.Tasks()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the tasks cannot be read: %v\n", err)
		return 1
	}

	// The task comes from the registry, or from the environment.
	//
	// In the cluster the task is not a file: it is a resource of the
	// cluster, and the pod of the checks is told about it in its
	// environment. The environment is the same task — the same title,
	// the same acceptance, the same checks — and the verifier does not
	// care where the task came from.
	task := taskFromEnvironment()
	inPod := task != nil && *emit
	if task == nil && *fromCluster {
		// The task of the cluster is a resource of the cluster.
		//
		// The person asks "is the work of that task good enough" about
		// a task that the cluster holds, and the answer has to come
		// from the cluster — not from a file that may name another
		// task.
		clusterTask, err := taskFromCluster(*taskID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: the task of the cluster cannot be read: %v\n", err)
			return 1
		}
		task = clusterTask
	}
	if task == nil {
		for i := range tasks {
			if tasks[i].ID == *taskID {
				task = &tasks[i]
				break
			}
		}
	}
	if task == nil {
		fmt.Fprintf(os.Stderr, "aipdlc: no task %s\n", *taskID)
		return 1
	}

	root := *project
	if root == "" {
		root = s.Root
	}

	req, err := requirementFor(s, *task)
	if err != nil {
		return failCycle(err)
	}
	verdict := verifier.Verify(verifier.Request{
		Requirement: req,
		Task:        *task,
		RunRef:      *runID, Pod: inPod,
		Root: root,
	})

	if *emit {
		// The pod of the checks answers with one marked line, and the
		// controller of the cluster reads it from the log of the pod.
		verifier.PrintJSONMarked(verdict)
		if verdict.Status != "pass" {
			return 1
		}
		return 0
	}

	if *asJSON {
		encoded, err := json.MarshalIndent(verdict, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		if verdict.Status != "pass" {
			return 1
		}
		return 0
	}

	fmt.Printf("%s %s: %s\n", verdict.ID, verdict.RunRef, verdict.Status)
	for _, check := range verdict.Checks {
		fmt.Printf("  %-6s %-30s %s\n", check.Status, check.Name, check.Detail)
	}
	if verdict.Status != "pass" {
		return 1
	}
	return 0
}

func taskFromEnvironment() *types.Task {
	id := os.Getenv("AIPDLC_TASK_ID")
	title := os.Getenv("AIPDLC_TASK_TITLE")
	if id == "" || title == "" {
		return nil
	}

	task := &types.Task{
		ID:          id,
		Title:       title,
		Description: os.Getenv("AIPDLC_TASK_DESCRIPTION"),
		Owner:       os.Getenv("AIPDLC_TASK_OWNER"),
		Priority:    1,
		Status:      "running",
	}
	if acceptance := os.Getenv("AIPDLC_TASK_ACCEPTANCE"); acceptance != "" {
		task.Acceptance = splitLines(acceptance)
	}
	if raw := os.Getenv("AIPDLC_TASK_CRITERIA"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &task.Criteria); err != nil {
			task.Criteria = []types.AcceptanceCriterion{{ID: "invalid-pod-criteria", Required: true}}
		}
	}
	if checks := os.Getenv("AIPDLC_TASK_CHECKS"); checks != "" {
		task.Checks = splitLines(checks)
	}
	// The artifacts of the task travel with it, and the acceptance of
	// the task is checked by them.
	if artifacts := os.Getenv("AIPDLC_TASK_ARTIFACTS"); artifacts != "" {
		task.Artifacts = splitLines(artifacts)
	}
	return task
}

// splitLines splits a value that carries a list of lines.
func splitLines(value string) []string {
	var out []string
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

// runHistory prints what the finished runs taught the forecast.
func runHistory(args []string) int {
	flags := flag.NewFlagSet("history", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the history as JSON")
	flags.Parse(args)

	s := openStore()
	history, err := forecastHistory(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the history cannot be read: %v\n", err)
		return 1
	}
	if *asJSON {
		encoded, err := json.MarshalIndent(history, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	if len(history) == 0 {
		fmt.Println("the machine has no history yet")
		return 0
	}
	for _, entry := range history {
		labels := strings.Join(entry.Labels, ",")
		if labels == "" {
			labels = "-"
		}
		fmt.Printf("%-10s %-12s %-20s %s\n", entry.TaskRef, humanDuration(entry.Seconds), labels, entry.ExecutedAt)
	}
	return 0
}

// runChecklist prints the checklist of the machine.
func runChecklist(args []string) int {
	flags := flag.NewFlagSet("checklist", flag.ExitOnError)
	name := flags.String("name", "default", "the checklist to show")
	flags.Parse(args)

	s := openStore()
	checklist, err := s.Checklist(*name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the checklist cannot be read: %v\n", err)
		return 1
	}
	fmt.Printf("%s (version %d)\n", checklist.Name, checklist.Version)
	for _, item := range checklist.Items {
		fmt.Printf("  - %s\n", item)
	}
	return 0
}

// runRules prints the rules of the machine.
func runRules(args []string) int {
	flags := flag.NewFlagSet("rules", flag.ExitOnError)
	flags.Parse(args)

	s := openStore()
	rules, err := s.Rules()
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the rules cannot be read: %v\n", err)
		return 1
	}
	for _, rule := range rules {
		fmt.Printf("%-10s %s\n", rule.ID, rule.Text)
	}
	return 0
}

// humanDuration says how long a time is, in the words of a person.
func humanDuration(seconds int) string {
	if seconds <= 0 {
		return "0s"
	}
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm %ds", minutes, seconds%60)
	}
	hours := minutes / 60
	return fmt.Sprintf("%dh %dm", hours, minutes%60)
}

// unusedGuard keeps the imports that the commands of the future use.
var _ = exec.Command
var _ = filepath.Join
var _ = time.Now

// printPlanExplained says why every task is where it is.
//
// The order of the work is read out of the tasks every time it is asked
// for, and the person of the machine changes the priority at any
// moment. The person has to be able to see why the order is the order
// it is: the priority is the order, the walls are the waits, and the
// forecast is what the history of the machine says.
//
// A plan that cannot be explained is a plan that cannot be trusted.
func printPlanExplained(plan planner.Plan) {
	fmt.Println("The plan of the work:")

	if len(plan.Positions) == 0 {
		fmt.Println("  there is no work")
		return
	}

	for i, position := range plan.Positions {
		task := position.Task

		wall := "no wall"
		if len(position.WaitingFor) > 0 {
			wall = "waits for " + strings.Join(position.WaitingFor, ", ")
		}

		if len(position.InvalidDependencies) > 0 {
			wall = "missing dependency " + strings.Join(position.InvalidDependencies, ", ")
		}
		forecast := "the machine has no history of this kind of work"
		if position.Known {
			forecast = fmt.Sprintf("the machine expects %dm %ds of it",
				position.Forecast/60, position.Forecast%60)
			if position.ForecastHigh > position.ForecastLow {
				forecast += fmt.Sprintf(" (the history spreads from %dm %ds to %dm %ds)",
					position.ForecastLow/60, position.ForecastLow%60,
					position.ForecastHigh/60, position.ForecastHigh%60)
			}
		}

		fmt.Printf("%d. %-10s priority %-4d %s\n", i+1, task.ID, task.Priority, task.Title)
		fmt.Printf("   order:  the priority is %d, and the smaller the number the earlier the task\n", task.Priority)
		fmt.Printf("   wall:   %s\n", wall)
		fmt.Printf("   time:   %s\n", forecast)
		if task.Owner != "" {
			fmt.Printf("   owner:  %s\n", task.Owner)
		}
	}

	if len(plan.Cycles) > 0 {
		fmt.Println()
		fmt.Println("The work waits for itself — the walls of these tasks form a circle:")
		for _, cycle := range plan.Cycles {
			fmt.Printf("  %s\n", strings.Join(cycle, " -> "))
		}
	}
}

// taskFromCluster reads a task out of the cluster.
//
// The task of the cluster is a resource of the cluster, and the resource
// holds the same fields as the contract of the task: the title, the
// acceptance and the checks. The translation is the same one the
// tracker of the issues needs — the shape of the system and the shape
// of the contract are the same thing.
func taskFromCluster(id string) (*types.Task, error) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	if _, err := os.Stat(kubectl); err != nil {
		if found, lookErr := exec.LookPath("kubectl"); lookErr == nil {
			kubectl = found
		} else {
			return nil, fmt.Errorf("there is no kubectl on this machine")
		}
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	args := []string{"get", "task", id, "-n", namespace, "-o", "json"}
	command := exec.Command(kubectl, args...)
	output, err := command.Output()
	if err != nil {
		return nil, err
	}

	var resource struct {
		Spec struct {
			Title       string                      `json:"title"`
			Description string                      `json:"description"`
			Acceptance  []string                    `json:"acceptance"`
			Criteria    []types.AcceptanceCriterion `json:"criteria"`
			Checks      []string                    `json:"checks"`
			Owner       string                      `json:"owner"`
			Priority    int                         `json:"priority"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(output, &resource); err != nil {
		return nil, err
	}

	return &types.Task{
		ID:          id,
		Title:       resource.Spec.Title,
		Description: resource.Spec.Description,
		Acceptance:  resource.Spec.Acceptance,
		Criteria:    resource.Spec.Criteria,
		Checks:      resource.Spec.Checks,
		Owner:       resource.Spec.Owner,
		Priority:    resource.Spec.Priority,
		Status:      "running",
	}, nil
}

// tasksFromCluster reads the work of the cluster.
//
// The tasks of the cluster are the tasks of the contract, and the
// cluster holds them as resources. The translation is the same one that
// the verification of the task of the cluster needs.
func tasksFromCluster() ([]types.Task, error) {
	words, err := kubectlCommand()
	if err != nil {
		return nil, err
	}

	namespace := os.Getenv("AIPDLC_NAMESPACE")
	if namespace == "" {
		namespace = "aipdlc"
	}

	return readClusterTasks(words, os.Getenv("AIPDLC_KIND_CONTEXT"), namespace)
}

func readClusterTasks(words []string, kubeContext, namespace string) ([]types.Task, error) {
	output, err := clusterList(words, kubeContext, namespace, "tasks")
	if err != nil {
		return nil, err
	}

	var list struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Title       string                      `json:"title"`
				Description string                      `json:"description"`
				Acceptance  []string                    `json:"acceptance"`
				Criteria    []types.AcceptanceCriterion `json:"criteria"`
				Checks      []string                    `json:"checks"`
				Owner       string                      `json:"owner"`
				Priority    int                         `json:"priority"`
				Executor    string                      `json:"executor"`
				Labels      []string                    `json:"labels"`
				Artifacts   []string                    `json:"artifacts"`
				DependsOn   []string                    `json:"dependsOn"`
				Command     []string                    `json:"command"`
			} `json:"spec"`
			Status struct {
				Phase      string `json:"phase"`
				StartedAt  string `json:"startedAt"`
				FinishedAt string `json:"finishedAt"`
				Forecast   int    `json:"forecastSeconds"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(output, &list); err != nil {
		return nil, err
	}

	var tasks []types.Task
	for _, item := range list.Items {
		// The name of the task is the name that the machine gave it.
		//
		// The name of the resource of the cluster is written in lower
		// case, and the task of the machine is not: the label of the
		// task of the cluster carries the name that the machine gave
		// it, and the task is one task in both places.
		id := item.Metadata.Name
		if fromLabel := item.Metadata.Labels["aipdlc/task"]; fromLabel != "" {
			id = fromLabel
		}

		tasks = append(tasks, types.Task{
			ID:          id,
			Title:       item.Spec.Title,
			Description: item.Spec.Description,
			Acceptance:  item.Spec.Acceptance,
			Criteria:    item.Spec.Criteria,
			Checks:      item.Spec.Checks,
			Owner:       item.Spec.Owner,
			Priority:    item.Spec.Priority,
			Status:      item.Status.Phase,
			// The words, the artifacts and the walls of the task of the
			// cluster are the words, the artifacts and the walls of the
			// task of the machine: the plan of the machine reads them,
			// and the forecast of the machine learns from them.
			Labels:     item.Spec.Labels,
			Artifacts:  item.Spec.Artifacts,
			DependsOn:  item.Spec.DependsOn,
			Command:    item.Spec.Command,
			Executor:   item.Spec.Executor,
			Forecast:   item.Status.Forecast,
			StartedAt:  item.Status.StartedAt,
			FinishedAt: item.Status.FinishedAt,
		})
	}
	return tasks, nil
}

// artifactsThatExist says which of the artifacts are really there.
//
// The task promises the files that it leaves behind, and the run says
// which of them are there. A promised file that is not there is not an
// artifact of the run: the run did not leave it.
func artifactsThatExist(root string, artifacts []string) []string {
	var out []string
	for _, artifact := range artifacts {
		path := filepath.Join(root, artifact)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		out = append(out, artifact)
	}
	return out
}

// missingArtifacts says which of the artifacts are not there.
func missingArtifacts(root string, artifacts []string) []string {
	var missing []string
	for _, artifact := range artifacts {
		path := filepath.Join(root, artifact)
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, artifact)
		}
	}
	return missing
}

// mergeTasks joins the work of the machine and the work of the cluster.
//
// The task of the cluster that the machine already has is the same task:
// the machine holds what the task is, the cluster holds what came of the
// work, and the list of the work holds the task once. A task that is
// counted twice is a task that the plan counts twice.
func mergeTasks(machine, cluster []types.Task) []types.Task {
	if len(cluster) == 0 {
		return machine
	}

	known := map[string]bool{}
	for _, task := range machine {
		known[task.ID] = true
	}

	out := machine
	for _, task := range cluster {
		if known[task.ID] {
			continue
		}
		known[task.ID] = true
		out = append(out, task)
	}
	return out
}

// openStoreAt opens the store of the tree.
//
// The store of the machine is opened where the person stands, and the
// store of a tree is opened by the name of that tree: the tools of the
// machine and their tests must look at the tree they were told about.
func openStoreAt(root string) (*store.Store, error) {
	return store.New(root)
}
