#!/usr/bin/env bash
# Kind acceptance for the day-one journey (#543): what a first install asks of
# a person, held to the pactification budget of #452 decision 1 (as amended on
# 2026-11-17) by tests/acceptance/budgetcheck, the one place the rule lives.
#
# DAY_ONE_MODE=person (default) types what a person types: helm, the kubectl
# commands NOTES print, pacto ci init, pacto ci --publish as the CI job runs it
# and one approval. DAY_ONE_MODE=agent runs the same journey on its own cluster
# with every step a person would type made through the dashboard's /mcp by a
# ServiceAccount agent; the platform setup and the CI job stay identical.
#
# It proves against the cluster:
#   1. the images, the pacto binary and the budget checker build, and the
#      cluster starts with an apiserver audit log of every write;
#   2. staging, production, orders and finance exist (platform setup), and
#      three workloads run before Pacto, created by kubectl with no manager,
#      each image pinned by digest: payments in staging, orders in orders and
#      ledger in finance (orders has a namespace of its own: Pacto refuses to
#      place a service in a namespace that holds a workload of an unknown
#      owner);
#   3. helm install with no configuration value: the budget reads
#      observation values 0, delivery values 0, and no Pacto CR exists;
#   4. the NOTES sign-in works once the platform binds pacto-viewer to view in
#      each namespace (the one RBAC step a person takes);
#   5. within one fleet refresh (45s of wall clock) the dashboard lists
#      payments as an inferred service, and orders and ledger with it, every
#      answer carrying asOf and completeness;
#   6. registry is the one delivery value: the budget reads delivery values 1
#      (registry), no promoter runs (delivery stays opt-in) and the
#      installation advertises exactly its three push prefixes;
#   7. the repository holds a 2-line pacto.yaml and the 5-line caller pacto ci
#      init writes, both within budget;
#   8. pacto ci --publish publishes payments 1.0.0 with a derived publish
#      section, the image taken from the running workload, and the publish
#      job's keyless signature covers the bundle and the deploy artifact;
#   9. payments reads declared at 1.0.0, linked by its running image digest,
#      with no inferred row left and still no Pacto CR;
#  10. delivery turns on with the opt-in (profile idp, idp.flux.install): the
#      budget reads delivery values 1 (registry) and the opt-in, with no
#      recorder key;
#  11. carol, of team-payments, may approve in staging and production;
#  12. the installation ladder gives payments a Stage in staging on suspended
#      Flux objects; carol approves its first promote once, which confirms the
#      placement, and payments 1.0.0 ships Succeeded/Verified while orders
#      stays inferred with no Stage, Operation or Flux object;
#  13. the promote into production is held with the readiness verdict
#      Unknown (READINESS_UNKNOWN, GATE_UNVERIFIED) and never Pass, and no
#      Stage reads DeliveryPaused;
#  14. every cluster-side registry write sits under the push prefixes the
#      installation advertises, which equal the chart's;
#  15. still no Pacto CR, every Stage and Flux object is the promoter's, and
#      the one harness write to a Flux object is the break-glass drop of
#      spec.verify in step 12.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-day-one}"
NS=pacto-system
MODE="${DAY_ONE_MODE:-person}"
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5671
LOCAL_DASH_PORT=5673
SOURCE=https://github.com/acme/shop
CI_SUBJECT="$SOURCE/.github/workflows/pacto.yml@refs/heads/main"
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
CONTROLLERS=(source-controller kustomize-controller helm-controller)
DETECTED=pacto-operator-detected
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"

[ "$MODE" = person ] || fail "DAY_ONE_MODE=$MODE: only the person run exists so far"

REG_PF_PID=
DASH_PF_PID=
dump_day_one() {
  echo "--- registry log ---"
  kubectl -n "$NS" logs deploy/pacto-registry --tail=200 || true
  echo "--- detected ConfigMap ---"
  kubectl -n "$NS" get configmap "$DETECTED" -o yaml || true
  echo "--- helm get values ---"
  helm get values pacto -n "$NS" -o json || true
  echo "--- placements ---"
  kubectl -n pacto-delivery get configmap pacto-delivery-placements -o jsonpath='{.data.rows\.json}' || true
  echo "--- stages, operations and flux objects ---"
  kubectl get stages,operations,ocirepositories,kustomizations -A -o yaml 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_day_one; }; kill $REG_PF_PID $DASH_PF_PID 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl git docker; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
WORK="$(mktemp -d)"
LOCAL_REG="127.0.0.1:${LOCAL_REG_PORT}"
DASH="http://127.0.0.1:${LOCAL_DASH_PORT}"

