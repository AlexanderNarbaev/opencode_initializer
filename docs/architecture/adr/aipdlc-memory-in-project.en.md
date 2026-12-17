# The memory of the machine belongs to the project — ADR

**Status:** ACCEPTED | **Date:** 2026-12-17

## Context

The harness of the machine — DeepSeek Harness — is an excellent place
for the agent of the machine: it knows the skills, the plugins, the
tools and the memory of the agent, and it has bridges to other agents.
The project installs it and configures it.

The system of the machine has to live somewhere. The obvious answer is
inside the harness: a plugin of the harness, holding the tasks, the
incidents and the lessons.

That answer has a problem. The harness is one program with one version
and one set of dependencies. The system of the machine has to work:

- on a machine **without a network**, where the harness cannot be
  installed from the registry of npm;
- in a **corporate contour**, where the registry of the company holds
  the programs and the harness may be another version;
- in the **cluster**, where the pod of the agent has no harness at all —
  the pod is a container of the agent and nothing else;
- in the **pipeline**, where the checks run and there is no agent at all.

## Decision

**The core of the system and the memory of the machine live in the
project. The harness is one of the executors.**

| What | Where it lives | Why |
|---|---|---|
| The contracts | The project (`contracts/`) | They are read by the core, by the panel and by the cluster. One shape, many readers. |
| The memory: tasks, incidents, lessons, rules | The project (`knowledge/`) | The lessons of the machine belong to the project and travel with it |
| The core | The project (`core/`) | It has to work when there is no agent |
| The executor of the machine | The harness | It knows the skills, the plugins and the memory of the agent |
| The executor of the cluster | The operator | It makes a pod with the agent and reads the verdict |

The harness is asked to do the work and to answer. The system of the
machine decides **what** to do, **in what order**, **how to verify
it** and **what to keep from it**.

## Consequences

**Good:**

- The memory of the machine is a set of files in the tree of the
  project. It is read by the person of the machine with any editor, it
  travels with the project, and it is versioned with the code that
  learned the lesson.
- The system works where the harness is not: in the pipeline, in the
  cluster, in the air-gapped contour.
- The harness can be replaced without moving the memory. The harness is
  a program that does the work; the memory is not a program.

**Bad:**

- The executor of the machine is a program of the project that talks to
  a program that is not — the harness. The boundary between them has to
  be clear, and the protocol of the boundary is written down: the task
  goes in as the prompt, the answer comes out as the output, and the
  keys go through the environment.
- The lessons of the machine are not the memory of the agent. They are
  a different thing, and the person of the machine has to know which is
  which: the memory of the agent is what the agent remembers, and the
  memory of the machine is what the machine keeps after the person has
  confirmed it.

## Alternatives that were not taken

**The memory inside the harness.** The harness has a memory of its own,
and it is a good one. But it is the memory of the agent, not the memory
of the project: it does not travel with the repository, it is not
reviewed in the review of the change, and it is not in the same place
for every person of the team. A lesson that a person confirmed has to
be in the tree — otherwise the next machine does not have it.

**The memory in a database.** A database needs a service, and a service
needs to be running, and the installer of the project is exactly the
thing that has to work when nothing is running yet.

**The memory in the WAL of the project.** The WAL is the journal of the
run of the installer, and it is written by the installer. The lessons
are not the journal of a run: they outlive it, and they are read by
things that never ran the installer.
