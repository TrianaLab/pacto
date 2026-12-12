#!/usr/bin/env bash
# Kind acceptance for provisioning through Crossplane (#576): a consumer
# declares the offering it uses and the values it allows per environment; the
# revision running in an environment gets its Crossplane resource created,
# changed and finally deleted through a gated provision Operation, and Pacto's
# Crossplane adapter, its own Deployment with its own key, applies only the
# provision intents the recorder signed and reports back to the Evidence
# Server.
#
# One profile platform install with its Flux (platform.flux.install) and Crossplane
# 2.4.3 (platform.crossplane.install), the in-cluster zot registry (native
# Referrers), a trust Secret so the Evidence Server runs and an Ed25519
# recorder key. The fixtures under fixtures/provisioning are an XRD
# xpostgresqls (v2, namespaced, a bounded storageGi), two Compositions small
# and large composing a ConfigMap (function-patch-and-transform and
# function-auto-ready pinned by digest, so no cloud is needed) and the
# stateful xpostgresql offering whose class enum names them, accepted because
# the CI identity the publisher rule covers signed it. fixtures/provisioning
# also holds the postgres interface, its adapter e2e and postgres-adapted,
# the offering that binds the adapter (STEP 10).
# invoices ships through Flux on the Stage invoices-staging (auto-nonbreaking):
# 0.1.0 consumes xpostgresql small with staging values, 0.2.0 shrinks
# storageGi and 0.3.0 drops the dependency. ledger runs through an Argo CD
# Application Pacto never moves. Every deploy artifact of invoices is signed
# before Pacto starts, the run tags each version as it ships it.
#
# It proves against the cluster, in this order:
#   1. provision_create: invoices 0.1.0 runs in staging, a provision Operation
#      proceeds with no person, the XR invoices-database-staging becomes
#      Ready, and pacto fleet entity reads it Ready and signed, naming the XR,
#      with consumption not reported by crossplane-adapter;
#   2. refused_shrink: 0.2.0 runs, its provision Operation is Held with
#      DestructiveNeedsPerson and the XR spec stays unchanged for 60s;
#   3. planned_delete: 0.3.0 is promoted while that Operation is still held
#      (a held provision never blocks a promote), the promoter supersedes it
#      and raises the delete, pacto delivery plan --type provision flags the
#      delete, the Operation is Held, and after pacto delivery approve the XR
#      is deleted with orphaning and the composed ConfigMap stays;
#   4. argo_consumer: ledger, which Argo CD runs and Pacto never promotes,
#      gets its XR Ready and its report posted;
#   5. argo_tracked: Argo CD's controller writing a tracking id on ledger's
#      XR, which the adapter owns from its block, is refused
#      (WrittenOutsideBlock), and an approved update still reaches the XR;
#  12. earned_production: payroll runs in production on a Stage with every
#      autonomy a service can earn (autonomous, approval.always off); its
#      provision Operation is still Held for a person, it is in carol's
#      pacto delivery inbox and no XR is written;
#  10. adapter_provision: orders consumes postgres-adapted, an offering that
#      implements the postgres interface (core storageGi, its XRD the fixture
#      XRD) through the adapter e2e (target XPostgreSQL, classes small and
#      large); its provision Operation proceeds with no person (the adapter's
#      conformance proof is attested by an identity blocks.publishers lists
#      with attests: [adapter]), records the adapter's digest and the XR is
#      created Ready with compositionRef small;
#   7. privileges: the adapter's ServiceAccount may create xpostgresqls in
#      team-billing and nothing of the denied list;
#   8. forged_intent: an intent on provisions/<uid> signed by a key outside
#      the provision-scoped trust writes nothing;
#  11. external_delete: orders' XR, Ready and reported, is deleted with
#      kubectl outside Pacto; within 180s pacto fleet entity reads orders'
#      database Deleting with the adapter's reason, never Ready, and the
#      orders Pacto is not Compliant, its finding naming the Deleting report
#      (after 8, which reads the XR's intent seq; 9 and 6 use ledger's XR);
#   9. namespace_guard: team-billing carries the label Pacto puts on the
#      namespaces it manages, so the adapter's XRs of steps 1 and 4 were
#      admitted with the guard on, and the Namespace guard row reads on; an
#      XR written by hand there, or the crossplane.io/paused annotation on the
#      adapter's XR, is refused with NamespaceNotOwned and the catalog's next
#      step; the same XR in an unlabelled namespace is created;
#      platform.namespaceGuard.enabled=false removes only the two policies and
#      their bindings (every XR keeps its uid, the row reads off) and turning
#      it back on refuses again;
#   6. TestUninstallLeavesXRs: crossplane.adapter.enabled=false removes the
#      adapter Deployment and every XR and composed object stays (run last,
#      since 7, 8 and 9 need the adapter).
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-provisioning}"
NS=pacto-system
DNS=pacto-delivery
APP_NS=team-billing
ARGO_NS=argocd
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5611
LOCAL_EV_PORT=5612
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","system:serviceaccount:argocd:argocd-application-controller","kubernetes-admin"]'
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
FLUX_LAYER_TYPE=application/vnd.cncf.flux.content.v1.tar+gzip
SOURCE=https://github.com/acme/billing
CI_SUBJECT="$SOURCE/.github/workflows/release.yml@refs/heads/main"
# The CI workflow that tests the adapter e2e and attests its conformance
# proof: an identity other than the one that publishes it (MQ6).
ATTESTER_SUBJECT="$SOURCE/.github/workflows/conformance.yml@refs/heads/main"
CONTROLLERS=(source-controller kustomize-controller helm-controller)
XR=xpostgresqls.e2e.pacto.run
ADAPTER=pacto-operator-crossplane-adapter
GUARD=pacto-operator-delivery-offering-only
DETECTED=pacto-operator-detected
PROVISION=delivery.pacto.trianalab.io/provision
HERE="$(cd "$(dirname "$0")" && pwd)"
FIX="$HERE/fixtures/provisioning"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/argocd-lib.sh
source "$HERE/argocd-lib.sh"

dump_provisioning() {
  echo "--- stages + operations ($APP_NS) ---"
  kubectl -n "$APP_NS" get stages,operations -o yaml || true
  echo "--- xrs, compositions, functions ---"
  kubectl get "$XR" -A -o yaml || true
  kubectl get compositions.apiextensions.crossplane.io,functions.pkg.crossplane.io -o wide || true
  echo "--- logs deploy/$ADAPTER ---"
  kubectl -n "$NS" logs "deploy/$ADAPTER" --tail=300 || true
  echo "--- logs deploy/pacto-operator-delivery and the recorder ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
  kubectl -n "$DNS" logs -l app.kubernetes.io/component=delivery-recorder --tail=200 || true
  echo "--- logs crossplane ---"
  kubectl -n "$NS" logs deploy/crossplane --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_provisioning; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
WORK="$(mktemp -d)"

section "create the cluster and build the images, pacto and the two helpers"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
FLUX_IMAGES=()
for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
FORGE_BIN="$WORK/provisionforge"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign && go build -o "$FORGE_BIN" ./tests/acceptance/kind/provisionforge) \
  || fail "building keylesssign and provisionforge failed"
