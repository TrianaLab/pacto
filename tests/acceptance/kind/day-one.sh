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
#   7. the repository holds a 2-line pacto.yaml and the 15-line caller pacto ci
#      init writes, both within budget;
#   8. pacto ci --publish publishes payments 1.0.0 with a derived publish
#      section, the image taken from the running workload, and the publish
#      job's keyless signature covers the bundle and the deploy artifact;
#   9. payments reads declared at 1.0.0, linked by its running image digest,
#      with no inferred row left and still no Pacto CR;
#  10. delivery turns on with the opt-in (profile platform, platform.flux.install): the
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
#      spec.verify in step 12; pacto block list --touched --relation managed
#      pages over exactly those Flux objects by cursor, one per page;
#  16. agent mode: the apiserver's audit log holds carol's approval, no write
#      by the agent's ServiceAccount (direct or impersonated) and no write by
#      the dashboard's ServiceAccount while the agent called /mcp, review
#      resources aside.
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

case "$MODE" in person | agent) ;; *) fail "DAY_ONE_MODE=$MODE: want person or agent" ;; esac

# --- agent mode: the MCP surface the agent drives ----------------------------
# The tool names live here and in agent_create_contract only, so renaming a
# tool is one edit. AGENT_FLEET_TOOLS must be listed before delivery is on,
# AGENT_TOOLS after it, and AGENT_WRITE_TOOLS is exactly the set of listed
# tools whose readOnlyHint is not true: the feedback report and the two
# delivery write tools an agent gets. The dashboard's /mcp is remote, so of
# the block tools it serves the reads and pacto_block_plan, which drafts a new
# contract and writes nothing; pacto_block_publish runs over stdio only. No
# tool may be named override or unfreeze.
AGENT_FLEET_TOOLS=(pacto_fleet_search pacto_fleet_get pacto_block_plan pacto_block_check)
AGENT_TOOLS=(pacto_fleet_search pacto_fleet_get pacto_block_plan pacto_block_check pacto_delivery_caller pacto_delivery_status)
AGENT_WRITE_TOOLS=(pacto_feedback pacto_delivery_cancel pacto_delivery_operation_propose)
AGENT_SA=day-one-agent
AGENT_USER="system:serviceaccount:agents:$AGENT_SA"
AGENT_TOKEN=
# agent NAME ARGS — one tool call as the agent over /mcp; prints its text
# answer, "ERROR: <text>" for a refusal, and records the tool in the run log.
agent() {
  echo "$1" >> "$WORK/agent-calls"
  mcp_tool "$MCP" "$AGENT_TOKEN" "$1" "$2"
}
# agent_ok NAME ARGS — agent, failing on a refusal or an empty answer.
agent_ok() {
  local out
  out="$(agent "$1" "$2")"
  [ -n "$out" ] && [[ "$out" != ERROR:* ]] || fail "$1 refused the agent or answered nothing: ${out:-empty}"
  echo "$out"
}
# agent_tool_list NAME... — tools/list as the agent: every NAME listed and no
# tool named override or unfreeze (any case); prints the list.
agent_tool_list() {
  local list names
  echo tools/list >> "$WORK/agent-calls"
  list="$(mcp_rpc "$MCP" "$AGENT_TOKEN" tools/list '{}')"
  names="$(jq -c '[.result.tools[]?.name] | sort' <<<"$list" 2>/dev/null || true)"
  [ -n "$names" ] && [ "$names" != "[]" ] || fail "tools/list answered the agent no tool: $list"
  jq -e '[.[] | select(test("override|unfreeze"; "i"))] == []' <<<"$names" >/dev/null || fail "the agent is offered an override or unfreeze tool: $names"
  local missing
  missing="$(jq -nc --argjson n "$names" '$ARGS.positional - $n' --args "$@")"
  [ "$missing" = "[]" ] || fail "tools/list does not offer the agent $missing: $names"
  echo "$list"
}
# agent_create_contract OWNER — the agent writes payments/pacto.yaml from the
# plan pacto_block_plan answers for a new service with only a name and an
# owner (kind service, start scratch): its declarations field is the
# pacto.yaml text, and a plan with no refusals is a contract that checks.
agent_create_contract() {
  local out doc
  out="$(agent_ok pacto_block_plan "$(jq -nc --arg o "$1" '{kind: "service", name: "payments", owner: $o, start: {scratch: {}}}')")"
  doc="$(jq -r '.declarations // empty' <<<"$out" 2>/dev/null || true)"
  [ -n "$doc" ] || fail "${AGENT_FLEET_TOOLS[2]} answered no pacto.yaml text for {name: payments, owner: $1}: $out"
  jq -e '(.refusals // []) == []' <<<"$out" >/dev/null || fail "${AGENT_FLEET_TOOLS[2]} refused the new contract: $out"
  printf '%s' "$doc" > "$REPO/payments/pacto.yaml"
}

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
  [ "$MODE" = agent ] || return 0
  # The agent's own token, for the dashboard and the cluster's own audience,
  # as the MCP docs tell an agent that proposes: a pacto-dashboard token alone
  # reads the fleet only and is offered no delivery tool.
  AGENT_TOKEN="$(kubectl -n agents create token "$AGENT_SA" --audience pacto-dashboard --audience "$API_AUD" --duration 1h)"
}
if [ "$MODE" = agent ]; then
  grep -qF '"url": "http://127.0.0.1:3000/mcp"' <<<"$NOTES" || { echo "$NOTES" >&2; fail "NOTES print no MCP client snippet for the dashboard's /mcp"; }
  # Platform setup: the agent's ServiceAccount reads staging and production
  # (view, and the chart's Pacto viewer role), never finance or orders, and
  # holds no write role.
  kubectl create namespace agents --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n agents create serviceaccount "$AGENT_SA" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for n in staging production; do
    for r in view pacto-operator-viewer; do
      kubectl -n "$n" create rolebinding "$AGENT_SA-$r" --clusterrole="$r" --serviceaccount="agents:$AGENT_SA" --dry-run=client -o yaml \
        | kubectl apply -f - >/dev/null
    done
  done
  API_AUD="$(kubectl -n agents create token "$AGENT_SA" --duration 10m |
    jq -rR 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson | .aud[0]')"
  [ -n "$API_AUD" ] || fail "could not read the cluster's API audience from a ServiceAccount token"
  pass "platform setup: agents/$AGENT_SA reads staging and production through view and pacto-operator-viewer"
