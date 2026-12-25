# The system of the machine — AIPDLC

> The architecture of the system that plans the work of the machine, runs
> it, verifies it and learns from the things that went wrong.
> The contracts, the core, the two executors and the memory.

## What the system is

The project installs a machine. The system of the machine is what the
machine does with the work that is given to it: it plans the work, runs
it, verifies what came of it, and keeps what it learned from the things
that went wrong.

The system has four parts and one memory:

| Part | What it is | Where it lives |
|---|---|---|
| **The contracts** | The shapes of the things: the task, the run, the agent, the artifact, the verdict, the incident, the lesson | `contracts/` |
| **The core** | The planner, the verifier, the forecast, the store, the executor | `core/` (Go) |
| **The executors** | The places where the work is done: a process on the machine, a pod in the cluster | `core/executor/`, `operator/` |
| **The operator** | The controller of the cluster: it watches the tasks and makes the pods | `operator/` |
| **The memory** | The registry of the work and the registry of the lessons | `knowledge/` |

The memory and the contracts belong to the project and travel with it.
The core is a program of the project. The operator is a program of the
project.

## The contracts

The shapes are JSON Schema, and they are the truth: the core reads
them, the panel reads them, the operator serves them, and the gate
checks the records against them.

| Contract | What it says |
|---|---|
| `task` | What has to be done, in what order, and what tells that it is done |
| `run` | One attempt of one executor at one task |
| `agent` | A specialist: the name, the craft, the skills, the model |
| `artifact` | What a run leaves behind, with the digest that tells it apart from another one |
| `verdict` | Whether the work is good enough, and the answers of the checks |
| `incident` | Something that went wrong, and the scenario that was not considered before |
| `lesson` | What the machine learned — proposed after an incident, confirmed by a person |

The priority of a task is the order: **the smaller the number, the
earlier the task is taken**. The dependencies of a task are the walls.

## The memory of the machine

The memory is four files and a directory of checklists:

```
knowledge/
├── tasks.jsonl          the work of the machine
├── incidents.jsonl      the things that went wrong
├── candidates.jsonl     the lessons that wait for a person
├── entries.jsonl        the lessons that a person confirmed
├── rules.jsonl          the rules that came out of the confirmed lessons
└── rules/
    └── default.checklist.json
```

The cycle of the learning is the heart of the system:

```
incident ──► candidate lesson ──► a person confirms it ──► the checklist grows
   ▲                                      │                       the rules grow
   └──────────────────────────────────────┘                       the incident is resolved
```

**A candidate is a guess.** It stays a guess until a person reads it
and confirms it. Only then does it enter the registry of the lessons,
and only then does the machine do something different next time.

The gate of the memory is in the pipeline
(`scripts/check-knowledge-consistency.sh`): a lesson that nobody
confirmed, a lesson that came from an incident that is not there, a
task that waits for a task that is not there — the memory of the
machine must not contradict itself.

## The core

The core is written in Go, and not in the shell, for three reasons:

1. The same program has to run as a process on the machine and as a
   program in a pod of the cluster.
2. The order of the work has to be read from the tasks under a lock
   when many things ask for it at once.
3. The forecast has to be read from the history of the machine without
   a race.

### The planner reads the order

The order is **not stored**: it is read out of the tasks every time it
is asked for. A change of the priority by the person of the machine is
a change of the order at once — nothing has to be recomputed by hand and
nothing has to be kept in step.

The plan says, for every task, why it is where it is: which wall it
waits for. A person who is told the order without the reasons cannot
tell whether the order is right.

The plan also says when the tasks wait for each other in a circle. A
circle is a wall that can never be taken, and the person of the machine
has to break it by hand.

### The forecast reads the history

The forecast of a task is the **median** of the runs of the tasks of the
same labels. The median and not the mean: one task that took a whole
afternoon does not move the forecast of the kind of task.

A machine with no history says that it has none: a number that is made
up is worse than no number at all, because the person of the machine
plans with it.

### The verifier runs the checks of the project

The verifier does not write checks of its own. It runs the gates that
the project already has — the ones that already run in the pipeline —
and says what they said.

The verdict is made by the machine and not by the model that did the
work. The model says what it believes about its own work; the checks
say what is true about it.

A check that was skipped says nothing: a machine that has no mirror has
not failed anything, and a verdict that fails because a check could not
run is a verdict that the person of the machine learns to ignore.

## The two executors

An executor is the same thing in every environment: it takes a task,
gives it to an agent, collects what the agent leaves behind, and says
whether the work is done.

### The local executor

The local executor gives the task to the harness of the machine — the
one that knows the skills of the machine, the plugins of the machine
and the memory of the machine. The executor does not know how to do the
work: it knows how to ask somebody who does.

The task is told to the agent in the words of the person, and the
acceptance of the task is told with it: the agent has to know what
"done" means before it starts.

The keys of the machine are read from the file where they are, and they
are given to the agent under the names that the profile of the harness
waits for. The keys are not printed and they are not written into the
run — the run says what was done, and a key is not a part of it.

### The operator of the cluster