ensure_cluster
# The Functions' packages and runtime images are pulled by Crossplane in the
# cluster, by digest: Crossplane names them itself, so no load can stand in.
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${PACTO_CROSSPLANE_IMAGE%@*}" "${FLUX_IMAGES[@]}"
for n in "$NS" "$DNS" "$APP_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
# The label Pacto puts on the namespaces it creates: the namespace guard
# (STEP 9) covers team-billing. Labelling at creation, before Pacto runs, is
# what the guard leaves alone.
kubectl label namespace "$APP_NS" delivery.pacto.trianalab.io/managed-by=pacto --overwrite >/dev/null
CLUSTER_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"

section "Argo CD, before Pacto so the chart grants it, reading Applications in $APP_NS"
install_argocd_core >/dev/null
kubectl -n "$ARGO_NS" patch configmap argocd-cmd-params-cm --type merge -p "{\"data\":{\"application.namespaces\":\"$APP_NS\"}}" >/dev/null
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
metadata: {name: apps-ledger, namespace: $ARGO_NS, labels: {argocd.argoproj.io/secret-type: repository}}
stringData: {name: ledger, type: oci, url: "oci://${REG_HOST}/acme/apps/ledger", insecureOCIForceHttp: "true"}
---
apiVersion: v1
kind: Secret
metadata: {name: apps-orders, namespace: $ARGO_NS, labels: {argocd.argoproj.io/secret-type: repository}}
stringData: {name: orders, type: oci, url: "oci://${REG_HOST}/acme/apps/orders", insecureOCIForceHttp: "true"}
---
apiVersion: v1
kind: Secret
metadata: {name: apps-payroll, namespace: $ARGO_NS, labels: {argocd.argoproj.io/secret-type: repository}}
stringData: {name: payroll, type: oci, url: "oci://${REG_HOST}/acme/apps/payroll", insecureOCIForceHttp: "true"}
YAML
infra "roll out Argo CD's repo server" kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=300s
infra "roll out Argo CD's controller" kubectl -n "$ARGO_NS" rollout status statefulset/argocd-application-controller --timeout=300s

