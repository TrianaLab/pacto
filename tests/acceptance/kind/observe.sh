#!/usr/bin/env bash
# shellcheck disable=SC2329 # poll helpers are invoked by name, which shellcheck cannot see
# First value in under ten minutes, read-only (#632): a platform engineer who
# runs Argo CD installs Pacto with profile=observe and, with no contract
# written, reads the inferred fleet, its owners and the first risks through
# MCP and the dashboard, while Pacto writes nothing outside its namespace.
#
#   1. An empty cluster whose API server logs every write (audit_kind_config),
#      Argo CD core and three workloads in two namespaces, each through an
#      Argo CD Application with an OCI source: obs-shop/cart carries the team
#      label payments, obs-shop/web and obs-ops/batch carry none.
#   2. The clock starts, helm install --set profile=observe runs, and the
#      scenario waits until pacto_fleet_overview over /mcp, signed in with a
#      pacto-viewer token, names the three workloads. It fails at
#      PACTO_OBSERVE_BUDGET seconds (600) and prints "first value in <m>m<s>s".
#   3. The answer: the three workloads are inferred services, cart's owner is
#      the inferred team:payments, web and batch have no owner and the unowned
#      line counts them with inferred items, undeclared calls and incompatible
#      versions read unknown with a reason (no trace source, no contract
#      declares a range), and the answer carries asOf and completeness. The
#      dashboard's GET /api/fleet/overview reads the same counts.
#   4. The audit log holds no write by a ServiceAccount of the release
#      namespace outside it, reviews aside (assert_no_foreign_writes).
#
# pacto-viewer reads Pactos only; a platform engineer reads workloads with
# their own rights, so the person binds it to the built-in view ClusterRole
# before the clock starts. The dashboard shows a workload only to a viewer
# Kubernetes lets list it.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-observe}"
NS=pacto
REG_NS=obs-registry
ARGO_NS=argocd
REG_HOST="pacto-registry.${REG_NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5681
LOCAL_DASH_PORT=5683
BUDGET="${PACTO_OBSERVE_BUDGET:-600}"
PAUSE_IMG="registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097"
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/argocd-lib.sh
source "$HERE/argocd-lib.sh"

for t in jq helm oras; do command -v "$t" >/dev/null 2>&1 || fail "$t is required (oras publishes the manifests Argo CD pulls)"; done

