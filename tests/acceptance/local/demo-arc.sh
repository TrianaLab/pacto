#!/usr/bin/env bash
# Demo-arc acceptance — no Docker, no cluster, no network. Drives the beats the
# guided tour publishes (docs/examples/dashboard-demo.md) against the committed demo
# fixture and asserts on the real bytes a reader will see, so the tour cannot
# quietly stop being true.
#
# Assertions are on output SUBSTRINGS, not exit codes: a typo'd `pacto fleet`
# subcommand prints help and exits 0, so an exit-code check proves nothing about
# a renamed subcommand.
#
# beat_args returns an ARGUMENT LIST, not one argument, so every call site is
# deliberately word-split. No path in beats.sh contains a space, and it says so.
# shellcheck disable=SC2046
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
cd "$ROOT"
# The beat commands themselves live in examples/demo/beats.sh, shared with the
# transcript generator so the tour publishes the same invocation this asserts on.
# shellcheck source=../../../examples/demo/beats.sh
. "$ROOT/examples/demo/beats.sh"
WORK="$(mktemp -d)"
BIN="$WORK/pacto"
DASH=""  # dashboard PID once beat 12 starts one
cleanup() {
  if [ -n "$DASH" ]; then kill "$DASH" 2>/dev/null || true; fi
  rm -rf "$WORK"
}
trap cleanup EXIT

pass() { echo "  PASS: $1"; }
fail() { echo "  FAIL: $1"; exit 1; }
assert_contains() {
  if grep -Fq "$2" <<<"$1"; then
    pass "$3"
  else
    echo "--- output ---"; echo "$1"; fail "$3"
  fi
}

echo "== build pacto =="
go build -o "$BIN" "$ROOT/cmd/pacto"

echo "== beat 1: the fleet exists =="
OUT="$("$BIN" $(beat_args 1))" || fail "beat 1: fleet search failed"
# 46 bundles, 45 services: stripe-api declares serviceType external, so it is the external system Stripe
assert_contains "$OUT" "45 of 45 service(s):" "every demo service is in the snapshot"
assert_contains "$OUT" "payments-service" "the service the arc changes is present"

echo "== beat 2: five states at once =="
OUT="$("$BIN" $(beat_args 2))" || fail "beat 2: fleet search failed"
assert_contains "$OUT" "auth-service                 Unknown"      "no evidence reads as Unknown, not as a pass"
assert_contains "$OUT" "fraud-service                Compliant"    "evidenced and conformant reads as Compliant"
assert_contains "$OUT" "orders-service               NonCompliant" "a confirmed violation reads as NonCompliant"
assert_contains "$OUT" "api-gateway                  NotEvaluated" "a service with no target is not evaluated"
assert_contains "$OUT" "storefront-web               Invalid"      "a newest contract that fails validation reads as Invalid"

echo "== beat 3: Unknown is an absence of evidence, not a violation =="
OUT="$("$BIN" $(beat_args 3))" || fail "beat 3: fleet explain failed"
assert_contains "$OUT" "target production-eu/kubernetes-workload/identity%2Fauth-service: Unknown" "the named target is Unknown"
assert_contains "$OUT" "[EVIDENCE_MISSING]" "the reason is named, not implied"

# ...and the same lesson by a second mechanism: api-gateway/v1.2.0's readiness
# assessment expired, so five claims all marked done earn nothing. Fail closed.
OUT="$("$BIN" $(beat_args 3-readiness))" || fail "beat 3: explain failed"
assert_contains "$OUT" "Expires: 2025-01-01 (EXPIRED)" "an expired readiness assessment is marked expired"
assert_contains "$OUT" "Earned Weight: 0" "an expired assessment earns nothing, fail closed"
assert_contains "$OUT" "Status: 5 done" "every claim is done and it still earns nothing"

