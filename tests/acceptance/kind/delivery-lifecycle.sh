#!/usr/bin/env bash
# Kind acceptance for how delivery starts, steps aside, pauses and leaves
# (#550): one cluster, four installs of the pacto-operator chart in a row.
#
# It proves against the cluster:
#   1. default_profile_no_promoter: with only the registry set, the chart
#      renders no delivery promoter and no delivery CRD (delivery is opt-in);
#   2. gate_only_kargo: with the two Kargo CRDs served, profile platform and a
#      pactified workload, the promoter creates no Stage, OCIRepository,
#      Kustomization or Application across two resyncs, the environments view
#      says Kargo owns promotion and `pacto delivery ladder confirm` prints
#      "Promotion is owned by Kargo";
#   3. paused: with the promoter scaled to 0 past its heartbeat Lease,
#      `pacto delivery status` shows the hand-written Stage paused with reason
#      PromoterNotSeen and an asOf, the workload is untouched, and the state
#      clears once the promoter is back;
#   4. uninstall_keeps: helm uninstall releases the record finalizer of a
#      concluded operation the recorder (off) never recorded, the hook log
#      names it, the namespace and its Deployment stay and no hook
#      ServiceAccount, ClusterRole or ClusterRoleBinding remains.
# The namespaces Pacto creates, their deletion with
# delivery.uninstall.deleteNamespaces and the service-wide raise need the
# installation ladder and its keyless publishers: delivery-environments.sh
# proves them.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-lifecycle}"
NS=pacto-system
DNS=pacto-delivery
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5608
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
HOOK=pacto-operator-delivery-uninstall
DELIVERY_GROUP=delivery.pacto.trianalab.io
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"

