#!/usr/bin/env bash
# The environments a hub delivers into beside its own namespaces, shared by
# environment-offerings.sh, starter-catalog-data.sh, starter-catalog-net.sh
# and starter-catalog-fullstack.sh (#633, #452 Lane J). An environment is
# one of two implementations:
#
#   produced  an environment offering (the starter vcluster offering)
#             produces a virtual cluster in the environment's own namespace
#             pacto-env-<name>; the cluster joins the hub as a member with
#             no person, confirmed by its provision Operation
#             (delivery.PlacementProvisioned);
#   joined    a real second kind cluster on the kind docker network runs
#             Pacto with profile platform, its own Crossplane and the
#             starter catalog Configurations it needs; it publishes its
#             snapshot to the organization's registry, alice approves it on
#             the hub (pacto cluster approve, played by joinsign), and its
#             name acme-qa advertises the environment qa it takes requests
#             for (delivery.AdvertisedEnvironments and
#             delivery.remote.allow.environments), so the hub places a
#             service's qa on it (delivery.MemberPlacement: unconfirmed,
#             then advertised once a person signs a request).
#
# Either way the member is reached the same way here: vc and vc_helm are
# kubectl and helm in the member; a person's signed member request applies
# a version there (member_apply) and the member provisions it itself.
#
# Source it after lib.sh, delivery-lib.sh, idp-catalog-lib.sh,
# member-request-lib.sh and starter-catalog-lib.sh. A scenario sets CLUSTER,
# NS (IDP_NS), FIX and LOCAL_VC_PORT for a produced environment, and SVC and
# ENV for member_apply.

# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329

DETECTED=pacto-operator-detected
VCXRD="vclusters.$GROUP"
ENVNS=pacto-environments # the organization's shared member Secrets
ENV_LABEL=pacto.trianalab.io/environment
OP_LABEL=delivery.pacto.trianalab.io/environment
# envns ENV — the environment's own namespace its composite and vcluster live
# in (delivery.EnvironmentNamespaceOf, for a short name).
envns() { echo "pacto-env-$1"; }
in_minutes() { date -u -d "+$1 minutes" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+"$1"M +%Y-%m-%dT%H:%M:%SZ; }

# --- reads on the hub --------------------------------------------------------

