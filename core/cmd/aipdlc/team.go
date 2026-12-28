package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"opencode-initializer/core/types"
)

// Only registry records cross this boundary. Credentials, executable files,
// local receipts and raw context are deliberately outside the snapshot.
var sharedTables = []string{"tasks.jsonl", "incidents.jsonl", "entries.jsonl", "candidates.jsonl", "rules.jsonl", "runs.jsonl", "verdicts.jsonl", "approvals.jsonl", "operations.jsonl", "history.jsonl", "manifests.jsonl", "evidence.jsonl", "releases.jsonl", "deployments.jsonl", "observations.jsonl", "requirements.jsonl", "experiments.jsonl", "pull-requests.jsonl"}

func teamQuery(sql string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "psql", "-X", "-qAtw", "-v", "ON_ERROR_STOP=1")
	cmd.Stdin = bytes.NewBufferString(sql + ";\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("team transaction refused or unreachable (check revision, database and role)")
	}
	return bytes.TrimSpace(out), nil
}
func runTeam(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "team history | pull [--replace SHA256] | push --revision N")
		return 2
	}
	f := flag.NewFlagSet("team", flag.ContinueOnError)
	revision := f.Int64("revision", -1, "expected parent from team history")
	replace := f.String("replace", "", "confirm replacement of exactly this local snapshot")
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return 2
	}
	if os.Getenv("ISOLATED_CIRCUIT") == "true" {
		fmt.Fprintln(os.Stderr, "team access disabled in isolation")
		return 1
	}
	if args[0] == "history" {
		data, err := teamQuery("SELECT json_build_object('revision',revision,'author',author,'at',committed_at) FROM aipdlc.history ORDER BY revision DESC LIMIT 100")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(string(data))
		return 0
	}
	if args[0] != "pull" && args[0] != "push" || args[0] == "push" && *revision < 0 {
		return 2
	}
	dir := filepath.Join(openStore().Root, "knowledge")
	var result string
	err := types.Group(dir, sharedTables, func(files map[string][]byte) error {
		data, err := json.Marshal(files)
		if err != nil {
			return err
		}
		if args[0] == "push" {
			if len(files["tasks.jsonl"]) == 0 {
				return fmt.Errorf("empty team project")
			}
			// Send data through stdin. Only hex digits appear in the SQL literal.
			out, e := teamQuery(fmt.Sprintf("SELECT aipdlc.publish(%d,convert_from(decode('%s','hex'),'UTF8')::jsonb)", *revision, hex.EncodeToString(data)))
			result = string(out)
			return e
		}
		raw, e := teamQuery("SELECT json_build_object('revision',revision,'files',snapshot) FROM aipdlc.history ORDER BY revision DESC LIMIT 1")
		if e != nil {
			return e
		}
		var incoming struct {
			Revision int64
			Files    map[string][]byte
		}
		if json.Unmarshal(raw, &incoming) != nil || incoming.Revision < 1 || len(incoming.Files) != len(files) || len(incoming.Files["tasks.jsonl"]) == 0 {
			return fmt.Errorf("incomplete remote registry")
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		for name, old := range files {
			next, ok := incoming.Files[name]
			if !ok {
				return fmt.Errorf("missing table %s", name)
			}
			if len(old) > 0 && !bytes.Equal(next, old) && *replace != digest {
				return fmt.Errorf("local changes protected. Back up first. To replace this snapshot supply --replace %s", digest)
			}
			files[name] = next
		}
		result = fmt.Sprint(incoming.Revision)
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("revision", result)
	return 0
}
