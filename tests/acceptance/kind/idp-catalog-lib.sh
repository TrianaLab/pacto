#!/usr/bin/env bash
# Helpers the platform-mode starter catalog scenarios share (idp-starter.sh and the
# journeys that reuse it): a test certificate authority, the registry proxy,
# publishing a signed catalog pack as an upstream would and copying it into the
# organization's registry through the catalog start of pacto block plan and
# pacto block publish, the people who approve and the delivery waits. Source
# it after lib.sh and delivery-lib.sh.
#
# The reference compositions read the installation's lists from the ConfigMap
# pacto-operator-idp-allowed in pacto-operator-system, so a scenario installs
# the chart as release pacto-operator in that namespace (IDP_NS, IDP_RELEASE).
#
# A scenario sets CLUSTER and LOCAL_REG_PORT and calls idp_starter_install and
# idp_starter_platform, which set WORK (a scratch directory), KEYS, PACTO (the
# CLI), REG_HOST (the in-cluster registry host the cluster reads) and LREG (the
# forwarded registry on the host, 127.0.0.1:<port>); APP_NS is the team
# namespace people work in.

# shellcheck disable=SC2034  # read by the scenarios that source this file
IDP_NS=pacto-operator-system
# shellcheck disable=SC2034
IDP_RELEASE=pacto-operator

# reg CMD... — CMD with the forwarded registry as a plain-HTTP proxy, so it
# reaches the registry AS $REG_HOST, the host the cluster reads. The API server
# is reached over HTTPS on a loopback address, which no proxy setting touches.
reg() { HTTP_PROXY="http://$LREG" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$REG_HOST" "$@"; }

# e2e_ca DIR NAME DAYS — a self-signed certificate authority, valid DAYS days,
# as DIR/NAME.crt and DIR/NAME.key.
e2e_ca() {
  openssl req -x509 -newkey rsa:2048 -nodes -days "$3" -subj "/CN=$2" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
    -keyout "$1/$2.key" -out "$1/$2.crt" 2>/dev/null || fail "openssl could not create the certificate authority $2"
}

# e2e_leaf DIR CA NAME DNS — a serving certificate for DNS signed by DIR/CA, as
# DIR/NAME.crt and DIR/NAME.key.
e2e_leaf() {
  openssl req -newkey rsa:2048 -nodes -subj "/CN=$4" -keyout "$1/$3.key" -out "$1/$3.csr" 2>/dev/null \
    || fail "openssl could not create the key of $3"
  printf 'subjectAltName=DNS:%s\nextendedKeyUsage=serverAuth\n' "$4" > "$1/$3.ext"
  openssl x509 -req -in "$1/$3.csr" -CA "$1/$2.crt" -CAkey "$1/$2.key" -CAcreateserial -days 30 \
    -extfile "$1/$3.ext" -out "$1/$3.crt" 2>/dev/null || fail "openssl could not sign the certificate of $3"
}

# ed25519_key DIR NAME — an Ed25519 key pair, DIR/NAME.key and DIR/NAME.pub.
ed25519_key() {
  openssl genpkey -algorithm ed25519 -out "$1/$2.key" 2>/dev/null || fail "openssl could not create the key $2"
  openssl pkey -in "$1/$2.key" -pubout -out "$1/$2.pub" 2>/dev/null || fail "openssl could not read the public half of $2"
}

# digest_at REPO TAG — the manifest digest REPO:TAG names in the forwarded
# registry, empty when it names none.
digest_at() {
  curl -fsS -o /dev/null -D - -H 'Accept: application/vnd.oci.image.manifest.v1+json' \
    "http://$LREG/v2/$1/manifests/$2" 2>/dev/null | tr -d '\r' | sed -n 's/^[Dd]ocker-[Cc]ontent-[Dd]igest: //p'
}

# repo_tags REPO — the tags of REPO in the forwarded registry as one sorted
# JSON array, [] for a repository that does not exist.
repo_tags() { curl -fsS "http://$LREG/v2/$1/tags/list" 2>/dev/null | jq -c '.tags // [] | sort' || echo '[]'; }

# idp_catalog_push BASE VERSION KEY — build the catalog tree with
# cmd/gencatalogpack and push its entries and the pack under BASE, as an
# upstream publishes it, signed with KEY. Prints the pack reference.
# With IDP_CATALOG_MIRROR=1 the chart mirrors the Compositions pin by digest
# (release/mirror) are pushed byte for byte to $LREG/mirror, and the tree is
# built from a copy whose Compositions read them from $REG_HOST/mirror at the
# same digest: the release mirror under ghcr.io exists only once released.
# IDP_CATALOG_DIR builds the pack from another copy of the tree instead.
idp_catalog_push() {
  local out dir="${IDP_CATALOG_DIR:-$_PACTO_ROOT/catalog/starter}"
  if [ "${IDP_CATALOG_MIRROR:-}" = 1 ]; then
    # The charts are large and kubectl's port-forward to the registry can drop
    # under that load: the push is retried over a fresh one (it is idempotent).
    mirror_push() {
      curl -fsS -o /dev/null --max-time 3 "http://$LREG/v2/" 2>/dev/null || {
        kill "${REG_PF_PID:-}" 2>/dev/null || true
        REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)" || return 1
      }
      bash "$_PACTO_ROOT/release/mirror/push.sh" push "$LREG/mirror" >/dev/null
    }
    local try
    for try in 1 2 3; do mirror_push && break; [ "$try" != 3 ] || fail "mirroring the starter catalog's charts failed"; done
    rm -rf "$WORK/starter-mirrored" && cp -R "$dir" "$WORK/starter-mirrored"
    dir="$WORK/starter-mirrored"
    grep -rl "oci://ghcr.io/trianalab/pacto/mirror/" "$dir" | while read -r f; do
      perl -pi -e 's|^(\s*)url: oci://ghcr\.io/trianalab/pacto/mirror/(.*)$|$1url: oci://'"$REG_HOST"'/mirror/$2\n$1insecure: true|' "$f"
    done
  fi
  out="$(cd "$_PACTO_ROOT" && reg go run ./cmd/gencatalogpack push --dir "$dir" --base "$1" --version "$2" --sign-key "$3" 2>&1)" \
    || { echo "$out" >&2; fail "gencatalogpack push to $1 failed"; }
  echo "$1/starter-catalog:$2"
}

