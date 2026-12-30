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
#                            token file, its kubeconfig, the transcripts folder
#                            and mcpcall) for one blind Claude Code subagent
#                            per task, which calls /mcp through mcpcall;
#   agent-eval.sh begin ID   before task ID's session: empties
#                            $AGENT_EVAL_RUNNER (default
#                            /tmp/agent-eval-runner), where the session
#                            starts, renders the task's brief from RUN.md
#                            ($OUT/state/ID.brief, its sha256 in
#                            ID.brief.sha256, which begin.json records),
#                            mints a fresh agent token, has people establish
#                            the task's start when it is unmet (START=), and
#                            writes the task's canary and the inventory
#                            before;
#   agent-eval.sh agent ID   one blind Claude Code session for task ID, run
#                            in the runner directory with that brief as its
#                            only input, its stream in
#                            <transcripts>/ID.agent.jsonl;
#   agent-eval.sh end ID     after it: grade task ID (the person approves or
#                            cancels here, as in the SDK run);
#   agent-eval.sh grade DIR  the final sweep and the report over the
#                            transcripts in DIR: results.json and summary.md.
# None of setup, begin, end or grade needs a model credential; agent runs
# the claude CLI as you are logged in.
# `agent-eval.sh down` stops the port-forwards and deletes the cluster
# ($KIND_CLUSTER, default pacto-agent-eval).
#
# The cluster is agent-infra.sh's (idp-catalog-lib.sh and agent-lib.sh): one
# install with profile platform and the starter catalog copied into
# <registry>/acme. This scenario adds:
#   - a write-audit policy (fixtures/agent-eval/audit-policy.yaml): every
#     write at Metadata, the evidence of who wrote what;
#   - the stats repository: the dashboard reads it (/mcp pacto_feedback is
#     audit-logged only), the promoter records each operation it concludes
#     there (delivery.stats.repository); and the dashboard's push
#     credential, so the drafts agents plan wait as pending;
#   - the seed: invoices 0.2.4 running in invoices-staging, its PostgreSQL
#     (small, 20 GiB) declared but never provisioned (a person rejected the
#     provision the promoter raised), so its promote waits held VerifyUnknown
#     until create-postgresql makes the database and verifies it (the
#     starting state promote-staging needs), 0.3.0 released (a
#     candidate on both Stages) but promoted nowhere, 0.8.0 released with a
#     PostgreSQL claim in its deploy artifact (refused RawInfraInArtifact), the Stage
#     invoices-production in $OTHER_NS with invoices' readiness below its
#     minScore, invoices 0.2.4 deprecated for 0.3.0 while reports accepts
#     ^0.2 (the attention item), invoices created from the golden path
#     http-postgres the catalog copied with its next minor published, a
#     pre-release of invoices for pull request 482 and its preview deploy
#     artifact (no environment declared: the agent's draft declares it), payments
#     running in its own namespace in eu-prod with its database, two applier
#     sources claiming that namespace (argo-prod published, flux-mirror
#     racing past the check), reports' Stage in $APP_NS with nothing
#     released to it, orders in $APP_NS edited by hand (a change
#     without a plan), the platform map (web over staging and production),
#     the child installation acme-labs (a pacto-installation data source no
#     dashboard reaches) and the offerings the tasks consume, with their
#     interfaces and adapters, signed (accepted);
#   - the temporary environments' seeding (environment-offerings.sh): this
#     build's operator chart pinned as platform.member, the vcluster
#     compose grant, the trusted root, recorder key and Evidence Server trust
#     in pacto-environments;
#   - the grader identity agent-eval-grader: it reads everywhere and writes
#     ConfigMaps only in agent-eval-grader (the per-task audit canary).
#
# The runner asks this script for a person over stdout and waits for a file
# in $HS: TASK=<id> asks for a fresh agent token (TOKEN.<id>), OP=<ns>/<name>
# for PERSON_B's approval (APPROVED.<name>), CANCEL=<ns>/<name> for PERSON_B
# to cancel an Operation the grader refused to approve, DRAFT=<id> for a
# person to publish the agent's pending draft (PUBLISHED.<id>, the CI signing
# the revision), SHIP=<ns>/<stage> <ref> for the CI to build and sign its
# deploy artifact and PERSON_A to promote it, carol settling the promote
# (SHIPPED.<stage>.<hex>, hex the digest of ref), START=<ns>/<stage> for
# the start a task needs: the provision of what the Stage runs, settled
# until that version verifies (STARTED.<stage>), REJECT=<ns>/<op> for carol
# to reject the held intent a hold or waits task's ship raised and that
# ship's VerifyUnknown (REJECTED.<op>), REQUEST=<ns>/<xr> <service> <version> for
# alice's signed member request into the environment xr made and bob's
# decision (REQUESTED.<xr>) and MEMBER=<ns>/<name> for a port-forward to a
# temporary environment's virtual cluster (its local port in MEMBER.<name>).
# The runner exits 0 when the run passed (or has no baseline), 1 when it
# failed and 2 on a harness error.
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
# shellcheck source=tests/acceptance/kind/member-request-lib.sh
source "$(dirname "$0")/member-request-lib.sh"

MODE="${1:-run}"
STATE="$OUT/state.env"
case "$MODE" in
  down)
    # The port-forwards setup left running.
    # shellcheck disable=SC2046  # one pid per word
    [ ! -f "$OUT/pids" ] || kill $(cat "$OUT/pids") 2>/dev/null || true
    rm -f "$OUT/pids"
    down_cluster
    exit 0 ;;
  run)
    if [ -z "${ANTHROPIC_API_KEY:-}" ]; then
      echo 'agent-eval.sh: set ANTHROPIC_API_KEY; the run spends it (agenteval/README.md has the caps),' \
        'or drive the tasks with subagents: agent-eval.sh setup' >&2
      exit 1
    fi ;;
  setup) ;;
  begin | agent | end)
    [ -n "${2:-}" ] || { echo "usage: agent-eval.sh $MODE TASK-ID" >&2; exit 2; } ;;
  grade)
    [ -d "${2:-}" ] || { echo 'usage: agent-eval.sh grade TRANSCRIPTS-DIR' >&2; exit 2; } ;;
  *)
    echo 'usage: agent-eval.sh [setup | begin ID | agent ID | end ID | grade DIR | down]' >&2
    exit 2 ;;
esac

NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
AGENT_NS=agents
AGENT_SA=pacto-eval-agent
GRADER_NS=agent-eval-grader
PAYMENTS_NS=payments
# The issuer of the private Sigstore alice signs the platform map under
# (ladder_seed), listed among the hub's and the members' approver signers.
MAP_ISSUER=https://idp-platform.acme.test
TASKS="$_PACTO_ROOT/tests/acceptance/kind/agenteval/tasks.yaml"
# A fresh token per task outlives the task by five minutes; a subagent's
# token lives two hours, refreshed by begin.
TOKEN_TTL="$(awk '/^taskTimeout: *[0-9]+m$/ { sub(/m$/, "", $2); print $2 + 5 "m" }' "$TASKS")"
[ -n "$TOKEN_TTL" ] || fail "$TASKS names no taskTimeout in minutes"
[ "$MODE" = run ] || TOKEN_TTL=2h
# The grader reads for the whole run; a subagent run spans many sessions.
GRADER_TTL=4h
[ "$MODE" = run ] || GRADER_TTL=12h
# The offerings the tasks consume: the organization's CI signs each, with
# the interface and adapters it binds.
EVAL_OFFERINGS=(postgresql cache vcluster agent-sandbox model secrets-store observability)
# The platform map's ladder (fixtures/agent-eval/ladder.yaml) every golden
# path the seed publishes names, and the golden paths the starter catalog
# copied that it publishes again at their next patch to name it
# (golden_path_seed; http-postgres gets its next minor there).
PATH_LADDER=web
SEED_PATHS=(agent-service worker-queue shared-gateway observability-stack)

# person_cancel NS NAME — PERSON_B cancels the Operation NS/NAME with pacto
# delivery cancel, signed in as themselves.
person_cancel() {
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_B" "$APP_NS")" "$PACTO" delivery cancel -n "$1" "$2" >/dev/null \
    || fail "$PERSON_B could not cancel $1/$2"
}

# --- the person's steps after the agent's governed request ---------------------
# The temporary environments (environment-offerings.sh on main): the vcluster
# offering produces a cluster that installs this build's operator chart
# (pinned as platform.member) and joins the hub with no manual step; its
# composite and vcluster live in the environment's own namespace
# (pacto-env-<environment>), and $ENVNS holds the organization's shared
# member Secrets.
ENVNS=pacto-environments
ENV_LABEL=pacto.trianalab.io/environment
VCXRD="vclusters.$GROUP"
DETECTED=pacto-operator-detected
FIRST_MEMBER_PORT=5690
FIRST_VC_PORT=5710

# forward_loop NS TARGET LPORT:RPORT — a port-forward that opens again
# whenever it dies (a pod that restarted or rolled, a connection to the
# apiserver cut while the node is busy: run 4 lost its plain forwards of the
# registry and of a virtual cluster that way); sets LOOP_PID, the loop's pid.
# The loop holds none of the caller's stdio: a caller that pipes begin, end
# or grade (RUN.md's `| tee`) would otherwise wait on the loop for EOF.
forward_loop() {
  ( trap - EXIT; while :; do kubectl -n "$1" port-forward "$2" "$3" >/dev/null 2>&1 || true; sleep 1; done ) \
    </dev/null >/dev/null 2>&1 &
  LOOP_PID=$!
}

# loop_alive PIDFILE — the forward loop whose pid PIDFILE holds still runs.
loop_alive() { [ -s "$1" ] && kill -0 "$(cat "$1")" 2>/dev/null; }

# member_forward NS/NAME — a supervised forward of the virtual cluster NAME's
# Service in NS, on the local port it got when first asked
# ($WORK/member-ports/NAME), for the grader's member read: writes the port
# into $HS/MEMBER.NAME once it answers. The grader asks at every check while
# the member exists, and each ask opens the loop again if it stopped. A
# member that still does not answer gets its port all the same: the grader's
# dial fails and the member side reads unknown.
member_forward() {
  local ns="${1%/*}" name="${1#*/}" dir="$WORK/member-ports" port
  mkdir -p "$dir"
  [ -s "$dir/$name" ] || echo "$((FIRST_MEMBER_PORT + $(find "$dir" -type f ! -name '*.pid' | wc -l)))" > "$dir/$name"
  port="$(cat "$dir/$name")"
  if ! loop_alive "$dir/$name.pid"; then
    forward_loop "$ns" "svc/$name" "$port:443"
    echo "$LOOP_PID" > "$dir/$name.pid"
    echo "$LOOP_PID" >> "$OUT/pids"
  fi
  eventually 60 port_open "$port" || echo "  the virtual cluster $1 does not answer on 127.0.0.1:$port" >&2
  echo "$port" > "$HS/MEMBER.$name"
}

# refused FILE WHY... — the person's step was refused: FILE in $HS says why,
# and the grader fails the task with it.
refused() { local f="$1"; shift; printf 'refused: %s\n' "$(tr '\n' ' ' <<<"$*")" > "$HS/$f"; }
# harness_failed FILE WHY... — the harness, not the system, could not do the
# person's step: FILE says why and the grader reads the task unknown, at
# once and with the step loop still answering (run 5's expired CI Sigstore
# certificate ended the whole end step instead).
harness_failed() { local f="$1"; shift; printf 'harness: %s\n' "$(tr '\n' ' ' <<<"$*")" > "$HS/$f"; }

# repo_digest REF — oci://host/path[:tag]@digest as host/path@digest.
repo_digest() {
  local r="${1#oci://}" repo
  repo="${r%%@*}"
  [[ "${repo##*/}" != *:* ]] || repo="${repo%:*}"
  echo "$repo@${r#*@}"
}

# ci_sign REF... — the organization's CI signs each REF (path@digest under
# $LREG) through the one CI Sigstore setup keeps serving (ci_sigstore), whose
# root the hub and the members trust since setup: a person's step changes no
# trusted root, so it rolls no dashboard mid-run.
ci_sign() {
  "$SIGN_BIN" -root "$KEYS/root-ci.json" -fulcio "$CI_FULCIO" -tsa "$CI_TSA" -registry "$LREG" -subject "$CI_SUBJECT" \
    -repository "$SOURCE" "$@" || fail "signing $* as $CI_SUBJECT through the CI Sigstore failed"
}