fi
sign_in
T0=$SECONDS
pass "signed in with the token NOTES mint for pacto-viewer"
if [ "$MODE" = agent ]; then
  MCP="$DASH/mcp"
  : > "$WORK/agent-calls"
  # Fixed six-digit fractions, as the audit log writes requestReceivedTimestamp.
  AGENT_T0="$(date -u +%Y-%m-%dT%H:%M:%S.000000Z)"
  agent_tool_list "${AGENT_FLEET_TOOLS[@]}" >/dev/null
  pass "the agent's tools/list at $MCP offers ${AGENT_FLEET_TOOLS[*]} and no override or unfreeze tool"
fi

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
if [ "$MODE" = agent ]; then
  # agent_search TEXT — pacto_fleet_search as the agent; fails on an answer
  # with no asOf or completeness.
  agent_search() {
    local out
    out="$(agent_ok pacto_fleet_search "$(jq -nc --arg t "$1" '{text: $t}')")"
    jq -e '.meta.asOf and .meta.completeness' >/dev/null <<<"$out" || fail "${AGENT_FLEET_TOOLS[0]} carries no asOf or completeness: $out"
    echo "$out"
  }
  agent_sees_inferred() {
    agent_search payments | jq -e 'any(.services[]; .name == "k8s:staging/Deployment/payments" and .declaration == "inferred")' >/dev/null
  }
  eventually 20 agent_sees_inferred || fail "${AGENT_FLEET_TOOLS[0]} never named payments inferred to the agent: $(agent_search payments)"
  SEARCH="$(agent_search payments)"
  # The negative control: the viewer above sees finance/ledger, the agent,
  # with no grant in finance, never does.
  LEDGER="$(agent_search ledger)"
  jq -e '.services == [] and ((.externals // []) == [])' <<<"$LEDGER" >/dev/null || fail "the agent sees ledger, in finance: $LEDGER"
  pass "the agent's ${AGENT_FLEET_TOOLS[0]} names payments inferred (asOf $(jq -r .meta.asOf <<<"$SEARCH"), completeness $(jq -r .meta.completeness <<<"$SEARCH")) and finds no ledger, which the viewer sees in finance"
