#!/usr/bin/env bash
# Kind acceptance for the installation ladder (#548): a developer publishes
# with pacto ci --publish and writes no environments[], no Stage and no Flux
# object, and the promoter of a profile platform install, with the Flux the chart
# ships (platform.flux.install), creates and retires the Stages itself.
#
# Every publisher signature is keyless against a private Sigstore
# (tests/acceptance/kind/keylesssign) whose trusted root the chart is given;
# the Sigstore lives only while it signs, so every version the run ships is
# published and signed before Pacto is installed, and the temporary
# environment's expiry is set from that moment. The person who confirms the
# installation ladder signs as `pacto delivery ladder confirm` does, through
# tests/acceptance/kind/laddersign and its own private Sigstore, whose issuer
# and root the chart then lists among the approver signers; the command
# itself needs a browser login.
#
# It proves against the cluster:
#   1. payments 1.5.0, published with no environments[], gets the managed
#      Stages payments-staging (from the registry, autonomous with every
#      promote held for a person) and payments-production (from
#      payments-staging) in the namespaces named after the rungs, each with
#      suspended Flux objects whose pointer has no spec.ref, and no
#      payments-deployer ServiceAccount;
#   2. ledger, whose workload Helm installed, gets no Stage and no Flux
#      object, and its row says Helm owns it;
#   3. fraud 1.0.1, a bundle crafted to say it was inferred from orders'
#      Deployment, stays unplaced: the namespace belongs to orders
#      (team-orders);
#   4. a hand-written Stage is never touched;
#   5. carol approves the first promote of payments-staging: the placement is
#      confirmed as hers, the deployer account exists, the Flux objects are
#      unsuspended at 1.5.0, the pointer pins the CI identity and reaches the
#      plain-HTTP registry as the promoter does, and the workload runs;
#   6. alice confirms the proposed preview rung: payments' preview environment
#      waits for a person to let Pacto create the namespace preview
#      (delivery.environments.createNamespaces);
#   7. alice lets Pacto create preview: the promoter creates the namespace,
#      records its UID in its private state, and payments-preview takes its
#      versions from the registry;
#   8. once each Stage of payments shipped one verified promote with a person
#      (spec.autonomy.proposeAfter=1) and production runs a passing readiness,
#      the promoter raises exactly one autonomy-ramp operation; carol approves
#      it once, staging and preview (a confirmed leaf beside the platform
#      map's ladder, which ends none) stop asking a person and production,
#      the end of the map's ladder, keeps approval.always;
#  8b. day-2 on the hand-written orders Stage: a kubectl edit of its
#      Deployment is reported as a change without a plan (status and Stage
#      row, with its witnessed unplanned-change operation); alice's restart
#      sets restartedAt and a retry with its idempotency key does nothing;
#      her scale-override runs 3 replicas and reverts to the hand-edited 2
#      at expiry; neither of Pacto's writes reads as a change without a plan;
#      her pause sets the Stage's pausedReason and her resume clears it;
#   9. checkout's temporary environment pr-412, declared in a 2.6 contract
#      with no file, retires retireAfter (1m) after it expires: its Stage and
#      Flux objects are gone, its workload stays and one EnvironmentDeleted is
#      emitted;
#  10. a managed Stage deleted while the promoter is scaled to 0 gives exactly
#      one EnvironmentDeleted once it is back;
#  11. helm uninstall releases every record finalizer, keeps the namespace
#      Pacto created and the payments workload, and leaves no hook RBAC;
#  12. reinstalled with delivery.uninstall.deleteNamespaces, helm uninstall
#      deletes preview, the namespace the private state records with its UID,
#      and keeps a hand-made namespace labelled managed-by=pacto and the
#      namespaces a person created.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-environments}"
NS=pacto-system
DNS=pacto-delivery
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5607
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","kubernetes-admin"]'
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
SOURCE=https://github.com/acme/shop
CI_SUBJECT="$SOURCE/.github/workflows/release.yml@refs/heads/main"
CONTROLLERS=(source-controller kustomize-controller helm-controller)
# The temporary environment pr-412 expires this long after the run publishes
# it: long enough for the promoter to create its Stage first.
EXPIRES_IN=12m
LADDER_ISSUER=https://idp-ladder.acme.test
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"

dump_environments() {
  echo "--- environments + placements ---"
  kubectl -n "$DNS" get configmap pacto-delivery-environments pacto-delivery-placements -o yaml || true
  echo "--- stages, operations and flux objects ---"
  kubectl get stages,operations,ocirepositories,kustomizations,helmreleases -A -o yaml || true
  echo "--- events ---"
  kubectl get events -A --field-selector reason=EnvironmentDeleted -o wide || true
  echo "--- logs deploy/pacto-operator-delivery ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_environments; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl git; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
WORK="$(mktemp -d)"

section "create the cluster and build the images, pacto and the two signers"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
FLUX_IMAGES=()
for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
LADDER_BIN="$WORK/laddersign"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign && go build -o "$LADDER_BIN" ./tests/acceptance/kind/laddersign) \
  || fail "building the keyless signers failed"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${FLUX_IMAGES[@]}"
# The rung namespaces exist but preview, which Pacto creates once a person lets
# it, and orders-preview and ledger-preview make Pacto propose a preview rung.
for n in "$NS" "$DNS" staging production pr-412 orders-staging ledger-staging orders-preview ledger-preview; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
CLUSTER_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"

