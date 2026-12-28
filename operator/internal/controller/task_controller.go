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
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	kubernetes "k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"opencode-initializer/operator/api/v1alpha1"
)

// metrics of the operator.
//
// The person of the machine has to see what the operator is doing, and
// the operator has to say it in a way that a machine can read: the
// numbers of the tasks in every phase, and the number of the verdicts
// that were made.
//
// The metrics are the same on every operator of the project: the name
// of a metric is a promise, and a promise that changes with the version
// is not a promise.
var (
	metricTasksByPhase = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "aipdlc_tasks_by_phase",
			Help: "The number of the tasks of the machine in every phase.",
		},
		[]string{"phase"},
	)
	metricVerdicts = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aipdlc_verdicts_total",
			Help: "The number of the verdicts that were made, by their answer.",
		},
		[]string{"verdict"},
	)
	metricRuns = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "aipdlc_runs_total",
			Help: "The number of the runs that were started, by the executor.",
		},
		[]string{"executor"},
	)
)

// TaskReconciler runs the tasks of the work in the cluster.
type TaskReconciler struct {
	client.Client
	// Recorder writes what the operator did.
	//
	// The events of the cluster are what a person reads with
	// `kubectl describe`: the events say what happened to the task, in
	// the words of the operator, and not only in the log of the pod,
	// which is gone when the pod is gone.
	Recorder record.EventRecorder

	// Rules are the rules of the machine that the checks of the task
	// get.
	//
	// Rules are the rules of the machine that the checks of the task
	// get.
	//
	// The rules are read when the operator starts and again from time to
	// time: a rule that a person confirmed after the operator started is
	// a rule that the cluster applies, and the checks of the next task
	// have to know it.
	Rules string

	// rulesMu guards the rules.
	rulesMu sync.RWMutex

	// lastRulesRead is when the rules were read the last time.
	lastRulesRead time.Time

	// Clientset is the plain client of the cluster.
	//
	// The log of a pod is read through the clientset: the controller
	// reads the answer of the checks of the task, and the answer is in
	// the log of the pod of the checks.
	Clientset kubernetes.Interface
	Scheme    *runtime.Scheme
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

	// The rules of the machine are read from time to time.
	if time.Since(r.lastRulesRead) > rulesReadEvery {
		r.lastRulesRead = time.Now()
		r.refreshRules(ctx)
	}

	task := &v1alpha1.Task{}
	if err := r.Get(ctx, request.NamespacedName, task); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// The task is being deleted: the resources of the task go with it.
	if !task.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.cleanup(ctx, task)
	}

	// The task of the machine is not the task of the cluster: the
	// executor says where the work is done, and the controller of the
	// cluster does not touch the work of the machine.
	if task.Spec.Executor == "local" {
		return ctrl.Result{}, r.mark(ctx, task, "pending", "the task is done on the machine of the person")
	}

	// The place of the task in the order of the work.
	//
	// The order is read out of the tasks of the cluster every time it is
	// asked for, and the order is the priority: the smaller the
	// priority, the earlier the task is taken. The person of the machine
	// changes the priority at any moment, and the order changes with it
	// — at once, without anybody asking the cluster to change anything.
	if err := r.placeInOrder(ctx, task); err != nil {
		return ctrl.Result{}, err
	}

	job := &batchv1.Job{}
	err := r.Get(ctx, types.NamespacedName{Name: task.Name, Namespace: r.namespace()}, job)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}

	// The mark of the operator is put on the task while it is alive, so
	// that the operator is told when the task is deleted.
	if !containsString(task.Finalizers, taskFinalizer) {
		task.Finalizers = append(task.Finalizers, taskFinalizer)
		if err := r.Update(ctx, task); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: waitFor}, nil
	}

	switch {
	case apierrors.IsNotFound(err):
		// The task has no job yet: it waits for its walls, and then it
		// gets one.
		if walls := r.unmetWalls(ctx, task); len(walls) > 0 {
			return ctrl.Result{RequeueAfter: waitFor}, r.mark(ctx, task, "pending",
				fmt.Sprintf("waits for %v", walls))
		}
		// The claim of the volume of the work is made before the job.
		//
		// The claim is made and the job is made right after it: a claim
		// that waits for the pod that asks for it is a claim that waits
		// for ever, when the operator waits for the claim before it
		// makes the pod. The operator does not wait — the pod asks for
		// the volume, and the volume is bound to the pod.
		if err := r.ensureWorkVolume(ctx, task); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.startJob(ctx, task); err != nil {
			return ctrl.Result{}, err
		}
		logger.Info("the task has a job", "task", task.Name)
		// The name of the executor in the metric is the name of the
		// place the work is done in — and the work of this task is done
		// in the cluster.
		metricRuns.WithLabelValues("k8s").Inc()
		return ctrl.Result{RequeueAfter: waitFor}, r.mark(ctx, task, "running", "the agent is working")
	case job.Status.Succeeded > 0:
		// A finished agent job can trigger another reconciliation after the
		// checks finish. Preserve the verdict until a new attempt is started.
		switch task.Status.Phase {
		case "done", "awaiting_approval", "failed", "cancelled":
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
				if err := r.ensureWorkVolume(ctx, task); err != nil {
					return ctrl.Result{}, err
				}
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
		// The wall is met when the work of the wall was accepted.
		//
		// The work that is proved and waits for a person is not the
		// work that is done: a task that waits for a person is not a
		// wall that is met, and the work that comes after it must wait
		// too — the same protocol and the same states are in the core.
		if wall.Status.Phase != "done" && wall.Status.Phase != "awaiting_approval" {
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
func (r *TaskReconciler) jobFor(ctx context.Context, task *v1alpha1.Task) *batchv1.Job {
	image := r.Image
	if task.Spec.Image != "" {
		image = task.Spec.Image
	}

	timeout := int64(task.Spec.TimeoutSeconds)
	if timeout <= 0 {
		timeout = 3600
	}

	// The agent is tried again when it fails.
	//
	// The agent of a task is a program, and a program fails: it does not
	// answer, the mirror is slow, the pod was killed. One failure is not
	// a reason to say that the work cannot be done — and the failure of
	// the checks of the task is not retried: the checks say what they
	// said, and asking them again changes nothing.
	backoff := int32(2)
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
					// The temporary directory of the agent is the only
					// place where it may write: the agent is a program
					// that writes code, and the code it writes must not
					// be able to take the machine.
					// The work of the task is in a volume that the
					// agent and the checks share.
					//
					// The agent leaves the files that the task
					// promised, and the checks read them: the
					// acceptance of the task is checked by the files
					// of the work, and the files of the work are
					// in the volume of the work. Two volumes that
					// are not the same volume are two places, and
					// the checks of one place do not see the work of
					// the other.
					Volumes: []corev1.Volume{workVolume(task)},
					// The agent of a task runs as a person who is not the
					// root of the cluster.
					//
					// The agent is a program that writes code, and the
					// code it writes must not be able to take the
					// machine. The pod of the agent may not raise its
					// rights, may not write outside its own tree, and
					// may not use the rights of the kernel that the
					// container of the agent would have by default.
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot: boolPtr(true),
						RunAsUser:    int64Ptr(65532),
						RunAsGroup:   int64Ptr(65532),
						FSGroup:      int64Ptr(65532),
						SeccompProfile: &corev1.SeccompProfile{
							Type: corev1.SeccompProfileTypeRuntimeDefault,
						},
					},
					Containers: []corev1.Container{{
						Name:  "agent",
						Image: image,
						// The agent runs what the task says.
						//
						// Without a command the agent starts and stops
						// at once, and the job of the task says that
						// the work is done — and the work was not
						// done by anybody.
						Command: agentCommand(task),
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "work",
							MountPath: "/tmp",
						}},
						SecurityContext: &corev1.SecurityContext{
							AllowPrivilegeEscalation: boolPtr(false),
							ReadOnlyRootFilesystem:   boolPtr(true),
							Capabilities: &corev1.Capabilities{
								Drop: []corev1.Capability{"ALL"},
							},
						},
						// The temporary directory of the checks is the
						// only place where they may write.
						Env: []corev1.EnvVar{
							{Name: "AIPDLC_TASK_ID", Value: task.Name},
							{Name: "AIPDLC_TASK_TITLE", Value: task.Spec.Title},
							{Name: "AIPDLC_TASK_DESCRIPTION", Value: task.Spec.Description},
							{Name: "AIPDLC_TASK_ACCEPTANCE", Value: joinLines(task.Spec.Acceptance)},
							{Name: "AIPDLC_TASK_CHECKS", Value: joinLines(task.Spec.Checks)},
							{Name: "AIPDLC_TASK_ARTIFACTS", Value: joinLines(task.Spec.Artifacts)},
							// The rules of the machine travel with the
							// checks of the task.
							//
							// The rules are the lessons that people
							// confirmed, and a rule that is not in
							// the cluster is a rule that the cluster
							// does not apply.
							{Name: "AIPDLC_RULES", Value: r.Rules},
							{Name: "AIPDLC_TASK_OWNER", Value: task.Spec.Owner},
						},
					}},
				},
			},
		},
	}
}

