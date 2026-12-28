package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"opencode-initializer/core/types"
)

func TestComparisonReservationsAreBoundedAcrossWriters(t *testing.T) {
	plan := executionPlan{ledger: filepath.Join(t.TempDir(), "reservations.jsonl"), budget: 0.02, contender: &wayConfig{Network: true, MaxCostUSD: 0.01}}
	var ok atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if plan.reserve(fmt.Sprintf("R-%d", i)) == nil {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 2 {
		t.Fatalf("got %d successful reservations, want two", ok.Load())
	}
	if err := os.WriteFile(plan.ledger, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if plan.reserve("R-13") == nil {
		t.Fatal("spent against a corrupt ledger")
	}
}

func TestSelectionUsesReviewedAttemptsAndNeverDeliversControls(t *testing.T) {
	root := treeOf(t)
	t.Setenv("AIPDLC_ROOT", root)
	owner := t.TempDir()
	cfg := selectionPolicy{Project: root, Default: "A", Compare: true, RiskBound: 85, Minimum: 1, Noise: .05}
	for _, id := range []string{"A", "B", "high"} {
		path := filepath.Join(owner, id)
		if err := os.WriteFile(path, []byte("#!/bin/bash\nset -eu\necho "+id+" > answer\necho '{\"usage\":{\"input_tokens\":4,\"output_tokens\":8}}'\n"), 0700); err != nil {
			t.Fatal(err)
		}
		cfg.Ways = append(cfg.Ways, wayConfig{ID: id, Harness: path, Risk: 5})
	}
	cfg.Ways[2].Risk = 99
	policy := filepath.Join(owner, "policy.json")
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(policy, raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIPDLC_EXECUTION_POLICY", policy)
	s := openStore()
	for i, expected := range []string{"A", "B", "B"} {
		id := fmt.Sprintf("T-AUTO-%d", i)
		task := types.Task{ID: id, Title: "trial", Labels: []string{"docs"}, Status: "proposed", Checks: []string{"scripts/green.sh"}}
		if err := s.AppendTask(task); err != nil {
			t.Fatal(err)
		}
		if _, err := selectWay(s, task, "local", "", "high", false, 1); err == nil {
			t.Fatal("risk override accepted")
		}
		args := []string{"--task", id}
		if i == 1 {
			args = append(args, "--way", "B")
		}
		if runCycle(args) != 0 {
			t.Fatalf("failed trial %d", i)
		}
		r := readRun(s, id, 1)
		if r.Way != expected || r.SelectionReason == "" || r.TokensIn != 4 || r.TokensOut != 8 {
			t.Fatalf("attempt %+v", r)
		}
		answer, err := os.ReadFile(filepath.Join(root, "answer"))
		if err != nil || string(answer) != expected+"\n" {
			t.Fatalf("control leaked: %q %v", answer, err)
		}
		review := []string{"--by", "tester", "--task", id}
		if i == 0 {
			review = append(review, "--refuse", "--reason", "rework")
		}
		if runApprove(review) != 0 {
			t.Fatal("review failed")
		}
	}
	exps, err := readExperiments(root)
	if err != nil || len(exps) != 3 {
		t.Fatalf("experiments: %d, %v", len(exps), err)
	}
	for _, exp := range exps {
		if len(exp.Runs) != 2 || exp.Runs[0].CaseRef != exp.Runs[1].CaseRef || exp.Runs[1].Outcome.Accepted {
			t.Fatal("unpaired or self-accepted comparison")
		}
	}
	task := types.Task{ID: "T-NEXT", Labels: []string{"docs"}}
	plan, err := selectWay(s, task, "cloud", "", "", false, 1)
	if err != nil || plan.primary.ID != "A" {
		t.Fatal("unrelated environment affected selection")
	}
	if err := os.Truncate(types.KnowledgePath(root, "evidence.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	plan, err = selectWay(s, task, "local", "", "", false, 1)
	if err != nil || plan.primary.ID != "A" {
		t.Fatal("missing evidence affected selection")
	}
}

func TestConcurrentExperimentVariantsAndRuns(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "knowledge"), 0700); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			if addVariant(root, "shared", id, false) != 0 || recordRun(root, id, "case", "", false, false) != 0 {
				t.Errorf("lost %s", id)
			}
		}(fmt.Sprintf("V-%d", i))
	}
	wg.Wait()
	values, err := readExperiments(root)
	if err != nil || len(values) != 1 || len(values[0].Variants) != 8 || len(values[0].Runs) != 8 || len(values[0].Cases) != 1 {
		t.Fatalf("experiment revisions: %v %v", err, values)
	}
}
