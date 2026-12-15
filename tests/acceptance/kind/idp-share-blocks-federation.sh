#!/usr/bin/env bash
# Kind acceptance for federation with a second installation (#637, E68): a
# parent installation provisions a child through its pacto offering, the
# child imports the parent's catalog, the parent reads the child's fleet with
# the fleet-read token the child's operator mints, and that token writes
# nothing.
#
# Two kind clusters, one operator each (one installation per cluster: the
# CRDs and admission policies are cluster-scoped). The parent is the profile
# platform cluster idp-starter.sh installs ($CLUSTER), with the starter
# catalog seeded. The child is ${CLUSTER}-fed-child: the parent's pacto
# offering installs this build's operator chart there through Flux, read
# from the parent's in-cluster registry at the digest it was pushed with
# (the published composition reads the released chart from ghcr.io), with
# this build's images loaded under the names the chart defaults to.
#
# The parent reads the child the way an operator-mounted pacto-installation
# source does: a pacto dashboard on the runner with the data source block
# published in the parent's registry and the token in
# PACTO_FEDERATION_TOKEN_FED_CHILD, bound to its host by
# PACTO_FEDERATION_HOST_FED_CHILD and trusted through a detection file that
# names the signing key for kind source. A source URL is https only, so the
# child's port-forwarded dashboard is served behind tlsfront with a
# certificate for localhost, signed by a CA the parent trusts.
#
# It proves, in this order:
#   1. parent: profile platform with the starter catalog seeded and the
#      pacto offering's Configuration Healthy; the parent signs a catalog
#      listing team-cache;
#   2. child: a provision Operation of the parent's service fleet installs the
#      child through the pacto offering; the PactoInstallation reads Ready,
#      names the child's endpoint, and its HelmRelease is suspended (the
#      parent stops reconciling); the child's team upgrades its own release
#      to mint the fleet-read token and read the parent's catalog;
#   3. import: pacto block list --source catalogs with the child's trust
#      lists names team-cache trusted, and the child's blocks ConfigMap
#      names the parent's catalog;
#   4. read: the parent publishes a pacto-installation source for the child
#      and GET /api/fleet/installations?installation=fed-child answers the
#      child's services available, with asOf and the child's own
#      completeness;
#   5. unreachable: with the child out of reach the parent's answer is
#      partial and names the child, never an empty list;
#   6. read_only: on the child's dashboard the fleet-read token's POST to
#      /api/fleet/federation is 405, /api/block/plan asks for a sign-in and
#      /mcp lists it no write tool.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-federation}"
LOCAL_REG_PORT=5711
LOCAL_CHILD_PORT=5712
LOCAL_FRONT_PORT=5713
LOCAL_PARENT_PORT=5714
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FIX="$(cd "$(dirname "$0")" && pwd)/fixtures"
CHILD="${CLUSTER}-fed-child"
CHILD_NS=pacto-operator-system # where the pacto offering installs the child
P_CI="https://github.com/p/platform/.github/workflows/catalog.yml@refs/heads/main"
GH_ISSUER=https://token.actions.githubusercontent.com
XR_NAME=fleet-child-staging
KC_CHILD=""
FRONT_PID=""
PARENT_PID=""

# ck ARGS... — kubectl against the child cluster.
ck() { kubectl --kubeconfig "$KC_CHILD" "$@"; }
dump_fed() {
  echo "--- the PactoInstallation, its Flux objects and the child ---"
  kubectl -n "$APP_NS" get "pactoinstallations.$GROUP" -o yaml || true
  kubectl -n "$APP_NS" get ocirepositories,helmreleases -o yaml || true
  kubectl -n flux-system logs deploy/helm-controller --tail=200 || true
  [ -z "$KC_CHILD" ] || { ck -n "$CHILD_NS" get deploy,pods,secrets -o wide || true; ck -n "$CHILD_NS" logs deploy/pacto-operator --tail=200 || true; }
  echo "--- the parent's dashboard ---"
  tail -n 100 "${WORK:-/nonexistent}/parent-dashboard.log" 2>/dev/null || true
}
teardown() { kind delete cluster --name "$CHILD" >/dev/null 2>&1 || true; delete_cluster; }
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; dump_fed; }; for p in $FRONT_PID $PARENT_PID; do kill "$p" 2>/dev/null || true; done; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT

section "STEP 1 (parent): profile platform with the starter catalog seeded and a signed catalog"
TIMING_PHASE=parent
idp_starter_install
idp_starter_platform
# The pacto offering's HelmRelease runs as pacto-composition-installer of
# the XR's namespace, which the chart renders for the namespaces it lists,
# and Crossplane composes Flux's kinds once the platform team grants them.
helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set "platform.compositionInstaller.namespaces[0]=$APP_NS" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with platform.compositionInstaller.namespaces did not roll out"
kubectl apply -f - >/dev/null <<'YAML'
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
# This build's operator chart, in the parent's registry; the pacto
# composition reads it there at the digest it was pushed with.
TGZ="$(package_chart "$PACTO_CHART")"
pushed="$(helm push "$TGZ" "oci://$LREG/charts" --plain-http 2>&1)" || fail "helm push of the operator chart failed: $pushed"
CHART_DIGEST="$(awk '/^Digest:/ {print $2}' <<<"$pushed")"
[[ "$CHART_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || fail "helm push printed no chart digest: $pushed"
rm -rf "$WORK/starter-fed" && cp -R "$_PACTO_ROOT/catalog/starter" "$WORK/starter-fed"
# The pacto offering binds the helm adapter of the pacto interface, whose
# Composition renders the chart; the legacy package keeps its own copy.
for comp in "$WORK/starter-fed/adapters/pacto/helm/crossplane/composition-pacto-helm.yaml" \
  "$WORK/starter-fed/crossplane/pacto/composition-pacto-installation.yaml"; do
  perl -pi -e 's|^(\s*)url: oci://ghcr\.io/trianalab/pacto/charts/pacto-operator$|$1url: oci://'"$REG_HOST"'/charts/pacto-operator\n$1insecure: true|; s|ref: \{digest: sha256:[0-9a-f]{64}\}|ref: {digest: '"$CHART_DIGEST"'}|' "$comp"
  grep -q "$CHART_DIGEST" "$comp" || fail "the pacto composition copy $comp does not read the pushed chart"
  # The catalog passes no profile to the chart it pins (6.6.0 takes none);
  # this build's chart takes the claim's (or its settings') profile, and
  # names default govern.
  perl -pi -e 's|\{\{- \$_ := unset \$values "profile" \}\}|{{- \$p := toString (dig "profile" (toString \$spec.profile) \$values) }}{{- if eq \$p "default" }}{{ \$p = "govern" }}{{ end }}{{- \$_ := set \$values "profile" \$p }}|' "$comp"
  # shellcheck disable=SC2016  # the template text, never expanded
  grep -qF '$p = "govern"' "$comp" || fail "the pacto composition copy $comp does not map the profiles to this build's chart"
done
PACK="$(IDP_CATALOG_DIR="$WORK/starter-fed" idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
idp_catalog_up "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$KEYS/org.key"
idp_configurations "$WORK/catalog-plan.json" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed"
CFG_COUNT="$(idp_configurations "$WORK/catalog-plan.json" | grep -c '^kind: Configuration$')"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e --argjson n "$CFG_COUNT" '(.items | length) == $n and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the starter Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/pactoinstallations.$GROUP" --timeout=120s >/dev/null \
  || fail "the PactoInstallation XRD never read Established"
ed25519_key "$KEYS" p
reg "$PACTO" push "oci://$REG_HOST/p/offerings/team-cache:1.0.0" -p "$FIX/team-cache" --sign-key "$KEYS/p.key" >/dev/null 2>&1 \
  || fail "the parent could not push team-cache 1.0.0 signed with its key"
P_PACK="$(pack_push p/catalogs/parent parent team-cache "$REG_HOST/p/offerings/team-cache@$(digest_at p/offerings/team-cache 1.0.0)")"
"$SIGN_BIN" -root "$KEYS/root-p.json" -registry "$LREG" -subject "$P_CI" -repository https://github.com/p/platform "p/catalogs/parent@$P_PACK" \
  || fail "the parent's CI could not sign its catalog"
pass "the parent runs profile platform with the pacto offering served ($CHART_DIGEST) and its CI signed catalog parent ($P_PACK)"

section "STEP 2 (child): the parent provisions the child through its pacto offering"
TIMING_PHASE=child
# kind writes the new cluster into $KUBECONFIG and makes it current: the
# child gets its own file, so kubectl keeps reaching the parent.
KC_CHILD="$(mktemp)"
KUBECONFIG="$KC_CHILD" infra "create kind cluster $CHILD" kind create cluster --name "$CHILD" --wait 90s
# The chart pulls its operator image by the name it defaults to, at its
# appVersion: this build's image, loaded under that name, is what runs.
APP_VER="$(awk '$1 == "appVersion:" { gsub(/"/, "", $2); print $2 }' "$PACTO_CHART/Chart.yaml")"
CHILD_OP_IMG="ghcr.io/trianalab/pacto/operator:$APP_VER"
docker tag "$OP_IMG" "$CHILD_OP_IMG"
CLUSTER="$CHILD" infra "load the images into the child" load_images "$CHILD_OP_IMG" "$DASH_IMG"
ck create namespace child-registry >/dev/null
KUBECONFIG="$KC_CHILD" NS=child-registry CLUSTER="$CHILD" install_registry >/dev/null
# The parent's provider adapter reads the child's settings block from the
# child's registry, so the registry answers on the child node's address,
# which the child's pods and the parent's (one kind network) both reach.
ck -n child-registry patch svc pacto-registry -p '{"spec":{"type":"NodePort"}}' >/dev/null \
  || fail "could not expose the child's registry on its node"