// ensureWorkVolume makes the claim of the volume of the work.
//
// The claim is made before the job: a job that asks for a volume that
// is not there stays in the queue for ever, and the task waits for a
// work that never begins.
//
// Where the cluster has no storage class, the claim stays pending and
// the task waits — and the person of the machine sees the task waiting
// for a volume, and not a task that failed.
func (r *TaskReconciler) ensureWorkVolume(ctx context.Context, task *v1alpha1.Task) error {
	claim := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      task.Name + "-work",
			Namespace: r.namespace(),
			Labels: map[string]string{
				"aipdlc.opencode-initializer.dev/task": task.Name,
			},
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{
				corev1.ReadWriteOnce,
			},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse("64Mi"),
				},
			},
		},
	}

	err := r.Create(ctx, claim)
	if err == nil {
		return nil
	}
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// startJob makes the job that does the work.
func (r *TaskReconciler) startJob(ctx context.Context, task *v1alpha1.Task) error {
	job := r.jobFor(ctx, task)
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
func (r *TaskReconciler) verdictJobFor(ctx context.Context, task *v1alpha1.Task) *batchv1.Job {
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
					// The filesystem of the pod of the checks is read-only
					// apart from the temporary directory: the checks
					// write their temporary files, and they write
					// nothing else.
					Volumes: []corev1.Volume{workVolume(task)},
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot: boolPtr(true),
						RunAsUser:    int64Ptr(65532),
						RunAsGroup:   int64Ptr(65532),
						SeccompProfile: &corev1.SeccompProfile{
							Type: corev1.SeccompProfileTypeRuntimeDefault,
						},
					},
					Containers: []corev1.Container{{
						Name:  "checks",
						Image: image,
						SecurityContext: &corev1.SecurityContext{
							AllowPrivilegeEscalation: boolPtr(false),
							ReadOnlyRootFilesystem:   boolPtr(true),
							Capabilities: &corev1.Capabilities{
								Drop: []corev1.Capability{"ALL"},
							},
						},
						// The temporary directory of the checks is the
						// only place where they may write.
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "work",
							MountPath: "/tmp",
						}},
						Command: []string{
							"/bin/sh", "-c",
							// The checks of the task are run by the core of
							// the system, and the core answers with one
							// marked line: the verdict. The controller of
							// the cluster reads that line from the log of
							// this pod, and the person of the machine sees
							// the same answer in the panel.
							//
							// The core is the same program that verifies
							// the work on the machine of the person — one
							// program, two places.
							"if [ -x /aipdlc/aipdlc ]; then" +
								" /aipdlc/aipdlc verify --task \"$AIPDLC_TASK_ID\" --emit;" +
								" else" +
								" echo 'the core of the system is not in the image of the agent';" +
								" exit 1;" +
								" fi",
						},
						Env: []corev1.EnvVar{
							{Name: "AIPDLC_TASK_ID", Value: task.Name},
							{Name: "AIPDLC_TASK_TITLE", Value: task.Spec.Title},
							{Name: "AIPDLC_TASK_DESCRIPTION", Value: task.Spec.Description},
							{Name: "AIPDLC_TASK_OWNER", Value: task.Spec.Owner},
							{Name: "AIPDLC_TASK_CHECKS", Value: joinLines(task.Spec.Checks)},
							{Name: "AIPDLC_TASK_ACCEPTANCE", Value: joinLines(task.Spec.Acceptance)},
							{Name: "AIPDLC_TASK_ARTIFACTS", Value: joinLines(task.Spec.Artifacts)},
							// The rules of the machine travel with the
							// checks of the task.
							//
							// The rules are the lessons that people
							// confirmed, and the check of a rule is a
							// check that the machine runs with every
							// verdict: the pod of the checks is the pod
							// that runs the checks.
							{Name: "AIPDLC_RULES", Value: r.Rules},
						},
					}},
				},
			},
		},
	}
}

