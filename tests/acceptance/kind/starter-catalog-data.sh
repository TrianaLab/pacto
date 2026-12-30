#!/usr/bin/env bash
# Kind acceptance for the starter catalog's data offerings in every kind of
# environment (#452 Lane J): postgresql, cache, queue, bucket, backup and
# secrets-store, each requested by a team for a service through the one
# block path, provisioned by its default adapter, Ready within its budget,
# its outputs given to the service as a Secret (the queue's as a ConfigMap,
# backup's as its Schedule), its data path proved, then retired with
# nothing of it left but the data a stateful offering keeps by design
# (deletionPolicy Orphan, sc_retired), exactly what the retire lists as
# kept; on the hub a delete-data carol approves then deletes that too
# (sc_delete_kept).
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
#              environment file (jobs maxMessageKiB 256 and 1024); the full
#              data path in staging, backup with its restore, the lighter one
#              in production; then data 0.2.0 drops every configuration and
#              both environments retire them; what each retire kept is
#              deleted by a delete-data dave proposes and carol approves.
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
#   member     the environment qa backed by a joined member cluster: a second
#              kind cluster runs Pacto with profile platform, alice approves
#              it on the hub, data declares qa (no offering) and its six
#              configurations, a person's signed member request applies data
#              there, the member provisions the six itself, each reads Ready
#              within its member budget and its data path works; data 0.10.0
#              retires them in the member and alice removes the member.
# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-sc-data}"
SCD_PHASES="${SCD_PHASES:-hub vcluster temporary member}"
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
# shellcheck source=tests/acceptance/kind/environment-lib.sh
source "$(dirname "$0")/environment-lib.sh"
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
  "${SCD_K:-kubectl}" get pods,pvc,helmreleases.helm.toolkit.fluxcd.io,externalsecrets.external-secrets.io,secretstores.external-secrets.io -A -o wide 2>/dev/null || true
  echo "--- Velero: locations, schedules, backups, restores ---"
  "${SCD_K:-kubectl}" get backupstoragelocations.velero.io,schedules.velero.io,backups.velero.io,restores.velero.io,podvolumebackups.velero.io -A -o wide 2>/dev/null || true
  "${SCD_K:-kubectl}" -n velero logs deploy/velero --tail=100 2>/dev/null || true
}
teardown() { delete_cluster; joined_teardown; }
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]"; dump_diag "$NS"; dump_starter; dump_data; joined_diag; [ -z "${VC_KUBECONFIG:-}" ] || VC_NO_WAIT=1 SCD_K=vc dump_data; }; [ -z "${VC_PF_LOOP:-}" ] || kill "$VC_PF_LOOP" 2>/dev/null; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT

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
  sc_xrd_established "${SCD_PLURALS[@]}"

  section "HUB (platform): what the data offerings' adapters run on"
  sc_ctx data hub platform
  scd_data_platform
  local ns
  for ns in "$APP_NS" "$SC_PROD_NS"; do scd_bao_role "$ns"; done
  # The team stores its secret first: the store syncs it from the start.
  scd_bao_put "$(scd_token)"

  section "HUB (request): data from the worker-queue golden path requests the six data offerings"
  sc_ctx data hub request
  # production's readiness gate admits a version that meets the golden
  # path's minScore: the team records the evidence it has (sc_readiness).
  { scd_configurations; sc_readiness; } > "$WORK/data-values.yaml"
  # The retire: every configuration dropped. The environment files set the
  # queue's per-environment value, so 0.2.0 names its environments with
  # no file.
  { printf 'configurations: []\nenvironments:\n  - {name: staging}\n  - {name: production}\n'; sc_readiness; } > "$WORK/data-retire.yaml"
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
  [ "$(queue_max "$APP_NS" staging)" = 256 ] || sc_fail "the staging queue takes $(queue_max "$APP_NS" staging) KiB, not its environment file's 256"
  scd_data_paths "$APP_NS" "$SVC" staging full "$SVC-staging"
  pass "$p: staging provisioned the six, the data path works, backup restored the team's volume"

  section "HUB (production): the same in production, with the lighter backup check"
  sc_ctx data production deliver
  p="$(sc_deliver "$SVC" production "$SC_PROD_NS" 0.1.0)"
  scd_ready hub "$SC_PROD_NS" "$SVC" production
  [ "$(queue_max "$SC_PROD_NS" production)" = 1024 ] || sc_fail "the production queue takes $(queue_max "$SC_PROD_NS" production) KiB, not its environment file's 1024"
  scd_data_paths "$SC_PROD_NS" "$SVC" production light
  pass "$p: production provisioned the six and the data path works"

  section "HUB (retire): data 0.2.0 drops the six and nothing of them is left"
  for env in staging production; do
    ns="$APP_NS"; [ "$env" = staging ] || ns="$SC_PROD_NS"
    sc_ctx data "$env" retire
    p="$(sc_deliver "$SVC" "$env" "$ns" 0.2.0)"
    sc_retired "$ns" "$SVC" "$env" "$p"
    mapfile -t kept < <(sc_kept_configs "$ns" "$p")
    [ "${#kept[@]}" = 0 ] || sc_delete_kept "$ns" "$SVC" "$env" "${kept[@]}"
    scd_outputs_gone "$ns" "$SVC" "$env"
  done
}

