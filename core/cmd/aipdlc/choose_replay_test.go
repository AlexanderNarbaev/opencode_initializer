package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChooseReplayRejectsUnpairedHistory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "study.json")
	if err := os.WriteFile(path, []byte(`{"fixed":"A","default":"B","attempts":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIPDLC_ROOT", root)
	if runChoose([]string{"replay", "--study", path, "--json"}) == 0 {
		t.Fatal("empty history admitted as paired evidence")
	}
	if _, err := os.Stat(filepath.Join(root, "knowledge")); !os.IsNotExist(err) {
		t.Fatal("replay created or changed project records")
	}
}