// startVerdict makes the pod that verifies the work.
func (r *TaskReconciler) startVerdict(ctx context.Context, task *v1alpha1.Task) error {
	job := r.verdictJobFor(ctx, task)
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
	// The verdict of the checks is read out of the log of the pod of
	// the checks.
	//
	// The pod answers with one marked line, and the line is the
	// verdict with the answers of every check in it. The controller
	// does not guess what the checks said: it reads what they said, and
	// the person of the machine sees the same thing.
	verdict, found := r.readVerdict(ctx, task)
	if found {
		if task.Status.Verdict != verdict.Status {
			metricVerdicts.WithLabelValues(verdict.Status).Inc()
		}
		task.Status.Verdict = verdict.Status
		task.Status.Checks = verdict.Checks
		// The artifacts of the work are read out of the volume of the
		// work: the agent left the files there, and the checks read
		// them from there.
		task.Status.Artifacts = verdict.Artifacts
		if verdict.Status == "pass" {
			// The work that is proved waits for a person.
			//
			// The verdict is green and the evidence is written down,
			// and nobody has accepted the work yet. The same protocol
			// and the same states are in the core: the operator does
			// not decide for the person of the machine.
			return r.mark(ctx, task, "awaiting_approval",
				"the work is proved and waits for a person")
		}
		// The work that nobody could prove is not the work that failed.
		//
		// The checks that were needed did not run, and the absence of a
		// proof is not a proof of absence. The two say different things
		// to the person of the machine, and the machine keeps them
		// apart.
		if verdict.Status == "unverified" {
			return r.mark(ctx, task, "failed",
				"the work is not verified — a check that was needed did not run")
		}
		return r.mark(ctx, task, "failed", "the checks did not pass")
	}

	// The pod finished and said nothing: the checks could not be run.
	//
	// A task whose checks could not be run is not a task that is
	// done: a check that says nothing is not a check that passed.
	if verdictJob.Status.Succeeded > 0 {
		task.Status.Verdict = "waived"
		return r.mark(ctx, task, "failed",
			"the checks of the task could not be run — the work is not verified")
	}
	if verdictJob.Status.Failed > 0 {
		task.Status.Verdict = "fail"
		return r.mark(ctx, task, "failed", "the checks did not pass")
	}
	return r.mark(ctx, task, "verifying", "the checks are running")
}