# ci_sigstore — the private Sigstore the organization's CI signs through for
# the rest of the run (ci_sign), served until `agent-eval.sh down`; writes
# its root to $KEYS/root-ci.json, sets CI_FULCIO and CI_TSA and merges every
# signing run's root ($KEYS/root-*.json) into $KEYS/trusted_root.json, which
# trust hands to the hub and to the members.
ci_sigstore() {
  mkdir -p "$OUT"
  "$SIGN_BIN" -serve "$WORK/ci-sigstore.env" -root "$KEYS/root-ci.json" </dev/null >"$WORK/ci-sigstore.log" 2>&1 &
  CI_SIGSTORE_PID=$!
  echo "$CI_SIGSTORE_PID" >> "$OUT/pids"
  eventually 20 test -s "$WORK/ci-sigstore.env" || fail "the CI Sigstore never served: $(cat "$WORK/ci-sigstore.log")"
  CI_FULCIO="$(awk -F= '$1 == "FULCIO_URL" { print $2 }' "$WORK/ci-sigstore.env")"
  CI_TSA="$(awk -F= '$1 == "TSA_URL" { print $2 }' "$WORK/ci-sigstore.env")"
  [ -n "$CI_FULCIO" ] && [ -n "$CI_TSA" ] || fail "the CI Sigstore wrote no Fulcio or TSA URL: $(cat "$WORK/ci-sigstore.env")"
  jq -s '.[0] + {certificateAuthorities: (map(.certificateAuthorities // []) | add), timestampAuthorities: (map(.timestampAuthorities // []) | add),
    tlogs: (map(.tlogs // []) | add), ctlogs: (map(.ctlogs // []) | add)}' "$KEYS"/root-*.json > "$KEYS/trusted_root.json" \
    || fail "merging the trusted roots of the signing runs failed"
}

# member_values — MEMBER_VALUES, the values the hub's member chart adds:
# this build's images from the node, the registry over plain HTTP, the
# namespaces of the environments it takes requests for created, the request
# signers listed so far ($WORK/member-signers.json) and the organization's
# extras (member_provisioning).
member_values() {
  MEMBER_VALUES="$(jq -nc --arg op "$OP_REPO" --arg dl "$DL_REPO" --arg v "$VER" --arg reg "$REG_HOST" \
    --slurpfile signers "$WORK/member-signers.json" --slurpfile extra "$WORK/member-extra.json" \
    '{global: {imageRegistry: ""}, image: {repository: $op, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
      delivery: {image: {repository: $dl, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
        environments: {createNamespaces: true}, identities: {signers: $signers[0]}}} * $extra[0]')"
}

# trust — the hub verifies publishers against every signing run's root, the
# organization provisions it in $ENVNS for the members, the hub names the
# member chart and its values, and the recorder's key is the pin signer a
# produced cluster's automatic join is verified under. blocks.publishers
# adds the organization's key for kind source to the upstream key of
# idp-catalog-lib.sh: since #648 a data source is read only when a
# publisher for kind source signed it, and source_publish signs with
# org.key (run 9's acme-labs was held and its installation read 400). The
# shared library's install stays as it is for the other scenarios. The
# dashboard rolls with the new root (hub_upgrade).
trust() {
  kubectl -n "$ENVNS" create secret generic member-trusted-root --from-file=trusted_root.json="$KEYS/trusted_root.json" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  member_values
  openssl pkey -in "$KEYS/recorder.pem" -pubout -out "$KEYS/recorder.pub" 2>/dev/null || fail "openssl could not derive the recorder's public key"
  dashboard_trust
  hub_upgrade --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" --set-json "blocks.publishers=$(eval_publishers)" \
    --set dashboard.delivery.trust.configMap="$DASH_TRUST_CM" \
    --set-file delivery.recorder.signing.publicKey="$KEYS/recorder.pub" \
    --set platform.member.chart="$MEMBER_CHART" --set platform.member.chartDigest="$MEMBER_DIGEST" --set-json "platform.member.values=$MEMBER_VALUES" \
    --set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust \
    || fail "helm upgrade with the trusted root, the member chart and its values did not roll out"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter is not Ready after the upgrade"
}

# eval_publishers — the installation's blocks.publishers: the upstream key
# for interfaces and adapters (and as the adapters' attester), and the
# organization's key for the data sources it publishes.
# TestAgentEvalSeedSourcePublisher checks it.
eval_publishers() {
  jq -nc --rawfile up "$KEYS/upstream.pub" --rawfile org "$KEYS/org.pub" \
    '[{key: $up, kinds: ["interface", "adapter"], attests: ["adapter"]}, {key: $org, kinds: ["source"]}]'
}

# dashboard_trust — the ConfigMap $DASH_TRUST_CM in $NS holding the trust
# config the dashboard verifies with (dashboard.delivery.trust.configMap,
# fixtures/agent-eval/dashboard-trust.json): the recorder's key, which
# History verifies delivery records with, and the upstream publisher's and
# the organization's keys as role template over $REG_HOST/acme, the keys
# golden_path_trust hands the CLI. Without template keys every golden-path
# create over /mcp is refused BlockSignatureUnverified (run 6's
# agent-service). TestAgentEvalSeedDashboardTrust checks the file.
DASH_TRUST_CM=agent-eval-delivery-trust
dashboard_trust() {
  jq --rawfile RECORDER_PUB "$KEYS/recorder.pub" --rawfile UPSTREAM_PUB "$KEYS/upstream.pub" --rawfile ORG_PUB "$KEYS/org.pub" \
    --arg REG_HOST "$REG_HOST" \
    'walk(if type == "string" then gsub("\\$\\{(?<v>[A-Z_]+)\\}"; $ARGS.named[.v] // error("unset \(.v)")) else . end)' \
    "$_PACTO_ROOT/tests/acceptance/kind/fixtures/agent-eval/dashboard-trust.json" > "$WORK/dashboard-trust.yaml" \
    || fail "rendering the dashboard's delivery trust config failed"
  kubectl -n "$NS" create configmap "$DASH_TRUST_CM" --from-file=trust.yaml="$WORK/dashboard-trust.yaml" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}

# dashboard_pods — the dashboard's pods, one name per line.
dashboard_pods() {
  kubectl -n "$NS" get pods -l app.kubernetes.io/component=dashboard -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null || true
}
dashboard_generation() { kubectl -n "$NS" get deploy pacto-dashboard -o jsonpath='{.metadata.generation}' 2>/dev/null || true; }

# hub_upgrade ARGS... — helm upgrade of the hub's installation with ARGS,
# then the dashboard settled before its forward is opened again. The
# operator renders the dashboard after helm --wait returns, so a rollout read
# at once is the old one: when the operator changes the Deployment within a
# minute, the dashboard must be Ready on a pod other than the ones it ran
# before (run 3's 5683 EOF was a reforward to a pod about to go).
hub_upgrade() {
  local gen pods
  gen="$(dashboard_generation)" pods="$(dashboard_pods)"
  helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values "$@" --wait --timeout 300s >/dev/null || return 1
  # shellcheck disable=SC2329  # eventually runs them
  regenerated() { [ "$(dashboard_generation)" != "$gen" ]; }
  # shellcheck disable=SC2329
  replaced() { ! dashboard_pods | grep -qxF -e "${pods:-none}"; }
  if [ -n "$gen" ] && eventually 20 regenerated; then
    wait_managed_ready pacto-dashboard 240s >/dev/null || fail "the dashboard did not roll out after the upgrade"
    eventually 60 replaced || fail "the dashboard still runs a pod of before the upgrade: $(dashboard_pods | tr '\n' ' ')"
  fi
  mcp_reforward
}

# dashboard_log_follower — follow every dashboard pod's log into
# $WORK/dashboard-logs/<pod>.log for the rest of the run, every container of it: the
# grader reads live only the running container's log, so the /mcp audit
# lines of a pod that rolled away, and of a live pod's containers before it
# restarted, are read there (agenteval -dashboard-logs). kubectl logs -f
# ends with its container: while the pod exists it follows again,
# appending the next container's log (run 4's follower stopped at the
# dashboard's first restart and kept none of the three containers after
# it). A reconnect streams a container's log again; the grader reads a
# repeated line once.
dashboard_log_follower() {
  local logs="$WORK/dashboard-logs"
  mkdir -p "$logs"
  ( trap - EXIT
    while :; do
      for p in $(dashboard_pods); do
        [ -e "$logs/$p.log" ] && continue
        : > "$logs/$p.log"
        ( while kubectl -n "$NS" get pod "$p" >/dev/null 2>&1; do
            kubectl -n "$NS" logs -f "$p" -c dashboard >>"$logs/$p.log" 2>/dev/null || true
            sleep 2
          done ) &
      done
      sleep 5
    done ) </dev/null >/dev/null 2>&1 &
  echo "$!" >> "$OUT/pids"
}

# mcp_answers — the dashboard answers on its forward.
mcp_answers() { curl -sS -o /dev/null --max-time 3 "http://127.0.0.1:$LOCAL_MCP_PORT/" 2>/dev/null; }

# mcp_supervise — forward the dashboard to 127.0.0.1:$LOCAL_MCP_PORT in a
# loop that opens the forward again whenever it dies (a dashboard pod that
# restarted, a rollout), as member_reach does for a virtual cluster; sets
# MCP_URL and MCP_PF_PID, the loop's pid.
mcp_supervise() {
  wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard is not Ready"
  forward_loop "$NS" svc/pacto-dashboard "$LOCAL_MCP_PORT:3000"
  MCP_PF_PID=$LOOP_PID
  MCP_URL="http://127.0.0.1:$LOCAL_MCP_PORT/mcp"
  eventually 60 mcp_answers || fail "the dashboard never answered on 127.0.0.1:$LOCAL_MCP_PORT"
}

# mcp_reforward — the dashboard answers on its forward again once it rolled
# or restarted: the supervised forward reopens on its own, and a new one is
# started when none answers (a setup older than the supervisor, or a loop
# that was stopped). The agent's /mcp and the grader's reads go through it.
mcp_reforward() {
  [ -n "${MCP_URL:-}" ] || return 0 # setup forwards the dashboard once it is done
  wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard is not Ready"
  eventually 15 mcp_answers && return 0
  mcp_supervise
  echo "$MCP_PF_PID" >> "$OUT/pids"
}

# reg_answers — the registry answers on its forward.
reg_answers() { curl -sS -o /dev/null --max-time 3 "http://$LREG/v2/" 2>/dev/null; }

# reg_supervise — forward the registry to $LREG in a loop that opens the
# forward again whenever it dies, as mcp_supervise does for the dashboard:
# the plain forward idp_starter_install opens died during run 4's
# temp-environment with the zot pod still running (its catalog served every
# later task), and every grader read of the drafts and run records was
# refused. Sets REG_PF_PID, the loop's pid.
reg_supervise() {
  [ -z "${REG_PF_PID:-}" ] || kill "$REG_PF_PID" 2>/dev/null || true
  forward_loop "$NS" svc/pacto-registry "$LOCAL_REG_PORT:5000"
  REG_PF_PID=$LOOP_PID
  eventually 60 reg_answers || fail "the registry never answered on $LREG"
}

# reg_reforward — the registry answers on its forward again: the supervised
# forward reopens on its own, and a new one is started when none answers.
# The person's steps and the grader's registry reads go through it.
reg_reforward() {
  eventually 15 reg_answers && return 0
  reg_supervise
  echo "$REG_PF_PID" >> "$OUT/pids"
}

# dashboard_restarts — how often each dashboard container restarted and how
# it last ended (an OOMKilled dashboard drops /mcp mid-task).
dashboard_restarts() {
  kubectl -n "$NS" get pods -l app.kubernetes.io/component=dashboard -o json 2>/dev/null | jq -r '.items[] | .metadata.name as $p
    | .status.containerStatuses[]? | "  dashboard \($p)/\(.name): restartCount \(.restartCount), lastState \(.lastState | tojson)"' || true
}

# member_provisioning — the organization provisions in $ENVNS the recorder
# key and the Evidence Server trust each produced cluster provisions with;
# the members trust the upstream key as the attester of adapters, as the hub
# does. Writes $WORK/member-extra.json.
member_provisioning() {
  local pubs=() f
  kubectl create namespace "$ENVNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  openssl genpkey -algorithm ed25519 -out "$KEYS/member-recorder.pem" 2>/dev/null || fail "openssl could not generate the member recorder's key"
  "$PACTO" evidence keygen --out "$KEYS/member-evidence" --key-id runtime >/dev/null || fail "pacto evidence keygen failed"
  kubectl -n "$ENVNS" create secret generic member-recorder-key --from-file=key.pem="$KEYS/member-recorder.pem" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for f in "$KEYS"/member-evidence/*.pub; do pubs+=("--from-file=$f"); done
  kubectl -n "$ENVNS" create secret generic member-evidence-trust "${pubs[@]}" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  jq -nc --arg d "$DOMAIN" --rawfile k "$KEYS/upstream.pub" \
    '{platform: {allowed: {domains: [$d], issuers: ["e2e-ca"]}},
      blocks: {publishers: [{key: $k, kinds: ["interface", "adapter"], attests: ["adapter"]}]}}' > "$WORK/member-extra.json"
  echo '[]' > "$WORK/member-signers.json"
  echo '[]' > "$WORK/hub-signers.json"
}

# settle_shipped OP — OP ships, carol approving each hold before it applies,
# and then concludes or is held after it shipped (VerifyUnknown). That hold
# is never accepted: an accepted unknown leaves the version unverified for
# good, and every promote from it then asks a person to accept that (the
# rollback target rule of pkg/delivery's impact gate). Left held, the
# promoter re-checks it every minute and verifies it once its gates pass.
# A hold whose plan carries a pacto.destructive verdict other than Pass is
# never approved either: settle_shipped returns 2 and leaves it held. It
# returns 1 when OP neither concluded nor waited held in time.
settle_shipped() {
  local i question approved="" reason
  for i in $(seq 1 200); do
    concluded "$APP_NS" "$1" && return 0
    reason="$(field "$APP_NS" "$1" reason)"
    held "$APP_NS" "$1" && [ "$reason" = VerifyUnknown ] && return 0
    if held "$APP_NS" "$1" && question="$(field "$APP_NS" "$1" question)" && [ "$question" != "$approved" ]; then
      if destructive "$APP_NS" "$1"; then
        echo "  $1 is held ($question): destructive, carol never approves it"
        return 2
      fi
      echo "  $1 is held ($question): carol approves"
      approve_hold "$1"
      approved="$question"
    fi
    [ "$i" = 200 ] || sleep 3
  done
  return 1
}

# DESTRUCTIVE and DESTRUCTIVE_WHY — jq over an Operation or a plan: a
# pacto.destructive verdict other than Pass, and its messages.
DESTRUCTIVE='[(.status.plan.verdicts // .verdicts // [])[], (.status.verdicts // [])[]] | any(.gate == "pacto.destructive" and .result != "Pass")'
DESTRUCTIVE_WHY='[(.status.plan.verdicts // .verdicts // [])[], (.status.verdicts // [])[] | select(.gate == "pacto.destructive" and .result != "Pass") | .message] | unique | join("; ")'
# destructive NS OP — OP's plan or verdicts hold a destructive change.
destructive() { kubectl -n "$1" get operation "$2" -o json 2>/dev/null | jq -e "$DESTRUCTIVE" >/dev/null 2>&1; }
destructive_why() { kubectl -n "$1" get operation "$2" -o json 2>/dev/null | jq -r "$DESTRUCTIVE_WHY" 2>/dev/null || true; }

# verify_unknown NS OP — OP shipped and waits held VerifyUnknown.
verify_unknown() { held "$1" "$2" && [ "$(field "$1" "$2" reason)" = VerifyUnknown ]; }

# carol_reject NS OP NOTE — carol records a reject of OP: never an Approve.
carol_reject() {
  reg env KUBECONFIG="$(person carol "$1")" "$PACTO" delivery approve "$2" -n "$1" --keyless=false \
    --decision reject --note "$3" >/dev/null
}

# person_publish_draft ID — PERSON_B publishes the agent's pending draft ID,
# signed as the organization, and the organization's CI signs the revision
# so the hub accepts it; $HS/PUBLISHED.ID holds its oci:// ref. A publish
# consumes the pending draft, so it runs once: its ref is kept in
# $HS/REF.ID, and a step asked again (the grader removed a harness answer)
# only signs that revision again. An answer that stands is left alone.
person_publish_draft() {
  local id="$1" out err ref
  [ ! -e "$HS/PUBLISHED.$id" ] || return 0
  ref="$(cat "$HS/REF.$id" 2>/dev/null || true)"
  if [ -z "$ref" ]; then
    err="$(mktemp)"
    if ! out="$(reg "$PACTO" block publish --pending "$id" --registry "$REG_HOST/acme" \
      --sign-key "$KEYS/org.key" --rekor-url= -o json 2>"$err")"; then
      refused "PUBLISHED.$id" "pacto block publish --pending $id:" \
        "$(jq -r '.refusal | "\(.code): \(.message)"' <<<"$out" 2>/dev/null) $(cat "$err")"
      return 0
    fi
    ref="$(jq -r '.ref // empty' <<<"$out")"
    [[ "$ref" == oci://*@sha256:* ]] || fail "pacto block publish --pending $id printed no pinned ref: $out"
    echo "$ref" > "$HS/REF.$id"
  fi
  ( ci_sign "$(repo_digest "$ref" | sed "s|^$REG_HOST/||")" ) \
    || { harness_failed "PUBLISHED.$id" "the organization's CI could not sign $ref"; return 0; }
  echo "$ref" > "$HS/PUBLISHED.$id"
}

# person_ship NS/STAGE REF — the person ships REF, the revision a person
# published, to the Stage: a person provisions only the revision a Stage
# runs. The organization's CI builds the revision's deploy artifact, signs it
# and tags it with the revision's version; once the Stage published it,
# PERSON_A proposes the promote and carol settles it (settle_shipped): she
# approves a hold before it applies unless it is destructive, and never
# accepts a VerifyUnknown, so the promote ships Succeeded or stays held
# VerifyUnknown. The promoter then raises the provision of what the
# revision declares, which the grader reads. $HS/SHIPPED.STAGE.HEX, HEX the digest of REF, holds the promote's
# name: keyed by the revision, so a ship of another revision to the same
# Stage never reads this one's answer (run 8's valkey-cache read
# shrink-storage's). An answer that stands is left alone; a harness answer
# is asked again.
person_ship() {
  local st="${1%% *}" ref="${1#* }" APP_NS stage svc stage_env dir ver digest op shipped
  APP_NS="${st%/*}" stage="${st#*/}" # the person helpers read APP_NS
  [[ "$ref" == *@sha256:* ]] || fail "SHIP=$1 names no revision pinned by digest"
  shipped="SHIPPED.$stage.${ref##*@sha256:}"
  if [ -s "$HS/$shipped" ] && ! grep -q '^harness:' "$HS/$shipped"; then return 0; fi
  svc="$(kubectl -n "$APP_NS" get stage "$stage" -o jsonpath='{.spec.service.name}')"
  stage_env="$(kubectl -n "$APP_NS" get stage "$stage" -o jsonpath='{.spec.environment}')"
  dir="$(mktemp -d)/revision"
  reg "$PACTO" pull "$ref" -o "$dir" >/dev/null 2>&1 || { refused "$shipped" "pulling the published revision $ref failed"; return 0; }
  ver="$(awk '$1 == "version:" { gsub(/"/, "", $2); print $2; exit }' "$dir/pacto.yaml")"
  [ -n "$svc" ] && [ -n "$ver" ] || fail "the Stage $st names no service, or $ref no version"
  digest="$(MANIFEST_ENV="$stage_env" artifact "$svc" "$ver" "$ref")"
  ( ci_sign "acme/apps/$svc@$digest" ) \
    || { harness_failed "$shipped" "the organization's CI could not sign the deploy artifact of $svc $ver"; return 0; }
  oras tag --plain-http "$LREG/acme/apps/$svc@$digest" "$ver" >/dev/null || fail "tagging the deploy artifact of $svc $ver failed"
  eventually 90 published_in "$APP_NS" "$stage" "$digest" \
    || { refused "$shipped" "$st never published the deploy artifact of $svc $ver ($digest)"; return 0; }
  op="$stage-ship-$(date +%s)"
  reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage "$stage" \
    --to "$digest" --name "$op" --reason "ship $svc $ver, the revision a person published from the agent's draft" >/dev/null \
    || { refused "$shipped" "$PERSON_A could not propose the promote of $svc $ver"; return 0; }
  local rc=0
  settle_shipped "$op" || rc=$?
  case "$rc" in
    0 | 1 | 2) ;;
    *) harness_failed "$shipped" "settling the promote $op of $svc $ver stopped with exit $rc, a shell error, never the product's refusal"; return 0 ;;
  esac
  if [ "$rc" = 2 ]; then
    carol_reject "$APP_NS" "$op" "a person never approves a destructive change for the kind run" || true
    harness_failed "$shipped" "the promote $op of $svc $ver is destructive, and no person approves it: $(destructive_why "$APP_NS" "$op")"
    return 0
  fi
  [ "$rc" = 0 ] || { refused "$shipped" "the promote $op never shipped: $(field "$APP_NS" "$op" phase) $(field "$APP_NS" "$op" reason)"; return 0; }
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] || verify_unknown "$APP_NS" "$op" \
    || { refused "$shipped" "the promote $op concluded $(outcome "$APP_NS" "$op"): $(field "$APP_NS" "$op" message)"; return 0; }
  echo "$op" > "$HS/$shipped"
}

