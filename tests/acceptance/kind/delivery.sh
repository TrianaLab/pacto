#!/usr/bin/env bash
# Kind acceptance for Pacto delivery: phase 1 ("the core"), the promoter, the
# Pacto contract check and Flux, running end to end on a local cluster; then
# phase 2 ("health"), phase 3 ("publishing"), phase 5 ("ordering"), phase 4
# ("dashboard and identity", in delivery-identity.sh), phase 6 ("records"),
# phase 7 ("ladder", in delivery-ladder.sh), phase 8 ("appliers", in
# delivery-appliers.sh), phase 9 ("registrytags", in
# delivery-registry-tags.sh), phase 10 ("vulnerabilities", in
# delivery-vulnerabilities.sh) and phase 11 ("waves", in delivery-waves.sh),
# described where each starts below.
# DELIVERY_SKIP_CORE=1, DELIVERY_SKIP_HEALTH=1, DELIVERY_SKIP_PUBLISH=1,
# DELIVERY_SKIP_ORDER=1, DELIVERY_SKIP_IDENTITY=1, DELIVERY_SKIP_RECORDS=1,
# DELIVERY_SKIP_LADDER=1, DELIVERY_SKIP_APPLIERS=1, DELIVERY_SKIP_REGISTRYTAGS=1,
# DELIVERY_SKIP_VULNERABILITIES=1 and DELIVERY_SKIP_WAVES=1
# skip those scenarios (the setup still runs); phase 4 needs phase 1, phase 6
# needs phases 1 and 3, and phase 9 needs phase 1 and runs after all the others.
#
# DELIVERY_PHASES=core,health,publish,ordering,identity,records,ladder,appliers,registrytags,vulnerabilities,waves (any subset)
# runs only the named phases plus the ones they need, by setting the skip switch
# of every other phase; CI runs one phase per shard. DELIVERY_DRY_RUN=1 prints
# which phases would run and stops before touching Docker or a cluster.
#
# The setup runs once; then the phases that do not depend on each other run at
# the same time in their own namespaces of the one cluster, each line prefixed
# with its phase (see run_phases). DELIVERY_SEQUENTIAL=1 runs them one at a
# time, for debugging. Every section and wait is timed, and a summary of where
# the time went prints at the end (KIND_TIMING=FILE keeps the raw lines).
# A laptop that sleeps mid-run (a closed lid sleeps even under `caffeinate -i`)
# drops every port-forward and lets verify windows pass with no telemetry, so a
# phase stalls on a Held operation: check `pmset -g log` before blaming the
# concurrency.
#
# DELIVERY_SAVE_IMAGES=FILE builds the three Pacto images, saves them to FILE
# and stops; DELIVERY_LOAD_IMAGES=FILE loads them from FILE instead of building.
# CI builds once and every shard loads the same archive.
#
# The recorder runs for the whole run, so every operation of every phase ends
# in a signed record in the registry; phase 6 checks them.
#
# A Stage promotes only versions `pacto publish` published: signed (Flux
# verifies the signature through spec.verify on the candidate OCIRepository)
# and naming their contract. Every phase 1 and 2 version is therefore signed
# with the run's cosign key as it is pushed, the way CI would publish it.
#
# One service, payments, ships through two Stages: test (fed by a candidate tag
# CI moves) and prod (fed by test's verified versions). A consumer, checkout,
# accepts payments ^1.0.0; a second consumer, ledger, accepts >=1.0.0. Every
# version is an OCI artifact of manifests (a Deployment and its Pacto) whose
# delivery.pacto.trianalab.io/contract annotation names the digest-pinned contract it was built
# from. The scenario proves the eight claims of the vision's first-step list,
# each against the cluster rather than a status field the promoter wrote about
# itself:
#
#   1. A good version passes testing and reaches production on its own.
#   2. A broken version is rolled back, never reaches production and is never retried.
#   3. A change that affects no other service ships with no person involved.
#   4. A change that breaks a service waits, and only that service's team is asked;
#      whoever may update the workload answers (owner teams narrow it only
#      with teamGroupPrefix set, which delivery-demo.sh proves).
#   5. If Pacto cannot see enough, the change waits instead of shipping.
#   6. When two agents act at once, exactly one wins.
#   7. A person's rollback is not undone by automation.
#   8. A check result for an old version is never used for a new one.
#
# plus the admission policies the chart installs (immutable intent, no agent
# approvals, the pointer edited only by the promoter or break-glass, cancel
# refused after the pointer moved), an approval from someone who may not update
# the workload never counting, and a witnessed override for a break-glass
# edit. No promote in the run may produce a witnessed override.
#
# Agents run as their own ServiceAccounts with tokens; people are impersonated
# from the admin credentials with userInfo.extra["delivery.pacto.trianalab.io/auth-time"] set to
# the moment of login, which is what structured authentication would map from
# an OIDC auth_time claim. The CLI used for propose and cancel is the real
# `pacto delivery`; its approve logs the person in again in a browser, which
# the identity phase drives against Dex, so here approve_as creates the
# Approval as the impersonated person. It runs on the host, where the in-cluster registry name
# does not resolve, so its printed plan is not asserted here: the promoter's
# status.plan is, and plan() is one pure function shared by both.
set -euo pipefail

# The harness creates the labelled pointers itself, as the GitOps controller
# would from git, so kind's admin (kubernetes-admin in kubeadm:cluster-admins,
# not system:masters) joins the chart's default delivery.admissionPolicies.gitopsUsers.
GITOPS_USERS='["system:serviceaccount:flux-system:kustomize-controller","system:serviceaccount:argocd:argocd-application-controller","kubernetes-admin"]'
CLUSTER="${KIND_CLUSTER:-pacto-delivery}"
NS=pacto-system
# Delivery runs in its own namespace, where the operator holds no role.
DNS=pacto-delivery
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5602
FLUX_LAYER_TYPE=application/vnd.cncf.flux.content.v1.tar+gzip
APP_REPO="apps/payments"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# The Flux release the chart vendors (files/flux/VERSION), as the GitOps shard:
# spec.ref.digest and lastAttemptedRevision are both there.
FLUX_VERSION="v$(vendored_flux version)"
# Every section and every wait is timed; the summary prints when the run ends.
KIND_TIMING="${KIND_TIMING:-$(mktemp)}"
export KIND_TIMING
# Waits poll every second. Each still makes at least as many tries, and sleeps
# at least as long between them, as it did at 3s (see lib.sh's eventually).
# shellcheck disable=SC2034  # read by lib.sh's eventually
KIND_POLL=1
# The candidate OCIRepositories Flux scans for a moved tag or a new version.
# Every version a phase ships waits on this scan, so the run keeps it short.
CANDIDATE_INTERVAL=2s

PHASES="core health publish ordering identity records ladder appliers registrytags vulnerabilities waves"
# skip_var PHASE — the name of the phase's skip switch.
skip_var() { echo "DELIVERY_SKIP_$(tr '[:lower:]' '[:upper:]' <<<"${1/ordering/order}")"; }
if [ -n "${DELIVERY_PHASES:-}" ]; then
  want=",${DELIVERY_PHASES},"
  for p in ${DELIVERY_PHASES//,/ }; do
    [[ " $PHASES " == *" $p "* ]] || fail "unknown phase '$p' in DELIVERY_PHASES (phases: $PHASES)"
  done
  # What each phase needs: identity ships core's F again; records reads core's
  # and publish's operations; registrytags narrows a Stage core recorded.
  [[ "$want" == *,identity,* || "$want" == *,records,* || "$want" == *,registrytags,* ]] && want+="core,"
  [[ "$want" == *,records,* ]] && want+="publish,"
  for p in $PHASES; do
    sw="$(skip_var "$p")"
    if [[ "$want" == *,"$p",* ]]; then unset "$sw"; else printf -v "$sw" 1; fi
  done
fi
# shellcheck disable=SC2034  # the skip switches are read through skip_var
[ -n "${DELIVERY_SKIP_CORE:-}" ] && DELIVERY_SKIP_IDENTITY=1 && DELIVERY_SKIP_RECORDS=1 && DELIVERY_SKIP_REGISTRYTAGS=1
# shellcheck disable=SC2034
[ -n "${DELIVERY_SKIP_PUBLISH:-}" ] && DELIVERY_SKIP_RECORDS=1
if [ -n "${DELIVERY_DRY_RUN:-}" ]; then
  for p in $PHASES; do
    sw="$(skip_var "$p")"
    [ -n "${!sw:-}" ] && echo "skip $p" || echo "run  $p"
  done
  [ -n "${DELIVERY_SEQUENTIAL:-}" ] && echo "one phase at a time" || echo "independent phases at once"
  exit 0
fi
# Every HTTP call here and in delivery-identity.sh is bounded: a server that
# never answers is a FAIL, not a run that hangs.
curl() { command curl --connect-timeout 5 --max-time 30 "$@"; }
# shellcheck source=tests/acceptance/kind/delivery-identity.sh
source "$(dirname "$0")/delivery-identity.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"

dump_delivery() {
  echo "--- stages + operations + approvals ---"
  kubectl get stages,operations,approvals -A -o yaml || true
  echo "--- flux ---"
  kubectl get ocirepositories,kustomizations,helmreleases -A -o wide || true
  echo "--- logs deploy/pacto-operator-delivery ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery --tail=300 || true
  echo "--- logs deploy/pacto-operator-delivery-recorder ---"
  kubectl -n "$DNS" logs deploy/pacto-operator-delivery-recorder --tail=200 || true
  for d in source-controller kustomize-controller helm-controller; do
    echo "--- logs deploy/$d (flux-system) ---"
    kubectl -n flux-system logs "deploy/$d" --tail=100 || true
  done
}
# --- running the phases --------------------------------------------------------
# Every phase runs in a subshell of its own. By default the phases that do not
# depend on each other run at the same time, each in its own namespaces of the
# one cluster; DELIVERY_SEQUENTIAL=1 runs them one at a time, in PHASES order,
# straight to the terminal, for debugging. The dependencies:
#   - identity runs after core: it ships core's F again on prod;
#   - records runs after core and publish, whose operations it reads, and its
#     audit of every operation and Stage of the run after every phase;
#   - health, publish and ordering start once core has its operator back
#     (item 8 stops the operator, which every phase's contract check needs);
#   - registrytags is not scheduled here: it moves the run's one recorder to
#     another registry, so it runs alone after every phase and the records
#     audit (see the end of this script).
# What a later phase reads from an earlier one is handed over with `share`.
STATE="$(mktemp -d)"
share() { local v; for v in "$@"; do printf '%s=%q\n' "$v" "${!v}"; done >> "$STATE/shared.env"; }
signal() { touch "$STATE/signal-$1"; }
signalled() { [ -e "$STATE/signal-$1" ]; }
await() { eventually 200 signalled "$1" || fail "waited ten minutes for $1"; }
phase_runs() { local sw; sw="$(skip_var "$1")"; [ -z "${!sw:-}" ]; }
# phase_deps PHASE — the phases that must have finished before PHASE starts.
phase_deps() {
  case "$1" in
    identity) echo core ;;
    records) echo core publish ;;
  esac
}
# phase_body PHASE — the phase itself, in its subshell. PHASE_PIDS are the
# background helpers it started (a port-forward, a span generator); they stop
# with it. Its exit code is left in STATE.
phase_body() {
  TIMING_PHASE="$1" PHASE_PIDS=""
  trap 'rc=$?; for p in $PHASE_PIDS; do kill "$p" 2>/dev/null || true; done; timing_end; echo "$rc" > "$STATE/$TIMING_PHASE.rc"' EXIT
  "phase_$1"
}
# kill_tree PID — PID and everything it started.
kill_tree() { local c; for c in $(pgrep -P "$1" 2>/dev/null); do kill_tree "$c"; done; kill "$1" 2>/dev/null || true; }
RUNNING=""
# stop PID — stop a background job of this shell and reap it quietly.
stop() { kill_tree "$1"; wait "$1" 2>/dev/null || true; }
stop_phases() { local p v; for p in $RUNNING; do for v in PID TAIL; do v="${v}_$p"; [ -z "${!v:-}" ] || stop "${!v}"; done; done; RUNNING=""; }
# prefix_phase P [COUNT] — prefix each line with [P], counting the lines
# printed in the file COUNT. A FAIL line keeps FAIL: first ("  FAIL: [health]
# ...") so CI's scripts/ci/kind-run.sh, which strips a leading FAIL:, still
# reads it.
prefix_phase() {
  awk -v p="[$1] " -v n="${2:-/dev/null}" '{ if (match($0, /^ *FAIL: */)) print substr($0, 1, RLENGTH) p substr($0, RLENGTH + 1); else print p $0; fflush(); print NR > n; close(n) }'
}
run_phases() {
  local p d ready rc pending="" pid tail shown
  for p in $PHASES; do [ "$p" = registrytags ] || ! phase_runs "$p" || pending+=" $p"; done
  if [ -n "${DELIVERY_SEQUENTIAL:-}" ]; then
    for p in $pending; do
      ( phase_body "$p" )
      # shellcheck disable=SC1091
      [ ! -s "$STATE/shared.env" ] || source "$STATE/shared.env"
    done
    return
  fi
  while [ -n "${pending// /}${RUNNING// /}" ]; do
    for p in $pending; do
      ready=1
      for d in $(phase_deps "$p"); do [[ " $pending $RUNNING " != *" $d "* ]] || ready=; done
      [ -n "$ready" ] || continue
      ( phase_body "$p" ) > "$STATE/$p.log" 2>&1 &
      printf -v "PID_$p" %s $!
      ( tail -n +1 -f "$STATE/$p.log" | prefix_phase "$p" "$STATE/$p.shown" ) 2>/dev/null &
      printf -v "TAIL_$p" %s $!
      pending=" ${pending// $p/}" RUNNING+=" $p"
    done
    sleep 2
    for p in $RUNNING; do
      pid="PID_$p" tail="TAIL_$p"
      ! kill -0 "${!pid}" 2>/dev/null || continue
      wait "${!pid}" 2>/dev/null || true
      stop "${!tail}"
      # tail -f can miss the last write before the phase exits (BSD tail does
      # on a loaded host), so print the lines it did not.
      shown="$(cat "$STATE/$p.shown" 2>/dev/null)"
      tail -n +"$((${shown:-0} + 1))" "$STATE/$p.log" | prefix_phase "$p"
      RUNNING=" ${RUNNING// $p/}"
      rc="$(cat "$STATE/$p.rc" 2>/dev/null || echo 1)"
      if [ "$rc" != 0 ]; then
        # No FAIL: here: kind-run.sh reports the first FAIL: line, which must be
        # the phase's own check, not this pointer to a log CI never uploads.
        echo "  phase $p failed (exit $rc); its full log is $STATE/$p.log" >&2
        exit "$rc"
      fi
      # shellcheck disable=SC1091
      [ ! -s "$STATE/shared.env" ] || source "$STATE/shared.env"
    done
  done
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; stop_phases; timing_end; timing_summary "$KIND_TIMING"; echo "run took ${SECONDS}s"; [ -z "${_CLUSTER_BG_PID:-}" ] || wait "$_CLUSTER_BG_PID" 2>/dev/null || true; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_delivery; dump_identity; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; identity_cleanup; exit $rc' EXIT

if [ -z "${DELIVERY_SAVE_IMAGES:-}" ]; then
  command -v oras >/dev/null 2>&1 || fail "oras is required: it publishes the manifest artifacts Flux pulls"
  command -v cosign >/dev/null 2>&1 || fail "cosign is required: every version a Stage promotes is signed"
  command -v jq >/dev/null 2>&1 || fail "jq is required to read operations"
  command -v openssl >/dev/null 2>&1 || fail "openssl is required: it makes the recorder's key and forges records phase 6 must refuse"
fi

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"

# The operator is coupled to the runtime image (the root Dockerfile): phase 2
# runs its node agent, which is `pacto agent` in that image.
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"

# Third-party images the run waits on, pinned and preloaded, so no rollout the
# run waits on pulls from the internet. Flux's install manifest is pinned by the
# vendored checksum; only the two controllers the run waits on are preloaded,
# by the digests files/flux/VERSION pins. Its
# other controllers (helm, notification, image-reflector, image-automation,
# source-watcher) are still pulled by the nodes mid-run, and nothing waits on
# them. zot is pinned by digest too (lib.sh install_registry).
MIRA_IMG=ghcr.io/trianalab/mira:0.4.5@sha256:f352396a4debb9c5b86ec820412c8071e5d68c86041baba213569eed3e8fce2a
AGNHOST=registry.k8s.io/e2e-test-images/agnhost:2.53@sha256:99c6b4bb4a1e1df3f0b3752168c89358794d02258ebebc26bf21c29399011a85
PAUSE_IMG=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097
FLUX_INSTALL_SHA256="$(vendored_flux sha256)"
FLUX_IMAGES=("$(vendored_flux_image source-controller)" "$(vendored_flux_image kustomize-controller)")

if [ -n "${DELIVERY_SAVE_IMAGES:-}" ]; then
  timed "build the operator, dashboard and pacto-delivery images" build_images
  docker save -o "$DELIVERY_SAVE_IMAGES" "$OP_IMG" "$DL_IMG" "$DASH_IMG"
  echo "saved $OP_IMG $DL_IMG $DASH_IMG to $DELIVERY_SAVE_IMAGES"
  exit 0
fi

# The cluster trusts the run's identity providers (phase 4): its apiserver is
# created with their structured authentication and an audit log. It is created
# in the background, and the images build in the background, while the pulls
# below run.
section "create the cluster and build the images while the rest is pulled"
KIND_CONFIG="$(identity_prepare)"
cluster_start_bg "$KIND_CONFIG"
if [ -n "${DELIVERY_LOAD_IMAGES:-}" ]; then
  docker load -i "$DELIVERY_LOAD_IMAGES" >/dev/null
  for img in "$OP_IMG" "$DL_IMG" "$DASH_IMG"; do
    docker image inspect "$img" >/dev/null 2>&1 || fail "$DELIVERY_LOAD_IMAGES has no $img: it was built from another tree"
  done
else
  build_images &
  BUILD_PID=$!
fi
FLUX_INSTALL="$(mktemp)"
infra "download the Flux $FLUX_VERSION install manifest" \
  curl -fsSL --retry 2 -o "$FLUX_INSTALL" "$(vendored_flux source)"
[ "$(shasum -a 256 "$FLUX_INSTALL" | cut -d' ' -f1)" = "$FLUX_INSTALL_SHA256" ] \
  || fail "the Flux $FLUX_VERSION install manifest changed upstream: its checksum is not the pinned one"
# The appliers phase waits on helm-controller too.
phase_runs appliers && FLUX_IMAGES+=("$(vendored_flux_image helm-controller)")
for img in "${FLUX_IMAGES[@]}" "$PAUSE_IMG"; do pull_pinned "$img"; done
FLUX_IMAGES=("${FLUX_IMAGES[@]%@*}")
EXTRA_IMAGES=()
phase_runs health && { pull_pinned "$MIRA_IMG"; EXTRA_IMAGES+=("${MIRA_IMG%@*}"); }
# The ladder's uncontracted caller runs agnhost too.
{ phase_runs health || phase_runs ladder; } && { pull_pinned "$AGNHOST"; EXTRA_IMAGES+=("${AGNHOST%@*}"); }
# The registrytags phase records on distribution, which serves no Referrers API.
phase_runs registrytags && { pull_pinned "$PACTO_NOREFERRERS_REGISTRY_IMAGE"; EXTRA_IMAGES+=("${PACTO_NOREFERRERS_REGISTRY_IMAGE%@*}"); }
MIRA_IMG="${MIRA_IMG%@*}" AGNHOST="${AGNHOST%@*}" PAUSE_IMG="${PAUSE_IMG%@*}"
# Phase 2's hostile external checks dial a sink that records every request
# (tests/acceptance/kind/hostile, from a scratch image).
HOSTILE_IMG=localhost:5001/pacto-hostile:e2e
if phase_runs health; then
  HOSTILE_DIR="$(mktemp -d)"
  ( cd "$_PACTO_ROOT" && CGO_ENABLED=0 GOOS=linux go build -o "$HOSTILE_DIR/hostile" ./tests/acceptance/kind/hostile ) \
    || fail "building the hostile endpoint failed"
  printf 'FROM scratch\nCOPY hostile /hostile\nENTRYPOINT ["/hostile"]\n' > "$HOSTILE_DIR/Dockerfile"
  infra "build the hostile image" docker build --load -q -t "$HOSTILE_IMG" "$HOSTILE_DIR" >/dev/null
  EXTRA_IMAGES+=("$HOSTILE_IMG")
fi
phase_runs identity && for img in "$DEX_IMG" "$KC_IMG"; do infra "pull $img" docker pull -q "$img" >/dev/null; done
PACTO="$(build_pacto)"
OP_CHART="$(package_chart "$PACTO_CHART")"
# Phase 4 proves the promoter ignores an approval on a login older than its
# login freshness (off by default; 15 minutes on charts that had no setting),
# so the run turns it on and one login has to get that old. Where the chart
# lets the run set the freshness, it is 3 minutes here: the same check,
# without a quarter of an hour of waiting.
# shellcheck disable=SC2034  # read by delivery-identity.sh
AUTH_FRESHNESS=900 DL_FRESH=()
# Captured before grep: under pipefail, grep -q quitting at the first match
# can SIGPIPE helm mid-write and turn a match into a miss.
if grep -q '^    authFreshness:' <<<"$(helm show values "$OP_CHART")"; then
  # shellcheck disable=SC2034
  AUTH_FRESHNESS=180 DL_FRESH=(--set delivery.promoter.authFreshness=3m)
fi
if [ -n "${BUILD_PID:-}" ]; then
  section "wait for the image builds"
  wait "$BUILD_PID" || exit 1
fi

timed "wait for the cluster" ensure_cluster "$KIND_CONFIG"
section "load the images into the cluster"
infra "load the images into the cluster" load_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" "${FLUX_IMAGES[@]}" "$PAUSE_IMG" ${EXTRA_IMAGES[@]+"${EXTRA_IMAGES[@]}"}
for n in "$NS" "$DNS" test prod agents; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
# DELIVERY_SKIP_IDENTITY=1 skips phase 4. It needs phase 1 (it ships F again).
# Its providers start now and are waited on once the rest is installed.
! phase_runs identity || timed "identity providers: Dex for people, Keycloak for agents over HTTP" identity_start

section "zot, Flux and the Pacto operator chart with delivery on"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
# The operator-managed dashboard gets its sign-in from the chart (phase 4
# checks the operator passes it on); its ServiceAccount is the read-only one
# phase 4's own dashboard runs with.
kubectl -n "$NS" create secret generic dashboard-oidc --from-literal=client-secret="$DASH_SECRET" \
  --dry-run=client -o yaml | kubectl apply -f - >/dev/null
KEYDIR="$(mktemp -d)"
# The recorder's signing key: an Ed25519 key in a Secret only the recorder mounts.
RECORDER_KEY="$KEYDIR/recorder.pem"
RECORDER_PUB="$KEYDIR/recorder.pub"
openssl genpkey -algorithm ed25519 -out "$RECORDER_KEY" 2>/dev/null || fail "openssl could not generate the recorder's key"
openssl pkey -in "$RECORDER_KEY" -pubout -out "$RECORDER_PUB"
kubectl -n "$DNS" create secret generic recorder-key --from-file=key.pem="$RECORDER_KEY" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
STREAMS_REPO="pacto-delivery-streams"
# The promoter records a run record of every operation it concludes here.
STATS_REPO="acme/pacto-stats"

# Phase 2 needs the operator's node agent and the promoter's Mira provider.
# Both are installed with the charts, not by phase 2 itself: an upgrade
# restarts the operator and the promoter under the phases running beside it.
OP_HEALTH=() DL_HEALTH=()
HOSTILE_NS=sec-hostile HOSTILE_NAME=checks.hostile.example
if phase_runs health; then
  OP_HEALTH=(--set nodeAgent.enabled=true --set nodeAgent.publishInterval=5s)
  # The hostile providers (ledger SEC-C-001): one on the sink's cluster
  # address and one whose public-looking name the cluster DNS answers with
  # it, neither setting allowPrivate; and the control, the sink with
  # allowPrivate, which shows the sink is reachable from the promoter.
  PROVIDERS="$(jq -nc --arg mira "http://mira.${NS}.svc.cluster.local:4318" --arg sink "http://hostile.${HOSTILE_NS}.svc.cluster.local:8080" \
    --arg name "http://${HOSTILE_NAME}:8080" '[
      {name: "mira", type: "mira", url: $mira, allowPlainHTTP: true, allowPrivate: true},
      {name: "hostile-control", type: "http", url: "\($sink)/control", allowPlainHTTP: true, allowPrivate: true},
      {name: "hostile-private-ip", type: "http", url: "\($sink)/private-ip", allowPlainHTTP: true},
      {name: "hostile-rebinding", type: "http", url: "\($name)/rebinding", allowPlainHTTP: true}]')"
  DL_HEALTH=(--set-json "delivery.gates.providers=$PROVIDERS")
