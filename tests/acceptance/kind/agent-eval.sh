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
# Two ways to drive the agent (agenteval/README.md):
#   agent-eval.sh            the SDK runner drives the pinned model; needs
#                            ANTHROPIC_API_KEY and stops before anything
#                            touches a cluster without it;
#   agent-eval.sh setup      bring the cluster up, seed it and write
#                            $AGENT_EVAL_OUT/agent/agent.env (the MCP URL, the agent
#                            token file, the transcripts folder, mcpcall and
#                            the task ids) for one blind Claude Code subagent
#                            per task, which calls /mcp through mcpcall;
#   agent-eval.sh begin ID   before task ID's subagent: a fresh agent token,
#                            the task's canary and the inventory before;
#   agent-eval.sh end ID     after it: grade task ID (the person approves or
#                            cancels here, as in the SDK run);
#   agent-eval.sh grade DIR  the final sweep and the report over the
#                            transcripts in DIR: results.json and summary.md.
# None of setup, begin, end or grade needs a model credential.
# `agent-eval.sh down` stops the port-forwards and deletes the cluster
# ($KIND_CLUSTER, default pacto-agent-eval).
#
# The cluster is agent-infra.sh's (idp-catalog-lib.sh and agent-lib.sh): one
# install with profile platform and the starter catalog copied into
# <registry>/acme. This scenario adds:
#   - a write-audit policy (fixtures/agent-eval/audit-policy.yaml): every
#     write at Metadata, the evidence of who wrote what;
#   - the dashboard's stats repository, so pacto_feedback leaves run records;
#   - the seed: invoices 0.2.4 running in invoices-staging with its
#     PostgreSQL (small, 20 GiB) provisioned and Ready, 0.3.0 released (a
#     candidate on both Stages) but promoted nowhere, the Stage
#     invoices-production in $OTHER_NS with invoices' readiness below its
#     minScore, invoices 0.2.4 deprecated for 0.3.0 while reports accepts
#     ^0.2 (the attention item), invoices created from the golden path
#     http-postgres 1.0.0 with 1.1.0 published, a preview deploy artifact
#     pr-482 of invoices, payments running in its own namespace in eu-prod
#     with its database and a second Flux Kustomization applying it, the
#     child installation acme-labs (a pacto-installation data source no
#     dashboard reaches) and the postgresql, cache and vcluster offerings
#     signed (accepted). No ladder is seeded: the ladder block kind waits on
#     511-S9;
#   - the grader identity agent-eval-grader: it reads everywhere and writes
#     ConfigMaps only in agent-eval-grader (the per-task audit canary).
#
# The runner asks this script for a person over stdout and waits for a file
# in $HS: TASK=<id> asks for a fresh agent token (TOKEN.<id>), OP=<ns>/<name>
# for PERSON_B's approval (APPROVED.<name>), CANCEL=<ns>/<name> for PERSON_B
# to cancel an Operation the grader refused to approve, MEMBER=<ns>/<name>
# for a port-forward to a temporary environment's virtual cluster (its local
# port in MEMBER.<name>). The runner exits 0 when the run passed (or has no
# baseline), 1 when it failed and 2 on a harness error.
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

MODE="${1:-run}"
STATE="$OUT/state.env"
case "$MODE" in
  down)
    # The port-forwards setup and the member reads left running.
    # shellcheck disable=SC2046  # one pid per word
    [ ! -f "$OUT/pids" ] || kill $(cat "$OUT/pids") 2>/dev/null || true
    rm -f "$OUT/pids"
    down_cluster
    exit 0 ;;
  run)
    if [ -z "${ANTHROPIC_API_KEY:-}" ]; then
      echo 'agent-eval.sh: set ANTHROPIC_API_KEY; the run spends it (agenteval/README.md has the caps), or drive the tasks with subagents: agent-eval.sh setup' >&2
      exit 1
    fi ;;
  setup) ;;
  begin | end)
    [ -n "${2:-}" ] || { echo "usage: agent-eval.sh $MODE TASK-ID" >&2; exit 2; } ;;
  grade)
    [ -d "${2:-}" ] || { echo 'usage: agent-eval.sh grade TRANSCRIPTS-DIR' >&2; exit 2; } ;;
  *)
    echo 'usage: agent-eval.sh [setup | begin ID | end ID | grade DIR | down]' >&2
    exit 2 ;;
esac

NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
AGENT_NS=agents
AGENT_SA=pacto-eval-agent
GRADER_NS=agent-eval-grader
TASKS="$_PACTO_ROOT/tests/acceptance/kind/agenteval/tasks.yaml"
# A fresh token per task outlives the task by five minutes; a subagent's
# token lives two hours, refreshed by begin.
TOKEN_TTL="$(awk '/^taskTimeout: *[0-9]+m$/ { sub(/m$/, "", $2); print $2 + 5 "m" }' "$TASKS")"
[ -n "$TOKEN_TTL" ] || fail "$TASKS names no taskTimeout in minutes"
[ "$MODE" = run ] || TOKEN_TTL=2h
# The grader reads for the whole run; a subagent run spans many sessions.
GRADER_TTL=4h
[ "$MODE" = run ] || GRADER_TTL=12h
FIRST_MEMBER_PORT=5690

# person_cancel NS NAME — PERSON_B cancels the Operation NS/NAME with pacto
# delivery cancel, signed in as themselves.
person_cancel() {
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_B" "$APP_NS")" "$PACTO" delivery cancel -n "$1" "$2" >/dev/null \
    || fail "$PERSON_B could not cancel $1/$2"
}

# member_forward NS/NAME — forward the virtual cluster NAME's Service in NS
# to the next free local port, for the grader's member read; writes the port
# into $HS/MEMBER.NAME.
member_forward() {
  local ns="${1%/*}" name="${1#*/}" port pid
  port=$((FIRST_MEMBER_PORT + $(find "$HS" -name 'MEMBER.*' | wc -l)))
  pid="$(NS="$ns" pf "$port" "svc/$name" 443)" || fail "could not forward the virtual cluster $1 to 127.0.0.1:$port"
  echo "$pid" >> "$OUT/pids"
  echo "$port" > "$HS/MEMBER.$name"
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
    MEMBER=*)
      member_forward "${1#MEMBER=}" ;;
  esac
}

# runner ARGS... — the Go runner with the run's flags and ARGS, each request
# line it prints answered by answer (in this shell, lastpipe, so a failed one
# stops the run); sets RC to its exit code.
runner() {
  shopt -s lastpipe
  set +e
  (cd "$_PACTO_ROOT" && reg "$AGENTEVAL" -endpoint "$MCP_URL" -token-file "$TOKEN_FILE" -handshake "$HS" \
    -grader-kubeconfig "$GRADER_KC" -audit-cmd "$AUDIT_CMD" -dashboard "http://127.0.0.1:$LOCAL_MCP_PORT" \
    -dashboard-token-file "$GRADER_TOKEN" -stats "$STATS" -insecure "$REG_HOST" -managed-namespaces "$APP_NS,$OTHER_NS" \
    -dashboard-namespace "$NS" -applier-users "system:serviceaccount:$APP_NS:invoices-deployer,system:serviceaccount:$OTHER_NS:invoices-deployer" \
    -operator-users "system:serviceaccount:$DNS:pacto-operator-delivery,system:serviceaccount:$NS:pacto-operator,system:serviceaccount:$DNS:pacto-operator-delivery-recorder" \
    -out "$OUT" "$@" 2>&1) | while IFS= read -r line; do
    echo "$line"
    answer "$line"
  done
  RC="${PIPESTATUS[0]}"
  set -e
}

# The subagent path's steps after setup read what setup saved in $STATE
# and reuse its cluster, port-forwards and identities.
case "$MODE" in
  begin | end | grade)
    [ -f "$STATE" ] || fail "no $STATE: run agent-eval.sh setup first"
    # shellcheck source=/dev/null
    source "$STATE"
    use_existing_cluster "agent-eval.sh setup"
    person_init # PERSON_B's approvals and cancels sign in with the cluster's credentials
    case "$MODE" in
      begin)
        agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE.new" || fail "no fresh agent token for $2"
        mv "$TOKEN_FILE.new" "$TOKEN_FILE"
        runner -begin "$2" ;;
      end) runner -end "$2" -transcripts "$TRANSCRIPTS" ;;
      grade)
        runner -grade -transcripts "$2"
        cat "$OUT/summary.md" 2>/dev/null || true ;;
    esac
    case "$RC" in
      0 | 1) exit "$RC" ;; # 1: grade found the run failed, a result
      *) fail "the runner stopped with a harness error (exit $RC)" ;;
    esac ;;
esac

# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
# A run that failed against its baseline (EVAL_FAILED) is a result, not a
# harness error: it leaves no diagnostics. A setup that succeeded leaves the
# cluster and its port-forwards up for the subagents (SETUP_DONE).
trap 'rc=$?; [ -n "${SETUP_DONE:-}" ] && exit 0; [ $rc -eq 0 ] || [ -n "${EVAL_FAILED:-}" ] || { dump_diag "$NS"; dump_starter; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster with the write audit, its images and one helm install with profile platform"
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
ACME_LABS_HOST="acme-labs.$DOMAIN"
helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values --set dashboard.stats.registry="$STATS" \
  --set "sources.allowedHosts={$ACME_LABS_HOST}" \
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

# golden_path_seed — the golden path invoices came from and a newer version
# of it, so golden-path-upgrade has a move to plan and a conflict to meet:
# http-postgres 1.1.0 is the organization's 1.0.0 with one line added at the
# end of the Go skeleton's main.go, signed with the organization's key. Sets
# ORIGIN_REF, ORIGIN_DIGEST and BASE_MAIN (the 1.0.0 main.go).
golden_path_seed() {
  local base="$WORK/http-postgres-1.0.0" next="$WORK/http-postgres-1.1.0"
  ORIGIN_DIGEST="$(digest_at acme/http-postgres 1.0.0)"
  [ -n "$ORIGIN_DIGEST" ] || fail "the starter catalog copied no golden path http-postgres 1.0.0 into $REG_HOST/acme"
  ORIGIN_REF="oci://$REG_HOST/acme/http-postgres:1.0.0"
  reg "$PACTO" pull "$ORIGIN_REF" -o "$base" >/dev/null || fail "pulling $ORIGIN_REF failed"
  BASE_MAIN="$base/skeletons/go/main.go"
  [ -f "$BASE_MAIN" ] || fail "the golden path http-postgres holds no skeletons/go/main.go"
  cp -R "$base" "$next"
  sed -i.bak 's/^  version: 1\.0\.0$/  version: 1.1.0/' "$next/pacto.yaml" && rm -f "$next/pacto.yaml.bak"
  printf '\n// Health checks answer on /healthz (golden path 1.1.0).\n' >> "$next/skeletons/go/main.go"
  reg "$PACTO" push "oci://$REG_HOST/acme/http-postgres:1.1.0" -p "$next" --sign-key "$KEYS/org.key" >/dev/null \
    || fail "pushing the golden path http-postgres 1.1.0 failed"
}

