#!/usr/bin/env bash
# Installation profiles on a real API server: hardened, hardened with platform and
# platform (#542).
#
# helm-unittest pins what each profile renders; only a cluster can answer
# `kubectl auth can-i`, run the operator on the namespaced grants hardened
# leaves it, read the cluster id through the kube-system Role, keep the
# delivery namespace Helm would otherwise delete and serve the dashboard's
# capability answer. Every Pacto here checks every 30s (the minimum).
#
# Every release is named pacto-operator by fullnameOverride so the diagnostics
# find their logs. The core CRDs are kept on uninstall, so each new release
# first adopts them (adopt_crds).
#   1. hardened_refuses: profile=hardened with no controller.watchNamespaces
#      fails with the UX text and leaves nothing of the release.
#   2. hardened: release pacto-hd in a namespace created first, watching hd-a,
#      with the in-cluster registry: no ClusterRole or binding, no admission
#      object, no managed dashboard, no pacto-viewer, no Namespace created, no
#      cluster-wide Secret read; the operator reads namespaces/kube-system only,
#      reconciles a Pacto in hd-a and advertises profile [hardened] with the
#      cluster id and a target snapshot push.
#   2b. member_hardened: the snapshot pushed to cluster-<uid> carries a join
#      block naming the cluster and the key the detection advertises
#      (snapshotKeyID), so a hub can list this hardened cluster as a pending
#      member (cluster-join.sh proves the hub side). A hardened cluster cannot
#      be a hub: it renders no delivery, so no approver signers.
#   3. hardened_refuses_delivery: delivery.enabled=true fails and the release
#      revision stays.
#   4. hardened_idp: profile platform at scope namespace turns probing and
#      metrics observation on, still renders no ClusterRole, promoter or
#      composition installer, the detected profile reads [platform,
#      namespace] and pacto block plan environment-offering against that
#      detection is refused EnvironmentNeedsPlatform.
#   5. idp_to_hardened_keeps_delivery_ns: release pacto-kd on platform, then
#      {hardened,platform}: the delivery namespace and a trust ConfigMap in it
#      survive and NOTES say so.
#   6. hardened_gone: uninstalling pacto-hd takes the kube-system Role with it
#      and leaves nothing of the release.
#   6b. observe_hardened: release pacto-ob on profile {observe,hardened}
#      watching hd-a reconciles nothing, advertises both profiles, and the
#      API server's audit log holds no write by a ServiceAccount of pacto-ob
#      outside pacto-ob (the cluster is created from audit_kind_config, as
#      observe.sh's is; observe.sh covers observe alone).
#   7. platform: release pacto-idp cluster-wide: the promoter and the managed
#      dashboard run, and a pacto-viewer signed in reads installation profile
#      [platform], delivery on and the MCP endpoint served from GET /api/capabilities.
#   8. levels: release pacto-lv climbs observe -> govern -> platform and comes
#      back to govern on one cluster, a person's helm upgrade at each step (the
#      operator holds no bind or escalate). At each level `kubectl auth can-i`
#      answers what its RBAC grants and the audit log what it wrote: observe
#      writes nothing outside its namespace, govern writes the Pacto's status,
#      platform runs the promoter, and back at govern the promoter and its
#      ClusterRole are gone.
set -euo pipefail
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/profiles-lib.sh
source "$(dirname "$0")/profiles-lib.sh"

CLUSTER="${KIND_CLUSTER:-pacto-mono}"
HD=pacto-hd   # hardened release and its namespace (also the registry's)
KD=pacto-kd   # platform, then hardened with platform: the kept delivery namespace
PLATFORM=pacto-idp # platform, cluster-wide
LV=pacto-lv   # observe, govern, platform, then govern again
OB=pacto-ob   # observe with hardened
NS="$HD"      # read by install_registry, dump_diag, wait_managed_ready and pf
DNS=pacto-delivery
CHART="$PACTO_CHART"
SA=pacto-operator
DETECTED=pacto-operator-detected
REG_HOST="pacto-registry.${HD}.svc:5000"
LOCAL_DASH_PORT=18521
LOCAL_REG_PORT=18522
HARDENED_WATCH="scope namespace needs controller.watchNamespaces"
HARDENED_DELIVERY="scope namespace renders no ClusterRole and Pacto delivery needs cluster-wide roles: set delivery.enabled=false or leave scope namespace"
KEPT_NS="Pacto delivery is off. Namespace $DNS was kept with its trust config"
# The tags CI's delivery-images archive carries (delivery.sh), so the shard
# loads that archive instead of building.
VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"

