// Package controller holds the controllers of the operator.
//
// The operator of the machine is the executor of the cluster. It does
// one thing: it takes the tasks that the person of the machine writes
// down and it runs them — each task in a pod of its own, with the
// agent that the task names.
//
// The controller does not know how to do the work. It knows how to make
// a pod that does the work, and it knows how to say what came of it.
// The work itself is done by the same core of the system that does it
// on the machine of the person: the protocol of the run is the same in
// both places, and the lessons of the machine are the same lessons.
package controller

import (
	"context"
	"fmt"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"opencode-initializer/operator/api/v1alpha1"
)

// TaskReconciler runs the tasks of the work in the cluster.
type TaskReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// Namespace is where the pods of the agent are made.
	Namespace string
	// Image is the image of the agent that does the tasks.
	Image string
}

// Reconcile brings one task to where it should be.
//
// The task is one of four things: it waits for its walls, it runs, it is
// verified, or it is done. The controller decides which of them the
// task is in by looking at the task and at the job of the task — and it
// never decides twice: the job of the task is the memory of what
// happened to it.
func (r *TaskReconciler) Reconcile(ctx context.Context, request ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	task := &v1alpha1.Task{}
	if err := r.Get(ctx, request.NamespacedName, task); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// The task of the machine is not the task of the cluster: the
	// executor says where the work is done, and the controller of the
	// cluster does not touch the work of the machine.
	if task.Spec.Executor == "local" {
		return ctrl.Result{}, r.mark(ctx, task, "pending", "the task is done on the machine of the person")
	}

	job := &batchv1.Job{}
	err := r.Get(ctx, types.NamespacedName{Name: task.Name, Namespace: r.namespace()}, job)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}

	switch {
	case apierrors.IsNotFound(err):
		// The task has no job yet: it waits for its walls, and then it
		// gets one.
		if walls := r.unmetWalls(ctx, task); len(walls) > 0 {
			return ctrl.Result{RequeueAfter: waitFor}, r.mark(ctx, task, "pending",
				fmt.Sprintf("waits for %v", walls))
		}
		if err := r.startJob(ctx, task); err != nil {
			return ctrl.Result{}, err
		}
		logger.Info("the task has a job", "task", task.Name)
		return ctrl.Result{RequeueAfter: waitFor}, r.mark(ctx, task, "running", "the agent is working")
	case job.Status.Succeeded > 0:
		if task.Status.Phase == "done" {
			return ctrl.Result{}, nil
		}
		if task.Status.Phase == "verifying" {
			// The work is done and the checks have to be run. The
			// checks of the task are run in a pod of their own: the
			// verdict is made by the checks and by the machine, and
			// not by the model that did the work.
			//
			// The verdict is read from the job of the checks, and
			// not from a flag of the task: the flag says that the
			// checks have started, and the job says what they said.
			verdictJob := &batchv1.Job{}
			verdictErr := r.Get(ctx, types.NamespacedName{
				Name: task.Name + "-verdict", Namespace: r.namespace()}, verdictJob)
			if apierrors.IsNotFound(verdictErr) {
				if err := r.startVerdict(ctx, task); err != nil {
					return ctrl.Result{}, err
				}
				return ctrl.Result{RequeueAfter: waitFor}, nil
			}
			if verdictErr != nil {
				return ctrl.Result{}, verdictErr
			}
			if verdictJob.Status.Succeeded == 0 && verdictJob.Status.Failed == 0 {
				return ctrl.Result{RequeueAfter: waitFor}, r.mark(ctx, task, "verifying", "the checks are running")
			}
			return ctrl.Result{RequeueAfter: waitFor}, r.finishTask(ctx, task)
		}
		return ctrl.Result{}, r.mark(ctx, task, "verifying", "the work is being verified")

	case job.Status.Failed > 0:
		return ctrl.Result{}, r.mark(ctx, task, "failed", "the agent did not finish the work")
	default:
		return ctrl.Result{}, nil
	}
}

// unmetWalls names the tasks that have to be done before this one.
//
// The wall of a task is a task that is not done yet. A wall that does
// not exist is not a wall: the person of the machine writes a task that
// waits for a task that was never written down, and the controller does
// not wait for a wall that is not there.
func (r *TaskReconciler) unmetWalls(ctx context.Context, task *v1alpha1.Task) []string {
	var unmet []string
	for _, name := range task.Spec.DependsOn {
		wall := &v1alpha1.Task{}
		if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: task.Namespace}, wall); err != nil {
			continue
		}
		if wall.Status.Phase != "done" {
			unmet = append(unmet, name)
		}
	}
	return unmet
}

