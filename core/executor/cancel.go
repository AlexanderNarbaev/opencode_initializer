package executor

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// The control socket lives in the private host directory, never in the sandbox.
// A task cannot choose a host PID to signal or leave behind a stale kill target.
func listenForCancel(workspace string, cancel context.CancelFunc) (func(), error) {
	listener, err := net.Listen("unix", filepath.Join(workspace, ".aipdlc-stop"))
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			var request [1]byte
			if _, err := conn.Read(request[:]); err == nil {
				if request[0] == 'C' {
					cancel()
				}
				_, _ = conn.Write(request[:])
			}
			_ = conn.Close()
		}
	}()
	return func() { _ = listener.Close() }, nil
}

func control(workspace string, op byte) error {
	if workspace == "" {
		return fmt.Errorf("no workspace to stop")
	}
	path := filepath.Join(workspace, ".aipdlc-stop")
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("attempt is not running")
	}
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte{op}); err != nil {
		return err
	}
	var ack [1]byte
	if _, err := conn.Read(ack[:]); err != nil || ack[0] != op {
		return fmt.Errorf("attempt did not acknowledge the control request")
	}
	return nil
}

func Cancel(workspace string) error { return control(workspace, 'C') }

func IsRunning(workspace string) bool { return control(workspace, '?') == nil }

// WritePID exposes the running marker used by the GUI. Cancellation never
// relies on the contents of this file, even after an unexpected restart.
func WritePID(workspace string, pid int) error {
	if pid <= 0 || workspace == "" {
		return fmt.Errorf("invalid process marker")
	}
	return writePrivate(workspace, ".aipdlc-run.pid", []byte(strconv.Itoa(pid)))
}
