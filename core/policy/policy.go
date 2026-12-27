// Package policy decides what the machine may do on its own.
//
// There is no single switch of autonomy in this system. Every capability
// has its own policy, and the policy of an operation is decided by the
// risk of that operation.
//
// The risk of an operation is a function of six things:
//
//   - how ambiguous the task is;
//   - how much harm the operation may do;
//   - how easily the action can be undone;
//   - how well the assumptions of the operation are checked;
//   - how good the confirmed competence of the executor is;
//   - whether there is an independent way to verify the result.
//
// The score of the risk picks the row of the matrix, and the decision
// carries the reason with it: the person of the machine reads why the
// system chose that amount of autonomy, and why it did not recommend a
// change.
//
// The package is separate because the decision is worth a test of its
// own: a policy that is never tested is a policy that drifts.
package policy

import (
	"opencode-initializer/core/types"
)

// Request is what the policy is asked about.
type Request struct {
	// Capability is what the operation wants to do.
	Capability string

	// Ambiguity is how unclear the task is: 0 is clear, 10 is not
	// clear at all.
	Ambiguity int

	// Harm is how much damage the operation may do: 0 is nothing, 10 is
	// the worst.
	Harm int

	// Reversible says how easily the action can be undone: 10 is easily,
	// 0 is not at all.
	Reversible int

	// Checked says how well the assumptions of the operation are checked:
	// 10 is checked, 0 is not checked at all.
	Checked int

	// Competence is the confirmed competence of the executor: 10 is
	// confirmed, 0 is not confirmed at all.
	Competence int

	// Verifiable says whether there is an independent way to verify the
	// result: 10 is there, 0 is not.
	Verifiable int

	// Executor is who does the work. It is used in the reason, and it is
	// what the competence of the operation is about.
	Executor string

	// Floor is the risk that the operation has whatever else says about
	// it.
	//
	// The operation that touches the production of the product is
	// watched by a person, and the checks of the project — green as they
	// are — say nothing about the harm of the change.
	Floor int

	// Rights is the configuration the organization wrote.
	//
	// The rights are the decision of the organization, and the decision
	// of the organization outranks the matrix of the core: the matrix is
	// the default of the machine, and the rights are the rule of the
	// people who own it.
	Rights *types.Rights

	// Labels are the labels of the task the operation is about.
	Labels []string
}

// Decision is the answer of the policy.
type Decision struct {
	// Allowed says whether the operation may go on.
	Allowed bool

	// ApprovalNeeded says whether a person must approve the operation
	// before it goes on.
	ApprovalNeeded bool

	// Risk is the score of the risk of the operation: 0 is the least
	// risky, 100 is the most.
	Risk int

	// Reason says why the system decided that way. The person of the
	// machine reads it, and a decision without a reason is a decision
	// that cannot be argued with.
	Reason string
}

// The boundaries of the score of the risk.
//
// The risk of an operation is the sum of what it may cost, minus what
// makes it safe. An operation that is easy to undo, well checked, done
// by a confirmed executor and verifiable afterwards is not a risky
// operation, even when it is an operation that matters.
const (
	riskMax = 100

	// The risk above which a person must approve the operation.
	riskApprovalAbove = 60

	// The risk above which the operation is refused.
	riskRefuseAbove = 90
)

// The capabilities that are never done without a person.
//
// The merge of a change, the change of the security policy and the
// release into production are the decisions of the organization, and the
// organization decides them: the machine prepares them, and a person
// takes them.
var alwaysApproved = map[string]bool{
	types.CapabilityMerge:   true,
	types.CapabilityDeploy:  true,
	types.CapabilitySecrets: true,
}

// The capabilities that are never refused.
//
// Reading, thinking, planning and testing do no harm to the world, and
// a system that refuses to think is a system that cannot help.
var alwaysAllowed = map[string]bool{
	types.CapabilityResearch:  true,
	types.CapabilitySpecify:   true,
	types.CapabilityArchitect: true,
	types.CapabilityPlan:      true,
	types.CapabilityTest:      true,
}

