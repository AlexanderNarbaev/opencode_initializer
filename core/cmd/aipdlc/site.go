package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"opencode-initializer/core/store"
)

func readSiteSummary(path string) ([]byte, error) {
	invalid := errors.New("provide a small regular C1 summary file by absolute path")
	info, err := os.Lstat(path)
	if !filepath.IsAbs(path) || err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(data) > 8192 {
		return nil, invalid
	}
	return data, nil
}

func runSite(args []string) int {
	if len(args) == 0 || (args[0] != "record" && args[0] != "status") {
		fmt.Fprintln(os.Stderr, "usage: aipdlc site record|status --kit-sha256 DIGEST [--json]")
		return 2
	}
	flags := flag.NewFlagSet("site "+args[0], flag.ContinueOnError)
	kit := flags.String("kit-sha256", "", "trusted digest of the kit SHA256SUMS file")
	asJSON := flags.Bool("json", false, "print machine-readable owner decisions")
	var site, decision, path string
	var owner, public bool
	if args[0] == "record" {
		flags.StringVar(&site, "site", "", "corporate or cloud")
		flags.StringVar(&decision, "decision", "", "approve or reject")
		flags.StringVar(&path, "summary", "", "absolute path to an anonymous C1 summary")
		flags.BoolVar(&owner, "owner-confirmed", false, "the owner made this site decision")
		flags.BoolVar(&public, "publish-summary", false, "publication of this anonymous summary was authorized (local write only)")
	}
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *kit == "" {
		flags.Usage()
		return 2
	}
	s := openStore()
	var result store.SiteStatus
	var err error
	if args[0] == "status" {
		result, err = s.SiteStatusFor(*kit)
	} else {
		// A typo in the target must not silently select a parent project.
		root := os.Getenv("AIPDLC_ROOT")
		if !filepath.IsAbs(root) || filepath.Clean(root) != s.Root {
			return failCycle(errors.New("set AIPDLC_ROOT to the absolute path of the receiving project"))
		}
		if dir, e := os.Lstat(filepath.Join(s.Root, "knowledge")); e != nil || !dir.IsDir() {
			return failCycle(errors.New("expected a real project knowledge directory"))
		}
		data, e := readSiteSummary(path)
		if e != nil {
			return failCycle(e)
		}
		result, err = s.RecordSite(*kit, site, decision, data, owner, public)
	}
	if err != nil {
		return failCycle(err)
	}
	if *asJSON {
		if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
			return failCycle(err)
		}
	} else {
		printSite(result)
	}
	return 0
}

func printSite(r store.SiteStatus) {
	fmt.Printf("C1 owner decisions for kit %s  corporate=%s  cloud=%s  both_approved=%t\n", r.Kit, r.Corporate, r.Cloud, r.Both)
}