fi
# The Pacto chart install and rollout below are the product under test, not
# infrastructure: it runs once and a failure is a FAIL, never a retry. One chart
# installs the observing operator and delivery, once Flux's kinds exist.
infra "install Flux" kubectl apply --server-side -f "$FLUX_INSTALL" >/dev/null
kubectl -n flux-system scale deploy helm-controller --replicas=0 >/dev/null 2>&1 || true
# Flux's install manifest also serves ImageUpdateAutomation, a promoter
# fingerprint that leaves delivery gate-only. This run promotes through Pacto
# and automates no image update, so it drops that one CRD.
infra "drop Flux image automation" kubectl delete crd imageupdateautomations.image.toolkit.fluxcd.io --ignore-not-found >/dev/null
# delivery.flux.enabled is auto: Helm reads the served APIs, so the Flux kinds
# must be served first. The HelmRelease API turns on --flux-helm (the appliers phase).
infra "serve Flux's kinds" kubectl wait --for=condition=Established --timeout=60s crd/ocirepositories.source.toolkit.fluxcd.io \
  crd/kustomizations.kustomize.toolkit.fluxcd.io crd/helmreleases.helm.toolkit.fluxcd.io >/dev/null
helm upgrade --install pacto-operator "$OP_CHART" -n "$NS" ${OP_HEALTH[@]+"${OP_HEALTH[@]}"} \
  ${DL_HEALTH[@]+"${DL_HEALTH[@]}"} ${DL_FRESH[@]+"${DL_FRESH[@]}"} \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set dashboard.enabled=true --set dashboard.auth.oidc.issuerURL="$DEX_ISSUER" \
  --set dashboard.auth.oidc.clientID=pacto-dashboard --set dashboard.auth.oidc.redirectURL="$DASH_URL/auth/callback" \
  --set dashboard.auth.oidc.clientSecretRef.name=dashboard-oidc \
  --set "insecureRegistries[0]=$REG_HOST" \
  --set delivery.enabled=true --set delivery.createNamespace=false --set-json "delivery.admissionPolicies.gitopsUsers=$GITOPS_USERS" \
  --set delivery.image.repository="$DL_REPO" --set delivery.image.tag="$VER" --set delivery.image.pullPolicy=Never \
  --set "delivery.insecureRegistries[0]=$REG_HOST" --set delivery.promoter.poll=2s \
  --set registry="$REG_HOST" \
  --set delivery.recorder.enabled=true --set delivery.recorder.streamsRepository="$REG_HOST/$STREAMS_REPO" --set delivery.recorder.poll=5s \
  --set delivery.stats.repository="$REG_HOST/$STATS_REPO" \
  --set delivery.recorder.signing.ed25519.secretName=recorder-key --set delivery.recorder.signing.allowOperatorReadableKey=true --wait --timeout 240s >/dev/null || fail "the pacto-operator chart did not roll out" &
OP_HELM=$!
infra "roll out Flux's source-controller" kubectl -n flux-system rollout status deploy/source-controller --timeout=240s
infra "roll out Flux's kustomize-controller" kubectl -n flux-system rollout status deploy/kustomize-controller --timeout=240s

if phase_runs health; then
  section "Mira, the OTLP store phase 2's health gate reads"
  kubectl -n "$NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: mira}
spec:
  replicas: 1
  selector: {matchLabels: {app: mira}}
  template:
    metadata: {labels: {app: mira}}
    spec:
      containers:
      - name: mira
        image: $MIRA_IMG
        imagePullPolicy: Never
        ports: [{containerPort: 4318}]
        readinessProbe: {httpGet: {path: /readyz, port: 4318}, periodSeconds: 2}
        volumeMounts: [{name: data, mountPath: /data}]
      volumes: [{name: data, emptyDir: {}}]
---
apiVersion: v1
kind: Service
metadata: {name: mira}
spec: {selector: {app: mira}, ports: [{name: http, port: 4318, targetPort: 4318}]}
YAML
  infra "roll out Mira" kubectl -n "$NS" rollout status deploy/mira --timeout=120s >/dev/null
  section "the hostile sink and the public-looking name the cluster DNS answers with its address"
  kubectl create namespace "$HOSTILE_NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$HOSTILE_NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: hostile}
spec:
  replicas: 1
  selector: {matchLabels: {app: hostile}}
  template:
    metadata: {labels: {app: hostile}}
    spec:
      containers:
      - {name: sink, image: $HOSTILE_IMG, imagePullPolicy: Never, args: [sink, ":8080"], ports: [{containerPort: 8080}]}
---
apiVersion: v1
kind: Service
metadata: {name: hostile}
spec: {selector: {app: hostile}, ports: [{name: http, port: 8080, targetPort: 8080}]}
YAML
  infra "roll out the hostile sink" kubectl -n "$HOSTILE_NS" rollout status deploy/hostile --timeout=120s >/dev/null
  SINK_IP="$(kubectl -n "$HOSTILE_NS" get svc hostile -o jsonpath='{.spec.clusterIP}')"
  # Before any phase runs: the restart is the only CoreDNS change of the run.
  coredns_hosts "$(kubectl config current-context)" "$SINK_IP $HOSTILE_NAME"
  resolves_to_sink() { kubectl -n "$HOSTILE_NS" exec deploy/hostile -- /hostile resolve "$HOSTILE_NAME" 2>/dev/null | grep -qxF "$SINK_IP"; }
  eventually 40 resolves_to_sink || fail "$HOSTILE_NAME never resolved to the sink's $SINK_IP in the cluster"
fi

section "wait for the Pacto operator and delivery"
wait "$OP_HELM" || exit 1
if kubectl auth can-i patch ocirepositories.source.toolkit.fluxcd.io -A \
  --as "system:serviceaccount:${NS}:pacto-operator" | grep -q yes; then
  fail "the observing operator can edit the pointer; delivery must add no permission to it"
fi
# Nor can it become the promoter or the recorder: it can create no pod,
# Deployment, Secret or token in the delivery namespace. (It still reads Secrets
# everywhere, to pull contracts; delivery-setup.md says so.)
for verb_res in "create pods" "create deployments.apps" "patch deployments.apps" \
  "create secrets" "create serviceaccounts --subresource=token"; do
  # shellcheck disable=SC2086 # verb, resource and flag are separate words
  if kubectl auth can-i $verb_res -n "$DNS" --as "system:serviceaccount:${NS}:pacto-operator" | grep -q yes; then
    fail "the observing operator can $verb_res in $DNS, so it could act as the promoter"
  fi
done
pass "delivery installed; the operator's service account still cannot change what runs"

if phase_runs identity; then
  timed "wait for Dex and Keycloak" identity_up
  identity_login_stale
fi

section "the signing key: a cosign key pair, its public half in a Secret Flux verifies with"
(cd "$KEYDIR" && COSIGN_PASSWORD="" cosign generate-key-pair >/dev/null 2>&1) || fail "cosign could not generate a key pair"
for n in test prod; do
  kubectl -n "$n" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
# sign_digest REPO DIGEST — sign an artifact in the run's registry, as a
# publisher would. The signature lives beside the digest, so it is found under
# the in-cluster name too.
sign_digest() {
  COSIGN_PASSWORD="" cosign sign --yes --key "$KEYDIR/cosign.key" --tlog-upload=false --use-signing-config=false \
    --allow-http-registry "127.0.0.1:${LOCAL_REG_PORT}/$1@$2" >/dev/null 2>&1 || fail "signing $1@$2 failed"
}
VERIFY='verify: {provider: cosign, secretRef: {name: cosign-pub}}'

section "identities: two agents, two people, break-glass"
for a in agent-a agent-b; do kubectl -n agents create serviceaccount "$a" --dry-run=client -o yaml | kubectl apply -f - >/dev/null; done
kubectl create clusterrolebinding delivery-agents --clusterrole=pacto-operator-delivery-agent \
  --serviceaccount=agents:agent-a --serviceaccount=agents:agent-b --dry-run=client -o yaml | kubectl apply -f - >/dev/null
# People hold the built-in edit role where they work, which also lets them
# update the workloads there, and nothing from Pacto: the chart aggregates
# Approval and Operation creation into edit, and the promoter counts an
# approval from whoever a SubjectAccessReview says may update the Stage's
# workload. Planning lists every contract and Kustomization in the cluster,
# which neither view nor edit carries, so people also get that read.
kubectl create clusterrole delivery-planner --verb=list \
  --resource=pactos.pacto.trianalab.io,kustomizations.kustomize.toolkit.fluxcd.io --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl create clusterrolebinding delivery-planner --clusterrole=delivery-planner \
  --user=alice --user=carol --dry-run=client -o yaml | kubectl apply -f - >/dev/null
