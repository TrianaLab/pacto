#!/usr/bin/env bash
# Kind acceptance for sharing a building block between two installations
# (#637): installation A publishes a block and a catalog; installation B
# imports, narrows, sets up and provisions it with the same codes.
#
# Installation A is what publishing needs: a registry and a signing
# identity (no operator reads anything at the source). It is the repository
# namespace a/ of the run's registry with its own key (key A) and its own
# trust file; a second registry would take a second proxy, since the CLI
# reaches the in-cluster registry AS its cluster address through the one
# forwarded registry (reg in idp-catalog-lib.sh). Installation B is the full
# profile platform cluster idp-starter.sh installs (idp_starter_install,
# idp_starter_platform), with the starter catalog seeded, the namespace guard
# on, blocks.catalogs naming A's catalog and a second catalog signed by C,
# and blocks.publishers naming key A.
#
# Catalogs are signed keylessly, by A's and C's CI (keylesssign, a private
# Sigstore each); the person who accepts an import in B logs in through
# personlogin (a private Sigstore and an OpenID Connect issuer on the
# loopback), so pacto block publish signs the acceptance as a person. Every
# CLI call in B reads the trust file trust-b.yaml, the same lists the chart
# values hold, and the trusted root of those Sigstores.
#
# It proves, in this order:
#   1. install: B runs profile platform with the starter catalog seeded; A
#      authors team-cache (a closed tiered schema, setup steps, an agent
#      prompt, one readiness claim and one checks[] suite), pacto block test
#      fails no check, A publishes 1.0.0 signed with key A, attaches the
#      verdict and signs a catalog listing it;
#   2. list: pacto block list --source catalogs in B lists team-cache as
#      trusted with A's verdict, and C's rogue-cache as
#      BlockPublisherNotTrusted;
#   3. import: B plans team-cache narrowed to sizeGi at most 20 (the local
#      suite and A's verdict in the plan), a person publishes it, and the
#      copy's digest is A's;
#   4. held: rogue-cache, listed by a catalog B reads but signed by C, is
#      held with BlockPublisherNotTrusted and nothing is copied; an overlay
#      that adds a property or loosens a tier is refused with OverlayWidens;
#   5. agent: pacto_block_plan on B's /mcp, as a ServiceAccount agent, is
#      refused ExecuteNeedsStdio: an import reads the registry with B's
#      credentials, which an HTTP caller would borrow;
#  5b. overlap: an agent publishes an Argo CD source over namespace payments
#      with its own key and the chart's sources.allowedHosts in its trust
#      file; its Flux source over the same namespace is refused
#      ApplierOverlap naming both, with no intent;
#   6. same_codes: sizeGi 30 passes with A's trust file and is refused
#      ParameterOutOfRange in B (the overlay); 999, an unknown key and an
#      inline secret give ParameterOutOfRange, ParameterNotDeclared and
#      ParameterSensitive in both;
#   7. provision: B applies the reference composition and provisions
#      team-cache for orders through a provision Operation into the guarded
#      namespace; the instance is not Ready while B lacks the requirement, and
#      a hand-applied claim there is refused NamespaceNotOwned;
#   8. setup: pacto block get --setup generic prints the steps, B creates the
#      requirement with its own credentials and the instance reads Ready; A's
#      signature still verifies on B's copy and nothing of A's credentials or
#      CI identity is in it;
#   9. upgrade: A's 1.1.0 moves sizeGi from tunable to contract and pacto
#      block test fails check 7 with VersionBumpRequired; A publishes 2.0.0
#      and B's import plan of it grades BREAKING, the classification pacto
#      diff prints in A;
#  10. federation: the fleet-read token B's operator mints into the Secret
#      dashboard.auth.tokenSignIn.fleetReadSecret names (pacto-viewer,
#      dashboard audience only, 24h, renewed at half its life) reads
#      GET /api/fleet/federation with asOf and completeness; a POST there is 405, a write route asks for a sign-in
#      and B's /mcp lists that token no write tool.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-idp-share-blocks}"
LOCAL_REG_PORT=5661
LOCAL_DASH_PORT=5662
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FIX="$(cd "$(dirname "$0")" && pwd)/fixtures"
# The namespace orders runs in, created with the label Pacto puts on the
# namespaces it manages, so the namespace guard covers it.
SHARE_NS=team-share
A_CI="https://github.com/a/platform/.github/workflows/catalog.yml@refs/heads/main"
C_CI="https://github.com/c/platform/.github/workflows/release.yml@refs/heads/main"
GH_ISSUER=https://token.actions.githubusercontent.com
CACHE_XR=teamcaches.cache.a.example

