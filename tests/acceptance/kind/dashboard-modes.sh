#!/usr/bin/env bash
# Dashboard-modes acceptance: prove the operator honors
# dashboard.enabled in every lifecycle transition and NEVER crashloops when the
# dashboard is disabled. The historical bug: the startup dashboard cleanup GETs
# dashboard-owned cluster resources (ClusterRoleBinding/ClusterRole/ServiceAccount)
# through the CACHED client, which starts a cluster-scoped informer whose
# list/watch the chart only grants when the dashboard is ENABLED -> the informer
# cannot sync (forbidden) -> "failed to wait for caches to sync" -> the manager
# exits 1 -> crashloop. The fix reads those via the uncached API reader and keeps
# a narrow always-on teardown RBAC, so a disabled operator starts cleanly and an
# upgraded (enabled -> disabled) one can still tear the dashboard down.
#
# Builds the operator + dashboard images the same way every other scenario does
# (root Dockerfile for the dashboard, coupled into the operator via the
# DASHBOARD_IMAGE build-arg), installs the chart straight from the working tree
# rather than a packaged copy, and drives four scenarios:
#   1. fresh install dashboard.enabled=false -> operator Ready, ZERO restarts, no
#      dashboard resources.
#   1b. install dashboard.enabled=true -> the dashboard asks people to sign in,
#      and the link NOTES prints signs in as pacto-viewer, which reads the fleet.
#   1c. the NOTES MCP snippet and token reach /mcp on the same port: fleet
#      reads, no delivery tool, no approve tool, fleet-only capabilities.
#   1e. with the same token an agent opens an MCP session, lists the change
#      topics and the flow prompts, subscribes to the fleet topic and is notified when a Pacto for
#      a service new to the fleet is applied; another token cannot continue
#      the session.
#   1d. dashboard.backstage.url pointed at a stub catalog -> the dashboard shows
#      it as an available advisory source, then unavailable once the stub is
#      gone, and the answer's completeness never moves.
#   2. upgrade true -> false -> dashboard resources removed, operator stays Ready.
#   3. upgrade false -> true -> dashboard resources created + Deployment Ready.
#   4. uninstall (both modes) -> no operator/dashboard runtime resources.
set -euo pipefail
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"

CLUSTER="${KIND_CLUSTER:-pacto-mono}"
NS=pacto-modes
CHART="$PACTO_CHART"
# The release tags every scenario builds, so CI loads them from the shared
# archive (lib.sh build_operator_images) instead of building them again.
TAG="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${TAG}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
# Serves the stub Backstage catalog (SCENARIO 1d); the pin delivery-demo.sh uses.
PYTHON_IMG=python:3.13-alpine@sha256:bf12ecc0bea3f171d55145dd02c78b5eeb09f30ee2ac9cc2b4c9e4e8f5e30741

exists() { kubectl "$@" -o name 2>/dev/null | grep -q .; }

build_operator_images "$OP_IMG" "$DASH_IMG" "$TAG"

pull_pinned "$PYTHON_IMG"
ensure_cluster
load_images "$DASH_IMG" "$OP_IMG" "${PYTHON_IMG%@*}"

# On exit: dump diagnostics FIRST if we failed, then tear down — unless
# KEEP_E2E_CLUSTER is set, which leaves the state for inspection (see lib.sh).
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && dump_diag "$NS"; keep_or_teardown "$NS" "$CLUSTER"; exit $rc' EXIT
# Best-effort teardown up front too, so a rerun starts from a clean namespace.
helm_teardown "$NS"

# Image loaded into kind: operator via image.pullPolicy=Never; the dashboard image
# the operator deploys is its coupled DASHBOARD_IMAGE (also loaded, non-latest tag
# -> default IfNotPresent uses the loaded image). Short window keeps things fast.
SETS=(--set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$TAG" --set image.pullPolicy=Never
      --set controller.stabilizationWindow=5s)

