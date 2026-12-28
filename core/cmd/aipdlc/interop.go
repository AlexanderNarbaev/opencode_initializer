package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"opencode-initializer/core/policy"
	"opencode-initializer/core/release"
	"opencode-initializer/core/types"
)

const importTable = "imports.jsonl"

var projectKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,31}$`)
var eventKey = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]{0,47}$`)

// The operator pins the complete manifest separately from the export.
// The export alone must never pick the checkout, adapter or subject.
type exportManifest struct {
	Version       string `json:"version"`
	Kind          string `json:"kind"`
	Project       string `json:"project"`
	Revision      string `json:"revision"`
	Event         string `json:"event"`
	ExportedAt    string `json:"exported_at"`
	SHA256        string `json:"sha256"`
	TaskRef       string `json:"task_ref,omitempty"`
	ReleaseRef    string `json:"release_ref,omitempty"`
	ReleaseDigest string `json:"release_digest,omitempty"`
}

type importReceipt struct {
	exportManifest
	ID             string   `json:"id"`
	ManifestSHA256 string   `json:"manifest_sha256"`
	Status         string   `json:"status"`
	TaskRefs       []string `json:"task_refs,omitempty"`
	junitCounts
	Signal    string `json:"signal,omitempty"`
	Observed  string `json:"observed,omitempty"`
	Threshold string `json:"threshold,omitempty"`
	SampledAt string `json:"sampled_at,omitempty"`
}

func runInterop(args []string) int {
	if len(args) == 0 {
		return failCycle(errors.New("choose jira, youtrack, junit or prometheus"))
	}
	flags := flag.NewFlagSet("interop", flag.ContinueOnError)
	manifest := flags.String("manifest", "", "detached export manifest")
	expected := flags.String("sha256", "", "independently trusted manifest SHA-256")
	input := flags.String("input", "", "local tracker JSON, JUnit XML or Prometheus instant query JSON")
	apply := flags.Bool("apply", false, "record a receipt and propose work")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return 2
	}
	root := openStore().Root
	raw, err := readBoundedFile(*manifest, 65536)
	var m exportManifest
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != *expected ||
		!uniqueExportKeys(raw) || decodeContract(raw, &m) != nil || m.Version != "1.0.0" ||
		m.Kind != args[0] || !projectKey.MatchString(m.Project) || !eventKey.MatchString(m.Event) {
		return failCycle(errors.New("invalid or untrusted export manifest"))
	}
	if err := m.authorize(root); err != nil {
		return failCycle(err)
	}
	data, err := readBoundedFile(*input, maxTrackerBytes)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != m.SHA256 {
		return failCycle(errors.New("invalid export file or digest mismatch"))
	}
	receipt := importReceipt{exportManifest: m, ID: "IMP-" + m.Kind + "-" + m.Project + "-" + m.Event, ManifestSHA256: *expected}
	tasks, err := receipt.proposals(root, data)
	if err != nil {
		return failCycle(err)
	}
	for _, task := range tasks {
		receipt.TaskRefs = append(receipt.TaskRefs, task.ID)
	}
	inserted, err := receipt.record(root, tasks, *apply)
	if err != nil {
		return failCycle(err)
	}
	printJSON(struct {
		importReceipt
		Applied  bool `json:"applied"`
		Inserted int  `json:"inserted"`
	}{receipt, *apply, inserted})
	switch receipt.Status {
	case "fail", "incomplete", "degraded":
		return 3
	}
	return 0
}

func (m exportManifest) authorize(root string) error {
	if os.Getenv("AIPDLC_INTEROP_ALLOW") != m.Project+":"+m.Kind {
		return errors.New("missing or mismatched AIPDLC_INTEROP_ALLOW")
	}
	if _, err := readExtensions(root); err != nil {
		return err
	}
	if _, err := readSources(root); err != nil {
		return err
	}
	info, err := os.Lstat(filepath.Join(root, "knowledge"))
	if err != nil || !info.IsDir() {
		return errors.New("expected a local knowledge directory")
	}
	// Ignore alternate repositories, config overrides and lazy network fetches.
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSuffix(string(out), "\n")
	}
	if git("config", "--local", "--no-includes", "--get-all", "aipdlc.project") != m.Project ||
		git("rev-parse", "--show-toplevel", "--verify", "HEAD^{commit}") != root+"\n"+m.Revision {
		return errors.New("export project or revision does not match the checkout")
	}
	at, err := time.Parse(time.RFC3339Nano, m.ExportedAt)
	if age := time.Since(at); err != nil || age < 0 || age > 24*time.Hour {
		return errors.New("invalid or expired export timestamp")
	}
	rights, err := readRights(root)
	if err != nil {
		return err
	}
	capabilities := []string{types.CapabilitySpecify}
	switch m.Kind {
	case "junit":
		capabilities = append(capabilities, types.CapabilityTest)
	case "prometheus":
		capabilities = append(capabilities, types.CapabilityResearch)
	case "jira", "youtrack":
	default:
		return errors.New("unsupported export kind")
	}
	for _, c := range capabilities {
		if !policy.Decide(policy.Request{Capability: c, Rights: rights, Labels: []string{"interop", m.Kind}}).Allowed {
			return errors.New("policy refused import")
		}
	}
	return nil
}