CHILD_REG_HOST="$(ck get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}'):$(ck -n child-registry get svc pacto-registry -o jsonpath='{.spec.ports[0].nodePort}')"
# helm-controller impersonates the installer in the child, which the
# child's cluster-admin binds (the offering's setup steps), through the
# child's kubeconfig in a Secret of the XR's namespace.
ck create clusterrolebinding pacto-parent-installer --clusterrole=cluster-admin --serviceaccount="$APP_NS:pacto-composition-installer" >/dev/null
kind get kubeconfig --internal --name "$CHILD" > "$WORK/child.kubeconfig"
kubectl -n "$APP_NS" create secret generic fed-child-kubeconfig --from-file=value="$WORK/child.kubeconfig" >/dev/null
PACTO_REF="$(ref pacto)"
mkdir -p "$WORK/fleet/environments"
printf '{}\n' > "$WORK/fleet/environments/staging.yaml"
cat > "$WORK/fleet/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: fleet
  version: 0.1.0
  owner: {team: $APP_NS}
workload: service
configurations:
  - name: child
    ref: "$PACTO_REF"
    configuration: provisioning
    required: true
    values: {profile: default, registry: "$CHILD_REG_HOST/child", cluster: {kubeconfigRef: fed-child-kubeconfig}}
environments:
  - name: staging
    file: environments/staging.yaml
