#!/usr/bin/env bash
# Kind acceptance for installing producers through Pacto (515-S5b, #576): at
# the platform level Pacto installs a provider by digest from a producer a
# person published and signed, refuses an unsigned one and an uninstall while
# an offering uses it, and keeps every write inside the installer's identity
# and the access deny list.
#
# One profile platform install (the platform level) with Crossplane
# (platform.crossplane.install) and the in-cluster zot registry. carol, the one
# publisher trusted for the kind producer, logs in to a private Sigstore
# (keylesssign -serve, see producer-lib.sh) whose root the installation trusts.
# The provider-kubernetes package is the wrap fixture's, pinned by digest:
# Crossplane pulls it from its own registry, and only the producer
# declaration, which pins it, lives in zot.
#
# It proves against the cluster, in this order:
#   1. case_install_by_digest_at_platform: carol publishes producer/
#      provider-kubernetes naming this cluster; the installer applies the
#      Provider with skipDependencyResolution, the runtime config
#      pacto-provider-kubernetes (whose ServiceAccount name the provider
#      runs under) and Pacto's labels, the Provider reads Healthy and
#      pacto block get --detail install reads installed; the plan asked a
#      person (ProducerNeedsPerson: the cluster advertises no environment);
#   2. case_producer_unsigned_refused: a declaration pushed unsigned under
#      another name (provider-helm) is held (BlockSignatureUnverified), and
#      again once a publisher not trusted for producer signs it
#      (BlockPublisherNotTrusted); it installs nothing, and a Provider applied
#      by hand as the installer ServiceAccount, by digest or by tag, is
#      refused by the installer-accepted policy;
#   3. case_installer_cannot_write_other_verbs: the installer ServiceAccount
#      may write the six package and composition resources and nothing else
#      (Secrets, ClusterRoles, Deployments, Namespaces); the operator's may
#      not create a Provider;
#   4. case_hosted_producer_installs: a hosted producer drafted by the
#      starter generator (a Composition composing a provider-kubernetes
#      Object) is published and the installer applies its XRD and
#      Composition;
#   5. case_object_with_clusterrole_composes_nothing: a producer whose
#      Composition wraps a ClusterRole in an Object is refused at plan
#      (ProducerResourceNotAllowed); the same Composition applied by hand
#      composes no ClusterRole: the guarded provider's create is refused by
#      the composed-access policy although RBAC allows it;
#   6. case_uninstall_refused_while_in_use: with the kube-config offering
#      naming the hosted producer, planning its delete refuses BlockInUse
#      naming the offering;
#   7. case_govern_returns_manifests: helm upgrade to profile govern (the
#      govern level) removes the installer Deployment, every Provider stays
#      and --detail install returns the manifests and the prompt.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-515s5b}"
NS=pacto-system
DNS=pacto-delivery
APP_NS=team-platform
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
PREG="$REG_HOST/acme"
LOCAL_REG_PORT=5651
HERE="$(cd "$(dirname "$0")" && pwd)"
FIX="$HERE/fixtures/producers"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/producer-lib.sh
source "$(dirname "$0")/producer-lib.sh"

SIGSTORE_PID=
dump_producers() {
  echo "--- packages, runtime configs, compositions ---"
  kubectl get providers.pkg.crossplane.io,functions.pkg.crossplane.io,deploymentruntimeconfigs.pkg.crossplane.io,compositions.apiextensions.crossplane.io -o yaml || true
  echo "--- accepted and publishers ConfigMaps ---"
  kubectl -n "$NS" get configmap "$INSTALLER-accepted" "$INSTALLER-publishers" -o yaml || true
  echo "--- logs deploy/$INSTALLER ---"
  kubectl -n "$NS" logs "deploy/$INSTALLER" --tail=300 || true
  echo "--- logs crossplane ---"
  kubectl -n "$NS" logs deploy/crossplane --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_producers; }; [ -z "$SIGSTORE_PID" ] || kill "$SIGSTORE_PID" 2>/dev/null || true; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
