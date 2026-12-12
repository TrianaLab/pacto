#!/usr/bin/env bash
# Kind acceptance of the starter catalog's network and runtime offerings
# (Lane J): each one, requested from the starter catalog as a team would,
# provisions through its default adapter, reads Ready within its budget,
# hands the service its outputs and works on its data path, in the hub's
# environments test and prod; then it is retired and nothing is left.
#
# One install as idp-starter.sh makes it (idp-catalog-lib.sh): profile
# platform with Flux, Crossplane, Envoy Gateway, cert-manager and Dex, the
# starter catalog copied into <registry>/acme with pacto block plan --start
# catalog: and pacto block publish, every copied offering and deploy artifact
# signed by the organization's CI. What each adapter's setup steps ask a
# platform team for is installed beside it (starter-catalog-net-lib.sh).
#
# STARTER_NET_FAMILIES picks the families, one CI shard each, each on a
# cluster of its own:
#   edge     certificate (issued by e2e-ca and served by the gateway for its
#            host), http-route (HTTPS through the public gateway), oidc-auth
#            (a Dex login round trip landing on the backend) and dns-record
#            (published by external-dns in the in-cluster zone and resolvable);
#   runtime  observability (an OTLP span and metric accepted and counted by
#            the composed collector), agent-sandbox (a warm-pool pod runs in
#            gVisor's kernel; the organization's kata offering is refused
#            RuntimeClassNotFound on kind, which has no kata runtime), model
#            (a workload token's chat completion through the model's own
#            internal gateway reaches the inference stub; no token is 401)
#            and pacto (a child installation comes up in its own cluster,
#            its dashboard answers and the parent lets go of its release).
# STARTER_NET_ENVS picks the hub environments (default test prod): test in
# team-a, prod in team-b, each its own Stage of shop. Both run every data
# path check but the Dex round trip, which prod proves as the redirect to
# Dex (a lighter check, never just Ready).
#
# Time to Ready, per composite, fails over its budget (seconds):
#   certificate 180, http-route 240, oidc-auth 240, dns-record 180,
#   observability 240, agent-sandbox 300, model 300, pacto 900.
#
# Retire: shop's next version drops every configuration; its provision
# deletes each composite and nothing it composed is left (Secrets, DNS
# records, sandboxes, the chart source); the child Pacto keeps running, as
# the pacto adapter promises, and the run removes its cluster.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-starter-net}"
STARTER_NET_FAMILIES="${STARTER_NET_FAMILIES:-edge runtime}"
STARTER_NET_ENVS="${STARTER_NET_ENVS:-test prod}"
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
  edge) OFFERINGS=(certificate http-route oidc-auth dns-record) ;;
  runtime) OFFERINGS=(observability agent-sandbox model pacto) ;;
  *) echo "STARTER_NET_FAMILIES: no family $FAMILY (edge or runtime)" >&2; exit 2 ;;
esac
command -v yq >/dev/null 2>&1 || [ "$FAMILY" != runtime ] || fail "yq is required"

# env_ns ENV — the namespace of the hub environment ENV.
env_ns() { case "$1" in test) echo "$APP_NS" ;; prod) echo "$OTHER_NS" ;; *) fail "no hub environment $1 (test or prod)" ;; esac; }
TEAM_NS="$APP_NS"
# env_minor ENV — the minor of shop's contract for ENV: each environment
# holds its own host, record and child registry, so each is its own version.
env_minor() { case "$1" in test) echo 0.1 ;; prod) echo 0.2 ;; esac; }

