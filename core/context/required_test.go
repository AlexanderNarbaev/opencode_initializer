package context

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A Go range over []string yields indices in its single-variable form.
// The declaration and the two-variable example must travel with the edit.
func TestCompactGoEditKeepsRequiredDependencies(t *testing.T) {
	var p Plan
	if err := json.Unmarshal([]byte(`{
		"budget_bytes": 256,
		"parts": [
			{"id":"type","text":"Labels []string"},
			{"id":"noise","text":"other function"},
			{"id":"example","text":"for _, label := range request.Task.Labels { ... }","requires":["type"]},
			{"id":"signature","text":"func riskFloorOf(request Request) int","requires":["example"]},
			{"id":"constraint","text":"Never reduce Ω.","required":true}
		],
		"steps":[{"id":"edit","text":"Implement.","refs":["signature","type"]},{"id":"review"}]
	}`), &p); err != nil {
		t.Fatal(err)
	}
	const want = "rules\n\nImplement.\n\nLabels []string\n\nfor _, label := range request.Task.Labels { ... }\n\nfunc riskFloorOf(request Request) int\n\nNever reduce Ω."
	step, err := p.Prepare(0, "rules")
	if err != nil || step.Prompt != want || step.Relevant != len(want) || step.Bytes != len(want) ||
		!slices.Equal(step.Taken, []string{"type", "example", "signature", "constraint"}) || !slices.Equal(step.Omitted, []string{"noise"}) {
		t.Fatalf("incomplete edit step: %+v %v", step, err)
	}
	// Removing the direct type reference must still retain the nested dependency.
	p.Steps[0].Refs = []string{"signature"}
	p.Budget = len(want)
	if step, err = p.Prepare(0, "rules"); err != nil || step.Prompt != want {
		t.Fatalf("exact limit: %+v %v", step, err)
	}
	p.Budget--
	if _, err = p.Prepare(0, "rules"); err == nil {
		t.Fatal("shortened an indispensable block")
	}
	if step, err = p.Prepare(1, "rules"); err != nil || step.Prompt != "rules\n\nNever reduce Ω." {
		t.Fatalf("wrong global constraint: %+v %v", step, err)
	}
	p.Full, p.Budget = true, 256
	step, err = p.Prepare(0, "rules")
	if err != nil || !strings.Contains(step.Prompt, "other function") || step.Bytes != step.FullBytes || step.Relevant != len(want) {
		t.Fatalf("invalid full comparison: %+v %v", step, err)
	}
}

func TestMalformedDependenciesStopEvenFullControl(t *testing.T) {
	for _, parts := range []string{
		`[{"id":"a","text":"edit","requires":["absent"]}]`,
		`[{"id":"a","text":"edit","requires":["a"]}]`,
		`[{"id":"a","text":"edit","requires":["b"]},{"id":"b","text":"type","requires":["a"]}]`,
		`[{"id":"a","text":"edit","requires":["b","b"]},{"id":"b","text":"type"}]`,
		`[{"id":"a","text":"edit"},{"id":"b","text":"   ","required":true}]`,
	} {
		var p Plan
		if err := json.Unmarshal([]byte(parts), &p.Parts); err != nil {
			t.Fatal(err)
		}
		p.Budget = 1024
		p.Steps = []Instruction{{ID: "s", Refs: []string{"a"}}}
		for _, p.Full = range []bool{false, true} {
			if _, err := p.Prepare(0, "rules"); err == nil {
				t.Errorf("accepted invalid parts %s", parts)
			}
		}
	}
}