# Assert the operator Deployment is Available with a single Running pod at ZERO
# restarts (a crashloop shows up as restartCount > 0 or an unready rollout).
# After an upgrade the old revision lingers briefly (Succeeded on SIGTERM), so we
# wait for exactly one Running pod before reading its restart count.
assert_operator_healthy() {
  kubectl -n "$NS" rollout status deployment/pacto-operator --timeout=150s >/dev/null || fail "operator Deployment not Available (crashloop?)"
  local pods=() restarts phase
  for _ in $(seq 1 30); do
    read -ra pods <<<"$(kubectl -n "$NS" get pods -l app.kubernetes.io/name=pacto-operator --field-selector=status.phase=Running -o jsonpath='{.items[*].metadata.name}')"
    [ "${#pods[@]}" -eq 1 ] && break
    sleep 2
  done
  [ "${#pods[@]}" -eq 1 ] || fail "expected exactly one Running operator pod, got ${#pods[@]}: ${pods[*]-none}"
  restarts=$(kubectl -n "$NS" get pod "${pods[0]}" -o jsonpath='{.status.containerStatuses[0].restartCount}')
  phase=$(kubectl -n "$NS" get pod "${pods[0]}" -o jsonpath='{.status.phase}')
  [ "$phase" = "Running" ] || fail "operator pod phase=$phase (want Running)"
  [ "$restarts" = "0" ] || fail "operator pod restartCount=$restarts (want 0 - crashloop regression)"
  echo "  operator healthy: pod=${pods[0]} phase=Running restarts=0"
}

assert_no_dashboard() {
  ! exists -n "$NS" get deploy pacto-dashboard || fail "pacto-dashboard Deployment exists (want none)"
  ! exists -n "$NS" get svc pacto-dashboard || fail "pacto-dashboard Service exists (want none)"
  ! exists get clusterrolebinding pacto-dashboard || fail "pacto-dashboard ClusterRoleBinding exists (want none)"
  echo "  no dashboard resources present"
}

wait_gone() { # kind name [ns-args...]
  local kind="$1" name="$2"; shift 2
  for _ in $(seq 1 40); do
    exists "$@" get "$kind" "$name" || { echo "  removed: $kind/$name"; return 0; }
    sleep 3
  done
  fail "$kind/$name not removed"
}

wait_dashboard_ready() {
  wait_managed_ready pacto-dashboard 150s >/dev/null || fail "dashboard Deployment not Ready"
  exists -n "$NS" get svc pacto-dashboard || fail "pacto-dashboard Service missing"
  exists get clusterrolebinding pacto-dashboard || fail "pacto-dashboard ClusterRoleBinding missing"
  echo "  dashboard resources created + Deployment Ready"
}

echo
echo "== SCENARIO 1: fresh install with dashboard.enabled=false =="
helm install pacto-operator "$CHART" -n "$NS" --create-namespace "${SETS[@]}" \
  --set dashboard.enabled=false --wait --timeout 180s
assert_operator_healthy
assert_no_dashboard

echo
echo "== SCENARIO 4a: uninstall (disabled mode) leaves no runtime resources =="
helm uninstall pacto-operator -n "$NS" --wait >/dev/null
wait_gone deployment pacto-operator -n "$NS"
! exists -n "$NS" get deploy pacto-dashboard || fail "pacto-dashboard Deployment survived uninstall"
echo "  operator runtime resources removed"

echo
echo "== install with dashboard.enabled=true (baseline for the upgrade path) =="
helm install pacto-operator "$CHART" -n "$NS" --create-namespace "${SETS[@]}" \
  --set dashboard.enabled=true --wait --timeout 180s
assert_operator_healthy
wait_dashboard_ready