# The control plane writes every write it serves to the audit log the agent run
# reads (fixtures/day-one/audit-policy.yaml); containerd reads per-registry
# hosts.toml, so the nodes pull the workload images from the in-cluster
# registry (node_pulls_from_registry).
AUDIT_DIR="$WORK/audit"
mkdir -p "$AUDIT_DIR"
cp "$HERE/fixtures/day-one/audit-policy.yaml" "$AUDIT_DIR/audit-policy.yaml"
KIND_CFG="$WORK/kind.yaml"
cat > "$KIND_CFG" <<YAML
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
containerdConfigPatches:
- |-
  [plugins."io.containerd.grpc.v1.cri".registry]
    config_path = "/etc/containerd/certs.d"
nodes:
- role: control-plane
  extraMounts:
  - {hostPath: $AUDIT_DIR, containerPath: /etc/kubernetes/pacto-audit, readOnly: true}
  kubeadmConfigPatches:
  - |
    kind: ClusterConfiguration
    apiServer:
      extraArgs:
        audit-policy-file: /etc/kubernetes/pacto-audit/audit-policy.yaml
        audit-log-path: /var/log/kubernetes/audit/audit.log
      extraVolumes:
      - {name: pacto-audit, hostPath: /etc/kubernetes/pacto-audit, mountPath: /etc/kubernetes/pacto-audit, readOnly: true, pathType: Directory}
      - {name: audit-log, hostPath: /var/log/kubernetes/audit, mountPath: /var/log/kubernetes/audit, pathType: DirectoryOrCreate}
YAML

section "STEP 1: create the cluster and build the images, pacto, the budget checker and the keyless signer"
cluster_start_bg "$KIND_CFG"
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
FLUX_IMAGES=()
for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
BUDGET="$WORK/budgetcheck"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && go build -o "$BUDGET" ./tests/acceptance/budgetcheck && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) \
  || fail "building the budget checker or the keyless signer failed"
ensure_cluster "$KIND_CFG"
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${FLUX_IMAGES[@]}"
pass "the cluster runs with an audit log of every write, and the images are on its node"

# budget CHECK [ARGS...] — run one budgetcheck subcommand and PASS or FAIL with
# its verdict line.
budget() {
  local out
  if out="$("$BUDGET" "$@")"; then pass "$out"; else fail "$out"; fi
}
# values_budget — the chart values a person set, through budgetcheck values.
values_budget() { helm get values pacto -n "$NS" -o json | budget values; }
no_pacto_cr() { [ -z "$(kubectl get pactos -A -o name)" ] || fail "a Pacto CR exists: $(kubectl get pactos -A -o name)"; }

section "STEP 2: namespaces, the registry and the workloads that already run"
for n in "$NS" staging production orders finance; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
pass "platform setup: namespaces $NS, staging, production, orders and finance"
install_registry
node_pulls_from_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
# push_image NAME — a single-platform image distinct per workload, built FROM
# the pinned pause image and copied to acme/NAME-image through the forward;
# prints its digest. The image goes through an OCI layout and oras, since a
# Docker Desktop daemon cannot reach the host's loopback forward.
push_image() {
  local dir digest
  dir="$(mktemp -d)"
  printf 'FROM %s\nLABEL io.trianalab.pacto.e2e.workload=%s\n' "${PAUSE_IMG%@*}" "$1" > "$dir/Dockerfile"
  docker buildx build -q --provenance=false -o type=oci,dest=- "$dir" 2>"$dir/build.log" | tar -x -C "$dir" \
    || { cat "$dir/build.log" >&2; fail "could not build the $1 image"; }
  digest="$(jq -r '.manifests[0].digest' "$dir/index.json")"
  oras cp --from-oci-layout --to-plain-http "$dir@$digest" "$LOCAL_REG/acme/$1-image:e2e" >/dev/null \
    || fail "could not push the $1 image"
  echo "$digest"
}
# deployment NAME IMAGE — the manifest of a Deployment with no manager and
# no namespace: the repository's copy is promoted from staging to production,
# and the manifest inspector refuses an object pinned to another namespace.
deployment() {
  cat <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1}}
    spec:
      containers: [{name: app, image: "$2"}]
YAML
}
REPO="$WORK/shop"
mkdir -p "$REPO/payments/deploy"
PAY_DIGEST="$(push_image payments)"
PAY_IMAGE="$REG_HOST/acme/payments-image@$PAY_DIGEST"
deployment payments "$PAY_IMAGE" > "$REPO/payments/deploy/deployment.yaml"
kubectl -n staging apply -f "$REPO/payments/deploy/deployment.yaml" >/dev/null
deployment orders "$REG_HOST/acme/orders-image@$(push_image orders)" | kubectl -n orders apply -f - >/dev/null
deployment ledger "$REG_HOST/acme/ledger-image@$(push_image ledger)" | kubectl -n finance apply -f - >/dev/null
for w in staging/payments orders/orders finance/ledger; do
  kubectl -n "${w%/*}" rollout status "deployment/${w#*/}" --timeout=180s >/dev/null || fail "the workload $w never became ready"
