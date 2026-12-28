#!/usr/bin/env bash
# src/lib/00i-corporate-proxy.sh — the corporate network.
#
# The complaint this answers is the one that decides whether the installer
# works at all in a company: "it works on my machine, but not on the
# corporate one, and I cannot tell what it is doing differently."
#
# The difference is almost always the same. A corporate machine reaches the
# internet through a proxy, and the proxy is described by three things:
#
#   HTTPS_PROXY   where the proxy is
#   NO_PROXY      what may be reached without it
#   a certificate  that the proxy presents, signed by the company
#
# curl reads the first two and needs the third. npm, pip, cargo, go and
# bun read none of them: each has its own setting, and none of them looks
# at the environment by default. So the download that worked for curl fails
# for npm, and the failure says "certificate verify failed" or "network
# timeout", and the user is left guessing.
#
# This module reads the environment once and tells every tool that speaks
# its own dialect. It never asks for the proxy address, never prints it -
# a proxy URL often carries credentials - and it never changes the
# behaviour of a machine that has no proxy set.
#
# The certificate is handled by pointing the tools at the bundle the
# environment already names. A machine with no bundle keeps the system's
# trust store, which is the correct behaviour.

set -euo pipefail

# ── What the environment says ─────────────────────────────────────────────

# The proxy is read from the environment and from nothing else. A proxy
# address is not asked for interactively, because a proxy URL frequently
# contains credentials and a credential asked for on a terminal is a
# credential in the scrollback.
_corp_proxy_url() {
  local url="${HTTPS_PROXY:-${https_proxy:-}}"
  [ -z "$url" ] && url="${HTTP_PROXY:-${http_proxy:-}}"
  printf '%s' "$url"
}

_corp_no_proxy() {
  printf '%s' "${NO_PROXY:-${no_proxy:-}}"
}

_corp_ca_bundle() {
  local bundle="${CURL_CA_BUNDLE:-${REQUESTS_CA_BUNDLE:-}}"
  [ -z "$bundle" ] && bundle="${NODE_EXTRA_CA_CERTS:-}"
  [ -z "$bundle" ] && bundle="${SSL_CERT_FILE:-}"
  # A bundle that does not exist would make every tool fail in a way that
  # looks like a network problem. An unusable bundle is ignored, and the
  # system trust store is used instead.
  if [ -n "$bundle" ] && [ ! -f "$bundle" ]; then
    printf ''
    return
  fi
  printf '%s' "$bundle"
}

_corp_has_proxy() {
  [ -n "$(_corp_proxy_url)" ]
}

# ── The configuration, exported once ──────────────────────────────────────

