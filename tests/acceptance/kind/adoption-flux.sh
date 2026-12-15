#!/usr/bin/env bash
# shellcheck disable=SC2329 # poll helpers are invoked by name, which shellcheck cannot see
# Kind acceptance for the declarative, staged adoption of one Flux
# Kustomization (#632): payments, applied by a Kustomization from a Git
# repository, moves to its signed bundle and back through adoption steps alice
# publishes, signed, to <registry>/pacto-adoptions: the operator applies each
# to the Kustomization's annotations (admission refuses them from anyone
# else, WrittenOutsideBlock), with Flux applying throughout and every write
# following a person's approval record.
#
# The Git host is tests/acceptance/kind/gitserver (go-git clones it over smart
# HTTP); payments 1.4.0 is published with pacto ci --publish and signed
# keylessly by acme's release workflow against a private Sigstore whose
# trusted root the chart is given. Flux is the upstream install, pinned.
#
# Legs, in order:
#   gate      the published gate step (pacto.trianalab.io/gate: impact; a
#             hand-written one is refused) lands in the signed adoptions
#             statement; a clear gate holds nothing (the held reconcile of a
#             breaking change is gitops-flux.sh's)
#   oci_apply the published oci step raises one adopt that waits;
#             alice approves; Pacto creates the pointer OCIRepository at the
#             signed digest, verifying the publisher against the trusted root
#             Secret it put in the Stage namespace (R-18), and repoints the
#             Kustomization, which Flux keeps applying
#   revert    the published revert step raises a release that waits; alice
#             approves; the Kustomization reads its GitRepository again and
#             the pointer is gone
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-adoption-flux}"
NS=pacto-system
DNS=pacto-delivery
APP_NS=payments-staging
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5693
LOCAL_GIT_PORT=5694
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","kubernetes-admin"]'
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/adoption-lib.sh
source "$(dirname "$0")/adoption-lib.sh"

dump_adoption_flux() {
  echo "--- flux sources + kustomizations ---"
  kubectl get gitrepositories,ocirepositories,kustomizations -A -o yaml || true
  echo "--- stages + operations ---"
  kubectl -n "$APP_NS" get stages,operations,approvals -o yaml || true
  echo "--- placements + adoptions ---"
  kubectl -n "$DNS" get configmap pacto-delivery-placements -o yaml || true
  echo "--- logs deploy/pacto-operator-delivery ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=400 || true
  for d in source-controller kustomize-controller; do
    echo "--- logs deploy/$d (flux-system) ---"
    kubectl -n flux-system logs "deploy/$d" --tail=200 || true
  done
  kubectl -n "$GIT_NS" logs deploy/gitserver --tail=100 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_adoption_flux; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; kill "${SS_PID:-}" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl git; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
WORK="$(mktemp -d)"
KEYDIR="$WORK/keys"
mkdir -p "$KEYDIR" "$WORK/shop"

section "create the cluster and build the images, pacto, the signer and the Git host"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building the keyless signer failed"
git_server_image
OP_CHART="$(package_chart "$PACTO_CHART")"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "${PAUSE_IMG%@*}"
for n in "$NS" "$DNS" "$APP_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
CLUSTER_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"

section "payments 1.4.0 published with pacto ci --publish and signed by acme's release workflow"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
publish_service payments 1.4.0
P140="$DEPLOY"
pass "payments 1.4.0: bundle $BUNDLE, deploy artifact $P140"

section "the Git host serves payments' deploy/ (the 1.4.0 manifests)"
git_server_up
REPO="$WORK/payments-git"
render_service payments 1.4.0 "$REPO/deploy"
git_push_fixture "$REPO" payments "payments 1.4.0 from Git"

# The Flux release the chart vendors (files/flux/VERSION).
FLUX_VERSION="v$(vendored_flux version)"
section "Flux $FLUX_VERSION (source and kustomize controllers), before Pacto so the chart grants it"
FLUX_MANIFEST="$(mktemp)"
infra "download Flux $FLUX_VERSION" curl -fsSL --max-time 60 -o "$FLUX_MANIFEST" \
  "$(vendored_flux source)"
kubectl apply --server-side -f "$FLUX_MANIFEST" >/dev/null
kubectl -n flux-system scale deploy helm-controller --replicas=0 >/dev/null 2>&1 || true
# A served ImageUpdateAutomation means Flux owns promotion and Pacto only
# gates: payments is promoted by Pacto here, as delivery.sh sets up.
infra "drop Flux image automation" kubectl delete crd imageupdateautomations.image.toolkit.fluxcd.io --ignore-not-found >/dev/null
infra "roll out Flux's source-controller" kubectl -n flux-system rollout status deploy/source-controller --timeout=240s
infra "roll out Flux's kustomize-controller" kubectl -n flux-system rollout status deploy/kustomize-controller --timeout=240s
kubectl -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata: {name: payments}
spec:
  interval: 20s
  url: $GIT_URL/payments.git
  ref: {branch: main}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: payments}