done
pass "payments runs in staging, orders in orders and ledger in finance, created by kubectl, each image pinned by digest"

section "STEP 3: helm install with no configuration value"
# Harness keys only (budgetcheck harnessKeys): the images this run built, the
# fixed object names and the plain-HTTP registry.
helm install pacto "$PACTO_CHART" -n "$NS" --create-namespace \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set "insecureRegistries[0]=$REG_HOST" \
  --wait --timeout 300s >/dev/null || fail "helm install pacto did not roll out"
NOTES="$(helm get notes pacto -n "$NS")"
values_budget
no_pacto_cr
pass "pacto runs with no configuration value and no Pacto CR exists"

section "STEP 4: sign in the way NOTES say"
mint="$(grep -oE "kubectl -n $NS create token pacto-viewer --audience pacto-dashboard --duration 10m" <<<"$NOTES" | head -n 1)"
[ -n "$mint" ] || { echo "$NOTES" >&2; fail "NOTES print no create-token command for pacto-viewer with the pacto-dashboard audience"; }
# pacto-viewer reads Pactos only (templates/dashboard-signin.yaml); seeing an
# inferred workload takes list on the workload kind in its namespace
# (internal/authn/viewer.go), which view grants.
for n in staging production orders finance; do
  kubectl -n "$n" create rolebinding pacto-viewer-view --clusterrole=view --serviceaccount="$NS:pacto-viewer" --dry-run=client -o yaml \
    | kubectl apply -f - >/dev/null
done
pass "platform setup: pacto-viewer bound to view in staging, production, orders and finance; one RoleBinding per namespace is the RBAC step a person takes"
read -ra mint_cmd <<<"$mint" # the NOTES command, word for word
# sign_in — forward the dashboard and sign in with the token the NOTES command
# mints, as the NOTES link does. A helm upgrade replaces the dashboard Pod and
# ends its forward, so each upgrade signs in again.
sign_in() {
  kill "$DASH_PF_PID" 2>/dev/null || true
  wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard never rolled out"
  DASH_PF_PID="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
  SESSION="$(dash_token_login "$LOCAL_DASH_PORT" "$("${mint_cmd[@]}")" link)"
  [[ -n "$SESSION" && "$SESSION" != *" "* ]] || fail "the NOTES link did not sign in: $SESSION"
}
sign_in
T0=$SECONDS
pass "signed in with the token NOTES mint for pacto-viewer"

# services — GET /api/fleet/services as the signed-in viewer; fails on an
# answer with no asOf or completeness, which no reader may take as complete.
services() {
  local out
  out="$(curl -fsS --max-time 10 -H "Cookie: __Host-pacto-session=$SESSION" "$DASH/api/fleet/services?limit=100")" || return 1
  jq -e '.meta.asOf and .meta.completeness' >/dev/null <<<"$out" || { echo "  the fleet answer carries no asOf or completeness: $out" >&2; return 1; }
  echo "$out"
}
# service NAME — the service row named NAME; a workload no contract describes
# is named k8s:<namespace>/<Kind>/<name> (internal/fleetsrc/workloads.go).
service() { services | jq -c --arg n "$1" '[.services[] | select(.name == $n)][0] // empty'; }
inferred() { [ "$(service "k8s:$1/Deployment/$2" | jq -r '.declaration // empty')" = inferred ]; }

section "STEP 5: payments is inferred within one fleet refresh"
eventually 15 inferred staging payments || fail "payments never read inferred in /api/fleet/services: $(services)"
ELAPSED=$((SECONDS - T0))
# One fleetRefreshInterval (30s, internal/cli/dashboard.go) plus 15s for the
# first build.
[ "$ELAPSED" -le 45 ] || fail "payments read inferred after ${ELAPSED}s, more than one fleet refresh (45s)"
for w in orders/orders finance/ledger; do
  eventually 15 inferred "${w%/*}" "${w#*/}" || fail "$w never read inferred: $(services)"
done
FLEET="$(services)" || fail "the fleet answer carries no asOf or completeness"
no_pacto_cr
pass "payments inferred after ${ELAPSED}s (at most 45), orders and ledger too, asOf $(jq -r .meta.asOf <<<"$FLEET") completeness $(jq -r .meta.completeness <<<"$FLEET")"

