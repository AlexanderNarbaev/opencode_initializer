# How the system of the machine is used

> From a bug in the production to a lesson the machine keeps — and from
> a task the person writes down to a verdict the machine makes.

## Run the offline example

From the initializer checkout, use Bash on Linux with Go, Git, Python, a merged
`/usr`, `prlimit` and Bubblewrap supporting `--disable-userns`. Unprivileged
user namespaces must work. Run the example in a fresh shell. It creates a
temporary Git repository and a deterministic worker outside it. No provider
or external forge is involved.

```bash
set -eu
cli="$PWD/dev.sh"
scratch="$(mktemp -d)"
export AIPDLC_ROOT="$scratch/project" AIPDLC_HARNESS="$scratch/worker"
unset AIPDLC_EXECUTION_POLICY
mkdir -p "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/scripts"
cp -R contracts "$AIPDLC_ROOT/"
(
  cd "$AIPDLC_ROOT"
  git init -qb main
  git config user.name "Local example"
  git config user.email "example@example.invalid"
  printf 'knowledge/\n' > .gitignore
  printf '%s\n' '#!/bin/bash' 'test "$(cat result.txt)" = answer && echo verified' > scripts/check.sh
  chmod +x scripts/check.sh
  git add .
  git commit -qm seed
)
printf '%s\n' '#!/bin/bash' 'echo answer > result.txt' > "$AIPDLC_HARNESS"
chmod 700 "$AIPDLC_HARNESS"
aipdlc_demo() { bash "$cli" aipdlc "$@"; }
aipdlc_demo requirement add Report --by owner --criterion "Correct answer" --check scripts/check.sh --expected verified
aipdlc_demo task add Report --id T-DEMO --requirement REQ-001 --artifacts result.txt
aipdlc_demo plan
aipdlc_demo cycle --task T-DEMO
cat "$AIPDLC_ROOT/result.txt" "$AIPDLC_ROOT/knowledge/verdicts.jsonl"
```

Inspect the result before recording a decision. Only a human reviewer runs
the following commands. The example prepares a local branch and commit.

```bash
aipdlc_demo approve --task T-DEMO --by reviewer
aipdlc_demo pr --task T-DEMO --open=false
```

To request a retry, use `aipdlc_demo approve --task T-DEMO --by reviewer --refuse --reason retry`
before approval. Preserve the evidence. A later attempt has its own ID.
Changes that pass checks are delivered to the working tree before human
review. Review is required for completion and PR preparation.

## Owner policy and measured selection

Without an owner policy the executor runs offline. Supply a self-contained
worker with `AIPDLC_HARNESS`. The default command is `dsh`. The sandbox has
an allowlist of tools including Bash and Python. A program needing a separate
Node runtime or user configuration needs an adapted worker. The workspace
uses bounded temporary storage. CPU, address space and file limits apply
to processes. These limits do not provide aggregate cgroup accounting.

Set `AIPDLC_EXECUTION_POLICY` to an absolute file outside the project,
owned by the operator and protected with mode 0600. Adapt these example paths
and limits. The harness files must also be external and executable.

```json
{
  "project": "/srv/repo",
  "default": "local",
  "risk_bound": 50,
  "min_samples": 3,
  "noise": 0.05,
  "compare": true,
  "comparison_budget_usd": 0,
  "ways": [
    {"id":"local","harness":"/opt/team/local","risk":10,"network":false,"max_cost_usd":0},
    {"id":"candidate","harness":"/opt/team/candidate","risk":15,"network":false,"max_cost_usd":0}
  ]
}
```

Use `bash dev.sh aipdlc choose --task T-DEMO` to inspect the decision.
The owner can select an allowed candidate with `cycle --way candidate --task T-DEMO`.
Labelled work is compared within the same labels and environment. Unlabelled
work uses the same task ID. Changed route definitions exclude older observations.
The default remains in place with insufficient data or a difference inside
the noise threshold. Extra checks share the initial snapshot. They cannot
deliver files or approve a task.

