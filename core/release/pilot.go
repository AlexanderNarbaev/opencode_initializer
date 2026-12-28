package release

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"opencode-initializer/core/types"
)

const Pilot = "docker-pilot"
const Approved = "approved"

// The standard Alpine BusyBox build omits httpd. This fixed handler serves
// one file on loopback only. No request value is ever used as code or a path.
const staticServer = `exec nc -lk -p 8080 -s 127.0.0.1 -e /bin/sh -ec '
read -r request
while read -r line && [ "${#line}" -gt 1 ]; do :; done
if [ -f /site/index.html ]; then
  printf "HTTP/1.0 200 OK\r\nContent-Length: %d\r\n\r\n" "$(wc -c </site/index.html)"
  cat /site/index.html
else
  printf "HTTP/1.0 503 Unavailable\r\nContent-Length: 0\r\n\r\n"
fi'`

// Snapshot reads exactly the bytes to send. A later edit to the tree cannot
// change the contents in transit. The pilot only serves small static files.
func Snapshot(root string, a types.ReleaseArtifact) ([]byte, error) {
	if a.Bytes <= 0 || a.Bytes > 4<<20 {
		return nil, fmt.Errorf("pilot requires a nonempty artifact up to 4 MiB")
	}
	_, data, err := projectFile(root, a.Name)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != a.Bytes || digestOf(data) != a.Digest {
		return nil, fmt.Errorf("artifact differs from approved build")
	}
	return data, nil
}

// BuildRef is the identity checked on every live observation.
type BuildRef struct {
	ID       string                `json:"release_ref"`
	Version  string                `json:"release_version"`
	Task     string                `json:"task_ref"`
	Run      string                `json:"run_ref"`
	Approval string                `json:"approval_ref"`
	Artifact types.ReleaseArtifact `json:"artifact"`
}

type Deployment struct {
	ID           string   `json:"id"`
	Scope        string   `json:"scope"`
	Target       string   `json:"target"`
	Project      string   `json:"project"`
	Candidate    BuildRef `json:"candidate"`
	Previous     BuildRef `json:"previous"`
	DeployedAt   string   `json:"deployed_at"`
	RolledBackAt string   `json:"rolled_back_at,omitempty"`
	RolledBackBy string   `json:"rolled_back_by,omitempty"`
}

func (d Deployment) Active() BuildRef {
	if d.RolledBackAt != "" {
		return d.Previous
	}
	return d.Candidate
}

func Project(root string) string { return digestOf([]byte(root)) }

var dockerID = regexp.MustCompile("^[0-9a-f]{64}$")

// Use only the local socket. No user command, repository mount or external
// address enters the container. Never resolve a registry-supplied Docker name.
func docker(stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args = append([]string{"--host", "unix:///var/run/docker.sock"}, args...)
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdin = bytes.NewReader(stdin)
	return cmd.Output()
}

func (d Deployment) owned() error {
	if !dockerID.MatchString(d.ID) || !dockerID.MatchString(d.Project) || d.Target != Pilot {
		return fmt.Errorf("invalid pilot target")
	}
	out, err := docker(nil, "inspect", "--type", "container", "--format",
		`{{.Id}} {{.State.Running}} {{.HostConfig.NetworkMode}} {{index .Config.Labels "aipdlc.pilot"}}`, d.ID)
	if err != nil || strings.TrimSpace(string(out)) != d.ID+" true none "+d.Project {
		return fmt.Errorf("missing, stopped or foreign pilot container")
	}
	return nil
}

// Place first verifies the fallback over HTTP, then activates the candidate.
// Both files remain in a private tmpfs, independent of the checkout.
func (d *Deployment) Place(previous, candidate []byte) error {
	out, err := docker(nil, "run", "--pull=never", "--rm", "-d", "--network", "none", "--read-only",
		"--user", "65534:65534", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--pids-limit", "32", "--memory", "64m", "--tmpfs", "/site:rw,noexec,nosuid,nodev,size=16m,mode=0700,uid=65534,gid=65534",
		"--label", "aipdlc.pilot="+d.Project, "--entrypoint", "/bin/busybox", "alpine:3", "sh", "-ec", staticServer)
	if err != nil {
		return fmt.Errorf("could not start local alpine:3 pilot: %w", err)
	}
	d.ID = strings.TrimSpace(string(out))
	if err = d.owned(); err != nil {
		return err
	}
	for _, slot := range []struct {
		name  string
		data  []byte
		build BuildRef
	}{
		{"previous", previous, d.Previous}, {"candidate", candidate, d.Candidate},
	} {
		if _, err = docker(slot.data, "exec", "-i", d.ID, "sh", "-ec", `cat > "/site/$1"`, "pilot", slot.name); err != nil {
			return fmt.Errorf("upload failed: %w", err)
		}
		if err = d.activate(slot.name, slot.build); err != nil {
			return err
		}
	}
	d.DeployedAt = types.Now()
	return nil
}

func (d Deployment) activate(name string, build BuildRef) error {
	if _, err := docker(nil, "exec", d.ID, "sh", "-ec", `cd /site && ln -sf "$1" next && mv -f next index.html`, "pilot", name); err != nil {
		return err
	}
	healthy, err := d.probe(name, build)
	if err != nil {
		return err
	}
	if !healthy {
		return fmt.Errorf("activated artifact is not served")
	}
	return nil
}

func (d Deployment) Probe() (bool, error) {
	if err := d.owned(); err != nil {
		return false, err
	}
	slot := "candidate"
	if d.RolledBackAt != "" {
		slot = "previous"
	}
	return d.probe(slot, d.Active())
}

// Distinguish an unavailable HTTP service from an unrelated build or an
// unreachable Docker engine. Only a known build can produce an alarm.
func (d Deployment) probe(slot string, build BuildRef) (bool, error) {
	sha, err := docker(nil, "exec", d.ID, "sha256sum", "/site/"+slot)
	if err != nil || !strings.HasPrefix(string(sha), build.Artifact.Digest+" ") {
		return false, fmt.Errorf("running file differs from approved build")
	}
	body, err := docker(nil, "exec", d.ID, "sh", "-ec", `wget -T 2 -qO- http://127.0.0.1:8080/index.html || exit 42`)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 42 {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if digestOf(body) != build.Artifact.Digest {
		return false, fmt.Errorf("HTTP response differs from approved build")
	}
	return true, nil
}

func (d *Deployment) Rollback(by string) error {
	if err := d.owned(); err != nil {
		return err
	}
	sha, err := docker(nil, "exec", d.ID, "sha256sum", "/site/previous")
	if err != nil || !strings.HasPrefix(string(sha), d.Previous.Artifact.Digest+" ") {
		return fmt.Errorf("rollback bytes no longer match the approved build")
	}
	if err := d.activate("previous", d.Previous); err != nil {
		return err
	}
	d.RolledBackAt = types.Now()
	d.RolledBackBy = by
	return nil
}

// Discard is used only to unwind a failed creation in this process.
func (d Deployment) Discard() error {
	if err := d.owned(); err != nil {
		return err
	}
	_, err := docker(nil, "rm", "-f", d.ID)
	return err
}