dump_share() {
  echo "--- team-cache XRs and the $SHARE_NS workloads ---"
  kubectl get "$CACHE_XR" -A -o yaml || true
  kubectl -n "$SHARE_NS" get deploy,pods,secrets,stages,operations -o wide || true
  echo "--- the person's publish ---"
  cat "${WORK:-/nonexistent}/publish.err" 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; dump_share; }; [ -n "${LOGIN_PID:-}" ] && kill "$LOGIN_PID" 2>/dev/null; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

# codes JSON — the refusal codes of a plan pacto block plan printed, one line.
codes() { jq -r '[.refusals[]?.code] | join(",")' <<<"$1"; }
# plan_b ARGS... — pacto block plan in B with its trust list, as JSON; a
# refused plan prints its refusals too.
plan_b() { reg "$PACTO" block plan "$@" --trust-file "$WORK/trust-b.yaml" --trusted-root "$KEYS/roots.json" -o json 2>/dev/null || true; }
# values_codes BLOCK TRUST VALUES — the codes pacto block plan refuses
# VALUES filling BLOCK with, read under the trust file TRUST.
values_codes() {
  codes "$(reg "$PACTO" block plan service/orders --block "$1" --values-json "$3" --registry "$REG_HOST/acme" \
    --trust-file "$2" --trusted-root "$KEYS/roots.json" -o json 2>/dev/null || true)"
}
# merge_roots OUT ROOT... — one trusted root naming every Sigstore of ROOT...
merge_roots() {
  local out="$1"; shift
  jq -s '.[0] + {certificateAuthorities: (map(.certificateAuthorities // []) | add), timestampAuthorities: (map(.timestampAuthorities // []) | add)}' "$@" > "$out"
}
# version_of DIR VERSION — a copy of team-cache at VERSION in DIR, with
# sizeGi moved from tunable to contract.
version_of() {
  cp -R "$FIX/team-cache" "$1"
  sed -i "s/^  version: 1.0.0/  version: $2/" "$1/pacto.yaml"
  jq '.properties.sizeGi["x-pacto-tier"] = "contract"' "$FIX/team-cache/configuration/provisioning.schema.json" > "$1/configuration/provisioning.schema.json"
}

section "STEP 1 (install): B runs profile platform with the starter catalog seeded"
TIMING_PHASE=install
idp_starter_install
idp_starter_platform
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed"
# As many as the plan applies: the starter catalog grows story by story.
CFG_COUNT="$(idp_configurations "$WORK/catalog-plan.json" | grep -c '^kind: Configuration$')"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e --argjson n "$CFG_COUNT" '(.items | length) == $n and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the starter Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata: {name: $SHARE_NS, labels: {delivery.pacto.trianalab.io/managed-by: pacto}}
YAML
APP_NS="$SHARE_NS" # the delivery helpers of idp-catalog-lib.sh work in APP_NS
pass "B: profile platform, the starter catalog seeded and its Configurations Healthy; $SHARE_NS carries the managed-by label"

section "STEP 1b (publish): A authors, tests and publishes team-cache and its catalog"
TIMING_PHASE=publish
ed25519_key "$KEYS" a
# A's trust file: its own key. B's lists the same key and both catalogs.
{ echo "publishers:"; echo "  - key: |"; sed 's/^/      /' "$KEYS/a.pub"; } > "$WORK/trust-a.yaml"
reg "$PACTO" validate "$FIX/team-cache" >/dev/null || fail "pacto validate refused team-cache: $(reg "$PACTO" validate "$FIX/team-cache" 2>&1)"
reg "$PACTO" push "oci://$REG_HOST/a/offerings/team-cache:1.0.0" -p "$FIX/team-cache" --sign-key "$KEYS/a.key" >/dev/null 2>&1 \
  || fail "A could not push team-cache 1.0.0 signed with key A"