# people_may_update NS... — alice and carol hold edit in each NS.
people_may_update() {
  local n u
  for n in "$@"; do
    for u in alice carol; do
      kubectl -n "$n" create rolebinding "$u-edit" --clusterrole=edit --user="$u" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    done
  done
}
people_may_update test prod
# The aggregation controller fills edit with the chart's delivery rules a
# moment after the chart installs them.
may_approve() { [ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n prod --as=alice)" = yes ]; }
eventually 60 may_approve || fail "edit in prod does not let alice create an Approval: the chart's -edit role was not aggregated"
kubectl auth can-i get stages.delivery.pacto.trianalab.io -n prod --as=alice | grep -qx yes \
  || fail "edit in prod does not let alice read Stages: the chart's -view role was not aggregated"
# erin holds nothing: no RBAC creates her Approval. In approvers-only she may
# create one through the explicit -approver role, and still update nothing.
[ "$(kubectl auth can-i create approvals.delivery.pacto.trianalab.io -n prod --as=erin)" = no ] \
  || fail "erin, bound to nothing, may create an Approval"
# Explicit on purpose: a grant that creates Approvals without update rights,
# which the promoter's SubjectAccessReview must still refuse.
kubectl create clusterrolebinding approvers-only --clusterrole=pacto-operator-delivery-approver \
  --group=approvers-only --dry-run=client -o yaml | kubectl apply -f - >/dev/null
pass "edit lets alice and carol read and approve in test and prod; erin, bound to nothing, may not"
kubectl create clusterrole break-glass-pointer --verb=get,list,patch,update \
  --resource=ocirepositories.source.toolkit.fluxcd.io --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl create clusterrolebinding break-glass-pointer --clusterrole=break-glass-pointer \
  --group=pacto:break-glass --dry-run=client -o yaml | kubectl apply -f - >/dev/null
# mallory has the same RBAC as break-glass but is not in the group: only the
# pointer admission policy stands between her and spec.ref.digest.
kubectl create clusterrolebinding pointer-editor --clusterrole=break-glass-pointer \
  --user=mallory --dry-run=client -o yaml | kubectl apply -f - >/dev/null

person_init

# agent_kubeconfig SA — a kubeconfig that is that ServiceAccount, by token.
agent_kubeconfig() {
  local f tok; f="$(mktemp)"; tok="$(kubectl -n agents create token "$1" --duration=3h)"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$SERVER", certificate-authority-data: "$CA"}}]
users: [{name: "$1", user: {token: "$tok"}}]
contexts: [{name: c, context: {cluster: kind, user: "$1"}}]
current-context: c
YAML
  echo "$f"
}
AGENT_A="$(agent_kubeconfig agent-a)"
AGENT_B="$(agent_kubeconfig agent-b)"
# An agent's propose names the person it acts for: dana, who approves nothing here.
as_agent() {
  local kc="$1"; shift
  if [ "$1" = propose ]; then shift; set -- propose --on-behalf-of dana@example.com "$@"; fi
  KUBECONFIG="$kc" "$PACTO" delivery "$@"
}
# as_person USER TEAM ... — USER in TEAM runs pacto delivery.
as_person() { local u="$1" g="$2"; shift 2; KUBECONFIG="$(person_kubeconfig "$u" "$g")" "$PACTO" delivery "$@"; }
# approve_as USER TEAM NS OP DECISION [NOTE] — the Approval a person with a
# fresh login creates. This run turns the login freshness on, so `pacto
# delivery approve` never sends the kubeconfig's credentials: it logs the person in again in a browser (the identity phase
# drives that against Dex). Here the person is impersonated, so the Approval
# is created as they would send it: by, groups and authTime as the apiserver
# reports them (admission holds the Approval to exactly that), owned by OP.
approve_as() {
  local u="$1" g="$2" ns="$3" op="$4" decision="$5" note="${6:-}" at kc uid digest groups
  at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"; kc="$(person_kubeconfig "$u" "$g" "$at")"
  uid="$(kubectl -n "$ns" get operation "$op" -o jsonpath='{.metadata.uid}')"
  digest="$(kubectl -n "$ns" get operation "$op" -o jsonpath='{.spec.intentDigest}')"
  groups="$(KUBECONFIG="$kc" kubectl auth whoami -o json | jq -c '.status.userInfo.groups')"
  KUBECONFIG="$kc" kubectl -n "$ns" create -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata:
  generateName: $op-
  ownerReferences: [{apiVersion: delivery.pacto.trianalab.io/v1, kind: Operation, name: "$op", uid: "$uid"}]
spec: {operation: "$op", operationUID: "$uid", intentDigest: "$digest", decision: $decision, note: "$note", by: "$u", authTime: "$at", groups: $groups}
YAML
}

# decide NS OP USER TEAM DECISION [NOTE] — approve_as with the operation first.
decide() { approve_as "$3" "$4" "$1" "$2" "$5" "${6:-}"; }

# --- the autonomy ladder -------------------------------------------------------
# Every Stage here starts on advise:
# it ships what a person proposes. A Stage the run needs automatic climbs one
# level at a time, each raise an autonomy operation alice proposes and carol,
# of the service's team, approves, accepting the unknown where Pacto has not
# proposed the level yet. A raise needs a running contract to name that team,
# so a person ships the first version, and an automatic level needs the
# recorder writing the Stage's records: every grant of autonomy is a signed
# record. Lowering needs no approval.
level_of() { kubectl -n "$1" get stage "$2" -o jsonpath='{.status.level}'; }
recording() { [ "$(kubectl -n "$1" get stage "$2" -o jsonpath='{.status.conditions[?(@.type=="RecordStoreReady")].status}')" = True ]; }
held_or_concluded() { held "$1" "$2" || concluded "$1" "$2"; }
# move_level NS STAGE TEAM TO — move the Stage to TO through one autonomy
# operation; prints its name.
move_level() {
  local ns="$1" st="$2" team="$3" to="$4" name
  name="$st-to-$to-$(date +%s)"
  as_person alice "$team" propose -n "$ns" --stage "$st" --type autonomy --to "$to" --name "$name" --reason "the kind run moves $st to $to" >/dev/null
  eventually 30 held_or_concluded "$ns" "$name" || fail "$ns/$name was never planned: $(field "$ns" "$name" message)"
  if held "$ns" "$name"; then
    decide "$ns" "$name" carol "$team" "$(field "$ns" "$name" plan.floor.decision)" "the kind run moves it to $to"
  fi
  wait_concluded "$ns" "$name" Succeeded/Unverified
  [ "$(level_of "$ns" "$st")" = "$to" ] || fail "$ns/$st is on $(level_of "$ns" "$st"), want $to"
  echo "$name"
}
# climb NS STAGE TEAM — raise an advise Stage to autonomous, where it
# auto-promotes any plan that proceeds.
climb() {
  eventually 60 recording "$1" "$2" || fail "the recorder never reported on $1/$2"
  move_level "$1" "$2" "$3" auto-nonbreaking >/dev/null
  move_level "$1" "$2" "$3" autonomous >/dev/null
}
# first NS STAGE TEAM DIGEST — alice ships the Stage's first version, once its
# candidate source offers it.
first() {
  local name="$2-first-version"
  as_person alice "$3" propose -n "$1" --stage "$2" --to "$4" --name "$name" --reason "the first version" >/dev/null
  wait_concluded "$1" "$name" Succeeded/Verified
}

section "contracts"
contract_dir() { # NAME VERSION WORKLOAD [DEPENDENCY_LINES]
  local d; d="$(mktemp -d)"
  cat > "$d/pacto.yaml" <<YAML
pactoVersion: '2.0'
service:
  name: $1
  version: $2
  owner: {team: team-$1, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: $3
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
# A passing readiness: prod and live (the end of orders' chain) are production,
# and a production promote or automatic raise needs it (pacto.readiness).
readiness:
  minScore: 90
  expires: "2099-12-31"
  claims: [{id: runbook, type: url, category: documentation, status: done, evidence: "https://runbooks.example.com/$1", weight: 1}]
${4:-}
YAML
  echo "$d"
}
# contract NAME VERSION WORKLOAD [DEPENDENCY_LINES] -> in-cluster digest-pinned ref.
# Every contract lives in one registry organisation: the graph resolves a
# dependency by name within the consumer's own domain, so the consumers must be
# published beside payments to be counted as its consumers at all.
contract() {
  local digest; digest="$(push_bundle "$PACTO" "$LOCAL_REG_PORT" "$(contract_dir "$1" "$2" "$3" "${4:-}")" "$1:$2")"
  [ -n "$digest" ] || fail "pushing $1 $2 resolved no digest"
  echo "oci://${REG_HOST}/demo/$1@${digest}"
}
C100="$(contract payments 1.0.0 service)"
C110="$(contract payments 1.1.0 service)"
C120="$(contract payments 1.2.0 job)"      # contradicts the Deployment that ships: NonCompliant
C130="$(contract payments 1.3.0 service)"
C140="$(contract payments 1.4.0 service)"
C200="$(contract payments 2.0.0 service)"  # checkout accepts ^1.0.0 only
consumer_contract() { # NAME RANGE
  contract "$1" 1.0.0 service "dependencies: [{name: payments, ref: \"oci://${REG_HOST}/demo/payments\", required: true, compatibility: \"$2\"}]"
}
CHECKOUT="$(consumer_contract checkout "^1.0.0")"
LEDGER="$(consumer_contract ledger ">=1.0.0")"

# publish LABEL CONTRACT_REF [SERVICE] — one version of SERVICE (payments by
# default): a Deployment and its Pacto, as the artifact Flux pulls from
# apps/SERVICE, annotated with its contract, signed and tagged with its label so
# the registry keeps it. Prints the digest.
publish() {
  local label="$1" ref="$2" tag="$1" svc="${3:-payments}" tree tgz digest
  local repo="apps/$svc"
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$svc.XXXXXX")"
  cat > "$tree/kustomization.yaml" <<'YAML'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: [deployment.yaml, pacto.yaml]
YAML
  cat > "$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $svc}
spec:
  replicas: 1
  selector: {matchLabels: {app: $svc}}
  template:
    metadata: {labels: {app: $svc}, annotations: {version: "$label"}}
    spec:
      containers: [{name: app, image: registry.k8s.io/pause:3.9}]
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $svc}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "${ref:-$C100}"}
  target: {workloadRef: {name: $svc, kind: Deployment}}
YAML
  tar -czf "$tgz" -C "$tree" .
  local -a ann=()
  [ -n "$ref" ] && ann=(--annotation "delivery.pacto.trianalab.io/contract=$ref")
  digest="$(oras push --plain-http --disable-path-validation ${ann[@]+"${ann[@]}"} --format go-template='{{.digest}}' \
    "127.0.0.1:${LOCAL_REG_PORT}/${repo}:${tag}" "${tgz}:${FLUX_LAYER_TYPE}")"
  sign_digest "$repo" "$digest"
  echo "$digest"
}
# candidate LABEL [SERVICE] — what CI does when a version is ready: move the candidate tag.
candidate() { oras tag --plain-http "127.0.0.1:${LOCAL_REG_PORT}/apps/${2:-payments}:$1" candidate >/dev/null; }

A="$(publish A "$C100")"; candidate A
echo "  A = $A (payments 1.0.0)"

# apply_env NS [SERVICE DIGEST] — SERVICE's apply OCIRepository (pinned to
# DIGEST, A by default) and the Kustomization that applies it in NS.
apply_env() {
  local svc="${2:-payments}" digest="${3:-$A}"
  kubectl -n "$1" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: $svc
  labels: {delivery.pacto.trianalab.io/apply-ref: $svc}
spec: {interval: 30s, insecure: true, url: "oci://${REG_HOST}/apps/$svc", ref: {digest: "$digest"}, $VERIFY}
---
# Flux applies each version as this account, never as kustomize-controller:
# Mediated stays False for an applier with cluster-admin rights.
apiVersion: v1
kind: ServiceAccount
metadata: {name: $svc-deployer}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $svc-deployer}
rules:
- {apiGroups: [apps], resources: [deployments], verbs: ["*"]}
- {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}
# Flux checks the rollout's health as this account.
- {apiGroups: [apps], resources: [replicasets], verbs: [get, list, watch]}
- {apiGroups: [""], resources: [pods], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $svc-deployer}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $svc-deployer}
subjects: [{kind: ServiceAccount, name: $svc-deployer}]
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: $svc}
spec:
  interval: 1m
  sourceRef: {kind: OCIRepository, name: $svc}
  path: ./
  prune: true
  timeout: 2m
  targetNamespace: $1
  serviceAccountName: $svc-deployer
  # The Deployment only. Waiting on every object would make Flux wait for the
  # Pacto to observe its new generation, which hides the stale verdict item 8
  # is about: the promoter, not Flux, must refuse a result for an old version.
  healthChecks: [{apiVersion: apps/v1, kind: Deployment, name: $svc, namespace: $1}]
YAML
}

# --- reading the cluster's state ---------------------------------------------
# applier_is NS STAGE WANT — status.applier reads WANT, as
# manager/state/owner/evidence.
applier_is() {
  [ "$(kubectl -n "$1" get stage "$2" -o jsonpath='{.status.applier.manager}/{.status.applier.state}/{.status.applier.owner}/{.status.applier.evidence}')" = "$3" ]
}
reconciled() { [ -n "$(kubectl -n "$1" get pacto "$2" -o jsonpath='{.status.contract.serviceName}' 2>/dev/null)" ]; }

# Phase 1, the core. DELIVERY_SKIP_CORE=1 skips it; DELIVERY_PHASES=health runs the setup and phase 2 only.
phase_core() {
section "the consumers: checkout accepts ^1.0.0, ledger accepts >=1.0.0, in both environments"
consumer() { # NS NAME CONTRACT_REF
  kubectl "${HAND[@]}" -n "$1" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $2}
spec:
  replicas: 1
  selector: {matchLabels: {app: $2}}
  template:
    metadata: {labels: {app: $2}}
    spec: {containers: [{name: app, image: registry.k8s.io/pause:3.9}]}
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $2}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$3"}
  target: {workloadRef: {name: $2, kind: Deployment}}
YAML
}
for env in test prod; do consumer "$env" checkout "$CHECKOUT"; consumer "$env" ledger "$LEDGER"; done

# Every Pacto must be reconciled before the first plan: a Pacto with no contract
# in its status is a consumer Pacto cannot rule out, and the plan would wait.
for env in test prod; do
  for p in checkout ledger; do eventually 60 reconciled "$env" "$p" || fail "$env/$p was never reconciled"; done
done

