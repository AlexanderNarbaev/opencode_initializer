package controller

import (
	"testing"

	"opencode-initializer/operator/api/v1alpha1"
)

// The resource that was written before the contract changed is brought
// to the new shape.
//
// The field that was added gets the value that the migration says, and
// only when it is empty: a value that a person wrote is not touched by
// a migration.
func TestTheOldResourceIsBroughtToTheNewShape(t *testing.T) {
	task := &v1alpha1.Task{}

	if !applyMigrationTo(task, Migration{Field: "spec.executor", From: "local"}) {
		t.Fatal("the field that was added must be filled")
	}
	if task.Spec.Executor != "local" {
		t.Fatalf("the field must get the value of the migration, got %q", task.Spec.Executor)
	}
}

// The value that a person wrote is not touched.
//
// A migration that overwrites what a person wrote is a migration that
// loses the work of the person, and the person stops writing.
func TestTheValueOfAPersonIsNotTouched(t *testing.T) {
	task := &v1alpha1.Task{Spec: v1alpha1.TaskSpec{Executor: "k8s"}}

	if applyMigrationTo(task, Migration{Field: "spec.executor", From: "local"}) {
		t.Fatal("the value of the person must not be touched")
	}
	if task.Spec.Executor != "k8s" {
		t.Fatalf("the value of the person must stay, got %q", task.Spec.Executor)
	}
}

// Every migration of the project names a field that the core knows.
//
// A migration of a field that does not exist is a migration that does
// nothing, and a migration that does nothing is written and forgotten.
func TestEveryMigrationNamesAKnownField(t *testing.T) {
	for _, migration := range migrations {
		if migration.Kind != "Task" {
			t.Fatalf("the migration %s touches an unknown kind %s", migration.Field, migration.Kind)
		}
		switch migration.Field {
		case "spec.executor", "spec.owner":
		default:
			t.Fatalf("the migration names the unknown field %s", migration.Field)
		}
	}
}

// The migrations of the project are told to the person.
//
// The list is in the tree of the project, and a person who wants to
// know what the operator does to the resources of the cluster reads it.
func TestTheMigrationsAreThere(t *testing.T) {
	if len(migrations) == 0 {
		t.Fatal("there must be at least one migration of the project")
	}
	for _, migration := range migrations {
		if migration.Version == "" || migration.Field == "" {
			t.Fatalf("the migration %+v does not say everything", migration)
		}
	}
}