section "publish payments, ledger, fraud and checkout with pacto ci --publish; push orders"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
# reg CMD... — CMD with the forwarded port as a plain-HTTP proxy, so it reaches
# the registry AS $REG_HOST, the host the cluster reads, and outside any CI
# context (a pull-request pipeline refuses to publish). The artifacts then name
# no source repository: the runner's would contradict the one $SOURCE's
# signing certificate attests, and the promoter refuses that version.
reg() {
  env -u GITHUB_ACTIONS -u GITHUB_BASE_REF -u GITHUB_STEP_SUMMARY -u GITHUB_REPOSITORY_OWNER -u ACTIONS_ID_TOKEN_REQUEST_URL \
    -u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u GITLAB_CI -u CI_MERGE_REQUEST_DIFF_BASE_SHA -u CI_PROJECT_URL -u SIGSTORE_ID_TOKEN \
    HTTP_PROXY="http://127.0.0.1:${LOCAL_REG_PORT}" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" COSIGN_PASSWORD="" "$@"
}
REPO="$WORK/shop"
mkdir -p "$REPO"
git -C "$REPO" init -q
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null || fail "openssl could not make the publish key"
# service NAME VERSION [EXTRA_YAML] — a 2.6 contract in NAME/ that publishes
# a manifests artifact of the Deployment NAME and its Pacto as its deploy
# artifact: the Pacto says whose workload it is.
service() {
  local d="$REPO/$1"
  mkdir -p "$d"
  cp "$WORK/sign.pem" "$d/sign.pem"
  printf 'sign.pem\nrender.sh\n' > "$d/.pactoignore"
  cat > "$d/render.sh" <<SH
#!/bin/sh
set -e
cat > "\$PACTO_OUT/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1}, annotations: {version: "\$PACTO_VERSION"}}
    spec:
      containers: [{name: app, image: "${PAUSE_IMG%@*}"}]
YAML
cat > "\$PACTO_OUT/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://${REG_HOST}/acme/$1:\$PACTO_VERSION"}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
SH
  chmod +x "$d/render.sh"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: $1
  version: $2
  owner: {team: team-$1, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
${3:-}
publish:
  bundle: oci://${REG_HOST}/acme/$1
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://${REG_HOST}/acme/apps/$1
      build: {command: [./render.sh]}
  sign: {key: sign.pem, transparencyLog: false}
YAML
}
EXPIRES="$(date -u -d "+${EXPIRES_IN%m} minutes" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+"${EXPIRES_IN%m}"M +%Y-%m-%dT%H:%M:%SZ)"
# A passing readiness: a promote into production and the service-wide raise
# read it (pacto.readiness).
service payments 1.5.0 "readiness:
  minScore: 90
  expires: \"2099-12-31\"
  claims: [{id: runbook, type: url, category: documentation, status: done, evidence: \"https://runbooks.example.com/payments\", weight: 1}]"
service ledger 1.0.0 "environments: [{name: staging}]"
service fraud 1.0.0 "environments: [{name: staging}]"
service checkout 1.0.0 "environments: [{name: pr-412, lifetime: temporary, expires: \"$EXPIRES\"}]"
git -C "$REPO" add -A
git -C "$REPO" -c user.email=ci@e.com -c user.name=ci commit -qm "four services"
out="$(cd "$REPO" && reg "$PACTO" ci --publish --registry "$REG_HOST/acme" 2>&1)" || { echo "$out" >&2; fail "pacto ci --publish failed"; }
# digest REPO:TAG — the manifest digest the forwarded registry resolves.
digest() { oras resolve --plain-http "127.0.0.1:${LOCAL_REG_PORT}/acme/$1" 2>/dev/null || true; }
# BUNDLE_<service> and DEPLOY_<service> hold each published digest.
for s in payments:1.5.0 ledger:1.0.0 fraud:1.0.0 checkout:1.0.0; do
  printf -v "BUNDLE_${s%%:*}" '%s' "$(digest "$s")"
  printf -v "DEPLOY_${s%%:*}" '%s' "$(digest "apps/$s")"
  b="BUNDLE_${s%%:*}" d="DEPLOY_${s%%:*}"
  [ -n "${!b}" ] && [ -n "${!d}" ] || { echo "$out" >&2; fail "pacto ci --publish left no bundle or deploy artifact for $s"; }
done
TAGS="$(oras repo tags --plain-http "127.0.0.1:${LOCAL_REG_PORT}/acme/pacto-index" 2>/dev/null | tr '\n' ' ' || true)"
# Entries are tagged <service key hash>-<version>: three at 1.0.0, one at 1.5.0.
[ "$(wc -w <<<"$TAGS" | tr -d ' ')" = 4 ] && [ "$(tr ' ' '\n' <<<"$TAGS" | grep -c -- '-1\.5\.0$')" = 1 ] \
  || fail "the organization index $REG_HOST/acme/pacto-index does not hold the four services: $TAGS"
# fraud 1.0.1 is a bundle someone crafted by hand, its record naming orders'
# Deployment in orders-staging as what the contract was inferred from: the
# newest signed version, so the one the promoter places.
FD="$WORK/fraud-1.0.1"
mkdir -p "$FD"
sed 's/^  version: 1.0.0$/  version: 1.0.1/' "$REPO/fraud/pacto.yaml" > "$FD/pacto.yaml"
cat > "$FD/pacto.inferred.yaml" <<'YAML'
format: pacto.inferred/v1
inputs: {pacto: "", discovery: "5", sources: []}
fields: []
declaration:
  state: declared
  asker: {subject: alice@acme.test, issuer: https://idp.acme.test, class: human}
  inferredFrom: k8s:orders-staging/Deployment/orders
YAML
FRAUD="$(push_crafted_bundle "$FD" acme/fraud 1.0.1)"
[ -n "$FRAUD" ] || fail "pushing the crafted fraud 1.0.1 resolved no digest"
refs=("acme/fraud@$FRAUD")
for s in payments ledger checkout; do b="BUNDLE_$s" d="DEPLOY_$s"; refs+=("acme/$s@${!b}" "acme/apps/$s@${!d}"); done
KEYDIR="$WORK/keys"
mkdir -p "$KEYDIR"
sign_as_ci "${refs[@]}"
pass "pacto ci --publish published and indexed payments 1.5.0, ledger, fraud and checkout (pr-412 expires $EXPIRES); they and a crafted fraud 1.0.1 are signed by $CI_SUBJECT"
# orders is a workload of team-orders that Pacto does not deliver.
od="$WORK/orders"
mkdir -p "$od"
cat > "$od/pacto.yaml" <<'YAML'
pactoVersion: "2.6"
service:
  name: orders
  version: 1.0.0
  owner: {team: team-orders, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
YAML
ORDERS="$(push_bundle "$PACTO" "$LOCAL_REG_PORT" "$od" "orders:1.0.0")"
[ -n "$ORDERS" ] || fail "pushing orders resolved no digest"

section "helm install pacto with profile platform and its Flux, the installation ladder off"
# The ladder starts once the workloads below and their Pactos exist, as it
# would on a cluster that already runs them: its first pass would otherwise
# place ledger and fraud by name before any Pacto says where they run.
RECORDER_KEY="$KEYDIR/recorder.pem"
openssl genpkey -algorithm ed25519 -out "$RECORDER_KEY" 2>/dev/null || fail "openssl could not generate the recorder's key"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$RECORDER_KEY" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
helm install pacto "$PACTO_CHART" -n "$NS" --set profile=platform --set platform.flux.install=true \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.environments.enabled=false --set delivery.environments.retireAfter=1m --set delivery.environments.createNamespaces=true \
  --set delivery.uninstall.wait=30s \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set "delivery.publishers.trustedRootNamespaces={staging,production,pr-412}" \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
  --wait --timeout 300s >/dev/null || fail "helm install pacto with profile platform did not roll out"
pass "pacto runs with profile platform and its Flux, the installation ladder off"

section "workloads: orders and its Pacto, ledger by Helm, checkout's in pr-412, a hand-written Stage"
# deployment NS NAME — a Deployment kubectl creates, which no applier manages.
deployment() {
  kubectl -n "$1" create deployment "$2" --image="${PAUSE_IMG%@*}" --dry-run=client -o yaml | kubectl -n "$1" create -f - >/dev/null
}
# pacto_cr NS NAME REF — a Pacto of NAME targeting the Deployment NAME.
pacto_cr() {
  kubectl "${HAND[@]}" -n "$1" apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $2}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$3"}
  target: {workloadRef: {name: $2, kind: Deployment}}
YAML
}
deployment orders-staging orders
pacto_cr orders-staging orders "oci://${REG_HOST}/demo/orders@${ORDERS}"
deployment pr-412 checkout
# shellcheck disable=SC2154  # printf -v assigned it
pacto_cr pr-412 checkout "oci://${REG_HOST}/acme/checkout@${BUNDLE_checkout}"
chart="$WORK/ledger-chart"
mkdir -p "$chart/templates"
printf 'apiVersion: v2\nname: ledger\nversion: 1.0.0\n' > "$chart/Chart.yaml"
kubectl create deployment ledger --image="${PAUSE_IMG%@*}" --dry-run=client -o yaml > "$chart/templates/deployment.yaml"
helm install ledger "$chart" -n ledger-staging --wait --timeout 120s >/dev/null || fail "helm install ledger failed"
# shellcheck disable=SC2154  # printf -v assigned it
pacto_cr ledger-staging ledger "oci://${REG_HOST}/acme/ledger@${BUNDLE_ledger}"
read_contract() { [ -n "$(kubectl -n "$1" get pacto "$2" -o jsonpath='{.status.contract.owner.team}' 2>/dev/null)" ]; }
for p in orders-staging/orders pr-412/checkout ledger-staging/ledger; do
  eventually 60 read_contract "${p%/*}" "${p#*/}" || fail "the Pacto $p never read its contract: $(kubectl -n "${p%/*}" get pacto "${p#*/}" -o jsonpath='{.status}')"
done
kubectl "${HAND[@]}" -n orders-staging apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: orders}
spec:
  service: {name: orders}
  environment: staging
  applyRef: {kind: OCIRepository, name: orders}
  workload: {kind: Deployment, name: orders}
  candidates: {registry: {repository: "$REG_HOST/demo/orders"}}
  startLevel: advise
YAML
# handwritten — what a person wrote on the orders Stage, which Pacto never changes.
handwritten() { kubectl -n orders-staging get stage orders -o json | jq -c '{g: .metadata.generation, l: .metadata.labels, a: .metadata.annotations, s: .spec}'; }
HANDWRITTEN="$(handwritten)"
pass "orders runs in orders-staging, ledger by Helm in ledger-staging and checkout in pr-412, each with its Pacto"

section "turn the installation ladder on"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set delivery.environments.enabled=true --wait --timeout 300s >/dev/null \
  || fail "helm upgrade pacto with the installation ladder on did not roll out"
promoter_args="$(kubectl -n "$DNS" get deploy pacto-operator-delivery -o jsonpath='{.spec.template.spec.containers[0].args}')"
for want in --environments=true --environment-ladder=staging,production --environment-create-appliers --environment-create-namespaces --environment-retire-after=1m; do
  grep -qF -- "$want" <<<"$promoter_args" || fail "the promoter runs without $want: $promoter_args"
done
pass "the promoter runs the installation ladder staging -> production and creates Flux objects under profile platform"

# placements — the rows the promoter writes, which only it and admins read.
placements() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.rows\.json}' 2>/dev/null || echo '[]'; }
row() { placements | jq -c --arg s "$1" --arg e "$2" '[.[] | select(.service == $s and .environment == $e)][0] // empty'; }
view() { kubectl -n "$DNS" get configmap pacto-delivery-environments -o jsonpath='{.data.view\.json}' 2>/dev/null; }
stage_json() { kubectl -n "$1" get stage "$2" -o json 2>/dev/null; }
has_stage() { stage_json "$1" "$2" >/dev/null; }
no_stage() { ! has_stage "$1" "$2"; }
managed_of() { kubectl get stages -A -l "delivery.pacto.trianalab.io/service=$1" -o name 2>/dev/null; }
flux_of() { # NS NAME — the Flux objects Pacto names NAME in NS
  kubectl -n "$1" get ocirepository,kustomization,helmrelease -o name 2>/dev/null | grep "/$2\$" || true
}

# seeded — the view offers the chart ladder as the seed draft of the platform map.
seeded() { view | jq -e '.seed.ladders == [{name: "default", path: ["staging", "production"]}]' >/dev/null; }
eventually 40 seeded || fail "with no platform map published the view offers no seed draft of the chart ladder: $(view)"
pass "with no platform map published, the view offers the chart ladder as the seed draft a person signs"

section "STEP 1: payments gets two managed Stages, each on suspended Flux objects, and no deployer yet"
eventually 80 has_stage staging payments-staging || fail "no Stage staging/payments-staging appeared: $(row payments staging) $(view)"
eventually 40 has_stage production payments-production || fail "no Stage production/payments-production appeared: $(row payments production)"
stage_json staging payments-staging | jq -e '.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto"
  and (.spec.candidates.registry != null) and (.spec.candidates.upstreamStage == null)
  and .spec.approval.always == true and .spec.startLevel == "autonomous"
  and .metadata.annotations["delivery.pacto.trianalab.io/placement-provenance"] == "default"' >/dev/null \
  || fail "payments-staging is not a managed Stage from the registry holding every promote: $(stage_json staging payments-staging | jq -c '{m: .metadata, s: .spec}')"
stage_json production payments-production | jq -e '.spec.candidates.upstreamStage.name == "payments-staging" and .spec.candidates.registry == null' >/dev/null \
  || fail "payments-production does not take its versions from payments-staging: $(stage_json production payments-production | jq -c .spec.candidates)"
for ns in staging production; do
  name="payments-$ns"
  kubectl -n "$ns" get ocirepository "$name" -o json | jq -e '.spec.suspend == true and (.spec | has("ref") | not) and .spec.insecure == true' >/dev/null \
    || fail "the OCIRepository $ns/$name is not suspended with no ref over plain HTTP: $(kubectl -n "$ns" get ocirepository "$name" -o json | jq -c .spec)"
  kubectl -n "$ns" get kustomization "$name" -o json | jq -e --arg sa payments-deployer '.spec.suspend == true and .spec.serviceAccountName == $sa' >/dev/null \
    || fail "the Kustomization $ns/$name is not suspended as payments-deployer"
  ! kubectl -n "$ns" get serviceaccount payments-deployer >/dev/null 2>&1 || fail "payments-deployer exists in $ns before any approval"
done
pass "payments-staging (registry, every promote held) and payments-production (from payments-staging) sit on suspended Flux objects with no ref, and no deployer exists"
# checkout's temporary environment gets its Stage before it expires; STEP 9
# watches it retire.
eventually 40 has_stage pr-412 checkout-pr-412 || fail "no Stage pr-412/checkout-pr-412 appeared before it expired: $(row checkout pr-412)"
[ -n "$(flux_of pr-412 checkout-pr-412)" ] || fail "checkout-pr-412 has no Flux objects"
pass "checkout-pr-412 sits on its Flux objects until $EXPIRES"

section "STEP 2: ledger, which Helm installed, gets no Stage and no Flux object"
helm_owned() { row ledger staging | jq -e '.placement.provenance == "unknown" and (.placement.evidence | contains("Helm")) and (.stage // "") == ""' >/dev/null 2>&1; }
eventually 40 helm_owned || fail "ledger's staging row does not say Helm owns it: $(row ledger staging)"
[ -z "$(managed_of ledger)" ] || fail "Pacto created a Stage for ledger: $(managed_of ledger)"
[ -z "$(kubectl get ocirepository,kustomization,helmrelease -A -o name | grep ledger || true)" ] || fail "Pacto created Flux objects for ledger"
pass "ledger reads $(row ledger staging | jq -r .placement.evidence), with no Stage and no Flux object"

section "STEP 3: fraud, which says it was inferred from orders' Deployment, stays unplaced"
refused() { row fraud staging | jq -e '.placement.refused == "namespace orders-staging belongs to orders (team-orders)"' >/dev/null 2>&1; }
eventually 40 refused || fail "fraud's staging row is not refused for orders' namespace: $(row fraud staging)"
[ -z "$(managed_of fraud)" ] || fail "Pacto created a Stage for fraud: $(managed_of fraud)"
unplaced() { view | jq -e '.unplacedCount >= 2' >/dev/null 2>&1; }
eventually 20 unplaced || fail "the installation ladder view counts fewer than two unplaced environments: $(view | jq -c '{unplacedCount, completeness}')"
pass "fraud stays unplaced: $(row fraud staging | jq -r .placement.refused)"

section "STEP 4: the hand-written orders Stage is untouched"
untouched() { [ "$(handwritten)" = "$HANDWRITTEN" ]; }
always 10 untouched || fail "the hand-written Stage changed: $HANDWRITTEN, now $(handwritten)"
pass "the hand-written orders Stage kept its generation, labels, annotations and spec"

section "STEP 5: carol approves the first promote of payments-staging; the placement is confirmed"
for u in alice carol; do
  kubectl -n staging create rolebinding "$u-edit" --clusterrole=edit --user="$u" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
person_init
# shellcheck disable=SC2154  # printf -v assigned it
P150="$DEPLOY_payments"
eventually 90 published_in staging payments-staging "$P150" || fail "payments 1.5.0 never reached status.published of payments-staging"
OP="$(wait_op staging payments-staging "$P150")"
eventually 60 held staging "$OP" || fail "staging/$OP was never held for a person: $(field staging "$OP" phase) $(field staging "$OP" reason)"
kubectl -n staging get operation "$OP" -o jsonpath='{.spec.reason}' | grep -qF "deploy payments to namespace staging" \
  || fail "the held promote does not ask where payments runs: $(kubectl -n staging get operation "$OP" -o jsonpath='{.spec.reason}')"
approve carol team-payments staging "$OP"
confirmed() { [ "$(kubectl -n staging get stage payments-staging -o jsonpath='{.metadata.annotations.delivery\.pacto\.trianalab\.io/placement-confirmed-by}')" = carol ]; }
eventually 60 confirmed || fail "payments-staging's placement was not confirmed by carol: $(stage_json staging payments-staging | jq -c .metadata.annotations)"
unsuspended() {
  kubectl -n staging get ocirepository payments-staging -o json | jq -e --arg d "$P150" '.spec.suspend == false and .spec.ref.digest == $d' >/dev/null &&
    kubectl -n staging get kustomization payments-staging -o json | jq -e '.spec.suspend == false' >/dev/null
}
eventually 30 unsuspended || fail "the Flux objects of payments-staging were not unsuspended at $P150"
# delivery.publishers.trustedRoot reaches the pointer Pacto created: a copy,
# pacto-trusted-root, in its namespace, which only the promoter or
# break-glass writes, and spec.verify, which only break-glass changes.
kubectl -n staging get secret pacto-trusted-root -o json \
  | jq -e '.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto" and (.data["trusted_root.json"] // "" | length > 0)' >/dev/null \
  || fail "staging holds no pacto-trusted-root Secret labelled managed-by=pacto with trusted_root.json"
[ "$(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.spec.verify.trustedRootSecretRef.name}')" = pacto-trusted-root ] \
  || fail "the pointer of payments-staging does not verify against pacto-trusted-root: $(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.spec.verify}')"
kubectl -n staging get secret pacto-trusted-root -o jsonpath='{.data.trusted_root\.json}' | base64 -d | cmp -s - "$KEYDIR/trusted_root.json" \
  || fail "pacto-trusted-root in staging does not hold delivery.publishers.trustedRoot"
# The policy binds by name and label, not by RBAC: kubernetes-admin
# (system:masters) is refused too.
out="$(kubectl -n staging patch secret pacto-trusted-root --type=merge -p '{"data":{"trusted_root.json":"e30="}}' 2>&1)" \
  && fail "kubernetes-admin replaced pacto-trusted-root in staging"
grep -qF "only the promoter or break-glass changes it" <<<"$out" || fail "kubernetes-admin's pacto-trusted-root patch was refused for another reason: $out"
out="$(kubectl --as "system:serviceaccount:$DNS:pacto-operator-delivery" -n staging patch ocirepository payments-staging \
  --type merge -p '{"spec":{"verify":{"provider":"notation"}}}' 2>&1)" && fail "the promoter changed spec.verify.provider of payments-staging"
grep -qF "whose signature it accepts" <<<"$out" || fail "the promoter's spec.verify patch was refused for another reason: $out"
kubectl -n staging create rolebinding kind-editor --clusterrole=edit --user=kind-editor --dry-run=client -o yaml | kubectl apply -f - >/dev/null
out="$(kubectl --as kind-editor -n staging patch secret pacto-trusted-root --type merge -p '{"stringData":{"trusted_root.json":"{}"}}' 2>&1)" \
  && fail "a namespace editor replaced pacto-trusted-root in staging"
grep -qF "only the promoter or break-glass changes it" <<<"$out" || fail "the editor's pacto-trusted-root patch was refused for another reason: $out"
pass "the pointer of payments-staging verifies against pacto-trusted-root; the promoter cannot change spec.verify, nor an editor the root"
# The pointer pins the CI identity, but Flux cannot check it here: with a
# custom trusted root source-controller wants a Rekor log in it, and the
# private Sigstore keylesssign runs has only a timestamp authority. The run
# drops spec.verify as break-glass, the only one the pointer policy lets
# change it, after reading it, so Flux applies what the promote pinned; the
# promoter checked the same signature against this root before it placed
# payments. Dropping a pointer's signature check is a break-glass act and
# final for that pointer: the promoter may only set or remove the fixed
# trusted root reference on a pointer that keeps spec.verify, so it never
# puts spec.verify back.
kubectl -n staging get ocirepository payments-staging -o json | jq -e --arg s "$CI_SUBJECT" \
  '.spec.verify.provider == "cosign" and (.spec.verify.matchOIDCIdentity[0].subject | gsub("\\\\"; "")) == "^\($s)$"' >/dev/null \
  || fail "the pointer of payments-staging does not pin $CI_SUBJECT: $(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.spec.verify}')"
kubectl --as=kind-break-glass --as-group=pacto:break-glass --as-group=system:masters -n staging \
  patch ocirepository payments-staging --type=json -p '[{"op": "remove", "path": "/spec/verify"}]' >/dev/null \
  || fail "break-glass could not drop spec.verify from the pointer of payments-staging"
# The promoter's every-pass trusted root sync leaves a dropped spec.verify
# dropped: a merge patch would recreate it with the CRD default provider.
verify_dropped() { kubectl -n staging get ocirepository payments-staging -o json | jq -e '.spec.verify == null' >/dev/null; }
always 30 verify_dropped || fail "spec.verify came back on the pointer of payments-staging: $(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.spec.verify}')"
kubectl -n staging get serviceaccount payments-deployer >/dev/null 2>&1 || fail "no payments-deployer ServiceAccount after the approval"
kubectl -n staging get rolebinding payments-deployer -o jsonpath='{.roleRef.name}' | grep -qx pacto-operator-delivery-deployer \
  || fail "payments-deployer is not bound to pacto-operator-delivery-deployer"
runs_payments() {
  kubectl -n staging rollout status deploy/payments --timeout=5s >/dev/null 2>&1 &&
    [ "$(kubectl -n staging get deploy payments -o jsonpath='{.spec.template.metadata.annotations.version}')" = 1.5.0 ]
}
eventually 60 runs_payments || fail "payments 1.5.0 does not run in staging: $(kubectl -n staging get ocirepository,kustomization payments-staging -o yaml)"
pointer_ready() { [ "$(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" = True ]; }
eventually 30 pointer_ready || fail "the pointer of payments-staging is not Ready: $(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.status.conditions}')"
pass "carol's approval confirmed the placement, created payments-deployer, unsuspended the Flux objects at 1.5.0 and payments runs in staging"

section "STEP 6: alice confirms the proposed preview rung; payments waits for namespace preview"
proposes_preview() { view | jq -e '[.proposal[]? | select(.name == "preview")] | length == 1' >/dev/null 2>&1; }
eventually 40 proposes_preview || fail "Pacto does not propose preview: $(view | jq -c .proposal)"
# No API serves environmentladders, so `kubectl create clusterrole` refuses it:
# the ClusterRole is written as YAML, as cluster_approver_role does.
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: pacto-ladder-approver}
rules: [{apiGroups: [delivery.pacto.trianalab.io], resources: [environmentladders], verbs: [approve]}]
YAML
kubectl create clusterrolebinding pacto-ladder-approver --clusterrole=pacto-ladder-approver --user=oidc:alice@acme.test \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null
view > "$WORK/view.json"
out="$(reg "$LADDER_BIN" -root "$WORK/ladder-root.json" -view "$WORK/view.json" -cluster "$CLUSTER_UID" -email alice@acme.test -issuer "$LADDER_ISSUER" 2>&1)" \
  || { echo "$out" >&2; fail "laddersign could not confirm the installation ladder"; }
