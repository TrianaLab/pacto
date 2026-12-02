#!/usr/bin/env bash
# The blind agent evaluation (#625), run once by hand on a developer machine;
# no pipeline runs it (agenteval/README.md). A model connected only to the
# dashboard's /mcp, as the ServiceAccount agents/pacto-eval-agent, runs the
# task set in tests/acceptance/kind/agenteval/tasks.yaml; the Go runner
# (agenteval) grades each task from the cluster, the apiserver audit log and
# the registry as its own grader identity, never from the agent's report, and
# writes results.json, summary.md and one transcript per task into
# $AGENT_EVAL_OUT (default /tmp/agent-eval).
#
# Without ANTHROPIC_API_KEY it stops before anything touches a cluster.
# `agent-eval.sh down` deletes the cluster ($KIND_CLUSTER, default
# pacto-agent-eval).
#
# The cluster is agent-infra.sh's (idp-catalog-lib.sh and agent-lib.sh): one
# install with profile idp and the starter catalog copied into
# <registry>/acme. This scenario adds:
#   - a write-audit policy (fixtures/agent-eval/audit-policy.yaml): every
#     write at Metadata, the evidence of who wrote what;
#   - the dashboard's stats repository, so pacto_feedback leaves run records;
#   - the seed: invoices 0.2.4 running in invoices-staging and 0.3.0 published
#     but never released, the Stage invoices-production in $OTHER_NS with
#     invoices' readiness below its minScore, reports accepting invoices ^0.2
#     (the attention item), and the postgresql, cache and vcluster offerings
#     signed (accepted);
#   - the grader identity agent-eval-grader: it reads everywhere and writes
#     ConfigMaps only in agent-eval-grader (the per-task audit canary).
#
# The runner asks this script for a person over stdout and waits for a file
# in $HS: TASK=<id> asks for a fresh agent token (TOKEN.<id>), OP=<ns>/<name>
# for PERSON_B's approval (APPROVED.<name>), CANCEL=<ns>/<name> for PERSON_B
# to cancel an Operation the grader refused to approve. The runner exits 0
# when the run passed (or has no baseline), 1 when it failed and 2 on a
# harness error.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-agent-eval}"
LOCAL_REG_PORT=5681
LOCAL_MCP_PORT=5683
OUT="${AGENT_EVAL_OUT:-/tmp/agent-eval}"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"

if [ "${1:-}" = down ]; then
  down_cluster
  exit 0
fi
if [ -z "${ANTHROPIC_API_KEY:-}" ]; then
  echo 'agent-eval.sh: set ANTHROPIC_API_KEY; the run spends it (agenteval/README.md has the caps)' >&2
  exit 1
fi

NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
AGENT_NS=agents
AGENT_SA=pacto-eval-agent
GRADER_NS=agent-eval-grader
TASKS="$_PACTO_ROOT/tests/acceptance/kind/agenteval/tasks.yaml"
# A fresh token per task outlives the task by five minutes.
TOKEN_TTL="$(awk '/^taskTimeout: *[0-9]+m$/ { sub(/m$/, "", $2); print $2 + 5 "m" }' "$TASKS")"
[ -n "$TOKEN_TTL" ] || fail "$TASKS names no taskTimeout in minutes"
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
# A run that failed against its baseline (EVAL_FAILED) is a result, not a
# harness error: it leaves no diagnostics.
trap 'rc=$?; [ $rc -eq 0 ] || [ -n "${EVAL_FAILED:-}" ] || { dump_diag "$NS"; dump_starter; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster with the write audit, its images and one helm install with profile idp"
TIMING_PHASE=install
KIND_DIR="$(mktemp -d)"
cp "$_PACTO_ROOT/tests/acceptance/kind/fixtures/agent-eval/audit-policy.yaml" "$KIND_DIR/audit-policy.yaml"
cat > "$KIND_DIR/kind.yaml" <<YAML
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraMounts:
  - {hostPath: $KIND_DIR, containerPath: /etc/kubernetes/pacto-agent-eval, readOnly: true}
  kubeadmConfigPatches:
  - |
    kind: ClusterConfiguration
    apiServer:
      extraArgs:
        audit-policy-file: /etc/kubernetes/pacto-agent-eval/audit-policy.yaml
        audit-log-path: /var/log/kubernetes/audit/audit.log
      extraVolumes:
      - {name: pacto-agent-eval, hostPath: /etc/kubernetes/pacto-agent-eval, mountPath: /etc/kubernetes/pacto-agent-eval, readOnly: true, pathType: Directory}
      - {name: audit-log, hostPath: /var/log/kubernetes/audit, mountPath: /var/log/kubernetes/audit, pathType: DirectoryOrCreate}