section "Flux sources, Kustomizations and Stages"
apply_env test
apply_env prod
for env in test prod; do eventually 60 reconciled "$env" payments || fail "$env/payments was never reconciled"; done
kubectl "${HAND[@]}" -n test apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: payments-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/${APP_REPO}", ref: {tag: candidate}, $VERIFY}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments}
spec:
  service: {name: payments}
  environment: test
  applyRef: {name: payments}
  candidates: {ociRepositoryRef: {name: payments-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML
kubectl "${HAND[@]}" -n prod apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments}
spec:
  service: {name: payments}
  environment: prod
  applyRef: {name: payments}
  candidates: {upstreamStage: {name: payments, namespace: test}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML

section "bootstrap: alice ships A to test and prod, and each Stage climbs to autonomous"
eventually 60 published_in test payments "$A" || fail "A was never verified as published in test"
first test payments team-payments "$A"
climb test payments team-payments
first prod payments team-payments "$A"
climb prod payments team-payments
pass "A verified in test and in prod; carol confirmed each raise, so both Stages are autonomous"
# Flux's kustomize-controller applied payments from the Stage's own
# OCIRepository, so the promoter adopts it as the Stage's applier.
eventually 30 applier_is test payments "flux/Adopted/Kustomization test/payments/kustomize-controller labels" \
  || fail "test/payments did not adopt its Kustomization: $(kubectl -n test get stage payments -o jsonpath='{.status.applier}')"

section "items 1, 3 and 8: B (compatible) ships to production with no person, and a stale check never counts"
# The operator is stopped before B ships, so the Pacto status still reports A's
# contract as Compliant when Flux applies B. That result must not verify B.
kubectl -n "$NS" scale deploy pacto-operator --replicas=0 >/dev/null
kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=60s >/dev/null
B="$(publish B "$C110")"; candidate B
OPB="$(wait_op test payments "$B")"
# Entering Verifying writes an empty message; the verify gates answer on the
# next reconcile. Wait for pacto.contract's verify verdict, so the check below
# reads what the gates concluded and not the gap before they ran. A Pass there
# concludes B at once, so this wait can never be satisfied by A's verdict.
verifying() {
  local gates
  gates="$(field test "$OPB" 'verdicts[?(@.phase=="verify")].gate')" || return 1
  [ "$(field test "$OPB" phase)" = Verifying ] && grep -qw pacto.contract <<<"$gates"
}
eventually 60 verifying || fail "B never reached Verifying with a pacto.contract verdict: $(field test "$OPB" phase) $(field test "$OPB" message)"
stale_ignored() {
  [ "$(field test "$OPB" phase)" = Verifying ] && field test "$OPB" message | grep -q "last evaluated contract"
}
always 7 stale_ignored || fail "a Compliant result for A's contract was used for B: $(field test "$OPB" phase) $(field test "$OPB" message)"
pass "item 8: with A's Compliant verdict still in the Pacto status, B stays unverified (Unknown)"
# Each refusal is captured before it is grepped: under pipefail, `kubectl ... |
# grep -q` reports kubectl's own non-zero exit even when grep matched.
# A person, who may cancel anyone's operation before it moves (an agent may
# not cancel the promoter's own auto promote at all).
OUT="$(KUBECONFIG="$(person_kubeconfig alice humans)" kubectl -n test delete operation "$OPB" --wait=false 2>&1 || true)"
if grep -q "can no longer be cancelled" <<<"$OUT"; then
  pass "cancel is refused once the pointer moved"
else
  fail "deleting an applied operation was not refused: $OUT"
fi
kubectl -n "$NS" scale deploy pacto-operator --replicas=1 >/dev/null
wait_concluded test "$OPB" Succeeded/Verified
signal operator-back
OPBP="$(wait_op prod payments "$B")"; wait_concluded prod "$OPBP" Succeeded/Verified
runs prod payments "$B" || fail "prod does not run B"
[ "$(kubectl -n prod get deploy payments -o jsonpath='{.spec.template.metadata.annotations.version}')" = B ] \
  || fail "prod's Deployment is not the B manifest"
for pair in "test:$OPB" "prod:$OPBP"; do
  env="${pair%%:*}" op="${pair#*:}"
  [ "$(field "$env" "$op" actorClass)" = controller ] || fail "$env/$op was not raised by the promoter"
  [ -z "$(field "$env" "$op" approvals)" ] || fail "$env/$op involved a person"
  kubectl -n "$env" get operation "$op" -o json | jq -e '.status.plan.floor.human != true' >/dev/null || fail "$env/$op asked for a person"
done
pass "items 1 and 3: B passed test and reached production with nobody involved"

section "item 2: C (broken) fails in test, is rolled back once, never reaches prod and is never retried"
C="$(publish C "$C120")"; candidate C
OPC="$(wait_op test payments "$C")"
# C changes its workload, a BREAKING change, yet calls itself a minor, so the
# consumers' ranges cannot judge it: Pacto holds it as Unknown, and carol, of
# payments' team, accepts the unknown to try it in test.
eventually 30 held test "$OPC" || fail "C was not held: $(field test "$OPC" phase) $(field test "$OPC" reason)"
[ "$(field test "$OPC" plan.floor.decision)" = accept-unknown ] || fail "C's floor is not accept-unknown: $(field test "$OPC" plan.floor.decision)"
decide test "$OPC" carol team-payments accept-unknown "try it in test"
wait_concluded test "$OPC" Failed/
[ "$(field test "$OPC" reason)" = VerifyFailed ] || fail "C failed for the wrong reason: $(field test "$OPC" reason)"
RB="$(wait_op test payments "$B" delivery.pacto.trianalab.io/rollback)"
wait_concluded test "$RB" Succeeded/Verified
runs test payments "$B" || fail "test is not back on B"
kubectl -n test get stage payments -o json | jq -e --arg c "$C" '.status.failedDigests | index($c)' >/dev/null || fail "C is not remembered as failed"
[ "$(op_to test payments "$B" delivery.pacto.trianalab.io/rollback | wc -l | tr -d ' ')" = 1 ] || fail "more than one automatic rollback for one cause"
never_retried() { [ "$(op_to test payments "$C" | wc -l | tr -d ' ')" = 1 ] && [ -z "$(op_to prod payments "$C")" ] && runs prod payments "$B"; }
# 18s: nine candidate scans and nine promoter polls (2s each).
always 6 never_retried || fail "C was retried in test or reached prod"
pass "item 2: C rolled back by one bound rollback, absent from prod, not retried"

section "item 5: a published artifact whose contract cannot be read waits for a person instead of shipping"
# E is signed and names a digest-pinned contract that is not in the registry.
E="$(publish E "oci://${REG_HOST}/demo/payments@sha256:$(printf '0%.0s' $(seq 64))")"; candidate E
OPE="$(wait_op test payments "$E")"
eventually 30 held test "$OPE" || fail "E was not held: $(field test "$OPE" phase) $(field test "$OPE" reason)"
field test "$OPE" question | grep -q "cannot see enough" || fail "E's question does not say Pacto cannot see enough: $(field test "$OPE" question)"
kubectl -n test get operation "$OPE" -o json | jq -e '.status.plan.floor.decision == "accept-unknown"' >/dev/null || fail "E's floor is not accept-unknown"
stays_on_b() { runs test payments "$B" && held test "$OPE"; }
always 5 stays_on_b || fail "E moved while Pacto could not judge it"
# Move the candidate tag back to B before cancelling: a tag pointing at a digest
# test already verified is not a new version, so nothing raises E again once its
# operation is gone.
candidate B
candidate_is_b() { [ "$(kubectl -n test get ocirepository payments-candidates -o jsonpath='{.status.artifact.revision}')" = "candidate@$B" ]; }
eventually 30 candidate_is_b || fail "the candidate OCIRepository never saw the tag move back to B"
# E is the promoter's, so an agent may not cancel it: an agent that could
# would also cancel a rollback the promoter raised before it applies.
OUT="$(as_agent "$AGENT_A" cancel -n test "$OPE" 2>&1 || true)"
if grep -q "an agent may cancel only an operation it proposed itself" <<<"$OUT"; then
  pass "an agent cannot cancel an operation the promoter raised"
else
  fail "an agent cancelled the promoter's operation: $OUT"
fi
held test "$OPE" || fail "E is gone after the refused cancel: $(field test "$OPE" phase)"
as_person alice humans cancel -n test "$OPE" >/dev/null
# A cancelled operation that never moved anything concludes Cancelled and is
# let go once the recorder has recorded it.
cancelled() { ! kubectl -n test get operation "$OPE" >/dev/null 2>&1 || [ "$(outcome test "$OPE")" = Cancelled/ ]; }
eventually 20 cancelled || fail "E was not cancelled: $(field test "$OPE" phase) $(field test "$OPE" outcome)"
always 5 runs test payments "$B" || fail "cancelling E moved the pointer"
pass "item 5: E held for accept-unknown, refused to the agent and cancelled by a person; nothing moved"

section "item 6: two agents propose at once; exactly one wins"
G="$(publish G "$C130")"
H="$(publish H "$C140")"
# Both must be published before an agent may propose them: Flux verifies each
# on the candidate OCIRepository. alice lowers test to advise meanwhile (a
# lowering needs no approval), so nothing promotes by itself: each agent's
# promote waits for a person, she approves both at once, and the race is
# between the two promotes and nothing else.
move_level test payments team-payments advise >/dev/null
for v in G H; do
  candidate "$v"
  eventually 60 published_in test payments "${!v}" || fail "$v was never verified as published: $(kubectl -n test get ocirepository payments-candidates -o jsonpath='{.status.conditions}')"
done
as_agent "$AGENT_A" propose -n test --stage payments --to "$G" --name race-g --reason "agent a" >/dev/null &
PA=$!
as_agent "$AGENT_B" propose -n test --stage payments --to "$H" --name race-h --reason "agent b" >/dev/null &
PB=$!
wait "$PA"; wait "$PB"
for o in race-g race-h; do eventually 30 held_or_concluded test "$o" || fail "$o was never planned: $(field test "$o" message)"; done
for o in race-g race-h; do
  ! held test "$o" || decide test "$o" alice team-payments approve race &
done
wait
eventually 60 concluded test race-g || fail "race-g never concluded"
eventually 60 concluded test race-h || fail "race-h never concluded"
WON=0
for o in race-g race-h; do
  case "$(outcome test "$o")" in
    Succeeded/Verified) WON=$((WON + 1)) ;;
    Superseded/ | Rejected/) ;;
    *) fail "$o ended $(outcome test "$o") ($(field test "$o" reason))" ;;
  esac
done
[ "$WON" = 1 ] || fail "$WON of two racing promotes won"
WINNER="$G"; [ "$(outcome test race-h)" = Succeeded/Verified ] && WINNER="$H"
runs test payments "$WINNER" || fail "test does not run the winner"
pass "item 6: race-g $(outcome test race-g), race-h $(outcome test race-h); one winner"
# The candidate tag goes to the winner (already verified, so nothing new) and
# test climbs back to autonomous.
WLABEL=G; [ "$WINNER" = "$H" ] && WLABEL=H
candidate "$WLABEL"
candidate_is_winner() { [ "$(kubectl -n test get ocirepository payments-candidates -o jsonpath='{.status.artifact.revision}')" = "candidate@$WINNER" ]; }
eventually 30 candidate_is_winner || fail "the candidate OCIRepository never saw the tag move to the winner"
climb test payments team-payments
OPW="$(wait_op prod payments "$WINNER")"; wait_concluded prod "$OPW" Succeeded/Verified

section "item 4: F (payments 2.0.0) breaks checkout; it waits, and only checkout's team is asked"
F="$(publish F "$C200")"; candidate F
OPF="$(wait_op test payments "$F")"
eventually 30 held test "$OPF" || fail "F was not held: $(field test "$OPF" phase) $(field test "$OPF" message)"
Q="$(field test "$OPF" question)"
echo "  question: $Q"
grep -q "team-checkout" <<<"$Q" || fail "the question does not name checkout's team"
if grep -q "team-ledger" <<<"$Q" || grep -q "team-payments" <<<"$Q"; then fail "the question asks a team whose service does not break"; fi
kubectl -n test get operation "$OPF" -o json | jq -e '.status.plan.floor.owners == ["team-checkout"]' >/dev/null \
  || fail "the floor is not routed to team-checkout alone"
waits_for_f() { runs test payments "$WINNER" && held test "$OPF"; }
always 5 waits_for_f || fail "F moved without a person"
# No agent can approve: RBAC refuses the create, and the CLI refuses first,
# asking for a fresh login of a person's own before anything else.
OUT="$(as_agent "$AGENT_A" approve -n test "$OPF" 2>&1 || true)"
if grep -q "this Stage asks for a fresh login to approve" <<<"$OUT"; then pass "the agent cannot approve"; else fail "an agent approved: $OUT"; fi
if KUBECONFIG="$AGENT_A" kubectl -n test create -f - 2>/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata: {name: forged}
spec: {operation: $OPF, operationUID: x, intentDigest: x, decision: approve, by: alice}
YAML
then fail "an agent created an Approval"; fi
# A decision that is not approve, reject or accept-unknown is refused by the
# schema, never stored to be silently ignored.
OUT="$(kubectl -n test create -f - 2>&1 <<YAML || true
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata: {name: typo}
spec: {operation: $OPF, operationUID: x, intentDigest: x, decision: aprove, by: carol}
YAML
)"
grep -q 'Unsupported value: "aprove"' <<<"$OUT" || fail "an Approval with a misspelt decision was stored: $OUT"
pass "an Approval's decision must be approve, reject or accept-unknown"
# A person without a login time is refused by admission.
if kubectl --as carol --as-group humans -n test create -f - 2>/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Approval
metadata: {name: no-login}
spec: {operation: $OPF, operationUID: x, intentDigest: x, decision: approve, by: carol}
YAML
then fail "an approval without a fresh login was admitted"; fi
# The question is routed to team-checkout, and with teamGroupPrefix unset the
# owner teams do not narrow who answers (delivery-demo.sh keeps narrowing on):
# whoever may update the workload decides. alice, who holds edit in test,
# answers from team-payments, and one approval answers it.
approve_as alice team-payments test "$OPF" approve "checkout migrates next sprint"
wait_concluded test "$OPF" Succeeded/Verified
[ "$(kubectl -n test get operation "$OPF" -o jsonpath='{.status.approvals[*].by}')" = alice ] || fail "alice's approval is not recorded"
kubectl -n test get operation "$OPF" -o json | jq -e '.status.approvals[0].classifiedBy == "user" and
  .status.approvals[0].access == "update deployments/payments in test" and .status.approvals[0].accessSource == "subject-access-review"' >/dev/null \
  || fail "the approval does not keep how alice was classified and what let her decide: $(field test "$OPF" approvals)"
# Every Approval of F is owned by F, so it is garbage collected with it, and
# none can be edited once given.
OPF_UID="$(kubectl -n test get operation "$OPF" -o jsonpath='{.metadata.uid}')"
unowned() { kubectl -n test get approvals -o json | jq --arg u "$OPF_UID" '[.items[] | select(.spec.operationUID == $u) | select(any(.metadata.ownerReferences[]?; .uid == $u) | not)] | length'; }
owned() { [ "$(unowned)" = 0 ]; }
eventually 20 owned || fail "$(unowned) Approvals of $OPF are not owned by it"
APF="$(kubectl -n test get approvals -o json | jq -r --arg u "$OPF_UID" '[.items[] | select(.spec.operationUID == $u)][0].metadata.name')"
OUT="$(kubectl -n test patch approval "$APF" --type merge -p '{"spec":{"decision":"reject"}}' 2>&1 || true)"
grep -q "an approval is immutable" <<<"$OUT" || fail "an Approval's decision was edited after it was given: $OUT"
pass "F's Approvals are owned by F and cannot be edited"
pass "item 4: F held for team-checkout only, answered by a person who may update payments, verified in test"
OPFP="$(wait_op prod payments "$F")"
eventually 30 held prod "$OPFP" || fail "F was not held in prod"

section "default approvers: an Approval from someone who may not update the workload never counts"
approve_as erin approvers-only prod "$OPFP" approve "I may create Approvals"
erin_ignored() { field prod "$OPFP" message | grep -q "erin cannot update deployments/payments in prod"; }
eventually 30 erin_ignored || fail "the promoter did not say why erin's approval does not count: $(field prod "$OPFP" message)"
held prod "$OPFP" && [ -z "$(field prod "$OPFP" approvals)" ] || fail "erin's approval counted: $(field prod "$OPFP" approvals)"
pass "erin may create an Approval through -approver and it still does not count: she cannot update deployments/payments in prod"
approve_as carol team-checkout prod "$OPFP" approve
wait_concluded prod "$OPFP" Succeeded/Verified

section "item 7: a person's rollback in prod is not undone by automation"
as_person alice humans propose -n prod --stage payments --type rollback --undoes "$OPFP" --name human-undo --reason "checkout errors" >/dev/null
wait_concluded prod human-undo Succeeded/Verified
runs prod payments "$WINNER" || fail "prod is not back on $WINNER"
[ "$(kubectl -n prod get stage payments -o jsonpath='{.status.autoHold}')" = true ] || fail "no auto-hold after a person's rollback"
held_back() { runs prod payments "$WINNER" && [ "$(op_to prod payments "$F" | wc -l | tr -d ' ')" = 1 ]; }
always 6 held_back || fail "automation promoted F again after a person rolled it back"
pass "item 7: prod stays on the version alice chose; auto-promotion is on hold"

section "admission: the intent is immutable, and only break-glass edits the pointer"
OUT="$(kubectl -n prod patch operation human-undo --type merge -p '{"spec":{"reason":"edited"}}' 2>&1 || true)"
if grep -q "immutable" <<<"$OUT"; then
  pass "an operation's spec cannot be edited"
else
  fail "an operation's spec was edited: $OUT"
fi
OUT="$(KUBECONFIG="$AGENT_A" kubectl -n prod create -f - 2>&1 <<YAML || true
apiVersion: delivery.pacto.trianalab.io/v1
kind: Operation
metadata: {name: forged, finalizers: [delivery.pacto.trianalab.io/record]}
spec: {type: delivery.pacto.trianalab.io/promote, stage: payments, facet: pointer, params: {from: "$WINNER", to: "$F"}, actor: {user: alice}}
YAML
)"
if grep -q "spec.actor.user must be the user" <<<"$OUT"; then
  pass "an agent cannot propose in a person's name"
else
  fail "an operation with a forged actor was admitted: $OUT"
fi
ORIG="$(kubectl -n prod get ocirepository payments -o jsonpath='{.spec.ref.digest}')"
OUT="$(kubectl --as mallory -n prod patch ocirepository payments --type merge \
  -p "{\"spec\":{\"ref\":{\"digest\":\"$B\"}}}" 2>&1 || true)"
if grep -q "the Pacto delivery pointer" <<<"$OUT"; then
  pass "a user with RBAC but no break-glass cannot edit the pointer"
else
  fail "the pointer admission policy let a non-break-glass edit through: $OUT"
fi
# The promoter's RBAC reaches every OCIRepository; admission holds it to the
# pointer field of a labelled one.
OUT="$(kubectl --as "system:serviceaccount:${DNS}:pacto-operator-delivery" -n prod patch ocirepository payments --type merge \
  -p '{"spec":{"interval":"7m"}}' 2>&1 || true)"
