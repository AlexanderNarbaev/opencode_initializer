package delivery

import (
	"strings"
	"testing"

	"opencode-initializer/core/executor"
	"opencode-initializer/core/types"
)

// The request of the test.
func requestOf(t *testing.T) Request {
	t.Helper()
	return Request{
		Task: types.Task{
			ID: "T-001", Title: "The report of the week",
			RequirementRef: "REQ-001",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the report has the week",
				Check: "scripts/check-week.sh", Required: true, Status: "pass",
			}},
		},
		Requirement: &types.Requirement{
			ID: "REQ-001", Title: "The report of the week",
			Description: "The client asked for the week",
			Criteria: []types.AcceptanceCriterion{{
				ID: "AC-001", Text: "the report has the week",
				Check: "scripts/check-week.sh", Required: true, Status: "pass",
			}},
		},
		Run: types.Run{ID: "R-T-001-1", TaskRef: "T-001", Model: "the-model"},
		Approval: &types.Approval{
			ID: "AP-001", SubjectRef: "T-001", Decision: "approved",
			By: "the person of the machine", DecidedAt: "2026-12-27T00:00:00Z",
		},
		Verdict: types.Verdict{
			ID: "V-T-001", Status: "pass",
			Checks: []types.CheckResult{
				{Name: "version", Status: "pass", Detail: "version-consistency: OK"},
				{Name: "AC-001", Status: "pass", Detail: "the week is there"},
			},
		},
		Evidence: []types.Evidence{
			{ID: "EV-001", Kind: "test-result", Source: "version", Trust: "verified",
				Detail: "pass: version-consistency: OK"},
			{ID: "EV-002", Kind: "evaluation", Source: "AC-001", CriterionRef: "AC-001",
				Trust: "verified", Detail: "pass: the week is there"},
		},
		Change: executor.Delivery{
			Files: []executor.DeliveryFile{
				{Path: "report.md", Changed: "changed", Digest: "abc123", Bytes: 42},
			},
			Diff:       "+report.md\n",
			DiffDigest: "def456",
		},
	}
}

// The body of the pull request says what was done.
//
// The person who reads the pull request must see the change and the
// files of it.
func TestTheBodySaysWhatWasDone(t *testing.T) {
	body := Body(requestOf(t))

	for _, needle := range []string{
		"The report of the week",
		"The client asked for the week",
		"report.md",
		"T-001",
		"REQ-001",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("the body must say %q:\n%s", needle, body)
		}
	}
}

// The body of the pull request says how it was checked.
//
// The checks of the project and their answers are the thing that lets a
// person judge the work without running it.
func TestTheBodySaysHowItWasChecked(t *testing.T) {
	body := Body(requestOf(t))

	for _, needle := range []string{
		"How it was checked",
		"version-consistency: OK",
		"the week is there",
		"pass",
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("the body must say %q:\n%s", needle, body)
		}
	}
}

// The body of the pull request says who accepted it.
//
// The approval is the decision of a person, and the person who reads the
// pull request must see whose decision it is.
func TestTheBodySaysWhoAcceptedIt(t *testing.T) {
	body := Body(requestOf(t))

	if !strings.Contains(body, "the person of the machine") {
		t.Fatalf("the body must say who accepted it:\n%s", body)
	}
	if !strings.Contains(body, "Who accepted it") {
		t.Fatalf("the body must have the section of the acceptance:\n%s", body)
	}
}

// The body of the pull request says what was not done.
//
// The part that a machine usually leaves out: the person cannot see what
// was skipped, and the skipping is what the person wants to know.
func TestTheBodySaysWhatWasNotDone(t *testing.T) {
	request := requestOf(t)
	request.Task.Criteria = append(request.Task.Criteria, types.AcceptanceCriterion{
		ID: "AC-002", Text: "the report has the month", Required: true,
	})
	request.Task.Labels = []string{"production"}

	body := Body(request)

	if !strings.Contains(body, "What was not done") {
		t.Fatalf("the body must have the section of what was not done:\n%s", body)
	}
	if !strings.Contains(body, "AC-002") {
		t.Fatalf("the body must say the criterion that is not proved:\n%s", body)
	}
	if !strings.Contains(body, "production") {
		t.Fatalf("the body must say what the work touches:\n%s", body)
	}
}

// The body of the pull request says what the evidence is.
//
// The evidence is what the work left, and the person judges the work by
// it.
func TestTheBodySaysWhatTheEvidenceIs(t *testing.T) {
	body := Body(requestOf(t))

	for _, needle := range []string{"EV-001", "EV-002", "verified", "AC-001"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("the body must say %q:\n%s", needle, body)
		}
	}
}

// The work that nobody accepted says so.
//
// The pull request of a work that waits for a person says that it waits:
// a person must know that the work is not ready.
func TestTheWorkThatNobodyAcceptedSaysSo(t *testing.T) {
	request := requestOf(t)
	request.Approval = nil

	body := Body(request)

	if !strings.Contains(body, "Nobody yet") {
		t.Fatalf("the body must say that nobody accepted it:\n%s", body)
	}
	if !strings.Contains(body, "waits for a person") {
		t.Fatalf("the body must say that the work waits:\n%s", body)
	}
}

// The title of the pull request is the words of the person.
//
// A title that the machine made up says nothing, and the title of a pull
// request is what a person reads in the list of the pull requests.
func TestTheTitleIsTheWordsOfThePerson(t *testing.T) {
	pr := Build(requestOf(t))
	if pr.Title != "The report of the week" {
		t.Fatalf("the title must be the title of the task, got %q", pr.Title)
	}
}

// The branch of the pull request carries the identity of the task.
//
// The branch of a work that is done again is the branch of that work:
// the branch carries the change of the attempt and nothing else.
func TestTheBranchCarriesTheIdentityOfTheTask(t *testing.T) {
	pr := Build(requestOf(t))
	if pr.Branch != "aipdlc/T-001" {
		t.Fatalf("the branch must carry the identity of the task, got %q", pr.Branch)
	}
}

// The pull request carries the files and the evidence.
//
// The pull request is the record of the work, and the record says what
// the work did and what it proved.
func TestThePullRequestCarriesTheFilesAndTheEvidence(t *testing.T) {
	pr := Build(requestOf(t))

	if len(pr.Files) != 1 {
		t.Fatalf("the pull request must carry the files, got %d", len(pr.Files))
	}
	if pr.Files[0].Path != "report.md" {
		t.Fatalf("the file must be named, got %q", pr.Files[0].Path)
	}
	if len(pr.EvidenceRefs) != 2 {
		t.Fatalf("the pull request must carry the evidence, got %d", len(pr.EvidenceRefs))
	}
	if pr.ApprovalRef != "AP-001" {
		t.Fatalf("the pull request must carry the approval, got %q", pr.ApprovalRef)
	}
	if pr.RunRef != "R-T-001-1" {
		t.Fatalf("the pull request must carry the attempt, got %q", pr.RunRef)
	}
}

// The answer of a check that holds a pipe does not break the table.
//
// The table of the body is markdown, and the answer of a check may hold
// a pipe of its own.
func TestTheAnswerThatHoldsAPipeDoesNotBreakTheTable(t *testing.T) {
	request := requestOf(t)
	request.Verdict.Checks = []types.CheckResult{
		{Name: "awkward", Status: "fail", Detail: "a | b | c"},
	}

	body := Body(request)

	if strings.Contains(body, "| a | b | c |") {
		t.Fatalf("the pipe of the answer must be escaped:\n%s", body)
	}
	if !strings.Contains(body, `a \| b \| c`) {
		t.Fatalf("the pipe must be escaped:\n%s", body)
	}
}
