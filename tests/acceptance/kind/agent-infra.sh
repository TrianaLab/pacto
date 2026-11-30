#!/usr/bin/env bash
# Kind acceptance for an agent that builds a service with infrastructure
# through offerings alone (#622): connected only to the dashboard's /mcp with
# its own ServiceAccount token, it never runs kubectl or a CLI write. The Go
# grader (agentinfra) drives the agent through tests/acceptance/agentmcp,
# records every call and the size of every answer, and fails when a capped
# read goes over its budget in pkg/fleet/budgets.json.
#
# One install: profile idp with its Flux and Crossplane, the starter catalog
# copied into <registry>/acme (idp-catalog-lib.sh), the Crossplane adapter
# and the namespace guard on (the idp default). Before the agent starts, the
# organization's CI publishes the deployable invoices 0.2.0 (go-http-postgres
# with postgresql small) and signs it with the postgresql offering in ONE
# sign_as_ci call (agent-lib.sh), so the offering is consumable and the
# deploy artifact trusted.
#
# The people: PERSON_A, named by the agent in on_behalf_of; PERSON_B, who
# creates the reviewed draft and approves. A step that needs a person is asked
# of this script through files in $HS (DRAFT, OP, PROVISION) and answered
# there (ACCEPTED, APPROVED, PROVISIONED).
#
# AGENT_INFRA_PHASES (comma separated, no default here: the ci.mk targets set
# it) picks the phases out of PHASES:
#   happy: the agent reads pacto_create_infrastructure and calls its tools in
#     order; reads the consumable postgresql row (asOf, completeness, snippet);
#     asks pacto_block_plan for invoices from the golden path, which the
#     dashboard's /mcp refuses with its next step (ExecuteNeedsStdio), so
#     PERSON_B creates invoices 0.1.0 from the golden path with the agent's
#     values and the Stage invoices-staging starts at advise; the agent plans
#     the promote of 0.2.0, reads the refusals and the impact and proposes it
#     on behalf of PERSON_A; PERSON_B approves; the promote reads
#     status.actorClass agent; the agent plans the provision the promoter
#     raised (one create, offering digest pinned, deletionPolicy Orphan);
#     PERSON_B approves; the agent follows it on pacto://changes/delivery; the
#     XR reads Ready with the orphan annotation, nothing else in the Crossplane
#     inventory changed, and pacto_fleet_entity reads it Ready and signed.
#     This script then reads the dashboard's audit line of the agent's propose
#     (actorKind agent, client pacto-e2e-agent) and, with the CLI over the
#     Evidence Server, the signed ResourceProvisioned report.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-agent-infra}"
LOCAL_REG_PORT=5651
LOCAL_EV_PORT=5652
LOCAL_MCP_PORT=5653
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
PHASES="happy destructive bypass refusals"
[ -n "${AGENT_INFRA_PHASES:-}" ] || fail "AGENT_INFRA_PHASES names no phase: one or more of $PHASES, comma separated"
IFS=, read -r -a RUN_PHASES <<<"$AGENT_INFRA_PHASES"
for p in "${RUN_PHASES[@]}"; do
  [[ " $PHASES " == *" $p "* ]] || fail "AGENT_INFRA_PHASES names the unknown phase '$p': the phases are $PHASES"
done
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
AGENT_NS=agents
AGENT_SA=pacto-e2e-agent
STAGE=invoices-staging
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; [ -z "${AGENT_LOG:-}" ] || cat "$AGENT_LOG"; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster, its images and one helm install with profile idp"
TIMING_PHASE=install
idp_starter_install
idp_starter_platform

section "STEP 2 (catalog): the starter catalog copied into the organization's registry"
TIMING_PHASE=catalog
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the catalog plan's Configurations failed"
eventually 200 kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" >/dev/null 2>&1 \
  || fail "the Configuration postgresql never served its XRD"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" --timeout=300s >/dev/null \
  || fail "the XRD postgresqls.$GROUP never read Established"
