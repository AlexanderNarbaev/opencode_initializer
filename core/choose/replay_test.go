package choose

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func trialDigest(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))
}

// Each string supplies one case. A '+' is a machine pass and an uppercase
// reviewer verdict Y accepts the corresponding model's output.
func trial(t *testing.T, labels ...string) (map[string]any, map[string]any) {
	t.Helper()
	var attempts []map[string]any
	reviews := map[string]any{}
	for i, label := range labels {
		for j, arm := range []string{"fixed", "adaptive"} {
			id := fmt.Sprintf("T-%d", i)
			model := []string{"A", "B"}[j]
			start := time.Date(2026, 1, 1, i, j, 0, 0, time.UTC)
			row := map[string]any{
				"task": id, "source_sha256": trialDigest("code"), "input_sha256": trialDigest(id),
				"answer_sha256": trialDigest(id + model), "model": model, "context": "compact", "arm": arm,
				"verified": label[j] == '+', "tokens_in": 7, "tokens_out": 3,
				"duration_ms": 1000, "started_at": start.Format(time.RFC3339), "surcharge_usd": 0,
				"verified_at": start.Add(2 * time.Second).Format(time.RFC3339),
			}
			var identity []any
			for _, key := range []string{"task", "source_sha256", "input_sha256", "answer_sha256", "model", "context", "arm", "verified", "tokens_in", "tokens_out", "duration_ms", "edited_sha256", "started_at"} {
				identity = append(identity, row[key])
			}
			reviews[fmt.Sprintf("%s-%d", row["answer_sha256"], len(attempts))] = map[string]any{
				"identity": identity, "accepted": label[2+j] == 'Y', "by": "test-only", "decided_at": start.Add(3 * time.Second).Format(time.RFC3339),
			}
			attempts = append(attempts, row)
		}
	}
	return map[string]any{"revision": "v1", "fixed": "A", "default": "B", "attempts": attempts}, map[string]any{"reviews": reviews}
}

func reviewOf(review map[string]any, rows []map[string]any, i int) map[string]any {
	return review["reviews"].(map[string]any)[fmt.Sprintf("%s-%d", rows[i]["answer_sha256"], i)].(map[string]any)
}