for t in jq helm; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

teardown() {
  local r
  for r in "$LV" "$PLATFORM" "$OB" "$KD" "$HD"; do helm uninstall "$r" -n "$r" --wait >/dev/null 2>&1 || true; done
  kubectl delete clusterrole,clusterrolebinding pacto-dashboard --ignore-not-found >/dev/null 2>&1 || true
  kubectl delete ns "$HD" "$KD" "$PLATFORM" "$OB" "$LV" "$DNS" hd-a kd-a lv-a --ignore-not-found --wait=false >/dev/null 2>&1 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && dump_diag "$NS"; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT

section "create the cluster and load the images"
KIND_CFG="$(audit_kind_config)"
cluster_start_bg "$KIND_CFG"
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
ensure_cluster "$KIND_CFG"
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG"
teardown
for ns in "$HD" "$KD" "$PLATFORM" "$OB" "$LV" "$DNS" hd-a kd-a lv-a; do
  eventually 40 sh -c "! kubectl get ns $ns >/dev/null 2>&1" || fail "namespace $ns from an earlier run never went away"
done
kubectl create ns "$HD" >/dev/null
kubectl create ns hd-a >/dev/null
kubectl create ns kd-a >/dev/null

SETS=(--set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never
      --set fullnameOverride=pacto-operator --set controller.stabilizationWindow=5s
      --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never
      --set "insecureRegistries[0]=$REG_HOST" --set "delivery.insecureRegistries[0]=$REG_HOST")

detected_profile() { # JSON_ARRAY — the operator advertises exactly that profile
  detected_json | jq -e --argjson want "$1" '.installation.profile == $want' >/dev/null 2>&1
}
revision() { helm status "$1" -n "$1" -o json | jq -r .version; }
release_leftovers() { # RELEASE — every object labelled with the release, in any namespace
  kubectl get all,role,rolebinding,clusterrole,clusterrolebinding,serviceaccount,configmap -A \
    -l "app.kubernetes.io/instance=$1" -o name 2>/dev/null || true
}
no_cluster_rbac() { # RELEASE — no ClusterRole or binding of the release, none named pacto*
  local left
  left="$(kubectl get clusterrole,clusterrolebinding -l "app.kubernetes.io/instance=$1" -o name)"
  [ -z "$left" ] || fail "release $1 rendered cluster-scoped RBAC: $left"
  [ "$(count_pacto_clusterroles)" = "0" ] || fail "ClusterRoles or bindings named pacto* exist: $(pacto_clusterroles)"
}
apply_pacto() { # NS NAME — an inline contract, nothing to pull
  kubectl "${HAND[@]}" apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $2, namespace: $1}
spec:
  checkIntervalSeconds: 30
  contractRef:
    inline: |
      pactoVersion: '2.0'
      service: {name: $2, version: 1.0.0, owner: {team: audit, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}}
      workload: service
      state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
  target: {workloadRef: {name: $2, kind: Deployment}}
YAML
}
has_status() { [ -n "$(pacto_status "$1" "$2")" ]; }

section "SCENARIO 1 (hardened_refuses): hardened without a namespace list fails"
if out="$(helm install pacto-hr "$CHART" -n "$HD" "${SETS[@]}" --set scope=namespace 2>&1)"; then
  fail "helm install with scope=namespace and no controller.watchNamespaces succeeded"
fi
case "$out" in *"$HARDENED_WATCH"*) ;; *) echo "$out" >&2; fail "the refusal does not say: $HARDENED_WATCH" ;; esac
[ -z "$(kubectl get secret -n "$HD" -l owner=helm -o name)" ] || fail "helm kept a record of the refused release: $(kubectl get secret -n "$HD" -l owner=helm -o name)"
[ -z "$(release_leftovers pacto-hr)" ] || fail "the refused release left objects: $(release_leftovers pacto-hr)"
pass "helm install refuses: $HARDENED_WATCH, and nothing of pacto-hr exists"

section "SCENARIO 2 (hardened): a hardened install renders no cluster-scoped privilege"
install_registry
adopt_crds "$HD"
helm install "$HD" "$CHART" -n "$HD" "${SETS[@]}" --set scope=namespace \
  --set 'controller.watchNamespaces={hd-a}' --set registry="$REG_HOST/acme" --wait --timeout 180s >/dev/null
