package cycle

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

// treeOf makes a tree of the project for the test.
//
// The tree has the checks of the project that the cycle runs, and the
// script of a criterion.
func treeOf(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "green.sh"),
		[]byte("#!/usr/bin/env bash\necho green\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "red.sh"),
		[]byte("#!/usr/bin/env bash\necho red\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// The work that the checks proved waits for a person.
//
// The work that is proved and that nobody has accepted is not done: the
// forecast of the machine does not count it, and the history of the
// machine does not learn its time.
func TestTheWorkThatIsProvedWaitsForAPerson(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{ID: "T-001", Title: "the task"},
		Root: root,
		Run:  types.Run{ID: "R-T-001-1", TaskRef: "T-001"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-001", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Status != types.TaskAwaitingApproval {
		t.Fatalf("the work that is proved must wait for a person, got %s", result.Status)
	}
}

// The work that nobody proved is not done and not waiting.
//
// The difference between "waiting for a person" and "failed" is the
// difference between a work that is proved and a work that is not.
func TestTheWorkThatNobodyProvedIsFailed(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{ID: "T-002", Title: "the task"},
		Root: root,
		Run:  types.Run{ID: "R-T-002-1", TaskRef: "T-002"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-002", RunRef: request.RunRef, Status: "unverified"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Status != "failed" {
		t.Fatalf("the work that nobody proved must be failed, got %s", result.Status)
	}
}

// The criterion that names no check is not met.
//
// The presence of a file is not the proof of a criterion, and a
// criterion without a check is a criterion that was not proved.
func TestTheCriterionWithoutACheckIsNotMet(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-003", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the work is correct", Required: true,
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-003-1", TaskRef: "T-003"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-003", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Status == types.TaskAwaitingApproval {
		t.Fatal("the work with a criterion that cannot be proved must not wait for a person")
	}

	found := false
	for _, check := range result.Verdict.Checks {
		if check.Name == "AC-001" {
			found = true
			if check.Status != "unverified" {
				t.Fatalf("the criterion without a check must be unverified, got %s", check.Status)
			}
		}
	}
	if !found {
		t.Fatal("the criterion must be in the verdict")
	}
}

// The criterion that names a check is proved by the check.
//
// The check of the criterion is a script of the tree of the project, and
// the answer of the script is the answer of the criterion.
func TestTheCriterionIsProvedByItsCheck(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-004", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the check is green", Required: true,
				Check: "scripts/green.sh", Expected: "green",
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-004-1", TaskRef: "T-004"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-004", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Status != types.TaskAwaitingApproval {
		t.Fatalf("the work with a proved criterion must wait for a person, got %s", result.Status)
	}
}

// The criterion whose check is red makes the verdict red.
//
// The checks of the project are green, and the criterion of the work is
// not: the verdict of the work says that.
func TestTheCriterionThatFailsMakesTheVerdictFail(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-005", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the check is green", Required: true,
				Check: "scripts/red.sh", Expected: "green",
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-005-1", TaskRef: "T-005"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-005", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Verdict.Status != "fail" {
		t.Fatalf("the verdict must be fail, got %s", result.Verdict.Status)
	}
	if result.Status != "failed" {
		t.Fatalf("the task must be failed, got %s", result.Status)
	}
}

// The expected answer of the criterion is checked.
//
// The check may answer with a value and not with a verdict, and the
// criterion says what it expects.
func TestTheExpectedAnswerOfTheCriterionIsChecked(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-006", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the check says green", Required: true,
				Check: "scripts/green.sh", Expected: "green",
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-006-1", TaskRef: "T-006"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-006", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Status != types.TaskAwaitingApproval {
		t.Fatalf("the criterion with the expected answer must be met, got %s", result.Status)
	}

	// The criterion that expects another answer is not met.
	result, err = Run(Request{
		Task: types.Task{
			ID: "T-007", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the check says purple", Required: true,
				Check: "scripts/green.sh", Expected: "purple",
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-007-1", TaskRef: "T-007"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-007", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Verdict.Status != "fail" {
		t.Fatalf("the criterion with the wrong expected answer must fail, got %s", result.Verdict.Status)
	}
}

// The evidence of the work is collected, and it says how much it is
// worth.
//
// The answer of a check that ran is verified; the word of a person is
// claimed; a check that was needed and did not run leaves the evidence
// unverified.
func TestTheEvidenceIsCollectedAndItSaysWhatItIsWorth(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task:   types.Task{ID: "T-008", Title: "the task"},
		Root:   root,
		Run:    types.Run{ID: "R-T-008-1", TaskRef: "T-008"},
		Output: "what the agent answered",
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{
				ID: "V-T-008", RunRef: request.RunRef, Status: "pass",
				Checks: []types.CheckResult{
					{Name: "green", Status: "pass", Detail: "the check is green"},
					{Name: "absent", Status: "unverified", Detail: "the check did not run"},
				},
			}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}

	if len(result.Evidence) < 3 {
		t.Fatalf("the evidence must be collected, got %d", len(result.Evidence))
	}

	var verified, unverified, claimed int
	for _, evidence := range result.Evidence {
		switch evidence.Trust {
		case types.TrustVerified:
			verified++
		case types.TrustUnverified:
			unverified++
		case types.TrustClaimed:
			claimed++
		}
		if evidence.ID == "" {
			t.Fatal("every evidence must have an identity")
		}
		if evidence.Method == "" {
			t.Fatal("every evidence must say how it was obtained")
		}
	}
	if verified == 0 {
		t.Fatal("the answer of a check that ran must be verified")
	}
	if unverified == 0 {
		t.Fatal("the answer of a check that did not run must be unverified")
	}
	if claimed == 0 {
		t.Fatal("the word of the agent must be claimed")
	}
}

// The evidence names the criterion it proves.
//
// The question "why do we think the work is done" is answered by the
// evidence of the criterion, and not by the verdict as a whole.
func TestTheEvidenceNamesTheCriterionItProves(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-009", Title: "the task",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-009", Text: "the check is green", Required: true,
				Check: "scripts/green.sh", Expected: "green",
			}},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-009-1", TaskRef: "T-009"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-009", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}

	found := false
	for _, evidence := range result.Evidence {
		if evidence.CriterionRef == "AC-009" {
			found = true
		}
	}
	if !found {
		t.Fatal("the evidence must name the criterion it proves")
	}
}

// The policy of the rights is asked, and its answer is carried with the
// result.
//
// The machine does not do what it may not do, and the person of the
// machine reads why.
func TestThePolicyIsAskedAndItsAnswerIsCarried(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-010", Title: "the task",
		},
		Root: root,
		Run:  types.Run{ID: "R-T-010-1", TaskRef: "T-010"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-010", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err != nil {
		t.Fatalf("the cycle must not fail: %v", err)
	}
	if result.Policy.Reason == "" {
		t.Fatal("the decision of the policy must carry a reason")
	}
	if !result.Policy.Allowed {
		t.Fatalf("the harmless work must be allowed: %s", result.Policy.Reason)
	}
}