section "publish the xpostgresql offering, invoices and ledger; sign every deploy artifact of invoices"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
LREG="127.0.0.1:${LOCAL_REG_PORT}"
# reg CMD... — CMD with the forwarded port as a plain-HTTP proxy, so it reaches
# the registry AS $REG_HOST, the host the cluster reads. The API server is
# reached over HTTPS on a loopback address, which no proxy setting touches.
reg() { HTTP_PROXY="http://$LREG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" "$@"; }
# bundle DIR REPO:TAG — pacto push DIR to $REG_HOST/acme/REPO:TAG; prints the digest.
bundle() {
  local out digest
  out="$(reg "$PACTO" push "oci://$REG_HOST/acme/$2" -p "$1" 2>&1)" || true
  digest="$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$out" | head -1 || true)"
  [ -n "$digest" ] || { echo "$out" >&2; fail "pushing $2 resolved no digest"; }
  echo "$digest"
}
cp -R "$FIX/offering" "$WORK/offering"
OFFERING_DIGEST="$(bundle "$WORK/offering" xpostgresql:1.0.0)"
OFFERING_REF="oci://$REG_HOST/acme/xpostgresql@$OFFERING_DIGEST"
# The postgres interface embeds the XRD; its adapter e2e and the offering
# postgres-adapted that binds it pin it by digest, and the offering's schema
# is the interface's core, byte for byte.
cp -R "$FIX/interface" "$WORK/interface"
cp "$FIX/xrd.yaml" "$WORK/interface/xrd.yaml"
INTERFACE_DIGEST="$(bundle "$WORK/interface" interfaces/postgres:1.0.0)"
INTERFACE_REF="oci://$REG_HOST/acme/interfaces/postgres@$INTERFACE_DIGEST"
cp -R "$FIX/adapter" "$WORK/adapter"
sed "s|INTERFACE_REF|$INTERFACE_REF|" "$FIX/adapter/pacto.yaml" > "$WORK/adapter/pacto.yaml"
ADAPTER_REPO="$REG_HOST/acme/adapters/postgres/e2e"
ADAPTER_DIGEST="$(bundle "$WORK/adapter" adapters/postgres/e2e:1.0.0)"
cp -R "$FIX/implementing" "$WORK/implementing"
sed "s|INTERFACE_REF|$INTERFACE_REF|" "$FIX/implementing/pacto.yaml" > "$WORK/implementing/pacto.yaml"
sed "s|ADAPTER_REF|oci://$ADAPTER_REPO@$ADAPTER_DIGEST|" "$FIX/implementing/producers.yaml" > "$WORK/implementing/producers.yaml"
cp -R "$WORK/interface/configuration" "$WORK/implementing/configuration"
ADAPTED_DIGEST="$(bundle "$WORK/implementing" postgres-adapted:1.0.0)"
ADAPTED_REF="oci://$REG_HOST/acme/postgres-adapted@$ADAPTED_DIGEST"
# consumer NAME VERSION [STORAGE_GI [STAGING_GI]] — the contract of NAME in
# $WORK/NAME-VERSION: with STORAGE_GI it consumes the offering USE (default
# xpostgresql) small, pinned by digest (USE_REF, default $OFFERING_REF), and
# with STAGING_GI its staging values set storageGi; with neither it uses no
# offering. ENVS replaces the environments line (staging alone).
consumer() {
  # The default sits in a variable: a literal "}" inside ${ENVS:-...} ends
  # the expansion early.
  local d="$WORK/$1-$2" uses="" staging="environments: [{name: staging}]" use="${USE:-xpostgresql}" env
  env="${ENVS:-$staging}"
  mkdir -p "$d/environments"
  if [ -n "${3:-}" ]; then
    uses="dependencies:
  - name: $use
    ref: oci://$REG_HOST/acme/$use
    required: true
    compatibility: ^1.0.0
configurations:
  - name: database
    ref: ${USE_REF:-$OFFERING_REF}
    configuration: provisioning
    required: true
    values: {class: small, storageGi: $3}"
  fi
  if [ -n "${4:-}" ]; then
    env="environments: [{name: staging, file: environments/staging.yaml}]"
    printf 'database:\n  storageGi: %s\n' "$4" > "$d/environments/staging.yaml"
  fi
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: $1
  version: $2
  owner: {team: team-billing, dri: d, contacts: [{type: email, value: billing@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
$env
$uses
YAML
  echo "$d"
}
# manifests NAME VERSION CONTRACT_REF — the Deployment of NAME and its Pacto,
# labelled with the environment PACTO_ENV (default staging), as a tarball;
# prints its path.
manifests() {
  local tree tgz
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$1.XXXXXX")"
  cat > "$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1}, annotations: {version: "$2"}}
    spec:
      containers: [{name: app, image: "${PAUSE_IMG%@*}"}]
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1, labels: {delivery.pacto.trianalab.io/environment: ${PACTO_ENV:-staging}}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$3"}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
  tar -czf "$tgz" -C "$tree" .
  echo "$tgz"
}
# artifact NAME VERSION TAG LAYER_TYPE CONTRACT_REF — the deploy artifact of
# NAME VERSION at acme/apps/NAME:TAG; prints its digest.
artifact() {
  local tgz digest
  tgz="$(manifests "$1" "$2" "$5")"
  digest="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$5" --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/acme/apps/$1:$3" "$tgz:$4")"
  [ -n "$digest" ] || fail "pushing the deploy artifact of $1 $2 resolved no digest"
  echo "$digest"
}
# invoices: 0.1.0 asks staging for 30Gi, 0.2.0 shrinks it to 20Gi, 0.3.0
# drops the dependency. ledger: 20Gi, then 30Gi.
# C_<service>_<version> and D_<service>_<version> (dots as underscores) hold
# each contract reference and deploy artifact digest; c and d read them.
c() { local n="C_$1_${2//./_}"; echo "${!n}"; }
d() { local n="D_$1_${2//./_}"; echo "${!n}"; }
for v in 0.1.0:30 0.2.0:20 0.3.0:; do
  ver="${v%%:*}" gi="${v#*:}"
  printf -v "C_invoices_${ver//./_}" '%s' "oci://$REG_HOST/acme/invoices@$(bundle "$(consumer invoices "$ver" "${gi:+20}" "$gi")" "invoices:$ver")"
  # Tagged held-<version>: no version tag yet, so no Stage sees it until the
  # run releases it.
  printf -v "D_invoices_${ver//./_}" '%s' "$(artifact invoices "$ver" "held-$ver" "$FLUX_LAYER_TYPE" "$(c invoices "$ver")")"
done
for v in 1.0.0:20 1.1.0:30; do
  ver="${v%%:*}"
  printf -v "C_ledger_${ver//./_}" '%s' "oci://$REG_HOST/acme/ledger@$(bundle "$(consumer ledger "$ver" "${v#*:}")" "ledger:$ver")"
  printf -v "D_ledger_${ver//./_}" '%s' "$(artifact ledger "$ver" "$ver" "$ARGO_LAYER_TYPE" "$(c ledger "$ver")")"
done
# orders consumes postgres-adapted, which provisions through the adapter.
C_orders_1_0_0="oci://$REG_HOST/acme/orders@$(bundle "$(USE=postgres-adapted USE_REF="$ADAPTED_REF" consumer orders 1.0.0 20)" orders:1.0.0)"
artifact orders 1.0.0 1.0.0 "$ARGO_LAYER_TYPE" "$C_orders_1_0_0" >/dev/null
# payroll declares production too and consumes xpostgresql there (STEP 12).
C_payroll_1_0_0="oci://$REG_HOST/acme/payroll@$(bundle "$(ENVS="environments: [{name: staging}, {name: production}]" consumer payroll 1.0.0 20)" payroll:1.0.0)"
PACTO_ENV=production artifact payroll 1.0.0 1.0.0 "$ARGO_LAYER_TYPE" "$C_payroll_1_0_0" >/dev/null
KEYDIR="$WORK/keys"
mkdir -p "$KEYDIR"
"$SIGN_BIN" -root "$KEYDIR/trusted_root.json" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" -attester "$ATTESTER_SUBJECT" \
  "acme/apps/invoices@$(d invoices 0.1.0)" "acme/apps/invoices@$(d invoices 0.2.0)" "acme/apps/invoices@$(d invoices 0.3.0)" \
  "acme/xpostgresql@$OFFERING_DIGEST" "acme/postgres-adapted@$ADAPTED_DIGEST" \
  "acme/interfaces/postgres@$INTERFACE_DIGEST" "acme/adapters/postgres/e2e@$ADAPTER_DIGEST" "proof:acme/adapters/postgres/e2e@$ADAPTER_DIGEST" \
  || fail "signing the deploy artifacts of invoices, the two offerings, the interface and the adapter, and attesting the adapter's proof, failed"
# release VERSION — tag the deploy artifact of invoices VERSION with its version.
release() { oras tag --plain-http "$LREG/acme/apps/invoices@$(d invoices "$1")" "$1" >/dev/null || fail "tagging invoices $1 failed"; }
pass "published xpostgresql 1.0.0 ($OFFERING_DIGEST), the postgres interface, its adapter e2e ($ADAPTER_DIGEST) and postgres-adapted, and invoices 0.1.0, 0.2.0 and 0.3.0 signed by $CI_SUBJECT, ledger 1.0.0 and 1.1.0, orders 1.0.0 and payroll 1.0.0"

section "helm install pacto: profile platform, its Flux and Crossplane, the Evidence Server and the recorder"
RECORDER_KEY="$KEYDIR/recorder.pem"
openssl genpkey -algorithm ed25519 -out "$RECORDER_KEY" 2>/dev/null || fail "openssl could not generate the recorder's key"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$RECORDER_KEY" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
"$PACTO" evidence keygen --out "$KEYDIR/evidence" --key-id runtime >/dev/null
kubectl -n "$NS" create secret generic pacto-operator-evidence-trust --from-file="$(ls "$KEYDIR"/evidence/*.pub)" >/dev/null
helm install pacto "$PACTO_CHART" -n "$NS" --set profile=platform --set platform.flux.install=true --set platform.crossplane.install=true \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set controller.stabilizationWindow=5s --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
  --set-json "blocks.publishers=[{\"identity\":\"$ATTESTER_SUBJECT\",\"issuer\":\"https://token.actions.githubusercontent.com\",\"attests\":[\"adapter\"]}]" \
  --wait --timeout 300s >/dev/null || fail "helm install pacto with profile platform did not roll out"
wait_ready crossplane 180s >/dev/null || fail "the Crossplane Deployment is not Ready"
kubectl apply -f "$FIX/crossplane-rbac.yaml" -f "$FIX/functions.yaml" >/dev/null
# The core serves its webhook a little after the Deployment reads Ready.
eventually 60 kubectl apply -f "$FIX/xrd.yaml" >/dev/null || fail "the XRD $XR was never accepted"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$XR" --timeout=120s >/dev/null \
  || fail "the XRD $XR never read Established"
kubectl apply -f "$FIX/composition-small.yaml" -f "$FIX/composition-large.yaml" >/dev/null
kubectl wait --for=condition=Healthy functions.pkg.crossplane.io --all --timeout=300s >/dev/null \
  || fail "the two Functions never read Healthy: $(kubectl get functions.pkg.crossplane.io -o wide)"
# The operator decides the Evidence Server and the adapter at start and then
# every five minutes: a restart decides now, with Crossplane served.
kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
eventually 220 deploy_exists pacto-evidence || fail "the operator never ran pacto-evidence"
wait_ready pacto-evidence 180s >/dev/null || fail "pacto-evidence is not Ready"
eventually 220 deploy_exists "$ADAPTER" || fail "the operator never ran $ADAPTER under profile platform with Crossplane served"
wait_ready "$ADAPTER" 180s >/dev/null || fail "$ADAPTER is not Ready"
wait_evidence_trusts_adapter
pass "Crossplane serves $XR with the Compositions small and large; pacto-evidence and $ADAPTER run"

section "people: alice and carol of team-billing"
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: delivery-planner}
rules:
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: [list]}
- {apiGroups: [kustomize.toolkit.fluxcd.io], resources: [kustomizations], verbs: [list]}
YAML
kubectl create clusterrolebinding delivery-planner --clusterrole=delivery-planner --user=alice --user=carol \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null
for u in alice carol; do
  kubectl -n "$APP_NS" create rolebinding "$u-edit" --clusterrole=edit --user="$u" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n "$APP_NS" --as=carol)" = yes ]; }