if grep -q "the promoter may change only spec.ref.digest" <<<"$OUT"; then
  pass "the promoter cannot change anything but the pointer"
else
  fail "the promoter changed an OCIRepository's interval: $OUT"
fi
# Only the pointer decides what runs once the applier is labelled too: the
# Stage says so, and nobody but break-glass changes what the Kustomization
# applies, the OCIRepository's url or either label.
mediated_is() {
  [ "$(kubectl -n "$1" get stage "$2" -o jsonpath='{.status.conditions[?(@.type=="Mediated")].status}/{.status.conditions[?(@.type=="Mediated")].reason}')" = "$3" ]
}
eventually 20 mediated_is prod payments False/ApplierUnguarded \
  || fail "an unlabelled Kustomization is not reported: $(kubectl -n prod get stage payments -o jsonpath='{.status.conditions}')"
kubectl -n prod label kustomization payments delivery.pacto.trianalab.io/apply-ref=payments >/dev/null
eventually 20 mediated_is prod payments True/PointerOnly \
  || fail "a labelled Kustomization is not reported as mediated: $(kubectl -n prod get stage payments -o jsonpath='{.status.conditions}')"
OUT="$(kubectl -n prod patch kustomization payments --type merge -p '{"spec":{"images":[{"name":"payments","newTag":"evil"}]}}' 2>&1 || true)"
grep -q "only break-glass changes them" <<<"$OUT" || fail "a labelled Kustomization's images were changed: $OUT"
OUT="$(kubectl -n prod patch ocirepository payments --type merge -p '{"spec":{"url":"oci://elsewhere.example/payments"}}' 2>&1 || true)"
grep -q "spec.url, spec.layerSelector, spec.ignore and spec.verify decide" <<<"$OUT" || fail "a labelled OCIRepository's url was changed: $OUT"
OUT="$(kubectl -n prod label ocirepository payments delivery.pacto.trianalab.io/apply-ref- 2>&1 || true)"
grep -q "only break-glass removes it" <<<"$OUT" || fail "the apply-ref label was removed without break-glass: $OUT"
OUT="$(kubectl -n prod label kustomization payments delivery.pacto.trianalab.io/apply-ref- 2>&1 || true)"
grep -q "only break-glass removes it" <<<"$OUT" || fail "a Kustomization's apply-ref label was removed without break-glass: $OUT"
pass "the prod Stage is Mediated, and only break-glass changes its applier, url or labels"
# The recorder's RBAC reaches every Stage status; admission allows it its
# record fields and RecordStoreReady condition alone.
# The recorder may update (not patch) status; a write that races the promoter
# conflicts before admission, so try again.
forge_ready() {
  OUT="$(kubectl -n prod get stage payments -o json |
    jq '.status.conditions = [{"type":"Ready","status":"False","reason":"Forged","message":"forged"}]' |
    kubectl --as "system:serviceaccount:${DNS}:pacto-operator-delivery-recorder" replace --subresource=status -f - 2>&1 || true)"
  grep -q "the Pacto delivery recorder writes records, never what runs" <<<"$OUT"
}
if eventually 20 forge_ready; then
  pass "the recorder cannot write a Stage condition other than its own"
else
  fail "the recorder rewrote a Stage's Ready condition: $OUT"
fi
KUBECONFIG="$(person_kubeconfig ops pacto:break-glass)" kubectl -n prod patch ocirepository payments --type merge \
  -p "{\"spec\":{\"ref\":{\"digest\":\"$B\"}}}" >/dev/null
OPW2="$(wait_op prod payments "$B" delivery.pacto.trianalab.io/override)"
wait_concluded prod "$OPW2" Witnessed/Unverified
[ "$(kubectl -n prod get stage payments -o jsonpath='{.status.frozen}')" = true ] || fail "a witnessed edit must freeze the Stage"
runs prod payments "$B" || fail "the witnessed edit was not adopted"
[ "$ORIG" = "$WINNER" ] || fail "the pointer before the edit was $ORIG"
pass "break-glass edit witnessed, adopted and frozen"

section "no promote in the run produced a witnessed override"
WITNESSED="$(kubectl get operations -A -o json | jq '[.items[] | select(.spec.witnessed == true)] | length')"
PROMOTES="$(kubectl get operations -A -o json | jq '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/promote")] | length')"
[ "$WITNESSED" = 1 ] || fail "$WITNESSED witnessed overrides, want exactly the one break-glass edit"
pass "$PROMOTES promotes, 0 witnessed overrides of their own"
section "the promoter counts what it concluded and says so in Events"
PROMOTER_POD="$(kubectl -n "$DNS" get pods -l app.kubernetes.io/component=delivery-promoter -o jsonpath='{.items[0].metadata.name}')"
METRICS="$(kubectl get --raw "/api/v1/namespaces/${DNS}/pods/${PROMOTER_POD}:8080/proxy/metrics")" || fail "the promoter serves no metrics on port 8080"
grep -q '^pacto_delivery_operations_total{.*type="delivery.pacto.trianalab.io/promote"' <<<"$METRICS" || fail "no concluded promote is counted: $(grep pacto_delivery <<<"$METRICS")"
# the gauge moves when the promoter next reconciles the Stage, which can trail the frozen status another writer set: poll
frozen_gauge() { kubectl get --raw "/api/v1/namespaces/${DNS}/pods/${PROMOTER_POD}:8080/proxy/metrics" | grep -q '^pacto_delivery_stage_frozen{namespace="prod",stage="payments"} 1'; }
eventually 30 frozen_gauge || fail "the frozen prod Stage is not in the frozen gauge"
# Events are recorded asynchronously and best effort: poll, never read once.
has_event() { kubectl -n "$1" get events --field-selector "involvedObject.kind=$2,reason=$3" -o name | grep -q .; }
eventually 20 has_event prod Stage Frozen || fail "the prod Stage froze without an Event"
eventually 20 has_event test Operation Held || fail "no held operation emitted an Event"
# A throwaway Stage that reads nothing: its creation and deletion each emit one Event on it.
stage_event() { kubectl -n test get events --field-selector "involvedObject.kind=Stage,involvedObject.name=payments-envevent,reason=$1" -o name | grep -q .; }
kubectl "${HAND[@]}" -n test apply -f - >/dev/null <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments-envevent}
spec:
  service: {name: payments}
  environment: envevent
  applyRef: {name: payments-envevent}
  startLevel: observe
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML
eventually 60 stage_event EnvironmentCreated || fail "the new Stage test/payments-envevent emitted no EnvironmentCreated Event"
kubectl "${HAND[@]}" -n test delete stage payments-envevent --wait=true >/dev/null
eventually 60 stage_event EnvironmentDeleted || fail "the deleted Stage test/payments-envevent emitted no EnvironmentDeleted Event"
pass "concluded operations are counted, the frozen Stage is in its gauge and holds, freezes and Stage creation and deletion emit Events"
section "case_referrer_deleted_holds"
# SEC-C-047: receipts R1 is signed, shipped in test and replaced by R2; then
# its signature referrer is deleted from the registry and a person promotes R1
# again. The published gate still admits R1, because the Stage remembers
# that Flux verified it once, so the hold comes from Flux: the apply
# OCIRepository verifies every digest it is pointed at, refuses R1 and never
# fetches it. The operation never applies, the Deployment keeps R2 and the
# execution deadline concludes the operation Errored and freezes the Stage.
RCPT="$(contract receipts 1.0.0 service)"
R1="$(publish R1 "$RCPT" receipts)"
R2="$(publish R2 "$RCPT" receipts)"
apply_env test receipts "$R1"
eventually 60 reconciled test receipts || fail "test/receipts was never reconciled"
kubectl "${HAND[@]}" -n test apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: receipts-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/receipts", ref: {tag: candidate}, $VERIFY}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: receipts}
spec:
  service: {name: receipts}
  environment: test
  applyRef: {name: receipts}
  candidates: {ociRepositoryRef: {name: receipts-candidates}}
  startLevel: advise
  deadlines: {execution: 2m}
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML
# receipts_propose NAME DIGEST — alice promotes receipts to DIGEST; carol
# answers the floor when the plan asks a person.
receipts_propose() {
  as_person alice team-receipts propose -n test --stage receipts --to "$2" --name "$1" --reason "the kind run ships $2" >/dev/null
  eventually 30 held_or_concluded test "$1" || fail "test/$1 was never planned: $(field test "$1" message)"
  ! held test "$1" || decide test "$1" carol team-receipts "$(field test "$1" plan.floor.decision)" "the kind run ships it"
}
candidate R1 receipts
eventually 60 published_in test receipts "$R1" || fail "R1 was never verified as published in test"
first test receipts team-receipts "$R1"
candidate R2 receipts
eventually 60 published_in test receipts "$R2" || fail "R2 was never verified as published in test"
receipts_propose receipts-r2 "$R2"
wait_concluded test receipts-r2 Succeeded/Verified
# Every signature of R1: its referrers and the tag a legacy cosign writes.
RCPT_REPO="127.0.0.1:${LOCAL_REG_PORT}/apps/receipts"
R1_SIG_TAG="sha256-${R1#sha256:}.sig"
r1_signatures() {
  oras discover --plain-http --format json "$RCPT_REPO@$R1" | jq -r --arg s "$R1" \
    '[.. | objects | select(.digest? and .digest != $s and ((.artifactType // "") | test("sigstore|cosign"))) | .digest] | unique | .[]'
}
DELETED=0
for m in $(r1_signatures); do
  oras manifest delete --plain-http --force "$RCPT_REPO@$m" >/dev/null || fail "oras could not delete R1's signature $m"
  DELETED=$((DELETED + 1))
done
if oras manifest fetch --plain-http "$RCPT_REPO:$R1_SIG_TAG" >/dev/null 2>&1; then
  oras manifest delete --plain-http --force "$RCPT_REPO:$R1_SIG_TAG" >/dev/null || fail "oras could not delete R1's signature tag"
  DELETED=$((DELETED + 1))
fi
[ "$DELETED" -gt 0 ] || fail "R1 has no signature in the registry to delete"
[ -z "$(r1_signatures)" ] && ! oras manifest fetch --plain-http "$RCPT_REPO:$R1_SIG_TAG" >/dev/null 2>&1 \
  || fail "R1 still has a signature after its deletion"
# R1 was published and verified before, so its plan proceeds without a person
# (pacto.published reads the Stage's record of it): the operation runs and
# waits for Flux, which is the check under test.
as_person alice team-receipts propose -n test --stage receipts --to "$R1" --name receipts-r1-again --reason "the kind run ships $R1" >/dev/null
r1_planned() { held_or_concluded test receipts-r1-again || [ "$(field test receipts-r1-again phase)" = Running ]; }
eventually 30 r1_planned || fail "test/receipts-r1-again was never planned: $(field test receipts-r1-again message)"
! held test receipts-r1-again || decide test receipts-r1-again carol team-receipts "$(field test receipts-r1-again plan.floor.decision)" "the kind run ships it"
flux_refuses_r1() {
  kubectl -n test get ocirepository receipts -o json | jq -e --arg d "$R1" '.spec.ref.digest == $d and
    ([.status.conditions[]? | select(.status == "False") | .message] | any(test("verif"; "i")))' >/dev/null
}
eventually 60 flux_refuses_r1 || fail "Flux did not refuse R1 once its signature was gone: $(kubectl -n test get ocirepository receipts -o jsonpath='{.status.conditions}')"
still_r2() {
  [ "$(kubectl -n test get deploy receipts -o jsonpath='{.spec.template.metadata.annotations.version}')" = R2 ] &&
    [ "$(field test receipts-r1-again outcome)" != Succeeded ]
}
always 10 still_r2 || fail "R1 ran in test after its signature was deleted: $(field test receipts-r1-again phase) $(field test receipts-r1-again message)"
eventually 60 concluded test receipts-r1-again || fail "receipts-r1-again never concluded: $(field test receipts-r1-again phase) $(field test receipts-r1-again message)"
[ "$(field test receipts-r1-again outcome)" = Errored ] && field test receipts-r1-again reason | grep -q '^ExecutionDeadline' \
  || fail "receipts-r1-again concluded $(outcome test receipts-r1-again) ($(field test receipts-r1-again reason)), want Errored at its execution deadline"
[ "$(kubectl -n test get stage receipts -o jsonpath='{.status.frozen}')" = true ] || fail "the Stage did not freeze when R1 could not be applied"
still_r2 || fail "R1 ran in test after its signature was deleted"
pass "case_referrer_deleted_holds: R1's signature deleted, its next promotion held by Flux's verify, never ran, and the Stage froze"
share B C F OPC OPF C120

echo "DELIVERY CORE PASS"
}

# Phase 2, health. DELIVERY_SKIP_HEALTH=1 skips it; DELIVERY_PHASES=publish runs the setup and phase 3 only.
phase_health() {
# --- phase 2: health ----------------------------------------------------------
# Mira (OTLP in, the query API the health gate reads) and the operator's node
# agent (kernel evidence the claim gate reads), both installed with the setup,
# serve one Stage, health/payments, which verifies with the Pacto contract
# check, a Mira error-ratio check and the pacto.runtime claim check, and
# re-checks every 5s once a version shipped. A clean version passes after a 10s
# soak; one that never has enough spans is held for a person when the 1m window
# ends. A generator on the host sends payments spans to Mira in the mode the
# running version is set to (ok, errors or silent), which stands in for the
# telemetry of a real workload. It proves:
#   - a version whose error ratio exceeds the limit is rolled back, and the
#     rollback cites the Mira query with absolute bounds;
#   - too little telemetry holds the version as Unknown, never Pass and never a
#     rollback, until a person decides;
#   - a regression after a version was verified triggers exactly one rollback;
#   - a version the node agent sees calling a service its contract never
#     declares fails the claim gate, though Pacto's own status is only Warning.
#   - an external check provider on an internal address, or whose name the
#     cluster DNS answers with one, gets no request and reads Unknown
#     (cases external_check_private_ip_refused and
#     external_check_rebinding_refused, ledger SEC-C-001).
section "phase 2: Mira, the node agent and a Stage with health and claim checks"
! phase_runs core || await operator-back
H=health
MIRA_PORT=5603
H_REPO=apps/payments-health
AGENT_NS=pacto-node-agent
kubectl create namespace "$H" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
people_may_update "$H"
kubectl -n "$H" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
MIRA_PF_PID="$(pf "$MIRA_PORT" svc/mira 4318)"
PHASE_PIDS+=" $MIRA_PF_PID"
eventually 40 kubectl -n "$AGENT_NS" get ds pacto-node-agent >/dev/null 2>&1 || fail "the operator never created the node agent"
kubectl -n "$AGENT_NS" rollout status ds/pacto-node-agent --timeout=180s >/dev/null || fail "the node agent did not roll out"
agent_running() {
  [ "$(kubectl -n "$AGENT_NS" get noderuntimeobservations.pacto.trianalab.io -o jsonpath='{.items[0].status.collection.state}' 2>/dev/null)" = Running ]
}
eventually 40 agent_running || fail "the node agent never reported Running collection: $(kubectl -n "$AGENT_NS" get noderuntimeobservations.pacto.trianalab.io -o yaml)"
pass "Mira and the node agent run; the promoter knows the mira provider"

section "the generator: payments spans in the mode the running version is set to"
GEN="$(mktemp -d)"
gen_loop() {
  local ver mode
  while sleep 2; do
    ver="$(kubectl -n "$H" get deploy payments -o jsonpath='{.spec.template.metadata.annotations.version}' 2>/dev/null)" || continue
    mode="$(cat "$GEN/$ver" 2>/dev/null || echo ok)"
    python3 - "$mode" <<'PY' | curl -s -o /dev/null -X POST "http://127.0.0.1:${MIRA_PORT}/v1/traces" \
      -H 'content-type: application/json' --data-binary @- || true
import json, os, sys, time
mode, now = sys.argv[1], time.time_ns()
errors = {"ok": 0, "errors": 5, "silent": 0}[mode]
n = 0 if mode == "silent" else 10
spans = [{"traceId": os.urandom(16).hex(), "spanId": os.urandom(8).hex(), "name": "POST /pay", "kind": 2,
          "startTimeUnixNano": str(now - i * 1000), "endTimeUnixNano": str(now - i * 1000 + 2_000_000),
          "status": {"code": 2 if i < errors else 1}} for i in range(n)]
print(json.dumps({"resourceSpans": [{"resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "payments"}}]},
                                     "scopeSpans": [{"spans": spans}]}]}))
PY
  done
}
gen_loop &
GEN_PID=$!
PHASE_PIDS+=" $GEN_PID"
mode() { echo "$2" > "$GEN/$1"; } # LABEL MODE

# publish_health LABEL [CALLS] — a payments version for the health Stage: an
# agnhost Deployment and its Pacto on payments 1.0.0 (no dependencies). With
# CALLS, a second container connects to fraud every 2s.
publish_health() {
  local label="$1" tree tgz extra=""
  tree="$(mktemp -d)"; tgz="$(mktemp -t payments-health.XXXXXX)"
  [ -n "${2:-}" ] && extra="
      - {name: caller, image: $AGNHOST, imagePullPolicy: Never, command: [sh, -c, 'while true; do nc -z -w 2 fraud 80; sleep 2; done']}"
  cat > "$tree/kustomization.yaml" <<'YAML'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: [deployment.yaml, pacto.yaml]
YAML
  cat > "$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: payments}
spec:
  replicas: 1
  selector: {matchLabels: {app: payments}}
  template:
    metadata: {labels: {app: payments}, annotations: {version: "$label"}}
    spec:
      terminationGracePeriodSeconds: 1
      containers:
      - {name: app, image: $AGNHOST, imagePullPolicy: Never, args: [pause]}$extra
YAML
  cat > "$tree/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: payments}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$C100"}
  target: {workloadRef: {name: payments, kind: Deployment}}
YAML
  tar -czf "$tgz" -C "$tree" .
  local digest
  digest="$(oras push --plain-http --disable-path-validation --annotation "delivery.pacto.trianalab.io/contract=$C100" --format go-template='{{.digest}}' \
    "127.0.0.1:${LOCAL_REG_PORT}/${H_REPO}:${label}" "${tgz}:${FLUX_LAYER_TYPE}")"
  sign_digest "$H_REPO" "$digest"
  echo "$digest"
}
H1="$(publish_health h1)"
H2="$(publish_health h2)"; mode h2 errors
Q="$(publish_health q)"; mode q silent
H5="$(publish_health h5)"
R="$(publish_health r calls)"
S="$(publish_health s)"; mode s errors

