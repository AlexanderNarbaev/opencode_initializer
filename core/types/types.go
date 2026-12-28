// Package types holds the shapes of the things the system knows about.
//
// The shapes come from the contracts of the project: the files of JSON
// Schema in the directory "contracts". The contracts are the truth, and
// this package is their reading in the language of the core.
//
// The core is written in Go and not in the shell for three reasons: the
// same program has to run as a process on the machine and as a program in
// a pod of the cluster; the order of the work has to be read from the
// tasks under a lock when many things ask for it at once; and the
// forecast of the work has to be read from the history of the machine
// without a race.
package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Task is a unit of work that the system plans, assigns and verifies.
//
// The priority is the order: the smaller the number, the earlier the
// task is taken. The person of the machine pushes the task that matters
// forward by lowering it, and the order is read from the tasks every
// time it is asked for.
type Task struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Priority    int      `json:"priority"`
	Status      string   `json:"status"`
	Owner       string   `json:"owner,omitempty"`
	DependsOn   []string `json:"depends_on,omitempty"`
	Acceptance  []string `json:"acceptance,omitempty"`
	Checks      []string `json:"checks,omitempty"`
	// Artifacts are the files that the task leaves behind.
	//
	// The acceptance of the task is checked by them: a task that leaves
	// what it promised has met its acceptance, and a task that does not
	// has not — and the acceptance of a task that promises nothing is
	// a word without a meaning.
	Artifacts []string `json:"artifacts,omitempty"`
	Labels    []string `json:"labels,omitempty"`
	// Executor says where the work of the task is done.
	//
	// The task of the machine is done by the machine, and the task of
	// the cluster is done by the cluster. An empty executor means the
	// machine.
	Executor string `json:"executor,omitempty"`
	// Command is what the agent of the task runs.
	//
	// The command is the command of the agent of the task, and the
	// command of the task of the machine is the command of the task of
	// the cluster: the work is one work, and the thing that does it is
	// told what to do in both places.
	Command   []string `json:"command,omitempty"`
	Forecast  int      `json:"forecast_seconds,omitempty"`
	CreatedAt string   `json:"created_at,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`

	// RequirementRef is the requirement the task carries.
	//
	// The task is the unit of work, and the requirement is the intent:
	// the task says how the work is done, and the requirement says why.
	// The criteria of the requirement are proved by the work of the
	// task.
	RequirementRef string `json:"requirement_ref,omitempty"`

	// Criteria are the conditions that say the work is done, each bound
	// to a check that can be run.
	//
	// The criteria of the task are the criteria of the requirement it
	// carries, and the verdict says which criterion the check proved.
	Criteria []AcceptanceCriterion `json:"criteria,omitempty"`

	// IncidentRef is the incident the work came from.
	//
	// The alarm of the watch becomes a task, and the task names the
	// incident it came from: the work of the fix is tied to the thing
	// that broke.
	IncidentRef string `json:"incident_ref,omitempty"`

	// ReleaseRef is the release the work is about.
	ReleaseRef string `json:"release_ref,omitempty"`

	// AcceptanceNotes say what the work of the task is about, in words.
	//
	// The notes are for the person who reads the task: they say why the
	// task is there, and what the machine thought about it.
	AcceptanceNotes []string `json:"acceptance_notes,omitempty"`

	// ApprovalRef is the decision of the person about the work.
	//
	// The task is not done until the person has accepted it: a task
	// that waits for a person is not done, and the forecast of the
	// machine does not count it.
	ApprovalRef string `json:"approval_ref,omitempty"`

	// StartedAt and FinishedAt are the times of the work of the task.
	//
	// The task of the cluster says when its work began and when it
	// ended, and the history of the machine learns from the work of
	// both places: the time of a task is the time from the start of the
	// run to the end of it.
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
}

