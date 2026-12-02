#!/usr/bin/env bash
# Kind acceptance for extending IDP mode (#609): the organization's own
# offerings appear and work exactly like the copied starter ones, a starter
# offering is replaced or removed with registry and cluster operations only,
# the gateway implementation is swapped with no contract change, and IDP mode
# works with no catalog at all. The operator image and the chart stay the
# same digests from the first step to the last.
#
# The install is idp-starter.sh's (idp_starter_install, idp_starter_platform
# in idp-catalog-lib.sh), from one packaged chart whose digest is recorded.
# The organization accepts what it publishes the way idp-starter.sh does: its
# CI signs keylessly (keylesssign, a private Sigstore) under the publisher
# rule delivery.publishers.registry derives. A person's interactive Sigstore
# login is the only signer pacto block publish writes a version with, so the
# acceptance of an inferred offering is published by a person: keylesssign
# -serve keeps the private Sigstore running beside an identity provider for
# one test person, the installation trusts its root and lists that issuer in
# delivery.identities.signers, and the command's own fresh login is answered
# with her password. Its Fulcio gives a person's certificate only for a token
# that provider signed, so no ambient or CI token signs as her.
#
# It proves against the cluster, in this order:
#   1. install: one helm install with profile idp; the operator image and the
#      chart digests are recorded;
#   2. no_pack: with no catalog, the operator runs, pacto block list --kind
#      offering is empty and complete, pacto fleet offerings is empty and
#      complete, a user-authored XRD becomes an inferred offering, and the
#      chart refuses the idp values under profile default and names no
#      catalog there;
#   3. extend: the catalog is copied; pacto validate refuses an open
#      offering schema (OfferingSchemaOpen) and a default outside its range
#      (DefaultOutOfRange) and passes the closed one; carol, a person who
#      logs in to the organization's private Sigstore, declares the inferred
#      redis-cache 1.0.0 with pacto block publish and its CI signs it, and the
#      user-authored ledger-db is pushed signed with the organization's key,
#      both listed with the organization as publisher beside the starter
#      offerings; orders consumes redis-cache and staging
#      provisions it Ready;
#   4. replace: the copied postgresql is deleted (repository, index entries,
#      Configuration) and the organization's own pushed; it is listed with
#      the organization's publisher, and a second catalog copy keeps every
#      row, postgresql "exists (yours)";
#   5. remove: queue's Configuration, repositories and index entries are
#      deleted, and it leaves the declared and the inferred lists;
#   6. swap: invoices (an HTTPS route with a certificate and an OIDC login)
#      runs on Envoy Gateway, then idp.gateway.install=false and NGINX
#      Gateway Fabric (chart pinned by digest) takes the GatewayClasses
#      pacto and pacto-internal; with the same contract the route and the
#      certificate serve HTTPS on it, and oidc-auth reads Ready False with
#      its composition's reason, raised as a PROVISIONING_ attention item;
#   7. digests: the operator image and the chart are unchanged.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-idp-starter-extend}"
LOCAL_REG_PORT=5641
LOCAL_EV_PORT=5642
LOCAL_PUBLIC_PORT=5643
LOCAL_NGF_PORT=5644
NGF_CHART=oci://ghcr.io/nginx/charts/nginx-gateway-fabric
NGF_VERSION=2.9.1
NGF_DIGEST=sha256:19f88a22ba70b651fe0f32357133dab2640e0bb8d8a1a4e68be0ef5168d1d1d3
DETECTED=pacto-operator-detected
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FIX="$(cd "$(dirname "$0")" && pwd)/fixtures"