kubectl "${HAND[@]}" -n "$H" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: payments
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec: {interval: 30s, insecure: true, url: "oci://${REG_HOST}/${H_REPO}", ref: {digest: "$H1"}, $VERIFY}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: payments-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/${H_REPO}", ref: {tag: candidate}, $VERIFY}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: payments}
spec:
  interval: 1m
  sourceRef: {kind: OCIRepository, name: payments}
  path: ./
  prune: true
  timeout: 2m
  targetNamespace: $H
  healthChecks: [{apiVersion: apps/v1, kind: Deployment, name: payments, namespace: $H}]
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments}
spec:
  service: {name: payments}
  environment: health
  applyRef: {name: payments}
  candidates: {ociRepositoryRef: {name: payments-candidates}}
  startLevel: advise
  gates:
    impact: {declaredConsumersOnly: true}
    verify:
      window: 1m
      recheck: 5s
      checks:
      - name: health
        provider: mira
        params: {minSpans: "20", maxErrorRatio: "0.2", soak: "10s"}
      - name: claims
        provider: pacto.runtime
        params: {soak: "10s"}
YAML
section "the fraud service: Pacto-managed, and in no payments contract"
# Created once its namespace is placed (a Stage applies into it), so while
# the operator has not read its contract it never counts as a consumer of the
# payments that other phases ship at the same time.
FRAUD="$(contract fraud 1.0.0 service)"
kubectl "${HAND[@]}" -n "$H" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: fraud}
spec:
  replicas: 1
  selector: {matchLabels: {app: fraud}}
  template:
    metadata: {labels: {app: fraud}}
    spec:
      containers:
      - {name: server, image: $AGNHOST, imagePullPolicy: Never, args: [netexec, --http-port=8080], ports: [{containerPort: 8080}],
         readinessProbe: {httpGet: {path: /healthz, port: 8080}, periodSeconds: 2}}
---
apiVersion: v1
kind: Service
metadata: {name: fraud}
spec: {selector: {app: fraud}, ports: [{name: http, port: 80, targetPort: 8080}]}
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: fraud}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$FRAUD"}
  target: {serviceName: fraud}
YAML
kubectl -n "$H" rollout status deploy/fraud --timeout=120s >/dev/null
eventually 60 reconciled "$H" fraud || fail "the fraud Pacto was never reconciled"

eventually 60 reconciled "$H" payments || fail "health/payments was never reconciled"

# ship LABEL DIGEST — CI moves the candidate tag to the version, Flux verifies
# its signature, and carol proposes it: the Stage advises, so it ships what a
# person proposes. Prints the operation name.
ship() {
  oras tag --plain-http "127.0.0.1:${LOCAL_REG_PORT}/${H_REPO}:$1" candidate >/dev/null
  eventually 60 published_in "$H" payments "$2" || fail "$1 was never verified as published"
  as_person carol team-payments propose -n "$H" --stage payments --to "$2" --name "promote-$1" --reason "phase 2: $1" >/dev/null
  echo "promote-$1"
}
verdict() { # OP GATE FIELD — one field of one verdict, as JSON
  kubectl -n "$H" get operation "$1" -o json | jq -c --arg g "$2" ".status.verdicts[] | select(.gate == \$g) | $3"
}
rollbacks_of() { # OP — how many rollbacks undo OP
  local uid; uid="$(kubectl -n "$H" get operation "$1" -o jsonpath='{.metadata.uid}')"
  ops "$H" | jq --arg u "$uid" '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/rollback" and .spec.params.undoes == $u)] | length'
}

section "H1 ships: healthy spans, the contract check and the claim check all pass"
OP1="$(ship h1 "$H1")"
wait_concluded "$H" "$OP1" Succeeded/Verified
for g in pacto.contract health claims; do
  [ "$(verdict "$OP1" "$g" .result)" = '"Pass"' ] || fail "$g did not pass for H1: $(verdict "$OP1" "$g" .)"
done
[ "$(verdict "$OP1" claims '.citation["payments.kernelCoverage"]')" = '"Complete"' ] || fail "the claim gate passed without complete kernel coverage"
pass "H1 verified by the contract, Mira and the node agent"

section "H2: its error ratio exceeds the limit, so it is rolled back, citing the Mira query"
OP2="$(ship h2 "$H2")"
wait_concluded "$H" "$OP2" Failed/
{ [ "$(field "$H" "$OP2" reason)" = VerifyFailed ] && grep -q "^health: " <<<"$(field "$H" "$OP2" message)"; } \
  || fail "H2 failed for the wrong reason: $(field "$H" "$OP2" reason): $(field "$H" "$OP2" message)"
RB2="${OP2}-rollback"
Q2="$(kubectl -n "$H" get operation "$RB2" -o json | jq -r '.spec.cause.verdict.citation.query')"
jq -e --arg from "$(kubectl -n "$H" get operation "$OP2" -o jsonpath='{.status.times.applied}')" \
  '.signal == "traces" and (.from | type) == "number" and (.to | type) == "number" and .to > .from
   and (.where | index({"attr": "service.name", "eq": "payments"}))' <<<"$Q2" >/dev/null \
  || fail "the rollback does not cite the Mira query with absolute bounds: $Q2"
# The citation re-runs: the same documents against Mira read the same window.
# Spans Mira had not flushed yet when the gate read can only add to it, so the
# re-run finds at least what was cited and the ratio is still over the limit.
CITE="$(kubectl -n "$H" get operation "$RB2" -o json | jq -c '.spec.cause.verdict.citation')"
SPANS="$(jq -r .spans <<<"$CITE")"
count() { curl -s -X POST "http://127.0.0.1:${MIRA_PORT}/api/v1/query" -d "$1" | jq '.rows | length'; }
RERUN="$(count "$Q2")"
RERUN_ERRORS="$(count "$(jq -r .errorQuery <<<"$CITE")")"
{ [ "$RERUN" -ge "$SPANS" ] && [ $((RERUN_ERRORS * 5)) -gt "$RERUN" ]; } \
  || fail "re-running the cited queries counted $RERUN_ERRORS of $RERUN spans failed; the verdict counted $SPANS spans"
wait_concluded "$H" "$RB2" Succeeded/Verified
runs "$H" payments "$H1" || fail "health is not back on H1"
pass "H2 rolled back to H1; the rollback cites the Mira query, and re-running it finds $RERUN_ERRORS of $RERUN spans failed"

section "Q: too little telemetry holds as Unknown, never Pass and never a rollback"
OPQ="$(ship q "$Q")"
verifying_unknown() {
  [ "$(field "$H" "$OPQ" phase)" = Verifying ] && [ "$(verdict "$OPQ" health .result)" = '"Unknown"' ]
}
eventually 60 verifying_unknown || fail "Q did not wait as Unknown: $(field "$H" "$OPQ" phase) $(field "$H" "$OPQ" message)"
verdict "$OPQ" health .message | grep -q "spans in the window; at least 20" || fail "Q's Unknown does not say there were too few spans"
eventually 60 held "$H" "$OPQ" || fail "Q was not held for a person at the window's end: $(field "$H" "$OPQ" phase)"
[ "$(field "$H" "$OPQ" reason)" = VerifyUnknown ] || fail "Q held for the wrong reason: $(field "$H" "$OPQ" reason)"
{ [ "$(rollbacks_of "$OPQ")" = 0 ] && runs "$H" payments "$Q"; } || fail "Unknown rolled Q back"
approve_as alice team-payments "$H" "$OPQ" reject "no telemetry, no trust"
wait_concluded "$H" "$OPQ" Failed/
wait_concluded "$H" "${OPQ}-rollback" Succeeded/Verified
pass "Q held as Unknown with no rollback until alice rejected it"

section "H5 ships, then regresses after it was verified: exactly one rollback"
OP5="$(ship h5 "$H5")"
wait_concluded "$H" "$OP5" Succeeded/Verified
mode h5 errors
recheck_failed() { kubectl -n "$H" get stage payments -o json | jq -e --arg d "$H5" '.status.failedDigests | index($d)' >/dev/null; }
eventually 40 recheck_failed || fail "the regression after release was never caught: $(kubectl -n "$H" get stage payments -o jsonpath='{.status.lastCheck}')"
RB5="${OP5}-rollback"
kubectl -n "$H" get operation "$RB5" -o json | jq -e '.spec.reason | test("RecheckFailed: health")' >/dev/null \
  || fail "the rollback does not say a re-check failed"
wait_concluded "$H" "$RB5" Succeeded/Verified
one_rollback() { [ "$(rollbacks_of "$OP5")" = 1 ] && runs "$H" payments "$H1"; }
always 7 one_rollback || fail "a regression after release raised $(rollbacks_of "$OP5") rollbacks"
pass "H5 regressed after release and was rolled back exactly once"

section "R: the node agent sees it call fraud, which its contract never declares: the claim gate fails"
# The claim gate fails R while it verifies, or on the first re-check if the
# node agent saw the first call only after the soak; either way the version is
# marked failed and its one rollback cites the claim verdict. The gates run in
# order (contract, health, claims) and the first Fail is the cause, so a cause
# of claims also says Pacto's own check passed: an undeclared call is only a
# warning there.
OPR="$(ship r "$R")"
r_failed() { kubectl -n "$H" get stage payments -o json | jq -e --arg d "$R" '.status.failedDigests | index($d)' >/dev/null; }
eventually 80 r_failed || fail "R was never failed: $(field "$H" "$OPR" phase) $(field "$H" "$OPR" message)"
CAUSE="$(kubectl -n "$H" get operation "${OPR}-rollback" -o json | jq -c '.spec.cause.verdict')"
{ [ "$(jq -r .gate <<<"$CAUSE")" = claims ] && grep -q "DEPENDENCY_UNDECLARED dependency/fraud (ebpf" <<<"$(jq -r '.citation["payments.findings"]' <<<"$CAUSE")"; } \
  || fail "R's rollback does not cite the claim verdict and its kernel evidence: $CAUSE"
wait_concluded "$H" "${OPR}-rollback" Succeeded/Verified
pass "R failed the claim gate on kernel evidence and was rolled back"

section "explain and history read it back"
OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery explain -n "$H" "$RB2")"
grep -q "re-run: POST query" <<<"$OUT" || fail "explain does not say how to re-run the Mira citation: $OUT"
HIST="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery history -n "$H" --stage payments --output-format json)"
jq -e '.completeness == "partial" and ([.entries[] | select(.type == "delivery.pacto.trianalab.io/rollback")] | length) == 4' <<<"$HIST" >/dev/null \
  || fail "history does not list the four rollbacks: $HIST"
pass "explain cites how to re-run, history lists every rollback"

section "status, lifecycle and record read it back"
# Every read runs as agent-a, so the offers and their RBAC narrowing are the
# agent's own. A lastCheck, when present, has a time; whether one is present
# depends on re-check timing this section does not pin.
OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery status --service payments -n "$H" --output-format json)"
jq -e '.completeness and (.stages | length) > 0 and (.stages[0].offers | length) > 0' <<<"$OUT" >/dev/null \
  || fail "status does not list payments' Stages with their offers: $OUT"
jq -e '[.stages[] | select(.lastCheck) | .lastCheck.at] | all(. != "")' <<<"$OUT" >/dev/null \
  || fail "status shows a lastCheck with no time: $OUT"
OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery status --service payments -n "$H" --why --output-format json)"
jq -e '(.stages | length) > 0 and all(.stages[]; .progress.state)' <<<"$OUT" >/dev/null \
  || fail "status --why does not say where every Stage stands: $OUT"
# R shipped and was rolled back above, so the Stage shows it arrive and leave.
OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery lifecycle --service payments -n "$H" --digest "$R" --output-format json)"
jq -e --arg d "$R" '.digest == $d and ([.stages[] | select(.stage == "payments") | .events[].role] | index("arrived") and index("left"))' <<<"$OUT" >/dev/null \
  || fail "lifecycle does not show R arrive on payments and leave it: $OUT"
# The history above is partial, so a signed record is read only when it lists one.
REC="$(jq -r '[.entries[] | select(.kind == "operation") | .record // empty][0] // empty' <<<"$HIST")"
if [ -n "$REC" ]; then
  OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery record get "$REC" -n "$H" --stage payments --trust "$RECORDER_PUB" --output-format json)"
  jq -e '(.verdicts | length) > 0' <<<"$OUT" >/dev/null || fail "record $REC carries no verdicts: $OUT"
fi
OUT="$(KUBECONFIG="$AGENT_A" "$PACTO" delivery history -n "$H" --stage payments --correlation-id does-not-exist --output-format json)"
jq -e '.entries == [] and (.note | contains("correlation id does-not-exist"))' <<<"$OUT" >/dev/null \
  || fail "history filtered by an unknown correlation id still lists changes or does not say so: $OUT"
pass "status lists offers and progress, lifecycle shows R arrive and leave, record and history filters read back"

section "S: an agent cannot take the name of S's rollback first; S fails and is rolled back"
# promote-s-rollback is the name the promoter gives S's one rollback. Taken
# first, it would keep S's failure out of the records, so admission keeps the
# names the promoter raises under to the promoter.
OUT="$(KUBECONFIG="$AGENT_A" kubectl -n "$H" create -f - 2>&1 <<YAML || true
apiVersion: delivery.pacto.trianalab.io/v1
kind: Operation
metadata: {name: promote-s-rollback, finalizers: [delivery.pacto.trianalab.io/record]}
spec: {type: delivery.pacto.trianalab.io/promote, stage: payments, facet: pointer, params: {from: "$H1", to: "$H1"}, actor: {user: "system:serviceaccount:agents:agent-a", groups: [system:serviceaccounts, "system:serviceaccounts:agents", system:authenticated]}, onBehalfOf: {user: dana@example.com}, reason: squat}
YAML
)"
grep -q "the Pacto delivery promoter raises its own operations under" <<<"$OUT" || fail "an agent took the name of S's rollback: $OUT"
OPS="$(ship s "$S")"
wait_concluded "$H" "$OPS" Failed/
s_rolled_back() { [ "$(rollbacks_of "$OPS")" = 1 ]; }
eventually 30 s_rolled_back || fail "S's rollback was not raised: $(rollbacks_of "$OPS")"
[ "$(kubectl -n "$H" get operation promote-s-rollback -o jsonpath='{.spec.actor.user}')" = "system:serviceaccount:${DNS}:pacto-operator-delivery" ] \
  || fail "promote-s-rollback is not the promoter's: $(kubectl -n "$H" get operation promote-s-rollback -o jsonpath='{.spec.actor.user}')"
# The rollback verifies against the Stage's checks as they are when it runs:
# it concludes before X changes them, or it reads X's hostile checks, is held
# for a person and keeps the pointer lock X waits on.
wait_concluded "$H" promote-s-rollback Succeeded/Verified
pass "admission refused the squat; S failed and the promoter rolled it back"

