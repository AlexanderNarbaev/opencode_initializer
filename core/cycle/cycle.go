// Package cycle carries out the engineering cycle.
//
// The cycle is the path from a requirement to a result that a person
// accepted, and the evidence that says what happened on the way:
//
//	requirement ──► plan ──► execution ──► verification ──► evidence ──► approval
//
// Every step of it is written down, and every thing that is written down
// has an identity of its own. The package is separate because the cycle
// is the heart of the system, and a heart that is not tested is a heart
// that stops without a sound.
package cycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/policy"
	"opencode-initializer/core/types"
)

// Request is what the cycle is asked to do.
type Request struct {
	Context context.Context
	// Only the verifier running in an isolated verification pod supplies this.
	PodCheck func(context.Context, string, string) ([]byte, error)
	// Task is the task the cycle is for.
	Task types.Task

	// Requirement is the intent the task carries. It may be empty: a
	// task without a requirement is still a task, and the cycle runs it
	// and says that nothing proved it.
	Requirement *types.Requirement

	// Root is the tree the work happens in.
	Root string

	// Run is the attempt the cycle judges. It is the attempt of the
	// task, and it carries the identity of the attempt.
	Run types.Run

	// Output is what the harness of the agent answered.
	Output string

	// ExitCode is what the harness answered.
	ExitCode int

	// Timeout is the bound of one check.
	Timeout time.Duration

	// Delivery is what the work brought into the tree of the project.
	//
	// The delivery is made before the cycle is judged: the change is
	// written down, and the files come back into the tree only when the
	// checks say that the work is good.
	Delivery *executor.Delivery

	// Rights is the configuration of the rights of the machine.
	//
	// The rights are the decision of the organization, and they outrank
	// the matrix of the core: the matrix is the default of the machine,
	// and the rights are the rule of the people who own it.
	Rights *types.Rights

	// Verifier runs the checks of the project.
	//
	// The cycle does not know how the checks are run: it asks somebody
	// who does, and the somebody is the verifier of the core.
	Verifier func(request VerifierRequest) types.Verdict
}

// VerifierRequest is what the cycle asks the verifier.
type VerifierRequest struct {
	Task    types.Task
	RunRef  string
	Root    string
	Timeout time.Duration
}

// Result is what the cycle came to.
type Result struct {
	// Verdict is the decision of the checks.
	Verdict types.Verdict

	// Evidence is the evidence that was collected.
	Evidence []types.Evidence

	// Status is where the task is after the cycle.
	//
	// The work that the checks proved and that nobody has approved yet
	// is "awaiting_approval": it is not done, and the forecast of the
	// machine does not count it.
	Status string

	// Policy is the decision of the policy of the rights.
	Policy policy.Decision
}