SIGNERS="$(jq -nc --arg i "$LADDER_ISSUER" --rawfile r "$WORK/ladder-root.json" '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$SIGNERS" --wait --timeout 300s >/dev/null \
  || fail "the promoter did not take alice's approver signer"
preview_confirmed() { view | jq -e '([.confirmed[]? | select(.name == "preview")] | length == 1) and .confirmedBy == "oidc:alice@acme.test"' >/dev/null 2>&1; }
eventually 60 preview_confirmed || fail "the installation ladder does not hold preview confirmed by oidc:alice@acme.test: $(view | jq -c '{confirmed, confirmedBy, notes}')"
waits_namespace() { row payments preview | jq -e '(.reason // "") | startswith("waiting: confirm namespace preview")' >/dev/null 2>&1; }
eventually 60 waits_namespace || fail "payments' preview row does not wait for namespace preview: $(row payments preview)"
! kubectl get namespace preview >/dev/null 2>&1 || fail "Pacto created namespace preview before a person let it"
pass "alice confirmed preview ($out); payments' preview waits for a person to let Pacto create namespace preview"

section "STEP 7: alice lets Pacto create preview; payments-preview takes the registry"
LADDER_ISSUER_2=https://idp-ladder-namespaces.acme.test
candidates() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.namespaces\.json}' 2>/dev/null || echo '[]'; }
lists_preview() { candidates | jq -e 'index("preview") != null' >/dev/null 2>&1; }
eventually 30 lists_preview || fail "the namespace candidates do not list preview: $(candidates)"
view > "$WORK/view.json"
out="$(reg "$LADDER_BIN" -root "$WORK/ladder-root-2.json" -view "$WORK/view.json" -cluster "$CLUSTER_UID" -email alice@acme.test \
  -issuer "$LADDER_ISSUER_2" -namespaces "$(candidates | jq -r 'join(",")')" 2>&1)" \
  || { echo "$out" >&2; fail "laddersign could not let Pacto create the namespace candidates"; }
