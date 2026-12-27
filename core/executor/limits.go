package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Limits are the bounds of the work.
//
// Every task of the machine runs within bounds: the work of the machine
// must not be able to eat the machine, and a run that eats the machine
// takes the tree of the project with it.
//
// Five bounds, and each of them says what it keeps:
//
//   - the **time** — the run stops by itself when the bound is crossed;
//   - the **memory** — the process cannot take more than its share of
//     the memory of the machine;
//   - the **cpu** — the process cannot compute longer than its share of
//     the processor;
//   - the **files** — the process cannot open more files than the
//     machine can hold open;
//   - the **size** of the work place — the work cannot fill the disk of
//     the person.
//
// The limits are given by the person of the machine, and the default is
// a limit that is real and not a number that was made up.
type Limits struct {
	// Timeout is the bound of the time of the run.
	Timeout time.Duration

	// MemoryBytes is the bound of the memory of the process.
	//
	// Zero means no bound of the memory.
	MemoryBytes uint64

	// CPUSeconds is the bound of the processor of the process.
	//
	// Zero means no bound of the processor.
	CPUSeconds uint64

	// MaxFiles is the bound of the open files of the process.
	//
	// Zero means no bound of the files.
	MaxFiles uint64

	// MaxProcesses is the bound of the processes of the process.
	//
	// Zero means no bound of the processes.
	MaxProcesses uint64

	// MaxWorkspaceBytes is the bound of the size of the work place.
	//
	// Zero means no bound of the size.
	MaxWorkspaceBytes int64
}

// DefaultLimits says the bounds of the work of the machine.
//
// The bounds are real: they are the bounds of a task that runs on the
// machine of a person, and not the bounds of a machine of a company.
func DefaultLimits() Limits {
	return Limits{
		Timeout:           60 * time.Minute,
		MemoryBytes:       4 << 30, // 4 GiB
		CPUSeconds:        3600,    // one hour of the processor
		MaxFiles:          4096,
		MaxProcesses:      512,
		MaxWorkspaceBytes: 2 << 30, // 2 GiB
	}
}

// Apply sets the bounds of the process.
//
// The bounds are set **in the child**, after the fork and before the
// work: a bound that is set in the parent would bound the parent too,
// and the parent is the machine of the person.
//
// The order matters: the memory is set before the processor, because a
// process that cannot have memory cannot be stopped by the processor
// bound alone.
func Apply(limits Limits) error {
	if limits.MemoryBytes > 0 {
		if err := setMemoryLimit(limits.MemoryBytes); err != nil {
			return err
		}
	}
	if limits.CPUSeconds > 0 {
		if err := setCPULimit(limits.CPUSeconds); err != nil {
			return err
		}
	}
	if limits.MaxFiles > 0 {
		if err := setFileLimit(limits.MaxFiles); err != nil {
			return err
		}
	}
	return nil
}

// setMemoryLimit says how much memory the process may have.
func setMemoryLimit(bytes uint64) error {
	limit := syscall.Rlimit{
		Cur: bytes,
		Max: bytes,
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_AS, &limit); err != nil {
		return fmt.Errorf("the bound of the memory cannot be set: %w", err)
	}
	return nil
}

// setCPULimit says how long the process may compute.
func setCPULimit(seconds uint64) error {
	limit := syscall.Rlimit{
		Cur: seconds,
		Max: seconds,
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_CPU, &limit); err != nil {
		return fmt.Errorf("the bound of the processor cannot be set: %w", err)
	}
	return nil
}

// setFileLimit says how many files the process may open.
func setFileLimit(files uint64) error {
	limit := syscall.Rlimit{
		Cur: files,
		Max: files,
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return fmt.Errorf("the bound of the files cannot be set: %w", err)
	}
	return nil
}

// WorkspaceSize says how big the work place is.
//
// The size is measured by walking the tree: the bound of the work place
// is the bound of the work, and the work is what is on the disk.
func WorkspaceSize(root string) (int64, error) {
	var total int64

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// The file that cannot be read is not counted: the bound
			// is a bound, and the file that cannot be read is not
			// counted against it.
			return nil
		}
		if info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return total, err
	}
	return total, nil
}

// WorkspaceFits says whether the work place fits into its bound.
//
// The check happens **before** the work and **after** it: a work place
// that was already too big is a work place that the machine does not
// touch, and a work that grew past the bound is a work that is stopped.
func WorkspaceFits(root string, limit int64) (bool, int64) {
	size, err := WorkspaceSize(root)
	if err != nil {
		return true, 0
	}
	if limit <= 0 {
		return true, size
	}
	return size <= limit, size
}

// limitsOf says the bounds of the work as the shell reads them.
//
// The shell is the one program that is everywhere the machine is: the
// bounds of a process are set with "ulimit", and the shell of the
// machine is the same on every machine.
//
// The bounds that are not given are not set: a limit that is not asked
// for is not a limit.
func limitsOf(limits Limits) string {
	var parts []string

	if limits.MemoryBytes > 0 {
		// The bound of the memory is in kilobytes.
		parts = append(parts, fmt.Sprintf("ulimit -v %d", limits.MemoryBytes/1024))
	}
	if limits.CPUSeconds > 0 {
		parts = append(parts, fmt.Sprintf("ulimit -t %d", limits.CPUSeconds))
	}
	if limits.MaxFiles > 0 {
		parts = append(parts, fmt.Sprintf("ulimit -n %d", limits.MaxFiles))
	}
	if limits.MaxProcesses > 0 {
		parts = append(parts, fmt.Sprintf("ulimit -u %d", limits.MaxProcesses))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + "; "
}

// shellQuote says the word as the shell reads it.
//
// The prompt of the work is a sentence of a person, and it may hold
// anything: the quotes are not decoration.
func shellQuote(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// shellQuoteAll says the words as the shell reads them.
func shellQuoteAll(words []string) []string {
	out := make([]string, 0, len(words))
	for _, word := range words {
		out = append(out, shellQuote(word))
	}
	return out
}