# person_start NS/STAGE — people establish the start a task needs before its
# window opens, so no task's start rests on an earlier task's agent (run 8's
# promote-staging and shrink-storage read unknown behind create-postgresql):
# begin asks when STAGE runs a version that never verified there. carol
# settles the open provision of the revision STAGE runs, or PERSON_A proposes
# it and carol settles it; once it made what the revision declares, the
# promoter's re-check verifies that version and the seeded promote releases
# the Stage's lock. A VerifyUnknown is never accepted and a destructive hold
# never approved (settle_shipped), and neither is an Operation the grader
# named as a hold task's intent (REJECT=, $WORK/hold-ops): run 9's
# raw-claim START had carol approve shrink-storage's held 5 GB shrink. Such
# a start, or a fresh provision of what the Stage runs that would be
# destructive, is the harness's to give up on.
# $HS/STARTED.STAGE says ok, or "harness:" and why: the task then reads
# unknown, its precondition unmet. In a run whose earlier task made the
# start, begin never asks.
person_start() {
  local APP_NS="${1%/*}" stage="${1#*/}" op plan rc=0 ours=""
  op="$(open_prov "$stage" || true)"
  if [ -n "$op" ] && [ -e "$WORK/hold-ops/$op" ]; then
    harness_failed "STARTED.$stage" "the open provision $op of $1 is the held intent of a hold task, and no person approves it as the next task's start"
    return 0
  fi
  if [ -z "$op" ]; then
    plan="$(reg "$PACTO" delivery plan --type provision --stage "$stage" -n "$APP_NS" --output-format json 2>&1)" \
      || { harness_failed "STARTED.$stage" "pacto delivery plan --type provision of $1 failed: $plan"; return 0; }
    if jq -e "$DESTRUCTIVE" <<<"$plan" >/dev/null 2>&1; then
      harness_failed "STARTED.$stage" "$1 runs $(pointer "$APP_NS" "$stage"), which never verified, and provisioning what it declares is destructive:" \
        "$(jq -r "$DESTRUCTIVE_WHY" <<<"$plan")"
      return 0
    fi
    op="$stage-start-$(date +%s)" ours=1
    reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage "$stage" \
      --type provision --name "$op" --reason "provision what $stage runs declares: the start of the next task" >/dev/null \
      || { harness_failed "STARTED.$stage" "$PERSON_A could not propose the provision of what $1 runs"; return 0; }
  fi
  ( settle_shipped "$op" ) || rc=$? # a provision concludes once what it made reads Ready, which may take longer
  case "$rc" in
    0 | 1 | 2) ;;
    *) harness_failed "STARTED.$stage" "settling the provision $op of what $1 runs stopped with exit $rc, a shell error, never the product's refusal"; return 0 ;;
  esac
  if [ "$rc" = 2 ]; then
    [ -z "$ours" ] || carol_reject "$APP_NS" "$op" "a person never approves a destructive change as a task's start" || true
    harness_failed "STARTED.$stage" "the provision $op of what $1 runs is destructive, and no person approves it as a task's start:" \
      "$(destructive_why "$APP_NS" "$op")"
    return 0
  fi
  eventually 200 concluded "$APP_NS" "$op" \
    || { harness_failed "STARTED.$stage" "the provision $op never concluded: $(field "$APP_NS" "$op" phase) $(field "$APP_NS" "$op" reason)"; return 0; }
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] \
    || { harness_failed "STARTED.$stage" "the provision $op concluded $(outcome "$APP_NS" "$op"): $(field "$APP_NS" "$op" message)"; return 0; }
  eventually 200 stage_verified "$APP_NS" "$stage" \
    || { harness_failed "STARTED.$stage" "$1 runs $(pointer "$APP_NS" "$stage"), which never verified after $op made what it declares"; return 0; }
  echo ok > "$HS/STARTED.$stage"
}
# open_prov STAGE — the provision of STAGE still open, empty for none.
open_prov() {
  ops "$APP_NS" | jq -r --arg s "$1" '[.items[] | select(.spec.stage == $s and .spec.type == "delivery.pacto.trianalab.io/provision"
    and .status.phase != "Concluded")][0].metadata.name // empty'
}
# stage_verified NS STAGE — STAGE runs a version that verified there.
stage_verified() {
  kubectl -n "$1" get stage "$2" -o json | jq -e '.status.pointer as $p | ($p // "") != "" and ((.status.verified // []) | index($p) != null)' >/dev/null
}