# pack_push REPO NAME ENTRY_NAME ENTRY_REF — push a catalog pack named NAME
# listing one offering to REPO:1.0.0 in the forwarded registry; prints its
# digest.
pack_push() {
  jq -n --arg n "$2" --arg e "$3" --arg r "$4" '{name: $n, version: "1.0.0", entries: [{name: $e, kind: "offering", ref: $r, version: "1.0.0"}]}' > "$WORK/$2-pack.json"
  oras push --plain-http --disable-path-validation --artifact-type application/vnd.pacto.catalog.v1+json --format go-template='{{.digest}}' \
    "$LREG/$1:1.0.0" "$WORK/$2-pack.json:application/vnd.pacto.catalog.v1+json"
}

# idp_catalog_plan PACK REGISTRY TRUST OUT — plan copying the catalog PACK
# (host/path:version) into REGISTRY with pacto block plan's catalog start,
# its signature checked with the public key TRUST; the plan JSON goes to OUT.
# Returns the CLI's exit code.
idp_catalog_plan() {
  reg "$PACTO" block plan offering --start "catalog:oci://$1" --registry "$2" --trust-key "$3" -o json > "$4" 2>/dev/null
}

# idp_catalog_up PACK REGISTRY TRUST SIGN_KEY — copy PACK into REGISTRY: plan
# it, then publish exactly that plan (the publish verifies the pack again, so
# it takes the same TRUST), signing what it rewrites with SIGN_KEY (the
# organization's); a copied entry keeps its publisher's signature. Leaves
# the plan in $WORK/catalog-plan.json.
idp_catalog_up() {
  local plan="$WORK/catalog-plan.json" out
  idp_catalog_plan "$1" "$2" "$3" "$plan" || fail "pacto block plan --start catalog:oci://$1 did not plan: $(cat "$plan")"
  out="$(reg "$PACTO" block publish --plan "$plan" --registry "$2" --trust-key "$3" --sign-key "$4" --rekor-url= -o json 2>&1)" \
    || fail "pacto block publish --plan of the catalog $1 failed: $out"
}

# idp_trust_ci REF... — the organization's CI signs every REF once
# (sign_as_ci, agent-lib.sh) and the installation is upgraded to trust that
# private Sigstore's root as its publishers' trusted root.
# helm --wait covers the operator, not the dashboard it manages: the new
# operator mounts the root into the dashboard only once it leads, and that
# re-roll used to land after a scenario had forwarded the old pod.
idp_trust_ci() {
  local cm
  KEYDIR="$KEYS" sign_as_ci "$@"
  helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" \
    --wait --timeout 300s >/dev/null || fail "helm upgrade with the organization's trusted root did not roll out"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || fail "the promoter is not Ready after the upgrade"
  deploy_exists pacto-dashboard || return 0
  cm="$(dashboard_root_configmap)"
  [ -n "$cm" ] || fail "the upgraded operator passes the dashboard no --dashboard-trusted-root-configmap"
  eventually 40 dashboard_trusts "$cm" || fail "the operator never mounted the trusted root $cm into the dashboard"
  wait_ready pacto-dashboard >/dev/null || fail "the dashboard did not roll out with the trusted root $cm"
}

# dashboard_root_configmap — the ConfigMap the operator's
# --dashboard-trusted-root-configmap names, or nothing.
dashboard_root_configmap() {
  local flag=--dashboard-trusted-root-configmap=
  kubectl -n "$NS" get deploy -o json | jq -r --arg f "$flag" \
    '[.items[].spec.template.spec.containers[].args[]? | select(startswith($f)) | ltrimstr($f)][0] // empty'
}

# dashboard_trusts CM — the dashboard's pod template mounts CM as its trusted
# root.
dashboard_trusts() {
  [ "$(kubectl -n "$NS" get deploy pacto-dashboard \
    -o jsonpath='{.spec.template.spec.volumes[?(@.name=="trusted-root")].configMap.name}')" = "$1" ]
}

# idp_configurations PLAN — the Crossplane Configurations a catalog plan names
# for the packages it copies: every document after its first, the rows,
# but the packages of IDP_SKIP_PACKAGES. The packages of the awsRds,
# gcpCloudSql and azureFlexibleServer adapters install a cloud's Crossplane
# provider, which no starter offering binds by default and a kind cluster
# has no cloud for.
IDP_SKIP_PACKAGES=" postgresql-aws-rds postgresql-gcp-cloud-sql postgresql-azure-flexible-server "
idp_configurations() {
  jq -r .declarations "$1" | awk -v skip="$IDP_SKIP_PACKAGES" '
    function flush() { if (doc != "" && !drop) printf "%s", doc; doc = ""; drop = 0 }
    /^---$/ { flush(); seen = 1; doc = $0 "\n"; next }
    !seen { next }
    { doc = doc $0 "\n" }
    /^  name: / && index(skip, " " $2 " ") { drop = 1 }
    END { flush() }'
}
# idp_configuration_count PLAN — how many Configurations idp_configurations
# applies.
idp_configuration_count() { idp_configurations "$1" | grep -c '^kind: Configuration$' || true; }