// Agent is a specialist: it has a name, a craft, the skills it uses and
// the model it thinks with.
type Agent struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Model       string   `json:"model,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	Budget      int      `json:"budget_seconds,omitempty"`
	Description string   `json:"description,omitempty"`
}

// Run is one attempt of one executor to do one task. The executor is the
// same thing in every environment: a process on the machine, or a pod in
// the cluster. The protocol of the run is the same in both.
//
// The run is an **attempt**, and the attempt has its own identity. One
// task has several attempts, several models, several executors and
// several workspaces: the run of the second attempt of a task is not the
// run of the first, and the identity says which attempt it is.
type Run struct {
	ContextDigest   string `json:"context_digest,omitempty"`
	WayDigest       string `json:"way_digest,omitempty"`
	OperationRef    string `json:"operation_ref,omitempty"`
	Way             string `json:"way,omitempty"`
	SelectionReason string `json:"selection_reason,omitempty"`
	ProofDigest     string `json:"proof_digest,omitempty"`
	InputsDigest    string `json:"inputs_digest,omitempty"`
	ResultDigest    string `json:"result_digest,omitempty"`
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID      string `json:"id"`
	TaskRef string `json:"task_ref"`

	// Attempt is which attempt of the task this is. The first attempt
	// of the task is the first.
	Attempt int `json:"attempt,omitempty"`

	Executor    string   `json:"executor"`
	Agent       string   `json:"agent,omitempty"`
	Status      string   `json:"status"`
	StartedAt   string   `json:"started_at,omitempty"`
	FinishedAt  string   `json:"finished_at,omitempty"`
	Artifacts   []string `json:"artifacts,omitempty"`
	VerdictRef  string   `json:"verdict_ref,omitempty"`
	LogRef      string   `json:"log_ref,omitempty"`
	Environment string   `json:"environment,omitempty"`

	// Model is the model the agent thinks with.
	//
	// The model is written down with the attempt: the cost and the
	// quality of the work are read out of it, and the system that
	// cannot say which model did the work cannot compare two ways of
	// doing it.
	Model string `json:"model,omitempty"`

	// Workspace is the isolated place the work happened in.
	Workspace string `json:"workspace,omitempty"`

	// EvidenceRefs are the evidence that was collected for this
	// attempt.
	EvidenceRefs []string `json:"evidence_refs,omitempty"`

	// ExitCode is what the harness of the agent answered.
	ExitCode int `json:"exit_code,omitempty"`

	// ChangedFiles are the files the work touched.
	//
	// The change of the work is written down with the attempt: the
	// delivery of the work is made once, and the second look at the
	// tree sees nothing new — and the person of the machine must see
	// the change of the work, not the difference between the work and
	// the tree that the work is already in.
	ChangedFiles []string `json:"changed_files,omitempty"`

	// DiffDigest is the digest of the change the work made.
	DiffDigest string `json:"diff_digest,omitempty"`

	// TokensIn are the tokens the model read, and TokensOut are the
	// tokens the model wrote.
	//
	// The volume of the work is written down with the attempt: the
	// cost of the work is read out of it, and a work whose cost is not
	// known cannot be compared with another work.
	TokensIn int `json:"tokens_in,omitempty"`

	// TokensOut are the tokens the model wrote.
	TokensOut int `json:"tokens_out,omitempty"`

	// UsageMeasured says where the number of tokens came from.
	//
	// "harness" — the harness of the machine said it; "estimated" —
	// the machine counted the characters and divided by four, and it
	// says so.
	UsageMeasured string `json:"usage_measured,omitempty"`

	// CostPer1k is what the model of the attempt cost for a thousand
	// tokens, in the money of the organization.
	//
	// The price is written down with the attempt, and not read out of
	// the registry at the moment of the report: the price of a model
	// changes, and the cost of a work of last month is the price of
	// that month.
	CostPer1k float64 `json:"cost_per_1k,omitempty"`

	// Currency is the money the cost is in.
	Currency string `json:"currency,omitempty"`
}

// Artifact is what a run leaves behind: a diff, a report, a log.
type Artifact struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID        string `json:"id"`
	RunRef    string `json:"run_ref"`
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Digest    string `json:"digest,omitempty"`
	Size      int64  `json:"size,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// CheckResult is the answer of one verification.
type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// Verdict says whether the work of a run is good enough. It is made by
// the checks, and it is made by the machine and not by the model that did
// the work.
type Verdict struct {
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	// Artifacts are the files that the work left behind.
	//
	// The checks see the files of the work, and the verdict says which
	// of them are there: the person of the machine reads the verdict
	// and sees what the work left.
	Artifacts []string `json:"artifacts,omitempty"`

	ID        string        `json:"id"`
	RunRef    string        `json:"run_ref"`
	Status    string        `json:"status"`
	Checks    []CheckResult `json:"checks,omitempty"`
	DecidedAt string        `json:"decided_at,omitempty"`
	DecidedBy string        `json:"decided_by,omitempty"`
}

