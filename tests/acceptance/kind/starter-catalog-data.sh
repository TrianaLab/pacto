#!/usr/bin/env bash
# Kind acceptance for the starter catalog's data offerings in every kind of
# environment (#452 Lane J): postgresql, cache, queue, bucket, backup and
# secrets-store, each requested by a team for a service through the one
# block path, provisioned by its default adapter, Ready within its budget,
# its outputs given to the service as a Secret (the queue's as a ConfigMap,
# backup's as its Schedule), its data path proved, then retired with
# nothing of it left but the data a stateful offering keeps by design
# (deletionPolicy Orphan, sc_retired).
#
# The data paths (starter-catalog-data-lib.sh): postgresql connects with the
# Secret's uri and writes and reads a row; cache SETs and GETs a key as the
# ACL user default; queue publishes on the stream's subjects and consumes the
# message through a durable pull consumer; bucket puts, lists and gets an
# object with the Secret's endpoint and keys; secrets-store syncs a value the
# team writes through OpenBao's API into the Secret a pod reads; backup
# copies the team's volume into the in-cluster object store and, on the
# hub's first environment, a restore proposed through Pacto and approved by
# a person brings it back. In every later environment backup proves a backup
# of the namespace's objects lands in the store (the lighter check).
#
# The platform team installs what the adapters' setup steps name: External
# Secrets Operator and OpenBao (dev mode, its Kubernetes auth method and one
# role per namespace), Velero with a SeaweedFS store as its default
# location and, where volumes are copied, its node agent; CloudNativePG runs
# on the hub install already and is installed in each member.
#
# SCD_PHASES picks the phases (CI runs one per leg, each on a cluster of its
# own):
#   hub        the hub's two environments: data from the worker-queue golden
#              path, its six configurations, delivered to staging (team-a)
#              and production (team-prod), each environment reading its own
#              environment file (jobs maxMessageKiB 1024 and 256); the full
#              data path in staging, backup with its restore, the lighter one
#              in production; then data 0.2.0 drops every configuration and
#              both environments retire them.
#   vcluster   a persistent environment qa on the vcluster offering
#              (vcluster-standard): data declares it and its six
#              configurations, the produced cluster joins as a member, a
#              person's signed member request applies data there, the member
#              provisions the six itself, each reads Ready within its
#              vcluster budget and its data path works; data 0.10.0 retires
#              them in the member, and dropping qa retires the environment
#              once carol approves it (EnvironmentDeleteNeedsPerson), the
#              composite and its releases gone.
#   temporary  the same in a temporary environment pr-77 (two hours), within
#              its temporary budgets; a person's retire deletes the composite,
#              the environment's namespace and every volume claim in it.
# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-sc-data}"
SCD_PHASES="${SCD_PHASES:-hub vcluster temporary}"
LOCAL_REG_PORT=5651
LOCAL_VC_PORT=5652
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
# shellcheck source=tests/acceptance/kind/member-request-lib.sh
source "$(dirname "$0")/member-request-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-lib.sh
source "$(dirname "$0")/starter-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-data-lib.sh
source "$(dirname "$0")/starter-catalog-data-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FIX="$(cd "$(dirname "$0")" && pwd)/fixtures/environments"
SVC=data

# Several phases run one after another, each on a cluster of its own, as CI
# runs them one per leg.
if [ "$(wc -w <<<"$SCD_PHASES")" -gt 1 ]; then
  for phase in $SCD_PHASES; do
    SCD_PHASES="$phase" KIND_CLUSTER="$CLUSTER-$phase" bash "$0" || exit
  done
  exit 0
fi

dump_data() {
  echo "--- [$SC_CTX] data composites and what they composed ---"
  "${SCD_K:-kubectl}" get "$(IFS=,; echo "${SCD_PLURALS[*]/%/.$GROUP}")" -A -o yaml 2>/dev/null | tail -200 || true
  "${SCD_K:-kubectl}" get "xbackups.$GROUP" -o yaml 2>/dev/null | tail -80 || true # backup's cluster-scoped composites
  "${SCD_K:-kubectl}" get pods,pvc,helmreleases.helm.toolkit.fluxcd.io,externalsecrets.external-secrets.io,secretstores.external-secrets.io -A -o wide 2>/dev/null || true
  echo "--- Velero: locations, schedules, backups, restores ---"
  "${SCD_K:-kubectl}" get backupstoragelocations.velero.io,schedules.velero.io,backups.velero.io,restores.velero.io,podvolumebackups.velero.io -A -o wide 2>/dev/null || true
  "${SCD_K:-kubectl}" -n velero logs deploy/velero --tail=100 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]"; dump_diag "$NS"; dump_starter; dump_data; }; [ -z "${VC_PF_LOOP:-}" ] || kill "$VC_PF_LOOP" 2>/dev/null; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

# --- the hub's environments ----------------------------------------------------

# queue_max NS ENV — the largest message the queue of data takes in ENV: its
# environment file's value, so each environment reads its own.
queue_max() { kubectl -n "$1" get "queues.$GROUP" "$(sc_xr_name "$SVC" jobs "$2")" -o jsonpath='{.spec.maxMessageKiB}'; }

