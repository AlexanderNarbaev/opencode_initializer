package cycle

import (
	"opencode-initializer/core/executor"
	"opencode-initializer/core/types"
	"slices"
	"testing"
)

func TestAuthorizeChecksDeclaredAndDeliveredPaths(t *testing.T) {
	for _, path := range []string{"secrets/key", ".env.production", ".github/workflows/release.yml", "src/data/rights.json", "nested/id_ed25519", "infra/prod/main.tf", "api/auth/session.go"} {
		req := Request{Task: types.Task{ID: "T-1", Title: "write report", Labels: []string{"docs"}, Artifacts: []string{"readme.txt"}}}
		if !Authorize(req).Allowed {
			t.Fatal("ordinary work blocked")
		}
		req.Delivery = &executor.Delivery{Files: []executor.DeliveryFile{{Path: "readme.txt"}, {Path: path}}}
		d := Authorize(req)
		if d.Allowed || d.Risk < 70 || !d.ApprovalNeeded {
			t.Fatalf("%s: unexpected decision %+v", path, d)
		}
		req.Delivery = nil
		req.Task.Artifacts = append(req.Task.Artifacts, path)
		if Authorize(req).Allowed {
			t.Fatalf("declared sensitive output allowed: %s", path)
		}
	}
}

func TestAllOutputRisksSurviveClassification(t *testing.T) {
	got := outputLabels(Request{Task: types.Task{Artifacts: []string{"prod/secrets/auth/rights.json"}}})
	for _, key := range []string{"production", "security", "secrets"} {
		if !slices.Contains(got, key) {
			t.Fatalf("missing %s in %v", key, got)
		}
	}
}