section "STEP 6: registry is the one delivery value, and no promoter runs"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set registry="$REG_HOST/acme" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade pacto with registry did not roll out"
# The operator, not helm, rolls the dashboard out with the registry
# (integrations/kubernetes/internal/dashboard/apply.go), after helm's wait.
dash_has_registry() {
  kubectl -n "$NS" get deploy pacto-dashboard -o json \
    | jq -e --arg r "$REG_HOST/acme" 'any(.spec.template.spec.containers[0].env[]?; .name == "PACTO_DASHBOARD_REGISTRY" and .value == $r)' >/dev/null
}
eventually 40 dash_has_registry || fail "the operator never gave the dashboard the registry"
sign_in
values_budget
# Delivery is opt-in (#452 amended decision 2): the promoter carries the
# delivery-promoter component label (templates/delivery/deployment.yaml).
[ -z "$(kubectl get deploy -A -l app.kubernetes.io/component=delivery-promoter -o name)" ] \
  || fail "a promoter runs with registry alone: $(kubectl get deploy -A -l app.kubernetes.io/component=delivery-promoter -o name)"
[ -z "$(kubectl -n pacto-delivery get pods -o name 2>/dev/null)" ] || fail "pacto-delivery holds a Pod with registry alone"
pass "no promoter runs with registry alone"
pushes() { kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null | jq -c '[.installation.pushes[]?] | sort'; }
WANT_PUSHES="$(jq -nc --arg r "$REG_HOST/acme" '[$r + "/pacto-index", $r + "/pacto-inferred", $r + "/pacto-targets"]')"
advertised() { [ "$(pushes)" = "$WANT_PUSHES" ]; }
eventually 60 advertised || fail "the installation advertises $(pushes), want $WANT_PUSHES"
CLUSTER_ID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"
pushed() { curl -fsS --max-time 5 "http://$LOCAL_REG/v2/acme/pacto-targets/tags/list" | jq -e --arg t "cluster-$CLUSTER_ID" '.tags | index($t)' >/dev/null 2>&1; }
eventually 60 pushed || fail "the operator never pushed acme/pacto-targets:cluster-$CLUSTER_ID"
pass "the installation advertises the pushes $WANT_PUSHES and pushed its target snapshot"

section "STEP 7: the repository: a 2-line pacto.yaml and the caller pacto ci init writes"
git -C "$REPO" init -q
# DetectPlatform needs .github or .gitlab-ci.yml (internal/ci/caller.go).
mkdir -p "$REPO/.github"
# Publishing needs a declared name: a name inferred from the folder is refused
# with PUBLISH_NEEDS_SERVICE_NAME (pkg/publish). Delivery needs the owning
# team: the installation ladder refuses a namespace whose workload has no
# known owner (pkg/delivery placementRefusal), and the owner is the team whose
# approval counts. Both fit the two lines in flow style.
printf 'service:\n  {name: payments, owner: {team: team-payments}}\n' > "$REPO/payments/pacto.yaml"
"$PACTO" ci init "$REPO" >/dev/null || fail "pacto ci init failed"
cmp -s "$REPO/.github/workflows/pacto.yml" "$_PACTO_ROOT/examples/ci/github/pacto.yml" \
  || fail "the caller pacto ci init wrote differs from examples/ci/github/pacto.yml"
budget contract "$REPO/payments/pacto.yaml"
budget caller "$REPO/.github/workflows/pacto.yml"
git -C "$REPO" add -A
git -C "$REPO" -c user.email=ci@e.com -c user.name=ci commit -qm "payments"

section "STEP 8: pacto ci --publish publishes payments as the CI job does"
# reg CMD... — CMD with the forwarded port as a plain-HTTP proxy, so it reaches
# the registry AS $REG_HOST, the host the cluster reads, and outside any CI
# context (delivery-environments.sh does the same).
reg() {
  env -u GITHUB_ACTIONS -u GITHUB_BASE_REF -u GITHUB_STEP_SUMMARY -u GITHUB_REPOSITORY_OWNER -u ACTIONS_ID_TOKEN_REQUEST_URL \
    -u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u GITLAB_CI -u CI_MERGE_REQUEST_DIFF_BASE_SHA -u CI_PROJECT_URL -u SIGSTORE_ID_TOKEN \
    HTTP_PROXY="http://$LOCAL_REG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" COSIGN_PASSWORD="" "$@"
}
PLAN="$(cd "$REPO" && reg "$PACTO" ci --registry "$REG_HOST/acme" --output-format json 2>/dev/null)" || true
echo "$PLAN" > "$WORK/plan.json"
# Outside GitHub Actions there is no OIDC token, and deriving the first
# version needs the publisher identity; the action then signs with the
# repository's sign-key secret (pacto-actions ci.yml), as this rerun does.
SIGNED_BY="keyless (OIDC)"
if ! PUBLISHED="$(cd "$REPO" && reg "$PACTO" ci --publish --registry "$REG_HOST/acme" 2>&1)"; then
  grep -q 'no OIDC token' <<<"$PUBLISHED" || { echo "$PLAN" >&2; echo "$PUBLISHED" >&2; fail "pacto ci --publish failed"; }
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null || fail "openssl could not make the sign key"
  PUBLISHED="$(cd "$REPO" && reg "$PACTO" ci --publish --registry "$REG_HOST/acme" --sign-key "$WORK/sign.pem" --no-transparency-log 2>&1)" \
    || { echo "$PUBLISHED" >&2; fail "pacto ci --publish --sign-key failed"; }
  SIGNED_BY="a throwaway --sign-key with --no-transparency-log, since no OIDC token exists outside CI"
