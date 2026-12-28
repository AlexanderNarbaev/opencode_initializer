package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	e, request := localFixture(t, `python3 -c 'x = bytearray(400 * 1024 * 1024)'`)
	e.Limits.MemoryBytes = 64 << 20
	result, err := e.Run(request)
	if err != nil || result.ExitCode == 0 || !strings.Contains(result.Output, "MemoryError") {
		t.Fatalf("the process exceeded its memory limit: %+v %v", result, err)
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