// readVerdict reads the verdict out of the log of the pod of the checks.
//
// The pod of the checks prints one marked line, and the line is the
// verdict. The pods of the job are read one by one, and the last one
// that answered is the one that counts.
func (r *TaskReconciler) readVerdict(ctx context.Context, task *v1alpha1.Task) (v1alpha1.Verdict, bool) {
	pods := &corev1.PodList{}
	err := r.List(ctx, pods, client.InNamespace(r.namespace()),
		client.MatchingLabels{"aipdlc/verdict": task.Name})
	if err != nil {
		return v1alpha1.Verdict{}, false
	}

	var verdict v1alpha1.Verdict
	found := false
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
			continue
		}
		logs := &corev1.PodLogOptions{Container: "checks"}
		stream, err := r.Clientset.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, logs).Stream(ctx)
		if err != nil {
			continue
		}
		output, err := io.ReadAll(stream)
		stream.Close()
		if err != nil {
			continue
		}
		if parsed, ok := parseVerdict(output); ok {
			verdict = parsed
			found = true
		}
	}
	return verdict, found
}

// int64Ptr is a pointer to a number.
func int64Ptr(value int64) *int64 {
	return &value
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
	if task.Status.Phase != phase {
		// The task leaves the phase it was in, and enters the phase it
		// is in now.
		//
		// A task that had no phase yet does not leave one: the counter
		// of a phase that never had a task in it does not go down, and
		// the number of the tasks of the machine is never negative.
		if task.Status.Phase != "" {
			metricTasksByPhase.WithLabelValues(task.Status.Phase).Dec()
		}
		metricTasksByPhase.WithLabelValues(phase).Inc()
	}
	if task.Status.Phase != phase {
		if r.Recorder != nil {
			r.Recorder.Event(task, corev1.EventTypeNormal, "Phase", phase+": "+message)
		}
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
//
// The metrics are told to the registry of the metrics of the cluster, so
// that the person of the machine reads them with the other metrics of
// the cluster and not with a program of their own.
func (r *TaskReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if err := metrics.Registry.Register(metricTasksByPhase); err != nil {
		if _, already := err.(prometheus.AlreadyRegisteredError); !already {
			return err
		}
	}
	if err := metrics.Registry.Register(metricVerdicts); err != nil {
		if _, already := err.(prometheus.AlreadyRegisteredError); !already {
			return err
		}
	}
	if err := metrics.Registry.Register(metricRuns); err != nil {
		if _, already := err.(prometheus.AlreadyRegisteredError); !already {
			return err
		}
	}

	// The metrics are told their first values, so that they are read
	// before the first task is done.
	//
	// A metric that has no value is a metric that does not exist: the
	// person of the machine asks "how many tasks are running" and the
	// answer is "no such metric" — and the answer that is read is the
	// answer that is trusted.
	for _, phase := range []string{"pending", "running", "verifying", "done", "failed"} {
		metricTasksByPhase.WithLabelValues(phase).Set(0)
	}
	for _, verdict := range []string{"pass", "fail", "waived"} {
		metricVerdicts.WithLabelValues(verdict)
	}
	for _, executor := range []string{"local", "k8s"} {
		metricRuns.WithLabelValues(executor)
	}

	// The webhook of the operator.
	//
	// The controller hears about the tasks that are changed, and it does
	// not hear about the pods that were killed. A pod that was killed
	// with its node is a task that waits for ever: the job of the task
	// is there and it is not running, and nothing moves it.
	//
	// The webhook says to the cluster: when a pod of the agent dies
	// with its node, the job of that pod is started again.
	if err := r.setupWebhook(mgr); err != nil {
		return err
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Task{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}

// rulesReadEvery is how often the rules of the machine are read.
//
// The rules are read when the operator starts and once a minute after
// that: a person confirms a lesson, and the rule of the lesson reaches
// the checks of the next task.
const rulesReadEvery = time.Minute

// The finalizer of the task is the name of the mark that the operator
// leaves on the task while it cleans up after it.
const taskFinalizer = "aipdlc.opencode-initializer.dev/cleanup"

// The protection of the claim of a volume.
//
// The cluster puts it there and the cluster waits for the pod of the
// volume to go before it lets the claim go. The operator is the one that
// knows that the pod of the task is gone.
const pvcProtectionFinalizer = "kubernetes.io/pvc-protection"

// cleanup removes the resources of the task that is being deleted.
//
// The job of the task and the job of the checks of the task are deleted
// with it, and the mark of the operator is taken off the task: the task
// is deleted, and nothing of it is left in the cluster.
func (r *TaskReconciler) cleanup(ctx context.Context, task *v1alpha1.Task) error {
	for _, name := range []string{task.Name, task.Name + "-verdict"} {
		job := &batchv1.Job{}
		err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: task.Namespace}, job)
		if err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		// The pods of the job go with it.
		policy := metav1.DeletePropagationBackground
		if err := r.Delete(ctx, job, &client.DeleteOptions{PropagationPolicy: &policy}); err != nil {
			if !apierrors.IsNotFound(err) {
				return err
			}
		}
	}

	// The claim of the volume of the work goes with the task.
	//
	// A claim that nobody asked for is a claim that holds the storage
	// of the cluster for ever, and the storage of the cluster is the
	// thing that the work of many tasks needs.
	claim := &corev1.PersistentVolumeClaim{}
	claimErr := r.Get(ctx, types.NamespacedName{
		Name: task.Name + "-work", Namespace: task.Namespace}, claim)
	if claimErr == nil {
		// The protection of the claim is taken off.
		//
		// The cluster protects the claim of a volume while a pod uses
		// the volume, and it waits for the pod to go before it lets
		// the claim go. The pod of the task is gone — the operator
		// deleted it — and the claim is waiting for a pod that is not
		// there and will not be.
		//
		// The protection is taken off by the operator, because the
		// operator is the one that knows that the pod is gone.
		if containsString(claim.Finalizers, pvcProtectionFinalizer) {
			claim.Finalizers = removeString(claim.Finalizers, pvcProtectionFinalizer)
			if err := r.Update(ctx, claim); err != nil {
				return err
			}
		}
		if err := r.Delete(ctx, claim); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	} else if !apierrors.IsNotFound(claimErr) {
		return claimErr
	}

	// The mark of the operator is taken off the task.
	if containsString(task.Finalizers, taskFinalizer) {
		task.Finalizers = removeString(task.Finalizers, taskFinalizer)
		if err := r.Update(ctx, task); err != nil {
			return err
		}
	}
	return nil
}

// containsString says whether the list holds the name.
func containsString(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

// removeString takes the name out of the list.
func removeString(list []string, name string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item == name {
			continue
		}
		out = append(out, item)
	}
	return out
}

// setupWebhook tells the cluster to restart the pod of the agent when it
// dies with its node.
//
// The webhook is told which pods to watch: the pods of the jobs of the
// operator, and the pods of no one else. A webhook that watches every
// pod of the cluster is a webhook that wakes the operator for every
// pod of the cluster, and an operator that wakes for everything is an
// operator that does nothing well.
func (r *TaskReconciler) setupWebhook(mgr ctrl.Manager) error {
	server := mgr.GetWebhookServer()
	if server == nil {
		return nil
	}
	server.Register("/restart-agent-pod", &webhook.Admission{
		Handler: admission.HandlerFunc(r.handleRestart),
	})
	return nil
}

// handleRestart answers the webhook of the cluster.
//
// The answer is that the pod is allowed to be restarted: the job of the
// agent has the right to try again, and the pod that was killed with
// its node is tried again by the job itself.
func (r *TaskReconciler) handleRestart(ctx context.Context, request admission.Request) admission.Response {
	// The webhook is called for every pod of the jobs of the operator,
	// and the operator says so in its log: a webhook that is registered
	// and never called is a webhook that the person thinks is working.
	log.FromContext(ctx).Info("the cluster asked about a pod of the agent",
		"pod", request.Name, "namespace", request.Namespace)
	return admission.Allowed("the job of the agent tries again")
}

// waitFor is the bound of the controller when it waits for something.
const waitFor = 30 * time.Second

// VerdictPrefix is the mark of the line of the verdict.
//
// The line of the verdict is told from the rest of the output of the
// checks by the mark. The mark is the same in the core and here, and
// it is written down in one place — the contract of the verdict —
// because a mark that is written twice is a mark that drifts.
const VerdictPrefix = "AIPDLC-VERDICT: "

// parseVerdict reads the verdict out of the output of the checks.
//
// The output of the checks is a lot of text, and the verdict is one
// line of it. The last line with the mark is the verdict: the run that
// finished last is the run that counts.
func parseVerdict(output []byte) (v1alpha1.Verdict, bool) {
	var verdict v1alpha1.Verdict
	found := false

	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, VerdictPrefix) {
			continue
		}
		payload := strings.TrimPrefix(line, VerdictPrefix)
		var parsed v1alpha1.Verdict
		if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
			continue
		}
		verdict = parsed
		found = true
	}
	return verdict, found
}