fi
digest() { oras resolve --plain-http "$LOCAL_REG/acme/$1" 2>/dev/null || true; }
BUNDLE="$(digest payments:1.0.0)"
DEPLOY="$(digest deploy/payments:1.0.0)"
[ -n "$BUNDLE" ] && [ -n "$DEPLOY" ] || { echo "$PUBLISHED" >&2; fail "pacto ci --publish left no bundle acme/payments:1.0.0 or deploy artifact acme/deploy/payments:1.0.0"; }
TAGS="$(oras repo tags --plain-http "$LOCAL_REG/acme/pacto-index" 2>/dev/null | tr '\n' ' ' || true)"
{ [ "$(wc -w <<<"$TAGS" | tr -d ' ')" = 1 ] && grep -q -- '-1\.0\.0' <<<"$TAGS"; } \
  || fail "the organization index $REG_HOST/acme/pacto-index does not hold one entry for payments 1.0.0: $TAGS"
KEYDIR="$WORK/keys"
mkdir -p "$KEYDIR"
"$SIGN_BIN" -root "$KEYDIR/trusted_root.json" -registry "$LOCAL_REG" -subject "$CI_SUBJECT" -repository "$SOURCE" \
  "acme/payments@$BUNDLE" "acme/deploy/payments@$DEPLOY" || fail "signing payments 1.0.0 failed"
pass "pacto ci --publish published and indexed payments 1.0.0 with a derived publish section, signed with $SIGNED_BY; bundle and deploy artifact carry the keyless signature of $CI_SUBJECT"

section "STEP 9: payments is declared at 1.0.0, linked by its running image digest"
linked() { kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.linked\.json}' 2>/dev/null; }
linked_by_digest() {
  linked | jq -e '[.targets[]? | select(.metadata.namespace == "staging" and .metadata.name == "Deployment/payments"
    and .metadata.labels["pacto.trianalab.io/linked-by"] == "image-digest")] | length == 1' >/dev/null 2>&1
}
eventually 90 linked_by_digest || fail "linked.json never held staging Deployment/payments linked by image-digest: $(linked)"
# detail KEY — GET /api/fleet/service for KEY, with its asOf and completeness.
detail() {
  local out
  out="$(curl -fsS --max-time 10 -G -H "Cookie: __Host-pacto-session=$SESSION" --data-urlencode "key=$1" "$DASH/api/fleet/service")" || return 1
  jq -e '.meta.asOf and .meta.completeness' >/dev/null <<<"$out" || { echo "  the service answer carries no asOf or completeness: $out" >&2; return 1; }
  echo "$out"
}
declared() {
  [ "$(service payments | jq -r '.declaration // empty')" = declared ] || return 1
  # No inferred row is left for the workload.
  [ -z "$(service k8s:staging/Deployment/payments)" ] || return 1
  detail payments | jq -e 'any(.revisions[]; .version == "1.0.0")
    and any(.targets[]; .name == "Deployment/payments" and .link.signal == "image-digest")' >/dev/null
}
eventually 90 declared || fail "payments never read declared at 1.0.0 with an image-digest link and no inferred row left: $(services) $(detail payments)"
no_pacto_cr
pass "payments declared at 1.0.0, linked by image digest, no inferred row left and no Pacto CR"

section "STEP 10: delivery on with the opt-in: profile idp and its Flux"
# No recorder key: with delivery.recorder.enabled unset, profile idp and no
# signing method, the recorder stays off (values.yaml), and the publisher rule
# derived from delivery.publishers.registry needs none. The rest are harness
# keys (budgetcheck harnessKeys): the images, the plain-HTTP registry, the
# private Sigstore root and time.
DNS=pacto-delivery
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set profile=idp --set idp.flux.install=true \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --wait --timeout 300s >/dev/null || fail "helm upgrade pacto with profile idp and its Flux did not roll out"
OPTIN="$(helm get values pacto -n "$NS" -o json | "$BUDGET" values)" || fail "$OPTIN"
[ "$OPTIN" = "budget: observation values 0, delivery values 1 (registry), opt-in profile=idp idp.flux.install=true" ] \
  || fail "the opt-in reads another budget: $OPTIN"
