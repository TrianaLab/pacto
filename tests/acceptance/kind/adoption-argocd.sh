#!/usr/bin/env bash
# shellcheck disable=SC2329 # poll helpers are invoked by name, which shellcheck cannot see
# Kind acceptance for the declarative, staged adoption of one Argo CD
# application (#632): payments, delivered from Git by an Application, moves
# observe -> gate -> OCIOps -> revert through two annotations the platform
# engineer commits next to it, which the operator reconciles and which
# removing reverts. Every write Pacto makes to the Application follows a
# person's approval record.
#
# The application is delivered from an in-cluster smart-HTTP Git host
# (tests/acceptance/kind/gitserver in the pinned alpine/git image); payments
# 1.4.0 is published with pacto ci --publish and signed keylessly by acme's
# release workflow against a private Sigstore whose trusted root the chart is
# given. The Git repository applies the very manifests the signed deploy
# artifact holds, so the switch changes no object.
#
# Legs, in order:
#   control_plane_ns_refused  an Application in argocd declaring the switch is
#                             refused ApplierOutsideStageNamespace; moved into
#                             payments-staging (Applications in any namespace)
#   gate                      pacto.trianalab.io/gate: impact lands in the
#                             signed adoptions statement with a verdict; the
#                             breaking-change hold at render is
#                             gitops-argocd-sync.sh's declared leg
#   oci_plan                  pacto.trianalab.io/delivery: oci raises one adopt
#                             that waits, and pacto block plan adoption/payments
#                             prints its source switch and objects 0 added,
#                             0 removed; the Application is not written
#   oci_agent_cannot          an agent's approval leaves it waiting; a person's
#                             kubectl create of an adopt is refused
#                             (WrittenByPacto); a person's apply-ref label with an
#                             oci:// source is refused by admission (PointerGuarded)
#   oci_apply                 alice approves: the Application reads
#                             oci://...@sha256:, Argo CD stays Synced and Healthy,
#                             the Stage's applier reads Adopted, no source URL
#                             carries a user
#   coexist                   a GitOps Application (orders) and the OCIOps one
#                             run side by side
#   paused                    the promoter at 0: the Application keeps the
#                             digest, pacto delivery status and
#                             pacto_delivery_status read paused with asOf
#   revert                    removing the annotation raises a release that
#                             waits; alice approves; the Git source is back
#   parent_refused            orders, which an app-of-apps parent applies,
#                             plans SourceOwnedByParent and prints a patch
#                             kubectl apply --dry-run=client accepts
#   settings                  an agent's change to a sensitive-person key is
#                             refused SettingNeedsPerson and publishes nothing;
#                             alice publishes the same plan, signed keylessly,
#                             and the operator applies it to
#                             pacto-operator-settings and rolls its Deployment;
#                             with Argo CD applying Pacto's release her publish
#                             is applied too and the operator pushes its values
#                             to pacto-settings-values:values, the
#                             Application's second source (no helm upgrade)
#   adopt_live                on first start, before any declaration, the
#                             operator proposes adopting its own Helm release
#                             (it never signs one: inferred never clears the
#                             settings gate); after the settings leg alice
#                             publishes the values the release runs with
#                             (no --values, --detected the Deployment) and the
#                             operator applies them
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-adoption-argo}"
NS=pacto-system
DNS=pacto-delivery
APP_NS=payments-staging
ARGO_NS=argocd
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5691
LOCAL_GIT_PORT=5692
GITOPS_USERS='["system:serviceaccount:argocd:argocd-application-controller","kubernetes-admin"]'
# The same Argo CD release and images as delivery-argocd.sh.
ARGOCD_VERSION=v3.5.2
ARGO_IMAGES=(quay.io/argoproj/argocd:v3.5.2@sha256:e2aadfae709d904e87f46ba4aa49601d827b3022db22cd4d03aae816a2e7097b
  public.ecr.aws/docker/library/redis:8.2.3-alpine@sha256:08ad0b1d280850169a790dba1393ff7a90aef951fc19632cf4d3ce4f78e679ba)
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
ADOPT=delivery.pacto.trianalab.io/adopt
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/adoption-lib.sh
source "$(dirname "$0")/adoption-lib.sh"

