#!/usr/bin/env bash
# Kind acceptance for a platform map with two ladders (#632, 511-S9): a person
# publishes, signed, a map whose ladders web (dev > staging > production) and
# data (dev > qa > production) share dev and production, assigns team-payments
# to web and every other service to data by default, and the promoter of a
# profile platform install, with the Flux the chart ships, creates each
# service's Stages along its own ladder.
#
# The publisher signatures are keyless against a private Sigstore
# (tests/acceptance/kind/keylesssign) and the map is signed as
# `pacto block publish` signs it, as a person, through
# tests/acceptance/kind/laddersign -map (and -placement) and its own private Sigstore, whose
# issuer and root the chart lists among the approver signers. Both Sigstores
# live only while they sign, so everything is published before Pacto is
# installed.
#
# It proves against the cluster:
#   1. payments (team-payments, rule team) gets payments-dev from the
#      registry, payments-staging from payments-dev and payments-production
#      from payments-staging, and no Stage in qa;
#   2. search (rule default) gets search-dev from the registry, search-qa from
#      search-dev and search-production from search-qa, and no Stage in
#      staging;
#   2b. the environments view declares the map's steps alone, with no seed
#      of the chart ladder beside it;
#   3. reports (team-reports, ladder lab: dev > sandbox) runs sandbox where
#      the placement sandbox alice published says, the namespace team-a of
#      this cluster: under profile platform the promoter creates team-a with
#      the quota and default deny the map's sandbox limits name, and
#      `pacto block plan placement/sandbox`, the code a person applies
#      under govern, renders those objects and reads them on the cluster.
set -euo pipefail
# No environment token (dev, qa, staging, prod) in the name: the cluster
# would then host only the rungs its name advertises.
CLUSTER="${KIND_CLUSTER:-pacto-ladders}"
NS=pacto-system
DNS=pacto-delivery
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5608
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","kubernetes-admin"]'
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
SOURCE=https://github.com/acme/shop
CI_SUBJECT="$SOURCE/.github/workflows/release.yml@refs/heads/main"
CONTROLLERS=(source-controller kustomize-controller helm-controller)
MAP_ISSUER=https://idp-platform.acme.test
ENVS=(dev staging qa production)
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"