// Incident is something that went wrong in the life of the machine. The
// incident is the ground of the lesson: the lesson says what was not
// considered, and the incident says where it was found.
type Incident struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Severity   string   `json:"severity"`
	Status     string   `json:"status"`
	Source     string   `json:"source,omitempty"`
	Symptom    string   `json:"symptom,omitempty"`
	Analysis   string   `json:"analysis,omitempty"`
	Scenario   string   `json:"scenario,omitempty"`
	DetectedAt string   `json:"detected_at,omitempty"`
	ResolvedAt string   `json:"resolved_at,omitempty"`
	TaskRefs   []string `json:"task_refs,omitempty"`
	LessonRefs []string `json:"lesson_refs,omitempty"`

	// ReleaseRef is the release the incident is about.
	//
	// The observation of a release that degraded opens an incident that
	// names the release: the incident of a thing that went wrong is the
	// incident of that thing, and not of the machine in general.
	ReleaseRef string `json:"release_ref,omitempty"`

	// Observation is what was watched and what was seen.
	Observation *Observation `json:"observation,omitempty"`

	// Degradation is how the release degraded.
	//
	// The degradation is the thing that is worse now than it was
	// before: the symptom is what the person noticed, and the
	// degradation is what is actually wrong.
	Degradation string `json:"degradation,omitempty"`
}

// Observation is what was watched, and what was seen.
//
// The observation is what opened the incident: the signal that was
// watched, the answer of it, and the threshold that was crossed. An
// incident that says nothing about what was watched is a story, and a
// story does not become a lesson.
type Observation struct {
	// Kind is the kind of the observation: availability, latency,
	// error-rate, saturation, correctness.
	Kind string `json:"kind,omitempty"`

	// Signal is the name of the signal that was watched.
	Signal string `json:"signal,omitempty"`

	// Observed is what was seen.
	Observed string `json:"observed,omitempty"`

	// Expected is what was expected.
	Expected string `json:"expected,omitempty"`

	// Threshold is the threshold that was crossed.
	Threshold string `json:"threshold,omitempty"`

	// WatchedAt is when the signal was watched.
	WatchedAt string `json:"watched_at,omitempty"`
}

// Lesson is what the machine learned. It is proposed after an incident
// and it is confirmed by a person.
type Lesson struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Lesson      string   `json:"lesson"`
	Context     string   `json:"context,omitempty"`
	IncidentRef string   `json:"incident_ref,omitempty"`
	AppliesTo   []string `json:"applies_to,omitempty"`
	Checklist   []string `json:"checklist,omitempty"`
	Rules       []string `json:"rules,omitempty"`
	// Script is the check of the project that the rule is.
	//
	// A rule that names a check is a rule that the machine runs with
	// every verdict: the lesson is applied, and not only written down.
	Script         string `json:"script,omitempty"`
	Status         string `json:"status"`
	ProposedBy     string `json:"proposed_by,omitempty"`
	ApprovedBy     string `json:"approved_by,omitempty"`
	ApprovedAt     string `json:"approved_at,omitempty"`
	RejectedReason string `json:"rejected_reason,omitempty"`
	CreatedAt      string `json:"created_at,omitempty"`
}

// Checklist is the list of what the machine checks before it says that
// the work is done. The checklist grows by the items of the confirmed
// lessons.
type Checklist struct {
	Name    string   `json:"name"`
	Version int      `json:"version"`
	Items   []string `json:"items"`
}