# --- environments beside the hub's own -------------------------------------------
# The plumbing (reads, trust, the member, a person's member request) is
# environment-lib.sh's; environment-offerings.sh proves the produced
# environment itself, here an environment only carries data.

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

# member_platform [SCD_PLATFORM_ARGS...] — what the platform team adds in the
# member: the environment's namespace (the promoter keeps the hub's trusted
# root there), the six offerings' Configurations and their adapters', the
# kinds their Compositions compose and the adapter (member_catalog), and the
# operators they run on (scd_data_platform with the arguments given).
member_platform() {
  sc_ctx data "$ENV" member-platform
  member_namespace "$ENV"
  member_catalog postgresql postgresql-cloudnativepg cache cache-valkey queue queue-nats-jetstream bucket bucket-seaweedfs \
    backup backup-velero secrets-store secrets-store-openbao
  SCD_K=vc SCD_HELM=vc_helm scd_data_platform "$@"
  SCD_K=vc scd_bao_role "$ENV"
  SCD_K=vc scd_bao_put "$(scd_token)"
  pass "the member runs the six data offerings' Configurations and the operators they run on"
}

# member_data ENV_KIND VERSION DIGEST BUNDLE — a person's member request
# applies data VERSION at DIGEST (its contract BUNDLE) in ENV: the member
# provisions the six, each reads Ready within its ENV_KIND budget and gives
# data its outputs, and each data path works (the lighter backup check).
member_data() {
  sc_ctx data "$ENV" deliver
  vc create clusterrolebinding alice-requests --clusterrole=edit --user=oidc:alice@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc create clusterrolebinding bob-approves --clusterrole=edit --user=oidc:bob@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  member_apply "$2" "$3"
  member_provisions_settle "$4"
  SCD_K=vc scd_ready "$1" "$ENV" "$SVC" "$ENV"
  section "ENV (data path): each data offering works in $ENV"
  SCD_K=vc scd_data_paths "$ENV" "$SVC" "$ENV" light
}

# member_retire VERSION ENVIRONMENTS — data VERSION, declaring ENVIRONMENTS,
# drops the six: the organization's CI signs it, TRUST (the command that
# hands the signing runs' root to the hub and the member) runs, a person's
# member request applies it, the member deletes the six and nothing of them
# is left (member_retired).
member_retire() {
  sc_ctx data "$ENV" retire
  data_publish "$1" "$2" "configurations: []"
  ci_sign "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  "$TRUST"
  member_apply "$1" "$DEPLOY"
  member_provisions_settle "$BUNDLE"
  member_retired
}

# member_retired — after data's configurations are dropped, nothing of them
# is left in the member: no data composite of data in ENV, and of what
# carries its labels only the data of a stateful configuration (database,
# cache, jobs, objects: deletionPolicy Orphan by design, whatever prefix or
# hash the composition gives the name, such as the cache's
# pacto-installer-<xr>-valkey source) and the Stage's own applier (the
# Kustomization and OCIRepository SVC-ENV, which still apply the version
# that runs).
member_retired() {
  local sel="pacto.trianalab.io/service=$SVC,pacto.trianalab.io/environment=$ENV" left
  gone() {
    [ -z "$(vc -n "$ENV" get "$(IFS=,; echo "${SCD_PLURALS[*]/%/.$GROUP}")" -l "$sel" -o name 2>/dev/null)" ] || return 1
    left="$(vc -n "$ENV" get all,secrets,configmaps,pvc,networkpolicies,jobs -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"' |
      grep -vE "(^| |-)$SVC-(database|cache|jobs|objects)-$ENV(-|$)" | grep -vxE "(Kustomization|OCIRepository) $SVC-$ENV" || true)"
    [ -z "$left" ]
  }
  eventually 100 gone || sc_fail "retiring $SVC in $ENV left: $(tr '\n' ';' <<<"$left")"
  SCD_K=vc scd_outputs_gone "$ENV" "$SVC" "$ENV"
  pass "retiring $SVC in $ENV left nothing in the member but the data its stateful configurations keep"
}

