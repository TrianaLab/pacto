#!/usr/bin/env bash
# shellcheck disable=SC2329 # poll helpers are invoked by name, which shellcheck cannot see
# Kind acceptance for Pacto on a platform that already runs its own Crossplane
# (#452, plan BF): the platform team installed upstream Crossplane, its own
# Functions, its own XRD and Compositions and runs services whose XRs are in
# use before Pacto exists. Pacto infers an offering from that API, a person
# accepts it, Pacto provisions through the existing Composition, and Pacto
# leaves without taking any of it along. Pacto never installs, upgrades or
# changes Crossplane, the XRD or the Compositions.
#
# The platform before Pacto (fixtures/brownfield): upstream Crossplane from the
# chart the operator chart vendors (files/crossplane, the image
# PACTO_CROSSPLANE_IMAGE), applied by the platform team into crossplane-system
# with kubectl, never through platform.crossplane.install; the Functions
# function-patch-and-transform and function-auto-ready pinned by digest; the
# XRD xpostgreses.platform.acme.io (v2, namespaced, a bounded storageGi, no
# Pacto annotation) with the Compositions pg-small and pg-large composing the
# connection Secret <name>-conn keyed username for user (no cloud); Argo CD core
# reading Applications in team-billing; and in team-shop the services orders
# (its pod reads orders-db-conn) and invoices with their XRs orders-db and
# invoices-db, Ready. The API server logs every write (audit_kind_config).
#
# It proves against the cluster, in this order:
#   1. platform_before_pacto: Crossplane, both Functions, the XRD, both
#      Compositions and both XRs are Ready and orders runs on its connection
#      Secret; no Pacto object exists. The uid and generation of the
#      Crossplane Deployment, the XRD, the Compositions and the XRs are
#      recorded;
#   2. install_observe: helm install with profile observe and
#      platform.crossplane.install false renders no Crossplane object, the
#      detected crossplane row reads Crossplane v2.4.3 "found, not installed
#      by Pacto", and the audit log holds no write by a ServiceAccount of the
#      release namespace outside it (assert_no_foreign_writes);
#   3. inferred_offering: the XRD is the inferred offering xpostgres
#      (pacto fleet offerings --inferred), its provisioning schema read from
#      the XRD (storageGi 10..500, the classes pg-large and pg-small, every
#      object closed); orders-db and invoices-db read as its resources
#      (observed, Ready) and orders joins orders-db through the connection
#      Secret in its pod spec; the dashboard's GET /api/fleet/entities and MCP
#      pacto_fleet_entities list the same inferred offerings;
#   4. accept_offering: the organization publishes the canonical postgresql
#      interface; carol, a person who logs in to the organization's private
#      Sigstore, accepts xpostgres as the adapter acme-xpostgres of it
#      (acceptedAs: adapter, pacto block plan adapter/... --start inferred:)
#      with the platform team as owner: the draft maps keyMap user ->
#      username, small -> pg-small, large -> pg-large and notes
#      ADAPTER_PARTIAL_COVERAGE for medium; no declared offering exists for
#      the XRD, xpostgres reads accepted as an adapter and no Crossplane
#      object changed (uid and generation of the XRD, the Compositions and
#      the XRs);
#   5. map_interface: carol runs the adapter's live leg with her own kube
#      credentials and attaches the proof as an attester (attests:
#      [adapter]), and binds it in staging in the organization's postgresql
#      offering; orders-db and invoices-db read under postgresql, the XRD and
#      the Compositions unchanged;
#   6. govern_provision: helm upgrade to profile govern (still
#      platform.crossplane.install false) runs no Crossplane adapter and
#      installs no Crossplane; then profile platform (the level that
#      provisions): a server-side dry run of platform.crossplane.install=true
#      is refused because Crossplane is already installed, and with
#      platform.crossplane.install false the adapter runs. billing names the
#      organization's postgresql offering in configurations[].ref; values
#      outside the core's bounds are refused with ParameterOutOfRange, a
#      medium consumer with ClassNotOffered and an unknown extension key with
#      ParameterNotDeclared; the provision Operation of billing 0.1.0, which
#      reaches the labelled Argo CD Application through the Stage's first
#      promote (the Application names no version until the promoter writes
#      one, so Pacto owns the pointer from the start), creates
#      billing-database-staging
#      through acme-xpostgres and the platform's pg-small with the offering
#      gate passing, it reads Ready, billing's pod reads user from the
#      platform's username key (secretKeyRef, as the keyMap names it) and
#      pacto fleet entity reads the resource Ready and signed. billing 0.1.0,
#      then 0.2.0 and 0.3.0, each asking for more storage, move the version
#      the documented way: acme's release workflow signs each deploy artifact,
#      the Stage's registry watch publishes it, the promoter promotes it at
#      auto-nonbreaking and writes its digest on the Application's
#      spec.source.targetRevision (admission refuses any direct edit of that
#      pointer), and the promoter raises the provision of the revision that
#      now runs. After the platform team edits pg-small the provision of
#      0.2.0 is refused with AdapterNotConformant and the drift, and once the
#      trust names dave, not carol, as the attester, carol's proof is signed
#      by an untrusted identity and the provision of 0.3.0 is refused with
#      AdapterNotConformant;
#   7. leave_clean: helm uninstall; Crossplane, the XRD, both Compositions
#      and the three XRs (the one Pacto provisioned too) are there and Ready
#      with the uid and generation they had, and the audit log holds no write
#      by a ServiceAccount of the release or delivery namespace to
#      crossplane-system or to a Crossplane package or definition.

set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-brownfield}"
NS=pacto-system
DNS=pacto-delivery
XNS=crossplane-system
REG_NS=acme-registry
SHOP_NS=team-shop
ARGO_NS=argocd
REL=pacto-operator
DETECTED=pacto-operator-detected
ADAPTER=pacto-operator-crossplane-adapter
REG_HOST="pacto-registry.${REG_NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5711
LOCAL_DASH_PORT=5712
LOCAL_EV_PORT=5713
XRK=xpostgreses.platform.acme.io
GITOPS_USERS='["system:serviceaccount:argocd:argocd-application-controller","kubernetes-admin"]'
HERE="$(cd "$(dirname "$0")" && pwd)"
FIX="$HERE/fixtures/brownfield"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/argocd-lib.sh
source "$HERE/argocd-lib.sh"
# reg, digest_at, repo_tags, bundle, approver, settle, wait_prov, check_refuses.
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$HERE/idp-catalog-lib.sh"
APP_NS=team-billing # after idp-catalog-lib.sh, whose helpers read it

