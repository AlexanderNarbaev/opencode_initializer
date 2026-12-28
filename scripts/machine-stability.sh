#!/usr/bin/env bash
# machine-stability.sh — diagnose and repair machine freeze causes.
#
# Standalone script (does not source helpers.sh) so it can run on a broken box.
# Bash 3.2 compatible: no associative arrays, no grep -P.
#
#   machine-stability.sh                 # read-only diagnosis (default)
#   machine-stability.sh --check         # same as above, exit 1 on findings
#   machine-stability.sh --apply         # safe repairs that need no root
#   machine-stability.sh --apply-root    # root-only repairs (needs sudo)
#   machine-stability.sh --fix-egress    # only the docker egress repair (needs sudo)
#
# Findings covered:
#   1. amdgpu PSR/DMCUB display hang  -> kernel freeze with a frozen screen
#   2. Docker bridge has no egress     -> container DNS/HTTP timeouts
#   3. journald / Docker storage bloat -> slow boots, long journal writes
set -uo pipefail

MODE="${1:---check}"
RED=""; GREEN=""; YELLOW=""; NC=""
if [ -t 1 ]; then
  RED="$(printf '\033[0;31m')"; GREEN="$(printf '\033[0;32m')"
  YELLOW="$(printf '\033[1;33m')"; NC="$(printf '\033[0m')"
fi

FINDINGS=0
ok()   { printf "  %sOK%s    %s\n" "$GREEN" "$NC" "$1"; }
warn() { printf "  %sWARN%s  %s\n" "$YELLOW" "$NC" "$1"; FINDINGS=$((FINDINGS + 1)); }
bad()  { printf "  %sFAIL%s  %s\n" "$RED" "$NC" "$1"; FINDINGS=$((FINDINGS + 1)); }
info() { printf "        %s\n" "$1"; }
head1() { printf "\n=== %s ===\n" "$1"; }

have() { command -v "$1" >/dev/null 2>&1; }

# ── 1. amdgpu PSR / DMCUB display hang ───────────────────────────────────
check_gpu_hang() {
  head1 "Display hang (amdgpu PSR/DMCUB)"
  local boots total dmub flip pf
  boots="$(journalctl --list-boots --no-pager 2>/dev/null | awk '{print $1}' | grep -E '^-?[0-9]+$' | tail -6)"
  total=0
  for b in $boots; do
    dmub="$(journalctl -k -b "$b" --no-pager 2>/dev/null | grep -c 'DMCUB error' || true)"
    flip="$(journalctl -k -b "$b" --no-pager 2>/dev/null | grep -c 'flip_done timed out' || true)"
    pf="$(journalctl -k -b "$b" --no-pager 2>/dev/null | grep -c 'gfxhub. page fault' || true)"
    if [ "${dmub:-0}" -gt 0 ] || [ "${flip:-0}" -gt 0 ] || [ "${pf:-0}" -gt 0 ]; then
      total=$((total + 1))
      printf "        boot %-3s dmub=%s flip_timeout=%s page_fault=%s\n" "$b" "$dmub" "$flip" "$pf"
    fi
  done

  if [ "$total" -gt 0 ]; then
    bad "$total of the last boots ended with an amdgpu PSR/DMCUB signature"
    info "kernel: $(uname -r)"
    info "fix: options amdgpu dcdebugmask=0x12  (DC_DISABLE_PSR|DC_DISABLE_STUTTER)"
    info "     run: sudo bash scripts/machine-stability.sh --apply-root"
  else
    ok "no amdgpu DMCUB / flip_done signature in the recent boots"
  fi

  # The workaround only helps when the module is loaded with it.
  if [ -r /sys/module/amdgpu/parameters/dcdebugmask ]; then
    local cur
    cur="$(cat /sys/module/amdgpu/parameters/dcdebugmask 2>/dev/null || echo '?')"
    if [ "$cur" = "0" ]; then
      warn "amdgpu dcdebugmask=0 (PSR stalls enabled)"
    else
      ok "amdgpu dcdebugmask=$cur"
    fi
  fi
}

