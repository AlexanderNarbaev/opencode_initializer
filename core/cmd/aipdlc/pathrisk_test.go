package main

import (
	"opencode-initializer/core/types"
	"os"
	"path/filepath"
	"testing"
)

func TestUndeclaredSensitiveChangeStopsWholeDelivery(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	t.Setenv("AIPDLC_EXECUTION_POLICY", "")
	s := openStore()
	task := types.Task{ID: "T-DOC", Title: "plain output", Status: "proposed", Checks: []string{"scripts/green.sh"}, Artifacts: []string{"answer.txt"}}
	if err := s.AppendTask(task); err != nil {
		t.Fatal(err)
	}
	harness := filepath.Join(root, "harness.sh")
	if err := os.WriteFile(harness, []byte("#!/bin/bash\nset -eu\necho result > answer.txt\nmkdir -p api/auth\necho changed > api/auth/session.go\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIPDLC_HARNESS", harness)
	if runCycle([]string{"--task", task.ID}) == 0 {
		t.Fatal("sensitive output delivered")
	}
	for _, path := range []string{"answer.txt", "api/auth/session.go"} {
		if _, err := os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
			t.Fatal("partial delivery", path)
		}
	}
	r := readRun(s, task.ID, 1)
	if r.VerdictRef == "" {
		t.Fatal("no trace of rejection")
	}
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "verdicts.jsonl"))
	if err != nil || len(rows) != 1 || rows[0]["status"] != "fail" || rows[0]["decided_by"] != "policy" {
		t.Fatal(rows, err)
	}
}