dump_brownfield() {
  echo "--- XRs, XRD, Compositions and Functions ---"
  kubectl get "$XRK" -A -o yaml || true
  kubectl get compositeresourcedefinitions.apiextensions.crossplane.io,compositions.apiextensions.crossplane.io,functions.pkg.crossplane.io -o wide || true
  echo "--- stages + operations ($APP_NS) ---"
  kubectl -n "$APP_NS" get stages,operations,applications -o yaml || true
  echo "--- logs deploy/$ADAPTER, the promoter and Crossplane ---"
  kubectl -n "$NS" logs "deploy/$ADAPTER" --tail=300 || true
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
  kubectl -n "$XNS" logs deploy/crossplane --tail=200 || true
}
PIDS=()
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; for p in "${PIDS[@]}"; do kill "$p" 2>/dev/null || true; done; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_brownfield; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl go; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
WORK="$(mktemp -d)"
KEYS="$WORK/keys"
mkdir -p "$KEYS"

# --- what the run reads --------------------------------------------------------

# fingerprint — the uid and generation of the Crossplane core Deployment, the
# XRD, both Compositions and the platform's two XRs, one line each: what any
# change to their spec, or a replacement, changes.
fingerprint() {
  {
    kubectl -n "$XNS" get deploy crossplane -o json
    kubectl get "compositeresourcedefinitions.apiextensions.crossplane.io/$XRK" -o json
    kubectl get compositions.apiextensions.crossplane.io pg-small pg-large -o json | jq -c '.items[]'
    kubectl -n "$SHOP_NS" get "$XRK" orders-db invoices-db -o json | jq -c '.items[]'
  } | jq -r '"\(.kind) \(.metadata.namespace // "-")/\(.metadata.name) \(.metadata.uid) \(.metadata.generation)"'
}
xr_of() { kubectl -n "$1" get "$XRK" "$2" -o json 2>/dev/null; }
xr_is_ready() { xr_of "$1" "$2" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
detected_json() { kubectl -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null; }
crossplane_row() { detected_json | jq -c '.entries[]? | select(.kind == "crossplane")'; }
# found_row — the crossplane row reads the platform's Crossplane, found.
found_row() {
  crossplane_row | jq -e '.value == "Crossplane v2.4.3" and .completeness == "complete" and (.evidence | endswith("found, not installed by Pacto"))' >/dev/null 2>&1
}
# redetect — detection runs at start and every five minutes: a restart reads now.
# A Ready pod is not yet a new detection: the elected replica detects, and the
# new pod waits out the old one's lease first, so it waits for a detection read
# after the restart (asOf, to the second); a gate judged before then reads the
# old one.
redetect() {
  REDETECT_SINCE="$(date -u +%s)"
  kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
  eventually 60 detected_since_restart \
    || fail "the restarted operator never wrote a detection read after the restart: asOf $(detected_json | jq -r .asOf)"
}
detected_since_restart() {
  detected_json | jq -e --argjson s "$REDETECT_SINCE" \
    '(.asOf | sub("\\.[0-9]+"; "") | fromdateiso8601) >= $s' >/dev/null 2>&1
}
# no_pacto_crossplane — the release renders no Crossplane object and no
# Crossplane Deployment runs in the release namespace.
no_pacto_crossplane() {
  ! helm get manifest "$REL" -n "$NS" | grep -q 'xpkg.crossplane.io/crossplane/crossplane' \
    && [ -z "$(kubectl -n "$NS" get deploy -l app.kubernetes.io/name=crossplane -o name 2>/dev/null)" ]
}
no_adapter() { ! kubectl -n "$NS" get deploy "$ADAPTER" >/dev/null 2>&1; }
# inferred — the inferred offerings, read with the cluster's workloads (--k8s)
# so an XR's connection Secret joins the service whose pod reads it.
inferred() { reg "$PACTO" fleet offerings --inferred --k8s --discover "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --local "" --output-format json 2>/dev/null; }
inferred_has() { inferred | jq -e 'any(.offerings[]; .inferredOffering.offering == "xpostgres")' >/dev/null 2>&1; }
# audit_writes FILTER — the writes the control plane's audit log holds by a
# ServiceAccount of the release or the delivery namespace that FILTER (jq)
# selects, one compact line each.
audit_writes() {
  docker exec "${CLUSTER}-control-plane" cat /var/log/kubernetes/kube-apiserver-audit.log 2>/dev/null |
    jq -c --arg a "system:serviceaccount:$NS:" --arg b "system:serviceaccount:$DNS:" '
      select((.user.username // "") as $u | ($u | startswith($a)) or ($u | startswith($b)))
      | select(.verb as $v | ["create", "update", "patch", "delete", "deletecollection"] | index($v))
      | select('"$1"')
      | {user: .user.username, verb, group: .objectRef.apiGroup, resource: .objectRef.resource, namespace: .objectRef.namespace, name: .objectRef.name}'
}

section "create the audited cluster and build the images and pacto"
KIND_CFG="$(audit_kind_config)"
cluster_start_bg "$KIND_CFG"
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building keylesssign failed"
ensure_cluster "$KIND_CFG"
# The Functions' packages and runtime images are pulled by Crossplane in the
# cluster, by digest: Crossplane names them itself, so no load can stand in.
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${PACTO_CROSSPLANE_IMAGE%@*}"

section "STEP 1 (platform_before_pacto): the platform team's own Crossplane, API and services"
TIMING_PHASE=platform_before_pacto
for n in "$XNS" "$REG_NS" "$SHOP_NS" "$APP_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
# Upstream Crossplane as the platform team applies it: the upstream chart's
# render the operator chart vendors, with the team's own namespace and
# release name, never through Pacto's chart.
sed -e "s/xreleasenamespacex/$XNS/g" -e 's/xreleasenamex/crossplane/g' "$PACTO_CHART/files/crossplane/crossplane.yaml" > "$WORK/crossplane.yaml"
kubectl apply --server-side -f "$WORK/crossplane.yaml" >/dev/null || fail "applying upstream Crossplane failed"
kubectl -n "$XNS" rollout status deploy/crossplane --timeout=300s >/dev/null || fail "the platform's Crossplane is not Ready"
kubectl apply -f "$FIX/crossplane-rbac.yaml" -f "$HERE/fixtures/provisioning/functions.yaml" >/dev/null
# The core serves its webhook a little after the Deployment reads Ready.
eventually 60 kubectl apply -f "$FIX/xrd.yaml" >/dev/null || fail "the XRD $XRK was never accepted"
kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$XRK" --timeout=120s >/dev/null \
  || fail "the XRD $XRK never read Established"
kubectl apply -f "$FIX/compositions.yaml" >/dev/null || fail "the Compositions pg-small and pg-large were refused"
kubectl wait --for=condition=Healthy functions.pkg.crossplane.io --all --timeout=300s >/dev/null \
  || fail "the two Functions never read Healthy: $(kubectl get functions.pkg.crossplane.io -o wide)"
eventually 60 kubectl apply -f "$FIX/services.yaml" >/dev/null || fail "the platform's XRs and services were refused"
for x in orders-db invoices-db; do
  eventually 100 xr_is_ready "$SHOP_NS" "$x" || fail "the XR $SHOP_NS/$x never read Ready: $(xr_of "$SHOP_NS" "$x" | jq -c .status)"
done
kubectl -n "$SHOP_NS" rollout status deploy/orders deploy/invoices --timeout=180s >/dev/null \
  || fail "orders and invoices never ran on their connection Secrets"
# Argo CD core reading Applications in team-billing, as the platform team runs
# it: the service Pacto later provisions for ships through it.
install_argocd_core >/dev/null
kubectl -n "$ARGO_NS" patch configmap argocd-cmd-params-cm --type merge -p "{\"data\":{\"application.namespaces\":\"$APP_NS\"}}" >/dev/null
kubectl -n "$ARGO_NS" rollout restart statefulset/argocd-application-controller deploy/argocd-repo-server >/dev/null
kubectl apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: AppProject
metadata: {name: default, namespace: $ARGO_NS}
spec:
  sourceRepos: ['*']
  sourceNamespaces: [$APP_NS]
  destinations: [{server: '*', namespace: '*'}]
  clusterResourceWhitelist: [{group: '*', kind: '*'}]
---
apiVersion: v1
kind: Secret
metadata: {name: apps-billing, namespace: $ARGO_NS, labels: {argocd.argoproj.io/secret-type: repository}}
stringData: {name: billing, type: oci, url: "oci://${REG_HOST}/acme/apps/billing", insecureOCIForceHttp: "true"}
YAML
infra "roll out Argo CD's repo server" kubectl -n "$ARGO_NS" rollout status deploy/argocd-repo-server --timeout=300s
infra "roll out Argo CD's controller" kubectl -n "$ARGO_NS" rollout status statefulset/argocd-application-controller --timeout=300s
NS="$REG_NS" install_registry
REG_PF_PID="$(NS="$REG_NS" pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
PIDS+=("$REG_PF_PID")
LREG="127.0.0.1:${LOCAL_REG_PORT}"
[ -z "$(kubectl get crd -o name | grep -F pacto.trianalab.io || true)" ] || fail "a Pacto CRD exists before Pacto is installed"
BEFORE="$(fingerprint)"
pass "the platform runs Crossplane $(kubectl -n "$XNS" get deploy crossplane -o jsonpath='{.spec.template.spec.containers[0].image}'), $XRK with pg-small and pg-large, and orders-db and invoices-db Ready in use; no Pacto"

section "STEP 2 (install_observe): profile observe, platform.crossplane.install false"
TIMING_PHASE=install_observe
CHART="$(package_chart "$PACTO_CHART")"
helm install "$REL" "$CHART" -n "$NS" --create-namespace --set profile=observe --set platform.crossplane.install=false \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --wait --timeout 300s >/dev/null || fail "helm install with profile observe did not roll out"
wait_managed_ready pacto-dashboard >/dev/null || fail "the managed dashboard never became ready under profile observe"
no_pacto_crossplane || fail "the observe release rendered or runs a Crossplane: $(kubectl -n "$NS" get deploy -o name)"
eventually 60 found_row || fail "the crossplane row does not read the platform's Crossplane v2.4.3 as found: $(crossplane_row)"
pass "the crossplane row: $(crossplane_row | jq -r '"\(.value), \(.evidence)"')"
assert_no_foreign_writes "$NS"
[ "$(fingerprint)" = "$BEFORE" ] || fail "installing Pacto changed a Crossplane object: $(diff <(echo "$BEFORE") <(fingerprint) || true)"
pass "Pacto installed no Crossplane and changed none of the platform's objects"

section "STEP 3 (inferred_offering): the platform's XRD is the inferred offering xpostgres"
TIMING_PHASE=inferred_offering
eventually 180 inferred_has || fail "the XRD $XRK never became the inferred offering xpostgres: $(inferred | jq -c '[.offerings[]? | .inferredOffering], .limitations')"
FROM="$(inferred | jq -r '.offerings[] | select(.inferredOffering.offering == "xpostgres") | .from' | head -1)"
FROM="${FROM#oci://}"
[ -n "$FROM" ] || fail "the inferred xpostgres names no reference: $(inferred | jq -c .offerings)"
reg "$PACTO" pull "oci://$FROM" -o "$WORK/inferred" >/dev/null 2>&1 || fail "pacto pull $FROM failed"
SCHEMA="$WORK/inferred/configuration/provisioning.schema.json"
jq -e '.properties as $p
  | $p.class.enum == ["pg-large", "pg-small"]
  and $p.storageGi.minimum == 10 and $p.storageGi.maximum == 500
  and ([.. | objects | select(.type == "object")] | all(.additionalProperties == false))' "$SCHEMA" >/dev/null \
  || fail "the inferred schema is not the XRD's (storageGi 10..500, classes pg-large and pg-small, closed): $(jq -c . "$SCHEMA")"
pass "xpostgres is inferred from $XRK ($FROM): storageGi 10..500, classes pg-large and pg-small"
# xr_resources — the resources the inferred xpostgres row lists: orders-db and
# invoices-db in team-shop, observed and Ready, and orders joined to orders-db.
XR_RES=""
xr_resources() {
  XR_RES="$(inferred | jq -c '[.offerings[] | select(.inferredOffering.offering == "xpostgres") | .inferredOffering.resources.items[]?]')" || return 1
  jq -e --arg ns "$SHOP_NS" '
    (map(select(.namespace == $ns and .provenance == "observed" and .ready == "true") | .name) | sort) == ["invoices-db", "orders-db"]
    and any(.[]; .name == "orders-db" and any(.consumers[]?; .label | test("(^|[/:])orders$")))' <<<"$XR_RES" >/dev/null
}
eventually 60 xr_resources || fail "orders-db and invoices-db do not read as Ready resources of xpostgres with orders joined to orders-db: ${XR_RES:-none}"
pass "orders-db and invoices-db read as resources of xpostgres; orders joins orders-db through orders-db-conn: $(jq -c 'map({name, ready, consumers: [.consumers[]?.key]})' <<<"$XR_RES")"
kubectl create clusterrolebinding brownfield-viewer-view --clusterrole=view --serviceaccount="$NS:pacto-viewer" \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null
DASH_PF="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
PIDS+=("$DASH_PF")
TOKEN="$(kubectl -n "$NS" create token pacto-viewer --audience pacto-dashboard --duration 1h)"
SESSION="$(dash_token_login "$LOCAL_DASH_PORT" "$TOKEN")"
[[ -n "$SESSION" && "$SESSION" != *" "* ]] || fail "the pacto-viewer token did not sign in to the dashboard: $SESSION"
# A row's key: MCP's budget may empty the row's inferredOffering facts to
# fit one row (capped names pacto_fleet_entity for the rest), never its
# scalars.
offering_keys() { jq -c '[.. | objects | select(.inferredOffering? != null) | .key] | unique'; }
DASH_KEYS=""
MCP_KEYS=""
same_inferred() {
  DASH_KEYS="$(curl -fsS -H "Cookie: __Host-pacto-session=$SESSION" \
    "http://127.0.0.1:${LOCAL_DASH_PORT}/api/fleet/entities?kinds=offering&declaration=inferred" | offering_keys)" || return 1
  MCP_KEYS="$(mcp_tool "http://127.0.0.1:${LOCAL_DASH_PORT}/mcp" "$TOKEN" pacto_fleet_entities '{"kind":"offering","declaration":"inferred"}' | offering_keys)" || return 1
  jq -e 'any(.[]; test("xpostgres"))' <<<"$DASH_KEYS" >/dev/null && [ "$DASH_KEYS" = "$MCP_KEYS" ]
}
eventually 60 same_inferred || fail "the dashboard and MCP do not list the same inferred offerings with xpostgres: dashboard $DASH_KEYS, MCP $MCP_KEYS"
pass "GET /api/fleet/entities and pacto_fleet_entities list the same inferred offerings: $DASH_KEYS"
for x in orders-db invoices-db; do xr_is_ready "$SHOP_NS" "$x" || fail "the XR $SHOP_NS/$x stopped reading Ready"; done
pass "orders-db and invoices-db stay Ready and orders keeps reading orders-db-conn"

section "STEP 4 (accept_offering): carol accepts xpostgres as the adapter acme-xpostgres of the canonical postgresql interface"
TIMING_PHASE=accept_offering
# The organization's private Sigstore, beside the identity provider carol
# logs in to: its Fulcio gives a person's certificate only for her verified
# login. The installation trusts its root and names carol a default approver,
# so the first owner of acme-xpostgres can be set (docs/owner-setting.md).
PERSON=carol@example.com
PERSON_PW="$(openssl rand -hex 12)"
"$SIGN_BIN" -serve "$WORK/sigstore.env" -root "$KEYS/trusted_root.json" -person "$PERSON:$PERSON_PW" >"$WORK/sigstore.log" 2>&1 &
PIDS+=("$!")
eventually 20 test -s "$WORK/sigstore.env" || fail "the private Sigstore did not start: $(cat "$WORK/sigstore.log")"
# shellcheck source=/dev/null
. "$WORK/sigstore.env"
jq -n --arg iss "$OIDC_ISSUER" --arg fulcio "$FULCIO_URL" --arg tsa "$TSA_URL" --rawfile root "$KEYS/trusted_root.json" \
  '{delivery: {publishers: {trustedRoot: $root}, identities: {signers: [{issuer: $iss, clientID: "sigstore", subjects: "carol@example\\.com",
    fulcioURL: $fulcio, timestampURL: $tsa, trustedRoot: $root}]}},
    declare: {trustedRoot: $root, defaultApprovers: {bootstrap: [{name: "carol", issuer: $iss, subject: "^carol@example\\.com$"}]}}}' >"$WORK/sigstore-values.yaml"