# The second signature comes from its own private Sigstore: the promoter lists
# both, so the first record keeps verifying.
SIGNERS="$(jq -c --arg i "$LADDER_ISSUER_2" --rawfile r "$WORK/ladder-root-2.json" '. + [{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]' <<<"$SIGNERS")"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$SIGNERS" --wait --timeout 300s >/dev/null \
  || fail "the promoter did not take alice's second approver signer"
pacto_namespace() {
  kubectl get namespace preview -o json 2>/dev/null | jq -e '.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto"
    and .metadata.annotations["delivery.pacto.trianalab.io/keep"] == "true"' >/dev/null
}
eventually 60 pacto_namespace || fail "Pacto did not create the namespace preview: $(row payments preview)"
PREVIEW_UID="$(kubectl get namespace preview -o jsonpath='{.metadata.uid}')"
# private_state — the promoter's own record of what it created, which a label
# never stands in for.
private_state() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.stages\.json}' 2>/dev/null; }
recorded_preview() { private_state | jq -e --arg u "$PREVIEW_UID" 'any(.objects[]; .kind == "Namespace" and .name == "preview" and .uid == $u)' >/dev/null 2>&1; }
eventually 20 recorded_preview || fail "the private state does not record namespace preview as $PREVIEW_UID: $(private_state | jq -c '[.objects[] | select(.kind == "Namespace")]')"
# The chart's Role per trusted-root namespace needs the namespace to exist,
# so preview is listed only once Pacto created it; until then the promoter
# creates no pointer there and says which namespace to add.
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values \
  --set "delivery.publishers.trustedRootNamespaces={staging,production,preview,pr-412}" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade pacto listing preview among the trusted-root namespaces did not roll out"
