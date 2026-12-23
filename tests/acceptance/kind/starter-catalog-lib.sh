#!/usr/bin/env bash
# Helpers every starter-catalog scenario shares (#452 Lane J): the starter
# catalog made available on the installation, a service requesting offerings
# in any environment and namespace through the one block path, data-path
# pods, time-to-Ready budgets, failure and recovery checks and the retire
# check that nothing is left. Source it after lib.sh, delivery-lib.sh,
# idp-catalog-lib.sh and agent-lib.sh; call idp_starter_install and
# idp_starter_platform first.
#
# Every failure names the offering, the environment and the step: set SC_CTX
# (sc_ctx OFFERING ENV STEP) before a step and sc_fail prints it, and the EXIT
# trap of a scenario can print it too.

# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329

# --- context and failure -----------------------------------------------------

SC_CTX="offering=- environment=- step=setup"
# sc_ctx OFFERING ENVIRONMENT STEP — what the next failure names.
# shellcheck disable=SC2034  # TIMING_PHASE is read by lib.sh timing
sc_ctx() { SC_CTX="offering=$1 environment=$2 step=$3"; TIMING_PHASE="$1/$2/$3"; }
# sc_fail MESSAGE... — fail naming the offering, the environment and the step.
sc_fail() { fail "[$SC_CTX] $*"; }
# Any command that stops a scenario under set -e names itself, where it ran
# and the step, also inside a function or a command substitution
# (errtrace): no exit is silent, whatever the scenario's EXIT trap prints.
set -o errtrace
trap 'echo "  ERR: exit $? at ${BASH_SOURCE[0]##*/}:$LINENO: $BASH_COMMAND [${SC_CTX:-}]" >&2' ERR

# --- the starter catalog on the installation ---------------------------------

# starter_catalog_import — the starter catalog's offerings, interfaces,
# adapters, golden paths and packages are available in <registry>/acme and
# their Crossplane Configurations are Healthy. Today it plans the copy with
# pacto block plan --start catalog: and publishes it (idp_catalog_up); once
# the chart imports the starter catalog on install (Lane I) this is the one
# helper that changes: it waits for that import instead. Sets PACK and leaves
# the plan in $WORK/catalog-plan.json.
starter_catalog_import() {
  sc_ctx catalog hub import
  PACK="$(IDP_CATALOG_MIRROR=1 idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
  idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
  idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || sc_fail "applying the catalog plan's Configurations failed"
  kubectl wait --for=condition=Healthy configurations.pkg.crossplane.io --all --timeout=600s >/dev/null \
    || sc_fail "the Configurations never read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
  pass "the starter catalog $PACK is available in $REG_HOST/acme and its Configurations are Healthy"
}

# sc_xrd_established PLURAL... — each starter XRD <plural>.$GROUP reads Established.
sc_xrd_established() {
  local k
  for k in "$@"; do
    kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$k.$GROUP" --timeout=180s >/dev/null \
      || sc_fail "the XRD $k.$GROUP never read Established"
  done
}

# SC_PROD_NS is the hub's second environment's namespace (production); the
# first (staging) is APP_NS. sc_platform_values creates it.
# shellcheck disable=SC2034  # read by the scenarios
SC_PROD_NS=team-prod

# sc_platform_values [HELM_ARGS...] — the platform team's settings every
# starter-catalog scenario needs, on top of idp_starter_install: SC_PROD_NS
# exists, the composition installer account is rendered in APP_NS and
# SC_PROD_NS (the cache and pacto compositions' HelmReleases run as it), the
# Crossplane adapter may delete what a retire kept in both,
# Dex may be claimed from both and HELM_ARGS add what a family needs (such
# as platform.allowed.models).
# shellcheck disable=SC2120  # HELM_ARGS are optional
sc_platform_values() {
  kubectl create namespace "$SC_PROD_NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  cat > "$WORK/sc-values.yaml" <<YAML
platform:
  compositionInstaller:
    namespaces: [$APP_NS, $SC_PROD_NS]
  allowed:
    # the backup offering's storageLocation is closed against this list
    # (x-pacto-allowed: storage-locations); the scenarios back up to default
    storageLocations: [default]
    identityProviders:
      - name: dex
        issuer: $DEX_ISSUER
        clientID: invoices
        clientSecret: {name: pacto-dashboard-oidc, key: client-secret}
        namespaces: [$APP_NS, $SC_PROD_NS]
        caConfigMapRef: {name: e2e-ca, key: ca.crt}
# A delete-data a person approved removes what a retire kept in the Stages'
# namespaces: the adapter's data grant holds there only, never in an
# environment's own namespace (kubeconfig_private).
crossplane:
  adapter:
    dataNamespaces: [$APP_NS, $SC_PROD_NS]
YAML
  helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values -f "$WORK/sc-values.yaml" "$@" \
    --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with the starter-catalog platform settings did not roll out"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || sc_fail "the promoter is not Ready after the upgrade"
  local n
  for n in "$APP_NS" "$SC_PROD_NS"; do
    eventually 60 kubectl -n "$n" get serviceaccount pacto-composition-installer >/dev/null 2>&1 \
      || sc_fail "the chart rendered no pacto-composition-installer in $n"
  done
  pass "the platform settings name $APP_NS and $SC_PROD_NS for the composition installer and Dex"
}

