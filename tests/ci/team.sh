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
    docker rm -fv "$TEAM_DB_CONTAINER" >/dev/null
    TEAM_DB_CONTAINER=''
  fi
}
trap 'remove_db; rm -rf "$dir"' EXIT
cat > "$dir/psql" <<'CLIENT'
#!/usr/bin/env bash
# A private socket, with per-attempt diagnostics so an outage cannot count as a conflict.
set -euo pipefail
if [ -n "${TEST_DB_ERRORS:-}" ]; then exec 2>"$TEST_DB_ERRORS"; fi
exec docker exec -i -e "PGPASSFILE=/tmp/${TEST_LOGIN:-$PGUSER}.pass" -e "PGOPTIONS=${TEST_ROLE:-}" \
  "$TEAM_DB_CONTAINER" psql -U "$PGUSER" -d "${TEST_DATABASE:-postgres}" "$@"
CLIENT
chmod 700 "$dir/psql"
export PATH="$dir:$PATH"
unset TEST_DB_ERRORS TEST_LOGIN TEST_ROLE TEST_DATABASE
start_db() {
  local i
  TEAM_DB_CONTAINER="$(POSTGRES_PASSWORD="$(python3 -I -c 'import secrets; print(secrets.token_hex())')" \
    docker run -d --pull=never --network none -e POSTGRES_PASSWORD \
    -e POSTGRES_INITDB_ARGS=--auth-local=scram-sha-256 postgres:16-alpine)"
  # The image temporarily starts a server during init. Wait for the final process.
  for i in {1..60}; do
    if docker exec "$TEAM_DB_CONTAINER" sh -c 'test "$(cat /proc/1/comm)" = postgres && pg_isready -U postgres' \
        >/dev/null 2>&1; then break; fi
    sleep 1
  done
  docker exec "$TEAM_DB_CONTAINER" sh -c 'umask 077; printf "*:*:*:*:%s\n" "$POSTGRES_PASSWORD" > /tmp/postgres.pass'
  psql -X -v ON_ERROR_STOP=1 < deploy/aipdlc/team.sql >/dev/null
  psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
CREATE ROLE alice LOGIN IN ROLE aipdlc_writer;
CREATE ROLE bob LOGIN IN ROLE aipdlc_writer;
CREATE ROLE carol LOGIN IN ROLE aipdlc_writer;
CREATE ROLE viewer LOGIN IN ROLE aipdlc_reader;
CREATE ROLE outsider LOGIN IN ROLE aipdlc_writer;
GRANT alice TO outsider;
CREATE ROLE recycled LOGIN IN ROLE aipdlc_reader;
INSERT INTO aipdlc.principals(login,login_oid,issuer,subject)
  SELECT rolname,oid,'test-directory','retired' FROM pg_roles WHERE rolname='recycled';
DROP ROLE recycled;
CREATE ROLE recycled LOGIN IN ROLE aipdlc_reader;
CREATE TEMP TABLE credentials AS SELECT rolname,gen_random_uuid() AS secret FROM pg_roles
  WHERE rolname IN ('alice','bob','carol','viewer','outsider','recycled');
SELECT format('ALTER ROLE %I PASSWORD %L',rolname,secret) FROM credentials \gexec
SELECT format('COPY (SELECT %L) TO %L','*:*:*:*:'||secret,'/tmp/'||rolname||'.pass') FROM credentials \gexec
SQL
  docker exec "$TEAM_DB_CONTAINER" sh -c 'chmod 600 /tmp/*.pass'
  # A client naming a different login cannot authenticate with its own password.
  if PGUSER=alice TEST_LOGIN=bob psql -XAtw -c 'SELECT 1' 2>"$dir/password.err"; then exit 1; fi
  grep -Fq 'password authentication failed' "$dir/password.err"
  if PGUSER=alice TEST_DB_ERRORS="$dir/unbound.err" "$bin" team history 2>"$dir/client.err"; then
    echo 'Unbound writer read history' >&2
    exit 1
  fi
  grep -Fq 'Unbound login' "$dir/unbound.err"
  if PGUSER=recycled TEST_DB_ERRORS="$dir/unbound.err" "$bin" team identity 2>"$dir/client.err"; then exit 1; fi
  grep -Fq 'Unbound login' "$dir/unbound.err"
  psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
INSERT INTO aipdlc.principals(login,login_oid,issuer,subject)
  SELECT rolname,oid,'test-directory','staff-'||rolname FROM pg_roles
  WHERE rolname IN ('alice','bob','carol','viewer');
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
  if PGUSER=viewer AIPDLC_ROOT="$root" TEST_DB_ERRORS="$dir/reader.err" \
      "$bin" team push --revision "$revision" 2>"$dir/client.err"; then
    exit 1
  fi
  grep -Fq 'permission denied for function publish_snapshot' "$dir/reader.err"
}
snapshot() {
  psql -XAt -v ON_ERROR_STOP=1 -c \
    'SELECT revision,author,committed_at,principal,snapshot FROM aipdlc.history ORDER BY revision'
}
start_db
# Minimal W9 database in the same disposable cluster. Preserve the old author
# without attributing its publication to a newly provisioned identity.
psql -X -v ON_ERROR_STOP=1 -c 'CREATE DATABASE legacy' >/dev/null
TEST_DATABASE=legacy psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
CREATE SCHEMA aipdlc;
GRANT USAGE ON SCHEMA aipdlc TO aipdlc_reader;
CREATE TABLE aipdlc.history (
  revision bigint PRIMARY KEY,author name DEFAULT session_user,committed_at timestamptz DEFAULT clock_timestamp(),
  snapshot jsonb NOT NULL
);
INSERT INTO aipdlc.history(revision,author,snapshot) VALUES(1,'alice','{}');
GRANT SELECT ON aipdlc.history TO aipdlc_reader;
CREATE FUNCTION aipdlc.publish(bigint,jsonb) RETURNS bigint LANGUAGE sql AS $$ SELECT $1+1 $$;
SQL
TEST_DATABASE=legacy psql -X -v from_w9=true < deploy/aipdlc/team.sql >/dev/null
TEST_DATABASE=legacy psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
INSERT INTO aipdlc.principals(login,login_oid,issuer,subject)
  SELECT rolname,oid,'test-directory','new' FROM pg_roles WHERE rolname='alice';
