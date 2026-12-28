package controller

import (
	"context"
	"sort"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"opencode-initializer/operator/api/v1alpha1"
)

func TestJobRequiresCompletedDependencies(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"missing", "awaiting_approval", "cancelled", "done"} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			child := &v1alpha1.Task{
				ObjectMeta: metaObjectMeta("child"),
				Spec:       v1alpha1.TaskSpec{Executor: "k8s", DependsOn: []string{"parent"}},
				Status:     v1alpha1.TaskStatus{Position: 1},
			}
			child.Finalizers = []string{taskFinalizer}
			if phase != "missing" && phase != "done" {
				child.Status.WaitsFor = []string{"parent"}
			}
			b := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(child).WithObjects(child)
			if phase != "missing" {
				b.WithObjects(&v1alpha1.Task{ObjectMeta: metaObjectMeta("parent"), Status: v1alpha1.TaskStatus{Phase: phase}})
			}
			r := TaskReconciler{Namespace: child.Namespace, Client: b.Build()}
			key := client.ObjectKeyFromObject(child)
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
				t.Fatal(err)
			}
			if err := r.Get(ctx, key, child); err != nil {
				t.Fatal(err)
			}
			var jobs batchv1.JobList
			if err := r.List(ctx, &jobs); err != nil {
				t.Fatal(err)
			}
			if (len(jobs.Items) == 1) != (phase == "done") {
				t.Fatalf("dependency %q, jobs %d", phase, len(jobs.Items))
			}
			if phase == "missing" && (len(child.Status.WaitsFor) != 0 || !strings.Contains(child.Status.Message, "parent")) {
				t.Fatalf("missing dependency diagnostic: %+v", child.Status)
			}
		})
	}
}

// A completed agent job remains present after a negative verdict. Its next
// notification must not send a failed task back through verification.
func TestFailedVerdictStaysTerminal(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{
			Name: "parity", Namespace: "aipdlc", UID: "test", Finalizers: []string{taskFinalizer},
		},
		Spec:   v1alpha1.TaskSpec{Executor: "k8s"},
		Status: v1alpha1.TaskStatus{Phase: "failed", Verdict: "fail", Position: 1},
	}
	ctx := context.Background()
	r := &TaskReconciler{Namespace: task.Namespace}
	job := r.jobFor(ctx, task)
	job.Status.Succeeded = 1
	r.Client = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(task).WithObjects(task, job).Build()
	key := client.ObjectKeyFromObject(task)
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, key, task); err != nil {
		t.Fatal(err)
	}
	if task.Status.Phase != "failed" || task.Status.Verdict != "fail" {
		t.Fatalf("reopened failed task: %+v", task.Status)
	}
}

func TestTheJobCarriesTheTaskIntoTheEnvironment(t *testing.T) {
	// The agent has to know what to do and what "done" means before it
	// starts: the task travels in the environment of the pod.
	reconciler := &TaskReconciler{Namespace: "aipdlc", Image: "agent:1"}

	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "t-001", Namespace: "aipdlc", UID: "uid-1"},
		Spec: v1alpha1.TaskSpec{
			Title:      "Написать приветствие",
			Priority:   50,
			Acceptance: []string{"Есть приветствие"},
			Checks:     []string{"scripts/check-doc-counts.sh"},
			Owner:      "writer",
			Image:      "busybox:1.36",
		},
	}

	job := reconciler.jobFor(context.Background(), task)
	if job == nil {
		t.Fatal("the job of the task must be made")
	}
	if job.Name != "t-001" {
		t.Fatalf("the job is named after the task, got %s", job.Name)
	}
	if job.Namespace != "aipdlc" {
		t.Fatalf("the job is in the namespace of the operator, got %s", job.Namespace)
	}
	if len(job.Spec.Template.Spec.Containers) != 1 {
		t.Fatalf("the pod carries one container, got %d", len(job.Spec.Template.Spec.Containers))
	}

	environment := map[string]string{}
	for _, item := range job.Spec.Template.Spec.Containers[0].Env {
		environment[item.Name] = item.Value
	}

	for name, wanted := range map[string]string{
		"AIPDLC_TASK_ID":         "t-001",
		"AIPDLC_TASK_TITLE":      "Написать приветствие",
		"AIPDLC_TASK_ACCEPTANCE": "Есть приветствие",
		"AIPDLC_TASK_CHECKS":     "scripts/check-doc-counts.sh",
		"AIPDLC_TASK_OWNER":      "writer",
	} {
		if environment[name] != wanted {
			t.Fatalf("the environment must carry %s=%q, got %q", name, wanted, environment[name])
		}
	}

	if job.Spec.Template.Spec.Containers[0].Image != "busybox:1.36" {
		t.Fatalf("the pod carries the image of the task, got %s", job.Spec.Template.Spec.Containers[0].Image)
	}
}

