package executor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRulesDoNotFollowRegistryLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "knowledge"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "other-project")
	if err := os.WriteFile(file, []byte("{\"id\":\"RULE\",\"text\":\"unrelated\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(root, "knowledge", "rules.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := Rules(root); err == nil {
		t.Fatal("unrelated content entered a prompt")
	}
}
