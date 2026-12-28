package context

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// The hard cap is in bytes. Token counts are estimates unless the harness
// reports its own usage. Leave room for the terminator in a Linux argv entry.
const MaxBudget = 120000

type Fragment struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Required bool     `json:"required,omitempty"`
	Requires []string `json:"requires,omitempty"`
}

type Instruction struct {
	ID   string   `json:"id"`
	Text string   `json:"text,omitempty"`
	Refs []string `json:"refs,omitempty"`
}

// Plan comes from the owner. A reference makes a fragment mandatory for
// that step. The full control sends every fragment in the original order.
type Plan struct {
	Budget int           `json:"budget_bytes"`
	Full   bool          `json:"full,omitempty"`
	Parts  []Fragment    `json:"parts,omitempty"`
	Steps  []Instruction `json:"steps"`
}

type Step struct {
	ID        string   `json:"id"`
	Prompt    string   `json:"prompt"`
	Taken     []string `json:"taken,omitempty"`
	Omitted   []string `json:"omitted,omitempty"`
	Bytes     int      `json:"bytes"`
	Relevant  int      `json:"relevant_bytes"`
	FullBytes int      `json:"full_bytes"`
	TokensIn  int      `json:"tokens_in"`
	TokensOut int      `json:"tokens_out"`
	Source    string   `json:"usage_measured"`
	Duration  int64    `json:"duration_ms"`
	ExitCode  int      `json:"exit_code"`
}

type Trace struct {
	Synthetic bool   `json:"synthetic,omitempty"`
	RunRef    string `json:"run_ref"`
	Executor  string `json:"executor"`
	Plan      Plan   `json:"plan"`
	Steps     []Step `json:"steps"`
}

// requiredParts follows the dependencies of each selected fragment. Validate
// the complete graph even for the full control and unselected branches.
func (p Plan) requiredParts(refs []string) (map[string]bool, error) {
	parts := make(map[string]Fragment, len(p.Parts))
	required := make(map[string]bool)
	for _, f := range p.Parts {
		if strings.TrimSpace(f.ID) == "" || parts[f.ID].ID != "" || !validText(f.ID) || !validText(f.Text) {
			return nil, errors.New("invalid or duplicate fragment")
		}
		parts[f.ID] = f
		if f.Required {
			required[f.ID] = true
		}
	}

	// Visit parents before their dependencies. Each shared dependency is
	// propagated once and the original list still controls the prompt order.
	incoming := make(map[string]int, len(parts))
	for _, f := range p.Parts {
		seen := map[string]bool{}
		for _, id := range f.Requires {
			if parts[id].ID == "" || seen[id] {
				return nil, errors.New("unknown or duplicate fragment dependency")
			}
			seen[id] = true
			incoming[id]++
		}
	}
	direct := map[string]bool{}
	for _, id := range refs {
		if parts[id].ID == "" || direct[id] {
			return nil, errors.New("unknown or duplicate fragment reference")
		}
		direct[id], required[id] = true, true
	}
	var queue []string
	for _, f := range p.Parts {
		if incoming[f.ID] == 0 {
			queue = append(queue, f.ID)
		}
	}
	for i := 0; i < len(queue); i++ {
		parent := queue[i]
		for _, id := range parts[parent].Requires {
			if required[parent] {
				required[id] = true
			}
			incoming[id]--
			if incoming[id] == 0 {
				queue = append(queue, id)
			}
		}
	}
	if len(queue) != len(parts) {
		return nil, errors.New("cyclic fragment dependencies")
	}
	return required, nil
}

func validText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

func (p Plan) Prepare(i int, required string) (Step, error) {
	var s Step
	if p.Budget < 1 || p.Budget > MaxBudget || i < 0 || i >= len(p.Steps) || len(p.Steps) > 64 {
		return s, errors.New("invalid context budget or step count")
	}
	ins := p.Steps[i]
	s.ID = ins.ID
	if strings.TrimSpace(ins.ID) == "" || !validText(ins.ID) || slices.ContainsFunc(p.Steps[:i], func(v Instruction) bool { return v.ID == ins.ID }) {
		return s, errors.New("invalid or duplicate context step")
	}
	if !validText(required) || !validText(ins.Text) {
		return s, errors.New("invalid step text")
	}
	needed, err := p.requiredParts(ins.Refs)
	if err != nil {
		return s, err
	}

	// Account for every separator and UTF-8 byte before building the prompt.
	blocks := []string{required}
	s.Relevant = len(required)
	if ins.Text != "" {
		blocks = append(blocks, ins.Text)
		s.Relevant += 2 + len(ins.Text)
	}
	s.FullBytes = s.Relevant
	for _, f := range p.Parts {
		size := 2 + len(f.Text)
		s.FullBytes += size
		if needed[f.ID] {
			if strings.TrimSpace(f.Text) == "" {
				return s, errors.New("empty required fragment")
			}
			s.Relevant += size
		} else if !p.Full {
			s.Omitted = append(s.Omitted, f.ID)
			continue
		}
		blocks = append(blocks, f.Text)
		s.Taken = append(s.Taken, f.ID)
	}
	s.Bytes = s.Relevant
	if p.Full {
		s.Bytes = s.FullBytes
	}
	if s.Bytes > p.Budget {
		return s, fmt.Errorf("step %q requires %d bytes, budget is %d", s.ID, s.Bytes, p.Budget)
	}
	s.Prompt = strings.Join(blocks, "\n\n")
	return s, nil
}

// Save stores private input outside the sandbox and the shared registry.
// No task-supplied string is used as a pathname.
func (t Trace) Save(root string) (string, error) {
	data, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	tree, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer tree.Close()
	dir := ".aipdlc/context"
	for _, name := range []string{".aipdlc", dir} {
		if err := tree.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := tree.Lstat(name)
		if err != nil || !info.IsDir() {
			return "", errors.New("invalid private context directory")
		}
	}
	path := filepath.Join(dir, digest+".json")
	f, err := tree.OpenFile(path, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600)
	if os.IsExist(err) {
		_, err = Load(root, digest)
		return digest, err
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	return digest, f.Sync()
}

func Load(root, digest string) (Trace, error) {
	var t Trace
	if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha256.Size {
		return t, errors.New("missing context digest")
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return t, err
	}
	defer tree.Close()
	data, err := tree.ReadFile(filepath.Join(".aipdlc/context", digest+".json"))
	if err != nil {
		return t, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return t, errors.New("altered context trace")
	}
	err = json.Unmarshal(data, &t)
	return t, err
}