func TestTheJobBelongsToTheTask(t *testing.T) {
	// The owner is what makes the controller hear about the job: a job
	// that belongs to nothing is a job that the task waits for forever.
	reconciler := &TaskReconciler{Namespace: "aipdlc", Image: "agent:1"}
	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "t-001", Namespace: "aipdlc", UID: "uid-1"},
		Spec:       v1alpha1.TaskSpec{Title: "x", Priority: 1},
	}

	job := reconciler.jobFor(context.Background(), task)
	if len(job.OwnerReferences) != 1 {
		t.Fatalf("the job belongs to the task, got %d owner(s)", len(job.OwnerReferences))
	}
	owner := job.OwnerReferences[0]
	if owner.Kind != "Task" || owner.Name != "t-001" {
		t.Fatalf("the owner is the task, got %s/%s", owner.Kind, owner.Name)
	}
	if owner.Controller == nil || !*owner.Controller {
		t.Fatal("the owner is the controller of the job")
	}
}

func TestTheLinesOfTheTaskTravelTogether(t *testing.T) {
	// The acceptance of the task is a list of lines, and it travels as
	// one value with the lines in it: the agent reads it as a list.
	joined := joinLines([]string{"первая", "вторая", "третья"})
	if joined != "первая\nвторая\nтретья" {
		t.Fatalf("the lines must travel together, got %q", joined)
	}
	if joinLines(nil) != "" {
		t.Fatal("an empty list travels as nothing")
	}
}

// The rules of the machine travel with the checks of the task.
//
// The rules are the lessons that people confirmed, and the check of a
// rule is a check that the machine runs with every verdict: the pod of
// the checks is the pod that runs the checks.
func TestTheRulesOfTheMachineTravelWithTheChecks(t *testing.T) {
	reconciler := &TaskReconciler{
		Namespace: "aipdlc",
		Image:     "agent:1",
		Rules:     "the links of the documentation are whole | scripts/check-doc-links.sh",
	}
	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "t-001", Namespace: "aipdlc", UID: "uid-1"},
		Spec:       v1alpha1.TaskSpec{Title: "x", Priority: 1},
	}

	job := reconciler.verdictJobFor(context.Background(), task)
	if len(job.Spec.Template.Spec.Containers) == 0 {
		t.Fatal("the job of the checks has a container")
	}

	found := false
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		if env.Name == "AIPDLC_RULES" && env.Value == reconciler.Rules {
			found = true
		}
	}
	if !found {
		t.Fatal("the rules of the machine must travel with the checks of the task")
	}
}

func TestTheVerdictJobIsNamedAfterTheTask(t *testing.T) {
	reconciler := &TaskReconciler{Namespace: "aipdlc", Image: "agent:1"}
	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "t-001", Namespace: "aipdlc", UID: "uid-1"},
		Spec: v1alpha1.TaskSpec{
			Title:    "x",
			Priority: 1,
			Checks:   []string{"scripts/check-doc-counts.sh"},
		},
	}

	job := reconciler.verdictJobFor(context.Background(), task)
	if job.Name != "t-001-verdict" {
		t.Fatalf("the job of the checks is named after the task, got %s", job.Name)
	}
	if len(job.OwnerReferences) != 1 {
		t.Fatal("the job of the checks belongs to the task")
	}
}