dump_net() {
  dump_starter
  echo "--- network and runtime composites and what they composed ---"
  kubectl get "dnsrecords.$GROUP,observabilities.$GROUP,agentsandboxes.$GROUP,models.$GROUP,pactoinstallations.$GROUP" -A -o yaml 2>/dev/null || true
  kubectl get dnsendpoints.externaldns.k8s.io,opentelemetrycollectors.opentelemetry.io,sandboxtemplates.extensions.agents.x-k8s.io,sandboxwarmpools.extensions.agents.x-k8s.io,inferenceservices.serving.kserve.io,aigatewayroutes.aigateway.envoyproxy.io -A -o wide 2>/dev/null || true
  kubectl -n "$NET_DNSNS" logs deploy/external-dns --tail=100 2>/dev/null || true
  kubectl -n "$NET_AINS" logs deploy/ai-gateway-controller --tail=100 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_net; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster and one helm install with profile platform ($FAMILY)"
TIMING_PHASE=install
idp_starter_install
section "STEP 2 (platform_ready): Crossplane, Flux, Envoy Gateway, cert-manager and Dex"
TIMING_PHASE=platform_ready
idp_starter_platform

section "STEP 3 (providers): what the $FAMILY adapters' setup steps ask a platform team for"
TIMING_PHASE=providers
net_compose_rbac
case "$FAMILY" in
  edge) net_dns_zone ;;
  runtime) net_otel_operator; net_sandbox_runtime; net_ai_gateway ;;
esac
envs_ns=()
for e in $STARTER_NET_ENVS; do envs_ns+=("$(env_ns "$e")"); done
net_allow "${envs_ns[@]}"
pass "the installation allows granite-3-1-8b and Dex in ${envs_ns[*]}, and its composition installer runs there"

section "STEP 4 (catalog_copy): the starter catalog copied into $REG_HOST/acme"
TIMING_PHASE=catalog_copy
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
PLAN="$WORK/catalog-plan.json"
idp_configurations "$PLAN" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed"
CFGS="$(idp_configuration_count "$PLAN")"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e --argjson n "$CFGS" '(.items | length) == $n and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
KATA_REF=""
[ "$FAMILY" != runtime ] || net_kata_offering
pass "the $CFGS Configurations are Healthy${KATA_REF:+; the organization published agent-sandbox-kata}"