eventually 60 may_approve || fail "edit does not let carol create an Approval: the chart's -edit role was not aggregated"
SERVER="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')"
CA="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"
CERT="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-certificate-data}')"
KEY="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-key-data}')"
# person USER GROUP — a kubeconfig impersonating USER in GROUP who logged in now.
person() {
  local f; f="$(mktemp)"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users:
- name: $1
  user:
    client-certificate-data: "$CERT"
    client-key-data: "$KEY"
    as: $1
    as-groups: [$2]
    as-user-extra: {"delivery.pacto.trianalab.io/auth-time": ["$(date -u +%Y-%m-%dT%H:%M:%SZ)"]}
contexts: [{name: c, context: {cluster: kind, user: $1}}]
current-context: c
YAML
  echo "$f"
}
# approve OP — carol records the decision OP's plan asks for with pacto
# delivery approve, in the cluster. An operation held because the verify
# window closed before its gates confirmed it (VerifyUnknown, a slow runner)
# asks to accept the unknown, which its plan's floor never names.
approve() {
  local decision
  decision="$(field "$APP_NS" "$1" plan.floor.decision)"
  [ -n "$decision" ] || [ "$(field "$APP_NS" "$1" reason)" != VerifyUnknown ] || decision=accept-unknown
  reg env KUBECONFIG="$(person carol team-billing)" "$PACTO" delivery approve "$1" -n "$APP_NS" --keyless=false \
    --decision "$decision" --note "the kind run approves" >/dev/null \
    || fail "carol could not approve $APP_NS/$1"
}
# digest_of REF — the sha256:... digest of a contract or artifact reference.
digest_of() { echo "${1##*@}"; }
# prov NS STAGE CONTRACT_REF — the provision operations of STAGE that move to
# CONTRACT_REF, matched on its digest whatever scheme the promoter writes.
prov() {
  ops "$1" | jq -r --arg s "$2" --arg d "$(digest_of "$3")" --arg t "$PROVISION" \
    '.items[] | select(.spec.stage == $s and .spec.type == $t and (.spec.params.to | endswith($d))) | .metadata.name'
}
has_prov() { [ -n "$(prov "$@")" ]; }
wait_prov() { # STAGE CONTRACT_REF — prints the one provision operation that appears
  eventually 120 has_prov "$APP_NS" "$1" "$2" || fail "no provision of $1 to $2 appeared: $(ops "$APP_NS" | jq -c '[.items[] | {n: .metadata.name, t: .spec.type, to: .spec.params.to, p: .status.phase}]')"
  prov "$APP_NS" "$1" "$2" | head -1
}
plan_of() { kubectl -n "$APP_NS" get operation "$1" -o json | jq -c '.status.plan | {provision, verdicts, floor, question}'; }
# conclude_auto OP — OP concludes with no person: never Held, Succeeded with
# verification Unverified (handed to the adapter).
conclude_auto() {
  eventually 80 concluded "$APP_NS" "$1" || fail "$1 never concluded: $(field "$APP_NS" "$1" phase) $(plan_of "$1")"
  [ "$(field "$APP_NS" "$1" plan.floor.human)" != true ] || fail "$1 asked a person: $(plan_of "$1")"
  [ "$(outcome "$APP_NS" "$1")" = Succeeded/Unverified ] || fail "$1 concluded $(outcome "$APP_NS" "$1"), want Succeeded/Unverified: $(field "$APP_NS" "$1" reason)"
}
# settle OP — wait for OP to conclude, carol approving each hold once: the
# step it belongs to proves something else. An operation can be held twice,
# before it applies (a pre gate Unknown) and after (VerifyUnknown), and each
# hold asks its own question.
settle() {
  local i question approved=""
  for i in $(seq 1 80); do
    concluded "$APP_NS" "$1" && return 0
    if held "$APP_NS" "$1" && question="$(field "$APP_NS" "$1" question)" && [ "$question" != "$approved" ]; then
      echo "  $1 is held ($question): carol approves"
      approve "$1"
      approved="$question"
    fi
    [ "$i" = 80 ] || sleep 3
  done
  return 1
}
# conclude_any OP — OP concludes Succeeded/Unverified, approved by carol if held.
conclude_any() { settle "$1" || true; wait_concluded "$APP_NS" "$1" Succeeded/Unverified; }
# deliver VERSION — invoices VERSION runs in staging: the promote the promoter
# raises concludes Succeeded, carol approving it when the plan asks a person.
deliver() {
  local digest op
  digest="$(d invoices "$1")"
  op="$(wait_op "$APP_NS" invoices-staging "$digest")"
  settle "$op" || fail "the promote of invoices $1 never concluded: $(field "$APP_NS" "$op" phase) $(field "$APP_NS" "$op" reason)"
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] || fail "the promote of invoices $1 concluded $(outcome "$APP_NS" "$op"): $(field "$APP_NS" "$op" reason)"
  runs "$APP_NS" invoices-staging "$digest" || fail "invoices-staging points at $(pointer "$APP_NS" invoices-staging), want $digest"
}
# --show-managed-fields: kubectl hides managedFields, which the field-manager checks read.
xr() { kubectl -n "$APP_NS" get "$XR" "$1" -o json --show-managed-fields 2>/dev/null; }
xr_ready() { xr "$1" | jq -e '.status.conditions[]? | select(.type == "Ready") | .status == "True"' >/dev/null 2>&1; }
storage_is() { [ "$(xr "$1" | jq -r .spec.storageGi)" = "$2" ]; }
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
# entity NAME REFS... — pacto fleet entity service NAME over the cluster, the
# Evidence Server and REFS, as text.
entity() {
  local name="$1"; shift
  local oci=() r
  for r in "$@"; do oci+=(--oci "$r"); done
  (cd "$WORK" && reg "$PACTO" fleet entity service "$name" --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" "${oci[@]}" 2>&1)
}
# reported_ready NAME REFS... — the Resources block reads NAME's database in
# staging Ready, signed, naming the XR the adapter reported. A use with one
# entry prints no entry name, so the XR name is what says database.
reported_ready() {
  local out; out="$(entity "$@")"
  grep -E "staging +Ready .*XPostgreSQL $APP_NS/$1-database-staging .*signed" <<<"$out" >/dev/null
}

section "STEP 1 (provision_create): invoices 0.1.0 runs in staging and its database is provisioned with no person"
kubectl apply -f "$FIX/invoices-flux.yaml" >/dev/null
kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: invoices-staging}
spec:
  service: {name: invoices}
  environment: staging
  applyRef: {kind: OCIRepository, name: invoices}
  workload: {kind: Deployment, name: invoices}
  candidates: {registry: {repository: "$REG_HOST/acme/apps/invoices"}}
  startLevel: auto-nonbreaking
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 20s}}
YAML
release 0.1.0
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.1.0)" || fail "invoices 0.1.0 never reached status.published"
deliver 0.1.0
P1="$(wait_prov invoices-staging "$(c invoices 0.1.0)")"
conclude_auto "$P1"
kubectl -n "$APP_NS" get operation "$P1" -o json | jq -e '.status.plan.provision.changes | length == 1 and (.[0] | .action == "create" and .name == "invoices-database-staging" and .class == "small")' >/dev/null \
  || fail "$P1 does not plan one create of invoices-database-staging, class small: $(plan_of "$P1")"
