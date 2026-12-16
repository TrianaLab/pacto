#!/usr/bin/env bash
# Kind acceptance for platform mode with the starter catalog (#609): from an empty
# cluster, one helm install with profile platform and one catalog copy give a
# service created from a golden path a Ready PostgreSQL in staging and an
# HTTPS route with a certificate and an OIDC login in front, and every refusal
# leaves the cluster as it was.
#
# One install: release pacto-operator in pacto-operator-system (the
# coordinates the reference compositions read the installation's lists from),
# profile platform with its Flux, Crossplane, Envoy Gateway and cert-manager, the
# chart's Dex (an https issuer served with a certificate from the run's own
# certificate authority), the allowed lists (domain apps.e2e.test, issuer
# e2e-ca, identity provider dex for team-a) and the Crossplane adapter. The
# in-cluster zot registry (native Referrers) is named by its ClusterIP, so
# Crossplane pulls the copied Configuration packages over plain HTTP. MetalLB
# gives the public Gateway an address and CloudNativePG runs the databases.
#
# The catalog is built from catalog/starter with cmd/gencatalogpack and pushed
# to <registry>/upstream signed with an upstream test key, as a publisher
# would: the canonical interfaces, the adapters that implement them with
# their conformance proofs and packages and one offering per interface
# that binds its default adapter. The installation trusts the upstream key
# for interfaces and adapters and as their attester (blocks.publishers);
# the awsRds adapter's package, which installs a cloud provider, is left
# out (IDP_SKIP_PACKAGES). pacto block plan --start catalog: plans the copy into <registry>/acme
# and pacto block publish copies exactly that plan, signing what it rewrites
# with the organization's key; a golden path that references only canonical
# interfaces is copied with its publisher's signature. The organization accepts the
# copied offerings by signing them in its own CI (keylesssign, a private
# Sigstore) under the publisher rule delivery.publishers.registry derives.
#
# It proves against the cluster, in this order:
#   1. install: one helm install, no CRD step;
#   2. platform_ready: Crossplane, Flux, Envoy Gateway and cert-manager Ready,
#      both HelmReleases run as pacto-operator-idp-installer, GatewayClasses
#      pacto, pacto-internal and pacto-models Accepted;
#   3. catalog_copy: the plan writes nothing, the same pack tagged <v+1> is
#      refused, the publish copies every row, the Configurations are Healthy;
#   4. offerings_accepted: every starter offering is listed with its
#      publisher, none is consumable until the organization signs it, then
#      they are;
#   5. create: invoices from http-postgres with postgresql small, an
#      http-route, a certificate and an oidc-auth, holding the golden path's
#      readiness section;
#   6. provisioned: staging provisions the five resources, each Ready,
#      reported by the provider adapter and composed by the Composition of
#      the interface adapter its offering binds (postgresql through
#      cloudnativepg); HTTPS with the run's CA and an unauthenticated
#      request sent (302) to Dex; the certificate's expiry is shown; a
#      restore of the database over its namespace asks a person and one
#      into another namespace is refused;
#   6b. exposure: an internal route answers on the pacto-internal proxy only,
#      a second service claiming the same host is refused HostNotAllowed, raw
#      XRs written outside a block are refused WrittenOutsideBlock and compose
#      nothing;
#   7. refusals: each code with its next step on the CLI's JSON, the cluster
#      unchanged after each;
#   8. expiry: invoices asks for a certificate valid ten days
#      (durationDays), so it expires within the 14-day window and raises
#      PROVISIONING_EXPIRING;
#   9. sandbox: pacto block test --sandbox proposes a postgresql sandbox on
#      the staging Stage, the adapter creates it labelled with its expiry and
#      deletes it once that has passed;
#  10. upgrade_origin: http-postgres's next minor, signed with the organization's
#      template key, changes a line invoices edited by hand, and pacto block
#      plan --upgrade-origin lists it as OriginUpgradeConflict.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-idp-starter}"
LOCAL_REG_PORT=5631
LOCAL_EV_PORT=5632
LOCAL_PUBLIC_PORT=5633
LOCAL_INTERNAL_PORT=5634
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
INTERNAL_HOST="invoices-int.$DOMAIN"
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "STEP 1 (install): the cluster, its images and one helm install with profile platform"
TIMING_PHASE=install
idp_starter_install

section "STEP 2 (platform_ready): Crossplane, Flux, Envoy Gateway and cert-manager"
TIMING_PHASE=platform_ready
idp_starter_platform

section "STEP 3 (catalog_copy): build and push the pack upstream, plan the copy, publish it"
TIMING_PHASE=catalog_copy
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
pass "gencatalogpack pushed $PACK and its entries, signed with the upstream key"
PLAN="$WORK/catalog-plan.json"
idp_catalog_plan "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$PLAN" || fail "pacto block plan --start catalog:oci://$PACK did not plan: $(cat "$PLAN")"
ROWS="$(jq -r .declarations "$PLAN" | awk '/^---$/ { exit } { print }' | grep -c '^  - name: ' || true)"
jq -e '(.intentDigest | startswith("sha256:")) and (.declarations | contains("action: copy")) and (.declarations | contains("kind: Configuration"))' "$PLAN" >/dev/null \
  || fail "the catalog plan names no copy, no Configuration or no intent digest: $(cat "$PLAN")"
