# The image of the operator of the machine.
#
# The operator is a program of Go, and the image carries nothing but the
# program: the operator talks to the cluster and does nothing else.
# The image is pinned by its hash, and not by its name: a name is a
# name that moves, and the image of the build is the program that
# builds the tree.
FROM golang@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /manager ./cmd/manager

# The image of the operator carries nothing but the program.
#
# The base is the same small Debian that the agent of the machine runs
# on, and not the image without a shell: the operator reads the log of
# the pod of the checks, and it reads it with a client of the cluster —
# and the image without a shell is an image without a client.
FROM debian@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
       ca-certificates=20250419~deb12u2 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /manager /manager

# The operator runs as a person who is not the root of the machine.
RUN groupadd --gid 65532 nonroot \
    && useradd --uid 65532 --gid 65532 --no-create-home --shell /usr/sbin/nologin nonroot
USER 65532:65532

ENTRYPOINT ["/manager"]