// Group validates each JSONL table and locks it for the full check and write.
// Preserve existing rows byte-for-byte, including owner approvals and local edits.
func importRows[T any](raw []byte) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var rows []T
	for dec.More() {
		var row T
		if err := dec.Decode(&row); err != nil {
			return nil, errors.New("invalid import registry row")
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func appendImport(files map[string][]byte, name string, row any) error {
	data, err := json.Marshal(row)
	if err != nil {
		return err
	}
	old := files[name]
	if len(old) > 0 && old[len(old)-1] != '\n' {
		old = append(old, '\n')
	}
	files[name] = append(append(old, data...), '\n')
	return nil
}

func (r importReceipt) record(root string, tasks []types.Task, apply bool) (int, error) {
	names := []string{importTable, "tasks.jsonl"}
	if r.Kind == "prometheus" {
		names = append(names, "releases.jsonl", "approvals.jsonl")
	}
	inserted := 0
	err := types.Group(filepath.Join(root, "knowledge"), names, func(files map[string][]byte) error {
		if err := r.authorize(root); err != nil {
			return err
		}
		if r.Kind == "prometheus" {
			if err := r.checkRelease(root, files); err != nil {
				return err
			}
		}
		current, err := importRows[types.Task](files["tasks.jsonl"])
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, task := range current {
			known[task.ID] = true
		}
		if r.Kind == "junit" && !known[r.TaskRef] {
			return errors.New("unknown CI task")
		}
		previous, err := importRows[importReceipt](files[importTable])
		if err != nil {
			return err
		}
		imported := map[string]bool{}
		repeat := false
		for _, p := range previous {
			if p.Kind != r.Kind || p.Project != r.Project {
				continue
			}
			for _, id := range p.TaskRefs {
				imported[id] = true
			}
			if p.ID == r.ID {
				if digest(p) != digest(r) {
					return errors.New("conflicting import event")
				}
				repeat = true
			}
			if p.Revision == r.Revision && p.TaskRef == r.TaskRef && p.ReleaseRef == r.ReleaseRef && p.Signal == r.Signal {
				if r.Signal != "" && r.SampledAt == p.SampledAt && p.ID != r.ID {
					return errors.New("sample already belongs to another event")
				}
				if olderExport(r.ExportedAt, p.ExportedAt) || r.Signal != "" && olderExport(r.SampledAt, p.SampledAt) {
					return errors.New("superseded export")
				}
			}
		}
		for _, task := range tasks {
			if known[task.ID] != imported[task.ID] {
				return errors.New("missing imported proposal or conflicting local task")
			}
			if apply && !known[task.ID] {
				if err := appendImport(files, "tasks.jsonl", task); err != nil {
					return err
				}
				inserted++
			}
		}
		if !apply || repeat {
			return nil
		}
		return appendImport(files, importTable, r)
	})
	return inserted, err
}

func olderExport(current, previous string) bool {
	a, e1 := time.Parse(time.RFC3339Nano, current)
	b, e2 := time.Parse(time.RFC3339Nano, previous)
	return e1 != nil || e2 != nil || a.Before(b)
}

func (r importReceipt) checkRelease(root string, files map[string][]byte) error {
	sampled, err := time.Parse(time.RFC3339Nano, r.SampledAt)
	if age := time.Since(sampled); err != nil || age < 0 || age > 5*time.Minute {
		return errors.New("invalid or expired observation")
	}
	releases, err := importRows[types.Release](files["releases.jsonl"])
	if err != nil {
		return err
	}
	approvals, err := importRows[types.Approval](files["approvals.jsonl"])
	if err != nil {
		return err
	}
	for i := len(releases) - 1; i >= 0; i-- {
		current := releases[i]
		if current.ID != r.ReleaseRef {
			continue
		}
		if isPilot(current) || current.Status != types.ReleaseReleased || len(current.Artifacts) == 0 ||
			current.Attestation == nil || current.Attestation.SubjectDigest != r.ReleaseDigest ||
			olderExport(r.SampledAt, current.ReleasedAt) {
			break
		}
		approved := slices.ContainsFunc(approvals, func(a types.Approval) bool {
			return a.ID == current.ApprovalRef && a.SubjectKind == "release" && a.SubjectRef == current.ID &&
				a.Decision == "approved" && strings.TrimSpace(a.By) != ""
		})
		if valid, _ := release.Verify(current, root); approved && valid {
			return nil
		}
		break
	}
	return errors.New("a current, approved non-pilot release with matching artifacts is required")
}