helm upgrade "$REL" "$CHART" -n "$NS" --reuse-values -f "$WORK/sigstore-values.yaml" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade with the organization's trusted root and default approver did not roll out"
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
# The organization publishes the canonical postgresql interface with its own
# key, which the installation trusts for interfaces and adapters; carol is
# trusted to attest adapters (attests: [adapter]), and the promoter reads that
# trust from the operator's detection.
ed25519_key "$KEYS" org
reg "$PACTO" push "oci://$REG_HOST/acme/interfaces/postgresql:1.0.0" -p "$_PACTO_ROOT/catalog/starter/interfaces/postgresql" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
  || fail "pushing the canonical postgresql interface failed"
IFACE="$REG_HOST/acme/interfaces/postgresql:1.0.0@$(digest_at acme/interfaces/postgresql 1.0.0)"
jq -n --rawfile org "$KEYS/org.pub" --arg iss "$OIDC_ISSUER" \
  '{blocks: {publishers: [{key: $org, kinds: ["interface", "adapter"]}, {identity: "carol@example.com", issuer: $iss, kinds: ["adapter"], attests: ["adapter"]}]}}' >"$WORK/attester-values.yaml"
helm upgrade "$REL" "$CHART" -n "$NS" --reuse-values -f "$WORK/attester-values.yaml" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade listing the organization key and carol in blocks.publishers did not roll out"
redetect
# The draft: the platform's XRD as the adapter acme-xpostgres (acceptedAs:
# adapter), which creates no declared offering for the XRD.
AD=(block plan adapter/acme-xpostgres --start "inferred:$FROM" --implements "$IFACE" --registry "$REG_HOST/acme" --version 0.1.0
  --owner team-platform --detected "k8s:$NS/$DETECTED" "${LOGIN[@]}")
