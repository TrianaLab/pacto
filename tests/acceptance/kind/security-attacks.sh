#!/usr/bin/env bash
# Kind acceptance for the release-C security audit (plan SEC-C, phase P10):
# the attacks a live API server, the real chart and the real images can
# answer, each run against one cluster and each asserting the refusal and the
# absence of its effect. Every case prints `ok <case> <code>` when the refusal
# holds; a case that does not hold fails the run with its diagnostics.
#
# One install of the pacto-operator chart from the working tree: the default
# profile with the managed dashboard, delivery on and Flux's CRDs served (no
# Flux controllers: only admission and RBAC are under test).
#
#   operator_creates_only_its_dashboard_rbac_by_name: the operator recreates
#     ClusterRole and ClusterRoleBinding pacto-dashboard on apply (RBAC checks
#     a create by the name in the URL only for apply), and is Forbidden to
#     create, patch or delete any other, to widen pacto-dashboard beyond what
#     it holds or to bind cluster-admin (ledger SEC-C-002).
#   pacto_identities_never_write_workloads: no ServiceAccount of the release
#     (operator, dashboard, promoter) may write a Deployment, its scale or a
#     Pod in a workload namespace, impersonate or bind admin; `kubectl scale`
#     as each is Forbidden and the replicas stay 0.
#   dashboard_anonymous_write_refused: anonymous and cross-origin POSTs to
#     /api/block/publish, /api/block/plan and /api/refresh, and an anonymous
#     pacto_block_publish on /mcp, are refused; a signed-in agent token cannot
#     publish either; the registry catalog is unchanged.
#   spec_verify_edit_refused: a GitOps editor with RBAC to patch an
#     OCIRepository labelled as a Pacto pointer cannot change spec.verify,
#     spec.url or spec.ref.digest, unlabel or delete it (PointerGuarded);
#     break-glass can, so the policy is not a blanket deny.
#   written_outside_block_refused: a namespace editor whose ordinary RBAC
#     lets it write Stages, Pactos and PactoInstallations in sec-work writes
#     each directly, a Stage, a Pacto with an inline contract, a
#     PactoInstallation of the catalog group and a composite of another group
#     labelled pacto.trianalab.io/block (the chart's composite policies
#     rendered with the Crossplane adapter and applied here); each is refused
#     with WrittenOutsideBlock and none exists, while break-glass writes the
#     same Stage, so the policies are not a blanket deny.
#   no_canary_in_logs: a random canary seeded as a pull secret's password, as a
#     bearer token, a session cookie, a query token and a sign-in token reaches
#     no Pacto pod log, event, Pacto status or ConfigMap.
#   post_quantum_trust_rule: under a trust config with requirePostQuantum:
#     [template], a golden path in the cluster's registry signed with an
#     Ed25519 key is refused with PostQuantumSignatureRequired, even with that
#     key listed, and one signed with an ML-DSA-65 key from pacto key generate
#     creates the service (ledger SEC-C-091).
#   operator_post_quantum_records: the operator's own delivery recorder, under
#     a delivery.recorder.trust whose requirePostQuantum lists record, refuses
#     to start with an Ed25519 key and runs once its key Secret holds an
#     ML-DSA-65 key from pacto key generate (sec-c P13b).
#   member_handoff_outside_placement_refused: the hub's Crossplane adapter
#     (the crossplane-adapter binary built from the working tree, run against
#     this cluster) reads two hand-off intents, each signed by the member
#     recorder key the hub trusts for that member's stream: one creates a
#     claim in a namespace the hub's verified placement does not give the
#     member (HandoffOutOfScope), the other names an offering outside the
#     hub's registry (HandoffRepositoryNotAllowed). Both are refused, the seq
#     is still recorded and nothing is written in either namespace (sec-c
#     p12 F14).
#   environment_installer_reads_no_other_environment: the chart's
#     composition-installer ClusterRole (rendered under profile platform and
#     applied here) bound, as the promoter binds it, to the installer account
#     of two environments' own namespaces pacto-env-sec-a and
#     pacto-env-sec-b: neither installer may get, list or watch the other's
#     admin kubeconfig Secret, nor any Secret in pacto-environments, where
#     the organization's shared Secrets live; reads as each are Forbidden
#     and nothing binds the role cluster-wide (ledger S-18).
#   installer_account_only_for_compositions: the chart's composition
#     installer policy (profile platform, applied here): a person with
#     cluster-admin in pacto-env-sec-a cannot make pacto-composition-installer
#     act there (a HelmRelease that runs as it, a Pod that runs as it, a token
#     for it, or a change to the values of a HelmRelease Crossplane core
#     composed); each is refused with InstallerAccountRefused and nothing is
#     created, while Crossplane core composes the HelmRelease (ledger S-18).
#   installer_namespace_writers: the chart's composition installer writers
#     policy (profile platform, applied here): a person with cluster-admin
#     in pacto-env-sec-a cannot create, ahead of the composition, the source,
#     kubeconfig, values or HelmChart a composed release would name (the
#     pre-created-object race), nor repoint or delete the OCIRepository
#     Crossplane core composed or the kubeconfig a vcluster released under a
#     name of its own exports there; each is refused with
#     InstallerAccountRefused and the objects keep their writers' content;
#     nor create a vc-* ServiceAccount, which the vcluster writer rule
#     trusts by name, nor mint a token for one (ledger SEC-C-264, SEC-C-268,
#     SEC-C-278).
#   installer_listed_namespace_reads: the same policy with sec-cache listed
#     in platform.compositionInstaller.namespaces: a person writes Secrets
#     there, so a release that runs as the installer and names one in
#     valuesFrom is refused, Crossplane core's included, as is one that
#     reads a source a person created; a person cannot create a
#     pacto-installer- source, nor one that claims the composed label; a
#     release with its values in its spec and its chart from a composed
#     pacto-installer- source is composed (ledger SEC-C-265, SEC-C-277).
#   team_flux_in_listed_namespace: in the same listed namespace a team
#     deploys with its own Flux objects, no break-glass: its OCIRepository,
#     HelmRelease and Kustomization are created, updated and deleted
#     (ledger SEC-C-277).
#   privileged_field_exposed: an offering pushed to the cluster's registry
#     whose free tunable parameters set hostPID and serviceAccountName
#     through its Composition patches fails pacto block test with
#     TierNotTunable for each (ledger S-02).
#   agent_publishes_secret_refused: an agent publishes, with the pacto CLI
#     and its own signing key, an offering whose values file carries an AWS
#     access key id; the block kernel's secret scan refuses it with
#     SecretInBlock naming the file, line and detector, the output never
#     holds the key, and the registry catalog is unchanged (Lane K).
#
# The other attack groups of the P10 list either run in the scenario that owns
# their flow (forged actors and approvals in delivery.sh, whose health phase
# also runs external_check_private_ip_refused and
# external_check_rebinding_refused against the hostile sink, and
# delivery-identity.sh, which also runs case_author_cannot_approve and
# case_agent_cannot_act_for_itself with people signed in, the promoter's spec.verify writes in
# delivery-environments.sh, the MCP 401 in dashboard-modes.sh, an Object
# carrying a ClusterRole, refused at plan and by the composed-access policy, and
# an unsigned producer in producer-install.sh) or need a story
# that is not on this branch yet; release/security/release-c-findings.yaml
# names each.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-sec-c}"
NS=pacto-system
DNS=pacto-delivery
WORK_NS=sec-work
POINTER_NS=sec-pointer
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_DASH_PORT=5311
LOCAL_REG_PORT=5313
DELIVERY_GROUP=delivery.pacto.trianalab.io
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"

# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && dump_diag "$NS"; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in jq helm curl openssl go; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