echo "== beat 4: NonCompliant at full coverage =="
OUT="$("$BIN" $(beat_args 4))" || fail "beat 4: fleet get failed"
assert_contains "$OUT" "Compliance: NonCompliant"                 "confirmed violation"
assert_contains "$OUT" "Coverage: 5/5 evaluated"                  "every check was actually evaluated"
assert_contains "$OUT" "STATELESS_PERSISTENT_CONFLICT"            "the specific contradiction is named"
assert_contains "$OUT" "INTERFACE_ABSENT: nothing listens on the declared http interface (seen by k8s-observer+ebpf)" \
  "the recorded kernel finding names the collector that saw it"

echo "== beat 5: a breaking change, refused =="
# pacto diff exits 1 on BREAKING, so capture without tripping set -e.
if OUT="$("$BIN" $(beat_args 5) 2>&1)"; then
  fail "diff should exit non-zero on a breaking change"
else
  pass "diff exits non-zero"
fi
assert_contains "$OUT" "Classification: BREAKING" "the change is classified BREAKING"
assert_contains "$OUT" "Changes (39):"            "every change is counted"
assert_contains "$OUT" "dependencies.required (modified)" "a dependency becoming required is caught"
assert_contains "$OUT" "capabilities (removed)"   "a removed capability is caught"
assert_contains "$OUT" "asyncapi.channels[payment.completed] (removed)" "a withdrawn event channel is caught, not just the HTTP surface"
assert_contains "$OUT" "SBOM changes (1):"        "SBOM changes are detected"

echo "== beat 6: the same field, one release earlier, is only potentially breaking =="
OUT="$("$BIN" $(beat_args 6))" || fail "beat 6: diff failed"
assert_contains "$OUT" "Classification: POTENTIAL_BREAKING" "an additive change is not a break"
assert_contains "$OUT" "Changes (6):"                       "every change is counted"

echo "== beat 7: blast radius, declared evidence only =="
# Declared evidence knows no targets, so a breaking change with consumers is
# unverified: exit 2, never the 0 that would read as safe.
rc=0; OUT="$("$BIN" $(beat_args 7))" || rc=$?
[ "$rc" -eq 2 ] || fail "beat 7: impact should exit 2 (unverified), got $rc"
assert_contains "$OUT" "Release gate: unverified" "an unproven breaking change is not cleared"
assert_contains "$OUT" "Classification: BREAKING"      "the change is breaking"
assert_contains "$OUT" "Affected consumers (4):"       "four consumers are affected"
assert_contains "$OUT" "confidence=contractual"        "declared consumers are graded contractual"
assert_contains "$OUT" "confidence=inferred"           "transitive consumers are graded inferred"
assert_contains "$OUT" "compat=incompatible"           "a direct consumer is incompatible with the new version"

echo "== beat 8: the same change, with runtime evidence =="
rc=0; OUT="$("$BIN" $(beat_args 8))" || rc=$?
[ "$rc" -eq 2 ] || fail "beat 8: impact should exit 2 (unverified), got $rc"
assert_contains "$OUT" "Affected consumers (5):" "observed traffic surfaces a consumer nobody declared"
assert_contains "$OUT" "audit-log"               "the shadow consumer is named"
assert_contains "$OUT" "confidence=observed"     "an observed-only consumer is graded observed"
assert_contains "$OUT" "confidence=corroborated" "a declared consumer seen in traffic is upgraded to corroborated"

echo "== beat 9: the same change again, now against live targets =="
if OUT="$("$BIN" $(beat_args 9) 2>&1)"; then
  fail "impact should exit non-zero: a breaking change reaches an active consumer"
else
  pass "impact exits non-zero when a breaking change reaches an active consumer"
fi
assert_contains "$OUT" "Active targets" "the active targets are named"
assert_contains "$OUT" "Release gate: blocked" "a breaking change on an active consumer is blocked"

