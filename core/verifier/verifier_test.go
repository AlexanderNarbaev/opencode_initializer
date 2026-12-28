package verifier

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

// The acceptance of the task is checked by the artifacts of the task.
//
// The acceptance says what "done" means, and the artifacts say what the
// work leaves behind. A task that leaves what it promised has met its
// acceptance; a task that does not has not.
func TestTheAcceptanceIsCheckedByTheArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "the-work.txt"), []byte("done"), 0o644); err != nil {
		t.Fatal(err)
	}

	task := types.Task{
		ID:         "T-001",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
		Artifacts:  []string{"the-work.txt"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "pass" {
		t.Fatalf("the task leaves what it promised, got %s: %s", result.Status, result.Detail)
	}
}

// The task that does not leave what it promised has not met its
// acceptance.
//
// A verdict that says "pass" for a task that left nothing is a verdict
// that says nothing.
func TestTheTaskThatLeavesNothingHasNotMetItsAcceptance(t *testing.T) {
	root := t.TempDir()

	task := types.Task{
		ID:         "T-002",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
		Artifacts:  []string{"the-work.txt"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "fail" {
		t.Fatalf("the task left nothing, got %s: %s", result.Status, result.Detail)
	}
}

// The task that promises nothing and leaves nothing is not a failure.
//
// It is a task with nothing to say, and the check says so — a check
// that fails a task that has nothing to say is a check that is wrong.
func TestTheTaskWithNothingToSayIsNotAFailure(t *testing.T) {
	root := t.TempDir()

	task := types.Task{
		ID:         "T-003",
		Title:      "the task",
		Acceptance: []string{"the work is done"},
	}

	result := checkAcceptance(Request{Root: root, Task: task})
	if result.Status != "skip" {
		t.Fatalf("the task has nothing to check, got %s: %s", result.Status, result.Detail)
	}
}

// The rule of a lesson that a person confirmed is a check that the
// machine runs.
//
// The lesson is applied, and not only written down: the rule names a
// check of the project, and the check runs with every verdict. A rule
// that cannot be run is a rule that is not applied, and a lesson that
// is not applied is a lesson that was written down and forgot.
func TestTheRuleOfTheLessonIsACheckThatRuns(t *testing.T) {
	root := t.TempDir()
	knowledge := filepath.Join(root, "knowledge")
	if err := os.MkdirAll(knowledge, 0o755); err != nil {
		t.Fatal(err)
	}

	// The check of the rule.
	script := filepath.Join(root, "the-check.sh")
	if err := os.WriteFile(script, []byte("#!/usr/bin/env bash\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// The rule of the lesson.
	rule := map[string]any{
		"id":         "RULE-001",
		"text":       "the check of the lesson runs",
		"script":     "the-check.sh",
		"lesson_ref": "L-001",
	}
	line, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(knowledge, "rules.jsonl"),
		append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	rules := rulesFromTree(root)
	if len(rules) != 1 {
		t.Fatalf("the rule of the lesson must be read, got %d", len(rules))
	}
	if rules[0].Script != "the-check.sh" {
		t.Fatalf("the rule must name the check, got %q", rules[0].Script)
	}
}

// The rule that names no check is not run.
//
// A rule without a check is a wish, and a wish that is run as a check
// is a check that fails for a reason that nobody can fix.
func TestTheRuleWithoutACheckIsNotRun(t *testing.T) {
	root := t.TempDir()
	knowledge := filepath.Join(root, "knowledge")
	if err := os.MkdirAll(knowledge, 0o755); err != nil {
		t.Fatal(err)
	}

	line := []byte(`{"id":"RULE-001","text":"a wish","lesson_ref":"L-001"}` + "\n")
	if err := os.WriteFile(filepath.Join(knowledge, "rules.jsonl"), line, 0o644); err != nil {
		t.Fatal(err)
	}

	if rules := rulesFromTree(root); len(rules) != 0 {
		t.Fatalf("the rule without a check must not be run, got %d", len(rules))
	}
}

// The check that is needed and did not run is not a pass.
//
// The old way of this was to let a check that did not run be a "skip",
// and to let a verdict with a skip be a "pass". The result was a verdict
// that said the work is good when nobody checked it: the check of the
// house of the project was not in the tree, and the verdict said "pass".
//
// The absence of a proof is not a proof of absence. A work that is not
// checked is not a work that is proved, and the verdict says so.
func TestTheCheckThatDidNotRunIsNotAPass(t *testing.T) {
	root := t.TempDir()

	// The checks of the project are a configuration, and the tree of
	// the test names one that is needed and is not there.
	writeGates(t, root, `{"gates":[{"name":"version","script":"scripts/check-version.sh","needed":true}]}`)

	verdict := Verify(Request{
		Task: types.Task{ID: "T-100", Title: "the task"},
		Root: root,
	})

	for _, check := range verdict.Checks {
		if check.Name == "version" {
			if check.Status != "unverified" {
				t.Fatalf("the check that is needed and did not run must be unverified, got %s", check.Status)
			}
		}
	}

	if verdict.Status == "pass" {
		t.Fatalf("the verdict of a work that nobody checked must not be pass: %+v", verdict.Checks)
	}
}

// The check that may be absent is skipped, and it does not spoil the
// verdict.
//
// A machine that has no mirror has not failed anything: the check of
// the tools of the language is not needed, and its absence is said and
// not punished.
func TestTheCheckThatMayBeAbsentDoesNotSpoilTheVerdict(t *testing.T) {
	checks := []types.CheckResult{
		{Name: "version", Status: "pass"},
		{Name: "action-pinning", Status: "skip"},
	}
	if got := decide(checks); got != "pass" {
		t.Fatalf("the verdict must be pass, got %s", got)
	}
}

// The check that was skipped and was needed says so.
//
// The verdict of a work that nobody checked is not a pass, and the
// difference between "skip" and "unverified" is the difference between a
// check that was allowed not to run and a check that was required.
func TestTheCheckThatWasNeededAndWasSkippedIsUnverified(t *testing.T) {
	checks := []types.CheckResult{
		{Name: "version", Status: "unverified"},
	}
	if got := decide(checks); got != "unverified" {
		t.Fatalf("the verdict must be unverified, got %s", got)
	}
}

// The check that failed is a failed verdict.
func TestTheCheckThatFailedIsAFailedVerdict(t *testing.T) {
	checks := []types.CheckResult{
		{Name: "version", Status: "pass"},
		{Name: "doc-links", Status: "fail"},
	}
	if got := decide(checks); got != "fail" {
		t.Fatalf("the verdict must be fail, got %s", got)
	}
}

// writeGates writes the checks of the project into the tree.
//
// The checks are a configuration, and the tree of the test names the
// checks it wants.
func writeGates(t *testing.T, root, content string) {
	t.Helper()

	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gates.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The tree that names no checks has no checks.
//
// The checks of the project are a property of the project: the core of
// the machine runs the checks that the project names, and a project that
// names no checks has none.
func TestTheTreeThatNamesNoChecksHasNoChecks(t *testing.T) {
	root := t.TempDir()

	verdict := Verify(Request{
		Task: types.Task{ID: "T-100", Title: "the task"},
		Root: root,
	})

	if len(verdict.Checks) != 0 {
		t.Fatalf("the tree that names no checks must have none, got %d", len(verdict.Checks))
	}
}

func TestRequiredProofCannotBeReplacedWithAFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "answer"), []byte("yes"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, task := range []types.Task{
		{ID: "T-1"},
		{ID: "T-2", Acceptance: []string{"yes"}, Artifacts: []string{"answer"}},
		{ID: "T-3", Checks: []string{"missing.sh"}},
	} {
		if got := Verify(Request{Root: root, Task: task}); got.Status != "unverified" {
			t.Errorf("%s: %+v", task.ID, got)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "ok.sh"), []byte("exit 0"), 0600); err != nil {
		t.Fatal(err)
	}
	writeGates(t, root, "{")
	if got := Verify(Request{Root: root, Task: types.Task{Checks: []string{"ok.sh"}}}); got.Status == "pass" {
		t.Fatal("invalid gates passed")
	}
}

func TestUnboundAcceptanceBlocksGreenScript(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "green.sh"), []byte("echo green\n"), 0700); err != nil {
		t.Fatal(err)
	}
	task := types.Task{ID: "T-unbound", Checks: []string{"green.sh"}, Acceptance: []string{"missing report"}}
	v := Verify(Request{Root: root, Task: task})
	if v.Status != "unverified" || len(v.Checks) < 2 || v.Checks[0].Status != "pass" {
		t.Fatal(v)
	}
}
