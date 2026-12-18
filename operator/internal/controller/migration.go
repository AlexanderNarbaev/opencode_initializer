package controller

import (
	"context"
	"encoding/json"
	"fmt"

	"opencode-initializer/operator/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Migration is one change of the shape of a thing of the cluster.
//
// The shape of a thing is written in the contract of the cluster, and
// the contract changes when the machine learns to do something new. The
// resources that were written before the change keep the old shape, and
// the operator reads them and does not understand what it reads — the
// resource is there, and the field that carries the new thing is empty.
//
// The migration says what changed and what the old value becomes. It is
// not a guess: a migration that guesses writes a value that the person
// of the machine has to look at and to correct, and a person who
// corrects values stops trusting the machine to write them.
type Migration struct {
	// Version is the shape the migration brings the resources to.
	Version string `json:"version"`
	// Kind is the kind of the resource the migration touches.
	Kind string `json:"kind"`
	// Field is the name of the field that was added.
	Field string `json:"field"`
	// From is the value the old resources get.
	//
	// The value is a literal: it is what the field means when nobody
	// said anything about it.
	From string `json:"from"`
}

// The migrations of the project.
//
// The list is in the tree of the project, and it grows with the
// contract: every change of the shape has a line here, and the line
// says what the old resources become.
var migrations = []Migration{
	{
		Version: "v1alpha1",
		Kind:    "Task",
		Field:   "spec.executor",
		From:    "local",
	},
	{
		Version: "v1alpha1",
		Kind:    "Task",
		Field:   "spec.owner",
		From:    "",
	},
}

// Migrate brings the resources of the cluster to the shape of the
// contract.
//
// The method is called by the operator when it starts, before it reads
// anything: the operator reads the resources of the cluster with the
// shape of the contract, and the resources that were written before the
// contract changed do not have that shape yet.
func (r *TaskReconciler) Migrate(ctx context.Context) (int, error) {
	return r.migrate(ctx)
}

// migrate brings the resources of the cluster to the shape of the
// contract.
//
// The migration is done once, when the operator starts: the resources
// are read, the fields that were added are filled with the value that
// the migration says, and the resources are written back.
//
// The number of the resources that were changed is returned, and it is
// said in the log of the operator: a person who wants to know whether
// the cluster was brought to the new shape reads the log.
func (r *TaskReconciler) migrate(ctx context.Context) (int, error) {
	changed := 0

	tasks := &v1alpha1.TaskList{}
	if err := r.List(ctx, tasks, client.InNamespace(r.namespace())); err != nil {
		return changed, fmt.Errorf("the tasks of the cluster cannot be read: %w", err)
	}

	for i := range tasks.Items {
		task := &tasks.Items[i]

		before, err := json.Marshal(task)
		if err != nil {
			continue
		}

		touched := false
		for _, migration := range migrations {
			if migration.Kind != "Task" {
				continue
			}
			if applyMigrationTo(task, migration) {
				touched = true
			}
		}
		if !touched {
			continue
		}

		after, err := json.Marshal(task)
		if err != nil {
			continue
		}
		if string(before) == string(after) {
			continue
		}

		if err := r.Update(ctx, task); err != nil {
			return changed, fmt.Errorf("the task %s cannot be brought to the new shape: %w", task.Name, err)
		}
		changed++
	}

	return changed, nil
}

// applyMigrationTo fills one field of a task.
//
// The field that was added gets the value that the migration says, and
// only when it is empty: a value that a person wrote is not touched by
// a migration.
func applyMigrationTo(task *v1alpha1.Task, migration Migration) bool {
	switch migration.Field {
	case "spec.executor":
		if task.Spec.Executor != "" {
			return false
		}
		task.Spec.Executor = migration.From
		return true
	case "spec.owner":
		if task.Spec.Owner != "" {
			return false
		}
		task.Spec.Owner = migration.From
		return true
	}
	return false
}