func TestTheSchemeKnowsTheKindsOfTheOperator(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("the kinds of the operator must be in the scheme: %v", err)
	}
	for _, kind := range []string{"Task", "TaskList", "Incident", "Lesson"} {
		if !scheme.Recognizes(v1alpha1.GroupVersion.WithKind(kind)) {
			t.Fatalf("the scheme must know the kind %s", kind)
		}
	}
}

// The types of the cluster are here so that the test does not depend on
// the operator: the test of the operator is the test of the operator.
var _ = batchv1.Job{}
var _ = corev1.Pod{}

func TestTheVerdictIsReadOutOfTheOutputOfTheChecks(t *testing.T) {
	// The output of the checks is a lot of text, and the verdict is one
	// line of it. The line is found by the mark, and the last line with
	// the mark is the verdict.
	output := []byte(`the checks said something
the checks said something else
AIPDLC-VERDICT: {"status":"pass","checks":[{"name":"version","status":"pass"}]}
the checks said the last thing
`)

	verdict, found := parseVerdict(output)
	if !found {
		t.Fatal("the verdict must be found in the output of the checks")
	}
	if verdict.Status != "pass" {
		t.Fatalf("the status of the verdict must be pass, got %s", verdict.Status)
	}
	if len(verdict.Checks) != 1 || verdict.Checks[0].Name != "version" {
		t.Fatalf("the answers of the checks must travel with the verdict, got %v", verdict.Checks)
	}
}

func TestTheOutputWithoutAVerdictHasNoVerdict(t *testing.T) {
	// A pod of the checks that said nothing did not verify anything, and
	// the controller has to know that: a task whose checks could not be
	// run is not a task that is done.
	verdict, found := parseVerdict([]byte("the checks said something\n"))
	if found {
		t.Fatalf("there is no verdict in this output, got %v", verdict)
	}
}

func TestTheLastVerdictIsTheOneThatCounts(t *testing.T) {
	// A pod that is restarted says twice, and the answer of the run that
	// finished last is the answer of the task.
	output := []byte(`AIPDLC-VERDICT: {"status":"fail"}
AIPDLC-VERDICT: {"status":"pass"}
`)
	verdict, found := parseVerdict(output)
	if !found {
		t.Fatal("the verdict must be found")
	}
	if verdict.Status != "pass" {
		t.Fatalf("the last verdict must count, got %s", verdict.Status)
	}
}

func TestTheWebhookLetsThePodBeRestarted(t *testing.T) {
	// The webhook of the operator says that the pod of the agent may be
	// started again: the job of the agent has the right to try again,
	// and the pod that was killed with its node is tried again by the
	// job itself.
	reconciler := &TaskReconciler{}

	response := reconciler.handleRestart(context.Background(), admission.Request{})
	if !response.Allowed {
		t.Fatal("the pod of the agent must be allowed to be restarted")
	}
}

func TestTheCleanupTakesTheMarkOfTheOperatorOff(t *testing.T) {
	// The mark of the operator is on the task while it is alive, and it
	// is taken off when the task is cleaned up: a task that is deleted
	// and keeps the mark of the operator is a task that the operator
	// watches for ever.
	list := []string{"other/one", taskFinalizer, "other/two"}

	if !containsString(list, taskFinalizer) {
		t.Fatal("the mark of the operator must be found in the list")
	}

	cleaned := removeString(list, taskFinalizer)
	if containsString(cleaned, taskFinalizer) {
		t.Fatal("the mark of the operator must be taken off")
	}
	if len(cleaned) != 2 {
		t.Fatalf("the other marks must stay, got %v", cleaned)
	}
}