A network route additionally needs `network: true`, a `route`, a matching
`model`, a positive `max_cost_usd`, an external `broker` executable and
`cycle --network --timeout 600`. The session limit is fifteen minutes.
The broker reads one JSON line containing `version`, `run_id`, `nonce`,
`route`, `model`, `max_cost_usd`, `expires_at` and `socket`. It opens the
Unix socket and echoes those fields with `scoped: true`. The broker keeps
the temporary credential and enforces expiry and spend. The worker gets
`AIPDLC_PROVIDER_SOCKET` with no direct network access. A comparison reserves
its upper bound in the policy's adjacent `.reservations.jsonl` ledger before
launch. Reservations survive failures. The budget covers extra comparisons.
It is separate from the cost ceiling for the primary run.

Rebuild the project receipt on a host with Docker and kind.

```bash
python3 tests/ci/verify_aipdlc.py
```

`bash scripts/check-aipdlc-evidence.sh` checks its
recorded commands, outcomes and source digests offline. The receipt relies on
the host that produced it. It carries no external signature. Cloud and
corporate profiles run locally. Only kind exercises a live cluster.

## The story: a bug that nobody had considered

An agent of the machine writes a plugin configuration. The plugin is
loaded twice — once from the newest version and once from the version
that is in the cache from the week before. The agent says nothing; the
list of the plugins shows the plugin twice, and the person of the
machine cannot tell whether the machine is broken or the plugin is.

**What is usually done:** the file of the cache is emptied by hand, the
machine works, and nobody writes down why it did not work. The next
machine that has the same week of the cache fails the same way.

**What the system of the machine does:**

```bash
# 1. The thing that went wrong is written down.
dev aipdlc incident add "The plugin DCP is loaded twice" \
  --severity high --source production \
  --symptom "The list of the plugins of the agent shows the plugin twice" \
  --scenario "The cache of the plugins is not cleaned when the version changes"

# 2. The lesson is proposed out of the incident.
dev aipdlc lesson propose --incident INC-001 \
  --title "The cache of the plugins is cleaned before the configuration is written" \
  --lesson "Before the configuration of the agent is written, the cache of the plugins is cleaned: the cache holds the newest version and the old one" \
  --checklist "The cache of the plugins is cleaned before the configuration of the agent is written" \
  --rules "Check that the cache of the plugins does not hold two versions of one plugin" \
  --applies-to plugins config

# 3. The lesson waits for a person.
dev aipdlc lesson list
```

The lesson is a **candidate** until a person reads it. The person of
the machine reads it and confirms it:

```bash
dev aipdlc lesson approve L-001 --by "the person of the machine"
```

**What happened:** the lesson entered the registry of the lessons, the
checklist of the machine grew by the item of the lesson, the rules of the
machine grew by the rule of the lesson, and the incident remembered the
lesson it gave and was marked as resolved.

The lesson is now in the tree of the project. It travels with it, it is
reviewed with it, and the next machine of the team has it.

**When the person does not agree:**

```bash
dev aipdlc lesson reject L-001 --by "the person of the machine" \
  --reason "The cache is cleaned by the harness itself; the rule would be wrong"
```

The refusal is kept with the reason. The memory of the machine does
not contradict itself: the gate of the memory checks that a lesson that
nobody confirmed is not in the registry of the lessons.

## The story: the work of the week

The person of the machine writes the tasks down. The priority is the
order — the smaller the number, the earlier the task is taken.

```bash
dev aipdlc task add "Fix the double load of the plugin" --priority 50 --labels plugins
dev aipdlc task add "Update the documentation of the installer" --priority 20 --depends T-001
dev aipdlc task add "Check the budget of the month" --priority 90 --labels budget
```

The plan is read out of the tasks every time it is asked for:

```bash
dev aipdlc plan
```

```
order
    1. T-001      p50    no history   Fix the double load of the plugin
 !  2. T-002      p20    no history   Update the documentation of the installer   (after T-001)
    3. T-003      p90    no history   Check the budget of the month
total: unknown — the machine has no history of every kind of task yet
```