phase_hub() {
  section "HUB (install): the cluster, one helm install with profile platform and the starter catalog"
  idp_starter_install
  idp_starter_platform
  # shellcheck disable=SC2119  # the platform values need no extra helm arguments here
  sc_platform_values
  starter_catalog_import
  sc_xrd_established "${SCD_XRDS[@]}"

  section "HUB (platform): what the data offerings' adapters run on"
  sc_ctx data hub platform
  scd_data_platform
  local ns
  for ns in "$APP_NS" "$SC_PROD_NS"; do scd_bao_role "$ns"; done
  # The team stores its secret first: the store syncs it from the start.
  scd_bao_put "$(scd_token)"

  section "HUB (request): data from the worker-queue golden path requests the six data offerings"
  sc_ctx data hub request
  scd_configurations > "$WORK/data-values.yaml"
  # The retire: every configuration dropped. The environment files set the
  # queue's per-environment value, so 0.2.0 names its environments with
  # no file.
  printf 'configurations: []\nenvironments:\n  - {name: staging}\n  - {name: production}\n' > "$WORK/data-retire.yaml"
  sc_create "$SVC" 0.1.0 "$WORK/data-values.yaml" >/dev/null
  sc_create "$SVC" 0.2.0 "$WORK/data-retire.yaml" >/dev/null
  local env ver
  for env in staging production; do
    for ver in 0.1.0 0.2.0; do SC_ENV_FROM="$(scd_env_from "$SVC" "$env")" sc_artifact "$SVC" "$env" "$ver"; done
  done
  sc_accept "$SVC"
  sc_stage "$SVC" staging "$APP_NS"
  sc_stage "$SVC" production "$SC_PROD_NS"
  pass "data 0.1.0 (six configurations) and 0.2.0 (none) published, signed and staged in $APP_NS and $SC_PROD_NS"

  section "HUB (staging): the six reach Ready, give data their outputs and the full data path works"
  sc_ctx data staging deliver
  local p
  p="$(sc_deliver "$SVC" staging "$APP_NS" 0.1.0)"
  scd_ready hub "$APP_NS" "$SVC" staging
  [ "$(queue_max "$APP_NS" staging)" = 1024 ] || sc_fail "the staging queue takes $(queue_max "$APP_NS" staging) KiB, not its environment file's 1024"
  scd_data_paths "$APP_NS" "$SVC" staging full "$SVC-staging"
  pass "$p: staging provisioned the six, the data path works, backup restored the team's volume"

  section "HUB (production): the same in production, with the lighter backup check"
  sc_ctx data production deliver
  p="$(sc_deliver "$SVC" production "$SC_PROD_NS" 0.1.0)"
  scd_ready hub "$SC_PROD_NS" "$SVC" production
  [ "$(queue_max "$SC_PROD_NS" production)" = 256 ] || sc_fail "the production queue takes $(queue_max "$SC_PROD_NS" production) KiB, not its environment file's 256"
  scd_data_paths "$SC_PROD_NS" "$SVC" production light
  pass "$p: production provisioned the six and the data path works"

  section "HUB (retire): data 0.2.0 drops the six and nothing of them is left"
  for env in staging production; do
    ns="$APP_NS"; [ "$env" = staging ] || ns="$SC_PROD_NS"
    sc_ctx data "$env" retire
    p="$(sc_deliver "$SVC" "$env" "$ns" 0.2.0)"
    sc_retired "$ns" "$SVC" "$env" "$p"
    scd_outputs_gone "$ns" "$SVC" "$env"
  done
}

# --- environments the hub produces ------------------------------------------------
# The plumbing below follows environment-offerings.sh, which proves the
# environment itself; here the environment only carries data.
# ponytail: copied from environment-offerings.sh (its functions run at top
# level there, so they cannot be sourced); the integrator may move them into
# starter-catalog-lib.sh for every family that runs in a produced environment.