A_DIGEST="$(digest_at a/offerings/team-cache 1.0.0)"
A_REF="oci://$REG_HOST/a/offerings/team-cache:1.0.0@$A_DIGEST"
report="$(reg "$PACTO" block test "$A_REF" -o json 2>/dev/null)" || fail "pacto block test failed a check on team-cache in A: $report"
failed="$(jq -r '[.Checks[] | select(.Verdict == "failed") | .Check] | join(",")' <<<"$report")"
[ -z "$failed" ] || fail "pacto block test failed checks $failed on team-cache: $report"
A_VERDICT="$(jq -r .Verdict <<<"$report")"
out="$(reg "$PACTO" block test "$A_REF" --attach --sign-key "$KEYS/a.key" --rekor-url= 2>&1)" || fail "A could not attach its verdict to team-cache: $out"
pass "A: pacto block test fails no check on team-cache 1.0.0 ($A_DIGEST, verdict $A_VERDICT) and the verdict is attached signed with key A"
A_PACK="$(pack_push a/catalogs/a a team-cache "$REG_HOST/a/offerings/team-cache@$A_DIGEST")"
cp -R "$FIX/team-cache" "$WORK/rogue-cache"
sed -i 's/^  name: team-cache/  name: rogue-cache/; s/^  offering: team-cache/  offering: rogue-cache/' "$WORK/rogue-cache/pacto.yaml"
reg "$PACTO" push "oci://$REG_HOST/c/offerings/rogue-cache:1.0.0" -p "$WORK/rogue-cache" >/dev/null 2>&1 || fail "C could not push rogue-cache"
ROGUE_DIGEST="$(digest_at c/offerings/rogue-cache 1.0.0)"
C_PACK="$(pack_push c/catalogs/c c rogue-cache "$REG_HOST/c/offerings/rogue-cache@$ROGUE_DIGEST")"
"$SIGN_BIN" -root "$KEYS/root-a.json" -registry "$LREG" -subject "$A_CI" -repository https://github.com/a/platform "a/catalogs/a@$A_PACK" \
  || fail "A's CI could not sign its catalog"
"$SIGN_BIN" -root "$KEYS/root-c.json" -registry "$LREG" -subject "$C_CI" -repository https://github.com/c/platform \
  "c/catalogs/c@$C_PACK" "c/offerings/rogue-cache@$ROGUE_DIGEST" || fail "C's CI could not sign its catalog and rogue-cache"
LOGIN_BIN="$WORK/personlogin"
(cd "$_PACTO_ROOT" && go build -o "$LOGIN_BIN" ./tests/acceptance/kind/personlogin) || fail "building personlogin failed"
"$LOGIN_BIN" -root "$KEYS/root-person.json" -env "$WORK/login.env" -email carol@b.example &
LOGIN_PID=$!
eventually 20 test -s "$WORK/login.env" || fail "personlogin never wrote its addresses"
# shellcheck disable=SC1091  # written by personlogin
. "$WORK/login.env"
merge_roots "$KEYS/catalog-roots.json" "$KEYS/root-a.json" "$KEYS/root-c.json"
merge_roots "$KEYS/roots.json" "$KEYS/root-a.json" "$KEYS/root-c.json" "$KEYS/root-person.json"
cp "$WORK/trust-a.yaml" "$WORK/trust-b.yaml"
cat >> "$WORK/trust-b.yaml" <<YAML
catalogs:
  - {name: a, ref: "$REG_HOST/a/catalogs/a:1.0.0", identity: "$A_CI", issuer: "$GH_ISSUER"}
  - {name: c, ref: "$REG_HOST/c/catalogs/c:1.0.0", identity: "$C_CI", issuer: "$GH_ISSUER"}
YAML
{ echo "blocks:"; sed 's/^/  /' "$WORK/trust-b.yaml"; } > "$WORK/blocks-values.yaml"
helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values -f "$WORK/blocks-values.yaml" \
  --set-file delivery.publishers.trustedRoot="$KEYS/catalog-roots.json" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with blocks.publishers and blocks.catalogs did not roll out: $(cat "$WORK/blocks-values.yaml")"
wait_ready pacto-operator >/dev/null || fail "the operator is not Ready after the blocks upgrade"
kubectl -n "$NS" get configmap pacto-operator-blocks -o jsonpath='{.data.blocks\.yaml}' | grep -q "$A_CI" \
  || fail "the ConfigMap pacto-operator-blocks does not name A's catalog"
pass "A's catalog a ($A_PACK) and C's catalog c ($C_PACK) are signed by their CI; B's chart lists both and trusts key A"

section "STEP 2 (list): B lists the catalogs it reads"
TIMING_PHASE=list
listed="$(reg "$PACTO" block list --source catalogs --trust-file "$WORK/trust-b.yaml" --trusted-root "$KEYS/roots.json" -o json 2>&1)" \
  || fail "pacto block list --source catalogs failed in B: $listed"