echo
echo "== SCENARIO 1b: sign in with the NOTES link =="
# Follow NOTES literally: its create-token command and its port-forward, then
# the POST /auth/token the link's page makes (dash_token_login). The release is
# pacto-operator, so the chart's fullname is pacto-operator too.
notes="$(helm get notes pacto-operator -n "$NS")"
mint="$(grep -oE "kubectl -n $NS create token pacto-viewer --audience pacto-dashboard --duration 10m" <<<"$notes" | head -n 1)"
[ -n "$mint" ] || { echo "$notes" >&2; fail "NOTES print no create-token command for pacto-viewer with the pacto-dashboard audience"; }
grep -qF "TOKEN=\$($mint) && echo \"http://127.0.0.1:3000/#token=\$TOKEN\"" <<<"$notes" || fail "NOTES do not put the token in the link's fragment, printed only once minted"
kubectl -n "$NS" get deploy pacto-dashboard -o json | jq -e '.spec.template.spec.containers[0].env as $e |
    ($e | map(select(.name == "PACTO_DASHBOARD_TOKEN_LOGIN"))[0].value == "true") and
    ($e | map(select(.name == "PACTO_DASHBOARD_ALLOW_ANONYMOUS")) == [])' >/dev/null \
  || fail "a bare install does not sign people in: $(kubectl -n "$NS" get deploy pacto-dashboard -o jsonpath='{.spec.template.spec.containers[0].env}')"
DASH_PF="$(pf 3000 svc/pacto-dashboard 3000)" || fail "could not port-forward the dashboard"
dash_get() { # COOKIE PATH — the HTTP status of a GET, with the session cookie when given
  local args=(-s -o /dev/null -w '%{http_code}')
  [ -n "$1" ] && args+=(-H "Cookie: __Host-pacto-session=$1")
  curl "${args[@]}" "http://127.0.0.1:3000$2"
}
[ "$(dash_get "" /api/fleet/services)" = 401 ] || fail "a visitor who has not signed in reads the fleet"
read -ra mint_cmd <<<"$mint" # the NOTES command, word for word
link="$("${mint_cmd[@]}")"
session="$(dash_token_login 3000 "$link" link)"
[[ -n "$session" && "$session" != *" "* ]] || fail "the NOTES link did not sign in: $session"
curl -s -H "Cookie: __Host-pacto-session=$session" http://127.0.0.1:3000/api/session |
  jq -e --arg u "system:serviceaccount:$NS:pacto-viewer" '.signedIn == true and .method == "token" and .user == $u' >/dev/null \
  || fail "the link session is not pacto-viewer's: $(curl -s -H "Cookie: __Host-pacto-session=$session" http://127.0.0.1:3000/api/session)"
[ "$(dash_get "$session" /api/fleet/services)" = 200 ] || fail "the link session cannot read the fleet"
out="$(dash_token_login 3000 "$(kubectl -n "$NS" create token pacto-viewer --duration 10m)")"
if [ "${out%% *}" != 401 ] || ! grep -q -- '--audience pacto-dashboard' <<<"$out"; then
  fail "a pacto-viewer token minted for another audience signed in: $out"
fi
pass "the dashboard asks people to sign in; the NOTES link signs in as pacto-viewer and reads the fleet; a token for another audience does not"

echo
echo "== SCENARIO 1c: connect an agent to /mcp with the NOTES token =="
# Follow NOTES literally again, on 1b's port-forward: its export line and the
# URL its .mcp.json snippet names.
MCP="http://127.0.0.1:3000/mcp"
grep -qF "\"url\": \"$MCP\"" <<<"$notes" || { echo "$notes" >&2; fail "NOTES print no MCP client snippet for $MCP"; }
mcp_mint="$(grep -oE "export PACTO_TOKEN=\\\$\(kubectl -n $NS create token pacto-viewer --audience pacto-dashboard --duration 1h\)" <<<"$notes" | head -n 1)"
[ -n "$mcp_mint" ] || { echo "$notes" >&2; fail "NOTES print no export PACTO_TOKEN line for pacto-viewer with the pacto-dashboard audience"; }
mcp_mint="${mcp_mint#export PACTO_TOKEN=\$(}"
read -ra mcp_cmd <<<"${mcp_mint%)}"
PACTO_TOKEN="$("${mcp_cmd[@]}")"
PS4='+ $(date +%T.%N) '; set -x # DIAG(1c hang)
# DIAG(1c hang): which request stalls, and whether 1b's port-forward still answers.
for probe in "GET /health" "GET /mcp" "POST-empty /mcp" "POST-bare /mcp"; do
  m="${probe%% *}" p="${probe#* }" a=()
  case "$m" in POST-empty) a=(-X POST -d '') ;; POST-bare) a=(-X POST) ;; esac
  echo "  diag $probe: $(curl -s --max-time 10 -o /dev/null -w '%{http_code}' "${a[@]}" "http://127.0.0.1:3000$p"; echo " exit=$?")"