ad_plan=""
policy_read() {
  ad_plan="$(reg "$PACTO" "${AD[@]}" -o json 2>/dev/null)" && jq -e '.declare != null and ([.declare.notes[]?, .notes[]?.message] | map(select(type == "string")) | any(contains("verified owner policy")) | not)' <<<"$ad_plan" >/dev/null
}
eventually 40 policy_read || fail "pacto block plan adapter/acme-xpostgres did not plan with a verified owner policy from the target snapshots: $ad_plan"
jq -e '.files["producers.yaml"] | contains("user: username") and contains("small: pg-small") and contains("large: pg-large")' <<<"$ad_plan" >/dev/null \
  || fail "the adapter draft does not map user to username and small and large to pg-small and pg-large: $(jq -r '.files["producers.yaml"]' <<<"$ad_plan")"
jq -e '[.declare.notes[]?] | any(startswith("ADAPTER_PARTIAL_COVERAGE"))' <<<"$ad_plan" >/dev/null \
  || fail "the adapter draft does not note that the platform serves no medium: $(jq -c .declare.notes <<<"$ad_plan")"
[ "$(repo_tags acme/acme-xpostgres)" = '[]' ] || fail "planning the acceptance wrote acme/acme-xpostgres"
pass "the draft maps keyMap user -> username, small -> pg-small, large -> pg-large and notes ADAPTER_PARTIAL_COVERAGE"
# as_carol NAME ARGS... — run pacto ARGS..., a command that signs with
# carol's login, logging her in when it asks; its output is $WORK/NAME.out
# and $WORK/NAME.err.
as_carol() {
  local name="$1" pid login_url=""
  shift
  reg "$PACTO" "$@" >"$WORK/$name.out" 2>"$WORK/$name.err" &
  pid=$!
  asked() { login_url="$(grep -m1 -o "$OIDC_ISSUER/auth?[^ ]*" "$WORK/$name.err" || true)"; [ -n "$login_url" ]; }
  eventually 40 asked || fail "pacto $1 $2 did not ask carol to log in: $(cat "$WORK/$name.out" "$WORK/$name.err")"
  curl -fsS --noproxy '*' -L -u "$PERSON:$PERSON_PW" -o /dev/null "$login_url" || fail "carol could not log in for pacto $1 $2"
  wait "$pid" || fail "pacto $1 $2 $3 as carol failed: $(cat "$WORK/$name.out" "$WORK/$name.err")"
}
as_carol adapter block publish "${AD[@]:2}" --intent "$(jq -r .intentDigest <<<"$ad_plan")" -o json
tags="$(repo_tags acme/acme-xpostgres)"
jq -e 'index("0.1.0") and all(.[]; startswith("draft-") | not)' <<<"$tags" >/dev/null || fail "carol's publish did not write acme-xpostgres 0.1.0 as a version: $tags"
AD_REF="oci://$REG_HOST/acme/acme-xpostgres:0.1.0@$(digest_at acme/acme-xpostgres 0.1.0)"
reg "$PACTO" pull "$AD_REF" -o "$WORK/acme-xpostgres" >/dev/null 2>&1 || fail "pulling acme-xpostgres 0.1.0 failed"
grep -q 'team-platform' "$WORK/acme-xpostgres/pacto.yaml" || fail "acme-xpostgres 0.1.0 does not name team-platform its owner: $(cat "$WORK/acme-xpostgres/pacto.yaml")"
[ "$(repo_tags acme/offerings/xpostgres)" = '[]' ] || fail "accepting xpostgres as an adapter declared an offering for the XRD: $(repo_tags acme/offerings/xpostgres)"
mapped() { inferred | jq -e '.offerings[] | select(.inferredOffering.offering == "xpostgres") | .inferredOffering.acceptedAsAdapter == true' >/dev/null 2>&1; }
eventually 60 mapped || fail "the inferred xpostgres does not read accepted as an adapter: $(inferred | jq -c '[.offerings[]?.inferredOffering]')"
[ "$(fingerprint)" = "$BEFORE" ] || fail "accepting xpostgres as an adapter changed a Crossplane object: $(diff <(echo "$BEFORE") <(fingerprint) || true)"
pass "xpostgres is accepted as the adapter acme-xpostgres 0.1.0 with owner team-platform; no declared offering exists for the XRD; the XRD, the Compositions and the XRs are unchanged"

