package store

import (
	"fmt"
	"reflect"

	"opencode-initializer/core/types"
)

// insertAll rejects collisions. A batch assembled before the lock was
// acquired cannot safely replace a record another writer just changed.
func insertAll[T any](path string, records []T) error {
	return types.UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		for _, record := range records {
			row, err := types.ToMap(record)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		}
		return rows, nil
	})
}

func updateOne[T any](path, id string, change func(*T) error) error {
	return types.UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		for _, row := range rows {
			if row["id"] == id {
				return rows, patch(row, change)
			}
		}
		return nil, fmt.Errorf("%s: no record %s", path, id)
	})
}

// Apply only changed fields, including removal of an optional field.
// Keep extension data and unmodified nested fields in their original form.
func patch[T any](row map[string]any, change func(*T) error) error {
	value, err := types.FromMap[T](row)
	if err != nil {
		return err
	}
	before, err := types.ToMap(value)
	if err != nil {
		return err
	}
	if err := change(&value); err != nil {
		return err
	}
	after, err := types.ToMap(value)
	if err != nil {
		return err
	}
	if after["id"] != row["id"] {
		return fmt.Errorf("cannot change the identity of %v", row["id"])
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			delete(row, key)
		}
	}
	for key, value := range after {
		if !reflect.DeepEqual(before[key], value) {
			row[key] = value
		}
	}
	return nil
}

// MergeClusterTasks imports execution state, preserving local planning
// decisions and terminal states even when a cluster reports an older state.
func (s *Store) MergeClusterTasks(tasks []types.Task) (inserted, updated int, err error) {
	path := types.KnowledgePath(s.Root, "tasks.jsonl")
	err = types.UpdateJSONL(path, func(rows []map[string]any) ([]map[string]any, error) {
		current := make(map[string]map[string]any)
		for _, row := range rows {
			current[row["id"].(string)] = row
		}
		seen := make(map[string]bool)
		for _, task := range tasks {
			if seen[task.ID] {
				return nil, fmt.Errorf("duplicate cluster task %s", task.ID)
			}
			seen[task.ID] = true
			if row := current[task.ID]; row != nil {
				err := patch(row, func(local *types.Task) error {
					if local.Status == "cancelled" || local.Status == "done" || local.Executor == "local" {
						return nil
					}
					if local.Status != task.Status || local.StartedAt != task.StartedAt ||
						local.FinishedAt != task.FinishedAt || local.Forecast != task.Forecast {
						local.Status, local.StartedAt = task.Status, task.StartedAt
						local.FinishedAt, local.Forecast = task.FinishedAt, task.Forecast
						updated++
					}
					return nil
				})
				if err != nil {
					return nil, err
				}
				continue
			}
			row, err := types.ToMap(task)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			inserted++
		}
		return rows, nil
	})
	if err != nil {
		return 0, 0, err
	}
	return inserted, updated, nil
}