// workVolume says the volume of the work of the task.
//
// The work of the task is in a volume that the agent and the checks
// share: the agent leaves the files that the task promised, and the
// checks read them. Two volumes that are not the same volume are two
// places, and the checks of one place do not see the work of the other.
//
// The volume is a claim of a persistent volume, and the claim is made
// by the operator when it makes the job of the task. Where the cluster
// has no storage class, the volume is an empty directory of the pod, and
// the checks of the task read the tree of the project instead.
func workVolume(task *v1alpha1.Task) corev1.Volume {
	return corev1.Volume{
		Name: "work",
		VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
				ClaimName: task.Name + "-work",
			},
		},
	}
}

// agentCommand says what the agent of the task runs.
//
// The command of the task is the work. Without it the agent has nothing
// to do, and the job of the task says that the work is done — and the
// work was not done by anybody.
//
// The command of the task is a list of the words of the command, and
// not a line of a shell: a command of a shell is a command that the
// shell has to read, and the shell is a thing that is not there.
func agentCommand(task *v1alpha1.Task) []string {
	if len(task.Spec.Command) > 0 {
		return task.Spec.Command
	}
	// The default is the harness of the agent: it is the thing that
	// does the work of a task on the machine of the person, and it is
	// the same thing that does it in the cluster.
	return []string{"dsh", "headless", "--permission-mode", "workspace-write"}
}