pass "$P1 planned create invoices-database-staging (small) and concluded $(outcome "$APP_NS" "$P1") with no person"
eventually 120 xr_ready invoices-database-staging || fail "the XR $APP_NS/invoices-database-staging never read Ready: $(xr invoices-database-staging | jq -c .status)"
xr invoices-database-staging | jq -e '.spec.crossplane.compositionRef.name == "small" and .spec.storageGi == 30
  and .metadata.labels["pacto.trianalab.io/service"] == "invoices" and .metadata.labels["pacto.trianalab.io/environment"] == "staging"
  and .metadata.annotations["pacto.trianalab.io/deletion-policy"] == "Orphan"
  and any(.metadata.managedFields[]; .manager == "pacto-crossplane-adapter")' >/dev/null \
  || fail "the XR does not carry class small, 30Gi, the use labels, Orphan and the adapter's field manager: $(xr invoices-database-staging | jq -c '{metadata: {labels: .metadata.labels, annotations: .metadata.annotations}, spec}')"
eventually 60 reported_ready invoices "$(c invoices 0.1.0)" "$OFFERING_REF" || fail "pacto fleet entity does not read invoices' database Ready, signed: $(entity invoices "$(c invoices 0.1.0)" "$OFFERING_REF")"
OUT="$(entity invoices "$(c invoices 0.1.0)" "$OFFERING_REF")"
grep -qF 'not reported by crossplane-adapter' <<<"$OUT" || fail "the consumption line does not say not reported by crossplane-adapter: $OUT"
pass "the XR invoices-database-staging is Ready; pacto fleet entity reads: $(grep -E 'staging +Ready .*invoices-database-staging' <<<"$OUT" | head -1 | sed 's/^ *//') / $(grep -F 'not reported by crossplane-adapter' <<<"$OUT" | head -1 | sed 's/^ *//')"

section "STEP 2 (refused_shrink): invoices 0.2.0 shrinks the database, and it waits for a person"
release 0.2.0
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.2.0)" || fail "invoices 0.2.0 never reached status.published"
deliver 0.2.0
P2="$(wait_prov invoices-staging "$(c invoices 0.2.0)")"
eventually 60 held "$APP_NS" "$P2" || fail "$P2 was never held: $(field "$APP_NS" "$P2" phase) $(plan_of "$P2")"
kubectl -n "$APP_NS" get operation "$P2" -o json | jq -e '[.status.plan.verdicts[] | select(.gate == "pacto.destructive" and .result == "Unknown" and (.citation.code // "" | contains("DestructiveNeedsPerson")))] | length == 1' >/dev/null \
  || fail "$P2 is not held by pacto.destructive with DestructiveNeedsPerson: $(plan_of "$P2")"
unchanged() { storage_is invoices-database-staging 30 && held "$APP_NS" "$P2"; }
always 20 unchanged || fail "the XR changed or $P2 left Held: storageGi $(xr invoices-database-staging | jq -r .spec.storageGi), $(field "$APP_NS" "$P2" phase)"
pass "$P2 is Held with DestructiveNeedsPerson ($(field "$APP_NS" "$P2" question)); the XR kept 30Gi for 60s"

section "STEP 3 (planned_delete): invoices 0.3.0 drops the dependency; the delete waits for a person, then orphans"
release 0.3.0
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.3.0)" || fail "invoices 0.3.0 never reached status.published"
eventually 60 op_exists "$APP_NS" invoices-staging "$(d invoices 0.3.0)" || fail "no promote to invoices 0.3.0 was raised while $P2 was held"
held "$APP_NS" "$P2" || concluded "$APP_NS" "$P2" || fail "$P2 is neither held nor concluded: $(field "$APP_NS" "$P2" phase)"
pass "the promoter raised the promote to 0.3.0 while $P2 waited for a person"
deliver 0.3.0
eventually 60 concluded "$APP_NS" "$P2" || fail "$P2 was not superseded once 0.3.0 ran: $(field "$APP_NS" "$P2" phase)"
[ "$(field "$APP_NS" "$P2" outcome)" = Superseded ] || fail "$P2 concluded $(field "$APP_NS" "$P2" outcome), want Superseded"
P3="$(wait_prov invoices-staging "$(c invoices 0.3.0)")"
eventually 60 held "$APP_NS" "$P3" || fail "$P3 was never held: $(field "$APP_NS" "$P3" phase) $(plan_of "$P3")"
kubectl -n "$APP_NS" get operation "$P3" -o json | jq -e '.status.plan.provision.changes | length == 1 and .[0].action == "delete" and .[0].name == "invoices-database-staging" and .[0].destructive and .[0].deletionPolicy == "Orphan"' >/dev/null \
  || fail "$P3 does not plan one destructive, orphaning delete of invoices-database-staging: $(plan_of "$P3")"
PLAN="$(reg "$PACTO" delivery plan --type provision --stage invoices-staging -n "$APP_NS" --output-format json 2>&1)" \
  || fail "pacto delivery plan --type provision failed: $PLAN"
jq -e '(.provision.changes | any(.action == "delete" and .name == "invoices-database-staging" and .destructive))
  and any(.verdicts[]; .gate == "pacto.destructive" and .result == "Unknown" and (.citation.code // "" | contains("DestructiveNeedsPerson")))' <<<"$PLAN" >/dev/null \
  || fail "pacto delivery plan --type provision does not flag the delete of invoices-database-staging: $PLAN"
pass "$P2 was superseded and $P3 holds the delete; pacto delivery plan --type provision flags it: $(jq -r '[.verdicts[] | select(.gate == "pacto.destructive") | .message][0]' <<<"$PLAN")"
composed() { kubectl -n "$APP_NS" get configmap -l crossplane.io/composite=invoices-database-staging -o name; }
CM="$(composed)"
[ -n "$CM" ] || fail "the XR composed no ConfigMap in $APP_NS"
approve "$P3"
wait_concluded "$APP_NS" "$P3" Succeeded/Unverified
xr_gone() { ! kubectl -n "$APP_NS" get "$XR" invoices-database-staging >/dev/null 2>&1; }
eventually 120 xr_gone || fail "the XR invoices-database-staging was not deleted after carol approved $P3: $(xr invoices-database-staging | jq -c .metadata)"
cm_stays() { kubectl -n "$APP_NS" get "$CM" >/dev/null 2>&1; }
always 10 cm_stays || fail "deleting the XR deleted its composed $CM: the orphaning delete did not keep it"
pass "after carol approved $P3 the XR is gone and its composed $CM stays"

section "STEP 4 (argo_consumer): ledger, which Argo CD runs and Pacto never promotes, gets its database"
kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: ledger, labels: {delivery.pacto.trianalab.io/apply-ref: ledger-staging}}
spec:
  project: default
  source: {repoURL: "oci://${REG_HOST}/acme/apps/ledger", targetRevision: "1.0.0", path: .}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: ledger-staging}
spec:
  service: {name: ledger}
  environment: staging
  applyRef: {kind: Application, name: ledger}
  workload: {kind: Deployment, name: ledger}
  startLevel: auto-nonbreaking
YAML
evaluated() { [ "$(kubectl -n "$APP_NS" get pacto ledger -o jsonpath='{.status.evaluatedRevision.contractDigest}' 2>/dev/null)" = "$(digest_of "$1")" ]; }
eventually 120 evaluated "$(c ledger 1.0.0)" || fail "the ledger Pacto Argo CD applied never evaluated ledger 1.0.0: $(kubectl -n "$APP_NS" get pacto ledger -o jsonpath='{.status}' 2>&1)"
L1="$(wait_prov ledger-staging "$(c ledger 1.0.0)")"
conclude_any "$L1"
eventually 120 xr_ready ledger-database-staging || fail "the XR $APP_NS/ledger-database-staging never read Ready: $(xr ledger-database-staging | jq -c .status)"
[ -z "$(ops "$APP_NS" | jq -r '.items[] | select(.spec.stage == "ledger-staging" and .spec.type != "'"$PROVISION"'") | .metadata.name')" ] \
  || fail "Pacto raised a pointer operation on ledger-staging"