// Run carries out the cycle of one task.
//
// The cycle is refused at the first step that cannot be done, and the
// reason is carried with the result: a cycle that stops without a reason
// is a cycle that looks broken.
// Authorize must run before dispatch as well as before accepting a result.
func Authorize(request Request) policy.Decision {
	inferred := outputLabels(request)
	if len(inferred) > 0 {
		request.Task.Labels = append(append([]string{}, request.Task.Labels...), inferred...)
	}
	d := policy.Decide(policy.Request{
		Capability: types.CapabilityCode,
		Rights:     request.Rights,
		Labels:     request.Task.Labels,
		Floor:      riskFloorOf(request),
		Ambiguity:  ambiguityOf(request),
		Harm:       harmOf(request),
		Reversible: 8,
		Checked:    checkedOf(request),
		Competence: competenceOf(request),
		Verifiable: verifiableOf(request),
		Executor:   request.Run.Executor,
	})
	if len(inferred) > 0 {
		d.Reason = fmt.Sprintf("sensitive output (%s): %s", strings.Join(inferred, ", "), d.Reason)
	}
	return d
}
func Run(request Request) (Result, error) {
	result := Result{}

	// The policy is asked first.
	//
	// The machine does not do what it may not do, and the decision of
	// the policy carries the reason: the person of the machine reads
	// why the system chose that amount of autonomy.
	decision := Authorize(request)
	result.Policy = decision

	if !decision.Allowed {
		result.Status = "failed"
		result.Verdict = types.Verdict{
			ID:        "V-" + request.Task.ID,
			RunRef:    request.Run.ID,
			Status:    "fail",
			DecidedAt: types.Now(),
			DecidedBy: "policy",
			Checks: []types.CheckResult{{
				Name:   "policy",
				Status: "fail",
				Detail: decision.Reason,
			}},
		}
		return result, fmt.Errorf("the policy of the rights refused the work: %s", decision.Reason)
	}

	// The checks of the project decide.
	//
	// The checks run in the workspace of the attempt, when there is one:
	// the work happened there, and the checks of the work must see the
	// files the work left, not the files of the tree before the work.
	if request.ExitCode != 0 || request.Run.ExitCode != 0 || request.Run.Status == "failed" || request.Run.Status == "cancelled" {
		result.Status = "failed"
		if request.Run.Status == "cancelled" {
			result.Status = "cancelled"
		}
		result.Verdict = types.Verdict{ID: "V-" + request.Run.ID, RunRef: request.Run.ID, Status: "fail", DecidedAt: types.Now(), DecidedBy: "executor", Checks: []types.CheckResult{{Name: "execution", Status: "fail", Detail: fmt.Sprintf("%s (exit %d)", request.Run.Status, request.ExitCode)}}}
		result.Evidence = collectEvidence(request, result.Verdict, criteriaOutcome{}, request.Run.Workspace)
		return result, nil
	}
	if request.Run.OperationRef != "" || request.Run.ContextDigest != "" {
		if err := executor.CheckTrace(request.Root, request.Run); err != nil {
			result.Status = "failed"
			result.Verdict = types.Verdict{ID: "V-" + request.Run.ID, RunRef: request.Run.ID, Status: "fail", DecidedAt: types.Now(), DecidedBy: "context", Checks: []types.CheckResult{{Name: "context", Status: "fail", Detail: "missing or inconsistent execution trace"}}}
			return result, err
		}
	}
	place := request.Root
	if request.Run.Workspace != "" {
		place = request.Run.Workspace
	}

	verdict := types.Verdict{ID: "V-" + request.Task.ID, RunRef: request.Run.ID}
	if request.Verifier != nil {
		verdict = request.Verifier(VerifierRequest{
			Task:    request.Task,
			RunRef:  request.Run.ID,
			Root:    place,
			Timeout: request.Timeout,
		})
	}

	// The criteria of the task are checked, and each of them is bound to
	// a check of its own.
	//
	// The presence of a file is not the proof of a criterion: the
	// criterion names a check, the check runs, and the answer of the
	// check is the answer of the criterion.
	criteria := Criteria(request)
	criteriaEvidence := checkCriteria(request, criteria, place)
	verdict.Checks = append(verdict.Checks, criteriaEvidence.checks...)
	if criteriaEvidence.decided {
		if request.Verifier != nil && verdict.Status == "unverified" && len(criteriaEvidence.checks) > 0 {
			canPass := true
			// A real criterion can supply the first executable check. Never override
			// a missing required gate or a failed check.
			for _, check := range verdict.Checks[:len(verdict.Checks)-len(criteriaEvidence.checks)] {
				if check.Status != "skip" && check.Status != "pass" {
					canPass = false
				}
			}
			if canPass {
				verdict.Status = "pass"
			}
		}
		verdict.Status = decideWithCriteria(verdict.Status, criteriaEvidence)
	}

	// The evidence of the work is collected.
	evidence := collectEvidence(request, verdict, criteriaEvidence, place)
	result.Evidence = evidence

	// The task waits for a person.
	//
	// The work that the checks proved is not done until a person has
	// accepted it. The forecast of the machine does not count it, and
	// the history of the machine does not learn its time.
	switch {
	case verdict.Status == "pass":
		result.Status = types.TaskAwaitingApproval
	default:
		result.Status = "failed"
	}
	result.Verdict = verdict
	return result, nil
}