dump_ladders() {
  echo "--- environments + placements ---"
  kubectl -n "$DNS" get configmap pacto-delivery-environments pacto-delivery-placements -o yaml || true
  echo "--- stages and flux objects ---"
  kubectl get stages,ocirepositories,kustomizations -A -o yaml || true
  echo "--- logs deploy/pacto-operator-delivery ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_ladders; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm openssl git; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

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
for n in "$NS" "$DNS" "${ENVS[@]}"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done

section "publish payments and search with pacto ci --publish and sign them"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
# reg CMD... — CMD through the forwarded port as a plain-HTTP proxy, so it
# reaches the registry AS $REG_HOST, outside any CI context (as
# delivery-environments.sh does).
reg() {
  env -u GITHUB_ACTIONS -u GITHUB_BASE_REF -u GITHUB_STEP_SUMMARY -u GITHUB_REPOSITORY_OWNER -u ACTIONS_ID_TOKEN_REQUEST_URL \
    -u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u GITLAB_CI -u CI_MERGE_REQUEST_DIFF_BASE_SHA -u CI_PROJECT_URL -u SIGSTORE_ID_TOKEN \
    HTTP_PROXY="http://127.0.0.1:${LOCAL_REG_PORT}" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" COSIGN_PASSWORD="" "$@"
}
REPO="$WORK/shop"
mkdir -p "$REPO"
git -C "$REPO" init -q
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null || fail "openssl could not make the publish key"
# service NAME VERSION — a 2.6 contract of team-NAME with no environments[]
# that publishes a manifests artifact of the Deployment NAME.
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
service payments 1.0.0
service search 1.0.0
service reports 1.0.0
git -C "$REPO" add -A
git -C "$REPO" -c user.email=ci@e.com -c user.name=ci commit -qm "two services"
out="$(cd "$REPO" && reg "$PACTO" ci --publish --registry "$REG_HOST/acme" 2>&1)" || { echo "$out" >&2; fail "pacto ci --publish failed"; }
digest() { oras resolve --plain-http "127.0.0.1:${LOCAL_REG_PORT}/acme/$1" 2>/dev/null || true; }
refs=()
for s in payments search reports; do
  b="$(digest "$s:1.0.0")" d="$(digest "apps/$s:1.0.0")"
  [ -n "$b" ] && [ -n "$d" ] || { echo "$out" >&2; fail "pacto ci --publish left no bundle or deploy artifact for $s"; }
  refs+=("acme/$s@$b" "acme/apps/$s@$d")
done
KEYDIR="$WORK/keys"
mkdir -p "$KEYDIR"
"$SIGN_BIN" -root "$KEYDIR/trusted_root.json" -registry "127.0.0.1:${LOCAL_REG_PORT}" -subject "$CI_SUBJECT" -repository "$SOURCE" "${refs[@]}" \
  || fail "signing the run's versions failed"
pass "payments, search and reports 1.0.0 are published, indexed and signed by $CI_SUBJECT"

section "alice publishes the platform map (ladders web and data share dev and production) and the placement sandbox"
cat > "$WORK/ladder.yaml" <<'YAML'
environments:
  - {name: dev}
  - {name: staging}
  - {name: qa}
  - {name: production}
  - {name: sandbox, limits: {resourceQuota: {hard: {pods: "20"}}, defaultDeny: true}}
ladders:
  - {name: web, path: [dev, staging, production]}
  - {name: data, path: [dev, qa, production]}
  - {name: lab, path: [dev, sandbox]}
assignments:
  - {ladder: web, team: team-payments}
  - {ladder: lab, team: team-reports}
  - {ladder: data, default: true}
YAML
# The promoter names a cluster no node label names by its kube-system UID's
# first 8 characters (pkg/kubecluster Identify). Quoted in YAML: a hex prefix
# such as 12345678 or 1234e567 would otherwise parse as a number.
CNAME="$(kubectl get namespace kube-system -o jsonpath='{.metadata.uid}' | cut -c1-8)"
[ -n "$CNAME" ] || fail "the kube-system namespace has no UID"
mkdir -p "$WORK/placements"
printf 'environment: sandbox\ntarget: {cluster: "%s", namespace: team-a}\n' "$CNAME" > "$WORK/placements/sandbox.yaml"
out="$(reg "$LADDER_BIN" -root "$WORK/map-root.json" -map "$WORK/ladder.yaml" -placement "$WORK/placements/sandbox.yaml" \
  -registry "$REG_HOST/acme" -email alice@acme.test -issuer "$MAP_ISSUER" 2>&1)" \
  || { echo "$out" >&2; fail "laddersign could not publish the platform map and the placement"; }
grep -q "pacto-ladder:ladder-1 " <<<"$out" || fail "the platform map is not ladder-1: $out"
grep -q "pacto-placements:sandbox-1 " <<<"$out" || fail "the placement is not sandbox-1: $out"
SIGNERS="$(jq -nc --arg i "$MAP_ISSUER" --rawfile r "$WORK/map-root.json" '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
pass "$out"

section "helm install pacto with profile platform, its Flux and the installation ladder on"
RECORDER_KEY="$KEYDIR/recorder.pem"
openssl genpkey -algorithm ed25519 -out "$RECORDER_KEY" 2>/dev/null || fail "openssl could not generate the recorder's key"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$RECORDER_KEY" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
helm install pacto "$PACTO_CHART" -n "$NS" --set profile=platform --set platform.flux.install=true \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.environments.enabled=true --set delivery.environments.createNamespaces=true --set-json "delivery.identities.signers=$SIGNERS" \
  --set delivery.uninstall.wait=30s \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set "delivery.publishers.trustedRootNamespaces={$(IFS=,; echo "${ENVS[*]}")}" \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
  --wait --timeout 300s >/dev/null || fail "helm install pacto with profile platform did not roll out"
pass "pacto runs with profile platform, its Flux and alice as an approver signer"

placements() { kubectl -n "$DNS" get configmap pacto-delivery-placements -o jsonpath='{.data.rows\.json}' 2>/dev/null || echo '[]'; }
view() { kubectl -n "$DNS" get configmap pacto-delivery-environments -o jsonpath='{.data.view\.json}' 2>/dev/null; }
stage_json() { kubectl -n "$1" get stage "$2" -o json 2>/dev/null; }
has_stage() { stage_json "$1" "$2" >/dev/null; }
# no_stages SERVICE ENV — no Stage delivers SERVICE to ENV.
no_stages() { [ -z "$(kubectl get stages -A -o json | jq -r --arg s "$1" --arg e "$2" '.items[] | select(.spec.service.name == $s and .spec.environment == $e) | .metadata.name')" ]; }
# along SERVICE ENV... — SERVICE has a managed Stage in each ENV, the first
# from the registry and each next one from the Stage before it.
along() {
  local s="$1" up="" e; shift
  for e in "$@"; do
    eventually 80 has_stage "$e" "$s-$e" || fail "no Stage $e/$s-$e appeared: $(placements | jq -c --arg s "$s" '[.[] | select(.service == $s)]') $(view | jq -c '{completeness, completenessReason}')"
    if [ -z "$up" ]; then
      stage_json "$e" "$s-$e" | jq -e '.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto"
        and .spec.candidates.registry != null and .spec.candidates.upstreamStage == null' >/dev/null \
        || fail "$s-$e does not take its versions from the registry: $(stage_json "$e" "$s-$e" | jq -c .spec.candidates)"
    else
      stage_json "$e" "$s-$e" | jq -e --arg u "$s-$up" '.spec.candidates.upstreamStage.name == $u and .spec.candidates.registry == null' >/dev/null \
        || fail "$s-$e does not take its versions from $s-$up: $(stage_json "$e" "$s-$e" | jq -c .spec.candidates)"
    fi
    up="$e"
  done
}

section "STEP 1: payments, on ladder web by its team, promotes dev > staging > production"
along payments dev staging production
always 5 no_stages payments qa || fail "payments got a Stage in qa, which ladder web does not step through"
pass "payments-dev (registry), payments-staging (from payments-dev), payments-production (from payments-staging); nothing in qa"

section "STEP 2: search, on ladder data by default, promotes dev > qa > production"
along search dev qa production
always 5 no_stages search staging || fail "search got a Stage in staging, which ladder data does not step through"
pass "search-dev (registry), search-qa (from search-dev), search-production (from search-qa); nothing in staging"

section "STEP 2b: the published map is the one store: the chart ladder only seeded the installation"
view | jq -e '.seed == null and (.declared | length > 0) and all(.declared[]; .source | startswith("the platform map"))
  and ([.declared[].name] | index("qa") != null)' >/dev/null \
  || fail "the view still declares the chart ladder or offers its seed beside the published map: $(view | jq -c '{seed, declared}')"
pass "the declared ladder is the platform map's, and no seed draft is offered"
section "STEP 3: sandbox runs on $CNAME/team-a: its quota and default deny under platform, its code under govern"
eventually 80 kubectl get namespace team-a >/dev/null 2>&1 \
  || fail "the promoter did not create team-a: $(placements | jq -c '[.[] | select(.service == "reports")]') $(view | jq -c '{completeness, completenessReason}')"
placements | jq -e '.[] | select(.service == "reports" and .environment == "sandbox") | .placement
  | .namespace == "team-a" and .provenance == "declared" and (.evidence | contains("placement/sandbox"))' >/dev/null \
  || fail "reports in sandbox is not placed in team-a by the placement sandbox: $(placements | jq -c '[.[] | select(.service == "reports")]')"
kubectl get namespace team-a -o json | jq -e '.metadata.labels["app.kubernetes.io/managed-by"] == "pacto"' >/dev/null \
  || fail "team-a does not carry the environment's labels: $(kubectl get namespace team-a -o jsonpath='{.metadata.labels}')"
eventually 30 kubectl -n team-a get resourcequota pacto-sandbox >/dev/null 2>&1 || fail "team-a has no ResourceQuota pacto-sandbox"
[ "$(kubectl -n team-a get resourcequota pacto-sandbox -o jsonpath='{.spec.hard.pods}')" = 20 ] \
  || fail "the quota of team-a is not the map's: $(kubectl -n team-a get resourcequota pacto-sandbox -o jsonpath='{.spec.hard}')"
eventually 30 kubectl -n team-a get networkpolicy pacto-sandbox >/dev/null 2>&1 || fail "team-a has no default deny NetworkPolicy pacto-sandbox"
kubectl -n team-a get networkpolicy pacto-sandbox -o json | jq -e '.spec.podSelector == {} and (.spec.policyTypes | sort) == ["Egress", "Ingress"]' >/dev/null \
  || fail "pacto-sandbox is no default deny: $(kubectl -n team-a get networkpolicy pacto-sandbox -o jsonpath='{.spec}')"
pass "the promoter created team-a with the quota (pods 20) and default deny of sandbox, placed by the placement alice published"
# Under govern the plan's objects are the code a person applies: the plan
# reads the target cluster through the kubeconfig context named like it.
KC="$WORK/kubeconfig"
kubectl config view --raw --minify > "$KC"
kubectl --kubeconfig "$KC" config rename-context "$(kubectl --kubeconfig "$KC" config current-context)" "$CNAME" >/dev/null
plan="$(KUBECONFIG="$KC" reg "$PACTO" block plan placement/sandbox --values "$WORK/placements/sandbox.yaml" --registry "$REG_HOST/acme" -o json 2>"$WORK/plan.err")" \
  || { cat "$WORK/plan.err" >&2; fail "pacto block plan placement/sandbox failed: $plan"; }
jq -e '(.refusals // []) == [] and ([.detail.objects.objects[] | select(.namespace == "team-a" or .kind == "Namespace") | .kind] | sort)
  == ["Namespace", "NetworkPolicy", "NetworkPolicy", "ResourceQuota"]' <<<"$plan" >/dev/null \
  || fail "the plan does not render team-a, its quota, default deny and kube-dns allow: $(jq -c '{refusals, notes, detail}' <<<"$plan" 2>/dev/null || echo "$plan")"
jq -e '[.detail.objects.objects[].state] | all(. != "missing")' <<<"$plan" >/dev/null \
  || fail "the plan does not read what the promoter created: $(jq -c .detail.objects <<<"$plan")"
pass "pacto block plan placement/sandbox renders team-a, its quota, default deny and kube-dns allow, and reads each on $CNAME"
kill "$REG_PF_PID" 2>/dev/null || true
