package types

// This file holds the entities of the engineering cycle: the requirement
// and its criteria, the attempt, the evidence and the approval.
//
// The pieces of the cycle were already there — the task, the run, the
// verdict — but they were pieces and not a cycle. What was missing is
// the path from a requirement to a result that a person accepted, and
// the evidence that says what happened on the way.
//
// The rule of this file: **a thing that is written down has an identity
// of its own.** The attempt of a task is not the task, the evidence of
// a check is not the check, and the approval of a result is not the
// result.

// Requirement is the intent of the work, in the words of the person.
//
// The requirement carries the criteria that say what "done" means, and
// it is approved by a person before it is executed: the machine does not
// decide what the organization wants.
type Requirement struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Priority    int    `json:"priority"`
	Status      string `json:"status"`

	// Criteria are the conditions that say the work is done.
	//
	// Each criterion names a check that can be run. A criterion without
	// a check is not met, and the verdict of the work says that it was
	// not proved — the presence of a file is not the proof of a
	// criterion.
	Criteria []AcceptanceCriterion `json:"criteria,omitempty"`

	// TaskRefs are the tasks that carry this requirement.
	TaskRefs []string `json:"task_refs,omitempty"`

	ApprovedBy string `json:"approved_by,omitempty"`
	ApprovedAt string `json:"approved_at,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

// AcceptanceCriterion is one condition of the success of a requirement.
//
// The text of the criterion is for the person, and the proof of it is a
// thing of its own: the check that runs and the expected answer of that
// check.
type AcceptanceCriterion struct {
	ID   string `json:"id"`
	Text string `json:"text"`

	// Check is what proves the criterion: a script, a test, a query or
	// an evaluation, relative to the tree of the project.
	Check string `json:"check,omitempty"`

	// Expected is what the check must say for the criterion to be met.
	//
	// An empty expected means that the check must pass. The expected
	// answer is there for the checks that answer with a value and not
	// with a verdict.
	Expected string `json:"expected,omitempty"`

	// Required says whether the criterion must be met for the verdict of
	// the work to pass.
	Required bool `json:"required,omitempty"`

	// Status is the answer of the criterion: pending, pass, fail or
	// unverified.
	Status string `json:"status,omitempty"`

	// EvidenceRefs are the evidence that proves the criterion.
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
}

// Evidence is what was collected, and how much it is worth.
//
// The evidence is a thing of its own: it has an identity, a kind, a
// source, a time, a digest, a link to the attempt and to the criterion
// it proves, the method that produced it, and its trustworthiness.
//
// The trust is what the method gives it: the answer of a check that ran
// is "verified"; the word of a person is "claimed" until a check says
// otherwise; a check that was needed and did not run leaves "unverified".
type Evidence struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID   string `json:"id"`
	Kind string `json:"kind"`

	// Source is what produced the evidence.
	Source string `json:"source,omitempty"`

	// RunRef is the attempt the evidence came from.
	RunRef string `json:"run_ref,omitempty"`

	// CriterionRef is the criterion the evidence proves.
	CriterionRef string `json:"criterion_ref,omitempty"`

	// Method is how the evidence was obtained: check, command, human,
	// system.
	Method string `json:"method,omitempty"`

	// Digest is the digest of the content of the evidence.
	Digest string `json:"digest,omitempty"`

	// Path is where the content is, when the evidence is a file.
	Path string `json:"path,omitempty"`

	// Detail is what the evidence says.
	Detail string `json:"detail,omitempty"`

	// Trust is how much the evidence is worth: verified, unverified or
	// claimed.
	Trust string `json:"trust,omitempty"`

	CreatedAt string `json:"created_at,omitempty"`
}

// Approval is the decision of a person about a result.
//
// The approval is the last step of the cycle and the only one that a
// person alone can do. Until the approval exists, the result is not the
// result of the requirement.
type Approval struct {
	RunRef     string `json:"run_ref,omitempty"`
	VerdictRef string `json:"verdict_ref,omitempty"`
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID string `json:"id"`

	// SubjectRef is what is approved: the task, the requirement or the
	// run.
	SubjectRef  string `json:"subject_ref"`
	SubjectKind string `json:"subject_kind,omitempty"`

	// Decision is approved or rejected.
	Decision string `json:"decision"`

	// By is who decided.
	By string `json:"by,omitempty"`

	// Reason is why, when the decision was a refusal.
	Reason string `json:"reason,omitempty"`

	DecidedAt string `json:"decided_at,omitempty"`
}

// PolicyDecision is the answer of the policy of the rights.
//
// The system does not have a single switch of autonomy: every capability
// has its own policy, and the policy of an operation is decided by the
// risk of that operation. The decision carries the reason with it — the
// person of the machine reads why the system chose that amount of
// autonomy.
type PolicyDecision struct {
	// Capability is what the operation wanted to do.
	Capability string `json:"capability"`

	// Allowed says whether the operation may go on.
	Allowed bool `json:"allowed"`

	// Reason says why the system decided that way.
	Reason string `json:"reason,omitempty"`

	// Risk is the risk of the operation: how ambiguous the task is, how
	// much harm it may do, how easily it can be undone, how well the
	// assumptions are checked, how good the competence of the executor
	// is, and whether there is an independent way to verify.
	Risk int `json:"risk,omitempty"`

	// ApprovalNeeded says whether a person must approve the operation.
	ApprovalNeeded bool `json:"approval_needed,omitempty"`
}

// The capabilities of the system.
//
// The list is the whole of what the system may do on its own. Every
// capability has a policy, and the policy of the operation is decided by
// the risk of the operation.
const (
	CapabilityResearch     = "research"
	CapabilitySpecify      = "specify"
	CapabilityArchitect    = "architect"
	CapabilityPlan         = "plan"
	CapabilityCode         = "code"
	CapabilityTest         = "test"
	CapabilityDependencies = "dependencies"
	CapabilityNetwork      = "network"
	CapabilityBranch       = "branch"
	CapabilityPullRequest  = "pull-request"
	CapabilityMerge        = "merge"
	CapabilityDeploy       = "deploy"
	CapabilitySecrets      = "secrets"
)

// The trust of the evidence.
//
// The trust is what the method gives it: the answer of a check that ran
// is verified, the word of a person is claimed, and a check that was
// needed and did not run leaves the evidence unverified.
const (
	TrustVerified   = "verified"
	TrustUnverified = "unverified"
	TrustClaimed    = "claimed"
)

// The states of the cycle.
//
// The states of a task of the machine: a task that waits for a person is
// not done. The forecast of the machine does not count it as done, and
// the history of the machine does not learn its time until the person
// has accepted it.
const (
	TaskAwaitingApproval = "awaiting_approval"
)

// PullRequest is what the work leaves the machine with.
//
// The pull request carries the change, the reason of the change, the
// evidence of the work and who accepted it.
//
// The system does not open the pull request: the forge of the
// organization opens it. The system makes the branch, the commit and the
// body — and the body is the part that a machine cannot write well.
type PullRequest struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`

	// Branch is the branch the work is on, and Base is the branch the
	// work goes into.
	Branch string `json:"branch"`
	Base   string `json:"base"`

	// Status is where the pull request is.
	Status string `json:"status"`

	// TaskRef is the task whose work the pull request carries.
	TaskRef string `json:"task_ref,omitempty"`

	// RequirementRef is the requirement the work carries.
	RequirementRef string `json:"requirement_ref,omitempty"`

	// RunRef is the attempt the work came from.
	RunRef string `json:"run_ref,omitempty"`

	// ApprovalRef is the decision of the person about the work.
	ApprovalRef string `json:"approval_ref,omitempty"`

	// Commit is the commit of the work.
	Commit string `json:"commit,omitempty"`

	// Files are the files of the change.
	Files []PullRequestFile `json:"files,omitempty"`

	// EvidenceRefs are the evidence of the work.
	EvidenceRefs []string `json:"evidence_refs,omitempty"`

	// URL is where the pull request is, when the forge says.
	URL string `json:"url,omitempty"`

	CreatedAt string `json:"created_at,omitempty"`
}