# _corporate_proxy_setup
#
# Exports the variables the tools read, and writes the per-tool
# configuration that cannot be expressed as an environment variable.
#
# The per-tool configuration is written to the user's own configuration
# files, not to a system location: a user-level setting is what a user can
# change, and it does not need root.
_corporate_proxy_setup() {
  # The local variables are named apart from the exported ones on purpose:
  # "export" of a local variable exports it for the duration of the
  # function, and the export disappears when the function returns. A
  # variable named like the one it exports would therefore never reach the
  # tools that read it.
  local proxy_url ca_path direct
  proxy_url="$(_corp_proxy_url)"
  ca_path="$(_corp_ca_bundle)"
  direct="$(_corp_no_proxy)"

  if [ -z "$proxy_url" ] && [ -z "$ca_path" ]; then
    # Nothing to do. A machine with no proxy behaves exactly as before.
    return 0
  fi

  # ── The tools that read the environment ──────────────────────────────
  # curl, wget, git, pip, uv and most of the Python stack read these.

  if [ -n "$proxy_url" ]; then
    export HTTP_PROXY="$proxy_url"
    export HTTPS_PROXY="$proxy_url"
    export http_proxy="$proxy_url"
    export https_proxy="$proxy_url"
  fi

  if [ -n "$direct" ]; then
    export NO_PROXY="$direct"
    # The lower-case spelling is what most tools that are not curl look at.
    export no_proxy="$direct"
  fi

  # ── The certificate ──────────────────────────────────────────────────
  # The bundle is named in the environment; the tools that need to be told
  # explicitly are told below.
  if [ -n "$ca_path" ]; then
    export SSL_CERT_FILE="$ca_path"
    export REQUESTS_CA_BUNDLE="$ca_path"
    export CURL_CA_BUNDLE="$ca_path"
    export NODE_EXTRA_CA_CERTS="$ca_path"
    # git and curl read GIT_SSL_CAINFO; a certificate the proxy presents
    # has to be trusted by the client that talks to it.
    export GIT_SSL_CAINFO="$ca_path"
  fi

  # ── npm ──────────────────────────────────────────────────────────────
  # npm reads "proxy" and "https-proxy" from its own configuration and
  # does not look at the environment. The setting is per user.
  if [ -n "$proxy_url" ] && command -v npm >/dev/null 2>&1; then
    npm config set --location=user proxy "$proxy_url" >/dev/null 2>&1 || true
    npm config set --location=user https-proxy "$proxy_url" >/dev/null 2>&1 || true
    npm config set --location=user strict-ssl true >/dev/null 2>&1 || true
  fi

  # ── cargo ────────────────────────────────────────────────────────────
  # cargo has no proxy setting at all; it reads the environment, and it
  # needs the certificate in the system store or in the bundle above.
  #
  # The variable is exported whether or not cargo is installed: the
  # installer may install it later in this same run, and a certificate
  # that cargo cannot trust is a failure that only shows up at the moment
  # cargo is used.
  if [ -n "$ca_path" ]; then
    export CARGO_HTTP_CAINFO="$ca_path"
  fi

  # ── go ───────────────────────────────────────────────────────────────
  # go reads HTTPS_PROXY from the environment. It needs the certificate in
  # the system store, because it does not read CURL_CA_BUNDLE.
  if [ -n "$ca_path" ]; then
    export SSL_CERT_DIR="${SSL_CERT_DIR:-/etc/ssl/certs}"
  fi

  # ── bun ──────────────────────────────────────────────────────────────
  # bun reads NODE_EXTRA_CA_CERTS, which is exported above.

  # ── pip and uv ───────────────────────────────────────────────────────
  # pip reads the environment; uv reads the environment and PIP_INDEX_URL.

  return 0
}

# ── The report ────────────────────────────────────────────────────────────

# _corporate_proxy_report
#
# What the machine is set up for, without printing the proxy address: a
# proxy URL often carries credentials.
_corporate_proxy_report() {
  local proxy_url ca_path direct
  proxy_url="$(_corp_proxy_url)"
  ca_path="$(_corp_ca_bundle)"
  direct="$(_corp_no_proxy)"

  if [ -z "$proxy_url" ] && [ -z "$ca_path" ]; then
    echo "No corporate proxy is configured."
    return 0
  fi

  echo "Corporate network detected."
  if [ -n "$proxy_url" ]; then
    # The host is printed, not the URL: the URL may carry a password.
    #
    # The credentials come first in a URL, so the part after the "@" is
    # the host; the part before it is the user and the password and is
    # never printed.
    local host="${proxy_url#*://}"
    host="${host##*@}"
    host="${host%%/*}"
    host="${host%%:*}"
    [ -n "$host" ] && echo "  Proxy host: $host"
  fi
  if [ -n "$direct" ]; then
    echo "  Hosts reached directly: set"
  fi
  if [ -n "$ca_path" ]; then
    echo "  Certificate bundle: configured"
  else
    echo "  Certificate bundle: the system trust store is used"
  fi
  return 0
}

# ── The check ─────────────────────────────────────────────────────────────

# _corporate_proxy_check
#
# Answers the question the user actually has: can the tools reach the
# network from here? It probes through the proxy the way the tools would,
# and it says which probe failed, because "the network is broken" is not
# an answer.
_corporate_proxy_check() {
  local failures=0 url
  for url in "https://registry.npmjs.org" "https://pypi.org/simple/" "https://proxy.golang.org"; do
    if _CURL_PROBE=true _curl "$url" >/dev/null 2>&1; then
      log "reachable through the proxy: $url"
    else
      warn "not reachable: $url"
      failures=$((failures + 1))
    fi
  done
  if [ "$failures" -gt 0 ]; then
    warn "$failures of the package registries could not be reached."
    warn "Check the proxy address, the certificate bundle, and whether this"
    warn "host is allowed to reach them at all."
    return 1
  fi
  return 0
}