YAML
# shellcheck disable=SC2034  # c and d read them (idp-catalog-lib.sh)
C_fleet_0_1_0="oci://$REG_HOST/acme/fleet@$(bundle "$WORK/fleet" fleet:0.1.0)"
# shellcheck disable=SC2034
D_fleet_0_1_0="$(artifact fleet 0.1.0 "$C_fleet_0_1_0")"
# The pacto offering, its interface and adapters, and the deploy artifact,
# accepted the same way.
FED_SIGN=("acme/pacto@$(digest_at acme/pacto "$(entry_version offering pacto)")" "acme/apps/fleet@$(d fleet 0.1.0)")
mapfile -t -O "${#FED_SIGN[@]}" FED_SIGN < <(canonical_refs pacto)
idp_trust_ci "${FED_SIGN[@]}"
approver carol
flux fleet
deliver fleet 0.1.0
P_FLEET="$(provisioned fleet 0.1.0)"
eventually 300 xr_ready pactoinstallations "$XR_NAME" \
  || fail "the PactoInstallation $XR_NAME never read Ready: $(xr pactoinstallations "$XR_NAME" | jq -c .status)"
ENDPOINT="$(xr pactoinstallations "$XR_NAME" | jq -r '.status.endpoint // empty')"
[ -n "$ENDPOINT" ] || fail "the PactoInstallation names no endpoint: $(xr pactoinstallations "$XR_NAME" | jq -c .status)"
suspended() { [ "$(kubectl -n "$APP_NS" get helmreleases.helm.toolkit.fluxcd.io "$XR_NAME-pacto" -o jsonpath='{.spec.suspend}')" = true ]; }
eventually 60 suspended || fail "the HelmRelease $XR_NAME-pacto was never suspended once the child read Ready"
ck -n "$CHILD_NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null || fail "the child's operator is not Available"
pass "$P_FLEET installed the child through the pacto offering: $XR_NAME is Ready (endpoint $ENDPOINT) and the parent stopped reconciling it"
# The child governs itself: its team shares its fleet with the parent and
# reads the parent's catalog with the parent's key.
{ echo "publishers:"; echo "  - key: |"; sed 's/^/      /' "$KEYS/p.pub"; } > "$WORK/trust-child.yaml"
cat >> "$WORK/trust-child.yaml" <<YAML
catalogs:
  - {name: parent, ref: "$REG_HOST/p/catalogs/parent:1.0.0", identity: "$P_CI", issuer: "$GH_ISSUER"}
YAML
{ echo "blocks:"; sed 's/^/  /' "$WORK/trust-child.yaml"; } > "$WORK/child-blocks.yaml"
# The child takes its release over from the parent's helm-controller, which
# applied it server-side: its fields are the child's now (--force-conflicts).
helm --kubeconfig "$KC_CHILD" upgrade pacto-operator "$PACTO_CHART" -n "$CHILD_NS" --reuse-values -f "$WORK/child-blocks.yaml" --force-conflicts \
  --set dashboard.auth.tokenSignIn.fleetReadSecret=pacto-fleet-read --set "insecureRegistries[0]=$CHILD_REG_HOST" \
  --wait --timeout 300s >/dev/null || fail "the child's own helm upgrade did not roll out"
minted_token() { ck -n "$CHILD_NS" get secret pacto-fleet-read -o jsonpath='{.data.token}' 2>/dev/null | base64 -d 2>/dev/null; }
minted() { [ -n "$(minted_token)" ]; }
eventually 120 minted || fail "the child's operator minted no fleet-read token into Secret pacto-fleet-read"
FED_TOKEN="$(minted_token)"
pass "the child upgraded its own release: its operator minted the fleet-read token into pacto-fleet-read"

section "STEP 3 (import): the child lists the parent's catalog as trusted"
TIMING_PHASE=import
ck -n "$CHILD_NS" get configmap pacto-operator-blocks -o jsonpath='{.data.blocks\.yaml}' | grep -q "$P_CI" \
  || fail "the child's ConfigMap pacto-operator-blocks does not name the parent's catalog"
listed="$(reg "$PACTO" block list --source catalogs --trust-file "$WORK/trust-child.yaml" --trusted-root "$KEYS/root-p.json" -o json 2>&1)" \
  || fail "pacto block list --source catalogs failed with the child's trust lists: $listed"