// criteriaOutcome is what the criteria of the task came to.
type criteriaOutcome struct {
	checks  []types.CheckResult
	decided bool
}

// Criteria keeps requirement checks even if a task adds more of its own.
func Criteria(request Request) []types.AcceptanceCriterion {
	var out []types.AcceptanceCriterion
	if request.Requirement != nil {
		out = append(out, request.Requirement.Criteria...)
	}
	for _, c := range request.Task.Criteria {
		duplicate := false
		for _, prior := range out {
			if prior.ID == c.ID && prior.Text == c.Text && prior.Check == c.Check && prior.Expected == c.Expected {
				duplicate = true
			}
		}
		if !duplicate {
			out = append(out, c)
		}
	}
	// Legacy text is an obligation too. Never let an unrelated green script satisfy it.
	for i, text := range request.Task.Acceptance {
		bound := false
		for _, c := range out {
			if c.Required && c.Text == text {
				bound = true
				break
			}
		}
		if !bound {
			out = append(out, types.AcceptanceCriterion{ID: fmt.Sprintf("unbound-%d", i+1), Text: text, Required: true})
		}
	}
	return out
}

// CheckCriteria is also used by standalone verification.
func CheckCriteria(request Request) []types.CheckResult {
	return checkCriteria(request, Criteria(request), request.Root).checks
}

// checkCriteria runs the check of every criterion.
//
// A criterion without a check is not met: the work is not proved, and
// the verdict says so.
func checkCriteria(request Request, criteria []types.AcceptanceCriterion, place string) criteriaOutcome {
	out := criteriaOutcome{}

	seen := map[string]bool{}
	for _, criterion := range criteria {
		invalid := seen[criterion.ID] || strings.TrimSpace(criterion.ID) == "" || !filepath.IsLocal(criterion.Check) || strings.TrimSpace(criterion.Expected) == "" || strings.TrimSpace(criterion.Text) == ""
		seen[criterion.ID] = true
		if invalid {
			out.checks = append(out.checks, types.CheckResult{
				Name:   criterion.ID,
				Status: "unverified",
				Detail: "missing check, expectation or unique criterion: " + criterion.Text,
			})
			continue
		}

		detail, status := runCriterionCheck(request, criterion, place)
		out.checks = append(out.checks, types.CheckResult{
			Name:   criterion.ID,
			Status: status,
			Detail: detail,
		})
	}

	out.decided = len(out.checks) > 0
	return out
}

// runCriterionCheck runs the check of one criterion.
//
// The check of the criterion is a script of the tree of the project, and
// the answer of the script is the answer of the criterion. A check that
// could not run leaves the criterion unverified — the absence of a proof
// is not a proof of absence.
func runCriterionCheck(request Request, criterion types.AcceptanceCriterion, place string) (string, string) {
	path := filepath.Join(place, criterion.Check)
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return "the check of the criterion is not in this tree: " + criterion.Check, "unverified"
	}

	output, code, err := runScript(request, path, place)
	if err != nil {
		return fmt.Sprintf("the check could not run: %v", err), "unverified"
	}
	if code != 0 {
		return strings.TrimSpace(output), "fail"
	}

	if strings.TrimSpace(output) != strings.TrimSpace(criterion.Expected) {
		return fmt.Sprintf("the check answered %q and the criterion expects %q",
			strings.TrimSpace(output), criterion.Expected), "fail"
	}
	return strings.TrimSpace(output), "pass"
}

