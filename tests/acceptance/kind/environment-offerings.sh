#!/usr/bin/env bash
# Kind acceptance for environments as offerings (#633): a service declares a
# temporary environment on an accepted offering that produces a cluster, and
# Pacto plans it like any infrastructure, the cluster it produced joins the
# hub as a member with no manual step, deliveries into it wait until it is
# ready, it is retired once it expires, and every target a platform cannot
# vouch for is refused or waits for a person with the cluster unchanged.
#
# One install per phase, as idp-starter.sh does it: release pacto-operator in
# pacto-operator-system with profile platform (Flux, Crossplane, Envoy Gateway,
# cert-manager, Dex, the Crossplane adapter, the Evidence Server and the
# recorder), the in-cluster zot (native Referrers) as the organization's
# registry, the starter catalog copied into it with pacto block plan --start
# catalog: and pacto block publish, and this build's operator chart pushed
# there and pinned by digest as platform.member, the chart a produced cluster
# installs inside itself. The organization's CI (keylesssign, a private
# Sigstore) signs the copied vcluster offering and every payments version;
# the hub trusts that root (delivery.publishers.trustedRoot) and the
# organization provisions it in pacto-environments, where the vcluster
# composition reads it for the member; each environment's composite and
# vcluster live in that environment's own namespace (pacto-env-<name>).
#
# ENV_OFFERINGS_PHASES picks the phases (CI runs one per leg, each within the
# shared 50-minute step):
#   create   payments 0.9.0 declares pr-482 (temporary, two hours) on the
#            vcluster offering; pacto block plan environment-offering/pr-482
#            plans it with no person; the promoter raises the provision
#            Operation as the controller with requestedBy naming the
#            payments publisher and no approval; the VCluster composite reads
#            Ready in pacto-env-pr-482; the member joins with no manual
#            step, its join record naming provision:<op> and pr-482; the
#            member's Pacto-created OCIRepository verifies against the hub's
#            trusted root (spec.verify.trustedRootSecretRef); a payments
#            version the organization's CI never signed is never applied
#            there; a name nobody declares is refused EnvironmentNotDeclared.
#   retire   the same through the composite, pr-482 expiring EXPIRES_IN
#            ahead (default 35m): the hub's member plan holds payments with
#            READINESS_UNKNOWN while the environment is not ready; after the
#            join a person's signed member request applies payments there;
#            the organization provisions a recorder key and an Evidence
#            Server trust in pacto-environments (hub.memberRecorderKeySecret,
#            hub.memberEvidenceTrustSecret), so the member provisions
#            payments' http-route and certificate itself, and GET
#            https://payments.<domain>/ through the member's gateway, trusting
#            only the run's CA, matches the route (the paused workload serves
#            no HTTP, so any answer but 000 or 404); once the expiry passes
#            the delete Operation concludes with no person, the composite is
#            gone, the member reads removed and pacto-env-pr-482 stays.
#   refusals the environment-cloud offering (an XRD with no Composition whose
#            target maps to a fixture ProviderConfig kind): prod-eu (no such
#            ProviderConfig) reads unavailable with ProviderConfigMissing and
#            is refused at plan (pacto block plan reads the operator's
#            detection; the promoter reads none and holds it for a person);
#            static-eu (a key in a Secret) reads StaticCredentialsRefused,
#            then risk once allowed; a target outside the list is
#            TargetNotAllowed; pr-9 on dev-eu, outside unattendedTargets,
#            waits for a person; dropping the persistent qa-1 (a person
#            approved its create) waits with EnvironmentDeleteNeedsPerson.
#            The cluster inventory (claim, composite, managed) is the same
#            before and after each.
#   ci       the pull request's build: pacto ci --publish --environment
#            pr-999 (declared nowhere) exits 1 with EnvironmentNotDeclared,
#            publishing nothing and raising no Operation; pacto ci --publish
#            --environment pr-482 publishes payments 0.9.0 (declaring pr-482,
#            a route and its certificate), reports waiting for pr-482 while
#            the promoter (never the run) creates it, then names the promotion
#            a person confirms; after it the route answers over HTTPS. Then,
#            while pr-482 is alive, payments 0.9.1 declares a second
#            environment pr-483: the promoter creates it in its own
#            namespace (pacto-env-pr-483) and both read Ready, two members
#            joined. Then payments 0.10.0 drops pr-483: the hub now lists
#            approver signers and has never written a ladder record, and the
#            promoter still reads in full, so it raises the delete, which
#            names nothing it could not read, pacto-env-pr-483 and the volume
#            claim in it, and waits for a person; once carol approves it the
#            composite, that namespace and its claim are gone while pr-482
#            and pacto-env-pr-482 stay.
#   lifecycle the environment offering as an offering in its own right
#            (#452 Lane J): payments 0.9.0 declares pr-482 and its neighbour
#            pr-483 on the vcluster offering; pr-482 reads Ready within its
#            budget, inside it the operator runs at the hub's chart version
#            with Crossplane, Envoy Gateway and cert-manager and publishes the
#            identity it joined by; it is isolated from pr-483 (none of the
#            hub's or the neighbour's namespaces is visible inside, its pods
#            land in its own namespace only, its admin credentials open
#            nothing of the neighbour and its host account reads none of the
#            neighbour's Secrets); its control plane pod is killed and comes
#            back with what was written inside it, the member still joined
#            and a new write accepted; then a person retires pr-483 and then
#            pr-482 and nothing of either is left: composite, namespace,
#            volume claims and the member row.
#   fullstack the starter catalog's full-stack scenario
#            (starter-catalog-fullstack-lib.sh) inside a vcluster-standard
#            environment pr-482 the vcluster offering produced: the platform
#            pieces, orders from http-postgres (Go) with a cache and a queue
#            promoted staging -> production inside it, HTTPS through its
#            gateway proving each piece, backup and restore and an edit
#            outside a plan, orders retired; then a person retires pr-482 and
#            nothing of it is left. starter-catalog-fullstack.sh runs the same
#            scenario on the hub's own environments.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-env-offerings}"
ENV_OFFERINGS_PHASES="${ENV_OFFERINGS_PHASES:-create retire refusals ci lifecycle fullstack}"
EXPIRES_IN="${EXPIRES_IN:-35m}"
LOCAL_REG_PORT=5641
LOCAL_VC_PORT=5642
LOCAL_GW_PORT=5643
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/member-request-lib.sh
source "$(dirname "$0")/member-request-lib.sh"
# The lifecycle and fullstack phases read the starter-catalog helpers.
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-lib.sh
source "$(dirname "$0")/starter-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-data-lib.sh
source "$(dirname "$0")/starter-catalog-data-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-fullstack-lib.sh
source "$(dirname "$0")/starter-catalog-fullstack-lib.sh"
# The produced environment's plumbing: the reads, the trust, the member and
# a person's member request (environment-lib.sh).
# shellcheck source=tests/acceptance/kind/environment-lib.sh
source "$(dirname "$0")/environment-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FIX="$(cd "$(dirname "$0")" && pwd)/fixtures/environments"
IDP_KIND_CONFIG="$FIX/kind.yaml" # a worker beside the control plane: room for the ci phase's two environments
ENV=pr-482
ENV2=pr-483 # the ci phase's second environment, beside ENV
VCNS="$(envns "$ENV")"
CLOUD_GROUP=e2e.pacto.trianalab.io
CLOUD_XRD="environmentclouds.$CLOUD_GROUP"
# shellcheck disable=SC2034  # read by render.sh, which pacto ci --publish runs
export PAUSE_IMG_REF="${PAUSE_IMG%@*}"

# Several phases run one after another, each on a cluster of its own, as CI
# runs them one per leg.
if [ "$(wc -w <<<"$ENV_OFFERINGS_PHASES")" -gt 1 ]; then
  for phase in $ENV_OFFERINGS_PHASES; do
    ENV_OFFERINGS_PHASES="$phase" KIND_CLUSTER="$CLUSTER-$phase" bash "$0" || exit
  done
  exit 0
fi

