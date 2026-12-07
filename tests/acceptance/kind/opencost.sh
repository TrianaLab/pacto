#!/usr/bin/env bash
# Kind acceptance for OpenCost as a cost data source (E100): OpenCost reads
# Prometheus in a kind cluster, and pacto dashboard's cost answer attributes
# a labelled workload's spend to its service, leaves an unlabelled one's
# Unknown and names an unread OpenCost without making the contract answers
# partial.
#
# No operator runs here: the dashboard runs on the runner with --context and
# reads two Pacto resources (applied with no status) straight from the
# cluster, as multi-cluster.sh does, and --opencost names the port-forwarded
# OpenCost API. Prometheus (server and kube-state-metrics only, a 15s scrape
# that also scrapes OpenCost's own metrics) and OpenCost (custom pricing, so
# no cloud API is read) are installed from their charts, pinned by version.
#
# It proves, in this order:
#   1. install: Prometheus and OpenCost run;
#   2. workloads: cost-labelled carries pacto.trianalab.io/service on its pod
#      template and cost-unlabelled carries none, each with a Pacto resource;
#   3. attributed: GET /api/fleet/cost reports a positive USD amount for
#      cost-labelled, from source opencost:kind with its asOf;
#   4. unknown: cost-unlabelled, a service the fleet knows, has no cost row
#      (Unknown, never 0) and the unattributed share is named;
#   5. unread: with OpenCost out of reach the cost answer names the source
#      unread (COST_UNREAD), and the contract answers stay as complete as
#      before: a cost source is advisory.
set -euo pipefail
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"

CLUSTER="${KIND_CLUSTER:-pacto-opencost}"
NS=cost # the workloads' namespace, read by dump_diag
PROM_NS=prometheus-system
OC_NS=opencost
PROM_CHART_VERSION=31.0.2
OPENCOST_CHART_VERSION=2.5.35
LOCAL_OC_PORT=5721
LOCAL_DASH_PORT=5722
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
CRD="$PACTO_CHART/files/crds/pacto.trianalab.io_pactos.yaml"
OC_PF_PID=""
DASH_PID=""

for t in jq helm curl go; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done
cluster_start_bg
BIN="$(build_pacto)"
ensure_cluster
WORK="$(mktemp -d)"

dump_cost() {
  echo "--- Prometheus and OpenCost ---"
  kubectl -n "$PROM_NS" get pods -o wide || true
  kubectl -n "$OC_NS" get pods -o wide || true
  kubectl -n "$OC_NS" logs deploy/opencost --all-containers --tail=200 || true
  echo "--- the dashboard ---"
  tail -n 100 "$WORK/dashboard.log" 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_cost; }; for p in $OC_PF_PID $DASH_PID; do kill "$p" 2>/dev/null || true; done; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): Prometheus and OpenCost from their pinned charts"
TIMING_PHASE=install
# OpenCost's own metrics (the pod labels among them) reach its allocation
# through Prometheus, so Prometheus scrapes OpenCost too.
cat > "$WORK/scrape.yaml" <<YAML
- job_name: opencost
  honor_labels: true
  scrape_interval: 15s
  scrape_timeout: 10s
  metrics_path: /metrics
  scheme: http
  dns_sd_configs:
    - names: [opencost.$OC_NS]
      type: A
      port: 9003
YAML
helm install prometheus prometheus \
  --repo https://prometheus-community.github.io/helm-charts --version "$PROM_CHART_VERSION" -n "$PROM_NS" --create-namespace \
  --set alertmanager.enabled=false --set prometheus-pushgateway.enabled=false --set prometheus-node-exporter.enabled=false \
  --set server.persistentVolume.enabled=false --set server.global.scrape_interval=15s --set-file extraScrapeConfigs="$WORK/scrape.yaml" \
  --wait --timeout 300s >/dev/null || fail "Prometheus $PROM_CHART_VERSION did not roll out"
helm install opencost opencost \
  --repo https://opencost.github.io/opencost-helm-chart --version "$OPENCOST_CHART_VERSION" -n "$OC_NS" --create-namespace \
  --set opencost.ui.enabled=false --set opencost.customPricing.enabled=true --set opencost.exporter.defaultClusterId=kind \
  --wait --timeout 300s >/dev/null || fail "OpenCost $OPENCOST_CHART_VERSION did not roll out"
pass "Prometheus $PROM_CHART_VERSION and OpenCost $OPENCOST_CHART_VERSION (custom pricing) run"

