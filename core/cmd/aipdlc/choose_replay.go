package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"opencode-initializer/core/choose"
)

// Read the study and private review locally. No project store, broker,
// harness, model, shell, or credentials are needed for this command.
func replayChoice(args []string) int {
	flags := flag.NewFlagSet("choose replay", flag.ContinueOnError)
	study := flags.String("study", "knowledge/change-study.json", "recorded paired study")
	review := flags.String("review", "", "private per-attempt reviews with by and decided_at")
	allow := flags.String("allow", "", "restrict the two recorded models to this comma-separated list")
	asJSON := flags.Bool("json", false, "print the decisions and accounting")
	var policy choose.ReplayPolicy
	flags.IntVar(&policy.Minimum, "min-samples", 2, "minimum prior pairs per context and held-out tasks per decision")
	flags.Float64Var(&policy.Noise, "noise", .05, "minimum success-rate gain or relative token savings on ties")
	flags.BoolVar(&policy.Serial, "serial", false, "confirm verification completed before the next request (W9)")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return 2
	}
	if *allow != "" {
		policy.Allow = splitList(*allow)
		if len(policy.Allow) == 0 {
			return 2
		}
	}
	data, err := replayFile(*study)
	if err != nil {
		return failCycle(err)
	}
	var owner []byte
	if *review != "" {
		owner, err = replayFile(*review)
		if err != nil {
			return failCycle(err)
		}
	}
	out, err := choose.Replay(data, owner, policy)
	if err != nil {
		return failCycle(err)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
			return failCycle(err)
		}
		return 0
	}
	fmt.Printf("Offline paired replay at %s. Fixed %s, unchanged default %s.\n", out.Revision, out.Fixed, out.Default)
	for _, r := range []struct {
		name   string
		result choose.ReplayComparison
	}{{"Checks", out.Checks}, {"Human decisions", out.Human}} {
		x := r.result
		fmt.Printf("%s, %d pairs, %d after warmup, %d changed. %s.\n", r.name, len(x.Decisions), x.HeldOut, x.Switches, x.Reason)
		for _, arm := range []struct {
			name   string
			totals choose.ReplayTotals
		}{{"fixed", x.Fixed}, {"unchanged", x.Default}, {"adaptive", x.Adaptive}} {
			a := arm.totals
			accepted := "unknown"
			if a.Accepted != nil {
				accepted = fmt.Sprintf("%d/%d reviewed", *a.Accepted, a.Reviewed)
			}
			fmt.Printf("  %-9s %d checks passed, accepted %s, %d tokens, %d ms\n", arm.name, a.Verified, accepted, a.In+a.Out, a.Duration)
		}
	}
	return 0
}

func replayFile(path string) ([]byte, error) {
	const limit = 32 << 20
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit || len(data) == 0 {
		return nil, fmt.Errorf("invalid or oversized replay file")
	}
	return data, nil
}
