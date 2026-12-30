#!/usr/bin/env bash
# Kind acceptance for producers on a member (515-S5b, #576): a producer whose
# install names a member installs there by digest and nowhere else, an
# offering available in the member's environment reads ProducerNotInstalled
# until it lands, the member's claim renders on the member, its connection
# Secret stays in the member's service namespace and the workload reads it.
#
#   zot ($ZOT)          on the kind docker network, plain HTTP: the one
#                       registry both clusters read and write
#   hub ($CLUSTER)      profile platform with Crossplane and the producer installer,
#                       delivery with the approver signer alice joins with
#   member ($MEMBER)    profile platform with Flux, Crossplane, the Evidence Server,
#                       the recorder, the Crossplane adapter and the producer
#                       installer, the Stage invoices-staging of team-billing
#
# carol is the one publisher trusted for producer on both clusters
# (producer-lib.sh); joinsign plays alice approving the member on the hub.
#
# It proves, in this order:
#   1. case_producer_not_installed_then_clears: with the kube-secret offering
#      available in staging, its Composition's content changed under Pacto's
#      labels and source annotation and invoices 0.1.0 running there, the
#      provision Operation on the member is held with ProducerNotInstalled;
#      once the installer writes the Composition back and carol publishes
#      provider-kubernetes naming the member, it clears;
#   2. case_member_pulls_producer_by_digest: the member's installer applied
#      the Provider pinned by digest and the hosted Composition, and the hub,
#      whose identity the producers do not name, holds neither;
#   3. case_claim_renders_on_member: invoices' claim renders its XR on the
#      member, Ready;
#   4. case_secret_local_hub_holds_none: the connection Secret is in
#      team-billing on the member, and the hub holds no Secret of that name in
#      any namespace;
#   5. case_workload_reads_secret: the harness owns the Kustomization of
#      invoices-staging, so Pacto leaves its patches alone (it patches only
#      one it created) and the Deployment reads the connection Secret itself;
#      the pod reads it through envFrom and Resources reads wired: yes;
#   6. case_member_delete_refused_while_in_use: once the member advertises
#      staging (the invoices Pacto it runs carries the environment label),
#      planning its delete on the hub is refused EnvironmentInUse naming
#      environment staging, read from the hub's members (an unread hub
#      refuses with the same code and names none).
# shellcheck disable=SC2016  # the jq filters name jq variables
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/producer-lib.sh
source "$(dirname "$0")/producer-lib.sh"

CLUSTER="${KIND_CLUSTER:-pacto-515s5b}"
MEMBER="${KIND_MEMBER:-pacto-515s5b-member}"
NS=pacto-system
DNS=pacto-delivery
APP_NS=team-billing
ZOT=pacto-515s5b-zot
DETECTED=pacto-operator-detected
FIX="$HERE/fixtures/producers"
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
FLUX_LAYER_TYPE=application/vnd.cncf.flux.content.v1.tar+gzip
SOURCE=https://github.com/acme/billing
SOURCE_ID=814795555 # the fake forge's immutable id of SOURCE (testutil.RepositoryID)
CI_SUBJECT="$SOURCE/.github/workflows/release.yml@refs/heads/main"
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","kubernetes-admin"]'
XR=xkubesecrets.e2e.pacto.run
RES=invoices-config-staging
VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"

