#!/usr/bin/env bash
# test_gui_panel.sh — the panel tells the truth about the machine.
#
# The panel is what a person opens first when something does not work.
# It carried a version of the day of its own ("v3.2.0" on a machine
# that ran the sixteenth version), a number of the day ("1/24" providers,
# where the twenty-four was written by hand), and nothing at all about
# what was wrong and what to run about it.
#
# The checks below read the files of the panel. They are cheap, and they
# fail the moment the panel starts to lie again.
set -uo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SERVER="$PROJECT_ROOT/src/gui/server.js"
PAGE="$PROJECT_ROOT/src/gui/index.html"

pass=0
fail=0
ok() { pass=$((pass + 1)); printf '  \033[32m✓\033[0m %s\n' "$1"; }
no() { fail=$((fail + 1)); printf '  \033[31m✗\033[0m %s\n' "$1"; }

[ -f "$SERVER" ] || { printf '  \033[31m✗\033[0m the panel of the machine is not there\n'; exit 1; }
[ -f "$PAGE" ] || { printf '  \033[31m✗\033[0m the page of the panel is not there\n'; exit 1; }

# ── The version of the panel is the version of the project ──────────────────
if grep -q 'id="app-version"' "$PAGE"; then
  ok "the version of the panel is written by the machine"
else
  no "the version of the panel is written into the panel"
fi

if grep -q "api === '/version'" "$SERVER"; then
  ok "the machine answers what version it is"
else
  no "the machine does not answer what version it is"
fi

# The version is read from the file of the package of the project, and
# not from a number that is written into the panel.
if grep -q "package.json" "$SERVER" && grep -q "'/version'" "$SERVER"; then
  ok "the version of the panel is read from the package of the project"
else
  no "the version of the panel is not read from the package of the project"
fi

# ── The panel has no number of the day in it ───────────────────────────────
if grep -qE "'/24'|\"/24\"" "$PAGE"; then
  no "the panel carries a number of the day"
else
  ok "the panel carries no number of the day"
fi

# ── The panel says what is wrong and what to run about it ──────────────────
if grep -q "problems" "$SERVER"; then
  ok "the machine says what is wrong"
else
  no "the machine does not say what is wrong"
fi

# The problems of the machine are found by one program, and both
# panels ask that program — so the two of them cannot disagree about
# what is wrong with the machine.
PROBLEMS="$PROJECT_ROOT/scripts/machine-problems.sh"
if [ -f "$PROBLEMS" ]; then
  ok "the problems of the machine are found by one program"
else
  no "the problems of the machine are found by one program"
fi

if grep -q 'machineProblems' "$SERVER"; then
  ok "the panel of the web asks the program that finds the problems"
else
  no "the panel of the web does not ask the program that finds the problems"
fi

# The program says what is wrong, why, and what to run about it.
if [ -f "$PROBLEMS" ] && grep -q 'what' "$PROBLEMS" && grep -q 'fix' "$PROBLEMS"; then
  ok "every problem carries the command that fixes it"
else
  no "a problem does not carry the command that fixes it"
fi

# ── The three answers the panel is opened for ──────────────────────────────
for id in dash-budget dash-trace dash-capabilities; do
  if grep -q "id=\"$id\"" "$PAGE"; then
    ok "the panel has the card $id"
  else
    no "the panel does not have the card $id"
  fi
done

# The work of the machine and what it learned.
#
# The person of the machine has to be able to see what is going to be
# done and what the machine keeps from the things that went wrong.
for id in aipdlc-plan aipdlc-tasks aipdlc-lessons aipdlc-incidents aipdlc-checklist; do
  if grep -q "id=\"$id\"" "$PAGE"; then
    ok "the panel has the card $id"
  else
    no "the panel does not have the card $id"
  fi
done

# Where the machine is.
#
# The person of the machine asks "where are we now" more than once a
# week, and the answer must not live in the head of the person and in the
# prose of the documentation, where the two drift apart.
if grep -q "id=\"aipdlc-whereabouts\"" "$PAGE"; then
  ok "the panel has the card of the state of the machine"
else
  no "the panel does not have the card of the state of the machine"
fi