# env_ops ENV — the environment Operations of ENV in the delivery namespace.
env_ops() { kubectl -n "$DNS" get operations -l "$OP_LABEL=$1" -o json; }
# env_op ENV ACTION — the newest Operation of ENV whose change is ACTION
# (create, update or delete), empty for none.
env_op() {
  env_ops "$1" | jq -r --arg a "$2 environment $1" \
    '[.items[] | select(.spec.reason | startswith($a))] | sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty'
}
has_env_op() { [ -n "$(env_op "$@")" ]; }
# wait_env_op ENV ACTION — prints the Operation once the promoter raised it.
wait_env_op() {
  eventually 120 has_env_op "$1" "$2" || sc_fail "the promoter raised no $2 Operation of environment $1: $(env_ops "$1" | jq -c '[.items[] | {n: .metadata.name, r: .spec.reason, p: .status.phase}]')"
  env_op "$1" "$2"
}
eop() { kubectl -n "$DNS" get operation "$1" -o json; }
# composite KIND ENV — the composite of ENV the adapter wrote in ENV's own namespace.
composite() { kubectl -n "$(envns "$2")" get "$1" -l "$ENV_LABEL=$2" -o json 2>/dev/null | jq -c '.items[0] // empty'; }
composite_ready() { composite "$1" "$2" | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
composite_gone() { [ -z "$(composite "$1" "$2")" ]; }
clusters() { reg "$PACTO" cluster list --registry "$REG_HOST/acme" --detected "k8s:$NS/$DETECTED" --output-format json; }
# member_row UID — the row of UID in pacto cluster list.
member_row() { clusters 2>/dev/null | jq -c --arg u "$1" 'first(.clusters[]? | select(.uid == $u)) // {}'; }
row_is() { member_row "$1" | jq -e "$2" >/dev/null 2>&1; } # UID JQ_FILTER

# --- trust -------------------------------------------------------------------

# ci_sign REPO@DIGEST... — the organization's CI signs each, as $CI_SUBJECT.
# Every keylesssign run is a Sigstore of its own, so each writes its root and
# $KEYS/trusted_root.json holds the authorities of every run so far; trust
# hands it to the hub and to a produced member, joined_trust to a joined one.
SIGN_RUNS=0
ci_sign() {
  SIGN_RUNS=$((SIGN_RUNS + 1))
  "$SIGN_BIN" -root "$KEYS/root-$SIGN_RUNS.json" -registry "$LREG" -subject "$CI_SUBJECT" -repository "$SOURCE" "$@" \
    || sc_fail "signing $* as $CI_SUBJECT failed"
  jq -s '.[0] + {certificateAuthorities: (map(.certificateAuthorities // []) | add), timestampAuthorities: (map(.timestampAuthorities // []) | add),
    tlogs: (map(.tlogs // []) | add), ctlogs: (map(.ctlogs // []) | add)}' "$KEYS"/root-*.json > "$KEYS/trusted_root.json" \
    || sc_fail "merging the trusted roots of the signing runs failed"
}

# member_values — MEMBER_VALUES, the values the hub's member chart adds to a
# produced cluster: this build's images from the node, the registry over
# plain HTTP, the namespaces of the environments it takes requests for
# created, the request signers listed so far (MEMBER_SIGNERS) and
# MEMBER_EXTRA.
MEMBER_SIGNERS='[]'
MEMBER_EXTRA='{}'
member_values() {
  MEMBER_VALUES="$(jq -nc --arg op "$OP_REPO" --arg dl "$DL_REPO" --arg v "$VER" --arg reg "$REG_HOST" \
    --argjson signers "$MEMBER_SIGNERS" --argjson extra "$MEMBER_EXTRA" \
    '{global: {imageRegistry: ""}, image: {repository: $op, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
      delivery: {image: {repository: $dl, tag: $v, pullPolicy: "Never"}, insecureRegistries: [$reg],
        environments: {createNamespaces: true}, identities: {signers: $signers}}} * $extra')"
}

# trust [EXTRA_HELM_ARGS...] — the hub verifies publishers against every
# signing run's root, the organization provisions it in pacto-environments
# for a produced member (the vcluster composition reads it there), and the
# hub names this build's member chart and its environment settings.
trust() {
  kubectl create namespace "$ENVNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$ENVNS" create secret generic member-trusted-root --from-file=trusted_root.json="$KEYS/trusted_root.json" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  member_values
  # The recorder's public key is the hub's pin signer: the promoter, and any
  # reader of publishers.json, verify a produced cluster's automatic join
  # under it, with no detection.
  openssl pkey -in "$KEYS/recorder.pem" -pubout -out "$KEYS/recorder.pub" 2>/dev/null || sc_fail "openssl could not derive the recorder's public key"
  helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" \
    --set-file delivery.recorder.signing.publicKey="$KEYS/recorder.pub" \
    --set platform.member.chart="$MEMBER_CHART" --set platform.member.chartDigest="$MEMBER_DIGEST" --set-json "platform.member.values=$MEMBER_VALUES" \
    "$@" --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with the trusted root, the member chart and the environment settings did not roll out"
  kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || sc_fail "the promoter is not Ready after the upgrade"
  pass "the hub verifies publishers against $SIGN_RUNS signing run(s) of $CI_SUBJECT; the member reads the same root in $ENVNS"
}

# The people: the hub lists each request signer, and so does the member:
# through the hub's member values for a produced member (the composition
# renders them into its chart), through its own release for a joined one.
# joinsign_person lists a request signer on both, the member first, and a
# decision signer (approve-intent) on the member alone.
HUB_SIGNERS='[]'
add_signer() { # hub|member ISSUER ROOT_FILE
  local entry; entry="$(jq -nc --arg i "$2" --rawfile r "$3" '{issuer: $i, usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}')"
  if [ "$1" = hub ]; then
    HUB_SIGNERS="$(jq -c --argjson e "$entry" '. + [$e]' <<<"$HUB_SIGNERS")"
    KUBECONFIG="${HUB_KUBECONFIG:-$KUBECONFIG}" helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values \
      --set-json "delivery.identities.signers=$HUB_SIGNERS" --wait --timeout 240s >/dev/null || sc_fail "the hub did not take the signer of $2"
    # The hub reads the member's requests from its next target snapshot: the
    # member's intake rereads its signers every 30 seconds and wakes the
    # snapshot publisher when their issuers change, so it does not wait the
    # 5-minute interval. A request before it reads MemberTakesNoRequests or
    # IssuerNotAccepted. A decision on an intent record never asks the hub
    # which issuers the member takes, so only a request signer, listed on
    # the member just before, waits for it.
    if [ -n "${M_UID:-}" ]; then
      eventually 120 row_is "$M_UID" "(.requests.issuers // []) | any(. == \"$2\")" \
        || sc_fail "the hub never read $M_UID taking requests signed under $2: $(member_row "$M_UID" | jq -c '.requests')"
    fi
  else
    MEMBER_SIGNERS="$(jq -c --argjson e "$entry" '. + [$e]' <<<"$MEMBER_SIGNERS")"
    if [ -n "${JOINED_KUBECONFIG:-}" ]; then
      vc_helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-json "delivery.identities.signers=$MEMBER_SIGNERS" \
        --wait --timeout 240s >/dev/null || sc_fail "the joined member did not take the signer of $2"
    else
      member_values
      KUBECONFIG="${HUB_KUBECONFIG:-$KUBECONFIG}" helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values \
        --set-json "platform.member.values=$MEMBER_VALUES" --wait --timeout 240s >/dev/null || sc_fail "the hub did not take the member signer of $2"
    fi
    eventually 100 member_lists_signer "$2" || sc_fail "the member never listed the signer of $2"
    # The promoter and the recorder read the signers when they start (the
    # chart rolls them on a change): until the new ones run, the old
    # recorder records an intent that names no approvals repository, which
    # no decision signer can answer.
    local d
    for d in pacto-operator-delivery pacto-operator-delivery-recorder; do
      vc -n pacto-delivery rollout status "deploy/$d" --timeout=240s >/dev/null || sc_fail "the member's $d did not roll out with the signer of $2"
    done
  fi
}
# member_lists_signer ISSUER — the member's published identity policy lists
# a request signer of ISSUER (the chart renders delivery.identities.signers
# there, in the delivery namespace, never in the promoter's Deployment).
member_lists_signer() { vc -n pacto-delivery get configmap pacto-delivery-identities -o json 2>/dev/null | jq -e --arg i "$1" '.data["policy.json"] // "" | contains($i)' >/dev/null; }
joinsign_run() { local cmd="$1"; shift; reg "$JOINSIGN" "$cmd" -registry "$REG_HOST/acme" -context "kind-$CLUSTER" "$@"; }
# joinsign_build — JOINSIGN, the binary that plays each person.
joinsign_build() {
  JOINSIGN="$WORK/joinsign"
  [ -x "$JOINSIGN" ] || (cd "$_PACTO_ROOT" && go build -o "$JOINSIGN" ./tests/acceptance/kind/joinsign) || sc_fail "building joinsign failed"
}

# --- the member ----------------------------------------------------------------

# vc ARGS... — kubectl in the member. A produced member is reached through
# the port-forward loop member_up keeps (VC_ARGS names its server and the
# name its certificate holds): a command first waits for /readyz, never a
# sleep. A joined member is its kind kubeconfig.
# The diagnostics set VC_NO_WAIT and read what answers.
VC_ARGS=()
VC_HELM_ARGS=()
vc_raw() { kubectl --kubeconfig "$VC_KUBECONFIG" "${VC_ARGS[@]}" "$@"; }
vc_ready() { vc_raw get --raw /readyz </dev/null >/dev/null 2>&1; }
vc() {
  [ -n "${VC_NO_WAIT:-}" ] || vc_ready || eventually 120 vc_ready || echo "  note: the member $XR does not answer /readyz" >&2
  vc_raw "$@"
}
# kubectl_reconnect_shim — put a kubectl first on PATH that runs a command
# again when it was refused before it reached the API server. kubectl's
# port-forward exits on any stream error (an exec or a watch the far end
# closes), and member_up's loop starts it again a second later: a command
# that lands in that gap fails "connection refused" while the member's
# control plane keeps running. Only that refusal is retried, so every other
# error is the command's own; every kubectl the scenario runs, the vc
# wrapper's and the member KUBECONFIG's alike, goes through it.
kubectl_reconnect_shim() {
  [ -z "${KUBECTL_REAL:-}" ] || return 0
  KUBECTL_REAL="$(command -v kubectl)"
  export KUBECTL_REAL
  mkdir -p "$WORK/bin"
  cat > "$WORK/bin/kubectl" <<'SHIM'
#!/usr/bin/env bash
# A command that reads stdin (-f -, exec -i) reads it once: it is kept, so a
# retry reads the same input instead of an empty one.
in=/dev/stdin
for a in "$@"; do
  case "$a" in -|-i|--stdin|--filename=-) in="$(mktemp)"; cat > "$in"; break ;; esac
done
for try in 1 2 3 4 5 6 7 8 9 10; do
  err="$(mktemp)"
  "$KUBECTL_REAL" "$@" 2>"$err" <"$in"
  rc=$?
  if [ "$rc" -ne 0 ] && [ "$try" -lt 10 ] && grep -qE 'connect: connection refused|The connection to the server .* was refused' "$err"; then
    rm -f "$err"
    sleep 3
    continue
  fi
  cat "$err" >&2
  rm -f "$err"
  [ "$in" = /dev/stdin ] || rm -f "$in"
  exit "$rc"
done
SHIM
  chmod +x "$WORK/bin/kubectl"
  export PATH="$WORK/bin:$PATH"
}
# vc_helm ARGS... — helm in the member.
vc_helm() { helm --kubeconfig "$VC_KUBECONFIG" "${VC_HELM_ARGS[@]}" "$@"; }

# member_diag — what the member's promoter did: its Stages, its placement
# state and the tail of its log, printed before a member check fails.
member_diag() {
  echo "  -- member Stages:"; vc get stages.delivery.pacto.trianalab.io -A -o wide 2>&1 | sed 's/^/    /'
  echo "  -- member Operations:"; vc get operations.delivery.pacto.trianalab.io -A -o json 2>&1 | jq -c '.items[]? | {op: "\(.metadata.namespace)/\(.metadata.name)", type: .spec.type, phase: .status.phase, reason: .status.reason, message: .status.message}' 2>&1 | sed 's/^/    /'
  echo "  -- member placement state:"; vc -n pacto-delivery get configmap -o json 2>&1 | jq -c '[.items[]? | {n: .metadata.name, d: (.data // {} | keys)}]' 2>&1 | sed 's/^/    /'
  echo "  -- member Stage publisher verdicts:"; vc get stages.delivery.pacto.trianalab.io -A -o json 2>&1 | jq -c '[.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)", published: .status.published, verdicts: .status.publisher.verdicts}]' 2>&1 | sed 's/^/    /'
  echo "  -- member placement rows:"; vc -n pacto-delivery get configmap pacto-delivery-placements -o json 2>&1 | jq -c '.data["rows.json"] // "[]" | fromjson | map({service, environment, stage, reason, placement: (.placement // {} | {namespace, provenance, source, confirm, refused, evidence})})' 2>&1 | sed 's/^/    /'
  echo "  -- member namespace candidates and unread:"; vc -n pacto-delivery get configmap pacto-delivery-placements -o json 2>&1 | jq -c '{candidates: (.data["namespaces.json"] // "null" | fromjson), unread: (.data["unread.json"] // "null" | fromjson)}' 2>&1 | sed 's/^/    /'
  echo "  -- member promoter log:"; vc -n pacto-delivery logs deploy/pacto-operator-delivery --tail=80 2>&1 | sed 's/^/    /'
}
# member_package_diag — why the member's packages stall: their revisions'
# conditions and the member Crossplane's log (read from the host the
# vcluster syncs its pods to, for a produced member). Every read may fail
# without ending the run.
member_package_diag() {
  local pod
  echo "  -- member package revisions:"
  { vc get configurationrevisions.pkg.crossplane.io -o json 2>/dev/null | jq -c '[.items[]? | {n: .metadata.name, c: [.status.conditions[]? | {type, status, reason, message}]}]' 2>/dev/null || echo "unread"; } | sed 's/^/    /'
  echo "  -- member Crossplane log:"
  if [ -n "${JOINED_KUBECONFIG:-}" ]; then
    { vc -n "$IDP_NS" logs deploy/crossplane --tail=60 2>&1 || echo "unread"; } | sed 's/^/    /'
    return 0
  fi
  pod="$(kubectl -n "$VCNS" get pods -o name 2>/dev/null | grep -m1 -- '/crossplane-[^r].*-x-pacto-operator-system-x-' || true)"
  { [ -n "$pod" ] && kubectl -n "$VCNS" logs "$pod" --tail=60 2>&1 || echo "unread"; } | sed 's/^/    /'
}

# member_gateway_diag — why a member Gateway is not Programmed: the member's
# Envoy Gateway controller (start time and log), its GatewayClasses and
# EnvoyProxies, the proxy Deployments, Services and events, and, for a
# produced member, the vcluster syncer's errors on the proxy Services and
# the host events of the proxy pods (image pulls, scheduling). Every read may
# fail without ending the run.
member_gateway_diag() {
  local VC_NO_WAIT=1 eg=envoy-gateway-system
  echo "  -- member Envoy Gateway controller:"
  { vc -n "$eg" get pods -l control-plane=envoy-gateway -o json 2>/dev/null | jq -c '.items[]? | {pod: .metadata.name, created: .metadata.creationTimestamp, started: .status.startTime, ready: [.status.conditions[]? | select(.type == "Ready") | {status, lastTransitionTime}], restarts: [.status.containerStatuses[]?.restartCount]}' 2>/dev/null || echo "unread"; } | sed 's/^/    /'
  { vc -n "$eg" logs deploy/envoy-gateway --tail=60 2>&1 || echo "unread"; } | sed 's/^/    /'
  echo "  -- member GatewayClasses and EnvoyProxies:"
  { vc get gatewayclasses.gateway.networking.k8s.io -o json 2>/dev/null | jq -c '.items[]? | {n: .metadata.name, c: [.status.conditions[]? | {type, status, reason, lastTransitionTime}]}' 2>/dev/null || echo "unread"; } | sed 's/^/    /'
  { vc get envoyproxies.gateway.envoyproxy.io -A -o json 2>/dev/null | jq -c '.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)", spec: .spec, status: .status}' 2>/dev/null || echo "unread"; } | sed 's/^/    /'
  echo "  -- member proxy Deployments, Services and events:"
  { vc -n "$eg" get deploy,svc -l app.kubernetes.io/managed-by=envoy-gateway -o wide 2>&1 || echo "unread"; } | sed 's/^/    /'
  { vc -n "$eg" get svc -l app.kubernetes.io/managed-by=envoy-gateway -o json 2>/dev/null | jq -c '.items[]? | {n: .metadata.name, created: .metadata.creationTimestamp, clusterIP: .spec.clusterIP, nodePorts: [.spec.ports[]?.nodePort], lb: .status.loadBalancer}' 2>/dev/null || echo "unread"; } | sed 's/^/    /'
  { vc -n "$eg" get events --sort-by=.lastTimestamp 2>&1 | tail -40 || echo "unread"; } | sed 's/^/    /'
  [ -z "${JOINED_KUBECONFIG:-}" ] && [ -n "${VCNS:-}" ] || return 0
  echo "  -- host: the vcluster syncer on the proxy Services:"
  { kubectl -n "$VCNS" logs -l app=vcluster -c syncer --tail=-1 2>/dev/null | grep -E 'envoy-[a-z0-9-]+' | grep -E 'ERROR|recreating|already allocated|leaked' | tail -30 || echo "unread"; } | cut -c1-400 | sed 's/^/    /'
  echo "  -- host: the proxy pods' events:"
  { kubectl -n "$VCNS" get events --sort-by=.lastTimestamp -o json 2>/dev/null | jq -r '.items[]? | select(.involvedObject.name | startswith("envoy-")) | "\(.lastTimestamp // .eventTime) \(.involvedObject.name) \(.reason): \(.message)"' 2>/dev/null | tail -30 || echo "unread"; } | sed 's/^/    /'
}

# member_namespace ENV — the platform team creates the environment's
# namespace in the member: Pacto places a service there by the environment's
# name, a default placement that creates no namespace a person did not
# confirm. With it the platform team lets the member's promoter keep the
# hub's trusted root there (the Role delivery.publishers.trustedRootNamespaces
# renders on an installation whose namespaces exist when it installs): the
# pointers it creates verify against that copy.
member_namespace() {
  # A produced member's control plane restarts under load after the join,
  # and the port-forward loop reaches it again once it is back.
  eventually 180 vc_ready || sc_fail "the member $XR never answered again after the join"
  vc create namespace "$1" --dry-run=client -o yaml | vc apply -f - >/dev/null || sc_fail "creating namespace $1 in the member failed"
  vc -n "$1" create role pacto-operator-delivery-trusted-root --verb=get,patch,delete --resource=secrets --resource-name=pacto-trusted-root \
    --dry-run=client -o yaml | vc apply -f - >/dev/null || sc_fail "granting the member's promoter the trusted root in $1 failed"
  vc -n "$1" create role pacto-operator-delivery-trusted-root-create --verb=create --resource=secrets --dry-run=client -o yaml | vc apply -f - >/dev/null \
    || sc_fail "granting the member's promoter the trusted root in $1 failed"
  local r
  for r in pacto-operator-delivery-trusted-root pacto-operator-delivery-trusted-root-create; do
    vc -n "$1" create rolebinding "$r" --role="$r" --serviceaccount=pacto-delivery:pacto-operator-delivery --dry-run=client -o yaml | vc apply -f - >/dev/null \
      || sc_fail "binding the member's promoter to $r in $1 failed"
  done
}

# catalog_configurations NAME... — the Configurations of the catalog plan
# ($WORK/catalog-plan.json) whose package name is one of NAME: an offering's
# interface package (which installs its XRD) and its adapter's package
# (which installs the Composition its provisions render through).
catalog_configurations() {
  idp_configurations "$WORK/catalog-plan.json" | awk -v want="$*" '
    BEGIN { n = split(want, w, /[ \n]+/); for (i = 1; i <= n; i++) keep_name[w[i]] = 1 }
    /^---$/ { if (keep) printf "%s", doc; doc = ""; keep = 0; next }
    { doc = doc $0 "\n" }
    /^  name: / { if ($2 in keep_name) keep = 1 }
    END { if (keep) printf "%s", doc }
  ' | awk 'NR > 1 && /^apiVersion:/ { print "---" } { print }'
}
# member_catalog NAME... — what the platform team adds in the member for the
# offerings it consumes: the Configurations NAME (catalog_configurations),
# Healthy, and the kinds the starter Compositions compose; then the member
# runs its adapter.
member_catalog() {
  local want=$# got
  got="$(catalog_configurations "$@" | grep -c '^kind: Configuration$' || true)"
  [ "$got" = "$want" ] || sc_fail "the catalog plan holds $got of the $want Configurations $*: $(catalog_configurations "$@" | grep '^  name: ')"
  catalog_configurations "$@" | vc apply -f - >/dev/null || sc_fail "applying the Configurations $* in the member failed"
  vc wait --for=condition=Healthy configurations.pkg.crossplane.io --all --timeout=600s >/dev/null \
    || { member_package_diag; sc_fail "the member's Configurations never read Healthy: $(vc get configurations.pkg.crossplane.io -o wide 2>&1)"; }
  starter_compose_rbac | vc apply -f - >/dev/null || sc_fail "granting the member's Crossplane the starter Compositions' kinds failed"
  member_adapter() { vc -n "$IDP_NS" get deploy "$ADAPTER" -o json 2>/dev/null | jq -e '.status.readyReplicas >= 1' >/dev/null; }
  eventually 200 member_adapter || sc_fail "the member never ran $ADAPTER: $(vc -n "$IDP_NS" get deploy -o wide 2>&1)"
  pass "the member runs $ADAPTER with the Configurations of $*"
}

# --- produced environments (the vcluster offering) -------------------------------

# env_setup — the hub with the starter catalog copied into <registry>/acme,
# the vcluster offering's XRD served, this build's operator chart pushed and
# pinned as the member chart (MEMBER_CHART, MEMBER_DIGEST), VCLUSTER_REF, the
# publish key ($WORK/sign.pem) and the repository a service is published
# from (REPO). The cluster has a worker beside the control plane: room for a
# whole member. FIX is the scenario's fixtures/environments (the scenario
# names it, so only a scenario that produces an environment reads it).
env_setup() {
  section "ENV (install): the hub, the starter catalog and the member chart"
  IDP_KIND_CONFIG="${IDP_KIND_CONFIG:-$FIX/kind.yaml}"
  # shellcheck disable=SC2034  # read by lib.sh timing
  TIMING_PHASE=install
  idp_starter_install
  # shellcheck disable=SC2034
  TIMING_PHASE=platform_ready
  idp_starter_platform
  starter_catalog_import
  kubectl apply -f "$FIX/crossplane-compose-vcluster.yaml" >/dev/null
  sc_xrd_established vclusters
  local tgz pushed
  tgz="$(package_chart "$PACTO_CHART")"
  pushed="$(helm push "$tgz" "oci://$LREG/charts" --plain-http 2>&1)" || sc_fail "helm push of the operator chart failed: $pushed"
  MEMBER_CHART="oci://$REG_HOST/charts/pacto-operator"
  MEMBER_DIGEST="$(awk '/^Digest:/ {print $2}' <<<"$pushed")"
  [[ "$MEMBER_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]] || sc_fail "helm push printed no chart digest: $pushed"
  # shellcheck disable=SC2034  # read by the scenarios' environment entries
  VCLUSTER_REF="$(ref vcluster)"
  publish_repo
  pass "the starter catalog is copied, $VCXRD is served, the member chart is $MEMBER_CHART@$MEMBER_DIGEST"
}
# publish_repo — the publish key ($WORK/sign.pem) and the Git repository a
# service is published from (REPO).
publish_repo() {
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$WORK/sign.pem" 2>/dev/null || sc_fail "openssl could not make the publish key"
  REPO="$WORK/repo"
  git init -q "$REPO"
}

# member_provisioning — the organization provisions, in pacto-environments,
# the recorder key and the Evidence Server trust each produced cluster
# provisions with, and the member allows the run's domain and issuer. The
# member trusts the upstream key as the attester of adapters, as the hub
# does: a service's configurations render through the catalog's adapters,
# and a member that lists no attester refuses every adapter's conformance
# proof (AdapterNotConformant), so nothing would provision.
member_provisioning() {
  local pubs=() f
  kubectl create namespace "$ENVNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  openssl genpkey -algorithm ed25519 -out "$KEYS/member-recorder.pem" 2>/dev/null || sc_fail "openssl could not generate the member recorder's key"
  "$PACTO" evidence keygen --out "$KEYS/member-evidence" --key-id runtime >/dev/null || sc_fail "pacto evidence keygen failed"
  kubectl -n "$ENVNS" create secret generic member-recorder-key --from-file=key.pem="$KEYS/member-recorder.pem" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  for f in "$KEYS"/member-evidence/*.pub; do pubs+=("--from-file=$f"); done
  kubectl -n "$ENVNS" create secret generic member-evidence-trust "${pubs[@]}" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  MEMBER_EXTRA="$(jq -nc --arg d "$DOMAIN" --rawfile k "$KEYS/upstream.pub" \
    '{platform: {allowed: {domains: [$d], issuers: ["e2e-ca"], storageLocations: ["default"]}},
      blocks: {publishers: [{key: $k, kinds: ["interface", "adapter"], attests: ["adapter"]}]}}')"
  pass "the organization provisions member-recorder-key and member-evidence-trust in $ENVNS"
}

# member_up ENV — the composite of ENV reads Ready, its status names the
# member's cluster id and key and every output the vcluster interface
# requires; sets XR, VCNS, M_UID, M_KEY and the vc kubeconfig, and keeps a
# port-forward to the virtual cluster open (VC_PF_LOOP).
member_up() {
  eventually 400 composite_ready "$VCXRD" "$1" || sc_fail "the VCluster of $1 never read Ready: $(composite "$VCXRD" "$1" | jq -c .status)"
  XR="$(composite "$VCXRD" "$1" | jq -r .metadata.name)"
  VCNS="$(envns "$1")"
  M_UID="$(composite "$VCXRD" "$1" | jq -r '.status.cluster.uid // empty')"
  M_KEY="$(composite "$VCXRD" "$1" | jq -r '.status.cluster.memberKeyID // empty')"
  [ -n "$M_UID" ] && [ -n "$M_KEY" ] || sc_fail "the VCluster $XR names no member cluster id or key: $(composite "$VCXRD" "$1" | jq -c .status.cluster)"
  # The vcluster interface's outputs: every status path it requires.
  local p status
  status="$(composite "$VCXRD" "$1" | jq -c .status)"
  while read -r p; do
    jq -e --arg p "$p" 'getpath($p | split(".")) | . != null and . != ""' <<<"$status" >/dev/null \
      || sc_fail "the VCluster $XR lacks $p, an output the vcluster interface requires: $status"
  done < <(sed -n 's/.*{path: \([a-zA-Z.]*\), required: true}.*/\1/p' "$_PACTO_ROOT/catalog/starter/interfaces/vcluster/pacto.yaml")
  VC_KUBECONFIG="$WORK/$1.kubeconfig"
  VC_ARGS=(--server "https://127.0.0.1:$LOCAL_VC_PORT" --tls-server-name "$XR.$VCNS.svc")
  VC_HELM_ARGS=(--kube-apiserver "https://127.0.0.1:$LOCAL_VC_PORT" --kube-tls-server-name "$XR.$VCNS.svc")
  kubectl -n "$VCNS" get secret "$XR-vcluster-kubeconfig" -o jsonpath='{.data.config}' | base64 -d > "$VC_KUBECONFIG"
  # kubectl's port-forward exits on a stream error: this loop forwards
  # again, and kubectl_reconnect_shim retries a command refused in the gap.
  kubectl_reconnect_shim
  if [ -z "${VC_PF_LOOP:-}" ]; then
    port_open "$LOCAL_VC_PORT" && sc_fail "127.0.0.1:$LOCAL_VC_PORT already answers before the port-forward to $XR started"
    ( trap - EXIT; while :; do kubectl -n "$VCNS" port-forward "svc/$XR" "$LOCAL_VC_PORT:443" >/dev/null 2>&1 || true; sleep 1; done ) &
    VC_PF_LOOP=$!
  fi
  eventually 60 port_open "$LOCAL_VC_PORT" || sc_fail "the port-forward to the virtual cluster $XR never opened"
  pass "VCluster $XR is Ready in $VCNS: member $M_UID, key sha256:$M_KEY"
  kubeconfig_private "$XR-vcluster-kubeconfig" "$(composite "$VCXRD" "$1" | jq -r '.status.kubeconfigSecret // empty')"
}

# kubeconfig_private SECRET... — KB-S13-1, S-18: no ServiceAccount of the
# Pacto chart and nothing in the service namespace may read a produced
# cluster's admin kubeconfig in the environment's own namespace; only the
# composition's installer there holds it: the promoter binds
# pacto-composition-installer in that namespace for the compositions, which
# compose no RBAC, and it installs the vcluster there.
# The Flux controllers the chart vendors are not Pacto accounts: the member
# HelmRelease's spec.kubeConfig is read by helm-controller itself, as Flux
# reads every remote kubeconfig, before it impersonates the installer. Only
# their exact accounts (files/flux/serviceaccount-*.yaml, pinned by
# TestKubeconfigPrivacySkipsOnlyVendoredFlux) are skipped; any other account
# in flux-system is checked.
FLUX_VENDORED_SAS="flux-system:helm-controller flux-system:kustomize-controller flux-system:source-controller"
kubeconfig_private() {
  local s who ns sa ans
  [ -n "${2:-}" ] || sc_fail "the VCluster $XR publishes no kubeconfigSecret in status"
  for s in "$@"; do
    # shellcheck disable=SC2046,SC2086 # the -e pairs split on purpose
    for who in $(kubectl get sa -A -o json | jq -r '.items[] | select((.metadata.labels["helm.sh/chart"] // "") | startswith("pacto-operator-")) | "\(.metadata.namespace):\(.metadata.name)"' | grep -vxF -e "$VCNS:pacto-composition-installer" $(printf -- '-e %s ' $FLUX_VENDORED_SAS)) "$APP_NS:default"; do
      ns="${who%%:*}" sa="${who#*:}"
      ans="$(kubectl auth can-i get "secret/$s" -n "$VCNS" --as "system:serviceaccount:$ns:$sa" \
        --as-group system:serviceaccounts --as-group "system:serviceaccounts:$ns" --as-group system:authenticated 2>/dev/null || true)"
      [ "$ans" = no ] || sc_fail "$ns/$sa may read the produced cluster's kubeconfig Secret $VCNS/$s"
    done
  done
  pass "no Pacto ServiceAccount and nothing in $APP_NS may read $* in $VCNS"
}

# joined ENV OP — the produced member joined with no person: pacto cluster
# list reads it approved by provision:<op> for ENV.
joined() {
  eventually 120 row_is "$M_UID" '.state == "approved" and .approver == "provision:'"$DNS/$2"'" and .provision.environment == "'"$1"'"' \
    || sc_fail "pacto cluster list does not read $M_UID approved by provision:$DNS/$2 for $1: $(member_row "$M_UID")"
  pass "pacto cluster list: $M_UID approved by $(member_row "$M_UID" | jq -r .approver), environment $(member_row "$M_UID" | jq -r .provision.environment)"
}

# --- a person's member request applies a version (SVC in ENV) ----------------------

# member_plan DIGEST — the hub's plan of SVC at DIGEST in ENV over its members.
member_plan() {
  (cd "$WORK" && KUBECONFIG="${HUB_KUBECONFIG:-$KUBECONFIG}" reg "$PACTO" delivery plan --service "$SVC" --environment "$ENV" --to "$1" \
    --registry "$REG_HOST/acme" --output-format json 2>/dev/null) || true
}
intent() { member_plan "$1" | jq -r '.members.members[]?.next // empty' | grep -oE -- '--intent [^ ]+' | cut -d' ' -f2 | head -1 || true; }

# member_apply VERSION DIGEST — the member's ladder places SVC in ENV and
# accepts DIGEST; alice's signed member request asks for it; bob decides, on
# its intent record, the promote and each provision the member holds for a
# person; the run drops the pointer's verify as break-glass once (with a
# custom trusted root source-controller wants a Rekor log in it, and the
# private Sigstore keylesssign runs has only a timestamp authority; the
# member's promoter checked the same signature against this root before it
# placed SVC); and the promote alice's request raised concludes Succeeded.
APPROVED=" "
member_apply() {
  local version="$1" digest="$2" ptr="$SVC-$ENV" op="" run="${1//./}"
  placed() {
    vc get stages.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -e --arg s "$SVC" --arg e "$ENV" --arg d "$digest" \
      'any(.items[]; .spec.service.name == $s and .spec.environment == $e and ((.status.published // []) | index($d)))' >/dev/null
  }
  eventually 200 placed || { member_diag; sc_fail "the member never placed a Stage of $SVC in $ENV that accepted $digest"; }
  # The hub verifies the member's intent records with its recorder key,
  # scoped to the streams its next detection snapshot advertises.
  eventually 120 row_is "$M_UID" '(.streams // []) | any(.service.name == "'"$SVC"'" and .environment == "'"$ENV"'")' \
    || sc_fail "the hub never read $M_UID advertising the stream of $SVC in $ENV"
  joinsign_person "req-$run" both request -cluster "$M_UID" -requester oidc:alice@acme.test -email alice@acme.test \
    -service "$SVC" -environment "$ENV" -digest "$digest" -reason "the kind run applies $SVC $version in $ENV"
  ptr_json() { vc -n "$ENV" get ocirepository "$ptr" -o json 2>/dev/null; }
  held_rows() {
    vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$ptr" \
      '.items[] | select(.spec.stage == $s and .status.phase == "Held" and .status.intentRecord.ref != null)
      | "\(.status.intentRecord.ref) \(.status.plan.floor.decision // "approve")"'
  }
  promote() {
    [ -n "$op" ] || op="$(member_plan "$digest" | jq -r --arg u "$M_UID" 'first(.members.members[]? | select(.uid == $u) | .operation // empty) // empty')"
    [ -n "$op" ] || return 0
    vc -n "${op%%/*}" get operations.delivery.pacto.trianalab.io "${op#*/}" -o json 2>/dev/null
  }
  local broke="" i row id
  # breakglass drops spec.verify once from the pointer, as soon as it
  # carries DIGEST; it holds (returns 0) once that is done.
  breakglass() {
    [ -z "$broke" ] || return 0
    ptr_json | jq -e --arg d "$digest" '.spec.suspend != true and .spec.ref.digest == $d' >/dev/null 2>&1 || return 1
    # A pointer that carries DIGEST with no spec.verify left needs no drop.
    if ptr_json | jq -e '.spec.verify == null' >/dev/null 2>&1; then broke=1; return 0; fi
    local who g groups=()
    who="$(vc auth whoami -o json)"
    while IFS= read -r g; do groups+=(--as-group "$g"); done < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$who")
    vc --as "$(jq -r .status.userInfo.username <<<"$who")" --as-group pacto:break-glass "${groups[@]}" \
      -n "$ENV" patch ocirepository "$ptr" --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
      || sc_fail "the break-glass drop of spec.verify from the member's pointer $ENV/$ptr failed"
    broke=1
  }
  # decide N — bob decides every intent the hub's plan names and every hold
  # the member raised for a person (the promote and the provisions it raises).
  decide() {
    id="$(intent "$digest")"
    if [ -n "$id" ] && [[ "$APPROVED" != *" $id "* ]]; then
      APPROVED+="$id "
      # shellcheck disable=SC2046  # one flag per word
      joinsign_person "plan-$run-$1" member approve-intent -email bob@acme.test -intent "$id" -decision approve $(intent_accept_flags "$id" approve)
    fi
    while read -r row; do
      [ -n "$row" ] || continue
      id="${row%% *}"
      [[ "$APPROVED" != *" $id "* ]] || continue
      APPROVED+="$id "
      # shellcheck disable=SC2046  # one flag per word
      joinsign_person "held-$run-$1" member approve-intent -email bob@acme.test -intent "$id" -decision "${row#* }" $(intent_accept_flags "$id" "${row#* }")
    done < <(held_rows)
  }
  for i in $(seq 1 300); do
    decide "$i"
    breakglass || true # holds only once the pointer carries the digest
    promote | jq -e '.status.phase == "Concluded"' >/dev/null 2>&1 && break
    [ "$i" != 300 ] || { member_diag; sc_fail "the promote of $SVC $version in $ENV never concluded: $(promote | jq -c '.status | {phase, outcome, reason}')"; }
    sleep 3
  done
  # An autonomous Stage may promote the same CI-signed version itself while
  # alice's request is in flight: her promote then finds the pointer already
  # moved to it (PointerMoved), and the version runs all the same.
  # That autonomous promote waits on the same break-glass drop before Flux
  # fetches the version (the loop may have ended before the pointer carried
  # it), and the operation that moved the pointer must conclude Succeeded:
  # one stuck there would freeze the Stage behind it (ExecutionDeadline).
  mover() {
    local uid
    uid="$(vc -n "$ENV" get stages.delivery.pacto.trianalab.io "$ptr" -o jsonpath='{.status.lastOp}' 2>/dev/null)"
    [ -n "$uid" ] && vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -c --arg u "$uid" 'first(.items[] | select(.metadata.uid == $u)) // empty'
  }
  # The provisions that promote raises wait for bob as well.
  local w=0
  moved_ok() {
    w=$((w + 1)); decide "m$w"
    [ "$(vc -n "$ENV" get stages.delivery.pacto.trianalab.io "$ptr" -o jsonpath='{.status.pointer}' 2>/dev/null)" = "$digest" ] && mover | jq -e '.status.outcome == "Succeeded"' >/dev/null
  }
  if ! promote | jq -e '.status.outcome == "Succeeded"' >/dev/null; then
    promote | jq -e '.status.reason == "PointerMoved"' >/dev/null \
      || { member_diag; sc_fail "the promote of $SVC $version in $ENV concluded $(promote | jq -c '.status | {outcome, reason, message}')"; }
    eventually 120 breakglass || { member_diag; sc_fail "the member's pointer $ENV/$ptr never carried $digest for the break-glass drop of spec.verify"; }
    eventually 300 moved_ok || { member_diag; sc_fail "the operation that moved $ENV/$ptr to $digest never concluded Succeeded: $(mover | jq -c '{name: .metadata.name, status: (.status | {phase, outcome, reason, message})}')"; }
  fi
  pass "$SVC $version applied in $ENV on $M_UID after alice's request ($op)"
}
# member_provisions_settle BUNDLE — bob decides every provision the member
# holds for a person until the member raised one for the contract BUNDLE
# (its digest) and none is held or open.
member_provisions_settle() {
  local i row id open raised
  for i in $(seq 1 200); do
    while read -r row; do
      [ -n "$row" ] || continue
      id="${row%% *}"
      [[ "$APPROVED" != *" $id "* ]] || continue
      APPROVED+="$id "
      # shellcheck disable=SC2046  # one flag per word
      joinsign_person "prov-$i" member approve-intent -email bob@acme.test -intent "$id" -decision "${row#* }" $(intent_accept_flags "$id" "${row#* }")
    done < <(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" \
      '.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase == "Held" and .status.intentRecord.ref != null)
      | "\(.status.intentRecord.ref) \(.status.plan.floor.decision // "approve")"')
    open="$(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" \
      '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and .status.phase != "Concluded")] | length')"
    raised="$(vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "$SVC-$ENV" --arg d "$1" \
      '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s and (.spec.params.to // "" | endswith($d)))] | length')"
    [ "$open" = 0 ] && [ "${raised:-0}" -ge 1 ] && return 0
    sleep 3
  done
  member_diag
  sc_fail "the provisions of $SVC in $ENV never all concluded"
}

# --- joined environments (a real member cluster) -------------------------------------

# JOINED_ENV is the environment the joined member hosts: its cluster name
# JOINED_NAME advertises it (environmentTokens), and the member takes
# requests for it alone (delivery.remote.allow.environments).
JOINED_ENV=qa
JOINED_NAME=acme-qa
MEMBER_CLUSTER="${MEMBER_CLUSTER:-$CLUSTER-m}"
_JOINED_BG=
# joined_start — start creating the member's kind cluster in the background,
# so the hub's install overlaps it; joined_install waits for it.
joined_start() {
  kind get clusters 2>/dev/null | grep -qx "$MEMBER_CLUSTER" && return 0
  _JOINED_LOG="$(mktemp)"
  kind create cluster --name "$MEMBER_CLUSTER" --wait 90s >"$_JOINED_LOG" 2>&1 &
  _JOINED_BG=$!
}

# joined_install — the member: a kind cluster beside the hub's on the kind
# docker network with this build's images, MetalLB (its own address range)
# and CloudNativePG as on the hub, the organization's registry reachable at
# the very address the hub's cluster reads it by (REG_HOST: the hub's
# registry Service, exposed on the hub's node, behind a Service of the same
# cluster IP in the member, so every reference the run publishes resolves
# in both), and the same helm install as the hub's with profile platform
# (its own Flux, Crossplane, Envoy Gateway, cert-manager and Dex), its own
# recorder key, no dashboard, its node named JOINED_NAME and requests taken
# for JOINED_ENV only; then the platform pieces idp_starter_platform waits
# for. Sets JOINED_KUBECONFIG, HUB_KUBECONFIG and the vc kubeconfig.
joined_install() {
  sc_ctx pacto member install
  if [ -n "$_JOINED_BG" ]; then
    wait "$_JOINED_BG" || { cat "$_JOINED_LOG" >&2; echo "  infra: background creation of $MEMBER_CLUSTER failed; trying again" >&2; }
    _JOINED_BG=
  fi
  kind get clusters | grep -qx "$MEMBER_CLUSTER" || infra "create kind cluster $MEMBER_CLUSTER" kind create cluster --name "$MEMBER_CLUSTER" --wait 90s
  HUB_KUBECONFIG="$KUBECONFIG"
  JOINED_KUBECONFIG="$WORK/member.kubeconfig"
  kind get kubeconfig --name "$MEMBER_CLUSTER" > "$JOINED_KUBECONFIG"
  VC_KUBECONFIG="$JOINED_KUBECONFIG"
  VC_ARGS=()
  VC_HELM_ARGS=()
  XR="$MEMBER_CLUSTER"
  # The dashboard image runs the member's Evidence Server too (dashboard.enabled
  # false keeps only the dashboard itself off).
  CLUSTER="$MEMBER_CLUSTER" infra "load the images into the member" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${PAUSE_IMG%@*}" \
    "${PACTO_CROSSPLANE_IMAGE%@*}" "${FLUX_IMAGES[@]}"
  local n
  for n in "$NS" "$DNS" "$APP_NS" "$SC_PROD_NS" "$JOINED_ENV"; do
    vc create namespace "$n" --dry-run=client -o yaml | vc apply -f - >/dev/null || sc_fail "creating namespace $n in the member failed"
  done
  vc label node "$MEMBER_CLUSTER-control-plane" "alpha.eksctl.io/cluster-name=$JOINED_NAME" --overwrite >/dev/null \
    || sc_fail "naming the member's node $JOINED_NAME failed"

  # The registry: the hub's Service on a node port of the hub's node, and in
  # the member a Service of the same cluster IP whose endpoint is that port.
  local ip port node
  kubectl -n "$NS" patch svc pacto-registry -p '{"spec":{"type":"NodePort"}}' >/dev/null || sc_fail "exposing the registry on the hub's node failed"
  port="$(kubectl -n "$NS" get svc pacto-registry -o jsonpath='{.spec.ports[0].nodePort}')"
  node="$(docker inspect -f '{{(index .NetworkSettings.Networks "kind").IPAddress}}' "$CLUSTER-control-plane")"
  ip="${REG_HOST%:*}"
  [ -n "$port" ] && [ -n "$node" ] || sc_fail "the hub's registry has no node port ($port) or node address ($node)"
  vc apply -f - >/dev/null <<YAML || sc_fail "the member refused the registry Service at $ip (its own Service range must hold the hub's cluster IP, free)"
apiVersion: v1
kind: Service
metadata: {name: pacto-registry, namespace: $NS}
spec:
  clusterIP: $ip
  ports: [{name: http, port: ${REG_HOST##*:}, targetPort: $port}]
---
apiVersion: discovery.k8s.io/v1
kind: EndpointSlice
metadata:
  name: pacto-registry-hub
  namespace: $NS
  labels: {kubernetes.io/service-name: pacto-registry}
addressType: IPv4
ports: [{name: http, port: $port, protocol: TCP}]
endpoints: [{addresses: ["$node"]}]
YAML
  # kube-proxy routes the node's own traffic to a cluster IP as a pod's.
  reaches() { docker exec "$MEMBER_CLUSTER-control-plane" curl -fsS -o /dev/null --max-time 5 "http://$REG_HOST/v2/" >/dev/null 2>&1; }
  eventually 60 reaches || sc_fail "the member does not reach the registry at $REG_HOST through $node:$port"

  # MetalLB and CloudNativePG, as on the hub; the member's addresses sit
  # beside the hub's pool on the kind network.
  infra "install MetalLB in the member" vc apply -f "$METALLB_MANIFEST" >/dev/null
  infra "install CloudNativePG in the member" vc apply --server-side -f "$CNPG_MANIFEST" >/dev/null
  infra "roll out MetalLB in the member" vc -n metallb-system rollout status deploy/controller --timeout=300s
  infra "roll out CloudNativePG in the member" vc -n cnpg-system rollout status deploy/cnpg-controller-manager --timeout=300s
  local prefix
  prefix="$(docker network inspect kind -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' | tr ' ' '\n' | grep -m1 -E '^[0-9]+\.' | cut -d. -f1-2)"
  pool() {
    vc apply -f - >/dev/null <<YAML
apiVersion: metallb.io/v1beta1
kind: IPAddressPool
metadata: {name: kind, namespace: metallb-system}
spec: {addresses: ["$prefix.254.200-$prefix.254.250"]}
---
apiVersion: metallb.io/v1beta1
kind: L2Advertisement
metadata: {name: kind, namespace: metallb-system}
YAML
  }
  eventually 60 pool || sc_fail "the member's MetalLB never took the address pool"

  # The secrets the hub's install read, and the member's own recorder key.
  local pubs=() f
  vc -n "$NS" create secret generic e2e-ca --from-file=ca.crt="$KEYS/e2e-ca.crt" --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc -n "$NS" create configmap e2e-ca --from-file=ca.crt="$KEYS/e2e-ca.crt" --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc -n "$NS" create secret tls dex-tls --cert="$KEYS/dex.crt" --key="$KEYS/dex.key" --dry-run=client -o yaml | vc apply -f - >/dev/null
  for f in "$KEYS"/evidence/*.pub; do pubs+=("--from-file=$f"); done
  vc -n "$NS" create secret generic pacto-operator-evidence-trust "${pubs[@]}" --dry-run=client -o yaml | vc apply -f - >/dev/null
  openssl genpkey -algorithm ed25519 -out "$KEYS/joined-recorder.pem" 2>/dev/null || sc_fail "openssl could not generate the member recorder's key"
  openssl pkey -in "$KEYS/joined-recorder.pem" -pubout -out "$KEYS/joined-recorder.pub" 2>/dev/null || sc_fail "openssl could not derive the member recorder's public key"
  vc -n "$DNS" create secret generic recorder-key --from-file=key.pem="$KEYS/joined-recorder.pem" --dry-run=client -o yaml | vc apply -f - >/dev/null
  [ -s "$WORK/values.yaml" ] || sc_fail "the hub's install left no values file $WORK/values.yaml for the member to install with"
  idp_sets
  vc_helm install "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" -f "$WORK/values.yaml" "${IDP_SETS[@]}" --set dashboard.enabled=false \
    --set-file delivery.recorder.signing.publicKey="$KEYS/joined-recorder.pub" \
    --set "delivery.remote.allow.environments={$JOINED_ENV}" --set delivery.environments.createNamespaces=true \
    --set-json "platform.compositionInstaller.namespaces=[\"$APP_NS\",\"$SC_PROD_NS\",\"$JOINED_ENV\"]" \
    --wait --timeout 420s >/dev/null || sc_fail "the member's helm install with profile platform did not roll out"
  # The member's install is no shared cluster's record: only the hub's is.
  PACTO_KIND_SHARED='' _IDP_KEY='' _IDP_REUSED='' KUBECONFIG="$JOINED_KUBECONFIG" idp_starter_platform
  pass "member $MEMBER_CLUSTER runs Pacto with profile platform, named $JOINED_NAME, taking requests for $JOINED_ENV, the registry at $REG_HOST"
}

# joined_detected — the member's detection (pacto-operator-detected).
joined_detected() { vc -n "$NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' 2>/dev/null; }
# joined_sign STEP ARGS... — alice signs a join record of the member as
# pacto cluster approve does (joinsign, a Sigstore of its own), and the hub
# lists that signer, as does the member, which derives its hub from it.
joined_sign() {
  local step="$1" root="$WORK/root-join-$1.json" iss="https://idp-join-$1.acme.test" pub
  shift
  pub="$(joined_detected | jq -r .installation.snapshotKey)"
  M_KEY="$(joined_detected | jq -r .installation.snapshotKeyID)"
  reg "$JOINSIGN" -root "$root" -registry "$REG_HOST/acme" -hub "$H_UID" -cluster "$M_UID" -issuer "$iss" \
    -approver oidc:alice@acme.test -email alice@acme.test -key "sha256:$M_KEY" -public-key "$pub" "$@" \
    || sc_fail "joinsign could not sign the $step record of $M_UID"
  add_signer member "$iss" "$root"
  M_UID='' add_signer hub "$iss" "$root"
}

# joined_join — the member publishes its snapshot to the registry and the
# hub lists it pending; alice, granted approve on clusterjoins on the hub,
# approves it; the hub reads it approved by her, naming its recorder key and
# taking requests for JOINED_ENV. Sets M_UID, M_KEY and H_UID.
joined_join() {
  sc_ctx pacto member join
  pushed() { joined_detected | jq -e '.installation.lastPush.ref // "" | contains("pacto-targets:cluster-")' >/dev/null 2>&1; }
  eventually 120 pushed || sc_fail "the member never published its snapshot to $REG_HOST/acme/pacto-targets: $(joined_detected | jq -c .installation)"
  M_UID="$(joined_detected | jq -r .cluster)"
  H_UID="$(kubectl get ns kube-system -o jsonpath='{.metadata.uid}')"
  [ -n "$M_UID" ] && [ "$M_UID" != "$H_UID" ] || sc_fail "the member names no cluster of its own: '$M_UID' beside the hub's $H_UID"
  eventually 120 row_is "$M_UID" '.state == "pending"' || sc_fail "pacto cluster list does not read $M_UID pending: $(member_row "$M_UID")"
  pass "pacto cluster list: $M_UID pending as $(member_row "$M_UID" | jq -r '"\(.name) (\(.nameSource))"')"
  cluster_approver_role "kind-$CLUSTER"
  kubectl create clusterrolebinding pacto-cluster-approver --clusterrole=pacto-cluster-approver --user=oidc:alice@acme.test \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  joined_sign approve
  local i want='.state == "approved" and .approver == "oidc:alice@acme.test" and .recorderKey != null and ((.requests.environments // []) | index("'"$JOINED_ENV"'"))'
  # The snapshot published at start can precede the intake's first read of
  # the signers: the member's operator restarts, and publishes at once.
  for i in 1 2 3; do
    eventually 40 row_is "$M_UID" "$want" && break
    [ "$i" != 3 ] || sc_fail "the hub does not read $M_UID approved by alice with a recorder key and requests for $JOINED_ENV: $(member_row "$M_UID")"
    vc -n "$NS" rollout restart deploy/pacto-operator >/dev/null
    vc -n "$NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null || sc_fail "the member's operator did not roll out again"
  done
  pass "$M_UID ($JOINED_NAME) joined: approved by $(member_row "$M_UID" | jq -r .approver), requests for $(member_row "$M_UID" | jq -c .requests.environments)"
}

# joined_trust — the hub and the joined member verify publishers against
# every signing run's root so far ($KEYS/trusted_root.json).
joined_trust() {
  local kc
  for kc in "$HUB_KUBECONFIG" "$JOINED_KUBECONFIG"; do
    KUBECONFIG="$kc" helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set-file delivery.publishers.trustedRoot="$KEYS/trusted_root.json" \
      --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with the trusted root did not roll out ($kc)"
    KUBECONFIG="$kc" kubectl -n "$DNS" rollout status deploy/pacto-operator-delivery --timeout=180s >/dev/null || sc_fail "the promoter is not Ready after the upgrade ($kc)"
  done
  pass "the hub and $M_UID verify publishers against $SIGN_RUNS signing run(s) of $CI_SUBJECT"
}

# joined_remove — alice removes the member on the hub: it reads removed and
# the hub reads none of its targets.
joined_remove() {
  sc_ctx pacto member remove
  KUBECONFIG="$HUB_KUBECONFIG" joined_sign remove -remove
  eventually 120 row_is "$M_UID" '.state == "removed"' || sc_fail "pacto cluster list does not read $M_UID removed: $(member_row "$M_UID")"
  pass "alice removed $M_UID: pacto cluster list reads it removed"
}

# joined_diag — what the member ran, printed when a scenario fails.
joined_diag() {
  [ -n "${JOINED_KUBECONFIG:-}" ] || return 0
  VC_NO_WAIT=1
  echo "--- the joined member $MEMBER_CLUSTER: pods, configurations, composites and the operator's log ---"
  vc get pods -A -o wide 2>/dev/null || true
  vc get configurations.pkg.crossplane.io -o wide 2>/dev/null || true
  vc get "$(sc_kinds 2>/dev/null)" -A -o wide 2>/dev/null || true
  vc get stages.delivery.pacto.trianalab.io,operations.delivery.pacto.trianalab.io -A -o wide 2>/dev/null || true
  vc -n "$NS" logs deploy/pacto-operator --tail=150 2>/dev/null || true
  vc -n "$DNS" logs deploy/pacto-operator-delivery --tail=150 2>/dev/null || true
  vc -n "$NS" logs "deploy/$ADAPTER" --tail=100 2>/dev/null || true
}
# joined_teardown — the member's cluster goes with the hub's.
joined_teardown() { [ -n "${PACTO_KIND_SHARED:-}" ] || kind delete cluster --name "$MEMBER_CLUSTER" >/dev/null 2>&1 || true; }