PIDS=()
teardown() {
  helm uninstall pacto-operator -n "$NS" --wait >/dev/null 2>&1 || true
  kubectl delete clusterrolebinding obs-viewer-view --ignore-not-found >/dev/null 2>&1 || true
  kubectl delete ns "$NS" obs-shop obs-ops "$REG_NS" --wait=false --ignore-not-found >/dev/null 2>&1 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; for p in "${PIDS[@]}"; do kill "$p" 2>/dev/null || true; done; [ $rc -ne 0 ] && dump_diag "$NS"; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"

section "1 an audited cluster, Argo CD and three workloads no contract describes"
KIND_CFG="$(audit_kind_config)"
cluster_start_bg "$KIND_CFG"
build_operator_images "$OP_IMG" "$DASH_IMG" "$VER"
pull_pinned "$PAUSE_IMG"
ensure_cluster "$KIND_CFG"
infra "load the images into the cluster" load_images "$OP_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}"
for n in "$REG_NS" obs-shop obs-ops; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
NS="$REG_NS" install_registry
PIDS+=("$(NS="$REG_NS" pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)")

# manifests REPO NS NAME:TEAM... — one OCI manifest artifact holding a
# Deployment per NAME in NS, labelled team: TEAM when TEAM is set.
manifests() {
  local repo="$1" ns="$2" tree tgz w name team
  shift 2
  tree="$(mktemp -d)"
  tgz="$(mktemp -t obs-manifests.XXXXXX)"
  for w in "$@"; do
    name="${w%%:*}" team="${w#*:}"
    cat >> "$tree/workloads.yaml" <<YAML
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: $name
  namespace: $ns
  labels: { app: $name${team:+, team: $team} }
spec:
  replicas: 1
  selector: { matchLabels: { app: $name } }
  template:
    metadata: { labels: { app: $name } }
    spec:
      containers: [{ name: app, image: "${PAUSE_IMG%@*}", imagePullPolicy: IfNotPresent }]
YAML
  done
  tar -czf "$tgz" -C "$tree" .
  # --disable-path-validation: $tgz is absolute, which ORAS refuses unless told.
  oras push --plain-http --disable-path-validation "127.0.0.1:${LOCAL_REG_PORT}/$repo:v1" "${tgz}:${ARGO_LAYER_TYPE}" >/dev/null \
    || fail "could not publish the manifests $repo"
}
manifests acme/shop obs-shop cart:payments web:
manifests acme/ops obs-ops batch:
install_argocd_core
APP_NS=obs-shop argo_app_oci shop acme/shop v1
APP_NS=obs-ops argo_app_oci ops acme/ops v1
synced() { [ "$(kubectl -n "$ARGO_NS" get application "$1" -o jsonpath='{.status.sync.status}' 2>/dev/null)" = Synced ]; }
for app in shop ops; do
  eventually 60 synced "$app" || fail "Argo CD never synced Application $app: $(kubectl -n "$ARGO_NS" get application "$app" -o jsonpath='{.status}')"
done
{ kubectl -n obs-shop get deploy cart web >/dev/null && kubectl -n obs-ops get deploy batch >/dev/null; } \
  || fail "Argo CD synced without creating cart, web and batch"
kubectl create clusterrolebinding obs-viewer-view --clusterrole=view --serviceaccount="$NS:pacto-viewer" >/dev/null
pass "Argo CD applies cart and web in obs-shop and batch in obs-ops; no Pacto object exists"

section "2 helm install --set profile=observe, then first value through MCP"
T0=$SECONDS
helm install pacto-operator "$PACTO_CHART" -n "$NS" --create-namespace \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set profile=observe --wait --timeout 300s >/dev/null
wait_managed_ready pacto-dashboard >/dev/null || fail "the managed dashboard never became ready under profile observe"
DASH_PF="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
PIDS+=("$DASH_PF")
MCP="http://127.0.0.1:${LOCAL_DASH_PORT}/mcp"
TOKEN="$(kubectl -n "$NS" create token pacto-viewer --audience pacto-dashboard --duration 1h)"
WANT=(obs-shop/Deployment/cart obs-shop/Deployment/web obs-ops/Deployment/batch)
# label SUFFIX — the fleet name of the inferred service whose name ends in
# SUFFIX, read from the search answer; empty until it is there.
SEARCH=
label() { jq -r --arg s "$1" '[.. | strings | select(endswith($s))] | first // empty' <<<"$SEARCH"; }
first_value() {
  local w
  SEARCH="$(mcp_tool "$MCP" "$TOKEN" pacto_fleet_search '{"declaration":"inferred","text":"obs-"}')"
  for w in "${WANT[@]}"; do [ -n "$(label "$w")" ] || return 1; done
}
eventually 160 first_value || fail "pacto_fleet_search never named ${WANT[*]} as inferred services: $SEARCH"
OV="$(mcp_tool "$MCP" "$TOKEN" pacto_fleet_overview '{}')"
T1=$SECONDS
TOOK=$((T1 - T0))
echo "first value in $((TOOK / 60))m$((TOOK % 60))s"
[ "$TOOK" -lt "$BUDGET" ] || fail "first value took ${TOOK}s, the budget is ${BUDGET}s"
pass "first value in ${TOOK}s, under the ${BUDGET}s budget"

section "3 the answer: inferred services, their owners and the first risks"
jq -e '.summary.inferredServices >= 3 and .summary.services == 0 and .meta.asOf != null and .meta.completeness != null' <<<"$OV" >/dev/null \
  || fail "the overview does not count the inferred services with no declared one, or has no asOf or completeness: $(jq -c '{summary: .summary | {services, inferredServices}, meta: .meta | {asOf, completeness}}' <<<"$OV" 2>/dev/null || echo "$OV")"
owner_of() { mcp_tool "$MCP" "$TOKEN" pacto_fleet_get "$(jq -nc --arg s "$(label "$1")" '{service: $s}')"; }
grep -q '"team:payments"' <<<"$(owner_of obs-shop/Deployment/cart)" \
  || fail "cart's inferred owner is not team:payments from its team label: $(owner_of obs-shop/Deployment/cart)"
for w in obs-shop/Deployment/web obs-ops/Deployment/batch; do
  ! grep -q '"team:' <<<"$(owner_of "$w")" || fail "$w has an owner though nothing names one: $(owner_of "$w")"
done
pass "cart's owner is team:payments (inferred from its team label); web and batch have none"
jq -e '.firstRisks.unowned | .count >= 2 and (.unknown // "") == "" and (.items | length) >= 1 and (.items | length) <= 3
    and all(.items[]; .code == "UNOWNED_INFERRED")' <<<"$OV" >/dev/null \
  || fail "the unowned line does not count the workloads with no owner as up to three inferred items: $(jq -c .firstRisks.unowned <<<"$OV")"
jq -e '(.firstRisks.undeclaredCalls.unknown // "") != "" and (.firstRisks.outOfRange.unknown // "") != ""' <<<"$OV" >/dev/null \
  || fail "undeclared calls or incompatible versions do not read unknown with a reason: $(jq -c .firstRisks <<<"$OV")"
pass "first risks: $(jq -r '.firstRisks | "\(.unowned.count) with no owner, undeclared calls unknown (\(.undeclaredCalls.unknown)), incompatible versions unknown (\(.outOfRange.unknown))"' <<<"$OV")"
SESSION="$(dash_token_login "$LOCAL_DASH_PORT" "$TOKEN")"
[[ -n "$SESSION" && "$SESSION" != *" "* ]] || fail "the pacto-viewer token did not sign in to the dashboard: $SESSION"
counts() { jq -c '{inferred: .summary.inferredServices, unowned: .firstRisks.unowned.count, calls: .firstRisks.undeclaredCalls.unknown, ranges: .firstRisks.outOfRange.unknown}'; }
same_counts() {
  local dash
  dash="$(curl -fsS -H "Cookie: __Host-pacto-session=$SESSION" "http://127.0.0.1:${LOCAL_DASH_PORT}/api/fleet/overview" | counts)" || return 1
  [ "$dash" = "$(mcp_tool "$MCP" "$TOKEN" pacto_fleet_overview '{}' | counts)" ]
}
eventually 10 same_counts || fail "GET /api/fleet/overview and pacto_fleet_overview disagree: $(curl -s -H "Cookie: __Host-pacto-session=$SESSION" "http://127.0.0.1:${LOCAL_DASH_PORT}/api/fleet/overview" | counts)"
pass "the dashboard's GET /api/fleet/overview reads the same counts as MCP"

section "4 Pacto wrote nothing outside $NS"
assert_no_foreign_writes "$NS"

echo
echo "OBSERVE E2E PASS"