// startJob makes the pod that does the work.
//
// The pod is the agent of the task, and it is told what to do by the
// task itself: the title, the description and the acceptance. The
// acceptance is in the environment of the pod, because the agent has to
// know what "done" means before it starts.
// jobFor makes the job that does the work.
//
// The pod is the agent of the task, and it is told what to do by the
// task itself: the title, the description and the acceptance. The
// acceptance is in the environment of the pod, because the agent has to
// know what "done" means before it starts.
func (r *TaskReconciler) jobFor(task *v1alpha1.Task) *batchv1.Job {
	image := r.Image
	if task.Spec.Image != "" {
		image = task.Spec.Image
	}

	timeout := int64(task.Spec.TimeoutSeconds)
	if timeout <= 0 {
		timeout = 3600
	}

	backoff := int32(0)
	labels := map[string]string{
		"app.kubernetes.io/managed-by": "aipdlc-operator",
		"aipdlc/task":                  task.Name,
	}

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      task.Name,
			Namespace: r.namespace(),
			Labels:    labels,
			// The job belongs to the task.
			//
			// The owner is what makes the controller watch the job: a
			// job that belongs to nothing is a job that the controller
			// does not hear about, and the task stays "running" after
			// the agent has finished.
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion:         v1alpha1.GroupVersion.String(),
				Kind:               "Task",
				Name:               task.Name,
				UID:                task.UID,
				Controller:         boolPtr(true),
				BlockOwnerDeletion: boolPtr(true),
			}},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoff,
			ActiveDeadlineSeconds: &timeout,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{{
						Name:  "agent",
						Image: image,
						Env: []corev1.EnvVar{
							{Name: "AIPDLC_TASK_ID", Value: task.Name},
							{Name: "AIPDLC_TASK_TITLE", Value: task.Spec.Title},
							{Name: "AIPDLC_TASK_DESCRIPTION", Value: task.Spec.Description},
							{Name: "AIPDLC_TASK_ACCEPTANCE", Value: joinLines(task.Spec.Acceptance)},
							{Name: "AIPDLC_TASK_CHECKS", Value: joinLines(task.Spec.Checks)},
							{Name: "AIPDLC_TASK_OWNER", Value: task.Spec.Owner},
						},
					}},
				},
			},
		},
	}
}

// startJob makes the job that does the work.
func (r *TaskReconciler) startJob(ctx context.Context, task *v1alpha1.Task) error {
	job := r.jobFor(task)
	if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// verdictJobFor makes the job that verifies the work.
//
// The checks of the task are run in a pod of their own, and the answer
// of the pod is the verdict. The pod writes the answer where the
// controller can read it, and the controller writes the verdict into
// the status of the task — so that the person of the machine sees one
// answer and not two.
func (r *TaskReconciler) verdictJobFor(task *v1alpha1.Task) *batchv1.Job {
	image := r.Image
	if task.Spec.Image != "" {
		image = task.Spec.Image
	}

	labels := map[string]string{
		"app.kubernetes.io/managed-by": "aipdlc-operator",
		"aipdlc/verdict":               task.Name,
	}

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      task.Name + "-verdict",
			Namespace: r.namespace(),
			Labels:    labels,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion:         v1alpha1.GroupVersion.String(),
				Kind:               "Task",
				Name:               task.Name,
				UID:                task.UID,
				Controller:         boolPtr(true),
				BlockOwnerDeletion: boolPtr(true),
			}},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: int32Ptr(0),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{{
						Name:  "checks",
						Image: image,
						Env: []corev1.EnvVar{
							{Name: "AIPDLC_TASK_ID", Value: task.Name},
							{Name: "AIPDLC_TASK_CHECKS", Value: joinLines(task.Spec.Checks)},
							{Name: "AIPDLC_TASK_ACCEPTANCE", Value: joinLines(task.Spec.Acceptance)},
						},
					}},
				},
			},
		},
	}
}

// startVerdict makes the pod that verifies the work.
func (r *TaskReconciler) startVerdict(ctx context.Context, task *v1alpha1.Task) error {
	job := r.verdictJobFor(task)
	if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// finishTask writes the verdict of the work into the status of the task.
//
// The verdict is the answer of the checks of the task, and the checks
// are run by the machine. A task whose checks could not be run is a
// task that is not done: a check that was skipped says nothing, and a
// task that says nothing is not a task that is done.
func (r *TaskReconciler) finishTask(ctx context.Context, task *v1alpha1.Task) error {
	verdictJob := &batchv1.Job{}
	err := r.Get(ctx, types.NamespacedName{Name: task.Name + "-verdict", Namespace: r.namespace()}, verdictJob)
	if err != nil {
		return r.mark(ctx, task, "verifying", "the checks are running")
	}
	if verdictJob.Status.Succeeded > 0 {
		task.Status.Verdict = "pass"
		return r.mark(ctx, task, "done", "the work is done and the checks are green")
	}
	if verdictJob.Status.Failed > 0 {
		task.Status.Verdict = "fail"
		return r.mark(ctx, task, "failed", "the checks did not pass")
	}
	return r.mark(ctx, task, "verifying", "the checks are running")
}

// int32Ptr is a pointer to a number.
func int32Ptr(value int32) *int32 {
	return &value
}

// mark writes what happened to the task into its status.
func (r *TaskReconciler) mark(ctx context.Context, task *v1alpha1.Task, phase, message string) error {
	if task.Status.Phase == phase && task.Status.Message == message {
		return nil
	}
	task.Status.Phase = phase
	task.Status.Message = message
	if phase == "running" && task.Status.StartedAt == nil {
		now := metav1.Now()
		task.Status.StartedAt = &now
	}
	if phase == "done" || phase == "failed" {
		now := metav1.Now()
		task.Status.FinishedAt = &now
	}
	return r.Status().Update(ctx, task)
}

// namespace is where the pods of the agent are made.
func (r *TaskReconciler) namespace() string {
	if r.Namespace != "" {
		return r.Namespace
	}
	return "default"
}

// boolPtr is a pointer to a truth.
func boolPtr(value bool) *bool {
	return &value
}

// joinLines puts a list of lines into one line, so that the answer of
// the agent and the words of the task travel in one environment
// variable.
func joinLines(items []string) string {
	out := ""
	for index, item := range items {
		if index > 0 {
			out += "\n"
		}
		out += item
	}
	return out
}

// SetupWithManager tells the controller what to watch.
func (r *TaskReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Task{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}

// waitFor is the bound of the controller when it waits for something.
const waitFor = 30 * time.Second