no_cluster_rbac "$HD"
pass "no ClusterRole or ClusterRoleBinding of $HD and none named pacto*"
adm="$(kubectl get validatingadmissionpolicies,validatingadmissionpolicybindings,validatingwebhookconfigurations,mutatingwebhookconfigurations \
  -l "app.kubernetes.io/instance=$HD" -o name)"
[ -z "$adm" ] || fail "release $HD rendered admission objects: $adm"
pass "no admission policy, binding or webhook configuration of $HD"
always 20 gone -n "$HD" deploy pacto-dashboard || fail "the hardened operator created deploy/pacto-dashboard"
gone -n "$HD" sa pacto-viewer || fail "the hardened install created sa/pacto-viewer"
for ns in pacto-node-agent "$DNS"; do gone ns "$ns" || fail "the hardened install created namespace $ns"; done
pass "no managed dashboard after 60s, no pacto-viewer and no namespace created by the chart"
OP_AS="system:serviceaccount:$HD:$SA"
[ "$(can_i list secrets "$OP_AS" --all-namespaces)" = "no" ] || fail "the hardened operator may list Secrets in every namespace"
[ "$(can_i create clusterroles "$OP_AS")" = "no" ] || fail "the hardened operator may create ClusterRoles"
[ "$(can_i get namespaces/kube-system "$OP_AS" -n kube-system)" = "yes" ] || fail "the hardened operator may not read namespaces/kube-system (the cluster id)"
[ "$(can_i get namespaces/default "$OP_AS" -n default)" = "no" ] || fail "the hardened operator may read namespaces/default"
pass "the operator reads namespaces/kube-system only and no Secret cluster-wide"
apply_pacto hd-a hd-watched
eventually 20 has_status hd-a hd-watched || fail "the Pacto in watched hd-a never got a status"
pass "the Pacto in hd-a reads $(pacto_status hd-a hd-watched)"
eventually 30 detected_profile '["govern","namespace"]' || fail "the detected ConfigMap does not advertise profile [govern, namespace]: $(detected_json | jq -c .installation)"
[ -n "$(detected_json | jq -r '.cluster // empty')" ] || fail "the detected ConfigMap names no cluster id"
# Detection refreshes every five minutes and its first round runs before the
# first push, so the push is read from the registry, not from lastPush.
CLUSTER_ID="$(detected_json | jq -r .cluster)"
REG_PF="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
eventually 60 pushed || { kill "$REG_PF" 2>/dev/null || true; fail "the operator never pushed $REG_HOST/acme/pacto-targets:cluster-$CLUSTER_ID"; }
kill "$REG_PF" 2>/dev/null || true
pass "the operator advertises profile [govern, namespace], cluster $CLUSTER_ID and pushed $REG_HOST/acme/pacto-targets:cluster-$CLUSTER_ID"

section "SCENARIO 2b (member_hardened): the hardened cluster publishes what a hub approves it by"
REG_PF="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
member_join() { # the join block of the snapshot tagged cluster-<uid> in the in-cluster registry
  local uid layer
  uid="$(detected_json | jq -r .cluster)"
  layer="$(curl -fsS -H 'Accept: application/vnd.oci.image.manifest.v1+json' \
    "http://127.0.0.1:${LOCAL_REG_PORT}/v2/acme/pacto-targets/manifests/cluster-$uid" | jq -r '.layers[0].digest')"
  curl -fsS "http://127.0.0.1:${LOCAL_REG_PORT}/v2/acme/pacto-targets/blobs/$layer" |
    jq -r '.dsseEnvelope.payload' | base64 -d | jq -c '.predicate.join // {}'
}
join="$(member_join)" || { kill "$REG_PF" 2>/dev/null || true; fail "the snapshot of $(detected_json | jq -r .cluster) could not be read"; }
kill "$REG_PF" 2>/dev/null || true
jq -e --arg k "$(detected_json | jq -r '.installation.snapshotKeyID // ""')" \
  '.keyID == $k and $k != "" and .publicKey != "" and .name != "" and .nameSource != ""' <<<"$join" >/dev/null \
  || fail "the hardened snapshot carries no join block naming the advertised snapshotKeyID: $join"
no_cluster_rbac "$HD"
pass "the hardened member's snapshot names $(jq -r '"\(.name) (\(.nameSource))"' <<<"$join") and key sha256:$(jq -r .keyID <<<"$join"); still no ClusterRole"

section "SCENARIO 3 (hardened_refuses_delivery): delivery under hardened fails"
before="$(revision "$HD")"
if out="$(helm upgrade "$HD" "$CHART" -n "$HD" --reuse-values --set delivery.enabled=true 2>&1)"; then
  fail "helm upgrade with delivery.enabled=true under profile hardened succeeded"