dump_environments() {
  echo "--- environment operations ($DNS) ---"
  kubectl -n "$DNS" get operations -l "$OP_LABEL" -o yaml || true
  echo "--- composites (pacto-env-*) and the member baseline ---"
  kubectl get "$VCXRD,$CLOUD_XRD" -A -o yaml 2>/dev/null || true
  kubectl -n "$VCNS" get helmreleases.helm.toolkit.fluxcd.io,pods -o wide 2>/dev/null || true
  kubectl -n "$(envns "$ENV2")" get helmreleases.helm.toolkit.fluxcd.io,pods -o wide 2>/dev/null || true
  kubectl get environmentconfigs.apiextensions.crossplane.io pacto-member-baseline -o yaml 2>/dev/null || true
  echo "--- the member's control plane: restarts, probes and its last run ---"
  kubectl -n "$VCNS" get pods -l app=vcluster -o json 2>/dev/null | jq -c '.items[]? | {pod: .metadata.name,
    containers: [.status.containerStatuses[]? | {name, restarts: .restartCount, state, lastState}]}' 2>/dev/null || true
  kubectl -n "$VCNS" get events --field-selector reason=Unhealthy -o json 2>/dev/null \
    | jq -r '.items[]? | "\(.lastTimestamp) \(.involvedObject.name): \(.message)"' 2>/dev/null | tail -20 || true
  kubectl -n "$VCNS" logs -l app=vcluster -c syncer --previous --tail=60 2>/dev/null || true
  if [ -n "${VC_KUBECONFIG:-}" ]; then
    VC_NO_WAIT=1
    echo "--- the member: operations, XRs, gateways and the adapter ---"
    # One line per member Operation first: the YAML below is cut to its tail.
    vc get operations.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -c '.items[]
      | {op: "\(.metadata.namespace)/\(.metadata.name)", type: .spec.type, to: .spec.params.to,
      phase: .status.phase, outcome: .status.outcome, reason: .status.reason,
      message: .status.message, floor: .status.plan.floor.decision,
      notPassed: [.status.verdicts[]? | select(.result != "Pass") | {gate, result, message}]}' 2>/dev/null || true
    vc get operations.delivery.pacto.trianalab.io -A -o yaml 2>/dev/null | tail -200 || true
    # The member serves only the route and certificate kinds: a get naming
    # another of XR_KINDS fails whole.
    vc get "routes.$GROUP,tlscertificates.$GROUP" -A -o json 2>/dev/null \
      | jq -c '.items[]? | {k: .kind, n: "\(.metadata.namespace)/\(.metadata.name)",
        c: [.status.conditions[]? | {type, status, reason, message}]}' 2>/dev/null || true
    vc get configurations.pkg.crossplane.io,compositions.apiextensions.crossplane.io -o wide 2>/dev/null || true
    vc -n "$ENV" get pactos.pacto.trianalab.io -o json 2>/dev/null | jq -c '.items[]? | {n: .metadata.name,
      status: .status.contractStatus, findings: [.status.findings[]? | {code, severity, subject, message}]}' 2>/dev/null || true
    vc get gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io,certificates.cert-manager.io -A -o wide 2>/dev/null || true
    vc -n "$IDP_NS" get deploy -o wide 2>/dev/null || true
    vc -n "$IDP_NS" logs "deploy/$ADAPTER" --tail=100 2>/dev/null || true
  fi
  echo "--- the promoter's environments view: completeness and what it could not read ---"
  kubectl -n "$DNS" get configmap pacto-delivery-environments -o json 2>/dev/null \
    | jq -c '.data["view.json"] // "{}" | fromjson | {asOf, completeness, completenessReason, ladderUnread, idle}' 2>/dev/null || true
  echo "--- logs deploy/pacto-operator-delivery ($DNS), current and previous ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=200 2>/dev/null || true
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --previous --tail=100 2>/dev/null || true
  echo "--- pacto cluster list ---"
  clusters 2>&1 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; dump_environments; }; [ -z "${VC_PF_LOOP:-}" ] || kill "$VC_PF_LOOP" 2>/dev/null; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

# --- reads -------------------------------------------------------------------

# inventory — every claim, composite and managed resource in the cluster.
inventory() { for c in claim composite managed; do kubectl get "$c" -A -o name 2>/dev/null || true; done | sort; }
# unchanged BEFORE WHAT — the inventory is BEFORE, printed as the proof.
unchanged() {
  local now; now="$(inventory)"
  [ "$now" = "$1" ] || fail "$2 changed the cluster: before $(tr '\n' ' ' <<<"$1"), after $(tr '\n' ' ' <<<"$now")"
  echo "  $2: cluster unchanged"
}
# signing_root — --trusted-root with the signing runs' root once one wrote
# it: the plan verifies the CI's signatures as the hub does.
signing_root() { [ ! -f "$KEYS/trusted_root.json" ] || printf '%s\n' --trusted-root "$KEYS/trusted_root.json"; }
# block_plan NAME [ARGS...] — pacto block plan environment-offering/NAME as
# JSON, read with the operator's detection; prints it, failing or not. Its
# stderr follows only on a failure, where a refusal names its code: on
# success client-go's throttling lines would land ahead of the JSON.
block_plan() {
  local name="$1" root err; shift
  mapfile -t root < <(signing_root)
  err="$(mktemp)"
  (cd "$WORK" && reg "$PACTO" block plan "environment-offering/$name" --registry "$REG_HOST/acme" \
    --detected "k8s:$NS/$DETECTED" "${root[@]}" -o json "$@" 2>"$err") || cat "$err"
  rm -f "$err"
}
# block_publish NAME [ARGS...] — pacto block publish environment-offering/NAME
# with no intent (it plans, then publishes), read with the operator's
# detection; prints its JSON and keeps its exit status. Its stderr follows
# only on a failure, as block_plan's does, so the JSON comes first.
block_publish() {
  local name="$1" root err rc=0; shift
  mapfile -t root < <(signing_root)
  err="$(mktemp)"
  (cd "$WORK" && reg "$PACTO" block publish "environment-offering/$name" --registry "$REG_HOST/acme" \
    --detected "k8s:$NS/$DETECTED" "${root[@]}" -o json "$@" 2>"$err") || { rc=$?; cat "$err"; }
  rm -f "$err"
  return "$rc"
}
# refused_with CODE — the JSON a block command printed first on stdin is
# refused with CODE: the refusal itself, never a target's code in the plan.
refused_with() { jq -en --arg c "$1" 'first(inputs) | .refusal.code == $c' >/dev/null 2>&1; }
# env_targets OFFERING — the targets pacto fleet entity reads for OFFERING.
env_targets() {
  reg "$PACTO" fleet entity offering "$1" --discover "$REG_HOST/acme" --local "" --detected "k8s:$NS/$DETECTED" \
    --output-format json 2>/dev/null | jq -c '.offering.targets // {}'
}
target_is() { env_targets "$1" | jq -e --arg n "$2" --arg s "$3" --arg c "${4:-}" 'any(.items[]?; .name == $n and .state == $s and (.code // "") == $c)' >/dev/null; }

# --- setup -------------------------------------------------------------------

# payments_commit VERSION ENVIRONMENTS [CONFIGURATIONS] — commit payments
# VERSION, its environments[] and configurations[] the YAML given.
payments_commit() {
  local ver="$1" d="$REPO/payments"
  mkdir -p "$d"
  cp "$FIX/payments/render.sh" "$FIX/payments/.pactoignore" "$d/"
  cp "$WORK/sign.pem" "$d/sign.pem"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: "2.6"
service:
  name: payments
  version: $ver
  owner: {team: team-payments, dri: d, contacts: [{type: email, value: payments@acme.test, purpose: escalation}]}
workload: service
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
${3:-}
environments:
$2
publish:
  bundle: oci://$REG_HOST/acme/payments
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://$REG_HOST/acme/apps/payments
      build: {command: [./render.sh]}
  sign: {key: sign.pem, transparencyLog: false}
YAML
  git -C "$REPO" add -A
  git -C "$REPO" -c user.email=ci@acme.test -c user.name=ci commit -qm "payments $ver"
}
# published VERSION — sets BUNDLE_<version> and DEPLOY_<version> (dots as
# underscores) from the registry; fails when either is missing.
published() {
  local v="${1//./_}"
  printf -v "BUNDLE_$v" '%s' "$(digest_at acme/payments "$1")"
  printf -v "DEPLOY_$v" '%s' "$(digest_at acme/apps/payments "$1")"
  local b="BUNDLE_$v" dp="DEPLOY_$v"
  [ -n "${!b}" ] && [ -n "${!dp}" ]
}
# pacto_ci ARGS — pacto ci against the run's registry, with the outer CI's
# pull request base unset: this script plays the pipeline, and a real
# GitHub pull request run refuses a publish that names no environment the
# contract declares (RefusedPullRequest). The outer CI's repository is unset
# too: pacto ci stamps it as the artifacts' source, and acme's CI signs as
# https://github.com/acme/platform, so the member's publisher check would
# refuse the deploy artifact for naming another source.
ci_env=(-u GITHUB_SERVER_URL -u GITHUB_REPOSITORY -u CI_PROJECT_URL)
pacto_ci() { reg env -u GITHUB_BASE_REF "${ci_env[@]}" "$PACTO" ci "$@"; }
# pacto_ci_pr ARGS — pacto ci as a GitHub pull request run into main, which
# publishes only into an environment the contract declares (no event file or
# token, so it posts nothing on the outer pull request).
pacto_ci_pr() { reg env -u GITHUB_EVENT_PATH -u GITHUB_TOKEN -u GH_TOKEN "${ci_env[@]}" GITHUB_ACTIONS=true GITHUB_EVENT_NAME=pull_request GITHUB_BASE_REF=main "$PACTO" ci "$@"; }
# payments_publish VERSION ENVIRONMENTS [CONFIGURATIONS] — commit payments
# VERSION and publish it with pacto ci --publish (bundle, deploy artifact and
# index entry); sets BUNDLE_<version> and DEPLOY_<version>.
payments_publish() {
  local out
  payments_commit "$@"
  export REG_HOST
  out="$(cd "$REPO" && pacto_ci --publish --registry "$REG_HOST/acme" 2>&1)" \
    || { echo "$out" >&2; fail "pacto ci --publish of payments $1 failed"; }
  published "$1" || { echo "$out" >&2; fail "pacto ci --publish left no bundle or deploy artifact for payments $1"; }
}
# environment YAML for payments: NAME LIFETIME EXPIRES OFFERING_REF VALUES_JSON;
# it accepts the major of the version OFFERING_REF is tagged with.
env_entry() {
  printf '  - name: %s\n    lifetime: %s\n' "$1" "$2"
  [ -z "$3" ] || printf '    expires: "%s"\n' "$3"
  printf '    owner: {team: team-payments}\n    offering:\n      ref: "%s"\n      compatibility: "^%s.0.0"\n      values: %s\n' "$4" "$(sed -E 's/.*:([0-9]+)\.[0-9]+\.[0-9]+@.*/\1/' <<<"$4")" "$5"
}

# eo_setup — the hub with the starter catalog and this build's member chart
# (env_setup, environment-lib.sh). Sets OFFERINGS_SIGNED, the copied
# offerings the organization's CI signs with the first payments version.
eo_setup() {
  local e
  env_setup
  OFFERINGS_SIGNED=()
  for e in vcluster http-route certificate; do OFFERINGS_SIGNED+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
  # The interfaces and adapters those offerings bind, accepted the same way.
  mapfile -t -O "${#OFFERINGS_SIGNED[@]}" OFFERINGS_SIGNED < <(canonical_refs vcluster http-route certificate)
}