The operator watches the tasks and runs them: each task gets a pod of
its own with the agent that the task names, and the status of the task
says what came of it.

The checks of the task run in a pod of their own, and the answer of
that pod is the verdict.

The operator does not know how to do the work. It knows how to make a
pod that does the work, and it knows how to say what came of it.

## Where the work comes from

A source of tasks is where the work comes from: the tracker of the
issues, the tracker of the work, the queue of the builds. The source is
one protocol and many systems — the machine asks the source for the
tasks, and the source answers with tasks of the contract of the task.

The contract of the source is `contracts/tasksource.schema.json`. The
registry of the sources is `src/data/task-sources.json`: the list is
the same on every machine, and every machine decides which of them are
switched on. The source of the person — the tasks the person writes
down — is never switched off.

```bash
dev aipdlc source            # the sources and their state
dev aipdlc source --pull    # ask the sources and write their tasks
```

The tasks of a source do not overwrite the tasks of the person: the
person decides what matters.

## The plan is one

`dev aipdlc plan` shows **the work of the machine and the work of the
cluster together**, in one order. The person does not plan one work and
then learn of another one.

The work that is done is in the plan too, at the end: a machine whose
plan empties when everything is done looks as if it never worked.

```
order
    1. plan-open     p20    no history   The task that is not done
    2. plan-cluster  p30    no history   The task of the cluster
    3. wall-first    p40    no history   The first task
total: unknown — the machine has no history of every kind of task yet
```

`--from-cluster` is the plan of the cluster **alone**.

## The registry is one — the places are two

Every command of the machine shows **the machine and the cluster**:

```
dev aipdlc task list       → the tasks of the machine and of the cluster
dev aipdlc incident list   → the incidents of the machine and of the cluster
dev aipdlc lesson list     → the lessons of the machine and of the cluster
dev aipdlc status          → the work, the lessons, the incidents, the artifacts, the cluster
```

The lessons and the incidents of the cluster are marked `[cluster]` — the
person sees where the record came from, and does not look for it in
vain.

A lesson written down in the cluster is confirmed **there as well**:

```bash
dev aipdlc lesson propose --incident INC-001 --title "..." --lesson "..." \
  --rules "..." --script "scripts/check-doc-links.sh" --in-cluster
dev aipdlc lesson approve l-042 --by "the person of the machine" --in-cluster
```

The state of the lesson is written through the subresource of the
status: the cluster holds the state apart from the thing, and the way
into it is the subresource.

The rule of the lesson **names a check**, and the check travels with the
pod of the checks: a rule that reached the pod of the agent and did not
reach the pod of the checks is a rule that the cluster does not apply.
The operator reads the rules out of the lessons of the cluster and gives
them to the checks — even when the image of the agent was built before
the person confirmed the lesson.

## The work travels both ways

```
a task on the machine (executor: k8s)  →  sync --direction push  →  the cluster does it
the work that the cluster did           →  sync --direction pull  →  the registry of the machine
```

A task written on the machine **reaches the cluster** — otherwise it
stays a task that nobody does. The work that the cluster did **comes
back into the registry of the machine** — otherwise the registry
remembers the lessons of the cluster and not its work, and that is the
memory of one place and not the memory of the machine.

The task says where the work is done: `executor: local` — on the
machine, `executor: k8s` — in the cluster. An empty executor means the
machine.

The task of the machine and the task of the cluster are **one task**: the
name of the task is the name that the machine gave it (the name of a
resource of the cluster is written in lower case, and the label of the
task of the cluster carries the name of the machine), the command of the
agent travels with the task, and the state of the task of the cluster —
the phase, the times, the forecast — is written into the registry of the
machine. The plan counts the task once.

The work of the cluster **teaches the forecast of the machine**: the time
of a task is the time from the start of the run to the end of it, and the
task of the cluster says both. The history of the machine is what the
forecast is made of, and the work that was done in the cluster is the
work of the machine. One run teaches the forecast once: otherwise the
history would grow on every reading of the cluster.

The words, the artifacts, the walls and the times of the task of the
cluster are the words, the artifacts, the walls and the times of the task
of the machine: the plan of the machine reads them, and the forecast of
the machine learns from them.

## The memory travels between the places

```bash
dev aipdlc sync --direction push   # from the machine to the cluster
dev aipdlc sync --direction pull   # from the cluster to the machine
```

Only the lessons that a person confirmed cross the border: a candidate
is a guess, and a guess does not enter the registry of the lessons when
it comes back. The person who confirmed the lesson travels with it.

## The command of the agent is the work

The task of the cluster carries the **command** that the agent runs:

```yaml
spec:
  command: ["/bin/sh", "-c", "do the work"]
```

Without a command the agent starts with the shell of the image and stops
at once — and the job of the task says that the work is done, and
**nobody did it**. The verdict of the task was then the verdict of the
checks of an empty work.

The command of the task is a list of the words of the command and not a
line of a shell: a command of a shell is a command that the shell has to
read, and the shell is not there.

The harness of the agent runs by default (`dsh headless`) — the same
thing that does the work on the machine of the person.

