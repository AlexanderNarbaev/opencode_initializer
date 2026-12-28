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
	ID   string `json:"id"`
	Text string `json:"text"`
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

func (p Plan) Prepare(i int, required string) (Step, error) {
	var s Step
	if p.Budget < 1 || p.Budget > MaxBudget || i < 0 || i >= len(p.Steps) || len(p.Steps) > 64 {
		return s, errors.New("invalid context budget or step count")
	}
	ins := p.Steps[i]
	s.ID = ins.ID
	if ins.ID == "" || slices.ContainsFunc(p.Steps[:i], func(v Instruction) bool { return v.ID == ins.ID }) {
		return s, errors.New("invalid or duplicate context step")
	}
	s.Prompt = required
	if ins.Text != "" {
		s.Prompt += "\n\n" + ins.Text
	}
	s.Relevant = len(s.Prompt)
	s.FullBytes = s.Relevant
	seen := map[string]bool{}
	for _, f := range p.Parts {
		if f.ID == "" || seen[f.ID] {
			return s, errors.New("invalid or duplicate fragment")
		}
		seen[f.ID] = true
		size := 2 + len(f.Text)
		s.FullBytes += size
		if slices.Contains(ins.Refs, f.ID) {
			s.Relevant += size
		} else if !p.Full {
			s.Omitted = append(s.Omitted, f.ID)
			continue
		}
		s.Prompt += "\n\n" + f.Text
		s.Taken = append(s.Taken, f.ID)
	}
	for _, ref := range ins.Refs {
		if !seen[ref] {
			return s, fmt.Errorf("unknown fragment %q", ref)
		}
	}
	s.Bytes = len(s.Prompt)
	if s.Bytes > p.Budget || !utf8.ValidString(s.Prompt) || strings.ContainsRune(s.Prompt, 0) {
		return s, fmt.Errorf("step %q requires valid text within budget (%d of %d bytes)", s.ID, s.Bytes, p.Budget)
	}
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