# --- services across environments ----------------------------------------------

# A service runs in an environment through a Stage <svc>-<env> in a
# namespace, applied from its own deploy artifacts at acme/apps/<svc>-<env>
# (each environment's artifact carries its own environment label). The
# contract is the same bundle in every environment. SC_C[svc:ver] holds the
# contract reference and SC_D[svc:env:ver] the deploy artifact digest.
declare -gA SC_C SC_D
sc_c() { echo "${SC_C[$1:$2]:-}"; }
sc_d() { echo "${SC_D[$1:$2:$3]:-}"; }
sc_repo() { echo "acme/apps/$1-$2"; }

# sc_readiness — a service's readiness, met: production's readiness gate admits
# a version whose score reaches the golden path's minScore (80), and the
# golden path's own claims start not done. The team records the evidence
# it has, as a team does before production.
sc_readiness() {
  cat <<'YAML'
readiness:
  minScore: 80
  expires: "2027-12-01"
  claims:
    - {id: dashboard, type: url, category: observability, status: done, evidence: "https://grafana.apps.e2e.test/d/shop", weight: 100,
       description: A dashboard of the API's request rate, errors and latency}
YAML
}

# sc_create SVC VER VALUES [PATH_NAME] [--set ...] — pacto init SVC from the
# golden path PATH_NAME (default worker-queue) copied in <registry>/acme with
# VALUES, its signature checked as the starter catalog's; pushes the bundle
# and records SC_C[SVC:VER]; prints the folder.
sc_create() {
  local svc="$1" ver="$2" values="$3" path="${4:-worker-queue}" dir
  shift 3; [ $# -eq 0 ] || shift
  [ -f "$WORK/paths-trust.yaml" ] || golden_path_trust
  dir="$(PATH_REF="$(ref "$path")" create "$svc" "$ver" "$values" "$@")"
  SC_C[$svc:$ver]="oci://$REG_HOST/acme/$svc@$(bundle "$dir" "$svc:$ver")"
  echo "$dir"
}

# sc_manifests SVC VER CONTRACT_REF ENV — the deploy artifact's tree as a
# tarball: a Deployment of SVC running SC_IMAGE (default the pause image)
# with SC_ENV_FROM (space separated secret:NAME and configmap:NAME, each
# optional, read whole) and SC_ENV (space separated NAME=VALUE), and its
# Pacto labelled ENV. The harness owns the Kustomization, so Pacto patches
# no connection in: the Deployment reads each output itself.
sc_manifests() {
  local tree tgz e env_from="" env=""
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$1.XXXXXX")"
  for e in ${SC_ENV_FROM:-}; do
    case "$e" in
      secret:*) env_from+="{secretRef: {name: ${e#secret:}, optional: true}}, " ;;
      configmap:*) env_from+="{configMapRef: {name: ${e#configmap:}, optional: true}}, " ;;
      *) sc_fail "SC_ENV_FROM entry $e is neither secret:NAME nor configmap:NAME" ;;
    esac
  done
  for e in ${SC_ENV:-}; do env+="{name: ${e%%=*}, value: \"${e#*=}\"}, "; done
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
      containers: [{name: app, image: "${SC_IMAGE:-${PAUSE_IMG%@*}}", envFrom: [${env_from%, }], env: [${env%, }]}]
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1, labels: {delivery.pacto.trianalab.io/environment: $4}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$3"}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
  tar -czf "$tgz" -C "$tree" .
  echo "$tgz"
}

# sc_artifact SVC ENV VER — push SVC VER's deploy artifact for ENV, held at
# acme/apps/SVC-ENV:held-VER until sc_release tags it; records SC_D.
sc_artifact() {
  local tgz digest c
  c="$(sc_c "$1" "$3")"
  [ -n "$c" ] || sc_fail "no contract of $1 $3 was published before its $2 artifact"
  tgz="$(sc_manifests "$1" "$3" "$c" "$2")"
  digest="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$c" --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/$(sc_repo "$1" "$2"):held-$3" "$tgz:$FLUX_LAYER_TYPE")"
  [ -n "$digest" ] || sc_fail "pushing the $2 deploy artifact of $1 $3 resolved no digest"
  SC_D[$1:$2:$3]="$digest"
}

# sc_signed_refs SVC... — every deploy artifact recorded for SVC, as
# REPO@DIGEST, for the organization's CI to sign.
sc_signed_refs() {
  local k svc env s
  for k in "${!SC_D[@]}"; do
    svc="${k%%:*}" env="${k#*:}"; env="${env%%:*}"
    for s in "$@"; do [ "$s" != "$svc" ] || echo "$(sc_repo "$svc" "$env")@${SC_D[$k]}"; done
  done
}

