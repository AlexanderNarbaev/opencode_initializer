package executor

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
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

// Deliver computes a deterministic, content-bound manifest. No project Git
// hooks, filters or diff drivers are ever run in the host environment.
func Deliver(workspace, root string, deliver bool) (Delivery, error) {
	return deliverTree(workspace, root, deliver, "")
}

// DeliverVerified refuses to apply changes that differ from the reviewed set.
func DeliverVerified(workspace, root, expected string) (Delivery, error) {
	if workspace == "" || expected == "" {
		return Delivery{}, errors.New("delivery requires the verified workspace and digest")
	}
	return deliverTree(workspace, root, true, expected)
}

type fileState struct {
	info   os.FileInfo
	digest string
}

func (f fileState) signature() string {
	if f.info == nil {
		return "absent"
	}
	return fmt.Sprintf("%04o:%s", f.info.Mode().Perm(), f.digest)
}

func deliverTree(workspace, root string, apply bool, expected string) (Delivery, error) {
	d := Delivery{Workspace: workspace}
	if workspace == "" {
		return d, nil
	}
	src, err := openTree(workspace)
	if err != nil {
		return d, err
	}
	defer src.Close()
	dst, err := openTree(root)
	if err != nil {
		return d, err
	}
	defer dst.Close()
	if _, err := src.Lstat(".aipdlc-pending"); !os.IsNotExist(err) {
		return d, errors.New("an incomplete or unsuccessful attempt cannot be delivered")
	}
	after, err := filesIn(src, true)
	if err != nil {
		return d, err
	}
	before, err := filesIn(dst, false)
	if err != nil {
		return d, err
	}
	var paths []string
	for name, f := range after {
		if before[name].signature() != f.signature() {
			paths = append(paths, name)
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			paths = append(paths, name)
		}
	}
	sort.Strings(paths)
	var diff strings.Builder
	for _, name := range paths {
		if err := validateTarget(dst, name); err != nil {
			return d, err
		}
		prev, next := before[name], after[name]
		item := DeliveryFile{Path: name, Digest: next.digest, Changed: "changed"}
		if next.info == nil {
			item.Changed = "removed"
		} else {
			item.Bytes = next.info.Size()
			if prev.info == nil {
				item.Changed = "added"
			}
		}
		d.Files = append(d.Files, item)
		fmt.Fprintf(&diff, "%s %q %s -> %s\n", item.Changed, name, prev.signature(), next.signature())
	}
	d.Diff = diff.String()
	d.DiffDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(d.Diff)))
	if expected != "" && expected != d.DiffDigest {
		return d, errors.New("the reviewed change has been modified")
	}
	if !apply || len(paths) == 0 {
		return d, nil
	}
	if info, err := src.Lstat(".aipdlc-base"); err == nil {
		if !info.Mode().IsRegular() || info.Size() != 64 {
			return d, errors.New("invalid input fingerprint")
		}
		raw, err := src.ReadFile(".aipdlc-base")
		if err != nil || string(raw) != fingerprint(before) {
			return d, errors.New("the project changed during execution")
		}
	} else if !os.IsNotExist(err) {
		return d, err
	}
	for _, name := range paths {
		if err := replaceFile(src, dst, name, after[name]); err != nil {
			return d, err
		}
	}
	return d, nil
}

func fingerprint(files map[string]fileState) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%q %s\n", name, files[name].signature())
	}
	return hex.EncodeToString(h.Sum(nil))
}

func filesIn(tree *os.Root, strict bool) (map[string]fileState, error) {
	files := make(map[string]fileState)
	err := fs.WalkDir(tree.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skip(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			if strict {
				return fmt.Errorf("unsupported delivery file: %q", name)
			}
			return nil
		}
		digest, err := hashFile(tree, name, info)
		if err != nil {
			return err
		}
		files[name] = fileState{info, digest}
		return nil
	})
	return files, err
}

func hashFile(tree *os.Root, name string, info os.FileInfo) (string, error) {
	f, err := tree.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(info, current) {
		return "", errors.New("file changed during inspection")
	}
	h := sha256.New()
	if _, err := io.CopyN(h, f, info.Size()); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Reject links at every component, including links to protected paths inside
// the project. Preflight all targets before the first write.
func validateTarget(dst *os.Root, name string) error {
	path := "."
	for _, part := range strings.Split(name, "/") {
		path = filepath.Join(path, part)
		info, err := dst.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if (path != name && !info.IsDir()) || (path == name && !info.Mode().IsRegular()) {
			return fmt.Errorf("unsafe delivery target: %q", path)
		}
	}
	return nil
}

// Stage each replacement under a fresh name, check its digest and rename.
// Writing in place would follow hard links to unrelated files.
func replaceFile(src, dst *os.Root, name string, file fileState) error {
	if err := validateTarget(dst, name); err != nil {
		return err
	}
	if file.info == nil {
		return dst.Remove(name)
	}
	parent := filepath.Dir(name)
	if err := dst.MkdirAll(parent, 0755); err != nil {
		return err
	}
	temp := filepath.Join(parent, ".aipdlc-"+rand.Text())
	if err := copyRegular(src, dst, name, temp, file.info); err != nil {
		return err
	}
	defer dst.Remove(temp)
	info, err := dst.Lstat(temp)
	if err != nil {
		return err
	}
	sum, err := hashFile(dst, temp, info)
	if err != nil || sum != file.digest {
		return fmt.Errorf("file changed during delivery: %q", name)
	}
	return dst.Rename(temp, name)
}
