#!/usr/bin/env bash
# Shared harness for the kind acceptance scenarios (reconcile.sh, evidence.sh,
# dashboard-modes.sh, observation.sh, operational-graph.sh, upgrade-v4-v5.sh,
# runtime-conformance.sh).
# Sourced, never executed directly.
#
# ONE implementation per stable shared concern: reporting, eventual conditions,
# cluster lifecycle, image loading, chart packaging, port-forwarding, fixture
# installation, failure diagnostics, cleanup. Everything a single scenario needs
# stays in that scenario's script, next to the claim it serves — this file is a
# toolbox, not a framework, and it never decides what a scenario proves. That
# means its EXIT traps, its fixtures and its own assertions.
#
# This file covers the CLUSTER scenarios only. tests/acceptance/local/ has no
# cluster to manage and keeps its own small helpers. Two toolboxes, no shared
# base.
#
# Functions that operate "in the current run" read the caller's $NS and $CLUSTER
# globals (every scenario sets both before using them); everything else is an
# explicit argument.
#
#   pass MSG / fail MSG            report one claim; fail exits 1
#   eventually ROUNDS CMD...       run CMD until it succeeds, ROUNDS tries over ROUNDS x 3s
#   always ROUNDS CMD...           CMD holds every 3s for ROUNDS rounds
#   section TITLE / timed TITLE CMD  a section header, timed when KIND_TIMING=FILE
#   timing_end / timing_summary FILE close a phase's last section / where the time went
#   infra DESC CMD...              retry an infrastructure step; exit 75 when it never works
#   cluster_start_bg [CONFIG]      start creating $CLUSTER in the background
#   ensure_cluster [CONFIG]        create $CLUSTER if absent, point KUBECONFIG at it
#   pull_pinned REF@DIGEST         pull exactly that digest and tag it REF
#   use_existing_cluster HINT      require an already-running $CLUSTER
#   load_images IMG...             import images into $CLUSTER
#   delete_cluster / down_cluster  quiet teardown / the chatty `down` subcommand
#   shared_reset                   bring a cluster a CI group shares back to fresh
#   release_version GROUP          the version the release plan assigns
#   load_built_images IMG...       load them from $PACTO_KIND_IMAGES, or say why not
#   build_operator_images ...      the two production image builds, coupled
#   package_chart CHART_DIR ...    helm package -> prints the .tgz
#   build_pacto                    go build cmd/pacto -> prints the binary
#   wait_ready DEPLOY              a chart-created Deployment is rolled out
#   wait_managed_ready DEPLOY      an OPERATOR-created Deployment exists, then is
#   pacto_status NS NAME           the CR's contractStatus (empty while unset)
#   wait_pacto_status NS NAME WANT poll for it, dumping the CR when it never lands
#   install_registry               an in-cluster OCI registry, ready to push to
#   node_pulls_from_registry       the kind nodes pull images from that registry
#   trust_keypair BIN [KEY] [PROD] producer keypair + the Secret evidence mounts
#   push_bundle BIN PORT DIR REF   publish a bundle -> prints the manifest digest
#   dump_diag NS                   best-effort diagnostics for a failed run
#   pf LOCAL_PORT TARGET REMOTE    a port-forward that is already answering
#   dash_token_login PORT TOKEN [link]  sign in to a forwarded dashboard with a token
#   can_i VERB RESOURCE AS [args]  kubectl auth can-i as AS -> prints yes or no
#   pacto_clusterroles / count_pacto_clusterroles  ClusterRoles and bindings named pacto*
#   assert_release_gone RELEASE    the release left no Role, binding or pacto* ClusterRole
#   keep_or_teardown NS CLUSTER FN tear down unless KEEP_E2E_CLUSTER is set
#   audit_kind_config              a kind config whose API server logs every write
#   assert_no_foreign_writes NS    no ServiceAccount of NS wrote outside NS
#   helm_teardown NS               uninstall the release, drop the namespace
#   vendored_flux FIELD            a field of the chart's files/flux/VERSION
#   vendored_flux_image CONTROLLER the image its vendored Deployment runs
#   HAND (array)                   kubectl flags that write as break-glass

_PACTO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
# macOS tar adds an AppleDouble ._NAME entry for every file with extended
# attributes; Kustomize then fails to decode ._deployment.yaml. GNU tar
# ignores it.
export COPYFILE_DISABLE=1
# The chart under test, always from the working tree, staged once per run with
# selfContracts off: the self contract bundles of a version not yet released
# are not published, so the operator's own Pactos would never reconcile and
# every impact graph would read partial (PACTO_NOT_RECONCILED). A scenario that
# observes the installation itself sets selfContracts back.
if [ -z "${PACTO_CHART:-}" ]; then
  PACTO_CHART="$(mktemp -d)/pacto-operator"
  cp -R "$_PACTO_ROOT/integrations/kubernetes/charts/pacto-operator" "$PACTO_CHART"
  awk '/^selfContracts:/ { print "selfContracts: \"\""; next } { print }' "$_PACTO_ROOT/integrations/kubernetes/charts/pacto-operator/values.yaml" > "$PACTO_CHART/values.yaml"
  export PACTO_CHART
fi
# HAND — kubectl flags that write as break-glass. Admission (stage-writes)
# lets only the promoter write a Stage, so a scenario that writes a Stage by
# hand, as a person before Pacto or a GitOps commit would, does it under
# break-glass; the promoter refuses its environment until a Stage block
# adopts it. Use as kubectl "${HAND[@]}" ... (or mk/us kubectl).
# shellcheck disable=SC2034  # read by the scenarios that source this file
HAND=(--as=kind-break-glass --as-group=pacto:break-glass --as-group=system:masters)
# vendored_flux FIELD — a field of files/flux/VERSION (version, source, sha256,
# upgradeFrom): the one Flux release the chart vendors and every scenario that
# installs Flux tests, so no scenario pins a release of its own.
vendored_flux() { awk -v k="$1:" '$1 == k { print $2 }' "$PACTO_CHART/files/flux/VERSION"; }
# vendored_flux_image CONTROLLER — the image the vendored Flux Deployment of
# CONTROLLER (source-controller, kustomize-controller, helm-controller) runs,
# as repo:tag@digest: files/flux/VERSION pins each by the digest ghcr.io
# served when hack/vendor-flux.sh vendored it (make flux-vendor-check).
vendored_flux_image() {
  local image
  image="$(awk '$1 == "image:" { print $2 }' "$PACTO_CHART/files/flux/deployment-$1.yaml")"
  awk -v i="$image@" '$1 == "image:" && index($2, i) == 1 { print $2 }' "$PACTO_CHART/files/flux/VERSION"
}

# --- reporting --------------------------------------------------------------

pass() { echo "  PASS: $*"; }
# The failure goes to STDERR: call sites routinely silence a helper's chatty
# stdout (`wait_managed_ready x >/dev/null || fail ...`), and a reason written to
# stdout would be silenced with it — leaving a run that exits 1 saying nothing.
fail() { echo "  FAIL: $*" >&2; exit 1; }

# eventually ROUNDS CMD... — run CMD until it succeeds, sleeping 3s between
# rounds; returns 1 if it never does. Nothing in a real cluster is true the
# instant the previous command returns: the operator has to reconcile, the
# dashboard rebuilds its snapshot on an interval, a rollout takes as long as it
# takes. Every scenario grew its own `for _ in $(seq 1 N)` around that; they
# differ only in the condition and in how long they are willing to wait, so
# those are the two arguments.
#
# KIND_POLL (whole seconds, default 3) only changes how often CMD is tried. A
# wait gives up only after at least ROUNDS tries AND at least ROUNDS x 3s of
# sleeping between them, so a faster poll never means fewer tries or a shorter
# wait than the old "ROUNDS tries, 3s apart". It counts tries and sleeps, not the
# wall clock: time CMD spends running, or a host asleep mid-wait, uses up none
# of it.
eventually() {
  local rounds="$1"; shift
  local start=$SECONDS tries=0 slept=0 poll="${KIND_POLL:-3}" rc=1
  while :; do
    "$@" && { rc=0; break; }
    tries=$((tries + 1))
    [ "$tries" -ge "$rounds" ] && [ "$slept" -ge $((rounds * 3)) ] && break
    sleep "$poll"
    slept=$((slept + poll))
  done
  _timed_wait eventually "$start" "$@"
  return $rc
}

# always ROUNDS CMD... — the mirror of eventually: run CMD every 3s and fail on
# the FIRST round it does not hold. `eventually` proves something becomes true;
# a gate has to prove something STAYS false, and the two are not the same claim.
# Checking a gate once, after a sleep, cannot tell "it never opened" from "it
# opened and closed again" — which is precisely the failure a promotion gate
# exists to prevent.
always() {
  local rounds="$1"; shift
  local i start=$SECONDS
  for ((i = 0; i < rounds; i++)); do
    "$@" || { _timed_wait always "$start" "$@"; return 1; }
    sleep 3
  done
  _timed_wait always "$start" "$@"
  return 0
}

