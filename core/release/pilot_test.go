package release

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPilotRejectsDifferentBuildAndEscapedPath(t *testing.T) {
	root := treeOf(t)
	r, err := Build(Request{Root: root, Title: "test", Artifacts: []string{"the-sbom.json"}})
	if err != nil {
		t.Fatal(err)
	}
	a := r.Artifacts[0]
	if len(a.Digest) != 64 {
		t.Fatal("pilot needs the full SHA-256 digest")
	}
	if err := os.WriteFile(filepath.Join(root, a.Name), []byte(`{"sbom":null}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Snapshot(root, a); err == nil {
		t.Fatal("accepted another build")
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "foreign"), []byte(`{"sbom":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	a.Name = "outside/foreign"
	if _, err := Snapshot(root, a); err == nil {
		t.Fatal("accepted an external file")
	}
}