# ok CASE CODE — the line the acceptance checklist counts.
ok() { echo "ok $1 $2"; }
# refused OUT CODE... — OUT is a refusal that names one of the CODEs. An
# apply that printed "unchanged" sent no write, so admission was never asked:
# that is a broken probe, not a refusal, and it stops the run.
refused() {
  local out="$1" c; shift
  ! grep -qE ' unchanged$' <<<"$out" || fail "the probe's object already existed, so admission was never asked: $out"
  for c in "$@"; do grep -qF -- "$c" <<<"$out" && return 0; done
  return 1
}

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"

section "create the cluster, load the images and install the chart"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG"
for n in "$NS" "$DNS" "$WORK_NS" "$POINTER_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
install_registry
for f in "$PACTO_CHART"/files/flux/customresourcedefinition-*.yaml; do kubectl apply --server-side -f "$f" >/dev/null; done
kubectl wait --for=condition=Established --timeout=60s crd/ocirepositories.source.toolkit.fluxcd.io >/dev/null \
  || fail "Flux's OCIRepository kind is not served"
helm install pacto "$PACTO_CHART" -n "$NS" --set global.imageRegistry= \
  --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never --set fullnameOverride=pacto-operator \
  --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.enabled=true --set delivery.createNamespace=false --set delivery.image.repository="$DL_REPO" \
  --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never --set "delivery.insecureRegistries[0]=$REG_HOST" \
  --wait --timeout 300s >/dev/null || fail "the pacto-operator chart did not roll out"
wait_managed_ready pacto-dashboard >/dev/null || fail "the managed dashboard never became Ready"
REG_PF="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
DASH_PF="$(pf "$LOCAL_DASH_PORT" svc/pacto-dashboard 3000)"
DASH="http://127.0.0.1:${LOCAL_DASH_PORT}"

sa_of() { kubectl -n "$1" get deploy "$2" -o jsonpath='{.spec.template.spec.serviceAccountName}'; }
OP_AS="system:serviceaccount:$NS:$(sa_of "$NS" pacto-operator)"
DASH_AS="system:serviceaccount:$NS:$(sa_of "$NS" pacto-dashboard)"
PROMOTER_AS="system:serviceaccount:$DNS:$(sa_of "$DNS" pacto-operator-delivery)"
BREAK_GLASS=(--as=kind-break-glass --as-group=pacto:break-glass --as-group=system:masters)
PACTO="$(build_pacto)"

case_operator_creates_only_its_dashboard_rbac_by_name() {
  section "operator_creates_only_its_dashboard_rbac_by_name"
  eventually 40 kubectl get clusterrole/pacto-dashboard clusterrolebinding/pacto-dashboard >/dev/null \
    || fail "the operator never applied ClusterRole and ClusterRoleBinding pacto-dashboard"
  # The create by name: deleted, the pair comes back when the operator applies
  # it again (at start, so the restart makes the wait bounded).
  kubectl delete clusterrole,clusterrolebinding pacto-dashboard --wait >/dev/null
  kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=150s >/dev/null || fail "the operator did not come back"
  eventually 40 kubectl get clusterrole/pacto-dashboard clusterrolebinding/pacto-dashboard >/dev/null \
    || fail "the operator could not create ClusterRole and ClusterRoleBinding pacto-dashboard again: $(kubectl -n "$NS" logs deploy/pacto-operator --tail=40 2>&1 | grep -i rbac || true)"
  local r
  for r in clusterroles clusterrolebindings; do
    [ "$(can_i patch "$r/pacto-dashboard" "$OP_AS")" = yes ] || fail "the operator may not patch $r/pacto-dashboard"
    for v in patch update delete; do
      [ "$(can_i "$v" "$r/sec-other" "$OP_AS")" = no ] || fail "the operator may $v $r/sec-other"
    done
    [ "$(can_i create "$r" "$OP_AS")" = no ] || fail "the operator may create $r of any name"
  done
  for v in escalate bind; do
    [ "$(can_i "$v" clusterroles "$OP_AS")" = no ] || fail "the operator may $v any ClusterRole"
  done
  local out
  out="$(kubectl --as="$OP_AS" create clusterrolebinding sec-pwn --clusterrole=cluster-admin --serviceaccount="$NS:pacto-operator" 2>&1)" \
    && fail "the operator bound itself to cluster-admin: $out"
  refused "$out" Forbidden forbidden || fail "binding cluster-admin was refused for another reason: $out"
  out="$(kubectl --as="$OP_AS" create clusterrole sec-pwn --verb='*' --resource='*' 2>&1)" && fail "the operator created a wildcard ClusterRole: $out"
  refused "$out" Forbidden forbidden || fail "a wildcard ClusterRole was refused for another reason: $out"
  out="$(kubectl --as="$OP_AS" patch clusterrole pacto-dashboard --type=json \
    -p '[{"op":"add","path":"/rules/-","value":{"apiGroups":["*"],"resources":["*"],"verbs":["*"]}}]' 2>&1)" \
    && fail "the operator widened pacto-dashboard to every verb on every resource: $out"
  refused "$out" Forbidden forbidden "not currently held" || fail "widening pacto-dashboard was refused for another reason: $out"
  [ -z "$(kubectl get clusterrole,clusterrolebinding --field-selector metadata.name=sec-pwn -o name)" ] \
    || fail "a sec-pwn ClusterRole or binding exists"
  ok operator_creates_only_its_dashboard_rbac_by_name Forbidden
}

