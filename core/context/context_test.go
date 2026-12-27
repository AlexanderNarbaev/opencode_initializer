package context

import (
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The memory of the machine.
func partsOf() []Part {
	return []Part{
		{ID: "T-001", Kind: "task", Title: "the task of the step", Weight: 100, Ref: "T-001"},
		{ID: "T-002", Kind: "task", Title: "the other task", Weight: 50, Ref: "T-002"},
		{ID: "REQ-001", Kind: "requirement", Title: "the requirement", Weight: 80, Ref: "REQ-001"},
		{ID: "INC-001", Kind: "incident", Title: "the incident of last week", Weight: 200, Tags: []string{"plugins"}},
		{ID: "NOTE-001", Kind: "note", Title: "a small note", Weight: 10, Tags: []string{"plugins"}},
	}
}

// The step gets the part it is about.
//
// The part that the step is about comes first, whatever else there is.
func TestTheStepGetsThePartItIsAbout(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Refs:   []string{"T-001"},
		Budget: 1000,
	}, partsOf())

	if len(manifest.Taken) == 0 {
		t.Fatal("the step must get something")
	}
	if manifest.Taken[0].ID != "T-001" {
		t.Fatalf("the part the step is about must come first, got %q", manifest.Taken[0].ID)
	}
	if !strings.Contains(types.ReasonOf(manifest, manifest.Taken[0]), "about") {
		t.Fatalf("the reason must say that the step is about it, got %q",
			types.ReasonOf(manifest, manifest.Taken[0]))
	}
}

// The step gets the part that carries a word that matters.
//
// The word is the way the step says what it is about, when the thing
// itself is not named.
func TestTheStepGetsThePartThatCarriesAWordThatMatters(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Tags:   []string{"plugins"},
		Budget: 1000,
	}, partsOf())

	taken := map[string]bool{}
	for _, part := range manifest.Taken {
		taken[part.ID] = true
	}
	if !taken["NOTE-001"] {
		t.Fatal("the part that carries the word must be taken")
	}
	if !taken["INC-001"] {
		t.Fatal("the part that carries the word must be taken")
	}
}

// The part that does not fit is left, and the manifest says what it was.
//
// A compaction that does not say what it dropped cannot be checked.
func TestThePartThatDoesNotFitIsLeftAndIsSaid(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Refs:   []string{"T-001"},
		Budget: 120,
	}, partsOf())

	if manifest.TakenWeight > 120 {
		t.Fatalf("the step must not carry more than the budget, got %d", manifest.TakenWeight)
	}
	if len(manifest.Left) == 0 {
		t.Fatal("something must be left")
	}
	if manifest.DroppedWeight == 0 {
		t.Fatal("the weight of what was left must be said")
	}

	for _, part := range manifest.Left {
		if types.ReasonOf(manifest, part) == "" {
			t.Fatalf("the part %s that was left must have a reason", part.ID)
		}
	}
}

// The compaction is faithful.
//
// Nothing that the step is about is left behind: a compaction that
// drops what the step needs is a compaction that breaks the work, and
// the manifest says which of the two it was.
func TestTheCompactionIsFaithful(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Refs:   []string{"T-001", "REQ-001"},
		Budget: 1000,
	}, partsOf())

	taken := map[string]bool{}
	for _, part := range manifest.Taken {
		taken[part.ID] = true
	}
	for _, ref := range []string{"T-001", "REQ-001"} {
		if !taken[ref] {
			t.Fatalf("the part %s that the step is about must be taken", ref)
		}
	}
}

// The compaction is recoverable.
//
// The parts that were left are kept with their digests, so that a step
// that finds it needs something can ask for it back.
func TestTheCompactionIsRecoverable(t *testing.T) {
	parts := partsOf()
	parts[3].Digest = Digest("the incident of last week")

	manifest := Build(Request{
		Step:   "the work",
		Refs:   []string{"T-001"},
		Budget: 120,
	}, parts)

	found := false
	for _, part := range manifest.Left {
		if part.ID == "INC-001" {
			found = true
			if part.Digest == "" {
				t.Fatal("the part that was left must keep its digest")
			}
		}
	}
	if !found {
		t.Fatal("the incident must be left, and kept")
	}
}

// The digest says that the part is the same part.
//
// The manifest is honest about what it took.
func TestTheDigestSaysThatThePartIsTheSamePart(t *testing.T) {
	first := Digest("the text of the part")
	second := Digest("the text of the part")
	if first != second {
		t.Fatal("the same text must have the same digest")
	}
	if Digest("another text") == first {
		t.Fatal("another text must have another digest")
	}
	if len(first) != 16 {
		t.Fatalf("the digest must be short, got %d characters", len(first))
	}
}

// The small part is worth more than the big one that does not matter.
//
// The relevance comes first, and the light part comes first among the
// equals: the small thing that matters is worth more than the big thing
// that does not.
func TestTheSmallPartIsWorthMoreThanTheBigOneThatDoesNotMatter(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Tags:   []string{"plugins"},
		Budget: 50,
	}, partsOf())

	if len(manifest.Taken) == 0 {
		t.Fatal("the step must get something")
	}
	if manifest.Taken[0].ID != "NOTE-001" {
		t.Fatalf("the small part that matters must come first, got %q", manifest.Taken[0].ID)
	}
}

// The report says what was taken and what was left.
//
// The person of the machine reads it before they trust it.
func TestTheReportSaysWhatWasTakenAndWhatWasLeft(t *testing.T) {
	manifest := Build(Request{
		Step:   "the work",
		Refs:   []string{"T-001"},
		Budget: 120,
	}, partsOf())

	report := Say(manifest)
	for _, needle := range []string{"T-001", "taken:", "left:"} {
		if !strings.Contains(report, needle) {
			t.Fatalf("the report must say %q:\n%s", needle, report)
		}
	}
}
