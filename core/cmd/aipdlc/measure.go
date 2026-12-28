package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"strings"

	"opencode-initializer/core/measure"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

func runMeasure(args []string) int {
	flags := flag.NewFlagSet("measure", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print the report as JSON")
	flags.Parse(args)
	report, err := measurementReport(openStore())
	if err != nil {
		return failCycle(err)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return failCycle(err)
		}
		return 0
	}
	fmt.Print(measure.Say(report))
	if report.Paid != nil && !*report.Paid {
		return 1
	}
	return 0
}

// History is a forecast sample of accepted work. Group actual attempts by
// task so a retry incurs its cost once and a refusal remains visible.
func measurementReport(s *store.Store) (measure.Report, error) {
	var empty measure.Report
	tasks, err := s.Tasks()
	if err != nil {
		return empty, err
	}
	approvals, err := s.Approvals()
	if err != nil {
		return empty, err
	}
	reviews := map[string]types.Approval{}
	for _, a := range approvals {
		if a.SubjectKind == "task" && strings.TrimSpace(a.By) != "" {
			reviews[a.ID] = a
		}
	}
	incidents, err := s.Incidents()
	if err != nil {
		return empty, err
	}
	linked := map[string][]string{}
	for _, incident := range incidents {
		for _, taskID := range incident.TaskRefs {
			linked[taskID] = append(linked[taskID], incident.ID)
		}
	}
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return empty, err
	}
	tokens := 0
	runs := map[string][]types.Run{}
	for _, row := range rows {
		r, err := types.FromMap[types.Run](row)
		if err != nil {
			return empty, fmt.Errorf("runs.jsonl: %v: %w", row["id"], err)
		}
		if r.TaskRef == "" || r.CostPer1k < 0 || r.TokensIn < 0 || r.TokensOut < 0 {
			return empty, fmt.Errorf("runs.jsonl: invalid task or cost for %s", r.ID)
		}
		switch r.Status {
		case "running":
			continue
		case "succeeded", "failed", "cancelled":
			if r.TokensIn > math.MaxInt-tokens || r.TokensOut > math.MaxInt-tokens-r.TokensIn {
				return empty, fmt.Errorf("runs.jsonl: total tokens exceed capacity at %s", r.ID)
			}
			tokens += r.TokensIn + r.TokensOut
			runs[r.TaskRef] = append(runs[r.TaskRef], r)
		default:
			return empty, fmt.Errorf("runs.jsonl: invalid status for %s", r.ID)
		}
	}
	outcomes := make([]measure.Outcome, 0, len(runs))
	for _, task := range tasks {
		attempts := runs[task.ID]
		delete(runs, task.ID)
		if len(attempts) == 0 {
			continue
		}
		out := measure.Outcome{
			TaskRef: task.ID, RequirementRef: task.RequirementRef, Labels: task.Labels,
			Status: task.Status, Attempts: len(attempts), Reworked: len(attempts) > 1,
			Defects: linked[task.ID], CycleSeconds: -1,
		}
		if elapsed := measure.Elapsed(task.StartedAt, task.FinishedAt); elapsed != nil {
			out.CycleSeconds = *elapsed
		}
		var latest types.Run
		costs := make([]measure.Cost, 0, len(attempts))
		for _, r := range attempts {
			if r.Attempt >= latest.Attempt {
				latest = r
			}
			if r.ProofDigest != "" || (r.ContextDigest != "" && r.Status == "succeeded") {
				if _, err := historicalProof(s, r); err != nil {
					return empty, err
				}
			}
			costs = append(costs, measure.AttemptCost(r))
		}
		out.Model = latest.Model
		out.Cost = measure.TotalCost(costs)
		a, reviewed := reviews[task.ApprovalRef]
		if reviewed && a.SubjectRef == task.ID && latest.ID != "" && a.RunRef == latest.ID &&
			latest.VerdictRef != "" && a.VerdictRef == latest.VerdictRef && latest.Status == "succeeded" &&
			(a.Decision == "approved" || a.Decision == "rejected") {
			proof, err := historicalProof(s, latest)
			if err != nil {
				return empty, err
			}
			if proof.verdict.Status != "pass" || latest.ExitCode != 0 {
				return empty, fmt.Errorf("decision %s references an unsuccessful attempt", a.ID)
			}
			out.Reviewed = (task.Status == "done" && a.Decision == "approved") || (task.Status == "failed" && a.Decision == "rejected")
			out.ReviewSeconds = measure.Elapsed(task.FinishedAt, a.DecidedAt)
			out.Accepted = a.Decision == "approved" && task.Status == "done"
			if out.Accepted {
				out.LeadSeconds = measure.Elapsed(task.CreatedAt, a.DecidedAt)
			}
		}
		out.AssessmentKey = digest([]any{task, attempts, a, out.Defects})
		outcomes = append(outcomes, out)
	}
	if len(runs) != 0 {
		return empty, fmt.Errorf("runs.jsonl: found attempts without a registered task")
	}
	return measure.Of(outcomes), nil
}
