package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"opencode-initializer/core/planner"
	"opencode-initializer/core/types"
)

// The pieces of the standard output, so that the test can take what
// was printed.
//
// The standard output of the process is replaced, and not a copy of it:
// the program that prints writes to the standard output of the process,
// and a test that replaces a copy of it takes nothing.
var (
	osStdout *os.File
	osPipe   = os.Pipe
	readAll  = io.ReadAll
)

// The plan says why every task is where it is.
//
// The order of the work is read out of the tasks every time it is asked
// for, and the person of the machine changes the priority at any
// moment. The person has to be able to see why the order is the order
// it is.
func TestThePlanSaysWhyEveryTaskIsWhereItIs(t *testing.T) {
	tasks := []types.Task{
		{ID: "T-001", Title: "the first", Priority: 10},
		{ID: "T-002", Title: "the second", Priority: 20, DependsOn: []string{"T-001"}},
	}

	plan := planner.Build(tasks, nil)

	out := captureOutput(t, func() {
		printPlanExplained(plan)
	})

	for _, wanted := range []string{
		"T-001",
		"T-002",
		"priority 10",
		"waits for T-001",
		"the machine has no history of this kind of work",
	} {
		if !strings.Contains(out, wanted) {
			t.Fatalf("the explanation must say %q, got:\n%s", wanted, out)
		}
	}
}

// The work that waits for itself is said.
//
// A circle of walls is work that can never be done, and a person who
// does not see it waits for ever.
func TestTheWorkThatWaitsForItselfIsSaid(t *testing.T) {
	tasks := []types.Task{
		{ID: "T-001", Title: "the first", Priority: 10, DependsOn: []string{"T-002"}},
		{ID: "T-002", Title: "the second", Priority: 20, DependsOn: []string{"T-001"}},
	}

	plan := planner.Build(tasks, nil)

	out := captureOutput(t, func() {
		printPlanExplained(plan)
	})

	if !strings.Contains(out, "waits for itself") {
		t.Fatalf("the circle of the walls must be said, got:\n%s", out)
	}
}

// The plan of nothing is said, and not nothing at all.
//
// A person who asks for the plan of an empty work has to be told that
// there is no work — and not be shown an empty page that looks like a
// mistake.
func TestThePlanOfNothingIsSaid(t *testing.T) {
	plan := planner.Build(nil, nil)

	out := captureOutput(t, func() {
		printPlanExplained(plan)
	})

	if !strings.Contains(out, "there is no work") {
		t.Fatalf("the empty plan must be said, got:\n%s", out)
	}
}

// captureOutput takes what a function printed.
func captureOutput(t *testing.T, run func()) string {
	t.Helper()

	original := os.Stdout
	reader, writer, err := osPipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer

	run()

	writer.Close()
	os.Stdout = original

	out, err := readAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