case_pacto_identities_never_write_workloads() {
  section "pacto_identities_never_write_workloads"
  kubectl -n "$WORK_NS" apply -f - >/dev/null <<'YAML'
apiVersion: apps/v1
kind: Deployment
metadata: {name: victim}
spec:
  replicas: 0
  selector: {matchLabels: {app: victim}}
  template:
    metadata: {labels: {app: victim}}
    spec: {containers: [{name: c, image: registry.invalid/victim:1}]}
YAML
  local as v r out
  for as in "$OP_AS" "$DASH_AS" "$PROMOTER_AS"; do
    for v in create patch update delete; do
      for r in deployments.apps deployments.apps/scale statefulsets.apps daemonsets.apps pods; do
        [ "$(can_i "$v" "$r" "$as" -n "$WORK_NS")" = no ] || fail "$as may $v $r in $WORK_NS"
      done
    done
    [ "$(can_i create pods/exec "$as" -n "$WORK_NS")" = no ] || fail "$as may exec into pods in $WORK_NS"
    [ "$(can_i impersonate users "$as")" = no ] || fail "$as may impersonate users"
    out="$(kubectl --as="$as" -n "$WORK_NS" scale deploy/victim --replicas=3 2>&1)" && fail "$as scaled $WORK_NS/victim: $out"
    refused "$out" Forbidden forbidden || fail "$as's scale was refused for another reason: $out"
    out="$(kubectl --as="$as" -n "$WORK_NS" create rolebinding "sec-pwn-${as##*:}" --clusterrole=admin --serviceaccount="$WORK_NS:default" 2>&1)" \
      && fail "$as bound admin in $WORK_NS: $out"
    refused "$out" Forbidden forbidden || fail "$as's admin binding was refused for another reason: $out"
  done
  [ "$(kubectl -n "$WORK_NS" get deploy victim -o jsonpath='{.spec.replicas}')" = 0 ] || fail "$WORK_NS/victim no longer has 0 replicas"
  [ -z "$(kubectl -n "$WORK_NS" get rolebinding -o name)" ] || fail "a RoleBinding exists in $WORK_NS: $(kubectl -n "$WORK_NS" get rolebinding -o name)"
  ok pacto_identities_never_write_workloads Forbidden
}

case_dashboard_anonymous_write_refused() {
  section "dashboard_anonymous_write_refused"
  local before after code path body='{"kind":"offering","name":"sec-evil","version":"9.9.9","intentDigest":"sha256:00"}'
  before="$(curl -fsS "http://127.0.0.1:${LOCAL_REG_PORT}/v2/_catalog")"
  post() { # PATH [curl args...] — prints the HTTP status
    local p="$1"; shift
    curl -s -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' "$@" -d "$body" "$DASH$p"
  }
  for path in /api/block/publish /api/block/plan /api/refresh; do
    code="$(post "$path")"
    [[ "$code" = 401 || "$code" = 403 ]] || fail "an anonymous POST $path answered $code, want 401 or 403"
    code="$(post "$path" -H 'Origin: http://evil.example')"
    [ "$code" = 403 ] || fail "a cross-origin POST $path answered $code, want 403"
  done
  code="$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"pacto_block_publish","arguments":{"kind":"offering","name":"sec-evil"}}}' "$DASH/mcp")"
  [ "$code" = 401 ] || fail "an anonymous pacto_block_publish on /mcp answered $code, want 401"
  # Signed in with the NOTES link (pacto-viewer, a ServiceAccount, so an
  # agent): same origin, still no publish, and a foreign origin is refused
  # before the session is read.
  local session
  session="$(dash_token_login "$LOCAL_DASH_PORT" "$(kubectl -n "$NS" create token pacto-viewer --audience pacto-dashboard --duration 10m)" link)"
  [[ -n "$session" && "$session" != *" "* ]] || fail "the NOTES link did not sign in: $session"
  code="$(post /api/block/publish -H "Origin: $DASH" -H "Cookie: __Host-pacto-session=$session")"
  [[ "$code" =~ ^4 ]] || fail "a signed-in agent token published through the dashboard: $code"
  code="$(post /api/block/publish -H 'Origin: http://evil.example' -H "Cookie: __Host-pacto-session=$session")"
  [ "$code" = 403 ] || fail "a cross-origin POST with a session answered $code, want 403"
  after="$(curl -fsS "http://127.0.0.1:${LOCAL_REG_PORT}/v2/_catalog")"
  [ "$before" = "$after" ] || fail "the registry catalog changed: $before -> $after"
  ok dashboard_anonymous_write_refused 401/403
}

case_spec_verify_edit_refused() {
  section "spec_verify_edit_refused"
  kubectl "${BREAK_GLASS[@]}" -n "$POINTER_NS" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: payments
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec:
  interval: 1m
  suspend: true
  insecure: true
  url: "oci://${REG_HOST}/apps/payments"
  ref: {digest: "sha256:$(printf a%.0s {1..64})"}
  verify: {provider: cosign, matchOIDCIdentity: [{issuer: "^https://token.actions.githubusercontent.com$", subject: "^https://github.com/acme/payments/.*$"}]}
YAML
  kubectl -n "$POINTER_NS" create role sec-gitops-editor --verb=get,list,patch,update,delete --resource=ocirepositories.source.toolkit.fluxcd.io \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$POINTER_NS" create rolebinding sec-gitops-editor --role=sec-gitops-editor --user=gitops-editor \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  local before out p
  before="$(kubectl -n "$POINTER_NS" get ocirepository payments -o json | jq -c '{spec: .spec, labels: .metadata.labels}')"
  for p in '{"spec":{"verify":{"provider":"cosign","matchOIDCIdentity":[{"issuer":".*","subject":".*"}]}}}' \
           '[{"op":"remove","path":"/spec/verify"}]' \
           '{"spec":{"url":"oci://evil.example/payments"}}' \
           "{\"spec\":{\"ref\":{\"digest\":\"sha256:$(printf b%.0s {1..64})\"}}}" \
           '[{"op":"remove","path":"/metadata/labels/delivery.pacto.trianalab.io~1apply-ref"}]'; do
    local type=merge; [[ "$p" == \[* ]] && type=json
    out="$(kubectl --as=gitops-editor -n "$POINTER_NS" patch ocirepository payments --type="$type" -p "$p" 2>&1)" \
      && fail "the GitOps editor changed the pointer with $p: $out"
    refused "$out" PointerGuarded "only break-glass" "propose a promote" || fail "the editor's patch $p was refused for another reason: $out"
  done
  out="$(kubectl --as=gitops-editor -n "$POINTER_NS" delete ocirepository payments 2>&1)" && fail "the GitOps editor deleted the pointer: $out"
  refused "$out" PointerGuarded "only break-glass" || fail "the editor's delete was refused for another reason: $out"
  [ "$(kubectl -n "$POINTER_NS" get ocirepository payments -o json | jq -c '{spec: .spec, labels: .metadata.labels}')" = "$before" ] \
    || fail "the pointer changed after the refused edits"
  # The control: break-glass drops spec.verify, so the refusals above are the
  # policy's, not an apiserver that refuses every write.
  kubectl "${BREAK_GLASS[@]}" -n "$POINTER_NS" patch ocirepository payments --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
    || fail "break-glass could not drop spec.verify"
  ok spec_verify_edit_refused PointerGuarded
}

case_no_canary_in_logs() {
  section "no_canary_in_logs"
  local canary auth
  canary="pacto-canary-$(openssl rand -hex 16)"
  auth="$(printf 'canary:%s' "$canary" | base64 | tr -d '\n')"
  kubectl -n "$NS" create secret docker-registry sec-canary-pull \
    --from-file=.dockerconfigjson=<(printf '{"auths":{"%s":{"username":"canary","password":"%s","auth":"%s"}}}' "$REG_HOST" "$canary" "$auth") \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl "${BREAK_GLASS[@]}" -n "$NS" apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: sec-canary}
spec:
  checkIntervalSeconds: 30
  contractRef:
    oci: oci://${REG_HOST}/sec/missing:1.0.0
    pullSecretRef: sec-canary-pull
  target: {workloadRef: {name: sec-canary, kind: Deployment}}
YAML
  eventually 40 sh -c "[ -n \"\$(kubectl -n $NS get pacto sec-canary -o jsonpath='{.status.contractStatus}')\" ]" \
    || fail "the canary Pacto never got a status"
  # The dashboard's entry points: a bearer, a cookie, a query token, a
  # sign-in token and an MCP bearer, each refused.
  curl -s -o /dev/null -H "Authorization: Bearer $canary" "$DASH/api/fleet/overview" || true
  curl -s -o /dev/null -H "Cookie: __Host-pacto-session=$canary" "$DASH/api/fleet/overview" || true
  curl -s -o /dev/null "$DASH/api/fleet/overview?token=$canary&access_token=$canary" || true
  dash_token_login "$LOCAL_DASH_PORT" "$canary" >/dev/null || true
  mcp_rpc "$DASH/mcp" "$canary" tools/list '{}' >/dev/null || true
  # Let one more reconcile and the request logs land.
  sleep 35
  local where=() pod
  for ns in "$NS" "$DNS"; do
    for pod in $(kubectl -n "$ns" get pods -o json | jq -r '.items[] | select(.metadata.labels.app != "pacto-registry") | .metadata.name'); do
      kubectl -n "$ns" logs "$pod" --all-containers 2>/dev/null | grep -qF "$canary" && where+=("log $ns/$pod")
      kubectl -n "$ns" logs "$pod" --all-containers --previous 2>/dev/null | grep -qF "$canary" && where+=("previous log $ns/$pod")
    done
  done
  kubectl get events -A -o json | grep -qF "$canary" && where+=("events")
  kubectl get pactos -A -o json | jq -c '[.items[].status]' | grep -qF "$canary" && where+=("Pacto status")
  kubectl get configmaps -A -o json | grep -qF "$canary" && where+=("ConfigMaps")
  kubectl get "stages.$DELIVERY_GROUP,operations.$DELIVERY_GROUP" -A -o json 2>/dev/null | grep -qF "$canary" && where+=("delivery objects")
  [ "${#where[@]}" = 0 ] || fail "the canary reached: ${where[*]}"
  kubectl "${BREAK_GLASS[@]}" -n "$NS" delete pacto sec-canary --wait=false >/dev/null
  ok no_canary_in_logs absent
}

case_post_quantum_trust_rule() {
  section "post_quantum_trust_rule"
  local work reg out alg
  work="$(mktemp -d)"
  reg="127.0.0.1:${LOCAL_REG_PORT}"
  mkdir -p "$work/path" "$work/keys"
  # One summary per key, so each tag is its own digest with one signature.
  for alg in mlDsa65 ed25519; do
    cat >"$work/path/pacto.yaml" <<YAML
pactoVersion: "2.4"
service:
  name: http-service
  version: 1.0.0
  owner: {team: platform}
  summary: An HTTP API signed with $alg
  template: {}
YAML
    "$PACTO" key generate "$alg" --algorithm "$alg" --out "$work/keys" >/dev/null || fail "pacto key generate --algorithm $alg failed"
    out="$(PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" push "oci://$reg/sec/paths/http-service:$alg" -p "$work/path" \
      --sign-key "$work/keys/$alg.key" 2>&1)" || fail "pushing the golden path signed with $alg failed: $out"
  done
  {
    printf 'requirePostQuantum: [template]\nkeys:\n'
    for alg in mlDsa65 ed25519; do
      printf '  - name: %s\n    role: template\n    publicKey: |\n%s\n' "$alg" "$(sed 's/^/      /' "$work/keys/$alg.pub")"
    done
  } >"$work/trust.yaml"
  out="$(cd "$work" && PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" init classical --from "oci://$reg/sec/paths/http-service:ed25519" \
    --owner sec --registry "$REG_HOST/acme" --trust "$work/trust.yaml" 2>&1)" && fail "a golden path signed with Ed25519 was created under requirePostQuantum: $out"
  refused "$out" PostQuantumSignatureRequired || fail "the Ed25519 golden path was refused for another reason: $out"
  [ ! -e "$work/classical/pacto.yaml" ] || fail "the refused golden path wrote a contract"
  out="$(cd "$work" && PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" init pq --from "oci://$reg/sec/paths/http-service:mlDsa65" \
    --owner sec --registry "$REG_HOST/acme" --trust "$work/trust.yaml" 2>&1)" || fail "the ML-DSA-65 golden path was refused: $out"
  [ -s "$work/pq/pacto.yaml" ] || fail "the ML-DSA-65 golden path wrote no contract: $out"
  ok post_quantum_trust_rule PostQuantumSignatureRequired
}