for t in jq helm docker curl oras openssl; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done
WORK="$(mktemp -d)"
KEYS="$WORK/keys"
mkdir -p "$KEYS"
SIGSTORE_PID=
teardown() {
  docker rm -f "$ZOT" >/dev/null 2>&1 || true
  kind delete cluster --name "$MEMBER" >/dev/null 2>&1 || true
  delete_cluster
}
dump_member() {
  echo "--- member: packages, compositions, XRs, operations ---"
  kubectl --context "kind-$MEMBER" get providers.pkg.crossplane.io,compositions.apiextensions.crossplane.io,"$XR" -A -o yaml || true
  kubectl --context "kind-$MEMBER" -n "$APP_NS" get stages,operations,kustomizations -o yaml || true
  kubectl --context "kind-$MEMBER" -n "$NS" logs "deploy/$INSTALLER" --tail=200 || true
  kubectl --context "kind-$MEMBER" -n "$NS" logs deploy/pacto-operator-crossplane-adapter --tail=200 || true
  # A Provider with no status means the member's Crossplane never reconciled
  # it: its revisions, events and logs say why.
  echo "--- member: Crossplane provider revisions, events and logs ---"
  kubectl --context "kind-$MEMBER" get providerrevisions.pkg.crossplane.io -o yaml || true
  kubectl --context "kind-$MEMBER" -n "$NS" get events --sort-by=.lastTimestamp || true
  kubectl --context "kind-$MEMBER" -n "$NS" logs deploy/crossplane --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_member; }; [ -z "$SIGSTORE_PID" ] || kill "$SIGSTORE_PID" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT

section "two kind clusters, the images, pacto, keylesssign and joinsign"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
pull_pinned "$PAUSE_IMG"
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
JOINSIGN="$WORK/joinsign"
(cd "$_PACTO_ROOT" && CGO_ENABLED=0 go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign && CGO_ENABLED=0 go build -o "$JOINSIGN" ./tests/acceptance/kind/joinsign) \
  || fail "building keylesssign and joinsign failed"
ensure_cluster
KC_H="$KUBECONFIG"
kind get clusters | grep -qx "$MEMBER" || infra "create kind cluster $MEMBER" kind create cluster --name "$MEMBER" --wait 90s
KC_M="$(mktemp)"
kind get kubeconfig --name "$MEMBER" >"$KC_M"
KUBECONFIG="$(mktemp)"; export KUBECONFIG
KUBECONFIG="$KC_H:$KC_M" kubectl config view --flatten >"$KUBECONFIG"
CTX_H="kind-$CLUSTER"
CTX_M="kind-$MEMBER"
hk() { kubectl --context "$CTX_H" "$@"; }
mk() { kubectl --context "$CTX_M" "$@"; }
kubectl config use-context "$CTX_H" >/dev/null
infra "load the images into the hub" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PACTO_CROSSPLANE_IMAGE%@*}"
CLUSTER="$MEMBER" infra "load the images into the member" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PACTO_CROSSPLANE_IMAGE%@*}" "${PAUSE_IMG%@*}"
for ctx in "$CTX_H" "$CTX_M"; do
  for n in "$NS" "$DNS" "$APP_NS"; do kubectl --context "$ctx" create ns "$n" --dry-run=client -o yaml | kubectl --context "$ctx" apply -f - >/dev/null; done
done
mk label namespace "$APP_NS" delivery.pacto.trianalab.io/managed-by=pacto --overwrite >/dev/null
H_UID="$(hk get ns kube-system -o jsonpath='{.metadata.uid}')"

section "zot on the kind network, carol's Sigstore and the CI's signatures"
pull_pinned "$PACTO_REGISTRY_IMAGE"
docker rm -f "$ZOT" >/dev/null 2>&1 || true
mkdir -p "$WORK/zot"
echo '{"distSpecVersion":"1.1.0","storage":{"rootDirectory":"/var/lib/registry"},"http":{"address":"0.0.0.0","port":"5000","compat":["docker2s2"]},"log":{"level":"info"}}' >"$WORK/zot/config.json"
chmod -R a+rX "$WORK/zot"
docker run -d --name "$ZOT" --network kind -v "$WORK/zot:/etc/zot:ro" "${PACTO_REGISTRY_IMAGE%@*}" serve /etc/zot/config.json >/dev/null
REG="$(docker inspect -f '{{(index .NetworkSettings.Networks "kind").IPAddress}}' "$ZOT"):5000"
answers() { curl -fsS -o /dev/null "http://$REG/v2/"; }
eventually 30 answers || { docker logs "$ZOT" >&2; fail "zot at $REG does not answer"; }
PREG="$REG/acme"
export PACTO_INSECURE_REGISTRIES="$REG"
reg() { "$@"; }
person_sigstore "$KEYS"
pass "zot at $REG; carol's Sigstore at $OIDC_ISSUER"