# sc_accept SVC|REPO@DIGEST... — the organization's CI signs, in one signing
# run, every starter offering, the interfaces and adapters they bind, every
# deploy artifact recorded for each SVC (SC_D) and each REPO@DIGEST given as
# is, and the installation KUBECONFIG names trusts that run (idp_trust_ci).
# Sign everything a scenario publishes before it calls this once: each run
# is its own private Sigstore.
sc_accept() {
  local e a svcs=() refs=() ctx="$SC_CTX"
  sc_ctx catalog hub accept
  for e in "${SC_OFFERINGS[@]}"; do refs+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
  mapfile -t -O "${#refs[@]}" refs < <(canonical_refs "${SC_OFFERINGS[@]}")
  for a in "$@"; do if [[ "$a" == *@* ]]; then refs+=("$a"); else svcs+=("$a"); fi; done
  [ "${#svcs[@]}" = 0 ] || mapfile -t -O "${#refs[@]}" refs < <(sc_signed_refs "${svcs[@]}")
  idp_trust_ci "${refs[@]}"
  consumable() { offerings --consumable | jq -e --argjson want "$(printf '%s\n' "${SC_OFFERINGS[@]}" | jq -R . | jq -sc .)" \
    '[.offerings[].label] as $l | all($want[]; . as $o | $l | index($o))' >/dev/null; }
  eventually 60 consumable || sc_fail "the offerings the organization signed are not all consumable: $(offerings --consumable | jq -c '{offerings: [.offerings[].label], limitations}')"
  pass "signed by $CI_SUBJECT: ${SC_OFFERINGS[*]} are consumable"
  SC_CTX="$ctx"
}
# The starter offerings, the list sc_accept signs.
# shellcheck disable=SC2034  # read by sc_accept and the scenarios
SC_OFFERINGS=(postgresql bucket queue http-route certificate oidc-auth dns-record vcluster secrets-store agent-sandbox cache observability backup model pacto)

# sc_stage SVC ENV NS [LEVEL] — the delivery pointer, the deployer account
# (which applies the Deployment, the Service a route's backend names and the
# Pacto), the Kustomization and the Stage SVC-ENV in NS, as flux
# (idp-catalog-lib.sh) makes them for staging; carol may approve there.
sc_stage() {
  local svc="$1" env="$2" ns="$3" bg
  mapfile -t bg < <(break_glass)
  kubectl "${bg[@]}" apply -f - >/dev/null <<YAML || sc_fail "creating the delivery pointer OCIRepository $ns/$svc under break-glass was refused"
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: $svc
  namespace: $ns
  labels: {delivery.pacto.trianalab.io/apply-ref: $svc-$env}
spec:
  interval: 1m
  url: oci://$REG_HOST/$(sc_repo "$svc" "$env")
  insecure: true
  ref: {tag: unreleased}
YAML
  kubectl "${HAND[@]}" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: $svc-deployer, namespace: $ns}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $svc-deployer, namespace: $ns}
rules:
  - {apiGroups: [apps], resources: [deployments], verbs: ["*"]}
  - {apiGroups: [""], resources: [services], verbs: ["*"]}
  - {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}
  - {apiGroups: [apps], resources: [replicasets], verbs: [get, list, watch]}
  - {apiGroups: [""], resources: [pods], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $svc-deployer, namespace: $ns}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $svc-deployer}
subjects: [{kind: ServiceAccount, name: $svc-deployer}]
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: $svc, namespace: $ns}
spec:
  interval: 10m
  sourceRef: {kind: OCIRepository, name: $svc}
  path: ./
  prune: true
  targetNamespace: $ns
  serviceAccountName: $svc-deployer
  wait: true
  timeout: 5m
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $svc-$env, namespace: $ns}
spec:
  service: {name: $svc}
  environment: $env
  applyRef: {kind: OCIRepository, name: $svc}
  workload: {kind: Deployment, name: $svc}
  candidates: {registry: {repository: "$REG_HOST/$(sc_repo "$svc" "$env")"}}
  startLevel: ${4:-auto-nonbreaking}
  # The window outlasts the Pacto's 30s check: verify opens once the resources
  # read Ready, and the Pacto judges them on its next check.
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 2m}}
YAML
  APP_NS="$ns" approver carol
}

