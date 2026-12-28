package store

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSiteScopeAndReplay(t *testing.T) {
	s := &Store{Root: t.TempDir()}
	kit := strings.Repeat("a", 64)
	raw := []byte(fmt.Sprintf(`{"executor":"local","controls":["pass awaiting_approval","fail failed"],"schema_check":"passed","environment_verified":false,"kit_sha256":"%s","profiles":["local","corporate","cloud"],"trial_id":"%s"}`, kit, strings.Repeat("b", 40)))
	if _, err := s.RecordSite(kit, "corporate", "approve", raw, false, true); err == nil {
		t.Fatal("missing owner")
	}
	if _, err := s.RecordSite(kit, "corporate", "approve", raw, true, false); err == nil {
		t.Fatal("private summary")
	}
	var wg sync.WaitGroup
	results := make(chan string, 2)
	for _, site := range []string{"corporate", "cloud"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.RecordSite(kit, site, "approve", raw, true, true); err == nil {
				results <- site
			}
		}()
	}
	wg.Wait()
	close(results)
	if len(results) != 1 {
		t.Fatalf("approved %d sites with one summary", len(results))
	}
	winner := <-results
	if _, err := s.RecordSite(kit, winner, "reject", raw, true, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordSite(kit, winner, "approve", raw, true, true); err == nil {
		t.Fatal("replayed withdrawn trial")
	}
	path := filepath.Join(s.Root, "knowledge/site-reviews.jsonl")
	good, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, broken := range [][]byte{
		append(bytes.Clone(good), good...),
		bytes.Replace(good, []byte(`"site":`), []byte(`"site":"cloud","site":`), 1),
		bytes.Replace(good, []byte(`"executor":`), []byte(`"executor":"local","executor":`), 1),
		bytes.Replace(good, []byte(`"environment_verified":false`), []byte(`"environment_verified":null`), 1),
	} {
		if err := os.WriteFile(path, broken, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SiteReviews(); err == nil {
			t.Fatal("accepted damaged history")
		}
		if _, err := s.RecordSite(kit, winner, "reject", raw, true, true); err == nil {
			t.Fatal("overwrote broken history")
		}
	}
}