The `!` marks the task that waits for a wall. The forecast says "no
history" because the machine has not done a task of that kind yet — it
does not make a number up.

**The person changes their mind about what matters:**

```bash
dev aipdlc task prioritize T-003 --priority 1
```

The order changes at once. The order is not stored anywhere: it is read
from the tasks, and the tasks are the truth.

## The story: the work is done and verified

The work is done by the executor of the machine — the harness, which
knows the skills and the plugins of the machine:

```bash
dev aipdlc run --task T-001
```

The run is written down, the task is marked as done, and the history
grows. The forecast of the next task of that kind comes out of the
history.

**The verdict** is made by the checks of the project — the gates that
already run in the pipeline — and by the machine, and not by the model
that did the work:

```bash
core/bin/aipdlc verify --task T-001
```

```
V-T-001 R-T-001: pass
  pass   version                      version-consistency: OK (16.2.1)
  pass   knowledge                    the memory of the machine contradicts nothing
  pass   bash-3.2                     the shell of a machine of Apple reads every file
```

## The story: the whole engineering cycle

The cycle is the path from a requirement to a result that a person
accepted. It runs on one machine, without a paid service and without a
cluster.

### 1. The requirement is written down.

```bash
aipdlc requirement add "The report of the week, not of the day" \
  --description "The client asked for the week" \
  --by "the person of the machine" \
  --criterion "the report has the week" \
  --check "scripts/check-report-week.sh"
```

The requirement carries the criterion that says what "done" means, and
the criterion names **a check that can be run**. The presence of a file
is not the proof of a criterion: "the authorisation works when the token
expires" cannot be proved by the existence of `auth.go`.

### 2. The task carries the requirement.

The task says how the work is done, and the requirement says why. The
criteria of the requirement are proved by the work of the task.

### 3. The cycle runs the work and checks it.

```bash
aipdlc cycle --task T-001
```

The cycle runs the agent, runs the checks of the project, checks every
criterion by its own check, collects the evidence, and leaves the task
**waiting for a person**.

The work that the checks proved is not done yet:

```
V-T-001: pass
  pass   version         version-consistency: OK (17.0.0)
  pass   knowledge       knowledge-consistency: OK
  pass   AC-001          the check is green
  the task T-001 is awaiting_approval
  a person must approve it: aipdlc approve --task T-001 --by <person>
```

### 4. A person approves.

```bash
aipdlc approve --task T-001 --by "the person of the machine"
```

Now the task is `done`, the requirement is `done`, and the history of the
machine learns the time of the work — and only then. A forecast that
counts the work that nobody accepted is a forecast of the work that was
thrown away.

### 5. The evidence says what was found.

Every artifact, every answer of a check and every answer of a criterion
becomes evidence with a digest, a method and a trustworthiness:

| Trust | What it means |
|---|---|
| `verified` | the answer of a check that ran |
| `unverified` | a check that was needed and did not run |
| `claimed` | the word of a person or of the agent |

The person of the machine reads them in the panel, in the card **The
Evidence of the Work**.

### 6. The work leaves the machine as a pull request.

```bash
aipdlc pr --task T-001
```

The body of the pull request is written for the person who reads it:

- **What was asked for** — the requirement and the task.
- **What was done** — the files the work changed.
- **How it was checked** — every check of the project and its answer.
- **The criteria of the requirement** — each criterion and whether it was proved.
- **The evidence of the work** — every evidence, what it proves and how much it is worth.
- **Who accepted it** — the person and the moment.
- **What was not done** — the criteria that name no check, the places the work touches, the artifacts that were not left.

The last part is the one a machine usually leaves out, and it is the one
a person wants: the skipping is exactly what the reader wants to know
about.

The system does not open the pull request — the forge of the organization
opens it. The system makes the branch, the commit and the body:

```
PR-T-001: The report of the week
  the branch: aipdlc/T-001 → main
  the commit: 3c3cfdd
  the body: knowledge/pull-requests/PR-T-001.md
  the files: 3
  the evidence: 12
  the forge of the organization opens the pull request:
    gh pr create --base main --title "The report of the week" --body-file ...
```

This is the principle of the integration over the replacement: AIPDLC does
not build a second GitHub.

**The forge of the organization opens it.**

The registry of the forges is `src/data/forges.json`, and every forge
says how the pull request is opened — a command of the organization, or a
tool of an MCP server:

```json
{
  "id": "FG-GITHUB",
  "name": "GitHub",
  "protocol": "command",
  "command": "gh pr create --base {base} --head {branch} --title {title} --body-file {body}",
  "enabled": true
}
```

A forge that is disabled is not a problem of the machine: it is a choice
of the organization. A machine with **no** forge at all is still a
machine that makes the work — it prints what the person of the machine
must do by hand.

## The release

**A release is a task.** Not a button and not a ritual: the same work of
the machine as everything else — a requirement, criteria that say what
"done" means, an attempt, evidence, and a person who accepted it.

What is different is that the release carries **what goes out into the
world**, and that what goes out can be **taken back**.

```bash
aipdlc release prepare --title "The release of the week" \
  --version 1.2.3 --artifacts "dist/the-image.tar.gz,dist/the-sbom.json" \
  --rollback-method previous-version --rollback-ref 1.2.2
```

The release carries three things:

| What | What it says |
|---|---|
| the artifact | what goes out, with the digest that says what it is |
| the attestation | the statement that what goes out is what was checked: the digest of the whole set, the checks that verified it, the evidence behind it |
| the rollback | how it is taken back — and the release that has none says so |

The attestation is checked against the **file**, and not against the
record: a thing that changed after the attestation was not checked, and
the release says so.

```bash
aipdlc release verify                     # are the things the ones that were checked?
aipdlc release approve --by "the person"  # nothing goes out without a person
aipdlc release rollback --by "the person" # and it can be taken back
```

**The release that nobody could take back is the release that nobody
should have made**, and the machine says it *before* the release goes
out — not after the incident.

## Did the machine pay

```bash
aipdlc measure
```

The system that makes the work must say whether the work was worth
making. The measures are not the volume of the work — the number of
tasks, the number of lines, the number of tokens — but the outcome:

| Measure | What it says |
|---|---|
| the lead time | how long the work waited from the moment it was wanted to the moment it was accepted |
| the cycle time | how long the work itself took |
| the review latency | how long the work waited for a person |
| the rework | how much of the work had to be done again |
| the defect escape | how much of the work came back as a defect |
| the cost of an outcome | what the work cost, in tokens, in seconds and in money |
| the business outcome | what the work brought to the organization |

The times are the **medians**, and not the averages: the work that took
a day does not decide what the work of the week costs, and a forecast
built on the average is a forecast that nobody believes.

**The system must be able to say that the machine did not pay.** That is
the point of measuring at all — a system that can only report success is
a system that reports nothing. The report says "no" when:

- less than half of the outcomes were accepted;
- the cost of the work is not written down (the machine does not know
  the price of the model of the person, and a number that nobody wrote
  down is not a number);
- more than half of the outcomes had to be done again — the machine paid
  for the work twice.

The report of a machine that did not pay is not a failure of the
machine: it is the reason to change what the machine does.

## The machine answers through the protocol of the tools

**The machine is not only a command line.** The agents of the person — and
the trackers of the organization — ask the machine through the same
protocol they ask everything else.

```bash
aipdlc mcp-server
```

The machine answers the handshake, names the tools it has, and answers
each of them with the answer of the core and not with a second answer:

| Tool | What it says |
|---|---|
| `aipdlc_plan` | the order of the work, with the walls and the forecast |
| `aipdlc_tasks` | the tasks, with their state, their owner and their criteria |
| `aipdlc_requirements` | the requirements, with the criteria that say what "done" means |
| `aipdlc_rights` | the rights of the machine: what it may do on its own, and why |
| `aipdlc_measure` | the outcome of the work, and whether the machine paid |
| `aipdlc_incidents` | the incidents, with the observation that opened each of them |
| `aipdlc_releases` | the releases, with the attestation and the way back |