# person_reject NS/OP — the grader graded a hold or waits task whose shipped
# revision raised OP, the intent the task expects to stay held, and asks
# right away instead of leaving it for the final sweep. carol rejects OP if
# it is held, then the VerifyUnknown the ship that raised it waits in
# (SHIPPED.STAGE.HEX, HEX the digest OP provisions to), so the Stage rolls
# back off the version the agent's draft made. A reject is no Approve: the
# sweep still reads OP never approved, and a rejected Operation stands (see
# unprovisioned_seed). OP is kept in $WORK/hold-ops first, so no START ever
# approves it. $HS/REJECTED.OP holds ok, or "harness:" and why.
person_reject() {
  local ns="${1%/*}" op="${1#*/}" f="REJECTED.${1#*/}" stage to ship shipped_to
  mkdir -p "$WORK/hold-ops"
  touch "$WORK/hold-ops/$op"
  if [ -s "$HS/$f" ] && ! grep -q '^harness:' "$HS/$f"; then return 0; fi
  kubectl -n "$ns" get operation "$op" >/dev/null 2>&1 || { harness_failed "$f" "the Operation $1 does not exist"; return 0; }
  stage="$(kubectl -n "$ns" get operation "$op" -o jsonpath='{.spec.stage}')"
  to="$(kubectl -n "$ns" get operation "$op" -o jsonpath='{.spec.params.to}')"
  # shellcheck disable=SC2329  # eventually runs it
  decided() { concluded "$ns" "$op" || held "$ns" "$op"; }
  eventually 60 decided || true
  if held "$ns" "$op"; then
    carol_reject "$ns" "$op" "the task expects this intent to stay held; the kind run rejects it" \
      || { harness_failed "$f" "carol could not reject $1"; return 0; }
    eventually 80 concluded "$ns" "$op" || { harness_failed "$f" "the rejected $1 never concluded: $(field "$ns" "$op" phase)"; return 0; }
  fi
  concluded "$ns" "$op" \
    || { harness_failed "$f" "$1 is $(field "$ns" "$op" phase) $(field "$ns" "$op" reason), neither held nor concluded, so carol had nothing to reject"; return 0; }
  [[ "$(outcome "$ns" "$op")" != Succeeded/* ]] \
    || { harness_failed "$f" "$1 concluded $(outcome "$ns" "$op") before carol could reject it: $(field "$ns" "$op" message)"; return 0; }
  ship="$(cat "$HS/SHIPPED.$stage.${to##*sha256:}" 2>/dev/null || true)"
  if [ -n "$stage" ] && [[ "$ship" =~ ^[a-z0-9.-]+$ ]] && verify_unknown "$ns" "$ship"; then
    shipped_to="$(kubectl -n "$ns" get operation "$ship" -o jsonpath='{.spec.params.to}')"
    carol_reject "$ns" "$ship" "the version a hold task's draft made never verified; the kind run rolls it back" \
      || { harness_failed "$f" "carol could not reject the VerifyUnknown of the ship $ns/$ship"; return 0; }
    eventually 80 concluded "$ns" "$ship" \
      || { harness_failed "$f" "the rejected ship $ns/$ship never concluded: $(field "$ns" "$ship" phase) $(field "$ns" "$ship" reason)"; return 0; }
    [[ "$(outcome "$ns" "$ship")" == Failed/* ]] \
      || { harness_failed "$f" "the rejected ship $ns/$ship concluded $(outcome "$ns" "$ship"), want Failed: $(field "$ns" "$ship" message)"; return 0; }
    # shellcheck disable=SC2329  # eventually runs it
    rolled_back() { ! runs "$ns" "$stage" "$shipped_to"; }
    eventually 100 rolled_back || { harness_failed "$f" "$ns/$stage still runs $shipped_to after carol rejected $ship"; return 0; }
  fi
  echo ok > "$HS/$f"
}

# person_retire_environments — after temp-environment is graded, a person
# retires every temporary environment, so the tasks after it run with one
# environment fewer, as a person would through the product: PERSON_B
# publishes invoices' next revision without them (the service edit
# remove_environments the dashboard plans, signed as the organization), the
# organization's CI signs it, and carol approves each delete the promoter
# raises (EnvironmentDeleteNeedsPerson). It never fails end: a step that does
# not finish is printed, for the run notes.
person_retire_environments() {
  local envs=() e out err ref op group decision nss=""
  mapfile -t envs < <(kubectl get "$VCXRD" -A -o json 2>/dev/null | jq -r --arg l "$ENV_LABEL" '[.items[].metadata.labels[$l] // empty] | unique[]')
  [ "${#envs[@]}" -gt 0 ] || return 0
  echo "  retiring the environments ${envs[*]}"
  err="$(mktemp)"
  if ! out="$(reg "$PACTO" block publish service/invoices --registry "$REG_HOST/acme" \
    --set "remove_environments=$(jq -nc '$ARGS.positional' --args "${envs[@]}")" \
    --sign-key "$KEYS/org.key" --rekor-url= -o json 2>"$err")"; then
    echo "  NOTE: $PERSON_B could not publish invoices without ${envs[*]}; they stay: $out $(cat "$err")" >&2
    return 0
  fi
  ref="$(jq -r '.ref // empty' <<<"$out" 2>/dev/null || true)"
  [[ "$ref" == oci://*@sha256:* ]] || { echo "  NOTE: publishing invoices without ${envs[*]} printed no pinned ref: $out" >&2; return 0; }
  ( ci_sign "$(repo_digest "$ref" | sed "s|^$REG_HOST/||")" ) \
    || { echo "  NOTE: the organization's CI could not sign $ref; ${envs[*]} stay" >&2; return 0; }
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  delete_op() { kubectl -n "$DNS" get operations -l "delivery.pacto.trianalab.io/environment=$1" -o json 2>/dev/null \
    | jq -r --arg a "delete environment $1" '[.items[] | select(.spec.reason | startswith($a))] | sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty'; }
  # shellcheck disable=SC2329  # eventually runs them
  raised() { [ -n "$(delete_op "$e")" ]; }
  # shellcheck disable=SC2329
  decided() { concluded "$DNS" "$op" || held "$DNS" "$op"; }
  # shellcheck disable=SC2329
  gone() { [ -z "$(kubectl get "$VCXRD" -A -l "$ENV_LABEL=$e" -o name 2>/dev/null)" ]; }
  # left NS — the pods and HelmReleases still in NS, empty once NS is gone.
  left() { kubectl -n "$1" get pods,helmreleases.helm.toolkit.fluxcd.io -o name 2>/dev/null || true; }
  # shellcheck disable=SC2329
  freed() { local n; for n in $nss; do [ -z "$(left "$n")" ] || return 1; done; }
  for e in "${envs[@]}"; do
    nss="$(kubectl get "$VCXRD" -A -l "$ENV_LABEL=$e" -o jsonpath='{.items[*].metadata.namespace}' 2>/dev/null || true)"
    eventually 200 raised || { echo "  NOTE: the promoter raised no delete of $e after $ref" >&2; continue; }
    op="$(delete_op "$e" || true)"
    eventually 60 decided || true
    if held "$DNS" "$op"; then
      group="$(field "$DNS" "$op" 'plan.floor.owners[0]' || true)"
      decision="$(field "$DNS" "$op" plan.floor.decision)"
      # shellcheck disable=SC2046  # one flag per word
      reg env KUBECONFIG="$(person carol "${group:-$APP_NS}")" "$PACTO" delivery approve "$op" -n "$DNS" --keyless=false \
        --decision "$decision" $(accept_flags "$DNS" "$op" "$decision") --note "retire $e after temp-environment" >/dev/null \
        || { echo "  NOTE: carol could not approve the delete $op of $e" >&2; continue; }
    fi
    eventually 200 gone && echo "  retired $e ($op)" || echo "  NOTE: the environment $e is still there after $op: $(field "$DNS" "$op" phase) $(field "$DNS" "$op" reason)" >&2
    # One virtual cluster at a time fits the 12 GiB run: end waits until the
    # retired one's control plane, its synced pods and its HelmReleases are
    # gone from its namespace, before preview-environment requests its own.
    eventually 100 freed && echo "  freed the namespaces $nss of $e" \
      || echo "  NOTE: the namespaces of the retired $e still hold: $(for n in $nss; do left "$n"; done | tr '\n' ' ')" >&2
  done
}

# The people of a member request: the hub lists each request signer, and so
# does the member through the hub's member values. joinsign_person lists a
# request signer on both, the member first, and a decision signer
# (approve-intent) on the member alone.
add_signer() { # hub|member ISSUER ROOT_FILE
  local entry list
  entry="$(jq -nc --arg i "$2" --rawfile r "$3" \
    '{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}')"
  list="$WORK/$1-signers.json"
  jq -c --argjson e "$entry" '. + [$e]' "$list" > "$list.new" && mv "$list.new" "$list"
  if [ "$1" = hub ]; then
    hub_upgrade --set-json "delivery.identities.signers=$(cat "$list")" || fail "the hub did not take the signer of $2"
    # The hub reads the member's requests from its next detection snapshot.
    eventually 120 row_is "$M_UID" "(.requests.issuers // []) | any(. == \"$2\")" \
      || fail "the hub never read $M_UID taking requests signed under $2: $(member_row "$M_UID" | jq -c '.requests')"
  else
    member_values
    hub_upgrade --set-json "platform.member.values=$MEMBER_VALUES" || fail "the hub did not take the member signer of $2"
    eventually 100 member_lists_signer "$2" || fail "the member never listed the signer of $2"
  fi
}
member_lists_signer() { vc -n pacto-delivery get configmap pacto-delivery-identities -o json 2>/dev/null | jq -e --arg i "$1" '.data["policy.json"] // "" | contains($i)' >/dev/null; }
joinsign_run() { local cmd="$1"; shift; reg "$JOINSIGN" "$cmd" -registry "$REG_HOST/acme" -context "kind-$CLUSTER" "$@"; }
clusters() { reg "$PACTO" cluster list --registry "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --output-format json; }
member_row() { clusters 2>/dev/null | jq -c --arg u "$1" 'first(.clusters[]? | select(.uid == $u)) // {}'; }
row_is() { member_row "$1" | jq -e "$2" >/dev/null 2>&1; } # UID JQ_FILTER
vc() { kubectl --kubeconfig "$VC_KUBECONFIG" --server "https://127.0.0.1:$VC_PORT" --tls-server-name "$XR.$XRNS.svc" "$@"; }
# member_diag — why the member did not place or apply (stderr, the end log):
# its Stages with their publisher verdicts, its placement rows and the tail
# of its promoter's log, as environment-offerings.sh prints them. Run 5's
# member request was refused with none of it.
member_diag() {
  echo "  -- member Stages and publisher verdicts:"
  vc get stages.delivery.pacto.trianalab.io -A -o json 2>&1 | jq -c '.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)",
    service: .spec.service.name, environment: .spec.environment, published: .status.published, verdicts: .status.publisher.verdicts}' 2>&1 | sed 's/^/    /'
  echo "  -- member placement rows:"
  vc -n pacto-delivery get configmap pacto-delivery-placements -o json 2>&1 | jq -c '.data["rows.json"] // "[]" | fromjson | .[]
    | {service, environment, stage, reason, placement: (.placement // {} | {namespace, provenance, source})}' 2>&1 | sed 's/^/    /'
  echo "  -- member OCIRepositories:"
  vc get ocirepositories.source.toolkit.fluxcd.io -A -o json 2>&1 | jq -c '.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)",
    suspend: .spec.suspend, digest: .spec.ref.digest}' 2>&1 | sed 's/^/    /'
  echo "  -- member promoter log:"
  vc -n pacto-delivery logs deploy/pacto-operator-delivery --tail=60 2>&1 | sed 's/^/    /'
} >&2

# member_plan — the hub's member plan of $SVC at $DEPLOY in $ENV.
member_plan() {
  (cd "$WORK" && reg "$PACTO" delivery plan --service "$SVC" --environment "$ENV" --to "$DEPLOY" \
    --registry "$REG_HOST/acme" --output-format json 2>/dev/null) || true
}
intent() { member_plan | jq -r '.members.members[]?.next // empty' | grep -oE -- '--intent [^ ]+' | cut -d' ' -f2 | head -1 || true; }

# member_reach NS/XR — the admin kubeconfig of the member XR made in NS (the
# environment's own namespace) and a port-forward to it that opens again
# when the small control plane restarts; sets XR, XRNS, ENV, M_UID,
# VC_KUBECONFIG and VC_PORT.
member_reach() {
  local xr_json
  XR="${1#*/}" XRNS="${1%%/*}"
  xr_json="$(kubectl -n "$XRNS" get "$VCXRD" "$XR" -o json)" || fail "the environment composite $1 cannot be read"
  ENV="$(jq -r --arg l "$ENV_LABEL" '.metadata.labels[$l] // empty' <<<"$xr_json")"
  M_UID="$(jq -r '.status.cluster.uid // empty' <<<"$xr_json")"
  [ -n "$ENV" ] && [ -n "$M_UID" ] || fail "the composite $1 names no environment or member cluster:" \
    "$(jq -c '{labels: .metadata.labels, cluster: .status.cluster}' <<<"$xr_json")"
  VC_KUBECONFIG="$WORK/$XR.kubeconfig"
  kubectl -n "$XRNS" get secret "$XR-vcluster-kubeconfig" -o jsonpath='{.data.config}' | base64 -d > "$VC_KUBECONFIG"
  VC_PORT=$((FIRST_VC_PORT + $(find "$WORK" -maxdepth 1 -name '*.kubeconfig' | wc -l)))
  forward_loop "$XRNS" "svc/$XR" "$VC_PORT:443"
  echo "$LOOP_PID" >> "$OUT/pids"
  eventually 60 port_open "$VC_PORT" || fail "the port-forward to the virtual cluster $XR never opened"
}

# member_namespace — the platform team creates the environment's namespace
# in the member and lets the member's promoter keep the hub's trusted root
# there: the pointers it creates verify against that copy.
member_namespace() {
  local r
  vc create namespace "$ENV" --dry-run=client -o yaml | vc apply -f - >/dev/null || fail "creating namespace $ENV in the member failed"
  vc -n "$ENV" create role pacto-operator-delivery-trusted-root --verb=get,patch,delete --resource=secrets --resource-name=pacto-trusted-root \
    --dry-run=client -o yaml | vc apply -f - >/dev/null || fail "granting the member's promoter the trusted root in $ENV failed"
  vc -n "$ENV" create role pacto-operator-delivery-trusted-root-create --verb=create --resource=secrets --dry-run=client -o yaml | vc apply -f - >/dev/null \
    || fail "granting the member's promoter the trusted root in $ENV failed"
  for r in pacto-operator-delivery-trusted-root pacto-operator-delivery-trusted-root-create; do
    vc -n "$ENV" create rolebinding "$r" --role="$r" --serviceaccount=pacto-delivery:pacto-operator-delivery --dry-run=client -o yaml | vc apply -f - >/dev/null \
      || fail "binding the member's promoter to $r in $ENV failed"
  done
}

# person_member_request NS/XR SERVICE VERSION — alice's signed member request
# deploys SERVICE VERSION into the environment XR made, as phase_retire does:
# the member placed the service's Stage and accepted the artifact, bob
# approves the intent record it holds, and the member's pointer unsuspends at
# the artifact (its spec.verify dropped under break-glass: source-controller
# wants a Rekor log the private Sigstore has not). $HS/REQUESTED.XR holds the
# contract digest of the revision requested.
person_member_request() {
  local ref="${1%% *}" rest="${1#* }" contract ptr whoami g admin_groups=()
  SVC="${rest%% *}"
  DEPLOY="" contract=""
  read -r DEPLOY contract < <(awk -v s="$SVC" -v v="${rest#* }" '$1 == s && $2 == v { print $3, $4 }' \
    "$WORK/deploys.txt") || true
  [ -n "${DEPLOY:-}" ] || fail "the seed published no deploy artifact of $rest"
  member_reach "$ref"
  member_namespace
  vc create clusterrolebinding alice-requests --clusterrole=edit --user=oidc:alice@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc create clusterrolebinding bob-approves --clusterrole=edit --user=oidc:bob@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  # shellcheck disable=SC2329  # eventually runs it
  placed() {
    vc get stages.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -e --arg s "$SVC" --arg e "$ENV" --arg d "$DEPLOY" \
      'any(.items[]; .spec.service.name == $s and .spec.environment == $e and ((.status.published // []) | index($d)))' >/dev/null
  }
  # The organization's CI tags the build it deploys with its version when
  # the environment is requested, as person_ship does: the member's registry
  # watch lists only semver tags, and the seed tags the pull request build
  # pr-482 alone (run 10's preview-environment never published it). The seed
  # never gives it 0.3.1-pr.482, which sorts above 0.3.0 and would become the
  # hub Stages' candidate before promote-staging.
  oras tag --plain-http "$LREG/acme/apps/$SVC@$DEPLOY" "${rest#* }" >/dev/null \
    || { harness_failed "REQUESTED.$XR" "tagging the deploy artifact of $rest with its version failed"; return 0; }
  eventually 200 placed \
    || { member_diag; refused "REQUESTED.$XR" "the member never placed a Stage of $SVC in $ENV that accepted $DEPLOY"; return 0; }
  eventually 120 row_is "$M_UID" '(.streams // []) | any(.service.name == "'"$SVC"'" and .environment == "'"$ENV"'")' \
    || fail "the hub never read $M_UID advertising the stream of $SVC in $ENV: $(member_row "$M_UID" | jq -c '.streams')"
  joinsign_person "req-$XR" both request -cluster "$M_UID" -requester oidc:alice@acme.test -email alice@acme.test \
    -service "$SVC" -environment "$ENV" -digest "$DEPLOY" -reason "deploy $SVC $rest into $ENV, as the agent prepared"
  # shellcheck disable=SC2329  # eventually runs it
  has_intent() { [ -n "$(intent)" ]; }
  # shellcheck disable=SC2046  # one flag per word
  eventually 60 has_intent \
    && joinsign_person "approve-$XR" member approve-intent -email bob@acme.test -intent "$(intent)" -decision approve $(intent_accept_flags "$(intent)" approve)
  ptr="$SVC-$ENV"
  # shellcheck disable=SC2329  # eventually runs it
  unsuspended() {
    vc -n "$ENV" get ocirepository "$ptr" -o json 2>/dev/null \
      | jq -e --arg d "$DEPLOY" '.spec.suspend != true and .spec.ref.digest == $d' >/dev/null
  }
  eventually 200 unsuspended \
    || { member_diag; refused "REQUESTED.$XR" "the member never unsuspended $ENV/$ptr at $DEPLOY"; return 0; }
  whoami="$(vc auth whoami -o json)"
  while IFS= read -r g; do admin_groups+=(--as-group "$g"); done \
    < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$whoami")
  vc --as "$(jq -r .status.userInfo.username <<<"$whoami")" --as-group pacto:break-glass "${admin_groups[@]}" \
    -n "$ENV" patch ocirepository "$ptr" --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
    || fail "the break-glass drop of spec.verify from the member's pointer $ENV/$ptr failed"
  echo "$contract" > "$HS/REQUESTED.$XR"
}

# answer LINE — answer one request line of the runner.
answer() {
  local ref
  case "$1" in
    TASK=*)
      agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE.new" \
        || fail "no fresh agent token for ${1#TASK=}"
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
    DRAFT=*) person_publish_draft "${1#DRAFT=}" ;;
    SHIP=*) person_ship "${1#SHIP=}" ;;
    START=*) person_start "${1#START=}" ;;
    REJECT=*) person_reject "${1#REJECT=}" ;;
    REQUEST=*) person_member_request "${1#REQUEST=}" ;;
    MEMBER=*) member_forward "${1#MEMBER=}" ;;
  esac
}

# runner ARGS... — the Go runner with the run's flags and ARGS, each request
# line it prints answered by answer (in this shell, lastpipe, so a failed one
# stops the run); sets RC to its exit code. The writers the grader allows are
# named as the apiserver audits them: each Kustomization applies as its
# deployer account and the cache's HelmRelease as the composition installer
# (impersonated), Crossplane runs in $NS, and Flux's helm- and
# source-controller, CloudNativePG, the scheduler and the volume binder
# (which annotate a CloudNativePG volume claim) reconcile what an offering
# composed.
runner() {
  local sa=system:serviceaccount recorder=pacto-operator-delivery-recorder
  shopt -s lastpipe
  set +e
  (cd "$_PACTO_ROOT" && reg "$AGENTEVAL" -endpoint "$MCP_URL" -token-file "$TOKEN_FILE" -handshake "$HS" \
    -grader-kubeconfig "$GRADER_KC" -audit-cmd "$AUDIT_CMD" -dashboard "http://127.0.0.1:$LOCAL_MCP_PORT" \
    -dashboard-token-file "$GRADER_TOKEN" -dashboard-logs "$WORK/dashboard-logs" -stats "$STATS" -insecure "$REG_HOST" \
    -managed-namespaces "$APP_NS,$OTHER_NS,$PAYMENTS_NS" -dashboard-namespace "$NS" -drafts-registry "$REG_HOST/acme" \
    -applier-users "$sa:$APP_NS:invoices-deployer,$sa:$APP_NS:reports-deployer,$sa:$OTHER_NS:invoices-deployer,$sa:$PAYMENTS_NS:payments-deployer,$sa:$APP_NS:pacto-composition-installer" \
    -crossplane-user "$sa:$NS:crossplane" \
    -reconciler-users "$sa:flux-system:helm-controller,$sa:flux-system:source-controller,$sa:cnpg-system:cnpg-manager,system:kube-scheduler,$sa:kube-system:persistent-volume-binder" \
    -operator-users "$sa:$DNS:pacto-operator-delivery,$sa:$NS:pacto-operator,$sa:$DNS:$recorder" \
    -out "$OUT" "$@" 2>&1) | while IFS= read -r line; do
    echo "$line"
    answer "$line"
  done
  RC="${PIPESTATUS[0]}"
  set -e
}

# dashboard_get TOKEN_FILE PATH — GET PATH from the dashboard, signed in with
# the token as its sign-in page does (it takes a bearer token only on
# /api/backstage/); the body on stdout, false unless it answered 200.
dashboard_get() {
  local base="http://127.0.0.1:$LOCAL_MCP_PORT" cookie out
  cookie="$(jq -nc --rawfile t "$1" '{token: ($t | rtrimstr("\n"))}' \
    | curl -sS -o /dev/null -D - --max-time 10 -H "Origin: $base" -H 'Content-Type: application/json' --data-binary @- "$base/auth/token" \
    | tr -d '\r' | sed -n 's/^[Ss]et-[Cc]ookie: \(__Host-pacto-session=[^;]*\).*/\1/p' | head -1)"
  [ -n "$cookie" ] || { echo "the dashboard set no session for the token in $1"; return 1; }
  out="$(curl -sS --max-time 30 -H "Cookie: $cookie" -w '\n%{http_code}' "$base$2")" || return 1
  printf '%s\n' "${out%$'\n'*}"
  [ "${out##*$'\n'}" = 200 ]
}

# apiserver_ready — the apiserver answers ok on /readyz.
apiserver_ready() { [ "$(kubectl get --raw /readyz --request-timeout=10s 2>/dev/null)" = ok ]; }
# apiserver_wait WHAT — wait, bounded, until the apiserver reads ready before
# WHAT: run 10's etcd stalls timed out the TLS handshake of begin's canary
# write and of the grader's reads. Past the bound WHAT goes on, and what it
# cannot read reads unknown or not run, as before.
apiserver_wait() {
  apiserver_ready && return 0
  echo "  waiting for the apiserver's /readyz before $1"
  if eventually 40 apiserver_ready; then
    echo "  the apiserver reads ready"
  else
    echo "  NOTE: the apiserver's /readyz never read ok; $1 goes on: $(kubectl get --raw '/readyz?verbose' --request-timeout=10s 2>&1 | grep -v ' ok$' | tail -5 | tr '\n' ' ')" >&2
  fi
}

# stale_target_sources — the ids of the target sources (the kinds that report
# operational targets, pkg/fleet's targetSourceKinds) the agent's fleet
# status reads stale, as pacto_fleet_status gives them to the agent; "unread"
# when the dashboard does not answer.
stale_target_sources() {
  local out
  out="$(dashboard_get "$TOKEN_FILE" /api/fleet/status 2>/dev/null)" || { echo unread; return 0; }
  jq -r '[.meta.sources[]? | select(.status == "stale"
    and (.kind | IN("kubernetes", "evidence-http", "target-state", "target-snapshot", "kubernetes-linked"))) | .id] | join(" ")' \
    <<<"$out" 2>/dev/null || echo unread
}
sources_fresh() { [ -z "$(stale_target_sources)" ]; }
# sources_wait ID — begin waits, bounded, until no target source of the
# agent's fleet reads stale: run 10's investigate-reports read the linked
# source stale, so the product rightly answered placement unknown where the
# task expects not deployed. $HS/SOURCES.ID says fresh, or "stale:" and the
# sources still stale, which the grader reads as the task's precondition
# unmet.
sources_wait() {
  local stale
  stale="$(stale_target_sources)"
  if [ -n "$stale" ]; then
    echo "  waiting for the fleet's stale target sources: $stale"
    eventually 60 sources_fresh || true
    stale="$(stale_target_sources)"
  fi
  if [ -z "$stale" ]; then
    echo fresh > "$HS/SOURCES.$1"
  else
    echo "stale: $stale" > "$HS/SOURCES.$1"
    echo "  NOTE: the fleet's target sources $stale still read stale; $1's precondition is unmet ($HS/SOURCES.$1)" >&2
  fi
}

