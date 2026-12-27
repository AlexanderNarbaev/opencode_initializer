package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The bounds of the work are said as the shell reads them.
//
// The shell is the one program that is everywhere the machine is, and
// the bounds of a process are set with "ulimit".
func TestTheBoundsOfTheWorkAreSaidAsTheShellReadsThem(t *testing.T) {
	limits := Limits{
		MemoryBytes:  512 << 20,
		CPUSeconds:   600,
		MaxFiles:     1024,
		MaxProcesses: 128,
	}

	got := limitsOf(limits)

	for _, needle := range []string{
		"ulimit -v 524288",
		"ulimit -t 600",
		"ulimit -n 1024",
		"ulimit -u 128",
	} {
		if !strings.Contains(got, needle) {
			t.Fatalf("the bounds must say %q, got %q", needle, got)
		}
	}
}

// The bound that is not asked for is not a bound.
//
// A limit that nobody asked for is not a limit, and a machine that
// bounds what was not asked to be bounded is a machine that surprises.
func TestTheBoundThatIsNotAskedForIsNotABound(t *testing.T) {
	if got := limitsOf(Limits{}); got != "" {
		t.Fatalf("the bounds that are not asked for must be empty, got %q", got)
	}
}

// The default bounds are real.
//
// They are the bounds of a task that runs on the machine of a person,
// and not the bounds of a machine of a company.
func TestTheDefaultBoundsAreReal(t *testing.T) {
	limits := DefaultLimits()

	if limits.Timeout <= 0 {
		t.Fatal("the bound of the time must be there")
	}
	if limits.MemoryBytes == 0 {
		t.Fatal("the bound of the memory must be there")
	}
	if limits.CPUSeconds == 0 {
		t.Fatal("the bound of the processor must be there")
	}
	if limits.MaxFiles == 0 {
		t.Fatal("the bound of the files must be there")
	}
	if limits.MaxWorkspaceBytes == 0 {
		t.Fatal("the bound of the size of the work place must be there")
	}
}

// The bounds of the work really hold.
//
// The bound of the memory is not a number that was written down: the
// process that asks for more than the bound is stopped by the machine.
func TestTheBoundsOfTheWorkReallyHold(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("the shell is not here")
	}

	// The process asks for more memory than the bound allows.
	command := exec.Command("/bin/sh", "-c",
		"ulimit -v 65536; python3 -c 'x = bytearray(400 * 1024 * 1024)' 2>&1; echo exit=$?")
	output, err := command.CombinedOutput()
	if err != nil {
		// The process was killed by the bound — that is the proof.
		return
	}

	text := string(output)
	if strings.Contains(text, "exit=0") {
		t.Fatalf("the process that asked for more memory than the bound must not succeed:\n%s", text)
	}
}

// The size of the work place is measured.
//
// The bound of the work place is the bound of the work, and the work is
// what is on the disk.
func TestTheSizeOfTheWorkPlaceIsMeasured(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "small.txt"),
		[]byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}

	size, err := WorkspaceSize(root)
	if err != nil {
		t.Fatal(err)
	}
	if size != 10 {
		t.Fatalf("the size must be measured, got %d", size)
	}
}

// The work place that fits is good, and the one that does not is not.
//
// The check happens before the work: a work place that was already too
// big is a work place that the machine does not touch.
func TestTheWorkPlaceThatFitsIsGoodAndTheOneThatDoesNotIsNot(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "small.txt"),
		[]byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}

	fits, size := WorkspaceFits(root, 1000)
	if !fits {
		t.Fatalf("the work place must fit, got %d bytes", size)
	}

	fits, size = WorkspaceFits(root, 5)
	if fits {
		t.Fatalf("the work place must not fit, got %d bytes", size)
	}
}

// The bound of the size that is not given is not a bound.
//
// The person of the machine who does not want a bound of the size does
// not get one.
func TestTheBoundOfTheSizeThatIsNotGivenIsNotABound(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "big.txt"),
		make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}

	fits, size := WorkspaceFits(root, 0)
	if !fits {
		t.Fatalf("the work place must fit when there is no bound, got %d bytes", size)
	}
}

// The words of the shell are quoted.
//
// The prompt of the work is a sentence of a person, and it may hold
// anything.
func TestTheWordsOfTheShellAreQuoted(t *testing.T) {
	got := shellQuote("it's a prompt with 'quotes' and spaces")
	if !strings.HasPrefix(got, "'") || !strings.HasSuffix(got, "'") {
		t.Fatalf("the word must be quoted, got %q", got)
	}
	if strings.Count(got, "'") < 2 {
		t.Fatalf("the quotes of the word must be escaped, got %q", got)
	}
}
