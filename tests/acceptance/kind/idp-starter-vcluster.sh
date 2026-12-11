#!/usr/bin/env bash
# Kind acceptance for the starter catalog's vcluster environment offering
# (#609): the reference environment composition creates a virtual cluster
# in a consumer namespace with no cloud account, installs the member baseline
# inside it and exposes its kubeconfig Secret and token issuer.
#
# A composition test, with no Pacto flow (515-S13 runs the environment through
# Pacto): one profile platform install, release pacto-operator in
# pacto-operator-system (the coordinates the composition reads its member
# chart from), with its Flux, Crossplane, Envoy Gateway and cert-manager, the
# in-cluster zot registry holding this build's operator chart, and
# platform.member naming that chart with the locally built images. The vcluster
# interface's XRD and the vcluster adapter's Compositions are applied from
# catalog/starter as `pacto block publish` would copy them, with the
# Function the adapter package's crossplane.yaml pins.
#
# It proves against the cluster, in this order:
#   1. vcluster_ready: one VCluster XR (class vcluster-small through the
#      adapter's Composition vcluster-vcluster-vcluster-small, Kubernetes 1.36,
#      ttlHours 48) reads Ready, and its status carries every output the
#      interface requires (the kubeconfig Secret and the OIDC issuer) and the
#      expiry;
#   2. member_baseline: through that kubeconfig, the operator Deployment
#      inside the virtual cluster is Available at the host's chart version,
#      its Envoy Gateway and cert-manager HelmReleases read Ready and the
#      virtual API server publishes the issuer the status names;
#   3. delete_keeps_volume: deleting the XR uninstalls the member release and
#      the vcluster release, and the vcluster's volume stays.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-idp-starter-vcluster}"
NS=pacto-operator-system
APP_NS=team-preview
XR_NAME=preview
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5621
LOCAL_VC_PORT=5622
CONTROLLERS=(source-controller kustomize-controller helm-controller)
XRD=vclusters.catalog.pacto.trianalab.io
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# The interface's XRD and the adapter package, whose Compositions are named
# <interface>-<adapter>-<class>.
IFACE="$_PACTO_ROOT/catalog/starter/interfaces/vcluster"
PKG="$_PACTO_ROOT/catalog/starter/adapters/vcluster/vcluster/crossplane"
COMP=vcluster-vcluster

dump_vcluster() {
  echo "--- vclusters, Flux objects and usages ($APP_NS) ---"
  kubectl get "$XRD" -A -o yaml || true
  kubectl -n "$APP_NS" get gitrepositories,ocirepositories,helmreleases,usages.protection.crossplane.io -o yaml || true
  kubectl -n "$APP_NS" get pods,statefulsets,pvc -o wide || true
  echo "--- logs flux-system helm-controller ---"
  kubectl -n flux-system logs deploy/helm-controller --tail=200 || true
  echo "--- logs crossplane ---"
  kubectl -n "$NS" logs deploy/crossplane --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_vcluster; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in jq helm curl; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
CHART_VER="$(awk '$1 == "version:" { print $2; exit }' "$PACTO_CHART/Chart.yaml")"

section "create the cluster and load the operator, delivery and Flux images"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
FLUX_IMAGES=()
for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
ensure_cluster
# The vcluster, Envoy Gateway, cert-manager and Function images are pulled in
# the cluster by digest or by the upstream charts: no load stands in for them.
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PACTO_CROSSPLANE_IMAGE%@*}" "${FLUX_IMAGES[@]}"
for n in "$NS" "$APP_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done