// decideWithCriteria says what the verdict is when the criteria were
// checked.
//
// A criterion that could not be proved makes the verdict unverified, and
// a criterion that failed makes it fail — even when the checks of the
// project are green.
func decideWithCriteria(status string, outcome criteriaOutcome) string {
	for _, check := range outcome.checks {
		if check.Status == "fail" || status == "fail" {
			return "fail"
		}
		if check.Status != "pass" {
			status = "unverified"
		}
	}
	return status
}

// collectEvidence gathers the evidence of the work.
//
// Every artifact, every answer of a check and every answer of a
// criterion becomes evidence with a digest and a method, and the trust
// of the evidence is what the method gives it.
func collectEvidence(request Request, verdict types.Verdict, criteria criteriaOutcome, place string) []types.Evidence {
	var out []types.Evidence
	counter := 0

	next := func(kind string) string {
		counter++
		return fmt.Sprintf("EV-%03d", counter)
	}

	// The artifacts the work left behind.
	for _, artifact := range request.Task.Artifacts {
		full := filepath.Join(place, artifact)
		info, err := os.Stat(full)
		if err != nil {
			out = append(out, types.Evidence{
				ID:        next("artifact"),
				Kind:      "artifact",
				Source:    "the work of the attempt",
				RunRef:    request.Run.ID,
				Method:    "system",
				Trust:     types.TrustUnverified,
				Detail:    "the file is not there",
				CreatedAt: types.Now(),
			})
			continue
		}
		out = append(out, types.Evidence{
			ID:        next("artifact"),
			Kind:      "artifact",
			Source:    "the work of the attempt",
			RunRef:    request.Run.ID,
			Method:    "system",
			Trust:     types.TrustVerified,
			Digest:    digestOfFile(full),
			Path:      artifact,
			Detail:    fmt.Sprintf("%d byte(s)", info.Size()),
			CreatedAt: types.Now(),
		})
	}

	// The answer of every check of the verdict.
	for _, check := range verdict.Checks {
		trust := types.TrustVerified
		if check.Status == "skip" {
			trust = types.TrustClaimed
		}
		if check.Status == "unverified" {
			trust = types.TrustUnverified
		}
		out = append(out, types.Evidence{
			ID:        next("test-result"),
			Kind:      "test-result",
			Source:    check.Name,
			RunRef:    request.Run.ID,
			Method:    "check",
			Trust:     trust,
			Digest:    digestOfText(check.Status + ": " + check.Detail),
			Detail:    check.Status + ": " + check.Detail,
			CreatedAt: types.Now(),
		})
	}

	// The answer of every criterion, bound to the criterion it proves.
	//
	// The evidence names the criterion: the question "why do we think the
	// work is done" is answered by the evidence of the criterion, and
	// not by the verdict as a whole.
	for _, check := range criteria.checks {
		trust := types.TrustVerified
		if check.Status == "unverified" {
			trust = types.TrustUnverified
		}
		out = append(out, types.Evidence{
			ID:           next("evaluation"),
			Kind:         "evaluation",
			Source:       check.Name,
			RunRef:       request.Run.ID,
			CriterionRef: check.Name,
			Method:       "check",
			Trust:        trust,
			Digest:       digestOfText(check.Status + ": " + check.Detail),
			Detail:       check.Status + ": " + check.Detail,
			CreatedAt:    types.Now(),
		})
	}

	// The change the work made.
	//
	// The change is the evidence of the work: the diff says what the
	// attempt did, and the digest of the diff says that the change the
	// person reads is the change that happened.
	if request.Delivery != nil && request.Delivery.Diff != "" {
		out = append(out, types.Evidence{
			ID:        next("diff"),
			Kind:      "diff",
			Source:    "the work of the attempt",
			RunRef:    request.Run.ID,
			Method:    "system",
			Trust:     types.TrustVerified,
			Digest:    request.Delivery.DiffDigest,
			Path:      request.Delivery.Workspace,
			Detail:    fmt.Sprintf("%d file(s) changed", len(request.Delivery.Files)),
			CreatedAt: types.Now(),
		})
	}

	// The output of the harness of the agent.
	if request.Output != "" {
		out = append(out, types.Evidence{
			ID:        next("log"),
			Kind:      "log",
			Source:    "the harness of the agent",
			RunRef:    request.Run.ID,
			Method:    "system",
			Trust:     types.TrustClaimed,
			Digest:    digestOfText(request.Output),
			Detail:    "what the agent of the task answered",
			CreatedAt: types.Now(),
		})
	}

	return out
}

