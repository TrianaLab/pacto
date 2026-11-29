#!/usr/bin/env bash
# Kind acceptance for IDP mode with the starter catalog (#609): from an empty
# cluster, one helm install with profile idp and one catalog copy give a
# service created from a golden path a Ready PostgreSQL in staging and an
# HTTPS route with a certificate and an OIDC login in front, and every refusal
# leaves the cluster as it was.
#
# One install: release pacto-operator in pacto-operator-system (the
# coordinates the reference compositions read the installation's lists from),
# profile idp with its Flux, Crossplane, Envoy Gateway and cert-manager, the
# chart's Dex (an https issuer served with a certificate from the run's own
# certificate authority), the allowed lists (domain apps.e2e.test, issuer
# e2e-ca, identity provider dex for team-a) and the Crossplane adapter. The
# in-cluster zot registry (native Referrers) is named by its ClusterIP, so
# Crossplane pulls the copied Configuration packages over plain HTTP. MetalLB
# gives the public Gateway an address and CloudNativePG runs the databases.
#
# The catalog is built from catalog/starter with cmd/gencatalogpack and pushed
# to <registry>/upstream signed with an upstream test key, as a publisher
# would. pacto block plan --start catalog: plans the copy into <registry>/acme
# and pacto block publish copies exactly that plan, signing the golden paths
# it rewrites with the organization's key. The organization accepts the
# copied offerings by signing them in its own CI (keylesssign, a private
# Sigstore) under the publisher rule delivery.publishers.registry derives.
#
# It proves against the cluster, in this order:
#   1. install: one helm install, no CRD step;
#   2. platform_ready: Crossplane, Flux, Envoy Gateway and cert-manager Ready,
#      both HelmReleases run as pacto-operator-idp-installer, GatewayClasses
#      pacto and pacto-internal Accepted;
#   3. catalog_copy: the plan writes nothing, the same pack tagged <v+1> is
#      refused, the publish copies every row, the Configurations are Healthy;
#   4. offerings_accepted: every starter offering is listed with its
#      publisher, none is consumable until the organization signs it, then
#      they are;
#   5. create: invoices from go-http-postgres with postgresql small, an
#      http-route, a certificate and an oidc-auth, holding the golden path's
#      readiness section;
#   6. provisioned: staging provisions the five resources, each Ready and
#      reported by the adapter; HTTPS with the run's CA and an unauthenticated
#      request sent (302) to Dex; the certificate's expiry is shown;
#   6b. exposure: an internal route answers on the pacto-internal proxy only,
#      a second service claiming the same host is refused HostNotAllowed, raw
#      XRs outside the lists compose nothing;
#   7. refusals: each code with its next step on the CLI's JSON, the cluster
#      unchanged after each;
#   8. expiry: a certificate expiring in three days raises
#      PROVISIONING_EXPIRING.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-idp-starter}"
APP_NS=team-a
OTHER_NS=team-b
DNS=pacto-delivery
LOCAL_REG_PORT=5631
LOCAL_EV_PORT=5632
LOCAL_PUBLIC_PORT=5633
LOCAL_INTERNAL_PORT=5634
DOMAIN=apps.e2e.test
HOST="invoices.$DOMAIN"
INTERNAL_HOST="invoices-int.$DOMAIN"
DEX_ISSUER="https://pacto-dex.pacto-operator-system.svc:5554/dex"
SOURCE=https://github.com/acme/platform
CI_SUBJECT="$SOURCE/.github/workflows/release.yml@refs/heads/main"
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
FLUX_LAYER_TYPE=application/vnd.cncf.flux.content.v1.tar+gzip
CONTROLLERS=(source-controller kustomize-controller helm-controller)
GROUP=catalog.pacto.trianalab.io
XR_KINDS="postgresqls.$GROUP,buckets.$GROUP,routes.$GROUP,tlscertificates.$GROUP,oidcauths.$GROUP"
ADAPTER=pacto-operator-crossplane-adapter
PACK_VERSION=1.0.0
METALLB_MANIFEST=https://raw.githubusercontent.com/metallb/metallb/v0.14.9/config/manifests/metallb-native.yaml
CNPG_MANIFEST=https://raw.githubusercontent.com/cloudnative-pg/cloudnative-pg/release-1.27/releases/cnpg-1.27.1.yaml
GWNS=envoy-gateway-system
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag

dump_starter() {
  echo "--- XRs, Configurations and Functions ---"
  kubectl get "$XR_KINDS" -A -o yaml || true
  kubectl get configurations.pkg.crossplane.io,functions.pkg.crossplane.io -o wide || true
  echo "--- stages + operations ($APP_NS) ---"
  kubectl -n "$APP_NS" get stages,operations -o yaml || true
  echo "--- gateways, routes, certificates, security policies ---"
  kubectl get gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io,certificates.cert-manager.io,securitypolicies.gateway.envoyproxy.io -A -o yaml || true
  kubectl get helmreleases.helm.toolkit.fluxcd.io,gatewayclasses.gateway.networking.k8s.io -A -o wide || true
  echo "--- logs deploy/$ADAPTER, the promoter and Crossplane ---"
  kubectl -n "$NS" logs "deploy/$ADAPTER" --tail=300 || true
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
  kubectl -n "$NS" logs deploy/crossplane --tail=200 || true
  kubectl -n "$GWNS" logs deploy/envoy-gateway --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl crossplane go docker; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
FLUX_DIR="$PACTO_CHART/files/flux"
image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
WORK="$(mktemp -d)"
KEYS="$WORK/keys"
mkdir -p "$KEYS"

section "STEP 1 (install): the cluster, its images and one helm install with profile idp"
TIMING_PHASE=install
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
pull_pinned "$PAUSE_IMG"
pull_pinned "$PACTO_CROSSPLANE_IMAGE"
FLUX_IMAGES=()
for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
SIGN_BIN="$WORK/keylesssign"
(cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building keylesssign failed"
ensure_cluster
# Envoy Gateway, cert-manager, Dex, MetalLB, CloudNativePG, SeaweedFS and the
# Functions are pulled in the cluster, by the upstream charts or by digest.
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${PACTO_CROSSPLANE_IMAGE%@*}" "${FLUX_IMAGES[@]}"
for n in "$NS" "$DNS" "$APP_NS" "$OTHER_NS"; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done

# MetalLB gives the public Gateway's LoadBalancer Service an address, so the
# Gateway reads Programmed; CloudNativePG runs the postgresql offering.
infra "install MetalLB" kubectl apply -f "$METALLB_MANIFEST" >/dev/null
infra "install CloudNativePG" kubectl apply --server-side -f "$CNPG_MANIFEST" >/dev/null
infra "roll out MetalLB" kubectl -n metallb-system rollout status deploy/controller --timeout=300s
infra "roll out CloudNativePG" kubectl -n cnpg-system rollout status deploy/cnpg-controller-manager --timeout=300s
SUBNET="$(docker network inspect kind -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' | tr ' ' '\n' | grep -m1 -E '^[0-9]+\.')"
POOL_PREFIX="$(cut -d. -f1-2 <<<"$SUBNET")"
cat > "$WORK/metallb-pool.yaml" <<YAML
apiVersion: metallb.io/v1beta1
kind: IPAddressPool
metadata: {name: kind, namespace: metallb-system}
spec: {addresses: ["$POOL_PREFIX.255.200-$POOL_PREFIX.255.250"]}
---
apiVersion: metallb.io/v1beta1
kind: L2Advertisement
metadata: {name: kind, namespace: metallb-system}
YAML
# The webhook serves a little after the controller reads Ready.
eventually 60 kubectl apply -f "$WORK/metallb-pool.yaml" >/dev/null || fail "MetalLB never took the address pool"

install_registry
REG_HOST="$(kubectl -n "$NS" get svc pacto-registry -o jsonpath='{.spec.clusterIP}'):5000"
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
LREG="127.0.0.1:${LOCAL_REG_PORT}"

# The run's certificate authority: Dex serves its issuer with a certificate
# it signed, the ClusterIssuer e2e-ca issues from it and curl trusts it.
e2e_ca "$KEYS" e2e-ca 365
e2e_leaf "$KEYS" e2e-ca dex "pacto-dex.$NS.svc"
kubectl -n "$NS" create secret generic e2e-ca --from-file=ca.crt="$KEYS/e2e-ca.crt" >/dev/null
kubectl -n "$NS" create secret tls dex-tls --cert="$KEYS/dex.crt" --key="$KEYS/dex.key" >/dev/null
ed25519_key "$KEYS" upstream
ed25519_key "$KEYS" org
openssl genpkey -algorithm ed25519 -out "$KEYS/recorder.pem" 2>/dev/null || fail "openssl could not generate the recorder's key"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$KEYS/recorder.pem" >/dev/null
"$PACTO" evidence keygen --out "$KEYS/evidence" --key-id runtime >/dev/null
kubectl -n "$NS" create secret generic pacto-operator-evidence-trust --from-file="$(ls "$KEYS"/evidence/*.pub)" >/dev/null

cat > "$WORK/values.yaml" <<YAML
dex:
  enabled: true
  fullnameOverride: pacto-dex
  rbac: {create: false}
  https: {enabled: true}
  volumes: [{name: tls, secret: {secretName: dex-tls}}]
  volumeMounts: [{name: tls, mountPath: /etc/dex/tls, readOnly: true}]
  envVars:
    - name: PACTO_DASHBOARD_CLIENT_SECRET
      valueFrom: {secretKeyRef: {name: pacto-dashboard-oidc, key: client-secret}}
    - name: PACTO_ADMIN_PASSWORD_HASH
      valueFrom: {secretKeyRef: {name: pacto-dashboard-oidc, key: admin-password-hash}}
  config:
    issuer: $DEX_ISSUER
    storage: {type: memory}
    web: {https: 0.0.0.0:5554, tlsCert: /etc/dex/tls/tls.crt, tlsKey: /etc/dex/tls/tls.key}
    oauth2: {skipApprovalScreen: true, responseTypes: [code]}
    enablePasswordDB: true
    staticPasswords:
      - {email: admin@example.com, username: admin, userID: admin, hashFromEnv: PACTO_ADMIN_PASSWORD_HASH}
    staticClients:
      - {id: pacto-dashboard, name: Pacto dashboard, secretEnv: PACTO_DASHBOARD_CLIENT_SECRET, redirectURIs: [http://localhost:3000/auth/callback]}
      - {id: invoices, name: invoices, secretEnv: PACTO_DASHBOARD_CLIENT_SECRET, redirectURIs: [https://$HOST/oauth2/callback]}
dashboard:
  auth:
    oidc:
      issuerURL: $DEX_ISSUER
      caBundle: {secret: e2e-ca, key: ca.crt}
      clientID: pacto-dashboard
      clientSecretRef: {name: pacto-dashboard-oidc, key: client-secret}
      redirectURL: http://localhost:3000/auth/callback
idp:
  flux: {install: true}
  crossplane: {install: true}
  gateway: {install: true}
  certManager: {install: true}
  allowed:
    domains: [$DOMAIN]
    issuers: [e2e-ca]
    identityProviders:
      - name: dex
        issuer: $DEX_ISSUER
        clientID: invoices
        clientSecret: {name: pacto-dashboard-oidc, key: client-secret}
        namespaces: [$APP_NS]
YAML
helm install "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --set profile=idp -f "$WORK/values.yaml" \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST" \
  --set controller.stabilizationWindow=5s --set delivery.createNamespace=false \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s \
  --set delivery.publishers.registry=ghcr.io/acme \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true \
  --wait --timeout 420s >/dev/null || fail "the one helm install with profile idp did not roll out"
pass "one helm install of $IDP_RELEASE with profile idp, Dex, the allowed lists and the registry $REG_HOST/acme rolled out"

section "STEP 2 (platform_ready): Crossplane, Flux, Envoy Gateway and cert-manager"
TIMING_PHASE=platform_ready
wait_ready crossplane 180s >/dev/null || fail "the Crossplane Deployment is not Ready"
for c in "${CONTROLLERS[@]}"; do
  kubectl -n flux-system rollout status "deploy/$c" --timeout=180s >/dev/null || fail "Flux $c is not Ready"
done
hr_ready() {
  kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io "$1" -o json 2>/dev/null |
    jq -e '.spec.serviceAccountName == "pacto-operator-idp-installer" and any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null
}
for hr in pacto-operator-envoy-gateway pacto-operator-cert-manager; do
  eventually 200 hr_ready "$hr" || fail "the HelmRelease $hr never read Ready as pacto-operator-idp-installer: $(kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
done
gc_accepted() { [ "$(kubectl get gatewayclasses.gateway.networking.k8s.io "$1" -o jsonpath='{.status.conditions[?(@.type=="Accepted")].status}' 2>/dev/null)" = True ]; }
for gc in pacto pacto-internal; do
  eventually 120 gc_accepted "$gc" || fail "the GatewayClass $gc never read Accepted"
done
pass "Crossplane and Flux run, pacto-operator-envoy-gateway and pacto-operator-cert-manager are Ready as pacto-operator-idp-installer, GatewayClasses pacto and pacto-internal are Accepted"
# The operator decides the Evidence Server and the adapter at start and then
# every five minutes: a restart decides now, with Crossplane served.
kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
eventually 220 deploy_exists pacto-evidence || fail "the operator never ran pacto-evidence"
wait_ready pacto-evidence 180s >/dev/null || fail "pacto-evidence is not Ready"
eventually 220 deploy_exists "$ADAPTER" || fail "the operator never ran $ADAPTER under profile idp with Crossplane served"
wait_ready "$ADAPTER" 180s >/dev/null || fail "$ADAPTER is not Ready"
wait_ready pacto-dex 180s >/dev/null || fail "Dex is not Ready"
# Envoy Gateway reads the identity provider's discovery document: it trusts
# the run's certificate authority, as a platform team adds its own.
kubectl -n "$GWNS" create secret generic e2e-ca --from-file=ca.crt="$KEYS/e2e-ca.crt" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$GWNS" patch deploy envoy-gateway -p '{"spec":{"template":{"spec":{"volumes":[{"name":"e2e-ca","secret":{"secretName":"e2e-ca"}}],"containers":[{"name":"envoy-gateway","env":[{"name":"SSL_CERT_FILE","value":"/etc/e2e-ca/ca.crt"}],"volumeMounts":[{"name":"e2e-ca","mountPath":"/etc/e2e-ca","readOnly":true}]}]}}}}' >/dev/null
kubectl -n "$GWNS" rollout status deploy/envoy-gateway --timeout=180s >/dev/null || fail "Envoy Gateway did not roll out with the run's certificate authority"
kubectl -n cert-manager create secret tls e2e-ca-issuer --cert="$KEYS/e2e-ca.crt" --key="$KEYS/e2e-ca.key" >/dev/null
cat > "$WORK/cluster-issuer.yaml" <<'YAML'
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata: {name: e2e-ca}
spec: {ca: {secretName: e2e-ca-issuer}}
YAML
eventually 60 kubectl apply -f "$WORK/cluster-issuer.yaml" >/dev/null || fail "cert-manager never accepted the ClusterIssuer e2e-ca"
issuer_ready() { [ "$(kubectl get clusterissuers.cert-manager.io e2e-ca -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" = True ]; }
eventually 60 issuer_ready || fail "the ClusterIssuer e2e-ca never read Ready"
# Crossplane v2 composes any Kubernetes kind once its core may manage it: the
# platform team grants the kinds the starter Compositions compose.
kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-compose-starter
  labels: {rbac.crossplane.io/aggregate-to-crossplane: "true"}
rules:
- apiGroups: [""]
  resources: [secrets, configmaps, services, persistentvolumeclaims]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [apps]
  resources: [deployments]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [networking.k8s.io]
  resources: [networkpolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [postgresql.cnpg.io]
  resources: [clusters, scheduledbackups]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [gateway.networking.k8s.io]
  resources: [gateways, httproutes]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [cert-manager.io]
  resources: [certificates]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [gateway.envoyproxy.io]
  resources: [securitypolicies]
  verbs: [get, list, watch, create, update, patch, delete]
YAML
pass "pacto-evidence, $ADAPTER and Dex run; Envoy Gateway trusts the run's CA; the ClusterIssuer e2e-ca is Ready"

section "STEP 3 (catalog_copy): build and push the pack upstream, plan the copy, publish it"
TIMING_PHASE=catalog_copy
PACK="$(idp_catalog_push "$REG_HOST/upstream" "$PACK_VERSION" "$KEYS/upstream.key")"
pass "gencatalogpack pushed $PACK and its entries, signed with the upstream key"
PLAN="$WORK/catalog-plan.json"
idp_catalog_plan "$PACK" "$REG_HOST/acme" "$KEYS/upstream.pub" "$PLAN" || fail "pacto block plan --start catalog:oci://$PACK did not plan: $(cat "$PLAN")"
ROWS="$(jq -r .declarations "$PLAN" | awk '/^---$/ { exit } { print }' | grep -c '^  - name: ' || true)"
jq -e '(.intentDigest | startswith("sha256:")) and (.declarations | contains("action: copy")) and (.declarations | contains("kind: Configuration"))' "$PLAN" >/dev/null \
  || fail "the catalog plan names no copy, no Configuration or no intent digest: $(cat "$PLAN")"
if [ "$(repo_tags acme/postgresql)" != '[]' ] || [ "$(repo_tags acme/go-http-postgres)" != '[]' ]; then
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
OFFERINGS=(postgresql bucket queue http-route certificate oidc-auth dns-record vcluster)
for e in "${OFFERINGS[@]}" go-http-postgres worker-queue; do
  [ "$(repo_tags "acme/$e")" = '["1.0.0"]' ] || fail "the copy left acme/$e with tags $(repo_tags "acme/$e")"
done
for e in postgresql bucket queue http-route certificate oidc-auth dns-record vcluster; do
  [ "$(repo_tags "acme/crossplane/$e")" = '["1.0.0"]' ] || fail "the copy left acme/crossplane/$e with tags $(repo_tags "acme/crossplane/$e")"
done
pass "pacto block publish copied every row of the plan into $REG_HOST/acme"
idp_configurations "$PLAN" | kubectl apply -f - >/dev/null || fail "applying the plan's Configurations failed: $(idp_configurations "$PLAN")"
cfg_healthy() { kubectl get configurations.pkg.crossplane.io -o json | jq -e '(.items | length) == 8 and all(.items[]; any(.status.conditions[]?; .type == "Healthy" and .status == "True"))' >/dev/null; }
eventually 200 cfg_healthy || fail "the Configurations never all read Healthy: $(kubectl get configurations.pkg.crossplane.io -o wide 2>&1)"
for k in postgresqls buckets routes tlscertificates oidcauths; do
  kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$k.$GROUP" --timeout=120s >/dev/null \
    || fail "the XRD $k.$GROUP never read Established"
done
pass "the eight Configurations the plan names are Healthy and their XRDs Established"

section "STEP 4 (offerings_accepted): the copied offerings, their publisher and acceptance"
TIMING_PHASE=offerings_accepted
# offerings [ARGS...] — pacto fleet offerings over the organization's registry
# and this cluster's trust, as JSON.
offerings() { reg "$PACTO" fleet offerings --discover "$REG_HOST/acme" --local "" --output-format json "$@" 2>/dev/null; }
all_listed() {
  offerings | jq -e --argjson want "$(printf '%s\n' "${OFFERINGS[@]}" | jq -R . | jq -sc 'sort')" \
    '([.offerings[] | select(.declaration != "inferred") | .label] | sort) as $got
     | ($want - $got) == [] and all(.offerings[] | select(.declaration != "inferred"); (.publishers | length) > 0 and (.publishers | index("not checked") | not))' >/dev/null
}
eventually 60 all_listed || fail "pacto fleet offerings does not list every starter offering declared with its publisher: $(offerings | jq -c '[.offerings[] | {label, declaration, publishers}]')"
pass "every starter offering is declared, publisher $(offerings | jq -r '[.offerings[] | select(.label == "postgresql") | .publishers[]][0]')"
not_consumable() { offerings --consumable | jq -e '.count == 0 and any(.limitations[]?; .code == "OfferingNotAccepted")' >/dev/null; }
eventually 20 not_consumable || fail "--consumable did not leave the copied offerings out as not accepted: $(offerings --consumable | jq -c '{count, limitations}')"
pass "--consumable lists none of them: $(offerings --consumable | jq -r '[.limitations[]? | select(.code == "OfferingNotAccepted") | .message][0]')"

section "STEP 5 (create): invoices from the golden path, its versions and billing"
TIMING_PHASE=create
# ref NAME — the copied offering NAME, pinned by digest.
ref() { echo "oci://$REG_HOST/acme/$1:1.0.0@$(digest_at "acme/$1" 1.0.0)"; }
PATH_REF="$(ref go-http-postgres)"
printf 'keys:\n  - name: acme-paths\n    role: template\n    publicKey: |\n%s\n' "$(sed 's/^/      /' "$KEYS/org.pub")" > "$WORK/paths-trust.yaml"
cat > "$WORK/invoices-values.yaml" <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17", backupBucket: backups}}
  - {name: backups, ref: "$(ref bucket)", configuration: provisioning, required: true, values: {class: seaweedfs}}
  - {name: route, ref: "$(ref http-route)", configuration: provisioning, required: true, values: {class: gateway, host: $HOST, visibility: public, tls: {certificate: tls}, auth: {policy: login}}}
  - {name: tls, ref: "$(ref certificate)", configuration: provisioning, required: true, values: {class: issued, host: $HOST, issuer: e2e-ca}}
  - {name: login, ref: "$(ref oidc-auth)", configuration: provisioning, required: true, values: {class: oidc, identityProvider: dex, route: route}}
YAML
{ cat "$WORK/invoices-values.yaml"
  echo "  - {name: internal, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {class: gateway, host: $INTERNAL_HOST, visibility: internal}}"
} > "$WORK/invoices-internal-values.yaml"
# billing keeps the golden path's database and backups (its environment
# files set their values) and claims invoices' host on an internal route.
{ head -3 "$WORK/invoices-values.yaml"
  echo "  - {name: route, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {class: gateway, host: $HOST, visibility: internal}}"
} > "$WORK/billing-values.yaml"
# create NAME VERSION VALUES [--set ...] — pacto init NAME from the golden
# path into $WORK/NAME-VERSION with VALUES; prints the folder.
create() {
  local name="$1" ver="$2" values="$3" dir="$WORK/$1-$2" out
  shift 3
  mkdir -p "$dir"
  out="$(cd "$dir" && reg "$PACTO" init "$name" --from "$PATH_REF" --owner "$APP_NS" --registry "$REG_HOST/acme" \
    --trust "$WORK/paths-trust.yaml" --values "$values" --set "service.version=$ver" "$@" 2>&1)" \
    || { echo "$out" >&2; fail "pacto init $name $ver --from $PATH_REF failed"; }
  echo "$out" > "$dir/init.log"
  echo "$dir/$name"
}
INVOICES="$(create invoices 0.1.0 "$WORK/invoices-values.yaml")"
grep -q 'signed by acme-paths' "$INVOICES/../init.log" || fail "the golden path's signature was not checked with the organization's key: $(cat "$INVOICES/../init.log")"
claims="$(awk '/^readiness:/ { r = 1 } r && /- category:|- id:/ { n++ } END { print n + 0 }' "$INVOICES/pacto.yaml")"
grep -q '^readiness:' "$INVOICES/pacto.yaml" && [ "$claims" -ge 4 ] || fail "the created contract holds no readiness section with the golden path's checks: $(cat "$INVOICES/pacto.yaml")"
pass "pacto init invoices --from go-http-postgres wrote a contract signed by acme-paths with $claims readiness checks"
INTERNAL="$(create invoices 0.2.0 "$WORK/invoices-internal-values.yaml")"
# The gate refusals: each version changes one value the installation's lists
# or the profile refuse.
create invoices 0.3.0 "$WORK/invoices-internal-values.yaml" --set "configurations[2].values.host=invoices.example.com" >/dev/null
create invoices 0.4.0 "$WORK/invoices-internal-values.yaml" --set "configurations[3].values.issuer=letsencrypt" >/dev/null
create invoices 0.5.0 "$WORK/invoices-internal-values.yaml" --set "configurations[4].values.identityProvider=okta" >/dev/null
create invoices 0.6.0 "$WORK/invoices-internal-values.yaml" --set "configurations[0].ref=oci://$REG_HOST/acme/postgresql:1.0.0" >/dev/null
create invoices 0.7.0 "$WORK/invoices-internal-values.yaml" >/dev/null
create billing 0.1.0 "$WORK/billing-values.yaml" >/dev/null
# bundle DIR REPO:TAG — pacto push DIR to $REG_HOST/acme/REPO:TAG; prints the digest.
bundle() {
  local out digest
  out="$(reg "$PACTO" push "oci://$REG_HOST/acme/$2" -p "$1" 2>&1)" || true
  digest="$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$out" | head -1 || true)"
  [ -n "$digest" ] || { echo "$out" >&2; fail "pushing $2 resolved no digest"; }
  echo "$digest"
}
# manifests NAME VERSION CONTRACT_REF [EXTRA] — the Deployment of NAME and its
# Pacto, labelled with the staging environment, plus the file EXTRA, as a
# tarball; prints its path.
manifests() {
  local tree tgz
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$1.XXXXXX")"
  cat > "$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1}
spec:
  replicas: 1
  selector: {matchLabels: {app: $1}}
  template:
    metadata: {labels: {app: $1}, annotations: {version: "$2"}}
    spec:
      containers: [{name: app, image: "${PAUSE_IMG%@*}"}]
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1, labels: {delivery.pacto.trianalab.io/environment: staging}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$3"}
  target: {workloadRef: {name: $1, kind: Deployment}}
YAML
  [ -z "${4:-}" ] || cp "$4" "$tree/"
  tar -czf "$tgz" -C "$tree" .
  echo "$tgz"
}
# artifact NAME VERSION CONTRACT_REF [EXTRA] — the deploy artifact of NAME
# VERSION at acme/apps/NAME:held-VERSION (no Stage sees it until release
# tags it); prints its digest.
artifact() {
  local tgz digest
  tgz="$(manifests "$1" "$2" "$3" "${4:-}")"
  digest="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$3" --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/acme/apps/$1:held-$2" "$tgz:$FLUX_LAYER_TYPE")"
  [ -n "$digest" ] || fail "pushing the deploy artifact of $1 $2 resolved no digest"
  echo "$digest"
}
# C_<service>_<version> and D_<service>_<version> (dots as underscores) hold
# each contract reference and deploy artifact digest; c and d read them.
c() { local n="C_$1_${2//./_}"; echo "${!n}"; }
d() { local n="D_$1_${2//./_}"; echo "${!n}"; }
cat > "$WORK/raw-claim.yaml" <<YAML
apiVersion: $GROUP/v1
kind: PostgreSQL
metadata: {name: invoices-raw, namespace: $APP_NS}
spec: {version: "17", crossplane: {compositionRef: {name: large}}}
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
for e in "${OFFERINGS[@]}"; do SIGNED+=("acme/$e@$(digest_at "acme/$e" 1.0.0)"); done
for sv in invoices:0.1.0 invoices:0.2.0 invoices:0.3.0 invoices:0.4.0 invoices:0.5.0 invoices:0.6.0 invoices:0.7.0 billing:0.1.0; do
  SIGNED+=("acme/apps/${sv%%:*}@$(d "${sv%%:*}" "${sv#*:}")")
done
# One private Sigstore signs everything: its trusted root verifies every
# signature it made, and the installation is told to trust it.
"$SIGN_BIN" -root "$KEYS/trusted_root.json" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" "${SIGNED[@]}" \
  || fail "signing the copied offerings and the deploy artifacts as $CI_SUBJECT failed"
helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" \
  --wait --timeout 300s >/dev/null || fail "helm upgrade with the organization's trusted root did not roll out"
kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter is not Ready after the upgrade"
consumable_now() {
  offerings --consumable | jq -e '[.offerings[].label] as $l | all("postgresql", "bucket", "http-route", "certificate", "oidc-auth"; . as $o | $l | index($o))' >/dev/null
}
eventually 60 consumable_now || fail "the offerings the organization signed are still not consumable: $(offerings --consumable | jq -c '{count, offerings: [.offerings[].label], limitations}')"
pass "signed by $CI_SUBJECT, the publisher rule accepts them: --consumable lists $(offerings --consumable | jq -r '[.offerings[].label] | join(", ")')"

section "STEP 6 (provisioned): invoices 0.1.0 runs in staging and its five resources are provisioned"
TIMING_PHASE=provisioned
approver carol
# flux NAME — the deployer account, the OCIRepository the Stage NAME-staging
# moves and the Kustomization that applies it, in $APP_NS, and the Stage.
flux() {
  kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: $1-deployer, namespace: $APP_NS}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $1-deployer, namespace: $APP_NS}
rules:
  - {apiGroups: [apps], resources: [deployments], verbs: ["*"]}
  - {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}
  - {apiGroups: [apps], resources: [replicasets], verbs: [get, list, watch]}
  - {apiGroups: [""], resources: [pods], verbs: [get, list, watch]}
  - {apiGroups: [$GROUP], resources: [postgresqls], verbs: ["*"]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $1-deployer, namespace: $APP_NS}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $1-deployer}
subjects: [{kind: ServiceAccount, name: $1-deployer}]
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: $1
  namespace: $APP_NS
  labels: {delivery.pacto.trianalab.io/apply-ref: $1-staging}
spec:
  interval: 1m
  url: oci://$REG_HOST/acme/apps/$1
  insecure: true
  ref: {tag: unreleased}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: $1, namespace: $APP_NS}
spec:
  interval: 10m
  sourceRef: {kind: OCIRepository, name: $1}
  path: ./
  prune: true
  targetNamespace: $APP_NS
  serviceAccountName: $1-deployer
  wait: true
  timeout: 2m
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $1-staging, namespace: $APP_NS}
spec:
  service: {name: $1}
  environment: staging
  applyRef: {kind: OCIRepository, name: $1}
  workload: {kind: Deployment, name: $1}
  candidates: {registry: {repository: "$REG_HOST/acme/apps/$1"}}
  startLevel: auto-nonbreaking
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 20s}}
YAML
}
# release NAME VERSION — tag the deploy artifact of NAME VERSION with its version.
release() { oras tag --plain-http "$LREG/acme/apps/$1@$(d "$1" "$2")" "$2" >/dev/null || fail "tagging $1 $2 failed"; }
# ship NAME VERSION — release NAME VERSION; prints the promote Operation once
# the Stage published it.
ship() {
  release "$1" "$2"
  eventually 90 published_in "$APP_NS" "$1-staging" "$(d "$1" "$2")" || fail "$1 $2 never reached status.published"
  wait_op "$APP_NS" "$1-staging" "$(d "$1" "$2")"
}
# deliver NAME VERSION — NAME VERSION runs in staging: the promote concludes
# Succeeded, carol approving it when its plan asks a person.
deliver() {
  local op
  op="$(ship "$1" "$2")"
  settle "$op" || fail "the promote of $1 $2 never concluded: $(field "$APP_NS" "$op" phase) $(field "$APP_NS" "$op" reason)"
  [[ "$(outcome "$APP_NS" "$op")" == Succeeded/* ]] || fail "the promote of $1 $2 concluded $(outcome "$APP_NS" "$op"): $(field "$APP_NS" "$op" reason)"
  runs "$APP_NS" "$1-staging" "$(d "$1" "$2")" || fail "$1-staging points at $(pointer "$APP_NS" "$1-staging"), want $(d "$1" "$2")"
}
# provisioned NAME VERSION — the provision Operation of NAME VERSION
# concludes Succeeded/Unknown (handed to the adapter); prints it.
provisioned() {
  local p
  p="$(wait_prov "$1-staging" "$(c "$1" "$2")")"
  settle "$p" >&2 || true
  wait_concluded "$APP_NS" "$p" Succeeded/Unknown >&2
  echo "$p"
}
xr() { kubectl -n "$APP_NS" get "$1.$GROUP" "$2" -o json 2>/dev/null; }
xr_ready() { xr "$1" "$2" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
flux invoices
deliver invoices 0.1.0
P1="$(provisioned invoices 0.1.0)"
for kx in postgresqls:database buckets:backups tlscertificates:tls oidcauths:login routes:route; do
  eventually 200 xr_ready "${kx%%:*}" "invoices-${kx#*:}-staging" \
    || fail "the ${kx%%:*} XR invoices-${kx#*:}-staging never read Ready: $(xr "${kx%%:*}" "invoices-${kx#*:}-staging" | jq -c .status)"
done
pass "$P1 provisioned invoices-database-staging (postgresql small), backups, route, tls and login: all five read Ready"
EV_PF_PID="$(pf "$LOCAL_EV_PORT" svc/pacto-evidence 8686)"
REFS=()
for e in postgresql bucket http-route certificate oidc-auth; do REFS+=(--oci "$(ref "$e")"); done
# fleet CMD... REFS... — a pacto fleet read over the cluster, the Evidence
# Server, the organization's registry and the offerings.
fleet() { (cd "$WORK" && reg "$PACTO" fleet "$@" --local "" --k8s --evidence-url "http://127.0.0.1:${LOCAL_EV_PORT}" "${REFS[@]}" 2>&1); }
entity() { fleet entity service invoices --oci "$(c invoices "$1")"; }
all_reported() {
  local out; out="$(entity 0.1.0)"
  for n in database backups route tls login; do grep -Eq "staging +$n +Ready" <<<"$out" || return 1; done
  grep -q 'crossplane-adapter' <<<"$out" && grep -Eq "staging +tls +Ready.*expires " <<<"$out"
}
eventually 90 all_reported || fail "pacto fleet entity does not read the five resources Ready, reported by crossplane-adapter, with the certificate's expiry: $(entity 0.1.0)"
pass "pacto fleet entity: $(entity 0.1.0 | grep -E 'staging +tls +Ready' | head -1 | sed 's/^ *//')"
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

section "STEP 6b (exposure): an internal route, a held host and raw XRs outside the lists"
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
kubectl apply -f - >/dev/null <<YAML
apiVersion: $GROUP/v1
kind: Route
metadata: {name: raw-route, namespace: $APP_NS, labels: {pacto.trianalab.io/service: invoices}}
spec: {host: raw.example.com, visibility: public, crossplane: {compositionRef: {name: gateway}}}
---
apiVersion: $GROUP/v1
kind: OIDCAuth
metadata: {name: raw-login, namespace: $OTHER_NS}
spec: {identityProvider: dex, route: raw-route, crossplane: {compositionRef: {name: oidc}}}
YAML
# raw_refused KIND NS NAME REASON — the raw XR reads Ready False with the
# composition's REASON on its Composed condition.
raw_refused() {
  kubectl -n "$2" get "$1.$GROUP" "$3" -o json 2>/dev/null | jq -e --arg r "$4" \
    'any(.status.conditions[]?; .type == "Composed" and .status == "False" and .reason == $r) and any(.status.conditions[]?; .type == "Ready" and .status == "False")' >/dev/null
}
eventually 60 raw_refused routes "$APP_NS" raw-route HostNotAllowed || fail "the raw Route outside the allowed domains does not read HostNotAllowed: $(kubectl -n "$APP_NS" get "routes.$GROUP" raw-route -o jsonpath='{.status}')"
eventually 60 raw_refused oidcauths "$OTHER_NS" raw-login NamespaceNotAllowed || fail "the raw OIDCAuth in $OTHER_NS does not read NamespaceNotAllowed: $(kubectl -n "$OTHER_NS" get "oidcauths.$GROUP" raw-login -o jsonpath='{.status}')"
always 5 sh -c "! kubectl -n $APP_NS get gateways.gateway.networking.k8s.io/raw-route httproutes.gateway.networking.k8s.io/raw-route >/dev/null 2>&1 && ! kubectl -n $OTHER_NS get secret raw-login-oidc-client >/dev/null 2>&1" \
  || fail "a raw XR outside the lists composed a Gateway, an HTTPRoute or a Secret"
pass "raw XRs outside the lists compose nothing: raw-route reads HostNotAllowed, raw-login reads NamespaceNotAllowed"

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
# check_refuses DIR CODE [ARGS...] — pacto validate DIR ARGS refuses with
# CODE and names a next step, and pacto push of the same is refused.
check_refuses() {
  local dir="$1" code="$2" out
  shift 2
  out="$(reg "$PACTO" validate --output-format json "$@" "$dir" 2>/dev/null || true)"
  jq -e --arg c "$code" '.valid == false and any(.errors[]; .code == $c) and (.next | length > 0)' <<<"$out" >/dev/null \
    || fail "pacto validate $* did not refuse $code with a next step: $out"
  echo "  $code: Next: $(jq -r .next <<<"$out")"
}
check_refuses "$INVOICES" ClassNotOffered --set "configurations[0].values.class=huge"
check_refuses "$INTERNAL" PublicRouteWithoutTLS --set "configurations[5].values.visibility=public"
check_refuses "$INVOICES" OfferingRefNotPinned --profile idp --set "configurations[0].ref=oci://$REG_HOST/acme/postgresql:1.0.0"
check_refuses "$INVOICES" ParameterSensitive --set "configurations[0].values.password=hunter2"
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
pass "pacto validate refuses ClassNotOffered, PublicRouteWithoutTLS, OfferingRefNotPinned (profile idp), ParameterSensitive, TierNotTunable and OfferingSchemaOpen with their next steps; nothing is published"
UPSTREAM_PATH="$REG_HOST/upstream/catalog/go-http-postgres:1.0.0@$(digest_at upstream/catalog/go-http-postgres 1.0.0)"
held_plan="$(reg "$PACTO" block plan golden-path/held --start "golden-path:$UPSTREAM_PATH" --registry "$REG_HOST/acme" --owner "$APP_NS" -o json 2>/dev/null || true)"
jq -e '(.needsPerson // [] | index("BlockSignatureUnverified")) and ((.intentDigest // "") == "")' <<<"$held_plan" >/dev/null \
  || fail "a create from the golden path the organization never signed was not held BlockSignatureUnverified: $held_plan"
[ "$(repo_tags acme/held)" = '[]' ] || fail "the held create published acme/held"
pass "a create from the upstream golden path is held: needs a person (BlockSignatureUnverified), no intent digest, nothing published"

section "STEP 8 (expiry): a certificate that expires in three days raises PROVISIONING_EXPIRING"
TIMING_PHASE=expiry
# A CA issuer never signs past its own expiry: the ClusterIssuer's CA is
# swapped for one valid three days, and the certificate is issued again from
# it (the composition owns renewBefore, so the Certificate keeps its spec).
mkdir -p "$KEYS/short"
e2e_ca "$KEYS/short" e2e-ca 3
kubectl -n cert-manager create secret tls e2e-ca-issuer --cert="$KEYS/short/e2e-ca.crt" --key="$KEYS/short/e2e-ca.key" \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$APP_NS" delete secret invoices-tls-staging-tls >/dev/null 2>&1 || true
soon() {
  local at; at="$(xr tlscertificates invoices-tls-staging | jq -r '.status.expiresAt // empty')"
  [ -n "$at" ] && [ "$(( $(date -u -d "$at" +%s) - $(date -u +%s) ))" -le $((4 * 86400)) ]
}
eventually 120 soon || fail "the reissued certificate does not expire within four days: $(xr tlscertificates invoices-tls-staging | jq -c .status)"
expiring() {
  fleet attention --service invoices --output-format json | jq -e '[.. | objects | select(.code? == "PROVISIONING_EXPIRING")] | any(.label + .summary + .reason | test("tls"))' >/dev/null 2>&1
}
eventually 120 expiring || fail "no PROVISIONING_EXPIRING attention item names invoices' certificate: $(fleet attention --service invoices)"
pass "PROVISIONING_EXPIRING: $(fleet attention --service invoices --output-format json | jq -r '[.. | objects | select(.code? == "PROVISIONING_EXPIRING") | .summary][0]')"

kill "$REG_PF_PID" "$EV_PF_PID" "$PUB_PF_PID" "$INT_PF_PID" 2>/dev/null || true
echo
echo "IDP STARTER PASS"