# --- timing -----------------------------------------------------------------
#
# KIND_TIMING=FILE turns timing on: every section start and every wait that
# took a second or more is appended to FILE (a file, so waits inside command
# substitutions and concurrent phases are counted too) and printed to stderr.
# timing_summary prints where the time went. TIMING_PHASE names the phase a
# line belongs to.

_timing_line() { # KIND SECONDS LABEL
  [ -n "${KIND_TIMING:-}" ] || return 0
  printf '%s\t%s\t%s\t%s\t%s\n' "$(date +%s)" "${TIMING_PHASE:-setup}" "$1" "$2" "$3" >> "$KIND_TIMING"
}

# _timed_wait KIND START CMD... — log a wait that took a second or more, with
# the line that waited.
_timed_wait() {
  local kind="$1" took=$((SECONDS - $2)); shift 2
  [ -n "${KIND_TIMING:-}" ] && [ "$took" -ge 1 ] || return 0
  local at="${BASH_SOURCE[2]##*/}:${BASH_LINENO[1]}" what
  # A wait inside a helper (wait_op, wait_concluded) also names the helper's caller.
  case "${FUNCNAME[2]:-main}" in main | source | phase_* | *_scenario) ;; *) at+=" <- ${BASH_LINENO[2]}" ;; esac
  what="$(printf '%s' "$*" | tr '\n\t' '  ' | cut -c1-80)"
  echo "  wait: ${took}s $kind $what ($at)" >&2
  _timing_line "$kind" "$took" "$what ($at)"
}

# section TITLE — a section header, timed: its duration runs to the next
# section (or timing_end) of the same phase.
section() {
  _timing_line section 0 "$*"
  echo "== $* =="
}

# timing_end — close the current phase's last section.
timing_end() { _timing_line end 0 "${TIMING_PHASE:-setup}"; }

# timed LABEL CMD... — run one setup step as a section of its own.
timed() { local label="$1"; shift; section "$label"; "$@"; }

# timing_summary FILE — the phases, the slowest sections and the waits.
timing_summary() {
  [ -s "${1:-}" ] || return 0
  echo "== timing =="
  sort -s -n -k1,1 "$1" | awk -F'\t' '
    $3 == "section" || $3 == "end" {
      if ($2 in open) { d = $1 - at[$2]; sec[++n] = sprintf("%6ds  %-9s %s", d, $2, open[$2]) }
      if ($3 == "end") { delete open[$2]; last[$2] = $1 } else { open[$2] = $5; at[$2] = $1 }
      if (!($2 in first)) first[$2] = $1
      next
    }
    { w[++m] = sprintf("%6ds  %-9s %-10s %s", $4, $2, $3, $5); tot[$3] += $4; ph[$2 "/" $3] += $4 }
    END {
      print "-- phases (wall clock, first section to end) --"
      for (p in first) if (p in last) printf "%6ds  %s\n", last[p] - first[p], p
      print "-- sections --"; for (i = 1; i <= n; i++) print sec[i]
      print "-- waits by kind --"; for (k in tot) printf "%6ds  %s\n", tot[k], k
      print "-- waits by phase --"; for (k in ph) printf "%6ds  %s\n", ph[k], k
      print "-- waits of 10s or more --"; for (i = 1; i <= m; i++) { split(w[i], a, " "); if (a[1] + 0 >= 10) print w[i] }
    }'
}

# infra DESC CMD... — run an INFRASTRUCTURE step: cluster creation, an image
# pull or load, a third-party install or rollout (Flux, Mira). Three attempts,
# 10s then 20s apart. A runner that cannot reach a registry or start a cluster is not a
# product failure, and one retry is usually all it needs.
#
# Never wrap a check in it, and never a Pacto chart install or rollout: those
# run images built from the tree under test, so their failure is a FAIL. A
# check that passes on the second try hides exactly the flake it exists to
# catch.
#
# When the attempts run out it prints INFRASTRUCTURE FAILED and exits 75
# (EX_TEMPFAIL), never 1, so CI can tell "the environment broke" from "a check
# failed" (scripts/ci/kind-run.sh reads the line).
infra() {
  local desc="$1" i start=$SECONDS
  shift
  for i in 1 2 3; do
    "$@" && { _timed_wait infra "$start" "$desc"; return 0; }
    [ "$i" = 3 ] && break
    echo "  infra: $desc failed (attempt $i of 3); retrying in $((i * 10))s" >&2
    sleep $((i * 10))
  done
  echo "  INFRASTRUCTURE FAILED: $desc (3 attempts)" >&2
  exit 75
}

# pull_pinned REPO:TAG@DIGEST — pull exactly that digest and tag it REPO:TAG, the
# name the manifests and load_images use. A tag moved upstream can no longer
# change what a run tests.
pull_pinned() {
  local ref="${1%@*}" digest="${1#*@}"
  # The containerd image store (Docker Desktop, and CI's Docker 29) keeps a
  # pulled index's identity with only the host platform materialized, so the
  # tag can never be exported whole for kind. There, tag the host platform's
  # own manifest instead; a classic store keeps the index as before.
  if docker info --format '{{.DriverStatus}}' 2>/dev/null | grep -q 'io.containerd.snapshotter'; then
    local arch plat
    arch=$(docker info --format '{{.Architecture}}'); arch=${arch/aarch64/arm64}; arch=${arch/x86_64/amd64}
    # The lookup is one unretried registry read. Under pipefail its failure
    # would end the scenario with no message, so it falls back to the index
    # pull, which infra retries, and leaves its error in the log.
    plat=$(docker buildx imagetools inspect --raw "${ref%:*}@${digest}" |
      jq -r --arg a "$arch" '.manifests[]? | select(.platform.os=="linux" and .platform.architecture==$a) | .digest' | head -1) ||
      { echo "  infra: looking up the $arch manifest of $1 failed; pulling the index" >&2; plat=; }
    if [ -n "$plat" ]; then
      infra "pull $1 ($arch)" docker pull -q "${ref%:*}@${plat}" >/dev/null
      docker tag "${ref%:*}@${plat}" "$ref"
      return
    fi
  fi
  infra "pull $1" docker pull -q "${ref%:*}@${digest}" >/dev/null
  docker tag "${ref%:*}@${digest}" "$ref"
}

# --- cluster lifecycle ------------------------------------------------------

# Every scenario runs against its own KUBECONFIG copy rather than the caller's
# current context: a kind acceptance run must never depend on — or disturb —
# whatever cluster the developer happens to be pointed at.
_kubeconfig_for_cluster() {
  KUBECONFIG="$(mktemp)"; export KUBECONFIG
  # shellcheck disable=SC2153  # CLUSTER is the caller's global (header)
  kind get kubeconfig --name "$CLUSTER" > "$KUBECONFIG"
}

# A half-created cluster is deleted, so the next attempt starts clean.
_create_cluster() { # [KIND_CONFIG]
  kind create cluster --name "$CLUSTER" --wait 90s ${1:+--config "$1"} || { _delete_cluster; return 1; }
}

# cluster_start_bg [KIND_CONFIG] — start creating $CLUSTER in the background, so
# the image builds and pulls that follow overlap it. ensure_cluster waits for it.
_CLUSTER_BG_PID=
cluster_start_bg() {
  _shared_drop_unfit "${1:-}"
  kind get clusters 2>/dev/null | grep -qx "$CLUSTER" && return 0
  _CLUSTER_BG_LOG="$(mktemp)"
  _create_cluster "${1:-}" >"$_CLUSTER_BG_LOG" 2>&1 &
  _CLUSTER_BG_PID=$!
}

ensure_cluster() { # [KIND_CONFIG] — the config only applies when the cluster is created
  if [ -n "$_CLUSTER_BG_PID" ]; then
    wait "$_CLUSTER_BG_PID" || { cat "$_CLUSTER_BG_LOG" >&2; echo "  infra: background cluster creation failed; trying again" >&2; }
    _CLUSTER_BG_PID=
  fi
  _shared_drop_unfit "${1:-}"
  kind get clusters | grep -qx "$CLUSTER" || infra "create kind cluster $CLUSTER" _create_cluster "${1:-}"
  _kubeconfig_for_cluster
  _shared_record "${1:-}"
}

use_existing_cluster() { # HINT — the command that would have created it
  kind get clusters | grep -qx "$CLUSTER" || { echo "no kind cluster '$CLUSTER' — run '${1:-the up subcommand}' first"; exit 1; }
  _kubeconfig_for_cluster
}