done
cat "/tmp/pf-3000.log" 2>/dev/null | sed 's/^/  diag pf: /' || true
hdr="$(curl -s --max-time 60 -D - -o /dev/null -X POST "$MCP" | tr -d '\r')"
grep -q '^HTTP/[0-9.]* 401' <<<"$hdr" && grep -qi '^www-authenticate: Bearer .*resource_metadata=' <<<"$hdr" \
  || fail "an MCP call without a token is not a 401 that names its metadata: $hdr"
curl -fsS http://127.0.0.1:3000/.well-known/oauth-protected-resource/mcp | jq -e --arg r "$MCP" '.resource == $r' >/dev/null \
  || fail "the protected-resource metadata does not name $MCP: $(curl -s http://127.0.0.1:3000/.well-known/oauth-protected-resource/mcp)"
tools="$(mcp_rpc "$MCP" "$PACTO_TOKEN" tools/list '{}')"
jq -e '[.result.tools[].name] | index("pacto_fleet_status") != null and (map(select(test("approve") or startswith("pacto_delivery_"))) == [])' <<<"$tools" >/dev/null \
  || fail "the NOTES token's tools are not the fleet reads without delivery or approve: $tools"
status="$(mcp_tool "$MCP" "$PACTO_TOKEN" pacto_fleet_status '{}')"
grep -q '"asOf"' <<<"$status" && grep -q '"completeness"' <<<"$status" || fail "pacto_fleet_status has no asOf or completeness: $status"
caps="$(mcp_tool "$MCP" "$PACTO_TOKEN" pacto_capabilities '{}')"
jq -e '.caller.fleetOnly == true and (.caller.hint | contains("--audience pacto-dashboard")) and .installation.mcp.served == true' <<<"$caps" >/dev/null \
  || fail "pacto_capabilities does not say the NOTES token reads the fleet only on a served MCP endpoint: $caps"
other="$(kubectl -n "$NS" create token pacto-viewer --duration 10m)"
[ "$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "Authorization: Bearer $other" -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}' "$MCP")" = 401 ] \
  || fail "a pacto-viewer token minted for another audience reached /mcp"
set +x # DIAG(1c hang)
kill "$DASH_PF" 2>/dev/null || true
pass "/mcp asks for a token and names its metadata; the NOTES token lists the fleet reads, no delivery and no approve, and is fleet-only; a token for another audience is refused"

echo
echo "== SCENARIO 1e: an agent subscribes on /mcp and is notified of a new service =="
DASH_PF="$(pf 3000 svc/pacto-dashboard 3000)" || fail "could not port-forward the dashboard"
sid="$(mcp_session "$MCP" "$PACTO_TOKEN")"
[ -n "$sid" ] || fail "an initialize with the NOTES token opened no MCP session"
mcp_rpc_session "$MCP" "$PACTO_TOKEN" "$sid" notifications/initialized '{}' >/dev/null
topics="$(mcp_rpc_session "$MCP" "$PACTO_TOKEN" "$sid" resources/list '{}')"
jq -e '[.result.resources[].uri] as $u | ["fleet","attention","delivery","clusters"] | all("pacto://changes/\(.)" as $t | $u | index($t) != null)' \
  <<<"$topics" >/dev/null || fail "the session lists no change topics: $topics"
prompts="$(mcp_rpc_session "$MCP" "$PACTO_TOKEN" "$sid" prompts/list '{}')"
jq -e '[.result.prompts[].name] as $p | ["pacto_create_infrastructure","pacto_promote","pacto_investigate"] | all(. as $n | $p | index($n) != null)' \
  <<<"$prompts" >/dev/null || fail "the session lists no flow prompts: $prompts"