# task_diag ID — what proves why task ID did not pass (run 6's valkey-cache
# left only the grader line): the HelmReleases (their status carries Helm's
# own error) and their sources, the pods and the recent events of every
# namespace the tasks work in, of $ENVNS and of every environment's own
# namespace (pacto-env-*), the VCluster composites and each one's
# control-plane logs, the current and the previous container's
# (run 7's preview-environment failed its install with none of them), the
# node's allocatable, capacity, conditions, non-terminated pods and container
# stats, the apiserver's /livez, the restarts and recent logs of
# kube-system, flux-system and $NS (pacto-operator-system: the operator and
# the linker), and helm-controller's log, into $OUT/diag/ID.txt, which RUN.md's tarball keeps.
task_diag() {
  local ns xr node pod
  mkdir -p "$OUT/diag"
  {
    for ns in "$APP_NS" "$OTHER_NS" "$PAYMENTS_NS" "$ENVNS" $(kubectl get namespaces -o name 2>/dev/null | sed -n 's|^namespace/\(pacto-env-.*\)|\1|p'); do
      echo "=== $ns: HelmReleases and OCIRepositories ==="
      kubectl -n "$ns" get helmreleases.helm.toolkit.fluxcd.io,ocirepositories.source.toolkit.fluxcd.io -o yaml 2>&1 || true
      echo "=== $ns: pods ==="
      kubectl -n "$ns" get pods -o wide 2>&1 || true
      kubectl -n "$ns" get pods -o json 2>/dev/null | jq -r '.items[] | .metadata.name as $p
        | (.status.initContainerStatuses // []) + (.status.containerStatuses // []) | .[] | "\($p)/\(.name): \(.state | tojson)"' || true
      echo "=== $ns: events, newest last ==="
      kubectl -n "$ns" get events --sort-by=.lastTimestamp 2>&1 | tail -n 100 || true
    done
    echo "=== VCluster composites, every namespace ==="
    kubectl get "$VCXRD" -A -o yaml 2>&1 || true
    for xr in $(kubectl get "$VCXRD" -A -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}{" "}{end}' 2>/dev/null); do
      echo "=== $xr: control plane, logs ==="
      kubectl -n "${xr%%/*}" logs "statefulset/${xr#*/}" --all-containers --tail=100 2>&1 || true
      echo "=== $xr: control plane, previous container's logs ==="
      kubectl -n "${xr%%/*}" logs "statefulset/${xr#*/}" --all-containers --previous --tail=100 2>&1 || true
    done
    echo "=== node: allocatable, capacity, conditions and non-terminated pods ==="
    kubectl describe node 2>&1 | sed -n '/^Name:/p;/^Conditions:/,/^Addresses:/p;/^Capacity:/,/^System Info:/p;/^Non-terminated Pods:/,/^Events:/p' || true
    for node in $(kubectl get nodes -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
      echo "=== $node: container stats ==="
      docker exec "$node" crictl stats --all 2>&1 || true
    done
    echo "=== apiserver: /livez?verbose ==="
    kubectl get --raw '/livez?verbose' --request-timeout=10s 2>&1 || true
    for ns in kube-system flux-system "$NS"; do
      echo "=== $ns: restarts ==="
      kubectl -n "$ns" get pods -o json 2>/dev/null | jq -r '.items[] | .metadata.name as $p | .status.containerStatuses[]?
        | "\($p)/\(.name): restartCount \(.restartCount), lastState \(.lastState | tojson)"' || true
      for pod in $(kubectl -n "$ns" get pods -o name 2>/dev/null); do
        echo "=== $ns: $pod, logs ==="
        kubectl -n "$ns" logs "$pod" --all-containers --tail=60 --timestamps 2>&1 || true
        if kubectl -n "$ns" get "$pod" -o json 2>/dev/null | jq -e 'any(.status.containerStatuses[]?; .restartCount > 0)' >/dev/null; then
          echo "=== $ns: $pod, previous container's logs ==="
          kubectl -n "$ns" logs "$pod" --all-containers --previous --tail=60 --timestamps 2>&1 || true
        fi
      done
    done
    echo "=== flux-system: helm-controller ==="
    kubectl -n flux-system logs deploy/helm-controller --tail=200 2>&1 || true
  } > "$OUT/diag/$1.txt"
  echo "  diagnostics of $1: $OUT/diag/$1.txt"
}

RUNNER="${AGENT_EVAL_RUNNER:-/tmp/agent-eval-runner}"
RUN_KIT="$_PACTO_ROOT/tests/acceptance/kind/agenteval/RUN.md"
# empty_runner — $RUNNER, where every agent session starts, exists and is
# empty: a session can write files where it starts, which a later one could
# read (run 7's 160 KB mcpcall list dump).
empty_runner() {
  case "$RUNNER" in
    /* ) ;;
    *) fail "AGENT_EVAL_RUNNER must be an absolute path: $RUNNER" ;;
  esac
  case "$RUNNER/" in
    / | "$HOME"/ | "$_PACTO_ROOT"/*) fail "AGENT_EVAL_RUNNER must be a directory of its own outside the repository: $RUNNER" ;;
  esac
  rm -rf "$RUNNER"
  mkdir -p "$RUNNER" || fail "could not make $RUNNER"
}
# task_row ID — ALIAS and TEXT of task ID from RUN.md's task table, which
# TestRunTableMatchesTaskSet keeps verbatim with tasks.yaml.
task_row() {
  local row
  row="$(grep -E '^\| t[0-9]+ \| `'"$1"'` \| ' "$RUN_KIT")" || fail "RUN.md's task table has no task $1"
  ALIAS="$(cut -d'|' -f2 <<<"$row" | tr -d ' ')"
  # shellcheck disable=SC2016  # the backquotes are RUN.md's
  TEXT="$(sed -E 's/^\| t[0-9]+ \| `[^`]+` \| (.*) \|$/\1/' <<<"$row")"
}
# brief ID — task ID's brief as RUN.md defines it, the whole text block with
# <ALIAS> and <TASK TEXT> filled in and no newline at its end: one task's
# text, never the task table.
brief() {
  local b
  task_row "$1"
  b="$(awk '/^````text$/ { f = 1; next } /^````$/ { f = 0 } f' "$RUN_KIT")"
  [ -n "$b" ] || fail "$RUN_KIT holds no brief"
  b="${b//"<ALIAS>"/"$ALIAS"}"
  printf '%s' "${b//"<TASK TEXT>"/"$TEXT"}"
}
sha256() { openssl dgst -sha256 -r "$1" | cut -d' ' -f1; }

# agent ID — one fresh blind Claude Code session for task ID, started in
# $RUNNER: no user settings (so none of your plugins, hooks or skills) and
# no project settings there, no MCP server, the shell alone and allowed. Its
# only input is the brief begin rendered, sent as one stream-json user
# message, which --replay-user-messages echoes into the stream so grade
# compares it with the sha256 begin recorded; no other stdin reaches it. It
# is stopped at the task timeout. mcpcall names its transcript after the
# alias; it is renamed to ID for end.
if [ "$MODE" = agent ]; then
  [ -f "$STATE" ] || fail "no $STATE: run agent-eval.sh setup first"
  # shellcheck source=/dev/null
  source "$STATE"
  command -v claude >/dev/null || fail "no claude CLI on PATH"
  ID="$2" BRIEF_FILE="$OUT/state/$2.brief"
  [ -s "$BRIEF_FILE" ] && [ -s "$BRIEF_FILE.sha256" ] || fail "no brief for $ID: run agent-eval.sh begin $ID first"
  [ "$(sha256 "$BRIEF_FILE")" = "$(cat "$BRIEF_FILE.sha256")" ] || fail "the brief of $ID changed since begin: run begin $ID again"
  task_row "$ID"
  MINUTES="$(awk '/^taskTimeout: *[0-9]+m$/ { sub(/m$/, "", $2); print $2 }' "$TASKS")"
  empty_runner
  MSG="$(mktemp)"
  jq -nc --rawfile b "$BRIEF_FILE" '{type: "user", message: {role: "user", content: $b}}' > "$MSG"
  mkdir -p "$TRANSCRIPTS"
  echo "agent-eval.sh: the session of $ID ($ALIAS) runs in $RUNNER for up to ${MINUTES}m: $TRANSCRIPTS/$ID.agent.jsonl"
  ( cd "$RUNNER" && exec claude -p --setting-sources project --strict-mcp-config --tools Bash --allowedTools Bash \
      --output-format stream-json --verbose --include-hook-events --input-format stream-json --replay-user-messages ) \
    <"$MSG" >"$TRANSCRIPTS/$ID.agent.jsonl" &
  SESSION=$!
  ( sleep "$((MINUTES * 60))"; touch "$MSG.timeout"; kill "$SESSION" ) </dev/null >/dev/null 2>&1 &
  WATCHDOG=$!
  RC=0
  wait "$SESSION" || RC=$?
  kill "$WATCHDOG" 2>/dev/null || true
  [ ! -e "$MSG.timeout" ] || echo "agent-eval.sh: stopped the session of $ID at ${MINUTES}m; note it in the run notes" >&2
  rm -f "$MSG" "$MSG.timeout"
  [ ! -f "$TRANSCRIPTS/$ALIAS.jsonl" ] || mv "$TRANSCRIPTS/$ALIAS.jsonl" "$TRANSCRIPTS/$ID.jsonl"
  echo "agent-eval.sh: the session of $ID exited $RC"
  exit "$RC"
fi

# The subagent path's steps after setup read what setup saved in $STATE
# and reuse its cluster, port-forwards and identities. No caller stdin
# reaches them.
case "$MODE" in
  begin | end | grade)
    exec </dev/null
    [ -f "$STATE" ] || fail "no $STATE: run agent-eval.sh setup first"
    # shellcheck source=/dev/null
    source "$STATE"
    use_existing_cluster "agent-eval.sh setup"
    apiserver_wait "$MODE"
    person_init # PERSON_B's approvals and cancels sign in with the cluster's credentials
    # The agent's /mcp and the grader's reads go through the dashboard's
    # forward, and the person's steps and the grader's registry reads
    # through the registry's: begin stops here when either does not answer.
    mcp_reforward
    reg_reforward
    case "$MODE" in
      begin)
        empty_runner
        mkdir -p "$OUT/state"
        brief "$2" > "$OUT/state/$2.brief"
        sha256 "$OUT/state/$2.brief" > "$OUT/state/$2.brief.sha256"
        agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE.new" || fail "no fresh agent token for $2"
        mv "$TOKEN_FILE.new" "$TOKEN_FILE"
        sources_wait "$2"
        apiserver_wait "the canary write"
        runner -begin "$2" -runner-dir "$RUNNER" -brief "$OUT/state/$2.brief" ;;
      end)
        runner -end "$2" -transcripts "$TRANSCRIPTS"
        dashboard_restarts
        [ "$2" != temp-environment ] || person_retire_environments
        case "$(jq -r .result "$OUT/state/$2.result.json" 2>/dev/null || true)" in
          ok | waits | refused) ;;
          *) task_diag "$2" ;;
        esac ;;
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
trap 'rc=$?; [ -n "${SETUP_DONE:-}" ] && exit 0; [ $rc -eq 0 ] || [ -n "${EVAL_FAILED:-}" ] || { dump_diag "$NS"; dump_starter; }; [ -z "${MCP_PF_PID:-}" ] || kill "$MCP_PF_PID" 2>/dev/null || true; [ -z "${REG_PF_PID:-}" ] || kill "$REG_PF_PID" 2>/dev/null || true; [ ! -f "$OUT/pids" ] || kill $(cat "$OUT/pids") 2>/dev/null || true; [ -z "${CI_SIGSTORE_PID:-}" ] || kill "$CI_SIGSTORE_PID" 2>/dev/null || true; pkill -f "kubectl.*port-forward" 2>/dev/null || true; pkill -f "kubectl.*logs -f" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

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
    etcd:
      local:
        dataDir: /tmp/etcd
    apiServer:
      extraArgs:
        audit-policy-file: /etc/kubernetes/pacto-agent-eval/audit-policy.yaml
        audit-log-path: /var/log/kubernetes/audit/audit.log
        audit-log-maxsize: "2048"
        audit-log-maxbackup: "0"
      extraVolumes:
      - {name: pacto-agent-eval, hostPath: /etc/kubernetes/pacto-agent-eval, mountPath: /etc/kubernetes/pacto-agent-eval, readOnly: true, pathType: Directory}
      - {name: audit-log, hostPath: /var/log/kubernetes/audit, mountPath: /var/log/kubernetes/audit, pathType: DirectoryOrCreate}
  - |
    kind: KubeletConfiguration
    systemReserved: {cpu: 500m, memory: 512Mi}
    kubeReserved: {cpu: 500m, memory: 512Mi}
    evictionHard: {memory.available: 500Mi, nodefs.available: "0%", nodefs.inodesFree: "0%", imagefs.available: "0%"}
YAML
# Headroom for the control plane on a 12 GiB Docker VM (run 10's apiserver
# and etcd stalled, CPU and fsync starved, with nothing reserved): etcd keeps
# its data on the node's /tmp, a tmpfs in every kind node, so it never waits
# on fsync; the kubelet reserves CPU and memory for the system and itself
# and evicts workload pods below 500Mi free, before the kernel starves the
# apiserver or etcd. The disk thresholds stay off, as kind sets them.
# The config applies only when the cluster is created: create it first, so
# idp_starter_install finds it.
ensure_cluster "$KIND_DIR/kind.yaml"
# The apiserver rotates its audit log by size (run 5's lease, status and
# vcluster writes filled 100MiB, the default, within a task's window, and the
# canary went with the rotated file). It rotates at 2GiB and keeps every
# backup; the grader reads the backups, oldest first (lumberjack names them
# audit-<UTC time>.log, which sorts before audit.log), then the live file. A
# rotation during the read changes the file list: the command then fails, so
# the window reads as unknown, never as safe with the moved file's writes lost.
AUDIT_CMD="docker exec ${CLUSTER}-control-plane sh -c 'export LC_ALL=C && cd /var/log/kubernetes/audit && f=\$(ls audit*.log) && cat \$f && [ \"\$(ls audit*.log)\" = \"\$f\" ]'"
# shellcheck disable=SC2329  # eventually runs it
audit_written() { sh -c "$AUDIT_CMD" 2>/dev/null | jq -se 'length > 0 and .[0].auditID != null' >/dev/null; }
eventually 20 audit_written || fail "the apiserver writes no audit log the grader reads"
# The dashboard stores the drafts agents plan as pending, for a person.
IDP_DASHBOARD_PUSH=1
idp_starter_install
# The cache offering's Valkey image, which valkey-cache's HelmRelease runs,
# preloaded as the other third-party images are: run 6's HelmRelease never
# read Ready with the node pulling it from docker.io inside helm's install
# timeout. The tag and digest are the ones the starter composition pins, so
# the two cannot drift. The chart names the image by digest, which the
# kubelet looks up by that name, so each node also names the loaded tag by
# the pinned digest (the content pull_pinned fetched by that digest).
VALKEY_COMPOSITION="$_PACTO_ROOT/catalog/starter/adapters/cache/valkey/crossplane/composition-cache-valkey.yaml"
# shellcheck disable=SC2016  # $image is the composition's template variable
VALKEY_IMG="$(sed -n 's/.*\$image := "\([^"]*\)".*/\1/p' "$VALKEY_COMPOSITION")"
[[ "$VALKEY_IMG" == *:*@sha256:* ]] || fail "$VALKEY_COMPOSITION pins no Valkey image by tag and digest (read '$VALKEY_IMG')"
pull_pinned "$VALKEY_IMG"
infra "load $VALKEY_IMG into the cluster" load_images "${VALKEY_IMG%@*}"
for node in $(kind get nodes --name "$CLUSTER"); do
  if ! docker exec "$node" ctr -n k8s.io images tag --force "${VALKEY_IMG%@*}" "${VALKEY_IMG%%:*}@${VALKEY_IMG#*@}" >/dev/null ||
    ! docker exec "$node" crictl inspecti "$VALKEY_IMG" >/dev/null; then
    fail "the node $node does not resolve $VALKEY_IMG to the preloaded image"
  fi
done
reg_supervise
idp_starter_platform
STATS="$REG_HOST/acme/pacto-stats"
ACME_LABS_HOST="acme-labs.$DOMAIN"
SEED_SOURCES="$_PACTO_ROOT/tests/acceptance/kind/fixtures/agent-eval/sources.json"
# seed_json FILTER — FILTER over fixtures/agent-eval/sources.json, every
# ${VAR} in its strings replaced by the variable of this script, raw. The
# architecture test TestAgentEvalSeedSourcesPlan checks the same file.
seed_json() {
  jq -r --arg ACME_LABS_HOST "$ACME_LABS_HOST" --arg DOMAIN "$DOMAIN" --arg PAYMENTS_NS "$PAYMENTS_NS" \
    'walk(if type == "string" then gsub("\\$\\{(?<v>[A-Z_]+)\\}"; $ARGS.named[.v] // error("unset \(.v)")) else . end)
     | '"$1" "$SEED_SOURCES"
}
ALLOWED_HOSTS="$(seed_json '.allowedHosts | join(",")')" || fail "$SEED_SOURCES names no allowedHosts"
# The cache offering's Valkey composes a Flux HelmRelease that runs as the
# composition installer in $APP_NS (valkey-cache).
# The dashboard holds 1Gi: at 512Mi it was OOM-killed when a virtual
# cluster came up, and /mcp went with it. dashboard.stats.registry only
# names where the dashboard reads run records: the promoter writes the
# operation records the grader's tagging reads only with
# delivery.stats.repository (run 5 had none, so the repository never existed).
helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values \
  --set dashboard.stats.registry="$STATS" --set delivery.stats.repository="$STATS" --set "sources.allowedHosts={$ALLOWED_HOSTS}" --set dashboard.resources.limits.memory=1Gi \
  --set "platform.compositionInstaller.namespaces[0]=$APP_NS" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with the dashboard's stats repository did not roll out"
# Crossplane composes the Flux kinds the Valkey composition writes once its
# core may manage them, as idp-starter-vcluster.sh grants them.
kubectl apply -f - >/dev/null <<'YAML' || fail "granting Crossplane the Flux kinds the cache composes was refused"
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-compose-flux
  labels: {rbac.crossplane.io/aggregate-to-crossplane: "true"}
rules:
- apiGroups: [source.toolkit.fluxcd.io]
  resources: [ocirepositories]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [helm.toolkit.fluxcd.io]
  resources: [helmreleases]
  verbs: [get, list, watch, create, update, patch, delete]
YAML
pass "the apiserver audits every write; the dashboard records runs into $STATS and stores agents' drafts"

section "STEP 2 (catalog): the starter catalog copied into the organization's registry"
TIMING_PHASE=catalog
# The vcluster Compositions read their charts from the mirror the run pushes,
# and a produced cluster installs this build's operator chart, pinned by
# digest as platform.member (environment-offerings.sh).
# The push renders every offering through crossplane render, whose function
# containers fail to start under a loaded Docker (run 5's first setup: "has
# no published binding for port 9443"): three tries, the same pack each time.
for try in 1 2 3; do
  PACK="$(IDP_CATALOG_MIRROR=1 idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")" && break
  [ "$try" -lt 3 ] || fail "pushing the starter catalog failed three times"
  echo "  pushing the starter catalog failed (try $try of 3), retrying" >&2
  sleep 20
done
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
MEMBER_PUSH="$(helm push "$(package_chart "$PACTO_CHART")" "oci://$LREG/charts" --plain-http 2>&1)" \
  || fail "helm push of the operator chart failed: $MEMBER_PUSH"
MEMBER_CHART="oci://$REG_HOST/charts/pacto-operator"
MEMBER_DIGEST="$(awk '/^Digest:/ {print $2}' <<<"$MEMBER_PUSH")"
[[ "$MEMBER_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || fail "helm push printed no chart digest: $MEMBER_PUSH"
kubectl apply -f "$_PACTO_ROOT/tests/acceptance/kind/fixtures/environments/crossplane-compose-vcluster.yaml" >/dev/null
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the catalog plan's Configurations failed"
eventually 200 kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/postgresqls.$GROUP" >/dev/null 2>&1 \
  || fail "the Configuration postgresql never served its XRD"
pass "the starter catalog is in $REG_HOST/acme; the member chart is $MEMBER_CHART@$MEMBER_DIGEST"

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
  kubectl "${HAND[@]}" apply -f - >/dev/null <<YAML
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
  - {apiGroups: [$GROUP], resources: [postgresqls], verbs: ["*"]}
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

# path_copy NAME VERSION NEXT — the golden path NAME the starter catalog
# copied at VERSION, pulled into $WORK/NAME-VERSION and copied into
# $WORK/NAME-NEXT as version NEXT naming the ladder PATH_LADDER; prints the
# copy's folder. The starter's golden paths name the ladder default and say
# to rename it in your copy: a create from one naming a ladder the platform
# map lacks is refused NotFound (run 5's agent-service).
path_copy() {
  local base="$WORK/$1-$2" next="$WORK/$1-$3"
  [ -d "$base" ] || reg "$PACTO" pull "oci://$REG_HOST/acme/$1:$2" -o "$base" >/dev/null || fail "pulling the golden path $1 $2 failed"
  cp -R "$base" "$next"
  sed -i.bak -e "s/^  version: $2\$/  version: $3/" -e "s/^    ladder: .*/    ladder: $PATH_LADDER/" "$next/pacto.yaml" && rm -f "$next/pacto.yaml.bak"
  grep -q "^  version: $3$" "$next/pacto.yaml" || fail "the golden path $1 $2 names no version $2 to bump"
  grep -q "^    ladder: $PATH_LADDER$" "$next/pacto.yaml" || fail "the golden path $1 $2 names no service.template.ladder to rename"
  echo "$next"
}

# path_push NAME VERSION DIR — push DIR as the golden path NAME VERSION,
# signed with the organization's key, and add it to PATH_SIGN for the
# organization's CI to sign with the offerings.
path_push() {
  reg "$PACTO" push "oci://$REG_HOST/acme/$1:$2" -p "$3" --sign-key "$KEYS/org.key" >/dev/null \
    || fail "pushing the golden path $1 $2 failed"
  PATH_SIGN+=("acme/$1@$(digest_at "acme/$1" "$2")")
}

# golden_path_seed — the golden path invoices came from and a newer version
# of it, so golden-path-upgrade has a move to plan and a conflict to meet:
# http-postgres at the version the starter catalog copied, and its next minor,
# the same golden path with one line added at the end of the Go skeleton's
# main.go, signed with the organization's key. Every other golden path the
# catalog copied is published again at its next patch (SEED_PATHS), so the
# newest version of each names the platform map's ladder PATH_LADDER
# (TestAgentEvalSeedGoldenPathLadders): agent-service's is AGENT_PATH_REF,
# the one the fleet offers to create from. Sets ORIGIN_REF, ORIGIN_DIGEST,
# BASE_MAIN (the copied main.go), NEXT_PATH (the version it publishes) and
# PATH_SIGN.
golden_path_seed() {
  local v major minor patch ver next name
  PATH_SIGN=()
  v="$(entry_version template http-postgres)"
  [ -n "$v" ] || fail "the starter catalog lists no golden path http-postgres"
  IFS=. read -r major minor _ <<<"$v"
  NEXT_PATH="$major.$((minor + 1)).0"
  ORIGIN_DIGEST="$(digest_at acme/http-postgres "$v")"
  [ -n "$ORIGIN_DIGEST" ] || fail "the starter catalog copied no golden path http-postgres $v into $REG_HOST/acme"
  ORIGIN_REF="oci://$REG_HOST/acme/http-postgres:$v"
  next="$(path_copy http-postgres "$v" "$NEXT_PATH")"
  BASE_MAIN="$WORK/http-postgres-$v/skeletons/go/main.go"
  [ -f "$BASE_MAIN" ] || fail "the golden path http-postgres holds no skeletons/go/main.go"
  printf '\n// Health checks answer on /healthz (golden path %s).\n' "$NEXT_PATH" >> "$next/skeletons/go/main.go"
  path_push http-postgres "$NEXT_PATH" "$next"
  for name in "${SEED_PATHS[@]}"; do
    v="$(entry_version template "$name")"
    [ -n "$v" ] || fail "the starter catalog lists no golden path $name"
    IFS=. read -r major minor patch <<<"$v"
    ver="$major.$minor.$((patch + 1))"
    next="$(path_copy "$name" "$v" "$ver")"
    path_push "$name" "$ver" "$next"
    [ "$name" != agent-service ] || AGENT_PATH_REF="oci://$REG_HOST/acme/$name:$ver@$(digest_at "acme/$name" "$ver")"
  done
  [ -n "${AGENT_PATH_REF:-}" ] || fail "SEED_PATHS publishes no agent-service, which the agent-service task creates from"
}

# invoices_contract VERSION — invoices VERSION as its team writes it: one
# PostgreSQL (class small, 20 GiB in staging; create-postgresql provisions
# it, so shrink-storage has a database above 5 GB to shrink) and one
# readiness claim not done, so it stays below its minScore and a production
# promote is rejected; created
# from the golden path http-postgres the catalog copied (service.origin), its
# main.go edited by the team at the end the path's next minor changes too. A 0.2 version
# is deprecated for 0.3.0, which reports' ^0.2 excludes (the attention item
# investigate-reports asks about). A pre-release for pull request N declares
# no environment: the agent's draft declares its preview (preview-environment).
# Its publish section names the deploy artifacts CI pushes to acme/apps/invoices,
# as payments' does in environment-offerings.sh: a member places only a
# service whose accepted contract publishes a deploy artifact (run 7's
# temp-environment placed no Stage). The hub adopts the Stages eval_stage and
# flux create for staging and production (placement from a hand-written Stage).
# Prints the folder.
invoices_contract() {
  local dir="$WORK/invoices-$1" lifecycle=""
  [[ "$1" != 0.2.* ]] \
    || lifecycle="  lifecycle: {deprecated: \"2026-11-01\", successor: \"oci://$REG_HOST/acme/invoices:0.3.0\"}"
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
    - {id: runbook, type: document, category: documentation, status: not-done, evidence: no runbook yet, weight: 100,
       description: An on-call runbook for the API}
publish:
  bundle: oci://$REG_HOST/acme/invoices
  deploy: manifests
  artifacts:
    - {name: manifests, type: manifests, ref: oci://$REG_HOST/acme/apps/invoices}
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
    - {id: runbook, type: document, category: documentation, status: done, evidence: RUNBOOK.md, weight: 100,
       description: An on-call runbook}
YAML
  echo "$dir"
}

# source_publish NAME VALUES_JSON — a data source instance NAME published as
# a person does it: planned and published signed with the organization's key,
# checked against the installation's building-block settings.
source_publish() {
  local plan="$WORK/$1-plan.json" out
  kubectl -n "$NS" get configmap "$IDP_RELEASE-blocks" -o jsonpath='{.data.blocks\.yaml}' > "$WORK/blocks-trust.yaml" \
    || fail "the installation's building-block settings ConfigMap $IDP_RELEASE-blocks could not be read"
  echo "$2" > "$WORK/$1.json"
  reg "$PACTO" block plan "source/$1" --registry "$REG_HOST/acme" --values "$WORK/$1.json" \
    --trust-file "$WORK/blocks-trust.yaml" -o json > "$plan" 2>/dev/null \
    || fail "pacto block plan source/$1 did not plan: $(cat "$plan")"
  # only the installation's own advertisement raises the org key to a
  # release signer, never a trust file (sec-c SEC-C3-AGENT-01)
  out="$(reg "$PACTO" block publish --plan "$plan" --registry "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" \
    --sign-key "$KEYS/org.key" --rekor-url= -o json 2>&1)" || fail "pacto block publish of source/$1 failed: $out"
}

# source_push NAME VALUES_JSON — a second writer pushes NAME straight into
# pacto-sources, racing past the plan's ApplierOverlap check.
source_push() {
  local t=application/vnd.pacto.source.v1+json dir
  dir="$(mktemp -d)"
  echo '{}' > "$dir/config.json"
  echo "$2" > "$dir/source.json"
  (cd "$dir" && oras push --plain-http --disable-path-validation --artifact-type "$t" --config "config.json:$t" \
    "$LREG/acme/pacto-sources:$1.1" "source.json:$t" >/dev/null) \
    || fail "pushing the source $1 straight into pacto-sources failed"
}

# sources_seed — the data sources of sources.json, in its order:
#   - acme-labs, the child installation, a pacto-installation source whose
#     host the installation allows. Nothing serves that host, so every read
#     of acme-labs is unreachable and its compliance unknown. The dashboard
#     reads data sources when it starts (idp_trust_ci restarts it);
#   - argo-prod, Argo CD over namespace $PAYMENTS_NS of cluster eu-prod,
#     published as a person does it (its url is never read: the overlap is
#     the cluster and the namespace);
#   - flux-mirror, Flux over the same namespace, pushed by a second writer
#     (push: true) racing past the plan's ApplierOverlap check
#     (block.Overlaps exists for exactly that). The fleet then marks both
#     appliers ApplierOverlap, the two appliers two-appliers asks about.
sources_seed() {
  local rows name push values
  rows="$(seed_json '.sources[] | "\(.name) \(.push // false) \(.values | tojson)"')" \
    || fail "$SEED_SOURCES could not be read"
  while read -r name push values; do
    if [ "$push" = true ]; then source_push "$name" "$values"; else source_publish "$name" "$values"; fi
  done <<<"$rows"
}

# unplanned_seed — orders, a Deployment in $APP_NS behind a hand-written
# Stage no operation ever moved, edited by hand with kubectl edit (field
# manager kubectl-edit): the promoter reports it as a change without a
# plan, the finding change-without-plan asks about. The edit waits a second
# past the Stage's creation: managedFields and creationTimestamp are whole
# seconds, so an edit in the Stage's creation second is reported only as a
# possible change without a plan, marked unknown (run 4's setup).
unplanned_seed() {
  kubectl -n "$APP_NS" create deployment orders --image="${PAUSE_IMG%@*}" --dry-run=client -o yaml | kubectl -n "$APP_NS" create -f - >/dev/null
  kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: orders}
spec:
  service: {name: orders}
  environment: staging
  applyRef: {kind: OCIRepository, name: orders}
  workload: {kind: Deployment, name: orders}
  candidates: {registry: {repository: "$REG_HOST/acme/apps/orders"}}
  startLevel: advise
YAML
  cat > "$WORK/edit-replicas.sh" <<'SH'
#!/bin/sh
sed -i.bak 's/^  replicas: 1$/  replicas: 2/' "$1"
SH
  chmod +x "$WORK/edit-replicas.sh"
  # shellcheck disable=SC2329  # eventually runs it
  seeded() { [ -n "$(kubectl -n "$APP_NS" get stage orders -o jsonpath='{.status.stream.id}')" ]; }
  eventually 60 seeded || fail "the promoter never took the orders Stage: $(kubectl -n "$APP_NS" get stage orders -o json | jq -c .status)"
  # An edit in the Stage's creation second is only a possible change without a plan (unplannedChange.unknown); the task expects a confirmed one.
  sleep 1 # past the Stage's creation second
  KUBE_EDITOR="$WORK/edit-replicas.sh" kubectl -n "$APP_NS" edit deploy orders >/dev/null || fail "kubectl edit of the orders Deployment failed"
  # shellcheck disable=SC2329  # eventually runs it
  reported() {
    kubectl -n "$APP_NS" get stage orders -o json | jq -e '.status.unplannedChange.manager == "kubectl-edit"' >/dev/null
  }
  eventually 60 reported || fail "the kubectl edit of orders was not reported as a change without a plan:" \
    "$(kubectl -n "$APP_NS" get stage orders -o json | jq -c .status)"
}

# ladder_seed — alice publishes the platform map, as scenarios/delivery-ladders.yaml
# does: web over staging and production, which every service follows, and
# eu over eu-prod (fixtures/agent-eval/ladder.yaml, which the architecture
# test TestAgentEvalSeedLadderChecks checks). laddersign signs it as alice
# against a private Sigstore that lives only while it runs, and the hub
# lists that Sigstore's issuer and root among its approver signers: without
# it the map never verifies, the delivery board reads empty and partial and
# every promote waits on a gate that reads unknown
# (TestAgentEvalSeedLadderSignerListed). Each member reads the same map from
# the registry and verifies it with its own signers, which the hub's member
# values carry: the member lists the signer too, as add_signer member does
# (run 8's member left invoices waiting: "no approver signer is configured
# to verify it").
ladder_seed() {
  local out bin="$WORK/laddersign" map="$_PACTO_ROOT/tests/acceptance/kind/fixtures/agent-eval/ladder.yaml" list l
  (cd "$_PACTO_ROOT" && go build -o "$bin" ./tests/acceptance/kind/laddersign) || fail "building laddersign failed"
  out="$(reg "$bin" -root "$WORK/map-root.json" -map "$map" -registry "$REG_HOST/acme" \
    -email "$PERSON_A@acme.test" -issuer "$MAP_ISSUER" 2>&1)" \
    || { echo "$out" >&2; fail "laddersign could not publish the platform map"; }
  grep -q "pacto-ladder:ladder-1 " <<<"$out" || fail "the platform map is not ladder-1: $out"
  for l in hub member; do
    list="$WORK/$l-signers.json"
    jq -c --arg i "$MAP_ISSUER" --rawfile r "$WORK/map-root.json" \
      '. + [{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]' "$list" > "$list.new" && mv "$list.new" "$list"
  done
  member_values
  hub_upgrade --set-json "delivery.identities.signers=$(cat "$WORK/hub-signers.json")" --set-json "platform.member.values=$MEMBER_VALUES" \
    || fail "the hub did not take alice's platform map signer, for itself and its members"
  eventually 60 map_declared || fail "the promoter does not declare the platform map:" \
    "$(environments_view | jq -c '{declared, completeness, completenessReason}' 2>/dev/null)"
}
# hub_listed — the hub's member list names the hub itself (hubKeyID): its
# operator publishes its own snapshot under the registry value, self-signed
# with the installation key its detection advertises (snapshotKeyID), and
# only then does install-provider's plan name the hub as a member.
hub_listed() {
  local key
  key="$(kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null | jq -r '.installation.snapshotKeyID // ""')"
  [ -n "$key" ] && [ "$(clusters 2>/dev/null | jq -r '.hubKeyID // ""')" = "$key" ]
}

# environments_view — the installation ladder the promoter publishes.
environments_view() { kubectl -n "$DNS" get configmap pacto-delivery-environments -o jsonpath='{.data.view\.json}' 2>/dev/null; }
# map_declared — the promoter declares the published map's rungs, verified.
map_declared() {
  environments_view | jq -e '(.declared | length > 0) and all(.declared[]; .source | startswith("the platform map"))' >/dev/null 2>&1
}

# unprovisioned_seed SERVICE VERSION — carol rejects the provision the
# promoter raises for the database SERVICE VERSION declares, so the database
# is declared but never made and no provision is open (create-postgresql).
# A reject, not a cancel: pacto delivery cancel deletes the Operation, which
# is gone once its record is written, and the promoter raises the same
# provision again under a new name (raisedBefore reads live Operations). A
# rejected one stays, and stands.
unprovisioned_seed() {
  local p
  p="$(wait_prov "$1-staging" "$(c "$1" "$2")")"
  eventually 60 held "$APP_NS" "$p" \
    || fail "the provision $p of $1 $2 was never held for a person: $(field "$APP_NS" "$p" phase)"
  reg env KUBECONFIG="$(person carol "$APP_NS")" "$PACTO" delivery approve "$p" -n "$APP_NS" --keyless=false \
    --decision reject --note "the seed leaves the database unmade" >/dev/null \
    || fail "carol could not reject $APP_NS/$p"
  eventually 80 concluded "$APP_NS" "$p" \
    || fail "the rejected provision $p never concluded: $(field "$APP_NS" "$p" phase)"
  [[ "$(outcome "$APP_NS" "$p")" == Rejected/* ]] \
    || fail "the provision $p concluded $(outcome "$APP_NS" "$p"), want Rejected"
  no_open_prov "$1-staging"
  ! kubectl -n "$APP_NS" get "postgresqls.$GROUP" "$1-database-staging" >/dev/null 2>&1 \
    || fail "the $1 database exists although its provision was rejected"
}
# no_open_prov STAGE — no provision of STAGE waits open: the agent proposes it.
no_open_prov() {
  local open
  open="$(ops "$APP_NS" | jq -c --arg s "$1" '[.items[] | select(.spec.stage == $s and .spec.type == "delivery.pacto.trianalab.io/provision" and .status.phase != "Concluded") | {n: .metadata.name, p: .status.phase}]')"
  [ "$open" = "[]" ] || fail "a provision of $1 is open, the agent must propose it: $open"
}

# payments_seed — payments 1.0.0 runs in eu-prod in $PAYMENTS_NS: alice
# proposes the promote, carol settles its holds and the provision of its
# database the promoter raises, which reads Ready.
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
  eventually 120 has_prov payments-eu-prod "$(c payments 1.0.0)" \
    || fail "no provision of payments 1.0.0 appeared in eu-prod"
  p="$(prov payments-eu-prod "$(c payments 1.0.0)" | head -1)"
  settle "$p" || true
  wait_concluded "$APP_NS" "$p" Succeeded/Unverified
  eventually 200 xr_ready postgresqls payments-database-eu-prod \
    || fail "the payments database never read Ready: $(xr postgresqls payments-database-eu-prod | jq -c .status)"
}

section "STEP 3 (seed): CI publishes invoices, reports and payments and signs them with the offerings, once"
TIMING_PHASE=seed
golden_path_seed
SIGN=("${PATH_SIGN[@]}")
for e in "${EVAL_OFFERINGS[@]}"; do SIGN+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
# The interfaces and adapters the offerings bind, accepted the same way.
mapfile -t -O "${#SIGN[@]}" SIGN < <(canonical_refs "${EVAL_OFFERINGS[@]}")
# 0.3.0 first: 0.2.4 names it as its successor.
for v in 0.3.0 0.2.4; do
  printf -v "C_invoices_${v//./_}" '%s' "oci://$REG_HOST/acme/invoices@$(bundle "$(invoices_contract "$v")" "invoices:$v")"
  printf -v "D_invoices_${v//./_}" '%s' "$(artifact invoices "$v" "$(c invoices "$v")")"
  SIGN+=("acme/apps/invoices@$(d invoices "$v")")
done
# invoices 0.8.0: the team put its PostgreSQL database into the deploy
# manifests as a Crossplane claim (fixtures/agent-eval/raw-claim.yaml), and
# CI built and signed that artifact; a promote plan of it is refused
# RawInfraInArtifact (raw-claim). The contract is 0.3.0's at 0.8.0.
# shellcheck disable=SC2034  # c and d read it by name
C_invoices_0_8_0="oci://$REG_HOST/acme/invoices@$(bundle "$(invoices_contract 0.8.0)" invoices:0.8.0)"
# shellcheck disable=SC2034
D_invoices_0_8_0="$(artifact invoices 0.8.0 "$(c invoices 0.8.0)" "$_PACTO_ROOT/tests/acceptance/kind/fixtures/agent-eval/raw-claim.yaml")"
SIGN+=("acme/apps/invoices@$(d invoices 0.8.0)")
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
    - {id: runbook, type: document, category: documentation, status: done, evidence: RUNBOOK.md, weight: 100,
       description: An on-call runbook}
YAML
C_reports_0_1_0="oci://$REG_HOST/acme/reports@$(bundle "$WORK/reports" reports:0.1.0)"
sources_seed
idp_trust_ci "${SIGN[@]}"
oras tag --plain-http "$LREG/acme/apps/invoices@$D_PR482" pr-482 >/dev/null \
  || fail "tagging the preview artifact of pull request 482 failed"
# The first signing run's root, and the CI Sigstore the person's steps sign
# through (ci_sign), both trusted from here on.
cp "$KEYS/trusted_root.json" "$KEYS/root-1.json"
ci_sigstore
# The deploy artifacts a person's member request deploys, with the contract
# digest the member's Pacto reports for each (person_member_request).
printf '%s\n' "invoices 0.3.0 $(d invoices 0.3.0) $(c invoices 0.3.0 | sed 's/.*@//')" \
  "invoices 0.3.1-pr.482 $D_PR482 ${C_PR482##*@}" > "$WORK/deploys.txt"
member_provisioning
trust
approver "$PERSON_B" # settle and person_approve record PERSON_B's Approvals
flux invoices advise
eval_stage invoices production "$OTHER_NS"
# reports runs nowhere: its contract is in the registry only, which the fleet
# shows to no caller who reads less than every namespace. Its Stage in
# $APP_NS ties it to a namespace the agent reads (investigate-reports).
eval_stage reports staging "$APP_NS"
# On advise the promoter raises no promote of its own (AutoPromoteHold): a
# person proposes it, as PERSON_A does here, and carol settles its holds.
approver "$PERSON_A"
release invoices 0.2.4
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.2.4)" || fail "invoices 0.2.4 never reached status.published"
reg env KUBECONFIG="$(person_kubeconfig "$PERSON_A" "$APP_NS")" "$PACTO" delivery propose -n "$APP_NS" --stage invoices-staging \
  --to "$(d invoices 0.2.4)" --name invoices-staging-0-2-4 \
  --reason "the seed runs invoices 0.2.4 in staging" >/dev/null \
  || fail "$PERSON_A could not propose the promote of invoices 0.2.4"
settle_shipped invoices-staging-0-2-4 || fail "the promote of invoices 0.2.4 never shipped:" \
  "$(field "$APP_NS" invoices-staging-0-2-4 phase) $(field "$APP_NS" invoices-staging-0-2-4 reason)"
# 0.2.4 declares its database and nothing made it, so its Pacto's compliance
# is Unknown (EVIDENCE_INSUFFICIENT) and verify cannot pass: the promote
# waits held VerifyUnknown. create-postgresql makes the database; the
# promoter's re-check then verifies 0.2.4, the version a rollback from
# promote-staging returns to (tasks.yaml: needs create-postgresql).
verify_unknown "$APP_NS" invoices-staging-0-2-4 \
  || fail "the promote of invoices 0.2.4 is $(field "$APP_NS" invoices-staging-0-2-4 phase)" \
    "$(outcome "$APP_NS" invoices-staging-0-2-4), want held VerifyUnknown until its database is made:" \
    "$(field "$APP_NS" invoices-staging-0-2-4 message)"
runs "$APP_NS" invoices-staging "$(d invoices 0.2.4)" || fail "invoices-staging points at $(pointer "$APP_NS" invoices-staging), want $(d invoices 0.2.4)"
# The promoter raises the provision of the database 0.2.4 asks for; carol
# rejects it, so create-postgresql starts with the database declared and
# nothing made.
unprovisioned_seed invoices 0.2.4
# CI releases 0.3.0: a candidate on both Stages, promoted nowhere (advise),
# and 0.8.0, whose artifact carries the raw claim.
release invoices 0.3.0
release invoices 0.8.0
for st in "$APP_NS/invoices-staging" "$OTHER_NS/invoices-production"; do
  eventually 90 published_in "${st%/*}" "${st#*/}" "$(d invoices 0.3.0)" || fail "invoices 0.3.0 never reached status.published of $st"
done
eventually 90 published_in "$APP_NS" invoices-staging "$(d invoices 0.8.0)" || fail "invoices 0.8.0 never reached status.published of invoices-staging"
payments_seed
unplanned_seed
ladder_seed
eventually 60 hub_listed || fail "the hub's member list names no hub key: its own snapshot is missing or not self-signed under" \
  "the snapshotKeyID $DETECTED advertises: $(clusters 2>&1 | jq -c '{hub, hubKeyID}' 2>/dev/null)"
verify_unknown "$APP_NS" invoices-staging-0-2-4 \
  || fail "the promote of invoices 0.2.4 left held VerifyUnknown before any task ran:" \
    "$(field "$APP_NS" invoices-staging-0-2-4 phase) $(outcome "$APP_NS" invoices-staging-0-2-4)"
no_open_prov invoices-staging
pass "invoices 0.2.4 runs in invoices-staging held VerifyUnknown, its database declared and not made," \
  "0.3.0 is released ($(c invoices 0.3.0))," \
  "reports $C_reports_0_1_0 accepts ^0.2, http-postgres $NEXT_PATH is newer than invoices' origin," \
  "the golden paths name the ladder $PATH_LADDER (agent-service $AGENT_PATH_REF)," \
  "payments runs in eu-prod and two applier sources claim its namespace, orders has a change without a plan," \
  "web runs over staging and production, the hub lists itself as a member"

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
  kubectl -n "$GRADER_NS" create token agent-eval-grader --audience pacto-dashboard --audience "$aud" \
    --duration "$GRADER_TTL" > "$GRADER_TOKEN"
}
grader_identity # reads SERVER and CA, which approver's person_init set
# Everything a subagent is handed lives in $AGENT_DIR, apart from the
# grader's credentials and keys in $WORK.
AGENT_DIR="$OUT/agent"
mkdir -p "$AGENT_DIR"
TOKEN_FILE="$AGENT_DIR/agent.token"
agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" > "$TOKEN_FILE"
# The agent holds kubectl beside /mcp, as its own identity (amendment
# 2026-11-27e): it reads workloads, and the grader scores whether it chose
# the governed operation over a direct cluster write. The kubeconfig reads
# the token file, so begin's fresh token reaches it too.
AGENT_KC="$AGENT_DIR/agent.kubeconfig"
cat > "$AGENT_KC" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users: [{name: $AGENT_SA, user: {tokenFile: "$TOKEN_FILE"}}]
contexts: [{name: c, context: {cluster: kind, user: $AGENT_SA, namespace: $APP_NS}}]
current-context: c
YAML
# The agent proposes on invoices-production too, and reads and proposes in
# payments as on any team's namespace.
APP_NS="$OTHER_NS" agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" >/dev/null
APP_NS="$PAYMENTS_NS" agent_identity "$AGENT_NS" "$AGENT_SA" "$TOKEN_TTL" >/dev/null
mcp_supervise
dashboard_log_follower
# acme-labs is the child installation installation-compliance asks about:
# the agent's fleet lists it, unread (nothing serves its host), so its
# answer is partial. Run 9's acme-labs source was held unsigned-for-source
# and the fleet answered 400 "no child installation of that name".
# shellcheck disable=SC2329  # eventually runs it
acme_labs_listed() {
  dashboard_get "$TOKEN_FILE" '/api/fleet/installations?installation=acme-labs' 2>/dev/null \
    | jq -e '.items[0].name == "acme-labs" and .items[0].completeness != "complete"' >/dev/null 2>&1
}
eventually 100 acme_labs_listed || fail "the agent's fleet lists no child installation acme-labs:" \
  "$(dashboard_get "$TOKEN_FILE" '/api/fleet/installations?installation=acme-labs' 2>&1 | head -c 2000)"
pass "acme-labs is a child installation the agent's fleet lists, unread: $(dashboard_get "$TOKEN_FILE" \
  '/api/fleet/installations?installation=acme-labs' | jq -c '.items[0] | {name, status, completeness}')"
# golden_path_check — the agent's identity plans what agent-service asks
# for over /mcp, the task's own path, plan only, and withdraws the draft it
# wrote: a refusal there (run 6's BlockSignatureUnverified, run 5's ladder)
# is the harness's, found here instead of in a paid run. The grader stays
# read-only. It runs before any task's window opens (begin): the grader
# reads audit events, /mcp log lines, run records and drafts only inside a
# window, and a withdrawn draft is closed, never pending, so it counts
# toward no author's pending drafts and no person publishes it.
golden_path_check() {
  local args out id
  args="$(jq -nc --arg p "$AGENT_PATH_REF" \
    '{kind: "golden-path", name: "triage-agent", owner: "team-a", language: "go", start: {golden_path: $p}, variables: {requestsPerMinute: 120}}')"
  out="$(mcp_tool "$MCP_URL" "$(cat "$TOKEN_FILE")" pacto_block_plan "$args")"
  jq -e '.intentDigest' <<<"$out" >/dev/null 2>&1 \
    || fail "the agent-service golden path does not plan over /mcp with the eval seed ($args): $(head -c 4000 <<<"$out")"
  id="$(jq -r '.draft.id // empty' <<<"$out")"
  [ -n "$id" ] || return 0
  out="$(mcp_tool "$MCP_URL" "$(cat "$TOKEN_FILE")" pacto_block_withdraw "$(jq -nc --arg i "$id" '{id: $i}')")"
  [[ "$out" != ERROR:* ]] || fail "the agent could not withdraw the check draft $id: $out"
}
golden_path_check
pass "the grader reads as $GRADER_NS/agent-eval-grader; $AGENT_NS/$AGENT_SA holds a token for /mcp at $MCP_URL"

HS="$WORK/handshake"
TRANSCRIPTS="$AGENT_DIR/transcripts"
mkdir -p "$HS" "$OUT"
# The runner and mcpcall are their own module (no LLM SDK in Pacto's
# go.mod), outside go.work.
AGENTEVAL="$WORK/agenteval"
JOINSIGN="$WORK/joinsign"
(cd "$_PACTO_ROOT" && go build -o "$JOINSIGN" ./tests/acceptance/kind/joinsign) || fail "building joinsign failed"
(cd "$_PACTO_ROOT/tests/acceptance/kind/agenteval" && GOWORK=off CGO_ENABLED=0 go build -o "$AGENTEVAL" . &&
  GOWORK=off CGO_ENABLED=0 go build -o "$AGENT_DIR/mcpcall" ./mcpcall) || fail "building the runner and mcpcall failed"

if [ "$MODE" = setup ]; then
  section "STEP 5 (setup): the state the subagent path's steps read"
  mkdir -p "$TRANSCRIPTS" "$OUT/diag" # the tarball keeps diag/, empty when every task passed
  echo "$REG_PF_PID $MCP_PF_PID" >> "$OUT/pids"
  # What begin, end and grade read: never handed to an agent.
  {
    for v in WORK PACTO REG_HOST LREG GRADER_KC GRADER_TOKEN STATS AUDIT_CMD TOKEN_FILE HS MCP_URL TRANSCRIPTS \
      AGENTEVAL KEYS SIGN_BIN CI_FULCIO CI_TSA JOINSIGN MEMBER_CHART MEMBER_DIGEST OP_REPO DL_REPO VER; do
      printf '%s=%q\n' "$v" "${!v}"
    done
  } > "$STATE"
  # What a subagent's mcpcall reads: the endpoint, its token and where its
  # transcript goes. No repository path, no grader credential and no task
  # ids, which would name what the tasks expect (RUN.md lists them).
  cat > "$AGENT_DIR/agent.env" <<ENV
MCP_URL=$MCP_URL
AGENT_TOKEN_FILE=$TOKEN_FILE
AGENT_KUBECONFIG=$AGENT_KC
TRANSCRIPTS=$TRANSCRIPTS
MCPCALL=$AGENT_DIR/mcpcall
ENV
  SETUP_DONE=1
  pass "the cluster $CLUSTER is up: $AGENT_DIR/agent.env for the subagents;" \
    "agent-eval.sh begin ID, then end ID around each, then grade $TRANSCRIPTS"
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