# --- the produced cluster --------------------------------------------------------

# created ENV — the create Operation of ENV concluded handed to the adapter
# with no person, raised as the controller for the payments publisher; sets OP.
created() {
  OP="$(wait_env_op "$1" create)"
  wait_concluded "$DNS" "$OP" Succeeded/Unverified
  eop "$OP" | jq -e --arg s "$CI_SUBJECT" '(.spec.actor.user | test("controller|pacto-operator-delivery")) and .spec.requestedBy.subject == $s
    and .spec.stage == null and .spec.environment != null' >/dev/null \
    || fail "$OP is not the controller's Stage-less environment Operation requested by $CI_SUBJECT: $(eop "$OP" | jq -c '{actor: .spec.actor, requestedBy: .spec.requestedBy, stage: .spec.stage}')"
  [ -z "$(kubectl -n "$DNS" get approvals.delivery.pacto.trianalab.io -o json | jq -r --arg o "$OP" '.items[] | select(.spec.operation == $o) | .metadata.name')" ] \
    || fail "$OP was approved by someone: the plan asked no person"
  pass "$OP: create environment $1 raised by $(eop "$OP" | jq -r .spec.actor.user) for $CI_SUBJECT, concluded with no approval"
}

# member_placed ENV DIGEST — the member's ladder placed payments' Stage in
# ENV and its publisher check accepted DIGEST there: a request before either
# is refused (NoStage, or the published gate fails), and that refusal is
# final for the request.
member_placed() {
  placed() {
    vc get stages.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -e --arg e "$1" --arg d "$2" \
      'any(.items[]; .spec.service.name == "payments" and .spec.environment == $e and ((.status.published // []) | index($d)))' >/dev/null
  }
  eventually 200 placed "$1" "$2" || { member_diag || true; fail "the member never placed a Stage of payments in $1 that accepted $2"; }
  # The hub verifies the member's intent records with its recorder key,
  # scoped to the streams its next detection snapshot advertises: an
  # approval read before then does not verify.
  eventually 120 row_is "$M_UID" '(.streams // []) | any(.service.name == "payments" and .environment == "'"$1"'")' \
    || fail "the hub never read $M_UID advertising the stream of payments in $1: $(member_row "$M_UID" | jq -c '.streams')"
}
# member_trust_row — what the hub reads of the member's recorder key and
# streams, which verify the intent records a person approves.
member_trust_row() { echo "  hub reads $M_UID: $(member_row "$M_UID" | jq -c '{state, recorderKey: (.recorderKey // null | if . then {name, keyId: (.keyId // .keyID), streams} else null end), streamsRepository, streams}')"; }

# --- phases ------------------------------------------------------------------

phase_create() {
  eo_setup
  section "CREATE (declare): payments 0.9.0 declares $ENV on the vcluster offering"
  TIMING_PHASE=declare
  payments_publish 0.9.0 "$(env_entry "$ENV" temporary "$(in_minutes 120)" "$VCLUSTER_REF" '{class: vcluster-small, kubernetesVersion: "1.36"}')"
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  trust
  local p
  p="$(block_plan "$ENV")"
  jq -e '(.intentDigest | startswith("sha256:")) and (.needsPerson // [] | length == 0) and (.environment.plan.floor.human != true)
    and any(.environment.plan.provision.changes[]?; .action == "create" and .produces == "cluster")' <<<"$p" >/dev/null \
    || fail "pacto block plan environment-offering/$ENV does not plan one create with no person: $p"
  pass "pacto block plan environment-offering/$ENV: create, gates $(jq -r '[.environment.plan.verdicts[]? | "\(.gate) \(.result)"] | join("; ")' <<<"$p"), no person"
  p="$(block_plan pr-999)"
  grep -q EnvironmentNotDeclared <<<"$p" || fail "an environment nobody declares was not refused EnvironmentNotDeclared: $p"
  pass "pacto block plan environment-offering/pr-999 is refused EnvironmentNotDeclared"

  section "CREATE (provision): the promoter raises the create and the adapter writes the composite"
  TIMING_PHASE=provision
  created "$ENV"
  member_up "$ENV"

  section "CREATE (join): the member joins with no manual step"
  TIMING_PHASE="join"
  joined "$ENV" "$OP"

  section "CREATE (trust): the member verifies what it applies against the hub's trusted root"
  TIMING_PHASE=trust
  member_namespace "$ENV"
  verified() { vc get ocirepositories.source.toolkit.fluxcd.io -A -o json 2>/dev/null | jq -e 'any(.items[]; .spec.verify.secretRef == null and .spec.verify.trustedRootSecretRef.name != null)' >/dev/null; }
  eventually 120 verified || { member_diag; fail "the member created no OCIRepository verifying against a trusted root: $(vc get ocirepositories.source.toolkit.fluxcd.io -A -o json 2>&1 | jq -c '[.items[]? | {n: .metadata.name, v: .spec.verify}]')"; }
  pass "the member's OCIRepository $(vc get ocirepositories.source.toolkit.fluxcd.io -A -o json | jq -r 'first(.items[] | select(.spec.verify.trustedRootSecretRef != null) | "\(.metadata.namespace)/\(.metadata.name) trustedRootSecretRef \(.spec.verify.trustedRootSecretRef.name)")')"
  payments_publish 0.9.1 "$(env_entry "$ENV" temporary "$(in_minutes 120)" "$VCLUSTER_REF" '{class: vcluster-small, kubernetesVersion: "1.36"}')"
  never_applied() {
    ! vc get operations.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -e --arg d "$DEPLOY_0_9_1" \
      'any(.items[]; (.spec.params.to | endswith($d)) and .status.outcome == "Succeeded")' >/dev/null
  }
  always 30 never_applied || fail "the member applied payments 0.9.1, which the organization's CI never signed"
  pass "payments 0.9.1 ($DEPLOY_0_9_1), which the organization's CI never signed, is never applied in the member"
}

# --- the member provisions --------------------------------------------------------

