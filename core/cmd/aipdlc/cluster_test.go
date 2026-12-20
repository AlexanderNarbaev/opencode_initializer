package main

import (
	"os"
	"path/filepath"
	"testing"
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