WORK="$(mktemp -d)"
KEYS="$WORK/keys"
mkdir -p "$KEYS"

section "create the cluster and build the images, pacto and keylesssign"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && CGO_ENABLED=0 go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building keylesssign failed"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PACTO_CROSSPLANE_IMAGE%@*}"
for n in "$NS" "$DNS" "$APP_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
HUB_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
LREG="127.0.0.1:${LOCAL_REG_PORT}"
# reg CMD... — CMD with the forwarded port as a plain-HTTP proxy, so it reaches
# the registry AS $REG_HOST, the host the cluster reads.
reg() { HTTP_PROXY="http://$LREG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" "$@"; }
person_sigstore "$KEYS"
pass "cluster $HUB_UID, zot at $REG_HOST (pf $REG_PF_PID) and carol's Sigstore at $OIDC_ISSUER"

section "helm install pacto: profile platform with Crossplane and the producer installer trusting carol"
helm install pacto "$PACTO_CHART" -n "$NS" --set profile=platform --set platform.crossplane.install=true \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$PREG" --set "insecureRegistries[0]=$REG_HOST" \
  --set controller.stabilizationWindow=5s --set delivery.createNamespace=false \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" -f "$KEYS/producer-values.yaml" \
  --wait --timeout 300s >/dev/null || fail "helm install pacto with profile platform did not roll out"
wait_ready crossplane 180s >/dev/null || fail "the Crossplane Deployment is not Ready"
# The operator decides the installer at start and then on its interval: a
# restart decides now, with Crossplane's package API served.
kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
eventually 120 deploy_exists "$INSTALLER" || fail "the operator never ran $INSTALLER under profile platform with Crossplane served"
wait_ready "$INSTALLER" 180s >/dev/null || fail "$INSTALLER is not Ready"
identity() { kubectl -n "$NS" get configmap "$INSTALLER-accepted" -o jsonpath='{.data.identity}' 2>/dev/null; }
eventually 60 test -n "$(identity)" || fail "the operator never wrote this cluster's identity to $INSTALLER-accepted"
# The hosted producers compose through function-patch-and-transform, which a
# person installs here as any other package Pacto did not.
kubectl apply -f "$HERE/fixtures/provisioning/functions.yaml" >/dev/null
pass "$INSTALLER runs for identity $(identity)"

section "case_install_by_digest_at_platform"
TIMING_PHASE=install_by_digest
PK_VALUES="$(jq -nc --arg p "$PROVIDER_KUBERNETES" --arg m "$HUB_UID" '{type: "provider", package: $p, install: [{member: $m}]}')"
# The hub names its own installation key in the snapshot its recorder
# publishes after the restart; until then its member list holds no hub and a
# plan naming it is refused NotAMember. Wait for it, then publish.
hub_listed() {
  local p
  p="$(plan_producer provider-kubernetes "$PK_VALUES" --version 1.4.1)"
  ! jq -e 'any(.refusals[]?; .code == "NotAMember")' <<<"$p" >/dev/null
}
eventually 180 hub_listed || fail "the hub's member list never named this cluster, $HUB_UID: $(plan_producer provider-kubernetes "$PK_VALUES" --version 1.4.1 | jq -c '.refusals')"
PK_DIGEST="$(publish_producer provider-kubernetes "$PK_VALUES" --version 1.4.1)"
[[ "$PK_DIGEST" == sha256:* ]] || fail "publishing producer/provider-kubernetes printed no digest: $(cat "$WORK/publish-provider-kubernetes.out")"
# This cluster advertises no environment, so whether it hosts production
# cannot be told: the install needs a person (fail closed), and carol is one.
jq -e '.needsPerson // [] | index("ProducerNeedsPerson")' "$WORK/plan-provider-kubernetes.json" >/dev/null \
  || fail "the plan of producer/provider-kubernetes does not ask a person (ProducerNeedsPerson): $(jq -c .needsPerson "$WORK/plan-provider-kubernetes.json")"
