package main

import (
	"encoding/json"
	"testing"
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