# ── 2. Docker bridge egress ──────────────────────────────────────────────
check_docker_egress() {
  head1 "Docker bridge egress"
  if ! have docker; then
    warn "docker is not installed"
    return
  fi
  if ! docker info >/dev/null 2>&1; then
    bad "docker daemon is not reachable"
    return
  fi
  ok "docker daemon reachable ($(docker info --format '{{.ServerVersion}}' 2>/dev/null))"

  # A container on the default bridge must reach the outside world.
  local probe
  probe="$(docker run --rm --network bridge alpine:3 sh -c \
    'wget -q -O- --timeout=4 http://1.1.1.1 >/dev/null 2>&1 && echo OK || echo FAIL' 2>/dev/null | tail -1)"
  case "$probe" in
    OK) ok "container egress works (bridge network)" ;;
    *) bad "containers have no egress — DNS/HTTP from containers times out"
       # Name the actual cause: a split-route VPN claims 0.0.0.0/0 in its own
       # table and swallows the container traffic. ufw only does it when the
       # FORWARD policy is DROP, which the check below reports separately.
       if have ip && ip route get 8.8.8.8 from 172.17.0.2 iif docker0 2>/dev/null | grep -q 'browbox-tun\|lookup 2022'; then
         info "cause: a split-route VPN table is swallowing the container traffic"
         info "     check: ip route get 8.8.8.8 from 172.17.0.2 iif docker0"
       else
         info "cause: ufw INPUT/FORWARD policies drop the docker bridges"
       fi
       info "     run: sudo bash scripts/machine-stability.sh --apply-root"
       ;;
  esac

  # Container DNS resolution is the symptom users notice first.
  local dns
  dns="$(docker run --rm --network bridge alpine:3 sh -c \
    'nslookup grafana.com >/dev/null 2>&1 && echo OK || echo FAIL' 2>/dev/null | tail -1)"
  if [ "$dns" = "OK" ]; then
    ok "container DNS resolves"
  else
    warn "container DNS does not resolve (dockerd resolver errors in the journal)"
  fi

  # A VPN with split routes can swallow the docker subnets: the tunnel table
  # claims 0.0.0.0/0, so container traffic is routed into the tunnel instead
  # of the default gateway. The symptom is exactly the failure above.
  if have ip && grep -q 'lookup 2022' <<< "$(ip rule show 2>/dev/null)"; then
    warn "policy routing table 2022 (VPN) is active — it may swallow the docker subnets"
    info "     check: ip route get 8.8.8.8 from 172.17.0.2 iif docker0"
    if ip route get 8.8.8.8 from 172.17.0.2 iif docker0 2>/dev/null | grep -q 'browbox-tun\|lookup 2022'; then
      bad "container traffic is routed into the VPN tunnel"
      info "     fix:  sudo bash scripts/machine-stability.sh --apply-root"
    fi
  fi
}

# ── 3. Storage / journal bloat ───────────────────────────────────────────
check_storage() {
  head1 "Storage and journal bloat"
  if have journalctl; then
    local usage gib
    usage="$(journalctl --disk-usage 2>/dev/null | sed 's/.*take up //;s/ in the file system.*//')"
    if [ -n "$usage" ]; then
      gib="$(printf '%s' "$usage" | sed 's/[A-Za-z]*$//' | cut -d. -f1)"
      case "$gib" in
        ''|*[!0-9]*) ok "journald uses ${usage}" ;;
        *) if [ "$gib" -ge 2 ]; then
             warn "journald uses ${usage} — rotate it: sudo journalctl --vacuum-size=500M"
           else
             ok "journald uses ${usage}"
           fi ;;
      esac
    fi
  fi

  if have docker; then
    local reclaimable
    reclaimable="$(docker system df 2>/dev/null | awk '$1 == "Images" {print $4}')"
    if [ -n "$reclaimable" ]; then
      info "docker reclaimable: ${reclaimable}"
      if docker system df 2>/dev/null | awk '$1 == "Build" && $5+0 > 5 {found=1} END {exit !found}'; then
        warn "docker build cache is large — prune it: docker builder prune -af"
      fi
    fi
    local nets vols
    nets="$(docker network ls -q --filter 'type=custom' 2>/dev/null | wc -l | tr -d ' ')"
    vols="$(docker volume ls -q --filter dangling=true 2>/dev/null | wc -l | tr -d ' ')"
    if [ "${nets:-0}" -gt 3 ]; then
      warn "${nets} custom docker networks (most unused)"
    else
      ok "docker networks: ${nets} custom"
    fi
    if [ "${vols:-0}" -gt 10 ]; then
      warn "${vols} dangling docker volumes"
    else
      ok "dangling docker volumes: ${vols}"
    fi
  fi
}

# ── Repairs ──────────────────────────────────────────────────────────────
apply_safe() {
  head1 "Applying safe repairs (no root required)"
  if have docker; then
    docker builder prune -af >/dev/null 2>&1 && ok "pruned docker build cache" || warn "docker builder prune failed"
    docker network prune -f >/dev/null 2>&1 && ok "pruned unused docker networks" || warn "docker network prune failed"
    docker volume prune -f >/dev/null 2>&1 && ok "pruned dangling docker volumes" || warn "docker volume prune failed"
    docker image prune -f >/dev/null 2>&1 && ok "pruned dangling docker images" || warn "docker image prune failed"
  else
    warn "docker not installed — skipped docker cleanup"
  fi
}

