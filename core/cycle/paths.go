package cycle

import (
	"path"
	"slices"
	"strings"
)

// Classify only named path families. A normal source file may still have
// security implications and must pass the project's checks and review.
func classifyPath(file string, add func(string)) {
	name := strings.ToLower(path.Clean(strings.ReplaceAll(file, "\\", "/")))
	base := path.Base(name)
	if base == ".env" || strings.HasPrefix(base, ".env.") || strings.HasSuffix(base, ".pem") ||
		strings.HasSuffix(base, ".key") || base == "id_rsa" || base == "id_ed25519" || base == ".npmrc" {
		add("secrets")
	}
	switch base {
	case "rights.json", "model-policy.json", "execution-policy.json", "aipdlc-extensions.json", "task-sources.json", "codeowners", "sudoers":
		add("security")
	case ".gitlab-ci.yml", "jenkinsfile":
		add("production")
	}
	if strings.Contains("/"+name, "/.github/workflows/") || strings.Contains("/"+name, "/.github/actions/") {
		add("production")
	}
	for _, part := range strings.Split(name, "/") {
		switch part {
		case "secrets", ".ssh", "credentials":
			add("secrets")
		case "auth", "security", "authorization", "rbac":
			add("security")
		case "prod", "production":
			add("production")
		}
	}
}

func outputLabels(r Request) []string {
	var labels []string
	add := func(kind string) {
		if !slices.Contains(labels, kind) {
			labels = append(labels, kind)
		}
	}
	for _, file := range r.Task.Artifacts {
		classifyPath(file, add)
	}
	if r.Delivery != nil {
		for _, file := range r.Delivery.Files {
			classifyPath(file.Path, add)
		}
	}
	return labels
}
