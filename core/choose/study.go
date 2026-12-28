package choose

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// A study is an offline comparison of two predeclared models on one revision.
// The name "adaptive" in the old study describes the recorded arm. It does
// not imply that the recorded default ever changed.
type study struct {
	Revision string    `json:"revision"`
	Fixed    string    `json:"fixed"`
	Default  string    `json:"default"`
	Attempts []attempt `json:"attempts"`
}

type attempt struct {
	Task       string   `json:"task"`
	Source     string   `json:"source_sha256"`
	Input      string   `json:"input_sha256"`
	Output     string   `json:"answer_sha256"`
	Model      string   `json:"model"`
	Context    string   `json:"context"`
	Arm        string   `json:"arm"`
	Verified   *bool    `json:"verified"`
	In         *int64   `json:"tokens_in"`
	Out        *int64   `json:"tokens_out"`
	Duration   *int64   `json:"duration_ms"`
	Edited     *string  `json:"edited_sha256"`
	Started    string   `json:"started_at"`
	VerifiedAt string   `json:"verified_at"`
	Answer     *string  `json:"answer"`
	Surcharge  *float64 `json:"surcharge_usd"`

	start, end, checked, reviewed time.Time
	accepted                      *bool
}

type review struct {
	Identity []any  `json:"identity"`
	Accepted *bool  `json:"accepted"`
	By       string `json:"by"`
	Decided  string `json:"decided_at"`
}

func digestOK(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && s == strings.ToLower(s)
}

func (a *attempt) valid(s study, serial bool) bool {
	if !(a.Arm == "fixed" && a.Model == s.Fixed || a.Arm == "adaptive" && a.Model == s.Default) ||
		strings.TrimSpace(a.Task) == "" || strings.TrimSpace(a.Context) == "" ||
		!digestOK(a.Source) || !digestOK(a.Input) || !digestOK(a.Output) ||
		a.Edited != nil && !digestOK(*a.Edited) || a.Verified == nil ||
		a.Answer != nil && fmt.Sprintf("%x", sha256.Sum256([]byte(*a.Answer))) != a.Output ||
		a.Surcharge == nil || *a.Surcharge != 0 {
		return false
	}
	// Bound totals and time.Duration arithmetic before using imported counters.
	for _, n := range []*int64{a.In, a.Out, a.Duration} {
		if n == nil || *n < 0 || *n > 1e12 {
			return false
		}
	}
	start, err := time.Parse(time.RFC3339Nano, a.Started)
	if err != nil || start.IsZero() {
		return false
	}
	a.start, a.end = start, start.Add(time.Duration(*a.Duration)*time.Millisecond)
	if a.VerifiedAt != "" {
		a.checked, err = time.Parse(time.RFC3339Nano, a.VerifiedAt)
		return err == nil && !a.checked.Before(a.end)
	}
	// The W9 serial runner verifies the edit before sending another request.
	// Duration alone is insufficient for other protocols.
	if serial {
		a.checked = a.end
	}
	return true
}

// Match the identity in scripts/aipdlc-value.py before reading a decision.
// Never use inline human_accepted flags or task-level approvals as reviews.
func (a *attempt) attach(r review) bool {
	expected, _ := json.Marshal([]any{a.Task, a.Source, a.Input, a.Output, a.Model, a.Context, a.Arm,
		a.Verified, a.In, a.Out, a.Duration, a.Edited, a.Started})
	actual, err := json.Marshal(r.Identity)
	if err != nil || !bytes.Equal(expected, actual) || r.Accepted != nil && *r.Accepted && !*a.Verified {
		return false
	}
	if r.Accepted == nil || strings.TrimSpace(r.By) == "" || r.Decided == "" {
		return true // A review without provenance cannot enter the historical policy.
	}
	a.reviewed, err = time.Parse(time.RFC3339Nano, r.Decided)
	a.accepted = r.Accepted
	return err == nil && !a.reviewed.Before(a.end) && !a.reviewed.Before(a.checked)
}

type pair struct {
	fixed, other *attempt
	start        time.Time
}

func (s study) pairs(raw []byte, policy ReplayPolicy) ([]pair, error) {
	if strings.TrimSpace(s.Revision) == "" || strings.TrimSpace(s.Fixed) == "" ||
		strings.TrimSpace(s.Default) == "" || s.Fixed == s.Default || len(s.Attempts) == 0 || len(s.Attempts) > 20000 {
		return nil, errors.New("expected one revision and paired attempts on two distinct declared models")
	}
	if policy.Allow != nil && (!slices.Contains(policy.Allow, s.Fixed) || !slices.Contains(policy.Allow, s.Default)) {
		return nil, errors.New("study model outside the replay allowlist")
	}
	var owner struct {
		Reviews map[string]review `json:"reviews"`
	}
	if raw != nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if !json.Valid(raw) || d.Decode(&owner) != nil || len(owner.Reviews) != len(s.Attempts) {
			return nil, errors.New("expected one review entry per attempt")
		}
	}

	grouped := map[[2]string]*pair{}
	inputs := map[string]bool{}
	sources := map[string]string{}
	var timeline []*attempt
	for i := range s.Attempts {
		a := &s.Attempts[i]
		if !a.valid(s, policy.Serial) {
			return nil, fmt.Errorf("invalid or ineligible study attempt %d", i)
		}
		if raw != nil && !a.attach(owner.Reviews[fmt.Sprintf("%s-%d", a.Output, i)]) {
			return nil, fmt.Errorf("invalid or mismatched review for attempt %d", i)
		}
		if policy.Serial {
			timeline = append(timeline, a)
		}
		key := [2]string{a.Task, a.Context}
		p := grouped[key]
		if p == nil {
			if inputs[a.Input] || sources[a.Task] != "" && sources[a.Task] != a.Source {
				return nil, errors.New("repeated input or changed task snapshot")
			}
			inputs[a.Input], sources[a.Task] = true, a.Source
			p = &pair{start: a.start}
			grouped[key] = p
		}
		if a.start.Before(p.start) {
			p.start = a.start
		}
		slot := &p.fixed
		if a.Arm == "adaptive" {
			slot = &p.other
		}
		if *slot != nil {
			return nil, errors.New("duplicate study arm")
		}
		*slot = a
	}
	slices.SortFunc(timeline, func(a, b *attempt) int { return a.start.Compare(b.start) })
	for i := 1; i < len(timeline); i++ {
		if !timeline[i-1].checked.Before(timeline[i].start) {
			return nil, errors.New("overlap in serial study")
		}
	}
	var pairs []pair
	for _, p := range grouped {
		if p.fixed == nil || p.other == nil || p.fixed.Input != p.other.Input || p.fixed.Source != p.other.Source {
			return nil, errors.New("missing arm or mismatched prompt")
		}
		pairs = append(pairs, *p)
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		if n := a.start.Compare(b.start); n != 0 {
			return n
		}
		return strings.Compare(a.fixed.Input, b.fixed.Input)
	})
	return pairs, nil
}