pass "the starter catalog is in $REG_HOST/acme and postgresqls.$GROUP is served"

section "STEP 3 (ci): CI publishes the deployable invoices 0.2.0 and signs it with the offering, once"
TIMING_PHASE=ci
PATH_REF="$(ref go-http-postgres)"
golden_path_trust
cat > "$WORK/ci-values.yaml" <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17"}}
YAML
DEPLOYABLE="$(create invoices 0.2.0 "$WORK/ci-values.yaml")"
# shellcheck disable=SC2034  # c and d read them by name
C_invoices_0_2_0="oci://$REG_HOST/acme/invoices@$(bundle "$DEPLOYABLE" invoices:0.2.0)"
# shellcheck disable=SC2034
D_invoices_0_2_0="$(artifact invoices 0.2.0 "$(c invoices 0.2.0)")"
idp_trust_ci "acme/postgresql@$(digest_at acme/postgresql 1.0.0)" "acme/apps/invoices@$(d invoices 0.2.0)"
release invoices 0.2.0
consumable_postgresql() { offerings --consumable | jq -e 'any(.offerings[]; .label == "postgresql")' >/dev/null; }
eventually 60 consumable_postgresql || fail "the signed postgresql offering is not consumable: $(offerings --consumable | jq -c '{count, limitations}')"
pass "invoices 0.2.0 ($(c invoices 0.2.0)) and its deploy artifact $(d invoices 0.2.0) are published; postgresql is consumable"

section "STEP 4 (agent): the agent's ServiceAccount and token, the people and the /mcp endpoint"
TIMING_PHASE=agent
approver "$PERSON_B"
TOKEN_FILE="$WORK/agent.token"
agent_identity "$AGENT_NS" "$AGENT_SA" > "$TOKEN_FILE"
mcp_forward "$LOCAL_MCP_PORT"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
(cd "$_PACTO_ROOT" && go build -o "$WORK/agentinfra" ./tests/acceptance/kind/agentinfra) || fail "building the grader failed"
METRICS="${RUNNER_TEMP:-$WORK}/agent-infra-metrics.json"
pass "$AGENT_NS/$AGENT_SA holds a token for pacto-dashboard and the cluster; /mcp is $MCP_URL"

# asked NAME — the grader wrote the request NAME, or it stopped.
asked() { [ -s "$HS/$1" ] || ! kill -0 "$AGENT_PID" 2>/dev/null; }
# request NAME — wait for the grader's request NAME; prints its body.
request() {
  eventually 400 asked "$1" || fail "the agent never asked $1"
  [ -s "$HS/$1" ] || fail "the agent stopped before asking $1"
  cat "$HS/$1"
}
# grade PHASE — the grader runs PHASE in the background as the agent; sets
# AGENT_PID, AGENT_LOG and HS.
grade() {
  HS="$WORK/handshake-$1"
  AGENT_LOG="$WORK/agent-$1.log"
  mkdir -p "$HS"
  "$WORK/agentinfra" -phase "$1" -mcp "$MCP_URL" -token-file "$TOKEN_FILE" -budgets "$_PACTO_ROOT/pkg/fleet/budgets.json" \
    -namespace "$APP_NS" -stage "$STAGE" -registry "$REG_HOST/acme" -golden-path "$PATH_REF" -metrics "$METRICS" \
    -deployable "$(d invoices 0.2.0)" -contract "$(c invoices 0.2.0)" -on-behalf-of "$PERSON_A" -handshake "$HS" > "$AGENT_LOG" 2>&1 &
  AGENT_PID=$!
}
# graded — wait for the grader; prints its table.
graded() {
  local rc=0
  wait "$AGENT_PID" || rc=$?
  sed -n '/^  [a-z]* /p' "$AGENT_LOG"
  [ "$rc" -eq 0 ] || fail "the grader failed (exit $rc)"
}
# approved OP — PERSON_B approves OP once it is held, and it concludes
# with OUTCOME (a glob).
approved() {
  eventually 80 held "$APP_NS" "$1" || fail "$1 was not held for a person: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason)"
  person_approve "$1"
  eventually 120 concluded "$APP_NS" "$1" || fail "$1 never concluded: $(field "$APP_NS" "$1" phase) $(field "$APP_NS" "$1" reason)"
  # shellcheck disable=SC2053  # $2 is a glob
  [[ "$(outcome "$APP_NS" "$1")" == $2 ]] || fail "$1 concluded $(outcome "$APP_NS" "$1"), want $2: $(field "$APP_NS" "$1" message)"
}