dump_lifecycle() {
  echo "--- stages, operations, leases ---"
  kubectl get "stages.$DELIVERY_GROUP,operations.$DELIVERY_GROUP" -A -o yaml || true
  kubectl -n "$DNS" get lease -o yaml || true
  echo "--- environments view ---"
  kubectl -n "$DNS" get configmap pacto-delivery-environments -o yaml || true
  echo "--- logs deploy/pacto-operator-delivery and the uninstall hook ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
  kubectl -n "$NS" logs "job/$HOOK" || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_lifecycle; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in jq helm curl; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
WORK="$(mktemp -d)"

section "create the cluster and build the images and pacto"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
FLUX_IMAGES=()
for c in source-controller kustomize-controller helm-controller; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${FLUX_IMAGES[@]}"
for n in "$NS" "$DNS" payments; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"

# install_pacto ARGS... — the chart from the working tree with the images this
# run built, the in-cluster registry as the organization's, plus ARGS.
install_pacto() {
  helm install pacto "$PACTO_CHART" -n "$NS" --set global.imageRegistry= \
    --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never --set fullnameOverride=pacto-operator \
    --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
    --set delivery.createNamespace=false --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" \
    --set delivery.image.pullPolicy=Never --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.resync=15s \
    "$@" --wait --timeout 300s >/dev/null
}
uninstall_pacto() { helm uninstall pacto -n "$NS" --wait --timeout 300s >/dev/null; }
delivery_crds() { kubectl get crd -o json | jq --arg g "$DELIVERY_GROUP" '[.items[] | select(.spec.group == $g)] | length'; }
delivery_deploys() { kubectl get deploy -A -o json | jq -r '[.items[] | select(.metadata.name | contains("-delivery")) | "\(.metadata.namespace)/\(.metadata.name)"] | join(" ")'; }

section "SCENARIO 1 default_profile_no_promoter: only the registry set, no delivery"
install_pacto || fail "helm install pacto with the default profile did not roll out"
[ -z "$(delivery_deploys)" ] || fail "the default profile runs a delivery Deployment: $(delivery_deploys)"
[ "$(delivery_crds)" = 0 ] || fail "the default profile installed $(delivery_crds) delivery CRDs"
uninstall_pacto || fail "helm uninstall of the default profile failed"
pass "the default profile with a registry runs no delivery promoter and serves no delivery CRD"

section "SCENARIO 2 gate_only_kargo: profile platform with the Kargo CRDs served"
kubectl apply -f "$HERE/fixtures/delivery-lifecycle/kargo-crds.yaml" >/dev/null
for c in stages warehouses; do
  kubectl wait --for=condition=Established --timeout=60s "crd/$c.kargo.akuity.io" >/dev/null || fail "the Kargo CRD $c is not served"
done
bd="$WORK/payments"
mkdir -p "$bd"
cat > "$bd/pacto.yaml" <<'YAML'
pactoVersion: "2.6"
service:
  name: payments
  version: 1.0.0
  owner: {team: team-payments, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
YAML
PAYMENTS="$(push_bundle "$PACTO" "$LOCAL_REG_PORT" "$bd" "payments:1.0.0")"
[ -n "$PAYMENTS" ] || fail "pushing payments resolved no digest"
kubectl -n payments create deployment payments --image="${PAUSE_IMG%@*}" --dry-run=client -o yaml | kubectl -n payments apply -f - >/dev/null
kubectl "${HAND[@]}" -n payments apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: payments}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://${REG_HOST}/demo/payments@${PAYMENTS}"}
  target: {workloadRef: {name: payments, kind: Deployment}}
YAML
install_pacto --set profile=platform --set platform.flux.install=true --set delivery.environments.enabled=true \
  || fail "helm install pacto with profile platform did not roll out"
view() { kubectl -n "$DNS" get configmap pacto-delivery-environments -o jsonpath='{.data.view\.json}' 2>/dev/null; }
owned_by_kargo() { view | jq -e '(.promotionOwnedBy // []) == ["Kargo"]' >/dev/null 2>&1; }
eventually 40 owned_by_kargo || fail "the environments view does not say Kargo owns promotion: $(view | jq -c '{promotionOwnedBy, idle, completeness}')"
created() {
  kubectl get "stages.$DELIVERY_GROUP,ocirepositories.source.toolkit.fluxcd.io,kustomizations.kustomize.toolkit.fluxcd.io" -A -o name
  if kubectl get crd applications.argoproj.io >/dev/null 2>&1; then kubectl get applications.argoproj.io -A -o name; fi
}
nothing_created() { [ -z "$(created)" ]; }
# Two resyncs (delivery.promoter.resync=15s) and a margin.
always 14 nothing_created || fail "a gate-only promoter created objects: $(created)"
out="$("$PACTO" delivery ladder confirm --delivery-namespace "$DNS" 2>&1 || true)"
grep -qF "Promotion is owned by Kargo" <<<"$out" || fail "pacto delivery ladder confirm does not say Kargo owns promotion: $out"
uninstall_pacto || fail "helm uninstall of profile platform failed"
kubectl delete -f "$HERE/fixtures/delivery-lifecycle/kargo-crds.yaml" --wait --timeout=60s >/dev/null
pass "with Kargo's CRDs served the promoter created nothing in two resyncs and every surface says Kargo owns promotion"

section "SCENARIO 3 paused: the promoter scaled to 0 past its heartbeat"
# Flux stays from scenario 2 (its objects keep helm.sh/resource-policy keep),
# so delivery.flux turns on; the recorder stays off. kind's kubernetes-admin
# (kubeadm:cluster-admins, not system:masters) creates the labelled pointer
# below as the GitOps controller would, so it joins gitopsUsers.
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","kubernetes-admin"]'
install_pacto --set delivery.enabled=true --set delivery.uninstall.wait=20s \
  --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" || fail "helm install pacto with delivery did not roll out"
kubectl "${HAND[@]}" -n payments apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: payments-candidates}
spec: {interval: 1m, suspend: true, insecure: true, url: "oci://${REG_HOST}/apps/payments", ref: {tag: candidate}}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: payments
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec: {interval: 1m, suspend: true, insecure: true, url: "oci://${REG_HOST}/apps/payments", ref: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments}
spec:
  service: {name: payments}
  environment: staging
  applyRef: {name: payments}
  workload: {kind: Deployment, name: payments}
  candidates: {ociRepositoryRef: {name: payments-candidates}}
  startLevel: advise
YAML
status_json() { "$PACTO" delivery status --service payments -n payments --delivery-namespace "$DNS" --output-format json 2>/dev/null; }
row() { status_json | jq -c '.stages[0] // {}'; }
running() { row | jq -e '.state != null and .state != "paused"' >/dev/null 2>&1; }
eventually 40 running || fail "the Stage payments never read as running: $(row)"
kubectl -n "$DNS" get lease "pacto-delivery" >/dev/null 2>&1 || fail "the promoter publishes no heartbeat Lease pacto-delivery in $DNS"
pass "payments reads $(row | jq -r .state) while the promoter renews its heartbeat"

section "a person freezes payments: one concluded operation the recorder (off) never records"
SERVER="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')"
CA="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"
CERT="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-certificate-data}')"
KEY="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-key-data}')"
ALICE="$WORK/alice.kubeconfig"
cat > "$ALICE" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users:
- name: alice
  user:
    client-certificate-data: "$CERT"
    client-key-data: "$KEY"
    as: alice
    as-groups: [team-payments]