section "STEP 2 (workloads): a labelled and an unlabelled workload, each with its contract"
TIMING_PHASE=workloads
kubectl apply --server-side -f "$CRD" >/dev/null
crd_established() { kubectl wait --for condition=established --timeout=10s crd/pactos.pacto.trianalab.io >/dev/null 2>&1; }
eventually 30 crd_established || fail "the Pacto CRD never read Established"
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
# workload NAME LABELS — a Deployment NAME whose pod template carries LABELS
# and requests what OpenCost prices, and the Pacto resource describing it.
workload() {
  kubectl -n "$NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1$2}}
    spec:
      containers: [{name: app, image: "$PAUSE_IMG", resources: {requests: {cpu: 200m, memory: 128Mi}}}]
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1}
spec:
  contractRef:
    inline: |
      pactoVersion: '2.0'
      service: {name: $1, version: 1.0.0, owner: {team: cost}}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
}
workload cost-labelled ", pacto.trianalab.io/service: cost-labelled"
workload cost-unlabelled ""
for d in cost-labelled cost-unlabelled; do
  kubectl -n "$NS" rollout status "deploy/$d" --timeout=180s >/dev/null || fail "$d did not roll out"
done
pass "cost-labelled carries pacto.trianalab.io/service on its pods and cost-unlabelled carries none"

section "STEP 3 (attributed): the cost answer attributes the labelled workload's spend"
TIMING_PHASE=attributed
OC_PF_PID="$(NS="$OC_NS" pf "$LOCAL_OC_PORT" svc/opencost 9003)" || fail "the OpenCost port-forward never answered"
( cd "$WORK" && exec "$BIN" dashboard --no-cache --port "$LOCAL_DASH_PORT" --context "kind-$CLUSTER" \
    --opencost "name=kind,url=http://127.0.0.1:$LOCAL_OC_PORT,currency=USD" ) >"$WORK/dashboard.log" 2>&1 &
DASH_PID=$!
DASH="http://127.0.0.1:$LOCAL_DASH_PORT"
up() { curl -sS -o /dev/null --max-time 3 "$DASH/" 2>/dev/null; }
eventually 40 up || fail "the dashboard never answered on $DASH: $(tail -n 50 "$WORK/dashboard.log")"
services() { curl -fsS --max-time 30 "$DASH/api/fleet/services?text=cost"; }
key_of() { services | jq -er --arg n "$1" '[.services[] | select(.name == $n) | .key][0] // empty'; }
known() { [ -n "$(key_of cost-labelled)" ] && [ -n "$(key_of cost-unlabelled)" ]; }
eventually 40 known || fail "the fleet does not hold both services: $(services 2>&1 | head -c 1000)"
LABELLED="$(key_of cost-labelled)"
UNLABELLED="$(key_of cost-unlabelled)"
cost() { curl -fsS --max-time 30 "$DASH/api/fleet/cost?by=service&limit=100"; }
# OpenCost needs a few scrape windows before it allocates anything.
attributed() {
  cost | jq -e --arg k "$LABELLED" '([.items[] | select(.key == $k) | .amounts[] | select(.currency == "USD") | .amount] | add // 0) > 0
    and any(.sources[]; .id == "opencost:kind" and .status == "available" and (.asOf | length > 0) and (.currencies | index("USD") != null))' >/dev/null
}
eventually 200 attributed || fail "the cost answer never attributed a positive USD amount to $LABELLED from opencost:kind: $(cost 2>&1 | head -c 2000)"
pass "cost-labelled: $(cost | jq -r --arg k "$LABELLED" '[.items[] | select(.key == $k) | .amounts[0] | "\(.amount) \(.currency)"][0]') from opencost:kind as of $(cost | jq -r '[.sources[] | select(.id == "opencost:kind") | .asOf][0]')"

section "STEP 4 (unknown): the unlabelled workload's spend is Unknown, never 0"
TIMING_PHASE=unknown
cost | jq -e --arg k "$UNLABELLED" '(any(.items[]; .key == $k) | not) and ((.unattributed // []) | length > 0)' >/dev/null \
  || fail "$UNLABELLED has a cost row or the unattributed share is not named: $(cost | head -c 2000)"
pass "$UNLABELLED has no cost row (Unknown) and the unattributed share is named: $(cost | jq -c '.unattributed')"

section "STEP 5 (unread): an unread OpenCost is named and the contract answers stay as complete"
TIMING_PHASE=unread
BEFORE="$(services | jq -r .meta.completeness)"
kill "$OC_PF_PID" 2>/dev/null || true
OC_PF_PID=""
unread() { cost | jq -e 'any(.sources[]; .id == "opencost:kind" and .status != "available" and .error.code == "COST_UNREAD") and .completeness == "partial"' >/dev/null; }
eventually 60 unread || fail "the cost answer does not name opencost:kind unread: $(cost 2>&1 | head -c 2000)"
AFTER="$(services | jq -r .meta.completeness)"
[ "$AFTER" = "$BEFORE" ] || fail "the contract answers read $BEFORE before OpenCost went unread and $AFTER after"
pass "opencost:kind reads COST_UNREAD: $(cost | jq -r '[.sources[] | select(.id == "opencost:kind") | .error.message][0]'); the contract answers stay $AFTER"

echo
echo "OPENCOST COST SOURCE PASS"