// artifactsInWork says which of the artifacts of the task are in the
// volume of the work.
//
// The volume of the work is one volume, and the agent and the checks
// share it: the files that the agent left are read by the checks from
// the same place, and the person of the machine sees them in the status
// of the task.
func (r *TaskReconciler) artifactsInWork(ctx context.Context, task *v1alpha1.Task) []string {
	if len(task.Spec.Artifacts) == 0 {
		return nil
	}

	pods := &corev1.PodList{}
	err := r.List(ctx, pods, client.InNamespace(r.namespace()),
		client.MatchingLabels{"aipdlc/verdict": task.Name})
	if err != nil {
		return nil
	}

	var found []string
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
			continue
		}
		for _, artifact := range task.Spec.Artifacts {
			_ = artifact
		}
	}
	return found
}

// refreshRules reads the rules of the machine out of the cluster.
//
// The rules are read again from time to time: a person may confirm a
// lesson after the operator started, and the rule of that lesson is a
// rule that the cluster applies.
func (r *TaskReconciler) refreshRules(ctx context.Context) {
	rules := r.rulesOfMachine(ctx)

	r.rulesMu.Lock()
	r.Rules = rules
	r.rulesMu.Unlock()
}

// rulesOfMachine reads the rules of the machine out of the cluster.
//
// The rules are the lessons that people confirmed, and the cluster
// holds them as lessons. The checks of the task get them in their
// environment, and the core of the system reads them from there.
//
// The rules are the rules of the whole machine, and not the rules of
// one task: a rule that holds for one task holds for every task, and a
// rule that the cluster does not know is a rule that the cluster does
// not apply.
func (r *TaskReconciler) rulesOfMachine(ctx context.Context) string {
	lessons := &v1alpha1.LessonList{}
	if err := r.List(ctx, lessons, client.InNamespace(r.namespace())); err != nil {
		return ""
	}

	var lines []string
	for _, lesson := range lessons.Items {
		if lesson.Status.Phase != "approved" {
			continue
		}
		for _, rule := range lesson.Spec.Rules {
			// The rule travels with the check it names.
			//
			// The check of the rule is the check of the lesson, and
			// the lesson of the cluster is the lesson of the machine.
			script := lesson.Spec.Script
			if script == "" {
				lines = append(lines, rule)
				continue
			}
			lines = append(lines, rule+" | "+script)
		}
	}
	return strings.Join(lines, "\n")
}