DETECTED=pacto-operator-detected
VCXRD="vclusters.$GROUP"
ENVNS=pacto-environments
ENV_LABEL=pacto.trianalab.io/environment
OP_LABEL=delivery.pacto.trianalab.io/environment
envns() { echo "pacto-env-$1"; }
in_minutes() { date -u -d "+$1 minutes" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+"$1"M +%Y-%m-%dT%H:%M:%SZ; }
env_ops() { kubectl -n "$DNS" get operations -l "$OP_LABEL=$1" -o json; }
env_op() {
  env_ops "$1" | jq -r --arg a "$2 environment $1" \
    '[.items[] | select(.spec.reason | startswith($a))] | sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty'
}
has_env_op() { [ -n "$(env_op "$@")" ]; }
wait_env_op() {
  eventually 120 has_env_op "$1" "$2" || sc_fail "the promoter raised no $2 Operation of environment $1: $(env_ops "$1" | jq -c '[.items[] | {n: .metadata.name, r: .spec.reason, p: .status.phase}]')"
  env_op "$1" "$2"
}
eop() { kubectl -n "$DNS" get operation "$1" -o json; }
composite() { kubectl -n "$(envns "$1")" get "$VCXRD" -l "$ENV_LABEL=$1" -o json 2>/dev/null | jq -c '.items[0] // empty'; }
composite_ready() { composite "$1" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
composite_gone() { [ -z "$(composite "$1")" ]; }
clusters() { reg "$PACTO" cluster list --registry "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --output-format json; }
member_row() { clusters 2>/dev/null | jq -c --arg u "$1" 'first(.clusters[]? | select(.uid == $u)) // {}'; }
row_is() { member_row "$1" | jq -e "$2" >/dev/null 2>&1; }

# data_commit VERSION ENVIRONMENTS CONFIGURATIONS — commit data VERSION with
# the environments[] and configurations[] given, published by pacto ci
# --publish as a team's CI publishes: its bundle, its index entry and its
# deploy artifact, a Deployment that reads each output (optional) and its
# Pacto.
data_commit() {
  local ver="$1" d="$REPO/$SVC" x envfrom envs="environments: []"
  [ -z "$2" ] || envs="environments:
$2"
  mkdir -p "$d"
  cp "$FIX/payments/.pactoignore" "$d/"
  cp "$WORK/sign.pem" "$d/sign.pem"
  x="$SVC-%s-$ENV"
  # shellcheck disable=SC2059  # x is the name pattern
  printf -v envfrom "{secretRef: {name: $x-app, optional: true}}, {secretRef: {name: $x-valkey-auth, optional: true}}, {configMapRef: {name: $x-nats, optional: true}}, {secretRef: {name: $x-s3, optional: true}}, {secretRef: {name: $x-secrets, optional: true}}" \
    database cache jobs objects secrets
  cat > "$d/render.sh" <<SH
#!/bin/sh
set -e
cat > "\$PACTO_OUT/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $SVC}
spec:
  replicas: 1
  selector: {matchLabels: {app: $SVC}}
  template:
    metadata: {labels: {app: $SVC}, annotations: {version: "\$PACTO_VERSION"}}
    spec:
      containers: [{name: $SVC, image: "${PAUSE_IMG%@*}", envFrom: [$envfrom]}]
YAML
cat > "\$PACTO_OUT/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $SVC}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://$REG_HOST/acme/$SVC:\$PACTO_VERSION"}
  target: {workloadRef: {name: $SVC, kind: Deployment}}
YAML
SH
  chmod +x "$d/render.sh"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: $SVC
  version: $ver
  owner: {team: team-data, dri: d, contacts: [{type: email, value: data@acme.test, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
$3
$envs
publish:
  bundle: oci://$REG_HOST/acme/$SVC
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://$REG_HOST/acme/apps/$SVC
      build: {command: [./render.sh]}
  sign: {key: sign.pem, transparencyLog: false}
YAML
  git -C "$REPO" add -A
  git -C "$REPO" -c user.email=ci@acme.test -c user.name=ci commit -qm "$SVC $ver"
}
# data_publish VERSION ENVIRONMENTS CONFIGURATIONS — commit and publish data
# VERSION; sets BUNDLE and DEPLOY (its digests).
data_publish() {
  local out
  data_commit "$@"
  out="$(cd "$REPO" && reg env -u GITHUB_BASE_REF -u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u CI_PROJECT_URL \
    "$PACTO" ci --publish --registry "$REG_HOST/acme" 2>&1)" || { echo "$out" >&2; sc_fail "pacto ci --publish of $SVC $1 failed"; }
  BUNDLE="$(digest_at "acme/$SVC" "$1")" DEPLOY="$(digest_at "acme/apps/$SVC" "$1")"
  [ -n "$BUNDLE" ] && [ -n "$DEPLOY" ] || { echo "$out" >&2; sc_fail "pacto ci --publish left no bundle or deploy artifact for $SVC $1"; }
}
# env_entry NAME LIFETIME EXPIRES — the environment NAME on the vcluster
# offering (vcluster-standard: room for the six data offerings' operators).
env_entry() {
  printf '  - name: %s\n    lifetime: %s\n' "$1" "$2"
  [ -z "$3" ] || printf '    expires: "%s"\n' "$3"
  printf '    owner: {team: team-data}\n    offering:\n      ref: "%s"\n      compatibility: "^%s.0.0"\n      values: {class: vcluster-standard, kubernetesVersion: "1.36"}\n' \
    "$VCLUSTER_REF" "$(sed -E 's/.*:([0-9]+)\.[0-9]+\.[0-9]+@.*/\1/' <<<"$VCLUSTER_REF")"
}

# ci_sign REPO@DIGEST... — the organization's CI signs each; every run is a
# Sigstore of its own, so the trusted root merges every run's authorities.
SIGN_RUNS=0
ci_sign() {
  SIGN_RUNS=$((SIGN_RUNS + 1))
  "$SIGN_BIN" -root "$KEYS/root-$SIGN_RUNS.json" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" "$@" \
    || sc_fail "signing $* as $CI_SUBJECT failed"
  jq -s '.[0] + {certificateAuthorities: (map(.certificateAuthorities // []) | add), timestampAuthorities: (map(.timestampAuthorities // []) | add),
    tlogs: (map(.tlogs // []) | add), ctlogs: (map(.ctlogs // []) | add)}' "$KEYS"/root-*.json > "$KEYS/trusted_root.json" \
    || sc_fail "merging the trusted roots of the signing runs failed"
}
# member_values — the values the hub's member chart adds: this build's
# images, the registry over plain HTTP, the request signers listed so far
# and MEMBER_EXTRA.
MEMBER_SIGNERS='[]'
MEMBER_EXTRA='{}'
member_values() {
  MEMBER_VALUES="$(jq -nc --arg op "$OP_REPO" --arg dl "$DL_REPO" --arg v "$VER" --arg reg "$REG_HOST" \
    --argjson signers "$MEMBER_SIGNERS" --argjson extra "$MEMBER_EXTRA" \
    '{global: {imageRegistry: ""}, image: {repository: $op, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
      delivery: {image: {repository: $dl, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
        environments: {createNamespaces: true}, identities: {signers: $signers}}} * $extra')"
}
# trust — the hub verifies publishers against every signing run's root and
# names this build's member chart; the organization provisions that root in
# pacto-environments beside the member recorder key and the Evidence Server
# trust.
trust() {
  kubectl -n "$ENVNS" create secret generic member-trusted-root --from-file=trusted_root.json="$KEYS/trusted_root.json" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  member_values
  helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" \
    --set-file delivery.recorder.signing.publicKey="$KEYS/recorder.pub" \
    --set platform.member.chart="$MEMBER_CHART" --set platform.member.chartDigest="$MEMBER_DIGEST" --set-json "platform.member.values=$MEMBER_VALUES" \
    --set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust \
    --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with the trusted root and the member chart did not roll out"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || sc_fail "the promoter is not Ready after the upgrade"
}
HUB_SIGNERS='[]'
add_signer() { # hub|member ISSUER ROOT_FILE
  local entry; entry="$(jq -nc --arg i "$2" --rawfile r "$3" '{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}')"
  if [ "$1" = hub ]; then
    HUB_SIGNERS="$(jq -c --argjson e "$entry" '. + [$e]' <<<"$HUB_SIGNERS")"
    helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$HUB_SIGNERS" \
      --wait --timeout 240s >/dev/null || sc_fail "the hub did not take the signer of $2"
    eventually 120 row_is "$M_UID" "(.requests.issuers // []) | any(. == \"$2\")" \
      || sc_fail "the hub never read $M_UID taking requests signed under $2: $(member_row "$M_UID" | jq -c '.requests')"
  else
    MEMBER_SIGNERS="$(jq -c --argjson e "$entry" '. + [$e]' <<<"$MEMBER_SIGNERS")"
    member_values
    helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-json "platform.member.values=$MEMBER_VALUES" \
      --wait --timeout 240s >/dev/null || sc_fail "the hub did not take the member signer of $2"
    member_lists() { vc -n pacto-delivery get configmap pacto-delivery-identities -o json 2>/dev/null | jq -e --arg i "$1" '.data["policy.json"] // "" | contains($i)' >/dev/null; }
    eventually 100 member_lists "$2" || sc_fail "the member never listed the signer of $2"
  fi
}
joinsign_run() { local cmd="$1"; shift; reg "$JOINSIGN" "$cmd" -registry "$REG_HOST/acme" -context "kind-$CLUSTER" "$@"; }

# vc ARGS... — kubectl in the member, through the port-forward loop, waiting
# for /readyz again after a control-plane restart.
vc_raw() { kubectl --kubeconfig "$VC_KUBECONFIG" --server "https://127.0.0.1:$LOCAL_VC_PORT" --tls-server-name "$XR.$VCNS.svc" "$@"; }
vc_ready() { vc_raw get --raw /readyz </dev/null >/dev/null 2>&1; }
vc() {
  vc_ready || eventually 120 vc_ready || echo "  note: the virtual cluster $XR does not answer /readyz" >&2
  vc_raw "$@"
}
# vc_helm ARGS... — helm in the member.
vc_helm() { helm --kubeconfig "$VC_KUBECONFIG" --kube-apiserver "https://127.0.0.1:$LOCAL_VC_PORT" --kube-tls-server-name "$XR.$VCNS.svc" "$@"; }

# env_setup — the hub with the starter catalog, this build's operator chart
# pinned as the member chart, the organization's member Secrets, the publish
# key and the repository data is published from.
env_setup() {
  section "ENV (install): the hub, the starter catalog and the member chart"
  IDP_KIND_CONFIG="$FIX/kind.yaml" # a worker beside the control plane: room for a whole member
  idp_starter_install
  idp_starter_platform
  starter_catalog_import
  kubectl apply -f "$FIX/crossplane-compose-vcluster.yaml" >/dev/null
  sc_xrd_established vclusters
  local tgz pushed f pubs=()
  tgz="$(package_chart "$PACTO_CHART")"
  pushed="$(helm push "$tgz" "oci://$LREG/charts" --plain-http 2>&1)" || sc_fail "helm push of the operator chart failed: $pushed"
  MEMBER_CHART="oci://$REG_HOST/charts/pacto-operator"
  MEMBER_DIGEST="$(awk '/^Digest:/ {print $2}' <<<"$pushed")"
  [[ "$MEMBER_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || sc_fail "helm push printed no chart digest: $pushed"
  VCLUSTER_REF="$(ref vcluster)"
  JOINSIGN="$WORK/joinsign"
  (cd "$_PACTO_ROOT" && go build -o "$JOINSIGN" ./tests/acceptance/kind/joinsign) || sc_fail "building joinsign failed"
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null || sc_fail "openssl could not make the publish key"
  REPO="$WORK/repo"
  git init -q "$REPO"
  # The organization's member Secrets: the recorder key and the Evidence
  # Server trust each produced cluster provisions with. The member trusts
  # the upstream key as the attester of adapters, creates the composition
  # installer account in the environment's namespace (the cache's
  # HelmRelease runs as it) and runs Crossplane for its own offerings.
  kubectl create namespace "$ENVNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  openssl genpkey -algorithm ed25519 -out "$KEYS/member-recorder.pem" 2>/dev/null || sc_fail "openssl could not generate the member recorder's key"
  openssl pkey -in "$KEYS/recorder.pem" -pubout -out "$KEYS/recorder.pub" 2>/dev/null || sc_fail "openssl could not derive the recorder's public key"
  "$PACTO" evidence keygen --out "$KEYS/member-evidence" --key-id runtime >/dev/null || sc_fail "pacto evidence keygen failed"
  kubectl -n "$ENVNS" create secret generic member-recorder-key --from-file=key.pem="$KEYS/member-recorder.pem" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for f in "$KEYS"/member-evidence/*.pub; do pubs+=("--from-file=$f"); done
  kubectl -n "$ENVNS" create secret generic member-evidence-trust "${pubs[@]}" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  MEMBER_EXTRA="$(jq -nc --arg e "$ENV" --rawfile k "$KEYS/upstream.pub" \
    '{platform: {compositionInstaller: {namespaces: [$e]}}, blocks: {publishers: [{key: $k, kinds: ["interface", "adapter"], attests: ["adapter"]}]}}')"
  pass "the starter catalog is copied, $VCXRD is served, the member chart is $MEMBER_CHART@$MEMBER_DIGEST"
}

# member_up — the composite of ENV reads Ready within the vcluster budget of
# ENV_KIND and names its member; sets XR, VCNS, M_UID and the vc kubeconfig.
member_up() {
  sc_ctx vcluster "$ENV" ready
  ready_here() { composite_ready "$ENV"; }
  sc_ready_within vcluster "$ENV_KIND" ready_here
  XR="$(composite "$ENV" | jq -r .metadata.name)"
  VCNS="$(envns "$ENV")"
  M_UID="$(composite "$ENV" | jq -r '.status.cluster.uid // empty')"
  [ -n "$M_UID" ] || sc_fail "the VCluster $XR names no member cluster id: $(composite "$ENV" | jq -c .status.cluster)"
  VC_KUBECONFIG="$WORK/$ENV.kubeconfig"
  kubectl -n "$VCNS" get secret "$XR-vcluster-kubeconfig" -o jsonpath='{.data.config}' | base64 -d > "$VC_KUBECONFIG"
  ( trap - EXIT; while :; do kubectl -n "$VCNS" port-forward "svc/$XR" "$LOCAL_VC_PORT:443" >/dev/null 2>&1 || true; sleep 1; done ) &
  VC_PF_LOOP=$!
  eventually 60 port_open "$LOCAL_VC_PORT" || sc_fail "the port-forward to the virtual cluster $XR never opened"
  eventually 120 row_is "$M_UID" '.state == "approved" and .provision.environment == "'"$ENV"'"' \
    || sc_fail "pacto cluster list does not read $M_UID approved for $ENV: $(member_row "$M_UID")"
  pass "VCluster $XR is Ready in $VCNS and its member $M_UID joined for $ENV"
}

# member_configurations — the Configurations of the six data offerings in the
# catalog plan: each interface's package and the package of its default
# adapter.
member_configurations() {
  idp_configurations "$WORK/catalog-plan.json" | awk '
    /^---$/ { if (keep) printf "%s", doc; doc = ""; keep = 0; next }
    { doc = doc $0 "\n" }
    /^  name: (postgresql|postgresql-cloudnativepg|cache|cache-valkey|queue|queue-nats-jetstream|bucket|bucket-seaweedfs|backup|backup-velero|secrets-store|secrets-store-openbao)$/ { keep = 1 }
    END { if (keep) printf "%s", doc }
  ' | awk 'NR > 1 && /^apiVersion:/ { print "---" } { print }'
}
# member_platform — what the platform team adds in the member: the
# environment's namespace (the promoter keeps the hub's trusted root there),
# the six offerings' Configurations, the operators they run on and the kinds
# their Compositions compose; then the member runs its adapter.
member_platform() {
  sc_ctx data "$ENV" member-platform
  eventually 180 vc_ready || sc_fail "the virtual cluster $XR never answered again after the join"
  vc create namespace "$ENV" --dry-run=client -o yaml | vc apply -f - >/dev/null || sc_fail "creating namespace $ENV in the member failed"
  vc -n "$ENV" create role pacto-operator-delivery-trusted-root --verb=get,patch,delete --resource=secrets --resource-name=pacto-trusted-root \
    --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc -n "$ENV" create role pacto-operator-delivery-trusted-root-create --verb=create --resource=secrets --dry-run=client -o yaml | vc apply -f - >/dev/null
  local r
  for r in pacto-operator-delivery-trusted-root pacto-operator-delivery-trusted-root-create; do
    vc -n "$ENV" create rolebinding "$r" --role="$r" --serviceaccount=pacto-delivery:pacto-operator-delivery --dry-run=client -o yaml | vc apply -f - >/dev/null \
      || sc_fail "binding the member's promoter to $r in $ENV failed"
  done
  [ "$(member_configurations | grep -c '^kind: Configuration$')" = 12 ] \
    || sc_fail "the catalog plan does not hold the twelve Configurations of the six data offerings and their adapters: $(member_configurations | grep '^  name:')"
  member_configurations | vc apply -f - >/dev/null || sc_fail "applying the Configurations in the member failed"
  vc wait --for=condition=Healthy configurations.pkg.crossplane.io --all --timeout=600s >/dev/null \
    || sc_fail "the member's Configurations never read Healthy: $(vc get configurations.pkg.crossplane.io -o wide 2>&1)"
  starter_compose_rbac | vc apply -f - >/dev/null
  SCD_K=vc SCD_HELM=vc_helm scd_data_platform --cnpg --no-node-agent
  SCD_K=vc scd_bao_role "$ENV"
  SCD_K=vc scd_bao_put "$(scd_token)"
  member_adapter() { vc -n "$IDP_NS" get deploy "$ADAPTER" -o json 2>/dev/null | jq -e '.status.readyReplicas >= 1' >/dev/null; }
  eventually 200 member_adapter || sc_fail "the member never ran $ADAPTER: $(vc -n "$IDP_NS" get deploy -o wide 2>&1)"
  pass "the member runs $ADAPTER, the six data offerings' Configurations and the operators they run on"
}

# member_diag — what the member's promoter did, printed before a member
# check fails.
member_diag() {
  echo "  -- member Stages:"; vc get stages.delivery.pacto.trianalab.io -A -o wide 2>&1 | sed 's/^/    /'
  echo "  -- member Operations:"; vc get operations.delivery.pacto.trianalab.io -A -o json 2>&1 | jq -c '.items[]? | {op: "\(.metadata.namespace)/\(.metadata.name)", type: .spec.type, phase: .status.phase, reason: .status.reason}' 2>&1 | sed 's/^/    /'
  echo "  -- member promoter log:"; vc -n pacto-delivery logs deploy/pacto-operator-delivery --tail=80 2>&1 | sed 's/^/    /'
}
# member_plan DIGEST — the hub's plan of data at DIGEST over its members.
member_plan() {
  (cd "$WORK" && reg "$PACTO" delivery plan --service "$SVC" --environment "$ENV" --to "$1" \
    --registry "$REG_HOST/acme" --output-format json 2>/dev/null) || true
}
intent() { member_plan "$1" | jq -r '.members.members[]?.next // empty' | grep -oE -- '--intent [^ ]+' | cut -d' ' -f2 | head -1 || true; }

# member_apply VERSION DIGEST — the member's ladder places data in ENV and
# accepts DIGEST; alice's signed member request asks for it; bob decides, on
# its intent record, the promote and each provision the member holds for a
# person; the run drops the pointer's verify as break-glass once (the
# private Sigstore has no Rekor log, as environment-offerings.sh explains);
# and the promote alice's request raised concludes Succeeded.
APPROVED=" "
member_apply() {
  local version="$1" digest="$2" ptr="$SVC-$ENV" op="" run="${1//./}"
  placed() {
    vc get stages.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -e --arg s "$SVC" --arg e "$ENV" --arg d "$digest" \
      'any(.items[]; .spec.service.name == $s and .spec.environment == $e and ((.status.published // []) | index($d)))' >/dev/null
  }
  eventually 200 placed || { member_diag; sc_fail "the member never placed a Stage of $SVC in $ENV that accepted $digest"; }
  eventually 120 row_is "$M_UID" '(.streams // []) | any(.service.name == "'"$SVC"'" and .environment == "'"$ENV"'")' \
    || sc_fail "the hub never read $M_UID advertising the stream of $SVC in $ENV"
  joinsign_person "req-$run" both request -cluster "$M_UID" -requester oidc:alice@acme.test -email alice@acme.test \
    -service "$SVC" -environment "$ENV" -digest "$digest" -reason "the kind run applies $SVC $version in $ENV"
  ptr_json() { vc -n "$ENV" get ocirepository "$ptr" -o json 2>/dev/null; }
  held_rows() {
    vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$ptr" \
      '.items[] | select(.spec.stage == $s and .status.phase == "Held" and .status.intentRecord.ref != null)
      | "\(.status.intentRecord.ref) \(.status.plan.floor.decision // "approve")"'
  }
  promote() {
    [ -n "$op" ] || op="$(member_plan "$digest" | jq -r --arg u "$M_UID" 'first(.members.members[]? | select(.uid == $u) | .operation // empty) // empty')"
    [ -n "$op" ] || return 0
    vc -n "${op%%/*}" get operations.delivery.pacto.trianalab.io "${op#*/}" -o json 2>/dev/null
  }
  local broke="" i row id
  for i in $(seq 1 300); do
    # bob decides every intent the hub's plan names and every hold the member raised for a person.
    id="$(intent "$digest")"
    if [ -n "$id" ] && [[ "$APPROVED" != *" $id "* ]]; then
      APPROVED+="$id "
      joinsign_person "plan-$run-$i" member approve-intent -email bob@acme.test -intent "$id"
    fi
    while read -r row; do
      [ -n "$row" ] || continue
      id="${row%% *}"
      [[ "$APPROVED" != *" $id "* ]] || continue
      APPROVED+="$id "
      joinsign_person "held-$run-$i" member approve-intent -email bob@acme.test -intent "$id" -decision "${row#* }"
    done < <(held_rows)
    if [ -z "$broke" ] && ptr_json | jq -e --arg d "$digest" '.spec.suspend != true and .spec.ref.digest == $d and .spec.verify != null' >/dev/null 2>&1; then
      local who g groups=()
      who="$(vc auth whoami -o json)"
      while IFS= read -r g; do groups+=(--as-group "$g"); done < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$who")
      vc --as "$(jq -r .status.userInfo.username <<<"$who")" --as-group pacto:break-glass "${groups[@]}" \
        -n "$ENV" patch ocirepository "$ptr" --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
        || sc_fail "the break-glass drop of spec.verify from the member's pointer $ENV/$ptr failed"
      broke=1
    fi
    promote | jq -e '.status.phase == "Concluded"' >/dev/null 2>&1 && break
    [ "$i" != 300 ] || { member_diag; sc_fail "the promote of $SVC $version in $ENV never concluded: $(promote | jq -c '.status | {phase, outcome, reason}')"; }
    sleep 3
  done
  promote | jq -e '.status.outcome == "Succeeded"' >/dev/null || { member_diag; sc_fail "the promote of $SVC $version in $ENV concluded $(promote | jq -c '.status | {outcome, reason, message}')"; }
  pass "$SVC $version applied in $ENV on $M_UID after alice's request ($op)"
}
# member_provisions_settle BUNDLE — bob decides every provision the member
# holds for a person until the member raised one for the contract BUNDLE
# (its digest) and none is held or open.
member_provisions_settle() {
  local i row id open raised
  for i in $(seq 1 200); do
    while read -r row; do
      [ -n "$row" ] || continue
      id="${row%% *}"
      [[ "$APPROVED" != *" $id "* ]] || continue
      APPROVED+="$id "
      joinsign_person "prov-$i" member approve-intent -email bob@acme.test -intent "$id" -decision "${row#* }"
    done < <(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" \
      '.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase == "Held" and .status.intentRecord.ref != null)
      | "\(.status.intentRecord.ref) \(.status.plan.floor.decision // "approve")"')
    open="$(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" \
      '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase != "Concluded")] | length')"
    raised="$(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" --arg d "$1" \
      '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and (.spec.params.to // "" | endswith($d)))] | length')"
    [ "$open" = 0 ] && [ "${raised:-0}" -ge 1 ] && return 0
    sleep 3
  done
  member_diag
  sc_fail "the provisions of $SVC in $ENV never all concluded"
}

# member_retired — after data's configurations are dropped, nothing of them
# is left in the member: no data composite of data in ENV, and of what
# carries its labels only the data of a stateful configuration (database,
# cache, jobs, objects: deletionPolicy Orphan by design).
member_retired() {
  local sel="pacto.trianalab.io/service=$SVC,pacto.trianalab.io/environment=$ENV" left
  gone() {
    [ -z "$(vc -n "$ENV" get "$(IFS=,; echo "${SCD_PLURALS[*]/%/.$GROUP}")" -l "$sel" -o name 2>/dev/null)" ] || return 1
    left="$(vc -n "$ENV" get all,secrets,configmaps,pvc,networkpolicies,jobs -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"' |
      grep -vE " $SVC-(database|cache|jobs|objects)-$ENV" || true)"
    [ -z "$left" ]
  }
  eventually 100 gone || sc_fail "retiring $SVC in $ENV left: $(tr '\n' ';' <<<"$left")"
  SCD_K=vc scd_outputs_gone "$ENV" "$SVC" "$ENV"
  pass "retiring $SVC in $ENV left nothing in the member but the data its stateful configurations keep"
}

# carol_approves OP — carol approves the environment Operation OP in the
# promoter's namespace with the decision its plan asks.
carol_approves() {
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  reg env KUBECONFIG="$(person carol team-data)" "$PACTO" delivery approve "$1" -n "$DNS" --keyless=false \
    --decision "$(field "$DNS" "$1" plan.floor.decision)" --note "the kind run retires $ENV" >/dev/null \
    || sc_fail "carol could not approve $DNS/$1"
}

# phase_env KIND NAME LIFETIME — the six data offerings in the environment
# NAME the hub produces on the vcluster offering, lifetime LIFETIME, judged
# against the budgets of KIND.
phase_env() {
  ENV_KIND="$1" ENV="$2"
  local lifetime="$3" expires="" configs del
  [ "$lifetime" != temporary ] || expires="$(in_minutes 120)"
  env_setup

  section "ENV (declare): $SVC 0.9.0 declares $ENV ($lifetime) and its six data configurations"
  sc_ctx data "$ENV" declare
  configs="$(scd_configurations)"
  data_publish 0.9.0 "$(env_entry "$ENV" "$lifetime" "$expires")" "$configs"
  local signed=() e
  for e in vcluster "${SCD_OFFERINGS[@]}"; do signed+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
  mapfile -t -O "${#signed[@]}" signed < <(canonical_refs vcluster "${SCD_OFFERINGS[@]}")
  ci_sign "${signed[@]}" "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  local deploy_090="$DEPLOY" bundle_090="$BUNDLE"
  trust
  local create
  create="$(wait_env_op "$ENV" create)"
  wait_concluded "$DNS" "$create" Succeeded/Unverified
  member_up
  member_platform

  section "ENV (provision): a person's member request applies $SVC in $ENV and the member provisions the six"
  sc_ctx data "$ENV" deliver
  vc create clusterrolebinding alice-requests --clusterrole=edit --user=oidc:alice@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc create clusterrolebinding bob-approves --clusterrole=edit --user=oidc:bob@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  member_apply 0.9.0 "$deploy_090"
  member_provisions_settle "$bundle_090"
  SCD_K=vc scd_ready "$ENV_KIND" "$ENV" "$SVC" "$ENV"

  section "ENV (data path): each data offering works in $ENV"
  SCD_K=vc scd_data_paths "$ENV" "$SVC" "$ENV" light

  section "ENV (retire): $SVC 0.10.0 drops the six and nothing of them is left in the member"
  sc_ctx data "$ENV" retire
  data_publish 0.10.0 "$(env_entry "$ENV" "$lifetime" "$expires")" "configurations: []"
  ci_sign "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  trust
  member_apply 0.10.0 "$DEPLOY"
  member_provisions_settle "$BUNDLE"
  member_retired

  section "ENV (retire environment): $SVC 0.11.0 declares no environment and carol retires $ENV"
  sc_ctx vcluster "$ENV" retire
  data_publish 0.11.0 "" "configurations: []"
  ci_sign "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  trust
  del="$(wait_env_op "$ENV" delete)"
  eventually 60 held "$DNS" "$del" || sc_fail "the retire of $ENV was not held for a person: $(eop "$del" | jq -c .status)"
  carol_approves "$del"
  wait_concluded "$DNS" "$del" Succeeded/Unverified
  eventually 200 composite_gone "$ENV" || sc_fail "the VCluster of $ENV is still there after $del"
  eventually 120 row_is "$M_UID" '.state == "removed"' || sc_fail "pacto cluster list does not read $M_UID removed: $(member_row "$M_UID")"
  kill "$VC_PF_LOOP" 2>/dev/null || true
  VC_PF_LOOP=""
  if [ "$lifetime" = temporary ]; then
    ns_gone() { ! kubectl get namespace "$VCNS" >/dev/null 2>&1; }
    eventually 200 ns_gone || sc_fail "the namespace $VCNS of the temporary $ENV is still there after $del"
    pass "$del: carol retired the temporary $ENV; its composite, member, $VCNS and every volume claim in it are gone"
  else
    releases_gone() { [ -z "$(kubectl -n "$VCNS" get helmreleases.helm.toolkit.fluxcd.io,ocirepositories.source.toolkit.fluxcd.io -o name 2>/dev/null)" ]; }
    eventually 200 releases_gone || sc_fail "the vcluster and member releases of $ENV are still in $VCNS after $del"
    sts_gone() { [ -z "$(kubectl -n "$VCNS" get statefulsets,deployments -o name 2>/dev/null)" ]; }
    eventually 100 sts_gone || sc_fail "the virtual cluster of $ENV still runs in $VCNS after $del: $(kubectl -n "$VCNS" get statefulsets,deployments -o name 2>&1)"
    pass "$del: carol retired the persistent $ENV; its composite, member and releases are gone (its volume stays, deletionPolicy Orphan)"
  fi
}

case "$SCD_PHASES" in
  hub) phase_hub ;;
  vcluster) phase_env vcluster qa persistent ;;
  temporary) phase_env temporary pr-77 temporary ;;
  *) fail "unknown phase $SCD_PHASES (SCD_PHASES: hub, vcluster or temporary)" ;;
esac
timing_end
echo
echo "STARTER CATALOG DATA PASS ($SCD_PHASES)"
