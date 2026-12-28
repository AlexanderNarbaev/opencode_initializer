package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"opencode-initializer/core/store"
)

type finding struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Requirement string   `json:"requirement"`
	Scope       string   `json:"scope"`
	Finding     string   `json:"finding"`
	Gap         string   `json:"gap"`
	Evidence    []string `json:"evidence"`
	Local       []string `json:"local"`
	CI          []string `json:"ci"`
	External    []string `json:"external"`
}

type readinessRegistry struct {
	Version  string                    `json:"version"`
	Baseline string                    `json:"baseline"`
	Criteria []finding                 `json:"criteria"`
	Profiles map[string][]profileCheck `json:"profiles"`
	Jobs     map[string]string         `json:"jobs"`
}
type profileCheck struct {
	Name      string `json:"name"`
	Criterion string `json:"criterion"`
	Scope     string `json:"scope"`
}
type receipt struct {
	CheckedAt string            `json:"checked_at"`
	Files     map[string]string `json:"files"`
	Checks    map[string]struct {
		Exit   *int     `json:"exit"`
		Output []string `json:"output"`
	} `json:"checks"`
}

func readProof(root *os.Root) (receipt, error) {
	var r receipt
	raw, err := root.ReadFile("knowledge/execution-proof.json")
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal(raw, &r); err != nil {
		return r, err
	}
	for _, name := range []string{"knowledge/readiness.json", "knowledge/route-study.json", "tests/ci/verify_aipdlc.py", "core/cmd/aipdlc/readiness.go"} {
		if r.Files[name] == "" {
			return r, fmt.Errorf("missing input %s", name)
		}
	}
	for name, expected := range r.Files {
		data, err := root.ReadFile(name)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != expected {
			return r, fmt.Errorf("stale proof for %s; rerun tests/ci/verify_aipdlc.py", name)
		}
	}
	return r, nil
}

func validateReadiness(reg readinessRegistry, proof receipt, root *os.Root) error {
	validJob := regexp.MustCompile(`^https://github\.com/AlexanderNarbaev/opencode_initializer/actions/runs/[0-9]+/job/[0-9]+$`)
	if reg.Version != "1.0.0" || len(reg.Criteria) != 24 || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(reg.Baseline) || proof.CheckedAt == "" {
		return fmt.Errorf("incomplete readiness registry or proof")
	}
	for i, c := range reg.Criteria {
		if c.ID != fmt.Sprintf("C%d", i+1) || c.Title == "" || c.Requirement == "" || c.Finding == "" || c.Gap == "" || len(c.Evidence) == 0 || len(c.Local) == 0 || !slices.Contains([]string{"local", "ci", "partial", "open"}, c.Scope) {
			return fmt.Errorf("invalid finding at C%d", i+1)
		}
		for _, ref := range c.Evidence {
			path, symbol, _ := strings.Cut(ref, "::")
			data, err := root.ReadFile(path)
			if err != nil || !bytes.Contains(data, []byte(symbol)) {
				return fmt.Errorf("%s: missing source %s", c.ID, ref)
			}
		}
		for _, ref := range c.Local {
			suite, test, _ := strings.Cut(ref, "::")
			check, ok := proof.Checks[suite]
			if !ok || check.Exit == nil || *check.Exit != 0 || len(check.Output) == 0 || (test != "" && !slices.Contains(check.Output, test)) || ((suite == "core" || suite == "operator") && test == "") {
				return fmt.Errorf("%s: no passing result for %s", c.ID, ref)
			}
		}
		if c.Scope == "ci" && len(c.CI) == 0 {
			return fmt.Errorf("%s: missing job", c.ID)
		}
		for _, job := range c.CI {
			if !validJob.MatchString(reg.Jobs[job]) {
				return fmt.Errorf("%s: unknown job %q", c.ID, job)
			}
		}
		for _, ref := range c.External {
			if !slices.Contains([]string{"knowledge/route-study.json", "knowledge/change-study.json", "knowledge/tracker-study.json"}, ref) || proof.Files[ref] == "" {
				return fmt.Errorf("%s: unbound external record", c.ID)
			}
		}
	}
	return nil
}