// Decide says what the machine may do about the operation.
//
// The decision is one of three: the operation may go on, the operation
// may go on when a person approves it, or the operation is refused.
//
// The reason is always there. A decision without a reason cannot be
// argued with, and a person who cannot argue with the machine cannot
// trust it either.
func Decide(request Request) Decision {
	capability := request.Capability

	// The capability that is not known is refused.
	//
	// A capability that the policy does not know is a capability that
	// nobody thought about, and the cost of a capability that nobody
	// thought about is paid by the organization.
	if !known(capability) {
		return Decision{
			Allowed: false,
			Risk:    riskMax,
			Reason: "the capability " + capability + " is not known to the policy: " +
				"the machine does not do what nobody thought about",
		}
	}

	// The rule of the organization outranks the matrix of the core.
	//
	// The matrix is the default of the machine, and the rights are the
	// rule of the people who own it: the person of the machine writes
	// the rights, and the machine keeps them.
	if decision, found := byRights(request); found {
		return decision
	}

	// The capability that is never refused.
	if alwaysAllowed[capability] {
		return Decision{
			Allowed: true,
			Reason: "the capability " + capability +
				" does no harm to the world, and the machine may do it",
		}
	}

	risk := riskOf(request)
	if request.Floor > risk {
		risk = request.Floor
	}
	reason := reasonOf(request, risk)

	// The capability that is never done without a person.
	if alwaysApproved[capability] {
		return Decision{
			Allowed:        false,
			ApprovalNeeded: true,
			Risk:           risk,
			Reason:         "the capability " + capability + " is the decision of the organization: " + reason,
		}
	}

	switch {
	case risk >= riskRefuseAbove:
		return Decision{
			Allowed: false,
			Risk:    risk,
			Reason:  "the risk of the operation is " + itoa(risk) + " and it is too much: " + reason,
		}
	case risk >= riskApprovalAbove:
		return Decision{
			Allowed:        false,
			ApprovalNeeded: true,
			Risk:           risk,
			Reason:         "the risk of the operation is " + itoa(risk) + " and a person must approve it: " + reason,
		}
	default:
		return Decision{
			Allowed: true,
			Risk:    risk,
			Reason:  "the risk of the operation is " + itoa(risk) + " and the machine may do it: " + reason,
		}
	}
}

// byRights reads the decision of the organization.
//
// The rule that names the capability and the labels of the task is the
// rule that counts. The rule that names the capability alone is the rule
// for every task.
//
// The decision carries the reason of the rule: a person who reads why
// the machine did not do what it could have done understands the machine
// a little better, and a person who does not read it keeps the rule
// because he was told so.
func byRights(request Request) (Decision, bool) {
	if request.Rights == nil {
		return Decision{}, false
	}

	for _, right := range request.Rights.Rules {
		if right.Capability != request.Capability {
			continue
		}
		if !matchesLabels(right.Labels, request.Labels) {
			continue
		}

		reason := right.Reason
		if reason == "" {
			reason = "the rule of the organization says so"
		} else {
			reason = "the rule of the organization says so: " + reason
		}

		switch right.Decision {
		case types.RightAllow:
			return Decision{
				Allowed: true,
				Risk:    right.RiskFloor,
				Reason:  reason,
			}, true
		case types.RightAsk:
			return Decision{
				Allowed:        false,
				ApprovalNeeded: true,
				Risk:           right.RiskFloor,
				Reason:         reason,
			}, true
		case types.RightRefuse:
			return Decision{
				Allowed: false,
				Risk:    right.RiskFloor,
				Reason:  reason,
			}, true
		}
	}

	// The default of the organization, when the rule names nothing.
	switch request.Rights.Default {
	case types.RightAsk:
		return Decision{
			Allowed:        false,
			ApprovalNeeded: true,
			Reason:         "the organization asks a person about the capabilities that no rule names",
		}, true
	case types.RightRefuse:
		return Decision{
			Allowed: false,
			Reason:  "the organization refuses the capabilities that no rule names",
		}, true
	}
	return Decision{}, false
}

