package measure

import (
	"slices"
	"strings"

	"opencode-initializer/core/types"
)

// Eligible checks the join and recomputes the interval. The caller must
// independently validate the proof, including the private context trace.
func Eligible(h types.HistoryEntry, t types.Task, r types.Run, a types.Approval) bool {
	elapsed := Elapsed(t.StartedAt, t.FinishedAt)
	return h.RunRef != "" && h.RunRef == r.ID && h.TaskRef == t.ID && r.TaskRef == t.ID &&
		t.Status == "done" && r.Status == "succeeded" && r.ExitCode == 0 && r.ContextDigest != "" &&
		t.ApprovalRef != "" && t.ApprovalRef == a.ID && a.SubjectKind == "task" && a.SubjectRef == t.ID &&
		a.RunRef == r.ID && a.VerdictRef == r.VerdictRef && a.Decision == "approved" && strings.TrimSpace(a.By) != "" &&
		slices.Equal(h.Labels, t.Labels) && h.When() == t.FinishedAt && elapsed != nil && *elapsed > 0 && h.Seconds == *elapsed
}