section "STEP 5 (map_interface): carol proves acme-xpostgres live and binds it in the organization's postgresql offering"
TIMING_PHASE=map_interface
# The live leg with carol's own kube credentials: it provisions small and
# large in team-shop through the platform's Compositions, reads the key
# names and the status, deletes them, and attaches her signed proof.
as_carol live block test "$AD_REF" --live --namespace "$SHOP_NS" --attach "${LOGIN[@]}" -o json
jq -e '[.. | objects | select(.result? == "passed" and .brownfield? != null)] | length > 0' "$WORK/live.out" >/dev/null 2>&1 \
  || fail "the live leg of acme-xpostgres did not pass: $(cat "$WORK/live.out" "$WORK/live.err")"
pass "the live leg provisioned small and large through pg-small and pg-large and carol attached the conformance proof"
# The organization's postgresql offering binds acme-xpostgres in staging,
# signed by carol (a person, so her own proof counts: MQ6) and by its CI.
PGB=(block plan offering/postgresql --registry "$REG_HOST/acme/offerings" --implements "$IFACE" --set "adapters.staging.ref=$AD_REF"
  --owner team-platform --detected "k8s:$NS/$DETECTED" "${LOGIN[@]}")
pg_plan="$(reg "$PACTO" "${PGB[@]}" -o json 2>&1)" || fail "pacto block plan offering/postgresql did not plan: $pg_plan"
jq -e '[.notes[]? | .code] | index("ADAPTER_PARTIAL_COVERAGE")' <<<"$pg_plan" >/dev/null || fail "the binding plan does not note that acme-xpostgres serves no medium: $pg_plan"
as_carol bind block publish "${PGB[@]:2}" --intent "$(jq -r .intentDigest <<<"$pg_plan")" -o json
PG_DIGEST="$(digest_at acme/offerings/postgresql 1.0.0)"
PG_REF="oci://$REG_HOST/acme/offerings/postgresql:1.0.0@$PG_DIGEST"
"$SIGN_BIN" -root "$KEYS/trusted_root.json" -fulcio "$FULCIO_URL" -tsa "$TSA_URL" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" \
  "acme/offerings/postgresql@$PG_DIGEST" || fail "signing postgresql 1.0.0 as $CI_SUBJECT failed"
