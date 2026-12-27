// Package store reads and writes the registry of the machine.
//
// The registry lives in the tree of the project: the tasks, the
// incidents, the lessons and the rules belong to the project, and they
// travel with it. The store is the only place that touches the files,
// so the rules about them are written once.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

// Store is the registry of the machine.
type Store struct {
	Root string
}

// New returns the store of the tree of the project.
//
// The tree is found by walking up from the place the program runs: the
// core is a program of the project, and the project is the tree the
// program belongs to. The walk stops at the tree that holds the
// contracts, because that is the tree that is the project.
func New(start string) (*Store, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return nil, err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "contracts", "task.schema.json")); err == nil {
			return &Store{Root: dir}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, os.ErrNotExist
		}
		dir = parent
	}
}

// Tasks reads the tasks of the machine.
func (s *Store) Tasks() ([]types.Task, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "tasks.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Task, 0, len(rows))
	for _, row := range rows {
		task, err := types.FromMap[types.Task](row)
		if err != nil {
			continue
		}
		out = append(out, task)
	}
	return out, nil
}

// SaveTasks writes the tasks of the machine.
// SaveTasks writes the tasks of the machine.
//
// The write is a **merge under a lock**, and not a rewrite: the registry
// of the machine has several writers — the local process, the agents,
// the operator of the cluster and the synchronisation — and a writer
// that read the file and wrote it back would lose whatever was written
// in between.
//
// The task that the writer brings replaces the task of the same
// identity, and the tasks that the writer did not bring stay where they
// were. The change is made under the lock of the registry, so that two
// writers do not merge at the same time.
func (s *Store) SaveTasks(tasks []types.Task) error {
	rows := make([]map[string]any, 0, len(tasks))
	for _, task := range tasks {
		row, err := types.ToMap(task)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}

	path := types.KnowledgePath(s.Root, "tasks.jsonl")
	return types.UpdateJSONL(path, func(current []map[string]any) ([]map[string]any, error) {
		return types.Merge(current, rows), nil
	})
}

// Incidents reads the incidents of the machine.
func (s *Store) Incidents() ([]types.Incident, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "incidents.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Incident, 0, len(rows))
	for _, row := range rows {
		incident, err := types.FromMap[types.Incident](row)
		if err != nil {
			continue
		}
		out = append(out, incident)
	}
	return out, nil
}

// SaveIncidents writes the incidents of the machine.
func (s *Store) SaveIncidents(incidents []types.Incident) error {
	rows := make([]map[string]any, 0, len(incidents))
	for _, incident := range incidents {
		row, err := types.ToMap(incident)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return types.SaveJSONL(types.KnowledgePath(s.Root, "incidents.jsonl"), rows)
}

// Lessons reads the lessons of the machine — the confirmed ones and the
// candidates.
func (s *Store) Lessons() ([]types.Lesson, error) {
	confirmed, err := types.LoadJSONL(types.KnowledgePath(s.Root, "entries.jsonl"))
	if err != nil {
		return nil, err
	}
	candidates, err := types.LoadJSONL(types.KnowledgePath(s.Root, "candidates.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Lesson, 0, len(confirmed)+len(candidates))
	for _, row := range append(confirmed, candidates...) {
		lesson, err := types.FromMap[types.Lesson](row)
		if err != nil {
			continue
		}
		out = append(out, lesson)
	}
	return out, nil
}

// SaveCandidates writes the candidates of the machine.
func (s *Store) SaveCandidates(lessons []types.Lesson) error {
	rows := make([]map[string]any, 0, len(lessons))
	for _, lesson := range lessons {
		row, err := types.ToMap(lesson)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return types.SaveJSONL(types.KnowledgePath(s.Root, "candidates.jsonl"), rows)
}

// Candidates reads the lessons that wait for a person.
//
// The candidates are the lessons that were proposed and were not
// confirmed yet. They are in their own file, and the file of the
// lessons holds the ones that were confirmed — a lesson that waits and
// a lesson that was confirmed are different things.
func (s *Store) Candidates() ([]types.Lesson, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "candidates.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Lesson, 0, len(rows))
	for _, row := range rows {
		lesson, err := types.FromMap[types.Lesson](row)
		if err != nil {
			continue
		}
		out = append(out, lesson)
	}
	return out, nil
}

// SaveLessons writes the confirmed lessons of the machine.
//
// The lessons are written as they are: the file of the lessons holds
// the lessons that a person confirmed, and the file of the candidates
// holds the ones that wait for a person. A lesson that is confirmed
// and a lesson that waits are different things, and they are in
// different files.
func (s *Store) SaveLessons(lessons []types.Lesson) error {
	rows := make([]map[string]any, 0, len(lessons))
	for _, lesson := range lessons {
		row, err := types.ToMap(lesson)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return types.SaveJSONL(types.KnowledgePath(s.Root, "entries.jsonl"), rows)
}

// AppendIncident writes one incident into the registry of the machine.
func (s *Store) AppendIncident(incident types.Incident) error {
	row, err := types.ToMap(incident)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "incidents.jsonl"), row)
}

// AppendTask writes one task into the registry of the work.
//
// The task of the person of the machine is written by the person. The
// task of a source is written by the source, and it does not overwrite
// the task of the person: the person decides what matters.
func (s *Store) AppendTask(task types.Task) error {
	row, err := types.ToMap(task)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "tasks.jsonl"), row)
}

// AppendLesson writes one lesson into the registry of the lessons.
func (s *Store) AppendLesson(lesson types.Lesson) error {
	row, err := types.ToMap(lesson)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "entries.jsonl"), row)
}