// PullRequestFile is one file of the change of the pull request.
type PullRequestFile struct {
	Path    string `json:"path"`
	Changed string `json:"changed,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// Rights is the configuration of the rights of the machine.
//
// The machine has a default matrix: every capability has its own policy,
// and the policy of an operation is decided by the risk of that
// operation. The rights are what the person of the machine writes when
// the default is not the right one for their organization.
//
// Every rule carries its reason. A rule that a person cannot explain to
// himself is a rule he will not keep.
type Rights struct {
	// Version is the version of the configuration.
	Version int `json:"version"`

	// Default is what happens to the capability that no rule names: the
	// matrix of the core decides it, or a person is asked, or the
	// machine refuses.
	Default string `json:"default,omitempty"`

	// Rules are the rules of the organization, one by one.
	Rules []Right `json:"rules"`
}

// Right is one rule of the rights of the machine.
type Right struct {
	// Capability is the capability the rule is about.
	Capability string `json:"capability"`

	// Decision is what the machine may do with the capability on its
	// own: allow, ask or refuse.
	Decision string `json:"decision"`

	// Reason says why the rule is there.
	Reason string `json:"reason,omitempty"`

	// RiskFloor is the risk that the operation has whatever else says
	// about it.
	RiskFloor int `json:"risk_floor,omitempty"`

	// Labels are the labels of the task the rule is about. An empty list
	// means every task.
	Labels []string `json:"labels,omitempty"`
}

// The decisions of the rights.
const (
	RightAllow  = "allow"
	RightAsk    = "ask"
	RightRefuse = "refuse"
)

// Forge is where the work of the machine becomes visible to the
// organization.
//
// The system does not build a forge. The system asks one to open the
// pull request that the system made — the branch, the commit and the
// body — and the forge does the rest.
//
// This is the principle of the integration over the replacement: AIPDLC
// makes the work, and the organization keeps the place where the work is
// seen.
type Forge struct {
	// Version is the version of the contract of this record.
	//
	// The version changes when the shape changes, and a record that
	// was written by another version says which one it was.
	Version string `json:"version,omitempty"`

	// ID is the identity of the forge.
	ID string `json:"id"`

	// Name is the name of the forge, as the organization knows it.
	Name string `json:"name"`

	// Protocol is how the pull request is opened: a command of the
	// organization, or a tool of an MCP server.
	Protocol string `json:"protocol"`

	// Command is the command that opens the pull request, with the
	// placeholders {title}, {body}, {base} and {branch} in it.
	Command string `json:"command,omitempty"`

	// Server and Tool are the MCP server and the tool of it that open
	// the pull request.
	Server string `json:"server,omitempty"`
	Tool   string `json:"tool,omitempty"`

	// Enabled says whether the forge is used.
	//
	// A forge that is disabled is not a problem of the machine: it is a
	// choice of the organization.
	Enabled bool `json:"enabled"`

	// Arguments are the arguments of the tool, when the protocol is MCP.
	Arguments map[string]any `json:"arguments,omitempty"`
}

// Forges is the registry of the forges of the organization.
type Forges struct {
	Version string  `json:"version"`
	Forges  []Forge `json:"forges"`
}

// Release is a task.
//
// Not a button and not a ritual: the release is the same work of the
// machine as everything else — a requirement, criteria that say what
// "done" means, an attempt, evidence, and a person who accepted it.
//
// What is different is that the release carries what goes out into the
// world, and that what goes out can be taken back.
type Release struct {
	ID string `json:"id"`

	// Title is what goes out, in one line.
	Title string `json:"title"`

	// Description is the whole of it.
	Description string `json:"description,omitempty"`

	// Version is the version of the thing that goes out.
	Version string `json:"version,omitempty"`

	// Status is where the release is.
	Status string `json:"status"`

	// Artifacts are the things that go out.
	//
	// The digest of each of them says what it is, and the attestation
	// of the release says that these are the ones that were checked.
	Artifacts []ReleaseArtifact `json:"artifacts"`

	// TaskRefs are the tasks the release carries.
	TaskRefs []string `json:"task_refs,omitempty"`

	// RequirementRef is the requirement the release carries.
	RequirementRef string `json:"requirement_ref,omitempty"`

	// RunRef is the attempt the release came from.
	RunRef string `json:"run_ref,omitempty"`

	// ApprovalRef is the decision of the person about the release.
	//
	// Nothing goes out without it.
	ApprovalRef string `json:"approval_ref,omitempty"`

	// Attestation is the statement that what goes out is what was
	// checked.
	Attestation *Attestation `json:"attestation,omitempty"`

	// Rollback is how the release is taken back.
	Rollback *Rollback `json:"rollback,omitempty"`

	CreatedAt  string `json:"created_at,omitempty"`
	ReleasedAt string `json:"released_at,omitempty"`
}

// ReleaseArtifact is one thing that goes out.
type ReleaseArtifact struct {
	// Name is the name of the thing.
	Name string `json:"name"`

	// Digest is the digest of the thing.
	//
	// The digest says what it is, and the attestation of the release
	// says that the things that were checked are the things that go
	// out.
	Digest string `json:"digest"`

	// Bytes is the size of the thing.
	Bytes int64 `json:"bytes,omitempty"`

	// Kind is what kind of thing it is: image, archive, package, report.
	Kind string `json:"kind,omitempty"`

	// Signature is the signature of the thing, when it is signed.
	Signature string `json:"signature,omitempty"`
}

// Attestation is the statement that what goes out is what was checked.
//
// The attestation is the answer to the question "how do we know that
// this is the thing we checked": the digest of the whole set, the checks
// that verified it, and the evidence behind it.
type Attestation struct {
	// SubjectDigest is the digest of the whole set of things that go
	// out.
	SubjectDigest string `json:"subject_digest,omitempty"`

	// VerifiedBy are the checks that verified the things that go out.
	VerifiedBy []string `json:"verified_by,omitempty"`

	// EvidenceRefs are the evidence of the release.
	EvidenceRefs []string `json:"evidence_refs,omitempty"`

	// MadeAt is when the attestation was made.
	MadeAt string `json:"made_at,omitempty"`

	// By is who made the attestation.
	By string `json:"by,omitempty"`
}

// Rollback is how the release is taken back.
//
// The release that nobody could take back is the release that nobody
// should have made.
type Rollback struct {
	// Method is how it is taken back: the previous version, the previous
	// digest, a revert.
	Method string `json:"method,omitempty"`

	// Ref is what it is taken back to.
	Ref string `json:"ref,omitempty"`

	// Command is the command that takes it back, when the taking back
	// is a command.
	Command string `json:"command,omitempty"`
}

// The states of a release.
const (
	ReleasePlanned         = "planned"
	ReleasePreparing       = "preparing"
	ReleaseAwaitingApprove = "awaiting_approval"
	ReleaseReleased        = "released"
	ReleaseRolledBack      = "rolled_back"
	ReleaseFailed          = "failed"
)

// Manifest is what the context of a step was made of.
//
// The manifest says what was taken, why it was taken, and what was left
// behind. A compaction that does not say what it dropped cannot be
// checked, and a compaction that cannot be checked is a guess.
type Manifest struct {
	// Version is the version of the contract of this record.
	Version string `json:"version,omitempty"`

	// Step is what the step was.
	Step string `json:"step"`

	// Taken are the parts of the memory that the step got.
	Taken []Part `json:"taken"`

	// Left are the parts that were not taken.
	//
	// They keep their digests: the compaction is recoverable, and a
	// step that needs one of them can ask for it back.
	Left []Part `json:"left"`

	// TakenWeight is how much was taken.
	TakenWeight int `json:"taken_weight,omitempty"`

	// DroppedWeight is how much was left behind.
	DroppedWeight int `json:"dropped_weight,omitempty"`

	// Rules are the rules that chose, named for each part.
	Rules []string `json:"rules,omitempty"`

	// MadeAt is when the manifest was made.
	MadeAt string `json:"made_at,omitempty"`
}

// Part is one piece of the memory of the machine.
//
// The part is not a text: it is a thing with its identity, its weight
// and its digest, so that the machine can say what it took and what it
// left.
type Part struct {
	// ID is the identity of the part.
	ID string `json:"id"`

	// Kind is what kind of thing it is: task, requirement, incident,
	// lesson, file, note.
	Kind string `json:"kind"`

	// Title is what it is, in one line.
	Title string `json:"title,omitempty"`

	// Weight is how much it weighs.
	//
	// The weight is the cost of carrying it, and the machine measures
	// it rather than guessing.
	Weight int `json:"weight"`

	// Digest is the digest of the part.
	Digest string `json:"digest,omitempty"`

	// Ref is where the part is: the task, the file, the record.
	Ref string `json:"ref,omitempty"`

	// Tags are the words that say when the part is relevant.
	Tags []string `json:"tags,omitempty"`

	// Required says that the part is never dropped.
	//
	// The rules of the machine — the checklist, the confirmed lessons,
	// the checks of the task — are such parts: a rule that is dropped
	// is a lesson that is forgotten, and the measured configurations
	// lose the constraints in most of the compactions. A required part
	// is always taken, whatever the budget says.
	Required bool `json:"required,omitempty"`
}

// ReasonOf says why the part was taken or left.
//
// The reason is the name of the rule, and the name is what a person
// changes.
func ReasonOf(manifest Manifest, part Part) string {
	for _, rule := range manifest.Rules {
		if prefix := part.ID + ":"; len(rule) > len(prefix) && rule[:len(prefix)] == prefix {
			return rule[len(prefix):]
		}
	}
	return ""
}