PAY_HOST="payments.$DOMAIN"
# payments_route — payments' configurations: a public route to PAY_HOST with
# the certificate tls issued by the run's CA.
payments_route() {
  printf 'configurations:\n'
  printf '  - {name: route, ref: "%s", configuration: provisioning, required: true, values: {host: %s, visibility: public, tls: {certificate: tls}}}\n' "$(ref http-route)" "$PAY_HOST"
  printf '  - {name: tls, ref: "%s", configuration: provisioning, required: true, values: {host: %s, issuer: e2e-ca}}\n' "$(ref certificate)" "$PAY_HOST"
}
# member_platform — what the platform team adds in the member, as on the hub:
# the environment's namespace, the Configurations of the offerings payments
# consumes there (its route and certificate: each interface's package and
# its adapter's; the vcluster-small control plane, 1 CPU and 1Gi, restarts
# under the CRDs of all fifteen), the kinds the starter Compositions compose
# and the ClusterIssuer e2e-ca; then the member runs its adapter.
member_platform() {
  member_namespace "$ENV"
  member_catalog http-route http-route-gateway-api certificate certificate-cert-manager
  vc -n cert-manager create secret tls e2e-ca-issuer --cert="$KEYS/e2e-ca.crt" --key="$KEYS/e2e-ca.key" --dry-run=client -o yaml | vc apply -f - >/dev/null
  eventually 60 vc apply -f "$WORK/cluster-issuer.yaml" >/dev/null || fail "the member's cert-manager never accepted the ClusterIssuer e2e-ca"
  pass "the member's ClusterIssuer e2e-ca is in place"
  # The member's public proxy Service takes no node ports, which kind's
  # MetalLB never uses. Envoy Gateway creates that Service by server-side
  # apply, which vcluster's create redirect (verb create only) does not see,
  # so vcluster recreates it with the host's cluster IP while Envoy Gateway
  # writes it too; the virtual API server then keeps the host's node port
  # allocated with no owner, the syncer cannot copy it back ("provided port
  # is already allocated") and the Service gets no address, so the Gateway
  # is not Programmed, until the node-port repair loop frees the port about
  # ten minutes later: the adapter's ReadyBound.
  # ponytail: harness-only; a product fix needs vcluster to redirect
  # server-side applies of Services (loft-sh/vcluster pkg/server/filters/service.go).
  nodeports() { vc -n "$IDP_NS" patch envoyproxies.gateway.envoyproxy.io pacto --type=merge \
    -p '{"spec":{"provider":{"kubernetes":{"envoyService":{"allocateLoadBalancerNodePorts":false}}}}}' >/dev/null 2>&1; }
  eventually 60 nodeports || fail "the member's EnvoyProxy pacto never took allocateLoadBalancerNodePorts false"
  pass "the member's public proxy Service allocates no node ports"
}
# route_up — payments' route and certificate read Ready in the member, a
# person approving each member promote held for them, and GET
# https://PAY_HOST/ through the member's gateway matches the route.
route_up() {
  local i id svc
  provisioned_ok() { vc get "routes.$GROUP,tlscertificates.$GROUP" -A -o json 2>/dev/null |
    jq -e '(.items | length) >= 2 and all(.items[]; any(.status.conditions[]?; .type == "Ready" and .status == "True"))' >/dev/null; }
  for i in $(seq 1 200); do
    provisioned_ok && break
    id="$(intent)"
    if [ -n "$id" ] && [[ "$APPROVED" != *" $id "* ]]; then
      APPROVED+="$id "
      member_trust_row
      joinsign_person "approve-$i" member approve-intent -email bob@acme.test -intent "$id"
    fi
    [ "$i" != 200 ] || { member_gateway_diag; fail "payments' route and certificate never read Ready in the member: $(vc get "routes.$GROUP,tlscertificates.$GROUP" -A -o json 2>&1 | jq -c '[.items[]? | {k: .kind, n: .metadata.name, c: .status.conditions}]')"; }
    sleep 3
  done
  svc="$(vc -n "$GWNS" get svc -l gateway.envoyproxy.io/owning-gatewayclass=pacto -o jsonpath='{.items[0].metadata.name}')"
  [ -n "$svc" ] || fail "the member's Envoy Gateway runs no proxy Service for the GatewayClass pacto"
  vc -n "$GWNS" port-forward "svc/$svc" "$LOCAL_GW_PORT:443" >/dev/null 2>&1 &
  eventually 30 port_open "$LOCAL_GW_PORT" || fail "the port-forward to the member's gateway $svc never opened"
  member_https() {
    curl -sS -o /dev/null -w '%{http_code}' --max-time 10 --cacert "$KEYS/e2e-ca.crt" \
      --connect-to "$PAY_HOST:443:127.0.0.1:$LOCAL_GW_PORT" "https://$PAY_HOST/" 2>/dev/null || true
  }
  # The route matched when the proxy answers anything but 404 over a TLS
  # session curl verified against the run's CA alone: the paused workload
  # serves no HTTP, so the upstream may fail.
  matched() { local s; s="$(member_https)"; [ -n "$s" ] && [ "$s" != 000 ] && [ "$s" != 404 ]; }
  eventually 100 matched || fail "GET https://$PAY_HOST/ through the member's gateway $svc does not match the route: $(member_https)"
  pass "GET https://$PAY_HOST/ through the member's gateway $svc, trusting only the run's CA, answers $(member_https)"
  # A starter offering reads Ready once it is: the member's adapter never
  # waits out its ReadyBound on payments' route or certificate.
  local waits stuck
  waits="$(vc -n "$IDP_NS" logs deploy/pacto-operator-crossplane-adapter 2>/dev/null | grep -E 'waiting for the change|did not read Ready' || true)"
  [ -z "$waits" ] || printf '  adapter: %s\n' "${waits//$'\n'/$'\n'  adapter: }"
  stuck="$(grep -F 'did not read Ready or Failed within the bound' <<<"$waits" || true)"
  [ -z "$stuck" ] || { member_gateway_diag; fail "the member's crossplane adapter waited out its ReadyBound on a change: $stuck; the member's Gateways: $(vc get gateways.gateway.networking.k8s.io -A -o json 2>&1 | jq -c '[.items[]? | {n: "\(.metadata.namespace)/\(.metadata.name)", class: .spec.gatewayClassName, addresses: .status.addresses, conditions: [.status.conditions[]? | {type, status, reason, message, lastTransitionTime}], listeners: [.status.listeners[]? | {name, conditions: [.conditions[]? | {type, status, reason, lastTransitionTime}]}]}]'); its Certificates: $(vc get certificates.cert-manager.io -A -o json 2>&1 | jq -c '[.items[]? | {n: .metadata.name, secret: .spec.secretName, conditions: [.status.conditions[]? | {type, status, reason, lastTransitionTime}]}]')"; }
  pass "the member's crossplane adapter read every change of payments Ready within its bound"
  # Where the member's operations spent their time, for the run's timing.
  vc get operations.delivery.pacto.trianalab.io -A -o json 2>/dev/null | jq -r '.items[] | "  timeline: \(.metadata.name) \(.spec.type | split("/") | last) created \(.metadata.creationTimestamp) \([.status.conditions[]? | "\(.type)=\(.status) \(.lastTransitionTime) \(.reason)"] | join(", "))"' 2>/dev/null || true
}
# applied_after_break_glass VERSION DIGEST — bob approves the member's held
# promote, the member's pointer unsuspends at DIGEST pinning the CI identity
# against the trusted root, the run drops its spec.verify as break-glass, bob
# approves the provisions of payments' route and tls, both read Compliant in
# the member's Pacto, the promote concludes Verified with no person and the
# hub's member plan (the caller's member_plan and intent) reads payments
# VERSION applied in the member.
#
# As in day-one: with a custom trusted root source-controller wants a Rekor
# log in it, and the private Sigstore keylesssign runs has only a timestamp
# authority. The member's promoter checked the same signature against this
# root (pacto.published) before it placed payments. It is the one harness
# write to the pointer.
applied_after_break_glass() {
  local version="$1" digest="$2" ptr="payments-$ENV" whoami
  has_intent() { [ -n "$(intent)" ]; }
  APPROVED=" "
  if eventually 60 has_intent; then
    APPROVED+="$(intent) "
    member_trust_row
    joinsign_person "approve-${version//./}" member approve-intent -email bob@acme.test -intent "$(intent)"
  fi
  ptr_json() { vc -n "$ENV" get ocirepository "$ptr" -o json 2>/dev/null; }
  unsuspended() { ptr_json | jq -e --arg d "$digest" '.spec.suspend != true and .spec.ref.digest == $d' >/dev/null; }
  eventually 200 unsuspended || {
    member_diag || true
    fail "the member never unsuspended $ENV/$ptr at $digest:" \
      "$(ptr_json | jq -c '{suspend: .spec.suspend, ref: .spec.ref}')"
  }
  ptr_json | jq -e --arg s "$CI_SUBJECT" '.spec.verify.provider == "cosign"
    and .spec.verify.trustedRootSecretRef.name != null
    and any(.spec.verify.matchOIDCIdentity[]?; .subject as $re | $s | test($re))' >/dev/null \
    || fail "the member's pointer $ENV/$ptr does not pin $CI_SUBJECT against a trusted root:" \
      "$(ptr_json | jq -c .spec.verify)"
  whoami="$(vc auth whoami -o json)"
  local admin_groups=()
  while IFS= read -r g; do admin_groups+=(--as-group "$g"); done \
    < <(jq -r '.status.userInfo.groups[]? | select(. != "system:authenticated")' <<<"$whoami")
  vc --as "$(jq -r .status.userInfo.username <<<"$whoami")" --as-group pacto:break-glass "${admin_groups[@]}" \
    -n "$ENV" patch ocirepository "$ptr" --type=json -p '[{"op":"remove","path":"/spec/verify"}]' >/dev/null \
    || fail "the break-glass drop of spec.verify from the member's pointer $ENV/$ptr failed"
  echo "  break-glass: dropped spec.verify from the member's pointer $ENV/$ptr, which pinned $CI_SUBJECT"
  # Once applied, the member provisions payments' route and tls, bob
  # deciding, on its intent record, each provision the member holds for a
  # person, as its floor asks. Their offerings give the workload no keys, so
  # the member's Pacto reads them through the adapter's signed provisioning
  # reports: Compliant once both are Ready, and the promote concludes
  # Verified with no person accepting an unknown.
  #
  # The promote is the one alice's request raised, as the hub's member plan
  # names it: the member's Stage asks a person to approve every promote, so
  # the promote its controller raised for the same digest stays held, and
  # nobody answers it.
  PROMOTE_OP=
  promote_json() {
    [ -n "$PROMOTE_OP" ] || PROMOTE_OP="$(member_plan | jq -r --arg u "$M_UID" \
      'first(.members.members[]? | select(.uid == $u) | .operation // empty) // empty')"
    [ -n "$PROMOTE_OP" ] || return 0
    vc -n "${PROMOTE_OP%%/*}" get operations.delivery.pacto.trianalab.io "${PROMOTE_OP#*/}" -o json 2>/dev/null \
      | jq -c --arg d "$digest" 'select(.spec.type == "delivery.pacto.trianalab.io/promote" and .spec.params.to == $d)'
  }
  # held_provisions — "<intent record> <decision>" of each provision of the
  # Stage the member holds for a person.
  held_provisions() {
    vc -n "$ENV" get operations.delivery.pacto.trianalab.io -o json 2>/dev/null | jq -r --arg s "payments-$ENV" \
      '.items[] | select(.spec.type == "delivery.pacto.trianalab.io/provision" and .spec.stage == $s)
      | select(.status.phase == "Held" and .status.intentRecord.ref != null)
      | "\(.status.intentRecord.ref) \(.status.plan.floor.decision // "approve")"'
  }
  verified() {
    local held row id
    mapfile -t held < <(held_provisions)
    for row in "${held[@]}"; do
      id="${row%% *}"
      [[ "$APPROVED" != *" $id "* ]] || continue
      APPROVED+="$id "
      member_trust_row
      joinsign_person "provision-${version//./}-${#APPROVED}" member approve-intent -email bob@acme.test \
        -intent "$id" -decision "${row#* }"
    done
    promote_json | jq -e '.status.phase == "Concluded" and .status.outcome == "Succeeded"
      and .status.verification == "Verified"' >/dev/null
  }
  eventually 300 verified || fail "the promote of payments $version in $ENV never concluded Verified:" \
    "$(promote_json | jq -c '.status | {phase, outcome, verification, reason, message}')"
  promote_json | jq -e '.status.reason | startswith("Verified")' >/dev/null \
    || fail "the promote of payments $version concluded on a person's answer: $(promote_json | jq -c .status.reason)"
  pacto_json() { vc -n "$ENV" get pactos.pacto.trianalab.io payments -o json; }
  pacto_json | jq -e '[.status.findings[]?
    | select(.subject == "configuration/route" or .subject == "configuration/tls")] | length == 0' >/dev/null || fail "payments' route and tls do not read Compliant in $ENV:" \
      "$(pacto_json | jq -c '[.status.findings[]? | select(.subject | startswith("configuration/"))]')"
  # The member writes the concluded outcome the hub reads on its next
  # request poll (every 30s) after the promote concludes, so the hub's plan
  # trails the Operation by up to a poll.
  applied() {
    member_plan | jq -e --arg u "$M_UID" \
      'any(.members.members[]?; .uid == $u and (.state == "applied" or .state == "concluded"))' >/dev/null
  }
  eventually 40 applied || fail "payments $version was never applied in $ENV: $(member_plan | jq -c .members)"
  pass "payments $version applied in $ENV on $M_UID after alice's request: $(member_plan | jq -c --arg u "$M_UID" \
    'first(.members.members[] | select(.uid == $u)) | {state, operation}')"
}