# load_images IMG... — import images into $CLUSTER. The ONE image-loading
# boundary: every scenario goes through it, on CI's classic Docker image store
# and on a Docker Desktop workstation alike.
#
# It is not `kind load docker-image`, which streams `docker save` into `ctr
# images import --all-platforms` inside the node and therefore breaks under the
# containerd image store, where a pulled tag keeps its multi-platform INDEX
# identity locally while only this host's platform is materialized: the node is
# asked for manifests that were never fetched and answers "content digest
# sha256:...: not found". Loading images one at a time (which this used to do,
# for the same class of symptom on shared base layers) does not help — the
# missing content is another PLATFORM, not another image.
#
# The decision logic lives in Go, in tests/acceptance/kind/kindload: which
# platform the NODE runs, whether this docker CLI can narrow an export to it,
# whether the resulting archive is self-contained before the node ever sees it,
# and — after loading — whether the reference resolves on every node to the
# config digest that was exported. That last check is what makes a scenario's
# `imagePullPolicy: Never` a guarantee rather than a hope.
load_images() {
  ( cd "$_PACTO_ROOT" && go run ./tests/acceptance/kind/kindload -cluster "$CLUSTER" "$@" )
}

# delete_cluster is every scenario's teardown of its own cluster. On a cluster a
# CI group shares, scripts/ci/kind-scenario.sh resets it after the scenario
# instead (shared_reset), so the next scenario of the group reuses it.
delete_cluster() { [ -n "${PACTO_KIND_SHARED:-}" ] || _delete_cluster; }
_delete_cluster() { kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true; }

down_cluster() { # the `down` subcommand: delete it if it is there, say which happened
  if kind get clusters | grep -qx "$CLUSTER"; then
    kind delete cluster --name "$CLUSTER"; echo "cluster '$CLUSTER' deleted"
  else
    echo "no cluster '$CLUSTER'"
  fi
}

# --- clusters a CI group shares ---------------------------------------------
#
# scripts/ci/kind-scenario.sh runs the scenarios of a grouped ci-e2e-kind job
# one after another on one cluster: it sets PACTO_KIND_SHARED and names the
# group's cluster in KIND_CLUSTER. The first scenario creates the cluster, and
# ensure_cluster records what it holds while still fresh (_shared_record):
# every cluster-scoped object, every namespaced one no other object owns (the
# garbage collector takes the rest with their owners), the kube-system
# ConfigMaps and the containerd registry directories of the nodes. After a scenario passes,
# shared_reset deletes whatever the record lacks, so the next scenario starts
# on a cluster as fresh as a new one, with the images already loaded.
#
# The cluster is created again instead when the next scenario asks for
# another kind config, when its control plane writes an audit log (a scenario
# that reads the log must find only its own writes), and when the reset cannot
# bring it back to the record: an object that will not go, a kube-system
# ConfigMap a scenario changed (CoreDNS hosts) or no record at all.

_SHARED_DIR="${RUNNER_TEMP:-/tmp}/kind-shared"
# Kept out of the record: events come and go, and the endpoints controller
# writes Endpoints for the Services it reads.
_SHARED_VOLATILE='events|events.events.k8s.io|endpoints|nodes|componentstatuses|certificatesigningrequests.certificates.k8s.io'

# _shared_state — the record's directory for the cluster now named $CLUSTER
# (the control plane's container id tells a recreated cluster from the one
# recorded); empty when that cluster does not run.
_shared_state() {
  local id
  id="$(docker inspect -f '{{.Id}}' "$CLUSTER-control-plane" 2>/dev/null)" || return 0
  echo "$_SHARED_DIR/$CLUSTER-${id:0:12}"
}

_shared_config() { if [ -n "${1:-}" ]; then cksum < "$1" | cut -d' ' -f1; else echo none; fi; }

# _shared_drop_unfit [KIND_CONFIG] — deletes the group's cluster when this
# scenario may not reuse it. A cluster with no record was created by this
# scenario and is kept.
_shared_drop_unfit() {
  [ -n "${PACTO_KIND_SHARED:-}" ] || return 0
  local st why=''
  st="$(_shared_state)"
  [ -n "$st" ] && [ -f "$st/config" ] || return 0
  if [ -f "$st/audit" ]; then
    why="its control plane writes an audit log"
  elif [ "$(cat "$st/config")" != "$(_shared_config "${1:-}")" ]; then
    why="this scenario asks for another kind config"
  fi
  if [ -z "$why" ]; then
    [ -n "${_SHARED_SAID:-}" ] || echo "  shared cluster $CLUSTER: reused" >&2
    _SHARED_SAID=1
    return 0
  fi
  echo "  shared cluster $CLUSTER: created again, $why" >&2
  _delete_cluster
}

