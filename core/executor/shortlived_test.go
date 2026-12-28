package executor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func brokerFixture(t *testing.T, mutate string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture-provider")
	// This fixture only serves its one local Unix socket. It never contacts a service.
	body := `#!/usr/bin/python3
import datetime, json, os, socket, sys, time
q = json.loads(sys.stdin.readline())
assert "DSH_TOKEN" not in os.environ
assert q["version"] == 1 and q["route"] == "local" and q["model"] == "local/fixture"
assert q["max_cost_usd"] == 0.5 and q["run_id"] == "R-T-01" and q["nonce"]
expiry = datetime.datetime.fromisoformat(q['expires_at'].replace('Z', '+00:00')).timestamp()
assert 0 < expiry - time.time() <= 900
with socket.socket(socket.AF_UNIX) as listener:
    listener.bind(q['socket'])
    listener.listen()
    q['scoped'] = True
    ` + mutate + `
    print('broker-private', file=sys.stderr)
    print(json.dumps(q), flush=True)
    while True:
        with listener.accept()[0] as conn:
            conn.sendall(b"fixture-only")
`
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScopedSessionUsesOnlyPrivateBrokerSocket(t *testing.T) {
	t.Setenv("DSH_TOKEN", "ambient-private")
	e, req := localFixture(t, `
test "$AIPDLC_MODEL" = local/fixture
test "$AIPDLC_ROUTE" = local
test "$AIPDLC_MAX_COST_USD" = 0.5
test ! -e .aipdlc/key
test -z "${AIPDLC_KEY_FILE:-}"
python3 - <<'PY'
import os, socket
with socket.socket(socket.AF_UNIX) as client:
    client.connect(os.environ['AIPDLC_PROVIDER_SOCKET'])
    print(client.recv(100).decode())
PY`)
	e.Broker, e.Route = brokerFixture(t, "pass"), "local"
	req.Model, req.Network, req.MaxCostUSD = "local/fixture", true, 0.5
	req.Timeout = time.Hour
	result, err := e.Run(req)
	if err != nil || result.ExitCode != 0 || result.Output != "fixture-only\n" {
		t.Fatalf("broker session: %+v, %v", result, err)
	}
}

func TestInvalidSessionRefusedBeforeWork(t *testing.T) {
	for _, change := range []string{
		"q['route']='other'", "q['model']='unrelated'", "q['max_cost_usd']=100",
		"q['expires_at']='2000-01-01T00:00:00Z'", "q['nonce']='old'", "q['scoped']=False",
		"q['token']='broker-private'", "missing", "no budget", "wrong provider",
	} {
		t.Run(change, func(t *testing.T) {
			e, req := localFixture(t, "echo unexpected")
			e.Broker, e.Route = brokerFixture(t, change), "local"
			req.Model, req.Network, req.MaxCostUSD = "local/fixture", true, 0.5
			switch change {
			case "missing":
				e.Broker = ""
			case "no budget":
				req.MaxCostUSD = 0
			case "wrong provider":
				req.Model = "different/model"
			}
			result, err := e.Run(req)
			if err == nil || result.ExitCode == 0 || result.Output != "" || strings.Contains(err.Error(), "broker-private") {
				t.Fatalf("scope mismatch: %+v %v", result, err)
			}
		})
	}
}

func TestNoImplicitNetwork(t *testing.T) {
	e, req := localFixture(t, `test ! -e /run/provider.sock && test -z "${AIPDLC_PROVIDER_SOCKET:-}"`)
	e.Route = "local"
	e.Broker = "/nonexistent"
	result, err := e.Run(req)
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("offline: %+v %v", result, err)
	}
}

func TestSessionFailsClosedOnIssuerExit(t *testing.T) {
	e, req := localFixture(t, "sleep 3")
	e.Broker, e.Route = brokerFixture(t, "q['scoped']=True"), "local"
	data, err := os.ReadFile(e.Broker)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), "while True:", "time.sleep(0.1); sys.exit(0)\n    while True:", 1)
	if err := os.WriteFile(e.Broker, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
	req.Model, req.Network, req.MaxCostUSD = "local/fixture", true, 0.5
	result, err := e.Run(req)
	if err == nil || result.ExitCode == 0 || result.Run.Status != "failed" || result.Duration > 2*time.Second {
		t.Fatalf("did not stop on broker exit: %+v, %v", result, err)
	}
}

func TestProjectCannotIssueSession(t *testing.T) {
	e, req := localFixture(t, "echo started")
	e.Broker, e.Route = filepath.Join(req.Root, "broker"), "local"
	if err := os.WriteFile(e.Broker, []byte("#!/bin/sh\necho unauthorized > marker\n"), 0700); err != nil {
		t.Fatal(err)
	}
	req.Model, req.Network, req.MaxCostUSD = "local/fixture", true, 0.5
	result, err := e.Run(req)
	if err == nil || result.ExitCode == 0 || !strings.Contains(err.Error(), "outside the project") {
		t.Fatalf("project broker accepted: %+v %v", result, err)
	}
}