fi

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
if [ "$MODE" = agent ]; then
  agent_create_contract team-payments
else
  printf 'service:\n  {name: payments, owner: {team: team-payments}}\n' > "$REPO/payments/pacto.yaml"
fi
"$PACTO" ci init "$REPO" >/dev/null || fail "pacto ci init failed"
# The example shows a release build's pin as a placeholder; this pacto pins the major.
unpin() { sed -E 's#(uses: trianalab/pacto@).*#\1REF#' "$1"; }
cmp -s <(unpin "$REPO/.github/workflows/pacto.yml") <(unpin "$_PACTO_ROOT/examples/ci/github/pacto.yml") \
  || fail "the caller pacto ci init wrote differs from examples/ci/github/pacto.yml"
budget contract "$REPO/payments/pacto.yaml"
budget caller "$REPO/.github/workflows/pacto.yml"
# MCP has no tool for pacto ci init: a person runs it once per repository,
# and it is no step the developer repeats.
[ "$MODE" = person ] || pass "the agent wrote payments/pacto.yaml from ${AGENT_FLEET_TOOLS[2]} with no refusal; the caller is the file a person's one pacto ci init writes"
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
# action's sign-key input (action.yml), as this rerun does.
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
if [ "$MODE" = agent ]; then
  agent_sees_declared() {
    agent_ok pacto_fleet_get '{"service":"payments","detail":"full"}' | jq -e '.meta.asOf and .meta.completeness
      and .service.declaration == "declared" and any(.revisions[]; .version == "1.0.0")' >/dev/null
  }
  eventually 30 agent_sees_declared || fail "${AGENT_FLEET_TOOLS[1]} never read payments declared at 1.0.0 for the agent: $(agent ${AGENT_FLEET_TOOLS[1]} '{"service":"payments"}')"
  pass "the agent's ${AGENT_FLEET_TOOLS[1]} reads payments declared at 1.0.0, with asOf and completeness"
fi

section "STEP 10: delivery on with the opt-in: profile platform and its Flux"
# No recorder key: with delivery.recorder.enabled unset, profile platform and no
# signing method, the recorder stays off (values.yaml), and the publisher rule
# derived from delivery.publishers.registry needs none. The rest are harness
# keys (budgetcheck harnessKeys): the images, the plain-HTTP registry, the
# private Sigstore root, the namespaces it is copied to and time.
DNS=pacto-delivery
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set profile=platform --set platform.flux.install=true \
  --set delivery.publishers.registry=ghcr.io/acme --set-file delivery.publishers.trustedRoot="$KEYDIR/trusted_root.json" \
  --set "delivery.publishers.trustedRootNamespaces={staging,production}" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --wait --timeout 300s >/dev/null || fail "helm upgrade pacto with profile platform and its Flux did not roll out"
OPTIN="$(helm get values pacto -n "$NS" -o json | "$BUDGET" values)" || fail "$OPTIN"
[ "$OPTIN" = "budget: observation values 0, delivery values 1 (registry), opt-in profile=platform platform.flux.install=true" ] \
  || fail "the opt-in reads another budget: $OPTIN"