# carol_approves OP [NOTE] — carol approves the environment Operation OP in
# the promoter's namespace with the decision its plan asks.
carol_approves() {
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  local decision
  decision="$(field "$DNS" "$1" plan.floor.decision)"
  # shellcheck disable=SC2046  # one flag per word
  reg env KUBECONFIG="$(person carol team-data)" "$PACTO" delivery approve "$1" -n "$DNS" --keyless=false \
    --decision "$decision" $(accept_flags "$DNS" "$1" "$decision") --note "${2:-the kind run retires $ENV}" >/dev/null \
    || sc_fail "carol could not approve $DNS/$1"
}

# phase_env KIND NAME LIFETIME — the six data offerings in the environment
# NAME the hub produces on the vcluster offering, lifetime LIFETIME, judged
# against the budgets of KIND.
TRUST_ARGS=(--set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust)
# produced_trust — trust (environment-lib.sh) with the member Secrets the
# organization provisions: a produced member provisions data itself.
produced_trust() { trust "${TRUST_ARGS[@]}"; }

phase_env() {
  ENV_KIND="$1" ENV="$2" TRUST=produced_trust
  local lifetime="$3" expires="" configs del
  [ "$lifetime" != temporary ] || expires="$(in_minutes 120)"
  env_setup
  joinsign_build
  # The organization's member Secrets each produced cluster provisions with;
  # the member creates the composition installer account in the
  # environment's namespace (the cache's HelmRelease runs as it) and runs
  # Crossplane for its own offerings.
  member_provisioning
  MEMBER_EXTRA="$(jq -c --arg e "$ENV" '. * {platform: {compositionInstaller: {namespaces: [$e]}}}' <<<"$MEMBER_EXTRA")"

  section "ENV (declare): $SVC 0.9.0 declares $ENV ($lifetime) and its six data configurations"
  sc_ctx data "$ENV" declare
  configs="$(scd_configurations)"
  data_publish 0.9.0 "$(env_entry "$ENV" "$lifetime" "$expires")" "$configs"
  local signed=() e
  for e in vcluster "${SCD_OFFERINGS[@]}"; do signed+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
  mapfile -t -O "${#signed[@]}" signed < <(canonical_refs vcluster "${SCD_OFFERINGS[@]}")
  ci_sign "${signed[@]}" "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  local deploy_090="$DEPLOY" bundle_090="$BUNDLE"
  produced_trust
  local create
  create="$(wait_env_op "$ENV" create)"
  # Only a temporary environment is created with no person: a persistent
  # one waits for carol, of the owning team.
  if [ "$lifetime" != temporary ]; then
    eventually 60 held "$DNS" "$create" || sc_fail "the create of the persistent $ENV was not held for a person: $(eop "$create" | jq -c .status)"
    carol_approves "$create" "the kind run creates the persistent $ENV"
  fi
  wait_concluded "$DNS" "$create" Succeeded/Unverified
  sc_ctx vcluster "$ENV" ready
  sc_ready_within vcluster "$ENV_KIND" composite_ready "$VCXRD" "$ENV"
  member_up "$ENV"
  joined "$ENV" "$create"
  member_platform --cnpg --no-node-agent

  section "ENV (provision): a person's member request applies $SVC in $ENV and the member provisions the six"
  member_data "$ENV_KIND" 0.9.0 "$deploy_090" "$bundle_090"

  section "ENV (retire): $SVC 0.10.0 drops the six and nothing of them is left in the member"
  member_retire 0.10.0 "$(env_entry "$ENV" "$lifetime" "$expires")"

  section "ENV (retire environment): $SVC 0.11.0 declares no environment and carol retires $ENV"
  sc_ctx vcluster "$ENV" retire
  data_publish 0.11.0 "" "configurations: []"
  ci_sign "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  produced_trust
  del="$(wait_env_op "$ENV" delete)"
  eventually 60 held "$DNS" "$del" || sc_fail "the retire of $ENV was not held for a person: $(eop "$del" | jq -c .status)"
  carol_approves "$del"
  wait_concluded "$DNS" "$del" Succeeded/Unverified
  eventually 200 composite_gone "$VCXRD" "$ENV" || sc_fail "the VCluster of $ENV is still there after $del"
  eventually 120 row_is "$M_UID" '.state == "removed"' || sc_fail "pacto cluster list does not read $M_UID removed: $(member_row "$M_UID")"
  kill "$VC_PF_LOOP" 2>/dev/null || true
  VC_PF_LOOP=""
  if [ "$lifetime" = temporary ]; then
    ns_gone() { ! kubectl get namespace "$VCNS" >/dev/null 2>&1; }
    eventually 200 ns_gone || sc_fail "the namespace $VCNS of the temporary $ENV is still there after $del"
    pass "$del: carol retired the temporary $ENV; its composite, member, $VCNS and every volume claim in it are gone"
  else
    # A persistent environment on a stateful offering keeps what it composed
    # (deletionPolicy Orphan, pkg/delivery environmentChange): its releases
    # outlive the retire, unowned, until a person's delete-data removes them.
    local kept
    kept="$(kubectl -n "$VCNS" get helmreleases.helm.toolkit.fluxcd.io -o json 2>/dev/null | jq -r '[.items[] | select((.metadata.ownerReferences // []) | length == 0) | .metadata.name] | join(" ")')"
    [ -n "$kept" ] || sc_fail "the retire of the persistent $ENV kept none of its releases in $VCNS: $(kubectl -n "$VCNS" get helmreleases.helm.toolkit.fluxcd.io -o json 2>&1 | jq -c '[.items[]? | {n: .metadata.name, o: .metadata.ownerReferences}]')"
    pass "$del: carol retired the persistent $ENV; its composite and member are gone. The retire leaves retained data, as a persistent environment's does: its releases stay, unowned, until a person's delete-data ($kept)"
  fi
}