fi
case "$out" in *"$HARDENED_DELIVERY"*) ;; *) echo "$out" >&2; fail "the refusal does not say: $HARDENED_DELIVERY" ;; esac
[ "$(revision "$HD")" = "$before" ] || fail "the refused upgrade moved $HD from revision $before to $(revision "$HD")"
pass "helm upgrade refuses delivery under hardened and $HD stays at revision $before"

section "SCENARIO 4 (hardened_idp): hardened with platform turns observation on and stays namespaced"
helm upgrade "$HD" "$CHART" -n "$HD" --reuse-values --set profile=platform --set scope=namespace --wait --timeout 180s >/dev/null
argv="$(op_args)"
jq -e 'index("--enable-probing=on") and index("--enable-metrics-observation=on") and index("--profile=platform") and index("--scope=namespace")' <<<"$argv" >/dev/null \
  || fail "the operator does not run with probing and metrics observation on and --profile=platform --scope=namespace: $argv"
no_cluster_rbac "$HD"
[ -z "$(kubectl get deploy -A -l app.kubernetes.io/component=delivery-promoter -o name)" ] || fail "hardened with platform installed a delivery promoter"
pass "probing and metrics observation on, no ClusterRole and no promoter"
eventually 30 detected_profile '["platform","namespace"]' || fail "the detected profile never read [platform, namespace]: $(detected_json | jq -c .installation.profile)"
pass "the operator advertises profile [platform, namespace]"
if kubectl get serviceaccount,role,rolebinding -A -l app.kubernetes.io/instance="$HD" -o name | grep -q pacto-composition-installer; then
  fail "scope namespace rendered the composition installer"
fi
HD_DETECTED="$(mktemp)"
detected_json > "$HD_DETECTED"
PACTO_CLI="$(build_pacto)"
plan="$(KUBECONFIG=/dev/null "$PACTO_CLI" block plan environment-offering/pr-482 --registry "$REG_HOST/acme" --detected "$HD_DETECTED" -o json 2>/dev/null || true)"
if ! grep -q EnvironmentNeedsPlatform <<<"$plan" || ! grep -q 'need profile platform' <<<"$plan"; then
  fail "an environment-offering plan under scope namespace is not refused EnvironmentNeedsPlatform: $plan"
fi
pass "scope namespace renders no composition installer and an environment-offering plan is refused EnvironmentNeedsPlatform"
kubectl -n hd-a delete pacto hd-watched --wait >/dev/null

section "SCENARIO 5 (idp_to_hardened_keeps_delivery_ns): dropping delivery keeps its namespace"
adopt_crds "$KD"
helm install "$KD" "$CHART" -n "$KD" --create-namespace "${SETS[@]}" --set profile=platform \
  --set 'controller.watchNamespaces={kd-a}' --wait --timeout 240s >/dev/null
kubectl -n "$DNS" create configmap e2e-trust --from-literal=trust.yaml='keys: []' >/dev/null
out="$(helm upgrade "$KD" "$CHART" -n "$KD" --reuse-values --set profile=platform --set scope=namespace --wait --timeout 180s)"
case "$out" in *"$KEPT_NS"*) ;; *) echo "$out" >&2; fail "the upgrade NOTES do not say: $KEPT_NS" ;; esac
kubectl get ns "$DNS" >/dev/null 2>&1 || fail "the upgrade to hardened deleted namespace $DNS"
kubectl -n "$DNS" get configmap e2e-trust >/dev/null 2>&1 || fail "the upgrade to hardened deleted the trust ConfigMap in $DNS"
pass "namespace $DNS and its trust ConfigMap survive the upgrade and NOTES say so"
# The platform operator made the dashboard's ClusterRole; once hardened it may not delete
# it, so it warns with the command instead, and that command is what clears it.
stale_warned() { [ -n "$(kubectl -n "$KD" get events --field-selector reason=StaleClusterRBAC -o name)" ]; }
eventually 20 stale_warned || fail "the hardened operator never warned about the platform install's pacto-dashboard ClusterRole"
pass "the hardened operator warns that it may not remove the platform install's ClusterRole"
helm uninstall "$KD" -n "$KD" --wait >/dev/null
kubectl delete clusterrole,clusterrolebinding pacto-dashboard --ignore-not-found >/dev/null
assert_release_gone "$KD"
# The platform release kept its pacto-environments Namespace; the next platform release must own it afresh.
kubectl delete ns "$DNS" "$KD" pacto-environments --ignore-not-found --wait --timeout=120s >/dev/null