bf_offerings() { reg "$PACTO" fleet offerings --k8s --discover "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --local "" --output-format json 2>/dev/null; }
joined() {
  bf_offerings | jq -e '[.offerings[] | select(.implementation.interface.name? == "postgresql") | .implementation.resources.items[].name] | (index("orders-db") and index("invoices-db"))' >/dev/null 2>&1
}
# On a miss the whole answer and the command's stderr say why: its rows,
# completeness and limitations.
bf_why() {
  reg "$PACTO" fleet offerings --k8s --discover "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --local "" --output-format json 2>"$WORK/bf-offerings.err" \
    | jq -c '{count, total, completeness, limitations, offerings: [.offerings[]? | {key, implementation}]}'
  echo "stderr: $(head -c 3000 "$WORK/bf-offerings.err")"
}
eventually 60 joined || fail "orders-db and invoices-db do not read under the postgresql offering: $(bf_why)"
[ "$(fingerprint)" = "$BEFORE" ] || fail "mapping xpostgres to the interface changed the XRD, a Composition or an XR: $(diff <(echo "$BEFORE") <(fingerprint) || true)"
pass "the postgresql offering binds acme-xpostgres in staging; the platform's orders-db and invoices-db read under it; the XRD and the Compositions are unchanged"

section "STEP 6 (govern_provision): profile govern, then platform, provisions through the postgresql offering and the platform's Composition"
TIMING_PHASE=govern_provision
helm upgrade "$REL" "$CHART" -n "$NS" --reuse-values --set profile=govern --wait --timeout 300s >/dev/null \
  || fail "helm upgrade to profile govern did not roll out"
redetect
no_pacto_crossplane || fail "profile govern rendered or runs a Crossplane"
always 5 no_adapter || fail "profile govern runs the Crossplane adapter"
eventually 60 found_row || fail "under profile govern the crossplane row does not read the platform's Crossplane as found: $(crossplane_row)"
[ "$(fingerprint)" = "$BEFORE" ] || fail "profile govern changed a Crossplane object"
pass "profile govern runs no adapter and installs no Crossplane"
# Provisioning is profile platform's: the adapter, the recorder and the
# Evidence Server, still with platform.crossplane.install false.
kubectl create namespace "$DNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
openssl genpkey -algorithm ed25519 -out "$KEYS/recorder.pem" 2>/dev/null || fail "openssl could not generate the recorder's key"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$KEYS/recorder.pem" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
"$PACTO" evidence keygen --out "$KEYS/evidence" --key-id runtime >/dev/null
kubectl -n "$NS" create secret generic pacto-operator-evidence-trust --from-file="$(ls "$KEYS"/evidence/*.pub)" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
PLATFORM=(--reuse-values --set profile=platform --set platform.namespaceGuard.crossplaneNamespace="$XNS" \
  --set controller.stabilizationWindow=5s --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.publishers.registry=ghcr.io/acme \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true)
if out="$(helm upgrade "$REL" "$CHART" -n "$NS" "${PLATFORM[@]}" --set platform.crossplane.install=true --dry-run=server 2>&1)"; then
  fail "platform.crossplane.install=true rendered over the platform's own Crossplane"
fi
grep -q 'Crossplane is already installed' <<<"$out" || fail "platform.crossplane.install=true was not refused for the existing Crossplane: $out"
pass "platform.crossplane.install=true is refused: Crossplane is already installed"
helm upgrade "$REL" "$CHART" -n "$NS" "${PLATFORM[@]}" --set platform.crossplane.install=false --wait --timeout 300s >/dev/null \
  || fail "helm upgrade to profile platform with platform.crossplane.install false did not roll out"
# The operator decides the Evidence Server and the adapter at start and then
# every five minutes: a restart decides now, with Crossplane served.
redetect
eventually 220 deploy_exists pacto-evidence || fail "the operator never ran pacto-evidence"
wait_ready pacto-evidence 180s >/dev/null || fail "pacto-evidence is not Ready"
eventually 220 deploy_exists "$ADAPTER" || fail "the operator never ran $ADAPTER over the platform's Crossplane"
wait_ready "$ADAPTER" 180s >/dev/null || fail "$ADAPTER is not Ready"
wait_evidence_trusts_adapter
no_pacto_crossplane || fail "profile platform with platform.crossplane.install false rendered or runs a Crossplane"
eventually 60 found_row || fail "under profile platform the crossplane row does not read the platform's Crossplane as found: $(crossplane_row)"
pass "profile platform runs pacto-evidence and $ADAPTER over the platform's Crossplane, still found, not installed"
# billing VERSION CLASS STORAGE_GI [EXTRA] — the contract of billing VERSION
# in $WORK/billing-VERSION consuming the organization's postgresql offering,
# with the PostgreSQL major the interface requires (set once, contract tier).
billing() {
  local d="$WORK/billing-$1"
  mkdir -p "$d"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service: {name: billing, version: $1, owner: {team: $APP_NS}}
workload: service
environments: [{name: staging}]
configurations:
  - name: database
    ref: $PG_REF
    configuration: provisioning
    required: true
    values: {class: $2, version: "17", storageGi: $3${4:+, $4}}
YAML
  echo "$d"
}
check_refuses "$(billing 0.0.7 small 600)" ParameterOutOfRange
check_refuses "$(billing 0.0.8 medium 20)" ClassNotOffered
check_refuses "$(billing 0.0.9 small 20 'extensions: {nope: {tier: silver}}')" ParameterNotDeclared
pass "values outside the core's bounds are refused with ParameterOutOfRange, a medium consumer with ClassNotOffered and an unknown extension key with ParameterNotDeclared"
# billing_artifact VERSION STORAGE_GI — billing VERSION (small) published as a
# release workflow publishes it: its contract and its deploy artifact
# acme/apps/billing:VERSION (a Deployment reading the XR's connection Secret,
# user under the platform's key username as the adapter's keyMap names it,
# and its Pacto), annotated with its digest-pinned contract and its source
# repository. Sets BILLING_C, the contract reference, and BILLING_D, the
# artifact's digest; signs nothing.
billing_artifact() {
  local digest tree
  digest="$(bundle "$(billing "$1" small "$2")" "billing:$1")"
  BILLING_C="oci://$REG_HOST/acme/billing@$digest"
  tree="$(mktemp -d)"
  cat > "$tree/billing.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: billing}
spec:
  replicas: 1
  selector: {matchLabels: {app: billing}}
  template:
    metadata: {labels: {app: billing}}
    spec:
      containers:
      - name: app
        image: "${PAUSE_IMG%@*}"
        env:
        - {name: DB_PORT, valueFrom: {secretKeyRef: {name: billing-database-staging-conn, key: port}}}
        - {name: DB_USER, valueFrom: {secretKeyRef: {name: billing-database-staging-conn, key: username}}}
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: billing, labels: {delivery.pacto.trianalab.io/environment: staging}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$BILLING_C"}
  target: {workloadRef: {name: billing, kind: Deployment}}
YAML
  tar -czf "$WORK/billing.tgz" -C "$tree" .
  BILLING_D="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$BILLING_C" \
    --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/acme/apps/billing:$1" "$WORK/billing.tgz:$ARGO_LAYER_TYPE")" \
    || fail "pushing billing's deploy artifact $1 failed"
  [ -n "$BILLING_D" ] || fail "pushing billing's deploy artifact $1 resolved no digest"
}
# The platform's GitOps creates the labelled Application (admission lets a
# GitOps user create the delivery pointer) with no targetRevision: the
# promoter writes only over a value it wrote, so a version set here would
# freeze the Stage's first promote with ForeignWriter. The Stage takes its
# candidates from the Application's registry, and billing 0.1.0 reaches
# staging through its first promote, as every later version does.
approver carol
kubectl "${HAND[@]}" -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: billing, labels: {delivery.pacto.trianalab.io/apply-ref: billing-staging}}
spec:
  project: default
  source: {repoURL: "oci://${REG_HOST}/acme/apps/billing", path: .}
  destination: {server: https://kubernetes.default.svc, namespace: $APP_NS}
  syncPolicy: {automated: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: billing-staging}
spec:
  service: {name: billing}
  environment: staging
  applyRef: {kind: Application, name: billing}
  workload: {kind: Deployment, name: billing}
  candidates: {registry: {}}
  startLevel: auto-nonbreaking
  gates: {verify: {window: 20s}}
YAML
# ship_billing VERSION STORAGE_GI — billing VERSION, asking for STORAGE_GI
# (a change of its request, so the running revision has resources to
# provision), reaches staging through a promote:
# acme's release workflow publishes it and signs its deploy artifact
# keylessly, the Stage's registry watch accepts the signature
# (status.published, which pacto.published admits), the promoter raises the
# promote of that newest eligible candidate on its own (auto-nonbreaking),
# carol approves each hold, and the promote writes the digest on the
# Application's spec.source.targetRevision, the pointer admission lets only
# the promoter or break-glass move. Sets BILLING_C and BILLING_D.
ship_billing() {
  local op target st=billing-staging
  billing_artifact "$1" "$2"
  "$SIGN_BIN" -root "$KEYS/trusted_root.json" -fulcio "$FULCIO_URL" -tsa "$TSA_URL" -registry "$LREG" \
    -subject "$CI_SUBJECT" -repository "$SOURCE" "acme/apps/billing@$BILLING_D" >/dev/null \
    || fail "signing billing's deploy artifact $1 as $CI_SUBJECT failed"
  eventually 90 published_in "$APP_NS" "$st" "$BILLING_D" \
    || fail "billing $1 was never published: $(kubectl -n "$APP_NS" get stage "$st" -o jsonpath='{.status.publisher}')"
  op="$(wait_op "$APP_NS" "$st" "$BILLING_D")"
  settle "$op" || fail "the promote $op of billing $1 never concluded: $(field "$APP_NS" "$op" phase) $(plan_of "$op")"
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] \
    || fail "the promote $op of billing $1 concluded $(outcome "$APP_NS" "$op"): $(plan_of "$op")"
  runs "$APP_NS" "$st" "$BILLING_D" || fail "the promote $op of billing $1 left $st at $(pointer "$APP_NS" "$st")"
  target="$(kubectl -n "$APP_NS" get application billing -o jsonpath='{.spec.source.targetRevision}')"
  [ "$target" = "$BILLING_D" ] || fail "the promote $op of billing $1 left spec.source.targetRevision at $target"
}
ship_billing 0.1.0 20
BILLING_REF="$BILLING_C"
evaluated() { [ "$(kubectl -n "$APP_NS" get pacto billing -o jsonpath='{.status.evaluatedRevision.contractDigest}' 2>/dev/null)" = "${BILLING_REF##*@}" ]; }
eventually 120 evaluated || fail "the billing Pacto Argo CD applied never evaluated billing 0.1.0: $(kubectl -n "$APP_NS" get pacto billing -o jsonpath='{.status}' 2>&1)"
P1="$(wait_prov billing-staging "$BILLING_REF")"
settle "$P1" || true
wait_concluded "$APP_NS" "$P1" Succeeded/Unverified
kubectl -n "$APP_NS" get operation "$P1" -o json | jq -e --arg ad "$REG_HOST/acme/acme-xpostgres" '.status.plan.provision.changes[0].adapter == $ad
  and any(.status.plan.verdicts[]; .gate == "pacto.offering" and .result == "Pass")' >/dev/null \
  || fail "$P1 did not provision through acme-xpostgres with the offering gate passing: $(plan_of "$P1")"