spec:
  interval: 20s
  prune: true
  targetNamespace: $APP_NS
  sourceRef: {kind: GitRepository, name: payments}
  path: ./deploy
YAML
# ks_json, ks_source, ks_ready — the Kustomization, its source as
# kind/name:path, and its Ready condition status.
ks_json() { kubectl -n "$APP_NS" get kustomization payments -o json 2>/dev/null; }
ks_source() { ks_json | jq -r '"\(.spec.sourceRef.kind)/\(.spec.sourceRef.name):\(.spec.path)"'; }
ks_ready() { [ "$(ks_json | jq -r '[.status.conditions[]? | select(.type == "Ready")][0].status')" = True ]; }
ks_spec() { ks_json | jq -cS '{l: .metadata.labels, a: (.metadata.annotations // {} | with_entries(select(.key | startswith("pacto.trianalab.io/")))), s: .spec}' | openssl dgst -sha256 | awk '{print $NF}'; }

section "Pacto with delivery on (profile govern, the default), the installation ladder off until payments runs"
helm upgrade --install pacto-operator "$OP_CHART" -n "$NS" \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set dashboard.enabled=false --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.enabled=true --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.environments.enabled=false \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set "delivery.publishers.trustedRootNamespaces={$APP_NS}" \
  --wait --timeout 300s >/dev/null || fail "the pacto-operator chart did not roll out"
# deploy/ carries a Pacto, and Flux dry-runs the whole set: it applies once
# the chart has served the Pacto CRD.
eventually 90 ks_ready || fail "Flux never applied payments from Git: $(ks_json | jq -c '.status.conditions')"
pass "Flux applies payments from $GIT_URL/payments.git ./deploy"
pacto_reads() { [ "$(kubectl -n "$APP_NS" get pacto payments -o jsonpath='{.status.contract.version}' 2>/dev/null)" = 1.4.0 ]; }
eventually 60 pacto_reads || fail "the Pacto payments never read its 1.4.0 contract: $(kubectl -n "$APP_NS" get pacto payments -o jsonpath='{.status}')"
helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values --set delivery.environments.enabled=true --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with the installation ladder on did not roll out"
person_init
kubectl -n "$APP_NS" create rolebinding alice-edit --clusterrole=edit --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl create clusterrole adoption-planner --verb=list --resource=pactos.pacto.trianalab.io --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl create clusterrolebinding adoption-planner --clusterrole=adoption-planner --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n "$APP_NS" --as=alice)" = yes ]; }
eventually 60 may_approve || fail "edit in $APP_NS does not let alice create an Approval"
# alice signs every adoption step against a private Sigstore the operator
# takes as an approver signer.
adoption_signer_up
pass "Pacto runs the installation ladder with delivery on and Flux"

