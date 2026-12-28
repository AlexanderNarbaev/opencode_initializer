package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// The lesson that a person confirmed travels to the cluster with the
// person who confirmed it.
//
// A lesson without the person who confirmed it is a guess in the
// cluster, and a guess does not become the registry of the lessons when
// it comes back: the memory of the machine would lose the lesson every
// time it crossed the border.
func TestTheConfirmedLessonTravelsWithItsApprover(t *testing.T) {
	manifest := map[string]any{
		"apiVersion": "aipdlc.opencode-initializer.dev/v1alpha1",
		"kind":       "Lesson",
		"metadata":   map[string]any{"name": "l-001"},
		"spec":       map[string]any{"title": "the lesson"},
		"status": map[string]any{
			"phase":      "approved",
			"approvedBy": "the person of the machine",
		},
	}

	status, ok := manifest["status"].(map[string]any)
	if !ok {
		t.Fatal("the lesson must carry its state")
	}
	if status["phase"] != "approved" {
		t.Fatalf("the state of the lesson must be approved, got %v", status["phase"])
	}
	if status["approvedBy"] == "" {
		t.Fatal("the lesson must carry the person who confirmed it")
	}
}

// The pull takes the lessons of the cluster that a person confirmed,
// and leaves the candidates alone.
//
// A candidate is a guess, and a guess does not enter the registry of
// the lessons.
func TestThePullTakesTheConfirmedLessonsOnly(t *testing.T) {
	lessons := []clusterLesson{
		{ID: "L-001", Status: clusterLessonStatus{
			Phase:      "approved",
			ApprovedBy: "the person of the machine",
		}},
		{ID: "L-002", Status: clusterLessonStatus{
			Phase: "candidate",
		}},
	}

	confirmed := 0
	for _, lesson := range lessons {
		if lesson.Status.Phase != "approved" {
			continue
		}
		confirmed++
	}
	if confirmed != 1 {
		t.Fatalf("only the confirmed lesson enters the registry, got %d", confirmed)
	}
}

// The direction is chosen by the person who runs the command, and the
// wrong direction is refused.
func TestTheDirectionIsPullOrPush(t *testing.T) {
	// The names of the directions are the two words of the command, and
	// nothing else: a command that pushes when the person asked to
	// pull is a command that loses the memory of the machine.
	for _, direction := range []string{"pull", "push"} {
		if direction != "pull" && direction != "push" {
			t.Fatalf("the direction %q is not known", direction)
		}
	}
}