# phase_member — the six data offerings in the environment qa backed by a
# joined member cluster (environment-lib.sh: joined_*): data declares qa with
# no offering, the member alice approved takes requests for qa, a person's
# signed member request applies data there, the member provisions the six
# itself, each reads Ready within its member budget and its data path works;
# data 0.10.0 retires them in the member, and alice removes the member.
phase_member() {
  ENV="$JOINED_ENV" ENV_KIND=member TRUST=joined_trust
  local entry configs
  entry="$(printf '  - name: %s\n    lifetime: persistent\n    owner: {team: team-data}\n' "$ENV")"
  joined_start
  section "MEMBER (install): the hub, one helm install with profile platform and the starter catalog"
  idp_starter_install
  idp_starter_platform
  starter_catalog_import
  joinsign_build
  publish_repo

  section "MEMBER (join): a second cluster runs Pacto and alice approves it on the hub"
  joined_install
  joined_join
  member_platform

  section "MEMBER (declare): $SVC 0.9.0 declares $ENV and its six data configurations"
  sc_ctx data "$ENV" declare
  configs="$(scd_configurations)"
  data_publish 0.9.0 "$entry" "$configs"
  local signed=() e
  for e in "${SCD_OFFERINGS[@]}"; do signed+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
  mapfile -t -O "${#signed[@]}" signed < <(canonical_refs "${SCD_OFFERINGS[@]}")
  ci_sign "${signed[@]}" "acme/$SVC@$BUNDLE" "acme/apps/$SVC@$DEPLOY"
  joined_trust
  # The hub places qa on the member that takes requests for it, unconfirmed
  # until a person signs a request (delivery.MemberPlacement).
  placed_on_member() { member_plan "$DEPLOY" | jq -e --arg u "$M_UID" 'any(.members.members[]?; .uid == $u)' >/dev/null; }
  eventually 120 placed_on_member || sc_fail "the hub's plan of $SVC in $ENV does not place it on $M_UID: $(member_plan "$DEPLOY" | jq -c .members)"
  pass "the hub places $SVC in $ENV on $M_UID: $(member_plan "$DEPLOY" | jq -c --arg u "$M_UID" 'first(.members.members[]? | select(.uid == $u))')"

  section "MEMBER (provision): a person's member request applies $SVC in $ENV and the member provisions the six"
  member_data member 0.9.0 "$DEPLOY" "$BUNDLE"

  section "MEMBER (retire): $SVC 0.10.0 drops the six and nothing of them is left in the member"
  member_retire 0.10.0 "$entry"
  joined_remove
}

case "$SCD_PHASES" in
  hub) phase_hub ;;
  vcluster) phase_env vcluster qa persistent ;;
  temporary) phase_env temporary pr-77 temporary ;;
  member) phase_member ;;
  *) fail "unknown phase $SCD_PHASES (SCD_PHASES: hub, vcluster, temporary or member)" ;;
esac
timing_end
echo
echo "STARTER CATALOG DATA PASS ($SCD_PHASES)"