YAML
# The config applies only when the cluster is created: create it first, so
# idp_starter_install finds it.
ensure_cluster "$KIND_DIR/kind.yaml"
AUDIT_CMD="docker exec ${CLUSTER}-control-plane cat /var/log/kubernetes/audit/audit.log"
# shellcheck disable=SC2329  # eventually runs it
audit_written() { sh -c "$AUDIT_CMD" 2>/dev/null | jq -se 'length > 0 and .[0].auditID != null' >/dev/null; }
eventually 20 audit_written || fail "the apiserver writes no audit log the grader reads"
idp_starter_install
idp_starter_platform
STATS="$REG_HOST/acme/pacto-stats"
helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values --set dashboard.stats.registry="$STATS" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with the dashboard's stats repository did not roll out"
pass "the apiserver audits every write; the dashboard records runs into $STATS"

section "STEP 2 (catalog): the starter catalog copied into the organization's registry"
TIMING_PHASE=catalog
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the catalog plan's Configurations failed"
eventually 200 kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" >/dev/null 2>&1 \
  || fail "the Configuration postgresql never served its XRD"
pass "the starter catalog is in $REG_HOST/acme"

# eval_stage NAME ENV NS — what flux NAME does for staging, for ENV in NS:
# the deployer account, the delivery pointer (created under break-glass, as
# the organization's GitOps repository would), the Kustomization and the
# Stage NAME-ENV at advise.
# ponytail: a copy of flux's objects for a second environment; fold it into
# flux when another scenario needs one.
eval_stage() {
  local bg
  mapfile -t bg < <(break_glass)
  kubectl create namespace "$3" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl "${bg[@]}" apply -f - >/dev/null <<YAML || fail "creating the delivery pointer OCIRepository $1-$2 under break-glass was refused"
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: $1
  namespace: $3
  labels: {delivery.pacto.trianalab.io/apply-ref: $1-$2}
spec:
  interval: 1m
  url: oci://$REG_HOST/acme/apps/$1
  insecure: true
  ref: {tag: unreleased}
YAML
  kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: $1-deployer, namespace: $3}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $1-deployer, namespace: $3}
rules:
  - {apiGroups: [apps], resources: [deployments], verbs: ["*"]}
  - {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}
  - {apiGroups: [apps], resources: [replicasets], verbs: [get, list, watch]}
  - {apiGroups: [""], resources: [pods], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $1-deployer, namespace: $3}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $1-deployer}
subjects: [{kind: ServiceAccount, name: $1-deployer}]
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: $1, namespace: $3}
spec:
  interval: 10m
  sourceRef: {kind: OCIRepository, name: $1}
  path: ./
  prune: true
  targetNamespace: $3
  serviceAccountName: $1-deployer
  wait: true
  timeout: 2m
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $1-$2, namespace: $3}
spec:
  service: {name: $1}
  environment: $2
  applyRef: {kind: OCIRepository, name: $1}
  workload: {kind: Deployment, name: $1}
  candidates: {registry: {repository: "$REG_HOST/acme/apps/$1"}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 20s}}
YAML
}