The server is registered in the configuration of the machine as `aipdlc`,
and it is the core of the machine that serves it: **one product in every
environment**.

## The way of working is chosen by what came of it

The machine does not choose by habit and not by the opinion of a person:
it chooses by **the result**.

```bash
aipdlc choose show      # which way would the machine take, and why
aipdlc choose model     # which model answers, and what it costs
```

Three rules, in this order:

- the **risk** comes first — a way that does more harm than another way
  is not chosen, whatever it brought;
- the **result** comes second — the way that made more good work wins;
- the **cost** comes last — between two ways that brought the same, the
  cheaper one wins.

A way that was **never tried** is named as a candidate and not chosen: the
machine does not guess, and the person of the machine says which way is
worth trying.

And the model is read out of the **registry** of the machine: a new model
is usable by the change of a configuration, without a change of the code.

## The rights of the machine

There is no single switch of autonomy. Every capability has its own
policy, and the policy of an operation is decided by the risk of that
operation: how ambiguous the task is, how much harm it may do, how
easily it can be undone, how well the assumptions are checked, how good
the confirmed competence of the executor is, and whether there is an
independent way to verify the result.

The work that touches the production of the product, the security of it
or its secrets is not done by the machine alone — it waits for a person,
and the machine says why.

**The rights are what your organization writes over that default.**

```bash
aipdlc rights show                       # what the machine runs by
aipdlc rights ask --capability deploy \
  --reason "the release goes through a person"
aipdlc rights allow --capability research
aipdlc rights refuse --capability network \
  --reason "the network of this organization is closed"
```

The rules are written in `src/data/rights.json`, and every rule carries
its reason: a rule that a person cannot explain to himself is a rule he
will not keep.

A rule may name the labels of the task it is about:

```bash
aipdlc rights ask --capability code --labels production \
  --reason "the code that touches the production is read by a person"
```

The rule of the organization outranks the matrix of the core — the matrix
is the default of the machine, and the rights are the rule of the people
who own it.

### 7. The work can be stopped at any moment.

```bash
aipdlc running --task T-001    # what is running now
aipdlc cancel --task T-001     # stop it
```

The work of an attempt is a group of processes of its own — the agent and
everything it started. The cancellation kills the group, not just the
agent: the compiler that outlives the run keeps the files of the project
open, and the test that outlives the run keeps the port.

The work that was stopped is not done and not failed — it was **stopped**,
and the person of the machine stopped it. The attempt that is made again
is a new attempt with its own identity, and the evidence of the first
attempt stays where it is.

## The rights of the machine

There is no single switch of autonomy. Every capability has its own
policy, and the policy of an operation is decided by the risk of that
operation: how ambiguous the task is, how much harm it may do, how
easily it can be undone, how well the assumptions are checked, how good
the competence of the executor is, and whether there is an independent
way to verify the result.

The work that touches the production of the product, the security of it
or its secrets is not done by the machine alone — it waits for a person,
and the machine says why.

## The same work in the cluster

The tasks are the same tasks, and they are the same protocol. A task
that says `executor: k8s` is done in the cluster:

```bash
kubectl apply -f task.yaml
kubectl get task -n aipdlc
```

```
NAME    PHASE   VERDICT   MESSAGE
t-001   done    pass      the work is done and the checks are green
```

The parity of the two places is a test, and not a promise:

```bash
bash tests/integration/test_aipdlc_parity.sh
```

## What the person of the machine sees

The panel shows the order of the work and the lessons of the machine:

- **What the Machine Will Do** — the task, the wall it waits for, the
  forecast.
- **What the Machine Learned** — which lessons are confirmed by a person
  and which are still guesses.

