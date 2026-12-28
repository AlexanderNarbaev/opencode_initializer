package choose

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"
)

// ReplayPolicy controls an offline simulation only. It grants no execution
// rights, makes no requests and never feeds scores to the live selector.
type ReplayPolicy struct {
	Minimum int      `json:"min_samples"`
	Noise   float64  `json:"noise"`
	Serial  bool     `json:"serial"`
	Allow   []string `json:"allow,omitempty"`
}

type ReplayReport struct {
	Revision string           `json:"revision"`
	Fixed    string           `json:"fixed_model"`
	Default  string           `json:"default_model"`
	Policy   ReplayPolicy     `json:"policy"`
	Checks   ReplayComparison `json:"checks"`
	Human    ReplayComparison `json:"human"`
}

type ReplayArms struct {
	Fixed    ReplayTotals `json:"fixed"`
	Default  ReplayTotals `json:"unchanged_default"`
	Adaptive ReplayTotals `json:"adaptive"`
}

func (arms *ReplayArms) add(p pair, pick *attempt) {
	arms.Fixed.add(p.fixed)
	arms.Default.add(p.other)
	arms.Adaptive.add(pick)
}

type ReplayComparison struct {
	ReplayArms
	Evaluation ReplayArms       `json:"after_warmup_totals"`
	Decisions  []ReplayDecision `json:"decisions"`
	Switches   int              `json:"different_from_fixed"`
	HeldOut    int              `json:"after_warmup"`
	Winner     *string          `json:"winner"`
	Reason     string           `json:"reason"`
}

type ReplayDecision struct {
	Task       string `json:"task"`
	Context    string `json:"context"`
	AsOf       string `json:"as_of"`
	PriorPairs int    `json:"prior_pairs"`
	Model      string `json:"model"`
	Reason     string `json:"reason"`
}

type ReplayTotals struct {
	Attempts int   `json:"attempts"`
	Verified int   `json:"verified"`
	Reviewed int   `json:"reviewed"`
	Accepted *int  `json:"accepted"`
	In       int64 `json:"tokens_in"`
	Out      int64 `json:"tokens_out"`
	Duration int64 `json:"duration_ms"`
}

func (t *ReplayTotals) add(a *attempt) {
	t.Attempts++
	t.In += *a.In
	t.Out += *a.Out
	t.Duration += *a.Duration
	if *a.Verified {
		t.Verified++
	}
	if a.accepted != nil {
		t.Reviewed++
		if t.Accepted == nil {
			t.Accepted = new(int)
		}
		if *a.accepted {
			*t.Accepted++
		}
	}
}

func Replay(data, reviews []byte, policy ReplayPolicy) (ReplayReport, error) {
	var s study
	if policy.Minimum < 1 || math.IsNaN(policy.Noise) || policy.Noise < 0 || policy.Noise > 1 || json.Unmarshal(data, &s) != nil {
		return ReplayReport{}, errors.New("invalid replay policy or study")
	}
	pairs, err := s.pairs(reviews, policy)
	if err != nil {
		return ReplayReport{}, err
	}
	return ReplayReport{Revision: s.Revision, Fixed: s.Fixed, Default: s.Default, Policy: policy,
		Checks: comparePast(pairs, policy, false), Human: comparePast(pairs, policy, true)}, nil
}

type past struct {
	n, fixed, other          int
	fixedTokens, otherTokens int64
}

func (p *past) observe(pair pair, human bool) {
	p.n++
	p.fixedTokens += *pair.fixed.In + *pair.fixed.Out
	p.otherTokens += *pair.other.In + *pair.other.Out
	a, b := pair.fixed.Verified, pair.other.Verified
	if human {
		a, b = pair.fixed.accepted, pair.other.accepted
	}
	if *a {
		p.fixed++
	}
	if *b {
		p.other++
	}
}

// Use the fixed model during warmup. A switch then has to earn its place
// against that same baseline. Token use can only break an exact quality tie.
func (p past) selectOther(policy ReplayPolicy) (bool, string) {
	switch {
	case p.n < policy.Minimum:
		return false, "insufficient prior pairs"
	case float64(p.other-p.fixed) > policy.Noise*float64(p.n):
		return true, "higher prior success rate"
	case p.other == p.fixed && p.other > 0 && float64(p.otherTokens) < float64(p.fixedTokens)*(1-policy.Noise):
		return true, "equal prior successes and fewer tokens"
	default:
		return false, "no improvement beyond noise"
	}
}

// A pair is usable once BOTH outcomes are available. Sorting by this time
// separately handles parallel calls, late decisions and reordered imports.
func (p pair) ready(human bool) time.Time {
	a, b := p.fixed.checked, p.other.checked
	if human {
		a, b = p.fixed.reviewed, p.other.reviewed
	}
	if a.IsZero() || b.IsZero() {
		return time.Time{}
	}
	if a.After(b) {
		return a
	}
	return b
}

func comparePast(pairs []pair, policy ReplayPolicy, human bool) ReplayComparison {
	var out ReplayComparison
	var observed []pair
	for _, p := range pairs {
		if !p.ready(human).IsZero() {
			observed = append(observed, p)
		}
	}
	slices.SortFunc(observed, func(a, b pair) int { return a.ready(human).Compare(b.ready(human)) })
	stats := map[string]past{}
	kept, changed := map[string]bool{}, map[string]bool{}
	test := &out.Evaluation
	for _, p := range pairs {
		for len(observed) > 0 && observed[0].ready(human).Before(p.start) {
			key := observed[0].fixed.Context
			h := stats[key]
			h.observe(observed[0], human)
			stats[key] = h
			observed = observed[1:]
		}
		h := stats[p.fixed.Context]
		swap, reason := h.selectOther(policy)
		pick := p.fixed
		if swap {
			pick = p.other
			out.Switches++
		}
		out.Decisions = append(out.Decisions, ReplayDecision{Task: pick.Task, Context: pick.Context,
			AsOf: p.start.UTC().Format(time.RFC3339Nano), PriorPairs: h.n, Model: pick.Model, Reason: reason})
		out.ReplayArms.add(p, pick)
		if h.n >= policy.Minimum {
			out.HeldOut++
			test.add(p, pick)
			if swap {
				changed[pick.Task] = true
			} else {
				kept[pick.Task] = true
			}
		}
	}
	// A machine check can never establish an acceptance advantage. Require
	// support for each decision on distinct tasks after warmup and improvement
	// over BOTH constant choices, including the original default.
	switch {
	case !human:
		out.Reason = "machine checks only"
	case out.Fixed.Reviewed != len(pairs) || out.Default.Reviewed != len(pairs):
		out.Reason = "missing timed human reviews"
	case len(kept) < policy.Minimum || len(changed) < policy.Minimum:
		out.Reason = "insufficient held-out tasks for both decisions"
	case float64(*test.Adaptive.Accepted-max(*test.Fixed.Accepted, *test.Default.Accepted)) <= policy.Noise*float64(out.HeldOut):
		out.Reason = "no acceptance advantage over both constant routes"
	default:
		winner := "adaptive"
		out.Winner = &winner
		out.Reason = "higher observed acceptance on these held-out pairs"
	}
	return out
}