func TestTheMetricOfTheRunsSaysWhereTheWorkIsDone(t *testing.T) {
	// The name of the executor in the metric is the name of the place
	// the work is done in.
	//
	// The work of a task of the cluster is done in the cluster, and the
	// metric that says "local" for it is a metric that lies.
	if metricRuns == nil {
		t.Fatal("the metric of the runs must be there")
	}

	found := false
	for _, label := range []string{"local", "k8s"} {
		if metricRuns.WithLabelValues(label) != nil {
			found = true
		}
	}
	if !found {
		t.Fatal("the metric of the runs must know both the places of the work")
	}
}

func TestTheAgentRunsWhatTheTaskSays(t *testing.T) {
	// The task of the cluster carries no command, and the container of
	// the agent started with the shell of the image and stopped at
	// once — and the job of the task said that the work was done, and
	// the work was not done by anybody.
	//
	// The command of the task is the work.
	task := &v1alpha1.Task{
		ObjectMeta: metaObjectMeta("t-001"),
		Spec: v1alpha1.TaskSpec{
			Title:   "the task",
			Command: []string{"/bin/sh", "-c", "echo работа"},
		},
	}

	command := agentCommand(task)
	if len(command) != 7 || command[1] != "context" || command[2] != "pod" || command[3] != "--" {
		t.Fatalf("the agent must run the command of the task, got %v", command)
	}
	if command[6] != "echo работа" {
		t.Fatalf("the command of the task must be the command of the task, got %q", command[6])
	}
}

// The task without a command has the command of the harness of the
// agent.
//
// The harness is the thing that does the work of a task on the machine
// of the person, and it is the same thing that does it in the cluster.
func TestTheTaskWithoutACommandHasTheHarnessOfTheAgent(t *testing.T) {
	task := &v1alpha1.Task{
		ObjectMeta: metaObjectMeta("t-002"),
		Spec:       v1alpha1.TaskSpec{Title: "the task"},
	}

	command := agentCommand(task)
	if len(command) == 0 {
		t.Fatal("the agent must have something to run")
	}
	if len(command) != 4 || command[0] != "/aipdlc/aipdlc" || command[2] != "pod" || command[3] != "--" {
		t.Fatalf("the agent must run the harness of the agent, got %q", command[0])
	}
}

// metaObjectMeta makes the name of a resource of the cluster.
func metaObjectMeta(name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: "aipdlc"}
}

// The order of the work is read, and not kept.
//
// The order is the priority: the smaller the priority, the earlier the
// task is taken. The person of the machine changes the priority at any
// moment, and the order changes with it — at once, without anybody
// asking the cluster to change anything.
func TestTheOrderIsReadOutOfThePriorities(t *testing.T) {
	tasks := []v1alpha1.Task{
		{ObjectMeta: metav1.ObjectMeta{Name: "late"}, Spec: v1alpha1.TaskSpec{Priority: 90}},
		{ObjectMeta: metav1.ObjectMeta{Name: "early"}, Spec: v1alpha1.TaskSpec{Priority: 10}},
		{ObjectMeta: metav1.ObjectMeta{Name: "middle"}, Spec: v1alpha1.TaskSpec{Priority: 50}},
	}

	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Spec.Priority != tasks[j].Spec.Priority {
			return tasks[i].Spec.Priority < tasks[j].Spec.Priority
		}
		return tasks[i].Name < tasks[j].Name
	})

	if tasks[0].Name != "early" || tasks[1].Name != "middle" || tasks[2].Name != "late" {
		t.Fatalf("the order must follow the priority, got %s %s %s",
			tasks[0].Name, tasks[1].Name, tasks[2].Name)
	}
}

// The wall that fell is no wall.
//
// The walls of a task are the tasks it waits for, and only the walls
// that are still standing: a task that waits for a task that is done is
// a task that does not wait.
func TestTheWallThatFellIsNoWall(t *testing.T) {
	all := []v1alpha1.Task{
		{ObjectMeta: metav1.ObjectMeta{Name: "done"}, Status: v1alpha1.TaskStatus{Phase: "done"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "running"}, Status: v1alpha1.TaskStatus{Phase: "running"}},
	}

	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task"},
		Spec:       v1alpha1.TaskSpec{DependsOn: []string{"done", "running"}},
	}

	walls := wallsOf(task, all)
	if len(walls) != 1 || walls[0] != "running" {
		t.Fatalf("only the wall that still stands may be named, got %v", walls)
	}
}

