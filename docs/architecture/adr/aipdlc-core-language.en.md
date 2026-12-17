# The core of the system is written in Go — ADR

**Status:** ACCEPTED | **Date:** 2026-12-17

## Context

The system of the machine has to do three things that the shell of the
project does badly:

1. **The same program runs in two places.** The work is done on the
   machine of the person and in the cluster of the person, and it is the
   same work.
2. **The order is read while many things ask for it.** The panel, the
   console, the operator and the person of the machine ask for the order
   of the work at the same time.
3. **The forecast is read from the history while the history grows.**
   The history is the file of the runs that are finished.

The project is a shell. The shell is the right tool for the installer:
it is read by the person who runs it, it runs everywhere, and it needs
nothing but a shell. But the system of the machine is not an installer —
it is a program that runs while other things run.

## Decision

The core of the system is written in Go, and the shell keeps the parts
that are the shell's:

| Part | Language | Why |
|---|---|---|
| The contracts | JSON Schema | They are read by the core, by the panel and by the cluster. One shape, many readers. |
| The core: planner, verifier, forecast, store, executor | Go | The same program in two places, under a lock, without a race |
| The operator | Go | It talks to the cluster, and the client of the cluster is a Go library |
| The installer | Bash | It is what the person runs, and it must run on a machine that has nothing |
| The panel | JavaScript | It is the window of the machine, and it reads the registry |

## Consequences

**Good:**

- The order of the work is read, not kept. A change of the priority is
  a change of the order at once, in every place at the same time.
- The same program builds the plan for the panel and for the console —
  they cannot disagree.
- The operator and the core speak one protocol, and the parity of the
  two places is a test and not a promise.
- The core has no dependencies beyond the standard library of Go: it
  builds on a machine with no network, which is the machine that has to
  check its own contracts.

**Bad:**

- The project has two languages of the core and not one. The shell
  modules and the Go packages have to be kept in step: the shell calls
  the core, and the core never calls the shell.
- The build of the core needs Go, and the installer must therefore
  install Go before it can build the core. The order of the steps of the
  installer says that: the Go comes before the core.

**Neutral:**

- The memory of the machine is a set of files of JSON lines. Both
  languages read them, and neither of them owns them.

## Alternatives that were not taken

**The core in the shell.** The order would be read by a loop in the
shell, and two things that read it at the same time would read it
differently: the panel is a Node program and the console is a shell,
and they would build the order differently. The order would have to be
written down to be the same, and a written-down order drifts.

**The core in Python.** Python is on the machine — the installer puts
it there — and it is the language of the scripts of the project. But
the operator of the cluster is a Go program, and a core in Python would
mean a second runtime in the pod of the agent, and a second runtime is
a second thing that can be missing.

**The core inside the harness.** The harness of the machine is a good
place for the agent and for the tools of the agent. The core is not
that: it has to work when there is no agent — in the pipeline, in the
cluster, on a machine that has no network. A core that lives inside
the harness dies with the harness.
