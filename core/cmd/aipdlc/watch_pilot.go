package main

import (
	"fmt"
	"time"

	"opencode-initializer/core/types"
	"opencode-initializer/core/watch"
)

const episodes = "observations.jsonl"

// Read the active placement and commit one observation under the same lock.
// A rollback cannot move the target between the live probe and confirmation.
func pilotWatch(root, action, ref, signal, proposal, by, owner string, asJSON bool) int {
	confirm := action == "confirm"
	if confirm && (by == "" || owner == "" || proposal == "" || signal != "" || ref != "") {
		return failCycle(fmt.Errorf("confirm requires --proposal, --by and --owner"))
	}
	if !confirm && (ref == "" || signal == "" || proposal != "" || by != "" || owner != "") {
		return failCycle(fmt.Errorf("probe requires --release and --signal"))
	}
	registry, err := readAlarms(root)
	if err != nil {
		return failCycle(err)
	}
	rights, err := readRights(root)
	if err != nil {
		return failCycle(err)
	}
	var e watch.Episode
	var refused error
	err = types.UpdateTables(root, append(pilotTables(), episodes, "incidents.jsonl"), func(t map[string][]map[string]any) error {
		index := -1
		for i := len(t[episodes]) - 1; i >= 0; i-- {
			item, err := types.FromMap[watch.Episode](t[episodes][i])
			if err != nil {
				return err
			}
			if confirm && item.ID == proposal {
				if item.Status != "proposed" {
					return fmt.Errorf("incident is not pending confirmation")
				}
				e, index = item, i
				ref, signal = item.Last.ReleaseRef, item.Rule.Signal
				break
			}
			if !confirm && item.Last.ReleaseRef == ref && item.Rule.Signal == signal {
				if item.Status == "pending" || item.Status == "proposed" || item.Status == "confirmed" {
					e, index = item, i
				}
				break
			}
		}
		if confirm && index < 0 {
			return fmt.Errorf("no such proposal")
		}
		rule, ok := watch.RuleOf(registry, signal)
		if !ok || rule.Probe == "" {
			return fmt.Errorf("missing live project probe")
		}
		d, _, err := activePilot(t, root, ref, rights)
		if err != nil {
			return err
		}
		if index >= 0 && (e.Deployment != d.ID || e.Scope != d.Scope || confirm && e.Rule != rule) {
			return fmt.Errorf("deployment or rule changed")
		}
		healthy, err := d.Probe()
		if err != nil {
			if index >= 0 && e.Status != "confirmed" {
				t[episodes][index]["status"] = "expired"
				refused = err
				return nil
			}
			return err
		}
		o, err := rule.Sample(ref, healthy, time.Now())
		if err != nil {
			return err
		}
		if index >= 0 {
			// A recovery, a changed rule or a missed interval ends this window.
			// Do not reuse an old proposal ID for a later fault.
			last, err := time.Parse(time.RFC3339Nano, e.Last.WatchedAt)
			if err != nil {
				return err
			}
			now, err := time.Parse(time.RFC3339Nano, o.WatchedAt)
			if err != nil || !now.After(last) {
				return fmt.Errorf("invalid sample clock")
			}
			gap, err := time.ParseDuration(rule.MaxGap)
			if err != nil {
				return err
			}
			if healthy || rule != e.Rule || e.Status != "confirmed" && now.Sub(last) > gap {
				status := "expired"
				if healthy {
					status = "recovered"
				}
				t[episodes][index]["status"] = status
				index = -1
			}
		}
		if index < 0 {
			index = len(t[episodes])
			t[episodes] = append(t[episodes], nil)
			e = watch.Episode{ID: fmt.Sprintf("OBS-%06d", index+1), Deployment: d.ID, Scope: d.Scope}
		}
		if err = e.Record(rule, o); err != nil {
			return err
		}
		if confirm {
			if e.Status != "proposed" {
				// Persist the recovery or expired window even when confirmation fails.
				refused = fmt.Errorf("degradation is no longer sustained")
			} else {
				incident := watch.Incident(o)
				if rule.Severity != "" {
					incident.Severity = rule.Severity
				}
				incident.DetectedAt = e.FirstAt
				incident.Degradation = fmt.Sprintf("%s failed for at least %s (%s)", signal, rule.Duration, e.ID)
				task := watch.Task(o, incident)
				task.Owner = owner
				task.DependsOn = []string{d.Active().Task}
				task.CreatedAt = o.WatchedAt
				if err := addAlarm(t, &incident, &task); err != nil {
					return err
				}
				e.Status, e.ConfirmedBy, e.IncidentRef, e.TaskRef = "confirmed", by, incident.ID, task.ID
			}
		}
		row, err := types.ToMap(e)
		if err != nil {
			return err
		}
		t[episodes][index] = row
		return nil
	})
	if err != nil {
		return failCycle(err)
	}
	if refused != nil {
		return failCycle(refused)
	}
	if asJSON {
		printJSON(e)
	} else {
		fmt.Printf("%s %s %s %s samples=%d %s %s\n", e.ID, e.Status, e.Last.ReleaseRef, e.Rule.Signal, e.Count, e.IncidentRef, e.TaskRef)
	}
	return 0
}