section "SCENARIO 6 (hardened_gone): uninstalling the hardened release leaves nothing"
CI_ROLE="pacto-operator-$HD-cluster-identity"
helm uninstall "$HD" -n "$HD" --wait >/dev/null
eventually 20 gone -n kube-system role "$CI_ROLE" || fail "role/$CI_ROLE in kube-system outlived $HD"
eventually 20 gone -n kube-system rolebinding "$CI_ROLE" || fail "rolebinding/$CI_ROLE in kube-system outlived $HD"
assert_release_gone "$HD"
eventually 20 gone -n "$HD" configmap "$DETECTED" || fail "configmap/$DETECTED outlived $HD by 60s"
pass "the kube-system Role and binding and the detected ConfigMap went with $HD"

section "SCENARIO 6b (observe_hardened): observe with hardened writes nothing outside its namespace"
NS="$OB"
adopt_crds "$OB"
helm install "$OB" "$CHART" -n "$OB" --create-namespace "${SETS[@]}" --set profile=observe --set scope=namespace \
  --set 'controller.watchNamespaces={hd-a}' --wait --timeout 180s >/dev/null
no_cluster_rbac "$OB"
apply_pacto hd-a ob-watched
ob_profile() { detected_json | jq -e '.installation.profile == ["observe", "namespace"]' >/dev/null 2>&1; }
eventually 30 ob_profile || fail "the detected profile never read [observe, namespace]: $(detected_json | jq -c .installation.profile)"
# A minute of reconciling (twenty rounds 3s apart): the Pacto in the watched
# namespace, detection and the linker all had their turn to write.
no_status() { [ -z "$(pacto_status hd-a ob-watched)" ]; }
always 20 no_status || fail "the observe operator wrote the status of hd-a/ob-watched: $(pacto_status hd-a ob-watched)"
assert_no_foreign_writes "$OB"
pass "observe with hardened advertises both profiles, leaves hd-a/ob-watched without a status and writes nothing outside $OB"
kubectl -n hd-a delete pacto ob-watched --wait >/dev/null
helm uninstall "$OB" -n "$OB" --wait >/dev/null
assert_release_gone "$OB"
kubectl delete ns "$OB" --wait=false >/dev/null 2>&1 || true

section "SCENARIO 7 (platform): platform runs delivery and the dashboard says so"
NS="$PLATFORM"
adopt_crds "$PLATFORM"
helm install "$PLATFORM" "$CHART" -n "$PLATFORM" --create-namespace "${SETS[@]}" --set profile=platform \
  --set registry="$REG_HOST/acme" --wait --timeout 240s >/dev/null
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter Deployment is not ready"
wait_managed_ready pacto-dashboard >/dev/null || fail "dashboard Deployment not Ready"
pass "the promoter and the managed dashboard are ready"
eventually 30 detected_profile '["platform"]' || fail "the detected profile never read [platform]: $(detected_json | jq -c .installation.profile)"
DASH_PF="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
SESSION="$(dash_token_login "$LOCAL_DASH_PORT" "$(kubectl -n "$PLATFORM" create token pacto-viewer --audience pacto-dashboard --duration 10m)" link)"
[[ -n "$SESSION" && "$SESSION" != *" "* ]] || { kill "$DASH_PF" 2>/dev/null || true; fail "the pacto-viewer token did not sign in: $SESSION"; }
idp_answer() {
  installation | jq -e '.profile.value == ["platform"] and .delivery.enabled == true and .mcp.served == true' >/dev/null
}
eventually 40 idp_answer || {
  installation >&2 || true
  kill "$DASH_PF" 2>/dev/null || true
  fail "GET /api/capabilities does not read installation profile [platform], delivery on and the MCP endpoint served"
}
kill "$DASH_PF" 2>/dev/null || true
pass "GET /api/capabilities reads installation profile [platform], delivery enabled and mcp served true"
helm uninstall "$PLATFORM" -n "$PLATFORM" --wait >/dev/null
# The platform operator applied the dashboard's ClusterRole at run time, so
# helm leaves it; scenario 8's observe install renders its own and would collide.
kubectl delete clusterrole,clusterrolebinding pacto-dashboard --ignore-not-found >/dev/null
helm_teardown "$PLATFORM"
kubectl delete ns "$DNS" pacto-environments --wait=false >/dev/null 2>&1 || true

