#!/usr/bin/env bash
# Kind acceptance of the starter catalog's network and runtime offerings
# (#452 Lane J): each one, requested from the starter catalog as a team
# would, provisions through its default adapter, reads Ready within its
# time-to-Ready budget (fixtures/starter-catalog/budgets.tsv, hub), hands
# the service its outputs and works on its data path in the hub's
# environments staging (team-a) and production (team-prod); then it is
# retired and nothing is left.
#
# One install as idp-starter.sh makes it, with the platform settings every
# starter-catalog scenario adds (starter-catalog-lib.sh: sc_platform_values)
# plus the model granite-3-1-8b and Dex's client for each environment's host;
# the starter catalog available in <registry>/acme (starter_catalog_import);
# what each adapter's setup steps ask a platform team for installed beside
# it (starter-catalog-net-lib.sh). shop is created from the http-postgres
# golden path; each environment holds its own host, record and child
# registry, so shop has one version per environment (0.1.x staging, 0.2.x
# production) and the next patch of each drops every configuration.
#
# STARTER_NET_FAMILIES picks the families, one CI shard each, each on a
# cluster of its own:
#   edge     certificate (issued by e2e-ca for its host and the very
#            certificate the gateway serves), http-route (HTTPS through the
#            public gateway reaches the route and its login policy),
#            oidc-auth (a Dex login round trip landing on the backend, in
#            staging; production proves the redirect to Dex) and dns-record
#            (published by external-dns in the in-cluster zone and resolvable);
#   runtime  observability (an OTLP span and metric accepted and counted by
#            the composed collector), agent-sandbox (a warm-pool pod runs in
#            gVisor's kernel installed in the kind node; the organization's
#            agent-sandbox-kata offering is refused RuntimeClassNotFound, as
#            kind runs no Kata), model (a workload token's chat completion
#            through the model's own internal gateway reaches an inference
#            stub, kind having no GPU; no token is 401) and pacto (a child
#            installation comes up in a cluster of its own, its dashboard
#            answers and the parent lets go of its release).
#
# Retire: shop's next patch drops every configuration; its provision only
# deletes; sc_retired finds nothing carrying shop's labels in the
# environment and net_retired nothing named after its configurations, no
# DNS record and no sandbox pod. The child Pacto keeps running, as the pacto
# adapter promises, and the run removes its cluster.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-starter-net}"
STARTER_NET_FAMILIES="${STARTER_NET_FAMILIES:-edge runtime}"
LOCAL_REG_PORT=5651
NET_PUB_PORT=5653
NET_DEX_PORT=5654
NET_OTLP_PORT=5655
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-lib.sh
source "$(dirname "$0")/starter-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-net-lib.sh
source "$(dirname "$0")/starter-catalog-net-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag

# Several families run one after another, each on a cluster of its own, as
# CI runs them one per shard.
if [ "$(wc -w <<<"$STARTER_NET_FAMILIES")" -gt 1 ]; then
  for family in $STARTER_NET_FAMILIES; do
    STARTER_NET_FAMILIES="$family" KIND_CLUSTER="$CLUSTER-$family" bash "$0" || exit
  done
  exit 0
fi
FAMILY="$STARTER_NET_FAMILIES"
case "$FAMILY" in
  edge) XRDS=(tlscertificates routes oidcauths dnsrecords) ;;
  runtime) XRDS=(observabilities agentsandboxes models pactoinstallations) ;;
  *) echo "STARTER_NET_FAMILIES: no family $FAMILY (edge or runtime)" >&2; exit 2 ;;
esac
[ "$FAMILY" != runtime ] || command -v yq >/dev/null 2>&1 || fail "yq is required"
TEAM_NS="$APP_NS"
ENVS=(staging production)
# env_ns ENV — the namespace of the hub environment ENV.
env_ns() { if [ "$1" = staging ]; then echo "$TEAM_NS"; else echo "$SC_PROD_NS"; fi; }
# env_minor ENV — the minor of shop's versions for ENV.
env_minor() { if [ "$1" = staging ]; then echo 0.1; else echo 0.2; fi; }
# child_port ENV — where the run forwards the child cluster of ENV.
child_port() { if [ "$1" = staging ]; then echo 5660; else echo 5661; fi; }

