package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"opencode-initializer/core/policy"
	"opencode-initializer/core/store"
	"opencode-initializer/core/types"
)

type TaskSource struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Protocol      string `json:"protocol"`
	Project       string `json:"project,omitempty"`
	Enabled       bool   `json:"enabled"`
	PriorityOfSrc int    `json:"priority_of_source,omitempty"`
}

type sourceRegistry struct {
	Version string       `json:"version"`
	Sources []TaskSource `json:"sources"`
}

const sourceOffLine = "off — it is not asked"
const maxTrackerBytes = 2 << 20

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)
var inboxID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func validRepository(s string) bool {
	return repositoryPattern.MatchString(s) && !strings.HasSuffix(s, "/.") && !strings.HasSuffix(s, "/..")
}

func sourcePath(root string) string { return filepath.Join(root, "src", "data", "task-sources.json") }
func readSources(root string) (sourceRegistry, error) {
	data, err := readBoundedFile(sourcePath(root), 65536)
	if err != nil {
		return sourceRegistry{}, err
	}
	return decodeSources(data)
}

func decodeSources(data []byte) (sourceRegistry, error) {
	var reg sourceRegistry
	if err := decodeContract(data, &reg); err != nil {
		return reg, err
	}
	if reg.Version != "2.0.0" {
		return reg, errors.New("incompatible source registry version")
	}
	seen := map[string]bool{}
	for _, src := range reg.Sources {
		if seen[src.ID] || strings.TrimSpace(src.Name) == "" {
			return reg, errors.New("duplicate source or missing name")
		}
		seen[src.ID] = true
		switch {
		case src.ID == "TS-MANUAL" && src.Kind == "manual" && src.Protocol == "file" && src.Enabled && src.Project == "":
		case src.ID == "TS-WORK" && src.Kind == "work" && src.Protocol == "file" && src.Project == "":
		case src.ID == "TS-ISSUES" && src.Kind == "issues" && src.Protocol == "github" && validRepository(src.Project):
		default:
			return reg, errors.New("unrecognized or incompatible task source")
		}
	}
	if !seen["TS-MANUAL"] || !seen["TS-ISSUES"] || !seen["TS-WORK"] {
		return reg, errors.New("incomplete source registry")
	}
	return reg, nil
}

func runSource(args []string) int {
	flags := flag.NewFlagSet("source", flag.ContinueOnError)
	pull := flags.Bool("pull", false, "pull enabled task sources")
	asJSON := flags.Bool("json", false, "print the registry or the pull summary")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return 2
	}
	s := openStore()
	reg, err := readSources(s.Root)
	if err != nil {
		return failCycle(err)
	}
	if *pull {
		count, err := pullSources(s, reg, os.Stderr)
		if err != nil {
			return failCycle(err)
		}
		if *asJSON {
			printJSON(map[string]int{"pulled": count})
		} else {
			fmt.Printf("pulled: %d task(s)\n", count)
		}
	} else if *asJSON {
		printJSON(reg)
	} else {
		for _, src := range reg.Sources {
			state := "off"
			if src.Enabled {
				state = "on"
			}
			fmt.Printf("%-12s %-8s %-12s %s\n", src.ID, state, src.Kind, src.Protocol)
		}
	}
	return 0
}

func pullCycleSources(s *store.Store) error {
	reg, err := readSources(s.Root)
	if os.IsNotExist(err) {
		if _, e := os.Lstat(filepath.Join(s.Root, "src", "data", "aipdlc-extensions.json")); os.IsNotExist(e) {
			fmt.Fprintln(os.Stderr, "source registry absent, local tasks only")
			return nil
		}
	}
	if err != nil {
		return err
	}
	_, err = pullSources(s, reg, os.Stderr)
	return err
}

