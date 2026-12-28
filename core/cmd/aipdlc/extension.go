package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode/utf8"

	"opencode-initializer/core/types"
)

const extensionVersion = "1.0.0"

type extensionContract struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Core    string `json:"core"`
	extensionPolicy
}

type extensionPolicy struct {
	Capability  string   `json:"capability"`
	Permissions []string `json:"permissions"`
	Failure     string   `json:"failure"`
	Idempotency string   `json:"idempotency"`
	Audit       string   `json:"audit"`
}

type extensionInventory struct {
	Version    string              `json:"version"`
	Extensions []extensionContract `json:"extensions"`
}

// A project can declare support for a built-in adapter. It cannot grant
// itself new capabilities by changing the manifest or the project schema.
var extensionPolicies = map[string]extensionPolicy{
	"manual":        {"read-local-tasks", []string{"tasks.read"}, "abort", "task-id", "pull-summary"},
	"inbox":         {"import-proposals", []string{"inbox.read", "tasks.propose"}, "abort", "source-id", "pull-summary"},
	"github-issues": {"import-public-issues", []string{"github.public.read", "tasks.propose"}, "abort", "repository-number", "pull-summary"},
	"mcp-server":    {"answer-core-queries", []string{"registry.read"}, "protocol-error", "read-only", "request-id"},
	"forge":         {"submit-reviewed-pull-request", []string{"forge.pull-request.create"}, "explicit-only", "branch", "pull-requests.jsonl"},
	"team-postgres": {"exchange-team-registry", []string{"team.read", "team.publish"}, "reject-conflict", "revision", "database-history"},
	"git":           {"prepare-worktree", []string{"git.read", "worktree.write"}, "abort", "revision", "runs.jsonl"},
	"local-sandbox": {"execute-isolated-task", []string{"workspace.write", "checks.run"}, "abort", "run-id", "runs.jsonl"},
	"broker":        {"request-model", []string{"broker.request"}, "abort", "run-id", "operations.jsonl"},
	"kubernetes":    {"operate-task-jobs", []string{"tasks.sync", "jobs.manage"}, "abort", "task-id", "job-status"},
	"docker":        {"place-approved-artifact", []string{"container.manage"}, "abort", "digest", "deployments.jsonl"},
	"watch":         {"read-observations", []string{"observations.read"}, "abort", "observation-id", "observations.jsonl"},
}

func readBoundedFile(path string, size int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > size {
		return nil, fmt.Errorf("%s must be a bounded regular file", filepath.Base(path))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readBounded(file, size)
}

func readBounded(r io.Reader, size int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil || int64(len(data)) > size || !utf8.Valid(data) {
		return nil, errors.New("unreadable, oversized or invalid UTF-8 input")
	}
	return data, nil
}

func decodeContract(data []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if !json.Valid(data) || !utf8.Valid(data) || len(data) > 65536 || d.Decode(dst) != nil {
		return errors.New("invalid contract JSON or unsupported field")
	}
	// The standard decoder accepts case-insensitive fields and null in place
	// of scalar values. Require an exact match to the typed representation.
	canonical, err := json.Marshal(dst)
	var input, output any
	if err != nil || json.Unmarshal(data, &input) != nil || json.Unmarshal(canonical, &output) != nil || !reflect.DeepEqual(input, output) {
		return errors.New("missing or noncanonical contract fields")
	}
	return nil
}

func readExtensions(root string) (extensionInventory, error) {
	var inv extensionInventory
	data, err := readBoundedFile(filepath.Join(root, "src", "data", "aipdlc-extensions.json"), 65536)
	if err != nil {
		return inv, err
	}
	if err = decodeContract(data, &inv); err != nil {
		return inv, err
	}
	if inv.Version != extensionVersion || len(inv.Extensions) != len(extensionPolicies) {
		return inv, errors.New("incompatible or incomplete extension inventory")
	}
	seen := make(map[string]bool)
	for _, item := range inv.Extensions {
		policy, known := extensionPolicies[item.ID]
		if !known || seen[item.ID] {
			return inv, errors.New("unknown or duplicate extension")
		}
		seen[item.ID] = true
		if item.Version != extensionVersion || item.Core != coreVersion {
			return inv, fmt.Errorf("%s: incompatible extension or core version", item.ID)
		}
		if !reflect.DeepEqual(policy, item.extensionPolicy) {
			return inv, fmt.Errorf("%s: unsupported permissions or contract", item.ID)
		}
	}
	return inv, nil
}

// Legacy standalone projects have no source registry and use only the
// compiled policy. A configured project must supply the full inventory.
func guardExtensions(command string) error {
	switch command {
	case "help", "-h", "--help", "version", "extension":
		return nil
	}
	root := openStore().Root
	_, err := readExtensions(root)
	if os.IsNotExist(err) {
		if _, srcErr := os.Lstat(sourcePath(root)); os.IsNotExist(srcErr) {
			return nil
		}
	}
	return err
}

func runExtension(args []string) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	root := openStore().Root
	inv, err := readExtensions(root)
	if err != nil {
		return failCycle(err)
	}
	switch args[0] {
	case "list", "check":
		if len(args) != 1 {
			return 2
		}
		if _, err = readSources(root); err != nil {
			return failCycle(err)
		}
		if args[0] == "list" {
			printJSON(inv)
		} else {
			fmt.Println("extension contracts and sources: OK")
		}
		return 0
	case "migrate", "offline":
		project := ""
		if args[0] == "migrate" && len(args) == 3 && args[1] == "--github" && validRepository(args[2]) {
			project = strings.ToLower(args[2])
		} else if len(args) != 1 {
			return failCycle(errors.New("expected migrate [--github OWNER/REPO] or offline"))
		}
		if _, err = readSources(root); err != nil {
			return failCycle(err)
		}
		err = types.UpdateFile(sourcePath(root), func(data []byte) ([]byte, error) {
			reg, e := decodeSources(data)
			if e != nil {
				return nil, e
			}
			for i := range reg.Sources {
				src := &reg.Sources[i]
				switch src.Kind {
				case "issues":
					src.Enabled = project != ""
					if src.Enabled {
						src.Project = project
					}
				case "work":
					src.Enabled = args[0] == "migrate" && project == ""
				}
			}
			b, e := json.MarshalIndent(reg, "", "  ")
			if e != nil {
				return nil, e
			}
			if _, e = decodeSources(b); e != nil {
				return nil, e
			}
			return append(b, '\n'), nil
		})
		if err != nil {
			return failCycle(err)
		}
		fmt.Println("source configuration updated, registry history unchanged")
		return 0
	default:
		return 2
	}
}
