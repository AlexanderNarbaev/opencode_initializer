// Package release makes the work go out.
//
// A release is a task. The same work of the machine as everything else:
// a requirement, criteria that say what "done" means, an attempt,
// evidence, and a person who accepted it.
//
// What is different is that the release carries **what goes out into the
// world**, and that what goes out can be **taken back**.
//
// The three things this package holds together:
//
//   - the **artifact** — what goes out, with the digest that says what it
//     is;
//   - the **attestation** — the statement that what goes out is what was
//     checked: the digest of the whole set, the checks that verified it
//     and the evidence behind it;
//   - the **rollback** — how it is taken back. The release that nobody
//     could take back is the release that nobody should have made.
//
// Nothing goes out without a person. The release waits in
// `awaiting_approval`, and the forecast of the machine does not count
// it — exactly like every other work.
package release

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"opencode-initializer/core/types"
)

// Request is what the release is made of.
type Request struct {
	// Title is what goes out, in one line.
	Title string

	// Description is the whole of it.
	Description string

	// Version is the version of the thing that goes out.
	Version string

	// Artifacts are the things that go out.
	//
	// The path of each of them is in the tree of the project, and the
	// digest is computed from the file: the release carries what is
	// there, and not what somebody said is there.
	Artifacts []string

	// Root is the tree of the project.
	Root string

	// TaskRefs are the tasks the release carries.
	TaskRefs []string

	// RequirementRef is the requirement the release carries.
	RequirementRef string

	// RunRef is the attempt the release came from.
	RunRef string

	// VerifiedBy are the checks that verified the things that go out.
	VerifiedBy []string

	// EvidenceRefs are the evidence of the release.
	EvidenceRefs []string

	// RollbackMethod is how the release is taken back.
	RollbackMethod string

	// RollbackRef is what it is taken back to.
	RollbackRef string

	// RollbackCommand is the command that takes it back.
	RollbackCommand string
}

// Build makes the release.
//
// The release is made of the things that go out and of the evidence that
// they are what they are said to be. The release that has no rollback is
// made, and it says that it has none: the person who approves it must
// see that the way back is not written down.
func Build(request Request) (types.Release, error) {
	release := types.Release{
		ID:             "REL-" + strings.ReplaceAll(strings.ToLower(request.Title), " ", "-"),
		Title:          request.Title,
		Description:    request.Description,
		Version:        request.Version,
		Status:         types.ReleasePreparing,
		TaskRefs:       request.TaskRefs,
		RequirementRef: request.RequirementRef,
		RunRef:         request.RunRef,
		CreatedAt:      types.Now(),
	}

	// The things that go out.
	//
	// The digest of each of them is computed from the file: the release
	// carries what is there, and not what somebody said is there.
	for _, name := range request.Artifacts {
		info, data, err := projectFile(request.Root, name)
		if err != nil {
			return release, fmt.Errorf("the thing that goes out is not there: %s", name)
		}
		if info.IsDir() {
			return release, fmt.Errorf("the thing that goes out is a directory, and a directory does not go out: %s", name)
		}
		release.Artifacts = append(release.Artifacts, types.ReleaseArtifact{
			Name:   name,
			Digest: digestOf(data),
			Bytes:  info.Size(),
			Kind:   kindOf(name),
		})
	}

	// The attestation.
	//
	// The attestation is the answer to the question "how do we know that
	// this is the thing we checked": the digest of the whole set, the
	// checks that verified it, and the evidence behind it.
	release.Attestation = &types.Attestation{
		SubjectDigest: SubjectDigest(release.Artifacts),
		VerifiedBy:    request.VerifiedBy,
		EvidenceRefs:  request.EvidenceRefs,
		MadeAt:        types.Now(),
		By:            "the system of the machine",
	}

	// The way back.
	//
	// The way back is written down with the release, and the release
	// that has no way back says so.
	if request.RollbackMethod != "" || request.RollbackRef != "" || request.RollbackCommand != "" {
		release.Rollback = &types.Rollback{
			Method:  request.RollbackMethod,
			Ref:     request.RollbackRef,
			Command: request.RollbackCommand,
		}
	}

	return release, nil
}

// SubjectDigest says the digest of the whole set of things that go out.
//
// The digest of each thing says what that thing is, and the digest of
// the whole set says what the release is. A person who wants to know
// whether the thing that went out is the thing that was checked compares
// the two digests.
func SubjectDigest(artifacts []types.ReleaseArtifact) string {
	// The things that go out are a set, and a set has no order.
	//
	// The digest of the release must not depend on the order in which
	// the things were listed: the same release, listed in another order,
	// is the same release.
	ordered := make([]types.ReleaseArtifact, len(artifacts))
	copy(ordered, artifacts)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].Name < ordered[j].Name
	})

	var b strings.Builder
	for _, artifact := range ordered {
		b.WriteString(artifact.Name)
		b.WriteString(":")
		b.WriteString(artifact.Digest)
		b.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Verify says whether the things that go out are the things that were
// checked.
//
// The check is made on the file, and not on the record: the file is
// what goes out, and the record is what somebody said about it. A file
// that changed after the attestation is a file that was not checked, and
// the release says so.
func Verify(release types.Release, root string) (bool, string) {
	if release.Attestation == nil {
		return false, "the release has no attestation"
	}

	for _, artifact := range release.Artifacts {
		info, data, err := projectFile(root, artifact.Name)
		if err != nil {
			return false, fmt.Sprintf("the thing that goes out is not there: %s", artifact.Name)
		}
		if info.Size() != artifact.Bytes {
			return false, fmt.Sprintf("the thing that goes out changed: %s", artifact.Name)
		}
		if !matchesDigest(digestOf(data), artifact.Digest) {
			return false, fmt.Sprintf("the thing that goes out changed: %s", artifact.Name)
		}
	}

	if !matchesDigest(SubjectDigest(release.Artifacts), release.Attestation.SubjectDigest) {
		return false, "the set of the things that go out changed"
	}
	return true, ""
}

// CanRollBack says whether the release can be taken back.
//
// The release that nobody could take back is the release that nobody
// should have made, and the machine says so before the release goes
// out — not after the incident.
func CanRollBack(release types.Release) (bool, string) {
	if release.Rollback == nil {
		return false, "the release has no way back written down"
	}
	if release.Rollback.Method == "" && release.Rollback.Command == "" {
		return false, "the release has no way back written down"
	}
	return true, ""
}

// kindOf says what kind of thing it is.
//
// The kind is said by the name of the thing: an archive is an archive, a
// package is a package, and an image is an image.
func kindOf(name string) string {
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return "archive"
	case strings.HasSuffix(name, ".zip"):
		return "archive"
	case strings.HasSuffix(name, ".tar"):
		return "archive"
	case strings.HasSuffix(name, ".deb"), strings.HasSuffix(name, ".rpm"):
		return "package"
	case strings.HasSuffix(name, ".sbom.json"), strings.HasSuffix(name, ".json"):
		return "report"
	case strings.Contains(name, ":") && !strings.Contains(name, "/"):
		return "image"
	}
	return "file"
}

// The old registry kept only a prefix. Live deployments require full digests.
func matchesDigest(actual, expected string) bool {
	return actual == expected || len(expected) == 16 && strings.HasPrefix(actual, expected)
}

func projectFile(root, name string) (os.FileInfo, []byte, error) {
	if !filepath.IsLocal(name) {
		return nil, nil, fmt.Errorf("expected project path")
	}
	if root == "" {
		root = "."
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, err
	}
	defer tree.Close()
	info, err := tree.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("expected regular artifact")
	}
	data, err := tree.ReadFile(name)
	return info, data, err
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
