package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

// A site decision attests placement by an owner. The local runner cannot attest it.
type siteSummary struct {
	Kit         string   `json:"kit_sha256"`
	Trial       string   `json:"trial_id"`
	Executor    string   `json:"executor"`
	Profiles    []string `json:"profiles"`
	Controls    []string `json:"controls"`
	Schema      string   `json:"schema_check"`
	Environment *bool    `json:"environment_verified"`
}

type SiteReview struct {
	Version   string          `json:"version"`
	ID        string          `json:"id"`
	Site      string          `json:"site"`
	Decision  string          `json:"decision"`
	DecidedAt string          `json:"decided_at"`
	Owner     bool            `json:"owner_confirmed"`
	Public    bool            `json:"publication_authorized"`
	Summary   json.RawMessage `json:"summary"`
}

type SiteStatus struct {
	Kit       string `json:"kit_sha256"`
	Corporate string `json:"corporate"`
	Cloud     string `json:"cloud"`
	Both      bool   `json:"both_approved"`
}

var (
	kitPattern   = regexp.MustCompile("^[a-f0-9]{64}$")
	trialPattern = regexp.MustCompile("^[a-f0-9]{40}$")
	errSummary   = errors.New("expected an unmodified, anonymous C1 summary for this kit")
	errDecisions = errors.New("inconsistent site review history")
)

// All fields are mandatory. Go's standard struct decoder alone accepts duplicate
// names and aliases differing only by case. Check the exact key set as well.
func exactSiteObject(raw []byte, dst any) bool {
	if len(raw) > 8192 || json.Unmarshal(raw, dst) != nil {
		return false
	}
	spec, err := json.Marshal(dst)
	if err != nil {
		return false
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(spec, &keys) != nil {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || keys[name] == nil || d.Decode(new(json.RawMessage)) != nil {
			return false
		}
		delete(keys, name)
	}
	return len(keys) == 0
}

func parseSiteSummary(raw []byte) (siteSummary, error) {
	var s siteSummary
	if !exactSiteObject(raw, &s) || !kitPattern.MatchString(s.Kit) || !trialPattern.MatchString(s.Trial) ||
		s.Executor != "local" || s.Schema != "passed" || s.Environment == nil || *s.Environment ||
		!slices.Equal(s.Profiles, []string{"local", "corporate", "cloud"}) ||
		!slices.Equal(s.Controls, []string{"pass awaiting_approval", "fail failed"}) {
		return siteSummary{}, errSummary
	}
	return s, nil
}

type siteLedger struct {
	count  int
	kits   map[string]SiteStatus
	trials map[string]bool
	// Only the currently approved trial can be withdrawn by replaying its summary.
	current map[[2]string]string
}

func (l *siteLedger) status(kit string) SiteStatus {
	if v, ok := l.kits[kit]; ok {
		return v
	}
	return SiteStatus{Kit: kit, Corporate: "pending", Cloud: "pending"}
}

func (l *siteLedger) apply(r SiteReview) error {
	_, err := time.Parse(time.RFC3339, r.DecidedAt)
	if err != nil || r.Version != types.ContractVersion || r.ID != fmt.Sprintf("SR-%06d", l.count+1) ||
		!r.Owner || !r.Public || (r.Site != "corporate" && r.Site != "cloud") ||
		(r.Decision != "approved" && r.Decision != "rejected") {
		return errDecisions
	}
	s, err := parseSiteSummary(r.Summary)
	if err != nil {
		return err
	}
	key := [2]string{s.Kit, r.Site}
	if l.trials[s.Trial] && !(r.Decision == "rejected" && l.current[key] == s.Trial) {
		return errors.New("trial already used: require an independent new run")
	}
	l.trials[s.Trial] = true
	if r.Decision == "approved" {
		l.current[key] = s.Trial
	} else {
		delete(l.current, key)
	}
	status := l.status(s.Kit)
	if r.Site == "corporate" {
		status.Corporate = r.Decision
	} else {
		status.Cloud = r.Decision
	}
	status.Both = status.Corporate == "approved" && status.Cloud == "approved"
	l.kits[s.Kit] = status
	l.count++
	return nil
}

func parseSites(raw []byte) (*siteLedger, error) {
	ledger := &siteLedger{kits: map[string]SiteStatus{}, trials: map[string]bool{}, current: map[[2]string]string{}}
	for line := range bytes.Lines(raw) {
		var r SiteReview
		if !exactSiteObject(line, &r) {
			return nil, errDecisions
		}
		if err := ledger.apply(r); err != nil {
			return nil, err
		}
	}
	return ledger, nil
}

func (s *Store) SiteReviews() ([]SiteStatus, error) {
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	raw, err := root.ReadFile("knowledge/site-reviews.jsonl")
	if err != nil && !os.IsNotExist(err) {
		return nil, errDecisions
	}
	l, err := parseSites(raw)
	if err != nil {
		return nil, err
	}
	result := make([]SiteStatus, 0, len(l.kits))
	for _, v := range l.kits {
		result = append(result, v)
	}
	slices.SortFunc(result, func(a, b SiteStatus) int { return strings.Compare(a.Kit, b.Kit) })
	return result, nil
}

func (s *Store) SiteStatusFor(kit string) (SiteStatus, error) {
	if !kitPattern.MatchString(kit) {
		return SiteStatus{}, errSummary
	}
	rows, err := s.SiteReviews()
	if err != nil {
		return SiteStatus{}, err
	}
	for _, v := range rows {
		if v.Kit == kit {
			return v, nil
		}
	}
	return SiteStatus{Kit: kit, Corporate: "pending", Cloud: "pending"}, nil
}

// RecordSite stores only the typed projection. No source path, private log,
// account, arbitrary text or platform identifier is copied into the registry.
func (s *Store) RecordSite(kit, site, decision string, raw []byte, owner, public bool) (SiteStatus, error) {
	var result SiteStatus
	if !owner || !public {
		return result, errors.New("both owner confirmation and permission to publish the summary are required")
	}
	if (decision != "approve" && decision != "reject") || (site != "corporate" && site != "cloud") {
		return result, errors.New("choose one site (corporate or cloud) and one decision (approve or reject)")
	}
	summary, err := parseSiteSummary(raw)
	if err != nil || summary.Kit != kit {
		return result, errSummary
	}
	canonical, err := json.Marshal(summary)
	if err != nil {
		return result, err
	}
	path := types.KnowledgePath(s.Root, "site-reviews.jsonl")
	err = types.UpdateFile(path, func(history []byte) ([]byte, error) {
		l, err := parseSites(history)
		if err != nil {
			return nil, err
		}
		verdict := "approved"
		if decision == "reject" {
			verdict = "rejected"
		}
		row := SiteReview{Version: types.ContractVersion, ID: fmt.Sprintf("SR-%06d", l.count+1), Site: site,
			Decision: verdict, DecidedAt: types.Now(), Owner: owner, Public: public, Summary: canonical}
		if err := l.apply(row); err != nil {
			return nil, err
		}
		result = l.status(kit)
		line, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		if len(history) > 0 && history[len(history)-1] != '\n' {
			history = append(history, '\n')
		}
		return append(append(history, line...), '\n'), nil
	})
	return result, err
}
