package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"opencode-initializer/core/release"
	"opencode-initializer/core/types"
)

// Live actions require an explicit isolated Docker target.
func runRelease(args []string) int {
	flags := flag.NewFlagSet("release", flag.ExitOnError)
	action := flags.String("action", "show", "prepare, list, show, verify, approve, deploy, running, rollback")
	target := flags.String("target", "", "docker-pilot for an isolated deployment")
	title := flags.String("title", "", "what goes out, in one line")
	version := flags.String("version", "", "the version of the thing that goes out")
	artifacts := flags.String("artifacts", "", "the things that go out, separated by commas")
	taskRefs := flags.String("tasks", "", "the tasks the release carries, separated by commas")
	requirementRef := flags.String("requirement", "", "the requirement the release carries")
	rollbackMethod := flags.String("rollback-method", "", "how the release is taken back")
	rollbackRef := flags.String("rollback-ref", "", "what it is taken back to")
	rollbackCommand := flags.String("rollback-command", "", "the command that takes it back")
	releaseID := flags.String("id", "", "the release to act on")
	by := flags.String("by", "", "who approves")
	reason := flags.String("reason", "", "why, when the release is refused")
	refuse := flags.Bool("refuse", false, "refuse the release instead of approving it")
	asJSON := flags.Bool("json", false, "print as JSON")
	flags.Parse(args)

	words, flagsOf := splitWordsAndFlags(args)
	flags.Parse(flagsOf)
	if len(words) > 0 {
		*action = words[0]
	}

	s := openStore()
	root := s.Root

	if *action == "deploy" || *action == "running" || (*action == "rollback" && *target != "") {
		if *target != release.Pilot || *releaseID == "" {
			return failCycle(fmt.Errorf("specify --target docker-pilot and --id"))
		}
		return pilotAction(s, *action, *releaseID, strings.TrimSpace(*by), *asJSON)
	}
	switch *action {
	case "prepare":
		return prepareRelease(root, *title, *version, *artifacts, *taskRefs,
			*requirementRef, *rollbackMethod, *rollbackRef, *rollbackCommand, *asJSON)
	case "show":
		return showRelease(root, *releaseID, *asJSON)
	case "list":
		return listReleases(root, *asJSON)
	case "verify":
		return verifyRelease(root, *releaseID, *asJSON)
	case "approve":
		return approveRelease(root, *releaseID, *by, *reason, *refuse, *asJSON)
	case "rollback":
		return rollbackRelease(root, *releaseID, *by, *reason, *asJSON)
	default:
		fmt.Fprintln(os.Stderr, "aipdlc: what to do with the release? prepare, list, show, verify, approve, deploy, running or rollback")
		return 2
	}
}

// releasesPath says where the releases of the machine are.
func releasesPath(root string) string {
	return filepath.Join(root, "knowledge", "releases.jsonl")
}

// readReleases keeps the latest revision per ID in registry order. The last
// entry is still the default for operations without an explicit ID.
func readReleases(root string) ([]types.Release, error) {
	rows, err := types.LoadJSONL(releasesPath(root))
	if err != nil {
		return nil, err
	}
	out := make([]types.Release, 0, len(rows))
	seen := make(map[string]bool)
	for i := len(rows) - 1; i >= 0; i-- {
		value, err := types.FromMap[types.Release](rows[i])
		if err != nil {
			return nil, fmt.Errorf("release revision %d: %w", i+1, err)
		}
		if seen[value.ID] {
			continue
		}
		seen[value.ID] = true
		out = append(out, value)
	}
	slices.Reverse(out)
	return out, nil
}

func listReleases(root string, asJSON bool) int {
	releases, err := readReleases(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: cannot read releases: %v\n", err)
		return 1
	}
	if asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(releases); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	fmt.Println("Release registry (deployment state is not verified):")
	for _, r := range releases {
		fmt.Printf("%s  %s  %s  %s  tasks: %s\n", r.ID, r.Version, r.Status, r.Title, strings.Join(r.TaskRefs, ", "))
	}
	return 0
}

// writeRelease writes the release into the registry.
func writeRelease(root string, value types.Release) error {
	row, err := types.ToMap(value)
	if err != nil {
		return err
	}
	return types.UpdateJSONL(releasesPath(root), func(rows []map[string]any) ([]map[string]any, error) {
		if value.Status == types.ReleasePreparing {
			for _, old := range rows {
				if old["id"] != value.ID {
					continue
				}
				prior, err := types.FromMap[types.Release](old)
				if err != nil {
					return nil, err
				}
				if isPilot(prior) || isPilot(value) {
					return nil, fmt.Errorf("use a new release name for each pilot build")
				}
			}
		}
		return append(rows, row), nil
	})
}