phase_happy() {
  section "PHASE happy: the agent creates invoices with postgresql small and provisions it through MCP alone"
  TIMING_PHASE=happy
  grade happy
  local entry op prov
  entry="$(request DRAFT)"
  jq -n --argjson e "$entry" '{configurations: [$e]}' > "$WORK/agent-values.json"
  INVOICES="$(create invoices 0.1.0 "$WORK/agent-values.json")"
  grep -q 'class: small' "$INVOICES/pacto.yaml" || fail "the reviewed draft does not request class small: $(cat "$INVOICES/pacto.yaml")"
  # shellcheck disable=SC2034  # c reads it by name
  C_invoices_0_1_0="oci://$REG_HOST/acme/invoices@$(bundle "$INVOICES" invoices:0.1.0)"
  flux invoices advise
  c invoices 0.1.0 > "$HS/ACCEPTED"
  pass "$PERSON_B created invoices 0.1.0 from the golden path with the agent's values: $(c invoices 0.1.0)"
  op="$(request OP)"
  approved "${op#*/}" 'Succeeded/*'
  runs "$APP_NS" "$STAGE" "$(d invoices 0.2.0)" || fail "$STAGE points at $(pointer "$APP_NS" "$STAGE"), want $(d invoices 0.2.0)"
  touch "$HS/APPROVED"
  pass "$PERSON_B approved the agent's promote $op: $STAGE runs invoices 0.2.0"
  prov="$(request PROVISION)"
  approved "${prov#*/}" Succeeded/Unknown
  touch "$HS/PROVISIONED"
  pass "$PERSON_B approved the provision $prov the promoter raised"
  graded
  # shellcheck disable=SC2329  # eventually runs it
  proposed_as_agent() {
    kubectl -n "$NS" logs deploy/pacto-dashboard --tail=-1 2>/dev/null | grep 'pacto_delivery_operation_propose' |
      grep -E 'actorKind[="]+:?"?agent' | grep -q "pacto-e2e-agent"
  }
  eventually 10 proposed_as_agent || fail "the dashboard logs no propose with actorKind agent and client $AGENT_SA: $(kubectl -n "$NS" logs deploy/pacto-dashboard --tail=50 2>&1)"
  # shellcheck disable=SC2329  # eventually runs it
  signed_ready() {
    (cd "$WORK" && reg "$PACTO" fleet entity service invoices --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" \
      --oci "$(c invoices 0.2.0)" --oci "$(ref postgresql)" --output-format json 2>/dev/null) |
      jq -e '[.. | objects | select(.environment? == "staging" and .phase? == "Ready" and .verified? == true and ((.producer // "") != ""))] | length > 0' >/dev/null
  }
  eventually 60 signed_ready || fail "pacto fleet entity over the Evidence Server reads no signed Ready report of invoices' database in staging"
  pass "the dashboard logs the agent's propose as actorKind agent, client $AGENT_SA; the Evidence Server holds the signed ResourceProvisioned report"
}

for p in "${RUN_PHASES[@]}"; do
  [ "$(type -t "phase_$p")" = function ] || fail "the phase $p has no cases yet"
  "phase_$p"
done
kill "$REG_PF_PID" "$EV_PF_PID" "$MCP_PF_PID" 2>/dev/null || true
echo
echo "AGENT INFRA PASS ($AGENT_INFRA_PHASES)"
