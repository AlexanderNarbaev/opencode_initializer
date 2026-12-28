package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"opencode-initializer/core/policy"
	"opencode-initializer/core/release"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

const placements = "deployments.jsonl"

func isPilot(r types.Release) bool { return r.Rollback != nil && r.Rollback.Method == release.Pilot }

func pilotScope() string {
	if os.Getenv("CI") == "true" {
		return "ci"
	}
	return "local"
}

func pilotApproval(r types.Release) string {
	r.ApprovalRef, r.ReleasedAt, r.Status = "", "", types.ReleasePreparing
	return "AP-" + digest(r)
}

func pilotProof(root string, r types.Release) (proof, error) {
	var empty proof
	if !isPilot(r) || r.Rollback.Ref == "" || r.Rollback.Ref == r.ID || r.Rollback.Command != "" ||
		r.Version == "" || len(r.Artifacts) != 1 || len(r.TaskRefs) != 1 || r.Attestation == nil {
		return empty, fmt.Errorf("pilot requires one artifact, one task, a version and a distinct rollback reference")
	}
	s := &store.Store{Root: root}
	tasks, err := s.Tasks()
	if err != nil {
		return empty, err
	}
	for _, task := range tasks {
		if task.ID != r.TaskRefs[0] {
			continue
		}
		if task.Status != "done" || !slices.Contains(task.Artifacts, r.Artifacts[0].Name) {
			return empty, fmt.Errorf("artifact does not belong to a completed task")
		}
		p, err := verified(s, task)
		if err != nil {
			return empty, err
		}
		a, ok := readApproval(s, task.ID)
		if !ok || a.By == "" || a.SubjectKind != "task" || a.ID != task.ApprovalRef || a.RunRef != p.run.ID || a.VerdictRef != p.verdict.ID ||
			r.RunRef != "" && (r.RunRef != p.run.ID || !slices.Equal(r.Attestation.EvidenceRefs, p.run.EvidenceRefs)) {
			return empty, fmt.Errorf("missing approval of this exact task attempt")
		}
		return p, nil
	}
	return empty, fmt.Errorf("unknown task %s", r.TaskRefs[0])
}

func releaseRow(t map[string][]map[string]any, id string) (types.Release, error) {
	rows := t["releases.jsonl"]
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i]["id"] == id {
			return types.FromMap[types.Release](rows[i])
		}
	}
	return types.Release{}, fmt.Errorf("unknown release %s", id)
}

func appendReleaseRow(t map[string][]map[string]any, r types.Release) error {
	row, err := types.ToMap(r)
	if err != nil {
		return err
	}
	t["releases.jsonl"] = append(t["releases.jsonl"], row)
	return nil
}

// Check current policy and registry links even on a previously approved
// deployment. Running checks never substitute bytes read from the tree.
func approvedBuild(t map[string][]map[string]any, id string, rights *types.Rights) (release.BuildRef, error) {
	var b release.BuildRef
	r, err := releaseRow(t, id)
	if err != nil {
		return b, err
	}
	if !isPilot(r) || (r.Status != types.ReleaseReleased && r.Status != release.Approved) || len(r.Artifacts) != 1 || len(r.TaskRefs) != 1 || r.RunRef == "" ||
		r.ApprovalRef != pilotApproval(r) || r.Attestation == nil || r.Attestation.SubjectDigest != release.SubjectDigest(r.Artifacts) {
		return b, fmt.Errorf("missing or stale pilot approval for %s", id)
	}
	b = release.BuildRef{ID: id, Task: r.TaskRefs[0], Run: r.RunRef, Version: r.Version, Artifact: r.Artifacts[0], Approval: r.ApprovalRef}
	var task types.Task
	for _, row := range t["tasks.jsonl"] {
		if row["id"] == b.Task {
			task, err = types.FromMap[types.Task](row)
			if err != nil {
				return b, err
			}
		}
	}
	if task.Status != "done" || !slices.Contains(task.Artifacts, b.Artifact.Name) {
		return b, fmt.Errorf("missing producing task")
	}
	decision := policy.Decide(policy.Request{Capability: types.CapabilityDeploy, Labels: task.Labels, Rights: rights})
	if !decision.Allowed && !decision.ApprovalNeeded {
		return b, fmt.Errorf("deployment denied: %s", decision.Reason)
	}
	taskOK, releaseOK := false, false
	for _, a := range t["approvals.jsonl"] {
		by, _ := a["by"].(string)
		valid := a["decision"] == "approved" && strings.TrimSpace(by) != "" && a["run_ref"] == b.Run
		if a["subject_kind"] == "task" && a["subject_ref"] == b.Task {
			taskOK = valid && a["id"] == task.ApprovalRef
		}
		if a["subject_kind"] == "release" && a["subject_ref"] == id {
			releaseOK = valid && a["id"] == b.Approval
		}
	}
	if !releaseOK || !taskOK {
		return b, fmt.Errorf("invalid task or release decision")
	}
	return b, nil
}

