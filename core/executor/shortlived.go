package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The keys of the machine are long-lived, and the key of a run is not.
//
// The key of a provider lives in the store of the credentials of the
// person, and it lives there as long as the person. The key of a **run**
// is another thing: it lives as long as the run, and it is good for one
// route and for nothing else.
//
// The short-lived key is written into the work place of the attempt, in
// a file that only the run may read, and the file is removed when the
// run ends — whether the run succeeded or not.
//
// The agent gets the **path** of the file and not the key itself: a key
// that is in the environment of the agent is a key that every process of
// the agent may read, and a process of the agent is a thing that the
// machine does not control.
type ShortLivedKey struct {
	// Name is the name of the variable that the agent expects.
	Name string

	// Path is where the key is written.
	Path string

	// value is the key itself. It is not written anywhere else and it
	// is not printed.
	value string
}

// WriteShortLivedKey writes the key of the run into the work place.
//
// The file is written with the rights of the person alone: the work
// place is the place of the attempt, and the attempt belongs to the
// person of the machine.
func WriteShortLivedKey(workspace, name, value string) (*ShortLivedKey, error) {
	if value == "" {
		return nil, fmt.Errorf("the key of the route is empty: the run cannot call the provider")
	}

	directory := filepath.Join(workspace, ".aipdlc")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("the place of the key cannot be made: %w", err)
	}

	path := filepath.Join(directory, "key")
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		return nil, fmt.Errorf("the key of the run cannot be written: %w", err)
	}

	return &ShortLivedKey{
		Name:  name,
		Path:  path,
		value: value,
	}, nil
}

// RemoveShortLivedKey takes the key of the run away.
//
// The key is removed when the run ends — and it is removed even when
// the run failed: a run that failed may have left a trace of the key in
// the tree, and the key that is left in the tree is a key that is not
// short-lived.
func (k *ShortLivedKey) RemoveShortLivedKey() {
	if k == nil || k.Path == "" {
		return
	}
	_ = os.Remove(k.Path)
}

// Environment says what the agent gets instead of the key.
//
// The agent gets the path of the file and not the key: a key that is in
// the environment is a key that every process of the agent may read.
func (k *ShortLivedKey) Environment() []string {
	if k == nil || k.Path == "" {
		return nil
	}
	return []string{
		k.Name + "_FILE=" + k.Path,
		"AIPDLC_KEY_FILE=" + k.Path,
	}
}

// ReadShortLivedKey reads the key of the run out of its file.
//
// The harness of the machine reads the key from the file that the run
// wrote, and the key is in the environment of the harness for the length
// of the run only.
func ReadShortLivedKey(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("the key of the run cannot be read: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}
