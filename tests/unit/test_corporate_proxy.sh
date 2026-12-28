#!/usr/bin/env bash
# ============================================================================
# tests/unit/test_corporate_proxy.sh — the corporate network.
#
# The complaint this answers: "it works on my machine, but not on the
# corporate one, and I cannot tell what it is doing differently."
#
# The difference is almost always the same. A corporate machine reaches the
# internet through a proxy, described by three things: the proxy address,
# the list of hosts reached without it, and the certificate the proxy
# presents. curl reads the first two and needs the third. npm, cargo, go
# and bun read none of them by default - each has its own setting, and none
# of them looks at the environment. So the download that worked for curl
# fails for npm, and the failure says "certificate verify failed" or
# "network timeout", and the user is left guessing.
#
# The properties:
#
#   1. A machine with no proxy behaves exactly as before.
#   2. The proxy reaches every tool that has its own setting for it.
#   3. The certificate reaches the tools that need it explicitly.
#   4. The proxy address is never printed - a proxy URL often carries
#      credentials.
#   5. A certificate bundle that does not exist is ignored, because an
#      unusable bundle would make every tool fail in a way that looks like
#      a network problem.
#
# The checks run in this process, not in a subshell: an export made inside
# a subshell does not come back out of it, so a subshell cannot observe
# what the function exported.
# ============================================================================
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
MODULE="$PROJECT_DIR/src/lib/00i-corporate-proxy.sh"

PASS=0; FAIL=0; TOTAL=0

pass() { TOTAL=$((TOTAL + 1)); PASS=$((PASS + 1)); printf "  ${GREEN:-}ok${NC:-}   %s\n" "$1"; }
fail() { TOTAL=$((TOTAL + 1)); FAIL=$((FAIL + 1)); printf "  FAIL %s\n" "$1"; }

SANDBOX="$(mktemp -d)"
cleanup() { rm -rf "$SANDBOX"; }
trap cleanup EXIT

export HOME="$SANDBOX/home" NPM_CONFIG_LOCATION=user
unset npm_config_location npm_config_userconfig NPM_CONFIG_USERCONFIG
mkdir -p "$HOME"
cd "$HOME"

# shellcheck source=/dev/null
source "$PROJECT_DIR/src/lib/helpers.sh" 2>/dev/null || true
# shellcheck source=/dev/null
source "$MODULE"
trap 'rm -rf "$SANDBOX"' EXIT
set +e

# ── T1: the module exists and parses ──────────────────────────────────────
if [ -f "$MODULE" ]; then pass "the module exists"; else fail "the module is missing"; fi
if bash -n "$MODULE" 2>/dev/null; then pass "the module parses"; else fail "the module does not parse"; fi

# ── T2: a machine with no proxy is left alone ─────────────────────────────
unset HTTPS_PROXY https_proxy HTTP_PROXY http_proxy
unset NO_PROXY no_proxy CURL_CA_BUNDLE REQUESTS_CA_BUNDLE SSL_CERT_FILE
unset NODE_EXTRA_CA_CERTS GIT_SSL_CAINFO CARGO_HTTP_CAINFO

if _corp_has_proxy; then
  fail "a machine with no proxy was detected as having one"
else
  pass "a machine with no proxy is detected as having none"
fi

_corporate_proxy_setup >/dev/null 2>&1
if [ -z "${HTTPS_PROXY:-}" ] && [ -z "${NO_PROXY:-}" ] && [ -z "${CURL_CA_BUNDLE:-}" ]; then
  pass "a machine with no proxy gets no proxy settings"
else
  fail "a machine with no proxy was given proxy settings"
fi

# ── T3: the proxy reaches the environment-reading tools ───────────────────
export HTTPS_PROXY="http://proxy.corp.example:3128"
export NO_PROXY="localhost,127.0.0.1"
_corporate_proxy_setup >/dev/null 2>&1

if [ "$HTTPS_PROXY" = "http://proxy.corp.example:3128" ] &&
   [ "${http_proxy:-}" = "$HTTPS_PROXY" ] &&
   [ "${HTTP_PROXY:-}" = "$HTTPS_PROXY" ] &&
   [ "$NO_PROXY" = "localhost,127.0.0.1" ] &&
   [ "${no_proxy:-}" = "$NO_PROXY" ]; then
  pass "the proxy reaches the tools that read the environment"