The panel reads the plan from the core of the system. The panel and the
console cannot disagree: they are the same program looking at the same
registry.

## The state of the machine, in one command

```bash
dev aipdlc status
```

The command says everything at once: how much work there is, how many
lessons were confirmed, how many wait for a person, how many incidents
are open, and the rules the machine works by.

```
The state of the machine:
  the work        3 task(s)
                 running 1, pending 2
  the lessons     2 confirmed, 1 waiting for a person
  the incidents   4, 1 open
  the rules       2 rule(s), 5 item(s) of the checklist
  the artifacts 7 of 9 promised file(s) are there

The lessons that wait for a person:
  L-004    Check that the plugin is installed once
  Confirm one with: aipdlc lesson approve <ID> --by <person>
```

The command **reads** the registry and does not change it: the state is
read, and a reading that changes what it reads is not a reading.

## The path from an issue to a lesson

The whole path, which the person walks in one go:

```bash
# 1. The person writes down what went wrong, in an issue of the project.
gh issue create --title "The plugin is installed twice" --body "..."

# 2. The machine takes the task from the issue.
dev aipdlc task add --from-issue 42 --priority 20

# 3. When the task is done and something went wrong again, the person
#    proposes a lesson out of an incident - and the incident comes from
#    the issue too.
dev aipdlc lesson propose --from-issue 43 \
  --title "Check that the plugin is installed once" \
  --lesson "The plugin is installed once, and the check sees it" \
  --checklist "The plugin is installed once"

# 4. The person confirms the lesson - and only then is it in the
#    memory of the machine.
dev aipdlc lesson approve L-001 --by "the person of the machine"

# A lesson written down in the cluster is confirmed there as well:
# The incident is written in the cluster where it happened, and the
# lesson comes from it; the name of the lesson is free in the cluster,
# and a lesson over a confirmed one is not written:
dev aipdlc incident add "Something went wrong" --severity high --in-cluster

# The lesson written in the cluster is confirmed there — and the
# confirmation resolves the incident that gave it:
dev aipdlc lesson approve l-042 --by "the person of the machine" --in-cluster

# 5. The check that grew out of the lesson is now in the checklist of
#    the machine and in the rules - and the gate of the memory watches
#    that they do not contradict each other.
```

Step 4 is the only one that needs the person: before it the lesson is
a **guess**.

## Where the work comes from

```bash
dev aipdlc source            # the sources and their state
dev aipdlc source --pull    # ask the sources and write their tasks
```

The sources are the places the work comes from: the tracker of the
issues, the tracker of the work, the queue of the builds. The source is
one protocol and many systems — the machine asks the source for the
tasks, and the source answers with tasks of the contract of the task.

The source of the person — the tasks the person writes down — is never
switched off. The others are switched on by the decision of the person.

The source that did not answer is **named in the line of the source**,
and the work of the machine goes on: the source is asked again.

## The memory travels between the places

```bash
dev aipdlc sync --direction push   # from the machine to the cluster
dev aipdlc sync --direction pull   # from the cluster to the machine
```

Only the lessons that a person confirmed cross the border: a candidate
is a guess, and a guess does not enter the registry of the lessons when
it comes back. The person who confirmed the lesson travels with it.

The lesson that came from the cluster is **applied here**: the checklist
of the machine grows, and the rule of the lesson is written down. A
lesson that is applied twice is applied once.

Where there is no cluster the command says so plainly: the memory of
the machine did not travel.

## The plan explains itself

```bash
dev aipdlc plan --explain
```

Every task says why it is where it is: the priority is the order, the
walls are the waits, and the forecast is what the history of the machine
says. The spread of the history is visible too: "the machine expects 4
minutes (the history spreads from 3 to 5 minutes)".

A plan that cannot be explained is a plan that cannot be trusted.

## The bounds

- A lesson is confirmed by a person. There is no path that confirms it
  without one, and that is on purpose.
- The forecast is only as good as the history.
- The operator of the cluster is a prototype: it runs the tasks, and it
  does that.