dump_extend() {
  echo "--- redis-cache XRs, XRDs and GatewayClasses ---"
  kubectl get rediscaches.cache.acme.io -A -o yaml || true
  kubectl get compositeresourcedefinitions.apiextensions.crossplane.io,gatewayclasses.gateway.networking.k8s.io -o wide || true
  echo "--- NGINX Gateway Fabric ---"
  kubectl -n nginx-gateway logs deploy/ngf-pacto-nginx-gateway-fabric --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; dump_extend; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; [ -z "${SIGSTORE_PID:-}" ] || kill "$SIGSTORE_PID" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

# op_images — the image IDs the operator's running pods run, one line.
op_images() {
  local sel
  sel="$(kubectl -n "$NS" get deploy pacto-operator -o json | jq -r '.spec.selector.matchLabels | to_entries | map("\(.key)=\(.value)") | join(",")')"
  kubectl -n "$NS" get pods -l "$sel" -o json | jq -r '[.items[] | select(.metadata.deletionTimestamp == null) | .status.containerStatuses[0].imageID] | unique | join(",")'
}
# chart_sum — the digest of the packaged chart and every chart the release's
# revisions ran, one line.
chart_sum() { echo "sha256:$(sha256sum "$IDP_CHART" | cut -d' ' -f1) $(helm history "$IDP_RELEASE" -n "$NS" -o json | jq -r '[.[].chart] | unique | join(",")')"; }
detected_json() { kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null; }
# inferred — pacto fleet offerings --inferred over the registry and what the
# operator detected, as JSON.
inferred() { reg "$PACTO" fleet offerings --inferred --discover "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --local "" --output-format json 2>/dev/null; }
inferred_has() { inferred | jq -e --arg o "$1" 'any(.offerings[]; .inferredOffering.offering == $o)' >/dev/null 2>&1; }
declared_label() { offerings | jq -r --arg o "$1" '[.offerings[] | select(.label == $o and .declaration != "inferred") | .publishers[]?] | join(",")'; }
declared_has() { [ -n "$(offerings | jq -r --arg o "$1" '.offerings[] | select(.label == $o and .declaration != "inferred") | .label')" ]; }
# index_tags REPO — the organization index tags whose entry names REPO.
index_tags() {
  local t m dg
  for t in $(repo_tags acme/pacto-index | jq -r '.[]'); do
    m="$(curl -fsS -H 'Accept: application/vnd.oci.image.manifest.v1+json' "http://$LREG/v2/acme/pacto-index/manifests/$t")" || continue
    for dg in $(jq -r '.layers[]?.digest' <<<"$m"); do
      if grep -q "/$1@" <<<"$(curl -fsS "http://$LREG/v2/acme/pacto-index/blobs/$dg")"; then echo "$t"; fi
    done
  done
}
# drop REPO — delete every tag of REPO and the organization index entries
# that name it, as the organization removes a block from its registry.
drop() {
  local t
  for t in $(repo_tags "$1" | jq -r '.[]'); do oras manifest delete --plain-http --force "$LREG/$1:$t" >/dev/null; done
  for t in $(index_tags "$1"); do oras manifest delete --plain-http --force "$LREG/acme/pacto-index:$t" >/dev/null; done
  [ "$(repo_tags "$1")" = '[]' ] && [ -z "$(index_tags "$1")" ] || fail "deleting $1 left tags $(repo_tags "$1") or index entries $(index_tags "$1")"
}
# configuration_of NAME — the Configuration installing the package NAME, pinned by tag or by digest.
configuration_of() { kubectl get configurations.pkg.crossplane.io -o json | jq -r --arg n "$1" '.items[] | select(.spec.package | test("/crossplane/" + $n + "[:@]")) | .metadata.name'; }
xrd_gone() { ! kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/$1" >/dev/null 2>&1; }
# xr_reason KIND NAME REASON — the XR reads Composed False with REASON and Ready False.
xr_reason() {
  kubectl -n "$APP_NS" get "$1" "$2" -o json 2>/dev/null | jq -e --arg r "$3" \
    'any(.status.conditions[]?; .type == "Composed" and .status == "False" and .reason == $r) and any(.status.conditions[]?; .type == "Ready" and .status == "False")' >/dev/null
}
# contract DIR NAME CONFIGURATIONS — a contract of NAME 0.1.0 owned by
# $APP_NS with the configurations lines CONFIGURATIONS and a staging
# environment, in DIR/NAME.
contract() {
  mkdir -p "$1/$2/environments"
  printf '{}\n' > "$1/$2/environments/staging.yaml"
  cat > "$1/$2/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: $2
  version: 0.1.0
  owner: {team: $APP_NS}
workload: service
configurations:
$3
environments:
  - name: staging
    file: environments/staging.yaml
YAML
}

section "STEP 1 (install): one helm install with profile idp from one packaged chart"
TIMING_PHASE=install
IDP_CHART="$(package_chart "$PACTO_CHART")"
idp_starter_install

section "STEP 1b (platform_ready): Crossplane, Flux, Envoy Gateway and cert-manager"
TIMING_PHASE=platform_ready
idp_starter_platform
IMAGES_AT_START="$(op_images)"
CHART_AT_START="$(chart_sum)"
[ -n "$IMAGES_AT_START" ] || fail "the operator runs no pod with an image ID"
pass "the operator runs $IMAGES_AT_START from the chart $CHART_AT_START"

section "STEP 2 (no_pack): IDP mode with no catalog"
TIMING_PHASE=no_pack
mkdir -p "$WORK/inventory"
cat > "$WORK/inventory/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: inventory
  version: 0.1.0
  owner: {team: $APP_NS}
workload: service
YAML
reg "$PACTO" push "oci://$REG_HOST/acme/inventory:0.1.0" -p "$WORK/inventory" >/dev/null 2>&1 || fail "pushing the service inventory failed"
blocks="$(reg "$PACTO" block list --registry "$REG_HOST/acme" --kind offering -o json 2>&1)" || fail "pacto block list failed: $blocks"
jq -e '.blocks == [] and (.partial // "") == ""' <<<"$blocks" >/dev/null || fail "pacto block list --kind offering is not empty and complete with no catalog: $blocks"
# A fleet with no service and no target reads completeness "empty" (no source
# produced a record), never "partial": nothing was missed.
no_offerings() { offerings | jq -e '.count == 0 and (.completeness == "complete" or .completeness == "empty") and (.limitations // [] | length == 0)' >/dev/null; }
eventually 30 no_offerings || fail "pacto fleet offerings is not empty and complete with no catalog: $(offerings | jq -c '{count, completeness, limitations}')"
pass "with no catalog pacto block list --kind offering and pacto fleet offerings are empty and complete"
kubectl apply -f "$FIX/redis-cache/composition.yaml" >/dev/null || fail "the redis-small Composition was refused"
eventually 60 kubectl apply -f "$FIX/redis-cache/xrd.yaml" >/dev/null || fail "the redis-cache XRD was refused"
eventually 180 inferred_has redis-cache || fail "the redis-cache XRD never became an inferred offering: $(inferred | jq -c '[.offerings[] | .inferredOffering] , .limitations')"
pass "the user-authored XRD rediscaches.cache.acme.io is the inferred offering redis-cache: $(inferred | jq -r '.offerings[] | select(.inferredOffering.offering == "redis-cache") | .from')"
helm get values "$IDP_RELEASE" -n "$NS" -o yaml > "$WORK/release-values.yaml"
if out="$(helm template "$IDP_RELEASE" "$IDP_CHART" -n "$NS" -f "$WORK/release-values.yaml" --set profile=default 2>&1)"; then
  fail "the idp values rendered under profile default"
fi
grep -q 'needs profile idp' <<<"$out" || fail "the idp values under profile default were not refused for the profile: $out"
awk '/^idp:/ { skip = 1; next } /^[^ ]/ { skip = 0 } !skip' "$WORK/release-values.yaml" > "$WORK/default-values.yaml"
rendered="$(helm install pacto-default-check "$IDP_CHART" -n "$NS" -f "$WORK/default-values.yaml" --set profile=default --dry-run=client 2>&1)" \
  || fail "the chart did not render under profile default: $rendered"
if grep -q 'Source: pacto-operator/templates/idp/' <<<"$rendered" || grep -Eq -- '- --(idp|allowed)-' <<<"$rendered" || grep -q 'offering catalog' <<<"$rendered"; then
  fail "profile default renders an idp object, an idp flag or the catalog line: $(grep -E 'templates/idp/|--(idp|allowed)-|offering catalog' <<<"$rendered")"
fi
pass "under profile default the chart refuses the idp values and, without them, renders no idp object and names no catalog"

section "STEP 3 (extend): the catalog, the organization's own offerings and a consumer"
TIMING_PHASE=extend
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e '(.items | length) == 15 and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
eventually 60 declared_has postgresql || fail "the copied postgresql is not listed: $(offerings | jq -c '[.offerings[] | {label, declaration}]')"
UPSTREAM_LABEL="$(declared_label postgresql)"
[ -n "$UPSTREAM_LABEL" ] || fail "the copied postgresql is listed with no publisher: $(offerings | jq -c '[.offerings[] | {label, publishers}]')"
pass "the catalog is copied and its eight Configurations are Healthy; the copies read publisher $UPSTREAM_LABEL"
cp -R "$FIX/ledger-db" "$WORK/ledger-open"
jq '.additionalProperties = true' "$FIX/ledger-db/configuration/provisioning.schema.json" > "$WORK/ledger-open/configuration/provisioning.schema.json"
check_refuses "$WORK/ledger-open" OfferingSchemaOpen
cp -R "$FIX/ledger-db" "$WORK/ledger-range"
jq '.properties.retentionDays.default = 7' "$FIX/ledger-db/configuration/provisioning.schema.json" > "$WORK/ledger-range/configuration/provisioning.schema.json"
check_refuses "$WORK/ledger-range" DefaultOutOfRange
reg "$PACTO" validate "$FIX/ledger-db" >/dev/null || fail "pacto validate refused the closed ledger-db offering: $(reg "$PACTO" validate "$FIX/ledger-db" 2>&1)"
reg "$PACTO" push "oci://$REG_HOST/acme/offerings/ledger-db:1.0.0" -p "$FIX/ledger-db" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
  || fail "pushing ledger-db signed with the organization's key failed"
pass "pacto validate refuses an open ledger-db schema and a default outside its range, passes the closed one, and ledger-db is pushed signed with the organization's key"
# The organization's private Sigstore runs for the rest of the scenario,
# beside the identity provider carol logs in to: its Fulcio gives a person's
# certificate only for her verified login. The installation trusts its root
# and lists the provider as an issuer whose people may sign, as an
# organization with its own Sigstore configures it.
PERSON=carol@example.com
PERSON_PW="$(openssl rand -hex 12)"
"$SIGN_BIN" -serve "$WORK/sigstore.env" -root "$KEYS/trusted_root.json" -person "$PERSON:$PERSON_PW" >"$WORK/sigstore.log" 2>&1 &
SIGSTORE_PID=$!
eventually 20 test -s "$WORK/sigstore.env" || fail "the private Sigstore did not start: $(cat "$WORK/sigstore.log")"
# shellcheck source=/dev/null
. "$WORK/sigstore.env"
jq -n --arg iss "$OIDC_ISSUER" --arg fulcio "$FULCIO_URL" --arg tsa "$TSA_URL" --rawfile root "$KEYS/trusted_root.json" \
  '{delivery: {publishers: {trustedRoot: $root}, identities: {signers: [{issuer: $iss, clientID: "sigstore", subjects: "carol@example\\.com",
    fulcioURL: $fulcio, timestampURL: $tsa, trustedRoot: $root}]}},
    declare: {defaultApprovers: {bootstrap: [{name: "carol", issuer: $iss, subject: "^carol@example\\.com$"}]}}}' >"$WORK/sigstore-values.yaml"