section "LEG gate: pacto.trianalab.io/gate: impact lands in the signed adoptions statement"
ADOPTIONS_TAG="127.0.0.1:${LOCAL_REG_PORT}/acme/pacto-targets:adoptions-${CLUSTER_UID}"
adoptions() {
  local layer
  layer="$(oras manifest fetch --plain-http "$ADOPTIONS_TAG" 2>/dev/null | jq -r '.layers[0].digest // empty')" || return 0
  [ -n "$layer" ] || return 0
  oras blob fetch --plain-http --output - "${ADOPTIONS_TAG%:*}@$layer" 2>/dev/null | jq -r '.dsseEnvelope.payload' | base64 -d | jq -c '.predicate'
}
stated() { adoptions | jq -c --arg n "$APP_NS" '[.adoptions[]? | select(.object.kind == "Kustomization" and .object.namespace == $n and .object.name == "payments")][0] // {}'; }
if out="$(kubectl -n "$APP_NS" annotate kustomization payments pacto.trianalab.io/gate=impact --overwrite 2>&1)"; then
  fail "a hand-written gate annotation was admitted"
fi
grep -q WrittenOutsideBlock <<<"$out" || fail "a hand-written gate annotation was refused, but not WrittenOutsideBlock: $out"
adopt_step Kustomization "$APP_NS" payments gate impact/
republish
gated() { stated | jq -e '.step == "gate"' >/dev/null; }
eventually 60 gated || fail "the adoptions statement does not list the Kustomization at the gate: $(stated)"
not_held() { [ -z "$(ks_json | jq -r '.metadata.annotations["pacto.trianalab.io/held"] // empty')" ] && [ "$(ks_json | jq -r '.spec.suspend // false')" = false ]; }
always 15 not_held || fail "a gate with nothing breaking held the Kustomization: $(ks_json | jq -c '{a: .metadata.annotations, s: .spec.suspend}')"
pass "gate: the signed statement lists the Kustomization at the gate (verdict $(stated | jq -r '.gate // "none"')) and nothing holds it"

section "LEG oci_apply: the published oci step raises one adopt; alice approves"
STAGE=payments-staging
adopt_step Kustomization "$APP_NS" payments oci impact/oci
DECLARED="$(ks_spec)"
eventually 90 has_switch_op "$APP_NS" "$STAGE" adopt || fail "no adopt was raised: $(adoption_of Kustomization "$APP_NS" payments) $(adopted_cond "$APP_NS" "$STAGE")"
OP="$(switch_op "$APP_NS" "$STAGE" adopt)"
[ "$(adopted_cond "$APP_NS" "$STAGE")" = AwaitingApproval/False ] || fail "the Stage's Adopted condition reads $(adopted_cond "$APP_NS" "$STAGE")"
not_written() { [ "$(ks_spec)" = "$DECLARED" ] && [ "$(ks_source)" = GitRepository/payments:./deploy ]; }
always 10 not_written || fail "Pacto wrote to the Kustomization before anyone approved"
APPROVAL="$(person_approve alice team-payments "$APP_NS" "$OP")"
[ -n "$APPROVAL" ] || fail "the adopt $OP records no approval by alice"
ptr_json() { kubectl -n "$APP_NS" get ocirepository "$STAGE" -o json 2>/dev/null; }
has_root() { ptr_json | jq -e '.spec.verify.provider == "cosign" and .spec.verify.trustedRootSecretRef.name != null' >/dev/null; }
eventually 60 has_root || fail "the adopt created no pointer $APP_NS/$STAGE verifying against a trusted root: $(ptr_json | jq -c .spec.verify)"
root="$(ptr_json | jq -r '.spec.verify.trustedRootSecretRef.name // empty')"
kubectl -n "$APP_NS" get secret "$root" >/dev/null 2>&1 \
  || fail "the pointer's spec.verify.trustedRootSecretRef names no Secret in $APP_NS: $(ptr_json | jq -c .spec.verify)"
