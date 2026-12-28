#!/usr/bin/env bash
# Exercise the isolated release pilot. All reviewers below are test fixtures.
set -euo pipefail
bin="$(realpath "$1")"
dir="$(mktemp -d)"
id=''
pilot_docker() {
  docker --host unix:///var/run/docker.sock "$@"
}
cleanup_release_trial() {
  if [[ "$id" =~ ^[0-9a-f]{64}$ ]]; then
    pilot_docker rm -f "$id" >/dev/null
  fi
  rm -rf "$dir"
}
trap cleanup_release_trial EXIT
reject() {
  if "$@" >"$dir/rejection.log" 2>&1; then
    echo "Unexpected acceptance of $*" >&2
    exit 1
  fi
}
export AIPDLC_ROOT="$dir/project" AIPDLC_HARNESS="$dir/builder.sh"
unset AIPDLC_EXECUTION_POLICY
mkdir -p "$AIPDLC_ROOT"/{src/data,knowledge,scripts}
cp -r contracts "$AIPDLC_ROOT/"
cp src/data/alarms.json "$AIPDLC_ROOT/src/data/"
mkdir -p "$AIPDLC_ROOT/tests/ci"
cp tests/ci/validate_records.py "$AIPDLC_ROOT/tests/ci/"
cd "$AIPDLC_ROOT"
pilot_docker image inspect alpine:3 >/dev/null
printf '%s\n' '{"providers":{"fixture":{"model":"offline","api_key_env":"FIXTURE_KEY"}}}' >src/data/providers.json
printf '%s\n' '{"defaults":{"default_provider":"fixture","fallback_chain":[]}}' >src/data/routing.json
printf '%s\n' '{"version":1,"rules":[{"capability":"deploy","decision":"ask"}]}' >src/data/rights.json
for gate in check-version-consistency check-knowledge-consistency check-bash-compat check-doc-counts check-tool-versions; do
  printf '#!/bin/sh\nset -eu\ntest -s contracts/task.schema.json\n' >"scripts/$gate.sh"
done
for name in baseline next; do
  printf '#!/bin/sh\nset -eu\ngrep -x "%s" "A-%s.html"\n' "$name" "$name" >"scripts/$name.sh"
  cat >>knowledge/tasks.jsonl <<TASK
{"id":"T-$name","priority":10,"title":"Build $name","status":"proposed","artifacts":["A-$name.html"],"criteria":[{"id":"AC-001","required":true,"text":"Serve $name","check":"scripts/$name.sh","expected":"$name"}]}
TASK
done
chmod 700 scripts/*.sh
for name in baseline next; do
  printf '#!/bin/sh\nset -eu\necho "%s" > "A-%s.html"\n' "$name" "$name" >"$AIPDLC_HARNESS"
  chmod 700 "$AIPDLC_HARNESS"
  "$bin" cycle --task "T-$name" --route fixture
  "$bin" approve --task "T-$name" --by fixture-reviewer
  rollback=empty
  if [ "$name" = next ]; then rollback=REL-baseline; fi
  "$bin" release prepare --title "$name" --version "$name" --tasks "T-$name" --artifacts "A-$name.html" \
    --rollback-method docker-pilot --rollback-ref "$rollback"
  reject "$bin" release deploy --id "REL-$name" --target docker-pilot
  "$bin" release approve --id "REL-$name" --by fixture-reviewer
done
"$bin" release show --id REL-next --json | jq -e '.status=="approved" and (.released_at==null)'
candidate=(--id REL-next --target docker-pilot)
probe=(watch probe --release REL-next --signal pilot_http --json)
echo 'evil' >A-next.html
reject "$bin" release deploy "${candidate[@]}"
echo 'next' >A-next.html
reject "$bin" release deploy --id REL-next
"$bin" release deploy "${candidate[@]}" --json >"$dir/release.json"
id="$(jq -er .deployment.id "$dir/release.json")"
test "$(pilot_docker inspect -f '{{.HostConfig.NetworkMode}}' "$id")" = none
echo 'different source' >A-next.html
sed -i 's/"ask"/"refuse"/' src/data/rights.json
reject "$bin" release running "${candidate[@]}"
sed -i 's/"refuse"/"ask"/' src/data/rights.json
"$bin" release running "${candidate[@]}" --json | jq -e '.verified and .running.task_ref=="T-next"'
reject "$bin" watch --signal pilot_http --observed 0% --release REL-next
pilot_docker exec "$id" ln -sf previous /site/index.html
reject "$bin" release running "${candidate[@]}"
reject "$bin" "${probe[@]}"
pilot_docker exec "$id" rm /site/index.html
"$bin" "${probe[@]}" | jq -e '.status=="pending"'
pilot_docker exec "$id" ln -s candidate /site/index.html
"$bin" "${probe[@]}" | jq -e '.status=="healthy"'
pilot_docker exec "$id" rm /site/index.html
"$bin" "${probe[@]}" | jq -e '.status=="pending"'
sleep 2
proposal="$("$bin" "${probe[@]}" | jq -er 'select(.status=="proposed") | .id')"
test -n "$proposal"
pilot_docker exec "$id" ln -s candidate /site/index.html
reject "$bin" watch confirm --proposal "$proposal" --owner fixture-oncall --by fixture-operator
pilot_docker exec "$id" rm /site/index.html
"$bin" "${probe[@]}" | jq -e '.status=="pending"'
old="$proposal"
reject "$bin" watch monitor --release REL-next --signal pilot_http --interval 20s
"$bin" watch monitor --release REL-next --signal pilot_http --samples 3 --interval 1s --json > "$dir/observations"
proposal="$(jq -ser 'last | select(.status=="proposed") | .id' "$dir/observations")"
test "$old" != "$proposal"
reject "$bin" watch confirm --proposal "$old" --owner fixture-oncall --by fixture-operator
test ! -s knowledge/incidents.jsonl
test "$(wc -l <knowledge/tasks.jsonl)" -eq 2
confirm=(watch confirm --proposal "$proposal" --owner fixture-oncall)
reject "$bin" "${confirm[@]}"
"$bin" "${confirm[@]}" --by fixture-operator --json | jq -e '.status=="confirmed"'
reject "$bin" "${confirm[@]}" --by fixture-operator
"$bin" "${probe[@]}" | jq -e '.status=="confirmed"'
test "$(wc -l <knowledge/incidents.jsonl)" -eq 1
test "$(wc -l <knowledge/tasks.jsonl)" -eq 3
jq -e '.release_ref=="REL-next" and .task_refs==["T-ALARM-pilot-http"]' knowledge/incidents.jsonl
tail -1 knowledge/tasks.jsonl | jq -e '.owner=="fixture-oncall" and .depends_on==["T-next"] and .release_ref=="REL-next"'
"$bin" plan | grep 'T-ALARM-pilot-http'
reject "$bin" release rollback --by fixture-reviewer --id REL-next
"$bin" release rollback "${candidate[@]}" --by fixture-reviewer --json | jq -e '.verified and .running.release_ref=="REL-baseline"'
"$bin" release running --id REL-baseline --target docker-pilot --json | jq -e '.running.task_ref=="T-baseline"'
reject "$bin" "${probe[@]}"
test "$(pilot_docker exec "$id" wget -qO- http://127.0.0.1:8080/index.html)" = baseline
python_bin=python3
if ! python3 -c 'import jsonschema' 2>/dev/null && [ -x /usr/bin/python3 ]; then
  python_bin=/usr/bin/python3
fi
"$python_bin" tests/ci/validate_records.py
echo 'PASS: isolated deployment, wrong build rejection, sustained alarm, explicit confirmation, verified rollback'