pass "$OPTIN"
dl_args="$(kubectl -n "$DNS" get deploy pacto-operator-delivery -o json | jq -c '[.spec.template.spec.containers[].args[]?]')"
jq -e 'index("--publishers-registry=ghcr.io/acme")' <<<"$dl_args" >/dev/null \
  || fail "the promoter does not judge publishers against the rule derived from ghcr.io/acme: $dl_args"
[ -z "$(kubectl -n "$DNS" get deploy -l app.kubernetes.io/component=delivery-recorder -o name 2>/dev/null)" ] \
  || fail "a recorder runs with no signing method"
# The operator, after helm's wait, rolls the dashboard out again with the
# delivery namespace; signing in before that loses the forward.
dash_has_delivery() {
  kubectl -n "$NS" get deploy pacto-dashboard -o json \
    | jq -e --arg n "$DNS" 'any(.spec.template.spec.containers[0].env[]?; .name == "PACTO_DASHBOARD_DELIVERY_NAMESPACE" and .value == $n)' >/dev/null
}
eventually 40 dash_has_delivery || fail "the operator never gave the dashboard the delivery namespace $DNS"
sign_in
pass "the promoter runs with --publishers-registry=ghcr.io/acme and no recorder"
if [ "$MODE" = agent ]; then
  CALLER="$(agent_ok pacto_delivery_caller '{}')"
  jq -e --arg u "$AGENT_USER" '.user == $u and .class == "agent" and .classSource == "service-account"' <<<"$CALLER" >/dev/null \
    || fail "pacto_delivery_caller does not read $AGENT_USER as class agent by ServiceAccount: $CALLER"
  TOOLS="$(agent_tool_list "${AGENT_TOOLS[@]}")"
  WRITES="$(jq -c '[.result.tools[] | select((.annotations.readOnlyHint // false) | not) | .name] | sort' <<<"$TOOLS")"
  WANT_WRITES="$(jq -nc '$ARGS.positional | sort' --args "${AGENT_WRITE_TOOLS[@]}")"
  [ "$WRITES" = "$WANT_WRITES" ] || fail "the agent's write tools are $WRITES, want exactly $WANT_WRITES"
  pass "the agent is $AGENT_USER, class agent by ServiceAccount; it is offered ${AGENT_TOOLS[*]}, no override or unfreeze tool, and the write tools $WRITES"
fi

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
if [ "$MODE" = agent ]; then
  # agent_status SERVICE NAMESPACE — pacto_delivery_status as the agent, in
  # the one namespace it names (its grants are per namespace); fails on an
  # answer with no asOf or completeness.
  agent_status() {
    local out
    out="$(agent_ok pacto_delivery_status "$(jq -nc --arg s "$1" --arg n "$2" '{service: $s, namespace: $n}')")"
    jq -e '.asOf and .completeness' >/dev/null <<<"$out" || fail "pacto_delivery_status carries no asOf or completeness: $out"
    echo "$out"
  }
  agent_sees_held() { agent_status payments "$1" | jq -e --arg s "payments-$1" 'any(.stages[]; .stage == $s and .held > 0)' >/dev/null; }
  eventually 30 agent_sees_held staging || fail "pacto_delivery_status never showed the agent the held promote of payments-staging: $(agent_status payments staging)"
  echo "  the agent's pacto_delivery_status shows the promote of payments-staging held for a person"
  # Both write tools the agent is offered are refused: it holds view only.
  PROPOSAL="$(jq -nc --arg d "$DEPLOY" '{namespace: "staging", stage: "payments-staging", to: $d,
    reason: "day-one: the agent asks for what carol decides", on_behalf_of: "dana"}')"
  PLANNED="$(agent_ok pacto_delivery_operation_plan "$PROPOSAL")"
  INTENT="$(jq -r '.intentDigest // empty' <<<"$PLANNED")"
  [ -n "$INTENT" ] || fail "the agent's plan of a promote in staging has no intent digest: $PLANNED"
  REFUSED="$(agent pacto_delivery_operation_propose "$(jq -c --arg i "$INTENT" '. + {intent_digest: $i, name: "day-one-agent-promote"}' <<<"$PROPOSAL")")"
  [[ "$REFUSED" == ERROR:*forbidden* ]] || fail "pacto_delivery_operation_propose was not refused to the agent as forbidden: $REFUSED"
  ! kubectl -n staging get operation day-one-agent-promote >/dev/null 2>&1 || fail "the agent's refused proposal left staging/day-one-agent-promote"
  echo "  refused propose: $(tr -s "\n " " " <<<"${REFUSED:0:300}")"
  REFUSED="$(agent pacto_delivery_cancel "$(jq -nc --arg o "$OP" '{namespace: "staging", name: $o}')")"
  [[ "$REFUSED" == ERROR:*forbidden* ]] || fail "pacto_delivery_cancel of staging/$OP was not refused to the agent as forbidden: $REFUSED"
  held staging "$OP" || fail "staging/$OP is no longer held after the agent's refused cancel: $(field staging "$OP" phase)"
  echo "  refused cancel: $(tr -s "\n " " " <<<"${REFUSED:0:300}")"
