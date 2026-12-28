package main

import (
	"encoding/json"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

func TestReleaseListAndRollbackUseLatestRevision(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	for _, name := range []string{"first", "second"} {
		if runRelease([]string{"prepare", "--title", name, "--version", "1.0.0", "--tasks", "T-" + name,
			"--artifacts", "scripts/green.sh", "--rollback-method", "previous-version", "--rollback-ref", "0.9.0"}) != 0 {
			t.Fatal("prepare failed")
		}
	}
	if runRelease([]string{"approve", "--id", "REL-first", "--by", "reviewer"}) != 0 {
		t.Fatal("approval failed")
	}
	list := captureOutput(t, func() { runRelease([]string{"list", "--json"}) })
	var releases []types.Release
	if err := json.Unmarshal([]byte(list), &releases); err != nil || len(releases) != 2 {
		t.Errorf("expected one record per release, got %s", list)
	} else {
		states := map[string]string{}
		for _, r := range releases {
			states[r.ID] = r.Status
		}
		if states["REL-first"] != "released" || states["REL-second"] != "preparing" {
			t.Errorf("unexpected latest states: %v", states)
		}
	}
	text := captureOutput(t, func() { runRelease([]string{"list"}) })
	if !strings.Contains(text, "T-first") || !strings.Contains(text, "T-second") {
		t.Errorf("release list lacks producing tasks: %s", text)
	}
	if runRelease([]string{"rollback", "--id", "REL-first", "--by", "reviewer"}) != 0 {
		t.Fatal("named rollback read a stale release")
	}
	if r, ok := lastRelease(root, "REL-first"); !ok || r.Status != "rolled_back" {
		t.Fatalf("rollback not visible: %+v", r)
	}
	if runRelease([]string{"rollback", "--id", "REL-first", "--by", "reviewer"}) == 0 {
		t.Fatal("repeated rollback reused an obsolete approval")
	}
	if runRelease([]string{"approve", "--id", "REL-first", "--by", "reviewer"}) == 0 {
		t.Fatal("re-approved an already rolled back release")
	}
}