// prepareRelease makes the release.
func prepareRelease(root, title, version, artifacts, taskRefs, requirementRef,
	rollbackMethod, rollbackRef, rollbackCommand string, asJSON bool) int {

	if title == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say what goes out with --title")
		return 2
	}

	// The checks that verified the things that go out.
	//
	// The checks of the project are the checks, and the evidence of the
	// work is the evidence of the release.
	verifiedBy := []string{}
	evidenceRefs := []string{}

	value, err := release.Build(release.Request{
		Title:           title,
		Version:         version,
		Artifacts:       splitList(artifacts),
		Root:            root,
		TaskRefs:        splitList(taskRefs),
		RequirementRef:  requirementRef,
		VerifiedBy:      verifiedBy,
		EvidenceRefs:    evidenceRefs,
		RollbackMethod:  rollbackMethod,
		RollbackRef:     rollbackRef,
		RollbackCommand: rollbackCommand,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
		return 1
	}

	if isPilot(value) {
		proof, err := pilotProof(root, value)
		if err != nil {
			return failCycle(err)
		}
		value.RunRef = proof.run.ID
		value.Attestation.EvidenceRefs = proof.run.EvidenceRefs
	}

	// The release waits for a person.
	//
	// Nothing goes out without a person, and the release that has no
	// way back says so before it goes out — not after the incident.
	canRollback, reason := release.CanRollBack(value)
	if !canRollback {
		fmt.Fprintf(os.Stderr, "aipdlc: the release has no way back written down: %s\n", reason)
		fmt.Fprintln(os.Stderr, "  the release that nobody could take back is the release that nobody should have made")
	}

	if err := writeRelease(root, value); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the release cannot be written: %v\n", err)
		return 1
	}

	if asJSON {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: %s\n", value.ID, value.Title)
	for _, artifact := range value.Artifacts {
		fmt.Printf("  %-32s %s (%d bytes)\n", artifact.Name, artifact.Digest, artifact.Bytes)
	}
	fmt.Printf("  the attestation: %s\n", value.Attestation.SubjectDigest)
	if value.Rollback != nil {
		fmt.Printf("  the way back: %s %s\n", value.Rollback.Method, value.Rollback.Ref)
	} else {
		fmt.Println("  the way back: NOT WRITTEN DOWN")
	}
	fmt.Printf("  the release waits for a person: aipdlc release approve --id %s --by <person>\n", value.ID)
	return 0
}