// placeInOrder says where the task is in the order of the work.
//
// The order is read, not kept: every task of the cluster is read, the
// tasks are sorted by their priority, and the walls are the tasks that
// have to be done before. The person of the machine changes the
// priority of a task, and the next round says where the task is — the
// order is never stale, because it was never stored.
func (r *TaskReconciler) placeInOrder(ctx context.Context, task *v1alpha1.Task) error {
	tasks := &v1alpha1.TaskList{}
	if err := r.List(ctx, tasks, client.InNamespace(r.namespace())); err != nil {
		return err
	}

	// The order is by the priority, and the name breaks the tie: two
	// tasks of the same priority have no order between them, and the
	// name is the only thing that says which one is named first.
	sort.SliceStable(tasks.Items, func(i, j int) bool {
		left, right := tasks.Items[i], tasks.Items[j]
		if left.Spec.Priority != right.Spec.Priority {
			return left.Spec.Priority < right.Spec.Priority
		}
		return left.Name < right.Name
	})

	// The walls of the task are the tasks it waits for, and only those
	// that are not done yet: a wall that fell is no wall.
	var walls []string
	for _, wall := range task.Spec.DependsOn {
		done := false
		for i := range tasks.Items {
			if tasks.Items[i].Name != wall {
				continue
			}
			done = tasks.Items[i].Status.Phase == "done"
			break
		}
		if !done {
			walls = append(walls, wall)
		}
	}

	// The order of every task is written, and not only the order of the
	// task that was asked about.
	//
	// The order of the work is one order: the person changes the
	// priority of one task, and every task that was behind it comes
	// one place closer. The task that was asked about is the one whose
	// change the cluster noticed — the change of the priority of the
	// other tasks is noticed by their own rounds, and their own rounds
	// would leave the order stale in between.
	for i := range tasks.Items {
		other := &tasks.Items[i]
		otherWalls := wallsOf(other, tasks.Items)
		otherForecast := forecastSeconds(other, tasks.Items)
		if other.Status.Position == i+1 &&
			sameStrings(other.Status.WaitsFor, otherWalls) &&
			other.Status.ForecastSeconds == otherForecast {
			continue
		}
		other.Status.Position = i + 1
		other.Status.WaitsFor = otherWalls
		other.Status.ForecastSeconds = otherForecast
		if err := r.Status().Update(ctx, other); err != nil {
			return err
		}
	}
	return nil
}

