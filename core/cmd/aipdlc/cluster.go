package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// kubectlCommand says the command line of the cluster.
//
// The command line of the cluster is a program of the machine, and the
// machine keeps it in the place where it keeps its programs. The
// command may be more than one word — the command line of the node of
// the cluster is "docker exec -i <node> kubectl" — and the words are the
// words of the command.
//
// The cluster that is not there is not a failure here: the caller asks
// the cluster and the cluster does not answer, and the machine says
// what it holds.
func kubectlCommand() ([]string, error) {
	kubectl := os.Getenv("AIPDLC_KUBECTL")
	if kubectl == "" {
		kubectl = "kubectl"
	}

	words := strings.Fields(kubectl)
	if len(words) == 0 {
		return nil, fmt.Errorf("there is no kubectl on this machine")
	}

	// The program of the command has to be there.
	if _, err := os.Stat(words[0]); err == nil {
		return words, nil
	}
	if found, lookErr := exec.LookPath(words[0]); lookErr == nil {
		words[0] = found
		return words, nil
	}
	for _, candidate := range []string{
		filepath.Join(os.Getenv("HOME"), ".local", "bin", words[0]),
		"/usr/local/bin/" + words[0],
		"/usr/bin/" + words[0],
	} {
		if _, err := os.Stat(candidate); err == nil {
			words[0] = candidate
			return words, nil
		}
	}
	return nil, fmt.Errorf("there is no %s on this machine", words[0])
}