accepted() { kubectl -n "$NS" get configmap "$INSTALLER-accepted" -o jsonpath='{.data.packages}' | grep -qxF "$1"; }
eventually 60 accepted "$PROVIDER_KUBERNETES" || fail "the operator never accepted $PROVIDER_KUBERNETES: $(kubectl -n "$NS" get configmap "$INSTALLER-accepted" -o jsonpath='{.data}')"
eventually 200 healthy kubectl providers.pkg.crossplane.io provider-kubernetes \
  || fail "provider-kubernetes never read Healthy: $(kubectl get providers.pkg.crossplane.io provider-kubernetes -o jsonpath='{.status}' 2>&1)"
prov="$(kubectl get providers.pkg.crossplane.io provider-kubernetes -o json --show-managed-fields)"
jq -e --arg p "$PROVIDER_KUBERNETES" '.spec.package == $p and .spec.skipDependencyResolution == true and .spec.runtimeConfigRef.name == "pacto-provider-kubernetes"' \
  <<<"$prov" >/dev/null || fail "the Provider is not pinned, with dependency resolution off, on pacto-provider-kubernetes: $(jq -c .spec <<<"$prov")"
installed_by_pacto "$prov" provider-kubernetes || fail "the Provider carries no Pacto labels or installer field manager: $(jq -c .metadata <<<"$prov")"
drc="$(kubectl get deploymentruntimeconfigs.pkg.crossplane.io pacto-provider-kubernetes -o json --show-managed-fields)"
jq -e '.spec.serviceAccountTemplate.metadata.name == "pacto-provider-kubernetes"' <<<"$drc" >/dev/null \
  || fail "the runtime config does not name the ServiceAccount pacto-provider-kubernetes: $(jq -c .spec <<<"$drc")"
installed_by_pacto "$drc" provider-kubernetes || fail "the runtime config carries no Pacto labels: $(jq -c .metadata <<<"$drc")"
# Decision 14 rests on this: the provider runs under the name the runtime
# config sets, which the composed-access policy matches.
runs_guarded() { kubectl -n "$NS" get pods -l pkg.crossplane.io/provider=provider-kubernetes -o json | jq -e 'any(.items[]; .spec.serviceAccountName == "pacto-provider-kubernetes")' >/dev/null; }
eventually 60 runs_guarded || fail "provider-kubernetes does not run under pacto-provider-kubernetes: $(kubectl -n "$NS" get pods -l pkg.crossplane.io/provider=provider-kubernetes -o jsonpath='{.items[*].spec.serviceAccountName}')"
PK_REF="oci://$PREG/platform/producers/provider-kubernetes:1.4.1@$PK_DIGEST"
install_detail() { reg "$PACTO" block get "$1" --detail install --cluster "$HUB_UID" -o json; }
detail_installed() { install_detail "$PK_REF" | jq -e '.level == "platform" and any(.clusters[]; .state == "installed")' >/dev/null; }
eventually 40 detail_installed || fail "pacto block get --detail install does not read installed at platform: $(install_detail "$PK_REF" 2>&1)"
pass "provider-kubernetes 1.4.1 ($PK_DIGEST) is installed by digest, Healthy, under pacto-provider-kubernetes; --detail install reads installed"

section "case_producer_unsigned_refused"
TIMING_PHASE=unsigned_refused
# The declaration carol published, re-pushed under another name with no
# signature and pinning provider-helm, which nothing accepted yet.
# A declaration is YAML, and JSON is YAML. The config carries the producer
# media type, as pacto block publish writes it, so only the signature is
# missing.
mkdir -p "$WORK/unsigned"
jq -n --arg p "$PROVIDER_HELM" --arg id "$(identity)" --arg m "$HUB_UID" \
  '{kind: "Producer", name: "provider-helm", version: "1.5.0", spec: {type: "provider", package: $p, install: [{member: $m, identity: $id}]}}' \
  >"$WORK/unsigned/producer.yaml"