if [ "$(repo_tags acme/postgresql)" != '[]' ] || [ "$(repo_tags acme/http-postgres)" != '[]' ]; then
  fail "planning the catalog copy wrote to $REG_HOST/acme"
fi
pass "the plan copies $ROWS entries with intent $(jq -r .intentDigest "$PLAN") and wrote nothing"
NEXT_VERSION="1.0.1"
oras tag --plain-http "$LREG/upstream/starter-catalog:$PACK_VERSION" "$NEXT_VERSION" >/dev/null || fail "tagging the pack $NEXT_VERSION failed"
if idp_catalog_plan "$REG_HOST/upstream/starter-catalog:$NEXT_VERSION" "$REG_HOST/acme" "$KEYS/upstream.pub" "$WORK/mismatch.json"; then
  fail "the pack tagged $NEXT_VERSION was planned: $(cat "$WORK/mismatch.json")"
fi
jq -e --arg v "$PACK_VERSION" '.exit.refusal.code == "ArgumentInvalid" and (.exit.refusal.message | contains("it is version " + $v))' "$WORK/mismatch.json" >/dev/null \
  || fail "the pack tagged $NEXT_VERSION was not refused for its version: $(cat "$WORK/mismatch.json")"
pass "the same pack tagged $NEXT_VERSION is refused: $(jq -r .exit.refusal.message "$WORK/mismatch.json")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
OFFERINGS=(postgresql bucket queue http-route certificate oidc-auth dns-record vcluster secrets-store agent-sandbox cache observability backup model pacto)
# Every entry lands at its own version: the interfaces, the adapters and
# their packages, the offerings, the golden paths and the interface packages.
while read -r repo v; do
  [ "$(repo_tags "acme/$repo")" = "[\"$v\"]" ] || fail "the copy left acme/$repo with tags $(repo_tags "acme/$repo"), want [\"$v\"]"
done < <(catalog_entries)
pass "pacto block publish copied every row of the plan into $REG_HOST/acme: $(catalog_entries | wc -l | tr -d ' ') entries"
idp_configurations "$PLAN" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed: $(idp_configurations "$PLAN")"
CFGS="$(idp_configuration_count "$PLAN")"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e --argjson n "$CFGS" '(.items | length) == $n and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
for k in postgresqls buckets routes tlscertificates oidcauths; do
  kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$k.$GROUP" --timeout=120s >/dev/null \
    || fail "the XRD $k.$GROUP never read Established"
done
pass "the $CFGS Configurations of the interface and adapter packages are Healthy and the interfaces' XRDs Established"

section "STEP 4 (offerings_accepted): the copied offerings, their publisher and acceptance"
TIMING_PHASE=offerings_accepted
all_listed() {
  offerings | jq -e --argjson want "$(printf '%s\n' "${OFFERINGS[@]}" | jq -R . | jq -sc 'sort')" \
    '([.offerings[] | select(.declaration != "inferred") | .label] | sort) as $got
     | ($want - $got) == [] and all(.offerings[] | select(.declaration != "inferred"); (.publishers | length) > 0 and all(.publishers[]; test("^(claims )?key:")))' >/dev/null
}
# Fifteen offerings: the fleet reads each copied row before it lists it. A
# key no signature this reader trusts verified reads "claims key:...".
eventually 180 all_listed || fail "pacto fleet offerings does not list every starter offering declared with its publisher: $(offerings | jq -c '[.offerings[] | {label, declaration, publishers}]')"
pass "every starter offering is declared, publisher $(offerings | jq -r '[.offerings[] | select(.label == "postgresql") | .publishers[]][0]')"
not_consumable() { offerings --consumable | jq -e '.count == 0 and any(.limitations[]?; .code == "OfferingNotAccepted")' >/dev/null; }
eventually 20 not_consumable || fail "--consumable did not leave the copied offerings out as not accepted: $(offerings --consumable | jq -c '{count, limitations}')"
pass "--consumable lists none of them: $(offerings --consumable | jq -r '[.limitations[]? | select(.code == "OfferingNotAccepted") | .message][0]')"

section "STEP 5 (create): invoices from the golden path, its versions and billing"
TIMING_PHASE=create
PATH_REF="$(ref http-postgres)"
golden_path_trust
cat > "$WORK/invoices-values.yaml" <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17", backupBucket: backups}}
  - {name: backups, ref: "$(ref bucket)", configuration: provisioning, required: true, values: {quotaGi: 10}}
  - {name: route, ref: "$(ref http-route)", configuration: provisioning, required: true, values: {host: $HOST, visibility: public, tls: {certificate: tls}, auth: {policy: login}}}
  - {name: tls, ref: "$(ref certificate)", configuration: provisioning, required: true, values: {host: $HOST, issuer: e2e-ca, durationDays: 10, renewBeforeDays: 2}}
  - {name: login, ref: "$(ref oidc-auth)", configuration: provisioning, required: true, values: {identityProvider: dex, route: route}}