echo "== beat 10: declared versus observed =="
OUT="$("$BIN" $(beat_args 10))" || fail "beat 10: fleet reconcile failed"
assert_contains "$OUT" "[matched] orders-service -> payments-service"              "a declared edge seen in traffic is matched"
assert_contains "$OUT" "[observed-not-declared] audit-log -> payments-service"     "an undeclared edge seen in traffic is surfaced"

echo "== beat 11: an interface's mutating half is withheld until someone says otherwise =="
# `pacto mcp` exits 1 when stdin reaches EOF, so both captures end in `|| true`:
# the exit code says nothing about the write gate, only the stderr line does.
# Do not "fix" these into exit-code checks.
REQ='{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
RO_ERR="$(echo "$REQ" | "$BIN" $(beat_args 11) 2>&1 >/dev/null || true)"
assert_contains "$RO_ERR" 'skipped 5 mutating operation(s) in interface "http"' \
  "mutating operations are withheld by default, and the CLI says so"
RW_ERR="$(echo "$REQ" | "$BIN" $(beat_args 11-writes) 2>&1 >/dev/null || true)"
if grep -Fq "skipped" <<<"$RW_ERR"; then
  echo "$RW_ERR"; fail "--allow-writes should stop withholding the mutating operations"
else
  pass "--allow-writes exposes them and drops the warning"
fi

echo "== beat 12: a human and an agent read the same fleet =="
# The dashboard is itself a Pacto bundle with a real OpenAPI contract, so the
# agent's tools come from the same server the human is looking at.
DB="examples/demo/pacto-dashboard"
PORT=8899
# Refuse to run against a stranger. Our dashboard prints "running at" and probes
# its sources before it binds, so a squatter on this port answers /health long
# before our own process dies on the failed bind — the liveness check below
# cannot win that race, and every assertion would pass against the wrong server.
if curl -fsS --max-time 2 "http://127.0.0.1:$PORT/health" >/dev/null 2>&1; then
  fail "beat 12: something is already serving on port $PORT — beat 12 needs it free"
fi
# Its own empty cache and no kubeconfig: a partial disk cache or an unreachable
# cluster on the developer's machine would make the Backstage route below
# refuse, as it must for any source that may be missing records.
KUBECONFIG="$WORK/no-kubeconfig" XDG_CACHE_HOME="$WORK/dash-cache" "$BIN" dashboard examples/demo/bundles --port "$PORT" >"$WORK/dashboard.log" 2>&1 &
DASH=$!
READY=""
# 30s, not 10s: the dashboard probes for a cluster and for OCI repositories
# before it binds, and on a machine that has both, 10s is not always enough.
for _ in $(seq 1 120); do
  # Liveness before readiness: if the port is already taken our server exits on a
  # failed bind and something else answers /health, so polling alone would assert
  # against a stranger's process and pass.
  kill -0 "$DASH" 2>/dev/null || { cat "$WORK/dashboard.log"; fail "beat 12: the dashboard exited before serving (is port $PORT taken?)"; }
  curl -fsS --max-time 2 "http://127.0.0.1:$PORT/health" >/dev/null 2>&1 && { READY=1; break; }
  sleep 0.25
done
if [ -z "$READY" ]; then
  cat "$WORK/dashboard.log"
  fail "beat 12: the dashboard never answered /health on port $PORT (is the port taken?)"
fi
pass "the dashboard the human reads is serving"

# The MCP server answers nothing before the initialize handshake, and stdin must
# stay open past the call or the server sees EOF and closes before flushing —
# hence the trailing sleep inside the brace group, and the `|| true` on the EOF
# exit as in beat 11. pacto-dashboard is Pacto's own bundle, which pacto mcp
# serves as curated tools unless --allow-self-api asks for the generated ones.
MCP_OUT="$({ printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"demo-arc","version":"1"}}}'
             printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
             printf '%s\n' '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"health","arguments":{}}}'
             sleep 2; } | "$BIN" mcp "$DB" --base-url "http://127.0.0.1:$PORT" --allow-self-api 2>/dev/null || true)"