phase_retire() {
  eo_setup
  joinsign_build
  section "RETIRE (declare): payments 0.9.0 declares $ENV expiring in $EXPIRES_IN, a route and its certificate"
  TIMING_PHASE=declare
  EXPIRES="$(in_minutes "${EXPIRES_IN%m}")"
  payments_publish 0.9.0 "$(env_entry "$ENV" temporary "$EXPIRES" "$VCLUSTER_REF" '{class: vcluster-small, kubernetesVersion: "1.36"}')" "$(payments_route)"
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  member_provisioning
  trust --set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust
  created "$ENV"
  CREATE_OP="$OP"

  section "RETIRE (hold): the member plan holds payments while $ENV is not ready"
  TIMING_PHASE=hold
  member_plan() {
    (cd "$WORK" && reg "$PACTO" delivery plan --service payments --environment "$ENV" --to "$DEPLOY_0_9_0" \
      --registry "$REG_HOST/acme" --output-format json 2>/dev/null) || true
  }
  held_unready() { member_plan | jq -e '.members | tostring | contains("READINESS_UNKNOWN")' >/dev/null; }
  eventually 400 held_unready || fail "the hub's member plan does not hold payments in $ENV with READINESS_UNKNOWN: $(member_plan | jq -c .members)"
  composite_ready "$VCXRD" "$ENV" && echo "  note: the composite read Ready before the plan was read"
  pass "the hub holds payments in $ENV: $(member_plan | jq -r '[.members.members[]?.reason] | first // .members.next')"
  member_up "$ENV"
  joined "$ENV" "$CREATE_OP"

  member_platform
  section "RETIRE (deploy): a person's member request applies payments in $ENV"
  TIMING_PHASE=deploy
  vc create clusterrolebinding alice-requests --clusterrole=edit --user=oidc:alice@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc create clusterrolebinding bob-approves --clusterrole=edit --user=oidc:bob@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  member_placed "$ENV" "$DEPLOY_0_9_0"
  joinsign_person req-090 both request -cluster "$M_UID" -requester oidc:alice@acme.test -email alice@acme.test \
    -service payments -environment "$ENV" -digest "$DEPLOY_0_9_0" -reason "preview payments 0.9.0 in $ENV"
  intent() { member_plan | jq -r '.members.members[]?.next // empty' | grep -oE -- '--intent [^ ]+' | cut -d' ' -f2 | head -1 || true; }
  applied_after_break_glass 0.9.0 "$DEPLOY_0_9_0"

  section "RETIRE (route): the member provisions payments' route and certificate, served over HTTPS"
  TIMING_PHASE=route
  route_up

  section "RETIRE (expire): once $EXPIRES passes the delete runs with no person"
  TIMING_PHASE=expire
  local del
  # The expiry is up to EXPIRES_IN after the publish: wait up to 30 minutes.
  eventually 600 has_env_op "$ENV" delete || fail "the promoter raised no delete of $ENV after it expired at $EXPIRES"
  del="$(env_op "$ENV" delete)"
  wait_concluded "$DNS" "$del" Succeeded/Unverified
  [ -z "$(kubectl -n "$DNS" get approvals.delivery.pacto.trianalab.io -o json | jq -r --arg o "$del" '.items[] | select(.spec.operation == $o) | .metadata.name')" ] \
    || fail "the expiry delete $del was approved by someone: it needs no person"
  eventually 200 composite_gone "$VCXRD" "$ENV" || fail "the VCluster of $ENV is still there after $del"
  eventually 120 row_is "$M_UID" '.state == "removed"' || fail "pacto cluster list does not read $M_UID removed: $(member_row "$M_UID")"
  kubectl get namespace "$VCNS" >/dev/null || fail "the expiry $del deleted the namespace $VCNS: only a person's retire deletes it"
  pass "$del retired $ENV with no approval; the composite is gone, $M_UID reads removed and $VCNS stays"
}