## The lesson is applied, and not only written down

The rule of the lesson **names a check** of the project, and that check
runs with every verdict:

```
incident -> the lesson is proposed -> a person confirms it
         -> the rule of the lesson names a check
         -> the check runs with every verdict
         -> the violation of the rule is a red verdict again
```

A rule without a check is a wish. A wish that runs as a check is a
check that fails for a reason that nobody can fix.

Checked live: a broken link in the documentation made the rule of the
lesson red, and the rule was green again when the link was fixed.

## The webhook: the cluster trusts the certificate of the operator

The operator makes a certificate of itself when the person who installs
it did not make one. The cluster does **not** trust such a certificate
until it is told to: the `caBundle` in the configuration of the webhook
has to hold the certificate of the operator **in PEM**.

An empty `caBundle`, or DER instead of PEM, and the cluster does not
call the webhook at all ("unable to parse bytes as PEM block") — and
`failurePolicy: Ignore` makes it silent: the cluster carries on, and the
person sees nothing but a line in the log of the operator.

The webhook watches **only the pods of the jobs of the operator**: the
namespace is the namespace of the operator, and the pod is managed by
the operator. A webhook that watches every pod of the cluster wakes the
operator for every pod of the control plane — and it is asked about the
pods of other people, which it could stop.

## The volume of the work is one volume per task

The agent leaves the files that the task promised, and the checks read
them: the acceptance of the task is checked by the files of the work,
and the files of the work are in the volume of the work.

Two volumes that are not the same volume are two places, and the checks
of one place do not see the work of the other. The operator makes the
claim of the volume (`<task>-work`) before it makes the job, and both
pods — the agent and the checks — mount it.

The verdict carries the **artifacts**: the checks see the files, and the
verdict says which of them are there. The status of the task in the
cluster says the same.

The claim of the volume goes with the task. The cluster protects the
claim while a pod uses the volume, and it waits for the pod to go before
it lets the claim go — and the pod of the task is gone, and the claim
would wait for a pod that is not there and will not be. The operator
takes the protection off: it is the one that knows the pod is gone.

## The gates of the system

Every part of the system is checked by a gate, and the gate stands in the
pipeline:

- `scripts/check-knowledge-consistency.sh` — the memory of the machine
  contradicts nothing: a lesson nobody confirmed, a lesson from an
  incident that is not there, a rule from a lesson that is not there.
- `scripts/check-image-pins.sh` — **the pins of the images and of the
  packages are current**. A pin that is old is not a pin that is wrong —
  it is a pin that stops the build: the build of the image fails with the
  message of the checksum, and the person who reads it does not know that
  the pin moved and not the tree.
- `scripts/check-security-rules.sh` — **the tree holds nothing that the
  rules forbid**. The rules were calibrated: a rule that is too wide
  finds the danger in the notes of the release and in the comments of the
  code. A rule that cannot be met without forbidding the work of the
  machine is a rule that is turned off, and a rule that is turned off is
  not a rule.

## How the work of the machine is measured

`scripts/eval-runner.sh` reads the state of the machine and counts the
metrics of the scenario from `src/data/eval-scenarios.json`.

A metric that **cannot be measured** is not a zero. The machine without
incidents has no incident-to-lesson rate, and a score that says zero
would say that the machine never learned — which is not the same as
saying that there was nothing to learn from.

The runner reads the state and **does not change it**: the evaluation is
a reading, and a reading that changes what it reads is not a reading.

## The console

```bash
dev aipdlc task add "Починить двойную загрузку плагина" --priority 50 --labels plugins
dev aipdlc task list
dev aipdlc task prioritize T-001 --priority 1
dev aipdlc incident add "Плагин грузится дважды" --severity high --scenario "Кэш не чистится"
dev aipdlc lesson propose --incident INC-001 --title "..." --lesson "..."
dev aipdlc lesson approve L-001 --by <person>
dev aipdlc rules show
dev aipdlc plan
```

The core of the system has its own console, for the places where the
whole project is not at hand:

```bash
core/bin/aipdlc plan --json
core/bin/aipdlc run --task T-001
core/bin/aipdlc verify --task T-001
core/bin/aipdlc history
```

## The panel

The panel shows the order of the work and the lessons of the machine:
the task, the wall it waits for, the forecast — and which lessons are
confirmed by a person and which are still guesses.

The panel reads the plan from the core and not from a second copy of
the truth: the panel and the console cannot disagree, because they are
the same program looking at the same registry.

## The decisions

- [ADR: the core of the system is in Go](./adr/aipdlc-core-language.md)
- [ADR: the memory of the machine belongs to the project](./adr/aipdlc-memory-in-project.md)

## The bounds

- The operator is a **prototype**. It does one thing — it runs the
  tasks — and it does it in a cluster of kind. The production quality of
  an operator for a real cluster needs more weeks.
- The forecast is only as good as the history. A machine that has just
  been installed has no history, and says so.
- The lessons are confirmed by a person. There is no path that confirms
  a lesson without a person, and that is on purpose.
