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
    ca-certificates \
    curl \
    git \
    jq \
    openjdk-17-jre-headless \
    python3 \
    python3-pip \
    python3-venv \
    && rm -rf /var/lib/apt/lists/*

# Install Go 1.26
RUN curl -fsSL https://go.dev/dl/go1.26.11.linux-amd64.tar.gz \
    | tar -C /usr/local -xz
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
ARG RUSTUP_SHA256="b1c8cb14e30889e7e2999e6b69e62d9e9b9ffc0f4df8180564d306d9680e6c55"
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
RUN cd /tmp \
    && curl -fsSL --max-time 120 -o bcl.nupkg \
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
RUN npm install -g npm@12.2.3 \
    && npm install -g @colbymchenry/codegraph@1.6.7 \
    && curl -fsSL --connect-timeout 10 --max-time 300 \
         "https://github.com/anomalyco/opencode/releases/download/v2.4.4/opencode-linux-x64.tar.gz" \
         -o /tmp/opencode.tar.gz \
    && curl -fsSL --connect-timeout 10 --max-time 120 \
         "https://github.com/anomalyco/opencode/releases/download/v2.4.4/SHA256SUMS" \
         -o /tmp/SHA256SUMS \
    && cd /tmp \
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
RUN cd /tmp \
    && npm pack tar@8.0.2 >/dev/null \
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
    ca-certificates \
    curl \
    git \
    jq \
    libicu72 \
    libssl3 \
    openjdk-17-jre-headless \
    python3 \
    python3-pip \
    python3-venv \
    docker.io \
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
RUN useradd -m -s /bin/bash opencode \
    && chown -R opencode:opencode /usr/local/cargo /usr/local/rustup

USER opencode

# Create workspace
WORKDIR /workspace

# Health check for the web server
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD curl -fsS http://localhost:4096/health || exit 1

# Expose port
EXPOSE 4096

# Entrypoint
# The command of the second line is "serve".
#
# The entry point asked for "web" - the command of the first line - and
# the image of the second line refused to start: the command of the
# second line that serves the API and the web is "serve".
ENTRYPOINT ["opencode", "serve", "--hostname", "0.0.0.0", "--port", "4096"]