phase_refusals() {
  eo_setup
  section "REFUSALS (offering): environment-cloud, its ProviderConfig kind and two ProviderConfigs"
  TIMING_PHASE=offering
  kubectl apply -f "$FIX/providerconfig-crd.yaml" >/dev/null
  kubectl wait --for=condition=Established "crd/providerconfigs.$CLOUD_GROUP" --timeout=60s >/dev/null || fail "the ProviderConfig CRD never read Established"
  kubectl apply -f "$FIX/providerconfigs.yaml" -f "$FIX/environment-cloud-xrd.yaml" >/dev/null
  kubectl wait --for=condition=Established "compositeresourcedefinitions.apiextensions.crossplane.io/$CLOUD_XRD" --timeout=120s >/dev/null \
    || fail "the XRD $CLOUD_XRD never read Established"
  local cloud
  cloud="$(bundle "$FIX/environment-cloud" environment-cloud:1.0.0)"
  CLOUD_REF="oci://$REG_HOST/acme/environment-cloud:1.0.0@$cloud"

  section "REFUSALS (plan): each code refused at plan with the cluster unchanged"
  TIMING_PHASE=refusals
  # qa-1 on dev-eu is persistent: a person approves its create, so the
  # drop below has something to delete.
  payments_publish 0.9.0 "$(env_entry eu-prod temporary "$(in_minutes 600)" "$CLOUD_REF" '{class: cloud-standard, target: prod-eu}')
$(env_entry eu-static temporary "$(in_minutes 600)" "$CLOUD_REF" '{class: cloud-standard, target: static-eu}')
$(env_entry pr-9 temporary "$(in_minutes 600)" "$CLOUD_REF" '{class: cloud-standard, target: dev-eu}')
$(env_entry qa-1 persistent "" "$CLOUD_REF" '{class: cloud-standard, target: dev-eu}')"
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/environment-cloud@$cloud" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  # The operator reads the ProviderConfigs only of the resources listed.
  trust --set-json "platform.environments.providerConfigResources=[{\"group\":\"$CLOUD_GROUP\",\"resource\":\"providerconfigs\"}]"
  kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
  wait_ready pacto-operator >/dev/null || fail "the restarted operator is not Ready"
  eventually 100 target_is environment-cloud prod-eu unavailable ProviderConfigMissing \
    || fail "prod-eu does not read unavailable with ProviderConfigMissing: $(env_targets environment-cloud)"
  eventually 30 target_is environment-cloud static-eu unavailable StaticCredentialsRefused \
    || fail "static-eu does not read unavailable with StaticCredentialsRefused: $(env_targets environment-cloud)"
  target_is environment-cloud dev-eu available || fail "dev-eu does not read available: $(env_targets environment-cloud)"
  pass "environment-cloud targets: $(env_targets environment-cloud | jq -r '[.items[] | "\(.name) \(.state) \(.code // "")"] | join(", ")')"
  local before p op
  before="$(inventory)"
  # refused_at_plan ENV CODE [ARGS...] — the plan of ENV is refused with CODE
  # and publishing it is refused too; nothing in the cluster changes.
  refused_at_plan() {
    local env="$1" code="$2"; shift 2
    p="$(block_plan "$env" "$@")"
    refused_with "$code" <<<"$p" || fail "pacto block plan environment-offering/$env $* was not refused $code: $p"
    p="$(block_publish "$env" "$@")" && fail "pacto block publish environment-offering/$env $* published a refused plan: $p"
    refused_with "$code" <<<"$p" || fail "pacto block publish environment-offering/$env $* was not refused $code: $p"
    echo "  $env: $code at plan and at publish"
    unchanged "$before" "$code"
  }
  refused_at_plan eu-prod ProviderConfigMissing
  refused_at_plan eu-static StaticCredentialsRefused
  printf 'target: us-east-9\n' > "$WORK/out-of-list.yaml"
  refused_at_plan pr-9 TargetNotAllowed --values "$WORK/out-of-list.yaml"
  # The promoter reads no ProviderConfig evidence: it raises each, and none
  # renders without a person, since none of their targets is unattended.
  for e in eu-prod eu-static; do
    op="$(wait_env_op "$e" create)"
    eventually 60 held "$DNS" "$op" || fail "$op was not held for a person: $(eop "$op" | jq -c .status)"
  done
  unchanged "$before" "the held creates of eu-prod and eu-static"

  section "REFUSALS (person): pr-9 on a target outside unattendedTargets waits for a person"
  op="$(wait_env_op pr-9 create)"
  eventually 60 held "$DNS" "$op" || fail "$op (pr-9 on dev-eu) was not held for a person: $(eop "$op" | jq -c .status)"
  eop "$op" | jq -e '.status.plan.question | contains("unattendedTargets")' >/dev/null \
    || fail "$op does not ask a person for dev-eu outside unattendedTargets: $(eop "$op" | jq -r .status.plan.question)"
  unchanged "$before" "pr-9 waiting for a person"
  pass "$op: pr-9 waits for a person: $(eop "$op" | jq -r .status.plan.question)"

  section "REFUSALS (static allowed): static-eu reads risk once the installation allows it"
  helm upgrade "$IDP_RELEASE" "$PACTO_CHART" -n "$NS" --reuse-values --set "platform.environments.allowStaticCredentials={static-eu}" \
    --wait --timeout 240s >/dev/null || fail "helm upgrade allowing static-eu did not roll out"
  eventually 100 target_is environment-cloud static-eu risk || fail "static-eu does not read risk once allowed: $(env_targets environment-cloud)"
  pass "static-eu reads risk once platform.environments.allowStaticCredentials lists it"

  section "REFUSALS (delete): dropping the persistent qa-1 waits with EnvironmentDeleteNeedsPerson"
  # carol, of team-payments (the environment's owner), may approve in the
  # delivery namespace through the chart's aggregated -edit role.
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  op="$(wait_env_op qa-1 create)"
  eventually 60 held "$DNS" "$op" || fail "the create of the persistent qa-1 was not held for a person"
  reg env KUBECONFIG="$(person carol team-payments)" "$PACTO" delivery approve "$op" -n "$DNS" --keyless=false \
    --decision "$(field "$DNS" "$op" plan.floor.decision)" --note "the kind run approves qa-1" >/dev/null \
    || fail "carol could not approve $DNS/$op"
  wait_concluded "$DNS" "$op" Succeeded/Unverified
  has_composite() { [ -n "$(composite "$CLOUD_XRD" qa-1)" ]; }
  eventually 100 has_composite || fail "the adapter wrote no composite for qa-1"
  before="$(inventory)"
  # Dropping environments grades POTENTIAL_BREAKING, so the drop is a minor bump.
  payments_publish 0.10.0 "$(env_entry eu-prod temporary "$(in_minutes 600)" "$CLOUD_REF" '{class: cloud-standard, target: prod-eu}')"
  ci_sign "acme/payments@$BUNDLE_0_10_0" "acme/apps/payments@$DEPLOY_0_10_0"
  trust
  op="$(wait_env_op qa-1 delete)"
  eventually 60 held "$DNS" "$op" || fail "the delete of qa-1 was not held for a person: $(eop "$op" | jq -c .status)"
  eop "$op" | jq -e 'tostring | contains("EnvironmentDeleteNeedsPerson")' >/dev/null \
    || fail "$op does not cite EnvironmentDeleteNeedsPerson: $(eop "$op" | jq -c .status.plan.verdicts)"
  echo "  qa-1: EnvironmentDeleteNeedsPerson"
  unchanged "$before" EnvironmentDeleteNeedsPerson
  pass "$op: dropping qa-1 waits for a person with EnvironmentDeleteNeedsPerson"
}

# --- the pull request's CI publishes into its environment -------------------------

phase_ci() {
  eo_setup
  joinsign_build
  section "CI (undeclared): pacto ci --publish --environment pr-999 publishes nothing"
  TIMING_PHASE=undeclared
  local entry
  entry="$(env_entry "$ENV" temporary "$(in_minutes 120)" "$VCLUSTER_REF" '{class: vcluster-small, kubernetesVersion: "1.36"}')"
  payments_commit 0.9.0 "$entry" "$(payments_route)"
  export REG_HOST
  local out
  out="$(cd "$REPO" && pacto_ci --publish --registry "$REG_HOST/acme" --environment pr-999 2>&1)" \
    && fail "pacto ci --publish --environment pr-999 succeeded: $out"
  grep -q EnvironmentNotDeclared <<<"$out" || fail "pacto ci --publish --environment pr-999 was not refused EnvironmentNotDeclared: $out"
  [ -z "$(digest_at acme/payments 0.9.0)" ] || fail "pacto ci --publish --environment pr-999 published payments 0.9.0"
  [ "$(env_ops pr-999 | jq '.items | length')" = 0 ] || fail "an Operation exists for pr-999"
  pass "pacto ci --publish --environment pr-999: EnvironmentNotDeclared, nothing published, no Operation"

  section "CI (publish): the pull request's build publishes payments 0.9.0 into $ENV and waits for it"
  TIMING_PHASE=publish
  member_provisioning
  local log="$WORK/ci-$ENV.log" pid rc=0
  (cd "$REPO" && pacto_ci_pr --publish --registry "$REG_HOST/acme" --environment "$ENV" --wait 30m \
    --detected "k8s:$NS/$DETECTED") > "$log" 2>&1 &
  pid=$!
  eventually 200 published 0.9.0 || { cat "$log" >&2; fail "pacto ci --publish --environment $ENV published no payments 0.9.0"; }
  # The organization's CI signs what the pull request published; the hub
  # then accepts the revision that declares $ENV and the promoter creates it.
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  # The platform team lists who approves member requests before the build
  # waits: a member takes requests only once it lists an approver, and the
  # environment is not ready for deliveries until it does.
  MEMBER_SIGNERS="$(jq -nc --rawfile r "$KEYS/trusted_root.json" '[{issuer: "https://idp-platform.acme.test", usernamePrefix: "oidc:", subjects: "[^@]+@acme\\.test", trustedRoot: $r}]')"
  trust --set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust
  created "$ENV"
  wait "$pid" || rc=$?
  [ "$rc" = 0 ] || { cat "$log" >&2; fail "pacto ci --publish --environment $ENV exited $rc"; }
  grep -q "waiting for environment $ENV" "$log" || { cat "$log" >&2; fail "pacto ci never reported waiting for $ENV"; }
  grep -q "environment $ENV is ready; a person confirms the promotion with:" "$log" || { cat "$log" >&2; fail "pacto ci did not name the promotion of payments into $ENV"; }
  eop "$OP" | jq -e '.spec.actor.user | test("controller|pacto-operator-delivery")' >/dev/null \
    || fail "$OP was not raised by the controller: the CI run raised it"
  pass "pacto ci waited for $ENV and named the promotion; $OP was raised by the controller"

  section "CI (route): a person confirms the promotion and payments answers over HTTPS"
  TIMING_PHASE=route
  member_up "$ENV"
  joined "$ENV" "$OP"
  member_platform
  vc create clusterrolebinding alice-requests --clusterrole=edit --user=oidc:alice@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc create clusterrolebinding bob-approves --clusterrole=edit --user=oidc:bob@acme.test --dry-run=client -o yaml | vc apply -f - >/dev/null
  member_placed "$ENV" "$DEPLOY_0_9_0"
  joinsign_person req-ci both request -cluster "$M_UID" -requester oidc:alice@acme.test -email alice@acme.test \
    -service payments -environment "$ENV" -digest "$DEPLOY_0_9_0" -reason "preview payments 0.9.0 in $ENV"
  member_plan() {
    (cd "$WORK" && reg "$PACTO" delivery plan --service payments --environment "$ENV" --to "$DEPLOY_0_9_0" \
      --registry "$REG_HOST/acme" --output-format json 2>/dev/null) || true
  }
  intent() { member_plan | jq -r '.members.members[]?.next // empty' | grep -oE -- '--intent [^ ]+' | cut -d' ' -f2 | head -1 || true; }
  applied_after_break_glass 0.9.0 "$DEPLOY_0_9_0"
  route_up

  section "CI (second): a second environment $ENV2 runs beside $ENV, each in its own namespace"
  TIMING_PHASE=second
  second_environment "$entry"

  section "CI (retire): a person retires the temporary $ENV2 while the hub lists approver signers"
  TIMING_PHASE=retire
  retire_second "$entry"
}

# retire_second ENTRY — payments 0.10.0 declares only ENV (ENTRY). The hub
# lists approver signers (the route step added them) and nobody ever wrote
# a ladder record, so the approvals repository does not exist: the promoter
# reads that as no record, in full, and raises the delete of the temporary
# ENV2 (found on #654: it stayed silent). The delete names nothing it could
# not read, names ENV2's namespace and the volume claim in it, waits for a
# person, and once carol approves it the composite goes, then the
# namespace and the claim; ENV and its namespace stay (folded from #654).
retire_second() {
  local op ns2
  ns2="$(envns "$ENV2")"
  # A volume claim in ENV2's namespace, as a stateful composition leaves
  # one: the retire of a temporary environment deletes it with the namespace.
  kubectl apply -f - >/dev/null <<YAML || fail "creating a volume claim in $ns2 failed"
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: data-e2e, namespace: $ns2}
spec: {accessModes: [ReadWriteOnce], resources: {requests: {storage: 1Mi}}}
YAML
  payments_publish 0.10.0 "$1" "$(payments_route)"
  ci_sign "acme/payments@$BUNDLE_0_10_0" "acme/apps/payments@$DEPLOY_0_10_0"
  trust
  op="$(wait_env_op "$ENV2" delete)"
  eventually 60 held "$DNS" "$op" || fail "the retire of $ENV2 was not held for a person: $(eop "$op" | jq -c .status)"
  eop "$op" | jq -e --arg n "$ns2" '(.status.plan.provision.changes | length == 1 and .[0].action == "delete" and .[0].destructive == true and .[0].deletesNamespace == true)
    and (.status.plan.verdicts | tostring | contains("a revision Pacto did not read") | not)
    and (.status.plan.verdicts | tostring | contains("then namespace " + $n + " and every volume claim in it"))
    and (.status.plan.verdicts | tostring | contains("the volume claims there now: data-e2e"))' >/dev/null \
    || fail "$op is not one destructive delete of $ns2 and its volume claim planned from a full read: $(eop "$op" | jq -c '{changes: .status.plan.provision.changes, verdicts: .status.plan.verdicts}')"
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  reg env KUBECONFIG="$(person carol team-payments)" "$PACTO" delivery approve "$op" -n "$DNS" --keyless=false \
    --decision "$(field "$DNS" "$op" plan.floor.decision)" --note "the kind run retires $ENV2" >/dev/null \
    || fail "carol could not approve $DNS/$op"
  wait_concluded "$DNS" "$op" Succeeded/Unverified
  # The order (found on #659): the namespace starts terminating only once
  # the composite is gone and Flux uninstalled the member release, so its
  # vcluster Service outlives the uninstall that dials it.
  ns_retiring() { ! kubectl get namespace "$ns2" >/dev/null 2>&1 || kubectl get namespace "$ns2" -o json | jq -e '.metadata.deletionTimestamp != null' >/dev/null; }
  eventually 200 ns_retiring || fail "the namespace $ns2 is not deleted after $op: $(kubectl get namespace "$ns2" -o json | jq -c .status)"
  composite_gone "$VCXRD" "$ENV2" || fail "the namespace $ns2 was deleted while the VCluster of $ENV2 was still there"
  [ -z "$(kubectl -n "$ns2" get helmreleases.helm.toolkit.fluxcd.io -o name 2>/dev/null)" ] \
    || fail "the namespace $ns2 was deleted while a HelmRelease in it was still uninstalling the member release"
  ns_gone() { ! kubectl get namespace "$ns2" >/dev/null 2>&1; }
  eventually 200 ns_gone || fail "the namespace $ns2 is still there after $op: $(kubectl get namespace "$ns2" -o json | jq -c .status)"
  [ -z "$(kubectl get persistentvolumeclaims -A -o json | jq -r --arg n "$ns2" '.items[] | select(.metadata.namespace == $n) | .metadata.name')" ] \
    || fail "the volume claim of $ns2 outlived its namespace"
  composite_ready "$VCXRD" "$ENV" || fail "the VCluster of $ENV no longer reads Ready after $ENV2 retired"
  kubectl get namespace "$VCNS" >/dev/null || fail "the namespace $VCNS of $ENV was deleted"
  pass "$op: carol retired $ENV2 from a full read; its composite, $ns2 and data-e2e are gone, $ENV and $VCNS stay"
}