jq -e --arg v "$A_VERDICT" 'any(.blocks[]; .name == "team-cache" and .catalog == "a" and .trust == "trusted" and .publisherVerdict == $v)' <<<"$listed" >/dev/null \
  || fail "team-cache is not listed trusted with A's verdict $A_VERDICT: $listed"
jq -e 'any(.blocks[]; .name == "rogue-cache" and .catalog == "c" and .trust == "BlockPublisherNotTrusted")' <<<"$listed" >/dev/null \
  || fail "rogue-cache is not listed BlockPublisherNotTrusted: $listed"
pass "pacto block list --source catalogs: team-cache trusted (publisher verdict $A_VERDICT), rogue-cache BlockPublisherNotTrusted"

section "STEP 3 (import): B imports team-cache narrowed, a person publishes it"
TIMING_PHASE=import
echo '{"properties":{"sizeGi":{"maximum":20}}}' > "$WORK/narrow.json"
IMPORT=(block plan offering/team-cache --start import:a/team-cache --registry "$REG_HOST/acme/offerings" --overlay "$WORK/narrow.json")
plan="$(plan_b "${IMPORT[@]:2}")"
INTENT="$(jq -r '.intentDigest // empty' <<<"$plan")"
{ [ -n "$INTENT" ] && [ -z "$(codes "$plan")" ]; } || fail "the import plan of team-cache was refused or names no intent: $plan"
decl="$(jq -r .declarations <<<"$plan")"
{ grep -q "localVerdict: $A_VERDICT" <<<"$decl" && grep -q "publisherVerdict: $A_VERDICT" <<<"$decl" && grep -q 'trustedBy: blocks.publishers' <<<"$decl"; } \
  || fail "the import plan does not show the local suite's and A's verdicts: $decl"
[ "$(repo_tags acme/offerings/team-cache)" = '[]' ] || fail "planning the import wrote acme/offerings/team-cache"
# A person publishes: the CLI prints the login address and waits; opening it
# (curl -L, as the person's browser) logs carol in at once.
reg "$PACTO" block publish "${IMPORT[@]:2}" --trust-file "$WORK/trust-b.yaml" --trusted-root "$KEYS/roots.json" --intent "$INTENT" \
  --oidc-issuer-url "$ISSUER" --oidc-client-id sigstore --fulcio-url "$FULCIO" --timestamp-url "$TSA" --rekor-url= -o json \
  > "$WORK/publish.out" 2> "$WORK/publish.err" &
PUB_PID=$!
login_url() { grep -oE "$ISSUER/auth\?[^ ]+" "$WORK/publish.err" | head -1; }
has_login_url() { [ -n "$(login_url)" ]; }
eventually 40 has_login_url || fail "pacto block publish printed no login address: $(cat "$WORK/publish.err")"
curl -sfL -o /dev/null "$(login_url)" || fail "the person's login did not reach pacto block publish"
wait "$PUB_PID" || fail "the person's publish of the import failed: $(cat "$WORK/publish.err")"
B_DIGEST="$(digest_at acme/offerings/team-cache 1.0.0)"
[ "$B_DIGEST" = "$A_DIGEST" ] || fail "B's copy of team-cache is $B_DIGEST, not A's $A_DIGEST"
B_REF="oci://$REG_HOST/acme/offerings/team-cache:1.0.0@$B_DIGEST"
pass "carol published the import (intent $INTENT, local verdict $A_VERDICT beside A's $A_VERDICT); B's copy keeps A's digest $B_DIGEST"

section "STEP 4 (held): an untrusted publisher is held, a widening overlay refused"
TIMING_PHASE=held
rogue="$(plan_b offering/rogue-cache --start import:c/rogue-cache --registry "$REG_HOST/acme/offerings")"
{ [ "$(codes "$rogue")" = BlockPublisherNotTrusted ] && jq -e '.needsPerson | index("BlockPublisherNotTrusted")' <<<"$rogue" >/dev/null; } \
  || fail "the import of rogue-cache is not held with BlockPublisherNotTrusted for a person: $rogue"