helm upgrade "$IDP_RELEASE" "$IDP_CHART" -n "$NS" --reuse-values -f "$WORK/sigstore-values.yaml" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with the organization's trusted root and signer did not roll out"
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter is not Ready after the upgrade"
# The upgrade restarts the readers, so the inferred offering is read again.
inferred_from() {
  FROM="$(inferred | jq -r '.offerings[] | select(.inferredOffering.offering == "redis-cache") | .from' | head -1)"
  FROM="${FROM#oci://}"
  [ -n "$FROM" ]
}
eventually 40 inferred_from || fail "the inferred redis-cache names no reference to accept it from: $(inferred | jq -c '[.offerings[] | {label, from}], .limitations')"
# Setting the first owner of redis-cache takes a default approver under a
# verified owner policy (docs/owner-setting.md). The chart's declare block
# names carol one, the operator publishes it in its signed target snapshot
# beside the registry, and the CLI verifies that snapshot with a trust config
# holding the installation key the detected ConfigMap advertises, scoped to
# this cluster.
UID_K="$(kubectl get namespace kube-system -o jsonpath='{.metadata.uid}')"
snapshot_key() { SNAP_KEY="$(detected_json | jq -r '.installation.snapshotKey // empty')"; [ -n "$SNAP_KEY" ]; }
eventually 30 snapshot_key || fail "the detected ConfigMap advertises no installation.snapshotKey: $(detected_json | jq -c .installation)"
{
  echo "keys:"
  echo "  - name: installation-${UID_K:0:8}"
  echo "    publicKey: |"
  echo "      -----BEGIN PUBLIC KEY-----"
  fold -w 64 <<<"$SNAP_KEY" | sed 's/^/      /'
  echo "      -----END PUBLIC KEY-----"
  echo "    streams: [\"$UID_K/pacto-targets/snapshot\"]"
} >"$WORK/targets-trust.yaml"
LOGIN=(--oidc-issuer-url "$OIDC_ISSUER" --fulcio-url "$FULCIO_URL" --timestamp-url "$TSA_URL" --rekor-url= --trusted-root "$KEYS/trusted_root.json"
  --delivery-trust "$WORK/targets-trust.yaml")