section "STEP 5 (create): shop from the http-postgres golden path, one version per environment"
TIMING_PHASE=create
PATH_REF="$(ref http-postgres)"
golden_path_trust
SIGNED=()
for o in "${OFFERINGS[@]}"; do SIGNED+=("acme/$o@$(digest_at "acme/$o" "$(entry_version offering "$o")")"); done
[ -z "$KATA_REF" ] || SIGNED+=("acme/agent-sandbox-kata@${KATA_REF##*@}")
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(canonical_refs "${OFFERINGS[@]}")
for env in $STARTER_NET_ENVS; do
  APP_NS="$(env_ns "$env")"
  m="$(env_minor "$env")"
  net_values "$env" "$FAMILY" > "$WORK/shop-$env.yaml"
  echo "configurations: []" > "$WORK/shop-$env-retired.yaml"
  for v in "$m.0:$WORK/shop-$env.yaml" "$m.1:$WORK/shop-$env-retired.yaml"; do
    ver="${v%%:*}"
    dir="$(create "$NET_SVC" "$ver" "${v#*:}")"
    printf -v "C_${NET_SVC}_${ver//./_}" '%s' "oci://$REG_HOST/acme/$NET_SVC@$(bundle "$dir" "$NET_SVC:$ver")"
    printf -v "D_${NET_SVC}_${ver//./_}" '%s' "$(net_artifact "$env" "$ver" "$(c "$NET_SVC" "$ver")")"
    SIGNED+=("acme/apps/$NET_SVC-$env@$(d "$NET_SVC" "$ver")")
  done
done
APP_NS="$TEAM_NS"
pass "published shop for $STARTER_NET_ENVS with its ${FAMILY} configurations and the versions that retire them"
idp_trust_ci "${SIGNED[@]}"
consumable_now() {
  offerings --consumable | jq -e --argjson want "$(printf '%s\n' "${OFFERINGS[@]}" | jq -R . | jq -sc .)" '[.offerings[].label] as $l | all($want[]; . as $o | $l | index($o))' >/dev/null
}
eventually 60 consumable_now || fail "the offerings the organization signed are not consumable: $(offerings --consumable | jq -c '{offerings: [.offerings[].label], limitations}')"
pass "signed by $CI_SUBJECT: ${OFFERINGS[*]} are consumable"

PUB_SVC="$(kubectl -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto -o jsonpath='{.items[0].metadata.name}')"
if [ "$FAMILY" = edge ]; then
  [ -n "$PUB_SVC" ] || fail "Envoy Gateway runs no proxy Service for the GatewayClass pacto"
  pf_tcp "$GWNS" "svc/$PUB_SVC" "$NET_PUB_PORT" 443 >/dev/null
  pf_tcp "$IDP_NS" svc/pacto-dex "$NET_DEX_PORT" 5554 >/dev/null
fi

child_port=5660
for env in $STARTER_NET_ENVS; do
  APP_NS="$(env_ns "$env")"
  m="$(env_minor "$env")"
  NET_CHILD_PORT=$((child_port++))
  section "STEP 6 ($env): shop's $FAMILY offerings in environment $env ($APP_NS)"
  TIMING_PHASE="provision_$env"
  approver carol
  if [ "$FAMILY" = runtime ]; then
    net_child_cluster "$env" "$APP_NS"
    net_child_admin "$env" "$APP_NS" "$NET_CHILD_PORT"
  fi
  net_stage "$env" "$APP_NS"
  net_deliver "$env" "$m.0" "$(d "$NET_SVC" "$m.0")"
  P="$(net_provisioned "$env" "$(c "$NET_SVC" "$m.0")")"
  pass "$P handed shop's $FAMILY configurations in $env to the adapter"
  case "$FAMILY" in
    edge)
      net_ready_within "$env" tlscertificates tls 180
      net_ready_within "$env" routes route 240
      net_ready_within "$env" oidcauths login 240
      net_ready_within "$env" dnsrecords dns 180
      # The outputs the service receives: the certificate's Secret, the
      # client Secret the login copied in and the record it published.
      kubectl -n "$APP_NS" get secret "$(net_xr "$env" tls)-tls" "$(net_xr "$env" login)-oidc-client" >/dev/null \
        || fail "[$env] the certificate or login Secret shop receives is missing"
      [ "$(xr dnsrecords "$(net_xr "$env" dns)" | jq -r .status.record)" != null ] || fail "[dns-record in $env] the composite reports no record"
      net_check_certificate "$env"
      net_check_route "$env"
      if [ "$env" = test ]; then net_check_oidc "$env"; fi
      net_check_dns "$env"
      ;;
    runtime)
      net_ready_within "$env" observabilities otel 240
      net_ready_within "$env" agentsandboxes sandbox 300
      net_inference_stub "$env"
      net_ready_within "$env" models llm 300
      net_ready_within "$env" pactoinstallations child 900
      [ "$(xr observabilities "$(net_xr "$env" otel)" | jq -r .status.otlpEndpoint)" = "http://$(net_xr "$env" otel)-collector.$APP_NS.svc:4318" ] \
        || fail "[observability in $env] the composite reports another OTLP endpoint: $(xr observabilities "$(net_xr "$env" otel)" | jq -c .status)"
      net_check_observability "$env"
      net_check_sandbox "$env"
      net_check_kata_refused "$env"
      net_check_model "$env"
      net_check_pacto "$env"
      ;;
  esac
done

for env in $STARTER_NET_ENVS; do
  APP_NS="$(env_ns "$env")"
  m="$(env_minor "$env")"
  section "STEP 7 (retire_$env): shop's next version drops every configuration in $env"
  TIMING_PHASE="retire_$env"
  net_deliver "$env" "$m.1" "$(d "$NET_SVC" "$m.1")"
  R="$(net_provisioned "$env" "$(c "$NET_SVC" "$m.1")")"
  kubectl -n "$APP_NS" get operation "$R" -o json | jq -e '[.status.plan.provision.changes[]? | .action] | length > 0 and all(. == "delete")' >/dev/null \
    || fail "[retire in $env] $R plans no delete of every configuration: $(plan_of "$R")"
  if [ "$FAMILY" = runtime ]; then
    kubectl -n "$APP_NS" delete deploy,svc "$(net_xr "$env" llm)-predictor" --ignore-not-found >/dev/null
  fi
  net_retired "$env" "$FAMILY"
  if [ "$FAMILY" = runtime ]; then
    helm uninstall "child-$env" -n "$APP_NS" --wait >/dev/null || fail "removing the child cluster child-$env failed"
  fi
done
APP_NS="$TEAM_NS"

echo
echo "STARTER CATALOG $FAMILY PASS"
