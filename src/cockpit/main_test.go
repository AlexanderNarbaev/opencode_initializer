package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The version of the panel is the version of the project.
//
// The panel carried a version of the day of its own — it said "v2.0.0"
// on a machine that ran the sixteenth version — and the person of the
// machine read the panel and thought that the machine was old.
func TestProjectVersionIsReadFromThePackage(t *testing.T) {
	version := projectVersion()
	if version == "" {
		t.Fatal("the version of the project was not read")
	}
	if version[0] != 'v' {
		t.Fatalf("the version %q does not begin with the mark of a version", version)
	}
}

// The root of the project is found by walking up from the working
// directory.
//
// The program may be started from anywhere, and the diagnostics of the
// machine are in the project.
func TestProjectRootIsFound(t *testing.T) {
	root := projectRoot()
	if root == "." {
		t.Fatal("the root of the project was not found")
	}
	if _, err := os.Stat(filepath.Join(root, "package.json")); err != nil {
		t.Fatalf("the root %q does not carry the package of the project: %v", root, err)
	}
}

// The problems of the machine are found by the program that names them.
//
// The panel of the terminal and the panel of the web must not disagree
// about what is wrong with the machine, so both of them ask the same
// program.
func TestTheProblemsProgramIsThere(t *testing.T) {
	script := filepath.Join(projectRoot(), "scripts", "machine-problems.sh")
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("the program that finds the problems of the machine is not there: %v", err)
	}
}
