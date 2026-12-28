package context

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBudgetAndRecovery(t *testing.T) {
	p := Plan{Budget: 64, Parts: []Fragment{{ID: "log", Text: strings.Repeat("é\r\n", 1000)}, {ID: "answer", Text: "42"}}, Steps: []Instruction{{ID: "work", Refs: []string{"answer"}}}}
	step, err := p.Prepare(0, "Keep *exact*\r\n rules 🦀")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(step.Prompt, "Keep *exact*\r\n rules 🦀") || !strings.Contains(step.Prompt, "42") || strings.Contains(step.Prompt, "é") || len(step.Prompt) > p.Budget {
		t.Fatal("incorrect compaction")
	}
	trace := Trace{RunRef: "R-T", Plan: p, Steps: []Step{step}}
	root := t.TempDir()
	digest, err := trace.Save(root)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Load(root, digest)
	if err != nil || restored.Plan.Parts[0].Text != p.Parts[0].Text {
		t.Fatal("cannot recover omitted bytes", err)
	}
	path := filepath.Join(root, ".aipdlc", "context", digest+".json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, digest); err == nil {
		t.Fatal("accepted damaged trace")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, digest); err == nil {
		t.Fatal("accepted missing trace")
	}
	p.Budget = 1
	if _, err := p.Prepare(0, "do not drop"); err == nil {
		t.Fatal("impossible budget accepted")
	}
}