section "push this build's operator chart to the in-cluster registry"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
TGZ="$(package_chart "$PACTO_CHART")"
pushed="$(helm push "$TGZ" "oci://127.0.0.1:${LOCAL_REG_PORT}/charts" --plain-http 2>&1)" || fail "helm push of the operator chart failed: $pushed"
CHART_DIGEST="$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$pushed" | head -1)"
[ -n "$CHART_DIGEST" ] || fail "helm push named no digest: $pushed"
# The vcluster chart the package pins by digest is mirrored byte for byte, so
# the in-cluster copy has the same digest the release mirror serves.
bash "$_PACTO_ROOT/release/mirror/push.sh" push "127.0.0.1:${LOCAL_REG_PORT}/mirror" >/dev/null || fail "mirroring the vcluster chart failed"
kill "$REG_PF_PID" 2>/dev/null || true
MEMBER_CHART="oci://$REG_HOST/charts/pacto-operator"
# The composition pulls the member chart by digest only (KB-S13-1).
MEMBER_DIGEST="$(awk '/^Digest:/ {print $2}' <<<"$pushed")"
[[ "$MEMBER_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || fail "helm push printed no chart digest: $pushed"
pass "pushed pacto-operator $CHART_VER to $MEMBER_CHART@$MEMBER_DIGEST"

section "helm install pacto: profile platform with Flux, Crossplane, Envoy Gateway, cert-manager and the member chart"
MEMBER_VALUES="$(jq -nc --arg op "$OP_REPO" --arg dl "$DL_REPO" --arg v "$VER" \
  '{global: {imageRegistry: ""}, image: {repository: $op, tag: $v, pullPolicy: "Never"},
    delivery: {image: {repository: $dl, tag: $v, pullPolicy: "Never"}}}')"
helm install pacto-operator "$PACTO_CHART" -n "$NS" --set profile=platform \
  --set platform.flux.install=true --set platform.crossplane.install=true --set platform.gateway.install=true --set platform.certManager.install=true \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set "platform.compositionInstaller.namespaces[0]=$APP_NS" \
  --set platform.member.chart="$MEMBER_CHART" --set platform.member.chartDigest="$MEMBER_DIGEST" --set-json "platform.member.values=$MEMBER_VALUES" \
  --wait --timeout 300s >/dev/null || fail "helm install pacto with profile platform did not roll out"
member_cm() { kubectl -n "$NS" get configmap pacto-operator-idp-member -o json | jq -e --arg c "$MEMBER_CHART" --arg v "$CHART_VER" --arg d "$MEMBER_DIGEST" \
  '.data.chart == $c and .data.version == $v and .data.digest == $d and .data.insecure == "true" and (.data.values | contains("pullPolicy: Never"))' >/dev/null; }
member_cm || fail "pacto-operator-idp-member does not name $MEMBER_CHART $CHART_VER@$MEMBER_DIGEST over plain HTTP with the member values"
wait_ready crossplane 180s >/dev/null || fail "the Crossplane Deployment is not Ready"
for c in "${CONTROLLERS[@]}"; do
  kubectl -n flux-system rollout status "deploy/$c" --timeout=180s >/dev/null || fail "Flux $c is not Ready"
done
pass "pacto-operator, Crossplane and Flux run; pacto-operator-idp-member names the member chart"

section "apply the vcluster package and let Crossplane compose its kinds"
# Crossplane v2 composes any Kubernetes kind once its core may manage it: the
# platform team grants the kinds the vcluster Compositions compose.
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-compose-vcluster
  labels: {rbac.crossplane.io/aggregate-to-crossplane: "true"}
rules:
- apiGroups: [""]
  resources: [serviceaccounts]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [rbac.authorization.k8s.io]
  resources: [roles, rolebindings]
  verbs: [get, list, watch, create, update, patch, delete, escalate, bind]
- apiGroups: [source.toolkit.fluxcd.io]
  resources: [gitrepositories, ocirepositories]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [helm.toolkit.fluxcd.io]
  resources: [helmreleases]
  verbs: [get, list, watch, create, update, patch, delete]
YAML
fn="$(awk '/- function:/ { print $3 }' "$PKG/crossplane.yaml")"
fv="$(awk '/version: sha256:/ { print $2 }' "$PKG/crossplane.yaml")"
kubectl apply -f - >/dev/null <<YAML
apiVersion: pkg.crossplane.io/v1
kind: Function
metadata: {name: crossplane-contrib-function-go-templating}
spec: {package: "$fn@$fv"}
YAML
# The core serves its webhook a little after the Deployment reads Ready.
eventually 60 kubectl apply -f "$IFACE/crossplane/xrd.yaml" >/dev/null || fail "the XRD $XRD was never accepted"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$XRD" --timeout=120s >/dev/null \
  || fail "the XRD $XRD never read Established"
# The Compositions as published, their chart mirror read from the in-cluster
# registry at the same digest.
for c in small standard; do
  echo "---" # the files start with comments, not a separator: one document each
  sed -e "s|url: oci://ghcr.io/trianalab/pacto/mirror/\(.*\)|url: oci://$REG_HOST/mirror/\1\n              insecure: true|" "$PKG/composition-$COMP-vcluster-$c.yaml"
done | kubectl apply -f - >/dev/null
kubectl wait --for=condition=Healthy functions.pkg.crossplane.io --all --timeout=300s >/dev/null \
  || fail "the Function never read Healthy: $(kubectl get functions.pkg.crossplane.io -o wide)"
pass "Crossplane serves $XRD with the adapter's Compositions $COMP-vcluster-small and $COMP-vcluster-standard"

section "vcluster_ready: one VCluster XR reads Ready with its identity in status"
TIMING_PHASE=vcluster_ready
kubectl apply -f - >/dev/null <<YAML
apiVersion: catalog.pacto.trianalab.io/v1
kind: VCluster
metadata: {name: $XR_NAME, namespace: $APP_NS}
spec:
  kubernetesVersion: "1.36"
  ttlHours: 48
  crossplane: {compositionRef: {name: $COMP-vcluster-small}}
YAML
xr_ready() { [ "$(kubectl -n "$APP_NS" get "$XRD" "$XR_NAME" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" = True ]; }
eventually 300 xr_ready || fail "the VCluster $XR_NAME never read Ready"
STATUS="$(kubectl -n "$APP_NS" get "$XRD" "$XR_NAME" -o json | jq -c .status)"
KUBECONFIG_SECRET="$(jq -r .kubeconfigSecret <<<"$STATUS")"
ISSUER="$(jq -r .cluster.oidcIssuer <<<"$STATUS")"
if [ "$KUBECONFIG_SECRET" != "$XR_NAME-kubeconfig" ] || [ "$ISSUER" != "https://$XR_NAME.$APP_NS.svc" ] \
  || ! jq -e '.expiresAt | test("^[0-9-]+T[0-9:]+Z$")' <<<"$STATUS" >/dev/null; then
  fail "the VCluster status names no kubeconfig Secret, issuer or expiry: $STATUS"
fi
# Every status path the interface declares required is reported.
while read -r p; do
  jq -e --arg p "$p" 'getpath($p | split(".")) | . != null and . != ""' <<<"$STATUS" >/dev/null \
    || fail "the VCluster status lacks $p, an output the vcluster interface requires: $STATUS"
done < <(sed -n 's/.*{path: \([a-zA-Z.]*\), required: true}.*/\1/p' "$IFACE/pacto.yaml")
pass "VCluster $XR_NAME is Ready: kubeconfig $KUBECONFIG_SECRET, issuer $ISSUER, expires $(jq -r .expiresAt <<<"$STATUS")"

section "member_baseline: the operator, Envoy Gateway and cert-manager inside the virtual cluster"
TIMING_PHASE=member_baseline
VC_KUBECONFIG="$(mktemp)"
kubectl -n "$APP_NS" get secret "$KUBECONFIG_SECRET" -o jsonpath='{.data.kubeconfig}' | base64 -d > "$VC_KUBECONFIG"
grep -q "server: https://$XR_NAME.$APP_NS.svc:443" "$VC_KUBECONFIG" || fail "the kubeconfig does not name the in-cluster server"
VC_PF_PID="$(NS="$APP_NS" pf "$LOCAL_VC_PORT" "svc/$XR_NAME" 443)"
# vc ARGS... — kubectl against the virtual cluster through the port-forward,
# checking its certificate for the name the kubeconfig uses.
vc() { kubectl --kubeconfig "$VC_KUBECONFIG" --server "https://127.0.0.1:$LOCAL_VC_PORT" --tls-server-name "$XR_NAME.$APP_NS.svc" "$@"; }
operator_available() { [ "$(vc -n "$NS" get deploy pacto-operator -o jsonpath='{.status.conditions[?(@.type=="Available")].status}' 2>/dev/null)" = True ]; }
eventually 200 operator_available || fail "the operator Deployment inside the virtual cluster never read Available"
inner_ver="$(vc -n "$NS" get deploy pacto-operator -o jsonpath='{.metadata.labels.helm\.sh/chart}')"
# Flux's helm-controller installs a chart from an OCIRepository as
# VERSION+<the artifact digest's first 12 hex>, and Helm's label writes + as _.
want_ver="pacto-operator-${CHART_VER}_$(cut -c8-19 <<<"$CHART_DIGEST")"
[ "$inner_ver" = "$want_ver" ] || fail "the member operator runs chart $inner_ver, not the pushed $want_ver"
hr_ready() { [ "$(vc -n "$NS" get helmreleases.helm.toolkit.fluxcd.io "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" = True ]; }
for hr in pacto-operator-envoy-gateway pacto-operator-cert-manager; do
  eventually 300 hr_ready "$hr" || fail "the HelmRelease $hr inside the virtual cluster never read Ready: $(vc -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
done
got_issuer="$(vc get --raw /.well-known/openid-configuration | jq -r .issuer)"
[ "$got_issuer" = "$ISSUER" ] || fail "the virtual API server issues tokens as $got_issuer, the status names $ISSUER"
kill "$VC_PF_PID" 2>/dev/null || true
pass "inside the virtual cluster: pacto-operator $CHART_VER Available, Envoy Gateway and cert-manager Ready, issuer $ISSUER"

section "delete_keeps_volume: deleting the XR uninstalls both releases and keeps the volume"
TIMING_PHASE=delete_keeps_volume
kubectl "${HAND[@]}" -n "$APP_NS" delete "$XRD" "$XR_NAME" --wait=false >/dev/null
hr_gone() { ! kubectl -n "$APP_NS" get helmreleases.helm.toolkit.fluxcd.io "$1" >/dev/null 2>&1; }
eventually 200 hr_gone "$XR_NAME-member" || fail "the member HelmRelease was never uninstalled"
eventually 200 hr_gone "$XR_NAME-vcluster" || fail "the vcluster HelmRelease was never uninstalled"
sts_gone() { ! kubectl -n "$APP_NS" get statefulset "$XR_NAME" >/dev/null 2>&1; }
eventually 100 sts_gone || fail "the vcluster StatefulSet stayed after its release was uninstalled"
kubectl -n "$APP_NS" get pvc "data-$XR_NAME-0" >/dev/null 2>&1 || fail "the vcluster's volume data-$XR_NAME-0 was deleted with it"
pass "the member and vcluster releases are gone and data-$XR_NAME-0 stays"