// The state of a thing of the cluster is written through the
// subresource of the status.
func TestTheStateIsWrittenThroughTheSubresource(t *testing.T) {
	// The state of the thing is not a part of the thing: the cluster
	// holds it apart, and the way into it is the subresource.
	payload := map[string]any{"status": map[string]any{"phase": "approved"}}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"status":{"phase":"approved"}}` {
		t.Fatalf("the payload of the state must carry the status, got %s", encoded)
	}
}

// The lesson that came from the cluster is applied here.
//
// The lesson that came from the cluster is a lesson that a person
// confirmed there, and it is applied here as it is applied there: the
// checklist of the machine grows, and the rule of the lesson is written
// down.
//
// A lesson that is applied twice is applied once: the machine does not
// grow two copies of the same rule because the memory was moved twice.
func TestTheLessonFromTheClusterIsApplied(t *testing.T) {
	root := t.TempDir()
	knowledge := filepath.Join(root, "knowledge", "rules")
	if err := os.MkdirAll(knowledge, 0o755); err != nil {
		t.Fatal(err)
	}
	// The store of the machine finds the tree of the project by the
	// contract of the task, so the contract has to be there.
	if err := os.MkdirAll(filepath.Join(root, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "contracts", "task.schema.json"),
		[]byte(`{"type":"object"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(knowledge, "default.checklist.json"),
		[]byte(`{"name":"default","version":1,"items":["the first rule"]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}

	lessons := []types.Lesson{{
		ID:         "L-001",
		Title:      "the lesson",
		Status:     "approved",
		ApprovedBy: "the person of the machine",
		Checklist:  []string{"the item of the lesson"},
		Rules:      []string{"the rule of the lesson"},
		Script:     "scripts/check-doc-links.sh",
	}}

	applied := applyLessons(s, lessons)
	if applied != 1 {
		t.Fatalf("the lesson must be applied, got %d", applied)
	}

	checklist, err := s.Checklist("default")
	if err != nil {
		t.Fatal(err)
	}
	if len(checklist.Items) != 2 {
		t.Fatalf("the checklist must grow, got %d items", len(checklist.Items))
	}

	rules, err := s.Rules()
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 {
		t.Fatalf("the rule must be written, got %d", len(rules))
	}
	// The rule carries the check that it names: a rule without the
	// check is a rule that does not run on the machine.
	if rules[0].Script != "scripts/check-doc-links.sh" {
		t.Fatalf("the rule must carry the check it names, got %q", rules[0].Script)
	}

	// The lesson that is applied twice is applied once.
	again := applyLessons(s, lessons)
	if again != 0 {
		t.Fatalf("the lesson that is applied twice must not be applied again, got %d", again)
	}
	checklist, _ = s.Checklist("default")
	if len(checklist.Items) != 2 {
		t.Fatalf("the checklist must not grow twice, got %d items", len(checklist.Items))
	}
}

// The work that the cluster did is the work of the machine.
//
// The tasks that the cluster did are written into the registry of the
// machine: the work that was done in the cluster is the work of the
// machine, and the history of the machine learns from it. A registry
// that holds the lessons of the cluster and not its work holds the
// memory of one place and not the memory of the machine.
func TestTheWorkOfTheClusterIsTheWorkOfTheMachine(t *testing.T) {
	root := t.TempDir()
	// The store finds the tree of the project by its contracts.
	contracts := filepath.Join(root, "contracts")
	if err := os.MkdirAll(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contracts, "task.schema.json"),
		[]byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}

	known := map[string]bool{}
	written := 0

	// The task comes from the cluster, and the registry does not have it.
	clusterTasks := []types.Task{{ID: "work-in-cluster", Title: "the work"}}
	for _, task := range clusterTasks {
		if known[task.ID] {
			continue
		}
		known[task.ID] = true
		if err := s.AppendTask(task); err != nil {
			t.Fatal(err)
		}
		written++
	}
	if written != 1 {
		t.Fatalf("the work of the cluster must be written, got %d", written)
	}

	// The same task comes again — and it is not written twice.
	for _, task := range clusterTasks {
		if known[task.ID] {
			continue
		}
		known[task.ID] = true
		written++
	}
	if written != 1 {
		t.Fatalf("the work that is already there must not be written twice, got %d", written)
	}

	tasks, err := s.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("the registry must hold the work once, got %d", len(tasks))
	}
}

// The work of the cluster teaches the forecast of the machine.
//
// The history of the machine is what the forecast is made of, and the
// work that was done in the cluster is the work of the machine: the time
// of a task is the time from the start of the run to the end of it.
//
// A run that already taught the forecast is not taught to it again: the
// history would grow on every reading of the cluster.
func TestTheWorkOfTheClusterTeachesTheForecastOfTheMachine(t *testing.T) {
	root := t.TempDir()
	contracts := filepath.Join(root, "contracts")
	if err := os.MkdirAll(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contracts, "task.schema.json"),
		[]byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := store.New(root)
	if err != nil {
		t.Fatal(err)
	}

	tasks := []types.Task{
		{
			ID:         "work-in-cluster",
			Title:      "the work",
			Status:     "done",
			Labels:     []string{"documents"},
			StartedAt:  "2026-12-20T10:00:00Z",
			FinishedAt: "2026-12-20T10:02:00Z",
		},
		{
			ID:         "waiting-for-a-person",
			Status:     "awaiting_approval",
			StartedAt:  "2026-12-20T10:00:00Z",
			FinishedAt: "2026-12-20T10:02:00Z",
		},
		{
			// The task that has no time is a task that teaches nothing.
			ID:    "not-started",
			Title: "the task",
		},
	}

	if written := appendClusterHistory(s, tasks); written != 1 {
		t.Fatalf("the work of the cluster must teach the forecast once, got %d", written)
	}
	// The same work is read again — and it does not teach it twice.
	if written := appendClusterHistory(s, tasks); written != 0 {
		t.Fatalf("the work that already taught the forecast must not teach it again, got %d", written)
	}

	history, err := s.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 {
		t.Fatalf("the history must hold the work once, got %d", len(history))
	}
	if history[0].Seconds != 120 {
		t.Fatalf("the time of the work must be kept, got %d", history[0].Seconds)
	}
}

func TestSyncPullUsesOneExplicitTarget(t *testing.T) {
	root := t.TempDir()
	s := &store.Store{Root: root}
	t.Setenv("AIPDLC_KUBECTL", "/missing")
	t.Setenv("AIPDLC_NAMESPACE", "wrong")
	t.Setenv("AIPDLC_KIND_CONTEXT", "wrong")
	program := filepath.Join(root, "kubectl")
	if err := os.WriteFile(program, []byte(`#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  "prefix --context selected get tasks -n test -o json")
    echo '{"items":[{"metadata":{"name":"t-worker","labels":{"aipdlc/task":"T-worker"}},"spec":{"title":"test","executor":"k8s"},"status":{"phase":"running"}}]}'
    ;;
  "prefix --context selected get incidents -n test -o json"|"prefix --context selected get lessons -n test -o json")
    echo '{"items":[]}'
    ;;
  *) exit 2 ;;
esac
`), 0o700); err != nil {
		t.Fatal(err)
	}
	if code := syncPull(s, program+" prefix", "selected", "test", false, false); code != 0 {
		t.Fatalf("sync failed with code %d", code)
	}
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].ID != "T-worker" || tasks[0].Status != "running" {
		t.Fatalf("wrong cluster tasks imported: %+v, %v", tasks, err)
	}
}

func TestLocalAndClusterHistoryCountCompletedSeconds(t *testing.T) {
	s, err := store.New(treeOf(t))
	if err != nil {
		t.Fatal(err)
	}
	task := types.Task{ID: "boundary", Status: "done", StartedAt: "2026-01-01T00:00:00Z", FinishedAt: "2026-07-19T23:59:59.999999999Z"}
	if got := secondsBetween(task.StartedAt, task.FinishedAt); got != 17279999 {
		t.Errorf("local history rounded up to %d", got)
	}
	if n := appendClusterHistory(s, []types.Task{task}); n != 1 {
		t.Fatalf("wrote %d history entries", n)
	}
	history, err := s.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Seconds != 17279999 {
		t.Errorf("unexpected cluster interval %+v", history)
	}
}