// Rule is a rule of the machine that came out of a confirmed lesson.
type Rule struct {
	ID        string   `json:"id"`
	Text      string   `json:"text"`
	LessonRef string   `json:"lesson_ref,omitempty"`
	AppliesTo []string `json:"applies_to,omitempty"`
	// Script is the check of the project that the rule is.
	//
	// A rule that names a check is a rule that the machine runs with
	// every verdict: the rule travels with the check, and a rule that
	// lost its check is a rule that is not applied.
	Script    string `json:"script,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// HistoryEntry is what one finished run teaches the forecast.
type HistoryEntry struct {
	RunRef  string   `json:"run_ref,omitempty"`
	TaskRef string   `json:"task_ref"`
	Labels  []string `json:"labels,omitempty"`
	Seconds int      `json:"seconds"`
	// ExecutedAt is when the run finished.
	ExecutedAt string `json:"executed_at,omitempty"`
	// FinishedAt is the same moment under the other name.
	//
	// The history of the machine is written by the core and read by
	// the panel, and the two do not have to name the moment the same
	// way — the reading of the history takes the moment under either
	// name.
	FinishedAt string `json:"finished_at,omitempty"`
}

// When says when the run finished.
//
// The moment is under one of two names, and the history takes it under
// either of them.
func (h HistoryEntry) When() string {
	if h.ExecutedAt != "" {
		return h.ExecutedAt
	}
	return h.FinishedAt
}

// Now returns the time in the format the contracts use.
func Now() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05Z")
}

// ContractPath returns the path of a contract of the project.
//
// The contracts live in the tree of the project, and the core finds them
// by walking up from the place it runs: the core is a program of the
// project, and the project is the tree the program belongs to.
func ContractPath(root, name string) string {
	return filepath.Join(root, "contracts", name+".schema.json")
}

// KnowledgePath returns the path of a file of the registry of the machine.
func KnowledgePath(root, name string) string {
	return filepath.Join(root, "knowledge", name)
}

// LoadJSONL accepts only complete registries. A partial result must never
// become the source of a replacement or of an approval.
func LoadJSONL(path string) ([]map[string]any, error) {
	if err := recoverGroup(filepath.Dir(path)); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseJSONL(path, raw)
}

func parseJSONL(path string, raw []byte) ([]map[string]any, error) {
	var out []map[string]any
	seen := make(map[string]bool)
	for number, line := range bytes.Split(raw, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		// UseNumber preserves integers beyond float64 precision in fields
		// that a newer writer added and this writer does not interpret.
		var row map[string]any
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber()
		if !utf8.Valid(line) || !json.Valid(line) || decoder.Decode(&row) != nil || row == nil {
			return nil, fmt.Errorf("%s:%d: damaged record, expected a JSON object", path, number+1)
		}
		if err := checkIdentity(path, row, seen); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, number+1, err)
		}
		out = append(out, row)
	}
	return out, nil
}

// State tables have one row per identity. Event logs instead record
// successive events about the same subject, or observations without an ID.
func checkIdentity(path string, row map[string]any, seen map[string]bool) error {
	name := filepath.Base(path)
	if _, ok := row["id"]; !ok && (name == "history.jsonl" || name == "manifests.jsonl") {
		return nil
	}
	id, ok := row["id"].(string)
	if !ok || strings.TrimSpace(id) == "" {
		return fmt.Errorf("missing or invalid id")
	}
	switch name {
	case "experiments.jsonl", "releases.jsonl", "pull-requests.jsonl":
		return nil
	}
	if seen[id] {
		return fmt.Errorf("duplicate id %q", id)
	}
	seen[id] = true
	return nil
}

// SaveJSONL replaces an entire registry. Use UpdateJSONL for read-modify-write.
func SaveJSONL(path string, rows []map[string]any) error {
	return UpdateJSONL(path, func([]map[string]any) ([]map[string]any, error) {
		return rows, nil
	})
}

// AppendJSONL shares the writer lock with replacements. O_APPEND alone
// could append to the old inode just before another writer renames it.
func AppendJSONL(path string, row map[string]any) error {
	return UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		return append(rows, row), nil
	})
}

// ToMap turns a record into the map of the registry.
func ToMap(value any) (map[string]any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(encoded, &out); err != nil {
		return nil, err
	}

	return withVersion(out), nil
}

// withVersion writes the version of the contract into the record.
//
// The contract is a promise to the things that read it, and a record
// says which promise it was written against: a record without a version
// is a promise that can be broken without anybody noticing.
//
// The record that carries a version of its own keeps it: the version of
// the shape of the record and the version of the contract are two
// different things.
func withVersion(row map[string]any) map[string]any {
	if row == nil {
		return row
	}
	if _, has := row["version"]; !has {
		row["version"] = ContractVersion
	}
	return row
}

// ContractVersion is the version of the contracts of the machine.
//
// Every record of the registry carries it, so that a reader knows what
// it is looking at.
const ContractVersion = "1.0.0"

// FromMap turns the record of the registry into a typed thing.
func FromMap[T any](row map[string]any) (T, error) {
	var out T
	encoded, err := json.Marshal(row)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(encoded, &out); err != nil {
		return out, err
	}
	return out, nil
}
