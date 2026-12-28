#!/usr/bin/env bash
# Exercise the service layer and the Compose profiles shipped at the repository root.
set -euo pipefail
export NPM_CONFIG_LOCATION=user

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
test_home="$(mktemp -d "${TMPDIR:-/tmp}/oc-services.XXXXXXXX")"
export HOME="$test_home" SKIP_MIRROR_RESOLVE=true SETUP_CONF="$test_home/setup.conf"
unset DL_CACHE PROGRESS SECRETS_FILE
source "$SCRIPT_DIR/src/lib/helpers.sh"
trap 'rm -rf "$test_home"' EXIT
source "$SCRIPT_DIR/src/lib/00-core.sh"

# Only retain port numbers and the presence of a health probe. Ignore any local .env.
env -i PATH="$PATH" HOME="$HOME" docker compose --env-file /dev/null --profile '*' \
  -f "$SCRIPT_DIR/docker-compose.yml" config --format json |
  jq -e '.services | map_values({
    ports: [.ports[]?.published | tonumber],
    probe: ((.healthcheck.test | length) > 0 and .healthcheck.disable != true and .healthcheck.test[0] != "NONE")
  })' > "$test_home/services.json"

for svc in postgres redis qdrant prometheus grafana; do
  port="$(_get_service_port "$svc")"
  if ! jq -e --arg svc "$svc" --argjson port "$port" \
      '.[$svc] | .probe and (.ports | index($port) != null)' "$test_home/services.json" >/dev/null; then
    echo "FAIL: $svc requires a health check and published port $port" >&2
    exit 1
  fi
  case "$svc" in
    postgres|redis|qdrant)
      grep -Eq "^#?[[:space:]]*${svc}[[:space:]]*=[[:space:]]*$port$" "$SCRIPT_DIR/src/data/setup.toml.template"
      ;;
  esac
  echo "PASS: $svc port $port and health probe"
done

# Exercise real environment lookup, persistence and export in the services step.
export POSTGRES_MODE=local POSTGRES_PORT=15432 REDIS_MODE=local REDIS_PORT=16379
source "$SCRIPT_DIR/src/lib/33-services.sh"
for setting in POSTGRES_PORT=15432 REDIS_PORT=16379; do
  grep -Fxq "$setting" "$SETUP_CONF"
  test "$(printenv "${setting%=*}")" = "${setting#*=}"
  echo "PASS: service configuration persisted $setting"
done