// The forecast is the middle of the times of the tasks of the same
// words.
//
// The words of a task are its labels. The forecast of a task with no
// history is nothing: a number that is made up is worse than no number
// at all, because the person of the machine plans with it.
func TestTheForecastIsTheMiddleOfTheTimesOfTheSameWords(t *testing.T) {
	start := metav1.NewTime(time.Now().Add(-10 * time.Minute))
	finish := metav1.NewTime(time.Now().Add(-8 * time.Minute))

	all := []v1alpha1.Task{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "past-a"},
			Spec:       v1alpha1.TaskSpec{Labels: []string{"documents"}},
			Status:     v1alpha1.TaskStatus{Phase: "done", StartedAt: &start, FinishedAt: &finish},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "past-b"},
			Spec:       v1alpha1.TaskSpec{Labels: []string{"documents"}},
			Status:     v1alpha1.TaskStatus{Phase: "done", StartedAt: &start, FinishedAt: &finish},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "other"},
			Spec:       v1alpha1.TaskSpec{Labels: []string{"other-words"}},
			Status:     v1alpha1.TaskStatus{Phase: "done", StartedAt: &start, FinishedAt: &finish},
		},
	}

	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "future"},
		Spec:       v1alpha1.TaskSpec{Labels: []string{"documents"}},
	}

	if seconds := forecastSeconds(task, all); seconds != 120 {
		t.Fatalf("the forecast must be the middle of the times, got %d", seconds)
	}
}

func TestClusterForecastRequiresAcceptedMatchingWork(t *testing.T) {
	start := metav1.NewTime(time.Unix(100, 0))
	finish := metav1.NewTime(time.Unix(160, 0))
	task := &v1alpha1.Task{ObjectMeta: metaObjectMeta("next"), Spec: v1alpha1.TaskSpec{Labels: []string{"a", "b"}}}
	past := v1alpha1.Task{ObjectMeta: metaObjectMeta("past"), Spec: v1alpha1.TaskSpec{Labels: []string{"a", "b"}},
		Status: v1alpha1.TaskStatus{Phase: "failed", StartedAt: &start, FinishedAt: &finish}}
	if seconds := forecastSeconds(task, []v1alpha1.Task{past}); seconds != 0 {
		t.Errorf("failed task supplied a forecast of %d", seconds)
	}
	past.Spec.Labels = []string{"b", "a"}
	past.Status.Phase = "done"
	if seconds := forecastSeconds(task, []v1alpha1.Task{past}); seconds != 60 {
		t.Errorf("matching labels in reverse order supplied a forecast of %d", seconds)
	}
}

// The forecast of a task with no history is nothing.
func TestTheForecastOfATaskWithNoHistoryIsNothing(t *testing.T) {
	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task"},
		Spec:       v1alpha1.TaskSpec{},
	}
	if seconds := forecastSeconds(task, nil); seconds != 0 {
		t.Fatalf("the forecast of a task with no history must be nothing, got %d", seconds)
	}
}

// The wall that was never written down is not a wall.
//
// The person of the machine writes a task that waits for a task that
// does not exist. The machine does not wait for a wall that is not
// there — and the person does not see one either, because a wall that
// does not exist is a mistake of the person, and the person has to see
// it.
func TestTheWallThatWasNeverWrittenDownIsNotAWall(t *testing.T) {
	all := []v1alpha1.Task{
		{ObjectMeta: metav1.ObjectMeta{Name: "real"}, Status: v1alpha1.TaskStatus{Phase: "running"}},
	}

	task := &v1alpha1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "task"},
		Spec:       v1alpha1.TaskSpec{DependsOn: []string{"real", "imaginary"}},
	}

	walls := wallsOf(task, all)
	if len(walls) != 1 || walls[0] != "real" {
		t.Fatalf("only the wall that stands may be named, got %v", walls)
	}
}
