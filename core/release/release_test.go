package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"opencode-initializer/core/types"
)

// The tree of the test with the things that go out.
func treeOf(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "the-image.tar.gz"),
		[]byte("the content of the thing that goes out"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "the-sbom.json"),
		[]byte("{\"sbom\":true}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The release carries what goes out.
//
// The digest of each thing says what it is, and the release says that
// the things that go out are the things that were checked.
func TestTheReleaseCarriesWhatGoesOut(t *testing.T) {
	root := treeOf(t)

	release, err := Build(Request{
		Title:     "The release of the week",
		Version:   "1.2.3",
		Artifacts: []string{"the-image.tar.gz", "the-sbom.json"},
		Root:      root,
	})
	if err != nil {
		t.Fatalf("the release cannot be made: %v", err)
	}

	if len(release.Artifacts) != 2 {
		t.Fatalf("the release must carry the two things, got %d", len(release.Artifacts))
	}
	for _, artifact := range release.Artifacts {
		if artifact.Digest == "" {
			t.Fatalf("the thing %s must have a digest", artifact.Name)
		}
	}
	if release.Artifacts[0].Kind != "archive" {
		t.Fatalf("the kind of the thing must be said, got %q", release.Artifacts[0].Kind)
	}
	if release.Artifacts[1].Kind != "report" {
		t.Fatalf("the kind of the thing must be said, got %q", release.Artifacts[1].Kind)
	}
}

// The attestation says that what goes out is what was checked.
//
// The attestation is the answer to the question "how do we know that
// this is the thing we checked": the digest of the whole set, the checks
// that verified it, and the evidence behind it.
func TestTheAttestationSaysThatWhatGoesOutIsWhatWasChecked(t *testing.T) {
	root := treeOf(t)

	release, err := Build(Request{
		Title:        "The release of the week",
		Artifacts:    []string{"the-image.tar.gz"},
		Root:         root,
		VerifiedBy:   []string{"scripts/check-image-pins.sh"},
		EvidenceRefs: []string{"EV-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if release.Attestation == nil {
		t.Fatal("the release must have an attestation")
	}
	if release.Attestation.SubjectDigest == "" {
		t.Fatal("the attestation must have the digest of the whole set")
	}
	if len(release.Attestation.VerifiedBy) != 1 {
		t.Fatalf("the attestation must name the checks, got %v", release.Attestation.VerifiedBy)
	}
	if len(release.Attestation.EvidenceRefs) != 1 {
		t.Fatalf("the attestation must name the evidence, got %v", release.Attestation.EvidenceRefs)
	}
}

// The thing that changed after the attestation is not the thing that was
// checked.
//
// The check is made on the file, and not on the record: the file is what
// goes out.
func TestTheThingThatChangedIsNotTheThingThatWasChecked(t *testing.T) {
	root := treeOf(t)

	release, err := Build(Request{
		Title:     "The release of the week",
		Artifacts: []string{"the-image.tar.gz"},
		Root:      root,
	})
	if err != nil {
		t.Fatal(err)
	}

	ok, reason := Verify(release, root)
	if !ok {
		t.Fatalf("the release must verify, got %q", reason)
	}

	// The thing changed after the attestation.
	if err := os.WriteFile(filepath.Join(root, "the-image.tar.gz"),
		[]byte("something else entirely"), 0o644); err != nil {
		t.Fatal(err)
	}

	ok, reason = Verify(release, root)
	if ok {
		t.Fatal("the release must not verify after the thing changed")
	}
	if !strings.Contains(reason, "changed") {
		t.Fatalf("the reason must say that the thing changed, got %q", reason)
	}
}

// The release that nobody could take back is the release that nobody
// should have made.
//
// The machine says it before the release goes out — not after the
// incident.
func TestTheReleaseThatNobodyCouldTakeBackIsRefused(t *testing.T) {
	root := treeOf(t)

	release, err := Build(Request{
		Title:     "The release of the week",
		Artifacts: []string{"the-image.tar.gz"},
		Root:      root,
	})
	if err != nil {
		t.Fatal(err)
	}

	ok, reason := CanRollBack(release)
	if ok {
		t.Fatal("the release with no way back must be refused")
	}
	if !strings.Contains(reason, "no way back") {
		t.Fatalf("the reason must say that there is no way back, got %q", reason)
	}

	// The release with a way back is good.
	release.Rollback = &types.Rollback{Method: "previous-version", Ref: "1.2.2"}
	ok, reason = CanRollBack(release)
	if !ok {
		t.Fatalf("the release with a way back must be good, got %q", reason)
	}
}

// The thing that is not there does not go out.
//
// The release carries what is there, and not what somebody said is
// there.
func TestTheThingThatIsNotThereDoesNotGoOut(t *testing.T) {
	root := treeOf(t)

	_, err := Build(Request{
		Title:     "The release of the week",
		Artifacts: []string{"the-image.tar.gz", "the-nothing.tar.gz"},
		Root:      root,
	})
	if err == nil {
		t.Fatal("the release of a thing that is not there must be refused")
	}
	if !strings.Contains(err.Error(), "not there") {
		t.Fatalf("the reason must say that the thing is not there, got %v", err)
	}
}

// The release waits for a person.
//
// Nothing goes out without a person, and the forecast of the machine
// does not count the release that waits — exactly like every other work.
func TestTheReleaseWaitsForAPerson(t *testing.T) {
	root := treeOf(t)

	release, err := Build(Request{
		Title:     "The release of the week",
		Artifacts: []string{"the-image.tar.gz"},
		Root:      root,
	})
	if err != nil {
		t.Fatal(err)
	}

	if release.Status != types.ReleasePreparing {
		t.Fatalf("the release must be preparing, got %q", release.Status)
	}
	if release.ApprovalRef != "" {
		t.Fatal("the release must not carry an approval before it is given")
	}
}

// The digest of the whole set says what the release is.
//
// The digest of each thing says what that thing is, and the digest of
// the whole set says what the release is.
func TestTheDigestOfTheWholeSetSaysWhatTheReleaseIs(t *testing.T) {
	first := SubjectDigest([]types.ReleaseArtifact{
		{Name: "a", Digest: "1111"},
		{Name: "b", Digest: "2222"},
	})
	second := SubjectDigest([]types.ReleaseArtifact{
		{Name: "b", Digest: "2222"},
		{Name: "a", Digest: "1111"},
	})
	if first != second {
		t.Fatal("the order of the things must not change what the release is")
	}

	other := SubjectDigest([]types.ReleaseArtifact{
		{Name: "a", Digest: "1111"},
		{Name: "b", Digest: "3333"},
	})
	if first == other {
		t.Fatal("the change of a thing must change what the release is")
	}
}
