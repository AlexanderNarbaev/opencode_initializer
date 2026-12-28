package store

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"opencode-initializer/core/types"
)

func TestConcurrentEditsAndImports(t *testing.T) {
	s := Store{Root: t.TempDir()}
	path := types.KnowledgePath(s.Root, "tasks.jsonl")
	if err := types.AppendJSONL(path, map[string]any{
		"id": "T-A", "title": "local", "priority": 1, "status": "planned", "executor": "k8s",
		"extension": map[string]any{"large": int64(9007199254740993)},
	}); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for i := 0; i < 8; i++ {
		group.Add(2)
		go func(index int) {
			defer group.Done()
			if err := s.AppendTask(types.Task{ID: fmt.Sprintf("T-B-%d", index)}); err != nil {
				t.Error(err)
			}
		}(i)
		go func() {
			defer group.Done()
			if err := s.UpdateTask("T-A", func(task *types.Task) error {
				task.Priority++
				return nil
			}); err != nil {
				t.Error(err)
			}
		}()
	}
	_, _, err := s.MergeClusterTasks([]types.Task{{ID: "T-A", Status: "running", Priority: 99}})
	if err != nil {
		t.Fatal(err)
	}
	group.Wait()
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 9 || tasks[0].Priority != 9 || tasks[0].Status != "running" || tasks[0].Title != "local" {
		t.Fatalf("concurrent update lost: %+v, %v", tasks, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "9007199254740993") {
		t.Fatalf("extension data lost: %s, %v", data, err)
	}
}

func TestUpdateAbortsWithoutChangingOtherFields(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if err := s.AppendRequirement(types.Requirement{ID: "REQ-001", Title: "original", Status: "approved"}); err != nil {
		t.Fatal(err)
	}
	refusal := errors.New("refused")
	if err := s.UpdateRequirement("REQ-001", func(req *types.Requirement) error {
		req.Title = "changed"
		return refusal
	}); !errors.Is(err, refusal) {
		t.Fatalf("expected refusal, got %v", err)
	}
	if err := s.UpdateRequirement("REQ-001", func(req *types.Requirement) error {
		req.ID = "REQ-002"
		return nil
	}); err == nil {
		t.Fatal("changed identity")
	}
	if err := s.UpdateRequirement("REQ-002", func(*types.Requirement) error { return nil }); err == nil {
		t.Fatal("missing requirement was silently patched")
	}
	if err := s.UpdateRequirement("REQ-001", func(req *types.Requirement) error {
		req.Status = "in_progress"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Requirements()
	if err != nil || len(rows) != 1 || rows[0].ID != "REQ-001" || rows[0].Title != "original" || rows[0].Status != "in_progress" {
		t.Fatalf("incorrect final state: %+v, %v", rows, err)
	}
}

func TestStaleTaskCannotReplaceCancellation(t *testing.T) {
	s := Store{Root: t.TempDir()}
	stale := types.Task{ID: "T-A", Status: "running", Title: "one"}
	if err := s.AppendTask(stale); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask("T-A", func(task *types.Task) error {
		task.Status = "cancelled"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTasks([]types.Task{stale}); err == nil {
		t.Fatal("stale save must conflict")
	}
	if _, updated, err := s.MergeClusterTasks([]types.Task{stale}); err != nil || updated != 0 {
		t.Fatalf("cluster update overwrote cancellation: %d, %v", updated, err)
	}
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Status != "cancelled" {
		t.Fatalf("cancellation lost: %+v, %v", tasks, err)
	}
}

func TestImportKeepsLocalLessons(t *testing.T) {
	s := Store{Root: t.TempDir()}
	items := []types.Lesson{{ID: "L-001", Lesson: "first", Status: "approved", ApprovedBy: "reviewer"}}
	if err := s.SaveLessons(items); err != nil {
		t.Fatal(err)
	}
	items[0].ID = "L-002"
	for i := 0; i < 2; i++ {
		if err := s.SaveLessons(items); err != nil {
			t.Fatal(err)
		}
	}
	items[0].Lesson = "different"
	if err := s.SaveLessons(items); err == nil {
		t.Fatal("conflicting lesson was accepted")
	}
	lessons, err := s.Lessons()
	if err != nil || len(lessons) != 2 || lessons[0].ID != "L-001" || lessons[1].Lesson != "first" {
		t.Fatalf("local lesson lost or duplicate imported: %+v, %v", lessons, err)
	}
}