SQL
TEST_DATABASE=legacy PGUSER=alice "$bin" team history | python3 -I -c '
import json, sys
entry = json.load(sys.stdin)
if entry["author"] != "alice" or entry["revision"] != 1 or entry["principal"] is not None:
    raise SystemExit("legacy history was reattributed")
'
if TEST_DATABASE=legacy PGUSER=alice psql -XAtw -c 'SELECT * FROM aipdlc.history' 2>"$dir/raw.err"; then exit 1; fi
grep -Fq 'permission denied for table history' "$dir/raw.err"
echo 'PASS: PostgreSQL W9 migration preserves historical authors without attaching new identities'
writers=(alice bob carol)
for person in "${writers[@]}"; do new_copy "$person"; done
task seed > "$dir/alice/knowledge/tasks.jsonl"
test "$(PGUSER=alice AIPDLC_ROOT="$dir/alice" "$bin" team push --revision 0)" = 'revision 1'
PGUSER=alice "$bin" team identity | python3 -I -c '
import json, sys
if json.load(sys.stdin) != dict(role="alice", issuer="test-directory", subject="staff-alice", writer=True):
    raise SystemExit("wrong writer identity")
'
PGUSER=viewer "$bin" team identity | python3 -I -c '
import json, sys
if json.load(sys.stdin) != dict(role="viewer", issuer="test-directory", subject="staff-viewer", writer=False):
    raise SystemExit("wrong viewer identity")
'
deny_unbound() {
  local verb
  test "$(PGUSER=outsider TEST_ROLE='-c role=alice' psql -XAtwc 'SELECT current_user,session_user')" = 'alice|outsider'
  for verb in identity history pull 'push --revision 1'; do
    # The session login stays unbound even after assuming a mapped role.
    read -ra args <<< "$verb"
    if PGUSER=outsider TEST_ROLE='-c role=alice' TEST_DB_ERRORS="$dir/rejected.err" \
        AIPDLC_ROOT="$dir/alice" "$bin" team "${args[@]}" > "$dir/rejected.out" 2>"$dir/client.err"; then exit 1; fi
    grep -Fq 'Unbound login' "$dir/rejected.err"
    test ! -s "$dir/rejected.out"
  done
}
deny_unbound
if PGUSER=bob psql -XAtw -c "UPDATE aipdlc.principals SET subject='forged'" 2>"$dir/forged.err"; then exit 1; fi
grep -Fq 'permission denied for table principals' "$dir/forged.err"
psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
DELETE FROM aipdlc.principals WHERE login='alice';
SQL
if PGUSER=alice TEST_DB_ERRORS="$dir/revoked.err" "$bin" team history 2>"$dir/client.err"; then exit 1; fi
grep -Fq 'Unbound login' "$dir/revoked.err"
psql -X -v ON_ERROR_STOP=1 >/dev/null <<'SQL'
INSERT INTO aipdlc.principals(login,login_oid,issuer,subject)
  SELECT rolname,oid,'test-directory','rebound-alice' FROM pg_roles WHERE rolname='alice';