# entry_version KIND NAME — the version catalog/starter/catalog.yaml lists
# for its entry NAME of KIND: the tag its copy carries in the organization's
# registry.
entry_version() {
  sed -n "s/^  - {name: $2, kind: $1, .*version: \([0-9.]*\).*/\1/p" "$_PACTO_ROOT/catalog/starter/catalog.yaml"
}
# catalog_entries — "REPO VERSION" for every entry of the starter catalog:
# where its copy lands under the organization's registry (Entry.Path) and
# its version.
catalog_entries() {
  local n k p v
  sed -n 's/^  - {name: \([^,]*\), kind: \([a-z]*\), path: \([^,]*\), version: \([0-9.]*\).*/\1 \2 \3 \4/p' "$_PACTO_ROOT/catalog/starter/catalog.yaml" |
    while read -r n k p v; do
      case "$k" in
        package) echo "crossplane/$n $v" ;;
        interface) echo "interfaces/$n $v" ;;
        adapter) echo "$p $v" ;;
        *) echo "$n $v" ;;
      esac
    done
}

# port_open PORT — 127.0.0.1:PORT accepts a connection.
port_open() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

# pf_tcp NS TARGET LPORT RPORT — a port-forward to TARGET in NS on 127.0.0.1:
# LPORT that only has to accept connections (TLS or plain HTTP behind it);
# prints its pid.
pf_tcp() {
  local pid
  kubectl -n "$1" port-forward "$2" "$3:$4" >/dev/null 2>&1 &
  pid=$!
  eventually 20 port_open "$3" || { kill "$pid" 2>/dev/null || true; fail "the port-forward to $1/$2 never opened 127.0.0.1:$3"; }
  echo "$pid"
}

# person USER GROUP — a kubeconfig impersonating USER in GROUP who logged in
# now.
person() {
  local f server ca cert key
  f="$(mktemp)"
  server="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')"
  ca="$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"
  cert="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-certificate-data}')"
  key="$(kubectl config view --raw --minify -o jsonpath='{.users[0].user.client-key-data}')"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$server", certificate-authority-data: "$ca"}}]
users:
- name: $1
  user:
    client-certificate-data: "$cert"
    client-key-data: "$key"
    as: $1
    as-groups: [$2]
    as-user-extra: {"delivery.pacto.trianalab.io/auth-time": ["$(date -u +%Y-%m-%dT%H:%M:%SZ)"]}
contexts: [{name: c, context: {cluster: kind, user: $1}}]
current-context: c
YAML
  echo "$f"
}

# may_approve USER — USER may record an Approval in $APP_NS.
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n "$APP_NS" --as="$1")" = yes ]; }

# approver USER — USER may plan deliveries and edit $APP_NS, so the chart's
# aggregated -edit role lets them record an Approval there.
approver() {
  person_init
  kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: delivery-planner}
rules:
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: [list]}
- {apiGroups: [kustomize.toolkit.fluxcd.io], resources: [kustomizations], verbs: [list]}
YAML
  kubectl create clusterrolebinding "delivery-planner-$1" --clusterrole=delivery-planner --user="$1" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$APP_NS" create rolebinding "$1-edit" --clusterrole=edit --user="$1" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  eventually 60 may_approve "$1" || fail "edit does not let $1 create an Approval: the chart's -edit role was not aggregated"
}

# approve_hold OP — carol records the decision OP's plan asks for with pacto
# delivery approve, in the cluster: accept-unknown for a VerifyUnknown hold.
approve_hold() {
  local decision
  decision="$(field "$APP_NS" "$1" plan.floor.decision)"
  # A VerifyUnknown hold comes after the version shipped: only accept-unknown
  # (or reject) answers it, whatever the plan's floor asked before it applied.
  [ "$(field "$APP_NS" "$1" reason)" != VerifyUnknown ] || decision=accept-unknown
  reg env KUBECONFIG="$(person carol "$APP_NS")" "$PACTO" delivery approve "$1" -n "$APP_NS" --keyless=false \
    --decision "$decision" --note "the kind run approves" >/dev/null \
    || fail "carol could not approve $APP_NS/$1"
}