dump_net() {
  dump_starter
  echo "--- network and runtime composites and what they composed ---"
  kubectl get "$(sc_kinds)" -A -o yaml 2>/dev/null || true
  kubectl get dnsendpoints.externaldns.k8s.io,opentelemetrycollectors.opentelemetry.io,sandboxtemplates.extensions.agents.x-k8s.io,sandboxwarmpools.extensions.agents.x-k8s.io,inferenceservices.serving.kserve.io,aigatewayroutes.aigateway.envoyproxy.io -A -o wide 2>/dev/null || true
  kubectl -n "$NET_DNSNS" logs deploy/external-dns --tail=100 2>/dev/null || true
  kubectl -n "$NET_AINS" logs deploy/ai-gateway-controller --tail=100 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]" >&2; dump_diag "$NS"; dump_net; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster, one helm install with profile platform and the $FAMILY platform pieces"
idp_starter_install
idp_starter_platform
net_platform_values
net_compose_rbac
case "$FAMILY" in
  edge) net_dns_zone ;;
  runtime) net_otel_operator; net_sandbox_runtime; net_ai_gateway ;;
esac

section "STEP 2 (catalog): the starter catalog in $REG_HOST/acme"
starter_catalog_import
sc_xrd_established "${XRDS[@]}"
KATA_REF=""
if [ "$FAMILY" = runtime ]; then
  net_kata_offering
  pass "the organization published agent-sandbox-kata, the agent-sandbox offering bound to the kata adapter"
fi

section "STEP 3 (publish): shop from the http-postgres golden path, one version per environment"
sc_ctx catalog hub publish
for env in "${ENVS[@]}"; do
  m="$(env_minor "$env")"
  net_values "$env" "$FAMILY" > "$WORK/shop-$env.yaml"
  echo "configurations: []" > "$WORK/shop-$env-retired.yaml"
  sc_create "$NET_SVC" "$m.0" "$WORK/shop-$env.yaml" http-postgres >/dev/null
  sc_create "$NET_SVC" "$m.1" "$WORK/shop-$env-retired.yaml" http-postgres >/dev/null
  net_artifact "$env" "$m.0"
  net_artifact "$env" "$m.1"
done
# What sc_accept signs (the starter offerings, the interfaces and adapters
# they bind and shop's artifacts) and the kata offering the organization
# wrote, in one signing run.
SIGNED=()
for e in "${SC_OFFERINGS[@]}"; do SIGNED+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
[ -z "$KATA_REF" ] || SIGNED+=("acme/agent-sandbox-kata@${KATA_REF##*@}")
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(canonical_refs "${SC_OFFERINGS[@]}")
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(sc_signed_refs "$NET_SVC")
idp_trust_ci "${SIGNED[@]}"
consumable() {
  offerings --consumable | jq -e --arg k "$KATA_REF" --argjson want "$(printf '%s\n' "${SC_OFFERINGS[@]}" | jq -R . | jq -sc .)" \
    '[.offerings[].label] as $l | all($want[]; . as $o | $l | index($o)) and ($k == "" or ($l | index("agent-sandbox-kata")))' >/dev/null
}
eventually 60 consumable || sc_fail "the offerings the organization signed are not all consumable: $(offerings --consumable | jq -c '{offerings: [.offerings[].label], limitations}')"
pass "published shop for ${ENVS[*]} and the versions that retire it; signed by $CI_SUBJECT, the offerings are consumable"

if [ "$FAMILY" = edge ]; then
  PUB_SVC="$(kubectl -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto -o jsonpath='{.items[0].metadata.name}')"
  [ -n "$PUB_SVC" ] || fail "Envoy Gateway runs no proxy Service for the GatewayClass pacto"
  pf_tcp "$GWNS" "svc/$PUB_SVC" "$NET_PUB_PORT" 443 >/dev/null
  pf_tcp "$IDP_NS" svc/pacto-dex "$NET_DEX_PORT" 5554 >/dev/null
fi