// Collect all enabled sources before writing. A failed read aborts the
// entire batch and the cycle. Never convert an outage into an empty list.
func pullSources(s *store.Store, reg sourceRegistry, log io.Writer) (int, error) {
	sort.SliceStable(reg.Sources, func(i, j int) bool { return reg.Sources[i].PriorityOfSrc < reg.Sources[j].PriorityOfSrc })
	var incoming []types.Task
	var failures []error
	for _, src := range reg.Sources {
		if !src.Enabled {
			fmt.Fprintln(log, src.ID, sourceOffLine)
			continue
		}
		var tasks []types.Task
		var err error
		switch src.Kind {
		case "manual":
			tasks, err = s.Tasks()
		case "work":
			var data []byte
			data, err = readBoundedFile(filepath.Join(s.Root, "knowledge", "inbox.json"), maxTrackerBytes)
			if err == nil {
				tasks, err = parseTasks(string(data), src)
			}
		case "issues":
			tasks, err = githubIssues(s.Root, src)
		default:
			err = errors.New("unsupported source")
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", src.ID, err))
			continue
		}
		fmt.Fprintf(log, "%s received=%d\n", src.ID, len(tasks))
		if src.Kind != "manual" {
			incoming = append(incoming, tasks...)
		}
	}
	if len(failures) > 0 || len(incoming) == 0 {
		return 0, errors.Join(failures...)
	}
	written := 0
	unchanged := errors.New("no new tasks")
	err := types.UpdateJSONL(types.KnowledgePath(s.Root, "tasks.jsonl"), func(rows []map[string]any) ([]map[string]any, error) {
		known := make(map[string]bool)
		for _, row := range rows {
			known[row["id"].(string)] = true
		}
		for _, task := range incoming {
			if known[task.ID] {
				continue
			}
			row, err := types.ToMap(task)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			written++
			known[task.ID] = true
		}
		if written == 0 {
			return nil, unchanged
		}
		return rows, nil
	})
	if err != nil && !errors.Is(err, unchanged) {
		return 0, err
	}
	fmt.Fprintf(log, "source batch inserted=%d existing=%d\n", written, len(incoming)-written)
	return written, nil
}

// Only the owner can opt into a particular public repository. No token,
// project command, configurable host, redirect or model broker is involved.
func githubIssues(root string, source TaskSource) ([]types.Task, error) {
	project := strings.ToLower(source.Project)
	if !validRepository(project) || !strings.EqualFold(os.Getenv("AIPDLC_GITHUB_REPOSITORY"), project) {
		return nil, errors.New("GitHub requires matching AIPDLC_GITHUB_REPOSITORY")
	}
	for _, name := range []string{"ISOLATED_CIRCUIT", "OPENCODE_ISOLATED_CIRCUIT", "OPencode_ISOLATED_CIRCUIT"} {
		if value := os.Getenv(name); value != "" && value != "0" && !strings.EqualFold(value, "false") {
			return nil, errors.New("GitHub disabled in isolation")
		}
	}
	rights, err := readRights(root)
	if err != nil {
		return nil, err
	}
	if !policy.Decide(policy.Request{Capability: types.CapabilityNetwork, Rights: rights, Labels: []string{"issues"}}).Allowed {
		return nil, errors.New("network policy refused public tracker")
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get("https://api.github.com/repos/" + project + "/issues?state=open&per_page=100")
	if err != nil {
		return nil, errors.New("public tracker unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("public tracker HTTP %d", resp.StatusCode)
	}
	if strings.Contains(resp.Header.Get("Link"), `rel="next"`) {
		return nil, errors.New("public tracker exceeds single page limit")
	}
	body, err := readBounded(resp.Body, maxTrackerBytes)
	if err != nil {
		return nil, err
	}
	return parseTasks(string(body), source)
}

type sourceTask struct {
	ID          json.RawMessage `json:"id"`
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	PullRequest json.RawMessage `json:"pull_request"`
}

// The live adapters accept stable external identities only. Fields that
// could run code or influence authorization never cross the boundary.
func parseTasks(answer string, source TaskSource) ([]types.Task, error) {
	if source.Protocol == "github" && !validRepository(source.Project) {
		return nil, errors.New("invalid GitHub repository")
	}
	var items []sourceTask
	data := []byte(answer)
	if source.Protocol == "file" && strings.HasPrefix(strings.TrimSpace(answer), "{") {
		var wrapper struct {
			Issues json.RawMessage `json:"issues"`
		}
		if err := json.Unmarshal(data, &wrapper); err != nil {
			return nil, err
		}
		data = wrapper.Issues
	}
	if err := json.Unmarshal(data, &items); err != nil || items == nil || len(items) > 100 {
		return nil, errors.New("expected at most 100 tracker records")
	}
	tasks := make([]types.Task, 0, len(items))
	for _, item := range items {
		if source.Protocol == "github" && item.PullRequest != nil {
			continue
		}
		title := strings.TrimSpace(item.Title)
		if title == "" || len(title) > 1024 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return nil, errors.New("invalid tracker title")
		}
		task := types.Task{Version: types.ContractVersion, Title: title, Priority: 100, Status: "proposed"}
		switch source.Protocol {
		case "github":
			if item.Number <= 0 {
				return nil, errors.New("missing GitHub issue number")
			}
			project := strings.ToLower(source.Project)
			task.ID = fmt.Sprintf("T-GH-%s-%d", strings.ReplaceAll(project, "/", "."), item.Number)
			task.Description = fmt.Sprintf("https://github.com/%s/issues/%d", project, item.Number)
		case "file":
			var id string
			if json.Unmarshal(item.ID, &id) != nil || !inboxID.MatchString(id) {
				return nil, errors.New("invalid inbox identity")
			}
			task.ID = "T-" + source.ID + "-" + id
		default:
			return nil, errors.New("unsupported task source protocol")
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}