YAML
{ cat "$WORK/invoices-values.yaml"
  echo "  - {name: internal, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {host: $INTERNAL_HOST, visibility: internal}}"
} > "$WORK/invoices-internal-values.yaml"
# billing keeps the golden path's database and backups (its environment
# files set their values) and claims invoices' host on an internal route.
{ head -3 "$WORK/invoices-values.yaml"
  echo "  - {name: route, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {host: $HOST, visibility: internal}}"
} > "$WORK/billing-values.yaml"
INVOICES="$(create invoices 0.1.0 "$WORK/invoices-values.yaml")"
grep -q 'signed by starter-catalog' "$INVOICES/../init.log" || fail "the golden path's signature was not checked with the upstream publisher's key: $(cat "$INVOICES/../init.log")"
claims="$(awk '/^readiness:/ { r = 1 } r && /- category:|- id:/ { n++ } END { print n + 0 }' "$INVOICES/pacto.yaml")"
grep -q '^readiness:' "$INVOICES/pacto.yaml" && [ "$claims" -ge 4 ] || fail "the created contract holds no readiness section with the golden path's checks: $(cat "$INVOICES/pacto.yaml")"
pass "pacto init invoices --from http-postgres wrote a contract signed by starter-catalog with $claims readiness checks"
INTERNAL="$(create invoices 0.2.0 "$WORK/invoices-internal-values.yaml")"
# The gate refusals: each version changes one value the installation's lists
# or the profile refuse (0.3.0 moves the route's host and its certificate's
# together, as HostsDisagree asks of every host a service sets).
create invoices 0.3.0 "$WORK/invoices-internal-values.yaml" --set "configurations[2].values.host=invoices.example.com" --set "configurations[3].values.host=invoices.example.com" >/dev/null
create invoices 0.4.0 "$WORK/invoices-internal-values.yaml" --set "configurations[3].values.issuer=letsencrypt" >/dev/null
create invoices 0.5.0 "$WORK/invoices-internal-values.yaml" --set "configurations[4].values.identityProvider=okta" >/dev/null
PG_VERSION="$(entry_version offering postgresql)"
create invoices 0.6.0 "$WORK/invoices-internal-values.yaml" --set "configurations[0].ref=oci://$REG_HOST/acme/postgresql:$PG_VERSION" >/dev/null
create invoices 0.7.0 "$WORK/invoices-internal-values.yaml" >/dev/null
create billing 0.1.0 "$WORK/billing-values.yaml" >/dev/null
cat > "$WORK/raw-claim.yaml" <<YAML
apiVersion: $GROUP/v1
kind: PostgreSQL
metadata: {name: invoices-raw, namespace: $APP_NS}
spec: {version: "17", crossplane: {compositionRef: {name: postgresql-cloudnativepg-large}}}
YAML
for sv in invoices:0.1.0 invoices:0.2.0 invoices:0.3.0 invoices:0.4.0 invoices:0.5.0 invoices:0.6.0 invoices:0.7.0 billing:0.1.0; do
  svc="${sv%%:*}" ver="${sv#*:}" extra=""
  printf -v "C_${svc}_${ver//./_}" '%s' "oci://$REG_HOST/acme/$svc@$(bundle "$WORK/$svc-$ver/$svc" "$svc:$ver")"
  [ "$sv" != invoices:0.7.0 ] || extra="$WORK/raw-claim.yaml"
  printf -v "D_${svc}_${ver//./_}" '%s' "$(artifact "$svc" "$ver" "$(c "$svc" "$ver")" "$extra")"
done
pass "published invoices 0.1.0 to 0.7.0 and billing 0.1.0 with their deploy artifacts (0.7.0's holds a PostgreSQL claim)"

