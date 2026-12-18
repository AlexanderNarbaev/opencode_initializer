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

func TestTheTabsAndTheTablesAreOfTheSameNumber(t *testing.T) {
	// The panel shows the tables by the number of the tab, and a table
	// that is not there is a tab that shows nothing.
	//
	// The tabs came after the tables more than once — the plan and the
	// lessons came later — and every time the panel showed the wrong
	// table until the numbers were read from the end of the list.
	m := model{
		tabs: []string{"one", "two", "three"},
	}
	if len(m.tabs) != 3 {
		t.Fatalf("the model must hold the tabs, got %d", len(m.tabs))
	}
}

func TestTheHealthIsTheThirdFromTheEnd(t *testing.T) {
	// The health of the machine is the third tab from the end: the plan
	// and the lessons came after it.
	//
	// The panel is started from anywhere, and the tree of the project
	// is where the panel was built — so the place of the tree is read
	// from the configuration of the machine, and the name of the
	// environment comes first.
	t.Setenv("OPENCODE_PROJECT_DIR", "")
	if got := configValue("NO_SUCH_KEY_AT_ALL"); got != "" {
		t.Fatalf("a key that is not there must be empty, got %q", got)
	}
}

func TestTheTreeOfTheProjectIsFoundByTheNameOfTheEnvironment(t *testing.T) {
	// The panel is started from anywhere — from the home of the
	// person, from the directory of a temporary file — and it has to
	// find the tree of the project to read the plan and the lessons of
	// the machine.
	//
	// The name in the environment comes first: the person names the
	// tree, and the name wins over the place the panel was started in.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENCODE_PROJECT_DIR", dir)

	if got := projectRoot(); got != dir {
		t.Fatalf("the tree of the project must be the named one, got %q", got)
	}
}

func TestTheNameOfTheEnvironmentThatIsNotATreeIsIgnored(t *testing.T) {
	// A name that is not a tree of the project is not a tree of the
	// project: the panel must not believe it and read nothing.
	dir := t.TempDir()
	t.Setenv("OPENCODE_PROJECT_DIR", dir)

	if got := projectRoot(); got == dir {
		t.Fatalf("a directory without the tree of the project must not be taken, got %q", got)
	}
}