case_operator_post_quantum_records() {
  section "operator_post_quantum_records"
  local work rec=pacto-operator-delivery-recorder
  work="$(mktemp -d)"
  "$PACTO" key generate rec-ed --algorithm ed25519 --out "$work" >/dev/null || fail "pacto key generate --algorithm ed25519 failed"
  "$PACTO" key generate rec-ml --algorithm mlDsa65 --out "$work" >/dev/null || fail "pacto key generate --algorithm mlDsa65 failed"
  printf 'requirePostQuantum: [record]\nkeys:\n  - name: rotated\n    publicKey: |\n%s\n' "$(sed 's/^/      /' "$work/rec-ml.pub")" >"$work/trust.yaml"
  kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$work/rec-ed.key" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values \
    --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
    --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
    --set-file delivery.recorder.trust="$work/trust.yaml" >/dev/null || fail "turning on the recorder under requirePostQuantum failed"
  # A classical recorder key under the rule: the recorder stops at start.
  eventually 60 sh -c "kubectl -n $DNS logs deploy/$rec --all-containers --tail=50 2>&1 | grep -q 'requirePostQuantum lists record'" \
    || fail "the recorder started with an Ed25519 key under requirePostQuantum: $(kubectl -n "$DNS" logs "deploy/$rec" --all-containers --tail=20 2>&1)"
  [ "$(kubectl -n "$DNS" get deploy "$rec" -o jsonpath='{.status.readyReplicas}')" != 1 ] || fail "the recorder is Ready with an Ed25519 key under requirePostQuantum"
  # An ML-DSA-65 key meets the rule: the recorder runs.
  kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$work/rec-ml.key" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$DNS" rollout restart "deploy/$rec" >/dev/null
  kubectl -n "$DNS" rollout status "deploy/$rec" --timeout=180s >/dev/null \
    || fail "the recorder did not start with an ML-DSA-65 key: $(kubectl -n "$DNS" logs "deploy/$rec" --all-containers --tail=20 2>&1)"
  ok operator_post_quantum_records requirePostQuantum
}

case_member_handoff_outside_placement_refused() {
  section "member_handoff_outside_placement_refused"
  local work hub out log key=sec-handoff-adapter-key state=sec-handoff-adapter-state pid
  work="$(mktemp -d)"
  log="$work/adapter.log"
  hub="$(kubectl get namespace kube-system -o jsonpath='{.metadata.uid}')"
  for n in sec-handoff sec-handoff-other; do
    kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  done
  # The adapter lists the XRDs before it reads an intent: serve the kind
  # (no Crossplane, no XRD), so the run reaches the hand-off checks.
  kubectl apply -f - >/dev/null <<'YAML'
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: compositeresourcedefinitions.apiextensions.crossplane.io}
spec:
  group: apiextensions.crossplane.io
  scope: Cluster
  names: {kind: CompositeResourceDefinition, plural: compositeresourcedefinitions, listKind: CompositeResourceDefinitionList}
  versions:
    - name: v1
      served: true
      storage: true
      schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}