// The task that touches the production of the product waits for a
// person.
//
// The checks of the project are green, and they say nothing about the
// harm of the change: the risk of the work has a floor, and the floor
// is set by what the work touches.
func TestTheTaskThatTouchesTheProductionWaitsForAPerson(t *testing.T) {
	root := treeOf(t)

	result, err := Run(Request{
		Task: types.Task{
			ID: "T-012", Title: "the task",
			Labels: []string{"production"},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-012-1", TaskRef: "T-012"},
		Verifier: func(request VerifierRequest) types.Verdict {
			return types.Verdict{ID: "V-T-012", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err == nil {
		t.Fatal("the work that touches the production must wait for a person")
	}
	if !result.Policy.ApprovalNeeded {
		t.Fatalf("the work that touches the production must ask for a person: %+v", result.Policy)
	}
	if result.Policy.Risk < 60 {
		t.Fatalf("the risk of the work that touches the production must be high, got %d", result.Policy.Risk)
	}
}

// The work that the policy refuses does not happen.
//
// The cycle stops at the first step that cannot be done, and the reason
// is carried with the result.
func TestTheWorkThatThePolicyRefusesDoesNotHappen(t *testing.T) {
	root := treeOf(t)

	verifierCalled := false
	result, err := Run(Request{
		Task: types.Task{
			ID: "T-011", Title: "the task",
			Labels: []string{"production"},
		},
		Root: root,
		Run:  types.Run{ID: "R-T-011-1", TaskRef: "T-011"},
		Verifier: func(request VerifierRequest) types.Verdict {
			verifierCalled = true
			return types.Verdict{ID: "V-T-011", RunRef: request.RunRef, Status: "pass"}
		},
	})
	if err == nil {
		t.Fatal("the refused work must be an error")
	}
	if verifierCalled {
		t.Fatal("the checks must not run for the work that the policy refused")
	}
	if result.Status != "failed" {
		t.Fatalf("the refused work must be failed, got %s", result.Status)
	}
	if result.Verdict.Status != "fail" {
		t.Fatalf("the verdict of the refused work must be fail, got %s", result.Verdict.Status)
	}
}
