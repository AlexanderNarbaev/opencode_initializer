package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The image of the agent is the image of the agent of this project.
//
// The operator that is installed without the manifest of the project takes
// the image from its own default, and the default must be the image of
// this project: an operator that pulls the image of another project runs
// the work of the machine in it.
//
// The default in the code and the image in the manifest must be the same
// image. Two places that name the image of the agent are two places that
// drift, and the one that drifts is the one that is wrong at the moment
// when nobody is looking.
func TestTheImageOfTheAgentIsTheImageOfTheProject(t *testing.T) {
	root := projectRootOfTheTest(t)

	raw, err := os.ReadFile(filepath.Join(root, "operator", "config", "manager.yaml"))
	if err != nil {
		t.Fatalf("the manifest of the operator cannot be read: %v", err)
	}
	manifest := string(raw)

	image := ""
	for _, line := range strings.Split(manifest, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- --agent-image=") {
			image = strings.TrimPrefix(trimmed, "- --agent-image=")
			break
		}
	}
	if image == "" {
		t.Fatal("the manifest of the operator does not name the image of the agent")
	}

	if !strings.HasPrefix(image, "ghcr.io/alexandernarbaev/opencode_initializer-agent") {
		t.Fatalf("the image of the agent must be the image of this project, got %q", image)
	}

	// The default of the code is the image of the manifest.
	//
	// The default of the code is what an installation without the
	// manifest uses, and the manifest is what an installation with it
	// uses. Two different images are two different systems.
	source := sourceOfTheTest(t)
	if !strings.Contains(source, image) {
		t.Fatalf("the default of the code must be the image of the manifest (%q)", image)
	}
}

// projectRootOfTheTest finds the root of the project.
func projectRootOfTheTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "operator", "config", "manager.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatal("the root of the project is not found")
	return ""
}

// sourceOfTheTest reads the source of the program of the operator.
func sourceOfTheTest(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(projectRootOfTheTest(t), "operator", "cmd", "manager", "main.go"))
	if err != nil {
		t.Fatalf("the source of the operator cannot be read: %v", err)
	}
	return string(raw)
}