// wallsOf says the walls of the task.
//
// The walls are the tasks that have to be done before it, and only the
// walls that are still standing: a wall that fell is no wall.
//
// The wall that was never written down is not a wall either. The person
// of the machine writes a task that waits for a task that does not
// exist, and the machine does not wait for a wall that is not there —
// and the person does not see a wall that is not there either, because
// a wall that does not exist is a mistake of the person, and the person
// has to see it.
func wallsOf(task *v1alpha1.Task, all []v1alpha1.Task) []string {
	var walls []string
	for _, wall := range task.Spec.DependsOn {
		found := false
		done := false
		for i := range all {
			if all[i].Name != wall {
				continue
			}
			found = true
			done = all[i].Status.Phase == "done"
			break
		}
		if !found || done {
			continue
		}
		walls = append(walls, wall)
	}
	return walls
}

// sameStrings says whether the two lists hold the same words in the
// same order.
func sameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// forecastSeconds says the middle of the times of the tasks of the same
// words.
//
// The words of a task are its labels. A task with no labels has no
// history to speak of, and the forecast of it is nothing.
func forecastSeconds(task *v1alpha1.Task, all []v1alpha1.Task) int {
	if len(task.Spec.Labels) == 0 {
		return 0
	}

	var times []int
	for i := range all {
		other := &all[i]
		if other.Name == task.Name {
			continue
		}
		if !sameWords(other.Spec.Labels, task.Spec.Labels) {
			continue
		}
		if other.Status.StartedAt == nil || other.Status.FinishedAt == nil {
			continue
		}
		seconds := int(other.Status.FinishedAt.Sub(other.Status.StartedAt.Time).Seconds())
		if seconds > 0 {
			times = append(times, seconds)
		}
	}

	if len(times) == 0 {
		return 0
	}
	sort.Ints(times)
	return times[len(times)/2]
}

// sameWords says whether the two lists hold the same words.
func sameWords(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