# Single-quoted: the tool result is JSON inside JSON, so the bytes on the wire
# carry the escaping. The Date header and the version string are not assertable.
assert_contains "$MCP_OUT" '\"StatusCode\":200'         "the agent's tool call reaches the same live server"
assert_contains "$MCP_OUT" '\\\"status\\\":\\\"ok\\\"'   "and gets that server's real health body back"

# A Backstage catalog location reads the same fleet as YAML. The first snapshot
# builds after /health answers, and until then the route is a 503, so retry.
BS=""
for _ in $(seq 1 40); do
  BS="$(curl -fsS -D "$WORK/bs.h" "http://127.0.0.1:$PORT/api/backstage/entities" 2>/dev/null)" && break
  sleep 0.5
done
assert_contains "$BS" "apiVersion: backstage.io/v1alpha1" "the dashboard serves Backstage entities"
assert_contains "$BS" "kind: Component" "the Backstage entities include Components"
if grep -qi '^content-type: application/yaml' "$WORK/bs.h"; then pass "as application/yaml"; else fail "the Backstage route is not YAML: $(cat "$WORK/bs.h")"; fi

kill "$DASH" 2>/dev/null || true
wait "$DASH" 2>/dev/null || true
DASH=""

echo "== beat 13: validate names each stage and the next step =="
# The provider the configuration ref names comes from a seeded cache, with every
# connection refused, exactly as the transcript generator runs it.
seed_demo_cache "$WORK/cache"
if OUT="$(XDG_CACHE_HOME="$WORK/cache" HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 http_proxy=http://127.0.0.1:9 NO_PROXY= no_proxy= \
  "$BIN" $(beat_args 13) 2>&1)"; then
  fail "validate should exit non-zero on a failing environment"
else
  pass "validate exits non-zero"
fi
# The ref resolves to the offering, whose open parameter schema refuses the
# values set on it (OfferingSchemaOpen), as the beat-13 transcript shows.
assert_contains "$OUT" "ERROR [OfferingSchemaOpen] configurations[platform].values" "the configuration ref resolves and its open offering schema is refused"
assert_contains "$OUT" "FAIL environments" "the environments stage fails on its own line"
assert_contains "$OUT" "INFO  [CONTRACT_BEHIND]" "a behind contract says so even when it fails"
assert_contains "$OUT" "storefront-web/v1.2.1/environments/production.yaml:5:3: ERROR [ENVIRONMENT_VALUES_INVALID]" "the error points at the line in the values file"
if grep -Fq "ENVIRONMENT_VALUES_UNVERIFIED" <<<"$OUT"; then
  echo "--- output ---"; echo "$OUT"; fail "preview's values for the ref configuration are checked against the provider schema"
else
  pass "preview's values for the ref configuration are checked against the provider schema"
fi
assert_contains "$OUT" "Next: fix configurations[platform].values at examples/demo/bundles/storefront-web/v1.2.1/pacto.yaml:25:3 [OfferingSchemaOpen]" "Next names what to fix first"

echo "== beat 14: an enum value behind a \$ref, and a raised compatibility epoch =="
rc=0; OUT="$("$BIN" $(beat_args 14) 2>&1)" || rc=$?
[ "$rc" -eq 1 ] || fail "beat 14: diff should exit 1 on a breaking change, got $rc"
assert_contains "$OUT" "Classification: BREAKING" "an enum value added in response position is breaking"
assert_contains "$OUT" "(in #/components/schemas/ProductStatus)" "the change names the component behind the \$ref"
rc=0; OUT="$("$BIN" $(beat_args 14-epoch) 2>&1)" || rc=$?
[ "$rc" -eq 1 ] || fail "beat 14: an epoch raise should exit 1, got $rc"
assert_contains "$OUT" "Changes (2):" "the epoch is the only change besides the version"
assert_contains "$OUT" "interface rates: compatibilityEpoch raised from 0 to 1" "the raised epoch is named with its interface"

