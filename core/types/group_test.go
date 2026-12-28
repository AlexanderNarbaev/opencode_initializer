package types

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCrashRecovery(t *testing.T) {
	if dir := os.Getenv("AIPDLC_CRASH_TEST_DIR"); dir != "" {
		afterPublish = func() { os.Exit(73) }
		_ = Group(dir, []string{"incidents.jsonl", "tasks.jsonl"}, func(files map[string][]byte) error {
			for name := range files {
				files[name] = []byte("{\"id\":\"one\"}\n")
			}
			return nil
		})
		t.Fatal("no crash")
	}
	d := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashRecovery$")
	cmd.Env = append(os.Environ(), "AIPDLC_CRASH_TEST_DIR="+d)
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 73 {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "tasks.jsonl")); !os.IsNotExist(err) {
		t.Fatal("no interrupted publication")
	}
	for _, name := range []string{"tasks.jsonl", "incidents.jsonl"} {
		rows, err := LoadJSONL(filepath.Join(d, name))
		if err != nil || len(rows) != 1 || rows[0]["id"] != "one" {
			t.Fatal(rows, err)
		}
	}
	if err := os.WriteFile(filepath.Join(d, journal), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadJSONL(filepath.Join(d, "tasks.jsonl")); err == nil {
		t.Fatal("accepted corrupt journal")
	}
	if err := AppendJSONL(filepath.Join(d, "tasks.jsonl"), map[string]any{"id": "two"}); err == nil {
		t.Fatal("overwrote interrupted transaction")
	}
}