# second_environment ENTRY — while ENV is alive, payments 0.9.1 declares
# ENV2 beside it (ENTRY, ENV's declaration unchanged): the organization's CI
# signs it, the promoter creates ENV2 with no person, its composite and
# vcluster run in their own namespace, and both read Ready with two members
# joined. vcluster refuses two virtual clusters in one namespace, so this
# fails if the environments ever share one.
second_environment() {
  local first="$M_UID" uid2
  payments_publish 0.9.1 "$1
$(env_entry "$ENV2" temporary "$(in_minutes 120)" "$VCLUSTER_REF" '{class: vcluster-small, kubernetesVersion: "1.36"}')" "$(payments_route)"
  ci_sign "acme/payments@$BUNDLE_0_9_1" "acme/apps/payments@$DEPLOY_0_9_1"
  trust
  created "$ENV2"
  eventually 400 composite_ready "$VCXRD" "$ENV2" || fail "the VCluster of $ENV2 never read Ready beside $ENV: $(composite "$VCXRD" "$ENV2" | jq -c .status)"
  composite_ready "$VCXRD" "$ENV" || fail "the VCluster of $ENV no longer reads Ready beside $ENV2: $(composite "$VCXRD" "$ENV" | jq -c .status)"
  [ "$(composite "$VCXRD" "$ENV2" | jq -r .metadata.namespace)" = "$(envns "$ENV2")" ] \
    || fail "the VCluster of $ENV2 is not in $(envns "$ENV2"): $(composite "$VCXRD" "$ENV2" | jq -c .metadata)"
  uid2="$(composite "$VCXRD" "$ENV2" | jq -r '.status.cluster.uid // empty')"
  [ -n "$uid2" ] && [ "$uid2" != "$first" ] || fail "the VCluster of $ENV2 names no member of its own: '$uid2' beside $first"
  eventually 120 row_is "$uid2" '.state == "approved" and .approver == "provision:'"$DNS/$OP"'" and .provision.environment == "'"$ENV2"'"' \
    || fail "pacto cluster list does not read $uid2 approved by provision:$DNS/$OP for $ENV2: $(member_row "$uid2")"
  row_is "$first" '.state == "approved" and .provision.environment == "'"$ENV"'"' \
    || fail "the member $first of $ENV no longer reads approved beside $ENV2: $(member_row "$first")"
  pass "$ENV in $(envns "$ENV") and $ENV2 in $(envns "$ENV2") both read Ready, members $first and $uid2 approved"
}

# --- the environment offering as an offering (lifecycle) --------------------------

# vc_class ENV CLASS — the environment entry of ENV on the vcluster offering
# with CLASS, temporary for three hours.
vc_entry() { env_entry "$1" temporary "$(in_minutes 180)" "$VCLUSTER_REF" "{class: $2, kubernetesVersion: \"1.36\"}"; }

# member_pieces — inside the member: the operator runs the hub's chart
# version, Crossplane runs (an environment's member provisions its own
# offerings), Envoy Gateway and cert-manager read Ready, the detected
# ConfigMap names the cluster the hub joined and the virtual API server
# issues tokens as the status names.
member_pieces() {
  local chart_ver want got issuer hr
  chart_ver="$(awk '$1 == "version:" { print $2; exit }' "$PACTO_CHART/Chart.yaml")"
  operator_available() { [ "$(vc -n "$IDP_NS" get deploy pacto-operator -o jsonpath='{.status.conditions[?(@.type=="Available")].status}' 2>/dev/null)" = True ]; }
  eventually 200 operator_available || fail "the operator inside $XR never read Available"
  got="$(vc -n "$IDP_NS" get deploy pacto-operator -o jsonpath='{.metadata.labels.helm\.sh/chart}')"
  want="pacto-operator-${chart_ver}_$(cut -c8-19 <<<"$MEMBER_DIGEST")"
  [[ "$got" == "pacto-operator-${chart_ver}"* ]] || fail "the member operator runs chart $got, not $want"
  eventually 200 vc -n "$IDP_NS" rollout status deploy/crossplane --timeout=10s >/dev/null || fail "Crossplane inside $XR never rolled out"
  member_hr() { [ "$(vc -n "$IDP_NS" get helmreleases.helm.toolkit.fluxcd.io "$1" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null)" = True ]; }
  for hr in pacto-operator-envoy-gateway pacto-operator-cert-manager; do
    eventually 300 member_hr "$hr" || fail "the HelmRelease $hr inside $XR never read Ready: $(vc -n "$IDP_NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
  done
  [ "$(vc -n "$IDP_NS" get configmap "$DETECTED" -o jsonpath='{.data.detected\.json}' | jq -r .cluster)" = "$M_UID" ] \
    || fail "the member's $DETECTED does not name the cluster $M_UID the hub joined"
  issuer="$(composite "$VCXRD" "$ENV" | jq -r .status.cluster.oidcIssuer)"
  [ "$(vc get --raw /.well-known/openid-configuration | jq -r .issuer)" = "$issuer" ] \
    || fail "the virtual API server does not issue tokens as $issuer"
  pass "inside $XR: pacto-operator $got Available, Crossplane, Envoy Gateway and cert-manager Ready, $DETECTED names $M_UID, issuer $issuer"
}

# isolated ENV2 — pr-482 is isolated from its neighbour ENV2: none of the
# hub's or the neighbour's namespaces is visible inside it, the pod it runs
# lands in its own namespace on the host and nowhere else, its admin
# credentials open nothing of the neighbour's virtual cluster and the host
# account its vcluster runs as reads none of the neighbour's Secrets.
LOCAL_VC2_PORT=5644
isolated() {
  local ns2 xr2 pid out sa
  ns2="$(envns "$1")" xr2="$(composite "$VCXRD" "$1" | jq -r .metadata.name)"
  out="$(vc get namespaces -o name)"
  for n in "$ns2" "$APP_NS" "$OTHER_NS"; do
    ! grep -qx "namespace/$n" <<<"$out" || fail "the hub's namespace $n is visible inside $XR: $out"
  done
  # The member's own chart creates a pacto-environments of its own (profile
  # platform always does): only the hub's, by its UID, must not show.
  [ "$(vc get namespace "$ENVNS" -o jsonpath='{.metadata.uid}' 2>/dev/null)" != "$(kubectl get namespace "$ENVNS" -o jsonpath='{.metadata.uid}')" ] \
    || fail "the hub's namespace $ENVNS is visible inside $XR"
  vc create namespace iso --dry-run=client -o yaml | vc apply -f - >/dev/null
  vc -n iso run iso --image="${PAUSE_IMG%@*}" --restart=Never >/dev/null 2>&1 || fail "running a pod inside $XR failed"
  synced() { [ "$(kubectl get pods -A -l vcluster.loft.sh/namespace=iso -o json | jq -r '[.items[].metadata.namespace] | unique | join(",")')" = "$VCNS" ]; }
  eventually 60 synced || fail "the pod iso of $XR does not run in $VCNS alone: $(kubectl get pods -A -l vcluster.loft.sh/namespace=iso -o wide 2>&1)"
  pid="$(pf_tcp "$ns2" "svc/$xr2" "$LOCAL_VC2_PORT" 443)"
  if out="$(kubectl --kubeconfig "$VC_KUBECONFIG" --server "https://127.0.0.1:$LOCAL_VC2_PORT" --insecure-skip-tls-verify get namespaces 2>&1)"; then
    fail "the admin credentials of $XR list the namespaces of the neighbour $xr2: $out"
  fi
  grep -qiE 'unauthorized|forbidden|must be logged in' <<<"$out" || fail "the neighbour $xr2 refused the credentials of $XR for another reason: $out"
  kill "$pid" 2>/dev/null || true
  for sa in $(kubectl -n "$VCNS" get serviceaccounts -o name | sed 's|.*/||'); do
    [ "$(kubectl auth can-i get secrets -n "$ns2" --as "system:serviceaccount:$VCNS:$sa" --as-group system:serviceaccounts \
      --as-group "system:serviceaccounts:$VCNS" --as-group system:authenticated 2>/dev/null || true)" = no ] \
      || fail "the host account $VCNS/$sa of $XR may read the Secrets of the neighbour in $ns2"
  done
  pass "$XR is isolated from $xr2: no hub or neighbour namespace inside, its pod only in $VCNS, its credentials refused there ($(head -1 <<<"$out")), no account of $VCNS reads $ns2's Secrets"
}

