#!/usr/bin/env bash
# kind-scenario.sh SCENARIO — one kind scenario as its own CI step of a grouped
# ci-e2e-kind job (the groups are in .github/ci-selection.json). It runs
# `make test-acceptance-kind-SCENARIO` through kind-run.sh, and when that fails
# collects the diagnostics into the scenario's own directory before anything
# else runs. Then it deletes every kind cluster and the containers the scenario
# ran beside them, so the next scenario of the group starts on an empty runner
# whether this one passed or failed. The exit status is the scenario's: the job
# fails at the end when any scenario failed, and none skips the next.
set -uo pipefail
s="$1"
out="${RUNNER_TEMP:-/tmp}/diagnostics/$s"
bash scripts/ci/kind-run.sh "$out/run.log" make "test-acceptance-kind-$s"
rc=$?
[ "$rc" -eq 0 ] || bash scripts/ci/kind-diagnostics.sh "$out"
# agent-infra writes its call metrics to one path; keep each scenario's file.
if [ -f "${RUNNER_TEMP:-/tmp}/agent-infra-metrics.json" ]; then
  mkdir -p "${RUNNER_TEMP:-/tmp}/metrics"
  mv "${RUNNER_TEMP:-/tmp}/agent-infra-metrics.json" "${RUNNER_TEMP:-/tmp}/metrics/$s.json"
fi
pkill -f "kubectl.*port-forward" 2>/dev/null || true
kind delete clusters --all >/dev/null 2>&1 || true
# Only on a CI runner, where every container is the run's own: identity
# providers and registries a failed scenario kept for the diagnostics above.
if [ "${GITHUB_ACTIONS:-}" = true ]; then
  docker ps -aq | xargs -r docker rm -f >/dev/null 2>&1 || true
fi
exit "$rc"
