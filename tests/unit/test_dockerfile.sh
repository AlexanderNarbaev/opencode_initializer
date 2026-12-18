#!/usr/bin/env bash
# test_dockerfile.sh — the image of the project is the image it claims to be.
#
# The image was not checked at all, and it carried three defects that
# only showed themselves when the image was started:
#
#   - the entry point asked for the command of the first line of the
#     agent, and the agent of the second line refused to start;
#   - the agent of the image came from the registry of npm, and the
#     registry of npm carries the first line of the agent only;
#   - the base of the image and the packages of the image were named by
#     a moving name, so two builds of the image were two images.
#
# The checks below read the file of the image. They are cheap and they
# fail the moment the image is changed in a way that breaks it.
set -uo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
DOCKERFILE="$PROJECT_ROOT/Dockerfile"

pass=0
fail=0

ok() { pass=$((pass + 1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
no() { fail=$((fail + 1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }

if [ ! -f "$DOCKERFILE" ]; then
  printf '  \033[31m✗\033[0m the file of the image is not there\n'
  exit 1
fi

# The command that serves the API and the web of the second line.
#
# The command of the first line was "web", and the image of the second
# line refused to start with it.
if grep -qE 'ENTRYPOINT \["opencode", "serve"' "$DOCKERFILE"; then
  ok "the image starts the server of the agent of the second line"
else
  no "the image does not start the server of the agent of the second line"
fi

if grep -qE 'ENTRYPOINT \["opencode", "web"' "$DOCKERFILE"; then
  no "the image still asks for the command of the first line"
else
  ok "the image does not ask for the command of the first line"
fi

# The agent of the second line is not in the registry of npm.
#
# The registry of npm stops at the first line of the project, so an
# image that installs the agent from the registry runs the first line
# with the configuration of the second line.
if grep -qE 'npm install -g .*opencode-ai' "$DOCKERFILE"; then
  no "the agent of the image comes from the registry of npm"
else
  ok "the agent of the image does not come from the registry of npm"
fi

# The agent of the image comes from the release of the repository, and
# the release is verified.
if grep -q 'releases/download/v' "$DOCKERFILE"; then
  ok "the agent of the image comes from a release of the repository"
else
  no "the agent of the image does not come from a release of the repository"
fi

if grep -q 'sha256sum --check --strict' "$DOCKERFILE"; then
  ok "the release of the agent is verified against its checksum"
else
  no "the release of the agent is not verified against its checksum"
fi

# Every base of the image is named by a hash.
#
# A base named by a moving name is a base that is a different base on
# every day, and two builds of the image are two images.
unpinned="$(grep -cE '^FROM [^@[:space:]]+:[^@[:space:]]+([[:space:]]|$)' "$DOCKERFILE" || true)"
if [ "${unpinned:-0}" -eq 0 ]; then
  ok "every base of the image is named by a hash"
else
  no "$unpinned base(s) of the image are named by a moving name"
fi

# Every package of the image is named by a version.
#
# The packages were installed with the name of the newest release, and
# the image of the project was then not the same image on two days.
#
# The package may be named by the archive that is checked against its
# sum, and the archive carries its version in the ARG of the file.
while IFS= read -r line; do
  package="$(printf '%s' "$line" | sed -n 's/.*npm install -g \([^ ]*\).*/\1/p')"
  [ -n "$package" ] || continue
  case "$package" in
    *@*) ;;
    *)
      # The archive of the package: the version of the package is named
      # by the ARG of the file, and the sum of the archive is checked
      # before the archive is unpacked.
      archive="$(printf '%s' "$package" | tr -d '";' | sed -n 's/.*\///p')"
      case "$archive" in
        npm.tgz|codegraph.tgz)
          if grep -qE "^ARG (NPM|CODEGRAPH)_VERSION=" "$DOCKERFILE"; then
            ok "the package $archive of the image is named by a version"
          else
            no "the package $archive of the image has no version"
          fi
          ;;
        *)
          no "the package $package of the image has no version"
          ;;
      esac
      ;;
  esac
done < <(grep -E 'npm install -g' "$DOCKERFILE" || true)

if ! grep -qE 'npm install -g [a-z@][^ ]*[^@[:space:]]' "$DOCKERFILE"; then
  ok "every package of the image is named by a version"
fi

# The installer of Rust is a file that is checked, and not a stream that
# is piped into a shell.
#
# The stream was the program of the machine of the person who wrote the
# line, and it ran with the rights of the image.
if grep -qE 'curl[^|]*\|[[:space:]]*sh' "$DOCKERFILE"; then
  no "the image pipes a download into a shell"
else
  ok "the image does not pipe a download into a shell"
fi

if grep -q 'RUSTUP_SHA256' "$DOCKERFILE" && grep -q 'sha256sum --check --strict' "$DOCKERFILE"; then
  ok "the installer of Rust in the image is checked against its checksum"
else
  no "the installer of Rust in the image is not checked against its checksum"
fi

# The version of the agent of the image is the version of the registry of
# the tools.
expected_version="$(python3 -c "
import json
with open('$PROJECT_ROOT/src/data/tool-versions.json', encoding='utf-8') as handle:
    data = json.load(handle)
print((data.get('tools') or {}).get('opencode', {}).get('version', ''))
" 2>/dev/null || true)"

if [ -n "$expected_version" ] && grep -q "v${expected_version}" "$DOCKERFILE"; then
  ok "the agent of the image is the version of the registry of the tools"
else
  no "the agent of the image is not the version of the registry of the tools"
fi

printf '\n  Results: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