eventually 60 has_stage preview payments-preview || fail "no Stage preview/payments-preview appeared: $(row payments preview)"
stage_json preview payments-preview | jq -e '.spec.candidates.registry != null and .spec.candidates.upstreamStage == null' >/dev/null \
  || fail "payments-preview does not take its versions from the registry: $(stage_json preview payments-preview | jq -c .spec.candidates)"
pass "alice let Pacto create preview ($out); the namespace is recorded as $PREVIEW_UID and payments-preview is a leaf on the registry"

section "STEP 8: payments earned one service-wide raise; carol approves it once"
for n in production preview; do
  kubectl -n "$n" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
# One verified promote earns it on each Stage. The promoter's update path
# leaves spec.autonomy and spec.gates alone; a 20s verify window keeps the run
# short.
for p in staging/payments-staging production/payments-production preview/payments-preview; do
  kubectl "${HAND[@]}" -n "${p%/*}" patch stage "${p#*/}" --type merge -p '{"spec":{"autonomy":{"proposeAfter":1},"gates":{"verify":{"window":"20s"}}}}' >/dev/null \
    || fail "the run could not set proposeAfter=1 on $p"
done
# open_op NS STAGE — the newest promote of STAGE to 1.5.0 still open.
open_op() {
  ops "$1" | jq -r --arg s "$2" --arg d "$P150" '[.items[] | select(.spec.stage == $s and .spec.params.to == $d
    and .spec.type == "delivery.pacto.trianalab.io/promote" and .status.phase != "Concluded")] | sort_by(.metadata.creationTimestamp) | last | .metadata.name // ""'
}
has_open_op() { [ -n "$(open_op "$1" "$2")" ]; }
# first_promote NS STAGE — carol approves the first promote of 1.5.0 on STAGE,
# which confirms its placement; the run drops spec.verify from the pointer, as
# STEP 5 explains, and the promote ships verified.
first_promote() {
  local ns="$1" st="$2" op
  eventually 150 has_open_op "$ns" "$st" || fail "no open promote of $st to 1.5.0 appeared in $ns"
  op="$(open_op "$ns" "$st")"
  eventually 60 held "$ns" "$op" || fail "$ns/$op was never held for a person: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
  approve carol team-payments "$ns" "$op"
  at_p150() { kubectl -n "$ns" get ocirepository "$st" -o json | jq -e --arg d "$P150" '.spec.suspend == false and .spec.ref.digest == $d' >/dev/null; }
  eventually 60 at_p150 || fail "the pointer of $ns/$st was not unsuspended at $P150"
  if kubectl -n "$ns" get ocirepository "$st" -o json | jq -e '.spec.verify != null' >/dev/null; then
    kubectl --as=kind-break-glass --as-group=pacto:break-glass --as-group=system:masters -n "$ns" patch ocirepository "$st" --type=json -p '[{"op": "remove", "path": "/spec/verify"}]' >/dev/null \
      || fail "the run could not drop spec.verify from the pointer of $ns/$st"
  fi
  DELIVERY_CONCLUDE_WAIT=100 wait_concluded "$ns" "$op" Succeeded/Verified
}
first_promote production payments-production
eventually 90 published_in preview payments-preview "$P150" || fail "payments 1.5.0 never reached status.published of payments-preview"
first_promote preview payments-preview
ramps() {
  kubectl get operations.delivery.pacto.trianalab.io -A -o json |
    jq -r '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/autonomy-ramp") | "\(.metadata.namespace)/\(.metadata.name)"] | join(" ")'
}
one_ramp() { [ "$(wc -w <<<"$(ramps)" | tr -d ' ')" = 1 ]; }
eventually 60 one_ramp || fail "the promoter did not raise exactly one autonomy-ramp: $(ramps)"
RAMP="$(ramps)"
RNS="${RAMP%/*}" RAMP="${RAMP#*/}"
# The anchor is payments' first Stage in ladder order: preview and staging
# both take the registry, and preview/payments-preview sorts first. preview
# is a confirmed leaf beside the platform map's ladder: it ends none, so the
# ramp lifts it.
[ "$RNS" = preview ] && [[ "$RAMP" == payments-preview-ramp-* ]] || fail "the ramp is not raised on preview/payments-preview: $RNS/$RAMP"
kubectl -n "$RNS" get operation "$RAMP" -o json | jq -e --arg c "system:serviceaccount:${DNS}:pacto-operator-delivery" \
  '.spec.params.stages == ["preview/payments-preview", "staging/payments-staging"] and .spec.actor.user == $c' >/dev/null \
  || fail "the ramp does not lift exactly preview and staging as the promoter: $(kubectl -n "$RNS" get operation "$RAMP" -o json | jq -c '{params: .spec.params, actor: .spec.actor}')"