// Checklist reads the checklist of the machine.
func (s *Store) Checklist(name string) (types.Checklist, error) {
	path := filepath.Join(s.Root, "knowledge", "rules", name+".checklist.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return types.Checklist{}, err
	}
	var out types.Checklist
	if err := json.Unmarshal(raw, &out); err != nil {
		return types.Checklist{}, err
	}
	return out, nil
}

// SaveChecklist writes the checklist of the machine.
func (s *Store) SaveChecklist(checklist types.Checklist) error {
	path := filepath.Join(s.Root, "knowledge", "rules", checklist.Name+".checklist.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(checklist, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

// Rules reads the rules of the machine.
func (s *Store) Rules() ([]types.Rule, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "rules.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Rule, 0, len(rows))
	for _, row := range rows {
		rule, err := types.FromMap[types.Rule](row)
		if err != nil {
			continue
		}
		out = append(out, rule)
	}
	return out, nil
}

// AppendRule writes one rule of the machine.
func (s *Store) AppendRule(rule types.Rule) error {
	row, err := types.ToMap(rule)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "rules.jsonl"), row)
}

// History reads what the finished runs taught the forecast.
func (s *Store) History() ([]types.HistoryEntry, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "history.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.HistoryEntry, 0, len(rows))
	for _, row := range rows {
		entry, err := types.FromMap[types.HistoryEntry](row)
		if err != nil {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

// AppendHistory writes what one finished run teaches the forecast.
func (s *Store) AppendHistory(entry types.HistoryEntry) error {
	row, err := types.ToMap(entry)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "history.jsonl"), row)
}

// NextIdentity returns the identity that is not taken yet.
//
// The identity of a thing is a number with a letter in front of it: the
// letter says what kind of thing it is, and the number says when it came
// into the world.
func NextIdentity(rows []map[string]any, prefix string) string {
	used := map[int]bool{}
	for _, row := range rows {
		id, _ := row["id"].(string)
		if !strings.HasPrefix(id, prefix+"-") {
			continue
		}
		if number, err := strconv.Atoi(id[len(prefix)+1:]); err == nil {
			used[number] = true
		}
	}
	number := 1
	for used[number] {
		number++
	}
	return prefix + "-" + fmt.Sprintf("%03d", number)
}

// TimeNow is the time in the format the contracts use.
func TimeNow() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05Z")
}

// ── The entities of the engineering cycle ──────────────────────────────────
//
// The requirement, the evidence and the approval are the things that the
// cycle of the work is made of. Each of them has a registry of its own,
// and each of them is read and written the way the tasks are read and
// written.

// Requirements reads the requirements of the machine.
func (s *Store) Requirements() ([]types.Requirement, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "requirements.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Requirement, 0, len(rows))
	for _, row := range rows {
		requirement, err := types.FromMap[types.Requirement](row)
		if err != nil {
			continue
		}
		out = append(out, requirement)
	}
	return out, nil
}

// SaveRequirements writes the requirements of the machine.
func (s *Store) SaveRequirements(requirements []types.Requirement) error {
	rows := make([]map[string]any, 0, len(requirements))
	for _, requirement := range requirements {
		row, err := types.ToMap(requirement)
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	return types.SaveJSONL(types.KnowledgePath(s.Root, "requirements.jsonl"), rows)
}

// AppendRequirement writes one requirement into the registry.
func (s *Store) AppendRequirement(requirement types.Requirement) error {
	row, err := types.ToMap(requirement)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "requirements.jsonl"), row)
}

// Evidence reads the evidence of the machine.
//
// The evidence is the record of what was collected and how much it is
// worth. It is read in the order it was collected, and the order is the
// order of the work.
func (s *Store) Evidence() ([]types.Evidence, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "evidence.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Evidence, 0, len(rows))
	for _, row := range rows {
		evidence, err := types.FromMap[types.Evidence](row)
		if err != nil {
			continue
		}
		out = append(out, evidence)
	}
	return out, nil
}

// AppendEvidence writes one evidence into the registry.
func (s *Store) AppendEvidence(evidence types.Evidence) error {
	row, err := types.ToMap(evidence)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "evidence.jsonl"), row)
}

// Approvals reads the decisions of the people of the machine.
func (s *Store) Approvals() ([]types.Approval, error) {
	rows, err := types.LoadJSONL(types.KnowledgePath(s.Root, "approvals.jsonl"))
	if err != nil {
		return nil, err
	}
	out := make([]types.Approval, 0, len(rows))
	for _, row := range rows {
		approval, err := types.FromMap[types.Approval](row)
		if err != nil {
			continue
		}
		out = append(out, approval)
	}
	return out, nil
}

// AppendApproval writes one decision into the registry.
func (s *Store) AppendApproval(approval types.Approval) error {
	row, err := types.ToMap(approval)
	if err != nil {
		return err
	}
	return types.AppendJSONL(types.KnowledgePath(s.Root, "approvals.jsonl"), row)
}