// A partial observation cannot satisfy a profile's required scope.
// An empty criterion names a check for which there is no evidence yet.
func missingChecks(reg readinessRegistry, profile string) ([]string, error) {
	checks := reg.Profiles[profile]
	if len(checks) == 0 {
		return nil, fmt.Errorf("unknown or empty profile %q", profile)
	}
	var missing = []string{}
	seen := map[string]bool{}
	for _, q := range checks {
		if q.Name == "" || seen[q.Name] || !slices.Contains([]string{"local", "ci", "external"}, q.Scope) {
			return nil, fmt.Errorf("invalid profile check %q", q.Name)
		}
		seen[q.Name] = true
		i := slices.IndexFunc(reg.Criteria, func(c finding) bool { return c.ID == q.Criterion })
		if i < 0 && q.Criterion != "" {
			return nil, fmt.Errorf("unknown criterion %q", q.Criterion)
		}
		if i < 0 || reg.Criteria[i].Scope != q.Scope {
			missing = append(missing, q.Name+" ("+q.Scope+")")
		}
	}
	return missing, nil
}

func readinessReport(s *store.Store, profile string) (map[string]any, error) {
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	proof, err := readProof(root)
	if err != nil {
		return nil, err
	}
	var reg readinessRegistry
	data, err := root.ReadFile("knowledge/readiness.json")
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&reg); err != nil {
		return nil, err
	}
	if err = validateReadiness(reg, proof, root); err != nil {
		return nil, err
	}
	for name := range reg.Profiles {
		if _, err = missingChecks(reg, name); err != nil {
			return nil, err
		}
	}
	missing, err := missingChecks(reg, profile)
	if err != nil {
		return nil, err
	}
	list, err := s.Tasks()
	if err != nil {
		return nil, err
	}
	tasks := map[string]any{}
	for _, t := range list {
		if fields := strings.Split(t.ID, "-"); len(fields) == 3 && strings.HasPrefix(t.ID, "T-W") {
			tasks[t.ID] = map[string]string{"wave": fields[1], "status": t.Status, "title": t.Title}
		}
	}
	sites, err := s.SiteReviews()
	if err != nil {
		return nil, err
	}
	study, err := root.ReadFile(filepath.Join("knowledge", "route-study.json"))
	if err != nil || !json.Valid(study) {
		return nil, fmt.Errorf("invalid route study")
	}
	return map[string]any{"site_reviews": sites, "criteria": reg.Criteria, "profile": profile, "missing": missing, "ready": len(missing) == 0,
		"tasks": tasks, "total": len(reg.Criteria), "checked_at": proof.CheckedAt, "baseline": reg.Baseline, "jobs": reg.Jobs, "study": json.RawMessage(study)}, nil
}

func runReadiness(args []string) int {
	flags := flag.NewFlagSet("readiness", flag.ContinueOnError)
	profile := flags.String("profile", "production", "product readiness profile")
	asJSON := flags.Bool("json", false, "emit a machine-readable report")
	require := flags.Bool("require", false, "fail when required checks are missing")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return 2
	}
	report, err := readinessReport(openStore(), *profile)
	if err != nil {
		return failCycle(err)
	}
	if *asJSON {
		if err = json.NewEncoder(os.Stdout).Encode(report); err != nil {
			return failCycle(err)
		}
	} else {
		fmt.Printf("%s ready=%t   checked %s   CI baseline %s\n", *profile, report["ready"], report["checked_at"], report["baseline"])
		for _, site := range report["site_reviews"].([]store.SiteStatus) {
			printSite(site)
		}
		for _, q := range report["missing"].([]string) {
			fmt.Println("Missing:", q)
		}
		for _, c := range report["criteria"].([]finding) {
			fmt.Printf("%s [%s] %s — %s\n  Gap: %s\n  Local: %s\n", c.ID, c.Scope, c.Title, c.Finding, c.Gap, strings.Join(c.Local, ", "))
			for _, job := range c.CI {
				fmt.Println("  CI:", report["jobs"].(map[string]string)[job])
			}
			for _, source := range c.External {
				fmt.Println("  External:", source)
			}
		}
	}
	if *require && report["ready"] != true {
		return 1
	}
	return 0
}