echo '{}' >"$WORK/unsigned/config.json"
(cd "$WORK/unsigned" && oras push --plain-http --disable-path-validation --config "config.json:application/vnd.pacto.producer.v1+yaml" \
  "$LREG/acme/platform/producers/provider-helm:1.5.0" "producer.yaml:application/vnd.pacto.producer.file.v1" >/dev/null) \
  || fail "pushing the unsigned provider-helm declaration failed"
held_unsigned() { kubectl -n "$NS" logs "deploy/$INSTALLER" --since=5m | grep 'producer held' | grep 'provider-helm' | grep -q BlockSignatureUnverified; }
eventually 60 held_unsigned || fail "the installer never held the unsigned provider-helm with BlockSignatureUnverified: $(kubectl -n "$NS" logs "deploy/$INSTALLER" --tail=40)"
no_helm() { ! kubectl get providers.pkg.crossplane.io provider-helm >/dev/null 2>&1 && ! accepted "$PROVIDER_HELM"; }
always 10 no_helm || fail "the unsigned provider-helm was accepted or installed"
cat >"$WORK/forged-provider.yaml" <<YAML
apiVersion: pkg.crossplane.io/v1
kind: Provider
metadata: {name: provider-helm, labels: {$BLOCK_LABEL: provider-helm}}
spec: {package: "$PROVIDER_HELM", skipDependencyResolution: true}
YAML
refused_with BlockSignatureUnverified kubectl apply --as="system:serviceaccount:$NS:$INSTALLER" -f "$WORK/forged-provider.yaml"
# A tag names no digest the operator could have accepted.
sed "s|$PROVIDER_HELM|${PROVIDER_HELM%@*}:v1.5.0|" "$WORK/forged-provider.yaml" >"$WORK/tagged-provider.yaml"
refused_with BlockSignatureUnverified kubectl apply --as="system:serviceaccount:$NS:$INSTALLER" -f "$WORK/tagged-provider.yaml"
# Signed now, by the CI identity, which the installation trusts for no
# producer: still held, for the publisher.
UNSIGNED_DIGEST="$(oras resolve --plain-http "$LREG/acme/platform/producers/provider-helm:1.5.0")"
"$SIGN_BIN" -root "$KEYS/trusted_root.json" -fulcio "$FULCIO_URL" -tsa "$TSA_URL" -registry "$LREG" \
  -subject "https://github.com/acme/platform/.github/workflows/release.yml@refs/heads/main" -repository https://github.com/acme/platform \
  "acme/platform/producers/provider-helm@$UNSIGNED_DIGEST" || fail "signing provider-helm as the CI identity failed"
held_untrusted() { kubectl -n "$NS" logs "deploy/$INSTALLER" --since=3m | grep 'producer held' | grep 'provider-helm' | grep -q BlockPublisherNotTrusted; }
eventually 60 held_untrusted || fail "the installer never held provider-helm signed by an untrusted publisher with BlockPublisherNotTrusted"
always 10 no_helm || fail "provider-helm signed by an untrusted publisher was accepted or installed"
pass "provider-helm is held unsigned (BlockSignatureUnverified) and signed by an untrusted publisher (BlockPublisherNotTrusted); the installer's own token cannot apply its Provider by digest or by tag"

section "case_installer_cannot_write_other_verbs"
TIMING_PHASE=installer_rbac
AS="system:serviceaccount:$NS:$INSTALLER"
for res in providers.pkg.crossplane.io functions.pkg.crossplane.io configurations.pkg.crossplane.io deploymentruntimeconfigs.pkg.crossplane.io \
  compositeresourcedefinitions.apiextensions.crossplane.io compositions.apiextensions.crossplane.io; do
  [ "$(can_i create "$res" "$AS")" = yes ] || fail "the installer may not create $res"
