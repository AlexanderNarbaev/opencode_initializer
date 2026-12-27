package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The key of the run is written into the work place.
//
// The key of the provider lives in the store of the person and lives as
// long as the person. The key of the run is written into the work place
// of the attempt, in a file that only the person may read.
func TestTheKeyOfTheRunIsWrittenIntoTheWorkPlace(t *testing.T) {
	workspace := t.TempDir()

	key, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", "the-key-of-the-run")
	if err != nil {
		t.Fatalf("the key of the run cannot be written: %v", err)
	}
	defer key.RemoveShortLivedKey()

	if key.Path == "" {
		t.Fatal("the key of the run must have a place")
	}
	if _, err := os.Stat(key.Path); err != nil {
		t.Fatalf("the key of the run must be there: %v", err)
	}

	// The file is readable by the person alone.
	info, err := os.Stat(key.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the key of the run must be readable by the person alone, got %v", info.Mode().Perm())
	}
}

// The key of the run is removed when the run ends.
//
// A run that failed may have left a trace of the key in the tree, and a
// key that is left in the tree is a key that is not short-lived.
func TestTheKeyOfTheRunIsRemovedWhenTheRunEnds(t *testing.T) {
	workspace := t.TempDir()

	key, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", "the-key-of-the-run")
	if err != nil {
		t.Fatal(err)
	}

	key.RemoveShortLivedKey()

	if _, err := os.Stat(key.Path); !os.IsNotExist(err) {
		t.Fatalf("the key of the run must be gone, got %v", err)
	}
}

// The agent gets the path of the key, and not the key.
//
// A key that is in the environment is a key that every process of the
// agent may read.
func TestTheAgentGetsThePathOfTheKeyAndNotTheKey(t *testing.T) {
	workspace := t.TempDir()

	key, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", "the-key-of-the-run")
	if err != nil {
		t.Fatal(err)
	}
	defer key.RemoveShortLivedKey()

	env := key.Environment()
	joined := strings.Join(env, "\n")

	if strings.Contains(joined, "the-key-of-the-run") {
		t.Fatalf("the key itself must not go to the agent:\n%s", joined)
	}
	if !strings.Contains(joined, key.Path) {
		t.Fatalf("the agent must get the place of the key:\n%s", joined)
	}
}

// The key is read out of its file.
//
// The harness of the machine reads the key from the file that the run
// wrote, and the key is in the environment of the harness for the length
// of the run only.
func TestTheKeyIsReadOutOfItsFile(t *testing.T) {
	workspace := t.TempDir()

	key, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", "the-key-of-the-run")
	if err != nil {
		t.Fatal(err)
	}
	defer key.RemoveShortLivedKey()

	read, err := ReadShortLivedKey(key.Path)
	if err != nil {
		t.Fatalf("the key must be readable: %v", err)
	}
	if read != "the-key-of-the-run" {
		t.Fatalf("the key must be read, got %q", read)
	}
}

// The key that is empty is refused.
//
// A run that has no key cannot call the provider, and a file with
// nothing in it is not a key.
func TestTheKeyThatIsEmptyIsRefused(t *testing.T) {
	workspace := t.TempDir()

	if _, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", ""); err == nil {
		t.Fatal("the empty key must be refused")
	}
}

// The place of the key is not in the work that goes out.
//
// The delivery of the work must not carry the key of the run: the work
// goes to the forge of the organization, and the key stays with the
// person.
func TestThePlaceOfTheKeyIsNotInTheWorkThatGoesOut(t *testing.T) {
	workspace := t.TempDir()

	key, err := WriteShortLivedKey(workspace, "THE_PROVIDER_API_KEY", "the-key-of-the-run")
	if err != nil {
		t.Fatal(err)
	}
	defer key.RemoveShortLivedKey()

	// The place of the key is inside the place of the attempt, and the
	// place of the attempt begins with a dot.
	relative, err := filepath.Rel(workspace, key.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(relative, ".") {
		t.Fatalf("the place of the key must be hidden in the work place, got %q", relative)
	}
}