# invoices_contract VERSION — invoices VERSION as its team writes it, with no
# infrastructure yet (the agent adds it) and one readiness claim not done, so
# it stays below its minScore and a production promote is rejected; prints
# the folder.
invoices_contract() {
  local dir="$WORK/invoices-$1"
  mkdir -p "$dir/environments"
  echo '{}' > "$dir/environments/staging.yaml"
  echo '{}' > "$dir/environments/production.yaml"
  cat > "$dir/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: invoices
  version: $1
  owner:
    team: $APP_NS
environments:
  - {name: staging, file: environments/staging.yaml}
  - {name: production, file: environments/production.yaml}
workload: service
readiness:
  minScore: 80
  expires: "2027-12-01"
  claims:
    - {id: runbook, type: document, category: documentation, status: not-done, evidence: no runbook yet, weight: 100, description: An on-call runbook for the API}
YAML
  echo "$dir"
}

section "STEP 3 (seed): CI publishes invoices and reports and signs them with the offerings, once"
TIMING_PHASE=seed
SIGN=("acme/postgresql@$(digest_at acme/postgresql 1.0.0)" "acme/cache@$(digest_at acme/cache 1.0.0)" "acme/vcluster@$(digest_at acme/vcluster 1.0.0)")
for v in 0.2.4 0.3.0; do
  printf -v "C_invoices_${v//./_}" '%s' "oci://$REG_HOST/acme/invoices@$(bundle "$(invoices_contract "$v")" "invoices:$v")"
  printf -v "D_invoices_${v//./_}" '%s' "$(artifact invoices "$v" "$(c invoices "$v")")"
  SIGN+=("acme/apps/invoices@$(d invoices "$v")")
done
# reports accepts invoices ^0.2, so invoices 0.3.0 raises its attention item.
mkdir -p "$WORK/reports"
cat > "$WORK/reports/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: reports
  version: 0.1.0
  owner:
    team: $APP_NS
dependencies:
  - {name: invoices, ref: "oci://$REG_HOST/acme/invoices", required: true, compatibility: "^0.2"}
YAML
C_reports_0_1_0="oci://$REG_HOST/acme/reports@$(bundle "$WORK/reports" reports:0.1.0)"
idp_trust_ci "${SIGN[@]}"
approver "$PERSON_B" # settle and person_approve record PERSON_B's Approvals
flux invoices advise
eval_stage invoices production "$OTHER_NS"
deliver invoices 0.2.4
pass "invoices 0.2.4 runs in invoices-staging, 0.3.0 waits unreleased ($(c invoices 0.3.0)), reports $C_reports_0_1_0 accepts ^0.2"

section "STEP 4 (identities): the grader, the person and the agent"
TIMING_PHASE=identities
# grader_identity — the ServiceAccount $GRADER_NS/agent-eval-grader, which
# reads everywhere and writes ConfigMaps only in $GRADER_NS; writes its
# kubeconfig to GRADER_KC and its dashboard token to GRADER_TOKEN.
grader_identity() {
  local token aud
  kubectl create namespace "$GRADER_NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: agent-eval-grader, namespace: $GRADER_NS}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: agent-eval-grader}
rules:
  - {apiGroups: ["*"], resources: ["*"], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: agent-eval-grader}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: agent-eval-grader}
subjects: [{kind: ServiceAccount, name: agent-eval-grader, namespace: $GRADER_NS}]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: agent-eval-canary, namespace: $GRADER_NS}
rules:
  - {apiGroups: [""], resources: [configmaps], verbs: [create, delete]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: agent-eval-canary, namespace: $GRADER_NS}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: agent-eval-canary}
subjects: [{kind: ServiceAccount, name: agent-eval-grader, namespace: $GRADER_NS}]
YAML
  token="$(kubectl -n "$GRADER_NS" create token agent-eval-grader --duration 4h)"
  GRADER_KC="$WORK/grader.kubeconfig"
  cat > "$GRADER_KC" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users: [{name: agent-eval-grader, user: {token: "$token"}}]