eventually 120 xr_is_ready "$APP_NS" billing-database-staging || fail "the XR $APP_NS/billing-database-staging never read Ready: $(xr_of "$APP_NS" billing-database-staging | jq -c .status)"
[ "$(xr_of "$APP_NS" billing-database-staging | jq -r '.spec.crossplane.compositionRef.name')" = pg-small ] \
  || fail "billing-database-staging was not composed through the platform's pg-small: $(xr_of "$APP_NS" billing-database-staging | jq -c .spec)"
kubectl -n "$APP_NS" rollout status deploy/billing --timeout=180s >/dev/null \
  || fail "billing never ran on user from the platform's username key of billing-database-staging-conn: $(kubectl -n "$APP_NS" get pods -l app=billing -o jsonpath='{.items[*].status.containerStatuses[*].state}')"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
PIDS+=("$EV_PF_PID")
entity() { (cd "$WORK" && reg "$PACTO" fleet entity service billing --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" --oci "$BILLING_REF" --oci "$PG_REF" 2>&1); }
reported_ready() { grep -E "staging +Ready .*XPostgres $APP_NS/billing-database-staging .*signed" <<<"$(entity)" >/dev/null; }
eventually 60 reported_ready || fail "pacto fleet entity does not read billing's database Ready, signed: $(entity)"
[ "$(fingerprint)" = "$BEFORE" ] || fail "provisioning changed the platform's Crossplane, XRD, Compositions or XRs: $(diff <(echo "$BEFORE") <(fingerprint) || true)"
pass "$P1 created billing-database-staging through the postgresql offering, acme-xpostgres and the platform's pg-small: Ready, billing reads user from the platform's username key and the resource is reported signed; the platform's objects are unchanged"
# The platform team edits pg-small after the proof: the detection reads the
# new hash, and once the promote of 0.2.0 runs it, the gate refuses the
# provision the promoter raises for it with the drift. A promote previews
# the resource change and runs no offering gate: the provision Operation is
# where the product judges the adapter, as it did for 0.1.0.
kubectl patch compositions.apiextensions.crossplane.io pg-small --type json \
  -p '[{"op": "replace", "path": "/spec/pipeline/0/input/resources/0/base/stringData/dbname", "value": "edited"}]' >/dev/null \
  || fail "editing pg-small failed"
redetect
ship_billing 0.2.0 30
P3="$(wait_prov billing-staging "$BILLING_C")"
drift_refused() {
  kubectl -n "$APP_NS" get operation "$P3" -o json | jq -e '[.status.plan.verdicts[]? | select(.result == "Fail" and (.citation.code // "" | contains("AdapterNotConformant")) and (.message | contains("drifted")))] | length > 0' >/dev/null 2>&1
}
eventually 60 drift_refused || fail "$P3 was not refused with AdapterNotConformant and the drift after pg-small changed: $(plan_of "$P3")"
pass "after pg-small changed, $P3 is refused with AdapterNotConformant: $(kubectl -n "$APP_NS" get operation "$P3" -o json | jq -r '[.status.plan.verdicts[] | select(.result == "Fail") | .message][0]')"
kubectl patch compositions.apiextensions.crossplane.io pg-small --type json \
  -p '[{"op": "replace", "path": "/spec/pipeline/0/input/resources/0/base/stringData/dbname", "value": "app"}]' >/dev/null \
  || fail "restoring pg-small failed"
BEFORE="$(fingerprint)" # the platform team's own edit bumped pg-small's generation
# The organization moves the attestation of adapters from carol to dave:
# carol's proof is now signed by an identity the trust does not list with
# attests: [adapter], and the provision of 0.3.0 is refused for it.
jq -n --rawfile org "$KEYS/org.pub" --arg iss "$OIDC_ISSUER" \
  '{blocks: {publishers: [{key: $org, kinds: ["interface", "adapter"]}, {identity: "carol@example.com", issuer: $iss, kinds: ["adapter"]},
    {identity: "dave@example.com", issuer: $iss, kinds: ["adapter"], attests: ["adapter"]}]}}' >"$WORK/untrusted-values.yaml"