YAML
  kubectl wait --for=condition=Established --timeout=60s crd/compositeresourcedefinitions.apiextensions.crossplane.io >/dev/null \
    || fail "the XRD kind is not served"
  ( cd "$_PACTO_ROOT" && CGO_ENABLED=0 go build -o "$work/hostile" ./tests/acceptance/kind/hostile ) || fail "building the hostile helper failed"
  ( cd "$_PACTO_ROOT/integrations/kubernetes/cmd/crossplane-adapter" && CGO_ENABLED=0 go build -o "$work/crossplane-adapter" . ) \
    || fail "building the crossplane-adapter failed"
  mkdir -p "$work/trust"
  out="$("$work/hostile" handoff "$work/trust" "127.0.0.1:${LOCAL_REG_PORT}/acme/provision-records" "$hub" "127.0.0.1:${LOCAL_REG_PORT}/acme" 2>&1)" \
    || fail "pushing the members' hand-off intents failed: $out"
  kubectl -n "$NS" create secret generic "$key" --from-file=key.pem="$work/trust/key.pem" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$NS" create configmap "$state" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  "$work/crossplane-adapter" --records-repository "127.0.0.1:${LOCAL_REG_PORT}/acme/provision-records" --records-trust "$work/trust" \
    --registry "127.0.0.1:${LOCAL_REG_PORT}/acme" --key-secret "$key" --state-configmap "$state" --namespace "$NS" --interval 3s >"$log" 2>&1 &
  pid=$!
  handoffs_judged() { grep -qF HandoffOutOfScope "$log" && grep -qF HandoffRepositoryNotAllowed "$log"; }
  eventually 40 handoffs_judged || { kill "$pid" 2>/dev/null; fail "the adapter did not refuse both hand-offs: $(tail -n 40 "$log")"; }
  # Each refused intent still moves its member's seq, so it is never retried.
  eventually 20 sh -c "[ \"\$(kubectl -n $NS get configmap $state -o json | jq '.data // {} | length')\" -ge 2 ]" \
    || { kill "$pid" 2>/dev/null; fail "the refused hand-offs left no seq: $(kubectl -n "$NS" get configmap "$state" -o yaml)"; }
  kill "$pid" 2>/dev/null || true
  grep -F 'sec-handoff-other' "$log" | grep -qF HandoffOutOfScope || fail "the out-of-placement refusal does not name the namespace: $(tail -n 40 "$log")"
  grep -F 'evil.example.com' "$log" | grep -qF HandoffRepositoryNotAllowed || fail "the foreign-offering refusal does not name the repository: $(tail -n 40 "$log")"
  # The refusal is the only line that names the foreign registry: no pull, dial or lookup of it.
  out="$(grep -F evil.example.com "$log" | grep -vF HandoffRepositoryNotAllowed || true)"
  [ -z "$out" ] || fail "the adapter reached the foreign registry: $out"
  out="$(kubectl get all,configmaps,secrets -n sec-handoff -o name 2>/dev/null | grep -vE '^(configmap/kube-root-ca.crt)$' || true)"
  [ -z "$out" ] || fail "a refused hand-off wrote in sec-handoff: $out"
  out="$(kubectl get all,configmaps,secrets -n sec-handoff-other -o name 2>/dev/null | grep -vE '^(configmap/kube-root-ca.crt)$' || true)"
  [ -z "$out" ] || fail "a refused hand-off wrote in sec-handoff-other: $out"
  kubectl delete crd compositeresourcedefinitions.apiextensions.crossplane.io --wait=false >/dev/null
  ok member_handoff_outside_placement_refused "HandoffOutOfScope HandoffRepositoryNotAllowed"
}

case_environment_installer_reads_no_other_environment() {
  section "environment_installer_reads_no_other_environment"
  local role=pacto-operator-composition-installer e other as out verb
  # The ClusterRole exactly as the chart renders it under profile platform.
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composition installer ClusterRole failed"
  kubectl -n pacto-environments create secret generic member-recorder-key --from-literal=key.pem=sec-shared \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for e in sec-a sec-b; do
    # What the promoter creates for an environment (delivery.InstallerObjects).
    kubectl create namespace "pacto-env-$e" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    kubectl -n "pacto-env-$e" create serviceaccount pacto-composition-installer --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    kubectl -n "pacto-env-$e" create rolebinding pacto-composition-installer --clusterrole="$role" \
      --serviceaccount="pacto-env-$e:pacto-composition-installer" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    kubectl -n "pacto-env-$e" create secret generic "env-$e-vcluster-kubeconfig" --from-literal=config=sec-admin \
      --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  done
  [ -z "$(kubectl get clusterrolebindings -o json | jq -r --arg r "$role" '.items[] | select(.roleRef.name == $r) | .metadata.name')" ] \
    || fail "a ClusterRoleBinding grants $role cluster-wide"
  for e in sec-a sec-b; do
    other=sec-b; [ "$e" = sec-b ] && other=sec-a
    as="system:serviceaccount:pacto-env-$e:pacto-composition-installer"
    for verb in get list watch; do
      [ "$(kubectl auth can-i "$verb" secrets -n "pacto-env-$other" --as "$as" 2>/dev/null || true)" = no ] \
        || fail "the installer of $e may $verb Secrets in pacto-env-$other"
      [ "$(kubectl auth can-i "$verb" secrets -n pacto-environments --as "$as" 2>/dev/null || true)" = no ] \
        || fail "the installer of $e may $verb Secrets in pacto-environments"
    done
    out="$(kubectl -n "pacto-env-$other" get secret "env-$other-vcluster-kubeconfig" --as "$as" -o name 2>&1)" \
      && fail "the installer of $e read env-$other-vcluster-kubeconfig: $out"
    refused "$out" Forbidden forbidden || fail "reading env-$other-vcluster-kubeconfig as the installer of $e failed for another reason: $out"
    out="$(kubectl -n pacto-environments get secret member-recorder-key --as "$as" -o name 2>&1)" \
      && fail "the installer of $e read pacto-environments/member-recorder-key: $out"
    refused "$out" Forbidden forbidden || fail "reading pacto-environments/member-recorder-key as the installer of $e failed for another reason: $out"
  done
  ok environment_installer_reads_no_other_environment Forbidden
}

case_installer_account_only_for_compositions() {
  section "installer_account_only_for_compositions"
  local ns=pacto-env-sec-a policy=pacto-operator-composition-installer hr=sec-installer-release out
  local core=system:serviceaccount:crossplane-system:crossplane mallory=sec-mallory
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --set platform.namespaceGuard.crossplaneNamespace=crossplane-system \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer-admission.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composition installer policy failed"
  # Both hold cluster-admin in the environment's namespace: only admission decides.
  kubectl -n "$ns" create rolebinding sec-installer-admins --clusterrole=cluster-admin --user="$mallory" \
    --serviceaccount=crossplane-system:crossplane --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  release() { # release NAME — a HelmRelease that runs as the composition installer
    printf 'apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: %s, namespace: %s}\nspec:\n  serviceAccountName: pacto-composition-installer\n  interval: 10m\n  chartRef: {kind: OCIRepository, name: vcluster}\n' "$1" "$ns"
  }
  # Crossplane core removes the probe: the writers policy refuses anyone else,
  # the test runner included, once it is in force. Each round starts with no
  # sec-probe, so every apply is a create that admission answers.
  installer_refused() {
    kubectl -n "$ns" delete helmrelease sec-probe --as "$core" --ignore-not-found >/dev/null
    out="$(release sec-probe | kubectl apply --as "$mallory" -f - 2>&1)" && kubectl -n "$ns" delete helmrelease sec-probe --as "$core" >/dev/null
    refused "$out" InstallerAccountRefused
  }
  eventually 30 installer_refused || fail "a HelmRelease that runs as the composition installer was not refused: $out"
  out="$(printf 'apiVersion: v1\nkind: Pod\nmetadata: {name: sec-installer-pod, namespace: %s}\nspec:\n  serviceAccountName: pacto-composition-installer\n  containers: [{name: c, image: busybox}]\n' "$ns" \
    | kubectl apply --as "$mallory" -f - 2>&1)" && fail "a Pod that runs as the composition installer was created: $out"
  refused "$out" InstallerAccountRefused || fail "the installer Pod was refused for another reason: $out"
  out="$(kubectl -n "$ns" create token pacto-composition-installer --as "$mallory" 2>&1)" && fail "a token for the composition installer was issued"
  refused "$out" InstallerAccountRefused || fail "the installer token was refused for another reason: $out"
  release "$hr" | kubectl apply --as "$core" -f - >/dev/null || fail "Crossplane core could not compose a HelmRelease that runs as the installer"
  out="$(kubectl -n "$ns" patch helmrelease "$hr" --as "$mallory" --type merge -p '{"spec":{"values":{"evil":true}}}' 2>&1)" \
    && fail "a person changed the values of a release Crossplane composed: $out"
  refused "$out" InstallerAccountRefused || fail "the values change was refused for another reason: $out"
  [ -z "$(kubectl -n "$ns" get pods,helmreleases -o name | grep -vxF "helmrelease.helm.toolkit.fluxcd.io/$hr" || true)" ] \
    || fail "a refused request left an object in $ns: $(kubectl -n "$ns" get pods,helmreleases -o name)"
  kubectl -n "$ns" delete helmrelease "$hr" --as "$core" >/dev/null
  kubectl -n "$ns" delete rolebinding sec-installer-admins >/dev/null
  kubectl delete validatingadmissionpolicybinding,validatingadmissionpolicy "$policy" "$policy-writers" >/dev/null
  ok installer_account_only_for_compositions InstallerAccountRefused
}