# _shared_objects [content] — one line per object the record counts:
# NAMESPACE|type/name, with - for a cluster-scoped one. With content, each
# line adds a tab and the object as JSON, less what its controllers and the
# apiserver rewrite on their own (status, resourceVersion, managedFields,
# generation and a Deployment's revision count).
_shared_objects() {
  local types names json
  # NAME [SHORTNAMES] APIVERSION NAMESPACED KIND: the kind and group of each
  # type to the name kubectl deletes it by.
  types="$(kubectl api-resources --verbs=list,delete --no-headers 2>/dev/null \
    | awk -v skip="^($_SHARED_VOLATILE)$" '{g = $(NF-2); n = $1; if (g ~ /\//) { sub(/\/.*/, "", g); n = n "." g } else g = ""; if (n !~ skip) print g "|" $NF "|" n}')"
  [ -n "$types" ] || return 1
  names="$(jq -Rn '[inputs | split("|") | {key: (.[0] + "|" + .[1]), value: .[2]}] | from_entries' <<<"$types")"
  json="$(kubectl get "$(cut -d'|' -f3 <<<"$types" | paste -sd, -)" -A -o json 2>/dev/null)"
  [ -n "$json" ] || return 1
  # shellcheck disable=SC2016  # jq program
  jq -r --argjson names "$names" --arg content "${1:-}" '.items[]
    | select(.metadata.namespace == null or (.metadata.ownerReferences // []) == [])
    | select(.metadata.labels["kube-aggregator.kubernetes.io/automanaged"] == null)
    | ((.apiVersion | if test("/") then split("/")[0] else "" end) + "|" + .kind) as $k
    | select($names[$k])
    | "\(.metadata.namespace // "-")|\($names[$k])/\(.metadata.name)" + (if $content == "" then "" else
        "\t" + (del(.status, .metadata.resourceVersion, .metadata.managedFields, .metadata.generation)
          | del(.metadata.annotations["deployment.kubernetes.io/revision"]?) | tojson) end)' <<<"$json" | LC_ALL=C sort -u
}

_shared_kube_system() { kubectl -n kube-system get configmap -o json | jq -S '[.items[] | {name: .metadata.name, data}]'; }

_shared_node_dirs() {
  local node
  for node in $(kind get nodes --name "$CLUSTER" 2>/dev/null); do
    # A fresh node has no certs.d: ls exits 2, which pipefail would turn into
    # the caller's exit under set -e.
    { docker exec "$node" ls /etc/containerd/certs.d 2>/dev/null || true; } | sed "s#^#$node #"
  done | LC_ALL=C sort
}

# _shared_record [KIND_CONFIG] — what the fresh cluster holds, once per cluster.
_shared_record() {
  [ -n "${PACTO_KIND_SHARED:-}" ] || return 0
  local st
  st="$(_shared_state)"
  [ -n "$st" ] && [ ! -f "$st/config" ] || return 0
  mkdir -p "$st"
  _shared_objects > "$st/objects" || { echo "  shared cluster $CLUSTER: could not list its objects; it will not be reused" >&2; : > "$st/audit"; }
  _shared_kube_system > "$st/kube-system" || true
  _shared_node_dirs > "$st/certs.d"
  if [ -n "${1:-}" ] && grep -q audit-log-path "$1"; then : > "$st/audit"; fi
  _shared_config "${1:-}" > "$st/config" # last: the record is whole once it is there
}

# _shared_new STATE — the objects the record lacks; fails when the cluster
# cannot be listed.
_shared_new() {
  local now
  now="$(_shared_objects)" && [ -n "$now" ] || return 1
  LC_ALL=C comm -13 "$1/objects" - <<<"$now"
}
_shared_pick() { grep "$@" || true; }

# _shared_delete — deletes each NAMESPACE|type/name line of stdin without
# waiting; _shared_unblock drops the finalizers of each instead (the
# controller that would have cleared them went with its namespace).
_shared_delete() { _shared_each delete --ignore-not-found --wait=false; }
_shared_unblock() { _shared_each patch --type=merge -p '{"metadata":{"finalizers":null}}'; }
_shared_each() {
  local l
  while read -r l; do
    [ -n "$l" ] || continue
    if [ "${l%%|*}" = - ]; then
      kubectl "$1" "${l#*|}" "${@:2}" >/dev/null 2>&1 || true
    else
      kubectl -n "${l%%|*}" "$1" "${l#*|}" "${@:2}" >/dev/null 2>&1 || true
    fi
  done
}

# _shared_left RECORD [KEEP] — sets all to what _shared_clear has left to delete.
_shared_left() { all="$(_shared_new "$1")" || return 1; [ -z "${2:-}" ] || all="$(_shared_pick -vE "$2" <<<"$all")"; }

# _shared_clear RECORD [KEEP] — deletes what RECORD/objects lacks, keeping the
# lines KEEP (an extended regular expression) matches; prints why and fails
# when something will not go. The order matters: webhooks and aggregated APIs
# first (a webhook whose service is gone refuses every write it matches), then
# the namespaces and what was added to the ones the record holds, then the
# cluster-scoped rest, CRDs included.
_shared_clear() {
  local all round
  _shared_left "$@" || { echo "the cluster could not be listed"; return 1; }
  _shared_pick -E '^-\|(validatingwebhookconfigurations|mutatingwebhookconfigurations|apiservices)\.' <<<"$all" | _shared_delete
  _shared_pick -E '^-\|namespaces/' <<<"$all" | _shared_delete
  # What was added to a namespace the record holds; a new namespace takes
  # its objects with it.
  awk -F'|' -v gone="$(sed -n 's#^-|namespaces/##p' <<<"$all" | paste -sd' ' -)" \
    'BEGIN { n = split(gone, a, " "); for (i = 1; i <= n; i++) g[a[i]] = 1 } $1 != "-" && !($1 in g)' <<<"$all" | _shared_delete
  _shared_pick -E '^-\|' <<<"$all" | _shared_pick -vE '^-\|(namespaces/|validatingwebhookconfigurations\.|mutatingwebhookconfigurations\.|apiservices\.)' | _shared_delete
  for round in $(seq 1 60); do
    _shared_left "$@" || { echo "the cluster could not be listed"; return 1; }
    [ -n "$all" ] || return 0
    [ "$round" -ne 20 ] && [ "$round" -ne 40 ] || _shared_unblock <<<"$all"
    # What a controller wrote again once its owner went (a package's
    # Functions) is deleted again.
    [ $((round % 5)) -ne 0 ] || _shared_delete <<<"$all"
    sleep 3
  done
  echo "$(head -5 <<<"$all" | paste -sd' ' -) would not go"
  return 1
}

# shared_reset — brings the group's cluster ($CLUSTER) back to the install the
# last scenario recorded (shared_install_record), or else to its fresh record,
# or deletes it when it cannot, so the next scenario creates a fresh one.
shared_reset() {
  local st why=''
  st="$(_shared_state)"
  [ -n "$st" ] || return 0
  if [ -d "$st/install" ]; then
    if why="$(_shared_install_reset "$st/install")"; then
      echo "  shared cluster $CLUSTER: reset to its install" >&2
      return 0
    fi
    # A profile platform install reset to fresh and installed again on the
    # same cluster leaves Crossplane's core init denied by the installer
    # admission binding ("no params found"): the next scenario gets a new
    # cluster instead.
    echo "  shared cluster $CLUSTER: deleted, install dropped, $why" >&2
    rm -rf "$st/install"
    _delete_cluster
    return 0
  fi
  if [ ! -f "$st/config" ] || [ -f "$st/audit" ]; then
    why="it has no record to reset to or writes an audit log"
  elif ! _kubeconfig_for_cluster; then
    why="the cluster could not be listed"
  elif ! why="$(_shared_clear "$st")"; then
    :
  elif ! _shared_kube_system | cmp -s - "$st/kube-system"; then
    why="a kube-system ConfigMap changed"
  fi
  if [ -n "$why" ]; then
    echo "  shared cluster $CLUSTER: deleted, $why" >&2
    _delete_cluster
    return 0
  fi
  # The registry directories scenarios wrote for containerd (node_pulls_from_registry).
  _shared_node_dirs | LC_ALL=C comm -13 "$st/certs.d" - | while read -r node dir; do
    docker exec "$node" rm -rf "/etc/containerd/certs.d/$dir"
  done
  echo "  shared cluster $CLUSTER: reset to fresh" >&2
}

# --- an install a CI group shares --------------------------------------------
#
# On a shared cluster one install can serve the scenarios of a group that
# install the same thing (idp_starter_install, keyed by idp_install_key). The
# first scenario installs and records it (shared_install_record): the objects
# then, their content, the helm release's revision, the namespaces whose pods
# hold state and the scratch directory (keys, certificate authority, values).
# After a scenario passes, shared_reset brings the install back: it rolls the
# release back to that revision, deletes what the scenario added, restarts the
# pods of those namespaces (the in-cluster registry starts empty, the
# controllers drop their caches) and compares the content. When any of it
# fails, or the next scenario keys another install, the install is dropped and
# the cluster reset to fresh, so that scenario installs on its own.
# PACTO_KIND_SHARE_INSTALL=0 turns the sharing off and keeps the cluster's.

# _shared_fingerprint RELEASE — the content of the recorded objects that a
# scenario must leave as it found them: Leases renew on their own, and the
# release's own records change with every rollback.
_shared_fingerprint() {
  _shared_objects content | _shared_pick -vE "^[^|]*\|(leases\.coordination\.k8s\.io/|secrets/sh\.helm\.release\.v1\.$1\.v[0-9]+([[:blank:]]|$))"
}

# _shared_pods_ready NAMESPACE — it runs pods and every one is Ready or done.
_shared_pods_ready() {
  kubectl -n "$1" get pods -o json 2>/dev/null | jq -e '(.items | length) > 0
    and all(.items[]; .status.phase == "Succeeded" or any(.status.conditions[]?; .type == "Ready" and .status == "True"))' >/dev/null
}

# _shared_install_reset DIR — brings the install DIR records back; prints why
# and fails when it cannot.
_shared_install_reset() {
  local rel ns rev now n changed restart=()
  read -r rel ns rev < "$1/release"
  read -r -a restart < "$1/restart"
  _kubeconfig_for_cluster || { echo "the cluster could not be listed"; return 1; }
  now="$(helm history "$rel" -n "$ns" --max 1 -o json 2>/dev/null | jq -r '.[-1].revision // empty')"
  [ -n "$now" ] || { echo "the release $rel is gone"; return 1; }
  if [ "$now" != "$rev" ]; then
    helm rollback "$rel" "$rev" -n "$ns" --wait --timeout 300s >/dev/null 2>&1 || { echo "helm rollback $rel $rev failed"; return 1; }
  fi
  _shared_clear "$1" "^$ns\|secrets/sh\.helm\.release\.v1\.$rel\.v[0-9]+$" || return 1
  # Crossplane keeps running: the operator decides its adapter at start, and
  # only while Crossplane serves.
  for n in "${restart[@]}"; do
    kubectl -n "$n" delete pod -l 'app notin (crossplane,crossplane-rbac-manager)' --wait=true --timeout=180s >/dev/null 2>&1 \
      || { echo "the pods of $n would not restart"; return 1; }
  done
  for n in "${restart[@]}"; do
    eventually 100 _shared_pods_ready "$n" || { echo "the pods of $n never read Ready"; return 1; }
  done
  changed="$(_shared_fingerprint "$rel" | diff "$1/fingerprint" - | sed -n 's/^[<>] //p' | cut -f1 | LC_ALL=C sort -u | head -5 | paste -sd' ' -)"
  [ -z "$changed" ] || { echo "$changed changed"; return 1; }
}

# shared_install KEY — on a shared cluster, succeeds when the cluster holds
# the install KEY names, brought back by shared_reset, and sets WORK to a copy
# of the scratch directory it left. When the cluster holds another install,
# resets it to fresh and fails, as it does with no install: the caller installs.
shared_install() {
  [ -n "${PACTO_KIND_SHARED:-}" ] && [ "${PACTO_KIND_SHARE_INSTALL:-1}" != 0 ] || return 1
  local st
  st="$(_shared_state)"
  [ -n "$st" ] && [ -d "$st/install" ] || return 1
  if [ "$(cat "$st/install/key")" = "$1" ]; then
    WORK="$(mktemp -d)"
    cp -R "$st/install/work/." "$WORK/"
    _kubeconfig_for_cluster
    echo "  shared cluster $CLUSTER: install reused" >&2
    return 0
  fi
  echo "  shared cluster $CLUSTER: it holds another install" >&2
  rm -rf "$st/install"
  shared_reset
  return 1
}

# shared_install_record KEY RELEASE NAMESPACE RESTART_NAMESPACE... — records
# the install now on the shared cluster, under KEY, with WORK its scratch
# directory, for the next scenario of the group (shared_install).
shared_install_record() {
  [ -n "${PACTO_KIND_SHARED:-}" ] && [ "${PACTO_KIND_SHARE_INSTALL:-1}" != 0 ] || return 0
  local st d rev
  st="$(_shared_state)"
  [ -n "$st" ] && [ -f "$st/config" ] && [ ! -f "$st/audit" ] || return 0
  d="$st/install.new"
  rm -rf "$d" && mkdir -p "$d/work" && cp -R "$WORK/." "$d/work/"
  rev="$(helm history "$2" -n "$3" --max 1 -o json 2>/dev/null | jq -r '.[-1].revision // empty')"
  if [ -z "$rev" ] || ! _shared_objects > "$d/objects" || ! _shared_fingerprint "$2" > "$d/fingerprint"; then
    echo "  shared cluster $CLUSTER: install not recorded" >&2
    rm -rf "$d"
    return 0
  fi
  echo "$2 $3 $rev" > "$d/release"
  echo "${*:4}" > "$d/restart"
  echo "$1" > "$d/key"
  rm -rf "$st/install" && mv "$d" "$st/install" # last: the record is whole once it is there
}

# --- images and charts ------------------------------------------------------

_PACTO_PLAN_BUILT=

# release_version GROUP (core|kubernetes) — the version the release plan assigns.
# The plan is rebuilt once per run, then read with node, which the plan builder
# already requires. Reading it with a second interpreter only added a dependency.
release_version() {
  if [ -z "$_PACTO_PLAN_BUILT" ]; then
    node "$_PACTO_ROOT/release/scripts/build-release-plan.mjs" >/dev/null 2>&1
    _PACTO_PLAN_BUILT=1
  fi
  node -e 'process.stdout.write(require(process.argv[1]).groups[process.argv[2]].version)' \
    "$_PACTO_ROOT/release/release-plan.json" "$1"
}

# load_built_images IMG... — docker load $PACTO_KIND_IMAGES and confirm it holds
# every IMG. Fails (so the caller builds) when the variable is unset, the file is
# missing or unreadable, or an IMG is not in it.
load_built_images() {
  [ -n "${PACTO_KIND_IMAGES:-}" ] || return 1
  local img
  if [ ! -f "$PACTO_KIND_IMAGES" ] || ! docker load -i "$PACTO_KIND_IMAGES" >/dev/null; then
    echo "could not load $PACTO_KIND_IMAGES: building the images instead"
    return 1
  fi
  for img in "$@"; do
    docker image inspect "$img" >/dev/null 2>&1 || { echo "$PACTO_KIND_IMAGES has no $img: building the images instead"; return 1; }
  done
  echo "loaded $* from $PACTO_KIND_IMAGES"
}

# build_operator_images OP_IMG DASH_IMG VERSION — the two production builds.
# They are coupled by name only: the operator deploys the dashboard image baked
# in at build time through its DASHBOARD_IMAGE build-arg, a string, so the two
# build at the same time.
#
# --load forces the result into the local docker image store even when the
# default buildx builder uses the docker-container driver (otherwise the image
# lives only in buildkit's cache and `kind load docker-image` fails with
# "content digest not found").
#
# PACTO_KIND_IMAGES=FILE loads both from the archive CI's delivery-images job
# saved (delivery.sh DELIVERY_SAVE_IMAGES: this function, the same tags) instead
# of building them; a missing or mismatched archive falls back to the build.
build_operator_images() {
  load_built_images "$1" "$2" && return
  section "build the dashboard (root Dockerfile) and operator (production root context) images"
  docker build --load -f "$_PACTO_ROOT/Dockerfile" -t "$2" "$_PACTO_ROOT" &
  local dash=$!
  docker build --load -f "$_PACTO_ROOT/integrations/kubernetes/Dockerfile" \
    --build-arg VERSION="$3" --build-arg DASHBOARD_IMAGE="$2" -t "$1" "$_PACTO_ROOT" || { wait "$dash"; return 1; }
  wait "$dash"
}

# package_chart CHART_DIR [helm package args...] — prints the packaged .tgz path.
# Each call packages into its OWN empty directory, so the path is unambiguous
# without pattern-matching a shared /tmp directory that a previous run, or the
# scenario's own second package call, also wrote into.
package_chart() {
  local src="$1" dir; shift
  dir="$(mktemp -d)"
  helm package "$src" "$@" -d "$dir" >/dev/null
  ls "$dir"/*.tgz
}

build_pacto() { # prints the path to a freshly built pacto binary
  local bin; bin="$(mktemp)"
  # A failed build must stop the caller, never leave it an empty mktemp file.
  # From the repository root, so the caller's directory and its go.work never pick the module.
  # The module proxy drops a stream now and then (INTERNAL_ERROR); fetching is idempotent, so the
  # download is retried and the build itself runs once, so a compile error still fails at once.
  local try
  for try in 1 2 3; do
    (cd "$_PACTO_ROOT" && go mod download) >&2 && break
    [ "$try" = 3 ] && fail "downloading pacto's modules failed"
    sleep $((try * 5))
  done
  (cd "$_PACTO_ROOT" && go build -o "$bin" ./cmd/pacto) >&2 || fail "building pacto failed"
  echo "$bin"
}

# --- workloads --------------------------------------------------------------

wait_ready() { # DEPLOY [TIMEOUT] — a Deployment the chart creates
  kubectl -n "$NS" rollout status "deployment/$1" --timeout="${2:-180s}"
}

deploy_exists() { kubectl -n "$NS" get deploy "$1" >/dev/null 2>&1; }

# wait_managed_ready DEPLOY [TIMEOUT] — a Deployment the OPERATOR creates.
# `helm --wait` cannot cover these: they do not exist when helm returns, so
# waiting on the rollout has to wait for the object first.
wait_managed_ready() {
  eventually 40 deploy_exists "$1" || fail "the operator never created deployment/$1"
  wait_ready "$1" "${2:-150s}"
}

# wait_evidence_trusts_adapter [TIMEOUT] — once the Crossplane adapter runs,
# the operator mounts its managed trust into pacto-evidence and rolls it.
# The Deployment is Recreate, so the Evidence Server answers nothing while it
# rolls: a gate read in that gap says Unknown. Wait for the new pod first.
evidence_trusts_adapter() {
  [ -n "$(kubectl -n "$NS" get deploy pacto-evidence \
    -o jsonpath='{.spec.template.metadata.annotations.pacto\.trianalab\.io/checksum-trust-managed}' 2>/dev/null)" ]
}
wait_evidence_trusts_adapter() {
  eventually 60 evidence_trusts_adapter || fail "pacto-evidence never mounted the adapter's managed trust"
  wait_ready pacto-evidence "${1:-180s}" >/dev/null || fail "pacto-evidence is not Ready on the adapter's managed trust"
}

pacto_status() { # NS NAME — the CR's contractStatus, empty while it has none
  kubectl -n "$1" get pacto "$2" -o jsonpath='{.status.contractStatus}' 2>/dev/null || true
}

# wait_pacto_status NS NAME WANT — poll for a reconciled verdict. On timeout it
# prints what it last saw and the tail of the CR: a status that never arrives is
# otherwise only diagnosable by reading operator logs backwards.
wait_pacto_status() {
  local last=""
  for _ in $(seq 1 60); do
    last="$(pacto_status "$1" "$2")"
    [ "$last" = "$3" ] && return 0
    sleep 3
  done
  echo "  wanted $2 contractStatus=$3, last saw '$last'" >&2
  kubectl -n "$1" get pacto "$2" -o yaml | tail -30 >&2 || true
  return 1
}

# --- fixtures ---------------------------------------------------------------

# PACTO_REGISTRY_IMAGE is the in-cluster registry every scenario runs against.
#
# It is zot, not `registry:2`, because the OCI 1.1 Referrers API is not optional
# here: accepted evidence IS a referrer of a contract revision, and Pacto refuses
# oras-go's legacy referrers-tag fallback, so a registry without the native
# endpoint makes the Evidence Server permanently not-ready. CNCF distribution
# implements no referrers endpoint at all — not in 2.x and not in 3.x — and the
# ORAS CLI hides that by falling back to the tag scheme client-side, which is
# exactly the silence this harness must not run on. zot-minimal is the smallest
# conformant option: same port, same /var/lib/registry, no CVE-database
# downloads to make a demo depend on the network.
#
# Pinned to a released tag and its index digest (the same pin as the Compose
# demo's ComposeDefaultRegistryImage), so a tag moved upstream cannot change what
# a run tests. The node knows it by the tag: pull_pinned tags the digest locally.
# shellcheck disable=SC2034  # read by the scenarios that source this file
PACTO_REGISTRY_IMAGE="ghcr.io/project-zot/zot-minimal:v2.1.20@sha256:73f26433b341f4a319963f7c5e169858663a10565e4037e71605737daee202ee"

# PACTO_CROSSPLANE_IMAGE is the image of the upstream Crossplane chart the
# operator chart vendors (files/crossplane, platform.crossplane.install):
# the core, its init container and the RBAC manager all run it. Pinned to the
# chart's appVersion tag and its multi-platform index digest (`docker buildx
# imagetools inspect xpkg.crossplane.io/crossplane/crossplane:v2.4.3`,
# 2026-11-23); bump both with the vendored chart. The pods pull IfNotPresent,
# so the image load_images puts on the node is the one that runs.
# shellcheck disable=SC2034  # read by platform.sh
PACTO_CROSSPLANE_IMAGE="xpkg.crossplane.io/crossplane/crossplane:v2.4.3@sha256:1c66261d805a73cade46e2ac94b665c73aebd4a00844de5fcae4bcadaa2be638"

# install_registry — an in-cluster OCI registry in $NS, ready to be pushed to.
# Plain HTTP, so callers must also teach whatever resolves from it to treat the
# service host as insecure. imagePullPolicy: Never, because the image is loaded
# into the node rather than pulled from the internet by every kind node in CI.
#
# The pull stays unconditional and needs no protecting: the registry image is a
# multi-platform index, and the host's copy of it is a multi-platform index whose
# other platforms are not present — the very artifact that used to break the
# load. load_images narrows it at load time, so re-pulling cannot restore a
# broken state and there is no pre-flattened local image for a later pull to
# overwrite. A scenario that already put the image on the host under its tag
# (the delivery demo loads it from CI's one-time pull) sets
# PACTO_REGISTRY_IMAGE_PRESENT and the pull is skipped.
#
# zot's own config with docker2s2 compat: zot refuses a Docker schema 2
# manifest by default, and a docker push from the classic image store (CI's
# runners) writes one. Every registry Pacto meets in practice takes it.
install_registry() {
  [ -n "${PACTO_REGISTRY_IMAGE_PRESENT:-}" ] || pull_pinned "$PACTO_REGISTRY_IMAGE"
  load_images "${PACTO_REGISTRY_IMAGE%@*}"
  kubectl -n "$NS" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ConfigMap
metadata: { name: pacto-registry-config }
data:
  config.json: '{"storage":{"rootDirectory":"/var/lib/registry"},"http":{"address":"0.0.0.0","port":"5000","compat":["docker2s2"]},"log":{"level":"debug"}}'
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: pacto-registry, labels: { app: pacto-registry } }
spec:
  replicas: 1
  selector: { matchLabels: { app: pacto-registry } }
  template:
    metadata: { labels: { app: pacto-registry } }
    spec:
      containers:
      - name: registry
        image: ${PACTO_REGISTRY_IMAGE%@*}
        imagePullPolicy: Never
        ports: [ { containerPort: 5000 } ]
        volumeMounts: [ { name: config, mountPath: /etc/zot, readOnly: true } ]
      volumes: [ { name: config, configMap: { name: pacto-registry-config } } ]
---
apiVersion: v1
kind: Service
metadata: { name: pacto-registry }
spec:
  selector: { app: pacto-registry }
  ports: [ { port: 5000, targetPort: 5000 } ]
YAML
  wait_ready pacto-registry 120s
}

# node_pulls_from_registry — the nodes do not resolve cluster names, so the
# in-cluster registry name ($REG_HOST) is mapped to its ClusterIP for
# containerd. The cluster must be created with containerd's config_path set to
# /etc/containerd/certs.d, which is where it reads per-registry hosts.toml.
node_pulls_from_registry() {
  local ip node dir="/etc/containerd/certs.d/$REG_HOST"
  ip="$(kubectl -n "$NS" get svc pacto-registry -o jsonpath='{.spec.clusterIP}')"
  for node in $(kind get nodes --name "$CLUSTER"); do
    docker exec "$node" mkdir -p "$dir"
    printf 'server = "http://%s:5000"\n[host."http://%s:5000"]\n  capabilities = ["pull", "resolve"]\n' "$ip" "$ip" \
      | docker exec -i "$node" tee "$dir/hosts.toml" >/dev/null
  done
}

# PACTO_NOREFERRERS_REGISTRY_IMAGE is CNCF distribution, which serves no
# Referrers API (registry:3.1.2 answers /v2/<repo>/referrers/<digest> with a
# 404), as GHCR does not either. It is only ever the tag-mode streams and
# approvals registry of the delivery registrytags phase: contracts, evidence
# and everything else stay on zot. Pinned to the tag and its multi-platform
# index digest (`crane digest docker.io/library/registry:3.1.2`, 2026-11-18;
# the `3` and `3.1` tags named the same index that day). delivery.sh pulls
# and loads it with the other images of the run.
# shellcheck disable=SC2034  # read by delivery.sh and delivery-registry-tags.sh
PACTO_NOREFERRERS_REGISTRY_IMAGE="registry:3.1.2@sha256:82f6ff4a7f982960c8aa51617fea3aabc485df6e55cce80d22deb1de36f1bc3c"

# install_noreferrers_registry — distribution in $NS as pacto-registry-tags,
# plain HTTP on 5000, from the image the run already loaded into the node.
install_noreferrers_registry() {
  kubectl -n "$NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: { name: pacto-registry-tags, labels: { app: pacto-registry-tags } }
spec:
  replicas: 1
  selector: { matchLabels: { app: pacto-registry-tags } }
  template:
    metadata: { labels: { app: pacto-registry-tags } }
    spec:
      containers:
      - { name: registry, image: ${PACTO_NOREFERRERS_REGISTRY_IMAGE%@*}, imagePullPolicy: Never, ports: [ { containerPort: 5000 } ] }
---
apiVersion: v1
kind: Service
metadata: { name: pacto-registry-tags }
spec:
  selector: { app: pacto-registry-tags }
  ports: [ { port: 5000, targetPort: 5000 } ]
YAML
  wait_ready pacto-registry-tags 120s
}

# trust_keypair PACTO_BIN [KEY_ID] [PRODUCER] — a producer keypair plus the
# Secret the Evidence Server mounts as its trust store. Prints the key directory;
# the private half stays there for the caller to sign with.
#
# The public key's FILENAME is the trust binding: `<producer>__<keyId>.pub`
# authorizes exactly that producer, and a bare `<keyId>.pub` authorizes a producer
# named after the key id. So the filename is read back off disk rather than
# reconstructed here — reconstructing it is how a scenario ends up installing one
# binding and signing under another, which the server rejects at ingestion with a
# producer mismatch that says nothing about the cause.
trust_keypair() {
  local bin="$1" keyid="${2:-demo}" producer="${3:-}"
  local keydir; keydir="$(mktemp -d)"
  local -a args=(evidence keygen --out "$keydir" --key-id "$keyid")
  [ -n "$producer" ] && args+=(--producer "$producer")
  "$bin" "${args[@]}" >/dev/null
  local pub; pub="$(ls "$keydir"/*.pub)"
  kubectl -n "$NS" create secret generic pacto-evidence-trust --from-file="$(basename "$pub")=$pub" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  echo "$keydir"
}

# push_bundle PACTO_BIN LOCAL_PORT DIR REPO:TAG [HOST] — publish a bundle through a
# forwarded registry port; prints the resolved manifest digest.
#
# With HOST (the in-cluster registry host), the bundle is pushed AS HOST: the
# forwarded port serves as a plain-HTTP proxy, so the organization index entry
# the push writes names HOST, the host the cluster reads the index from. An
# entry naming 127.0.0.1:PORT is "on another host" there and is never used, so
# a `pacto impact --running` gate reading it is partial.
#
# The push output is CAPTURED rather than piped straight into grep. Piped, a
# failed push produced no match, `grep` exited 1, and under `set -o pipefail`
# that killed the whole script at that line with every word of the actual error
# already consumed by the pipe. Held in a variable it can be printed — to
# stderr, because stdout here is the digest the caller captures.
push_bundle() {
  local out digest
  if [ -n "${5:-}" ]; then
    out="$(HTTP_PROXY="http://127.0.0.1:$2" NO_PROXY="" no_proxy="" PACTO_INSECURE_REGISTRIES="$5" \
      "$1" push "oci://$5/demo/$4" -p "$3" 2>&1)" || true
  else
    out="$(PACTO_INSECURE_REGISTRIES="127.0.0.1:$2" "$1" push "oci://127.0.0.1:$2/demo/$4" -p "$3" 2>&1)" || true
  fi
  digest="$(printf '%s' "$out" | grep -oE 'sha256:[0-9a-f]{64}' | head -1 || true)"
  [ -n "$digest" ] || { echo "  push of $4 resolved no digest; output was:" >&2; printf '%s\n' "$out" >&2; }
  printf '%s' "$digest"
}

# --- diagnostics and teardown -----------------------------------------------

# The pacto components a script may deploy; logs are dumped for whichever exist.
_PACTO_DEPLOYS=(pacto-operator pacto-dashboard pacto-evidence)

# dump_diag NS — best-effort cluster diagnostics for a failed run. Every command
# is guarded with `|| true` so the dump NEVER changes the caller's exit code — it
# runs inside an EXIT trap that must preserve the real failure code.
dump_diag() {
  local ns="${1:-}" d
  echo "== DIAGNOSTICS (namespace: ${ns:-<none>}) =="
  echo "--- pods (all namespaces) ---"
  kubectl get pods -A || true
  echo "--- events ($ns, by time) ---"
  kubectl get events -n "$ns" --sort-by=.lastTimestamp || true
  echo "--- deployments ($ns) ---"
  kubectl describe deploy -n "$ns" || true
  # The Pacto CRs carry the verdict AND the findings that produced it. Without
  # them a status that never reaches Compliant is only diagnosable by reading
  # operator logs backwards, which is how this dump earned its place.
  echo "--- pacto CRs (all namespaces) ---"
  kubectl get pactos -A -o yaml || true
  for d in "${_PACTO_DEPLOYS[@]}"; do
    echo "--- logs deploy/$d ($ns) ---"
    kubectl logs -n "$ns" "deploy/$d" --all-containers --tail=200 || true
    echo "--- logs deploy/$d ($ns, previous) ---"
    kubectl logs -n "$ns" "deploy/$d" --all-containers --previous --tail=200 || true
  done
  echo "--- pvc ($ns) ---"
  kubectl get pvc -n "$ns" -o wide || true
  # Evidence-specific diagnostics (best-effort; only when the component exists).
  # The store is the contract registry, so the diagnosable question is whether the
  # server can READ it: readiness names the subject that would not resolve, and
  # the targets DTO carries the health block (ready / partial / unavailable, with
  # the failed-subject and unreadable-artifact counts) that distinguishes "nothing
  # was reported" from "the registry could not be read". Neither leaks a secret.
  if kubectl -n "$ns" get deploy pacto-evidence >/dev/null 2>&1; then
    echo "--- evidence readiness/health ($ns) ---"
    kubectl -n "$ns" exec deploy/pacto-evidence -- sh -c 'wget -qO- http://127.0.0.1:8686/api/evidence/v1/ready; echo; wget -qO- http://127.0.0.1:8686/api/evidence/v1/health; echo' 2>/dev/null || true
    echo "--- evidence registry read state ($ns) ---"
    kubectl -n "$ns" exec deploy/pacto-evidence -- sh -c 'wget -qO- http://127.0.0.1:8686/api/evidence/v1/targets' 2>/dev/null | head -30 || true
  fi
}

# pf LOCAL_PORT TARGET REMOTE_PORT — prints the pid on stdout, waits on readiness.
#
# Three scripts each grew their own copy of this, two of them ending in a flat
# `sleep 2`. That sleep WAS the flake: on a loaded runner the tunnel is not
# listening yet when the next command connects, and callers that pipe their
# output (`pacto push ... | grep -oE 'sha256:...'`) swallow the connection error
# entirely — so the script died under `set -e` with no message at all, at a line
# that looked innocent. A readiness wait is the fix; a longer sleep is not.
#
# ANY HTTP response means ready: the request reached the pod and bytes came back.
# A 404 from a registry root proves the tunnel exactly as well as a 200 from the
# dashboard does, which is why this is a bare `curl`, not `curl -f`.
#
# The forward is RESPAWNED rather than waited on, because `kubectl port-forward`
# to a Service with no ready endpoint does not wait — it exits immediately. Every
# caller that reconnects after a restart hits exactly that: the pod is
# ContainerCreating, kubectl dies at once, and a single spawn turns a
# sixty-second readiness wait into a one-second failure. Respawning keeps the
# window the window.
#
# The failure goes to STDERR on purpose — stdout is the pid, and every call site
# captures it in `$(...)`, so a message written to stdout would be swallowed too.
#
# The port is claimed BEFORE the first spawn, because "something answers on this
# port" and "my port-forward works" are not the same statement and this function
# used to conflate them. A process that already holds lport stops kubectl from
# binding; kubectl exits at once, the curl below is answered by the squatter, and
# pf reports success. Every later assertion then interrogates a stranger — a
# positive one fails against a product that is fine, and a negative one
# (`! grep -q ...`) passes against a product that is not. Observed for real: a
# `python3 -m http.server` on 8080 turned a healthy Evidence Server run red.
# Refuse the port instead of testing someone else's server.
pf() {
  local lport="$1" target="$2" rport="$3" pid=""
  if curl -sS -o /dev/null --max-time 2 "http://127.0.0.1:${lport}/" 2>/dev/null; then
    echo "  FAIL: 127.0.0.1:${lport} already answers before the port-forward to ${target} started — something else holds that port" >&2
    return 1
  fi
  for _ in $(seq 1 60); do
    if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
      kubectl -n "$NS" port-forward "$target" "${lport}:${rport}" >/dev/null 2>&1 &
      pid=$!
    fi
    if curl -sS -o /dev/null --max-time 3 "http://127.0.0.1:${lport}/" 2>/dev/null; then
      echo "$pid"; return 0
    fi
    sleep 1
  done
  kill "$pid" 2>/dev/null || true
  echo "  FAIL: port-forward to $target never answered on 127.0.0.1:${lport}" >&2
  return 1
}

# dash_token_login PORT TOKEN [link] — POST /auth/token to the dashboard
# forwarded to 127.0.0.1:PORT, the way its sign-in page does: its own Origin,
# and {"link": true} when a third argument is given, as the NOTES sign-in link
# posts. Prints the session cookie's value, or the HTTP status, a space and
# the refusal (a cookie value never holds a space).
# The cookie is read from the response headers: __Host- cookies are Secure, and
# a cookie jar over plain HTTP is a curl version question.
dash_token_login() {
  local url="http://127.0.0.1:$1" link="" body hdr cookie
  [ -n "${3:-}" ] && link=',"link":true'
  body="$(mktemp)"
  hdr="$(curl -s -D - -o "$body" -X POST -H "Origin: $url" -H 'Content-Type: application/json' \
    -d "{\"token\":\"$2\"$link}" "$url/auth/token" | tr -d '\r')"
  cookie="$(sed -n 's/^[Ss]et-[Cc]ookie: __Host-pacto-session=\([^;]*\).*/\1/p' <<<"$hdr")"
  if [ -n "$cookie" ]; then
    echo "$cookie"
  else
    echo "$(sed -n 's/^HTTP\/[0-9.]* \([0-9]*\).*/\1/p' <<<"$hdr" | tail -n 1) $(cat "$body")"
  fi
  rm -f "$body"
}

# mcp_rpc URL TOKEN METHOD PARAMS — one JSON-RPC call to the MCP endpoint URL
# (http://host:port/mcp), with TOKEN as the bearer when given; prints the JSON
# answer once (the servers are stateless: no initialize needed). The `t` ends
# the cycle after a stripped SSE data line, which now starts with `{` and would
# otherwise print twice.
mcp_rpc() {
  local auth=(); [ -n "$2" ] && auth=(-H "Authorization: Bearer $2")
  curl -s --max-time 60 "${auth[@]}" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
    -H 'Mcp-Protocol-Version: 2025-06-18' \
    -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"$3\",\"params\":$4}" "$1" | sed -n -e 's/^data: //p' -e t -e '/^{/p'
}
# mcp_tool URL TOKEN NAME ARGS — one tool call's text answer; a refusal prints
# as "ERROR: <text>".
mcp_tool() {
  mcp_rpc "$1" "$2" tools/call "{\"name\":\"$3\",\"arguments\":$4}" |
    jq -r 'if .error then "ERROR: \(.error.message)" elif .result.isError then "ERROR: \(.result.content[0].text)" else .result.content[0].text end'
}

# The session helpers drive a stateful MCP session (protocol 2025-11-25), the
# path an agent that subscribes to change topics takes.
mcp_session_headers=(-H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -H 'Mcp-Protocol-Version: 2025-11-25')
# mcp_session URL TOKEN — initialize a session and print its Mcp-Session-Id;
# empty when the server answered statelessly.
mcp_session() {
  curl -s --max-time 60 -D - -o /dev/null -H "Authorization: Bearer $2" "${mcp_session_headers[@]}" \
    -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"kind","version":"1"}}}' "$1" |
    tr -d '\r' | sed -n 's/^[Mm]cp-[Ss]ession-[Ii]d: //p'
}
# mcp_rpc_session URL TOKEN SESSION METHOD PARAMS — mcp_rpc within SESSION; a
# METHOD under notifications/ is sent as a notification, with no id.
mcp_rpc_session() {
  local id='"id":1,'; [[ "$4" == notifications/* ]] && id=''
  curl -s --max-time 60 -H "Authorization: Bearer $2" -H "Mcp-Session-Id: $3" "${mcp_session_headers[@]}" \
    -d "{\"jsonrpc\":\"2.0\",${id}\"method\":\"$4\",\"params\":$5}" "$1" | sed -n -e 's/^data: //p' -e t -e '/^{/p'
}
# mcp_listen URL TOKEN SESSION OUTFILE — open SESSION's notification stream in
# the background, writing it to OUTFILE; prints the listener's pid.
mcp_listen() {
  curl -sN -H "Authorization: Bearer $2" -H "Mcp-Session-Id: $3" -H 'Accept: text/event-stream' -H 'Mcp-Protocol-Version: 2025-11-25' \
    "$1" >"$4" 2>/dev/null &
  echo $!
}

# --- RBAC ---------------------------------------------------------------------

can_i() { # VERB RESOURCE AS [kubectl args...] — prints yes or no
  local verb="$1" res="$2" as="$3"; shift 3
  kubectl auth can-i "$verb" "$res" --as="$as" "$@" 2>/dev/null || true
}

# The dashboard's TokenReview grant is excluded by name: least-privilege.sh
# checks it exactly, and assert_release_gone's instance-label check still
# catches a leak.
pacto_clusterroles() { kubectl get clusterrole,clusterrolebinding -o name | grep '/pacto' | grep -v -- '-dashboard-tokenreview$' || true; }
count_pacto_clusterroles() { pacto_clusterroles | grep -c . || true; }

assert_release_gone() { # RELEASE
  local left
  left="$(kubectl get role,rolebinding,clusterrole,clusterrolebinding -A -l "app.kubernetes.io/instance=$1" -o name)"
  [ -z "$left" ] || fail "release $1 left RBAC behind: $left"
  for kind in role rolebinding clusterrole clusterrolebinding; do
    left="$(kubectl get "$kind" -A --field-selector metadata.name=pacto-dashboard -o name)"
    [ -z "$left" ] || fail "a $kind named pacto-dashboard is left: $left"
  done
  [ "$(count_pacto_clusterroles)" = "0" ] || fail "ClusterRoles or bindings named pacto* are left: $(pacto_clusterroles)"
  pass "release $1 left no Role, RoleBinding, ClusterRole or ClusterRoleBinding"
}

# keep_or_teardown NS CLUSTER [TEARDOWN_FN] — tear the run down UNLESS
# KEEP_E2E_CLUSTER is set/non-empty, in which case the deployed state is left in
# place for interactive inspection:
#     KEEP_E2E_CLUSTER=1 bash tests/acceptance/kind/<script>.sh
# Default (unset/empty) tears down, so CI never leaks state. TEARDOWN_FN is the
# caller's own cleanup function; if omitted a generic helm-uninstall +
# delete-namespace is used. NS/CLUSTER are arguments (they differ per script:
# pacto-system, pacto-modes, pacto-upgrade) — nothing is hardcoded here.
#
# A failed run in CI (CI set, and the EXIT trap's rc non-zero) is also kept: the
# runner is thrown away anyway, and scripts/ci/kind-diagnostics.sh runs after
# the scenario exits, so it must find the failed state, not a torn-down one.
keep_or_teardown() {
  local ns="${1:-}" cluster="${2:-}" fn="${3:-}"
  if [ -n "${CI:-}" ] && [ "${rc:-0}" -ne 0 ]; then
    echo "== failed in CI — leaving namespace '$ns' in kind cluster '$cluster' for the diagnostics step =="
    return 0
  fi
  if [ -n "${KEEP_E2E_CLUSTER:-}" ]; then
    echo "== KEEP_E2E_CLUSTER set — leaving namespace '$ns' in kind cluster '$cluster' for inspection (KUBECONFIG=${KUBECONFIG:-unset}) =="
    return 0
  fi
  if [ -n "$fn" ]; then
    "$fn"
  else
    helm_teardown "$ns"
  fi
}

helm_teardown() { # NS — the generic cleanup: uninstall the release, drop the namespace
  helm uninstall pacto-operator -n "$1" --wait >/dev/null 2>&1 || true
  kubectl delete ns "$1" --wait=false >/dev/null 2>&1 || true
}

# cluster_approver_role CONTEXT — the ClusterRole pacto-cluster-approver, granting
# approve on clusterjoins.pacto.trianalab.io. The hub authorizes an approval with
# a SubjectAccessReview on that resource, which no API serves, so it is written
# as YAML: `kubectl create clusterrole` refuses a resource discovery does not list.
cluster_approver_role() {
  kubectl --context "$1" apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: pacto-cluster-approver}
rules: [{apiGroups: [pacto.trianalab.io], resources: [clusterjoins], verbs: [approve]}]
YAML
}

# --- audit -------------------------------------------------------------------

# audit_kind_config — prints the path of a kind config whose API server logs
# every write request at Metadata (fixtures/observe), with the policy's
# absolute path filled in.
audit_kind_config() {
  local dir="$_PACTO_ROOT/tests/acceptance/kind/fixtures/observe" out
  out="$(mktemp)"
  sed "s#AUDIT_POLICY_PATH#$dir/audit-policy.yaml#" "$dir/kind-audit.yaml" > "$out"
  echo "$out"
}

# The requests that write nothing: a review is a create the API server
# answers and stores nowhere. The dashboard asks SubjectAccessReviews (or
# LocalSubjectAccessReviews namespace by namespace), the member reviewer a
# SelfSubjectReview and token sign-in a TokenReview. Each is named, so a new
# kind of write is a violation until someone names it here on purpose.
AUDIT_REVIEW_RESOURCES=(selfsubjectaccessreviews subjectaccessreviews localsubjectaccessreviews selfsubjectreviews tokenreviews)

# assert_no_foreign_writes NS — reads the control plane's audit log and fails
# on any write request by a ServiceAccount of NS whose object is in another
# namespace or cluster-scoped, reviews aside. Helm's install of the release's
# CRDs and RBAC is made by the person's credentials, so it is excluded by
# user, never by a list of objects. Prints how many writes it examined; zero
# examined fails too, since then the log proves nothing.
assert_no_foreign_writes() {
  local ns="$1" log examined violations
  log="$(mktemp)"
  docker exec "${CLUSTER}-control-plane" cat /var/log/kubernetes/kube-apiserver-audit.log > "$log" 2>/dev/null \
    || fail "the control plane of $CLUSTER holds no audit log: create the cluster from audit_kind_config (delete an older $CLUSTER first)"
  # shellcheck disable=SC2016  # $ns and $v are jq variables
  local filter='select(.user.username | startswith("system:serviceaccount:" + $ns + ":"))
    | select(.verb as $v | ["create", "update", "patch", "delete", "deletecollection"] | index($v))'
  examined="$(jq -c --arg ns "$ns" "$filter" "$log" | grep -c . || true)"
  violations="$(jq -c --arg ns "$ns" --args "$filter"'
    | select(.objectRef.resource as $r | $ARGS.positional | index($r) | not)
    | select((.objectRef.namespace // "") != $ns)
    | {user: .user.username, verb, resource: .objectRef.resource, namespace: .objectRef.namespace, name: .objectRef.name}' \
    "${AUDIT_REVIEW_RESOURCES[@]}" < "$log")"
  [ "$examined" -gt 0 ] || fail "the audit log holds no write by a ServiceAccount of $ns: the policy or the log path is wrong"
  [ -z "$violations" ] || { echo "$violations" >&2; fail "ServiceAccounts of $ns wrote outside $ns ($(grep -c . <<<"$violations") requests, listed above)"; }
  pass "audit log: $examined writes by ServiceAccounts of $ns examined, 0 outside $ns (reviews excluded: ${AUDIT_REVIEW_RESOURCES[*]})"
}

# coredns_hosts CONTEXT LINE... — pods of that cluster resolve each "IP NAME".
coredns_hosts() {
  local ctx="$1" cf; shift
  cf="$(kubectl --context "$ctx" -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')"
  cf="$(awk -v h="$(printf '%s;' "$@")" '/^ *ready/ && !done {
      print "    hosts {"; n = split(h, a, ";"); for (i = 1; i < n; i++) print "       " a[i]
      print "       fallthrough"; print "    }"; done = 1 } { print }' <<<"$cf")"
  kubectl --context "$ctx" -n kube-system create configmap coredns --from-literal=Corefile="$cf" --dry-run=client -o yaml |
    kubectl --context "$ctx" apply -f - >/dev/null
  kubectl --context "$ctx" -n kube-system rollout restart deploy/coredns >/dev/null
  kubectl --context "$ctx" -n kube-system rollout status deploy/coredns --timeout=120s >/dev/null || fail "CoreDNS of $ctx did not restart"
}