eventually 60 held "$RNS" "$RAMP" || fail "$RNS/$RAMP was never held for a person: $(field "$RNS" "$RAMP" phase) $(field "$RNS" "$RAMP" reason)"
approve carol team-payments "$RNS" "$RAMP"
wait_concluded "$RNS" "$RAMP" Succeeded/Unverified
# The conclusion splits its sentence into the reason code and the message.
{ [ "$(field "$RNS" "$RAMP" reason)" = AutonomyRaised ] &&
  [ "$(field "$RNS" "$RAMP" message)" = "payments automatic on preview/payments-preview, staging/payments-staging; production keeps approval" ]; } \
  || fail "$RNS/$RAMP concluded with $(field "$RNS" "$RAMP" reason): $(field "$RNS" "$RAMP" message)"
asks() { kubectl -n "$1" get stage "$2" -o json | jq -e '.spec.approval.always == true' >/dev/null; }
! asks staging payments-staging || fail "payments-staging still asks a person for every promote"
! asks preview payments-preview || fail "payments-preview still asks a person for every promote"
asks production payments-production || fail "payments-production no longer asks a person for every promote"
always 10 one_ramp || fail "a second autonomy-ramp appeared: $(ramps)"
APPROVALS="$(kubectl -n "$RNS" get approvals -o json | jq --arg o "$RAMP" '[.items[] | select(.spec.operation == $o)] | length')"
[ "$APPROVALS" = 1 ] || fail "$RNS/$RAMP took $APPROVALS approvals, want 1"
pass "one autonomy-ramp ($RNS/$RAMP), one approval: staging and preview ship without a person, production keeps approval.always"