// showRelease says what the release is.
func showRelease(root, id string, asJSON bool) int {
	releases, err := readReleases(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the releases cannot be read: %v\n", err)
		return 1
	}
	if len(releases) == 0 {
		fmt.Println("the machine has no releases yet")
		return 0
	}

	value := releases[len(releases)-1]
	if id != "" {
		found := false
		for _, item := range releases {
			if item.ID == id {
				value = item
				found = true
			}
		}
		if !found {
			fmt.Fprintf(os.Stderr, "aipdlc: no release %s\n", id)
			return 1
		}
	}

	if asJSON {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "aipdlc: %v\n", err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: %s (%s)\n", value.ID, value.Title, value.Status)
	for _, artifact := range value.Artifacts {
		fmt.Printf("  %-32s %s\n", artifact.Name, artifact.Digest)
	}
	if value.Attestation != nil {
		fmt.Printf("  the attestation: %s\n", value.Attestation.SubjectDigest)
	}
	return 0
}

// verifyRelease says whether the things that go out are the things that
// were checked.
func verifyRelease(root, id string, asJSON bool) int {
	value, found := lastRelease(root, id)
	if !found {
		fmt.Fprintln(os.Stderr, "aipdlc: the machine has no release")
		return 1
	}

	ok, reason := release.Verify(value, root)
	if asJSON {
		encoded, _ := json.MarshalIndent(map[string]any{
			"id": value.ID, "verified": ok, "reason": reason,
		}, "", "  ")
		fmt.Println(string(encoded))
	} else if ok {
		fmt.Printf("%s: the things that go out are the things that were checked\n", value.ID)
	} else {
		fmt.Printf("%s: NOT VERIFIED — %s\n", value.ID, reason)
	}
	if !ok {
		return 1
	}
	return 0
}

// approveRelease is the decision of a person about the release.
//
// Nothing goes out without a person, and the release that is proved and
// accepted is the release that goes out.
func approveRelease(root, id, by, reason string, refuse, asJSON bool) int {
	if strings.TrimSpace(by) == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say who approves with --by")
		return 2
	}

	value, found := lastRelease(root, id)
	if !found {
		fmt.Fprintln(os.Stderr, "aipdlc: the machine has no release")
		return 1
	}

	if value.Status != types.ReleasePreparing && value.Status != types.ReleaseAwaitingApprove {
		fmt.Fprintf(os.Stderr, "aipdlc: release %s is already %s, prepare a new revision first\n", value.ID, value.Status)
		return 1
	}

	// The release whose things changed is not approved.
	//
	// The check is made on the file, and not on the record: the file is
	// what goes out.
	if ok, why := release.Verify(value, root); !ok {
		fmt.Fprintf(os.Stderr, "aipdlc: the release is not verified — %s\n", why)
		return 1
	}

	// The release that nobody could take back is not approved.
	if ok, why := release.CanRollBack(value); !ok {
		fmt.Fprintf(os.Stderr, "aipdlc: the release cannot be approved — %s\n", why)
		return 1
	}

	decision := "approved"
	if refuse {
		decision = "rejected"
		if reason == "" {
			fmt.Fprintln(os.Stderr, "aipdlc: say why the release is refused with --reason")
			return 2
		}
	}

	approval := types.Approval{
		ID:          nextApprovalIDFor(root),
		SubjectRef:  value.ID,
		SubjectKind: "release",
		Decision:    decision,
		By:          by,
		Reason:      reason,
		DecidedAt:   types.Now(),
	}
	if isPilot(value) {
		if !refuse {
			if _, err := pilotProof(root, value); err != nil {
				return failCycle(err)
			}
		}
		approval.ID = pilotApproval(value)
		approval.RunRef = value.RunRef
	}
	prepared := digest(value)

	value.ApprovalRef = approval.ID
	if decision == "approved" && isPilot(value) {
		value.Status = release.Approved
	} else if decision == "approved" {
		value.Status = types.ReleaseReleased
		value.ReleasedAt = types.Now()
	} else {
		value.Status = types.ReleaseFailed
	}
	err := types.UpdateTables(root, []string{"releases.jsonl", "approvals.jsonl"}, func(t map[string][]map[string]any) error {
		current, err := releaseRow(t, value.ID)
		if err != nil || digest(current) != prepared {
			return fmt.Errorf("release changed during review")
		}
		row, err := types.ToMap(approval)
		if err != nil {
			return err
		}
		t["approvals.jsonl"] = append(t["approvals.jsonl"], row)
		return appendReleaseRow(t, value)
	})
	if err != nil {
		return failCycle(err)
	}

	if asJSON {
		encoded, _ := json.MarshalIndent(value, "", "  ")
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: %s by %s\n", value.ID, decision, by)
	if isPilot(value) {
		fmt.Println("  Registry decision only. No deployment was run.")
	} else if decision == "approved" {
		fmt.Println("  The registry records that the release went out. Deployment was not run or verified.")
	}
	return 0
}

// rollbackRelease takes the release back.
//
// The release that nobody could take back is the release that nobody
// should have made, and this is where it is taken back.
func rollbackRelease(root, id, by, reason string, asJSON bool) int {
	if strings.TrimSpace(by) == "" {
		fmt.Fprintln(os.Stderr, "aipdlc: say who takes it back with --by")
		return 2
	}

	value, found := lastRelease(root, id)
	if !found {
		fmt.Fprintln(os.Stderr, "aipdlc: the machine has no release")
		return 1
	}
	if isPilot(value) {
		return failCycle(fmt.Errorf("pilot rollback requires --target docker-pilot"))
	}
	if value.Status != types.ReleaseReleased {
		fmt.Fprintf(os.Stderr, "aipdlc: the release %s did not go out — it is %s\n", value.ID, value.Status)
		return 1
	}

	ok, why := release.CanRollBack(value)
	if !ok {
		fmt.Fprintf(os.Stderr, "aipdlc: the release cannot be taken back — %s\n", why)
		return 1
	}

	value.Status = types.ReleaseRolledBack
	if err := writeRelease(root, value); err != nil {
		fmt.Fprintf(os.Stderr, "aipdlc: the release cannot be written: %v\n", err)
		return 1
	}

	if asJSON {
		encoded, _ := json.MarshalIndent(value, "", "  ")
		fmt.Println(string(encoded))
		return 0
	}

	fmt.Printf("%s: recorded as taken back by %s. No rollback command was executed.\n", value.ID, by)
	fmt.Printf("  the way back: %s %s\n", value.Rollback.Method, value.Rollback.Ref)
	if value.Rollback.Command != "" {
		fmt.Printf("  the command: %s\n", value.Rollback.Command)
	}
	return 0
}

// lastRelease reads the release to act on.
func lastRelease(root, id string) (types.Release, bool) {
	releases, err := readReleases(root)
	if err != nil || len(releases) == 0 {
		return types.Release{}, false
	}
	if id == "" {
		return releases[len(releases)-1], true
	}
	for _, item := range releases {
		if item.ID == id {
			return item, true
		}
	}
	return types.Release{}, false
}

// nextApprovalIDFor says the identity of the decision.
func nextApprovalIDFor(root string) string {
	rows, err := types.LoadJSONL(types.KnowledgePath(root, "approvals.jsonl"))
	if err != nil {
		return "AP-001"
	}
	count := len(rows) + 1
	for {
		candidate := fmt.Sprintf("AP-%03d", count)
		taken := false
		for _, row := range rows {
			if row["id"] == candidate {
				taken = true
				break
			}
		}
		if !taken {
			return candidate
		}
		count++
	}
}

// splitList reads a list of names separated by commas.
func splitList(value string) []string {
	if value == "" {
		return nil
	}
	var out []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
