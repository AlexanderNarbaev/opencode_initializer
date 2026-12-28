#!/usr/bin/env bash
# Run live service checks with disposable Docker containers on the runner.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
if ! docker info >/dev/null 2>&1; then
  if [ "${CI:-false}" = true ] || [ "${GITHUB_ACTIONS:-false}" = true ]; then
    echo 'FAIL: Docker is required in CI' >&2
    exit 1
  fi
  echo 'SKIP: Docker is unavailable'
  exit 77
fi

# Only remove containers whose IDs this process received from Docker.
postgres=''
redis=''
qdrant=''
cleanup() {
  local rc=$? id
  for id in "$postgres" "$redis" "$qdrant"; do
    [ -n "$id" ] || continue
    docker rm -fv "$id" >/dev/null || rc=1
  done
  exit "$rc"
}
trap cleanup EXIT

wait_until_ready() {
  local service="$1" attempt
  shift
  for ((attempt = 0; attempt < 45; attempt++)); do
    if "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  echo "FAIL: $service did not become ready" >&2
  return 1
}

# No database ports leave their network namespaces.
postgres="$(docker run -d --network=none -e POSTGRES_HOST_AUTH_METHOD=trust postgres:17-alpine)"
wait_until_ready PostgreSQL docker exec "$postgres" pg_isready -h 127.0.0.1 -U postgres
test "$(docker exec "$postgres" psql -U postgres -Atqc 'SELECT 1')" = 1
echo 'PASS: PostgreSQL accepts connections and queries'

redis="$(docker run -d --network=none redis:7-alpine)"
wait_until_ready Redis docker exec "$redis" redis-cli ping
test "$(docker exec "$redis" redis-cli ping)" = PONG
test "$(docker exec "$redis" redis-cli SET testkey testvalue)" = OK
test "$(docker exec "$redis" redis-cli GET testkey)" = testvalue
echo 'PASS: Redis PING and SET/GET'

qdrant="$(docker run -d -p 127.0.0.1::6333 qdrant/qdrant:latest)"
address="$(docker port "$qdrant" 6333/tcp)"
wait_until_ready Qdrant curl -fsS --max-time 2 "http://$address/healthz"
echo 'PASS: Qdrant health endpoint'

test -s "$root/docker-compose.yml"
docker compose --env-file /dev/null --profile '*' -f "$root/docker-compose.yml" config --quiet
echo 'PASS: Compose configuration across all profiles'
