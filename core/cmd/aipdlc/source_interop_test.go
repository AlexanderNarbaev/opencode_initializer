package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrackerFailureIsVisible(t *testing.T) {
	root := mcpTree(t)
	t.Setenv("AIPDLC_ROOT", root)
	dir := filepath.Join(root, "src", "data")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task-sources.json"), []byte(`{"version":"1.0.0","sources":[{"id":"TS-WORK","kind":"work","name":"test","protocol":"mcp","enabled":true,"server":"unsupported","tool":"tasks"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if runSource([]string{"--pull"}) == 0 {
		t.Fatal("unavailable tracker reported success")
	}
}

func TestExtensionPermissionsAndCompatibility(t *testing.T) {
	project := projectRootForTest(t)
	inventory, err := readExtensions(project)
	if err != nil {
		t.Fatal(err)
	}
	root := treeOf(t)
	path := filepath.Join(root, "src", "data", "aipdlc-extensions.json")
	for name, change := range map[string]func(*extensionContract){
		"unknown permission":       func(x *extensionContract) { x.Permissions = []string{"secrets.read"} },
		"cross-adapter permission": func(x *extensionContract) { x.Permissions = []string{"broker.request"} },
		"unknown extension":        func(x *extensionContract) { x.ID = "new" },
		"duplicate extension":      func(x *extensionContract) { x.ID = inventory.Extensions[1].ID },
		"incompatible version":     func(x *extensionContract) { x.Version = "2.0.0" },
		"incompatible core":        func(x *extensionContract) { x.Core = "2.0.0" },
		"missing audit":            func(x *extensionContract) { x.Audit = "" },
		"silent failure":           func(x *extensionContract) { x.Failure = "ignore" },
	} {
		t.Run(name, func(t *testing.T) {
			inv, err := readExtensions(project)
			if err != nil {
				t.Fatal(err)
			}
			change(&inv.Extensions[0])
			data, err := json.Marshal(inv)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := readExtensions(root); err == nil {
				t.Fatal("invalid extension accepted")
			}
		})
	}
}

type trackerTransport func(*http.Request) (*http.Response, error)

func (fn trackerTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestTrackerPolicyAndReconciliation(t *testing.T) {
	root := treeOf(t)
	s, err := openStoreAt(root)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := readSources(projectRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	for i := range reg.Sources {
		if reg.Sources[i].Kind == "issues" {
			reg.Sources[i].Enabled = true
			reg.Sources[i].Project = "owner/repo"
		}
	}
	t.Setenv("ISOLATED_CIRCUIT", "false")
	t.Setenv("OPENCODE_ISOLATED_CIRCUIT", "false")
	t.Setenv("OPencode_ISOLATED_CIRCUIT", "false")
	t.Setenv("AIPDLC_GITHUB_REPOSITORY", "another/repo")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	calls := 0
	body := `[{"number":7,"title":"one"},{"number":7,"title":"duplicate"}]`
	status := 200
	http.DefaultTransport = trackerTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.String() != "https://api.github.com/repos/owner/repo/issues?state=open&per_page=100" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected outbound request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Location": []string{"https://example.invalid"}}}, nil
	})
	if _, err := pullSources(s, reg, io.Discard); err == nil || calls != 0 {
		t.Fatal("unauthorized destination")
	}
	t.Setenv("AIPDLC_GITHUB_REPOSITORY", "owner/repo")
	if err := os.WriteFile(rightsPath(root), []byte(`{"rules":[{"capability":"network","decision":"refuse"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := pullSources(s, reg, io.Discard); err == nil || calls != 0 {
		t.Fatal("network refusal ignored")
	}
	if err := os.Remove(rightsPath(root)); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{1, 0} {
		n, err := pullSources(s, reg, io.Discard)
		if err != nil || n != want || calls != i+1 {
			t.Fatalf("turn %d, count=%d, calls=%d, err=%v", i, n, calls, err)
		}
	}
	status = 302
	if _, err := pullSources(s, reg, io.Discard); err == nil || calls != 3 {
		t.Fatal("redirect not rejected")
	}
	status = 200
	body = strings.Repeat(" ", maxTrackerBytes+1)
	if _, err := pullSources(s, reg, io.Discard); err == nil {
		t.Fatal("oversized response accepted")
	}
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Title != "one" {
		t.Fatal("duplicate or lost local identity")
	}
}
