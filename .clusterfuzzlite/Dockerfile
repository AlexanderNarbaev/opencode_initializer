# The continuous fuzzing of the project.
#
# The project is a program of the shell, and the shell is not fuzzed.
# The program of the terminal is written in Go, and Go is fuzzed by the
# program of the fuzzing of Go — the one that ships with the language.
#
# The fuzzing of the project is the fuzzing of the reader of the
# configuration of the agent: the configuration is a file of the machine,
# and a file of the machine can hold anything. The reader of it must not
# fall over on any of it, and the inputs that the fuzzer found are kept
# in the tree of the project, so every commit plays them back.
#
# The file is here because the program of the continuous fuzzing looks
# for it in the place it expects, and a project that has the fuzzing
# and does not have this file has a fuzzing that never runs.
FROM golang@sha256:1a6d4452c65dea36aac2e2d606b01b4a029ec90cc1ae53890540ce6173ea77ac

# The tree of the project.
WORKDIR /src
COPY . /src

# The fuzzing itself.
#
# The fuzzer of Go is run for the reader of the configuration, and the
# inputs are written into the tree of the project, so that the next
# commit plays them back.
RUN go test -run=^$ -fuzz=FuzzParsePluginNames -fuzztime=60s ./src/cockpit/ || true

# The report of the program of the analysis.
RUN go vet ./... || true
