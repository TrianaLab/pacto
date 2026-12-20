#!/usr/bin/env bash
# kind-scenario.sh SCENARIO — one kind scenario as its own CI step of a grouped
# ci-e2e-kind job (the groups are in .github/ci-selection.json). It runs
# `make test-acceptance-kind-SCENARIO` through kind-run.sh, and when that fails
# collects the diagnostics into the scenario's own directory before anything
# else runs. The exit status is the scenario's: the job fails at the end when
# any scenario failed, and none skips the next.
#
# With KIND_GROUP set (ci.yml sets the job's group), the scenarios of the
# group share one cluster, pacto-KIND_GROUP: lib.sh records it fresh when the
# first scenario creates it, and after each scenario that passed this resets
# it to that record (lib.sh shared_reset), keeping the images it loaded.
# Scenarios that key the same install (idp-catalog-lib.sh idp_install_key)
# share that install too: the reset brings it back instead of removing it. A
# scenario that failed, or a cluster the reset cannot bring back, is deleted,
# so the next scenario creates its own. Every other kind cluster and the
# containers the scenario ran beside them are deleted after each scenario.
# KIND_LAST=true (ci.yml, on the job's last scenario) skips all of that: no
# scenario follows on this runner, and the reset alone took up to ten minutes.
set -uo pipefail
s="$1"
if [ -n "${KIND_GROUP:-}" ]; then
  export PACTO_KIND_SHARED=1 KIND_CLUSTER="pacto-$KIND_GROUP"
fi
out="${RUNNER_TEMP:-/tmp}/diagnostics/$s"
# A scenario the step timeout killed never reached the reset below and left
# its marker: its cluster and records are in no known state, so the next
# scenario starts on a new one.
running="${RUNNER_TEMP:-/tmp}/kind-shared/running"
if [ -f "$running" ]; then
  echo "  $(cat "$running") was stopped before its reset: deleting every kind cluster" >&2
  for c in $(kind get clusters 2>/dev/null); do kind delete cluster --name "$c" >/dev/null 2>&1 || true; done
  rm -rf "${RUNNER_TEMP:-/tmp}/kind-shared"
fi
mkdir -p "${running%/*}" && echo "$s" > "$running"
# Every scenario runs inside a budget under the 60-minute step timeout: a
# wait that never returns then ends here with a FAIL line and leaves time
# for the diagnostics, the reset and the next scenario, where the step
# timeout would kill all of them. timeout signals the whole process group.
budget="${KIND_SCENARIO_BUDGET:-55m}"
timeout --kill-after=30s "$budget" bash scripts/ci/kind-run.sh "$out/run.log" make "test-acceptance-kind-$s"
rc=$?
if [ "$rc" -eq 124 ] || [ "$rc" -eq 137 ]; then
  echo "  FAIL: $s ran past its $budget budget (KIND_SCENARIO_BUDGET): the last section above is the one that never returned" | tee -a "$out/run.log"
fi
[ "$rc" -eq 0 ] || bash scripts/ci/kind-diagnostics.sh "$out"
# agent-infra writes its call metrics to one path; keep each scenario's file
# (metrics/agent-infra.json, metrics/agent-infra-refusals.json).
if [ -f "${RUNNER_TEMP:-/tmp}/agent-infra-metrics.json" ]; then
  mkdir -p "${RUNNER_TEMP:-/tmp}/metrics"
  mv "${RUNNER_TEMP:-/tmp}/agent-infra-metrics.json" "${RUNNER_TEMP:-/tmp}/metrics/$s.json"
fi
pkill -f "kubectl.*port-forward" 2>/dev/null || true
if [ "${KIND_LAST:-}" = true ]; then
  rm -f "$running"
  exit "$rc"
fi
keep=
if [ "$rc" -eq 0 ] && [ -n "${PACTO_KIND_SHARED:-}" ]; then
  keep="$KIND_CLUSTER"
fi
for c in $(kind get clusters 2>/dev/null); do
  [ "$c" = "$keep" ] || kind delete cluster --name "$c" >/dev/null 2>&1 || true
done
if [ -n "$keep" ]; then
  CLUSTER="$keep" bash -c 'source tests/acceptance/kind/lib.sh && shared_reset'
fi
# Only on a CI runner, where every container is the run's own: identity
# providers and registries a scenario ran beside the cluster, and those a
# failed scenario kept for the diagnostics above. The shared cluster's nodes
# stay.
if [ "${GITHUB_ACTIONS:-}" = true ]; then
  nodes="$(docker ps -aq --filter "label=io.x-k8s.kind.cluster=${keep:-none}")"
  docker ps -aq | grep -vxF -e "${nodes:-none}" | xargs -r docker rm -f >/dev/null 2>&1 || true
fi
rm -f "$running"
exit "$rc"
