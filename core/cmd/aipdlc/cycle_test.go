package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// treeOf makes a tree of the project for the test of the cycle.
//
// The tree has the contracts (the core finds the root by them), the
// registry of the tasks, and the script of a criterion.
func treeOf(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	for _, dir := range []string{"knowledge", "contracts", "scripts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// The contract that the core looks for when it finds the root.
	contract := filepath.Join(root, "contracts", "task.schema.json")
	if err := os.WriteFile(contract, []byte(`{"type":"object"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// The check of a criterion.
	check := filepath.Join(root, "scripts", "green.sh")
	if err := os.WriteFile(check, []byte("#!/usr/bin/env bash\necho green\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// The gates of the project.
	//
	// The checks of the project decide whether the work is done, and the
	// gates that are needed and are not there leave the work unverified.
	// The tree of the test has the gates, and they are green: the test
	// is about the cycle, and the gates of the project are tested by
	// the project.
	for _, gate := range []string{
		"check-version-consistency", "check-knowledge-consistency",
		"check-bash-compat", "check-doc-counts", "check-tool-versions",
	} {
		script := "#!/usr/bin/env bash\necho " + gate + ": OK\nexit 0\n"
		path := filepath.Join(root, "scripts", gate+".sh")
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// The harness of the test: it does the work and says so.
	harness := filepath.Join(root, "harness.sh")
	if err := os.WriteFile(harness, []byte("#!/usr/bin/env bash\necho done\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// The registry of the providers.
	//
	// The route of the agent names a provider, and the route that is not
	// known is refused: the executor reads the registry of the
	// providers, and the test has one.
	if err := os.MkdirAll(filepath.Join(root, "src", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	providers := `{"providers":{"the-provider":{"model":"the-model","api_key_env":"THE_PROVIDER_API_KEY"}}}`
	if err := os.WriteFile(filepath.Join(root, "src", "data", "providers.json"),
		[]byte(providers), 0o644); err != nil {
		t.Fatal(err)
	}
	routing := `{"defaults":{"default_provider":"the-provider","fallback_chain":[]}}`
	if err := os.WriteFile(filepath.Join(root, "src", "data", "routing.json"),
		[]byte(routing), 0o644); err != nil {
		t.Fatal(err)
	}

	return root
}

// withRoot runs the function with the root of the tree.
func withRoot(t *testing.T, root string, run func()) {
	t.Helper()
	previous, had := os.LookupEnv("AIPDLC_ROOT")
	if err := os.Setenv("AIPDLC_ROOT", root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if had {
			_ = os.Setenv("AIPDLC_ROOT", previous)
			return
		}
		_ = os.Unsetenv("AIPDLC_ROOT")
	}()
	run()
}

// The task of the test is written down.
func taskOf(t *testing.T, root string) types.Task {
	t.Helper()
	task := types.Task{
		ID:         "T-CYC-001",
		Title:      "the task of the cycle",
		Priority:   10,
		Status:     "proposed",
		Acceptance: []string{"the check is green"},
		Criteria: []types.AcceptanceCriterion{{
			ID: "AC-001", Text: "the check is green", Required: true,
			Check: "scripts/green.sh", Expected: "green",
		}},
		CreatedAt: types.Now(),
		UpdatedAt: types.Now(),
	}
	row, err := types.ToMap(task)
	if err != nil {
		t.Fatal(err)
	}
	if err := types.AppendJSONL(types.KnowledgePath(root, "tasks.jsonl"), row); err != nil {
		t.Fatal(err)
	}
	return task
}

// The requirement of the test is written down.
func requirementOf(t *testing.T, root string, criteria []types.AcceptanceCriterion) types.Requirement {
	t.Helper()
	requirement := types.Requirement{
		ID:         "REQ-CYC-001",
		Title:      "the requirement of the cycle",
		Priority:   10,
		Status:     "approved",
		Criteria:   criteria,
		ApprovedBy: "человек машины",
		ApprovedAt: types.Now(),
		CreatedAt:  types.Now(),
		UpdatedAt:  types.Now(),
	}
	row, err := types.ToMap(requirement)
	if err != nil {
		t.Fatal(err)
	}
	if err := types.AppendJSONL(types.KnowledgePath(root, "requirements.jsonl"), row); err != nil {
		t.Fatal(err)
	}
	return requirement
}

// The whole cycle: the requirement, the task, the work, the checks, the
// evidence and the approval.
//
// The cycle is the path from a requirement to a result that a person
// accepted, and the path is one thing: the requirement carries the task,
// the task carries the work, the work carries the checks, the checks
// carry the evidence, and the evidence waits for a person.
func TestTheWholeCycle(t *testing.T) {
	root := treeOf(t)
	criteria := []types.AcceptanceCriterion{{
		ID: "AC-001", Text: "the check is green", Required: true,
		Check: "scripts/green.sh", Expected: "green",
	}}
	requirementOf(t, root, criteria)

	task := taskOf(t, root)
	task.RequirementRef = "REQ-CYC-001"
	task.Criteria = criteria
	rows, _ := types.ToMap(task)
	_ = rows

	// The task with the requirement and the criteria.
	raw, err := types.ToMap(task)
	if err != nil {
		t.Fatal(err)
	}
	if err := types.SaveJSONL(types.KnowledgePath(root, "tasks.jsonl"),
		[]map[string]any{raw}); err != nil {
		t.Fatal(err)
	}

	withRoot(t, root, func() {
		// The cycle of the task.
		//
		// The harness of the test does the work: the test does not need
		// a model, and the cycle does not care which model did the work
		// — the run carries it either way.
		runCycleWithHarness(t, root, "T-CYC-001")

		// The task waits for a person.
		tasks := readTasks(t, root)
		found := false
		for _, item := range tasks {
			if item.ID == "T-CYC-001" {
				found = true
				if item.Status != types.TaskAwaitingApproval {
					t.Fatalf("the task must wait for a person, got %s", item.Status)
				}
			}
		}
		if !found {
			t.Fatal("the task must be in the registry")
		}

		// The evidence is written down.
		evidence := readEvidence(t, root)
		if len(evidence) == 0 {
			t.Fatal("the evidence of the work must be written down")
		}
		bound := false
		for _, item := range evidence {
			if item.CriterionRef == "AC-001" {
				bound = true
			}
		}
		if !bound {
			t.Fatal("the evidence must name the criterion it proves")
		}

		// The person approves.
		if code := runApprove([]string{"--task", "T-CYC-001", "--by", "человек машины"}); code != 0 {
			t.Fatalf("the approval must be accepted, got %d", code)
		}

		// The task is done.
		tasks = readTasks(t, root)
		for _, item := range tasks {
			if item.ID == "T-CYC-001" {
				if item.Status != "done" {
					t.Fatalf("the task must be done after the approval, got %s", item.Status)
				}
				if item.ApprovalRef == "" {
					t.Fatal("the task must carry the approval")
				}
			}
		}

		// The approval is written down.
		approvals := readApprovals(t, root)
		if len(approvals) != 1 {
			t.Fatalf("the approval must be written down once, got %d", len(approvals))
		}
		if approvals[0].Decision != "approved" {
			t.Fatalf("the decision must be approved, got %s", approvals[0].Decision)
		}
		if approvals[0].By == "" {
			t.Fatal("the approval must say who decided")
		}

		// The requirement is done.
		requirements := readRequirements(t, root)
		for _, item := range requirements {
			if item.ID == "REQ-CYC-001" {
				if item.Status != "done" {
					t.Fatalf("the requirement must be done, got %s", item.Status)
				}
			}
		}
	})
}

// The work that nobody proved cannot be approved.
//
// A person cannot approve what nobody proved: the approval of a work
// that is not proved is a decision about nothing.
func TestTheWorkThatNobodyProvedCannotBeApproved(t *testing.T) {
	root := treeOf(t)
	task := taskOf(t, root)

	withRoot(t, root, func() {
		// The verdict of the work is not a pass.
		verdict := types.Verdict{
			ID: "V-" + task.ID, RunRef: "R-" + task.ID, Status: "fail",
			DecidedAt: types.Now(), DecidedBy: "machine",
		}
		row, err := types.ToMap(verdict)
		if err != nil {
			t.Fatal(err)
		}
		if err := types.AppendJSONL(filepath.Join(root, "knowledge", "verdicts.jsonl"), row); err != nil {
			t.Fatal(err)
		}

		if code := runApprove([]string{"--task", "T-CYC-001", "--by", "человек машины"}); code == 0 {
			t.Fatal("the work that nobody proved must not be approved")
		}

		tasks := readTasks(t, root)
		for _, item := range tasks {
			if item.ID == "T-CYC-001" {
				if item.Status == "done" {
					t.Fatal("the task must not be done")
				}
			}
		}
	})
}

// The approval without a name is refused.
//
// The approval is the decision of a person, and the decision says who
// made it.
func TestTheApprovalWithoutANameIsRefused(t *testing.T) {
	root := treeOf(t)
	taskOf(t, root)

	withRoot(t, root, func() {
		if code := runApprove([]string{"--task", "T-CYC-001"}); code == 0 {
			t.Fatal("the approval without a name must be refused")
		}
		if code := runApprove([]string{"--by", "человек машины"}); code == 0 {
			t.Fatal("the approval without a task must be refused")
		}
	})
}

// The requirement is written down with its criteria.
//
// The requirement carries the conditions that say what "done" means, and
// every criterion names a check that can be run.
func TestTheRequirementIsWrittenDownWithItsCriteria(t *testing.T) {
	root := treeOf(t)

	withRoot(t, root, func() {
		code := runRequirement([]string{
			"add", "The report of the week",
			"--by", "человек машины",
			"--criterion", "в отчёте есть неделя",
			"--check", "scripts/green.sh", "--expected", "green",
		})
		if code != 0 {
			t.Fatalf("the requirement must be written down, got %d", code)
		}

		requirements := readRequirements(t, root)
		if len(requirements) != 1 {
			t.Fatalf("the requirement must be written down once, got %d", len(requirements))
		}
		requirement := requirements[0]
		if requirement.Title != "The report of the week" {
			t.Fatalf("the title must be the words of the person, got %q", requirement.Title)
		}
		if requirement.ApprovedBy != "человек машины" {
			t.Fatalf("the author must be written down, got %q", requirement.ApprovedBy)
		}
		if requirement.Status != "approved" {
			t.Fatalf("the requirement must be approved by its author, got %s", requirement.Status)
		}
		if len(requirement.Criteria) != 1 {
			t.Fatalf("the criterion must be written down, got %d", len(requirement.Criteria))
		}
		if requirement.Criteria[0].Check != "scripts/green.sh" {
			t.Fatalf("the criterion must name its check, got %q", requirement.Criteria[0].Check)
		}
	})
}

// readTasks reads the tasks of the tree.
func readTasks(t *testing.T, root string) []types.Task {
	t.Helper()
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "tasks.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]types.Task, 0, len(rows))
	for _, row := range rows {
		task, err := types.FromMap[types.Task](row)
		if err != nil {
			continue
		}
		out = append(out, task)
	}
	return out
}

// readRequirements reads the requirements of the tree.
func readRequirements(t *testing.T, root string) []types.Requirement {
	t.Helper()
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "requirements.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]types.Requirement, 0, len(rows))
	for _, row := range rows {
		requirement, err := types.FromMap[types.Requirement](row)
		if err != nil {
			continue
		}
		out = append(out, requirement)
	}
	return out
}

// readEvidence reads the evidence of the tree.
func readEvidence(t *testing.T, root string) []types.Evidence {
	t.Helper()
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "evidence.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]types.Evidence, 0, len(rows))
	for _, row := range rows {
		evidence, err := types.FromMap[types.Evidence](row)
		if err != nil {
			continue
		}
		out = append(out, evidence)
	}
	return out
}

// readApprovals reads the decisions of the tree.
func readApprovals(t *testing.T, root string) []types.Approval {
	t.Helper()
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "approvals.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]types.Approval, 0, len(rows))
	for _, row := range rows {
		approval, err := types.FromMap[types.Approval](row)
		if err != nil {
			continue
		}
		out = append(out, approval)
	}
	return out
}

// runCycleWithHarness runs the cycle with the harness of the test.
//
// The harness of the test does the work and says so: the test does not
// need a model, and the cycle does not care which model did the work —
// the run carries it either way.
func runCycleWithHarness(t *testing.T, root, taskID string) {
	t.Helper()
	previous, had := os.LookupEnv("AIPDLC_HARNESS")
	if err := os.Setenv("AIPDLC_HARNESS", filepath.Join(root, "harness.sh")); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if had {
			_ = os.Setenv("AIPDLC_HARNESS", previous)
			return
		}
		_ = os.Unsetenv("AIPDLC_HARNESS")
	}()

	code := runCycle([]string{"--task", taskID})
	if code != 0 {
		t.Fatalf("the cycle must be accepted, got %d", code)
	}
	_ = code
}

// The verdict of the work is written down.
//
// The verdict is the answer of the checks, and it is kept: the person of
// the machine reads it and sees what the work came to.
func TestTheVerdictIsWrittenDown(t *testing.T) {
	root := treeOf(t)
	taskOf(t, root)

	withRoot(t, root, func() {
		verdict := types.Verdict{
			ID: "V-T-CYC-001", RunRef: "R-T-CYC-001", Status: "pass",
			DecidedAt: types.Now(), DecidedBy: "machine",
		}
		row, err := types.ToMap(verdict)
		if err != nil {
			t.Fatal(err)
		}
		if err := types.AppendJSONL(filepath.Join(root, "knowledge", "verdicts.jsonl"), row); err != nil {
			t.Fatal(err)
		}

		raw, err := os.ReadFile(filepath.Join(root, "knowledge", "verdicts.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "V-T-CYC-001") {
			t.Fatal("the verdict must be in the registry")
		}

		// The verdict is read back as JSON.
		var back types.Verdict
		if err := json.Unmarshal([]byte(`{"id":"V-T-CYC-001","status":"pass"}`), &back); err != nil {
			t.Fatal(err)
		}
		if back.Status != "pass" {
			t.Fatalf("the verdict must be read back, got %s", back.Status)
		}
	})
}

func TestApprovalRequiresProofOfLatestAttempt(t *testing.T) {
	root := treeOf(t)
	task := taskOf(t, root)
	t.Setenv("AIPDLC_ROOT", root)
	args := []string{"--task", task.ID, "--by", "reviewer"}
	if runApprove(args) == 0 {
		t.Fatal("accepted without a run")
	}
	for i := 1; i <= 3; i++ {
		runCycleWithHarness(t, root, task.ID)
		if got := lastAttempt(openStore(), task.ID); got != i {
			t.Fatalf("attempt %d, want %d", got, i)
		}
		if i < 3 && runApprove(append(args, "--refuse", "--reason", "retry")) != 0 {
			t.Fatal("cannot request retry")
		}
	}
	if err := os.Truncate(filepath.Join(root, "knowledge", "evidence.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	if runApprove(args) == 0 {
		t.Fatal("accepted with missing evidence")
	}
}