section "helm install pacto on the member (platform, its own delivery) and on the hub"
RECORDER_KEY="$KEYS/recorder.pem"
openssl genpkey -algorithm ed25519 -out "$RECORDER_KEY" 2>/dev/null || fail "openssl could not generate the recorder's key"
mk -n "$DNS" create secret generic recorder-key --from-file=key.pem="$RECORDER_KEY" >/dev/null
"$PACTO" evidence keygen --out "$KEYS/evidence" --key-id runtime >/dev/null
mk -n "$NS" create secret generic pacto-operator-evidence-trust --from-file="$(ls "$KEYS"/evidence/*.pub)" >/dev/null
SETS=(--set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never
      --set fullnameOverride=pacto-operator --set controller.stabilizationWindow=5s --set registry="$PREG"
      --set "insecureRegistries[0]=$REG" --set "delivery.insecureRegistries[0]=$REG" --set delivery.createNamespace=false
      --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never
      --set profile=platform --set platform.crossplane.install=true -f "$KEYS/producer-values.yaml")
helm install pacto "$PACTO_CHART" -n "$NS" --kube-context "$CTX_M" "${SETS[@]}" --set platform.flux.install=true --set dashboard.enabled=false \
  --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.publishers.registry=ghcr.io/acme --set-json 'declare.teamRepositories={"platform":["*/*","*/*/*","*/*/*/*","*/*/*/*/*"]}' --set-json "declare.teamSourceRepositories={\"platform\":[{\"repository\":\"$SOURCE\",\"id\":\"$SOURCE_ID\"}]}" --set declare.sourceOwnerId=1174237615 \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
  --wait --timeout 300s >/dev/null || fail "helm install pacto on the member did not roll out"
helm install pacto "$PACTO_CHART" -n "$NS" --kube-context "$CTX_H" "${SETS[@]}" --set delivery.enabled=true \
  --wait --timeout 300s >/dev/null || fail "helm install pacto on the hub did not roll out"
for ctx in "$CTX_M" "$CTX_H"; do
  kubectl --context "$ctx" -n "$NS" rollout status deploy/crossplane --timeout=180s >/dev/null || fail "Crossplane is not Ready in $ctx"
  kubectl --context "$ctx" -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  kubectl --context "$ctx" -n "$NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null || fail "the operator is not Ready in $ctx"
  installer_runs() { kubectl --context "$ctx" -n "$NS" get deploy "$INSTALLER" >/dev/null 2>&1; }
  eventually 120 installer_runs || fail "the operator never ran $INSTALLER in $ctx"
done
mk apply -f "$HERE/fixtures/provisioning/functions.yaml" >/dev/null
pass "member and hub run Crossplane and $INSTALLER"

section "alice approves the member on the hub"
detected() { mk -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null; }
published_join() { [ -n "$(detected | jq -r '.installation.snapshotKeyID // ""')" ]; }
eventually 90 published_join || fail "the member never published its snapshot: $(detected | jq -c .installation)"
M_UID="$(detected | jq -r .cluster)"
K1="$(detected | jq -r .installation.snapshotKeyID)"
P1="$(detected | jq -r .installation.snapshotKey)"
[ "$H_UID" != "$M_UID" ] || fail "hub and member report one kube-system UID: $H_UID"
cluster_approver_role "$CTX_H"
hk create clusterrolebinding pacto-cluster-approver --clusterrole=pacto-cluster-approver --user=oidc:alice@acme.test \
  --dry-run=client -o yaml | hk apply -f - >/dev/null
JOIN_ROOT="$KEYS/root-join.json"
JOIN_ISS=https://idp-join.acme.test
"$JOINSIGN" -root "$JOIN_ROOT" -registry "$PREG" -hub "$H_UID" -cluster "$M_UID" -issuer "$JOIN_ISS" \
  -approver oidc:alice@acme.test -email alice@acme.test -key "sha256:$K1" -public-key "$P1" || fail "joinsign could not approve $M_UID"