sub="$(mcp_rpc_session "$MCP" "$PACTO_TOKEN" "$sid" resources/subscribe '{"uri":"pacto://changes/fleet"}')"
jq -e '.result and (.error | not)' <<<"$sub" >/dev/null || fail "the session could not subscribe to pacto://changes/fleet: $sub"
events="$(mktemp)"
LISTEN_PID="$(mcp_listen "$MCP" "$PACTO_TOKEN" "$sid" "$events")"
sed "s#__NS__#${NS}#" "$(dirname "$0")/fixtures/dashboard-modes/ledger-pacto.yaml" | kubectl apply -f - >/dev/null
notified() {
  grep '^data: ' "$events" | sed 's/^data: //' |
    jq -e 'select(.method == "notifications/resources/updated" and .params.uri == "pacto://changes/fleet") |
      .params._meta["pacto/changes"].changes[] | select(.entity.name == "modes-ledger")' >/dev/null 2>&1
}
eventually 40 notified || { cat "$events" >&2; fail "no notification about modes-ledger reached the session within 120 s"; }
code="$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "Authorization: Bearer $other" -H "Mcp-Session-Id: $sid" "${mcp_session_headers[@]}" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}' "$MCP")"
[[ "$code" = 401 || "$code" = 404 ]] || fail "a token for another audience continued the session: $code"
kill "$LISTEN_PID" "$DASH_PF" 2>/dev/null || true
kubectl -n "$NS" delete pacto modes-ledger --wait=false >/dev/null
rm -f "$events"
pass "the NOTES token opens an MCP session, lists the change topics and the flow prompts, subscribes to the fleet and is notified of a new service; another token cannot continue it"
echo "== SCENARIO 1d: the dashboard reads a Backstage catalog as an advisory source =="
# A stub catalog: python's http.server serves one canned by-query page (it
# ignores the query string). It is no Backstage image, so detection never
# proposes it; the chart value is what points the dashboard at it.
kubectl create namespace backstage --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n backstage apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ConfigMap
metadata: {name: backstage-catalog}
data:
  by-query: '{"items":[{"kind":"Component","metadata":{"name":"ledger","namespace":"default"},"spec":{"owner":"group:default/team-ledger","system":"payments"}}],"pageInfo":{}}'
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: backstage}
spec:
  replicas: 1
  selector: {matchLabels: {app: backstage}}
  template:
    metadata: {labels: {app: backstage}}
    spec:
      containers:
      - name: catalog
        image: ${PYTHON_IMG%@*}
        imagePullPolicy: Never
        command: [python, -m, http.server, "7007", -d, /srv]
        ports: [{containerPort: 7007}]
        volumeMounts: [{name: catalog, mountPath: /srv/api/catalog/entities}]
      volumes: [{name: catalog, configMap: {name: backstage-catalog, items: [{key: by-query, path: by-query}]}}]
---
apiVersion: v1
kind: Service
metadata: {name: backstage}
spec:
  selector: {app: backstage}
  ports: [{port: 7007, targetPort: 7007}]