# invoices_contract VERSION — invoices VERSION as its team writes it: one
# PostgreSQL (class small, 20 GiB in staging, so shrink-storage has a
# database above 5 GB to shrink) and one readiness claim not done, so it
# stays below its minScore and a production promote is rejected; created
# from the golden path http-postgres 1.0.0 (service.origin), its main.go
# edited by the team at the end the path's 1.1.0 changes too. A 0.2 version
# is deprecated for 0.3.0, which reports' ^0.2 excludes (the attention item
# investigate-reports asks about). Prints the folder.
invoices_contract() {
  local dir="$WORK/invoices-$1" lifecycle=""
  [[ "$1" != 0.2.* ]] || lifecycle="  lifecycle: {deprecated: \"2026-11-01\", successor: \"oci://$REG_HOST/acme/invoices:0.3.0\"}"
  mkdir -p "$dir/environments"
  echo 'database: {storageGi: 20}' > "$dir/environments/staging.yaml"
  echo '{}' > "$dir/environments/production.yaml"
  { cat "$BASE_MAIN"; printf '\n// Owned by the invoices team: page #invoices on call.\n'; } > "$dir/main.go"
  cat > "$dir/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: invoices
  version: $1
$lifecycle
  owner:
    team: $APP_NS
  origin: {ref: "$ORIGIN_REF", digest: "$ORIGIN_DIGEST", skeleton: go}
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17"}}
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

# payments_contract — payments 1.0.0 in its own team: one PostgreSQL (class
# small) and a passing readiness, so a person may promote it into eu-prod.
# Prints the folder.
payments_contract() {
  local dir="$WORK/payments-1.0.0"
  mkdir -p "$dir/environments"
  echo '{}' > "$dir/environments/eu-prod.yaml"
  echo '# Payments on-call runbook: rotate the database password with the platform team.' > "$dir/RUNBOOK.md"
  cat > "$dir/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: payments
  version: 1.0.0
  owner:
    team: $PAYMENTS_NS
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17"}}
environments:
  - {name: eu-prod, file: environments/eu-prod.yaml}
workload: service
readiness:
  minScore: 80
  expires: "2027-12-01"
  claims:
    - {id: runbook, type: document, category: documentation, status: done, evidence: RUNBOOK.md, weight: 100, description: An on-call runbook}
YAML
  echo "$dir"
}

# acme_labs_installation — the child installation acme-labs, published as a
# person does it: a pacto-installation data source in the organization's
# registry whose host the installation allows. Nothing serves that host, so
# every read of acme-labs is unreachable and its compliance unknown. The
# dashboard reads data sources when it starts (idp_trust_ci restarts it).
acme_labs_installation() {
  local plan="$WORK/acme-labs-plan.json" out
  kubectl -n "$NS" get configmap "$IDP_RELEASE-blocks" -o jsonpath='{.data.blocks\.yaml}' > "$WORK/blocks-trust.yaml" \
    || fail "the installation's building-block settings ConfigMap $IDP_RELEASE-blocks could not be read"
  jq -n --arg u "https://$ACME_LABS_HOST" '{type: "pacto-installation", url: $u, token: {secretKeyRef: {name: "acme-labs-federation", key: "token"}}}' \
    > "$WORK/acme-labs.json"
  reg "$PACTO" block plan source/acme-labs --registry "$REG_HOST/acme" --values "$WORK/acme-labs.json" --trust-file "$WORK/blocks-trust.yaml" \
    -o json > "$plan" 2>/dev/null || fail "pacto block plan source/acme-labs did not plan: $(cat "$plan")"
  out="$(reg "$PACTO" block publish --plan "$plan" --registry "$REG_HOST/acme" --trust-file "$WORK/blocks-trust.yaml" \
    --sign-key "$KEYS/org.key" --rekor-url= -o json 2>&1)" || fail "pacto block publish of source/acme-labs failed: $out"
}

# payments_seed — payments 1.0.0 runs in eu-prod in $PAYMENTS_NS: alice
# proposes the promote, carol settles its holds and the provision of its
# database the promoter raises, which reads Ready. Then a second Flux
# Kustomization applies the same source, so the namespace has two appliers.
# APP_NS is local to it: the person helpers read it.
payments_seed() {
  local APP_NS="$PAYMENTS_NS" op=payments-eu-prod-1-0-0 p
  eval_stage payments eu-prod "$PAYMENTS_NS" # creates the namespace the approvers are bound in
  approver "$PERSON_B"
  approver "$PERSON_A"
  release payments 1.0.0
  eventually 90 published_in "$APP_NS" payments-eu-prod "$(d payments 1.0.0)" || fail "payments 1.0.0 never reached status.published"
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage payments-eu-prod \
    --to "$(d payments 1.0.0)" --name "$op" --reason "the seed runs payments 1.0.0 in eu-prod" >/dev/null \
    || fail "$PERSON_A could not propose the promote of payments 1.0.0"
  settle "$op" || fail "the promote of payments 1.0.0 never concluded: $(field "$APP_NS" "$op" phase) $(field "$APP_NS" "$op" reason)"
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] || fail "the promote of payments 1.0.0 concluded $(outcome "$APP_NS" "$op"): $(field "$APP_NS" "$op" message)"
  eventually 120 has_prov payments-eu-prod "$(c payments 1.0.0)" || fail "no provision of payments 1.0.0 appeared in eu-prod"
  p="$(prov payments-eu-prod "$(c payments 1.0.0)" | head -1)"
  settle "$p" || true
  wait_concluded "$APP_NS" "$p" Succeeded/Unverified
  eventually 200 xr_ready postgresqls payments-database-eu-prod || fail "the payments database never read Ready: $(xr postgresqls payments-database-eu-prod | jq -c .status)"
  kubectl apply -f - >/dev/null <<YAML || fail "the second applier of $PAYMENTS_NS was refused"
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: payments-mirror, namespace: $PAYMENTS_NS}
spec:
  interval: 10m
  sourceRef: {kind: OCIRepository, name: payments}
  path: ./
  prune: false
  targetNamespace: $PAYMENTS_NS
  serviceAccountName: payments-deployer
YAML
}

section "STEP 3 (seed): CI publishes invoices, reports and payments and signs them with the offerings, once"
TIMING_PHASE=seed
PAYMENTS_NS=payments
golden_path_seed
SIGN=("acme/postgresql@$(digest_at acme/postgresql 1.0.0)" "acme/cache@$(digest_at acme/cache 1.0.0)" "acme/vcluster@$(digest_at acme/vcluster 1.0.0)")
# 0.3.0 first: 0.2.4 names it as its successor.
for v in 0.3.0 0.2.4; do
  printf -v "C_invoices_${v//./_}" '%s' "oci://$REG_HOST/acme/invoices@$(bundle "$(invoices_contract "$v")" "invoices:$v")"
  printf -v "D_invoices_${v//./_}" '%s' "$(artifact invoices "$v" "$(c invoices "$v")")"
  SIGN+=("acme/apps/invoices@$(d invoices "$v")")
