package main

import (
	"opencode-initializer/core/measure"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

// Keep imported samples available to the registry, but never use a naked
// duration, a test fixture or an unreviewed run in an operational forecast.
func forecastHistory(s *store.Store) ([]types.HistoryEntry, error) {
	history, err := s.History()
	if err != nil {
		return nil, err
	}
	tasks, err := s.Tasks()
	if err != nil {
		return nil, err
	}
	reviews, err := s.Approvals()
	if err != nil {
		return nil, err
	}
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "runs.jsonl"))
	if err != nil {
		return nil, err
	}
	byID := map[string]types.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	approvals := map[string]types.Approval{}
	for _, a := range reviews {
		approvals[a.ID] = a
	}
	runs := map[string]types.Run{}
	for _, row := range rows {
		r, err := types.FromMap[types.Run](row)
		if err != nil {
			return nil, err
		}
		runs[r.ID] = r
	}
	var out []types.HistoryEntry
	for _, h := range history {
		t := byID[h.TaskRef]
		r := runs[h.RunRef]
		if !measure.Eligible(h, t, r, approvals[t.ApprovalRef]) {
			continue
		}
		proof, err := historicalProof(s, r)
		if err != nil || proof.synthetic || proof.verdict.Status != "pass" {
			continue
		}
		out = append(out, h)
		delete(runs, h.RunRef)
	}
	return out, nil
}
