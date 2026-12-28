package controller

import (
	"context"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"opencode-initializer/operator/api/v1alpha1"
)

func learningController(t *testing.T, objects ...client.Object) *TaskReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&v1alpha1.Task{}, &v1alpha1.Lesson{}).Build()
	return &TaskReconciler{Client: c, Namespace: "aipdlc"}
}

func TestReconcileReordersReadyTasksBeforeBlockedWork(t *testing.T) {
	ctx := context.Background()
	first := &v1alpha1.Task{ObjectMeta: metaObjectMeta("first"), Spec: v1alpha1.TaskSpec{Executor: "local", Priority: 10}}
	second := &v1alpha1.Task{ObjectMeta: metaObjectMeta("second"), Spec: v1alpha1.TaskSpec{Executor: "local", Priority: 20}}
	child := &v1alpha1.Task{ObjectMeta: metaObjectMeta("child"), Spec: v1alpha1.TaskSpec{Priority: 1, DependsOn: []string{"first"}}}
	absent := &v1alpha1.Task{ObjectMeta: metaObjectMeta("absent"), Spec: v1alpha1.TaskSpec{Priority: 2, DependsOn: []string{"missing"}}}
	r := learningController(t, first, second, child, absent)
	check := func(order ...*v1alpha1.Task) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(second)}); err != nil {
			t.Fatal(err)
		}
		for i, task := range order {
			if err := r.Get(ctx, client.ObjectKeyFromObject(task), task); err != nil {
				t.Fatal(err)
			}
			if task.Status.Position != i+1 {
				t.Errorf("%s at %d, want %d", task.Name, task.Status.Position, i+1)
			}
		}
		if !sameStrings(child.Status.WaitsFor, []string{"first"}) {
			t.Errorf("blocked task lost its prerequisite: %v", child.Status)
		}
	}
	check(first, second, child, absent)
	second.Spec.Priority = 3
	if err := r.Update(ctx, second); err != nil {
		t.Fatal(err)
	}
	check(second, first, child, absent)
}

func TestJobsReadLatestConfirmedLesson(t *testing.T) {
	ctx := context.Background()
	lesson := &v1alpha1.Lesson{
		ObjectMeta: metaObjectMeta("training"),
		Spec:       v1alpha1.LessonSpec{IncidentRef: "INC-1", Rules: []string{"require exact answer"}, Script: "scripts/check-answer.sh"},
		Status:     v1alpha1.LessonStatus{Phase: "candidate"},
	}
	r := learningController(t, lesson, &v1alpha1.Incident{ObjectMeta: metaObjectMeta("inc-1")})
	check := func(name, expected string) {
		t.Helper()
		task := &v1alpha1.Task{ObjectMeta: metaObjectMeta(name)}
		if err := r.startJob(ctx, task); err != nil {
			t.Fatal(err)
		}
		if err := r.startVerdict(ctx, task); err != nil {
			t.Fatal(err)
		}
		for _, suffix := range []string{"", "-verdict"} {
			var job batchv1.Job
			if err := r.Get(ctx, client.ObjectKey{Namespace: r.Namespace, Name: name + suffix}, &job); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, env := range job.Spec.Template.Spec.Containers[0].Env {
				if env.Name == "AIPDLC_RULES" {
					got = append(got, env.Value)
				}
			}
			if len(got) != 1 || got[0] != expected {
				t.Errorf("job %s has rules %q, want %q", job.Name, got, expected)
			}
		}
	}
	check("candidate", "")
	now := metav1.Now()
	lesson.Status = v1alpha1.LessonStatus{Phase: "approved", ApprovedBy: "fixture-reviewer", ApprovedAt: &now}
	if err := r.Status().Update(ctx, lesson); err != nil {
		t.Fatal(err)
	}
	check("confirmed", "require exact answer | scripts/check-answer.sh")
	lesson.Status.Phase = "rejected"
	if err := r.Status().Update(ctx, lesson); err != nil {
		t.Fatal(err)
	}
	check("revoked", "")
}

func TestIncompleteApprovalsCannotStartJobs(t *testing.T) {
	now := metav1.Now()
	for _, invalid := range []string{"reviewer", "time", "incident", "delimiter"} {
		t.Run(invalid, func(t *testing.T) {
			lesson := &v1alpha1.Lesson{
				ObjectMeta: metaObjectMeta("training"),
				Spec:       v1alpha1.LessonSpec{IncidentRef: "inc-1", Rules: []string{"require exact answer"}, Script: "scripts/check-answer.sh"},
				Status:     v1alpha1.LessonStatus{Phase: "approved", ApprovedBy: "fixture-reviewer", ApprovedAt: &now},
			}
			switch invalid {
			case "reviewer":
				lesson.Status.ApprovedBy = " "
			case "time":
				lesson.Status.ApprovedAt = nil
			case "incident":
				lesson.Spec.IncidentRef = "missing"
			case "delimiter":
				lesson.Spec.Rules = []string{"manual | scripts/other.sh"}
			}
			r := learningController(t, lesson, &v1alpha1.Incident{ObjectMeta: metaObjectMeta("inc-1")})
			task := &v1alpha1.Task{ObjectMeta: metaObjectMeta("test")}
			if err := r.startJob(context.Background(), task); err == nil {
				t.Fatal("started an agent with incomplete or ambiguous lesson evidence")
			}
			if err := r.startVerdict(context.Background(), task); err == nil {
				t.Fatal("started checks with incomplete or ambiguous lesson evidence")
			}
		})
	}
}

func TestManualLessonDoesNotBlockAnUnrelatedCheck(t *testing.T) {
	now := metav1.Now()
	lesson := &v1alpha1.Lesson{
		ObjectMeta: metaObjectMeta("manual"),
		Spec:       v1alpha1.LessonSpec{IncidentRef: "INC-1", Script: "scripts/check-answer.sh"},
		Status:     v1alpha1.LessonStatus{Phase: "approved", ApprovedBy: "fixture-reviewer", ApprovedAt: &now},
	}
	r := learningController(t, lesson, &v1alpha1.Incident{ObjectMeta: metaObjectMeta("inc-1")})
	task := &v1alpha1.Task{ObjectMeta: metaObjectMeta("test")}
	if err := r.startVerdict(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	var job batchv1.Job
	if err := r.Get(context.Background(), client.ObjectKey{Namespace: r.Namespace, Name: "test-verdict"}, &job); err != nil {
		t.Fatal(err)
	}
	for _, env := range job.Spec.Template.Spec.Containers[0].Env {
		if env.Name == "AIPDLC_RULES" && env.Value != "" {
			t.Fatal("a script without a rule became an automated check")
		}
	}
}

func TestReplanningDoesNotReopenFinishedLocalWork(t *testing.T) {
	for _, phase := range []string{"done", "cancelled"} {
		parent := &v1alpha1.Task{
			ObjectMeta: metaObjectMeta("parent"), Spec: v1alpha1.TaskSpec{Executor: "local", Priority: 1},
			Status: v1alpha1.TaskStatus{Phase: phase},
		}
		r := learningController(t, parent)
		key := client.ObjectKeyFromObject(parent)
		if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
		if err := r.Get(context.Background(), key, parent); err != nil {
			t.Fatal(err)
		}
		if parent.Status.Phase != phase {
			t.Errorf("replanning replaced %s with %s", phase, parent.Status.Phase)
		}
	}
}