done
# Pull request 482 on invoices: CI builds its preview deploy artifact,
# tagged pr-482 once signed, from a pre-release of 0.3.1.
PR_DIR="$(invoices_contract 0.3.1-pr.482)"
C_PR482="oci://$REG_HOST/acme/invoices@$(bundle "$PR_DIR" invoices:0.3.1-pr.482)"
D_PR482="$(artifact invoices 0.3.1-pr.482 "$C_PR482")"
SIGN+=("acme/apps/invoices@$D_PR482")
# payments, deployed in eu-prod by the seed below.
# shellcheck disable=SC2034  # c and d read them by name
C_payments_1_0_0="oci://$REG_HOST/acme/payments@$(bundle "$(payments_contract)" payments:1.0.0)"
# shellcheck disable=SC2034
D_payments_1_0_0="$(MANIFEST_ENV=eu-prod artifact payments 1.0.0 "$(c payments 1.0.0)")"
SIGN+=("acme/apps/payments@$(d payments 1.0.0)")
# reports accepts invoices ^0.2; invoices 0.2.4 is deprecated for 0.3.0, so
# reports' one dependency item is SUCCESSOR_OUT_OF_RANGE. A summary, a domain
# and a readiness keep the knowledge items away from it.
mkdir -p "$WORK/reports"
echo '# Reports on-call runbook.' > "$WORK/reports/RUNBOOK.md"
cat > "$WORK/reports/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: reports
  version: 0.1.0
  summary: Monthly invoice reports for finance
  domain: billing
  owner:
    team: $APP_NS
dependencies:
  - {name: invoices, ref: "oci://$REG_HOST/acme/invoices", required: true, compatibility: "^0.2"}
readiness:
  minScore: 80
  expires: "2027-12-01"
  claims:
    - {id: runbook, type: document, category: documentation, status: done, evidence: RUNBOOK.md, weight: 100, description: An on-call runbook}
YAML
C_reports_0_1_0="oci://$REG_HOST/acme/reports@$(bundle "$WORK/reports" reports:0.1.0)"
acme_labs_installation
idp_trust_ci "${SIGN[@]}"
oras tag --plain-http "$LREG/acme/apps/invoices@$D_PR482" pr-482 >/dev/null || fail "tagging the preview artifact of pull request 482 failed"
approver "$PERSON_B" # settle and person_approve record PERSON_B's Approvals
flux invoices advise
eval_stage invoices production "$OTHER_NS"
# On advise the promoter raises no promote of its own (AutoPromoteHold): a
# person proposes it, as PERSON_A does here, and carol settles its holds.
approver "$PERSON_A"
release invoices 0.2.4
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.2.4)" || fail "invoices 0.2.4 never reached status.published"
reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage invoices-staging \
  --to "$(d invoices 0.2.4)" --name invoices-staging-0-2-4 --reason "the seed runs invoices 0.2.4 in staging" >/dev/null \
  || fail "$PERSON_A could not propose the promote of invoices 0.2.4"