contexts: [{name: c, context: {cluster: kind, user: alice}}]
current-context: c
YAML
kubectl -n payments create rolebinding alice-edit --clusterrole=edit --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
# Any name but the ones the promoter raises its own under (-freeze among them).
FREEZE=lifecycle-hold
out="$(KUBECONFIG="$ALICE" "$PACTO" delivery propose -n payments --delivery-namespace "$DNS" --stage payments --type freeze --name "$FREEZE" --reason "the lifecycle run freezes" 2>&1)" \
  || fail "alice could not propose the freeze: $out"
eventually 40 concluded payments "$FREEZE" || fail "payments/$FREEZE never concluded: $(field payments "$FREEZE" phase) $(field payments "$FREEZE" message)"
[[ "$(outcome payments "$FREEZE")" == Succeeded/* ]] || fail "payments/$FREEZE concluded $(outcome payments "$FREEZE")"
finalizers() { kubectl -n payments get operation "$FREEZE" -o json | jq -c '.metadata.finalizers // []'; }
[ "$(finalizers)" = '["delivery.pacto.trianalab.io/record"]' ] || fail "the concluded freeze does not hold the record finalizer: $(finalizers)"
pass "alice's freeze concluded and holds the record finalizer, the recorder being off"

generation() { kubectl -n payments get deploy payments -o jsonpath='{.metadata.generation}'; }
GEN="$(generation)"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=0 >/dev/null
kubectl -n "$DNS" wait --for=delete pod -l app.kubernetes.io/component=delivery-promoter --timeout=120s >/dev/null 2>&1 || true
# The Lease lasts 90s: the row reads paused once renewTime plus 90s passed.
paused() { row | jq -e '.state == "paused" and .paused.reason == "PromoterNotSeen" and (.paused.asOf // "") != ""' >/dev/null 2>&1; }
eventually 60 paused || fail "with the promoter at 0 payments does not read paused (PromoterNotSeen with an asOf): $(row)"
status_json | jq -e '(.asOf // "") != "" and (.completeness // "") != ""' >/dev/null || fail "the paused status names no asOf or completeness: $(status_json | jq -c '{asOf, completeness}')"
[ "$(generation)" = "$GEN" ] || fail "the Deployment payments moved while the promoter was down: generation $GEN, now $(generation)"
pass "with the promoter down payments reads paused ($(row | jq -c .paused)) and its Deployment kept generation $GEN"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=1 >/dev/null
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter did not come back"
eventually 40 running || fail "payments still reads paused once the promoter is back: $(row)"
pass "the pause cleared once the promoter renewed its heartbeat: payments reads $(row | jq -r .state)"

section "SCENARIO 4 uninstall_keeps: helm uninstall releases the finalizer and names the unrecorded operation"
uninstall_pacto || fail "helm uninstall with delivery did not finish"
log="$(kubectl -n "$NS" logs "job/$HOOK" 2>&1)" || fail "the uninstall hook's log cannot be read: $log"
grep -qF "uninstall: released payments/$FREEZE (freeze, " <<<"$log" || fail "the hook log does not name payments/$FREEZE: $log"
grep -qF "concluded unrecorded" <<<"$log" || fail "the hook log does not say payments/$FREEZE concluded unrecorded: $log"
grep -qE "[0-9]+ operations concluded but unrecorded \(([^)]*, )?payments/$FREEZE(, [^)]*)?\); finalizers released" <<<"$log" \
  || fail "the hook log has no summary naming payments/$FREEZE: $log"
[ "$(finalizers)" = '[]' ] || fail "payments/$FREEZE still holds finalizers after uninstall: $(finalizers)"
kubectl get namespace payments >/dev/null 2>&1 || fail "uninstall deleted the namespace payments"
kubectl -n payments get deploy payments >/dev/null 2>&1 || fail "uninstall deleted the Deployment payments"
[ "$(delivery_crds)" -gt 0 ] || fail "uninstall deleted the delivery CRDs"
# hook_rbac — every hook object but the Job, which keeps its log readable.
hook_rbac() {
  kubectl -n "$NS" get serviceaccount "$HOOK" -o name 2>/dev/null || true
  kubectl get clusterrole "$HOOK" -o name 2>/dev/null || true
  kubectl get clusterrolebinding "$HOOK" -o name 2>/dev/null || true
  kubectl -n "$DNS" get role,rolebinding "$HOOK" -o name 2>/dev/null || true
}
[ -z "$(hook_rbac)" ] || fail "the uninstall hook left RBAC behind: $(hook_rbac)"
pass "helm uninstall released payments/$FREEZE, named it in the hook log, kept the namespace, its Deployment and the CRDs, and left no hook RBAC"

kill "$REG_PF_PID" 2>/dev/null || true
echo "DELIVERY LIFECYCLE PASS"