section "STEP 8b: day-2 on the hand-written orders Stage and a change without a plan"
# It runs while pr-412 waits to expire. Under profile platform the promoter
# patches the workload; under govern each write is refused with the command
# (TestDay2WorkloadErrors).
ON=orders-staging
kubectl -n "$ON" create rolebinding alice-edit --clusterrole=edit --user=alice --dry-run=client -o yaml | kubectl apply -f - >/dev/null
ALICE_KC="$(person_kubeconfig alice team-orders)"
# day2 NAME TYPE ARGS... — alice proposes a day-2 operation on orders.
day2() {
  local name="$1" typ="$2" out; shift 2
  out="$(KUBECONFIG="$ALICE_KC" "$PACTO" delivery propose -n "$ON" --delivery-namespace "$DNS" --stage orders --type "$typ" --name "$name" "$@" 2>&1)" \
    || fail "alice could not propose the $typ $name: $out"
}
unplanned() { kubectl -n "$ON" get stage orders -o json | jq -c '.status.unplannedChange // null'; }
[ "$(unplanned)" = null ] || fail "the orders Stage reports a change without a plan before anyone edited its workload: $(unplanned)"
cat > "$WORK/edit-replicas.sh" <<'SH'
#!/bin/sh
sed -i.bak 's/^  replicas: 1$/  replicas: 2/' "$1"
SH
chmod +x "$WORK/edit-replicas.sh"
KUBE_EDITOR="$WORK/edit-replicas.sh" kubectl -n "$ON" edit deploy orders >/dev/null || fail "kubectl edit of the orders Deployment failed"
reported() { unplanned | jq -e '.manager == "kubectl-edit" and .workload == "Deployment orders" and (.operation // "") != ""' >/dev/null; }
eventually 40 reported || fail "the kubectl edit of orders was not reported as a change without a plan: $(unplanned)"
UNPLANNED="$(unplanned | jq -r .operation)"
[ "$(kubectl -n "$ON" get operation "$UNPLANNED" -o jsonpath='{.spec.type}')" = delivery.pacto.trianalab.io/unplanned-change ] \
  || fail "$ON/$UNPLANNED is not an unplanned-change operation"
wait_concluded "$ON" "$UNPLANNED" Witnessed/Unverified
row_unplanned() {
  "$PACTO" delivery status --service orders -n "$ON" --delivery-namespace "$DNS" --output-format json 2>/dev/null |
    jq -e --arg o "$UNPLANNED" '.stages[0].unplannedChange.operation == $o' >/dev/null
}
eventually 20 row_unplanned || fail "pacto delivery status does not carry the change without a plan on the orders row"
pass "kubectl-edit's edit of Deployment orders reads as a change without a plan, recorded by the witnessed $UNPLANNED"

day2 orders-restart restart --reason "the kind run restarts" --idempotency-key orders-restart-1
wait_concluded "$ON" orders-restart Succeeded/Unverified
AT="$(kubectl -n "$ON" get operation orders-restart -o jsonpath='{.metadata.creationTimestamp}')"
restarted_at() { kubectl -n "$ON" get deploy orders -o jsonpath='{.spec.template.metadata.annotations.kubectl\.kubernetes\.io/restartedAt}'; }
[ "$(restarted_at)" = "$AT" ] || fail "the restart set restartedAt $(restarted_at), want the operation's creation time $AT"
day2 orders-restart-again restart --reason "a retry" --idempotency-key orders-restart-1
wait_concluded "$ON" orders-restart-again Succeeded/Unverified
[ "$(field "$ON" orders-restart-again reason)" = Idempotent ] || fail "the retry with the same idempotency key concluded $(field "$ON" orders-restart-again reason): $(field "$ON" orders-restart-again message)"
[ "$(restarted_at)" = "$AT" ] || fail "the idempotent retry restarted orders again: restartedAt $(restarted_at)"
pass "alice's restart set restartedAt $AT and the retry with its idempotency key did nothing"

replicas() { kubectl -n "$ON" get deploy orders -o jsonpath='{.spec.replicas}'; }
UNTIL="$(date -u -d "+90 seconds" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+90S +%Y-%m-%dT%H:%M:%SZ)"
day2 orders-scale scale-override --replicas 3 --expires-at "$UNTIL" --reason "the kind run scales"
wait_concluded "$ON" orders-scale Succeeded/Unverified
[ "$(replicas)" = 3 ] || fail "the scale-override left orders at $(replicas) replicas, want 3"
reverted() { [ "$(replicas)" = 2 ] && kubectl -n "$ON" get stage orders -o json | jq -e '.status.scaleOverride == null' >/dev/null; }
eventually 60 reverted || fail "the scale-override did not revert orders to the hand-edited 2 replicas after $UNTIL: $(replicas) $(kubectl -n "$ON" get stage orders -o json | jq -c .status.scaleOverride)"
same_unplanned() { [ "$(unplanned | jq -r .operation)" = "$UNPLANNED" ]; }
always 5 same_unplanned || fail "Pacto's own restart or scale reads as a change without a plan: $(unplanned)"
pass "alice's scale-override ran 3 replicas until $UNTIL and reverted to 2; Pacto's writes stay off the change-without-a-plan finding"

paused_reason() { kubectl -n "$ON" get stage orders -o jsonpath='{.status.pausedReason}'; }
day2 orders-pause pause --reason "the kind run pauses"
wait_concluded "$ON" orders-pause Succeeded/Unverified
[ "$(paused_reason)" = "orders-pause: the kind run pauses" ] || fail "the pause left pausedReason $(paused_reason)"
day2 orders-resume resume --reason "the kind run resumes"
wait_concluded "$ON" orders-resume Succeeded/Unverified
[ -z "$(paused_reason)" ] || fail "the resume left pausedReason $(paused_reason)"
pass "alice's pause stopped delivery on orders and her resume moved it again"