signers="$(jq -nc --arg i "$JOIN_ISS" --rawfile r "$JOIN_ROOT" '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
helm upgrade pacto "$PACTO_CHART" -n "$NS" --kube-context "$CTX_H" --reuse-values --set-json "delivery.identities.signers=$signers" \
  --wait --timeout 240s >/dev/null || fail "the hub did not take alice's signer"
approved() { "$PACTO" cluster list --context "$CTX_H" --registry "$PREG" --output-format json | jq -e --arg u "$M_UID" 'any(.clusters[]; .uid == $u and .state == "approved")' >/dev/null; }
eventually 60 approved || fail "the hub does not read $M_UID approved"
pass "member $M_UID is approved on hub $H_UID"

section "the kube-secret offering and invoices 0.1.0, signed by acme's CI"
KS_REPO="$PREG/platform/producers/kube-secret"
# The producer is pinned by digest once published; until then the offering
# names the digest the publish will write, so the plan is read before the
# publish and the publish must write exactly it.
# The plan's outputs name the Secret the Composition composes, named like the
# resource: a composed Secret is allowed only as the declared connection Secret.
KS_VALUES="$(jq -nc --arg m "$M_UID" '{type: "hosted", install: [{member: $m}], offeringOutputs: {keys: ["endpoint"], secret: "{name}"}}')"
kubectl config use-context "$CTX_H" >/dev/null
mkdir -p "$WORK/kube-secret"
cp "$FIX/member/xrd.yaml" "$FIX/member/composition.yaml" "$WORK/kube-secret/"
cp -R "$FIX/offering" "$WORK/offering"
sed -i.bak 's/kube-config/kube-secret/g; s/One ConfigMap/One connection Secret/' "$WORK/offering/pacto.yaml" && rm -f "$WORK/offering/pacto.yaml.bak"
# The class selects the Composition: the adapter renders only a class the
# offering's class enum lists, so the offering offers kube-secret's one.
SCHEMA="$WORK/offering/configuration/provisioning.schema.json"
jq '.properties.class = {type: "string", enum: ["kube-secret"]}' "$SCHEMA" >"$SCHEMA.new" && mv "$SCHEMA.new" "$SCHEMA"
# offering_producer DIGEST — the offering's producers.yaml naming kube-secret
# at DIGEST for staging, with its connection key and the Secret, named like
# the resource, it lands in.
offering_producer() {
  printf 'producers:\n  staging: oci://%s:1.0.0@%s\ncost: none\ncreates:\n  - {group: e2e.pacto.run, kind: XKubeSecret}\noutputs:\n  keys: [endpoint]\n  secret: "{name}"\n' "$KS_REPO" "$1" \
    >"$WORK/offering/producers.yaml"
}
# The producer is published first and installed nowhere: it names the member,
# whose provider-kubernetes is not published yet, so the Composition cannot
# compose and ProducerNotInstalled holds the provision until it is.
KS_DIGEST="$(publish_producer kube-secret "$KS_VALUES" --start "scratch:$WORK/kube-secret" --version 1.0.0)"
offering_producer "$KS_DIGEST"
OFFERING_DIGEST="$("$PACTO" push "oci://$PREG/kube-secret:1.0.0" -p "$WORK/offering" 2>&1 | grep -oE 'sha256:[0-9a-f]{64}' | head -1)"
[ -n "$OFFERING_DIGEST" ] || fail "pushing the kube-secret offering resolved no digest"
OFFERING_REF="oci://$PREG/kube-secret@$OFFERING_DIGEST"
mkdir -p "$WORK/invoices/environments"
cat >"$WORK/invoices/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: invoices
  version: 0.1.0
  owner: {team: team-billing, dri: d, contacts: [{type: email, value: billing@e.com, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
environments: [{name: staging}]
dependencies:
  - {name: kube-secret, ref: "oci://$PREG/kube-secret", required: true, compatibility: ^1.0.0}
configurations:
  - {name: config, ref: "$OFFERING_REF", configuration: provisioning, required: true, values: {class: kube-secret, data: e2e}}
YAML
C_REF="oci://$PREG/invoices@$("$PACTO" push "oci://$PREG/invoices:0.1.0" -p "$WORK/invoices" 2>&1 | grep -oE 'sha256:[0-9a-f]{64}' | head -1)"
tree="$(mktemp -d)"
cat >"$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: invoices}
spec:
  replicas: 1
  selector: {matchLabels: {app: invoices}}
  template:
    metadata: {labels: {app: invoices}}
    spec:
      containers: [{name: app, image: "${PAUSE_IMG%@*}", envFrom: [{secretRef: {name: $RES, optional: true}}]}]
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: invoices, labels: {delivery.pacto.trianalab.io/environment: staging}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$C_REF"}
  target: {workloadRef: {name: invoices, kind: Deployment}}
YAML
tar -czf "$WORK/invoices.tgz" -C "$tree" .
D_INV="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
  --annotation "delivery.pacto.trianalab.io/contract=$C_REF" --annotation "org.opencontainers.image.source=$SOURCE" \
  "$REG/acme/apps/invoices:held-0.1.0" "$WORK/invoices.tgz:$FLUX_LAYER_TYPE")"
# The CI signs through the same private Sigstore carol logs in to, whose root
# both installations already trust.
"$SIGN_BIN" -root "$KEYS/trusted_root.json" -fulcio "$FULCIO_URL" -tsa "$TSA_URL" -registry "$REG" -subject "$CI_SUBJECT" -repository "$SOURCE" \
  "acme/apps/invoices@$D_INV" "acme/kube-secret@$OFFERING_DIGEST" || fail "signing invoices and the kube-secret offering failed"
pass "kube-secret $KS_DIGEST, its offering $OFFERING_DIGEST and invoices 0.1.0 ($D_INV) are published"

section "case_producer_not_installed_then_clears"
TIMING_PHASE=not_installed
# A Composition that keeps Pacto's labels and source annotation but holds
# other content is no install: change the step of the kube-secret
# Composition the member's installer applied (it leaves an object whose
# source it already wrote) and the provision reads ProducerNotInstalled
# until the installer writes the artifact's content back.
COMP=compositions.apiextensions.crossplane.io
has_comp() { mk get "$COMP" kube-secret >/dev/null 2>&1; }
eventually 200 has_comp || fail "the member's installer never applied the kube-secret Composition"
mk patch "$COMP" kube-secret --type=json -p '[{"op": "replace", "path": "/spec/pipeline/0/step", "value": "spoofed"}]' >/dev/null \
  || fail "changing the content of the kube-secret Composition failed"
mk "${HAND[@]}" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: invoices-deployer, namespace: $APP_NS}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: invoices-deployer, namespace: $APP_NS}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: admin}
subjects: [{kind: ServiceAccount, name: invoices-deployer}]
---
# admin aggregates no pactos: the deployer applies the contract's Pacto too.
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: invoices-deployer-pacto, namespace: $APP_NS}
rules: [{apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: invoices-deployer-pacto, namespace: $APP_NS}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: invoices-deployer-pacto}
subjects: [{kind: ServiceAccount, name: invoices-deployer}]
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: invoices, namespace: $APP_NS, labels: {delivery.pacto.trianalab.io/apply-ref: invoices-staging}}
spec: {interval: 1m, url: "oci://$REG/acme/apps/invoices", insecure: true, ref: {tag: unreleased}}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: invoices, namespace: $APP_NS}
spec:
  interval: 1m
  prune: true
  sourceRef: {kind: OCIRepository, name: invoices}
  targetNamespace: $APP_NS
  serviceAccountName: invoices-deployer
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: invoices-staging, namespace: $APP_NS}
spec:
  service: {name: invoices}
  environment: staging
  applyRef: {kind: OCIRepository, name: invoices}
  workload: {kind: Deployment, name: invoices}
  candidates: {registry: {repository: "$REG/acme/apps/invoices"}}
  startLevel: auto-nonbreaking
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 20s}}
YAML
oras tag --plain-http "$REG/acme/apps/invoices@$D_INV" 0.1.0 >/dev/null || fail "tagging invoices 0.1.0 failed"
mops() { mk -n "$APP_NS" get operations -o json; }
prov_op() { mops | jq -r '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision")][0].metadata.name // empty'; }
has_prov() { [ -n "$(prov_op)" ]; }
eventually 200 has_prov || fail "no provision Operation of invoices appeared on the member: $(mops | jq -c '[.items[] | {n: .metadata.name, t: .spec.type, p: .status.phase}]')"
PROV="$(prov_op)"
not_installed() { mk -n "$APP_NS" get operation "$PROV" -o json | jq -e '[.status.plan.verdicts[]? | select(.citation.code // "" | contains("ProducerNotInstalled"))] | length > 0' >/dev/null; }
eventually 60 not_installed || fail "$PROV does not read ProducerNotInstalled: $(mk -n "$APP_NS" get operation "$PROV" -o jsonpath='{.status.plan}')"
PK_VALUES="$(jq -nc --arg p "$PROVIDER_KUBERNETES" --arg m "$M_UID" '{type: "provider", package: $p, install: [{member: $m}]}')"
PK_DIGEST="$(publish_producer provider-kubernetes "$PK_VALUES" --version 1.4.1)"
infra "Crossplane on the member fetches provider-kubernetes from xpkg.crossplane.io" package_healthy mk providers.pkg.crossplane.io provider-kubernetes
sed "s/CROSSPLANE_NAMESPACE/$NS/; s/SERVICE_NAMESPACE/$APP_NS/" "$FIX/member/provider-kubernetes.yaml" | mk apply -f - >/dev/null
mk delete "$COMP" kube-secret >/dev/null || fail "deleting the changed kube-secret Composition failed"
cleared() { ! not_installed || [ "$(mk -n "$APP_NS" get operation "$PROV" -o jsonpath='{.status.phase}')" = Concluded ]; }
eventually 120 cleared || fail "$PROV still reads ProducerNotInstalled after the install landed"
pass "$PROV read ProducerNotInstalled while the kube-secret Composition held other content under Pacto's labels, and cleared once the installer wrote it back and provider-kubernetes ($PK_DIGEST) landed"