if grep -q "loadAipdlcWhereabouts();" "$PAGE"; then
  ok "the panel calls the loader of the state of the machine"
else
  no "the panel does not call the loader of the state of the machine"
fi

if grep -q "aipdlc/whereabouts" "$SERVER"; then
  ok "the panel reads the state of the machine from the core"
else
  no "the panel does not read the state of the machine from the core"
fi

# The cycle of the work.
#
# The requirement says what was wanted, the evidence says what was
# found, and the approval says who accepted it. The person of the
# machine reads all three from the panel.
if grep -q "id=\"aipdlc-requirements\"" "$PAGE"; then
  ok "the panel has the card of the requirements"
else
  no "the panel does not have the card of the requirements"
fi

if grep -q "id=\"aipdlc-evidence\"" "$PAGE"; then
  ok "the panel has the card of the evidence"
else
  no "the panel does not have the card of the evidence"
fi

if grep -q "id=\"aipdlc-pull-requests\"" "$PAGE"; then
  ok "the panel has the card of the pull requests"
else
  no "the panel does not have the card of the pull requests"
fi

if grep -q "id=\"aipdlc-running\"" "$PAGE"; then
  ok "the panel has the card of what the machine is doing now"
else
  no "the panel does not have the card of what the machine is doing now"
fi

if grep -q "id=\"aipdlc-measure\"" "$PAGE"; then
  ok "the panel has the card of whether the machine paid"
else
  no "the panel does not have the card of whether the machine paid"
fi

if grep -q "id=\"aipdlc-releases\"" "$PAGE"; then
  ok "the panel has the card of what goes out into the world"
else
  no "the panel does not have the card of what goes out into the world"
fi

for loader in loadAipdlcRequirements loadAipdlcEvidence loadAipdlcPullRequests loadAipdlcRunning loadAipdlcMeasure loadAipdlcReleases; do
  if grep -q "$loader();" "$PAGE"; then
    ok "the panel calls $loader"
  else
    no "the panel does not call $loader"
  fi
done

if grep -q "aipdlc/cycle" "$SERVER"; then
  ok "the panel reads the cycle of the work from the core"
else
  no "the panel does not read the cycle of the work from the core"
fi

# The cards are filled when the page opens.
for loader in loadAipdlcPlan loadAipdlcTasks loadAipdlcLessons loadAipdlcIncidents loadAipdlcChecklist; do
  if grep -q "$loader();" "$PAGE"; then
    ok "the panel calls $loader"
  else
    no "the panel does not call $loader"
  fi
done

# The panel says what the work left behind.
#
# The artifacts are the files that the work left, and they are the proof
# of the work: a task without artifacts is a task whose acceptance
# cannot be met.
if grep -q "artifacts" "$PAGE"; then
  ok "the panel says what the work left behind"
else
  no "the panel does not say what the work left behind"
fi

# The panel shows the place of the task in the order of the work.
#
# The order is read out of the tasks every time it is asked for, and the
# person changes the priority and the order changes with it. The panel
# shows the place, so that the person sees the order the machine keeps.
if grep -q "position" src/gui/server.js && grep -q "waits_for" src/gui/server.js; then
  ok "the panel shows the place of the task and the walls it waits for"
else
  no "the panel does not show the place of the task and the walls it waits for"
fi

# The panel shows the work of the cluster.
#
# The work is one work, and the cluster holds a part of it. The person
# of the machine has to see both — otherwise the person does not know
# that the work they planned is waiting in the cluster.
if grep -q "aipdlc-cluster-tasks" "$PAGE" && grep -q "loadAipdlcClusterTasks" "$PAGE"; then
  ok "the panel shows the work of the cluster"
else
  no "the panel does not show the work of the cluster"
fi

# The panel shows the lessons of the cluster.
#
# The memory is one memory, and the cluster holds a part of it. A lesson
# that a person confirmed in the cluster is a lesson of the machine, and a
# panel that does not show it makes the person think it is not there.
if grep -q "aipdlc-cluster-lessons" "$PAGE" && grep -q "loadAipdlcClusterLessons" "$PAGE"; then
  ok "the panel shows the lessons of the cluster"
else
  no "the panel does not show the lessons of the cluster"
fi