pass "$OPTIN"
dl_args="$(kubectl -n "$DNS" get deploy pacto-operator-delivery -o json | jq -c '[.spec.template.spec.containers[].args[]?]')"
jq -e 'index("--publishers-registry=ghcr.io/acme")' <<<"$dl_args" >/dev/null \
  || fail "the promoter does not judge publishers against the rule derived from ghcr.io/acme: $dl_args"
[ -z "$(kubectl -n "$DNS" get deploy -l app.kubernetes.io/component=delivery-recorder -o name 2>/dev/null)" ] \
  || fail "a recorder runs with no signing method"
sign_in
pass "the promoter runs with --publishers-registry=ghcr.io/acme and no recorder"

section "STEP 11: people: carol, of team-payments, approves in staging and production"
# Written out, not `kubectl create clusterrole`, as delivery-idp-flux.sh does.
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: delivery-planner}
rules:
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: [list]}
- {apiGroups: [kustomize.toolkit.fluxcd.io], resources: [kustomizations], verbs: [list]}
- {apiGroups: [helm.toolkit.fluxcd.io], resources: [helmreleases], verbs: [list]}
YAML
kubectl create clusterrolebinding delivery-planner --clusterrole=delivery-planner --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
for n in staging production; do
  kubectl -n "$n" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n staging --as=carol)" = yes ]; }
eventually 60 may_approve || fail "edit does not let carol create an Approval: the chart's -edit role was not aggregated"
person_init
pass "platform setup: carol has edit in staging and production, which lets her approve"

section "STEP 12: payments-staging, one approval by carol, payments delivered"
placements() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.rows\.json}' 2>/dev/null || echo '[]'; }
stage_json() { kubectl -n "$1" get stage "$2" -o json 2>/dev/null; }
has_stage() { stage_json "$1" "$2" >/dev/null; }
eventually 120 has_stage staging payments-staging || fail "no Stage staging/payments-staging appeared: $(placements)"
stage_json staging payments-staging | jq -e '.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto"
  and .metadata.labels["delivery.pacto.trianalab.io/service"] == "payments"' >/dev/null \
  || fail "payments-staging does not carry the promoter's labels: $(stage_json staging payments-staging | jq -c .metadata.labels)"
for k in ocirepository kustomization; do
  kubectl -n staging get "$k" payments-staging -o json | jq -e '.spec.suspend == true' >/dev/null \
    || fail "the $k staging/payments-staging is not suspended before an approval"
done
eventually 90 published_in staging payments-staging "$DEPLOY" || fail "payments 1.0.0 never reached status.published of payments-staging"
OP="$(wait_op staging payments-staging "$DEPLOY")"
eventually 60 held staging "$OP" || fail "staging/$OP was never held for a person: $(field staging "$OP" phase) $(field staging "$OP" reason)"
approve carol team-payments staging "$OP"
echo "  carol approved staging/$OP, the one approval a person gives in this run"
confirmed() { [ "$(kubectl -n staging get stage payments-staging -o jsonpath='{.metadata.annotations.delivery\.pacto\.trianalab\.io/placement-confirmed-by}')" = carol ]; }
eventually 60 confirmed || fail "payments-staging's placement was not confirmed by carol: $(stage_json staging payments-staging | jq -c .metadata.annotations)"
echo "  payments-staging carries placement-confirmed-by=carol"
unsuspended() {
  kubectl -n staging get ocirepository payments-staging -o json | jq -e --arg d "$DEPLOY" '.spec.suspend == false and .spec.ref.digest == $d' >/dev/null &&
    kubectl -n staging get kustomization payments-staging -o json | jq -e '.spec.suspend == false' >/dev/null
}
eventually 30 unsuspended || fail "the Flux objects of payments-staging were not unsuspended at $DEPLOY"
# The pointer pins the CI identity, but Flux cannot check it here: with a
# custom trusted root source-controller wants a Rekor log in it, and the
# private Sigstore keylesssign runs has only a timestamp authority. The run
# drops spec.verify after reading it, so Flux applies what the promote pinned;
# the promoter checked the same signature against this root before it placed
# payments. The drop is break-glass: the admin keeps its own groups for RBAC
# and adds pacto:break-glass, the group the pointer policy reads. It is the
# one harness write to a Flux object in this run.
kubectl -n staging get ocirepository payments-staging -o json | jq -e --arg s "$CI_SUBJECT" \
  '.spec.verify.provider == "cosign" and (.spec.verify.matchOIDCIdentity[0].subject | gsub("\\\\"; "")) == "^\($s)$"' >/dev/null \
  || fail "the pointer of payments-staging does not pin $CI_SUBJECT: $(kubectl -n staging get ocirepository payments-staging -o jsonpath='{.spec.verify}')"