fi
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
if [ "$MODE" = agent ]; then
  STATUS="$(agent_status payments staging)"
else
  # The CLI reads the version from the deploy artifact, so it reaches the
  # registry as the cluster does.
  STATUS="$(KUBECONFIG="$(person_kubeconfig carol team-payments)" reg "$PACTO" delivery status --service payments -n staging --output-format json)" \
    || fail "pacto delivery status failed as carol: $STATUS"
fi
jq -e --arg d "$DEPLOY" '.completeness and any(.stages[]; .stage == "payments-staging" and .version == "1.0.0" and .verified and .pointer == $d)' \
  <<<"$STATUS" >/dev/null || fail "the $MODE's delivery status does not read payments-staging at 1.0.0 verified: $STATUS"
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
if [ "$MODE" = agent ]; then
  eventually 30 agent_sees_held production || fail "pacto_delivery_status never showed the agent the held promote of payments-production: $(agent_status payments production)"
  # Nothing in finance reaches the agent through delivery either.
  LEDGER="$(agent pacto_delivery_status '{"service":"ledger","namespace":"finance"}')"
  [[ "$LEDGER" == ERROR:*forbidden* ]] || fail "the agent's delivery status in finance was not refused as forbidden: $LEDGER"
  AGENT_T1="$(date -u +%Y-%m-%dT%H:%M:%S.999999Z)"
  echo "  the agent's pacto_delivery_status shows payments-production held and nothing of ledger or finance"
fi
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
# pacto block list --touched --relation managed lists those Flux objects one
# page at a time, read with the caller's own credentials, each page naming the
# next by its cursor until the last.
WANT_TOUCHED="$(for r in ocirepositories.source.toolkit.fluxcd.io kustomizations.kustomize.toolkit.fluxcd.io helmreleases.helm.toolkit.fluxcd.io; do
    kubectl get "$r" -A -o json 2>/dev/null || echo '{"items": []}' # a resource not installed holds nothing Pacto wrote
  done | jq -sc '[.[].items[] | select(.metadata.labels["delivery.pacto.trianalab.io/managed-by"] == "pacto" or (.metadata.labels["app.kubernetes.io/managed-by"] // "" | IN("pacto", "pacto-operator")))
      | "\(.kind) \(.metadata.namespace)/\(.metadata.name)"] | sort')"
GOT_TOUCHED="[]" cursor="" pages=0
while :; do
  page="$("$PACTO" block list --touched --relation managed --limit 1 ${cursor:+--cursor "$cursor"} -o json)" || fail "pacto block list --touched failed: $page"
  jq -e '(.objects | length) <= 1 and all(.objects[]; .relation == "managed")' <<<"$page" >/dev/null || fail "a touched page holds more than one object or one not managed: $page"
  GOT_TOUCHED="$(jq -c --argjson got "$GOT_TOUCHED" '$got + [.objects[] | "\(.gvk.kind) \(.namespace)/\(.name)"]' <<<"$page")"
  pages=$((pages + 1))
  cursor="$(jq -r '.next // empty' <<<"$page")"
  [ -n "$cursor" ] || break
  [ "$pages" -lt 500 ] || fail "pacto block list --touched never reached its last page"