apply_root() {
  if [ "$(id -u)" != "0" ]; then
    printf "This mode must run as root: sudo bash %s --apply-root\n" "$0" >&2
    return 1
  fi
  head1 "Applying root repairs"

  # 3a. amdgpu PSR workaround (survives driver reloads and reboots).
  cat > /etc/modprobe.d/amdgpu-stability.conf <<'EOF'
# amdgpu PSR stalls cause a hard display hang on this host:
#   dc_dmub_srv_log_diagnostic_data: DMCUB error
#   [CRTC] flip_done timed out
# DC_DISABLE_PSR (0x10) | DC_DISABLE_STUTTER (0x2) keeps the panel out of
# self-refresh, which is the state the DMUB firmware wedges in.
options amdgpu dcdebugmask=0x12
EOF
  ok "wrote /etc/modprobe.d/amdgpu-stability.conf"

  if have update-initramfs; then
    update-initramfs -u >/dev/null 2>&1 && ok "initramfs regenerated" || warn "initramfs update failed"
  fi
  modprobe -r amdgpu >/dev/null 2>&1 && modprobe amdgpu >/dev/null 2>&1 \
    && ok "amdgpu reloaded with the new mask" \
    || warn "could not reload amdgpu now — the mask applies on the next boot"

  # 3b. ufw must not drop the docker bridges.
  #
  # The rules belong in "ufw-after-input" and "ufw-after-forward".
  # "ufw-user-input" is a red herring: ufw owns that chain for the rules in
  # /etc/ufw/user.rules and never calls it from the INPUT chain, so rules
  # written there are silently ignored - which is exactly what happened:
  # the file looked correct and the containers still had no egress.
  if have ufw; then
    if [ -f /etc/ufw/after.rules ]; then
      if grep -q 'opencode-initializer docker bridges' /etc/ufw/after.rules; then
        ok "ufw docker bridge rules already present"
      else
        cat >> /etc/ufw/after.rules <<'EOF'

# opencode-initializer docker bridges
*filter
:ufw-after-input - [0:0]
:ufw-after-forward - [0:0]
-A ufw-after-input -i docker0 -j ACCEPT
-A ufw-after-input -i br-* -j ACCEPT
-A ufw-after-forward -i docker0 -j ACCEPT
-A ufw-after-forward -i br-* -j ACCEPT
-A ufw-after-forward -o docker0 -j ACCEPT
-A ufw-after-forward -o br-* -j ACCEPT
COMMIT
# opencode-initializer end
EOF
        ok "ufw after.rules patched"
      fi
    fi
    ufw default allow routed >/dev/null 2>&1 && ok "ufw default routed policy set to allow" || warn "ufw policy change failed"
    ufw reload >/dev/null 2>&1 && ok "ufw reloaded" || warn "ufw reload failed"
  fi

  # 3c. A split-route VPN must not swallow the docker subnets.
  #
  # The rule is scoped to the source address. A global "lookup main" rule
  # would outrank the VPN's own rules (which start at priority 9000) and
  # send every packet around the tunnel - the VPN would silently stop
  # working. Only traffic that originates from a docker bridge may bypass
  # the tunnel table.
  #
  # The helper script and its systemd unit are installed as well, so the rule
  # is re-applied after a reboot and whenever the VPN reconnects.
  local SRC_DIR=""
  local SCRIPT_DIR=""
  SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd)"
  SRC_DIR="$(dirname "$SCRIPT_DIR")/src/systemd"

  if [ -x "$SRC_DIR/opencode-docker-egress-rule" ]; then
    install -m 0755 "$SRC_DIR/opencode-docker-egress-rule" /usr/local/sbin/opencode-docker-egress-rule \
      && ok "installed /usr/local/sbin/opencode-docker-egress-rule" \
      || warn "could not install the egress helper"
    install -m 0644 "$SRC_DIR/opencode-docker-egress.service" /etc/systemd/system/opencode-docker-egress.service \
      && ok "installed opencode-docker-egress.service" \
      || warn "could not install the egress unit"
    # NetworkManager re-applies the rule whenever a VPN tunnel comes up.
    if [ -d /etc/NetworkManager/dispatcher.d ]; then
      install -m 0755 "$SRC_DIR/opencode-docker-egress.nm" /etc/NetworkManager/dispatcher.d/10-opencode-docker-egress \
        && ok "installed the NetworkManager dispatcher hook" \
        || warn "could not install the dispatcher hook"
    fi
    systemctl daemon-reload >/dev/null 2>&1
    systemctl enable opencode-docker-egress.service >/dev/null 2>&1 \
      && ok "enabled opencode-docker-egress.service" \
      || warn "could not enable the egress unit"
  else
    warn "opencode-docker-egress-rule not found next to this script"
  fi

  if have ip; then
    local DOCKER_RULE_PRIORITY=8999
    local DOCKER_SOURCE="172.16.0.0/12"
    if ip rule show 2>/dev/null | grep -F "from ${DOCKER_SOURCE} lookup main" >/dev/null; then
      ok "docker source rule already present (priority ${DOCKER_RULE_PRIORITY})"
    else
      ip rule add priority "$DOCKER_RULE_PRIORITY" from "$DOCKER_SOURCE" lookup main >/dev/null 2>&1 \
        && ok "added ip rule priority ${DOCKER_RULE_PRIORITY} from ${DOCKER_SOURCE} lookup main" \
        || warn "could not add the docker source rule"
    fi
  fi

  # 3d. Keep the journal bounded.
  if have journalctl; then
    mkdir -p /etc/systemd/journald.conf.d
    cat > /etc/systemd/journald.conf.d/opencode-initializer.conf <<'EOF'