DECL=(block plan offering/redis-cache --start "inferred:$FROM" --registry "$REG_HOST/acme/offerings" --version 1.0.0 --owner team-platform --detected "k8s:$NS/$DETECTED" "${LOGIN[@]}")
# The plan reads the owner policy once the operator published a snapshot
# carrying it after the upgrade.
policy_read() {
  plan="$(reg "$PACTO" "${DECL[@]}" -o json 2>/dev/null)" && ! jq -e '[.notes[]?] | any(contains("verified owner policy"))' <<<"$plan" >/dev/null
}
eventually 40 policy_read || fail "pacto block plan offering/redis-cache read no verified owner policy from the target snapshots: $plan"
INTENT="$(jq -r '.intentDigest // empty' <<<"$plan")"
if [[ "$INTENT" != sha256:* ]] || ! jq -e '.declarations | contains("offering: redis-cache")' <<<"$plan" >/dev/null; then
  fail "the acceptance plan does not declare offering redis-cache with an intent digest: $plan"
fi
[ "$(repo_tags acme/offerings/redis-cache)" = '[]' ] || fail "planning the acceptance wrote acme/offerings/redis-cache"
# carol publishes the plan she reviewed: the command logs her in itself, a
# fresh login she answers with her password, and signs as her.
reg "$PACTO" block publish "${DECL[@]:2}" --intent "$INTENT" -o json >"$WORK/publish.out" 2>"$WORK/publish.err" &
PUB_PID=$!
login_url=""
asked() { login_url="$(grep -m1 -o "$OIDC_ISSUER/auth?[^ ]*" "$WORK/publish.err" || true)"; [ -n "$login_url" ]; }
eventually 40 asked || fail "pacto block publish did not ask carol to log in: $(cat "$WORK/publish.out" "$WORK/publish.err")"
{ grep -q "prompt=login" <<<"$login_url" && grep -q "max_age=0" <<<"$login_url"; } || fail "the publish's login is not forced: $login_url"
curl -fsS --noproxy '*' -L -u "$PERSON:$PERSON_PW" -o /dev/null "$login_url" || fail "carol could not log in for the publish"
wait "$PUB_PID" || fail "pacto block publish offering/redis-cache --intent $INTENT as carol failed: $(cat "$WORK/publish.out" "$WORK/publish.err")"
tags="$(repo_tags acme/offerings/redis-cache)"
jq -e 'index("1.0.0") and all(.[]; startswith("draft-") | not)' <<<"$tags" >/dev/null || fail "carol's publish did not write redis-cache 1.0.0 as a version: $tags"
reg "$PACTO" pull "oci://$REG_HOST/acme/offerings/redis-cache:1.0.0" -o "$WORK/redis-cache" >/dev/null 2>&1 || fail "pulling redis-cache 1.0.0 failed"
record="$(cat "$WORK/redis-cache/pacto.inferred.yaml" 2>/dev/null || true)"
{ grep -q "state: declared" <<<"$record" && grep -q "$PERSON" <<<"$record"; } || fail "redis-cache 1.0.0 is not declared by carol: $record"
pass "redis-cache: planned with intent $INTENT and declared 1.0.0 by carol after her own login, signed as her"
# ref NAME — the copied offering NAME, pinned by digest (idp-catalog-lib.sh);
# own REPO VERSION — an offering under acme/offerings, pinned by digest.
own() { echo "oci://$REG_HOST/acme/offerings/$1:$2@$(digest_at "acme/offerings/$1" "$2")"; }
contract "$WORK/orders-0.1.0" orders "  - {name: cache, ref: \"$(own redis-cache 1.0.0)\", configuration: provisioning, required: true, values: {class: redis-small, maxMemoryMi: 128}}"
contract "$WORK/invoices-0.1.0" invoices "  - {name: route, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {class: gateway, host: $HOST, visibility: public, tls: {certificate: tls}, auth: {policy: login}}}
  - {name: tls, ref: \"$(ref certificate)\", configuration: provisioning, required: true, values: {class: issued, host: $HOST, issuer: e2e-ca}}
  - {name: login, ref: \"$(ref oidc-auth)\", configuration: provisioning, required: true, values: {class: oidc, identityProvider: dex, route: route}}"
for svc in orders invoices; do
  printf -v "C_${svc}_0_1_0" '%s' "oci://$REG_HOST/acme/$svc@$(bundle "$WORK/$svc-0.1.0/$svc" "$svc:0.1.0")"
  printf -v "D_${svc}_0_1_0" '%s' "$(artifact "$svc" 0.1.0 "$(c "$svc" 0.1.0)")"
done
"$SIGN_BIN" -root "$KEYS/trusted_root.json" -fulcio "$FULCIO_URL" -tsa "$TSA_URL" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" \
  "acme/offerings/redis-cache@$(digest_at acme/offerings/redis-cache 1.0.0)" "acme/apps/orders@$(d orders 0.1.0)" "acme/apps/invoices@$(d invoices 0.1.0)" \
  || fail "signing redis-cache and the deploy artifacts as $CI_SUBJECT failed"
both_listed() {
  [[ ",$(declared_label redis-cache)," == *",acme,"* ]] && [ -n "$(declared_label ledger-db)" ] \
    && [ "$(declared_label ledger-db)" != "$UPSTREAM_LABEL" ] && declared_has postgresql
}
eventually 60 both_listed || fail "redis-cache and ledger-db are not listed beside the starter offerings with the organization as publisher: $(offerings | jq -c '[.offerings[] | {label, declaration, publishers}]')"
ORG_KEY_LABEL="$(declared_label ledger-db)"
redis_consumable() { offerings --consumable | jq -e 'any(.offerings[]; .label == "redis-cache")' >/dev/null; }
eventually 60 redis_consumable || fail "the redis-cache the organization signed is not consumable: $(offerings --consumable | jq -c '{offerings: [.offerings[].label], limitations}')"
pass "redis-cache (publisher acme) and ledger-db (publisher $ORG_KEY_LABEL) are listed beside the starter offerings; redis-cache is consumable"
approver carol
flux orders
deliver orders 0.1.0
P_ORDERS="$(provisioned orders 0.1.0)"
cache_ready() { kubectl -n "$APP_NS" get rediscaches.cache.acme.io orders-cache-staging -o json 2>/dev/null | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null; }
eventually 200 cache_ready || fail "the RedisCache orders-cache-staging never read Ready: $(kubectl -n "$APP_NS" get rediscaches.cache.acme.io orders-cache-staging -o jsonpath='{.status}' 2>&1)"
pass "$P_ORDERS provisioned orders-cache-staging from the user-authored redis-cache offering: Ready"

section "STEP 4 (replace): the organization's own postgresql replaces the copy"
TIMING_PHASE=replace
cfg="$(configuration_of postgresql)"
[ -n "$cfg" ] || fail "no Configuration installs the copied postgresql package"
kubectl delete configurations.pkg.crossplane.io "$cfg" --wait=false >/dev/null
drop acme/postgresql
eventually 120 xrd_gone "postgresqls.$GROUP" || fail "the copied postgresql XRD outlived its Configuration"
reg "$PACTO" push "oci://$REG_HOST/acme/postgresql:2.0.0" -p "$FIX/own-postgresql" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
  || fail "pushing the organization's own postgresql failed"
kubectl apply -f "$FIX/own-postgresql/xrd.yaml" >/dev/null || fail "the organization's postgresql XRD was refused"
own_pg() { [ "$(declared_label postgresql)" = "$ORG_KEY_LABEL" ]; }
eventually 60 own_pg || fail "postgresql is not listed with the organization's publisher $ORG_KEY_LABEL: $(declared_label postgresql)"
pass "the copied postgresql is gone and the organization's own postgresql 2.0.0 is listed with publisher $ORG_KEY_LABEL"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
rows="$(jq -r .declarations "$WORK/catalog-plan.json" | awk '/^---$/ { exit } { print }')"
! grep -Eq 'action: (copy|rewrite)' <<<"$rows" || fail "the second catalog copy wrote a row: $rows"
grep -q 'exists (yours)' <<<"$rows" || fail "the second catalog copy did not keep the organization's postgresql as its own: $rows"
[ "$(repo_tags acme/postgresql)" = '["2.0.0"]' ] || fail "the second catalog copy changed acme/postgresql: $(repo_tags acme/postgresql)"
own_pg || fail "after the second copy postgresql reads publisher $(declared_label postgresql)"
pass "a second catalog copy keeps every row; postgresql exists (yours) and stays 2.0.0"

section "STEP 5 (remove): queue leaves the catalog"
TIMING_PHASE=remove
cfg="$(configuration_of queue)"
[ -n "$cfg" ] || fail "no Configuration installs the copied queue package"
kubectl delete configurations.pkg.crossplane.io "$cfg" --wait=false >/dev/null
drop acme/queue
drop acme/crossplane/queue
eventually 120 xrd_gone "queues.$GROUP" || fail "the queue XRD outlived its Configuration"
queue_gone() { ! declared_has queue && ! inferred_has queue; }
# Each round reads the registry twice (seconds each): 180 rounds outlived the
# job's 50 minutes and said nothing, so a stuck listing fails here, naming
# which list still holds queue.
eventually 40 queue_gone || fail "queue is still listed: declared $(declared_has queue && echo yes || echo no), inferred $(inferred_has queue && echo yes || echo no): $(inferred | jq -c '[.offerings[] | select(.inferredOffering.offering == "queue") | {label, from, declaration}]' 2>/dev/null)"
pass "queue left the declared and the inferred offerings"

section "STEP 6 (swap): invoices on Envoy Gateway, then on NGINX Gateway Fabric with the same contract"
TIMING_PHASE=swap
flux invoices
deliver invoices 0.1.0
P_INV="$(provisioned invoices 0.1.0)"
for kx in tlscertificates:tls oidcauths:login routes:route; do
  eventually 200 xr_ready "${kx%%:*}" "invoices-${kx#*:}-staging" \
    || fail "the ${kx%%:*} XR invoices-${kx#*:}-staging never read Ready: $(xr "${kx%%:*}" "invoices-${kx#*:}-staging" | jq -c .status)"
done
PUBLIC_SVC="$(kubectl -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto -o jsonpath='{.items[0].metadata.name}')"
[ -n "$PUBLIC_SVC" ] || fail "Envoy Gateway runs no proxy Service for the GatewayClass pacto"
PUB_PF_PID="$(pf_tcp "$GWNS" "svc/$PUBLIC_SVC" "$LOCAL_PUBLIC_PORT" 443)"
# https_via PORT — the status and redirect of GET https://$HOST/ through the
# proxy forwarded to PORT, trusting only the run's certificate authority.
https_via() {
  curl -sS -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 --cacert "$KEYS/e2e-ca.crt" \
    --connect-to "$HOST:443:127.0.0.1:$1" "https://$HOST/" 2>/dev/null || true
}
to_dex() { [[ "$(https_via "$LOCAL_PUBLIC_PORT")" == "302 $DEX_ISSUER/"* ]]; }
eventually 100 to_dex || fail "an unauthenticated GET https://$HOST/ on Envoy Gateway was not sent to Dex: $(https_via "$LOCAL_PUBLIC_PORT")"
kill "$PUB_PF_PID" 2>/dev/null || true
cp -R "$WORK/invoices-0.1.0/invoices" "$WORK/invoices-before-swap"
pass "$P_INV: invoices serves https://$HOST/ on Envoy Gateway and sends a visitor to Dex"
helm upgrade "$IDP_RELEASE" "$IDP_CHART" -n "$NS" --reuse-values --set idp.gateway.install=false --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with idp.gateway.install=false did not roll out"
envoy_gone() { ! kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io pacto-operator-envoy-gateway >/dev/null 2>&1 && ! kubectl -n "$GWNS" get deploy envoy-gateway >/dev/null 2>&1; }
eventually 200 envoy_gone || fail "Envoy Gateway outlived idp.gateway.install=false: $(kubectl -n "$GWNS" get deploy 2>&1)"
# Flux keeps the CRDs it installed: the platform team moving off Envoy Gateway
# deletes them and the GatewayClasses, whose controller name never changes.
# Envoy Gateway is gone, so nothing clears the finalizers it left (the
# GatewayClasses keep one while a Gateway names them): the team clears them,
# or each delete waits for good.
unfinalize() { kubectl patch "$@" --type=merge -p '{"metadata":{"finalizers":null}}' >/dev/null 2>&1 || true; }
for crd in $(kubectl get crd -o name | grep '\.gateway\.envoyproxy\.io$' || true); do
  while read -r ns name; do [ -n "$name" ] && unfinalize "${crd#*/}" "$name" -n "$ns"; done \
    < <(kubectl get "${crd#*/}" -A -o jsonpath='{range .items[*]}{.metadata.namespace}{" "}{.metadata.name}{"\n"}{end}' 2>/dev/null)
  kubectl delete "$crd" --wait=true --timeout=120s >/dev/null || fail "deleting $crd did not finish"
done
kubectl delete gatewayclasses.gateway.networking.k8s.io pacto pacto-internal --wait=false >/dev/null
for gc in pacto pacto-internal; do unfinalize gatewayclasses.gateway.networking.k8s.io "$gc"; done
gc_gone() { ! grep -Eq '/(pacto|pacto-internal)$' <<<"$(kubectl get gatewayclasses.gateway.networking.k8s.io -o name 2>/dev/null)"; }
eventually 40 gc_gone || fail "the Envoy Gateway GatewayClasses outlived their delete: $(kubectl get gatewayclasses.gateway.networking.k8s.io -o name 2>&1)"
NGF_DIR="$(mktemp -d)"
pulled="$(helm pull "$NGF_CHART" --version "$NGF_VERSION" -d "$NGF_DIR" 2>&1)" || fail "helm pull $NGF_CHART $NGF_VERSION failed: $pulled"
grep -q "Digest: $NGF_DIGEST" <<<"$pulled" || fail "$NGF_CHART $NGF_VERSION is not the pinned $NGF_DIGEST: $pulled"
NGF_TGZ="$(ls "$NGF_DIR"/*.tgz)"
helm install ngf-pacto "$NGF_TGZ" -n nginx-gateway --create-namespace \
  --set nginxGateway.gatewayClassName=pacto --wait --timeout 300s >/dev/null || fail "NGINX Gateway Fabric for pacto did not roll out"
helm install ngf-pacto-internal "$NGF_TGZ" -n nginx-gateway-internal --create-namespace \
  --set nginxGateway.gatewayClassName=pacto-internal --set nginxGateway.gatewayControllerName=gateway.nginx.org/pacto-internal \
  --set nginx.service.type=ClusterIP --wait --timeout 300s >/dev/null || fail "NGINX Gateway Fabric for pacto-internal did not roll out"
for gc in pacto pacto-internal; do
  eventually 120 gc_accepted "$gc" || fail "NGINX Gateway Fabric never accepted the GatewayClass $gc"
  [[ "$(kubectl get gatewayclasses.gateway.networking.k8s.io "$gc" -o jsonpath='{.spec.controllerName}')" == gateway.nginx.org/* ]] \
    || fail "the GatewayClass $gc is not NGINX Gateway Fabric's"
done
pass "NGINX Gateway Fabric $NGF_VERSION ($NGF_DIGEST) runs the GatewayClasses pacto and pacto-internal"
for kx in tlscertificates:tls routes:route; do
  eventually 200 xr_ready "${kx%%:*}" "invoices-${kx#*:}-staging" \
    || fail "the ${kx%%:*} XR invoices-${kx#*:}-staging never read Ready on NGINX Gateway Fabric: $(xr "${kx%%:*}" "invoices-${kx#*:}-staging" | jq -c .status)"
done
eventually 120 xr_reason "oidcauths.$GROUP" invoices-login-staging SecurityPolicyNotServed \
  || fail "oidc-auth does not read Ready False with SecurityPolicyNotServed: $(xr oidcauths invoices-login-staging | jq -c .status)"
ngf_svc() { kubectl -n "$APP_NS" get svc -l gateway.networking.k8s.io/gateway-name=invoices-route-staging -o jsonpath='{.items[0].metadata.name}' 2>/dev/null; }
has_ngf_svc() { [ -n "$(ngf_svc)" ]; }
eventually 60 has_ngf_svc \
  || fail "NGINX Gateway Fabric runs no data plane Service for the Gateway invoices-route-staging"
NGF_PF_PID="$(pf_tcp "$APP_NS" "svc/$(ngf_svc)" "$LOCAL_NGF_PORT" 443)"
served() { local s; s="$(https_via "$LOCAL_NGF_PORT")"; [ -n "$s" ] && [ "${s%% *}" != 000 ]; }
eventually 100 served || fail "https://$HOST/ is not served with the run's CA on NGINX Gateway Fabric: $(https_via "$LOCAL_NGF_PORT")"
pass "on NGINX Gateway Fabric https://$HOST/ answers $(https_via "$LOCAL_NGF_PORT" | cut -c1-60) with the e2e CA's certificate; oidc-auth reads SecurityPolicyNotServed"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
# invoices' own revision too: a provisioning report names it, and the fleet
# drops a report whose revision it never read.
REFS=(--oci "$(c invoices 0.1.0)")
for e in http-route certificate oidc-auth; do REFS+=(--oci "$(ref "$e")"); done
fleet() { (cd "$WORK" && reg "$PACTO" fleet "$@" --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" "${REFS[@]}" 2>&1); }
login_attention() {
  fleet attention --service invoices --output-format json | jq -e '[.. | objects | select((.code? // "") | startswith("PROVISIONING_"))] | any(tostring | test("login|SecurityPolicy"))' >/dev/null 2>&1
}
eventually 120 login_attention || fail "no PROVISIONING_ attention item names invoices' login: $(fleet attention --service invoices)"
diff -r "$WORK/invoices-before-swap" "$WORK/invoices-0.1.0/invoices" || fail "the invoices contract changed across the gateway swap"
runs "$APP_NS" invoices-staging "$(d invoices 0.1.0)" || fail "invoices-staging moved off 0.1.0 across the swap: $(pointer "$APP_NS" invoices-staging)"
pass "the same invoices contract runs on NGINX Gateway Fabric; $(fleet attention --service invoices --output-format json | jq -r '[.. | objects | select((.code? // "") | startswith("PROVISIONING_")) | "\(.code): \(.summary // .message // "")"][0]')"

section "STEP 7 (digests): the operator image and the chart never changed"
TIMING_PHASE=digests
IMAGES_AT_END="$(op_images)"
CHART_AT_END="$(chart_sum)"
[ "$IMAGES_AT_END" = "$IMAGES_AT_START" ] || fail "the operator image changed: $IMAGES_AT_START -> $IMAGES_AT_END"
[ "$CHART_AT_END" = "$CHART_AT_START" ] || fail "the chart changed: $CHART_AT_START -> $CHART_AT_END"
pass "digests: operator image $IMAGES_AT_END and chart $CHART_AT_END unchanged"

kill "$REG_PF_PID" "$EV_PF_PID" "$NGF_PF_PID" "$SIGSTORE_PID" 2>/dev/null || true
echo
echo "IDP STARTER EXTEND PASS"
