// Package context keeps the context of the work relevant and says why.
//
// The context of a step of the work is the part of the memory that
// matters for that step and nothing else. The machine that reads
// everything reads noise; the machine that reads nothing reads
// nothing.
//
// The **manifest** is the record of what was chosen and what was not:
//
//   - what was **taken** — the parts of the memory that the step got;
//   - **why** — the rule that chose each of them;
//   - what was **left** — the parts that were not taken, and how much
//     they weighed.
//
// The manifest is what makes the compaction **faithful**: a compaction
// that does not say what it dropped is a compaction that cannot be
// checked, and a compaction that cannot be checked is a guess.
//
// And the compaction is **recoverable**: the dropped parts are kept with
// their digests, so that a step that finds it needs something can ask
// for it back.
package context

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"opencode-initializer/core/types"
)

// The part and the manifest are the records of the machine, and they live
// in one place: the shape of a record is one, and the shape is written in
// the file where the record lives.
type (
	// Part is one piece of the memory of the machine.
	//
	// The part is not a text: it is a thing with its identity, its
	// weight and its digest, so that the machine can say what it took
	// and what it left.
	Part = types.Part

	// Manifest is what was taken and what was left.
	//
	// The manifest is the record of the choice, and the record of the
	// choice is what makes the choice checkable.
	Manifest = types.Manifest
)

// Request is what the step needs.
type Request struct {
	// Step is what the step is.
	Step string `json:"step"`

	// Kind is the kind of the work.
	Kind string `json:"kind,omitempty"`

	// Tags are the words that matter for this step.
	Tags []string `json:"tags,omitempty"`

	// Refs are the things the step is about: the task, the file, the
	// requirement.
	Refs []string `json:"refs,omitempty"`

	// Budget is the most weight the step may carry.
	//
	// The budget is the bound of the context, and the step gets the
	// most important things that fit into it.
	Budget int `json:"budget"`

	// Now is when the manifest is made.
	Now string `json:"now,omitempty"`
}

// Build makes the manifest of the step.
//
// The choice is by the relevance of the part and by its weight: the
// parts that are about what the step is about come first, and the parts
// that fit into the budget come with them. The parts that do not fit
// are **left**, and the manifest says what they were — a compaction
// that does not say what it dropped cannot be checked.
func Build(request Request, parts []Part) Manifest {
	manifest := Manifest{
		Step:  request.Step,
		Rules: []string{},
		Left:  []Part{},
		Taken: []Part{},
	}

	// The parts are weighed by their relevance.
	//
	// The relevance is said by the rule, and the rules are in this
	// order: the part is about what the step is about, then the part
	// carries a word that matters, and then the part is new.
	scored := make([]scoredPart, 0, len(parts))
	for _, part := range parts {
		scored = append(scored, scoredPart{part: part, score: relevance(part, request)})
	}

	// The heavier relevance comes first, and the lighter part comes
	// first among the equals: the small thing that matters is worth
	// more than the big thing that does not.
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].part.Required != scored[j].part.Required {
			return scored[i].part.Required
		}
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		if scored[i].part.Weight != scored[j].part.Weight {
			return scored[i].part.Weight < scored[j].part.Weight
		}
		return scored[i].part.ID < scored[j].part.ID
	})

	// The budget is the bound of the context.
	//
	// The step takes the parts that fit into it, and the rest is left.
	//
	// The **required** parts are always taken, whatever the budget
	// says: the rules of the machine — the checklist, the confirmed
	// lessons, the checks of the task — are never dropped. A rule that
	// is dropped is a lesson that is forgotten, and the measured
	// configurations lose the constraints of the task in most of the
	// compactions. The budget is the bound of the noise, and the rules
	// are not noise.
	taken := 0
	for _, item := range scored {
		if item.part.Required {
			manifest.Taken = append(manifest.Taken, item.part)
			manifest.Rules = append(manifest.Rules,
				item.part.ID+":the rule of the machine is never dropped")
			taken += item.part.Weight
			continue
		}
		if request.Budget > 0 && taken+item.part.Weight > request.Budget {
			manifest.Left = append(manifest.Left, item.part)
			manifest.Rules = append(manifest.Rules,
				item.part.ID+":did not fit into the budget of the context")
			continue
		}
		manifest.Taken = append(manifest.Taken, item.part)
		manifest.Rules = append(manifest.Rules,
			item.part.ID+":"+reasonOf(item.score, item.part))
		taken += item.part.Weight
	}

	manifest.TakenWeight = taken
	for _, part := range manifest.Left {
		manifest.DroppedWeight += part.Weight
	}
	manifest.MadeAt = request.Now
	return manifest
}

// scoredPart is a part with its relevance.
type scoredPart struct {
	part  Part
	score int
}

// The relevance of a part.
const (
	relevanceNone   = 0
	relevanceOld    = 10
	relevanceTagged = 50
	relevanceAbout  = 100
)

// relevance says how much the part matters for the step.
//
// The rules are named, and the name is what a person changes.
func relevance(part Part, request Request) int {
	// The part is about what the step is about.
	for _, ref := range request.Refs {
		if part.ID == ref || part.Ref == ref {
			return relevanceAbout
		}
	}

	// The part carries a word that matters.
	for _, tag := range request.Tags {
		for _, own := range part.Tags {
			if strings.EqualFold(tag, own) {
				return relevanceTagged
			}
		}
	}

	// The part is of the kind of the work.
	if request.Kind != "" && strings.EqualFold(part.Kind, request.Kind) {
		return relevanceTagged
	}

	return relevanceNone
}

// reasonOf says why the part was taken.
//
// The reason is a sentence a person reads: the manifest is a record for
// the person of the machine, and not only for the machine.
func reasonOf(score int, part Part) string {
	switch score {
	case relevanceAbout:
		return "the step is about this part"
	case relevanceTagged:
		return "the part carries a word that matters for this step"
	case relevanceOld:
		return "the part is of the kind of the work"
	}
	return "the part is small and there was room for it"
}

// Digest says the digest of a text.
//
// The digest says that the part is the same part that was there before,
// and the manifest is honest about what it took.
func Digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

// Say writes the manifest in words.
//
// The person of the machine reads it before they trust it: a machine
// that says what it took and what it left can be believed, and a
// machine that does not cannot.
func Say(manifest Manifest) string {
	var b strings.Builder

	b.WriteString("The context of " + manifest.Step + "\n\n")
	for _, part := range manifest.Taken {
		b.WriteString(fmt.Sprintf("  + %-28s %5d  %s\n",
			part.ID, part.Weight, types.ReasonOf(manifest, part)))
	}
	for _, part := range manifest.Left {
		b.WriteString(fmt.Sprintf("  - %-28s %5d  %s\n",
			part.ID, part.Weight, types.ReasonOf(manifest, part)))
	}
	b.WriteString(fmt.Sprintf("\n  taken: %d, left: %d\n",
		manifest.TakenWeight, manifest.DroppedWeight))
	return b.String()
}
