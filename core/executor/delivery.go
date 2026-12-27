package executor

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Delivery is what came out of the work into the tree of the project.
//
// The delivery is the answer of the question "what did the attempt
// change". It is a list of the files that the attempt touched, the
// digest of each of them, and the change itself — the diff, which is the
// evidence of the work.
//
// The delivery is written down before the files are copied back: the
// person of the machine must be able to see what was going to change
// before it changes.
type Delivery struct {
	// Files are the files that the work touched, with the digest of
	// what is in them.
	Files []DeliveryFile

	// Diff is the change the work made.
	Diff string

	// DiffDigest is the digest of the change.
	DiffDigest string

	// Workspace is the place the work happened in.
	Workspace string
}

// DeliveryFile is one file of the delivery.
type DeliveryFile struct {
	// Path is the path of the file, relative to the tree of the project.
	Path string

	// Digest is the digest of the content of the file.
	Digest string

	// Bytes is the size of the file.
	Bytes int64

	// Changed says whether the file is new, changed or removed.
	Changed string
}

// Deliver brings the work of the attempt back into the tree of the
// project.
//
// The tree of the project was not touched by the attempt, and the work
// that the checks proved comes back into it here — and only here.
//
// The old way of this was that the agent worked in the tree of the
// project directly: the work of a failed attempt was left in the tree of
// the person, and the person did not know which of the files were his.
//
// The delivery is made of the files that changed, and the change itself
// is the evidence: the diff says what the attempt did, and the digest of
// the diff says that the change that the person reads is the change that
// happened.
func Deliver(workspace, root string, deliver bool) (Delivery, error) {
	delivery := Delivery{Workspace: workspace}
	if workspace == "" {
		return delivery, nil
	}

	changes, err := changedFiles(workspace, root)
	if err != nil {
		return delivery, err
	}

	for _, change := range changes {
		full := filepath.Join(workspace, change)
		info, err := os.Stat(full)
		if err != nil {
			// The file is gone in the workspace: the work removed it.
			delivery.Files = append(delivery.Files, DeliveryFile{
				Path:    change,
				Changed: "removed",
			})
			continue
		}
		delivery.Files = append(delivery.Files, DeliveryFile{
			Path:    change,
			Digest:  digestOf(full),
			Bytes:   info.Size(),
			Changed: kindOf(change, root),
		})
	}

	// The change itself is the evidence of the work.
	diff, err := diffOf(workspace, root)
	if err != nil {
		return delivery, err
	}
	delivery.Diff = diff
	delivery.DiffDigest = digestOfText(diff)

	// The files are copied back into the tree of the project.
	//
	// The copy happens after the diff is written down: the person of the
	// machine can see what the work did before the work is in the tree.
	if deliver {
		if err := copyBack(workspace, root, changes); err != nil {
			return delivery, err
		}
	}
	return delivery, nil
}

// changedFiles says which files the work touched.
//
// The files are compared by their content and not by their time: a file
// that the work copied without changing it is not a change, and the
// delivery of it would be noise.
func changedFiles(workspace, root string) ([]string, error) {
	seen := map[string]bool{}
	var out []string

	// The files that are in the workspace and are not in the tree.
	err := filepath.Walk(workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		relative, err := filepath.Rel(workspace, path)
		if err != nil || relative == "." {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if skip(relative) {
			return nil
		}
		original := filepath.Join(root, relative)
		if sameContent(path, original) {
			return nil
		}
		if !seen[relative] {
			seen[relative] = true
			out = append(out, relative)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// The files that are in the tree and are not in the workspace: the
	// work removed them.
	tree, err := treeFiles(root)
	if err != nil {
		return nil, err
	}
	for _, relative := range tree {
		if _, err := os.Stat(filepath.Join(workspace, relative)); err == nil {
			continue
		}
		if skip(relative) {
			continue
		}
		if !seen[relative] {
			seen[relative] = true
			out = append(out, relative)
		}
	}

	sort.Strings(out)
	return out, nil
}

// treeFiles says the files of the tree of the project.
func treeFiles(root string) ([]string, error) {
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || relative == "." {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if skip(relative) {
			return nil
		}
		out = append(out, relative)
		return nil
	})
	return out, err
}

// sameContent says whether the two files hold the same thing.
//
// The comparison is by the digest and not by the time of the file: a
// file that was copied without a change is not a change.
func sameContent(a, b string) bool {
	infoA, err := os.Stat(a)
	if err != nil {
		return false
	}
	infoB, err := os.Stat(b)
	if err != nil {
		return false
	}
	if infoA.Size() != infoB.Size() {
		return false
	}
	return digestOf(a) == digestOf(b)
}

// kindOf says what happened to the file.
func kindOf(relative, root string) string {
	if _, err := os.Stat(filepath.Join(root, relative)); err != nil {
		return "added"
	}
	return "changed"
}

// copyBack brings the files of the work back into the tree of the
// project.
//
// The files that the work removed are removed here too, and the files
// that the work added are added. The tree of the project is the result
// of the work — after the checks have said that the work is good.
func copyBack(workspace, root string, changes []string) error {
	for _, relative := range changes {
		source := filepath.Join(workspace, relative)
		target := filepath.Join(root, relative)

		info, err := os.Stat(source)
		if err != nil {
			// The file is gone in the workspace: the work removed it.
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		if info.IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return err
		}
	}
	return nil
}

// diffOf says the change the work made.
//
// The change is said by the tool of the machine itself — git, when the
// tree is a git tree — and by the comparison of the files, when it is
// not. The change is the evidence of the work, and it must be the
// change and not a story about the change.
func diffOf(workspace, root string) (string, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		out, err := exec.Command("git", "-C", workspace, "diff", "--no-color", "HEAD").CombinedOutput()
		if err == nil {
			return string(out), nil
		}
	}

	// The tree is not a git tree: the change is said by the comparison
	// of the files themselves.
	var b strings.Builder
	changes, err := changedFiles(workspace, root)
	if err != nil {
		return "", err
	}
	for _, relative := range changes {
		source := filepath.Join(workspace, relative)
		if _, err := os.Stat(source); err != nil {
			b.WriteString("- " + relative + "\n")
			continue
		}
		data, err := os.ReadFile(source)
		if err != nil {
			continue
		}
		b.WriteString("+ " + relative + " (" + fmt.Sprintf("%d", len(data)) + " bytes)\n")
	}
	return b.String(), nil
}

// digestOf says the digest of a file.
func digestOf(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return digestOfText(string(data))
}

// digestOfText says the digest of a text.
func digestOfText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}
