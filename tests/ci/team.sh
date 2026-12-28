#!/usr/bin/env bash
# Exercise the CLI with disposable PostgreSQL databases and synthetic records only.
set -euo pipefail
bin="$(realpath "$1")"
cd "$(dirname "$0")/../.."
endpoint="${DOCKER_HOST:-}"
if [ -n "${DOCKER_CONTEXT:-}" ] || [ -z "$endpoint" ]; then
  endpoint="$(docker context inspect --format '{{.Endpoints.docker.Host}}')"
fi
case "$endpoint" in
  unix:///*) ;;
  *) echo 'A local Docker socket is required' >&2; exit 1 ;;
esac
umask 077
dir="$(mktemp -d)"
export TEAM_DB_CONTAINER='' PGUSER=postgres
remove_db() {
  if [ -n "$TEAM_DB_CONTAINER" ]; then
    docker rm -f "$TEAM_DB_CONTAINER" >/dev/null
    TEAM_DB_CONTAINER=''
  fi
}
trap 'remove_db; rm -rf "$dir"' EXIT
cat > "$dir/psql" <<'CLIENT'
#!/usr/bin/env bash
# A private socket, with per-attempt diagnostics so an outage cannot count as a conflict.
set -euo pipefail
if [ -n "${TEST_DB_ERRORS:-}" ]; then exec 2>"$TEST_DB_ERRORS"; fi
exec docker exec -i "$TEAM_DB_CONTAINER" psql -U "$PGUSER" -d postgres "$@"
CLIENT
chmod 700 "$dir/psql"
export PATH="$dir:$PATH"
unset TEST_DB_ERRORS
start_db() {
  local i
  TEAM_DB_CONTAINER="$(docker run -d --pull=never --rm --network none \
    -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine)"
  # The image temporarily starts a server during init. Wait for the final process.
  for i in {1..60}; do
    if docker exec "$TEAM_DB_CONTAINER" sh -c 'test "$(cat /proc/1/comm)" = postgres && pg_isready -U postgres' \
        >/dev/null 2>&1; then break; fi
    sleep 1
  done
  psql -X -v ON_ERROR_STOP=1 < deploy/aipdlc/team.sql >/dev/null
  psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
CREATE ROLE alice LOGIN IN ROLE aipdlc_writer;
CREATE ROLE bob LOGIN IN ROLE aipdlc_writer;
CREATE ROLE carol LOGIN IN ROLE aipdlc_writer;
CREATE ROLE viewer LOGIN IN ROLE aipdlc_reader;
SQL
  test "$(psql -XAtqc 'SELECT count(*) FROM aipdlc.history')" = 0
}
new_copy() {
  mkdir -p "$dir/$1/knowledge"
  cp -R contracts "$dir/$1/"
}
task() {
  printf '{"id":"T-%s","title":"Synthetic task %s","priority":10,"status":"proposed"}\n' "$1" "$1"
}
deny_reader() {
  local root="$1" revision="$2"
  if PGUSER=viewer AIPDLC_ROOT="$root" TEST_DB_ERRORS="$dir/reader.err" "$bin" team push --revision "$revision"; then
    exit 1
  fi
  grep -Fq 'permission denied for function publish' "$dir/reader.err"
}
snapshot() {
  psql -XAt -v ON_ERROR_STOP=1 -c \
    'SELECT revision,author,committed_at,snapshot FROM aipdlc.history ORDER BY revision'
}
start_db
writers=(alice bob carol)
for person in "${writers[@]}"; do new_copy "$person"; done
task seed > "$dir/alice/knowledge/tasks.jsonl"
test "$(PGUSER=alice AIPDLC_ROOT="$dir/alice" "$bin" team push --revision 0)" = 'revision 1'
for person in bob carol; do
  test "$(PGUSER=viewer AIPDLC_ROOT="$dir/$person" "$bin" team pull)" = 'revision 1'
  cmp "$dir/alice/knowledge/tasks.jsonl" "$dir/$person/knowledge/tasks.jsonl"
done
deny_reader "$dir/bob" 1
pids=()
for person in "${writers[@]}"; do
  task "$person" >> "$dir/$person/knowledge/tasks.jsonl"
  cp "$dir/$person/knowledge/tasks.jsonl" "$dir/$person.before"
  (
    export PGUSER="$person" AIPDLC_ROOT="$dir/$person" TEST_DB_ERRORS="$dir/$person.err"
    if "$bin" team push --revision 1 > "$dir/$person.out"; then
      test "$(cat "$dir/$person.out")" = 'revision 2'
    else
      test "$?" = 1
      grep -Fq 'Revision conflict' "$dir/$person.err"
      echo conflict > "$dir/$person.out"
    fi
  ) &
  pids+=("$!")
done
for pid in "${pids[@]}"; do wait "$pid"; done
test "$(psql -XAtqc 'SELECT count(*) FROM aipdlc.history')" = 2
test "$(psql -XAtqc 'SELECT author FROM aipdlc.history WHERE revision=1')" = alice
winner="$(psql -XAtqc 'SELECT author FROM aipdlc.history WHERE revision=2')"
test "$(cat "$dir/$winner.out")" = 'revision 2'
for person in "${writers[@]}"; do
  if [ "$person" != "$winner" ]; then
    test "$(cat "$dir/$person.out")" = conflict
    if PGUSER="$person" AIPDLC_ROOT="$dir/$person" "$bin" team pull 2>"$dir/$person.pull"; then exit 1; fi
    grep -Fq 'local changes protected' "$dir/$person.pull"
  fi
  cmp "$dir/$person.before" "$dir/$person/knowledge/tasks.jsonl"
done
echo 'PASS: PostgreSQL revision conflict, reader denial, actor history and local protection'

snapshot > "$dir/before"
PGUSER=viewer "$bin" team history > "$dir/history"
docker exec "$TEAM_DB_CONTAINER" pg_dump -U postgres -d postgres --format=custom --data-only \
  --table=aipdlc.history > "$dir/archive"
remove_db
start_db
docker exec -i "$TEAM_DB_CONTAINER" pg_restore -U postgres -d postgres --single-transaction \
  --exit-on-error --data-only < "$dir/archive"
snapshot > "$dir/after"
cmp "$dir/before" "$dir/after"
PGUSER=viewer "$bin" team history > "$dir/history.restored"
cmp "$dir/history" "$dir/history.restored"
new_copy restored
export AIPDLC_ROOT="$dir/restored"
test "$(PGUSER=viewer "$bin" team pull)" = 'revision 2'
cmp "$dir/$winner.before" "$AIPDLC_ROOT/knowledge/tasks.jsonl"
task resumed >> "$AIPDLC_ROOT/knowledge/tasks.jsonl"
deny_reader "$AIPDLC_ROOT" 2
test "$(PGUSER=bob "$bin" team push --revision 2)" = 'revision 3'
test "$(psql -XAtqc 'SELECT author FROM aipdlc.history WHERE revision=3')" = bob
new_copy check
test "$(PGUSER=viewer AIPDLC_ROOT="$dir/check" "$bin" team pull)" = 'revision 3'
cmp "$dir/check/knowledge/tasks.jsonl" "$AIPDLC_ROOT/knowledge/tasks.jsonl"
echo 'PASS: PostgreSQL full history restored, reader denied and writer resumed at the next revision'