else
  fail "the proxy did not reach the tools that read the environment"
fi

# ── T4: the certificate reaches the tools that need it explicitly ────────
BUNDLE="$SANDBOX/ca-bundle.pem"
printf 'a certificate\n' > "$BUNDLE"
export CURL_CA_BUNDLE="$BUNDLE"
_corporate_proxy_setup >/dev/null 2>&1

if [ "$SSL_CERT_FILE" = "$BUNDLE" ] &&
   [ "$REQUESTS_CA_BUNDLE" = "$BUNDLE" ] &&
   [ "$NODE_EXTRA_CA_CERTS" = "$BUNDLE" ] &&
   [ "${GIT_SSL_CAINFO:-}" = "$BUNDLE" ] &&
   [ "${CARGO_HTTP_CAINFO:-}" = "$BUNDLE" ]; then
  pass "the certificate reaches the tools that need it explicitly"
else
  fail "the certificate did not reach the tools that need it"
fi

# ── T5: a bundle that does not exist is ignored ───────────────────────────
export CURL_CA_BUNDLE="$SANDBOX/does-not-exist.pem"
unset SSL_CERT_FILE REQUESTS_CA_BUNDLE NODE_EXTRA_CA_CERTS GIT_SSL_CAINFO
_corporate_proxy_setup >/dev/null 2>&1
if [ -z "${SSL_CERT_FILE:-}" ] && [ -z "${NODE_EXTRA_CA_CERTS:-}" ]; then
  pass "a certificate bundle that does not exist is ignored"
else
  fail "a certificate bundle that does not exist was used"
fi

# ── T6: the proxy address is never printed ────────────────────────────────
# A proxy URL often carries credentials, and a report that prints it puts
# the password into the terminal scrollback and into every log the report
# reaches.
export HTTPS_PROXY="http://user:supersecret@proxy.corp.example:3128"
REPORT="$(_corporate_proxy_report 2>&1)"
if grep -q "supersecret" <<< "$REPORT"; then
  fail "the report printed the credentials in the proxy address"
else
  pass "the report does not print the credentials in the proxy address"
fi

if grep -q "proxy.corp.example" <<< "$REPORT"; then
  pass "the report names the proxy host"
else
  fail "the report does not name the proxy host"
fi

# ── T7: npm is told about the proxy ───────────────────────────────────────
# npm reads its own configuration and does not look at the environment.
if command -v npm >/dev/null 2>&1; then
  export HTTPS_PROXY="http://proxy.corp.example:3128"
  _corporate_proxy_setup >/dev/null 2>&1
  # npm versions differ in how they render the root path of a URL.
  actual_proxy="$(npm config get proxy 2>/dev/null)"
  if [ "${actual_proxy%/}" = "http://proxy.corp.example:3128" ]; then
    pass "npm is told about the proxy"
  else
    fail "npm was not told about the proxy"
  fi
else
  fail "npm is required to verify proxy configuration"
fi

# ── T8: the module is reachable from an entrypoint ───────────────────────
if grep -q "00i-corporate-proxy.sh" "$PROJECT_DIR/setup.sh"; then
  pass "the orchestrator loads the module"
else
  fail "the orchestrator does not load the module"
fi

if grep -q "_corporate_proxy_setup" "$PROJECT_DIR/setup.sh"; then
  pass "the orchestrator applies the proxy configuration"
else
  fail "the orchestrator never applies the proxy configuration"
fi

# The proxy has to be applied before anything is downloaded, or the first
# download fails in a way that looks like a network problem.
proxy_line="$(grep -n "_corporate_proxy_setup" "$PROJECT_DIR/setup.sh" | head -1 | cut -d: -f1)"
first_step_line="$(grep -n "_run_step step_system" "$PROJECT_DIR/setup.sh" | head -1 | cut -d: -f1)"
if [ -n "$proxy_line" ] && [ -n "$first_step_line" ] && [ "$proxy_line" -lt "$first_step_line" ]; then
  pass "the proxy is configured before the first step runs"
else
  fail "the proxy is configured too late"
fi

echo
echo "RESULTS: $PASS pass, $FAIL fail"
[ "$FAIL" -eq 0 ] && exit 0 || exit 1