# settle OP — wait for OP to conclude, carol approving each hold once: the
# step it belongs to proves something else. An operation can be held twice,
# before it applies (a pre gate Unknown) and after (VerifyUnknown), and each
# hold asks its own question.
settle() {
  local i question approved="" stage prov provs=" "
  stage="$(kubectl -n "$APP_NS" get operation "$1" -o jsonpath="{.spec.stage}" 2>/dev/null)"
  for i in $(seq 1 300); do
    concluded "$APP_NS" "$1" && return 0
    if held "$APP_NS" "$1" && question="$(field "$APP_NS" "$1" question)" && [ "$question" != "$approved" ]; then
      echo "  $1 is held ($question): carol approves"
      approve_hold "$1"
      approved="$question"
    fi
    # An applied promote verifies once the resources its revision asks for
    # read Ready: carol approves the provision of the Stage held for her.
    if [ -n "$stage" ] && field "$APP_NS" "$1" message | grep -q '^waiting for the'; then
      for prov in $(kubectl -n "$APP_NS" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$stage" \
        '.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase == "Held") | .metadata.name'); do
        [[ "$provs" != *" $prov "* ]] || continue
        provs+="$prov "
        echo "  $1 waits for its resources and $prov is held: carol approves"
        approve_hold "$prov"
      done
    fi
    # SETTLE_EACH names a function run on each pass, such as a step a
    # person takes while the promote waits for its resources.
    [ -z "${SETTLE_EACH:-}" ] || "$SETTLE_EACH"
    [ "$i" = 300 ] || sleep 3
  done
  return 1
}

# prov STAGE CONTRACT_REF — the provision operations of STAGE that move to
# CONTRACT_REF, matched on its digest whatever scheme the promoter writes.
prov() {
  ops "$APP_NS" | jq -r --arg s "$1" --arg d "${2##*@}" \
    '.items[] | select(.spec.stage == $s and .spec.type == "delivery.pacto.trianalab.io/provision" and (.spec.params.to | endswith($d))) | .metadata.name'
}
has_prov() { [ -n "$(prov "$@")" ]; }
# wait_prov STAGE CONTRACT_REF — prints the one provision operation that appears.
wait_prov() {
  eventually 120 has_prov "$1" "$2" || fail "no provision of $1 to $2 appeared: $(ops "$APP_NS" | jq -c '[.items[] | {n: .metadata.name, t: .spec.type, to: .spec.params.to, p: .status.phase}]')"
  prov "$1" "$2" | head -1
}
plan_of() { kubectl -n "$APP_NS" get operation "$1" -o json | jq -c '.status | {provision: .plan.provision, verdicts: .plan.verdicts, floor: .plan.floor, question}'; }

# The coordinates every starter scenario shares: the team namespaces, the
# promoter's namespace, the allowed domain and its demo host, Dex's issuer,
# the organization's CI identity, the pinned images and the starter kinds.
# shellcheck disable=SC2034  # read by the scenarios that source this file
{
APP_NS=team-a
OTHER_NS=team-b
DNS=pacto-delivery
DOMAIN=apps.e2e.test
HOST="invoices.$DOMAIN"
DEX_ISSUER="https://pacto-dex.pacto-operator-system.svc:5554/dex"
SOURCE=https://github.com/acme/platform
SOURCE_ID=491435723 # the fake forge's immutable id of SOURCE (testutil.RepositoryID)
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
}


dump_starter() {
  echo "--- XRs, Configurations and Functions ---"
  kubectl get "$XR_KINDS" -A -o yaml || true
  kubectl get configurations.pkg.crossplane.io,functions.pkg.crossplane.io,compositions.apiextensions.crossplane.io -o wide || true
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

# idp_starter_install — tools, images and pacto, the kind cluster, MetalLB,
# CloudNativePG, the registry, the run's certificate authority and keys, and
# one helm install of $IDP_CHART (default $PACTO_CHART) with profile platform, its
# Flux, Crossplane, Envoy Gateway and cert-manager, Dex and the allowed lists.
# Sets WORK, KEYS, PACTO, SIGN_BIN, REG_HOST, LREG and REG_PF_PID. With
# IDP_KIND_CONFIG set, the cluster is created from that kind config and every
# node, the control plane too, runs pods.
#
# In a CI group that shares its cluster, a scenario after the first that keys
# the same install (idp_install_key) reuses the one the first made, brought
# back by shared_reset, and idp_starter_platform only waits for it.
idp_starter_install() {
  for t in oras jq helm curl openssl crossplane go docker; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

  VER="$(release_version kubernetes)"
  OP_REPO="localhost:5001/pacto-operator/pacto-controller"
  OP_IMG="${OP_REPO}:${VER}"
  DL_REPO="localhost:5001/pacto-delivery"
  DL_IMG="${DL_REPO}:${VER}"
  DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
  FLUX_DIR="$PACTO_CHART/files/flux"
  image_of() { awk '$1 == "image:" { print $2 }' "$FLUX_DIR/deployment-$1.yaml"; }
  FLUX_IMAGES=()
  for c in "${CONTROLLERS[@]}"; do FLUX_IMAGES+=("$(image_of "$c")"); done
  _IDP_KEY='' _IDP_REUSED=''
  [ -z "${PACTO_KIND_SHARED:-}" ] || _IDP_KEY="$(idp_install_key)"
  if [ -n "$_IDP_KEY" ] && shared_install "$_IDP_KEY"; then
    _IDP_REUSED=1
    KEYS="$WORK/keys"
    SIGN_BIN="$WORK/keylesssign"
    PACTO="$(build_pacto)"
    REG_HOST="$(kubectl -n "$NS" get svc pacto-registry -o jsonpath='{.spec.clusterIP}'):5000"
    REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
    LREG="127.0.0.1:${LOCAL_REG_PORT}"
    pass "the install of $IDP_RELEASE the group's last scenario made, brought back, serves this one"
    return 0
  fi
  WORK="$(mktemp -d)"
  KEYS="$WORK/keys"
  mkdir -p "$KEYS"
  cluster_start_bg "${IDP_KIND_CONFIG:-}"
  load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
  pull_pinned "$PAUSE_IMG"
  pull_pinned "$PACTO_CROSSPLANE_IMAGE"
  for img in "${FLUX_IMAGES[@]}"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
  PACTO="$(build_pacto)"
  SIGN_BIN="$WORK/keylesssign"
  (cd "$_PACTO_ROOT" && go build -o "$SIGN_BIN" ./tests/acceptance/kind/keylesssign) || fail "building keylesssign failed"
  [ -z "${IDP_PERSON:-}" ] || idp_person_up
  ensure_cluster "${IDP_KIND_CONFIG:-}"
  # kind taints the control plane of a cluster with workers; it runs pods here
  # as on a single node, so its CPU counts too.
  [ -z "${IDP_KIND_CONFIG:-}" ] || kubectl taint nodes --all node-role.kubernetes.io/control-plane- >/dev/null 2>&1 || true
  # Envoy Gateway, cert-manager, Dex, MetalLB, CloudNativePG, SeaweedFS and the
  # Functions are pulled in the cluster, by the upstream charts or by digest.
  infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" "${PACTO_CROSSPLANE_IMAGE%@*}" "${FLUX_IMAGES[@]}"
  for n in "$NS" "$DNS" "$APP_NS" "$OTHER_NS"; do
    kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  done
  # IDP_GUARD_APP_NS set: $APP_NS carries the label Pacto puts on the
  # namespaces it manages, so the namespace guard covers it. Only at creation,
  # before Pacto runs: the guard refuses a later change of the label.
  [ -z "${IDP_GUARD_APP_NS:-}" ] || kubectl label namespace "$APP_NS" delivery.pacto.trianalab.io/managed-by=pacto --overwrite >/dev/null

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
  # The same authority as a ConfigMap, which the identity provider's entry
  # names (caConfigMapRef): the gateway's proxy trusts Dex through it.
  kubectl -n "$NS" create configmap e2e-ca --from-file=ca.crt="$KEYS/e2e-ca.crt" >/dev/null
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
# The upstream key publishes the catalog's interfaces and adapters and signs
# each adapter's conformance proof: the installation trusts it for both
# kinds and as the attester of adapters.
blocks:
  publishers:
    - key: |
$(sed 's/^/        /' "$KEYS/upstream.pub")
      kinds: [interface, adapter]
      attests: [adapter]
platform:
  flux: {install: true}
  crossplane: {install: true}
  gateway: {install: true}
  certManager: {install: true}
  allowed:
    domains: [$DOMAIN]
    issuers: [e2e-ca]
    # the backup offering's storageLocation is closed against this list; the
    # scenarios back up to default, on the hub and on a member installed from
    # these values
    storageLocations: [default]
    identityProviders:
      - name: dex
        issuer: $DEX_ISSUER
        clientID: invoices
        clientSecret: {name: pacto-dashboard-oidc, key: client-secret}
        namespaces: [$APP_NS]
        caConfigMapRef: {name: e2e-ca, key: ca.crt}
YAML
  # IDP_DASHBOARD_PUSH set: the dashboard gets a push credential of its own
  # for the registry, so its /mcp stores the drafts agents plan as pending
  # in <registry>/pacto-drafts. The run's registry takes any credential.
  local push=()
  if [ -n "${IDP_DASHBOARD_PUSH:-}" ]; then
    jq -n --arg h "$REG_HOST" '{auths: {($h): {auth: ("e2e:e2e" | @base64)}}}' > "$WORK/dashboard-push.json"
    kubectl -n "$NS" create secret generic pacto-dashboard-push --type=kubernetes.io/dockerconfigjson \
      --from-file=.dockerconfigjson="$WORK/dashboard-push.json" >/dev/null
    push=(--set dashboard.declare.registryCredentials.secretName=pacto-dashboard-push)
  fi
  # IDP_BREAK_GLASS set: the break-glass operation is on in $APP_NS with the
  # shortest window the apiserver issues a token for, 10 minutes.
  local bg=()
  [ -z "${IDP_BREAK_GLASS:-}" ] || bg=(--set delivery.breakGlass.enabled=true --set "delivery.breakGlass.namespaces[0]=$APP_NS" --set delivery.breakGlass.windowMinutes=10)
  # IDP_PERSON set: the install takes the person's identity provider as an
  # approver signer and the person as a default approver of a service's
  # first owner, so the person's own login may sign (idp_person_up).
  local person=() who="${IDP_PERSON:-}"; who="${who%%:*}"
  [ -z "${IDP_PERSON:-}" ] || person=(--set-json "delivery.identities.signers=$(jq -nc --arg i "$OIDC_ISSUER" --rawfile r "$KEYS/person-root.json" \
    '[{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
    --set-json "declare.defaultApprovers.bootstrap=$(jq -nc --arg i "$OIDC_ISSUER" --arg w "$who" \
      '[{name: ($w | split("@")[0]), issuer: $i, subject: ("^" + ($w | gsub("\\."; "\\.")) + "$")}]')")
  idp_sets
  helm install "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" -f "$WORK/values.yaml" "${IDP_SETS[@]}" "${push[@]}" "${bg[@]}" "${person[@]}" \
    --wait --timeout 420s >/dev/null || fail "the one helm install with profile platform did not roll out"
  pass "one helm install of $IDP_RELEASE with profile platform, Dex, the allowed lists and the registry $REG_HOST/acme rolled out"
}

# idp_person_up — the private Sigstore and identity provider of IDP_PERSON
# (EMAIL:PASSWORD, keylesssign -serve -person), serving until the run ends:
# sets FULCIO_URL, TSA_URL and OIDC_ISSUER, its root in $KEYS/person-root.json.
# The person signs only through their own login ($SIGN_BIN -as IDP_PERSON
# -login $WORK/person-sigstore.env CMD opens the login CMD prints): an
# ambient token is never a person, so what it signs is a draft.
idp_person_up() {
  "$SIGN_BIN" -root "$KEYS/person-root.json" -serve "$WORK/person-sigstore.env" -person "$IDP_PERSON" >"$WORK/person-sigstore.log" 2>&1 &
  # shellcheck disable=SC2329  # eventually runs it
  person_up() { [ -s "$WORK/person-sigstore.env" ]; }
  eventually 30 person_up || fail "the person's private Sigstore never served: $(cat "$WORK/person-sigstore.log")"
  # shellcheck disable=SC1091  # written by keylesssign -serve above
  . "$WORK/person-sigstore.env"
}

# idp_sets — IDP_SETS, the helm arguments of that install beside its values
# file ($WORK/values.yaml): profile platform, this build's images from the
# node, the registry $REG_HOST/acme over plain HTTP and delivery with its
# recorder. A joined member installs with the same (environment-lib.sh).
idp_sets() {
  IDP_SETS=(--set profile=platform
    --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never
    --set fullnameOverride=pacto-operator --set registry="$REG_HOST/acme" --set "insecureRegistries[0]=$REG_HOST"
    --set controller.stabilizationWindow=5s --set delivery.createNamespace=false
    --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never
    --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s --set delivery.promoter.resync=15s
    --set delivery.publishers.registry=ghcr.io/acme --set-json 'declare.teamRepositories={"platform":["*/*","*/*/*","*/*/*/*","*/*/*/*/*"]}' --set-json "declare.teamSourceRepositories={\"platform\":[{\"repository\":\"$SOURCE\",\"id\":\"$SOURCE_ID\"}]}" --set declare.sourceOwnerId=1174237615
    --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/pacto-delivery-streams" --set delivery.recorder.poll=5s
    --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true)
}

# hr_ready NAME — the operator's HelmRelease NAME reads Ready, run as the
# installer ServiceAccount.
hr_ready() {
  kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io "$1" -o json 2>/dev/null |
    jq -e '.spec.serviceAccountName == "pacto-operator-idp-installer" and any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null
}
# gc_accepted NAME — the GatewayClass NAME reads Accepted.
gc_accepted() { [ "$(kubectl get gatewayclasses.gateway.networking.k8s.io "$1" -o jsonpath='{.status.conditions[?(@.type=="Accepted")].status}' 2>/dev/null)" = True ]; }
issuer_ready() { [ "$(kubectl get clusterissuers.cert-manager.io e2e-ca -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" = True ]; }

# starter_compose_rbac — the ClusterRole a platform team adds so Crossplane
# may compose every kind the starter Compositions compose (each adapter's
# crossplane/composition-*.yaml) and read the RuntimeClasses agent-sandbox
# checks: the core and apps kinds, the queue's Job, the data operators'
# kinds (CloudNativePG, External Secrets, Velero), the gateway, certificate
# and DNS kinds, the Flux source and release the cache and pacto adapters
# run, the OpenTelemetry Operator's, agent-sandbox's and Envoy AI Gateway's
# kinds and KServe's InferenceService. One role for every scenario.
starter_compose_rbac() {
  cat <<'YAML'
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
- apiGroups: [batch]
  resources: [jobs]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [networking.k8s.io]
  resources: [networkpolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [postgresql.cnpg.io]
  resources: [clusters, scheduledbackups]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [external-secrets.io]
  resources: [secretstores, externalsecrets]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [velero.io]
  resources: [schedules, backups, restores]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [gateway.networking.k8s.io]
  resources: [gateways, httproutes, backendtlspolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [cert-manager.io]
  resources: [certificates]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [gateway.envoyproxy.io]
  resources: [securitypolicies, backends, backendtrafficpolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [externaldns.k8s.io]
  resources: [dnsendpoints]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [source.toolkit.fluxcd.io]
  resources: [ocirepositories]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [helm.toolkit.fluxcd.io]
  resources: [helmreleases]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [opentelemetry.io]
  resources: [opentelemetrycollectors, instrumentations]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [extensions.agents.x-k8s.io]
  resources: [sandboxtemplates, sandboxwarmpools]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [aigateway.envoyproxy.io]
  resources: [aiservicebackends, aigatewayroutes, backendsecuritypolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [serving.kserve.io]
  resources: [inferenceservices]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [node.k8s.io]
  resources: [runtimeclasses]
  verbs: [get, list, watch]
---
# The Crossplane adapter deletes what a retire kept once a person approves
# a delete-data: get and delete on the kinds the stateful starter offerings
# compose (templates/idp/crossplane-adapter-rbac.yaml aggregates it).
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-adapter-data-starter
  labels: {pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"}
rules:
- apiGroups: ["", apps, batch, networking.k8s.io, postgresql.cnpg.io, external-secrets.io, velero.io, source.toolkit.fluxcd.io, helm.toolkit.fluxcd.io]
  resources: [secrets, configmaps, services, persistentvolumeclaims, deployments, statefulsets, jobs, networkpolicies, clusters, scheduledbackups,
    secretstores, externalsecrets, schedules, backups, ocirepositories, helmreleases]
  verbs: [get, delete]
YAML
}

# idp_install_key — what idp_starter_install installs, as one number: the
# chart's packaged content (a directory and its package key the same), this
# build's version, the names and options the install reads and the scripts
# that make it.
idp_install_key() {
  local chart="${IDP_CHART:-$PACTO_CHART}" lib
  lib="$(dirname "${BASH_SOURCE[0]}")"
  [ ! -d "$chart" ] || chart="$(package_chart "$chart")"
  { tar -xzOf "$chart"; cat "$lib/idp-catalog-lib.sh" "$lib/lib.sh"
    echo "$VER $IDP_RELEASE $NS $DNS $APP_NS $OTHER_NS $DOMAIN $DEX_ISSUER ${IDP_GUARD_APP_NS:-} ${IDP_BREAK_GLASS:-}"; } | cksum | cut -d' ' -f1
}

# idp_starter_platform — waits for Crossplane, Flux, both HelmReleases and the
# GatewayClasses; restarts the operator so it runs the Evidence Server and the
# adapter; Envoy Gateway trusts the run's CA; ClusterIssuer e2e-ca; and the
# kinds the starter Compositions compose granted to Crossplane.
idp_starter_platform() {
  if [ -n "${_IDP_REUSED:-}" ]; then
    local d
    for d in crossplane pacto-operator pacto-evidence "$ADAPTER" pacto-dex; do
      eventually 220 deploy_exists "$d" || fail "the reused install runs no $d"
      wait_ready "$d" 180s >/dev/null || fail "$d of the reused install is not Ready"
    done
    wait_evidence_trusts_adapter
    eventually 60 issuer_ready || fail "the ClusterIssuer e2e-ca of the reused install is not Ready"
    pass "the reused install runs Crossplane, pacto-evidence, $ADAPTER and Dex; the ClusterIssuer e2e-ca is Ready"
    return 0
  fi
  wait_ready crossplane 180s >/dev/null || fail "the Crossplane Deployment is not Ready"
  for c in "${CONTROLLERS[@]}"; do
    kubectl -n flux-system rollout status "deploy/$c" --timeout=180s >/dev/null || fail "Flux $c is not Ready"
  done
  for hr in pacto-operator-envoy-gateway pacto-operator-cert-manager; do
    eventually 200 hr_ready "$hr" || fail "the HelmRelease $hr never read Ready as pacto-operator-idp-installer: $(kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
  done
  for gc in pacto pacto-internal pacto-models; do
    eventually 120 gc_accepted "$gc" || fail "the GatewayClass $gc never read Accepted"
  done
  pass "Crossplane and Flux run, pacto-operator-envoy-gateway and pacto-operator-cert-manager are Ready as pacto-operator-idp-installer, GatewayClasses pacto, pacto-internal and pacto-models are Accepted"
  # The operator decides the Evidence Server and the adapter at start and then
  # every five minutes: a restart decides now, with Crossplane served.
  kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
  eventually 220 deploy_exists pacto-evidence || fail "the operator never ran pacto-evidence"
  wait_ready pacto-evidence 180s >/dev/null || fail "pacto-evidence is not Ready"
  eventually 220 deploy_exists "$ADAPTER" || fail "the operator never ran $ADAPTER under profile platform with Crossplane served"
  wait_ready "$ADAPTER" 180s >/dev/null || fail "$ADAPTER is not Ready"
  wait_evidence_trusts_adapter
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
  eventually 60 issuer_ready || fail "the ClusterIssuer e2e-ca never read Ready"
  # Crossplane v2 composes any Kubernetes kind once its core may manage it: the
  # platform team grants the kinds the starter Compositions compose.
  starter_compose_rbac | kubectl apply -f - >/dev/null
  shared_install_record "${_IDP_KEY:-}" "$IDP_RELEASE" "$NS" "$NS" "$DNS"
  pass "pacto-evidence, $ADAPTER and Dex run; Envoy Gateway trusts the run's CA; the ClusterIssuer e2e-ca is Ready"
}

# offerings [ARGS...] — pacto fleet offerings over the organization's registry
# and this cluster's trust, as JSON.
# Once keylesssign wrote the run's private Sigstore root, signatures are
# verified with it, as the installation's delivery.publishers.trustedRoot.
offerings() {
  local root=()
  [ ! -f "$KEYS/trusted_root.json" ] || root=(--trusted-root "$KEYS/trusted_root.json")
  reg "$PACTO" fleet offerings --discover "$REG_HOST/acme" --local "" "${root[@]}" --output-format json "$@" 2>/dev/null
}
# canonical_refs NAME... — the copied interface NAME and every adapter that
# implements it, each REPO@DIGEST, for the organization's CI to sign with the
# offerings that bind them.
canonical_refs() {
  local n repo v
  for n in "$@"; do
    while read -r repo v; do
      case "$repo" in interfaces/"$n" | adapters/"$n"/*) echo "acme/$repo@$(digest_at "acme/$repo" "$v")" ;; esac
    done < <(catalog_entries)
  done
}
# ref NAME — the copied offering or golden path NAME at the version the
# starter catalog lists, pinned by digest.
ref() {
  local v
  v="$(entry_version offering "$1")"
  [ -n "$v" ] || v="$(entry_version template "$1")"
  echo "oci://$REG_HOST/acme/$1:$v@$(digest_at "acme/$1" "$v")"
}
# bundle DIR REPO:TAG — pacto push DIR to $REG_HOST/acme/REPO:TAG; prints the digest.
bundle() {
  local out digest
  out="$(reg "$PACTO" push "oci://$REG_HOST/acme/$2" -p "$1" 2>&1)" || true
  digest="$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$out" | head -1 || true)"
  [ -n "$digest" ] || { echo "$out" >&2; fail "pushing $2 resolved no digest"; }
  echo "$digest"
}
# manifests NAME VERSION CONTRACT_REF [EXTRA] — the Deployment of NAME and its
# Pacto, labelled with the environment $MANIFEST_ENV (default staging), plus
# the file EXTRA, as a tarball; prints its path. The harness owns the Kustomization, so Pacto
# patches no envFrom in: the Deployment reads each connection Secret itself
# (optional, so a missing one never stops the pod), or the fleet
# reads the resource wired: no and raises an attention item. Each Secret is
# the one its starter offering's producers.yaml declares (outputs.secret):
# postgresql {name}-app, cache {name}-valkey-auth, oidc-auth
# {name}-oidc-client, bucket {name}-s3; the others these scenarios use
# declare none, so they give no connection.
# ponytail: one fixed configuration-to-offering list these scenarios use;
# an unused one references a Secret that never exists.
manifests() {
  local tree tgz out env_from=""
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$1.XXXXXX")"
  for out in database-staging-app cache-staging-valkey-auth login-staging-oidc-client backups-staging-s3; do
    env_from+="{secretRef: {name: $1-$out, optional: true}}, "
  done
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
      containers: [{name: app, image: "${PAUSE_IMG%@*}", envFrom: [${env_from%, }]}]
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $1, labels: {delivery.pacto.trianalab.io/environment: ${MANIFEST_ENV:-staging}}}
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
# golden_path_trust — $WORK/paths-trust.yaml, the trust create checks a
# golden path's signature with: the upstream publisher's key as
# starter-catalog (the golden path references only canonical interfaces, so
# the catalog copy moves no reference in it and keeps its publisher's
# signature) and the organization's key as acme-paths (a version the
# organization publishes itself).
golden_path_trust() {
  printf 'keys:\n  - name: starter-catalog\n    role: template\n    publicKey: |\n%s\n  - name: acme-paths\n    role: template\n    publicKey: |\n%s\n' \
    "$(sed 's/^/      /' "$KEYS/upstream.pub")" "$(sed 's/^/      /' "$KEYS/org.pub")" > "$WORK/paths-trust.yaml"
}
# create NAME VERSION VALUES [--set ...] — pacto init NAME from the golden
# path PATH_REF names into $WORK/NAME-VERSION with VALUES, its signature
# checked with $WORK/paths-trust.yaml; prints the folder. It passes no
# --confirm-sensitive: a golden path a trusted template key signed writes its
# skeleton's Dockerfile with no prompt (an unverified one is refused
# TemplateFileSensitive, starter-catalog-recovery.sh).
create() {
  local name="$1" ver="$2" values="$3" dir="$WORK/$1-$2" out
  shift 3
  mkdir -p "$dir"
  out="$(cd "$dir" && reg "$PACTO" init "$name" --from "$PATH_REF" --language go --owner "$APP_NS" --registry "$REG_HOST/acme" \
    --trust "$WORK/paths-trust.yaml" --values "$values" --set "service.version=$ver" "$@" 2>&1)" \
    || { echo "$out" >&2; fail "pacto init $name $ver --from $PATH_REF failed"; }
  echo "$out" > "$dir/init.log"
  echo "$dir/$name"
}
# C_<service>_<version> and D_<service>_<version> (dots as underscores) hold
# each contract reference and deploy artifact digest; c and d read them
# (empty for one never published).
c() { local n="C_$1_${2//./_}"; echo "${!n:-}"; }
d() { local n="D_$1_${2//./_}"; echo "${!n:-}"; }
# break_glass — kubectl flags that keep the admin's own user and groups for
# RBAC and add pacto:break-glass.
break_glass() {
  local who g
  who="$(kubectl auth whoami -o json)"
  echo "--as=$(jq -r .status.userInfo.username <<<"$who")"
  echo "--as-group=pacto:break-glass"
  for g in $(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$who"); do echo "--as-group=$g"; done
}
# flux NAME [LEVEL] — the deployer account, the OCIRepository the Stage NAME-staging
# moves and the Kustomization that applies it, in $APP_NS, and the Stage.
# The apply-ref label makes the OCIRepository a delivery pointer, which
# admission lets only the GitOps controller or break-glass create; the
# harness stands in for the organization's GitOps repository under
# break-glass. The Kustomization is the team's own, written without
# break-glass: where platform.compositionInstaller.namespaces lists $APP_NS
# the one writer rule guards only what the composition installer runs or
# reads (sec-c p12 fixM). The Stage starts at LEVEL (default auto-nonbreaking).
flux() {
  local bg
  mapfile -t bg < <(break_glass)
  kubectl "${bg[@]}" apply -f - >/dev/null <<YAML || fail "creating the delivery pointer OCIRepository $1 under break-glass was refused"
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
YAML
  kubectl "${HAND[@]}" apply -f - >/dev/null <<YAML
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
  startLevel: ${2:-auto-nonbreaking}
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
# concludes Succeeded/Unverified (handed to the adapter); prints it.
provisioned() {
  local p
  p="$(wait_prov "$1-staging" "$(c "$1" "$2")")"
  settle "$p" >&2 || true
  wait_concluded "$APP_NS" "$p" Succeeded/Unverified >&2
  echo "$p"
}
xr() { kubectl -n "$APP_NS" get "$1.$GROUP" "$2" -o json 2>/dev/null; }
xr_ready() { xr "$1" "$2" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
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