echo "  the pointer of payments-staging pins $CI_SUBJECT with cosign"
WHOAMI="$(kubectl auth whoami -o json)"
ADMIN_USER="$(jq -r .status.userInfo.username <<<"$WHOAMI")"
ADMIN_GROUP_FLAGS=()
while IFS= read -r g; do ADMIN_GROUP_FLAGS+=(--as-group "$g"); done < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$WHOAMI")
kubectl --as "$ADMIN_USER" --as-group pacto:break-glass "${ADMIN_GROUP_FLAGS[@]}" -n staging patch ocirepository payments-staging \
  --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null || fail "the break-glass drop of spec.verify from payments-staging failed"
echo "  break-glass: $ADMIN_USER with pacto:break-glass dropped spec.verify from the pointer of payments-staging"
DELIVERY_CONCLUDE_WAIT=100 wait_concluded staging "$OP" Succeeded/Verified
kubectl -n staging get operation "$OP" -o json | jq -e '[.status.approvals[]?.by] | index("carol") != null' >/dev/null \
  || fail "the approvals of staging/$OP do not name carol: $(kubectl -n staging get operation "$OP" -o jsonpath='{.status.approvals}')"
runs staging payments-staging "$DEPLOY" || fail "the pointer of payments-staging is $(pointer staging payments-staging), want $DEPLOY"
runs_pinned() {
  kubectl -n staging rollout status deploy/payments --timeout=5s >/dev/null 2>&1 &&
    [ "$(kubectl -n staging get deploy payments -o jsonpath='{.spec.template.spec.containers[0].image}')" = "$PAY_IMAGE" ]
}
eventually 30 runs_pinned || fail "payments does not run $PAY_IMAGE in staging"
# The CLI reads the version from the deploy artifact, so it reaches the
# registry as the cluster does.
STATUS="$(KUBECONFIG="$(person_kubeconfig carol team-payments)" reg "$PACTO" delivery status --service payments -n staging --output-format json)" \
  || fail "pacto delivery status failed as carol: $STATUS"
jq -e --arg d "$DEPLOY" '.completeness and any(.stages[]; .stage == "payments-staging" and .version == "1.0.0" and .verified and .pointer == $d)' \
  <<<"$STATUS" >/dev/null || fail "pacto delivery status does not read payments-staging at 1.0.0 verified: $STATUS"
# Inferred never clears a gate (Decision 16): orders stays inferred and
# nothing delivers it.
inferred orders orders || fail "orders no longer reads inferred: $(services)"
ORDERS_REFS="$(kubectl get stages.delivery.pacto.trianalab.io,operations.delivery.pacto.trianalab.io,ocirepositories.source.toolkit.fluxcd.io,kustomizations.kustomize.toolkit.fluxcd.io -A -o json \
  | jq -c '[.items[] | select((.metadata.name | test("orders")) or ((.spec // {}) | tostring | test("orders")) or ((.status // {}) | tostring | test("orders-image"))) | "\(.kind) \(.metadata.namespace)/\(.metadata.name)"]')"
[ "$ORDERS_REFS" = "[]" ] || fail "an object names orders, which nobody published: $ORDERS_REFS"
pass "carol's one approval confirmed the placement; payments 1.0.0 runs in staging Succeeded/Verified at $DEPLOY; orders stays inferred with no Stage, Operation or Flux object"

section "STEP 13: production waits for a person, with readiness unknown"
eventually 120 has_stage production payments-production || fail "no Stage production/payments-production appeared: $(placements)"
OP_PROD="$(DELIVERY_OP_WAIT=120 wait_op production payments-production "$DEPLOY")"
eventually 60 held production "$OP_PROD" || fail "production/$OP_PROD was never held for a person: $(field production "$OP_PROD" phase) $(field production "$OP_PROD" reason)"
# Unknown never passes: every pacto.readiness verdict on the held promote is
# Unknown with READINESS_UNKNOWN and GATE_UNVERIFIED, and none reads Pass.
READINESS="$(kubectl -n production get operation "$OP_PROD" -o json | jq -c '[.. | objects | select(.gate? == "pacto.readiness")]')"
jq -e 'length > 0 and all(.[]; .result == "Unknown" and .citation.code == "READINESS_UNKNOWN" and .citation.status == "GATE_UNVERIFIED")
  and (any(.[]; .result == "Pass") | not)' <<<"$READINESS" >/dev/null \
  || fail "the held production promote does not carry the readiness verdict Unknown (READINESS_UNKNOWN, GATE_UNVERIFIED): $READINESS"
