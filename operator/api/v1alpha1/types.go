// Package v1alpha1 holds the shapes of the things the operator of the
// machine knows about.
//
// The shapes are the contracts of the project: the same task, the same
// run, the same artifact, the same verdict and the same lesson, in the
// cluster and on the machine. A task that was done on the machine and a
// task that is done in the cluster are the same task, and the person of
// the machine sees one list.
//
// The names of the shapes carry the version of the API: the first
// version of the operator is the first version of the contract.
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TaskSpec is what the person of the machine asks for.
//
// The priority is the order: the smaller the number, the earlier the
// task is taken. The controller re-plans the order when the priority
// changes, and the plan is written into the status of the task.
type TaskSpec struct {
	// Title is what the task is, in one line.
	Title string `json:"title"`

	// Description is the whole of the task, in the words of the person.
	Description string `json:"description,omitempty"`

	// Priority is the order of the task. The smaller the number, the
	// earlier the task is taken.
	Priority int `json:"priority"`

	// Owner is the agent that does the task.
	Owner string `json:"owner,omitempty"`

	// Artifacts are the files that the task leaves behind. The verifier
	// evaluates each required criterion separately.
	Artifacts []string `json:"artifacts,omitempty"`

	// Command is what the agent of the task runs.
	//
	// Without it the agent of the task starts and stops at once, and
	// the job of the task says that the work is done — and the work was
	// not done by anybody. The command is the work.
	Command []string `json:"command,omitempty"`

	// DependsOn names the tasks that have to be done before this one.
	DependsOn []string `json:"dependsOn,omitempty"`

	// Acceptance says what "done" means. The agent is told this before
	// it starts.
	Acceptance []string `json:"acceptance,omitempty"`

	// Checks are the verifications that guard the task.
	Checks []string `json:"checks,omitempty"`

	// Labels are the words that group the tasks. The forecast of the
	// task is built out of the history of the tasks of the same words.
	Labels []string `json:"labels,omitempty"`

	// Image is the image of the agent that does the task.
	Image string `json:"image,omitempty"`

	// Executor says where the task is done: local or k8s. A task that
	// says "local" is done on the machine of the person, and the
	// controller of the cluster does not touch it.
	Executor string `json:"executor,omitempty"`

	// TimeoutSeconds is the bound of the run.
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`

	// RequirementRef is the requirement the task carries.
	//
	// The task says how the work is done, and the requirement says why.
	// The same pair is in the core, and the operator speaks the same
	// protocol: one core, one set of contracts, one registry.
	RequirementRef string `json:"requirementRef,omitempty"`

	// Criteria are the conditions that say the work is done, each bound
	// to a check that can be run.
	//
	// The presence of a file is not the proof of a criterion, and a
	// criterion without a check is not met.
	Criteria []AcceptanceCriterion `json:"criteria,omitempty"`

	// Attempt is which attempt of the task this is.
	//
	// The second attempt of a task is not the first attempt again, and
	// the attempts of a task are told apart by this number.
	Attempt int `json:"attempt,omitempty"`

	// ApprovalRef is the decision of the person about the work.
	//
	// The task is not done until the person has accepted it, and the
	// operator does not decide it for them.
	ApprovalRef string `json:"approvalRef,omitempty"`

	// ChangedFiles are the files the work touched.
	//
	// The change of the work is written down with the attempt, and the
	// change is the evidence of the work.
	ChangedFiles []string `json:"changedFiles,omitempty"`

	// DiffDigest is the digest of the change the work made.
	DiffDigest string `json:"diffDigest,omitempty"`
}

// AcceptanceCriterion is one condition of the success of a task.
//
// The condition is bound to a check that can be run, and the check is
// what proves it: the presence of a file is not the proof of a criterion.
type AcceptanceCriterion struct {
	// ID is the identity of the criterion.
	ID string `json:"id"`

	// Text is the condition, in the words of the person.
	Text string `json:"text"`

	// Check is what proves the criterion: a script, a test, a query or
	// an evaluation.
	Check string `json:"check,omitempty"`

	// Expected is what the check must say for the criterion to be met.
	Expected string `json:"expected,omitempty"`

	// Required says whether the criterion must be met for the verdict of
	// the work to pass.
	Required bool `json:"required,omitempty"`

	// Status is the answer of the criterion.
	Status string `json:"status,omitempty"`

	// EvidenceRefs uses the same JSON name as the core task contract.
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
}

// TaskStatus is what happened to the task.
type TaskStatus struct {
	// Phase is where the task is: pending, running, verifying,
	// awaiting_approval, done, failed, cancelled.
	//
	// "awaiting_approval" is the state of the work that is proved and
	// waits for a person: the verdict is green, the evidence is written
	// down, and nobody has accepted it yet. It is not "done", and the
	// forecast of the machine does not count it.
	Phase string `json:"phase,omitempty"`

	// RunRef is the run that does the task.
	RunRef string `json:"runRef,omitempty"`

	// Artifacts are what the run left behind.
	Artifacts []string `json:"artifacts,omitempty"`

	// Verdict says whether the work is good enough.
	Verdict string `json:"verdict,omitempty"`

	// Checks are the answers of the verifications.
	Checks []CheckResult `json:"checks,omitempty"`

	// ForecastSeconds is what the history says the task takes.
	ForecastSeconds int `json:"forecastSeconds,omitempty"`

	// Position is where the task is in the order of the work.
	//
	// The order is read out of the tasks every time it is asked for, and
	// the order is the priority: the smaller the priority, the earlier
	// the task is taken. The person of the machine changes the priority
	// and the order changes with it, at once.
	Position int `json:"position,omitempty"`

	// WaitsFor are the walls of the task.
	//
	// The wall of a task is the task that has to be done before it. A
	// task that waits says what it waits for, and the person sees the
	// wait and not a task that stands still.
	WaitsFor []string `json:"waitsFor,omitempty"`

	// Message says what happened, in the words of a person.
	Message string `json:"message,omitempty"`

	// StartedAt and FinishedAt are the times of the run.
	StartedAt  *metav1.Time `json:"startedAt,omitempty"`
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
}

// CheckResult is the answer of one verification.
type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// TaskStatus is the status of a task, as the cluster wants it.
//
// The status of a task is a separate kind in the scheme of the cluster:
// the cluster reads the status of a thing through a request of its own,
// and the thing itself is read through another. A type of the status
// that is not a kind of its own is a status that the cluster cannot
// read.
type TaskStatusKind struct {
	metav1.TypeMeta `json:",inline"`
}

// Task is a unit of work that the operator plans, runs and verifies.
type Task struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TaskSpec   `json:"spec,omitempty"`
	Status TaskStatus `json:"status,omitempty"`
}

// TaskList is a list of tasks.
type TaskList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Task `json:"items"`
}

// VerdictSpec is the answer of the checks of a task.
//
// The verdict is made by the checks and by the machine, and not by the
// model that did the work: the model says what it believes about its
// own work, and the checks say what is true about it.
type VerdictSpec struct {
	// Status is whether the work is good enough.
	Status string `json:"status"`
	// Checks are the answers of the verifications.
	Checks []CheckResult `json:"checks,omitempty"`
	// DecidedAt is when the verdict was made.
	DecidedAt string `json:"decided_at,omitempty"`
	// DecidedBy is who made it.
	DecidedBy string `json:"decided_by,omitempty"`
}

// Verdict is the answer of the checks of a task.
//
// The verdict travels in the log of the pod of the checks, and the
// controller of the cluster reads it from there.
type Verdict struct {
	metav1.TypeMeta `json:",inline"`
	// Artifacts are the files that the work left behind.
	Artifacts []string `json:"artifacts,omitempty"`
	// Status is the answer of the checks: pass, fail, waived.
	Status string `json:"status"`
	// Checks are the answers of every check.
	Checks []CheckResult `json:"checks,omitempty"`
	// RunRef is the run that was verified.
	RunRef string `json:"run_ref,omitempty"`
	// DecidedAt is when the verdict was made.
	DecidedAt string `json:"decided_at,omitempty"`
	// DecidedBy is who made it — the machine, or a person.
	DecidedBy string `json:"decided_by,omitempty"`
}

// IncidentSpec is something that went wrong in the life of the machine.
type IncidentSpec struct {
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Source   string `json:"source,omitempty"`
	Symptom  string `json:"symptom,omitempty"`
	Analysis string `json:"analysis,omitempty"`
	// Scenario is the scenario that was not considered before. This is
	// the sentence that becomes the lesson.
	Scenario string `json:"scenario,omitempty"`
}

// IncidentStatus is what is known about the incident.
type IncidentStatus struct {
	Phase      string   `json:"phase,omitempty"`
	LessonRefs []string `json:"lessonRefs,omitempty"`
}

// IncidentStatus is the status of an incident, as the cluster wants it.
type IncidentStatusKind struct {
	metav1.TypeMeta `json:",inline"`
}

// Incident is a thing that went wrong.
type Incident struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   IncidentSpec   `json:"spec,omitempty"`
	Status IncidentStatus `json:"status,omitempty"`
}

// IncidentList is a list of incidents.
type IncidentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Incident `json:"items"`
}

// LessonSpec is what the machine learned.
type LessonSpec struct {
	Title string `json:"title"`
	// Lesson is the sentence that is kept.
	Lesson string `json:"lesson"`
	// IncidentRef names the incident the lesson came from.
	IncidentRef string `json:"incidentRef,omitempty"`
	// AppliesTo are the words the lesson is about.
	AppliesTo []string `json:"appliesTo,omitempty"`
	// Checklist are the items that are added to the checklist of the
	// machine.
	Checklist []string `json:"checklist,omitempty"`
	// Rules are the rules that are added to the rules of the machine.
	Rules []string `json:"rules,omitempty"`
	// Script is the check of the project that the rule of the lesson is.
	//
	// A rule that names a check is a rule that the machine runs with
	// every verdict: the lesson is applied, and not only written down.
	Script string `json:"script,omitempty"`
}

// LessonStatus says whether the lesson is a guess or a lesson.
type LessonStatus struct {
	// Phase is the state: candidate, approved, rejected.
	Phase string `json:"phase,omitempty"`
	// ApprovedBy is the person who confirmed the lesson. It is empty
	// until then, and a lesson without it is a guess.
	ApprovedBy string `json:"approvedBy,omitempty"`
	// ApprovedAt is when the person confirmed it.
	ApprovedAt *metav1.Time `json:"approvedAt,omitempty"`
	// RejectedReason says why the person refused the lesson.
	RejectedReason string `json:"rejectedReason,omitempty"`
}

// LessonStatus is the status of a lesson, as the cluster wants it.
type LessonStatusKind struct {
	metav1.TypeMeta `json:",inline"`
}

// Lesson is what the machine learned.
type Lesson struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   LessonSpec   `json:"spec,omitempty"`
	Status LessonStatus `json:"status,omitempty"`
}

// LessonList is a list of lessons.
type LessonList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Lesson `json:"items"`
}
