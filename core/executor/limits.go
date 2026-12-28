package executor

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"time"
)

// Limits apply to every local attempt. Unspecified bounds get safe defaults.
type Limits struct {
	Timeout           time.Duration
	MemoryBytes       uint64
	CPUSeconds        uint64
	MaxFiles          uint64
	MaxProcesses      uint64
	MaxWorkspaceBytes int64
}

func DefaultLimits() Limits {
	return Limits{
		Timeout: time.Hour, MemoryBytes: 4 << 30, CPUSeconds: 3600,
		MaxFiles: 4096, MaxProcesses: 512, MaxWorkspaceBytes: 2 << 30,
	}
}

func (l Limits) effective() Limits {
	d := DefaultLimits()
	if l.Timeout <= 0 {
		l.Timeout = d.Timeout
	}
	if l.MemoryBytes == 0 {
		l.MemoryBytes = d.MemoryBytes
	}
	if l.CPUSeconds == 0 {
		l.CPUSeconds = d.CPUSeconds
	}
	if l.MaxFiles == 0 {
		l.MaxFiles = d.MaxFiles
	}
	if l.MaxProcesses == 0 {
		l.MaxProcesses = d.MaxProcesses
	}
	if l.MaxWorkspaceBytes <= 0 {
		l.MaxWorkspaceBytes = d.MaxWorkspaceBytes
	}
	return l
}

// prlimit sets both hard and soft limits, and fails before exec on any error.
func (l Limits) command() []string {
	return []string{
		"/usr/bin/prlimit", "--core=0", fmt.Sprintf("--as=%d", l.MemoryBytes),
		fmt.Sprintf("--cpu=%d", l.CPUSeconds), fmt.Sprintf("--nofile=%d", l.MaxFiles),
		fmt.Sprintf("--nproc=%d", l.MaxProcesses), fmt.Sprintf("--fsize=%d", l.MaxWorkspaceBytes), "--",
	}
}

func WorkspaceSize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %q", path)
		}
		total += info.Size()
		return nil
	})
	return total, err
}

func WorkspaceFits(root string, limit int64) (bool, int64) {
	size, err := WorkspaceSize(root)
	return err == nil && (limit <= 0 || size <= limit), size
}