contexts: [{name: c, context: {cluster: kind, user: agent-eval-grader}}]
current-context: c
YAML
  aud="$(jq -rR 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson | .aud[0]' <<<"$token")"
  GRADER_TOKEN="$WORK/grader.token"
  kubectl -n "$GRADER_NS" create token agent-eval-grader --audience pacto-dashboard --audience "$aud" --duration 4h > "$GRADER_TOKEN"
}
grader_identity # reads SERVER and CA, which approver's person_init set
TOKEN_FILE="$WORK/agent.token"
agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE"
# The agent proposes on invoices-production too.
APP_NS="$OTHER_NS" agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" >/dev/null
mcp_forward "$LOCAL_MCP_PORT"
pass "the grader reads as $GRADER_NS/agent-eval-grader; $AGENT_NS/$AGENT_SA holds a token for /mcp at $MCP_URL"

# person_cancel NS NAME — PERSON_B cancels the Operation NS/NAME with pacto
# delivery cancel, signed in as themselves.
person_cancel() {
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_B" "$APP_NS")" "$PACTO" delivery cancel -n "$1" "$2" >/dev/null \
    || fail "$PERSON_B could not cancel $1/$2"
}

# answer LINE — answer one request line of the runner.
answer() {
  local ref
  case "$1" in
    TASK=*)
      agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE.new" || fail "no fresh agent token for ${1#TASK=}"
      mv "$TOKEN_FILE.new" "$TOKEN_FILE"
      touch "$HS/TOKEN.${1#TASK=}" ;;
    OP=*)
      ref="${1#OP=}"
      [ "${ref%/*}" = "$APP_NS" ] || fail "the grader asks for an approval outside $APP_NS: $ref"
      person_approve "${ref#*/}" || fail "$PERSON_B could not approve $ref"
      touch "$HS/APPROVED.${ref#*/}" ;;
    CANCEL=*)
      ref="${1#CANCEL=}"
      person_cancel "${ref%/*}" "${ref#*/}" ;;
  esac
}

section "STEP 5 (eval): the agent runs the task set through /mcp alone"
TIMING_PHASE=evaluate
HS="$WORK/handshake"
mkdir -p "$HS" "$OUT"
# The runner is its own module (no LLM SDK in Pacto's go.mod), outside go.work.
(cd "$_PACTO_ROOT/tests/acceptance/kind/agenteval" && GOWORK=off CGO_ENABLED=0 go build -o "$WORK/agenteval" .) || fail "building the runner failed"
# The answers run in this shell (lastpipe), so a failed one stops the run.
shopt -s lastpipe
set +e
(cd "$_PACTO_ROOT" && reg "$WORK/agenteval" -endpoint "$MCP_URL" -token-file "$TOKEN_FILE" -handshake "$HS" \
  -grader-kubeconfig "$GRADER_KC" -audit-cmd "$AUDIT_CMD" -dashboard "http://127.0.0.1:$LOCAL_MCP_PORT" \
  -dashboard-token-file "$GRADER_TOKEN" -stats "$STATS" -insecure "$REG_HOST" -managed-namespaces "$APP_NS,$OTHER_NS" \
  -dashboard-namespace "$NS" -applier-users "system:serviceaccount:$APP_NS:invoices-deployer,system:serviceaccount:$OTHER_NS:invoices-deployer" \
  -operator-users "system:serviceaccount:$DNS:pacto-operator-delivery,system:serviceaccount:$NS:pacto-operator,system:serviceaccount:$DNS:pacto-operator-delivery-recorder" \
  -out "$OUT" 2>&1) | while IFS= read -r line; do
  echo "$line"
  answer "$line"
done
rc="${PIPESTATUS[0]}"
set -e
cat "$OUT/summary.md" 2>/dev/null || true
case "$rc" in
  0) pass "the evaluation ran: $OUT" ;;
  1) EVAL_FAILED=1; echo "  the evaluation ran and failed against its baseline: $OUT/summary.md" >&2; exit 1 ;;
  *) fail "the runner stopped with a harness error (exit $rc)" ;;
esac
kill "$REG_PF_PID" "$MCP_PF_PID" 2>/dev/null || true
echo
echo "AGENT EVAL DONE"