section "X: hostile external checks get no request on an internal address (ledger SEC-C-001)"
# The Stage now verifies with the hostile providers only. X ships; while it
# verifies, the control reaches the sink (so the path is open), and the
# provider on the sink's cluster address and the one whose name resolves to
# it read Unknown, refused when dialed, with the sink never hit on their paths.
kubectl "${HAND[@]}" -n "$H" patch stage payments --type merge -p '{"spec":{"gates":{"verify":{"checks":[
  {"name":"control","provider":"hostile-control"},
  {"name":"private-ip","provider":"hostile-private-ip"},
  {"name":"rebinding","provider":"hostile-rebinding"}]}}}}' >/dev/null
X="$(publish_health x)"
OPX="$(ship x "$X")"
control_reached() {
  [ "$(field "$H" "$OPX" phase)" = Verifying ] && verdict "$OPX" control .message | grep -q 'answered result' \
    && kubectl -n "$HOSTILE_NS" logs deploy/hostile | grep -qxF 'HIT POST /control'
}
eventually 60 control_reached || fail "the control check never reached the sink: $(field "$H" "$OPX" phase) $(verdict "$OPX" control .)"
SINK_LOG="$(kubectl -n "$HOSTILE_NS" logs deploy/hostile)"
# case_external_check_refused CASE CHECK PATH — CHECK read Unknown because its
# dial was refused (the verdict's cause), and the sink never received a request
# on PATH.
case_external_check_refused() {
  [ "$(verdict "$OPX" "$2" .result)" = '"Unknown"' ] || fail "$2 did not read Unknown: $(verdict "$OPX" "$2" .)"
  # The refused dial is the verdict's cause; its message says so in fixed words.
  verdict "$OPX" "$2" '.cause // ""' | grep -q 'does not set allowPrivate' || fail "$2 is Unknown for another reason: $(verdict "$OPX" "$2" .)"
  ! grep -qF " $3" <<<"$SINK_LOG" || fail "the sink received a request on $3: $SINK_LOG"
  echo "ok $1 Unknown"
}
case_external_check_private_ip_refused() { case_external_check_refused external_check_private_ip_refused private-ip /private-ip; }
case_external_check_rebinding_refused() { case_external_check_refused external_check_rebinding_refused rebinding /rebinding; }
case_external_check_private_ip_refused
case_external_check_rebinding_refused
# Unknown holds X for a person; the Stage gets its checks back before alice
# rejects it, so the rollback to H1 verifies as before.
eventually 60 held "$H" "$OPX" || fail "X was not held for a person: $(field "$H" "$OPX" phase)"
kubectl "${HAND[@]}" -n "$H" patch stage payments --type merge -p '{"spec":{"gates":{"verify":{"checks":[
  {"name":"health","provider":"mira","params":{"minSpans":"20","maxErrorRatio":"0.2","soak":"10s"}},
  {"name":"claims","provider":"pacto.runtime","params":{"soak":"10s"}}]}}}}' >/dev/null
approve_as alice team-payments "$H" "$OPX" reject "hostile checks"
wait_concluded "$H" "$OPX" Failed/
wait_concluded "$H" "${OPX}-rollback" Succeeded/Verified
pass "X: the hostile providers got nothing; the control reached the sink"

kill "$GEN_PID" "$MIRA_PF_PID" 2>/dev/null || true
echo "DELIVERY HEALTH PASS"
}

# DELIVERY_SKIP_PUBLISH=1 skips phase 3 (and phase 6, which reads it).
phase_publish() {
# --- phase 3: publishing -------------------------------------------------------
# billing is published by the real `pacto publish` from a contract that declares
# what it publishes: its bundle and one manifests artifact, the deploy artifact a
# Flux Kustomization applies, built by a command and signed with the run's key.
# It proves the vision's step-3 list against the registry and the cluster:
#   - --plan lists exactly what is missing and writes nothing;
#   - publishing writes the version signed, the deploy artifact naming its
#     digest-pinned contract, and the same publish again writes nothing;
#   - a breaking change published as a minor is refused and writes nothing;
#   - delivery promotes the published version with no extra step;
#   - publish --propose waits for Flux to verify the new version, then
#     proposes it on a Stage that does not promote by itself;
#   - an artifact pushed another way, unsigned though it names a valid
#     contract, is never a candidate and a promote of it is refused.
# `pacto publish` runs on the host, where the in-cluster registry name does not
# resolve. HTTP_PROXY points plain-HTTP registry traffic at the port-forward, so
# the contract's refs are the in-cluster names Flux and the promoter read.
section "phase 3: pacto publish, and a Stage that promotes only what it published"
! phase_runs core || await operator-back
P=publish
kubectl create namespace "$P" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
people_may_update "$P"
kubectl -n "$P" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
PUB="$(mktemp -d)"
cp "$KEYDIR/cosign.key" "$PUB/cosign.key"
cat > "$PUB/render.sh" <<'SH'
#!/bin/sh
# The manifests build: a Deployment and its Pacto, for the version publish passes.
set -e
cat > "$PACTO_OUT/kustomization.yaml" <<YAML
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: [deployment.yaml, pacto.yaml]
YAML
cat > "$PACTO_OUT/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: billing}
spec:
  replicas: 1
  selector: {matchLabels: {app: billing}}
  template:
    metadata: {labels: {app: billing}, annotations: {version: "$PACTO_VERSION"}}
    spec: {containers: [{name: app, image: registry.k8s.io/pause:3.9}]}
YAML
cat > "$PACTO_OUT/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: billing}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://$BILLING_BUNDLE:$PACTO_VERSION"}
  target: {workloadRef: {name: billing, kind: Deployment}}
YAML
SH
chmod +x "$PUB/render.sh"
billing_contract() { # VERSION WORKLOAD
  cat > "$PUB/pacto.yaml" <<YAML
pactoVersion: "2.1"
service:
  name: billing
  version: $1
  owner: {team: team-billing, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}
workload: $2
state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
publish:
  bundle: oci://${REG_HOST}/demo/billing
  deploy: manifests
  artifacts:
    - name: manifests
      type: manifests
      ref: oci://${REG_HOST}/apps/billing
      build: {command: [./render.sh]}
  sign: {key: cosign.key, transparencyLog: false}
YAML
}
billing_contract 1.0.0 service
printf 'cosign.key\nrender.sh\n' > "$PUB/.pactoignore"
git -C "$PUB" init -q && git -C "$PUB" add -A && git -C "$PUB" -c user.email=ci@e.com -c user.name=ci commit -qm billing
# The runner's CI context stays out: publish refuses a pull request pipeline,
# and this harness also runs on pull requests.
pub() {
  (cd "$PUB" && env -u GITHUB_ACTIONS -u GITLAB_CI HTTP_PROXY="http://127.0.0.1:${LOCAL_REG_PORT}" PACTO_INSECURE_REGISTRIES="$REG_HOST" COSIGN_PASSWORD="" \
    BILLING_BUNDLE="${REG_HOST}/demo/billing" "$PACTO" publish "$@")
}
tags() { oras repo tags --plain-http "127.0.0.1:${LOCAL_REG_PORT}/$1" 2>/dev/null | sort | tr '\n' ' ' || true; }
# The recorder attaches operation records as the Stages promote; publish must
# write nothing, so its referrers are counted without them.
referrers() {
  oras discover --plain-http --format json "127.0.0.1:${LOCAL_REG_PORT}/$1" 2>/dev/null \
    | jq '[.. | objects | select(has("digest") and ((.annotations // {})["dev.sigstore.bundle.predicateType"] != "delivery.pacto.trianalab.io/operation/v1"))] | length'
}

kubectl "${HAND[@]}" -n "$P" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: billing-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {semver: ">=0.0.0"}, $VERIFY}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: billing
  labels: {delivery.pacto.trianalab.io/apply-ref: billing}
spec: {interval: 30s, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {}, $VERIFY}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: billing}
spec:
  interval: 1m
  sourceRef: {kind: OCIRepository, name: billing}
  path: ./
  prune: true
  timeout: 2m
  targetNamespace: $P
  healthChecks: [{apiVersion: apps/v1, kind: Deployment, name: billing, namespace: $P}]
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: billing}
spec:
  service: {name: billing}
  environment: publish
  applyRef: {name: billing}
  candidates: {ociRepositoryRef: {name: billing-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML

section "--plan lists what is missing and writes nothing"
OUT="$(pub --plan)" || fail "the plan of a publishable version failed: $OUT"
{ grep -q "manifests  manifests  absent" <<<"$OUT" && grep -q "bundle     bundle     absent" <<<"$OUT" \
  && grep -q "2 to publish; nothing was changed" <<<"$OUT"; } || fail "the plan does not list the two missing artifacts: $OUT"
[ -z "$(tags apps/billing)$(tags demo/billing)" ] || fail "--plan wrote to the registry: $(tags apps/billing) $(tags demo/billing)"
pass "--plan lists the manifests and the bundle as absent and writes nothing"

section "publish: signed, the deploy artifact naming its contract"
OUT="$(pub)" || fail "publish failed: $OUT"
D1="$(grep -oE "^Deploy: ${REG_HOST}/apps/billing@sha256:[0-9a-f]{64}" <<<"$OUT" | sed 's/.*@//')"
[ -n "$D1" ] || fail "publish named no deploy artifact: $OUT"
CONTRACT="$(oras manifest fetch --plain-http "127.0.0.1:${LOCAL_REG_PORT}/apps/billing@$D1" | jq -r '.annotations["delivery.pacto.trianalab.io/contract"]')"
[[ "$CONTRACT" == "oci://${REG_HOST}/demo/billing@sha256:"* ]] || fail "the deploy artifact names no digest-pinned contract: $CONTRACT"
for ref in "apps/billing@$D1" "demo/billing@${CONTRACT##*@}"; do
  cosign verify --key "$KEYDIR/cosign.pub" --insecure-ignore-tlog --allow-http-registry "127.0.0.1:${LOCAL_REG_PORT}/$ref" >/dev/null 2>&1 \
    || fail "$ref is not signed with the publisher's key"
done
pass "publish wrote billing 1.0.0: $D1, signed, naming ${CONTRACT##*/}"

section "the same publish again writes nothing"
BEFORE="$(tags apps/billing)|$(tags demo/billing)|$(referrers "apps/billing@$D1")"
OUT="$(pub)" || fail "the second publish failed: $OUT"
grep -q "Nothing to publish" <<<"$OUT" || fail "the second publish published something: $OUT"
AFTER="$(tags apps/billing)|$(tags demo/billing)|$(referrers "apps/billing@$D1")"
[ "$BEFORE" = "$AFTER" ] || fail "the second publish changed the registry: $BEFORE -> $AFTER"
pass "a second publish wrote no tag, artifact or signature ($AFTER)"

section "a breaking change published as a minor is refused"
billing_contract 1.1.0 job
if OUT="$(pub --plan 2>&1)"; then fail "the plan of a breaking minor passed: $OUT"; fi
grep -q "needs a major bump over 1.0.0: publish 2.0.0 or higher" <<<"$OUT" || fail "the plan does not say a major is needed: $OUT"
if OUT="$(pub 2>&1)"; then fail "a breaking change was published as a minor: $OUT"; fi
# The only write is the signed refusal, on its per-service anchor tag in the
# contract repository, where the dashboard reads it.
grep -q "Refusal: the refusal is kept, signed, in ${REG_HOST}/demo/billing" <<<"$OUT" || fail "the refusal was not kept: $OUT"
ANCHOR="$(tags demo/billing | tr ' ' '\n' | grep '^refusals-')" || fail "no refusal anchor in demo/billing: $(tags demo/billing)"
REFUSALS="$(oras discover --plain-http --format json "127.0.0.1:${LOCAL_REG_PORT}/demo/billing:$ANCHOR" 2>/dev/null \
  | jq '[.. | objects | select((.annotations // {})["dev.sigstore.bundle.predicateType"] == "delivery.pacto.trianalab.io/publish-refusal/v1")] | length')"
[ "$REFUSALS" = 1 ] || fail "the refusal anchor carries $REFUSALS refusals, want 1"
[ "$(tags apps/billing)|$(tags demo/billing | sed "s/$ANCHOR //")|$(referrers "apps/billing@$D1")" = "$AFTER" ] \
  || fail "the refused publish wrote a version to the registry: $(tags apps/billing) $(tags demo/billing)"
billing_contract 1.0.0 service
pass "BREAKING since 1.0.0 is refused as 1.1.0; only its signed refusal was written"

section "the published version is what a person ships first; then the Stage climbs to autonomous"
eventually 60 published_in "$P" billing "$D1" || fail "$D1 was never verified as published"
first "$P" billing team-billing "$D1"
OPP=billing-first-version
[ "$(kubectl -n "$P" get stage billing -o jsonpath='{.status.pointer}')" = "$D1" ] || fail "the Stage does not run the published version"
[ "$(kubectl -n "$P" get deploy billing -o jsonpath='{.spec.template.metadata.annotations.version}')" = 1.0.0 ] \
  || fail "the cluster does not run billing 1.0.0"
published_in "$P" billing "$D1" || fail "the Stage does not remember $D1 as published"
[ "$(field "$P" "$OPP" actorClass)" = human ] || fail "the first promote was not alice's"
climb "$P" billing team-billing
pass "alice promoted $D1, the contract check verified it, and carol confirmed the climb to autonomous"

section "publish --propose waits for Flux, then proposes on a Stage that does not promote by itself"
M=publish-manual
kubectl create namespace "$M" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
people_may_update "$M"
kubectl -n "$M" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl "${HAND[@]}" -n "$M" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: billing-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {semver: ">=0.0.0"}, $VERIFY}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: billing
  labels: {delivery.pacto.trianalab.io/apply-ref: billing}
spec: {interval: 30s, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {}, $VERIFY}
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: billing}
spec:
  interval: 1m
  sourceRef: {kind: OCIRepository, name: billing}
  path: ./
  prune: true
  timeout: 2m
  targetNamespace: $M
  healthChecks: [{apiVersion: apps/v1, kind: Deployment, name: billing, namespace: $M}]
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: billing}
spec:
  service: {name: billing}
  environment: publish-manual
  applyRef: {name: billing}
  candidates: {ociRepositoryRef: {name: billing-candidates}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML
billing_contract 1.0.1 service
git -C "$PUB" -c user.email=ci@e.com -c user.name=ci commit -qam "billing 1.0.1"
# The Stage advises, so a person's publish --propose ships with no approval.
OUT="$(KUBECONFIG="$(person_kubeconfig alice team-billing)" pub --propose "$M/billing" 2>&1)" || fail "publish --propose failed: $OUT"
D2="$(grep -oE "^Deploy: ${REG_HOST}/apps/billing@sha256:[0-9a-f]{64}" <<<"$OUT" | sed 's/.*@//')"
OPM="$(grep -oE "on $M/billing as Operation [a-z0-9.-]+" <<<"$OUT" | awk '{print $NF}')"
{ [ -n "$D2" ] && [ -n "$OPM" ]; } || fail "publish --propose named no deploy artifact or Operation: $OUT"
published_in "$M" billing "$D2" || fail "--propose did not wait for the Stage to record $D2 as published"
wait_concluded "$M" "$OPM" Succeeded/Verified
[ "$(kubectl -n "$M" get deploy billing -o jsonpath='{.spec.template.metadata.annotations.version}')" = 1.0.1 ] \
  || fail "the manual Stage does not run billing 1.0.1"
pass "publish --propose waited for Flux to verify $D2, and the promote it raised shipped billing 1.0.1"
OPP2="$(wait_op "$P" billing "$D2")"
wait_concluded "$P" "$OPP2" Succeeded/Verified

section "an artifact pushed another way is never a candidate"
FOREIGN_TREE="$(mktemp -d)"; FOREIGN_TGZ="$(mktemp -t foreign.XXXXXX)"
(PACTO_OUT="$FOREIGN_TREE" PACTO_VERSION=9.9.9 BILLING_BUNDLE="${REG_HOST}/demo/billing" "$PUB/render.sh")
tar -czf "$FOREIGN_TGZ" -C "$FOREIGN_TREE" .
FOREIGN="$(oras push --plain-http --disable-path-validation --annotation "delivery.pacto.trianalab.io/contract=$CONTRACT" --format go-template='{{.digest}}' \
  "127.0.0.1:${LOCAL_REG_PORT}/apps/billing:9.9.9" "${FOREIGN_TGZ}:${FLUX_LAYER_TYPE}")"
unverified() {
  kubectl -n "$P" get ocirepository billing-candidates -o json \
    | jq -e '.status.conditions // [] | map(select(.type == "SourceVerified" and .status == "False")) | length > 0' >/dev/null
}
eventually 40 unverified || fail "Flux never refused the unsigned 9.9.9: $(kubectl -n "$P" get ocirepository billing-candidates -o jsonpath='{.status.conditions}')"
never_candidate() {
  [ -z "$(op_to "$P" billing "$FOREIGN")" ] && ! published_in "$P" billing "$FOREIGN" \
    && [ "$(kubectl -n "$P" get stage billing -o jsonpath='{.status.pointer}')" = "$D2" ]
}
always 7 never_candidate || fail "the unsigned artifact became a candidate"
as_agent "$AGENT_A" propose -n "$P" --stage billing --to "$FOREIGN" --name foreign --reason "pushed by hand" >/dev/null
wait_concluded "$P" foreign Rejected/
[ "$(field "$P" foreign reason)" = NotPublished ] || fail "the foreign promote was refused for the wrong reason: $(field "$P" foreign reason): $(field "$P" foreign message)"
pass "the unsigned 9.9.9 ($FOREIGN) is never offered, and a promote of it is refused as NotPublished"

section "a Stage whose candidate sets no spec.verify is not Ready"
# ready_is NS STAGE STATUS/REASON — the Stage's Ready condition.
ready_is() {
  [ "$(kubectl -n "$1" get stage "$2" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}/{.status.conditions[?(@.type=="Ready")].reason}')" = "$3" ]
}
eventually 20 ready_is "$P" billing True/Ready || fail "the publishing Stage is not Ready: $(kubectl -n "$P" get stage billing -o jsonpath='{.status.conditions}')"
# Without the apply-ref label admission guards nothing and the promoter may not
# write the pointer, so the Stage says so instead of promoting into a refusal.
# Only break-glass may remove the label (admission), so it is the one to.
KUBECONFIG="$(person_kubeconfig ops pacto:break-glass)" kubectl -n "$P" label ocirepository billing delivery.pacto.trianalab.io/apply-ref- >/dev/null
eventually 20 ready_is "$P" billing False/ApplierUnlabelled \
  || fail "an unlabelled apply OCIRepository is not reported: $(kubectl -n "$P" get stage billing -o jsonpath='{.status.conditions}')"
kubectl -n "$P" label ocirepository billing delivery.pacto.trianalab.io/apply-ref=billing >/dev/null
eventually 20 ready_is "$P" billing True/Ready || fail "the Stage is not Ready again once relabelled"
pass "a Stage whose apply OCIRepository lost its apply-ref label is Ready=False with ApplierUnlabelled until it is relabelled"
# A binding that only warns guards nothing the promoter can count on: the
# Stage is not Ready until it denies again.
kubectl patch validatingadmissionpolicybinding pacto-operator-delivery-pointer --type merge -p '{"spec":{"validationActions":["Warn"]}}' >/dev/null
eventually 20 ready_is "$P" billing False/Unguarded \
  || { kubectl patch validatingadmissionpolicybinding pacto-operator-delivery-pointer --type merge -p '{"spec":{"validationActions":["Deny"]}}' >/dev/null
       fail "a pointer binding set to Warn is not reported: $(kubectl -n "$P" get stage billing -o jsonpath='{.status.conditions}')"; }
kubectl patch validatingadmissionpolicybinding pacto-operator-delivery-pointer --type merge -p '{"spec":{"validationActions":["Deny"]}}' >/dev/null
eventually 20 ready_is "$P" billing True/Ready || fail "the Stage is not Ready again once the binding denies"
pass "a Stage is Ready=False with Unguarded while the pointer binding only warns"
# The applier exists and is labelled, so Ready names the candidate. The Stage
# lives in its own namespace: in $M Kustomization billing already applies
# Deployment billing from another OCIRepository, which Ready reports first as
# ApplierConflict.
ANY=publish-anyone
kubectl create namespace "$ANY" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl "${HAND[@]}" -n "$ANY" apply -f - >/dev/null <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: billing-anyone}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {semver: ">=0.0.0"}}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: billing-anyone-apply
  labels: {delivery.pacto.trianalab.io/apply-ref: billing-anyone}