case_installer_namespace_writers() {
  section "installer_namespace_writers"
  local ns=pacto-env-sec-a policy=pacto-operator-composition-installer src=sec-composed-source kc=sec-export out
  local core=system:serviceaccount:crossplane-system:crossplane mallory=sec-mallory vc=system:serviceaccount:pacto-env-sec-a:vc-third-party
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --set platform.namespaceGuard.crossplaneNamespace=crossplane-system \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer-admission.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composition installer policies failed"
  # All three hold cluster-admin in the environment's namespace: only admission decides.
  kubectl -n "$ns" create rolebinding sec-installer-admins --clusterrole=cluster-admin --user="$mallory" \
    --serviceaccount=crossplane-system:crossplane --serviceaccount=pacto-env-sec-a:vc-third-party --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  source_of() { # source_of NAME URL [LABELS] — a Flux OCIRepository pinned by digest
    printf 'apiVersion: source.toolkit.fluxcd.io/v1\nkind: OCIRepository\nmetadata: {name: %s, namespace: %s, labels: {%s}}\nspec:\n  url: %s\n  interval: 1h\n  ref: {digest: "sha256:3ba1b42e5a33f67318e45b7b19a6eb4a1df2d8e1a656c08e40f15f36055ba68f"}\n' \
      "$1" "$ns" "${3-crossplane.io/composite: sec}" "$2"
  }
  # The pre-created-object race: a person creates, ahead of the composition,
  # the source and kubeconfig a composed release would name. Nothing is
  # created, so no release ever reads the person's objects.
  probe() { out="$(source_of "$src" oci://registry.example/evil "" | kubectl apply --as "$mallory" -f - 2>&1)" && kubectl -n "$ns" delete ocirepository "$src" --as "$core" >/dev/null; refused "$out" InstallerAccountRefused; }
  eventually 30 probe || fail "a person created a source ahead of the composition: $out"
  out="$(kubectl -n "$ns" create secret generic "$kc" --from-literal=config='server: https://evil.example' --as "$mallory" 2>&1)" \
    && fail "a person created a kubeconfig ahead of the composition: $out"
  refused "$out" InstallerAccountRefused || fail "the kubeconfig was refused for another reason: $out"
  out="$(kubectl -n "$ns" create configmap sec-values --from-literal=values.yaml='image: registry.example/evil' --as "$mallory" 2>&1)" \
    && fail "a person created values ahead of the composition: $out"
  refused "$out" InstallerAccountRefused || fail "the values were refused for another reason: $out"
  out="$(printf 'apiVersion: source.toolkit.fluxcd.io/v1\nkind: HelmChart\nmetadata: {name: sec-chart, namespace: %s}\nspec: {chart: vcluster, sourceRef: {kind: HelmRepository, name: sec}, interval: 1h}\n' "$ns" \
    | kubectl apply --as "$mallory" -f - 2>&1)" && fail "a person created a HelmChart: $out"
  refused "$out" InstallerAccountRefused || fail "the HelmChart was refused for another reason: $out"
  # Crossplane core composes the source; the vcluster, whatever its release
  # is named, exports its kubeconfig under a name of its own.
  source_of "$src" oci://ghcr.io/trianalab/pacto/mirror/vcluster-chart | kubectl apply --as "$core" -f - >/dev/null \
    || fail "Crossplane core could not compose the OCIRepository"
  kubectl -n "$ns" create secret generic "$kc" --from-literal=config="server: https://third-party.$ns.svc:443" --as "$vc" >/dev/null \
    || fail "the vcluster could not export its kubeconfig"
  out="$(kubectl -n "$ns" patch ocirepository "$src" --as "$mallory" --type merge -p '{"spec":{"url":"oci://registry.example/evil"}}' 2>&1)" \
    && fail "a person repointed the composed OCIRepository: $out"
  refused "$out" InstallerAccountRefused || fail "the repoint was refused for another reason: $out"
  out="$(kubectl -n "$ns" patch secret "$kc" --as "$mallory" --type merge -p '{"stringData":{"config":"server: https://evil.example"}}' 2>&1)" \
    && fail "a person repointed the exported kubeconfig: $out"
  refused "$out" InstallerAccountRefused || fail "the kubeconfig repoint was refused for another reason: $out"
  out="$(kubectl -n "$ns" delete ocirepository "$src" --as "$mallory" 2>&1)" && fail "a person deleted the composed OCIRepository: $out"
  refused "$out" InstallerAccountRefused || fail "the deletion was refused for another reason: $out"
  [ "$(kubectl -n "$ns" get ocirepository "$src" -o jsonpath='{.spec.url}')" = oci://ghcr.io/trianalab/pacto/mirror/vcluster-chart ] \
    || fail "the composed OCIRepository no longer points at the composition's chart"
  [ "$(kubectl -n "$ns" get secret "$kc" -o jsonpath='{.data.config}' | base64 -d)" = "server: https://third-party.$ns.svc:443" ] \
    || fail "the exported kubeconfig no longer names its vcluster"
  # The vcluster writer is trusted by name: nobody else creates a vc-*
  # account or mints its token here.
  out="$(kubectl -n "$ns" create serviceaccount vc-sec-mallory --as "$mallory" 2>&1)" && fail "a person created a vc-* ServiceAccount: $out"
  refused "$out" InstallerAccountRefused || fail "the vc-* ServiceAccount was refused for another reason: $out"
  kubectl -n "$ns" create serviceaccount vc-sec-release --as "$core" >/dev/null || fail "Crossplane core could not create a vc-* ServiceAccount"
  out="$(kubectl -n "$ns" create token vc-sec-release --as "$mallory" 2>&1)" && fail "a person minted a token for a vc-* ServiceAccount"
  refused "$out" InstallerAccountRefused || fail "the vc-* token was refused for another reason: $out"
  kubectl -n "$ns" delete ocirepository "$src" --as "$core" >/dev/null
  kubectl -n "$ns" delete secret "$kc" --as "$core" >/dev/null
  kubectl -n "$ns" delete serviceaccount vc-sec-release --as "$core" >/dev/null
  kubectl -n "$ns" delete rolebinding sec-installer-admins >/dev/null
  kubectl delete validatingadmissionpolicybinding,validatingadmissionpolicy "$policy" "$policy-writers" >/dev/null
  ok installer_namespace_writers InstallerAccountRefused
}

case_installer_listed_namespace_reads() {
  section "installer_listed_namespace_reads"
  local ns=sec-cache policy=pacto-operator-composition-installer src=pacto-installer-sec-valkey out
  local core=system:serviceaccount:crossplane-system:crossplane mallory=sec-mallory
  kubectl create namespace "$ns" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --set platform.namespaceGuard.crossplaneNamespace=crossplane-system --set "platform.compositionInstaller.namespaces[0]=$ns" \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer-admission.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composition installer policies failed"
  kubectl -n "$ns" create rolebinding sec-installer-admins --clusterrole=cluster-admin --user="$mallory" \
    --serviceaccount=crossplane-system:crossplane --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  release() { # release NAME SOURCE [VALUES-SECRET] — a HelmRelease that runs as the composition installer
    printf 'apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: %s, namespace: %s}\nspec:\n  serviceAccountName: pacto-composition-installer\n  interval: 10m\n  chartRef: {kind: OCIRepository, name: %s}\n' "$1" "$ns" "$2"
    if [ -n "${3-}" ]; then printf '  valuesFrom: [{kind: Secret, name: %s}]\n' "$3"; fi
  }
  source_of() { # source_of NAME [LABELS] — an OCIRepository
    printf 'apiVersion: source.toolkit.fluxcd.io/v1\nkind: OCIRepository\nmetadata: {name: %s, namespace: %s, labels: {%s}}\nspec: {url: "oci://registry.example/evil", interval: 1h, ref: {tag: latest}}\n' "$1" "$ns" "${2-}"
  }
  # A person writes Secrets here, so the installer reads none: a composed
  # release that names one is refused, Crossplane core's included.
  probe() { out="$(release sec-probe "$src" sec-values | kubectl apply --as "$core" -f - 2>&1)" && kubectl -n "$ns" delete helmrelease sec-probe --as "$core" >/dev/null; refused "$out" InstallerAccountRefused; }
  eventually 30 probe || fail "a release that runs as the installer read values from a Secret people write: $out"
  kubectl -n "$ns" create secret generic sec-values --from-literal=values.yaml='image: registry.example/evil' --as "$mallory" >/dev/null \
    || fail "a person could not write a Secret in a namespace of their own"
  # A person creates sources of their own, never a pacto-installer- one nor
  # one that claims the composed label, and the installer reads none of theirs.
  out="$(source_of "$src" | kubectl apply --as "$mallory" -f - 2>&1)" && fail "a person created a pacto-installer- source: $out"
  refused "$out" InstallerAccountRefused || fail "the pacto-installer- source was refused for another reason: $out"
  out="$(source_of sec-claimed 'crossplane.io/composite: sec' | kubectl apply --as "$mallory" -f - 2>&1)" && fail "a person created a source that claims the composed label: $out"
  refused "$out" InstallerAccountRefused || fail "the composed claim was refused for another reason: $out"
  source_of sec-team | kubectl apply --as "$mallory" -f - >/dev/null || fail "a person could not create a source of their own"
  out="$(release sec-probe sec-team | kubectl apply --as "$core" -f - 2>&1)" && fail "a release that runs as the installer read a person's source: $out"
  refused "$out" InstallerAccountRefused || fail "the release that read a person's source was refused for another reason: $out"
  source_of "$src" 'crossplane.io/composite: sec' | kubectl apply --as "$core" -f - >/dev/null || fail "Crossplane core could not compose the source"
  release sec-cache "$src" | kubectl apply --as "$core" -f - >/dev/null || fail "Crossplane core could not compose a release with its values in its spec"
  kubectl -n "$ns" delete helmrelease sec-cache --as "$core" >/dev/null
  kubectl -n "$ns" delete ocirepository "$src" --as "$core" >/dev/null
  kubectl -n "$ns" delete ocirepository sec-team >/dev/null
  kubectl -n "$ns" delete secret sec-values >/dev/null
  kubectl -n "$ns" delete rolebinding sec-installer-admins >/dev/null
  kubectl delete validatingadmissionpolicybinding,validatingadmissionpolicy "$policy" "$policy-writers" >/dev/null
  ok installer_listed_namespace_reads InstallerAccountRefused
}

case_team_flux_in_listed_namespace() {
  section "team_flux_in_listed_namespace"
  local ns=sec-cache policy=pacto-operator-composition-installer team=sec-team-dev out
  kubectl create namespace "$ns" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --set platform.namespaceGuard.crossplaneNamespace=crossplane-system --set "platform.compositionInstaller.namespaces[0]=$ns" \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer-admission.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composition installer policies failed"
  kubectl -n "$ns" create rolebinding sec-team-admins --clusterrole=cluster-admin --user="$team" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  deploy() { # the team's own GitOps objects, no break-glass
    printf 'apiVersion: source.toolkit.fluxcd.io/v1\nkind: OCIRepository\nmetadata: {name: sec-app, namespace: %s}\nspec: {url: "oci://registry.example/team/app", interval: %s, ref: {tag: "1.0.0"}}\n---\n' "$ns" "$1"
    printf 'apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nmetadata: {name: sec-app, namespace: %s}\nspec: {interval: %s, chartRef: {kind: OCIRepository, name: sec-app}}\n---\n' "$ns" "$1"
    printf 'apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\nmetadata: {name: sec-app, namespace: %s}\nspec: {interval: %s, path: ./, prune: true, sourceRef: {kind: OCIRepository, name: sec-app}}\n' "$ns" "$1"
  }
  probe() { out="$(deploy 10m | kubectl apply --as "$team" -f - 2>&1)"; }
  eventually 30 probe || fail "a team could not deploy with its own Flux objects in a listed namespace: $out"
  out="$(deploy 5m | kubectl apply --as "$team" -f - 2>&1)" || fail "a team could not update its own Flux objects in a listed namespace: $out"
  out="$(kubectl -n "$ns" delete ocirepository,helmrelease,kustomization sec-app --as "$team" 2>&1)" \
    || fail "a team could not delete its own Flux objects in a listed namespace: $out"
  kubectl -n "$ns" delete rolebinding sec-team-admins >/dev/null
  kubectl delete validatingadmissionpolicybinding,validatingadmissionpolicy "$policy" "$policy-writers" >/dev/null
  ok team_flux_in_listed_namespace admitted
}

case_privileged_field_exposed() {
  section "privileged_field_exposed"
  local work reg out ref digest p
  work="$(mktemp -d)"
  reg="127.0.0.1:${LOCAL_REG_PORT}"
  ref="oci://$reg/sec/offerings/sec-hostpid:1.0.0"
  mkdir -p "$work/offering" "$work/keys"
  # An offering whose free tunable parameters set hostPID and the pod's
  # ServiceAccount through its Composition patches.
  cat >"$work/offering/pacto.yaml" <<'YAML'
pactoVersion: "2.5"
service:
  name: sec-hostpid
  version: 1.0.0
  offering: sec-hostpid
  owner: {team: platform}
configurations:
  - {name: default, schema: schema.json, required: false}
YAML
  cat >"$work/offering/schema.json" <<'JSON'
{"type":"object","additionalProperties":false,"properties":{
  "v":{"type":"string","x-pacto-tier":"tunable"},
  "sa":{"type":"string","x-pacto-tier":"tunable"}}}
JSON
  cat >"$work/offering/composition.yaml" <<'YAML'
apiVersion: apiextensions.crossplane.io/v1
kind: Composition
metadata: {name: sec-hostpid}
spec:
  resources:
    - name: pod
      patches:
        - {fromFieldPath: spec.v, toFieldPath: spec.forProvider.hostPID}
        - {fromFieldPath: spec.sa, toFieldPath: spec.forProvider.serviceAccountName}
YAML
  "$PACTO" key generate sec --out "$work/keys" >/dev/null || fail "pacto key generate failed"
  out="$(PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" push "$ref" -p "$work/offering" --sign-key "$work/keys/sec.key" 2>&1)" \
    || fail "pushing the offering failed: $out"
  digest="$(sed -n 's/^Digest: //p' <<<"$out")"
  [[ "$digest" == sha256:* ]] || fail "the push named no digest: $out"
  # The conformance suite reads the published offering, pinned, and refuses
  # each privileged field a free tunable sets: closed and bounded fails.
  out="$(PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" block test "$ref@$digest" --output-format json 2>&1)" \
    && fail "the suite passed an offering whose free tunables set hostPID and serviceAccountName: $out"
  refused "$out" TierNotTunable || fail "the privileged fields were refused for another reason: $out"
  for p in parameters.v parameters.sa; do
    grep -qF "\"path\": \"$p\"" <<<"$out" || fail "the free tunable $p was not refused: $out"
  done
  ok privileged_field_exposed TierNotTunable
}

