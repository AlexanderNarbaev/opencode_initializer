package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadinessRequiresEvidenceForEveryScope(t *testing.T) {
	reg := readinessRegistry{Profiles: map[string][]profileCheck{"demo": {{"checkout", "C1", "local"}}, "production": {{"checkout", "C1", "local"}, {"operations", "C1", "external"}, {"load", "", "external"}}},
		Criteria: []finding{{ID: "C1", Scope: "local"}}}
	if missing, err := missingChecks(reg, "demo"); err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
	if missing, err := missingChecks(reg, "production"); err != nil || len(missing) != 2 {
		t.Fatal(missing, err)
	}
	if _, err := missingChecks(reg, "unknown"); err == nil {
		t.Fatal("unknown profile passed")
	}
	reg.Criteria[0].Scope = "partial"
	if missing, err := missingChecks(reg, "demo"); err != nil || len(missing) != 1 {
		t.Fatal("partial check accepted")
	}
}

func TestReadinessRejectsStaleOrMissingEvidence(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files := map[string]string{}
	for _, p := range []string{"knowledge/readiness.json", "knowledge/route-study.json", "tests/ci/verify_aipdlc.py", "core/cmd/aipdlc/readiness.go"} {
		if err := root.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile(p, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		files[p] = fmt.Sprintf("%x", sha256.Sum256([]byte("test")))
	}
	raw, _ := json.Marshal(map[string]any{"files": files, "checked_at": "2026-12-28T00:00:00Z", "checks": map[string]any{"core": map[string]any{"exit": 0, "output": []string{"TestGreen"}}}})
	if err := root.WriteFile("knowledge/execution-proof.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := readProof(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := readinessRegistry{Version: "1.0.0", Baseline: strings.Repeat("a", 40)}
	for i := 1; i <= 24; i++ {
		reg.Criteria = append(reg.Criteria, finding{ID: fmt.Sprintf("C%d", i), Title: "t", Requirement: "FR", Scope: "local", Finding: "yes", Gap: "remaining", Evidence: []string{"knowledge/readiness.json"}, Local: []string{"core::TestGreen"}})
	}
	if err := validateReadiness(reg, r, root); err != nil {
		t.Fatal(err)
	}
	reg.Criteria[1].ID = "C1"
	if validateReadiness(reg, r, root) == nil {
		t.Fatal("duplicate criterion passed")
	}
	reg.Criteria[1].ID = "C2"
	reg.Criteria[1].Local = []string{"core::TestMissing"}
	if validateReadiness(reg, r, root) == nil {
		t.Fatal("missing test passed")
	}
	if err := root.WriteFile("knowledge/readiness.json", []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readProof(root); err == nil {
		t.Fatal("changed file passed")
	}
}