# sc_deliver SVC ENV NS VER — SVC VER runs in ENV: its artifact is tagged, the
# Stage publishes it and the promote concludes Succeeded, carol approving
# each hold; then the provision Operation concludes handed to the adapter.
# Prints the provision Operation.
sc_deliver() {
  local svc="$1" env="$2" ns="$3" ver="$4" d op p
  d="$(sc_d "$svc" "$env" "$ver")"
  [ -n "$d" ] || sc_fail "no $env deploy artifact of $svc $ver was pushed"
  oras tag --plain-http "$LREG/$(sc_repo "$svc" "$env")@$d" "$ver" >/dev/null || sc_fail "tagging $svc $ver for $env failed"
  eventually 90 published_in "$ns" "$svc-$env" "$d" || sc_fail "$svc $ver never reached status.published of $ns/$svc-$env"
  op="$(wait_op "$ns" "$svc-$env" "$d")"
  # SC_MID_PROVISION names a function run while the promote waits for the
  # resources its revision asks for (the verify opens once they read Ready).
  [ -z "${SC_MID_PROVISION:-}" ] || "$SC_MID_PROVISION" >&2
  APP_NS="$ns" settle "$op" >&2 || sc_fail "the promote $ns/$op of $svc $ver never concluded: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
  [[ "$(outcome "$ns" "$op")" == Succeeded/* ]] || sc_fail "the promote $ns/$op of $svc $ver concluded $(outcome "$ns" "$op"): $(field "$ns" "$op" reason)"
  runs "$ns" "$svc-$env" "$d" || sc_fail "$ns/$svc-$env points at $(pointer "$ns" "$svc-$env"), want $d"
  p="$(APP_NS="$ns" wait_prov "$svc-$env" "$(sc_c "$svc" "$ver")")"
  APP_NS="$ns" settle "$p" >&2 || sc_fail "the provision $ns/$p of $svc $ver never concluded: $(field "$ns" "$p" phase) $(APP_NS="$ns" plan_of "$p")"
  [ "$(outcome "$ns" "$p")" = Succeeded/Unverified ] || sc_fail "the provision $ns/$p of $svc $ver concluded $(outcome "$ns" "$p"): $(APP_NS="$ns" plan_of "$p")"
  echo "$p"
}

# sc_xr_name SVC CONFIG ENV — the composite the adapter writes for one
# configuration in one environment.
sc_xr_name() { echo "$1-$2-$3"; }
# sc_cluster_name NS XR — the name of the cluster-scoped composite the Pacto
# adapter writes for the request XR of a service in NS, as
# delivery.ClusterResourceName names it: NS-XR cut to 54 characters, and an
# 8-hex hash of NS/XR.
sc_cluster_name() {
  local base="$1-$2"
  base="${base:0:54}"
  while [[ "$base" == *- ]]; do base="${base%-}"; done
  echo "$base-$(printf '%s' "$1/$2" | sha256sum | cut -c1-8)"
}
# sc_xr_at NS PLURAL XR — the name of the composite of request XR in NS:
# XR, or for backup's cluster-scoped backups sc_cluster_name.
sc_xr_at() { if [ "$2" = backups ]; then sc_cluster_name "$1" "$3"; else echo "$3"; fi; }
# sc_xr NS PLURAL NAME — the composite as JSON, empty when absent.
sc_xr() { kubectl -n "$1" get "$2.$GROUP" "$3" -o json 2>/dev/null; }
sc_xr_ready() { sc_xr "$@" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
sc_xr_absent() { [ -z "$(sc_xr "$@")" ]; }

# --- time-to-Ready budgets -------------------------------------------------------

# SC_BUDGETS lists each offering's time-to-Ready budget per environment kind
# (seconds): a wait over it fails, so slowness is caught as a defect.
SC_BUDGETS="$(dirname "${BASH_SOURCE[0]}")/fixtures/starter-catalog/budgets.tsv"
sc_budget() { awk -F'\t' -v o="$1" -v e="$2" '$1 == o && $2 == e { print $3; f = 1 } END { if (!f) exit 1 }' "$SC_BUDGETS"; }

# sc_ready_within OFFERING ENV_KIND CMD... — CMD holds within the budget of
# OFFERING in ENV_KIND (hub, member, vcluster, temporary, namespace): the time
# it took is printed and appended to SC_TIMINGS; over the budget, or never,
# fails naming both.
SC_TIMINGS="${RUNNER_TEMP:-/tmp}/starter-catalog-timings.tsv"
sc_ready_within() {
  local o="$1" e="$2" budget start took
  shift 2
  budget="$(sc_budget "$o" "$e")" || sc_fail "no time-to-Ready budget for $o in $e in $SC_BUDGETS"
  start=$SECONDS
  while ! "$@"; do
    took=$((SECONDS - start))
    [ "$took" -lt "$budget" ] || sc_fail "$o did not read Ready in $e within its ${budget}s budget ($*)"
    sleep 3
  done
  took=$((SECONDS - start))
  printf '%s\t%s\t%s\t%s\n' "$o" "$e" "$took" "$budget" >> "$SC_TIMINGS"
  pass "time-to-Ready $o in $e: ${took}s (budget ${budget}s)"
}

# --- data path ---------------------------------------------------------------------

# sc_pod NS NAME IMAGE ENV_FROM SCRIPT [K] — run SCRIPT (sh -c) once in a pod
# NAME of NS from IMAGE, reading ENV_FROM (space separated secret:NAME and
# configmap:NAME, read whole), and print its log; a pod that fails, or does
# not finish within 5 minutes, fails with its log. K is the cluster: a
# command or function that takes kubectl arguments (default kubectl, the
# cluster KUBECONFIG names; vc is a member's). The pod runs in the namespace
# the offering serves, which its NetworkPolicy admits.
sc_pod() {
  local ns="$1" name="$2" image="$3" envfrom="$4" script="$5" k="${6:-kubectl}" e from='[]' phase=""
  for e in $envfrom; do
    case "$e" in
      secret:*) from="$(jq -c --arg n "${e#secret:}" '. + [{secretRef: {name: $n}}]' <<<"$from")" ;;
      configmap:*) from="$(jq -c --arg n "${e#configmap:}" '. + [{configMapRef: {name: $n}}]' <<<"$from")" ;;
      *) sc_fail "ENV_FROM entry $e is neither secret:NAME nor configmap:NAME" ;;
    esac
  done
  "$k" -n "$ns" delete pod "$name" --ignore-not-found --wait=true >/dev/null 2>&1 || true
  jq -n --arg n "$name" --arg ns "$ns" --arg i "$image" --arg s "$script" --argjson f "$from" '{
    apiVersion: "v1", kind: "Pod", metadata: {name: $n, namespace: $ns, labels: {"e2e.pacto.trianalab.io/data-path": "true"}},
    spec: {restartPolicy: "Never", automountServiceAccountToken: false,
      containers: [{name: "check", image: $i, command: ["sh", "-c", $s], envFrom: $f}]}}' | "$k" apply -f - >/dev/null \
    || sc_fail "creating the data-path pod $ns/$name failed"
  finished() { phase="$("$k" -n "$ns" get pod "$name" -o jsonpath='{.status.phase}' 2>/dev/null)"; [ "$phase" = Succeeded ] || [ "$phase" = Failed ]; }
  eventually 100 finished || sc_fail "the data-path pod $ns/$name never finished ($phase): $("$k" -n "$ns" describe pod "$name" 2>&1 | tail -20)"
  [ "$phase" = Succeeded ] || sc_fail "the data-path pod $ns/$name failed: $("$k" -n "$ns" logs "$name" 2>&1 | tail -40)"
  "$k" -n "$ns" logs "$name" 2>&1
  "$k" -n "$ns" delete pod "$name" --wait=false >/dev/null 2>&1 || true
}

# --- failure and recovery --------------------------------------------------------

# sc_kill_provisioners — delete the pods that provision a composite mid-way:
# the Crossplane adapter, Crossplane core and every Function. Their
# Deployments start new ones; the request must still converge.
sc_kill_provisioners() {
  kubectl -n "$NS" delete pod -l "app.kubernetes.io/name=$ADAPTER" --wait=false >/dev/null 2>&1 || true
  kubectl -n "$NS" get pods -o name | grep -E "/($ADAPTER|crossplane)-" | xargs -r kubectl -n "$NS" delete --wait=false >/dev/null 2>&1 || true
  kubectl get pods -A -l pkg.crossplane.io/function -o json | jq -r '.items[] | "\(.metadata.namespace) \(.metadata.name)"' |
    while read -r n p; do kubectl -n "$n" delete pod "$p" --wait=false >/dev/null 2>&1 || true; done
  echo "  killed $ADAPTER, Crossplane core and the Function pods mid-provision"
}
# sc_after_kill — the adapter and Crossplane serve again.
sc_after_kill() {
  wait_ready "$ADAPTER" 240s >/dev/null || sc_fail "$ADAPTER never came back after it was killed"
  wait_ready crossplane 240s >/dev/null || sc_fail "Crossplane never came back after it was killed"
}

# sc_composed NS XR — "KIND NAME GENERATION" of every object XR composed in
# NS (Crossplane's crossplane.io/composite label), sorted.
sc_composed() {
  kubectl -n "$1" get all,secrets,configmaps,pvc,networkpolicies,jobs -l "crossplane.io/composite=$2" -o json 2>/dev/null |
    jq -r '.items[] | "\(.kind) \(.metadata.name) \(.metadata.generation // 0)"' | sort
}
# sc_snapshot NS PLURAL XR — the composite's spec and generation and what it
# composed, as one line: equal before and after means nothing drifted.
sc_snapshot() { printf '%s|%s' "$(sc_xr "$1" "$2" "$3" | jq -cS '{g: .metadata.generation, s: (.spec | del(.crossplane))}')" "$(sc_composed "$1" "$3" | tr '\n' ';')"; }

# sc_no_duplicates NS SVC ENV — one composite per configuration of SVC in ENV.
sc_no_duplicates() {
  local dup
  dup="$(kubectl -n "$1" get "$(sc_kinds)" -l "pacto.trianalab.io/service=$2,pacto.trianalab.io/environment=$3" -o json |
    jq -r '[.items[].metadata.labels["pacto.trianalab.io/configuration"]] | group_by(.) | map(select(length > 1) | .[0]) | join(",")')"
  [ -z "$dup" ] || sc_fail "$2 holds more than one composite in $3 for: $dup"
}

# sc_reconcile_noop NS PLURAL XR — a reconcile after Ready changes nothing:
# the adapter and Crossplane restart (each re-applies what it owns) and for a
# minute the composite's spec and generation and every composed object's
# generation stay as they were.
sc_reconcile_noop() {
  local before
  before="$(sc_snapshot "$@")"
  kubectl -n "$NS" rollout restart "deploy/$ADAPTER" deploy/crossplane >/dev/null
  sc_after_kill
  same() { [ "$(sc_snapshot "$@")" = "$before" ]; }
  always 20 same "$@" || sc_fail "a reconcile after Ready changed $1/$3: before $before, now $(sc_snapshot "$@")"
  pass "a reconcile of $1/$3 after Ready changed nothing"
}

# sc_kinds — every starter composite kind the installation serves, comma
# separated, for one kubectl get.
sc_kinds() {
  kubectl get compositeresourcedefinitions.apiextensions.crossplane.io -o json |
    jq -r --arg g "$GROUP" '[.items[] | select(.spec.group == $g) | "\(.spec.names.plural).\($g)"] | join(",")'
}

# sc_left NS SVC ENV — what is left of SVC in ENV in NS: composites and every
# object carrying its labels, one "KIND NAME" a line (the Pacto labelling
# contract every composed object carries).
sc_left() {
  local sel="pacto.trianalab.io/service=$2,pacto.trianalab.io/environment=$3" kinds
  kinds="$(sc_kinds)"
  { kubectl -n "$1" get "$kinds" -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"'
    kubectl -n "$1" get all,secrets,configmaps,pvc,networkpolicies,jobs,ingresses -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"'
    local k
    for k in helmreleases.helm.toolkit.fluxcd.io ocirepositories.source.toolkit.fluxcd.io certificates.cert-manager.io \
      gateways.gateway.networking.k8s.io httproutes.gateway.networking.k8s.io securitypolicies.gateway.envoyproxy.io \
      dnsendpoints.externaldns.k8s.io externalsecrets.external-secrets.io secretstores.external-secrets.io \
      opentelemetrycollectors.opentelemetry.io instrumentations.opentelemetry.io; do
      kubectl get "$k" -A -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"'
    done
    kubectl get schedules.velero.io,restores.velero.io -n velero -l "$sel" -o json 2>/dev/null | jq -r '.items[] | "\(.kind) \(.metadata.name)"'
  } | sort -u
}

# sc_kept_ref REF — a kept object's Kind[.group]/name as Kind/name, how
# sc_left and ownerReferences name it.
sc_kept_ref() { local kind="${1%%/*}"; echo "${kind%%.*}/${1#*/}"; }

# sc_kept_or_owned NS KEPT KIND NAME — KIND/NAME in NS is an object KEPT
# lists (Kind/name a line), or one a kept object owns through at most four
# owners (a Pod through its ReplicaSet, a volume claim through its cluster).
sc_kept_or_owned() {
  local ns="$1" kept="$2" ref="$3/$4" o owners release
  # A kept HelmRelease keeps the objects its chart installed (Flux labels
  # them with the release, not an owner reference).
  release="$(kubectl -n "$ns" get "$ref" -o jsonpath='{.metadata.labels.helm\.toolkit\.fluxcd\.io/name}' 2>/dev/null || true)"
  [ -z "$release" ] || ! grep -qxF -- "HelmRelease/$release" <<<"$kept" || return 0
  for _ in 1 2 3 4 5; do
    grep -qxF -- "$ref" <<<"$kept" && return 0
    owners="$(kubectl -n "$ns" get "$ref" -o jsonpath='{range .metadata.ownerReferences[*]}{.kind}/{.name}{"\n"}{end}' 2>/dev/null)" || return 1
    ref=""
    for o in $owners; do
      ! grep -qxF -- "$o" <<<"$kept" || return 0
      ref="$o"
    done
    [ -n "$ref" ] || return 1
  done
  return 1
}

# sc_retired NS SVC ENV OP — the retire provision OP concluded and nothing of
# SVC is left in ENV but exactly what OP's result lists as kept: no
# composite, and no object except the ones each delete with deletionPolicy
# Orphan (a stateful offering, whose data outlives a delete by design) lists
# under kept, and what those own. Every such delete lists what it keeps and
# a DATA_KEPT note names the delete-data that removes it, so nothing stays
# behind unnoticed; what it keeps no longer belongs to any composite.
sc_retired() {
  local ns="$1" svc="$2" env="$3" op="$4" plan orphaned kept left rest c
  plan="$(kubectl -n "$ns" get operation "$op" -o json)"
  orphaned="$(jq -r '[.status.plan.provision.changes[]? | select(.action == "delete" and .deletionPolicy == "Orphan") | .name] | join(" ")' <<<"$plan")"
  kept="$(jq -r '.status.plan.provision.changes[]? | select(.action == "delete" and .deletionPolicy == "Orphan") | .kept[]?' <<<"$plan" |
    while read -r c; do sc_kept_ref "$c"; done | sort -u)"
  for c in $(jq -r '.status.plan.provision.changes[]? | select(.action == "delete" and .deletionPolicy == "Orphan") | .configuration' <<<"$plan"); do
    jq -e --arg c "$c" 'any(.status.plan.provision.changes[]; .configuration == $c and .action == "delete" and (.kept | length) > 0)' <<<"$plan" >/dev/null \
      || sc_fail "the retire $ns/$op keeps the data of $c without listing it: $(jq -c '.status.plan.provision.changes' <<<"$plan")"
    jq -e --arg c "$c" 'any(.status.plan.provision.notes[]?; .code == "DATA_KEPT" and .configuration == $c and (.next | contains("--type delete-data")))' <<<"$plan" >/dev/null \
      || sc_fail "the retire $ns/$op names no delete-data for what $c keeps: $(jq -c '.status.plan.provision.notes' <<<"$plan")"
  done
  gone() {
    left="$(sc_left "$ns" "$svc" "$env")"
    local kinds k n
    kinds="$(sc_kinds)"
    [ -z "$(kubectl -n "$ns" get "$kinds" -l "pacto.trianalab.io/service=$svc,pacto.trianalab.io/environment=$env" -o name 2>/dev/null)" ] || return 1
    rest=""
    while read -r k n; do
      [ -z "$k" ] || sc_kept_or_owned "$ns" "$kept" "$k" "$n" || rest+="$k/$n;"
    done <<<"$left"
    [ -z "$rest" ]
  }
  eventually 100 gone || sc_fail "retiring $svc in $env left what its result does not list as kept: ${rest:-a composite} (kept: $(tr '\n' ' ' <<<"$kept"))"
  # The adapter pauses the composite before its Orphan delete, so no compose
  # puts back the ownerReferences the garbage collector strips; the strip
  # itself still lands a moment after the delete.
  local x owned
  # shellcheck disable=SC2329  # eventually runs it
  unowned() {
    owned="$(kubectl -n "$ns" get all,secrets,configmaps,pvc -l "crossplane.io/composite=$1" -o json | jq -r '.items[] | select(.metadata.ownerReferences // [] | any(.kind != "ReplicaSet" and .controller == true and (.apiVersion | startswith("'"$GROUP"'")))) | .metadata.name')"
    [ -z "$owned" ]
  }
  for x in $orphaned; do
    eventually 40 unowned "$x" || sc_fail "the orphaned objects of $x still belong to its deleted composite: $(tr '\n' ' ' <<<"$owned")"
  done
  pass "retiring $svc in $env left nothing${kept:+ but what its result lists as kept: $(tr '\n' ' ' <<<"$kept")}"
}

# sc_kept_configs NS OP — the configurations whose data the retire OP kept
# (its deletes with deletionPolicy Orphan), one a line.
sc_kept_configs() {
  kubectl -n "$1" get operation "$2" -o json |
    jq -r '.status.plan.provision.changes[]? | select(.action == "delete" and .deletionPolicy == "Orphan") | .configuration'
}

# SC_EV_PORT is the local port the Evidence Server is forwarded to, so the
# CLI reads the adapter's reports a delete-data plans from.
SC_EV_PORT="${SC_EV_PORT:-5679}"

# sc_delete_kept NS SVC ENV CONFIG... — what retiring each CONFIG of SVC in
# ENV kept is deleted: dave plans the delete-data, which lists what the
# adapter's signed report of the retire kept and waits for a person
# (DestructiveNeedsPerson), proposes it and carol approves it; once it
# concludes every object it listed is gone, and in the end nothing of SVC is
# left in ENV at all.
sc_delete_kept() {
  local ns="$1" svc="$2" env="$3" cfg plan out op kept k
  shift 3
  port_open "$SC_EV_PORT" || pf_tcp "$NS" svc/pacto-evidence "$SC_EV_PORT" 8686 >/dev/null
  APP_NS="$ns" approver dave
  for cfg in "$@"; do
    sc_ctx "$cfg" "$env" delete-data
    as_dave() {
      reg env KUBECONFIG="$(person dave "$ns")" PACTO_EVIDENCE_SOURCE_URL="http://127.0.0.1:$SC_EV_PORT" "$PACTO" delivery "$@" -n "$ns" \
        --stage "$svc-$env" --type delete-data --configuration "$cfg" --output-format json 2>&1
    }
    plan="$(as_dave plan)" || sc_fail "dave could not plan the delete-data of $cfg: $plan"
    kept="$(jq -r '.provision.changes[0].kept[]?' <<<"$plan")"
    [ -n "$kept" ] || sc_fail "the delete-data plan of $cfg lists nothing the retire kept: $plan"
    jq -e '.floor.human and any(.verdicts[]; .gate == "pacto.destructive" and .citation.code == "DestructiveNeedsPerson")' <<<"$plan" >/dev/null \
      || sc_fail "the delete-data of $cfg does not wait for a person: $(jq -c '{floor, verdicts}' <<<"$plan")"
    out="$(as_dave propose --reason "the kind run deletes what the retire kept")" || sc_fail "dave could not propose the delete-data of $cfg: $out"
    op="$(jq -r '.operation.metadata.name // empty' <<<"$out")"
    [ -n "$op" ] || sc_fail "proposing the delete-data of $cfg named no Operation: $out"
    APP_NS="$ns" settle "$op" || sc_fail "the delete-data $ns/$op never concluded: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
    [[ "$(outcome "$ns" "$op")" == Succeeded/* ]] || sc_fail "the delete-data $ns/$op concluded $(outcome "$ns" "$op"): $(field "$ns" "$op" reason)"
    kubectl -n "$ns" get operation "$op" -o json | jq -e '[.status.approvals[]? | select(.by == "carol" and .decision == "approve")] | length > 0' >/dev/null \
      || sc_fail "the delete-data $ns/$op ran with no approval by carol: $(kubectl -n "$ns" get operation "$op" -o jsonpath='{.status.approvals}' 2>&1)"
    kept_gone() {
      for k in $kept; do
        ! kubectl -n "$ns" get "$k" >/dev/null 2>&1 || return 1
      done
    }
    eventually 100 kept_gone || sc_fail "the delete-data $ns/$op left some of $(tr '\n' ' ' <<<"$kept")"
    pass "delete-data $ns/$op (dave proposed, carol approved) deleted what retiring $cfg kept: $(tr '\n' ' ' <<<"$kept")"
  done
  sc_ctx "$*" "$env" delete-data
  nothing_left() { [ -z "$(sc_left "$ns" "$svc" "$env")" ]; }
  eventually 100 nothing_left || sc_fail "once what the retire kept was deleted, $svc still has in $env: $(sc_left "$ns" "$svc" "$env" | tr '\n' ';')"
  pass "nothing of $svc is left in $env"
}

# --- DNS ----------------------------------------------------------------------------

# The test DNS: a zone for $DOMAIN served by CoreDNS from etcd in SC_DNSNS,
# written by the operator chart's own external-dns (provider coredns).
SC_DNSNS=net-dns
SC_BUSYBOX_IMG=busybox:1.37.0

# sc_dns_platform — the zone apps.e2e.test, served in $SC_DNSNS from etcd by
# CoreDNS, and external-dns writing DNSEndpoints into it. Sets SC_DNS_IP.
sc_dns_platform() {
  kubectl create namespace "$SC_DNSNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$SC_DNSNS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: etcd}
spec:
  selector: {matchLabels: {app: etcd}}
  template:
    metadata: {labels: {app: etcd}}
    spec:
      containers:
        - name: etcd
          image: registry.k8s.io/etcd:3.5.21-0
          command: [etcd, --data-dir=/tmp/etcd, --listen-client-urls=http://0.0.0.0:2379, --advertise-client-urls=http://etcd.$SC_DNSNS.svc:2379]
          ports: [{containerPort: 2379}]
---
apiVersion: v1
kind: Service
metadata: {name: etcd}
spec: {selector: {app: etcd}, ports: [{port: 2379}]}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: zone}
data:
  Corefile: |
    $DOMAIN:53 {
      etcd $DOMAIN {
        path /skydns
        endpoint http://etcd.$SC_DNSNS.svc:2379
      }
      errors
      log
    }
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: zone}
spec:
  selector: {matchLabels: {app: zone}}
  template:
    metadata: {labels: {app: zone}}
    spec:
      containers:
        - name: coredns
          image: registry.k8s.io/coredns/coredns:v1.12.1
          args: [-conf, /etc/coredns/Corefile]
          ports: [{containerPort: 53, protocol: UDP}, {containerPort: 53, protocol: TCP}]
          volumeMounts: [{name: zone, mountPath: /etc/coredns}]
      volumes: [{name: zone, configMap: {name: zone}}]
---
apiVersion: v1
kind: Service
metadata: {name: zone}
spec:
  selector: {app: zone}
  ports: [{name: dns, port: 53, protocol: UDP}, {name: dns-tcp, port: 53, protocol: TCP}]
YAML
  infra "roll out etcd and the zone's CoreDNS" kubectl -n "$SC_DNSNS" rollout status deploy/etcd deploy/zone --timeout=300s
  # The operator chart's own external-dns, its provider coredns reading the
  # zone's etcd from its environment.
  local etcd="http://etcd.$SC_DNSNS.svc:2379"
  if [ "${FS_ENV_KIND:-}" = vcluster ]; then
    # A produced member's release is the hub's member HelmRelease, which
    # Flux owns: its values change on the hub (platform.member.values).
    MEMBER_EXTRA="$(jq -c --arg u "$etcd" '. * {platform: {externalDNS: {install: true, provider: "coredns", env: [{name: "ETCD_URLS", value: $u}]}}}' <<<"$MEMBER_EXTRA")"
    member_values
    KUBECONFIG="$HUB_KUBECONFIG" helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values \
      --set-json "platform.member.values=$MEMBER_VALUES" --wait --timeout 300s >/dev/null \
      || sc_fail "the hub did not take platform.externalDNS (provider coredns) for the member"
  else
    helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values \
      --set platform.externalDNS.install=true --set platform.externalDNS.provider=coredns \
      --set 'platform.externalDNS.env[0].name=ETCD_URLS' --set "platform.externalDNS.env[0].value=$etcd" \
      --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with platform.externalDNS (provider coredns) did not roll out"
  fi
  eventually 200 hr_ready pacto-operator-external-dns \
    || sc_fail "the HelmRelease pacto-operator-external-dns never read Ready: $(kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
  kubectl -n external-dns rollout status deploy/external-dns --timeout=180s >/dev/null || sc_fail "the chart's external-dns is not Ready"
  SC_DNS_IP="$(kubectl -n "$SC_DNSNS" get svc zone -o jsonpath='{.spec.clusterIP}')"
  pass "the zone $DOMAIN is served at $SC_DNS_IP from etcd, the chart's external-dns (provider coredns) writes DNSEndpoints into it"
}

# sc_dns_resolve NAME — the A records of NAME in the zone, one per line, as a
# pod of the cluster resolves them; empty when NAME does not resolve.
sc_dns_resolve() {
  kubectl -n "$SC_DNSNS" run "dnsq-$RANDOM" --rm -i --restart=Never --quiet --image="$SC_BUSYBOX_IMG" --command -- \
    nslookup -type=A "$1" "$SC_DNS_IP" 2>/dev/null | awk -v n="$1" '$1 == "Name:" && $2 == n { f = 1; next } f && $1 == "Address:" { print $2 }' || true
}

# sc_dns_resolves NAME — NAME resolves to at least one address in the zone
# within three minutes.
sc_dns_resolves() {
  local got
  has() { got="$(sc_dns_resolve "$1")"; [ -n "$got" ]; }
  eventually 60 has "$1" || return 1
  pass "$1 resolves in the zone $DOMAIN to $(tr '\n' ' ' <<<"$got")"
}