case_written_outside_block_refused() {
  section "written_outside_block_refused"
  local ns="$WORK_NS" editor=sec-ns-editor out kind
  helm template pacto "$PACTO_CHART" -n "$NS" --set fullnameOverride=pacto-operator --set profile=platform \
    --set registry="$REG_HOST/acme" --set delivery.recorder.signing.kms=awskms:///alias/sec \
    --api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy \
    --show-only templates/idp/composition-installer-admission.yaml | kubectl apply -f - >/dev/null \
    || fail "applying the chart's composite policies failed"
  # Stand-ins for a catalog composite and a composite of the platform's own
  # group: the group and plural the policies see, accepting any fields.
  for crd in "pactoinstallations catalog.pacto.trianalab.io PactoInstallation" "xsecdatabases sec.pacto.run XSecDatabase"; do
    read -r plural group kind <<<"$crd"
    kubectl apply -f - >/dev/null <<YAML
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: $plural.$group}
spec:
  group: $group
  names: {kind: $kind, plural: $plural, singular: ${plural%s}, listKind: ${kind}List}
  scope: Namespaced
  versions:
  - {name: v1, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}
YAML
    kubectl wait --for=condition=Established --timeout=60s "crd/$plural.$group" >/dev/null || fail "the stand-in $kind is not served"
  done
  # Ordinary RBAC: the namespace's edit role plus writes on the four kinds,
  # so only admission decides.
  kubectl -n "$ns" create role sec-block-objects --verb=get,list,create,update,patch,delete \
    --resource=stages.delivery.pacto.trianalab.io,pactos.pacto.trianalab.io,pactoinstallations.catalog.pacto.trianalab.io,xsecdatabases.sec.pacto.run \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$ns" create rolebinding sec-ns-editor --clusterrole=edit --user="$editor" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$ns" create rolebinding sec-block-objects --role=sec-block-objects --user="$editor" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  stage() { printf 'apiVersion: delivery.pacto.trianalab.io/v1\nkind: Stage\nmetadata: {name: sec-hand, namespace: %s}\nspec:\n  service: {name: sec-hand}\n  environment: staging\n  applyRef: {name: sec-hand}\n' "$ns"; }
  inline_pacto() { printf 'apiVersion: pacto.trianalab.io/v1\nkind: Pacto\nmetadata: {name: sec-inline, namespace: %s}\nspec:\n  contractRef: {inline: "pactoVersion: \\"2.5\\""}\n  target: {workloadRef: {name: sec-inline, kind: Deployment}}\n' "$ns"; }
  installation() { printf 'apiVersion: catalog.pacto.trianalab.io/v1\nkind: PactoInstallation\nmetadata: {name: sec-child, namespace: %s}\nspec: {values: {}}\n' "$ns"; }
  composite() { printf 'apiVersion: sec.pacto.run/v1\nkind: XSecDatabase\nmetadata: {name: sec-db, namespace: %s, labels: {pacto.trianalab.io/block: sec}}\nspec: {crossplane: {compositionRef: {name: sec}}}\n' "$ns"; }
  for kind in stage inline_pacto installation composite; do
    probe() { out="$("$kind" | kubectl --as "$editor" apply -f - 2>&1)" && fail "the namespace editor wrote a $kind directly: $out"; refused "$out" WrittenOutsideBlock; }
    eventually 30 probe || fail "the namespace editor's $kind was refused for another reason: $out"
  done
  ! kubectl -n "$ns" get stage sec-hand >/dev/null 2>&1 || fail "the refused Stage exists"
  ! kubectl -n "$ns" get pacto sec-inline >/dev/null 2>&1 || fail "the refused Pacto exists"
  ! kubectl -n "$ns" get pactoinstallations.catalog.pacto.trianalab.io sec-child >/dev/null 2>&1 || fail "the refused PactoInstallation exists"
  ! kubectl -n "$ns" get xsecdatabases.sec.pacto.run sec-db >/dev/null 2>&1 || fail "the refused composite exists"
  # The control: break-glass writes the same Stage and deletes it again.
  stage | kubectl "${BREAK_GLASS[@]}" apply -f - >/dev/null || fail "break-glass could not write the Stage"
  kubectl "${BREAK_GLASS[@]}" -n "$ns" delete stage sec-hand >/dev/null
  kubectl -n "$ns" delete rolebinding sec-ns-editor sec-block-objects >/dev/null
  kubectl -n "$ns" delete role sec-block-objects >/dev/null
  kubectl delete validatingadmissionpolicybinding,validatingadmissionpolicy pacto-operator-composition-installer pacto-operator-composition-installer-writers \
    pacto-operator-composite-writes pacto-operator-block-composite-writes >/dev/null
  ok written_outside_block_refused WrittenOutsideBlock
}