done
for res in secrets clusterroles.rbac.authorization.k8s.io deployments.apps namespaces providerconfigs.kubernetes.crossplane.io; do
  [ "$(can_i create "$res" "$AS" -A)" = no ] || fail "the installer may create $res"
done
[ "$(can_i create providers.pkg.crossplane.io "system:serviceaccount:$NS:pacto-operator")" = no ] || fail "the operator's ServiceAccount may create a Provider"
pass "the installer writes exactly the six package and composition resources; the operator writes no Provider"

section "case_hosted_producer_installs"
TIMING_PHASE=hosted
KC_VALUES="$(jq -nc --arg p "$PROVIDER_KUBERNETES" --arg m "$HUB_UID" \
  '{type: "hosted", hosted: {base: "composition"}, provider: $p, kinds: ["kubernetes.m.crossplane.io/v1alpha1/Object"], install: [{member: $m}]}')"
starter="$(plan_producer kube-config "$KC_VALUES" --version 1.0.0)" || fail "the starter generator did not draft kube-config: $starter $(cat "$WORK/plan-kube-config.err")"
# The declaration lists the hosted files; their content is in .files.
jq -e '[.files // {} | .[]] | any(test("(?m)^kind: CompositeResourceDefinition$")) and any(test("(?m)^kind: Composition$"))' <<<"$starter" >/dev/null \
  || fail "the kube-config starter drafts no XRD and Composition: $starter"
KC_DIGEST="$(publish_producer kube-config "$KC_VALUES" --version 1.0.0)"
hosted_in() {
  kubectl get compositions.apiextensions.crossplane.io kube-config -o json 2>/dev/null | jq -e --arg l "$BLOCK_LABEL" '.metadata.labels[$l] == "kube-config"' >/dev/null \
    && kubectl get compositeresourcedefinitions.apiextensions.crossplane.io -l "$BLOCK_LABEL=kube-config" -o name | grep -q .
}
eventually 120 hosted_in || fail "the installer never applied kube-config's XRD and Composition: $(kubectl get compositions.apiextensions.crossplane.io,compositeresourcedefinitions.apiextensions.crossplane.io -l "$BLOCK_LABEL" -o name 2>&1)"
installed_by_pacto "$(kubectl get compositions.apiextensions.crossplane.io kube-config -o json --show-managed-fields)" kube-config || fail "the kube-config Composition is not the installer's"
pass "the hosted producer kube-config 1.0.0 ($KC_DIGEST), drafted by the starter generator, has its XRD and Composition installed"

section "case_object_with_clusterrole_composes_nothing"
TIMING_PHASE=composed_access
AR_VALUES="$(jq -nc --arg m "$HUB_UID" '{type: "hosted", install: [{member: $m}]}')"
refused_with ProducerResourceNotAllowed plan_producer access-wrapper "$AR_VALUES" --start "scratch:$FIX/clusterrole-object" --version 1.0.0
sed "s/CROSSPLANE_NAMESPACE/$NS/" "$FIX/provider-kubernetes.yaml" | kubectl apply -f - >/dev/null
eventually 60 kubectl apply -f "$FIX/clusterrole-object/xrd.yaml" >/dev/null || fail "the XAccess XRD was refused"
kubectl wait --for=condition=Established compositeresourcedefinitions.apiextensions.crossplane.io/xaccesses.e2e.pacto.run --timeout=120s >/dev/null \
  || fail "the XAccess XRD never read Established"