section "STEP 9: checkout's temporary environment pr-412 retires after it expires; the workload stays"
expired() { [ "$(date -u +%s)" -ge "$(date -u -d "$EXPIRES" +%s 2>/dev/null || date -u -j -f %Y-%m-%dT%H:%M:%SZ "$EXPIRES" +%s)" ]; }
until expired; do sleep 10; done
retired() { no_stage pr-412 checkout-pr-412 && [ -z "$(flux_of pr-412 checkout-pr-412)" ]; }
eventually 60 retired || fail "checkout-pr-412 did not retire a minute after $EXPIRES: $(stage_json pr-412 checkout-pr-412 | jq -c .metadata.annotations) $(flux_of pr-412 checkout-pr-412)"
kubectl -n pr-412 get deploy checkout >/dev/null 2>&1 || fail "retiring pr-412 deleted the checkout Deployment"
kubectl get ns pr-412 >/dev/null 2>&1 || fail "retiring pr-412 deleted the namespace"
# deleted NS/STAGE — how many EnvironmentDeleted Events name that Stage.
deleted() {
  kubectl get events -A --field-selector reason=EnvironmentDeleted -o json |
    jq --arg m "Stage $1 for " '[.items[] | select(.message | startswith($m)) | (.count // 1)] | add // 0'
}
retire_event() { [ "$(deleted pr-412/checkout-pr-412)" -ge 1 ]; }
eventually 20 retire_event || fail "retiring checkout-pr-412 emitted no EnvironmentDeleted"
[ "$(deleted pr-412/checkout-pr-412)" = 1 ] || fail "retiring checkout-pr-412 emitted $(deleted pr-412/checkout-pr-412) EnvironmentDeleted Events, want 1"
pass "checkout-pr-412 and its Flux objects retired after $EXPIRES plus 1m; the checkout Deployment and pr-412 stay; one EnvironmentDeleted"

section "STEP 10: a managed Stage deleted while the promoter is down gives one EnvironmentDeleted"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=0 >/dev/null
kubectl -n "$DNS" wait --for=delete pod -l app.kubernetes.io/component=delivery-promoter --timeout=120s >/dev/null 2>&1 || true
kubectl "${HAND[@]}" -n production delete stage payments-production --wait --timeout=60s >/dev/null || fail "kubectl could not delete payments-production"
kubectl -n "$DNS" scale deploy pacto-operator-delivery --replicas=1 >/dev/null
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter did not come back"
missed() { [ "$(deleted production/payments-production)" -ge 1 ]; }
eventually 40 missed || fail "the delete made while the promoter was down emitted no EnvironmentDeleted"
once() { [ "$(deleted production/payments-production)" = 1 ]; }
always 10 once || fail "the missed delete emitted $(deleted production/payments-production) EnvironmentDeleted Events, want 1"
eventually 40 has_stage production payments-production || fail "the promoter did not create payments-production again"
pass "the delete made while the promoter was down emitted exactly one EnvironmentDeleted, and payments-production is back"

section "STEP 11: helm uninstall releases every finalizer and keeps the namespaces"
HOOK=pacto-operator-delivery-uninstall
helm get values pacto -n "$NS" -o yaml > "$WORK/values.yaml" || fail "helm get values pacto failed"
helm uninstall pacto -n "$NS" --wait --timeout 300s >/dev/null || fail "helm uninstall pacto did not finish"
log="$(kubectl -n "$NS" logs "job/$HOOK" 2>&1)" || fail "the uninstall hook's log cannot be read: $log"
holding() { kubectl get operations.delivery.pacto.trianalab.io -A -o json | jq -r '[.items[] | select((.metadata.finalizers // []) | index("delivery.pacto.trianalab.io/record")) | "\(.metadata.namespace)/\(.metadata.name)"] | join(" ")'; }
[ -z "$(holding)" ] || fail "operations still hold the record finalizer after uninstall: $(holding); hook log: $log"
[ "$(kubectl get namespace preview -o jsonpath='{.metadata.uid}' 2>/dev/null)" = "$PREVIEW_UID" ] || fail "uninstall deleted the namespace preview Pacto created; hook log: $log"
kubectl -n staging get deploy payments >/dev/null 2>&1 || fail "uninstall deleted the payments Deployment in staging"
# hook_rbac — every hook object but the Job, which keeps its log readable.
hook_rbac() {
  kubectl -n "$NS" get serviceaccount "$HOOK" -o name 2>/dev/null || true
  kubectl get clusterrole "$HOOK" -o name 2>/dev/null || true
  kubectl get clusterrolebinding "$HOOK" -o name 2>/dev/null || true
  kubectl -n "$DNS" get role,rolebinding "$HOOK" -o name 2>/dev/null || true
}
[ -z "$(hook_rbac)" ] || fail "the uninstall hook left RBAC behind: $(hook_rbac)"
pass "helm uninstall released every record finalizer, kept preview and the payments workload and left no hook RBAC"

section "STEP 12: with delivery.uninstall.deleteNamespaces helm uninstall deletes only preview"
helm install pacto "$PACTO_CHART" -n "$NS" -f "$WORK/values.yaml" --set delivery.uninstall.deleteNamespaces=true --wait --timeout 300s >/dev/null \
  || fail "helm install pacto again with delivery.uninstall.deleteNamespaces did not roll out"
# A namespace a person made and labelled as Pacto's: a label never decides.
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: v1
kind: Namespace
metadata:
  name: handmade
  labels: {delivery.pacto.trianalab.io/managed-by: pacto}
  annotations: {delivery.pacto.trianalab.io/keep: "true"}
YAML
helm uninstall pacto -n "$NS" --wait --timeout 300s >/dev/null || fail "helm uninstall pacto with delivery.uninstall.deleteNamespaces did not finish"
log="$(kubectl -n "$NS" logs "job/$HOOK" 2>&1)" || fail "the uninstall hook's log cannot be read: $log"
grep -qF "uninstall: deleted namespace preview with every workload in it" <<<"$log" || fail "the hook log does not say it deleted preview: $log"
preview_going() { ! kubectl get namespace preview >/dev/null 2>&1 || [ -n "$(kubectl get namespace preview -o jsonpath='{.metadata.deletionTimestamp}')" ]; }
eventually 20 preview_going || fail "the namespace preview is not deleted: $(kubectl get namespace preview -o json | jq -c .metadata)"
for n in handmade staging production; do
  kubectl get namespace "$n" -o json 2>/dev/null | jq -e '.metadata.deletionTimestamp == null' >/dev/null || fail "uninstall deleted the namespace $n, which Pacto did not create"
done
[ -z "$(hook_rbac)" ] || fail "the uninstall hook left RBAC behind: $(hook_rbac)"
pass "helm uninstall deleted preview, recorded with its UID, and kept handmade (labelled managed-by=pacto), staging and production; no hook RBAC is left"

kill "$REG_PF_PID" 2>/dev/null || true
echo "DELIVERY ENVIRONMENTS PASS"
