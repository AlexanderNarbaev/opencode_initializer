package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The attempt has its own identity.
//
// The second attempt of a task is not the first attempt again: the
// identity carries the attempt, and the evidence of each attempt
// belongs to it.
func TestTheAttemptHasItsOwnIdentity(t *testing.T) {
	first := AttemptID("T-001", 1)
	second := AttemptID("T-001", 2)
	third := AttemptID("T-001", 3)

	if first != "R-T-001" {
		t.Fatalf("the first attempt must be the identity of the task, got %s", first)
	}
	if second == first {
		t.Fatal("the second attempt must have its own identity")
	}
	if third == second {
		t.Fatal("the third attempt must have its own identity")
	}
	if !strings.Contains(second, "T-001") {
		t.Fatalf("the identity of the attempt must name the task, got %s", second)
	}
}

// The work happens in a place of its own.
//
// The tree of the project is not touched by the attempt, and the files
// of the attempt are in the workspace.
func TestTheWorkHappensInAPlaceOfItsOwn(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "the-file.txt"),
		[]byte("the content of the project\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	executor := &LocalExecutor{Harness: "true"}
	workspace, cleanup, err := executor.workspace(Request{
		Task:     types.Task{ID: "T-001"},
		Root:     root,
		Attempt:  1,
		Isolated: true,
	})
	if err != nil {
		t.Fatalf("the workspace cannot be made: %v", err)
	}
	defer cleanup()

	if workspace == "" {
		t.Fatal("the isolated work must have a workspace")
	}
	if workspace == root {
		t.Fatal("the workspace must not be the tree of the project")
	}

	// The file of the project is in the workspace.
	copied := filepath.Join(workspace, "the-file.txt")
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("the file of the project must be in the workspace: %v", err)
	}

	// The work of the attempt does not touch the tree of the project.
	if err := os.WriteFile(filepath.Join(workspace, "the-work.txt"),
		[]byte("the work of the attempt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "the-work.txt")); err == nil {
		t.Fatal("the work of the attempt must not touch the tree of the project")
	}
}

func TestLegacyFlagCannotBypassIsolation(t *testing.T) {
	root := t.TempDir()

	executor := &LocalExecutor{Harness: "true"}
	workspace, cleanup, err := executor.workspace(Request{
		Task:     types.Task{ID: "T-002"},
		Root:     root,
		Attempt:  1,
		Isolated: false,
	})
	if err != nil {
		t.Fatalf("the workspace cannot be made: %v", err)
	}
	defer cleanup()

	if workspace == "" || workspace == root {
		t.Fatalf("isolation was bypassed: %s", workspace)
	}
}

// The name of the workspace is made of the name of the task.
//
// The name of a task is the words of the person, and the words of the
// person carry everything that a file name may not carry.
func TestTheNameOfTheWorkspaceIsMadeOfTheNameOfTheTask(t *testing.T) {
	for _, name := range []string{
		"T-001", "T/WORK", "T:001", "T 001", "../../etc", "T*001",
	} {
		safe := sanitize(name)
		if safe == "" {
			t.Fatalf("the name %q must not be empty", name)
		}
		if strings.ContainsAny(safe, "/:* ") {
			t.Fatalf("the name %q must not keep the marks of the path: %q", name, safe)
		}
		if strings.Contains(safe, "..") {
			t.Fatalf("the name %q must not walk up the tree: %q", name, safe)
		}
	}
}

// The copy of the tree skips the places that are the machine's own.
//
// The cache of the machine is not the project, and the work of an
// attempt has no business in it.
func TestTheCopyOfTheTreeSkipsThePlacesOfTheMachine(t *testing.T) {
	root := t.TempDir()
	for _, place := range []string{".cache", "node_modules", "__pycache__"} {
		dir := filepath.Join(root, place)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "the-file.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "the-file.txt"), []byte("the project"), 0o644); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "workspace")
	if err := copyTree(root, target); err != nil {
		t.Fatalf("the tree cannot be copied: %v", err)
	}

	if _, err := os.Stat(filepath.Join(target, "the-file.txt")); err != nil {
		t.Fatal("the file of the project must be copied")
	}
	for _, place := range []string{".cache", "node_modules", "__pycache__"} {
		if _, err := os.Stat(filepath.Join(target, place)); err == nil {
			t.Fatalf("the place %s of the machine must not be copied", place)
		}
	}
}

func TestCopyRejectsIntermediateSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := copyTree(filepath.Join(root, "link", "nested"), t.TempDir()); err == nil {
		t.Fatal("unsafe source")
	}
	if err := copyTree(t.TempDir(), filepath.Join(root, "link", "out")); err == nil {
		t.Fatal("unsafe destination")
	}
	if _, err := os.Stat(filepath.Join(outside, "out")); !os.IsNotExist(err) {
		t.Fatal("created directory outside tree")
	}
}

func TestArtifactNamesAreLocal(t *testing.T) {
	root := t.TempDir()
	if ArtifactPath(root, "..", "item") != "" || ArtifactPath(root, "run", "../item") != "" {
		t.Fatal("accepted path traversal")
	}
	if path := ArtifactPath(root, "run", "item"); path != filepath.Join(root, "knowledge", "artifacts", "run", "item.txt") {
		t.Fatalf("path: %s", path)
	}
}
