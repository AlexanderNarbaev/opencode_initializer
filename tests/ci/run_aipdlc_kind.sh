#!/usr/bin/env bash
# Required CI gate. Only the cluster and image created by this process are disposable.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/aipdlc-kind.XXXXXXXX")"
cluster="aipdlc-$(python3 -c 'import secrets; print(secrets.token_hex(8))')"
node="${cluster}-control-plane"
operator_image="aipdlc-operator:$cluster"
created=0
built=0
cleanup() {
  local rc=$?
  if [ "$created" = 1 ]; then
    kind delete cluster --name "$cluster" --kubeconfig "$work/kubeconfig" || rc=1
  fi
  if [ "$built" = 1 ]; then
    docker image rm "$operator_image" >/dev/null || rc=1
  fi
  rm -rf "$work"
  exit "$rc"
}
trap cleanup EXIT

kind create cluster --name "$cluster" --kubeconfig "$work/kubeconfig" --wait 120s \
  --image kindest/node:v1.31.4@sha256:2cb39f7295fe7eafee0842b1052a599a4fb0f8bcf3f83d96c7f4864c357c6c30
created=1
docker build -t "$operator_image" "$root/operator"
built=1
kind load docker-image --name "$cluster" "$operator_image"

# Always address the new node directly. Never consult or change the user's kubeconfig.
kube() { docker exec -i "$node" kubectl "$@"; }
for manifest in "$root/operator/config/crd/"*.yaml; do
  kube create -f - < "$manifest"
done
kube wait --for=condition=Established crd/tasks.aipdlc.opencode-initializer.dev --timeout=60s
sed "s|image: aipdlc-operator:dev|image: $operator_image|" "$root/operator/config/manager.yaml" | kube create -f -
kube rollout status deployment/aipdlc-operator --namespace=aipdlc --timeout=120s

AIPDLC_KIND_CONTEXT="kind-$cluster" AIPDLC_PARITY_REQUIRED=1 bash "$root/tests/integration/test_aipdlc_parity.sh"