jq -e 'any(.blocks[]; .name == "team-cache" and .catalog == "parent" and .trust == "trusted")' <<<"$listed" >/dev/null \
  || fail "team-cache is not listed trusted from the parent's catalog: $listed"
pass "with the child's trust lists, team-cache is listed trusted from catalog parent"

section "STEP 4 (read): the parent reads the child's fleet with the fleet-read token"
TIMING_PHASE=read_child
ck create namespace orders --dry-run=client -o yaml | ck apply -f - >/dev/null
ck apply -f - >/dev/null <<'YAML'
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: orders, namespace: orders}
spec:
  contractRef:
    inline: |
      pactoVersion: '2.0'
      service: {name: orders, version: 1.0.0, owner: {team: orders}}
  target: {workloadRef: {name: orders, kind: Deployment}}
YAML
KUBECONFIG="$KC_CHILD" NS="$CHILD_NS" wait_managed_ready pacto-dashboard 180s >/dev/null
CHILD_PF_PID="$(KUBECONFIG="$KC_CHILD" NS="$CHILD_NS" pf "$LOCAL_CHILD_PORT" svc/pacto-dashboard 3000)" || fail "the child's dashboard port-forward never answered"
CHILD_DASH="http://127.0.0.1:$LOCAL_CHILD_PORT"
child_answer() { curl -fsS --max-time 30 -H "Authorization: Bearer $FED_TOKEN" "$CHILD_DASH/api/fleet/federation"; }
e2e_ca "$KEYS" fed-ca 30
e2e_leaf "$KEYS" fed-ca fed-front localhost
(cd "$_PACTO_ROOT" && go build -o "$WORK/tlsfront" ./tests/acceptance/kind/tlsfront) || fail "building tlsfront failed"
"$WORK/tlsfront" -listen "127.0.0.1:$LOCAL_FRONT_PORT" -to "$CHILD_DASH" -cert "$KEYS/fed-front.crt" -key "$KEYS/fed-front.key" >"$WORK/tlsfront.log" 2>&1 &
FRONT_PID=$!
front_up() { curl -s -o /dev/null --max-time 5 --cacert "$KEYS/fed-ca.crt" "https://localhost:$LOCAL_FRONT_PORT/"; }
eventually 20 front_up || fail "tlsfront never answered on https://localhost:$LOCAL_FRONT_PORT: $(cat "$WORK/tlsfront.log")"
ed25519_key "$KEYS" fed
printf 'sources:\n  allowedHosts: [localhost]\n' > "$WORK/trust-sources.yaml"
SOURCE_VALUES="$(jq -nc --arg u "https://localhost:$LOCAL_FRONT_PORT" '{type: "pacto-installation", url: $u, token: {secretKeyRef: {name: "fed-child-token", key: "token"}}}')"
out="$(reg "$PACTO" block publish source/fed-child --registry "$REG_HOST/acme" --trust-file "$WORK/trust-sources.yaml" \
  --sign-key "$KEYS/fed.key" --rekor-url= -o json --values-json "$SOURCE_VALUES" 2>&1)" || fail "the parent could not publish the pacto-installation source fed-child: $out"
# The parent reads a source only when its installation trusts who signed it
# for kind source and lists its host in sources.allowedHosts: the runner's
# dashboard reads both from a detection file, as an operator advertises
# them. The token reaches the reader as the env the operator fills from the
# source's secretKeyRef, bound to the host a person approved it for.
# ponytail: the file reads stale (and holds every source) 15 minutes after
# asOf; the steps below finish well inside that.
jq -n --rawfile k "$KEYS/fed.pub" '{schemaVersion: "1", asOf: (now | todate), installation: {registry: "", blocks: {publishers: [{key: $k, kinds: ["source"]}],
  sources: {allowedHosts: ["localhost"]}}}}' >"$WORK/parent-detected.json"