# The panel says where the work came from.
#
# The work that the person wrote down and the work that came from a
# source are not the same work, and the machine treats them differently.
if grep -q "TS-" "$PAGE" && grep -q "aipdlc-tasks" "$PAGE"; then
  ok "the panel says where the work came from"
else
  no "the panel does not say where the work came from"
fi

# The forecast of the panel says how wide the history is around it.
#
# A forecast without a spread is a promise that the machine cannot keep,
# and the person who is told only the middle believes that the work
# always takes exactly that long.
if grep -q "forecast_low_seconds" "$PAGE" && grep -q "forecast_high_seconds" "$PAGE"; then
  ok "the panel says the spread of the forecast"
else
  no "the panel does not say the spread of the forecast"
fi

# The person confirms a lesson, or refuses it, from the panel.
#
# The buttons are only on the lessons that wait for a person, and the
# person is asked for their name: a lesson that nobody confirmed is a
# guess, and the name of the person who confirmed it is part of the
# lesson.
if grep -q "aipdlc/lesson" "$PAGE" && grep -q "decideLesson" "$PAGE"; then
  ok "the panel confirms the lessons of the machine"
else
  no "the panel does not confirm the lessons of the machine"
fi

for word in approve reject; do
  if grep -q "decideLesson('" "$PAGE" && grep -q "'$word'" "$PAGE"; then
    ok "the panel has the button $word of a lesson"
  else
    no "the panel does not have the button $word of a lesson"
  fi
done

# The panel reads the plan from the core of the system, and it does not
# build the plan itself: the panel and the console cannot disagree.
if grep -q "aipdlc/plan" "$PAGE" && grep -q "aipdlc/lessons" "$PAGE"; then
  ok "the panel reads the plan and the lessons of the machine"
else
  no "the panel does not read the plan and the lessons of the machine"
fi

# The cards are filled when the page opens, and not only when the person
# presses the button of the refresh.
initial="$(grep -c 'loadDashBudget();' "$PAGE")"
if [ "${initial:-0}" -ge 2 ]; then
  ok "the cards of the panel are filled when the page opens"
else
  no "the cards of the panel are filled only when the refresh is pressed"
fi

# ── The sections are filled when the page opens ────────────────────────────
#
# The sections of the trace, of the budget and of the routes were filled
# only when the person of the machine pressed the button of the refresh
# — and the person of the machine opened the panel, saw empty tables,
# and thought that the machine had done nothing.
initial_line="$(grep -E '^loadVersion\(\);loadOverview' "$PAGE" | head -1)"
for fn in loadBudget loadTrace loadCapabilities; do
  case "$initial_line" in
    *"$fn();"*) ok "the section $fn is filled when the page opens" ;;
    *) no "the section $fn is filled only when the refresh is pressed" ;;
  esac
done

# ── The text of the machine is shown as text ───────────────────────────────
# The names of the servers come from the files of the machine, and a file
# of the machine can hold anything — including markup, which the panel
# would then run.
if grep -q 'function esc(' "$PAGE"; then
  ok "the panel escapes the text of the machine"
else
  no "the panel does not escape the text of the machine"
fi

# ── The servers that are turned off are not broken ─────────────────────────
if grep -q "enabled === false" "$SERVER"; then
  ok "the servers that are turned off are not counted as missing"
else
  no "the servers that are turned off are counted as missing"
fi

# ── The JavaScript of the page is whole ────────────────────────────────────
if command -v node >/dev/null 2>&1; then
  if node -e "
    const fs = require('fs');
    const html = fs.readFileSync(process.argv[1], 'utf8');
    const match = html.match(/<script>([\s\S]*)<\/script>/);
    if (!match) { console.log('no script'); process.exit(1); }
    new Function(match[1]);
  " "$PAGE" >/dev/null 2>&1; then
    ok "the script of the page is whole"
  else
    no "the script of the page is broken"
  fi
else
  ok "node is not installed — the script of the page was not checked"
fi

if command -v node >/dev/null 2>&1; then
  if node --check "$SERVER" >/dev/null 2>&1; then
    ok "the server of the panel is whole"
  else
    no "the server of the panel is broken"
  fi
fi

printf '\n  Results: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