echo "== beat 15: a dropped guarantee refuses the consumers that require it =="
rc=0; OUT="$("$BIN" $(beat_args 15))" || rc=$?
[ "$rc" -eq 2 ] || fail "beat 15: impact should exit 2 (unverified), got $rc"
assert_contains "$OUT" "refused: fulfillment-service requires stock-events dedupeWindow >= 5m from inventory-service, which offers nothing" "the dropped guarantee is named"
assert_contains "$OUT" "refused: pricing-service requires stock-v2 timeout <= 2s from inventory-service, which offers 5s" "a weaker guarantee refuses too"

echo "== beat 16: plan a service from a golden path =="
# The configuration and policy refs the path names resolve from the cache beat 13
# seeded, with every connection refused. --plan writes nothing.
OUT="$(XDG_CACHE_HOME="$WORK/cache" HTTPS_PROXY=http://127.0.0.1:9 HTTP_PROXY=http://127.0.0.1:9 https_proxy=http://127.0.0.1:9 http_proxy=http://127.0.0.1:9 NO_PROXY= no_proxy= \
  "$BIN" $(beat_args 16) 2>&1)" || { echo "$OUT"; fail "beat 16: init --from --plan failed"; }
assert_contains "$OUT" "unknown  signature              a directory carries no signature" "a directory's signature is unknown, never verified"
assert_contains "$OUT" "done     validation             strict, references resolved" "the planned contract is validated strictly"
assert_contains "$OUT" "unknown  published" "publishing is not observed at creation"
assert_contains "$OUT" "+ pacto.yaml" "the plan adds the contract"
[ ! -e gift-cards ] || fail "beat 16: --plan wrote gift-cards/"
pass "--plan writes nothing"

echo "== beat 17: the golden path and the services created from it =="
OUT="$("$BIN" $(beat_args 17))" || fail "beat 17: fleet entity failed"
assert_contains "$OUT" "Golden path: An HTTP API on the platform runtime" "the golden path block is shown"
assert_contains "$OUT" "Created services:" "the services created from it are listed"
assert_contains "$OUT" "  gift-cards" "gift-cards is one of them"

echo "== beat 18: an agent asks for a service and everything related to it =="
# Over stdio against the demo bundles. The fleet snapshot builds on the first
# call, so stdin stays open until the explain answer (id 3) is written: the
# server closes on EOF without answering what is still pending.
MCP_FLEET="$WORK/mcp-fleet.out"
: >"$MCP_FLEET"
# shellcheck disable=SC2094 # the loop reads what the server writes, on purpose
{ printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"demo-arc","version":"1"}}}'
  printf '%s\n' '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  printf '%s\n' '{"jsonrpc":"2.0","id":2,"method":"prompts/list"}'
  printf '%s\n' '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"pacto_fleet_explain","arguments":{"subject":"payments-service","kind":"service"}}}'
  for _ in $(seq 1 240); do grep -Fq '"id":3' "$MCP_FLEET" && break; sleep 0.5; done
} | KUBECONFIG="$WORK/no-kubeconfig" "$BIN" mcp --fleet --local examples/demo/bundles >"$MCP_FLEET" 2>/dev/null || true
OUT="$(cat "$MCP_FLEET")"
assert_contains "$OUT" '"name":"pacto_create_infrastructure"' "prompts/list holds the create infrastructure prompt"
assert_contains "$OUT" '"name":"pacto_promote"'               "prompts/list holds the promote prompt"
assert_contains "$OUT" '"name":"pacto_investigate"'           "prompts/list holds the investigate prompt"
EXPLAIN="$(grep -F '"id":3' "$MCP_FLEET" || true)"
assert_contains "$EXPLAIN" '"related":{'                 "explain returns the service with what is related to it"
assert_contains "$EXPLAIN" '"completeness":"complete"'   "and says how complete the answer is in meta"

echo "== demo-arc acceptance PASSED =="