for env in "${ENVS[@]}"; do
  APP_NS="$(env_ns "$env")"
  m="$(env_minor "$env")"
  NET_CHILD_PORT="$(child_port "$env")"
  section "STEP 4 ($env): shop's $FAMILY offerings in $env ($APP_NS)"
  sc_ctx "$FAMILY" "$env" deliver
  if [ "$FAMILY" = runtime ]; then
    net_child_cluster "$env" "$APP_NS"
    net_child_admin "$env" "$APP_NS" "$NET_CHILD_PORT"
  fi
  sc_stage "$NET_SVC" "$env" "$APP_NS"
  net_deployer_services "$APP_NS"
  P="$(sc_deliver "$NET_SVC" "$env" "$APP_NS" "$m.0")"
  pass "$P handed shop's $FAMILY configurations in $env to the adapter"
  case "$FAMILY" in
    edge)
      sc_ctx certificate "$env" ready; sc_ready_within certificate hub sc_xr_ready "$APP_NS" tlscertificates "$(net_xr "$env" tls)"
      sc_ctx http-route "$env" ready; sc_ready_within http-route hub sc_xr_ready "$APP_NS" routes "$(net_xr "$env" route)"
      sc_ctx oidc-auth "$env" ready; sc_ready_within oidc-auth hub sc_xr_ready "$APP_NS" oidcauths "$(net_xr "$env" login)"
      sc_ctx dns-record "$env" ready; sc_ready_within dns-record hub sc_xr_ready "$APP_NS" dnsrecords "$(net_xr "$env" dns)"
      # The outputs shop receives: the certificate's Secret, the client
      # Secret the login copied in and the record the composite reports.
      sc_ctx "$FAMILY" "$env" outputs
      kubectl -n "$APP_NS" get secret "$(net_xr "$env" tls)-tls" "$(net_xr "$env" login)-oidc-client" >/dev/null \
        || sc_fail "the certificate or login Secret shop receives is missing"
      [ -n "$(xr dnsrecords "$(net_xr "$env" dns)" | jq -r '.status.record // empty')" ] || sc_fail "the dns-record composite reports no record"
      net_check_certificate "$env"
      net_check_route "$env"
      if [ "$env" = staging ]; then net_check_oidc "$env"; fi
      net_check_dns "$env"
      ;;
    runtime)
      sc_ctx observability "$env" ready; sc_ready_within observability hub sc_xr_ready "$APP_NS" observabilities "$(net_xr "$env" otel)"
      sc_ctx agent-sandbox "$env" ready; sc_ready_within agent-sandbox hub sc_xr_ready "$APP_NS" agentsandboxes "$(net_xr "$env" sandbox)"
      net_inference_stub "$env"
      sc_ctx model "$env" ready; sc_ready_within model hub sc_xr_ready "$APP_NS" models "$(net_xr "$env" llm)"
      sc_ctx pacto "$env" ready; sc_ready_within pacto hub sc_xr_ready "$APP_NS" pactoinstallations "$(net_xr "$env" child)"
      sc_ctx observability "$env" outputs
      [ "$(xr observabilities "$(net_xr "$env" otel)" | jq -r .status.otlpEndpoint)" = "http://$(net_xr "$env" otel)-collector.$APP_NS.svc:4318" ] \
        || sc_fail "the composite reports another OTLP endpoint: $(xr observabilities "$(net_xr "$env" otel)" | jq -c .status)"
      net_check_observability "$env"
      net_check_sandbox "$env"
      net_check_kata_refused "$env"
      net_check_model "$env"
      net_check_pacto "$env"
      ;;
  esac
done

for env in "${ENVS[@]}"; do
  APP_NS="$(env_ns "$env")"
  m="$(env_minor "$env")"
  section "STEP 5 (retire $env): shop's next patch drops every configuration in $env"
  sc_ctx "$FAMILY" "$env" retire
  R="$(sc_deliver "$NET_SVC" "$env" "$APP_NS" "$m.1")"
  kubectl -n "$APP_NS" get operation "$R" -o json | jq -e '[.status.plan.provision.changes[]? | .action] | length > 0 and all(. == "delete")' >/dev/null \
    || sc_fail "$R plans no delete of every configuration: $(plan_of "$R")"
  if [ "$FAMILY" = runtime ]; then
    kubectl -n "$APP_NS" delete deploy,svc "$(net_xr "$env" llm)-predictor" --ignore-not-found >/dev/null
    NET_CHILD_PORT="$(child_port "$env")"
    net_child_kept "$env"
  fi
  sc_retired "$APP_NS" "$NET_SVC" "$env" "$R"
  net_retired "$env" "$FAMILY"
done
APP_NS="$TEAM_NS"

echo
echo "STARTER CATALOG $FAMILY PASS"