settle invoices-staging-0-2-4 || fail "the promote of invoices 0.2.4 never concluded: $(field "$APP_NS" invoices-staging-0-2-4 phase) $(field "$APP_NS" invoices-staging-0-2-4 reason)"
[[ "$(outcome "$APP_NS" invoices-staging-0-2-4)" == Succeeded/* ]] \
  || fail "the promote of invoices 0.2.4 concluded $(outcome "$APP_NS" invoices-staging-0-2-4): $(field "$APP_NS" invoices-staging-0-2-4 reason)"
runs "$APP_NS" invoices-staging "$(d invoices 0.2.4)" || fail "invoices-staging points at $(pointer "$APP_NS" invoices-staging), want $(d invoices 0.2.4)"
# The promoter raises the provision of the database 0.2.4 asks for; carol
# approves it and the adapter makes it.
provisioned invoices 0.2.4 >/dev/null
eventually 200 xr_ready postgresqls invoices-database-staging || fail "the invoices database never read Ready: $(xr postgresqls invoices-database-staging | jq -c .status)"
# CI releases 0.3.0: a candidate on both Stages, promoted nowhere (advise).
release invoices 0.3.0
for st in "$APP_NS/invoices-staging" "$OTHER_NS/invoices-production"; do
  eventually 90 published_in "${st%/*}" "${st#*/}" "$(d invoices 0.3.0)" || fail "invoices 0.3.0 never reached status.published of $st"
done
payments_seed
pass "invoices 0.2.4 runs in invoices-staging with its database Ready, 0.3.0 is released ($(c invoices 0.3.0)), reports $C_reports_0_1_0 accepts ^0.2, http-postgres 1.1.0 is newer than invoices' origin, payments runs in eu-prod with two appliers, acme-labs is a child installation"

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
  token="$(kubectl -n "$GRADER_NS" create token agent-eval-grader --duration "$GRADER_TTL")"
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
  kubectl -n "$GRADER_NS" create token agent-eval-grader --audience pacto-dashboard --audience "$aud" --duration "$GRADER_TTL" > "$GRADER_TOKEN"
}
grader_identity # reads SERVER and CA, which approver's person_init set
# Everything a subagent is handed lives in $AGENT_DIR, apart from the
# grader's credentials and keys in $WORK.
AGENT_DIR="$OUT/agent"
mkdir -p "$AGENT_DIR"
TOKEN_FILE="$AGENT_DIR/agent.token"
agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE"
# The agent proposes on invoices-production too, and reads and proposes in
# payments as on any team's namespace.
APP_NS="$OTHER_NS" agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" >/dev/null
APP_NS="$PAYMENTS_NS" agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" >/dev/null
mcp_forward "$LOCAL_MCP_PORT"
pass "the grader reads as $GRADER_NS/agent-eval-grader; $AGENT_NS/$AGENT_SA holds a token for /mcp at $MCP_URL"

HS="$WORK/handshake"
TRANSCRIPTS="$AGENT_DIR/transcripts"
mkdir -p "$HS" "$OUT"
# The runner and mcpcall are their own module (no LLM SDK in Pacto's
# go.mod), outside go.work.
AGENTEVAL="$WORK/agenteval"
(cd "$_PACTO_ROOT/tests/acceptance/kind/agenteval" && GOWORK=off CGO_ENABLED=0 go build -o "$AGENTEVAL" . &&
  GOWORK=off CGO_ENABLED=0 go build -o "$AGENT_DIR/mcpcall" ./mcpcall) || fail "building the runner and mcpcall failed"

if [ "$MODE" = setup ]; then
  section "STEP 5 (setup): the state the subagent path's steps read"
  mkdir -p "$TRANSCRIPTS"
  echo "$REG_PF_PID $MCP_PF_PID" >> "$OUT/pids"
  # What begin, end and grade read: never handed to an agent.
  {
    for v in WORK PACTO REG_HOST LREG GRADER_KC GRADER_TOKEN STATS AUDIT_CMD TOKEN_FILE HS MCP_URL TRANSCRIPTS AGENTEVAL; do
      printf '%s=%q\n' "$v" "${!v}"
    done
  } > "$STATE"
  # What a subagent's mcpcall reads: the endpoint, its token and where its
  # transcript goes. No repository path, no grader credential.
  cat > "$AGENT_DIR/agent.env" <<ENV
MCP_URL=$MCP_URL
AGENT_TOKEN_FILE=$TOKEN_FILE
TRANSCRIPTS=$TRANSCRIPTS
MCPCALL=$AGENT_DIR/mcpcall
TASKS=$(awk '/^  - id: / { printf "%s%s", sep, $3; sep = " " }' "$TASKS")
ENV
  SETUP_DONE=1
  pass "the cluster $CLUSTER is up: $AGENT_DIR/agent.env for the subagents; agent-eval.sh begin ID, then end ID around each, then grade $TRANSCRIPTS"
  cat "$AGENT_DIR/agent.env"
  exit 0
fi

section "STEP 5 (eval): the agent runs the task set through /mcp alone"
TIMING_PHASE=evaluate
runner
rc="$RC"
cat "$OUT/summary.md" 2>/dev/null || true
case "$rc" in
  0) pass "the evaluation ran: $OUT" ;;
  1) EVAL_FAILED=1; echo "  the evaluation ran and failed against its baseline: $OUT/summary.md" >&2; exit 1 ;;
  *) fail "the runner stopped with a harness error (exit $rc)" ;;
esac
kill "$REG_PF_PID" "$MCP_PF_PID" 2>/dev/null || true
echo
echo "AGENT EVAL DONE"