eventually 60 reported_ready ledger "$(c ledger 1.0.0)" "$OFFERING_REF" || fail "pacto fleet entity does not read ledger's database Ready, signed: $(entity ledger "$(c ledger 1.0.0)" "$OFFERING_REF")"
pass "$L1 handed ledger's database to the adapter; ledger-database-staging is Ready and reported, and ledger-staging holds no pointer operation"

section "STEP 5 (argo_tracked): Argo CD tracking ledger's XR is a write outside its block, refused WrittenOutsideBlock"
# A composite a block created stays owned by that block: a GitOps tool
# delivers blocks, never the objects a block owns. Argo CD's controller
# holds cluster-wide RBAC, so only admission stands between it and the XR.
ARGO_SA="system:serviceaccount:$ARGO_NS:argocd-application-controller"
if OUT="$(kubectl --as "$ARGO_SA" -n "$APP_NS" annotate "$XR" ledger-database-staging \
  "argocd.argoproj.io/tracking-id=ledger:e2e.pacto.run/XPostgreSQL:$APP_NS/ledger-database-staging" 2>&1)"; then
  fail "Argo CD's controller wrote a tracking id on the adapter's XR ledger-database-staging: $OUT"
fi
grep -q WrittenOutsideBlock <<<"$OUT" || fail "Argo CD tracking the adapter's XR was refused, but not WrittenOutsideBlock: $OUT"
[ -z "$(xr ledger-database-staging | jq -r '.metadata.annotations["argocd.argoproj.io/tracking-id"] // empty')" ] \
  || fail "the adapter's XR carries an Argo CD tracking id after the refusal"
# The labelled Application's targetRevision is the delivery pointer, which
# admission lets only the promoter or break-glass move. Pacto never promotes
# ledger, so the bump stands in for its owners under break-glass: the admin
# keeps its own groups for RBAC and adds pacto:break-glass.
WHOAMI="$(kubectl auth whoami -o json)"
ADMIN_FLAGS=(--as "$(jq -r .status.userInfo.username <<<"$WHOAMI")" --as-group pacto:break-glass)
while IFS= read -r g; do ADMIN_FLAGS+=(--as-group "$g"); done < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$WHOAMI")
kubectl "${ADMIN_FLAGS[@]}" -n "$APP_NS" patch application ledger --type merge -p '{"spec":{"source":{"targetRevision":"1.1.0"}}}' >/dev/null \
  || fail "the break-glass bump of ledger's Application to 1.1.0 was refused"
eventually 120 evaluated "$(c ledger 1.1.0)" || fail "the ledger Pacto never evaluated ledger 1.1.0"
L2="$(wait_prov ledger-staging "$(c ledger 1.1.0)")"
conclude_any "$L2"
eventually 120 storage_is ledger-database-staging 30 || fail "the approved update $L2 never reached the adapter's XR: storageGi $(xr ledger-database-staging | jq -r .spec.storageGi)"
pass "Argo CD tracking ledger's XR was refused WrittenOutsideBlock; the approved update $L2 set the XR to 30Gi from its block"

section "STEP 12 (earned_production): an earned service's production provision still waits for a person"
# payroll-production holds every autonomy a service can earn: autonomous
# with approval.always off, which the service-wide raise never grants a
# production Stage. Production provisioning asks a person whatever the level.
kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: payroll, labels: {delivery.pacto.trianalab.io/apply-ref: payroll-production}}
spec:
  project: default
  source: {repoURL: "oci://${REG_HOST}/acme/apps/payroll", targetRevision: "1.0.0", path: .}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payroll-production}
spec:
  service: {name: payroll}
  environment: production
  applyRef: {kind: Application, name: payroll}
  workload: {kind: Deployment, name: payroll}
  startLevel: autonomous
YAML
payroll_evaluated() { [ "$(kubectl -n "$APP_NS" get pacto payroll -o jsonpath='{.status.evaluatedRevision.contractDigest}' 2>/dev/null)" = "$(digest_of "$C_payroll_1_0_0")" ]; }
eventually 120 payroll_evaluated || fail "the payroll Pacto Argo CD applied never evaluated payroll 1.0.0: $(kubectl -n "$APP_NS" get pacto payroll -o jsonpath='{.status}' 2>&1)"
PP="$(wait_prov payroll-production "$C_payroll_1_0_0")"
kubectl -n "$APP_NS" get stage payroll-production -o json | jq -e '.status.level == "autonomous" and (.spec.approval.always // false) == false' >/dev/null \
  || fail "payroll-production is not autonomous with approval.always off: $(kubectl -n "$APP_NS" get stage payroll-production -o json | jq -c '{level: .status.level, approval: .spec.approval}')"
eventually 60 held "$APP_NS" "$PP" || fail "$PP was never held: $(field "$APP_NS" "$PP" phase) $(plan_of "$PP")"
kubectl -n "$APP_NS" get operation "$PP" -o json | jq -e '.status.plan.floor.human == true and (.status.plan.question | contains("production is production"))
  and (.status.plan.provision.changes | any(.action == "create" and .name == "payroll-database-production"))' >/dev/null \
  || fail "$PP does not ask a person because production is production: $(plan_of "$PP")"
# carol_inbox — carol's pacto delivery inbox in $APP_NS, as JSON; a warning
# (carol reads no Argo CD Application) goes to stderr, out of the JSON.
carol_inbox() { reg env KUBECONFIG="$(person carol team-billing)" "$PACTO" delivery inbox -n "$APP_NS" --output-format json 2>"$WORK/inbox.err"; }
in_inbox() { carol_inbox | jq -e --arg op "$PP" '.held | any(.name == $op)' >/dev/null 2>&1; }
eventually 60 in_inbox || fail "$PP is not in carol's pacto delivery inbox: $(carol_inbox | head -c 600) $(head -c 400 "$WORK/inbox.err")"
no_xr() { held "$APP_NS" "$PP" && [ -z "$(xr payroll-database-production)" ]; }
always 10 no_xr || fail "$PP left Held or the XR payroll-database-production was written: $(field "$APP_NS" "$PP" phase)"
pass "$PP is Held for a person on autonomous payroll-production and waits in carol's inbox: $(field "$APP_NS" "$PP" question)"

section "STEP 10 (adapter_provision): orders consumes postgres-adapted, which provisions through the adapter e2e"
kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: orders, labels: {delivery.pacto.trianalab.io/apply-ref: orders-staging}}
spec:
  project: default
  source: {repoURL: "oci://${REG_HOST}/acme/apps/orders", targetRevision: "1.0.0", path: .}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: orders-staging}
spec:
  service: {name: orders}
  environment: staging
  applyRef: {kind: Application, name: orders}
  workload: {kind: Deployment, name: orders}
  startLevel: auto-nonbreaking