func runReplay(t *testing.T, study, reviews map[string]any, policy ReplayPolicy) ReplayReport {
	t.Helper()
	data, _ := json.Marshal(study)
	var extra []byte
	if reviews != nil {
		extra, _ = json.Marshal(reviews)
	}
	out, err := Replay(data, extra, policy)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReplayUsesOnlyPastOutcomesAndKeepsReviewsSeparate(t *testing.T) {
	study, reviews := trial(t, "++NY", "++NY", "++YN", "++NY", "++YN")
	policy := ReplayPolicy{Minimum: 2, Noise: .05}
	report := runReplay(t, study, reviews, policy)
	if report.Checks.Switches != 0 || report.Human.Switches != 3 || report.Human.Decisions[2].Model != "B" ||
		report.Human.Decisions[2].PriorPairs != 2 || report.Human.Adaptive.Verified != 5 || *report.Human.Adaptive.Accepted != 1 {
		t.Fatalf("mixed human and machine decisions: %+v", report)
	}
	if report.Human.Winner != nil {
		t.Fatal("claimed an advantage without beating both constant policies")
	}
	rows := study["attempts"].([]map[string]any)
	reviewOf(reviews, rows, 4)["accepted"] = false
	reviewOf(reviews, rows, 5)["accepted"] = true
	changed := runReplay(t, study, reviews, policy)
	if !slices.Equal(changed.Human.Decisions[:3], report.Human.Decisions[:3]) {
		t.Fatal("current or future outcomes changed an earlier choice")
	}
	reviewOf(reviews, rows, 1)["decided_at"] = rows[4]["started_at"]
	if runReplay(t, study, reviews, policy).Human.Decisions[2].PriorPairs != 1 {
		t.Fatal("a simultaneous review was available early")
	}
	without := runReplay(t, study, nil, policy)
	if without.Human.Adaptive.Accepted != nil || without.Human.Winner != nil || without.Human.Switches != 0 {
		t.Fatal("a passing check became an owner decision")
	}
}

func TestReplayControlsAvailabilityAndOrder(t *testing.T) {
	study, _ := trial(t, "-+NY", "-+NY", "+-YN", "+-YN")
	rows := study["attempts"].([]map[string]any)
	policy := ReplayPolicy{Minimum: 2}
	initial := runReplay(t, study, nil, policy)
	slices.Reverse(rows)
	backwards := runReplay(t, study, nil, policy)
	if initial.Checks.Decisions[2].Model != "B" || !slices.Equal(initial.Checks.Decisions, backwards.Checks.Decisions) {
		t.Fatal("used input order or scored against the current outcome")
	}
	slices.Reverse(rows)
	rows[1]["verified_at"] = rows[4]["started_at"]
	if runReplay(t, study, nil, policy).Checks.Decisions[2].PriorPairs != 1 {
		t.Fatal("late verification counted")
	}
	for _, row := range rows {
		delete(row, "verified_at")
	}
	if runReplay(t, study, nil, policy).Checks.Switches != 0 {
		t.Fatal("unobserved verification time was inferred")
	}
	policy.Serial = true
	if runReplay(t, study, nil, policy).Checks.Decisions[2].Model != "B" {
		t.Fatal("explicit serial protocol ignored")
	}
	rows[0]["context"], rows[1]["context"] = "full", "full"
	if runReplay(t, study, nil, policy).Checks.Decisions[2].PriorPairs != 1 {
		t.Fatal("different context entered history")
	}
}

func TestReplayRejectsIneligibleOrMismatchedEvidence(t *testing.T) {
	for _, problem := range []string{"review", "accepted failure", "input", "source", "answer", "unknown", "missing", "repeat", "unpaired", "paid", "forbidden", "overlap", "early", "zero"} {
		t.Run(problem, func(t *testing.T) {
			study, reviews := trial(t, "-+NY", "++YN")
			rows := study["attempts"].([]map[string]any)
			policy := ReplayPolicy{Minimum: 2, Serial: true}
			var review []byte
			switch problem {
			case "review":
				rows[1]["tokens_in"] = 9
				review, _ = json.Marshal(reviews)
			case "accepted failure":
				reviewOf(reviews, rows, 0)["accepted"] = true
				review, _ = json.Marshal(reviews)
			case "input":
				rows[1]["input_sha256"] = trialDigest("changed")
			case "source":
				rows[1]["source_sha256"] = trialDigest("changed")
			case "answer":
				rows[1]["answer"] = "changed"
			case "unknown":
				rows[1]["model"] = "third"
			case "missing":
				delete(rows[0], "verified")
			case "repeat":
				study["attempts"] = append(rows, rows[0])
			case "unpaired":
				study["attempts"] = rows[:3]
			case "paid":
				rows[0]["surcharge_usd"] = 1
			case "forbidden":
				policy.Allow = []string{"A"}
			case "overlap":
				rows[1]["started_at"] = rows[0]["started_at"]
			case "early":
				rows[1]["verified_at"] = rows[0]["started_at"]
			case "zero":
				policy.Minimum = 0
			}
			data, _ := json.Marshal(study)
			if _, err := Replay(data, review, policy); err == nil {
				t.Fatal("ineligible comparison accepted")
			}
		})
	}
}

func TestReplayRequiresHumanGainOverBothFixedRoutes(t *testing.T) {
	// In one context A always earns approval and in another B does. The
	// initial fixed choices are counted in total cost, never as learned wins.
	study, reviews := trial(t, "++YN", "++YN", "++YN", "++YN", "++NY", "++NY", "++NY", "++NY")
	rows := study["attempts"].([]map[string]any)
	for i := 8; i < len(rows); i++ {
		rows[i]["context"] = "full"
		reviewOf(reviews, rows, i)["identity"].([]any)[5] = "full"
	}
	policy := ReplayPolicy{Minimum: 2, Noise: .05}
	report := runReplay(t, study, reviews, policy)
	if report.Human.Winner == nil || *report.Human.Winner != "adaptive" || report.Human.HeldOut != 4 ||
		report.Checks.Winner != nil || *report.Human.Adaptive.Accepted != 6 ||
		*report.Human.Evaluation.Adaptive.Accepted != 4 || *report.Human.Evaluation.Default.Accepted != 2 ||
		*report.Human.Evaluation.Fixed.Accepted != 2 {
		t.Fatalf("failed to isolate the contexts: %+v", report)
	}
	policy.Noise = .5
	if runReplay(t, study, reviews, policy).Human.Winner != nil {
		t.Fatal("difference within noise counted")
	}
	policy.Noise = .05
	delete(reviewOf(reviews, rows, 15), "by")
	if runReplay(t, study, reviews, policy).Human.Winner != nil {
		t.Fatal("incomplete reviewer record counted")
	}
}