kubectl apply -f "$FIX/clusterrole-object/composition.yaml" >/dev/null
kubectl wait --for=condition=Healthy functions.pkg.crossplane.io/function-patch-and-transform --timeout=300s >/dev/null || fail "function-patch-and-transform never read Healthy"
eventually 30 kubectl apply -f "$FIX/clusterrole-xr.yaml" >/dev/null || fail "the XAccess composite was refused"
composed_object() { kubectl get objects.kubernetes.m.crossplane.io -n "$APP_NS" -l crossplane.io/composite=access -o name | grep -q .; }
eventually 60 composed_object || fail "Crossplane composed no Object for the XAccess composite"
[ "$(can_i create clusterroles.rbac.authorization.k8s.io "system:serviceaccount:$NS:pacto-provider-kubernetes")" = yes ] \
  || fail "RBAC does not let the guarded provider create a ClusterRole, so admission proves nothing here"
no_role() { ! kubectl get clusterrole e2e-composed-access >/dev/null 2>&1; }
always 20 no_role || fail "the ClusterRole e2e-composed-access was composed"
refused_by_policy() {
  kubectl get objects.kubernetes.m.crossplane.io -n "$APP_NS" -l crossplane.io/composite=access -o json \
    | jq -r '.items[].status.conditions[]?.message // empty' | grep -q 'ProducerResourceNotAllowed'
}
eventually 40 refused_by_policy || fail "the Object does not report the composed-access refusal: $(kubectl get objects.kubernetes.m.crossplane.io -n "$APP_NS" -o jsonpath='{.items[*].status.conditions}')"
pass "access-wrapper is refused at plan with ProducerResourceNotAllowed; applied by hand, its ClusterRole is refused by composed-access and never exists"

section "case_uninstall_refused_while_in_use"
TIMING_PHASE=in_use
cp -R "$FIX/offering" "$WORK/offering"
printf 'producers:\n  production: %s\ncost: none\ncreates:\n  - {group: "", kind: ConfigMap}\n' "oci://$PREG/platform/producers/kube-config:1.0.0@$KC_DIGEST" \
  >"$WORK/offering/producers.yaml"
reg "$PACTO" push "oci://$PREG/offerings/kube-config:1.0.0" -p "$WORK/offering" >/dev/null 2>&1 || fail "pushing the kube-config offering failed"
in_use() {
  local out
  out="$(plan_producer kube-config '{}' --action delete 2>&1 || true) $(cat "$WORK/plan-kube-config.err")"
  grep -q BlockInUse <<<"$out" && grep -q 'offering kube-config' <<<"$out"
}
eventually 20 in_use || fail "planning the delete of producer/kube-config did not refuse BlockInUse naming offering kube-config: $(plan_producer kube-config '{}' --action delete 2>&1) $(cat "$WORK/plan-kube-config.err")"
hosted_in || fail "the refused delete removed kube-config's Composition"
pass "the delete of producer/kube-config is refused with BlockInUse naming offering kube-config, and its Composition stays"

section "case_govern_returns_manifests"
TIMING_PHASE=govern
helm upgrade pacto "$PACTO_CHART" -n "$NS" --reuse-values --set profile=govern --set platform.crossplane.install=false \
  --wait --timeout 300s >/dev/null || fail "helm upgrade to profile govern did not roll out"
installer_gone() { ! deploy_exists "$INSTALLER"; }
eventually 120 installer_gone || fail "$INSTALLER still runs at the govern level"
kubectl get providers.pkg.crossplane.io provider-kubernetes >/dev/null || fail "turning the installer off removed the Provider provider-kubernetes"
kubectl get compositions.apiextensions.crossplane.io kube-config >/dev/null || fail "turning the installer off removed kube-config's Composition"
manifests_at_govern() {
  install_detail "$PK_REF" | jq -e '.level == "govern" and any(.clusters[]; (.manifests // "" | contains("skipDependencyResolution: true")) and (.prompt | contains("Apply these manifests")))' >/dev/null
}
eventually 40 manifests_at_govern || fail "--detail install at govern returns no manifests and prompt: $(install_detail "$PK_REF" 2>&1)"
pass "at the govern level the installer is gone, every package stays and --detail install returns the manifests and the prompt"
timing_end