dump_adoption() {
  echo "--- applications ---"
  kubectl get applications -A -o yaml || true
  echo "--- stages + operations ---"
  kubectl -n "$APP_NS" get stages,operations,approvals -o yaml || true
  echo "--- placements + adoptions ---"
  kubectl -n "$DNS" get configmap pacto-delivery-placements pacto-delivery-environments -o yaml || true
  echo "--- logs deploy/pacto-operator-delivery ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=400 || true
  for c in argocd-repo-server argocd-application-controller; do
    echo "--- logs $c ($ARGO_NS) ---"
    kubectl -n "$ARGO_NS" logs -l "app.kubernetes.io/name=$c" --tail=200 --all-containers || true
  done
  kubectl -n "$GIT_NS" logs deploy/gitserver --tail=100 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_adoption; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; kill "${SS_PID:-}" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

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
# pull_argo REPO:TAG@DIGEST — pull_pinned, falling back to the Docker Hub
# official image a public.ecr.aws docker/library image mirrors (same digest).
pull_argo() {
  local ref="${1%@*}" digest="${1#*@}" hub
  case "$ref" in
    public.ecr.aws/docker/library/*)
      hub="docker.io/library/${ref#public.ecr.aws/docker/library/}"
      if docker pull -q "${ref%:*}@$digest" >/dev/null 2>&1; then
        docker tag "${ref%:*}@$digest" "$ref"
      else
        infra "pull $hub" docker pull -q "${hub%:*}@$digest" >/dev/null
        docker tag "${hub%:*}@$digest" "$ref"
      fi
      ;;
    *) pull_pinned "$1" ;;
  esac
}
for img in "${ARGO_IMAGES[@]}"; do pull_argo "$img"; done
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building the keyless signer failed"
git_server_image
OP_CHART="$(package_chart "$PACTO_CHART")"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "${PAUSE_IMG%@*}" "${ARGO_IMAGES[@]%@*}"
for n in "$NS" "$DNS" "$APP_NS" "$ARGO_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
CLUSTER_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"

section "payments 1.4.0 published with pacto ci --publish and signed by acme's release workflow"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
publish_service payments 1.4.0
P140="$DEPLOY"
pass "payments 1.4.0: bundle $BUNDLE, deploy artifact $P140, signed by $ADOPT_CI_SUBJECT"

section "the Git host: payments' deploy/ (the 1.4.0 manifests) and an app-of-apps for orders"
git_server_up
REPO="$WORK/payments-git"
render_service payments 1.4.0 "$REPO/deploy"
mkdir -p "$REPO/apps" "$REPO/orders"
cat > "$REPO/orders/configmap.yaml" <<YAML
apiVersion: v1
kind: ConfigMap
metadata: {name: orders-release}
data: {applied: "git"}
YAML
cat > "$REPO/apps/orders.yaml" <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: orders, namespace: $APP_NS}
spec:
  project: default
  source: {repoURL: "$GIT_URL/payments.git", targetRevision: main, path: orders}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
YAML
git_push_fixture "$REPO" payments "payments 1.4.0 from Git, orders through an app-of-apps"
pass "payments.git serves deploy/ (payments 1.4.0), apps/ and orders/"

section "Argo CD $ARGOCD_VERSION (core install), Applications in $APP_NS, before Pacto so the chart grants it"
ARGO_MANIFEST="$(mktemp)"
infra "download Argo CD $ARGOCD_VERSION" curl -fsSL --max-time 60 -o "$ARGO_MANIFEST" \
  "https://raw.githubusercontent.com/argoproj/argo-cd/${ARGOCD_VERSION}/manifests/core-install.yaml"
sed -i.bak 's/imagePullPolicy: Always/imagePullPolicy: IfNotPresent/' "$ARGO_MANIFEST"
[ "$(awk '$1 == "image:" { print $2 }' "$ARGO_MANIFEST" | sort -u)" = "$(printf '%s\n' "${ARGO_IMAGES[@]%@*}" | sort -u)" ] \
  || fail "Argo CD $ARGOCD_VERSION's install runs other images than ARGO_IMAGES pins"
kubectl apply -n "$ARGO_NS" --server-side -f "$ARGO_MANIFEST" >/dev/null
argo_crds() { kubectl get applications.argoproj.io -A >/dev/null 2>&1 && kubectl get appprojects.argoproj.io -A >/dev/null 2>&1; }
eventually 40 argo_crds || fail "Argo CD's kinds never reached discovery"
kubectl -n "$ARGO_NS" scale deploy argocd-applicationset-controller --replicas=0 >/dev/null 2>&1 || true
# Patched before the controller restarts, which is when it reads it:
# Applications in the Stage's namespace, and the layer type pacto ci
# --publish writes (Flux's).
kubectl -n "$ARGO_NS" patch configmap argocd-cmd-params-cm --type merge -p "{\"data\":{\"application.namespaces\":\"$APP_NS\",
  \"reposerver.oci.layer.media.types\":\"application/vnd.oci.image.layer.v1.tar,application/vnd.oci.image.layer.v1.tar+gzip,application/vnd.cncf.flux.content.v1.tar+gzip\"}}" >/dev/null
kubectl -n "$ARGO_NS" rollout restart statefulset/argocd-application-controller deploy/argocd-repo-server >/dev/null
kubectl apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: AppProject
metadata: {name: default, namespace: $ARGO_NS}
spec:
  sourceRepos: ['*']
  sourceNamespaces: [$APP_NS]
  destinations: [{server: '*', namespace: '*'}]
  clusterResourceWhitelist: [{group: '*', kind: '*'}]
---
apiVersion: v1
kind: Secret
metadata: {name: acme-apps-payments, namespace: $ARGO_NS, labels: {argocd.argoproj.io/secret-type: repository}}
stringData: {name: payments-deploy, type: oci, url: "oci://${REG_HOST}/acme/apps/payments", insecureOCIForceHttp: "true"}
YAML
infra "roll out Argo CD's redis" kubectl -n "$ARGO_NS" rollout status deploy/argocd-redis --timeout=300s
infra "roll out Argo CD's repo server" kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=300s
infra "roll out Argo CD's controller" kubectl -n "$ARGO_NS" rollout status statefulset/argocd-application-controller --timeout=300s

section "Pacto with delivery on (profile govern, the default), the installation ladder off until payments runs"
helm upgrade --install pacto-operator "$OP_CHART" -n "$NS" \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set dashboard.enabled=false --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.enabled=true --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.environments.enabled=false \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --wait --timeout 300s >/dev/null || fail "the pacto-operator chart did not roll out"
pass "Pacto runs with delivery on and the Argo CD promoter"

section "people: alice of team-payments, and an agent that may only prepare"
person_init
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: adoption-planner}
rules:
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: [list]}
- {apiGroups: [argoproj.io], resources: [applications], verbs: [get, list, patch, update]}
YAML
kubectl create clusterrolebinding adoption-planner --clusterrole=adoption-planner --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$APP_NS" create rolebinding alice-edit --clusterrole=edit --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$APP_NS" create serviceaccount agent --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$APP_NS" create rolebinding agent-edit --clusterrole=edit --serviceaccount="$APP_NS:agent" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
AGENT="system:serviceaccount:$APP_NS:agent"
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n "$APP_NS" --as=alice)" = yes ]; }
eventually 60 may_approve || fail "edit in $APP_NS does not let alice create an Approval: the chart's -edit role was not aggregated"

# app_json NS NAME, app_source NS NAME, app_state NS NAME, app_spec NS NAME —
# the Application, its source as repoURL@targetRevision:path, its sync and
# health, and a digest of what a write changes (labels, annotations, spec).
app_json() { kubectl -n "$1" get application "$2" -o json 2>/dev/null; }
app_source() { app_json "$1" "$2" | jq -r '.spec.source | "\(.repoURL)@\(.targetRevision):\(.path)"'; }
app_state() { app_json "$1" "$2" | jq -r '"\(.status.sync.status)/\(.status.health.status)"'; }
app_spec() { app_json "$1" "$2" | jq -cS '{l: .metadata.labels, a: (.metadata.annotations // {} | with_entries(select(.key | startswith("pacto.trianalab.io/")))), s: .spec}' | openssl dgst -sha256 | awk '{print $NF}'; }
synced() { [ "$(app_state "$1" "$2")" = Synced/Healthy ]; }
# git_app NS NAME — payments' Application from Git deploy/ into $APP_NS.
git_app() {
  kubectl apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: $2, namespace: $1}
spec:
  project: default
  source: {repoURL: "$GIT_URL/payments.git", targetRevision: main, path: deploy}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
YAML
}
pacto_reads() { [ "$(kubectl -n "$APP_NS" get pacto payments -o jsonpath='{.status.contract.version}' 2>/dev/null)" = 1.4.0 ]; }
GIT_SOURCE="$GIT_URL/payments.git@main:deploy"

section "LEG control_plane_ns_refused: an Application in $ARGO_NS declaring the switch"
git_app "$ARGO_NS" payments
kubectl -n "$ARGO_NS" annotate application payments pacto.trianalab.io/delivery=oci --overwrite >/dev/null
eventually 90 synced "$ARGO_NS" payments || fail "Argo CD never synced payments from Git: $(app_state "$ARGO_NS" payments)"
eventually 60 pacto_reads || fail "the Pacto payments never read its 1.4.0 contract: $(kubectl -n "$APP_NS" get pacto payments -o jsonpath='{.status}')"
helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values --set delivery.environments.enabled=true --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with the installation ladder on did not roll out"
grep -qF -- --environments=true <<<"$(kubectl -n "$DNS" get deploy pacto-operator-delivery -o jsonpath='{.spec.template.spec.containers[0].args}')" \
  || fail "the promoter runs without the installation ladder"
cp_refused() { [ "$(adoption_of Application "$ARGO_NS" payments | jq -r '.refusal.code // empty')" = ApplierOutsideStageNamespace ]; }
eventually 90 cp_refused || fail "the Application in $ARGO_NS was not refused ApplierOutsideStageNamespace: $(adoption_of Application "$ARGO_NS" payments)"
[ -z "$(switch_op "$APP_NS" payments-staging adopt)" ] || fail "an adopt was raised for an Application outside the Stage namespace"
pass "control_plane_ns_refused: $(adoption_of Application "$ARGO_NS" payments | jq -r '.refusal.message')"
# The platform engineer moves it beside the workload: Applications in any
# namespace. Deleting it without a finalizer leaves what it applied.
kubectl -n "$ARGO_NS" delete application payments --wait=true >/dev/null
git_app "$APP_NS" payments
retracked() { kubectl -n "$APP_NS" get deploy payments -o jsonpath='{.metadata.annotations.argocd\.argoproj\.io/tracking-id}' | grep -q "^${APP_NS}_payments:"; }
eventually 90 synced "$APP_NS" payments || fail "Argo CD never synced $APP_NS/payments: $(app_state "$APP_NS" payments)"
eventually 60 retracked || fail "the Deployment payments is not tracked by $APP_NS/payments"
STAGE=payments-staging
stage_on_app() { [ "$(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.spec.applyRef.kind}/{.spec.applyRef.name}' 2>/dev/null)" = Application/payments ]; }
eventually 90 stage_on_app || fail "no managed Stage $APP_NS/$STAGE applies through Application payments: $(kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.rows\.json}')"
pass "payments runs from Git through $APP_NS/payments, and the managed Stage $STAGE applies through it"

section "LEG gate: pacto.trianalab.io/gate: impact lands in the signed adoptions statement"
ADOPTIONS_TAG="127.0.0.1:${LOCAL_REG_PORT}/acme/pacto-targets:adoptions-${CLUSTER_UID}"
# adoptions — the predicate of the published adoptions statement, from the
# DSSE payload of its one bundle layer.
adoptions() {
  local layer
  layer="$(oras manifest fetch --plain-http "$ADOPTIONS_TAG" 2>/dev/null | jq -r '.layers[0].digest // empty')" || return 0
  [ -n "$layer" ] || return 0
  oras blob fetch --plain-http --output - "${ADOPTIONS_TAG%:*}@$layer" 2>/dev/null | jq -r '.dsseEnvelope.payload' | base64 -d | jq -c '.predicate'
}
stated() { adoptions | jq -c --arg n "$APP_NS" '[.adoptions[]? | select(.object.kind == "Application" and .object.namespace == $n and .object.name == "payments")][0] // {}'; }
BEFORE_GATE="$(app_spec "$APP_NS" payments)"
# The plan names the declaration to commit; once committed it reads unchanged.
out="$(block_plan adoption/payments -n "$APP_NS" --step gate || true)"
grep -qF "pacto.trianalab.io/gate" <<<"$out" || fail "pacto block plan adoption/payments --step gate names no gate declaration: $out"
kubectl -n "$APP_NS" annotate application payments pacto.trianalab.io/gate=impact --overwrite >/dev/null
republish
gated() { stated | jq -e '.step == "gate" and (.gate // "" | IN("clear", "blocked", "unverified"))' >/dev/null; }
eventually 60 gated || fail "the adoptions statement does not list payments at the gate with a verdict: $(stated)"
pass "gate: the signed statement lists payments at the gate, verdict $(stated | jq -r .gate)"

section "LEG oci_plan: pacto.trianalab.io/delivery: oci raises one adopt that waits for a person"
kubectl -n "$APP_NS" annotate application payments pacto.trianalab.io/delivery=oci --overwrite >/dev/null
DECLARED="$(app_spec "$APP_NS" payments)"
[ "$DECLARED" != "$BEFORE_GATE" ] || fail "the declarations did not change the Application"
eventually 90 has_switch_op "$APP_NS" "$STAGE" adopt || fail "no adopt was raised: $(adoption_of Application "$APP_NS" payments) $(adopted_cond "$APP_NS" "$STAGE")"
OP="$(switch_op "$APP_NS" "$STAGE" adopt)"
[ "$(ops "$APP_NS" | jq --arg t "$ADOPT" '[.items[] | select(.spec.type == $t)] | length')" = 1 ] || fail "more than one adopt was raised"
[ "$(adopted_cond "$APP_NS" "$STAGE")" = AwaitingApproval/False ] || fail "the Stage's Adopted condition reads $(adopted_cond "$APP_NS" "$STAGE")"
kubectl -n "$APP_NS" get operation "$OP" -o json | jq -e --arg d "$P140" --arg r "oci://${REG_HOST}/acme/apps/payments" \
  '.spec.source.to.url == $r and .spec.source.to.revision == $d and .spec.source.from.kind == "git"' >/dev/null \
  || fail "the adopt $OP does not switch from Git to the signed 1.4.0 bundle: $(kubectl -n "$APP_NS" get operation "$OP" -o jsonpath='{.spec.source}')"
plan="$(block_plan adoption/payments -n "$APP_NS" -o json || true)"
jq -e --arg op "$OP" --arg d "$P140" '.detail.operation == $op and .detail.source.to.revision == $d and
  .detail.objects.addedCount == 0 and .detail.objects.removedCount == 0' <<<"$plan" >/dev/null \
  || fail "pacto block plan adoption/payments does not show the adopt with objects 0 added, 0 removed: $plan"
text="$(block_plan adoption/payments -n "$APP_NS" || true)"
grep -qE 'objects +0 added, 0 removed' <<<"$text" || fail "the plan text names no objects line: $text"
grep -qF "applier       Argo CD (unchanged)" <<<"$text" || fail "the plan text names another applier: $text"
echo "$text"
not_written() { [ "$(app_spec "$APP_NS" payments)" = "$DECLARED" ] && [ "$(app_source "$APP_NS" payments)" = "$GIT_SOURCE" ]; }
always 10 not_written || fail "Pacto wrote to the Application before anyone approved"
pass "oci_plan: $OP waits for a person; the plan reads objects 0 added, 0 removed and Pacto wrote nothing"

section "LEG oci_agent_cannot: an agent approves nothing, a person forges no adopt, admission keeps the source"
uid="$(kubectl -n "$APP_NS" get operation "$OP" -o jsonpath='{.metadata.uid}')"
intent="$(kubectl -n "$APP_NS" get operation "$OP" -o jsonpath='{.spec.intentDigest}')"
kubectl --as="$AGENT" -n "$APP_NS" create -f - >/dev/null 2>&1 <<YAML || true
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata:
  generateName: $OP-
  ownerReferences: [{apiVersion: delivery.pacto.trianalab.io/v1, kind: Operation, name: "$OP", uid: "$uid"}]
spec: {operation: "$OP", operationUID: "$uid", intentDigest: "$intent", decision: approve, note: "an agent tries", by: "$AGENT", authTime: "$(now)"}
YAML
waits() { [ "$(field "$APP_NS" "$OP" phase)" != Concluded ] && not_written; }
always 15 waits || fail "an agent's approval moved the adopt: $(field "$APP_NS" "$OP" phase) $(app_source "$APP_NS" payments)"
if out="$(kubectl --as=alice -n "$APP_NS" create -f - 2>&1 <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Operation
metadata: {name: forged-adopt, finalizers: [delivery.pacto.trianalab.io/record]}
spec:
  # The groups kubectl --as=alice sends: the actor is alice as admission
  # sees her, so only the adopt rule is left to refuse it.
  actor: {user: alice, groups: [system:authenticated]}
  type: $ADOPT
  stage: $STAGE
  facet: source
  params: {to: "$P140"}
  reason: "alice forges an adopt"
YAML
)"; then fail "a person created an adopt Operation"; fi
grep -q WrittenByPacto <<<"$out" || fail "a person's adopt was refused, but not because only the promoter raises it: $out"
if out="$(kubectl --as=alice -n "$APP_NS" patch application payments --type merge -p "{\"metadata\":{\"labels\":{\"delivery.pacto.trianalab.io/apply-ref\":\"$STAGE\"}},
  \"spec\":{\"source\":{\"repoURL\":\"oci://${REG_HOST}/acme/apps/payments\",\"targetRevision\":\"$P140\",\"path\":\".\"}}}" 2>&1)"; then
  fail "alice switched the Application to the bundle herself"
fi
grep -q PointerGuarded <<<"$out" || fail "alice's switch was refused, but not by the pointer admission policy: $out"
not_written || fail "a refused write changed the Application"
pass "oci_agent_cannot: the agent's approval leaves $OP waiting; alice's adopt is WrittenByPacto, her switch PointerGuarded"

section "LEG oci_apply: alice approves; Argo CD applies the signed bundle"
APPROVAL="$(person_approve alice team-payments "$APP_NS" "$OP")"
[ -n "$APPROVAL" ] || fail "the adopt $OP records no approval by alice: $(kubectl -n "$APP_NS" get operation "$OP" -o jsonpath='{.status.approvals}')"
wait_concluded "$APP_NS" "$OP" Succeeded/Unverified
on_bundle() {
  app_json "$APP_NS" payments | jq -e --arg r "oci://${REG_HOST}/acme/apps/payments" --arg d "$P140" --arg s "$STAGE" \
    '.spec.source.repoURL == $r and .spec.source.targetRevision == $d and .metadata.labels["delivery.pacto.trianalab.io/apply-ref"] == $s' >/dev/null
}
on_bundle || fail "the Application does not read the bundle: $(app_source "$APP_NS" payments) labels $(app_json "$APP_NS" payments | jq -c .metadata.labels)"
echo "  write: Application $APP_NS/payments -> $(app_source "$APP_NS" payments), after approval $APPROVAL by alice on $OP"
eventually 90 synced "$APP_NS" payments || fail "Argo CD is not Synced and Healthy on the bundle: $(app_state "$APP_NS" payments)"
adopted() { [ "$(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.applier.manager}/{.status.applier.state}')" = argocd/Adopted ]; }
eventually 60 adopted || fail "the Stage's applier is not Adopted: $(kubectl -n "$APP_NS" get stage "$STAGE" -o jsonpath='{.status.applier}')"
runs "$APP_NS" "$STAGE" "$P140" || fail "the Stage's pointer is $(pointer "$APP_NS" "$STAGE"), want $P140"
kubectl -n "$APP_NS" get operation "$OP" -o json | jq -e '[.spec.source.from.url, .spec.source.to.url] | all(test("^[a-z]+://[^/]*@") | not)' >/dev/null \
  || fail "a source URL the adopt records carries a user: $(kubectl -n "$APP_NS" get operation "$OP" -o jsonpath='{.spec.source}')"
pass "oci_apply: the Application reads oci://...@$P140, Synced and Healthy, the applier Adopted, after approval $APPROVAL"

section "LEG coexist: a GitOps Application and the OCIOps one in one cluster"
kubectl apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: platform, namespace: $APP_NS}
spec:
  project: default
  source: {repoURL: "$GIT_URL/payments.git", targetRevision: main, path: apps}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
YAML
eventually 90 synced "$APP_NS" orders || fail "the GitOps Application orders never synced: $(app_state "$APP_NS" orders)"
[ "$(app_source "$APP_NS" orders)" = "$GIT_URL/payments.git@main:orders" ] || fail "orders does not read Git: $(app_source "$APP_NS" orders)"
{ synced "$APP_NS" payments && on_bundle; } || fail "payments left the bundle beside orders: $(app_source "$APP_NS" payments) $(app_state "$APP_NS" payments)"
row() { status_json payments "$APP_NS" | jq -c '.stages[0] // {}'; }
running() { row | jq -e '.state != null and .state != "paused"' >/dev/null 2>&1; }
eventually 30 running || fail "pacto delivery status does not read payments running: $(row)"
pass "coexist: orders applies from Git, payments from its signed bundle, and pacto delivery status reads $(row | jq -r .state)"

section "LEG paused: the promoter at 0; the Application keeps the digest"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=0 >/dev/null
kubectl -n "$DNS" wait --for=delete pod -l app.kubernetes.io/component=delivery-promoter --timeout=120s >/dev/null 2>&1 || true
paused() { row | jq -e '.state == "paused" and (.paused.asOf // "") != ""' >/dev/null 2>&1; }
eventually 60 paused || fail "with the promoter at 0 payments does not read paused with an asOf: $(row)"
mcp="$(mcp_delivery_status payments "$APP_NS")"
{ grep -q paused <<<"$mcp" && grep -q asOf <<<"$mcp"; } || fail "pacto_delivery_status does not read paused with asOf: $mcp"
{ on_bundle && synced "$APP_NS" payments; } || fail "the Application moved while the promoter was down: $(app_source "$APP_NS" payments) $(app_state "$APP_NS" payments)"
pass "paused: $(row | jq -c .paused); Argo CD keeps applying $P140"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=1 >/dev/null
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter did not come back"
eventually 40 running || fail "payments still reads paused once the promoter is back: $(row)"

section "LEG revert: removing the annotation raises a release that waits; alice approves"
kubectl -n "$APP_NS" annotate application payments pacto.trianalab.io/delivery- >/dev/null
eventually 90 has_switch_op "$APP_NS" "$STAGE" release || fail "no release was raised: $(adoption_of Application "$APP_NS" payments) $(adopted_cond "$APP_NS" "$STAGE")"
ROP="$(switch_op "$APP_NS" "$STAGE" release)"
kubectl -n "$APP_NS" get operation "$ROP" -o json | jq -e --arg g "$GIT_URL/payments.git" '.spec.source.to.url == $g and .spec.source.to.revision == "main"' >/dev/null \
  || fail "the release $ROP does not return to the recorded Git source: $(kubectl -n "$APP_NS" get operation "$ROP" -o jsonpath='{.spec.source}')"
still_on_bundle() { on_bundle; }
always 10 still_on_bundle || fail "the Application left the bundle before anyone approved the release"
RAPPROVAL="$(person_approve alice team-payments "$APP_NS" "$ROP")"
wait_concluded "$APP_NS" "$ROP" Succeeded/Unverified
back() { [ "$(app_source "$APP_NS" payments)" = "$GIT_SOURCE" ] && [ -z "$(app_json "$APP_NS" payments | jq -r '.metadata.labels["delivery.pacto.trianalab.io/apply-ref"] // empty')" ]; }
back || fail "the Git source is not back: $(app_source "$APP_NS" payments) labels $(app_json "$APP_NS" payments | jq -c .metadata.labels)"
echo "  write: Application $APP_NS/payments -> $(app_source "$APP_NS" payments), after approval $RAPPROVAL by alice on $ROP"
eventually 90 synced "$APP_NS" payments || fail "Argo CD is not Synced on Git after the release: $(app_state "$APP_NS" payments)"
pass "revert: $ROP returned payments to $GIT_SOURCE after approval $RAPPROVAL"

section "LEG parent_refused: orders, applied by the app-of-apps platform, plans SourceOwnedByParent"
by_parent() { kubectl -n "$APP_NS" get application orders -o jsonpath='{.metadata.annotations.argocd\.argoproj\.io/tracking-id}' | grep -q "^${APP_NS}_platform:"; }
eventually 30 by_parent || fail "orders carries no tracking id of the parent platform"
plan="$(block_plan adoption/orders -n "$APP_NS" --step oci -o json || true)"
jq -e '[.detail.refusals[]?.code] | index("SourceOwnedByParent")' <<<"$plan" >/dev/null \
  || fail "orders' plan is not refused SourceOwnedByParent: $plan"
patch="$WORK/orders-patch.yaml"
jq -r '.detail.commit // empty' <<<"$plan" > "$patch"
[ -s "$patch" ] || fail "the refusal prints no patch to commit in the parent: $plan"
kubectl apply --dry-run=client -f "$patch" >/dev/null || fail "the printed patch does not pass kubectl apply --dry-run=client: $(cat "$patch")"
[ "$(app_source "$APP_NS" orders)" = "$GIT_URL/payments.git@main:orders" ] || fail "planning changed orders: $(app_source "$APP_NS" orders)"
pass "parent_refused: SourceOwnedByParent, and the patch to commit in platform passes kubectl apply --dry-run=client"

section "LEG settings: an agent prepares a sensitive change, alice publishes it, the operator applies it"
# A private Sigstore that serves while alice signs: the operator verifies her
# declaration as an approver signer of this issuer and trusted root.
SETTINGS_ISSUER=https://idp-settings.acme.test
"$SIGN_BIN" -root "$WORK/settings-root.json" -serve "$WORK/sigstore.env" >"$WORK/sigstore.log" 2>&1 &
SS_PID=$!
sigstore_up() { [ -s "$WORK/sigstore.env" ]; }
eventually 30 sigstore_up || fail "the private Sigstore never served: $(cat "$WORK/sigstore.log")"
# shellcheck disable=SC1091  # written by keylesssign -serve above
. "$WORK/sigstore.env"
SIGNERS="$(jq -nc --arg i "$SETTINGS_ISSUER" --rawfile r "$WORK/settings-root.json" '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$SIGNERS" --wait --timeout 300s >/dev/null \
  || fail "the operator did not take alice's approver signer"
b64url() { printf '%s' "$1" | base64 | tr -d '=\n' | tr '/+' '_-'; }
ALICE_TOKEN="e30.$(b64url "{\"sub\":\"alice@acme.test\",\"email\":\"alice@acme.test\",\"email_verified\":\"true\",\"iss\":\"$SETTINGS_ISSUER\"}").sig"
VALUES="$(jq -nc --argjson s "$SIGNERS" '{delivery: {identities: {signers: $s}}, resources: {limits: {memory: "256Mi"}}}')"
# settings ARGS... — pacto block plan|publish settings against the installation registry.
settings() { adopt_reg "$PACTO" block "$1" settings --registry "$REG_HOST/acme" "${@:2}" 2>/dev/null; }
# settings_history — the digests of every published settings declaration, newest first.
settings_history() {
  { adopt_reg "$PACTO" block list --kind settings --registry "$REG_HOST/acme" 2>/dev/null || true; } \
    | awk -F'\t' '$1 == "settings" { sub(/.*@/, "", $3); print $3 }' | paste -sd, -
}
cm_ann() { kubectl -n "$NS" get configmap pacto-operator-settings -o json 2>/dev/null | jq -r --arg k "pacto.trianalab.io/settings-$1" '.metadata.annotations[$k] // empty'; }
proposed() { cm_ann state | grep -q '^proposed: no settings declaration is published'; }
eventually 60 proposed || fail "on first start the operator does not propose adopting its own release: $(cm_ann state)"
cm_ann state | grep -qF -- "pacto block publish settings --detected k8s:$NS/pacto-operator" \
  || fail "the operator's proposal does not name the command a person adopts its release with: $(cm_ann state)"
[ -z "$(cm_ann digest)" ] || fail "the operator applied settings on first start nobody published: $(cm_ann digest)"
pass "adopt_live: on first start the operator proposes adopting its release and applies nothing until a person publishes"
plan="$(settings plan --values-json "$VALUES" -o json || true)"
INTENT="$(jq -r '.intentDigest // empty' <<<"$plan")"
jq -e '(.needsPerson | index("SettingNeedsPerson")) and (.detail.changed | index("delivery.identities.signers"))' <<<"$plan" >/dev/null \
  || fail "the settings plan does not say a person decides delivery.identities.signers: $plan"
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/agent.pem" 2>/dev/null || fail "openssl could not make the agent's key"
out="$(settings publish --values-json "$VALUES" --intent "$INTENT" --draft --on-behalf-of alice@acme.test --sign-key "$WORK/agent.pem" -o json || true)"
[ "$(jq -r '.refusal.code // empty' <<<"$out")" = SettingNeedsPerson ] || fail "an agent's sensitive settings change was not refused SettingNeedsPerson: $out"
[ -z "$(settings_history)" ] || fail "the agent's refused change published a declaration: $(settings_history)"
[ -z "$(cm_ann digest)" ] || fail "the operator applied settings nobody published: $(cm_ann state)"
pass "settings: the agent's change to delivery.identities.signers waits for a person (SettingNeedsPerson); nothing was published"
out="$(adopt_reg env SIGSTORE_ID_TOKEN="$ALICE_TOKEN" "$PACTO" block publish settings --registry "$REG_HOST/acme" --values-json "$VALUES" --intent "$INTENT" \
  --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url "" --trusted-root "$WORK/settings-root.json" -o json 2>&1)" \
  || fail "alice could not publish the settings plan: $out"
SETTINGS_DIGEST="$(jq -r '.ref // empty' <<<"$out" | sed -n 's/.*@//p')"
[ -n "$SETTINGS_DIGEST" ] && [ "$(settings_history)" = "$SETTINGS_DIGEST" ] || fail "alice's publish is not the one declaration in the history: $out / $(settings_history)"
applied() { [ "$(cm_ann digest)" = "$SETTINGS_DIGEST" ] && [ "$(cm_ann state)" = "applied $SETTINGS_DIGEST" ]; }
eventually 150 applied || fail "the operator did not apply $SETTINGS_DIGEST to pacto-operator-settings: $(cm_ann state)"
rolled() { [ "$(kubectl -n "$NS" get deploy pacto-operator -o jsonpath='{.spec.template.metadata.annotations.pacto\.trianalab\.io/settings-digest}')" = "$SETTINGS_DIGEST" ]; }
eventually 30 rolled || fail "the operator Deployment did not roll for resources.limits.memory, a restart key"
kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=300s >/dev/null || fail "the operator did not roll out with its new settings"
echo "  write: ConfigMap $NS/pacto-operator-settings and Deployment $NS/pacto-operator -> $SETTINGS_DIGEST, signed by alice@acme.test from $SETTINGS_ISSUER"
pass "settings: alice's declaration $SETTINGS_DIGEST is applied and the operator rolled for it"
TRACK="pacto-operator:apps/Deployment:$NS/pacto-operator"
kubectl -n "$NS" annotate deploy pacto-operator "argocd.argoproj.io/tracking-id=$TRACK" --overwrite >/dev/null
VALUES2="$(jq -c '.resources.limits.memory = "320Mi"' <<<"$VALUES")"
plan="$(settings plan --values-json "$VALUES2" --detected "k8s:$NS/pacto-operator-detected" -o json || true)"
jq -e '(.detail.ownedBy // "" | startswith("Argo CD")) and (.detail.gitOpsPath // "" | contains("pacto-settings-values"))' <<<"$plan" >/dev/null \
  || fail "with Argo CD applying Pacto's release the plan does not name the OCI values source the Application reads: $plan"
out="$(adopt_reg env SIGSTORE_ID_TOKEN="$ALICE_TOKEN" "$PACTO" block publish settings --registry "$REG_HOST/acme" --values-json "$VALUES2" \
  --detected "k8s:$NS/pacto-operator-detected" --intent "$(jq -r .intentDigest <<<"$plan")" \
  --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url "" --trusted-root "$WORK/settings-root.json" -o json 2>&1)" \
  || fail "alice could not publish to a release Argo CD applies: $out"
GITOPS_DIGEST="$(jq -r '.ref // empty' <<<"$out" | sed -n 's/.*@//p')"
[ -n "$GITOPS_DIGEST" ] || fail "a publish to a release Argo CD applies named no declaration: $out"
argo_applied() {
  [ "$(cm_ann digest)" = "$GITOPS_DIGEST" ] && cm_ann state | grep -qF "Argo CD applies Pacto's release: the Application reads the chart values from a second source {repoURL: oci://$REG_HOST/acme/pacto-settings-values"
}
eventually 150 argo_applied || fail "the operator did not apply $GITOPS_DIGEST naming the Application's OCI values source: $(cm_ann state)"
values_pushed() { [ "$(cm_ann values)" = "$GITOPS_DIGEST" ]; }
eventually 60 values_pushed || fail "the operator did not push the values of $GITOPS_DIGEST to $REG_HOST/acme/pacto-settings-values: $(cm_ann values)"
manifest="$(adopt_reg oras manifest fetch --plain-http "$REG_HOST/acme/pacto-settings-values:values" 2>/dev/null || true)"
jq -e '.artifactType == "application/vnd.trianalab.pacto.settings-values.v1" and .layers[0].mediaType == "application/vnd.oci.image.layer.v1.tar+gzip"' <<<"$manifest" >/dev/null \
  || fail "pacto-settings-values:values is not the one-layer values artifact Argo CD reads: $manifest"
[ "$(kubectl -n "$NS" get configmap pacto-operator-settings -o jsonpath='{.metadata.labels.reconcile\.fluxcd\.io/watch}')" = Enabled ] \
  || fail "pacto-operator-settings is not labelled for Flux's helm-controller to watch"
kubectl -n "$NS" annotate deploy pacto-operator argocd.argoproj.io/tracking-id- >/dev/null
kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=300s >/dev/null || fail "the operator did not roll out with its new settings"
pass "settings: with Argo CD applying Pacto's release alice's declaration $GITOPS_DIGEST is applied and its values sit in OCI for the Application's second source"

section "LEG adopt_live: alice publishes the values Pacto's release runs with; the operator applies them"
plan="$(settings plan --detected "k8s:$NS/pacto-operator" -o json || true)"
jq -e '(.detail.adoptedFrom // "" | startswith("Helm release")) and (.needsPerson | index("SettingNeedsPerson"))' <<<"$plan" >/dev/null \
  || fail "a settings plan with no values does not adopt the release's live values for a person: $plan"
out="$(adopt_reg env SIGSTORE_ID_TOKEN="$ALICE_TOKEN" "$PACTO" block publish settings --registry "$REG_HOST/acme" \
  --detected "k8s:$NS/pacto-operator" --intent "$(jq -r .intentDigest <<<"$plan")" \
  --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url "" --trusted-root "$WORK/settings-root.json" -o json 2>&1)" \
  || fail "alice could not publish the live values: $out"
LIVE_DIGEST="$(jq -r '.ref // empty' <<<"$out" | sed -n 's/.*@//p')"
[ -n "$LIVE_DIGEST" ] && [ "$LIVE_DIGEST" != "$GITOPS_DIGEST" ] || fail "alice's adoption published no new declaration: $out"
adopted() { [ "$(cm_ann digest)" = "$LIVE_DIGEST" ] && cm_ann state | grep -q "^applied $LIVE_DIGEST"; }
eventually 150 adopted || fail "the operator did not apply the adopted live values $LIVE_DIGEST: $(cm_ann state)"
pass "adopt_live: alice's declaration of the live values $LIVE_DIGEST is applied"

kill "$REG_PF_PID" "${GIT_PF_PID:-}" "$SS_PID" 2>/dev/null || true
echo "ADOPTION ARGO CD PASS"
