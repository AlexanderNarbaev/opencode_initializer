package executor

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const sessionTTL = 15 * time.Minute

// The trusted issuer keeps the actual short-lived credential. The only
// capability mounted into the sandbox is its per-attempt Unix socket. The
// issuer must enforce the route, model, expiry and aggregate spend at source.
type scope struct {
	Version    int     `json:"version"`
	RunID      string  `json:"run_id"`
	Nonce      string  `json:"nonce"`
	Route      string  `json:"route"`
	Model      string  `json:"model"`
	MaxCostUSD float64 `json:"max_cost_usd"`
	ExpiresAt  string  `json:"expires_at"`
	Socket     string  `json:"socket"`
}

type session struct {
	ctx    context.Context
	socket string
	close  func()
}

func (e *LocalExecutor) startSession(parent context.Context, r Request, id string) (*session, error) {
	deadline, ok := parent.Deadline()
	if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > sessionTTL ||
		strings.TrimSpace(e.Route) == "" || strings.TrimSpace(r.Model) == "" ||
		r.MaxCostUSD <= 0 || math.IsNaN(r.MaxCostUSD) || math.IsInf(r.MaxCostUSD, 0) ||
		!filepath.IsAbs(e.Broker) {
		return nil, errors.New("network requires a trusted broker, route, model, finite positive budget and short TTL")
	}
	if provider := providerOfModel(r.Model); provider != "" && provider != e.Route {
		return nil, errors.New("model provider does not match the requested route")
	}
	// The issuer executes outside the sandbox, so a project-controlled path
	// must never be usable as the issuer, including through a symbolic link.
	broker, err := filepath.EvalSymlinks(e.Broker)
	if err != nil {
		return nil, errors.New("trusted broker unavailable")
	}
	project, err := filepath.Abs(r.Root)
	if err != nil {
		return nil, err
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(project, broker)
	if err != nil || filepath.IsLocal(rel) {
		return nil, errors.New("the broker must live outside the project")
	}
	info, err := os.Stat(broker)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return nil, errors.New("broker must be a protected regular executable")
	}
	dir, err := os.MkdirTemp("/tmp", "aipdlc-session-")
	if err != nil {
		return nil, err
	}
	request := scope{
		Version: 1, RunID: id, Nonce: rand.Text(), Route: e.Route, Model: r.Model, MaxCostUSD: r.MaxCostUSD,
		ExpiresAt: deadline.UTC().Format(time.RFC3339Nano), Socket: filepath.Join(dir, "provider.sock"),
	}
	payload, err := json.Marshal(request)
	if err != nil {
		_ = os.Remove(dir)
		return nil, errors.New("invalid session request")
	}
	ctx, cancel := context.WithCancelCause(parent)
	cmd := exec.CommandContext(ctx, broker)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	cmd.Stdin = bytes.NewReader(append(payload, '\n'))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel(nil)
		_ = os.RemoveAll(dir)
		return nil, errors.New("provider broker could not start")
	}
	// Do not include broker stderr, response bytes or parser errors in the run log.
	done := make(chan struct{})
	closeSession := func() {
		cancel(nil)
		_ = stdout.Close()
		<-done
		_ = os.RemoveAll(dir)
	}
	ready := make(chan bool, 1)
	go func() {
		defer close(done)
		reader := bufio.NewReaderSize(stdout, 8192)
		line, readErr := reader.ReadSlice('\n')
		var reply struct {
			scope
			Scoped bool `json:"scoped"`
		}
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		valid := readErr == nil && decoder.Decode(&reply) == nil && decoder.Decode(new(any)) == io.EOF &&
			reply.Scoped && reply.scope == request
		ready <- valid
		if valid {
			_, _ = io.Copy(io.Discard, reader)
		}
		_ = cmd.Wait()
		cancel(errors.New("provider session terminated"))
	}()
	select {
	case ok := <-ready:
		info, err := os.Lstat(request.Socket)
		if !ok || err != nil || info.Mode()&os.ModeSocket == 0 || ctx.Err() != nil {
			closeSession()
			return nil, errors.New("provider did not issue the requested scoped session")
		}
	case <-ctx.Done():
		closeSession()
		return nil, context.Cause(ctx)
	case <-time.After(10 * time.Second):
		closeSession()
		return nil, errors.New("provider broker did not confirm the session in time")
	}
	return &session{ctx: ctx, socket: request.Socket, close: closeSession}, nil
}
