package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The tree of the test: a project with a file and a registry.
func deliveryTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge", "tasks.jsonl"),
		[]byte("{\"id\":\"T-001\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "the-file.txt"),
		[]byte("the content of the project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "the-code.go"),
		[]byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The work that changed nothing is delivered as nothing.
//
// The delivery says what the work did, and a work that did nothing did
// nothing.
func TestTheWorkThatChangedNothingIsDeliveredAsNothing(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	delivery, err := Deliver(workspace, root, false)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}
	if len(delivery.Files) != 0 {
		t.Fatalf("the work that changed nothing must deliver nothing, got %v", delivery.Files)
	}
}

// The work that changed a file is delivered.
//
// The files of the work come back into the tree of the project, and the
// delivery says which files they are.
func TestTheWorkThatChangedAFileIsDelivered(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	// The work of the attempt.
	if err := os.WriteFile(filepath.Join(workspace, "the-file.txt"),
		[]byte("the content of the work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "the-new.txt"),
		[]byte("the new file of the work\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	delivery, err := Deliver(workspace, root, true)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}
	if len(delivery.Files) != 2 {
		t.Fatalf("the delivery must name the two files, got %v", delivery.Files)
	}

	// The file of the work is in the tree of the project.
	content, err := os.ReadFile(filepath.Join(root, "the-file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "the content of the work") {
		t.Fatalf("the file of the work must be in the tree, got %q", string(content))
	}

	// The new file of the work is in the tree of the project.
	if _, err := os.Stat(filepath.Join(root, "the-new.txt")); err != nil {
		t.Fatalf("the new file of the work must be in the tree: %v", err)
	}
}

// The delivery that is not made leaves the tree of the project alone.
//
// The person of the machine must be able to see what the work did before
// the work is in the tree.
func TestTheDeliveryThatIsNotMadeLeavesTheTreeAlone(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := os.WriteFile(filepath.Join(workspace, "the-file.txt"),
		[]byte("the content of the work\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	delivery, err := Deliver(workspace, root, false)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}
	if len(delivery.Files) == 0 {
		t.Fatal("the delivery must name the files of the work")
	}

	content, err := os.ReadFile(filepath.Join(root, "the-file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "the content of the project") {
		t.Fatalf("the tree must not be touched, got %q", string(content))
	}
}

// The memory of the machine is not the work of the attempt.
//
// The evidence of the attempt, its run and its verdict are written down
// while the attempt works. A delivery that took the difference for a
// removal would erase the memory of the machine — and the evidence of
// the work with it.
func TestTheMemoryOfTheMachineIsNotTheWorkOfTheAttempt(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	// The memory of the machine grows while the attempt works.
	if err := os.WriteFile(filepath.Join(root, "knowledge", "evidence.jsonl"),
		[]byte("{\"id\":\"EV-001\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	delivery, err := Deliver(workspace, root, true)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}

	for _, file := range delivery.Files {
		if strings.HasPrefix(file.Path, "knowledge/") {
			t.Fatalf("the memory of the machine must not be in the delivery: %v", file)
		}
	}

	// The memory of the machine is still there.
	if _, err := os.Stat(filepath.Join(root, "knowledge", "evidence.jsonl")); err != nil {
		t.Fatalf("the memory of the machine must survive the delivery: %v", err)
	}
}

// The change is the evidence of the work.
//
// The change says what the attempt did, and the digest of the change says
// that the change the person reads is the change that happened.
func TestTheChangeIsTheEvidenceOfTheWork(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := os.WriteFile(filepath.Join(workspace, "the-file.txt"),
		[]byte("the content of the work\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	delivery, err := Deliver(workspace, root, false)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}
	if delivery.Diff == "" {
		t.Fatal("the change must be said")
	}
	if delivery.DiffDigest == "" {
		t.Fatal("the change must have a digest")
	}
	if !strings.Contains(delivery.Diff, "the-file.txt") {
		t.Fatalf("the change must name the file, got %q", delivery.Diff)
	}
}

// The file that the work removed is removed from the tree.
//
// The work of the attempt is the whole of the change: the files it
// removed are removed too.
func TestTheFileThatTheWorkRemovedIsRemovedFromTheTree(t *testing.T) {
	root := deliveryTree(t)

	workspace, cleanup, err := (&LocalExecutor{}).workspace(Request{
		Task: taskOf(t, "T-001"), Root: root, Attempt: 1, Isolated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := os.Remove(filepath.Join(workspace, "the-file.txt")); err != nil {
		t.Fatal(err)
	}

	delivery, err := Deliver(workspace, root, true)
	if err != nil {
		t.Fatalf("the delivery cannot be made: %v", err)
	}

	found := false
	for _, file := range delivery.Files {
		if file.Path == "the-file.txt" && file.Changed == "removed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the removed file must be in the delivery, got %v", delivery.Files)
	}
	if _, err := os.Stat(filepath.Join(root, "the-file.txt")); err == nil {
		t.Fatal("the file that the work removed must be removed from the tree")
	}
}

// taskOf makes the task of the test.
func taskOf(t *testing.T, id string) types.Task {
	t.Helper()
	return types.Task{ID: id, Title: "the task of the delivery"}
}

// Control metadata must not be included in deliveries.
func TestControlFilesRemainPrivate(t *testing.T) {
	workspace, root := t.TempDir(), t.TempDir()
	for _, path := range []string{".aipdlc-stop", ".aipdlc-run.pid", ".env", "secrets.env"} {
		if err := os.WriteFile(filepath.Join(workspace, path), []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	delivery, err := Deliver(workspace, root, true)
	if err != nil || len(delivery.Files) != 0 {
		t.Fatalf("unexpected delivery: %+v %v", delivery, err)
	}
}

func TestDeliveryRejectsSymlinkPaths(t *testing.T) {
	for _, variant := range []string{"workspace", "target", "parent", "inside"} {
		t.Run(variant, func(t *testing.T) {
			root, workspace, outside := t.TempDir(), t.TempDir(), t.TempDir()
			target := filepath.Join(outside, "data")
			if variant == "inside" {
				if err := os.Mkdir(filepath.Join(root, "knowledge"), 0700); err != nil {
					t.Fatal(err)
				}
				target = filepath.Join(root, "knowledge", "data")
			}
			if err := os.WriteFile(target, []byte("private"), 0600); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(workspace, "data")
			if variant == "parent" {
				if err := os.Symlink(outside, filepath.Join(root, "dir")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(workspace, "dir"), 0755); err != nil {
					t.Fatal(err)
				}
				name = filepath.Join(workspace, "dir", "data")
			}
			switch variant {
			case "workspace":
				if err := os.Symlink(target, name); err != nil {
					t.Fatal(err)
				}
			case "target", "inside":
				if err := os.Symlink(target, filepath.Join(root, "data")); err != nil {
					t.Fatal(err)
				}
			}
			if variant != "workspace" {
				if err := os.WriteFile(name, []byte("changed"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Deliver(workspace, root, true); err == nil {
				t.Fatal("accepted symbolic link")
			}
			if raw, err := os.ReadFile(target); err != nil || string(raw) != "private" {
				t.Fatal("link target changed")
			}
		})
	}
}

func TestVerifiedDeliveryPinsBothTrees(t *testing.T) {
	e, req := localFixture(t, "printf result > answer")
	result, err := e.Run(req)
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("%+v %v", result, err)
	}
	workspace := result.Run.Workspace
	changes, err := Deliver(workspace, req.Root, false)
	if err != nil || len(changes.Files) != 1 {
		t.Fatalf("%+v %v", changes, err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "answer"), []byte("forged"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverVerified(workspace, req.Root, changes.DiffDigest); err == nil {
		t.Fatal("accepted same-size substitution")
	}
	extra := filepath.Join(req.Root, "new-user-file")
	if err := os.WriteFile(extra, []byte("new work"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Deliver(workspace, req.Root, true); err == nil {
		t.Fatal("project edits would be deleted")
	}
	if _, err := os.Stat(extra); err != nil {
		t.Fatal(err)
	}
}

func TestFailedAttemptCannotBeDelivered(t *testing.T) {
	e, req := localFixture(t, "touch surprise; exit 7")
	result, err := e.Run(req)
	if err != nil || result.Run.ExitCode != 7 {
		t.Fatalf("%+v %v", result, err)
	}
	if _, err := Deliver(result.Run.Workspace, req.Root, true); err == nil {
		t.Fatal("failed work delivered")
	}
}

func TestIndependentAttemptsDoNotClobberEachOther(t *testing.T) {
	e, req := localFixture(t, "echo ok > file")
	first, err := e.Run(req)
	if err != nil || first.ExitCode != 0 {
		t.Fatalf("%+v %v", first, err)
	}
	second, err := e.Run(req)
	if err != nil || second.ExitCode != 0 {
		t.Fatalf("%+v %v", second, err)
	}
	if first.Run.Workspace == second.Run.Workspace {
		t.Fatal("workspace reused")
	}
	for _, result := range []Result{first, second} {
		if info, err := os.Stat(result.Run.Workspace); err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("workspace not private")
		}
		if _, err := os.Stat(filepath.Join(result.Run.Workspace, "file")); err != nil {
			t.Fatal(err)
		}
	}
	changes, err := Deliver(first.Run.Workspace, req.Root, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DeliverVerified(first.Run.Workspace, req.Root, changes.DiffDigest); err != nil {
		t.Fatal(err)
	}
}