YAML
orders_evaluated() { [ "$(kubectl -n "$APP_NS" get pacto orders -o jsonpath='{.status.evaluatedRevision.contractDigest}' 2>/dev/null)" = "$(digest_of "$C_orders_1_0_0")" ]; }
eventually 120 orders_evaluated || fail "the orders Pacto Argo CD applied never evaluated orders 1.0.0: $(kubectl -n "$APP_NS" get pacto orders -o jsonpath='{.status}' 2>&1)"
A1="$(wait_prov orders-staging "$C_orders_1_0_0")"
# The promoter reads the adapter's proof under the attester the detection
# advertises (blocks.publishers), so the gate holds it with no person.
conclude_auto "$A1"
kubectl -n "$APP_NS" get operation "$A1" -o json | jq -e --arg repo "$ADAPTER_REPO" --arg digest "$ADAPTER_DIGEST" '.status.plan.provision.changes | length == 1
  and (.[0] | .action == "create" and .name == "orders-database-staging" and .class == "small" and .adapter == $repo and .adapterDigest == $digest)' >/dev/null \
  || fail "$A1 does not plan one create of orders-database-staging, class small, through the adapter $ADAPTER_REPO@$ADAPTER_DIGEST: $(plan_of "$A1")"
eventually 120 xr_ready orders-database-staging || fail "the XR $APP_NS/orders-database-staging never read Ready: $(xr orders-database-staging | jq -c .status)"
xr orders-database-staging | jq -e '.apiVersion == "e2e.pacto.run/v1" and .spec.crossplane.compositionRef.name == "small" and .spec.storageGi == 20
  and any(.metadata.managedFields[]; .manager == "pacto-crossplane-adapter")' >/dev/null \
  || fail "the XR the adapter rendered does not carry the target version, Composition small, 20Gi and the adapter's field manager: $(xr orders-database-staging | jq -c '{apiVersion, spec}')"
pass "$A1 recorded the adapter $ADAPTER_REPO@$ADAPTER_DIGEST; the XR orders-database-staging is Ready with compositionRef small"

section "STEP 7 (privileges): the adapter may write XRs of accepted offerings only"
SA="system:serviceaccount:$NS:$ADAPTER"
echo "  the per-XRD aggregate-to-edit ClusterRoles Crossplane wrote:"
kubectl get clusterrole -l rbac.crossplane.io/aggregate-to-edit=true --show-labels | sed 's/^/    /'
for denied in "create secrets -n $APP_NS" "get secrets -n kube-system" "create providers.pkg.crossplane.io" \
  "update compositions.apiextensions.crossplane.io" "create configmaps -n $APP_NS"; do
  # can_i takes VERB RESOURCE AS, then the namespace flags.
  read -r verb res flags <<<"$denied"
  # shellcheck disable=SC2086  # the namespace flags, when there are any
  answer="$(can_i "$verb" "$res" "$SA" $flags)"
  [ "$answer" = no ] || fail "the adapter may $denied: kubectl auth can-i answered '${answer}'"
done
may_create_xr() { [ "$(can_i create "$XR" "$SA" -n "$APP_NS")" = yes ]; }
eventually 20 may_create_xr || fail "the adapter may not create $XR in $APP_NS: the per-XRD aggregate-to-edit role was not aggregated"
pass "the adapter may create $XR in $APP_NS and may not create Secrets or ConfigMaps, read kube-system Secrets, install providers or change Compositions"

section "STEP 8 (forged_intent): an intent signed outside the provision-scoped trust writes nothing"
last_seq() { kubectl -n "$NS" get configmap "$ADAPTER-state" -o jsonpath='{.data.lastSeq}'; }
# The adapter records an intent's seq once it ran the whole intent, after
# the XR it wrote reads Ready: wait for the seq orders' XR was written at.
ORDERS_SEQ="$(xr orders-database-staging | jq -r '.metadata.annotations["pacto.trianalab.io/intent-seq"] // empty')"
[ -n "$ORDERS_SEQ" ] || fail "the XR orders-database-staging names no intent seq: $(xr orders-database-staging | jq -c .metadata.annotations)"
orders_recorded() { [ "$(last_seq)" = "$ORDERS_SEQ" ]; }
eventually 60 orders_recorded || fail "the adapter's state never recorded seq $ORDERS_SEQ, the intent orders-database-staging was written at: lastSeq $(last_seq)"
SEQ="$(last_seq)"
FORGED="$(reg "$FORGE_BIN" -repository "$REG_HOST/pacto-delivery-streams" -cluster "$CLUSTER_UID" -namespace "$APP_NS" \
  -name forged-database-staging -revision "$(c ledger 1.1.0)" -offering "$OFFERING_REF")" || fail "provisionforge could not push the forged intent"
nothing_written() { ! kubectl -n "$APP_NS" get "$XR" forged-database-staging >/dev/null 2>&1 && [ "$(last_seq)" = "$SEQ" ]; }
always 20 nothing_written || fail "the adapter acted on the forged intent at seq $FORGED: lastSeq $(last_seq), $(xr forged-database-staging | jq -c .metadata)"
pass "the intent forged at seq $FORGED on provisions/$CLUSTER_UID wrote no XR, and the adapter stays at seq $SEQ"

section "STEP 11 (external_delete): orders' XR deleted outside Pacto never reads Ready"
eventually 60 reported_ready orders "$C_orders_1_0_0" "$ADAPTED_REF" || fail "pacto fleet entity does not read orders' database Ready, signed: $(entity orders "$C_orders_1_0_0" "$ADAPTED_REF")"
kubectl "${HAND[@]}" -n "$APP_NS" delete "$XR" orders-database-staging --wait=false >/dev/null || fail "kubectl delete of the XR orders-database-staging failed"
orders_gone() { ! kubectl -n "$APP_NS" get "$XR" orders-database-staging >/dev/null 2>&1; }
eventually 120 orders_gone || fail "the XR orders-database-staging outlived kubectl delete: $(xr orders-database-staging | jq -c .metadata)"
reported_gone() {
  local out; out="$(entity orders "$C_orders_1_0_0" "$ADAPTED_REF")"
  grep -E "staging +Deleting .*XPostgreSQL $APP_NS/orders-database-staging .*signed.*: the resource no longer exists on the cluster" <<<"$out" >/dev/null \
    && ! grep -E "staging +Ready .*orders-database-staging" <<<"$out" >/dev/null
}
eventually 180 reported_gone || fail "pacto fleet entity does not read orders' database Deleting after kubectl delete: $(entity orders "$C_orders_1_0_0" "$ADAPTED_REF")"
orders_not_compliant() {
  kubectl -n "$APP_NS" get pacto orders -o json 2>/dev/null | jq -e '.status.contractStatus != "Compliant"
    and any(.status.findings[]?; .message | contains("its provider reports Deleting: the resource no longer exists on the cluster"))' >/dev/null
}
eventually 180 orders_not_compliant || fail "the orders Pacto does not read the deleted database: $(kubectl -n "$APP_NS" get pacto orders -o json | jq -c '{status: .status.contractStatus, findings: [.status.findings[]? | {code, message}]}')"
pass "after kubectl delete of orders-database-staging, pacto fleet entity reads $(entity orders "$C_orders_1_0_0" "$ADAPTED_REF" | grep -E 'staging +Deleting' | head -1 | sed 's/^ *//') and the orders Pacto reads $(kubectl -n "$APP_NS" get pacto orders -o jsonpath='{.status.contractStatus}')"