section "case_member_pulls_producer_by_digest"
TIMING_PHASE=member_pulls
prov="$(mk get providers.pkg.crossplane.io provider-kubernetes -o json --show-managed-fields)"
jq -e --arg p "$PROVIDER_KUBERNETES" '.spec.package == $p and .spec.skipDependencyResolution == true' <<<"$prov" >/dev/null \
  || fail "the member's Provider is not pinned with dependency resolution off: $(jq -c .spec <<<"$prov")"
installed_by_pacto "$prov" provider-kubernetes || fail "the member's Provider is not the installer's"
composition_in() { mk get compositions.apiextensions.crossplane.io kube-secret >/dev/null 2>&1; }
eventually 60 composition_in || fail "the member's installer never applied kube-secret's Composition"
never_on_hub() { ! hk get providers.pkg.crossplane.io provider-kubernetes >/dev/null 2>&1 && ! hk get compositions.apiextensions.crossplane.io kube-secret >/dev/null 2>&1; }
always 10 never_on_hub || fail "the hub installed a producer that names only the member"
pass "the member pulled provider-kubernetes by digest and kube-secret's Composition; the hub holds neither"

section "case_claim_renders_on_member"
TIMING_PHASE=claim_renders
xr_ready() { mk -n "$APP_NS" get "$XR" "$RES" -o json 2>/dev/null | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null; }
# member_object_diag — what the composed Object and the provider say when the XR stays unready.
member_object_diag() {
  echo "  -- member Objects:"; mk get objects.kubernetes.m.crossplane.io -A -o json 2>&1 | jq -c '[.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)", ref: .spec.providerConfigRef, c: [.status.conditions[]? | {type, status, reason, message}]}]' 2>&1 | sed 's/^/    /'
  echo "  -- member provider-kubernetes pods:"; mk -n "$NS" get pods -o wide 2>&1 | grep -i kubernetes | sed 's/^/    /'
  echo "  -- member provider-kubernetes log:"; mk -n "$NS" logs -l pkg.crossplane.io/provider=provider-kubernetes --tail=40 2>&1 | sed 's/^/    /'
}
eventually 200 xr_ready || { member_object_diag; fail "the XR $APP_NS/$RES never read Ready on the member: $(mk -n "$APP_NS" get "$XR" "$RES" -o jsonpath='{.status}' 2>&1)"; }
! hk get "$XR" -A >/dev/null 2>&1 || [ -z "$(hk get "$XR" -A -o name 2>/dev/null)" ] || fail "the hub holds an XR of $XR"
pass "invoices' claim rendered $RES on the member, Ready"