SQL
PGUSER=viewer "$bin" team history | python3 -I -c '
import json, sys
entry = json.load(sys.stdin)
if entry["author"] != "alice" or entry["principal"]["subject"] != "staff-alice":
    raise SystemExit("historical identity changed with the role")
'
echo 'PASS: PostgreSQL principal binding, role denial and revocation'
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
    if "$bin" team push --revision 1 > "$dir/$person.out" 2>"$dir/$person.client"; then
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
docker exec -e PGPASSFILE=/tmp/postgres.pass "$TEAM_DB_CONTAINER" pg_dump -U postgres -d postgres --format=custom --data-only \
  --table=aipdlc.history > "$dir/archive"
remove_db
start_db
docker exec -i -e PGPASSFILE=/tmp/postgres.pass "$TEAM_DB_CONTAINER" pg_restore -U postgres -d postgres --single-transaction \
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

python3 -I -B tests/ci/team_load.py "$bin" "$dir" before
snapshot > "$dir/pre-crash"
parent="$(psql -XAtwc 'SELECT max(revision) FROM aipdlc.history')"
for person in "${writers[@]}"; do
  new_copy "pending-$person"
  copy="$dir/pending-$person"
  test "$(PGUSER="$person" AIPDLC_ROOT="$copy" "$bin" team pull)" = "revision $parent"
  task "pending-$person" >> "$copy/knowledge/tasks.jsonl"
  cp "$copy/knowledge/tasks.jsonl" "$copy/before"
done

# Observe actual backends waiting for the publication lock before killing our container.
wait_locks() {
  local i count
  for i in {1..60}; do
    count="$(psql -XAtw -v ON_ERROR_STOP=1 -c "
      SELECT count(DISTINCT a.usename) FROM pg_locks l JOIN pg_stat_activity a USING(pid)
      WHERE l.relation='aipdlc.history'::regclass AND mode='ShareRowExclusiveLock' AND $1")"
    if [ "$count" = "$2" ]; then return 0; fi
    sleep 0.1
  done
  echo 'Expected PostgreSQL lock waiters did not appear' >&2
  return 1
}
psql -XAtw -v ON_ERROR_STOP=1 -c \
  'BEGIN; LOCK TABLE aipdlc.history IN SHARE ROW EXCLUSIVE MODE; SELECT pg_sleep(40)' \
  > "$dir/holder.out" 2> "$dir/holder.err" &
holder=$!
wait_locks "l.granted AND a.usename='postgres'" 1
pids=()
for person in "${writers[@]}"; do
  copy="$dir/pending-$person"
  PGUSER="$person" AIPDLC_ROOT="$copy" "$bin" team push --revision "$parent" > "$copy/out" 2>"$copy/err" &
  pids+=("$!")
done
wait_locks "NOT l.granted AND a.usename IN ('alice','bob','carol')" "${#writers[@]}"
started="$(python3 -I -c 'import time; print(time.monotonic_ns())')"
docker kill --signal KILL "$TEAM_DB_CONTAINER" >/dev/null
if wait "$holder"; then exit 1; fi
for pid in "${pids[@]}"; do
  if wait "$pid"; then exit 1; else test "$?" = 1; fi
done
for person in "${writers[@]}"; do
  copy="$dir/pending-$person"
  test ! -s "$copy/out"
  grep -Fq 'team transaction refused or unreachable' "$copy/err"
  cmp "$copy/before" "$copy/knowledge/tasks.jsonl"
done
if PGUSER=viewer "$bin" team history >"$dir/offline" 2>&1; then exit 1; fi
docker start "$TEAM_DB_CONTAINER" >/dev/null
for i in {1..60}; do
  if PGUSER=viewer "$bin" team history >"$dir/recovered" 2>/dev/null; then break; fi
  sleep 0.2
done
test -s "$dir/recovered"
readable="$(python3 -I -c 'import time; print(time.monotonic_ns())')"
snapshot > "$dir/post-crash"
cmp "$dir/pre-crash" "$dir/post-crash"
deny_unbound
deny_reader "$dir/check" "$parent"
python3 -I -B tests/ci/team_load.py "$bin" "$dir" after "$started" "$readable"
echo 'PASS: PostgreSQL concurrent clients, crash recovery and durable history'