done
GOT_TOUCHED="$(jq -c sort <<<"$GOT_TOUCHED")"
[ "$(jq length <<<"$WANT_TOUCHED")" -ge 2 ] || fail "too few promoter objects to page: $WANT_TOUCHED"
[ "$GOT_TOUCHED" = "$WANT_TOUCHED" ] || fail "the touched pages list $GOT_TOUCHED, the cluster holds $WANT_TOUCHED"
pass "pacto block list --touched --relation managed paged $pages times by cursor over the $(jq length <<<"$WANT_TOUCHED") Flux objects Pacto manages ($(jq -r '.partial // "complete"' <<<"$page"))"

[ "$MODE" = agent ] || exit 0
section "STEP 16: the audit log: the agent wrote nothing, and nobody wrote for it"
docker exec "${CLUSTER}-control-plane" cat /var/log/kubernetes/audit/audit.log > "$WORK/audit.log" || fail "could not read the apiserver's audit log"
[ -s "$WORK/audit.log" ] || fail "the apiserver's audit log is empty"
# A 2xx write; the review resources persist nothing, and the dashboard creates
# them as the caller.
WRITE_2XX='select((.verb | IN("create", "update", "patch", "delete", "deletecollection"))
  and (.responseStatus.code // 0) >= 200 and (.responseStatus.code // 0) < 300)'
NOT_REVIEW='select((.objectRef.resource // "") | IN("selfsubjectaccessreviews", "subjectaccessreviews", "selfsubjectreviews", "tokenreviews") | not)'
# approve writes through the admin certificate as carol.
# A create carries no object name in its URL, so the namespace names it.
CAROL="$(jq -r "$WRITE_2XX"' | select(.verb == "create" and .objectRef.resource == "approvals"
  and (.impersonatedUser.username // .user.username) == "carol") | .objectRef.namespace' "$WORK/audit.log" | head -n 1)"
[ -n "$CAROL" ] || fail "the audit log holds no create of carol's approval, so it cannot show what the agent did"
AGENT_WRITES="$(jq -c --arg u "$AGENT_USER" "$WRITE_2XX | $NOT_REVIEW"' | select(.user.username == $u or .impersonatedUser.username == $u)
  | {verb, resource: .objectRef.resource, namespace: .objectRef.namespace, name: .objectRef.name, user: .user.username, as: .impersonatedUser.username}' "$WORK/audit.log")"
[ -z "$AGENT_WRITES" ] || fail "the agent $AGENT_USER wrote cluster objects: $AGENT_WRITES"
DASH_SA="system:serviceaccount:$NS:pacto-dashboard"
DASH_WRITES="$(jq -c --arg u "$DASH_SA" --arg t0 "$AGENT_T0" --arg t1 "$AGENT_T1" "$WRITE_2XX | $NOT_REVIEW"' | select(.user.username == $u
  and .requestReceivedTimestamp >= $t0 and .requestReceivedTimestamp <= $t1)
  | {verb, resource: .objectRef.resource, namespace: .objectRef.namespace, name: .objectRef.name, at: .requestReceivedTimestamp}' "$WORK/audit.log")"
[ -z "$DASH_WRITES" ] || fail "the dashboard's $DASH_SA wrote cluster objects while the agent called /mcp ($AGENT_T0 to $AGENT_T1): $DASH_WRITES"
CALLS="$(sort -u "$WORK/agent-calls" | tr '\n' ' ' | sed 's/ $//')"
pass "the audit log ($(wc -l < "$WORK/audit.log" | tr -d ' ') writes) holds carol's approval in $CAROL, no write by $AGENT_USER and none by $DASH_SA from $AGENT_T0 to $AGENT_T1; the agent called $CALLS"