section "case_secret_local_hub_holds_none"
TIMING_PHASE=secret_local
secret_on_member() { mk -n "$APP_NS" get secret "$RES" -o jsonpath='{.data.endpoint}' 2>/dev/null | grep -q .; }
eventually 60 secret_on_member || fail "the connection Secret $APP_NS/$RES is not on the member"
[ -z "$(hk get secrets -A --field-selector "metadata.name=$RES" -o name)" ] || fail "the hub holds a Secret named $RES"
pass "the connection Secret $RES is in $APP_NS on the member; the hub holds none of that name"

section "case_workload_reads_secret"
TIMING_PHASE=workload_reads
# Pacto writes the connection patch only on a Kustomization it created for a
# managed Stage; the harness's own is never touched.
unpatched() { mk -n "$APP_NS" get kustomization invoices -o json | jq -e '(.spec.patches // []) | length == 0' >/dev/null; }
always 10 unpatched || fail "Pacto patched the harness's Kustomization invoices: $(mk -n "$APP_NS" get kustomization invoices -o jsonpath='{.spec.patches}')"
env_has_key() {
  mk -n "$APP_NS" get pods -l app=invoices -o json | jq -e --arg s "$RES" 'any(.items[].spec.containers[].envFrom[]?; .secretRef.name == $s)' >/dev/null
}
eventually 120 env_has_key || fail "the invoices pod does not read $RES through envFrom"
kubectl config use-context "$CTX_M" >/dev/null
# The member's adapter reports provisioning to its own Evidence Server, the
# only source a provisioning status, and so wired, is read from.
EV_PF_PID="$(pf 5613 svc/pacto-evidence 8686)" || fail "port-forwarding the member's Evidence Server failed"
entity() { (cd "$WORK" && "$PACTO" fleet entity service invoices --local "" --k8s --evidence-url http://127.0.0.1:5613 --oci "$C_REF" --oci "$OFFERING_REF" 2>&1); }
wired() { entity | grep -q 'wired: yes'; }
eventually 60 wired || fail "Resources does not read wired: yes: $(entity | tail -20)"
kill "$EV_PF_PID" 2>/dev/null || true
pass "Pacto left the harness's Kustomization unpatched, the pod reads $RES and Resources reads wired: yes"

section "case_member_delete_refused_while_in_use"
TIMING_PHASE=member_in_use
kubectl config use-context "$CTX_H" >/dev/null
# The structured refusal, never a substring of a message: its code and the
# environment it names, which only a hub read whole can name.
member_in_use() {
  local del rc=0
  # A plan that succeeds is retried: the member may not have republished
  # its snapshot with staging yet.
  del="$("$PACTO" block plan "cluster-member/$M_UID" --action delete --registry "$PREG" -o json 2>"$WORK/member-delete.err")" || rc=$?
  printf '%s' "$del" >"$WORK/member-delete.json"
  [ "$rc" -ne 0 ] && jq -e '.refusal.code == "EnvironmentInUse" and (.refusal.message | test("in use by environment staging"))' <<<"$del" >/dev/null
}
eventually 120 member_in_use || fail "deleting member $M_UID was not refused EnvironmentInUse naming environment staging: $(cat "$WORK/member-delete.json" "$WORK/member-delete.err")"
pass "deleting member $M_UID on the hub is refused EnvironmentInUse, naming environment staging"
timing_end