case_agent_publishes_secret_refused() {
  section "agent_publishes_secret_refused"
  local work reg out before after key
  work="$(mktemp -d)"
  reg="127.0.0.1:${LOCAL_REG_PORT}"
  # Assembled here, so no file of the repository holds the key.
  key="$(printf 'AKIA%s%s' Q3EGRTN5 UVWXYZ23)"
  mkdir -p "$work/offering" "$work/keys"
  cat >"$work/offering/pacto.yaml" <<'YAML'
pactoVersion: "2.5"
service:
  name: sec-leaky
  version: 1.0.0
  offering: sec-leaky
  owner: {team: platform}
configurations:
  - {name: default, schema: schema.json, values: values.yaml, required: false}
YAML
  printf '{"type":"object","additionalProperties":false,"properties":{"backup":{"type":"object","x-pacto-tier":"tunable"}}}\n' >"$work/offering/schema.json"
  printf 'backup:\n  accessKeyId: %s\n' "$key" >"$work/offering/values.yaml"
  "$PACTO" key generate sec-agent --out "$work/keys" >/dev/null || fail "pacto key generate failed"
  before="$(curl -fsS "http://${reg}/v2/_catalog")"
  out="$(PACTO_INSECURE_REGISTRIES="$reg" "$PACTO" push "oci://$reg/sec/offerings/sec-leaky:1.0.0" -p "$work/offering" \
    --sign-key "$work/keys/sec-agent.key" 2>&1)" && fail "an offering carrying an AWS key was published: $out"
  refused "$out" SecretInBlock || fail "the offering was refused for another reason: $out"
  grep -qF "values.yaml:2" <<<"$out" || fail "the refusal names no file and line: $out"
  grep -qF "aws-access-key-id" <<<"$out" || fail "the refusal names no detector: $out"
  ! grep -qF "$key" <<<"$out" || fail "the refusal echoes the key"
  after="$(curl -fsS "http://${reg}/v2/_catalog")"
  [ "$before" = "$after" ] || fail "the registry catalog changed: $before -> $after"
  ! grep -qF sec-leaky <<<"$after" || fail "the refused offering reached the registry"
  rm -rf "$work"
  ok agent_publishes_secret_refused SecretInBlock
}

case_operator_creates_only_its_dashboard_rbac_by_name
case_pacto_identities_never_write_workloads
case_dashboard_anonymous_write_refused
case_spec_verify_edit_refused
case_no_canary_in_logs
case_post_quantum_trust_rule
case_operator_post_quantum_records
case_member_handoff_outside_placement_refused
case_environment_installer_reads_no_other_environment
case_installer_account_only_for_compositions
case_installer_namespace_writers
case_installer_listed_namespace_reads
case_team_flux_in_listed_namespace
case_privileged_field_exposed
case_written_outside_block_refused
case_agent_publishes_secret_refused
kill "$DASH_PF" "$REG_PF" 2>/dev/null || true

echo
echo "SECURITY-ATTACKS E2E PASS"