section "SCENARIO 8 (levels): observe -> govern -> platform -> govern on one release"
NS="$LV"
eventually 60 gone ns "$DNS" || fail "namespace $DNS from scenario 7 never went away"
kubectl create ns lv-a >/dev/null
adopt_crds "$LV"
OPSA="system:serviceaccount:$LV:$SA"
PROMOTER="system:serviceaccount:$DNS:pacto-operator-delivery"
can() { kubectl auth can-i "$@" >/dev/null 2>&1; }
# writes_since NS RESOURCE SINCE — writes by ServiceAccounts of NS on RESOURCE
# the audit log holds after SINCE (RFC 3339, the API server's clock).
writes_since() {
  docker exec "${CLUSTER}-control-plane" cat /var/log/kubernetes/kube-apiserver-audit.log 2>/dev/null \
    | jq -c --arg ns "$1" --arg r "$2" --arg t "$3" 'select(.user.username | startswith("system:serviceaccount:" + $ns + ":"))
      | select(.verb as $v | ["create", "update", "patch"] | index($v)) | select(.objectRef.resource == $r and .stageTimestamp > $t)' \
    | grep -c . || true
}
level() { # LEVEL — a person's helm upgrade to LEVEL, and the operator advertises it
  helm upgrade "$LV" "$CHART" -n "$LV" --reuse-values --set profile="$1" --wait --timeout 240s >/dev/null || fail "helm upgrade to profile $1 failed"
  eventually 30 detected_profile "[\"$1\"]" || fail "the detected profile never read [$1]: $(detected_json | jq -c .installation.profile)"
}
helm install "$LV" "$CHART" -n "$LV" --create-namespace "${SETS[@]}" --set profile=observe --set registry="$REG_HOST/acme" --wait --timeout 180s >/dev/null
eventually 30 detected_profile '["observe"]' || fail "the detected profile never read [observe]: $(detected_json | jq -c .installation.profile)"
apply_pacto lv-a lv-watched
can patch pactos.pacto.trianalab.io --subresource=status -n lv-a --as "$OPSA" && fail "observe lets the operator write a Pacto's status"
lv_unwritten() { [ -z "$(pacto_status lv-a lv-watched)" ]; }
always 20 lv_unwritten || fail "the observe operator wrote the status of lv-a/lv-watched"
assert_no_foreign_writes "$LV"
pass "observe: no RBAC to write a Pacto's status, no status written, nothing written outside $LV"

T1="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
level govern
can patch pactos.pacto.trianalab.io --subresource=status -n lv-a --as "$OPSA" || fail "govern does not let the operator write a Pacto's status"
eventually 40 has_status lv-a lv-watched || fail "the govern operator never wrote the status of lv-a/lv-watched"
[ "$(writes_since "$LV" pactos "$T1")" -gt 0 ] || fail "the audit log holds no Pacto status write by $LV since govern"
gone -n "$DNS" deploy pacto-operator-delivery || fail "govern runs the promoter"
pass "govern: the operator writes the Pacto's status (audit log), and no promoter runs"

level platform
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "platform does not run the promoter"
can patch stages.delivery.pacto.trianalab.io --subresource=status -A --as "$PROMOTER" || fail "platform does not let the promoter write a Stage's status"
pass "platform: the promoter runs and may write delivery status"

T3="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
level govern
eventually 60 gone -n "$DNS" deploy pacto-operator-delivery || fail "back at govern the promoter still runs"
can patch stages.delivery.pacto.trianalab.io --subresource=status -A --as "$PROMOTER" && fail "back at govern the promoter keeps its RBAC"
[ -z "$(kubectl get clusterrole pacto-operator-delivery-promoter -o name 2>/dev/null)" ] || fail "back at govern the promoter ClusterRole is left"
[ "$(writes_since "$DNS" stages "$T3")" -eq 0 ] || fail "the promoter wrote Stages after the lowering"
can patch pactos.pacto.trianalab.io --subresource=status -n lv-a --as "$OPSA" || fail "back at govern the operator lost the Pacto status write"
pass "govern again: the promoter, its ClusterRole and its writes are gone; the operator keeps govern's grants"
kubectl -n lv-a delete pacto lv-watched --wait >/dev/null
helm uninstall "$LV" -n "$LV" --wait >/dev/null
helm_teardown "$LV"
kubectl delete ns lv-a "$DNS" --wait=false >/dev/null 2>&1 || true

echo
echo "PROFILES E2E PASS"