helm upgrade "$REL" "$CHART" -n "$NS" --reuse-values -f "$WORK/untrusted-values.yaml" --wait --timeout 300s >/dev/null \
  || fail "helm upgrade moving attests: [adapter] from carol to dave did not roll out"
redetect
carol_untrusted() {
  detected_json | jq -e '[.installation.blocks.publishers[]? | select((.attests // []) | index("adapter")) | .identity] == ["dave@example.com"]' >/dev/null 2>&1
}
eventually 60 carol_untrusted || fail "the detection does not advertise dave alone as the attester of adapters: $(detected_json | jq -c .installation.blocks)"
ship_billing 0.3.0 40
P4="$(wait_prov billing-staging "$BILLING_C")"
untrusted_refused() {
  kubectl -n "$APP_NS" get operation "$P4" -o json | jq -e '[.status.plan.verdicts[]? | select(.result == "Fail" and (.citation.code // "" | contains("AdapterNotConformant"))
    and (.message | contains("attests: [adapter]")) and (.message | contains("drifted") | not))] | length > 0' >/dev/null 2>&1
}
eventually 60 untrusted_refused || fail "$P4 was not refused with AdapterNotConformant for carol's proof once she is no attester: $(plan_of "$P4")"
pass "with dave the only attester, $P4 is refused with AdapterNotConformant: $(kubectl -n "$APP_NS" get operation "$P4" -o json | jq -r '[.status.plan.verdicts[] | select(.result == "Fail") | .message][0]')"

section "STEP 7 (leave_clean): helm uninstall leaves Crossplane and every XR"
TIMING_PHASE=leave_clean
BILLING_UID="$(xr_of "$APP_NS" billing-database-staging | jq -r .metadata.uid)"
helm uninstall "$REL" -n "$NS" --wait --timeout 300s >/dev/null || fail "helm uninstall $REL did not finish"
pieces_gone() { no_adapter && ! kubectl -n "$NS" get deploy pacto-evidence >/dev/null 2>&1; }
eventually 60 pieces_gone || fail "the adapter or the Evidence Server outlived the release"
kubectl -n "$XNS" rollout status deploy/crossplane --timeout=60s >/dev/null || fail "the platform's Crossplane is not Ready after Pacto left"
for x in "$SHOP_NS/orders-db" "$SHOP_NS/invoices-db" "$APP_NS/billing-database-staging"; do
  eventually 20 xr_is_ready "${x%%/*}" "${x#*/}" || fail "the XR $x is gone or not Ready after Pacto left: $(xr_of "${x%%/*}" "${x#*/}" | jq -c .status)"
done
[ "$(xr_of "$APP_NS" billing-database-staging | jq -r .metadata.uid)" = "$BILLING_UID" ] || fail "uninstalling Pacto replaced billing-database-staging"
[ "$(fingerprint)" = "$BEFORE" ] || fail "uninstalling Pacto changed the platform's Crossplane, XRD, Compositions or XRs: $(diff <(echo "$BEFORE") <(fingerprint) || true)"
# The member baseline is Pacto's own EnvironmentConfig (labelled managed-by
# pacto), data the platform's Compositions read, never a package or a
# definition.
touched="$(audit_writes '((.objectRef.namespace // "") == "'"$XNS"'" or ((.objectRef.apiGroup // "") | IN("apiextensions.crossplane.io", "pkg.crossplane.io")))
  and ((.objectRef.resource == "environmentconfigs" and .objectRef.name == "pacto-member-baseline") | not)')"
[ -z "$touched" ] || { echo "$touched" >&2; fail "a ServiceAccount of $NS or $DNS wrote to $XNS or to a Crossplane package or definition"; }
pass "Crossplane, $XRK, pg-small, pg-large, orders-db, invoices-db and billing-database-staging are there and Ready; no Pacto ServiceAccount wrote to $XNS or to a Crossplane package or definition"

echo
echo "BROWNFIELD CROSSPLANE E2E PASS"