# As in day-one: with a custom trusted root source-controller wants a Rekor
# log in it, and the private Sigstore keylesssign runs has only a timestamp
# authority. Break-glass drops spec.verify once the run has read it; the
# promoter checked the same signature against this root before it raised the
# adopt. It is the one harness write to the pointer.
WHOAMI="$(kubectl auth whoami -o json)"
ADMIN_GROUP_FLAGS=()
while IFS= read -r g; do ADMIN_GROUP_FLAGS+=(--as-group "$g"); done < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$WHOAMI")
kubectl --as "$(jq -r .status.userInfo.username <<<"$WHOAMI")" --as-group pacto:break-glass "${ADMIN_GROUP_FLAGS[@]}" -n "$APP_NS" \
  patch ocirepository "$STAGE" --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
  || fail "the break-glass drop of spec.verify from $APP_NS/$STAGE failed"
wait_concluded "$APP_NS" "$OP" Succeeded/Unverified
ptr_json | jq -e --arg d "$P140" --arg s "$STAGE" --arg r "oci://${REG_HOST}/acme/apps/payments" \
  '.spec.ref.digest == $d and .spec.url == $r and .metadata.labels["delivery.pacto.trianalab.io/apply-ref"] == $s and
   .metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto"' >/dev/null \
  || fail "the pointer $APP_NS/$STAGE does not pin the signed 1.4.0 digest: $(ptr_json | jq -c '{l: .metadata.labels, s: .spec}')"
[ "$(ks_source)" = "OCIRepository/$STAGE:./" ] || fail "the Kustomization does not read the pointer: $(ks_source)"
echo "  write: Kustomization $APP_NS/payments -> $(ks_source), after approval $APPROVAL by alice on $OP"
on_digest() { ks_ready && ks_json | jq -e --arg d "${P140#sha256:}" '.status.lastAppliedRevision // "" | contains($d)' >/dev/null; }
eventually 90 on_digest || fail "Flux never applied the signed bundle: $(ks_json | jq -c '{r: .status.lastAppliedRevision, c: .status.conditions}')"
kubectl -n "$APP_NS" get deploy payments >/dev/null || fail "the workload payments is gone after the switch"
pass "oci_apply: Flux applies $P140 through the pointer, which named the trusted root Secret $root, after approval $APPROVAL"

section "LEG revert: the published revert step raises a release that waits; alice approves"
adopt_step Kustomization "$APP_NS" payments revert impact/
eventually 90 has_switch_op "$APP_NS" "$STAGE" release || fail "no release was raised: $(adoption_of Kustomization "$APP_NS" payments) $(adopted_cond "$APP_NS" "$STAGE")"
ROP="$(switch_op "$APP_NS" "$STAGE" release)"
on_pointer() { [ "$(ks_source)" = "OCIRepository/$STAGE:./" ]; }
always 10 on_pointer || fail "the Kustomization left the pointer before anyone approved the release"
RAPPROVAL="$(person_approve alice team-payments "$APP_NS" "$ROP")"
wait_concluded "$APP_NS" "$ROP" Succeeded/Unverified
[ "$(ks_source)" = GitRepository/payments:./deploy ] || fail "the Kustomization does not read Git again: $(ks_source)"
[ -z "$(ks_json | jq -r '.metadata.labels["delivery.pacto.trianalab.io/apply-ref"] // empty')" ] || fail "the release kept the apply-ref label"
no_ptr() { ! ptr_json >/dev/null; }
eventually 30 no_ptr || fail "the pointer $APP_NS/$STAGE Pacto created is still there"
echo "  write: Kustomization $APP_NS/payments -> $(ks_source), after approval $RAPPROVAL by alice on $ROP"
eventually 90 ks_ready || fail "Flux is not Ready on Git after the release: $(ks_json | jq -c '.status.conditions')"
pass "revert: $ROP returned payments to its GitRepository and deleted the pointer, after approval $RAPPROVAL"

kill "$REG_PF_PID" "${GIT_PF_PID:-}" "${SS_PID:-}" 2>/dev/null || true
echo "ADOPTION FLUX PASS"