section "STEP 9 (namespace_guard): in team-billing infrastructure comes only through an offering"
# The catalog's next step for NamespaceNotOwned, from the generated reference.
NEXT="$(awk -F' [|] ' '$1 == "| `NamespaceNotOwned`" { gsub(/`/, "", $3); print $3 }' "$_PACTO_ROOT/docs/refusal-reference.md" | sed 's/&lt;/</g; s/&gt;/>/g; s/&amp;/\&/g')"
[ -n "$NEXT" ] || fail "docs/refusal-reference.md holds no NamespaceNotOwned entry"
guard_row() { kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null | jq -r '.entries[]? | select(.kind == "namespace-guard") | .value'; }
guard_is() { [ "$(guard_row)" = "$1" ]; }
guard_objects() { # VERB — VERB (exist or gone) both policies and both bindings
  local k n
  for k in validatingadmissionpolicy validatingadmissionpolicybinding; do
    for n in "$GUARD" "$GUARD-label"; do
      if [ "$1" = exist ]; then kubectl get "$k" "$n" >/dev/null 2>&1 || return 1
      else ! kubectl get "$k" "$n" >/dev/null 2>&1 || return 1; fi
    done
  done
}
# The operator reads the row as on only once the apiserver checked the policy
# at its current generation.
guard_checked() {
  kubectl get validatingadmissionpolicy "$GUARD" -o json 2>/dev/null \
    | jq -e '.status.observedGeneration == .metadata.generation and ((.status.typeChecking.expressionWarnings // []) | length == 0)' >/dev/null
}
# hand_xr NS — an XR of the offering's kind, written by hand into NS as
# kubernetes-admin (no break-glass group); prints kubectl's output.
hand_xr() {
  kubectl -n "$1" apply -f - 2>&1 <<YAML
apiVersion: e2e.pacto.run/v1
kind: XPostgreSQL
metadata: {name: hand-database}
spec: {storageGi: 20}
YAML
}
# refused_hand_xr — the hand-written XR in team-billing is refused with
# NamespaceNotOwned and the next step, and does not exist.
refused_hand_xr() {
  local out
  if out="$(hand_xr "$APP_NS")"; then fail "a hand-written $XR in $APP_NS was admitted: $out"; fi
  grep -qF NamespaceNotOwned <<<"$out" || fail "the refusal of the hand-written XR does not name NamespaceNotOwned: $out"
  grep -qF -- "$NEXT" <<<"$out" || fail "the refusal of the hand-written XR does not carry the catalog's next step ($NEXT): $out"
  ! xr hand-database >/dev/null || fail "the refused XR $APP_NS/hand-database exists"
  echo "$out"
}
uid_of() { kubectl -n "$1" get "$XR" "$2" -o jsonpath='{.metadata.uid}'; }
# guard_upgrade ENABLED — helm upgrade with platform.namespaceGuard.enabled=ENABLED
# and wait for the operator's rollout.
guard_upgrade() {
  helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set "platform.namespaceGuard.enabled=$1" --wait --timeout 300s >/dev/null \
    || fail "helm upgrade with platform.namespaceGuard.enabled=$1 did not roll out"
  wait_ready pacto-operator >/dev/null || fail "the operator is not Ready after platform.namespaceGuard.enabled=$1"
}
guard_objects exist || fail "the policy $GUARD, $GUARD-label or their bindings are missing under profile platform"
eventually 60 guard_is on || fail "the Namespace guard row reads $(guard_row), want on"
pass "the policies $GUARD and $GUARD-label and their bindings exist; the Namespace guard row reads on"
OUT="$(refused_hand_xr)"
pass "a hand-written XR in $APP_NS is refused: $(grep -oE 'NamespaceNotOwned:.*' <<<"$OUT" | head -1)"
if OUT="$(kubectl -n "$APP_NS" annotate "$XR" ledger-database-staging crossplane.io/paused=true 2>&1)"; then
  fail "kubernetes-admin paused the adapter's XR ledger-database-staging: $OUT"
fi
# The adapter's XR carries pacto.trianalab.io/block, so block-composite-writes
# refuses the same write; the API server names whichever policy it read first.
grep -qE 'NamespaceNotOwned|WrittenOutsideBlock' <<<"$OUT" || fail "pausing the adapter's XR was not refused with NamespaceNotOwned or WrittenOutsideBlock: $OUT"
[ -z "$(xr ledger-database-staging | jq -r '.metadata.annotations["crossplane.io/paused"] // empty')" ] \
  || fail "the adapter's XR carries crossplane.io/paused after the refusal"
pass "the crossplane.io/paused annotation on the adapter's XR is refused: $(grep -oE '(NamespaceNotOwned|WrittenOutsideBlock):' <<<"$OUT" | head -1)"
xr ledger-database-staging | jq -e 'any(.metadata.managedFields[]; .manager == "pacto-crossplane-adapter")' >/dev/null \
  || fail "ledger-database-staging carries no field manager pacto-crossplane-adapter"
xr_ready ledger-database-staging || fail "the adapter's XR ledger-database-staging is not Ready under the guard"
pass "the adapter created invoices-database-staging (STEP 1) and ledger-database-staging (STEP 4) with the guard on; ledger-database-staging is Ready"
kubectl create namespace guard-free --dry-run=client -o yaml | kubectl apply -f - >/dev/null
OUT="$(hand_xr guard-free)" || fail "the hand-written XR in the unlabelled namespace guard-free was refused: $OUT"
LEDGER_UID="$(uid_of "$APP_NS" ledger-database-staging)"
FREE_UID="$(uid_of guard-free hand-database)"
pass "the same hand-written XR in the unlabelled namespace guard-free is created"

guard_upgrade false
eventually 60 guard_objects gone || fail "platform.namespaceGuard.enabled=false left a namespace guard policy or binding"
eventually 60 guard_is off || fail "the Namespace guard row reads $(guard_row) after platform.namespaceGuard.enabled=false, want off"
[ "$(uid_of "$APP_NS" ledger-database-staging)" = "$LEDGER_UID" ] || fail "turning the guard off replaced or deleted ledger-database-staging"
[ "$(uid_of guard-free hand-database)" = "$FREE_UID" ] || fail "turning the guard off replaced or deleted guard-free/hand-database"
pass "platform.namespaceGuard.enabled=false removed the policies and bindings, the row reads off and both XRs keep their uids"

guard_upgrade true
eventually 60 guard_objects exist || fail "platform.namespaceGuard.enabled=true did not bring the policies and bindings back"
eventually 60 guard_checked || fail "the apiserver never checked $GUARD: $(kubectl get validatingadmissionpolicy "$GUARD" -o jsonpath='{.status}')"
# Detection runs at start and then every five minutes: a restart reads the
# checked policy now.
kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
eventually 60 guard_is on || fail "the Namespace guard row reads $(guard_row) after platform.namespaceGuard.enabled=true, want on"
refused_hand_xr >/dev/null
pass "platform.namespaceGuard.enabled=true brought the guard back: the row reads on and the hand-written XR is refused again"

section "STEP 6 (TestUninstallLeavesXRs): turning the adapter off removes its Deployment, never an XR"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set crossplane.adapter.enabled=false --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with crossplane.adapter.enabled=false did not roll out"
adapter_gone() { ! deploy_exists "$ADAPTER"; }
eventually 120 adapter_gone || fail "$ADAPTER outlived crossplane.adapter.enabled=false"
xrs_stay() { xr ledger-database-staging >/dev/null && cm_stays; }
always 10 xrs_stay || fail "turning the adapter off deleted ledger-database-staging or $CM"
pass "$ADAPTER is gone; ledger-database-staging and $CM stay"

kill "$REG_PF_PID" "$EV_PF_PID" 2>/dev/null || true
echo
echo "CROSSPLANE PROVISIONING PASS"