[ -z "$(pointer production payments-production)" ] || fail "payments-production runs $(pointer production payments-production) before a person approved"
STAGES="$(kubectl get stages.delivery.pacto.trianalab.io -A -o json)"
jq -e '(.items | length) > 0 and ([.items[].status.conditions[]? | select(.type == "DeliveryPaused" and .status == "True")] | length == 0)' \
  <<<"$STAGES" >/dev/null || fail "a Stage reads DeliveryPaused=True: $(jq -c '[.items[] | {n: .metadata.name, c: .status.conditions}]' <<<"$STAGES")"
pass "production/$OP_PROD is held with readiness $(jq -r '.[0].result + " (" + .[0].citation.code + ", " + .[0].citation.status + ")"' <<<"$READINESS"), payments-production runs nothing and no Stage reads DeliveryPaused=True"

section "STEP 14: every cluster-side registry write sits under the advertised prefixes"
kubectl -n "$NS" logs deploy/pacto-registry > "$WORK/registry.log" || fail "could not read the registry's request log"
PUSHES="$(pushes)"
# The chart's prefixes for the final values: the operator's
# --registry-push-prefix arguments in the release manifest (_helpers.tpl).
CHART_PUSHES="$(helm get manifest pacto -n "$NS" | grep -oE -- '--registry-push-prefix=[^"[:space:]]+' | sed 's/^--registry-push-prefix=//' \
  | sort -u | jq -Rsc 'split("\n") | map(select(. != ""))')"
[ "$PUSHES" = "$CHART_PUSHES" ] || fail "the installation advertises $PUSHES, the chart renders $CHART_PUSHES"
# With the recorder off no streams repository joins them.
[ "$PUSHES" = "$WANT_PUSHES" ] || fail "the final pushes $PUSHES are not $WANT_PUSHES"
CHECK="$("$BUDGET" pushes --host "$REG_HOST" --prefixes "$PUSHES" < "$WORK/registry.log")" || { echo "$CHECK" >&2; fail "$(grep -m1 '^push outside prefixes' <<<"$CHECK" || echo "$CHECK")"; }
echo "  ${CHECK//$'\n'/$'\n'  }"
CHECKED="$(sed -n 's/^checked \([0-9]*\) cluster-side writes$/\1/p' <<<"$CHECK")"
[ "${CHECKED:-0}" -gt 0 ] || fail "budgetcheck checked no cluster-side write: the operator's target snapshot alone is one"
while read -r ref; do
  [ -n "$ref" ] || continue
  oras manifest fetch --plain-http "$LOCAL_REG/$ref" 2>/dev/null | jq -e '.subject.digest' >/dev/null \
    || fail "push outside prefixes: ${ref%@*} (referrer without subject ${ref#*@})"
  echo "  referrer $ref names a subject"
done < <(sed -n 's/^referrer? //p' <<<"$CHECK")
# The runner's writes through the forward: the workload images, what pacto ci
# --publish published and indexed and the signatures on them.
LOOPBACK="$(sed -n 's/^loopback //p' <<<"$CHECK" | tr '\n' ' ' | sed 's/ $//')"
WANT_LOOPBACK="acme/deploy/payments acme/ledger-image acme/orders-image acme/pacto-index acme/payments acme/payments-image"
[ "$LOOPBACK" = "$WANT_LOOPBACK" ] || fail "the runner wrote to $LOOPBACK, want only the harness's own $WANT_LOOPBACK"
pass "$CHECKED cluster-side writes sit under $PUSHES (the chart's), every referrer outside them names a subject, and the runner wrote only $LOOPBACK"

section "STEP 15: no Pacto CR, every Stage and Flux object is the promoter's"
no_pacto_cr
UNMANAGED="$(kubectl get stages.delivery.pacto.trianalab.io,ocirepositories.source.toolkit.fluxcd.io,kustomizations.kustomize.toolkit.fluxcd.io -A -o json \
  | jq -c '[.items[] | select(.metadata.labels["delivery.pacto.trianalab.io/managed-by"] != "pacto") | "\(.kind) \(.metadata.namespace)/\(.metadata.name)"]')"
[ "$UNMANAGED" = "[]" ] || fail "objects the promoter did not create: $UNMANAGED"
pass "no Pacto CR; every Stage, OCIRepository and Kustomization carries delivery.pacto.trianalab.io/managed-by=pacto; the one harness write to a Flux object was the break-glass drop of spec.verify"