( cd "$WORK" && exec env HTTP_PROXY="http://$LREG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" \
    PACTO_FEDERATION_TOKEN_FED_CHILD="$FED_TOKEN" PACTO_FEDERATION_HOST_FED_CHILD="localhost:$LOCAL_FRONT_PORT" SSL_CERT_FILE="$KEYS/fed-ca.crt" \
    "$PACTO" dashboard --no-cache --port "$LOCAL_PARENT_PORT" --registry "$REG_HOST/acme" --detected "$WORK/parent-detected.json" ) >"$WORK/parent-dashboard.log" 2>&1 &
PARENT_PID=$!
PARENT="http://127.0.0.1:$LOCAL_PARENT_PORT"
installations() { curl -fsS --max-time 30 "$PARENT/api/fleet/installations$1"; }
# The parent relays the child's own completeness, as the child answers it.
child_read() {
  local own
  own="$(child_answer | jq -r .completeness)" || return 1
  installations '?installation=fed-child' | jq -e --arg c "$own" '.items[0] | .name == "fed-child" and .status == "available" and (.error == null)
    and (.asOf | length > 0) and .completeness == $c and ([.domains[]?.services[]?.name] | index("orders") != null)' >/dev/null
}
eventually 100 child_read || fail "the parent did not read the child's fleet: $(installations '?installation=fed-child' 2>&1 | head -c 2000); the child answers $(child_answer 2>&1 | head -c 1000)"
pass "GET /api/fleet/installations?installation=fed-child: the child's services (orders) available, asOf $(installations '?installation=fed-child' | jq -r '.items[0].asOf'), completeness $(installations '?installation=fed-child' | jq -r '.items[0].completeness')"

section "STEP 5 (unreachable): an unreachable child is partial and named, never empty"
TIMING_PHASE=unreachable
kill "$FRONT_PID" 2>/dev/null || true
FRONT_PID=""
child_unread() {
  installations "" | jq -e '.completeness == "partial" and any(.items[]; .name == "fed-child" and .status != "available" and .completeness == "partial"
    and (.error.message | contains("fed-child")))' >/dev/null
}
eventually 100 child_unread || fail "the unreachable child is not partial and named: $(installations "" 2>&1 | head -c 2000)"
pass "with the child out of reach, the parent's answer is partial: $(installations "" | jq -r '[.items[] | select(.name == "fed-child") | .error.message][0]')"

section "STEP 6 (read_only): the fleet-read token writes nothing on the child"
TIMING_PHASE=read_only
http_code() { curl -s -o /dev/null -w '%{http_code}' --max-time 30 -X POST -H "Authorization: Bearer $FED_TOKEN" -H 'Content-Type: application/json' -d '{}' "$CHILD_DASH$1"; }
[ "$(http_code /api/fleet/federation)" = 405 ] || fail "a POST to /api/fleet/federation with the fleet-read token answered $(http_code /api/fleet/federation), want 405"
[ "$(http_code /api/block/plan)" = 401 ] || fail "a POST to /api/block/plan with the fleet-read token answered $(http_code /api/block/plan), want 401"
fed_tools="$(mcp_rpc "$CHILD_DASH/mcp" "$FED_TOKEN" tools/list '{}' | jq -c '[.result.tools[]?.name]')"
jq -e 'index("pacto_fleet_status") != null and index("pacto_block_publish") == null' <<<"$fed_tools" >/dev/null \
  || fail "the child's /mcp lists the fleet-read token $fed_tools, want the fleet tools and no write tool"
pass "the fleet-read token: a POST to /api/fleet/federation is 405, /api/block/plan asks for a sign-in and /mcp lists it no write tool"

kill "$REG_PF_PID" "$CHILD_PF_PID" 2>/dev/null || true
echo
echo "PLATFORM FEDERATION PASS"