spec: {interval: 30s, insecure: true, url: "oci://${REG_HOST}/apps/billing", ref: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: billing-anyone}
spec:
  service: {name: billing}
  environment: publish-anyone
  applyRef: {name: billing-anyone-apply}
  candidates: {ociRepositoryRef: {name: billing-anyone}}
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}}
YAML
eventually 20 ready_is "$ANY" billing-anyone False/CandidateUnverified \
  || fail "a Stage whose candidate sets no spec.verify is not reported: $(kubectl -n "$ANY" get stage billing-anyone -o jsonpath='{.status.conditions}')"
[ -z "$(kubectl -n "$ANY" get stage billing-anyone -o jsonpath='{.status.published}')" ] || fail "an unverified candidate was recorded as published"
pass "a Stage whose candidate OCIRepository sets no spec.verify is Ready=False with CandidateUnverified and records nothing"
share P M FOREIGN
echo "DELIVERY PUBLISH PASS"
}

# DELIVERY_SKIP_ORDER=1 skips phase 5.
phase_ordering() {
# --- phase 5: ordering ---------------------------------------------------------
# pricing ships to live straight from its candidate tag. Its consumer, orders,
# ships through staging (fed by a candidate tag) and live (fed by staging's
# verified versions). orders 1.8.0 accepts pricing ^1.0.0; orders 1.9.0 accepts
# >=1.0.0 <3.0.0. It proves the vision's ordering step against the cluster:
#   - a breaking pricing 2.0.0 is held in live, and its plan names orders 1.8.0
#     as what must move first, with its Stage and orders 1.9.0, the version
#     staging verified, as the one that can go first;
#   - once orders 1.9.0 is promoted in live, pricing 2.0.0 ships with no person;
#   - with a Pacto in live that Pacto cannot read and no consumer incompatible,
#     the graph is partial and the plan holds as Unknown. (A partial graph
#     next to an incompatible consumer, where the order says the list may be
#     short, is proven by TestOrderOnAFirstVersionAndAPartialGraph.)
# Compatibility is judged from the declared ranges only; nothing here claims
# Pacto knows which fields or endpoints orders uses.
section "phase 5: a provider whose consumer must move first"
! phase_runs core || await operator-back
for n in staging live; do
  kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  people_may_update "$n"
  kubectl -n "$n" create secret generic cosign-pub --from-file=cosign.pub="$KEYDIR/cosign.pub" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done
PR100="$(contract pricing 1.0.0 service)"
PR200="$(contract pricing 2.0.0 service)"  # orders 1.8.0 accepts ^1.0.0 only
PR210="$(contract pricing 2.1.0 service)"
# Not required: staging runs no pricing, and a required dependency the operator
# cannot observe there would keep orders' contract check Unknown. Impact judges
# the declared range either way.
orders_contract() { # VERSION RANGE
  contract orders "$1" service "dependencies: [{name: pricing, ref: \"oci://${REG_HOST}/demo/pricing\", required: false, compatibility: \"$2\"}]"
}
OR18="$(orders_contract 1.8.0 "^1.0.0")"
OR19="$(orders_contract 1.9.0 ">=1.0.0 <3.0.0")"
P1="$(publish P1 "$PR100" pricing)"; candidate P1 pricing
O18="$(publish O18 "$OR18" orders)"; candidate O18 orders
# stage_ptr NS STAGE — the digest a Stage runs.
stage_ptr() { kubectl -n "$1" get stage "$2" -o jsonpath='{.status.pointer}'; }
stage_runs() { [ "$(stage_ptr "$1" "$2")" = "$3" ]; }
# stage_yaml NAME ENV CANDIDATES
stage_yaml() {
  cat <<YAML
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $1}
spec:
  service: {name: $1}
  environment: $2
  applyRef: {name: $1}
  candidates: $3
  startLevel: advise
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 3m}}
YAML
}
candidates_yaml() { # SERVICE
  cat <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: $1-candidates}
spec: {interval: $CANDIDATE_INTERVAL, insecure: true, url: "oci://${REG_HOST}/apps/$1", ref: {tag: candidate}, $VERIFY}
YAML
}

section "bootstrap: orders 1.8.0 verified in staging and live, then pricing 1.0.0 in live"
# The Stages come first, promoting nothing until orders' Pactos are read: a
# Pacto in a namespace a Stage applies into counts only for that Stage's
# environment, so while the operator has not read one yet it never holds what
# the other phases ship at the same time.
{ candidates_yaml orders; echo ---; stage_yaml orders staging "{ociRepositoryRef: {name: orders-candidates}}"; } | kubectl "${HAND[@]}" -n staging apply -f - >/dev/null
stage_yaml orders live "{upstreamStage: {name: orders, namespace: staging}}" | kubectl "${HAND[@]}" -n live apply -f - >/dev/null
apply_env staging orders "$O18"
apply_env live orders "$O18"
for n in staging live; do eventually 60 reconciled "$n" orders || fail "$n/orders was never reconciled"; done
eventually 60 published_in staging orders "$O18" || fail "orders 1.8.0 was never verified as published in staging"
first staging orders team-orders "$O18"
climb staging orders team-orders
first live orders team-orders "$O18"
apply_env live pricing "$P1"
eventually 60 reconciled live pricing || fail "live/pricing was never reconciled"
{ candidates_yaml pricing; echo ---; stage_yaml pricing live "{ociRepositoryRef: {name: pricing-candidates}}"; } | kubectl "${HAND[@]}" -n live apply -f - >/dev/null
eventually 60 published_in live pricing "$P1" || fail "pricing 1.0.0 was never verified as published in live"
first live pricing team-pricing "$P1"
# staging is autonomous; live stays on advise: people move it, and an agent's
# promote waits for a person.
pass "orders 1.8.0 runs in staging and live, pricing 1.0.0 in live, all verified; staging is autonomous, live advises"

section "orders 1.9.0 (accepts pricing >=1.0.0 <3.0.0) passes staging, and live does not take it by itself"
O19="$(publish O19 "$OR19" orders)"; candidate O19 orders
OP="$(wait_op staging orders "$O19")"; wait_concluded staging "$OP" Succeeded/Verified
offered() { kubectl -n staging get stage orders -o json | jq -e --arg d "$O19" '.status.offered // [] | index($d)' >/dev/null; }
eventually 30 offered || fail "staging never offered orders 1.9.0 downstream"
always 5 stage_runs live orders "$O18" || fail "live took orders 1.9.0 on advise"

section "pricing 2.0.0 is held in live, and the plan says orders must move first"
P2="$(publish P2 "$PR200" pricing)"; candidate P2 pricing
eventually 60 published_in live pricing "$P2" || fail "pricing 2.0.0 was never verified as published in live"
as_agent "$AGENT_A" propose -n live --stage pricing --to "$P2" --name pricing-first --reason "phase 5" >/dev/null
eventually 30 held live pricing-first || fail "pricing 2.0.0 was not held: $(field live pricing-first phase) $(field live pricing-first message)"
PLAN="$(kubectl -n live get operation pricing-first -o jsonpath='{.status.plan}')"
echo "  order: $(jq -c .order <<<"$PLAN")"
jq -e --arg o19 "$O19" '.floor.consumers == ["orders"] and (.order.unknown // [] | length == 0) and (.order.moveFirst | length == 1) and
  (.order.moveFirst[0] | .service == "orders" and .version == "1.8.0" and .accepts == "^1.0.0"
    and .stage == {name: "orders", namespace: "live"}
    and .candidate.digest == $o19 and .candidate.version == "1.9.0" and .candidate.accepts == ">=1.0.0 <3.0.0"
    and .candidate.verifiedOn == {name: "orders", namespace: "staging"}
    and (.message | contains("Ship orders first")))' <<<"$PLAN" >/dev/null \
  || fail "the plan does not name orders 1.8.0, its Stage and orders 1.9.0 from staging: $PLAN"
field live pricing-first question | grep -q "Or ship orders first" || fail "the question does not offer shipping orders first: $(field live pricing-first question)"
OUT="$(as_agent "$AGENT_A" explain -n live pricing-first 2>&1)" || fail "explain failed: $OUT"
grep -q "move first: orders 1.8.0 runs in live and accepts pricing ^1.0.0, not 2.0.0" <<<"$OUT" \
  || fail "explain does not say orders must move first: $OUT"
always 5 stage_runs live pricing "$P1" || fail "pricing 2.0.0 moved without a person"
pass "pricing 2.0.0 waits; the plan names orders 1.8.0, Stage live/orders and orders 1.9.0 verified on staging/orders"

section "orders 1.9.0 moves first, then pricing 2.0.0 ships with no approval"
# Pacto only says what moves first: carol moves orders, then plans again.
# live advises, so a person proposes and nobody else is asked.
as_agent "$AGENT_A" cancel -n live pricing-first >/dev/null
as_person carol team-orders propose -n live --stage orders --to "$O19" --name orders-first --reason "phase 5: pricing 2.0.0 needs it" >/dev/null
wait_concluded live orders-first Succeeded/Verified
as_person carol team-pricing propose -n live --stage pricing --to "$P2" --name pricing-after --reason "phase 5" >/dev/null
wait_concluded live pricing-after Succeeded/Verified
kubectl -n live get operation pricing-after -o json | jq -e '.status.plan.floor.human != true and .status.plan.order == null and (.status.approvals // [] | length == 0)' >/dev/null \
  || fail "pricing 2.0.0 needed a person after orders moved: $(kubectl -n live get operation pricing-after -o jsonpath='{.status.plan}')"
stage_runs live pricing "$P2" || fail "live does not run pricing 2.0.0"
pass "with orders 1.9.0 in live, pricing 2.0.0 shipped as carol proposed it, with no question and no approval"

section "a partial graph holds as Unknown"
# shipping's contract is not in the registry, so its Pacto never carries one:
# Pacto cannot rule it out as a consumer of pricing.
kubectl "${HAND[@]}" -n live apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: shipping}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://${REG_HOST}/demo/shipping@sha256:$(printf '0%.0s' $(seq 64))"}
  target: {workloadRef: {name: shipping, kind: Deployment}}
YAML
P3="$(publish P3 "$PR210" pricing)"; candidate P3 pricing
eventually 60 published_in live pricing "$P3" || fail "pricing 2.1.0 was never verified as published in live"
as_agent "$AGENT_A" propose -n live --stage pricing --to "$P3" --name pricing-partial --reason "phase 5" >/dev/null
eventually 30 held live pricing-partial || fail "pricing 2.1.0 was not held: $(field live pricing-partial phase) $(field live pricing-partial message)"
PLAN="$(kubectl -n live get operation pricing-partial -o jsonpath='{.status.plan}')"
jq -e '.order == null and .floor.decision == "accept-unknown" and
  (.verdicts[] | select(.gate == "pacto.impact") | .result == "Unknown" and (.message | contains("partial")))' <<<"$PLAN" >/dev/null \
  || fail "a partial graph did not hold as Unknown with no order: $PLAN"
always 5 stage_runs live pricing "$P2" || fail "pricing 2.1.0 moved while the graph was partial"
as_agent "$AGENT_A" cancel -n live pricing-partial >/dev/null
kubectl "${HAND[@]}" -n live delete pacto shipping --wait=false >/dev/null
pass "with shipping unreadable the plan holds as Unknown (accept-unknown)"
echo "DELIVERY ORDER PASS"
}

phase_identity() {
  identity_scenario
  echo "DELIVERY IDENTITY PASS"
}

# Phase 6 needs phases 1 and 3 (it reads their operations). Its first part
# runs beside the other phases; its audit of every operation and every Stage of
# the run runs once they all finished.
# shellcheck source=tests/acceptance/kind/delivery-records.sh
source "$(dirname "$0")/delivery-records.sh"
phase_records() {
  section "phase 6: the recorder catches up, and a forged record stops the stream"
  records_store
  records_targets
}
# Phase 7 runs beside the others, in its own namespace.
# shellcheck source=tests/acceptance/kind/delivery-ladder.sh
source "$(dirname "$0")/delivery-ladder.sh"
# Phase 8 runs beside the others, in its own namespaces.
# shellcheck source=tests/acceptance/kind/delivery-appliers.sh
source "$(dirname "$0")/delivery-appliers.sh"
# Phase 10 runs beside the others, in its own namespace; its
# confirmed-vulnerability leg runs last (see the end of this script).
# shellcheck source=tests/acceptance/kind/delivery-vulnerabilities.sh
source "$(dirname "$0")/delivery-vulnerabilities.sh"
# Phase 11 runs beside the others, in its own two namespaces.
# shellcheck source=tests/acceptance/kind/delivery-waves.sh
source "$(dirname "$0")/delivery-waves.sh"
# Phase 9 runs alone, last: it moves the recorder to distribution.
# shellcheck source=tests/acceptance/kind/delivery-registry-tags.sh
source "$(dirname "$0")/delivery-registry-tags.sh"
phase_audit() {
  records_audit
  stats_audit
  echo "DELIVERY RECORDS PASS"
}

timing_end
run_phases
if phase_runs records; then ( phase_body audit ); fi
if phase_runs registrytags; then ( phase_body registrytags ); fi
# Phase 10's confirmed-vulnerability leg runs last, alone: its chart upgrade
# adds a publisher rule and restarts the promoter.
if phase_runs vulnerabilities; then ( phase_body vulnexception ); fi
TIMING_PHASE=teardown
kill "$REG_PF_PID" 2>/dev/null || true
echo "DELIVERY PASS"
keep_or_teardown "$NS" "$CLUSTER" delete_cluster