func activePilot(t map[string][]map[string]any, root, id string, rights *types.Rights) (release.Deployment, int, error) {
	for i, row := range t[placements] {
		d, err := types.FromMap[release.Deployment](row)
		if err != nil {
			return d, i, err
		}
		if d.Active().ID != id {
			continue
		}
		b, err := approvedBuild(t, id, rights)
		if err != nil {
			return d, i, err
		}
		current, err := releaseRow(t, id)
		if err != nil || current.Status != types.ReleaseReleased {
			return d, i, fmt.Errorf("release is not deployed")
		}
		if d.Scope != pilotScope() || d.Project != release.Project(root) || b != d.Active() {
			return d, i, fmt.Errorf("stale or foreign deployment")
		}
		return d, i, nil
	}
	return release.Deployment{}, 0, fmt.Errorf("no active placement of %s", id)
}

func pilotTables() []string {
	return []string{placements, "tasks.jsonl", "releases.jsonl", "approvals.jsonl"}
}

func pilotAction(s *store.Store, action, id, by string, asJSON bool) int {
	rights, err := readRights(s.Root)
	if err != nil {
		return failCycle(err)
	}
	var d release.Deployment
	var candidate, previous []byte
	if action == "deploy" {
		r, ok := lastRelease(s.Root, id)
		if !ok || !isPilot(r) {
			return failCycle(fmt.Errorf("unknown pilot release"))
		}
		fallback, ok := lastRelease(s.Root, r.Rollback.Ref)
		if !ok {
			return failCycle(fmt.Errorf("missing rollback build"))
		}
		for _, v := range []types.Release{r, fallback} {
			if _, err := pilotProof(s.Root, v); err != nil {
				return failCycle(err)
			}
		}
		candidate, err = release.Snapshot(s.Root, r.Artifacts[0])
		if err != nil {
			return failCycle(err)
		}
		previous, err = release.Snapshot(s.Root, fallback.Artifacts[0])
		if err != nil {
			return failCycle(err)
		}
	}
	err = types.UpdateTables(s.Root, pilotTables(), func(t map[string][]map[string]any) error {
		var index int
		if action == "deploy" {
			r, err := releaseRow(t, id)
			if err != nil || !isPilot(r) || r.Status != release.Approved {
				return fmt.Errorf("unknown pilot build")
			}
			d.Scope, d.Target, d.Project = pilotScope(), release.Pilot, release.Project(s.Root)
			d.Candidate, err = approvedBuild(t, id, rights)
			if err != nil {
				return err
			}
			d.Previous, err = approvedBuild(t, r.Rollback.Ref, rights)
			if err != nil {
				return err
			}
			if d.Candidate.Artifact.Digest == d.Previous.Artifact.Digest {
				return fmt.Errorf("identical candidate and rollback build")
			}
			for _, row := range t[placements] {
				prior, err := types.FromMap[release.Deployment](row)
				if err != nil {
					return err
				}
				if prior.Candidate.ID == id || prior.Previous.ID == id || prior.Previous.ID == d.Previous.ID || prior.Candidate.ID == d.Previous.ID {
					return fmt.Errorf("duplicate placement")
				}
			}
			if err = d.Place(previous, candidate); err != nil {
				return err
			}
			r.Status, r.ReleasedAt = types.ReleaseReleased, d.DeployedAt
			if err = appendReleaseRow(t, r); err != nil {
				return err
			}
			index = len(t[placements])
			t[placements] = append(t[placements], nil)
		} else {
			var err error
			d, index, err = activePilot(t, s.Root, id, rights)
			if err != nil {
				return err
			}
			if action == "running" {
				healthy, err := d.Probe()
				if err != nil {
					return err
				}
				if !healthy {
					return fmt.Errorf("pilot did not serve the expected artifact")
				}
				return nil
			}
			if by == "" || d.RolledBackAt != "" {
				return fmt.Errorf("a reviewer and an active candidate are required")
			}
			previous, err := approvedBuild(t, d.Previous.ID, rights)
			if err != nil || previous != d.Previous {
				return fmt.Errorf("unapproved rollback target")
			}
			r, err := releaseRow(t, id)
			if err != nil {
				return err
			}
			fallback, err := releaseRow(t, d.Previous.ID)
			if err != nil {
				return err
			}
			if err = d.Rollback(by); err != nil {
				return err
			}
			fallback.Status, fallback.ReleasedAt = types.ReleaseReleased, d.RolledBackAt
			if err = appendReleaseRow(t, fallback); err != nil {
				return err
			}
			r.Status = types.ReleaseRolledBack
			if err = appendReleaseRow(t, r); err != nil {
				return err
			}
		}
		row, err := types.ToMap(d)
		if err != nil {
			return err
		}
		t[placements][index] = row
		return nil
	})
	if err != nil {
		if action == "deploy" && d.ID != "" {
			if cleanup := d.Discard(); cleanup != nil {
				fmt.Fprintln(os.Stderr, "pilot cleanup:", cleanup)
			}
		}
		return failCycle(err)
	}
	if asJSON {
		printJSON(map[string]any{"deployment": d, "running": d.Active(), "verified": true})
	} else {
		fmt.Printf("%s %s runs %s %s from task %s sha256 %s\n", d.Scope, d.ID, d.Active().ID, d.Active().Version, d.Active().Task, d.Active().Artifact.Digest)
	}
	return 0
}