YAML
kubectl -n backstage rollout status deploy/backstage --timeout=120s >/dev/null || fail "the stub catalog never became ready"
kubectl -n "$NS" create secret generic backstage-reader --from-literal=token=kind-dummy-reader-token --dry-run=client -o yaml | kubectl apply -f - >/dev/null
DASH_PF="$(pf 3000 svc/pacto-dashboard 3000)" || fail "could not port-forward the dashboard"
session="$(dash_token_login 3000 "$("${mint_cmd[@]}")" link)"
[[ -n "$session" && "$session" != *" "* ]] || fail "the NOTES link did not sign in: $session"
fleet_status() { curl -s -H "Cookie: __Host-pacto-session=$session" http://127.0.0.1:3000/api/fleet/status; }
k8s_synced() { fleet_status | jq -e '.meta.sources | any(.kind == "kubernetes" and .status == "available")' >/dev/null; }
eventually 40 k8s_synced || fail "the dashboard never read the cluster: $(fleet_status | jq -c .meta.sources)"
before="$(fleet_status | jq -r .meta.completeness)"
kill "$DASH_PF" 2>/dev/null || true

helm upgrade pacto-operator "$CHART" -n "$NS" --reuse-values \
  --set dashboard.backstage.url=http://backstage.backstage.svc:7007 \
  --set dashboard.backstage.tokenSecret.name=backstage-reader --wait --timeout 180s
assert_operator_healthy
backstage_env() {
  kubectl -n "$NS" get deploy pacto-dashboard -o json | jq -e '.spec.template.spec.containers[0].env as $e |
    ($e | map(select(.name == "PACTO_DASHBOARD_BACKSTAGE_URL"))[0].value == "http://backstage.backstage.svc:7007") and
    ($e | map(select(.name == "PACTO_BACKSTAGE_TOKEN"))[0].valueFrom.secretKeyRef.name == "backstage-reader")' >/dev/null
}
eventually 40 backstage_env || fail "the chart value never reached the dashboard pod: $(kubectl -n "$NS" get deploy pacto-dashboard -o jsonpath='{.spec.template.spec.containers[0].env}')"
wait_ready pacto-dashboard 150s >/dev/null || fail "the dashboard never rolled out with the Backstage catalog"
# The forward above belongs to the old pod: open a new one and sign in again.
DASH_PF="$(pf 3000 svc/pacto-dashboard 3000)" || fail "could not port-forward the dashboard"
session="$(dash_token_login 3000 "$("${mint_cmd[@]}")" link)"
[[ -n "$session" && "$session" != *" "* ]] || fail "the NOTES link did not sign in: $session"
catalog_is() { # STATUS — the catalog's state, advisory, and the completeness the cluster alone gives
  local st
  st="$(fleet_status)"
  jq -e --arg s "$1" --arg c "$before" '(.meta.sources | any(.kind == "backstage-catalog" and .status == $s and .advisory == true))
    and .meta.completeness == $c' >/dev/null <<<"$st" || return 1
  curl -s -H "Cookie: __Host-pacto-session=$session" http://127.0.0.1:3000/api/sources |
    jq -e --arg s "$1" '.sources | any(.type == "backstage-catalog" and .enabled == ($s != "unavailable"))' >/dev/null
}
eventually 60 catalog_is available || fail "the catalog is not an available advisory source with completeness $before: $(fleet_status | jq -c '{completeness: .meta.completeness, sources: .meta.sources}')"
kubectl -n backstage scale deploy/backstage --replicas=0 >/dev/null
eventually 60 catalog_is unavailable || fail "an unreachable catalog is not an unavailable advisory source with completeness $before: $(fleet_status | jq -c '{completeness: .meta.completeness, sources: .meta.sources}')"
kill "$DASH_PF" 2>/dev/null || true
kubectl delete namespace backstage --wait=false >/dev/null
pass "the chart value reaches the dashboard; an available catalog and an unreachable one are advisory source states that leave completeness at $before"

echo
echo "== SCENARIO 2: upgrade dashboard true -> false removes the dashboard, operator stays Ready =="
helm upgrade pacto-operator "$CHART" -n "$NS" "${SETS[@]}" \
  --set dashboard.enabled=false --wait --timeout 180s
assert_operator_healthy
wait_gone deployment pacto-dashboard -n "$NS"
wait_gone serviceaccount pacto-dashboard -n "$NS"
wait_gone clusterrolebinding pacto-dashboard
wait_gone clusterrole pacto-dashboard
wait_gone serviceaccount pacto-viewer -n "$NS"
wait_gone clusterrolebinding "pacto-operator-${NS}-dashboard-tokenreview"
wait_gone clusterrolebinding pacto-operator-viewer
assert_no_dashboard
echo "  /mcp went with the dashboard: it is served by the dashboard process behind the Service just removed"

echo
echo "== SCENARIO 3: upgrade dashboard false -> true recreates the dashboard =="
helm upgrade pacto-operator "$CHART" -n "$NS" "${SETS[@]}" \
  --set dashboard.enabled=true --wait --timeout 180s
assert_operator_healthy
wait_dashboard_ready

echo
echo "== SCENARIO 4b: uninstall (enabled mode) leaves no runtime resources =="
helm uninstall pacto-operator -n "$NS" --wait >/dev/null
wait_gone deployment pacto-operator -n "$NS"
wait_gone deployment pacto-dashboard -n "$NS"
echo "  operator + dashboard runtime resources removed"

echo
echo "DASHBOARD-MODES E2E PASS"