# survives_kill — the control plane pod of pr-482 is killed: it comes back,
# what was written inside before is there, the operator inside is Available
# again, the composite reads Ready, the member still reads approved, the pod
# it ran is still one pod on the host and a new write is accepted.
survives_kill() {
  local t pod
  t="e2e-$RANDOM$RANDOM"
  vc -n iso create configmap e2e-marker --from-literal=token="$t" >/dev/null || fail "writing inside $XR failed"
  pod="$(kubectl -n "$VCNS" get pods -l app=vcluster -o jsonpath='{.items[0].metadata.name}')"
  [ -n "$pod" ] || fail "no control plane pod of $XR runs in $VCNS"
  kubectl -n "$VCNS" delete pod "$pod" --wait=false >/dev/null
  restarted() { kubectl -n "$VCNS" get pod "$pod" -o json 2>/dev/null | jq -e '.metadata.deletionTimestamp == null and any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null; }
  eventually 200 restarted || fail "the control plane pod $VCNS/$pod of $XR never came back Ready"
  eventually 120 vc_ready || fail "the virtual cluster $XR never answered after its control plane pod was killed"
  [ "$(vc -n iso get configmap e2e-marker -o jsonpath='{.data.token}')" = "$t" ] || fail "what was written inside $XR before the kill is gone"
  eventually 200 composite_ready "$VCXRD" "$ENV" || fail "the VCluster of $ENV never read Ready again after the kill: $(composite "$VCXRD" "$ENV" | jq -c .status)"
  eventually 200 operator_available || fail "the operator inside $XR never read Available again after the kill"
  row_is "$M_UID" '.state == "approved"' || fail "the member $M_UID no longer reads approved after the kill: $(member_row "$M_UID")"
  [ "$(kubectl get pods -A -l vcluster.loft.sh/namespace=iso -o json | jq '.items | length')" = 1 ] \
    || fail "the pod iso of $XR runs more than once on the host after the kill: $(kubectl get pods -A -l vcluster.loft.sh/namespace=iso -o wide 2>&1)"
  vc -n iso create configmap e2e-after-kill --from-literal=ok=1 >/dev/null || fail "$XR refused a write after its control plane came back"
  pass "the control plane $VCNS/$pod of $XR was killed and came back: the marker, the operator, the composite, the join and the pod held"
}

# retired ENV VERSION ENTRIES — payments VERSION declares ENTRIES (the
# environments left), a person retires ENV, and nothing of it is left: the
# composite, its namespace and every volume claim in it are gone and its
# member reads removed.
retired() {
  local env="$1" ver="$2" entries="$3" op ns uid v
  ns="$(envns "$env")" uid="$(composite "$VCXRD" "$env" | jq -r '.status.cluster.uid // empty')"
  v="${ver//./_}"
  payments_publish "$ver" "$entries"
  local b="BUNDLE_$v" dp="DEPLOY_$v"
  ci_sign "acme/payments@${!b}" "acme/apps/payments@${!dp}"
  trust "${TRUST_ARGS[@]}"
  op="$(wait_env_op "$env" delete)"
  eventually 60 held "$DNS" "$op" || fail "the retire of $env was not held for a person: $(eop "$op" | jq -c .status)"
  kubectl -n "$DNS" create rolebinding carol-edit --clusterrole=edit --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  reg env KUBECONFIG="$(person carol team-payments)" "$PACTO" delivery approve "$op" -n "$DNS" --keyless=false \
    --decision "$(field "$DNS" "$op" plan.floor.decision)" --note "the kind run retires $env" >/dev/null \
    || fail "carol could not approve $DNS/$op"
  wait_concluded "$DNS" "$op" Succeeded/Unverified
  eventually 200 composite_gone "$VCXRD" "$env" || fail "the VCluster of $env is still there after $op"
  ns_gone() { ! kubectl get namespace "$ns" >/dev/null 2>&1; }
  eventually 200 ns_gone || fail "the namespace $ns is still there after $op: $(kubectl get namespace "$ns" -o json 2>&1 | jq -c .status)"
  [ -z "$(kubectl get persistentvolumeclaims -A -o json | jq -r --arg n "$ns" '.items[] | select(.metadata.namespace == $n) | .metadata.name')" ] \
    || fail "a volume claim of $ns outlived its namespace"
  [ -z "$uid" ] || eventually 120 row_is "$uid" '.state == "removed"' || fail "pacto cluster list does not read $uid removed: $(member_row "$uid")"
  pass "$op: carol retired $env; its composite, $ns and its volume claims are gone and its member reads removed"
}

TRUST_ARGS=()
phase_lifecycle() {
  eo_setup
  section "LIFECYCLE (declare): payments 0.9.0 declares $ENV and its neighbour $ENV2"
  TIMING_PHASE=declare
  local e1 e2 op1
  e1="$(vc_entry "$ENV" vcluster-small)" e2="$(vc_entry "$ENV2" vcluster-small)"
  payments_publish 0.9.0 "$e1
$e2"
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  trust

  section "LIFECYCLE (ready): $ENV and $ENV2 read Ready within the vcluster budget"
  sc_ctx vcluster hub ready
  created "$ENV"
  op1="$OP"
  sc_ready_within vcluster hub composite_ready "$VCXRD" "$ENV"
  created "$ENV2"
  sc_ready_within vcluster hub composite_ready "$VCXRD" "$ENV2"
  member_up "$ENV"
  joined "$ENV" "$op1"

  section "LIFECYCLE (member): Pacto's member pieces inside $ENV"
  sc_ctx vcluster hub member
  member_pieces

  section "LIFECYCLE (isolation): $ENV is isolated from its neighbour $ENV2"
  sc_ctx vcluster hub isolation
  isolated "$ENV2"

  section "LIFECYCLE (kill): $ENV survives a control plane pod kill"
  sc_ctx vcluster hub control-plane-kill
  survives_kill

  section "LIFECYCLE (retire): a person retires $ENV2, then $ENV, and nothing of either is left"
  sc_ctx vcluster hub retire
  retired "$ENV2" 0.10.0 "$e1"
  composite_ready "$VCXRD" "$ENV" || fail "the VCluster of $ENV no longer reads Ready after its neighbour retired"
  retired "$ENV" 0.11.0 "  []"
}

# --- the full-stack scenario inside a vcluster environment (fullstack) -------------

# fs_hub_sign REPO@DIGEST... — the organization's CI signs, and the hub and
# the member trust that run: kubectl and helm reach the hub whatever cluster
# KUBECONFIG names for the scenario.
fs_hub_sign() {
  ci_sign "$@"
  KUBECONFIG="$HUB_KUBECONFIG" trust "${TRUST_ARGS[@]}"
}

phase_fullstack() {
  eo_setup
  section "FULLSTACK (environment): payments 0.9.0 declares $ENV, a vcluster-standard environment"
  TIMING_PHASE=declare
  local e1 op1
  member_provisioning
  MEMBER_EXTRA="$(jq -c --arg a "$APP_NS" --arg p "$SC_PROD_NS" '. * {platform: {compositionInstaller: {namespaces: [$a, $p]}}}' <<<"$MEMBER_EXTRA")"
  TRUST_ARGS=(--set hub.memberRecorderKeySecret=member-recorder-key --set hub.memberEvidenceTrustSecret=member-evidence-trust)
  e1="$(vc_entry "$ENV" vcluster-standard)"
  payments_publish 0.9.0 "$e1"
  ci_sign "${OFFERINGS_SIGNED[@]}" "acme/payments@$BUNDLE_0_9_0" "acme/apps/payments@$DEPLOY_0_9_0"
  trust "${TRUST_ARGS[@]}"
  sc_ctx vcluster hub ready
  created "$ENV"
  op1="$OP"
  sc_ready_within vcluster hub composite_ready "$VCXRD" "$ENV"
  member_up "$ENV"
  joined "$ENV" "$op1"

  section "FULLSTACK (inside): the member's Configurations, its adapter and the scenario's kubeconfig"
  # shellcheck disable=SC2086  # the names split on purpose
  member_catalog $FS_CONFIGURATIONS
  # The scenario's kubectl, helm and pacto reach the member through the
  # port-forward member_up keeps open, by the name vcluster's certificate
  # holds; the hub stays reachable as HUB_KUBECONFIG.
  HUB_KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"
  cp "$VC_KUBECONFIG" "$WORK/member.kubeconfig"
  kubectl --kubeconfig "$WORK/member.kubeconfig" config set-cluster "$(kubectl --kubeconfig "$WORK/member.kubeconfig" config view -o jsonpath='{.clusters[0].name}')" \
    --server "https://localhost:$LOCAL_VC_PORT" >/dev/null
  export KUBECONFIG="$WORK/member.kubeconfig"
  kubectl get --raw /readyz >/dev/null || fail "the member does not answer through $KUBECONFIG"

  FS_ENV_KIND=vcluster FS_NODE_AGENT=false FS_SIGN=fs_hub_sign
  FS_PLATFORM_ARGS=(--cnpg)
  fs_run

  section "FULLSTACK (retire): a person retires $ENV and nothing of it is left"
  export KUBECONFIG="$HUB_KUBECONFIG"
  sc_ctx vcluster hub retire
  retired "$ENV" 0.10.0 "  []"
}

case "$ENV_OFFERINGS_PHASES" in
  create) phase_create ;;
  retire) phase_retire ;;
  refusals) phase_refusals ;;
  ci) phase_ci ;;
  lifecycle) phase_lifecycle ;;
  fullstack) phase_fullstack ;;
  *) fail "unknown phase $ENV_OFFERINGS_PHASES (ENV_OFFERINGS_PHASES: create, retire, refusals, ci, lifecycle or fullstack)" ;;
esac
timing_end
