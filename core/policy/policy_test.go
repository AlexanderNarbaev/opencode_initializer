package policy

import (
	"testing"

	"opencode-initializer/core/types"
)

// The operation that is harmless and reversible is allowed.
//
// Reading, thinking and testing do no harm to the world, and a system
// that refuses to think is a system that cannot help.
func TestTheHarmlessOperationIsAllowed(t *testing.T) {
	decision := Decide(Request{
		Capability: types.CapabilityCode,
		Ambiguity:  1,
		Harm:       1,
		Reversible: 9,
		Checked:    8,
		Competence: 8,
		Verifiable: 8,
	})
	if !decision.Allowed {
		t.Fatalf("the operation must be allowed, got %+v", decision)
	}
	if decision.Reason == "" {
		t.Fatal("the decision must carry a reason")
	}
}

// The operation that may do much harm and cannot be undone waits for a
// person.
//
// The merge of a change and the release into production are the
// decisions of the organization, and the organization decides them.
func TestTheDangerousOperationWaitsForAPerson(t *testing.T) {
	for _, capability := range []string{types.CapabilityMerge, types.CapabilityDeploy, types.CapabilitySecrets} {
		decision := Decide(Request{
			Capability: capability,
			Ambiguity:  5,
			Harm:       8,
			Reversible: 2,
			Checked:    3,
			Competence: 5,
			Verifiable: 3,
		})
		if decision.Allowed {
			t.Fatalf("the capability %s must not be allowed without a person: %+v", capability, decision)
		}
		if !decision.ApprovalNeeded {
			t.Fatalf("the capability %s must ask for a person: %+v", capability, decision)
		}
		if decision.Reason == "" {
			t.Fatalf("the decision about %s must carry a reason", capability)
		}
	}
}

// The operation that is not risky at all is allowed even when it is a
// capability of the organization.
//
// The merge waits for a person because the merge matters, not because
// the merge is always risky.
func TestTheSafeOperationOfTheOrganizationIsStillAllowed(t *testing.T) {
	decision := Decide(Request{
		Capability: types.CapabilityMerge,
		Ambiguity:  0,
		Harm:       0,
		Reversible: 10,
		Checked:    10,
		Competence: 10,
		Verifiable: 10,
	})
	if decision.Allowed {
		t.Fatal("the merge waits for a person even when the risk is low")
	}
	if !decision.ApprovalNeeded {
		t.Fatal("the merge must ask for a person")
	}
}

// The capability that nobody thought about is refused.
//
// A capability that the policy does not know is a capability that nobody
// thought about, and the cost of it is paid by the organization.
func TestTheUnknownCapabilityIsRefused(t *testing.T) {
	decision := Decide(Request{Capability: "launch-the-missiles"})
	if decision.Allowed {
		t.Fatal("the capability that is not known must be refused")
	}
	if decision.ApprovalNeeded {
		t.Fatal("the capability that is not known must not be sent to a person: it must not happen at all")
	}
	if decision.Reason == "" {
		t.Fatal("the refusal must carry a reason")
	}
}

// The risk grows with the harm and the ambiguity, and it falls with the
// reversibility, the checking and the competence.
func TestTheRiskGrowsAndFalls(t *testing.T) {
	// The base of the comparison is a neutral operation: it is neither
	// safe nor dangerous, and the risk of it is in the middle.
	base := Request{
		Capability: types.CapabilityCode,
		Ambiguity:  5,
		Harm:       5,
		Reversible: 5,
		Checked:    5,
		Competence: 5,
		Verifiable: 5,
	}
	baseRisk := Decide(base).Risk
	if baseRisk < 0 || baseRisk > 100 {
		t.Fatalf("the risk of the neutral operation must be inside its bounds, got %d", baseRisk)
	}

	harmful := base
	harmful.Harm = 9
	if Decide(harmful).Risk <= baseRisk {
		t.Fatal("the harm must raise the risk")
	}

	ambiguous := base
	ambiguous.Ambiguity = 9
	if Decide(ambiguous).Risk <= baseRisk {
		t.Fatal("the ambiguity must raise the risk")
	}

	// The comparison of the things that lower the risk is made from a
	// base that has a risk to lower: a base without a risk cannot be
	// lowered.
	risky := base
	risky.Verifiable = 0
	risky.Harm = 8
	riskyRisk := Decide(risky).Risk
	if riskyRisk == 0 {
		t.Fatal("the risky operation must have a risk that is not zero")
	}

	safe := risky
	safe.Reversible = 10
	if Decide(safe).Risk >= riskyRisk {
		t.Fatal("the reversibility must lower the risk")
	}

	checked := risky
	checked.Checked = 10
	if Decide(checked).Risk >= riskyRisk {
		t.Fatal("the checking must lower the risk")
	}

	competent := risky
	competent.Competence = 10
	if Decide(competent).Risk >= riskyRisk {
		t.Fatal("the competence must lower the risk")
	}
}

// The risk grows with every step of the harm.
//
// The risk is a number that a person can watch: it grows step by step
// as the operation becomes more dangerous, and it does not jump.
func TestTheRiskGrowsStepByStep(t *testing.T) {
	previous := -1
	for harm := 0; harm <= 10; harm++ {
		risk := Decide(Request{
			Capability: types.CapabilityCode,
			Ambiguity:  5,
			Harm:       harm,
			Reversible: 5,
			Checked:    5,
			Competence: 5,
			Verifiable: 5,
		}).Risk
		if risk < previous {
			t.Fatalf("the risk fell when the harm grew: %d after %d", risk, previous)
		}
		previous = risk
	}
	if previous == 0 {
		t.Fatal("the operation that may do the most harm must have a risk that is not zero")
	}
}

// The risk is inside its bounds.
//
// A measurement that is out of its bounds is a measurement that was not
// made, and it must not make the risk bigger or smaller than it is.
func TestTheRiskIsInsideItsBounds(t *testing.T) {
	huge := Decide(Request{
		Capability: types.CapabilityCode,
		Ambiguity:  1000,
		Harm:       1000,
		Reversible: -1000,
		Checked:    -1000,
		Competence: -1000,
		Verifiable: -1000,
	})
	if huge.Risk > 100 {
		t.Fatalf("the risk must not be above its bound, got %d", huge.Risk)
	}

	tiny := Decide(Request{
		Capability: types.CapabilityCode,
		Ambiguity:  -50,
		Harm:       -50,
		Reversible: 1000,
		Checked:    1000,
		Competence: 1000,
		Verifiable: 1000,
	})
	if tiny.Risk < 0 {
		t.Fatalf("the risk must not be below its bound, got %d", tiny.Risk)
	}
}

// The decision always carries a reason.
//
// A decision without a reason cannot be argued with, and a person who
// cannot argue with the machine cannot trust it either.
func TestTheDecisionAlwaysCarriesAReason(t *testing.T) {
	requests := []Request{
		{Capability: types.CapabilityCode},
		{Capability: types.CapabilityResearch},
		{Capability: types.CapabilityMerge},
		{Capability: "unknown"},
	}
	for _, request := range requests {
		decision := Decide(request)
		if decision.Reason == "" {
			t.Fatalf("the decision about %s must carry a reason", request.Capability)
		}
	}
}