// matchesLabels says whether the rule is about the task.
//
// The rule with no labels is about every task, and the rule with labels
// is about the task that carries them.
func matchesLabels(rule, task []string) bool {
	if len(rule) == 0 {
		return true
	}
	for _, want := range rule {
		found := false
		for _, have := range task {
			if want == have {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// riskOf scores the risk of the operation.
//
// The score is what the operation may cost, minus what makes it safe.
//
// The two things that raise the risk — the ambiguity of the task and the
// harm it may do — are counted at their full weight. The four things
// that lower it — how easily the action can be undone, how well the
// assumptions are checked, how good the competence of the executor is
// and whether there is an independent way to verify — are counted at
// half: they make the operation safer, but they do not make it safe.
//
// The two halves are then put on the same scale: the cost is worth 0 to
// 60, and the safety is worth 0 to 40. The score is the cost minus the
// safety, and it is cut off at the bounds.
func riskOf(request Request) int {
	ambiguity := clamp(request.Ambiguity)
	harm := clamp(request.Harm)
	reversible := clamp(request.Reversible)
	checked := clamp(request.Checked)
	competence := clamp(request.Competence)
	verifiable := clamp(request.Verifiable)

	// What the operation may cost: 0 to 100.
	//
	// The cost is counted at its full weight: the ambiguity of the task
	// and the harm it may do are the two things that decide how much
	// the operation is worth watching.
	cost := (ambiguity + harm) * 5

	// What makes it safer: 0 to 100.
	//
	// The safety is counted at half the weight: the reversibility, the
	// checking, the competence and the verifiability make the operation
	// safer, and they are four things against two — so each of them
	// counts less than the ambiguity and the harm do.
	safety := (reversible + checked + competence + verifiable) * 5 / 2

	raw := cost - safety
	if raw < 0 {
		return 0
	}
	if raw > riskMax {
		return riskMax
	}
	return raw
}

// reasonOf says what the risk is made of, in words.
//
// The reason names the three things that pushed the risk up and the
// three things that pushed it down: a decision that a person cannot
// check is a decision they cannot trust.
func reasonOf(request Request, risk int) string {
	parts := ""
	if clamp(request.Ambiguity) >= 7 {
		parts += "the task is not clear; "
	}
	if clamp(request.Harm) >= 7 {
		parts += "the operation may do much harm; "
	}
	if clamp(request.Reversible) <= 3 {
		parts += "the action cannot easily be undone; "
	}
	if clamp(request.Checked) <= 3 {
		parts += "the assumptions are not checked; "
	}
	if clamp(request.Competence) <= 3 {
		parts += "the competence of the executor is not confirmed; "
	}
	if clamp(request.Verifiable) <= 3 {
		parts += "there is no independent way to verify the result; "
	}
	if parts == "" {
		parts = "the operation is clear, harmless, reversible, checked and verifiable; "
	}
	_ = risk
	return parts
}

// known says whether the policy knows the capability.
func known(capability string) bool {
	switch capability {
	case types.CapabilityResearch, types.CapabilitySpecify, types.CapabilityArchitect,
		types.CapabilityPlan, types.CapabilityCode, types.CapabilityTest,
		types.CapabilityDependencies, types.CapabilityNetwork, types.CapabilityBranch,
		types.CapabilityPullRequest, types.CapabilityMerge, types.CapabilityDeploy,
		types.CapabilitySecrets:
		return true
	}
	return false
}

// clamp keeps the value of a measurement inside its bounds.
//
// A measurement that is out of its bounds is a measurement that was not
// made, and a measurement that was not made must not make the risk
// bigger or smaller than it is.
func clamp(value int) int {
	if value < 0 {
		return 0
	}
	if value > 10 {
		return 10
	}
	return value
}

// itoa says a number without pulling in the whole of the formatting of
// the standard library for one call.
func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}