echo "  BlockPublisherNotTrusted: Next: $(jq -r '.refusals[0].cli' <<<"$rogue")"
[ "$(repo_tags acme/offerings/rogue-cache)" = '[]' ] || fail "the held import copied rogue-cache: $(repo_tags acme/offerings/rogue-cache)"
[ "$(curl -s -o /dev/null -w '%{http_code}' "http://$LREG/v2/acme/offerings/rogue-cache/manifests/$ROGUE_DIGEST")" = 404 ] \
  || fail "B's registry serves rogue-cache's manifest after the held import"
echo '{"properties":{"replicas":{"type":"integer"}}}' > "$WORK/widen.json"
widen="$(plan_b offering/team-cache --start import:a/team-cache --registry "$REG_HOST/acme/offerings" --overlay "$WORK/widen.json")"
[ "$(codes "$widen")" = OverlayWidens ] || fail "a widening overlay was not refused with OverlayWidens: $widen"
# class is a contract-tier field of A's schema: an overlay that marks it
# tunable loosens a tier, which is widening too (conformance row "overlay
# loosens a tier").
echo '{"properties":{"class":{"x-pacto-tier":"tunable"}}}' > "$WORK/loosen.json"
loosen="$(plan_b offering/team-cache --start import:a/team-cache --registry "$REG_HOST/acme/offerings" --overlay "$WORK/loosen.json")"
[ "$(codes "$loosen")" = OverlayWidens ] || fail "an overlay that loosens a tier was not refused with OverlayWidens: $loosen"
pass "rogue-cache (signed by C, listed by catalog c) is held with BlockPublisherNotTrusted and its manifest is not in B; overlays that add a property or loosen a tier are refused OverlayWidens"

section "STEP 5 (agent): pacto_block_plan on B's /mcp refuses the import as outside the agent's view"
TIMING_PHASE=agent
kubectl create namespace agents --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n agents create serviceaccount share-agent --dry-run=client -o yaml | kubectl apply -f - >/dev/null
AGENT_TOKEN="$(kubectl -n agents create token share-agent --audience pacto-dashboard --duration 1h)"
wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard is not Ready"
DASH_PF_PID="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
MCP="http://127.0.0.1:${LOCAL_DASH_PORT}/mcp"
MCP_ARGS="$(jq -nc --arg r "$REG_HOST/acme/offerings" --slurpfile o "$WORK/narrow.json" \
  '{kind: "offering", name: "team-cache", registry: $r, start: {import: "a/team-cache"}, overlay: $o[0]}')"
# Over HTTP pacto_block_plan drafts every kind against what B's registry
# publishes, in the agent's view of the fleet: A's block is in no such view,
# so the import is refused NotFound and no draft is planned.
outside_view() {
  local a; a="$(mcp_tool "$MCP" "$AGENT_TOKEN" pacto_block_plan "$MCP_ARGS")"
  grep -q NotFound <<<"$a" && grep -q "in your view of the fleet" <<<"$a" && ! grep -q intentDigest <<<"$a"
}
eventually 40 outside_view || fail "pacto_block_plan answered the agent $(mcp_tool "$MCP" "$AGENT_TOKEN" pacto_block_plan "$MCP_ARGS" | head -c 2000), want NotFound outside its view"
pass "the agent agents/share-agent is refused NotFound for the import on B's /mcp: A's block is outside its view"

section "STEP 5b (overlap): an agent's second applier over Argo CD's namespace is refused ApplierOverlap"
TIMING_PHASE=overlap
# The agent runs the CLI with its own key, reading sources.allowedHosts from
# its trust file (the chart's sources values): an Argo CD source claims
# namespace payments of eu-prod, and a Flux source over it names both.
ed25519_key "$KEYS" agent
printf 'sources:\n  allowedHosts: [argo.acme.io]\n' > "$WORK/trust-agent.yaml"
SRC=(--registry "$REG_HOST/acme" --trust-file "$WORK/trust-agent.yaml")
out="$(reg "$PACTO" block publish source/argo-prod "${SRC[@]}" --sign-key "$KEYS/agent.key" --rekor-url= -o json \
  --values-json '{"type":"argocd","url":"https://argo.acme.io","project":"payments","cluster":"eu-prod","namespace":"payments"}' 2>&1)" \
  || fail "the agent could not publish the Argo CD source argo-prod: $out"
overlap="$(reg "$PACTO" block plan source/flux-prod "${SRC[@]}" -o json \
  --values-json '{"type":"flux","cluster":"eu-prod","namespace":"payments"}' 2>/dev/null || true)"
{ [ "$(codes "$overlap")" = ApplierOverlap ] && [ -z "$(jq -r '.intentDigest // empty' <<<"$overlap")" ] \
  && jq -e '.refusals[0].message | contains("argocd argo-prod") and contains("flux flux-prod")' <<<"$overlap" >/dev/null; } \
  || fail "the Flux source over Argo CD's namespace payments was not refused ApplierOverlap naming both: $overlap"
pass "the agent's flux-prod over namespace payments of eu-prod is refused ApplierOverlap naming argocd argo-prod"

section "STEP 6 (same_codes): the same values give the same codes in A and B"
TIMING_PHASE=same_codes
V30='{"class":"team-cache-standard","sizeGi":30}'
[ -z "$(values_codes "$A_REF" "$WORK/trust-a.yaml" "$V30")" ] || fail "A refuses sizeGi 30: $(values_codes "$A_REF" "$WORK/trust-a.yaml" "$V30")"
[ "$(values_codes "$B_REF" "$WORK/trust-b.yaml" "$V30")" = ParameterOutOfRange ] \
  || fail "B does not refuse sizeGi 30 with ParameterOutOfRange through its overlay: $(values_codes "$B_REF" "$WORK/trust-b.yaml" "$V30")"
echo "  sizeGi 30: A accepts, B ParameterOutOfRange"
for row in '{"class":"team-cache-standard","sizeGi":999}=ParameterOutOfRange' '{"class":"team-cache-standard","color":"red"}=ParameterNotDeclared' \
  '{"class":"team-cache-standard","password":"hunter2"}=ParameterSensitive'; do
  values="${row%=*}" want="${row##*=}"
  a="$(values_codes "$A_REF" "$WORK/trust-a.yaml" "$values")" b="$(values_codes "$B_REF" "$WORK/trust-b.yaml" "$values")"
  { [ "$a" = "$want" ] && [ "$b" = "$want" ]; } || fail "$values: A refuses $a and B $b, want $want in both"
  echo "  $values: $want in A and in B"
done
pass "sizeGi 30 passes in A and is ParameterOutOfRange in B; 999, an unknown key and an inline secret give the same code in both"

section "STEP 7 (provision): orders consumes the imported team-cache in the guarded namespace"
TIMING_PHASE=provision
kubectl apply -f "$FIX/team-cache-crossplane/composition.yaml" >/dev/null || fail "the team-cache-standard Composition was refused"
eventually 60 kubectl apply -f "$FIX/team-cache-crossplane/xrd.yaml" >/dev/null || fail "the team-cache XRD was refused"
xrd_established() { kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/$CACHE_XR" -o json | jq -e 'any(.status.conditions[]?; .type == "Established" and .status == "True")' >/dev/null; }
eventually 60 xrd_established || fail "the team-cache XRD never read Established"
mkdir -p "$WORK/orders/environments"
printf '{}\n' > "$WORK/orders/environments/staging.yaml"
cat > "$WORK/orders/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: orders
  version: 0.1.0
  owner: {team: $APP_NS}
workload: service
configurations:
  - {name: cache, ref: "$B_REF", configuration: provisioning, required: true, values: {class: team-cache-standard, sizeGi: 15}}
environments:
  - name: staging
    file: environments/staging.yaml
YAML
# shellcheck disable=SC2034  # c and d read them (idp-catalog-lib.sh)
C_orders_0_1_0="oci://$REG_HOST/acme/orders@$(bundle "$WORK/orders" orders:0.1.0)"
# shellcheck disable=SC2034
D_orders_0_1_0="$(artifact orders 0.1.0 "$C_orders_0_1_0")"
# B's organization accepts what it consumes as idp-starter-extend.sh does:
# its CI signs the copy and the deploy artifact under the publisher rule
# delivery.publishers.registry derives, and the chart trusts that Sigstore
# beside the catalogs'.
"$SIGN_BIN" -root "$KEYS/root-org.json" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" \
  "acme/offerings/team-cache@$B_DIGEST" "acme/apps/orders@$(d orders 0.1.0)" || fail "B's CI could not sign team-cache and the orders artifact"
merge_roots "$KEYS/cluster-roots.json" "$KEYS/catalog-roots.json" "$KEYS/root-org.json"
helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/cluster-roots.json" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with the organization's trusted root did not roll out"
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter is not Ready after the upgrade"
approver carol
flux orders
cache_xr() { kubectl -n "$APP_NS" get "$CACHE_XR" orders-cache-staging -o json 2>/dev/null; }
cache_ready() { cache_xr | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null; }
has_cache_xr() { [ -n "$(cache_xr)" ]; }
cache_not_ready() { ! cache_ready; }
NEXT="$(awk -F' [|] ' '$1 == "| `NamespaceNotOwned`" { gsub(/`/, "", $3); print $3 }' "$_PACTO_ROOT/docs/refusal-reference.md" | sed 's/&lt;/</g; s/&gt;/>/g; s/&amp;/\&/g')"
# The promote verifies once orders-cache-staging reads Ready, which needs
# B's Secret: while it waits, the composite is not Ready, a hand-applied
# claim is refused and B sets the requirement up (cache_setup, run on each
# pass of settle).
CACHE_SETUP=""
cache_setup() {
  [ -z "$CACHE_SETUP" ] && has_cache_xr || return 0
  always 10 cache_not_ready || fail "orders-cache-staging read Ready before B created the Secret team-cache-access"
  if out="$(kubectl -n "$APP_NS" apply -f - 2>&1 <<YAML
apiVersion: cache.a.example/v1
kind: TeamCache
metadata: {name: hand-cache}
spec: {sizeGi: 5}
YAML
)"; then fail "a hand-applied TeamCache in $APP_NS was admitted: $out"; fi
  { grep -qF NamespaceNotOwned <<<"$out" && grep -qF -- "$NEXT" <<<"$out"; } || fail "the hand-applied TeamCache was not refused with NamespaceNotOwned and its next step: $out"
  pass "orders-cache-staging is in $APP_NS, not Ready while the requirement is missing; a hand-applied claim is refused: $(grep -oE 'NamespaceNotOwned.*' <<<"$out" | head -1 | cut -c1-120)"
  section "STEP 8 (setup): B sets the requirement up with its own credentials"
  TIMING_PHASE=setup
  steps="$(reg "$PACTO" block get "$B_REF" --setup generic 2>&1)" || fail "pacto block get --setup generic failed: $steps"
  grep -q 'team-cache-access' <<<"$steps" || fail "the setup steps do not name the Secret team-cache-access: $steps"
  kubectl -n "$APP_NS" create secret generic team-cache-access --from-literal=key="$(openssl rand -hex 16)" >/dev/null \
    || fail "B could not create team-cache-access"
  CACHE_SETUP=1
}
SETTLE_EACH=cache_setup deliver orders 0.1.0
[ -n "$CACHE_SETUP" ] || fail "orders 0.1.0 concluded before its promote wrote orders-cache-staging in $APP_NS"
provisioned orders 0.1.0 >/dev/null
eventually 120 cache_ready || fail "orders-cache-staging never read Ready after the setup: $(cache_xr | jq -c .status)"
rm -rf "$WORK/b-copy"
pulled="$(reg "$PACTO" pull "$B_REF" -o "$WORK/b-copy" --verify-key "$KEYS/a.pub" 2>&1)" || fail "A's signature does not verify on B's copy: $pulled"
A_KEY_LINE="$(sed -n 2p "$KEYS/a.key")"
! grep -rqF -e "$A_KEY_LINE" -e "$A_CI" -e "$REG_HOST/a/" "$WORK/b-copy" || fail "B's copy holds A's key, CI identity or registry: $(grep -rlF -e "$A_KEY_LINE" -e "$A_CI" -e "$REG_HOST/a/" "$WORK/b-copy")"
pass "the setup steps name team-cache-access; with B's own Secret orders-cache-staging reads Ready; A's signature verifies on B's copy, which holds nothing of A's"

section "STEP 9 (upgrade): a breaking change needs a major, and both sides grade it alike"
TIMING_PHASE=upgrade
for v in 1.1.0 2.0.0; do
  version_of "$WORK/team-cache-$v" "$v"
done
reg "$PACTO" push "oci://$REG_HOST/a/offerings/team-cache:1.1.0" -p "$WORK/team-cache-1.1.0" --sign-key "$KEYS/a.key" >/dev/null 2>&1 \
  || fail "A could not push team-cache 1.1.0"
if report="$(reg "$PACTO" block test "oci://$REG_HOST/a/offerings/team-cache:1.1.0@$(digest_at a/offerings/team-cache 1.1.0)" -o json 2>/dev/null)"; then
  fail "pacto block test passed team-cache 1.1.0, which breaks consumers within major 1: $report"
fi
jq -e '[.Checks[] | select(.Check == 7)][0] | .Verdict == "failed" and any(.Refusals[]; .code == "VersionBumpRequired")' <<<"$report" >/dev/null \
  || fail "check 7 did not fail team-cache 1.1.0 with VersionBumpRequired: $report"
echo "  VersionBumpRequired: $(jq -r '[.Checks[] | select(.Check == 7)][0].Refusals[0].message' <<<"$report")"
reg "$PACTO" push "oci://$REG_HOST/a/offerings/team-cache:2.0.0" -p "$WORK/team-cache-2.0.0" --sign-key "$KEYS/a.key" >/dev/null 2>&1 \
  || fail "A could not push team-cache 2.0.0"
A_GRADE="$(reg "$PACTO" diff "oci://$REG_HOST/a/offerings/team-cache:1.0.0" "oci://$REG_HOST/a/offerings/team-cache:2.0.0" --output-format json 2>/dev/null | jq -r .classification || true)"
[ "$A_GRADE" = BREAKING ] || fail "pacto diff in A grades 1.0.0 -> 2.0.0 $A_GRADE, want BREAKING"
up="$(plan_b offering/team-cache --start "import:$REG_HOST/a/offerings/team-cache:2.0.0" --registry "$REG_HOST/acme/offerings")"
[ "$(jq -r '.grade // empty' <<<"$up")" = "$A_GRADE" ] || fail "B's import plan of 2.0.0 grades $(jq -r '.grade // "nothing"' <<<"$up"), A's pacto diff $A_GRADE: $up"
pass "A's 1.1.0 fails check 7 with VersionBumpRequired; 2.0.0 grades $A_GRADE in A's pacto diff and in B's import plan"

section "STEP 10 (federation): a parent's fleet-read token reads B's federation answer and writes nothing"
TIMING_PHASE=federation
# B's operator mints the token into the Secret the chart names and renews it
# (E87); a parent reads it through whatever syncs its Secrets.
helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set dashboard.auth.tokenSignIn.fleetReadSecret=pacto-fleet-read \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with dashboard.auth.tokenSignIn.fleetReadSecret did not roll out"
# The upgrade replaces the dashboard Pod, which ends its port-forward.
kill "$DASH_PF_PID" 2>/dev/null || true
wait_ready pacto-dashboard 180s >/dev/null || fail "the dashboard never rolled out after the upgrade"
DASH_PF_PID="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)" || fail "the dashboard port-forward did not come back after the upgrade"
minted_token() { kubectl -n "$NS" get secret pacto-fleet-read -o jsonpath='{.data.token}' 2>/dev/null | base64 -d 2>/dev/null; }
minted() { [ -n "$(minted_token)" ] && kubectl -n "$NS" get secret pacto-fleet-read -o jsonpath='{.metadata.annotations.pacto\.trianalab\.io/expires-at}' | grep -q .; }
eventually 120 minted || fail "B's operator minted no fleet-read token into Secret pacto-fleet-read: $(kubectl -n "$NS" get secret pacto-fleet-read -o yaml 2>&1 | head -20)"
FED_TOKEN="$(minted_token)"
DASH="http://127.0.0.1:${LOCAL_DASH_PORT}"
fed_answer() { curl -fsS --max-time 30 -H "Authorization: Bearer $FED_TOKEN" "$DASH/api/fleet/federation"; }
fed_reads() { fed_answer | jq -e 'has("asOf") and has("completeness") and (.services | type == "array")' >/dev/null; }
eventually 60 fed_reads || fail "the fleet-read token did not read B's federation answer: $(fed_answer 2>&1 | head -c 1000)"
http_code() { curl -s -o /dev/null -w '%{http_code}' --max-time 30 -X POST -H "Authorization: Bearer $FED_TOKEN" -H 'Content-Type: application/json' -d '{}' "$DASH$1"; }
[ "$(http_code /api/fleet/federation)" = 405 ] || fail "a POST to /api/fleet/federation with the fleet-read token answered $(http_code /api/fleet/federation), want 405"
[ "$(http_code /api/block/plan)" = 401 ] || fail "a POST to /api/block/plan with the fleet-read token answered $(http_code /api/block/plan), want 401"
fed_tools="$(mcp_rpc "$MCP" "$FED_TOKEN" tools/list '{}' | jq -c '[.result.tools[]?.name]')"
jq -e 'index("pacto_fleet_status") != null and index("pacto_block_publish") == null' <<<"$fed_tools" >/dev/null \
  || fail "B's /mcp lists the fleet-read token $fed_tools, want the fleet tools and no write tool"
pass "the fleet-read token reads B's federation answer ($(fed_answer | jq -r .completeness)); a POST there is 405, /api/block/plan asks for a sign-in and /mcp lists it no write tool"

kill "$REG_PF_PID" "$DASH_PF_PID" 2>/dev/null || true
echo
echo "PLATFORM SHARE BLOCKS PASS"