section "STEP 4b (offerings_accepted): the organization's CI signs the copies and every deploy artifact"
SIGNED=()
for e in "${OFFERINGS[@]}"; do SIGNED+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
# The interfaces and adapters the offerings bind, accepted the same way.
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(canonical_refs "${OFFERINGS[@]}")
for sv in invoices:0.1.0 invoices:0.2.0 invoices:0.3.0 invoices:0.4.0 invoices:0.5.0 invoices:0.6.0 invoices:0.7.0 billing:0.1.0; do
  SIGNED+=("acme/apps/${sv%%:*}@$(d "${sv%%:*}" "${sv#*:}")")
done
# One private Sigstore signs everything: its trusted root verifies every
# signature it made, and the installation is told to trust it.
idp_trust_ci "${SIGNED[@]}"
consumable_now() {
  offerings --consumable | jq -e '[.offerings[].label] as $l | all("postgresql", "bucket", "http-route", "certificate", "oidc-auth"; . as $o | $l | index($o))' >/dev/null
}
eventually 60 consumable_now || fail "the offerings the organization signed are still not consumable: $(offerings --consumable | jq -c '{count, offerings: [.offerings[].label], limitations}')"
pass "signed by $CI_SUBJECT, the publisher rule accepts them: --consumable lists $(offerings --consumable | jq -r '[.offerings[].label] | join(", ")')"

section "STEP 6 (provisioned): invoices 0.1.0 runs in staging and its five resources are provisioned"
TIMING_PHASE=provisioned
approver carol
flux invoices
deliver invoices 0.1.0
P1="$(provisioned invoices 0.1.0)"
for kx in postgresqls:database buckets:backups tlscertificates:tls oidcauths:login routes:route; do
  eventually 200 xr_ready "${kx%%:*}" "invoices-${kx#*:}-staging" \
    || fail "the ${kx%%:*} XR invoices-${kx#*:}-staging never read Ready: $(xr "${kx%%:*}" "invoices-${kx#*:}-staging" | jq -c .status)"
done
pass "$P1 provisioned invoices-database-staging (postgresql small), backups, route, tls and login: all five read Ready"
# Each offering implements a canonical interface and provisions through the
# adapter it binds: every XR names that adapter's Composition.
for kc in postgresqls:database:postgresql-cloudnativepg-small buckets:backups:bucket-seaweedfs routes:route:http-route-gateway-api \
  tlscertificates:tls:certificate-cert-manager oidcauths:login:oidc-auth-envoy-gateway; do
  IFS=: read -r k cfg comp <<<"$kc"
  got="$(xr "$k" "invoices-$cfg-staging" | jq -r '.spec.crossplane.compositionRef.name // empty')"
  [ "$got" = "$comp" ] || fail "the $k XR invoices-$cfg-staging names the Composition ${got:-none}, want the adapter's $comp"
done
pass "every XR names its adapter's Composition: postgresql through cloudnativepg, the route through gatewayApi"
# Restore (KB-S8-5, A7): planned, never run. Into the namespace the backup
# came from, which holds invoices' workloads, it asks a person and lists
# them (DestructiveNeedsPerson); into another existing namespace it is
# refused (RestoreNotAllowed).
restore_plan() { reg "$PACTO" delivery plan -n "$APP_NS" --stage invoices-staging --type restore --configuration database "$@" --output-format json 2>&1 || true; }
R="$(restore_plan --point-in-time "$(date -u +%Y-%m-%dT%H:%M:%SZ)")"
jq -e '.floor.human and any(.verdicts[]; .gate == "pacto.destructive" and .citation.code == "DestructiveNeedsPerson" and (.message | test("StatefulSet/|PersistentVolumeClaim/")))' <<<"$R" >/dev/null \
  || fail "a restore of invoices' database over $APP_NS does not ask a person listing what it replaces: $R"
R="$(restore_plan --target-namespace "$OTHER_NS")"
jq -e '.predicted == "Rejected" and any(.verdicts[]; .citation.code? == "RestoreNotAllowed")' <<<"$R" >/dev/null \
  || fail "a restore into the existing $OTHER_NS was not refused RestoreNotAllowed: $R"
pass "a restore over $APP_NS asks a person (DestructiveNeedsPerson) and one into $OTHER_NS is refused RestoreNotAllowed"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
REFS=()
for e in postgresql bucket http-route certificate oidc-auth; do REFS+=(--oci "$(ref "$e")"); done
# invoices' own revision too: each provisioning report names it, and the fleet
# drops a report whose revision it never read, so attention would raise nothing.
REFS+=(--oci "$(c invoices 0.1.0)")
# fleet CMD... REFS... — a pacto fleet read over the cluster, the Evidence
# Server, the organization's registry and the offerings.
fleet() { (cd "$WORK" && reg "$PACTO" fleet "$@" --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" "${REFS[@]}" 2>&1); }
entity() { fleet entity service invoices --oci "$(c invoices "$1")"; }
all_reported() {
  local out; out="$(entity 0.1.0)"
  for n in database backups route tls login; do grep -Eq "staging +Ready +.* $APP_NS/invoices-$n-staging( |$)" <<<"$out" || return 1; done
  grep -q 'crossplane-adapter' <<<"$out" && grep -Eq "staging +Ready +.* $APP_NS/invoices-tls-staging .*expires " <<<"$out"
}
eventually 90 all_reported || fail "pacto fleet entity does not read the five resources Ready, reported by crossplane-adapter, with the certificate's expiry: $(entity 0.1.0)"
pass "pacto fleet entity: $(entity 0.1.0 | grep -E "staging +Ready +.* $APP_NS/invoices-tls-staging" | head -1 | sed 's/^ *//')"
PUBLIC_SVC="$(kubectl -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto -o jsonpath='{.items[0].metadata.name}')"
[ -n "$PUBLIC_SVC" ] || fail "Envoy Gateway runs no proxy Service for the GatewayClass pacto"
PUB_PF_PID="$(pf_tcp "$GWNS" "svc/$PUBLIC_SVC" "$LOCAL_PUBLIC_PORT" 443)"
# https_to HOST — the status and redirect of GET https://HOST/ through the
# public proxy, trusting only the run's certificate authority.
https_to() {
  curl -sS -o /dev/null -w '%{http_code} %{redirect_url}' --max-time 10 --cacert "$KEYS/e2e-ca.crt" \
    --connect-to "$1:443:127.0.0.1:$LOCAL_PUBLIC_PORT" "https://$1/" 2>/dev/null || true
}
redirected() { local r; r="$(https_to "$HOST")"; [[ "$r" == "302 $DEX_ISSUER/"* ]]; }
eventually 100 redirected || fail "an unauthenticated GET https://$HOST/ through $PUBLIC_SVC was not sent to Dex: $(https_to "$HOST")"
pass "GET https://$HOST/ is served with the e2e CA's certificate and answers $(https_to "$HOST" | cut -c1-120)"

section "STEP 6b (exposure): an internal route, a held host and raw XRs outside a block"
TIMING_PHASE=exposure
deliver invoices 0.2.0
P2="$(provisioned invoices 0.2.0)"
eventually 200 xr_ready routes invoices-internal-staging || fail "the internal route never read Ready: $(xr routes invoices-internal-staging | jq -c .status)"
INTERNAL_SVC="$(kubectl -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto-internal -o jsonpath='{.items[0].metadata.name}')"
[ -n "$INTERNAL_SVC" ] || fail "Envoy Gateway runs no proxy Service for the GatewayClass pacto-internal"
[ "$(kubectl -n "$GWNS" get svc "$INTERNAL_SVC" -o jsonpath='{.spec.type}')" = ClusterIP ] || fail "the pacto-internal proxy Service $INTERNAL_SVC is not ClusterIP"
INT_PF_PID="$(pf_tcp "$GWNS" "svc/$INTERNAL_SVC" "$LOCAL_INTERNAL_PORT" 80)"
internal_status() { curl -sS -o /dev/null -w '%{http_code}' --max-time 10 --connect-to "$INTERNAL_HOST:80:127.0.0.1:$LOCAL_INTERNAL_PORT" "http://$INTERNAL_HOST/" 2>/dev/null || true; }
# The route matched when the proxy answers anything but 404 (the paused
# workload serves no HTTP, so the upstream may fail).
internal_reached() { local s; s="$(internal_status)"; [ -n "$s" ] && [ "$s" != 000 ] && [ "$s" != 404 ]; }
eventually 100 internal_reached || fail "the internal route $INTERNAL_HOST does not answer on $INTERNAL_SVC: $(internal_status)"
public_status="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 -k --connect-to "$INTERNAL_HOST:443:127.0.0.1:$LOCAL_PUBLIC_PORT" "https://$INTERNAL_HOST/" 2>/dev/null || true)"
case "$public_status" in 000 | 404 | "") ;; *) fail "the internal route $INTERNAL_HOST answers $public_status on the public proxy $PUBLIC_SVC" ;; esac
pass "$P2: $INTERNAL_HOST answers $(internal_status) on $INTERNAL_SVC and ${public_status:-nothing} on $PUBLIC_SVC"
# refused_with OP CODE [TEXT] — OP stops (held or concluded without success)
# and one of its verdicts cites CODE, its message holding TEXT.
refused_with() {
  local op="$1" code="$2" text="${3:-}"
  stopped() { held "$APP_NS" "$op" || { concluded "$APP_NS" "$op" && [[ "$(outcome "$APP_NS" "$op")" != Succeeded/* ]]; }; }
  eventually 80 stopped || fail "$op was neither held nor refused: $(field "$APP_NS" "$op" phase) $(outcome "$APP_NS" "$op") $(plan_of "$op")"
  kubectl -n "$APP_NS" get operation "$op" -o json | jq -e --arg c "$code" --arg t "$text" \
    'any(.status.plan.verdicts[]?; (.citation.code // "" | contains($c)) and ((.message // "") + (.citation.message // "") | contains($t)))' >/dev/null \
    || fail "$op cites no $code${text:+ ($text)}: $(plan_of "$op")"
  echo "  $op: $code: $(kubectl -n "$APP_NS" get operation "$op" -o json | jq -r --arg c "$code" '[.status.plan.verdicts[]? | select(.citation.code // "" | contains($c)) | "\(.message // .citation.message) Next: \(.citation.cli // .citation.next // "-")"][0]')"
}
flux billing
deliver billing 0.1.0
B1="$(wait_prov billing-staging "$(c billing 0.1.0)")"
refused_with "$B1" HostNotAllowed "held by invoices in staging"
xr routes billing-route-staging >/dev/null && fail "billing's refused route was created anyway"
pass "billing claiming $HOST is refused HostNotAllowed: the host is held by invoices in staging"
# A raw XR is a composite no block declared: admission refuses it before a
# composition could read its host or namespace.
raw="$(kubectl apply -f - 2>&1 <<YAML
apiVersion: $GROUP/v1
kind: Route
metadata: {name: raw-route, namespace: $APP_NS, labels: {pacto.trianalab.io/service: invoices}}
spec: {host: raw.example.com, visibility: internal, crossplane: {compositionRef: {name: http-route-gateway-api}}}
---
apiVersion: $GROUP/v1
kind: OIDCAuth
metadata: {name: raw-login, namespace: $OTHER_NS}
spec: {identityProvider: dex, route: raw-route, crossplane: {compositionRef: {name: oidc-auth-envoy-gateway}}}
YAML
)" && fail "raw XRs outside a block were admitted: $raw"
[ "$(grep -c WrittenOutsideBlock <<<"$raw")" = 2 ] || fail "the raw Route and OIDCAuth were refused, but not both WrittenOutsideBlock: $raw"
always 5 sh -c "! kubectl -n $APP_NS get routes.$GROUP/raw-route gateways.gateway.networking.k8s.io/raw-route httproutes.gateway.networking.k8s.io/raw-route >/dev/null 2>&1 && ! kubectl -n $OTHER_NS get oidcauths.$GROUP/raw-login secret/raw-login-oidc-client >/dev/null 2>&1" \
  || fail "a raw XR outside a block exists or composed a Gateway, an HTTPRoute or a Secret"
pass "raw XRs outside a block are refused WrittenOutsideBlock and compose nothing"

section "STEP 7 (refusals): every refusal names its code and next step and changes nothing"
TIMING_PHASE=refusals
# xr_state — every starter XR of $APP_NS by kind and name with its spec, as
# one line (the composed-resource references Crossplane keeps are left out).
xr_state() { kubectl -n "$APP_NS" get "$XR_KINDS" -o json | jq -cS '[.items[] | select(.metadata.name | startswith("raw-") | not) | {k: .kind, n: .metadata.name, s: (.spec | del(.crossplane))}] | sort_by(.k, .n)'; }
BEFORE="$(xr_state)"
unchanged() { [ "$(xr_state)" = "$BEFORE" ]; }
for refused in 0.3.0:HostNotAllowed 0.4.0:IssuerNotAllowed 0.5.0:IdentityProviderNotAllowed 0.6.0:OfferingRefNotPinned; do
  ver="${refused%%:*}" code="${refused#*:}"
  deliver invoices "$ver"
  op="$(wait_prov invoices-staging "$(c invoices "$ver")")"
  refused_with "$op" "$code"
  always 5 unchanged || fail "the cluster changed after $code: $(xr_state)"
  pass "invoices $ver: the provision gate refused $code and no XR changed"
done
P7="$(ship invoices 0.7.0)"
refused_with "$P7" RawInfraInArtifact
runs "$APP_NS" invoices-staging "$(d invoices 0.6.0)" || fail "the refused 0.7.0 moved invoices-staging to $(pointer "$APP_NS" invoices-staging)"
always 5 unchanged || fail "the cluster changed after RawInfraInArtifact: $(xr_state)"
kubectl -n "$APP_NS" get "postgresqls.$GROUP" invoices-raw >/dev/null 2>&1 && fail "the PostgreSQL claim inside 0.7.0's deploy artifact was applied"
pass "invoices 0.7.0: the promote refused RawInfraInArtifact, invoices-staging stays on 0.6.0 and the claim was never applied"
check_refuses "$INVOICES" ClassNotOffered --set "configurations[0].values.class=huge"
check_refuses "$INTERNAL" PublicRouteWithoutTLS --set "configurations[5].values.visibility=public"
check_refuses "$INVOICES" OfferingRefNotPinned --profile platform --set "configurations[0].ref=oci://$REG_HOST/acme/postgresql:$PG_VERSION"
check_refuses "$INVOICES" ParameterSensitive --set "configurations[0].values.password=hunter2"
check_refuses "$INVOICES" ParameterNotBelow --set "configurations[3].values.renewBeforeDays=10"
cp -R "$INVOICES" "$WORK/tier"
awk '{ print } /^database:/ { print "  class: medium" }' "$INVOICES/environments/production.yaml" > "$WORK/tier/environments/production.yaml"
check_refuses "$WORK/tier" TierNotTunable
cp -R "$_PACTO_ROOT/catalog/starter/offerings/queue" "$WORK/open-offering"
jq '.additionalProperties = true' "$_PACTO_ROOT/catalog/starter/offerings/queue/configuration/provisioning.schema.json" > "$WORK/open-offering/configuration/provisioning.schema.json"
check_refuses "$WORK/open-offering" OfferingSchemaOpen
before_tags="$(repo_tags acme/tier)"
reg "$PACTO" push "oci://$REG_HOST/acme/tier:0.1.0" -p "$WORK/tier" >/dev/null 2>&1 && fail "pacto push published a contract that sets a contract field per environment"
[ "$(repo_tags acme/tier)" = "$before_tags" ] || fail "the refused push wrote acme/tier"
always 3 unchanged || fail "the cluster changed after the check-time refusals: $(xr_state)"
pass "pacto validate refuses ClassNotOffered, PublicRouteWithoutTLS, OfferingRefNotPinned (profile platform), ParameterSensitive, TierNotTunable and OfferingSchemaOpen with their next steps; nothing is published"
HP_VERSION="$(entry_version template http-postgres)"
UPSTREAM_PATH="$REG_HOST/upstream/catalog/http-postgres:$HP_VERSION@$(digest_at upstream/catalog/http-postgres "$HP_VERSION")"
held_plan="$(reg "$PACTO" block plan golden-path/held --start "golden-path:$UPSTREAM_PATH" --language go --registry "$REG_HOST/acme" --owner "$APP_NS" -o json 2>/dev/null || true)"
jq -e '(.needsPerson // [] | index("BlockSignatureUnverified")) and ((.intentDigest // "") == "")' <<<"$held_plan" >/dev/null \
  || fail "a create from the golden path the organization never signed was not held BlockSignatureUnverified: $held_plan"
[ "$(repo_tags acme/held)" = '[]' ] || fail "the held create published acme/held"
pass "a create from the upstream golden path is held: needs a person (BlockSignatureUnverified), no intent digest, nothing published"

section "STEP 8 (expiry): the certificate invoices asks for ten days raises PROVISIONING_EXPIRING"
TIMING_PHASE=expiry
# invoices' tls configuration sets durationDays 10 and renewBeforeDays 2, so
# cert-manager issues a certificate that expires within the 14-day window.
duration="$(kubectl -n "$APP_NS" get certificates.cert-manager.io invoices-tls-staging -o jsonpath='{.spec.duration} {.spec.renewBefore}')"
[ "$duration" = "240h0m0s 48h0m0s" ] || [ "$duration" = "240h 48h" ] || fail "the Certificate invoices-tls-staging does not ask for 10 days renewed 2 days before: $duration"
soon() {
  local at; at="$(xr tlscertificates invoices-tls-staging | jq -r '.status.expiresAt // empty')"
  [ -n "$at" ] && [ "$(( $(date -u -d "$at" +%s) - $(date -u +%s) ))" -le $((10 * 86400 + 600)) ]
}
eventually 120 soon || fail "the certificate does not expire within ten days: $(xr tlscertificates invoices-tls-staging | jq -c .status)"
expiring() {
  fleet attention --service invoices --output-format json | jq -e '[.. | objects | select(.code? == "PROVISIONING_EXPIRING")] | any(.label + .summary + .reason | test("tls"))' >/dev/null 2>&1
}
eventually 120 expiring || fail "no PROVISIONING_EXPIRING attention item names invoices' certificate: $(fleet attention --service invoices)"
pass "PROVISIONING_EXPIRING: $(fleet attention --service invoices --output-format json | jq -r '[.. | objects | select(.code? == "PROVISIONING_EXPIRING") | .summary][0]')"

section "STEP 9 (sandbox): pacto block test --sandbox starts a postgresql that expires, and the adapter deletes it once it has"
TIMING_PHASE=sandbox
# dave proposes, so carol (settle) is not approving her own change.
approver dave
sandbox_out="$(reg env KUBECONFIG="$(person dave "$APP_NS")" "$PACTO" block test "$(ref postgresql)" \
  --sandbox --stage "$APP_NS/invoices-staging" --class small -o json 2>/dev/null || true)"
SB_OP="$(jq -r '.Sandbox.Operation // empty' <<<"$sandbox_out" 2>/dev/null || true)"
SB_EXPIRES="$(jq -r '.Sandbox.Expires // empty' <<<"$sandbox_out" 2>/dev/null || true)"
[ -n "$SB_OP" ] && [ -n "$SB_EXPIRES" ] || fail "pacto block test --sandbox started no sandbox: $(jq -c '.Sandbox // .' <<<"$sandbox_out" 2>/dev/null || echo "$sandbox_out")"
settle "$SB_OP" || fail "the sandbox $SB_OP never concluded: $(field "$APP_NS" "$SB_OP" phase) $(field "$APP_NS" "$SB_OP" reason)"
wait_concluded "$APP_NS" "$SB_OP" Succeeded/Unverified
SB_XR="$(kubectl -n "$APP_NS" get operation "$SB_OP" -o json | jq -r '.status.plan.provision.changes[0].name')"
sb_labelled() { xr postgresqls "$SB_XR" | jq -e '.metadata.labels["pacto.trianalab.io/expires"] // empty' >/dev/null 2>&1; }
eventually 200 sb_labelled || fail "the sandbox XR $SB_XR was not created with pacto.trianalab.io/expires: $(xr postgresqls "$SB_XR" | jq -c .metadata)"
pass "$SB_OP created $SB_XR (postgresql small) labelled pacto.trianalab.io/expires=$(xr postgresqls "$SB_XR" | jq -r '.metadata.labels["pacto.trianalab.io/expires"]'), the test said it expires $SB_EXPIRES"
# A short TTL without waiting two hours: the expiry moves into the past
# under the adapter's own field manager, as only the adapter's label counts.
# It passes while the adapter is stopped (KB-S11-1): the expiry lives on
# the object, never in the adapter's memory, so the adapter that starts
# again deletes it.
SB_POLICY="$(xr postgresqls "$SB_XR" | jq -r '.metadata.annotations["pacto.trianalab.io/deletion-policy"]')"
# The adapter records the sandbox's intent as applied after it writes the
# XR: stopped before that, it applies the intent again on start and writes
# the XR its sweep just deleted.
SB_SEQ="$(xr postgresqls "$SB_XR" | jq -r '.metadata.annotations["pacto.trianalab.io/intent-seq"]')"
sb_recorded() { [ "$(kubectl -n "$NS" get configmap "$ADAPTER-state" -o jsonpath='{.data.lastSeq}' 2>/dev/null || echo 0)" -ge "$SB_SEQ" ] 2>/dev/null; }
eventually 60 sb_recorded || fail "the adapter never recorded intent $SB_SEQ of $SB_XR as applied: $(kubectl -n "$NS" get configmap "$ADAPTER-state" -o jsonpath='{.data}' 2>&1)"
adapter_stopped() { [ "$(kubectl -n "$NS" get deploy "$ADAPTER" -o jsonpath='{.status.replicas}')" = "" ] || [ "$(kubectl -n "$NS" get deploy "$ADAPTER" -o jsonpath='{.status.replicas}')" = 0 ]; }
kubectl -n "$NS" scale deploy "$ADAPTER" --replicas=0 >/dev/null
eventually 60 adapter_stopped || fail "$ADAPTER did not stop"
kubectl "${HAND[@]}" apply --server-side --force-conflicts --field-manager=pacto-crossplane-adapter -f - >/dev/null <<YAML || fail "moving the expiry of $SB_XR into the past failed"
apiVersion: $GROUP/v1
kind: PostgreSQL
metadata:
  name: $SB_XR
  namespace: $APP_NS
  labels: {pacto.trianalab.io/expires: "20000101T000000Z"}
  annotations: {pacto.trianalab.io/deletion-policy: "$SB_POLICY"}
YAML
sb_gone() { [ -z "$(xr postgresqls "$SB_XR")" ]; }
section "case_sandbox_expired_across_an_adapter_restart"
kubectl -n "$NS" scale deploy "$ADAPTER" --replicas=1 >/dev/null
wait_ready "$ADAPTER" 180s >/dev/null || fail "$ADAPTER did not start again"
eventually 120 sb_gone || fail "the restarted adapter did not delete the expired sandbox $SB_XR: $(xr postgresqls "$SB_XR" | jq -c '{labels: .metadata.labels, deletion: .metadata.deletionTimestamp}')"
pass "the sandbox $SB_XR expired while the adapter was stopped and the restarted adapter deleted it (deletion policy $SB_POLICY)"

section "STEP 10 (upgrade_origin): a golden path line invoices edited by hand conflicts on --upgrade-origin"
TIMING_PHASE=upgrade_origin
# The organization publishes the next minor of http-postgres, signed with
# its template key, changing the overview's title. invoices, created from
# the catalog's version, edited that same line in a copy of its tree; the
# plan lists it as OriginUpgradeConflict and writes nothing.
HP_NEXT="$(awk -F. '{ print $1 "." $2 + 1 ".0" }' <<<"$HP_VERSION")"
GP="$WORK/http-postgres-$HP_NEXT"
reg "$PACTO" pull "oci://$REG_HOST/acme/http-postgres:$HP_VERSION" -o "$GP" >/dev/null || fail "pacto pull acme/http-postgres:$HP_VERSION failed"
awk -v from="$HP_VERSION" -v to="$HP_NEXT" '!d && $0 == "  version: " from { $0 = "  version: " to; d = 1 } 1' "$GP/pacto.yaml" > "$GP/pacto.yaml.new" && mv "$GP/pacto.yaml.new" "$GP/pacto.yaml"
awk 'NR == 1 { $0 = "# http-postgres, the HTTP API golden path" } 1' "$GP/docs/overview.md" > "$GP/overview.new" && mv "$GP/overview.new" "$GP/docs/overview.md"
reg "$PACTO" push "oci://$REG_HOST/acme/http-postgres:$HP_NEXT" -p "$GP" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
  || fail "pushing http-postgres $HP_NEXT signed with the organization's template key failed"
UPGRADE="$WORK/upgrade/invoices"
mkdir -p "$WORK/upgrade" && cp -R "$INVOICES" "$UPGRADE"
grep -q '^# http-postgres$' "$UPGRADE/docs/overview.md" || fail "invoices holds no overview from its golden path: $(head -1 "$UPGRADE/docs/overview.md" 2>&1)"
printf '# invoices\n' > "$UPGRADE/overview.head" && tail -n +2 "$UPGRADE/docs/overview.md" >> "$UPGRADE/overview.head" && mv "$UPGRADE/overview.head" "$UPGRADE/docs/overview.md"
OURS="$(cat "$UPGRADE/docs/overview.md")"
upgrade_plan="$(reg "$PACTO" block plan golden-path --upgrade-origin --dir "$UPGRADE" --trust-key "$WORK/paths-trust.yaml" -o json 2>"$WORK/upgrade.err")" \
  || fail "pacto block plan --upgrade-origin did not plan: $upgrade_plan $(cat "$WORK/upgrade.err")"
jq -e '[.notes[]? | select(.code == "OriginUpgradeConflict") | .path] | index("docs/overview.md")' <<<"$upgrade_plan" >/dev/null \
  || fail "the upgrade to $HP_NEXT did not list docs/overview.md as OriginUpgradeConflict: $(jq -c '.notes // .' <<<"$upgrade_plan" 2>/dev/null || echo "$upgrade_plan")"
[ "$(cat "$UPGRADE/docs/overview.md")" = "$OURS" ] || fail "planning the upgrade changed invoices' overview"
pass "OriginUpgradeConflict on docs/overview.md: $(jq -r '[.notes[] | select(.code == "OriginUpgradeConflict") | .message][0]' <<<"$upgrade_plan")"

kill "$REG_PF_PID" "$EV_PF_PID" "$PUB_PF_PID" "$INT_PF_PID" 2>/dev/null || true
echo
echo "PLATFORM STARTER PASS"