// digestOfFile says the digest of a file.
func digestOfFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return digestOfText(string(data))
}

// digestOfText says the digest of a text.
func digestOfText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

// The measures of the risk, read out of the task.
//
// The ambiguity of the task is how many walls it has: a task that waits
// for three other tasks is a task whose meaning is not yet clear.
func ambiguityOf(request Request) int {
	ambiguity := len(request.Task.DependsOn) * 2
	if request.Requirement == nil {
		ambiguity += 2
	}
	if len(request.Task.Criteria) == 0 && (request.Requirement == nil ||
		len(request.Requirement.Criteria) == 0) {
		ambiguity += 3
	}
	return ambiguity
}

// The harm of the operation is read out of what the task touches.
//
// A task that writes a lot of files may do much harm, and a task that
// changes the security of the project may do more.
//
// The labels that name the sensitive places of the product are not a
// weight among the others: they set a **floor** of the risk. A task that
// touches the security of the product or the production of it is not a
// small operation because the checks of the project are green — the
// checks say that the change is well made, and they say nothing about
// the harm of the change.
func harmOf(request Request) int {
	harm := len(request.Task.Artifacts) / 2
	for _, label := range request.Task.Labels {
		switch label {
		case "security", "secrets", "production", "infra":
			harm += 8
		}
	}
	return harm
}

// The floor of the risk, read out of the labels of the task.
//
// The floor is the risk that the operation has whatever else says about
// it. The operation that touches the production of the product is
// watched by a person, and the operation that touches the tests of it is
// not.
func riskFloorOf(request Request) int {
	floor := 0
	for _, label := range request.Task.Labels {
		switch label {
		case "production", "security", "secrets":
			floor = max(floor, 70)
		case "infra":
			floor = max(floor, 50)
		}
	}
	return floor
}

// The checking of the operation is read out of the checks of the task.
func checkedOf(request Request) int {
	checked := 2
	checked += len(request.Task.Checks) * 2
	if len(request.Task.Criteria) > 0 || (request.Requirement != nil && len(request.Requirement.Criteria) > 0) {
		checked += 3
	}
	if checked > 10 {
		return 10
	}
	return checked
}

// The competence of the executor is read out of the owner of the task.
//
// A task with no owner has no confirmed executor, and a task with an
// owner that is not the machine has one.
func competenceOf(request Request) int {
	if request.Task.Owner == "" {
		return 2
	}
	return 7
}

// The verifiability of the operation is read out of the verdict.
//
// A work that has a verdict has a way to verify it, and a work without
// one does not.
func verifiableOf(request Request) int {
	if request.Verifier == nil {
		return 2
	}
	return 8
}

// runScript runs the script of a check and says what it answered.
//
// The script of a check is a script of the tree of the project, and it
// is run the way the checks of the project are run: the answer of the
// script is the answer of the check.
func runScript(request Request, path string, place string) (string, int, error) {
	timeout := request.Timeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	parent := request.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	rel, err := filepath.Rel(place, path)
	if err != nil {
		return "", -1, err
	}
	var output []byte
	if request.PodCheck != nil {
		output, err = request.PodCheck(ctx, place, rel)
	} else {
		output, err = executor.RunCheck(ctx, place, rel)
	}
	if err == nil {
		return string(output), 0, nil
	}
	if errors.Is(err, context.DeadlineExceeded) || len(output) == 0 {
		return "", -1, err
	}
	return string(output), 1, nil
}
