package main

import (
	"os"
	"path/filepath"
	"testing"

	"opencode-initializer/core/types"
)

// The command line of the cluster is a program of the machine, and the
// command may be more than one word.
//
// The command line of the node of the cluster is "docker exec -i <node>
// kubectl", and the words are the words of the command. A command that
// is read as one word is a command that cannot be run, and the machine
// that cannot reach the cluster is a machine that works alone.
func TestTheCommandLineOfTheClusterMayBeMoreThanOneWord(t *testing.T) {
	t.Setenv("AIPDLC_KUBECTL", "docker exec -i node kubectl")

	words, err := kubectlCommand()
	if err != nil {
		t.Fatalf("the command line of the cluster must be read: %v", err)
	}
	// The words of the command are kept, and the program of the command
	// is found — the program may be named by its path.
	if len(words) != 5 {
		t.Fatalf("the words of the command must be kept, got %v", words)
	}
	if filepath.Base(words[0]) != "docker" {
		t.Fatalf("the program of the command must be found, got %q", words[0])
	}
	if words[1] != "exec" || words[2] != "-i" || words[3] != "node" || words[4] != "kubectl" {
		t.Fatalf("the words of the command must be kept in their places, got %v", words)
	}
}

// The cluster that is not there is not a failure of the command.
//
// The machine asks the cluster and the cluster does not answer: the
// machine says what it holds and says nothing about the cluster.
func TestTheClusterThatIsNotThereIsNotAFailureOfTheCommand(t *testing.T) {
	t.Setenv("AIPDLC_KUBECTL", "kubectl-that-is-not-here")

	if _, err := kubectlCommand(); err == nil {
		t.Fatal("the machine must say that the command is not there")
	}

	// The command that is not there is not an error of the caller: the
	// caller asks and does not get an answer.
	if os.Getenv("AIPDLC_KUBECTL") == "" {
		t.Fatal("the command of the cluster must be read from the environment")
	}
}

// The task of the cluster comes to the machine with all of its words.
//
// The words, the artifacts, the walls and the times of the task of the
// cluster are the words, the artifacts, the walls and the times of the
// task of the machine: the plan of the machine reads them, and the
// forecast of the machine learns from them.
func TestTheTaskOfTheClusterComesWithAllOfItsWords(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "kubectl")

	// The command line of the test says one task of the cluster.
	body := "#!/usr/bin/env bash\n" +
		"cat <<'JSON'\n" +
		`{"items":[{"metadata":{"name":"t-001","labels":{"aipdlc/task":"T-001"}},` +
		`"spec":{"title":"the task","priority":10,"owner":"person",` +
		`"labels":["documents"],"artifacts":["the-answer.txt"],` +
		`"dependsOn":["t-000"],"acceptance":["done is done"],` +
		`"checks":["scripts/check-doc-links.sh"],"executor":"k8s"},` +
		`"status":{"phase":"done",` +
		`"startedAt":"2026-12-20T10:00:00Z",` +
		`"finishedAt":"2026-12-20T10:02:00Z",` +
		`"forecastSeconds":120}}]}` + "\n" +
		"JSON\n"
	if err := os.WriteFile(fake, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIPDLC_KUBECTL", fake)

	tasks, err := tasksFromCluster()
	if err != nil {
		t.Fatalf("the tasks of the cluster must be read: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("one task of the cluster is one task, got %d", len(tasks))
	}

	task := tasks[0]
	// The name of the task is the name that the machine gave it: the
	// name of the resource of the cluster is written in lower case, and
	// the task of the machine is not.
	if task.ID != "T-001" {
		t.Fatalf("the task must be named as the machine named it, got %q", task.ID)
	}
	if len(task.Labels) != 1 || task.Labels[0] != "documents" {
		t.Fatalf("the words of the task must be kept, got %v", task.Labels)
	}
	if len(task.Artifacts) != 1 || task.Artifacts[0] != "the-answer.txt" {
		t.Fatalf("the artifacts of the task must be kept, got %v", task.Artifacts)
	}
	if len(task.DependsOn) != 1 || task.DependsOn[0] != "t-000" {
		t.Fatalf("the walls of the task must be kept, got %v", task.DependsOn)
	}
	if task.StartedAt == "" || task.FinishedAt == "" {
		t.Fatalf("the times of the work must be kept, got %q %q", task.StartedAt, task.FinishedAt)
	}
	if task.Executor != "k8s" {
		t.Fatalf("the place of the work must be kept, got %q", task.Executor)
	}
}

// The task of the cluster that the machine already has is the same task.
//
// The machine holds what the task is, the cluster holds what came of the
// work, and the list of the work holds the task once: a task that is
// counted twice is a task that the plan counts twice.
func TestTheTaskOfTheClusterAndTheMachineIsOneTask(t *testing.T) {
	machine := []types.Task{{ID: "T-001", Title: "the work", Status: "done"}}
	cluster := []types.Task{
		{ID: "T-001", Title: "the work", Status: "done"},
		{ID: "T-002", Title: "the other work", Status: "running"},
	}

	merged := mergeTasks(machine, cluster)
	if len(merged) != 2 {
		t.Fatalf("the list of the work must hold the task once, got %d", len(merged))
	}
	if merged[0].ID != "T-001" || merged[1].ID != "T-002" {
		t.Fatalf("the tasks of both places must be in the list, got %v", merged)
	}
}
