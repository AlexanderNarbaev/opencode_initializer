# syntax=docker/dockerfile:1

# =============================================================================
# opencode_initializer — development/analysis/design container
#
# Multi-stage build: toolchains and Node.js globals are assembled in the
# `builder` stage, then copied into a slim runtime image running as a
# non-root `opencode` user.
# =============================================================================

# -----------------------------------------------------------------------------
# Stage 1: Build dependencies
# -----------------------------------------------------------------------------
FROM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS builder

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# Install system dependencies needed to fetch/build toolchains.
# The upgrade comes first: the base image ships libpam, zlib and libzstd
# versions that Trivy flags (CVE-2025-6020, CVE-2026-85091, CVE-2026-124851),
# and Debian has already published the fixed packages.
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends \
    ca-certificates=20250419~deb12u2 \
    curl=7.88.1-10+deb12u15 \
    git=1:2.39.5-0+deb12u3 \
    jq=1.6-2.1+deb12u3 \
    openjdk-17-jre-headless=17.0.21.1+2-1~deb12u1 \
    python3=3.11.2-1+b1 \
    python3-pip=23.0.1+dfsg-1 \
    python3-venv=3.11.2-1+b1 \
    && rm -rf /var/lib/apt/lists/*

# Install Go 1.26
#
# The archive is checked against the sum that the release of Go
# publishes, and the sum is written out here: the archive is the
# program that reads the tree of the project, and the program has to be
# the one that was known.
#
# The version is the one that carries the fix of the vulnerabilities of
# the standard library of Go.
ARG GO_VERSION=1.26.12
ARG GO_SHA256_AMD64=625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f
ARG GO_SHA256_ARM64=f9d17b1a3568a74cf5ff519f43de64dd6b90460fb0fc875324b3df8aba991428
RUN set -eux; \
    arch="$(dpkg --print-architecture)"; \
    case "$arch" in \
      amd64) go_sha="$GO_SHA256_AMD64" ;; \
      arm64) go_sha="$GO_SHA256_ARM64" ;; \
      *) echo "the architecture $arch is not known" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --max-time 300 \
      "https://go.dev/dl/go${GO_VERSION}.linux-${arch}.tar.gz" \
      -o /tmp/go.tar.gz; \
    echo "${go_sha}  /tmp/go.tar.gz" | sha256sum --check --strict -; \
    tar -C /usr/local -xzf /tmp/go.tar.gz; \
    rm -f /tmp/go.tar.gz
ENV PATH="/usr/local/go/bin:${PATH}"

# Install Rust (stable toolchain)
# The installer of Rust is a file, and not a stream that is piped into a
# shell.
#
# The stream was the program of the machine of the person who wrote the
# line, and it ran with the rights of the image. The file is verified
# against the checksum that the project of Rust publishes, and the
# checksum is the one of the file of today - a newer file is a newer
# checksum, and the change is visible in the review.
ARG RUSTUP_SHA256="dd881cd289f588cae10e098b675fe77e2dc66cba7246a2ef2381f33a0f363c13"
RUN curl --proto '=https' --tlsv1.2 -fsSL --connect-timeout 10 --max-time 300 \
        https://static.rust-lang.org/rustup/dist/x86_64-unknown-linux-gnu/rustup-init \
        -o /tmp/rustup-init \
    && echo "${RUSTUP_SHA256}  /tmp/rustup-init" | sha256sum --check --strict \
    && chmod +x /tmp/rustup-init \
    && /tmp/rustup-init -y --profile minimal --default-toolchain stable \
    && rm -f /tmp/rustup-init
ENV CARGO_HOME="/root/.cargo" \
    RUSTUP_HOME="/root/.rustup" \
    PATH="/root/.cargo/bin:${PATH}"

# Install .NET 10
RUN curl -fsSL https://dot.net/v1/dotnet-install.sh -o /tmp/dotnet-install.sh \
    && bash /tmp/dotnet-install.sh --channel 10.0 --install-dir /root/.dotnet \
    && rm /tmp/dotnet-install.sh
ENV DOTNET_ROOT="/root/.dotnet" \
    PATH="/root/.dotnet:${PATH}"

# The SDK ships the dotnet-user-jwts tool with Microsoft.Bcl.Cryptography
# 10.0.2, which Trivy flags as CVE-2026-128145 (HIGH). The fix is 10.0.16;
# the runtime that the SDK installs already carries it, but the tool was built
# against the older package and keeps the old assembly in its own directory.
#
# The tool is therefore refreshed from the official NuGet package: the nupkg
# is downloaded over HTTPS, its SHA-512 is checked against the digest the
# NuGet API publishes for it, and the assembly and the version recorded in
# the tool's deps.json are replaced together - the deps.json entry is what a
# scanner reads, so replacing only the DLL would leave the finding in place.
#
# The same shape as the npm "tar" replacement further down: a vendored
# package inside a tool that cannot be upgraded from the outside.
WORKDIR /tmp
RUN curl -fsSL --max-time 120 -o bcl.nupkg \
       "https://api.nuget.org/v3-flatcontainer/microsoft.bcl.cryptography/10.0.16/microsoft.bcl.cryptography.10.0.16.nupkg" \
    && python3 -c "import base64,hashlib,sys; d=open('bcl.nupkg','rb').read(); want='UGN1n/AIGO/UMYJrdDU/WAiJMRjSUGAtJ+a3blms/PkwbPLCn3IfJisIGnUb5otPmQTIvfmTSDPpJFtU0KNaig=='; got=base64.b64encode(hashlib.sha512(d).digest()).decode(); sys.exit('SHA-512 mismatch') if got!=want else None" \
    && rm -rf bcl && mkdir bcl \
    && python3 -c "import zipfile,sys; zipfile.ZipFile('bcl.nupkg').extractall('bcl')" \
    && TOOLDIR="$(dirname "$(find /root/.dotnet/sdk -path '*dotnet-user-jwts*' -name 'Microsoft.Bcl.Cryptography.dll' | head -1)")" \
    && test -n "$TOOLDIR" \
    && cp bcl/lib/net10.0/Microsoft.Bcl.Cryptography.dll "$TOOLDIR/Microsoft.Bcl.Cryptography.dll" \
    && sed -i 's#Microsoft\.Bcl\.Cryptography/10\.0\.2#Microsoft.Bcl.Cryptography/10.0.16#g; s#"Microsoft\.Bcl\.Cryptography": "10\.0\.2"#"Microsoft.Bcl.Cryptography": "10.0.16"#g' "$TOOLDIR/dotnet-user-jwts.deps.json" \
    && grep -q '"Microsoft.Bcl.Cryptography": "10.0.16"' "$TOOLDIR/dotnet-user-jwts.deps.json" \
    && rm -rf /tmp/bcl /tmp/bcl.nupkg

# Install Node.js tools. npm is upgraded first: the version bundled with the
# base image pulls vulnerable tar, brace-expansion, cross-spawn, pacote,
# sigstore and picomatch versions (CVE-2026-140229..CVE-2026-140252 and
# others), and the current npm release no longer does.
# The versions of the packages are named.
#
# The packages were installed with the name of the newest release, and
# the image of the project was then not the same image on two days: the
# check of the supply chain reads a package without a version and says
# that the dependency is not pinned by a hash.
#
# The agent of the second line is not in the registry of npm - the
# registry stops at the first line of the project - so the agent of the
# image comes from the release of the repository, and the release is
# verified against the checksum that the release publishes. The image
# that carried the agent of the first line ran a configuration of the
# second line, and the configuration was not read by it.
WORKDIR /tmp

# The packages of npm are fetched by their archive and checked against
# the sum of the archive.
#
# The name of a package is a name that moves, and the archive of the
# package is the program that runs on the machine. The sum is the sum
# of the archive of that version, and it is checked before the archive
# is unpacked.
ARG NPM_VERSION=12.2.3
ARG NPM_SHA256=fa0711dd513fa1386bbad3962a292cb813461cb57dedf07d6eb7efe76dffe897
RUN set -eux; \
    curl --proto '=https' --tlsv1.2 -fsSL --connect-timeout 10 --max-time 300 \
      "https://registry.npmjs.org/npm/-/npm-${NPM_VERSION}.tgz" \
      -o /tmp/npm.tgz; \
    echo "${NPM_SHA256}  /tmp/npm.tgz" | sha256sum --check --strict; \
    npm install -g "/tmp/npm.tgz"; \
    rm -f /tmp/npm.tgz

ARG CODEGRAPH_VERSION=1.6.7
ARG CODEGRAPH_SHA256=9099b4baa4287111f085feae21804dc9a4c57e83710204004ae83b0e3ef8133d
RUN set -eux; \
    curl --proto '=https' --tlsv1.2 -fsSL --connect-timeout 10 --max-time 300 \
      "https://registry.npmjs.org/@colbymchenry/codegraph/-/codegraph-${CODEGRAPH_VERSION}.tgz" \
      -o /tmp/codegraph.tgz; \
    echo "${CODEGRAPH_SHA256}  /tmp/codegraph.tgz" | sha256sum --check --strict; \
    npm install -g "/tmp/codegraph.tgz"; \
    rm -f /tmp/codegraph.tgz
RUN curl -fsSL --connect-timeout 10 --max-time 300 \
         "https://github.com/anomalyco/opencode/releases/download/v2.4.4/opencode-linux-x64.tar.gz" \
         -o /tmp/opencode.tar.gz \
    && curl -fsSL --connect-timeout 10 --max-time 120 \
         "https://github.com/anomalyco/opencode/releases/download/v2.4.4/SHA256SUMS" \
         -o /tmp/SHA256SUMS \
    && mv opencode.tar.gz opencode-linux-x64.tar.gz \
    && grep " opencode-linux-x64.tar.gz$" SHA256SUMS | sha256sum --check --strict \
    && tar -xzf opencode-linux-x64.tar.gz \
    && install -m 0755 opencode /usr/local/bin/opencode \
    && rm -f opencode-linux-x64.tar.gz SHA256SUMS

# npm 12.2.3 still vendors tar 7.5.22, which Trivy flags with 20 HIGH
# entries (CVE-2026-140229..CVE-2026-140252); the fix is tar 7.5.24 / 8.0.2.
# npm cannot upgrade its own dependency tree, so the package is replaced
# directly. "npm pack" fetches the verified registry tarball; the file is
# removed again in the same layer.
WORKDIR /tmp
RUN npm pack tar@8.0.2 >/dev/null \
    && rm -rf /usr/local/lib/node_modules/npm/node_modules/tar \
    && mkdir -p /usr/local/lib/node_modules/npm/node_modules/tar \
    && tar -xzf tar-8.0.2.tgz -C /usr/local/lib/node_modules/npm/node_modules/tar --strip-components=1 \
    && rm -f tar-8.0.2.tgz \
    && node -e "process.exit(require('/usr/local/lib/node_modules/npm/node_modules/tar/package.json').version === '8.0.2' ? 0 : 1)"

# -----------------------------------------------------------------------------
# Stage 2: Final image
# -----------------------------------------------------------------------------
FROM node:24-bookworm-slim@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# Copy dependencies from builder (relocated out of /root so the non-root
# `opencode` user can read them)
COPY --from=builder /usr/local/go /usr/local/go
COPY --from=builder /root/.cargo /usr/local/cargo
COPY --from=builder /root/.rustup /usr/local/rustup
COPY --from=builder /root/.dotnet /usr/local/dotnet

# Copy Node.js global modules and recreate the two global binaries
COPY --from=builder /usr/local/lib/node_modules /usr/local/lib/node_modules
COPY --from=builder /usr/local/bin/opencode /usr/local/bin/opencode
RUN ln -s /usr/local/lib/node_modules/@colbymchenry/codegraph/npm-shim.js /usr/local/bin/codegraph

# Install runtime dependencies (with the same upgrade as the builder stage)
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends \
    ca-certificates=20250419~deb12u2 \
    curl=7.88.1-10+deb12u15 \
    git=1:2.39.5-0+deb12u3 \
    jq=1.6-2.1+deb12u3 \
    libicu72=72.1-3+deb12u1 \
    libssl3=3.0.22-1~deb12u2 \
    openjdk-17-jre-headless=17.0.21.1+2-1~deb12u1 \
    python3=3.11.2-1+b1 \
    python3-pip=23.0.1+dfsg-1 \
    python3-venv=3.11.2-1+b1 \
    docker.io=20.10.24+dfsg1-1+deb12u1+b6 \
    && rm -rf /var/lib/apt/lists/*

# Set environment variables
ENV PATH="/usr/local/go/bin:/usr/local/cargo/bin:/usr/local/dotnet:${PATH}" \
    GOROOT="/usr/local/go" \
    GOPATH="/home/opencode/go" \
    GOCACHE="/home/opencode/.cache/go-build" \
    CARGO_HOME="/usr/local/cargo" \
    RUSTUP_HOME="/usr/local/rustup" \
    DOTNET_ROOT="/usr/local/dotnet" \
    DOTNET_CLI_HOME="/home/opencode/.dotnet" \
    DOTNET_NOLOGO=1 \
    NODE_TLS_REJECT_UNAUTHORIZED=0 \
    OPENCODE_STRICT_VALIDATION=false

# Create non-root user and hand over ownership of the writable toolchains
# The user of the image carries a number, and not only a name.
#
# A number is the same on every machine, and a name is resolved by the
# machine that runs the image — and the machine of the person may not
# know the name at all. The number is what the image of the project is
# identified by on every machine.
RUN useradd -m -s /bin/bash -u 10001 opencode \
    && chown -R opencode:opencode /usr/local/cargo /usr/local/rustup

USER 10001:10001

# Create workspace
WORKDIR /workspace

# Health check for the web server
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD ["curl", "-fsS", "http://localhost:4096/health"]

# Expose port
EXPOSE 4096

# Entrypoint
# The command of the second line is "serve".
#
# The entry point asked for "web" - the command of the first line - and
# the image of the second line refused to start: the command of the
# second line that serves the API and the web is "serve".
ENTRYPOINT ["opencode", "serve", "--hostname", "0.0.0.0", "--port", "4096"]