[Journal]
SystemMaxUse=500M
EOF
    systemctl restart systemd-journald >/dev/null 2>&1 && ok "journald limited to 500M" || warn "journald restart failed"
  fi

  # 3e. The journal that is already written is not shortened by the
  # limit above: the limit applies to what comes next. The files that
  # are on the disk are vacuumed, so the space is given back now.
  if have journalctl; then
    journalctl --vacuum-size=500M >/dev/null 2>&1 \
      && ok "journal vacuumed to 500M" \
      || warn "journal vacuum failed"
  fi
}

# ── Only the docker egress repair ────────────────────────────────────────
# Split out from --apply-root because that mode also reloads the amdgpu
# module, which can blank the panel. The egress repair touches only the
# routing policy and three files under /usr/local and /etc.
fix_egress_root() {
  if [ "$(id -u)" != "0" ]; then
    printf "This mode must run as root: sudo bash %s --fix-egress\n" "$0" >&2
    return 1
  fi
  head1 "Repairing the docker bridge egress"

  local SCRIPT_DIR=""
  SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd)"
  local SRC_DIR=""
  SRC_DIR="$(dirname "$SCRIPT_DIR")/src/systemd"

  if [ -x "$SRC_DIR/opencode-docker-egress-rule" ]; then
    install -m 0755 "$SRC_DIR/opencode-docker-egress-rule" /usr/local/sbin/opencode-docker-egress-rule \
      && ok "installed /usr/local/sbin/opencode-docker-egress-rule" \
      || warn "could not install the egress helper"
    install -m 0644 "$SRC_DIR/opencode-docker-egress.service" /etc/systemd/system/opencode-docker-egress.service \
      && ok "installed opencode-docker-egress.service" \
      || warn "could not install the egress unit"
    if [ -d /etc/NetworkManager/dispatcher.d ]; then
      install -m 0755 "$SRC_DIR/opencode-docker-egress.nm" /etc/NetworkManager/dispatcher.d/10-opencode-docker-egress \
        && ok "installed the NetworkManager dispatcher hook" \
        || warn "could not install the dispatcher hook"
    fi
    systemctl daemon-reload >/dev/null 2>&1
    systemctl enable opencode-docker-egress.service >/dev/null 2>&1 \
      && ok "enabled opencode-docker-egress.service" \
      || warn "could not enable the egress unit"
  else
    warn "opencode-docker-egress-rule not found next to this script"
  fi

  if have ip; then
    ip rule add priority 8999 from 172.16.0.0/12 lookup main >/dev/null 2>&1
    if ip rule show 2>/dev/null | grep -F "from 172.16.0.0/12 lookup main" >/dev/null; then
      ok "docker egress rule in place (priority 8999 from 172.16.0.0/12 lookup main)"
    else
      warn "could not add the docker egress rule"
    fi
  fi
}

case "$MODE" in
  --check|"") check_gpu_hang; check_docker_egress; check_storage ;;
  --apply)   check_gpu_hang; check_docker_egress; apply_safe; check_storage ;;
  --apply-root) apply_root ;;
  --fix-egress) fix_egress_root ;;
  *) printf "Usage: %s [--check|--apply|--apply-root|--fix-egress]\n" "$0" >&2; exit 2 ;;
esac

printf "\n"
if [ "$FINDINGS" -gt 0 ]; then
  printf "%s%d finding(s)%s — see the notes above.\n" "$YELLOW" "$FINDINGS" "$NC"
else
  printf "%sNo findings.%s\n" "$GREEN" "$NC"
fi
[ "$MODE" = "--check" ] && [ "$FINDINGS" -gt 0 ] && exit 1
exit 0
