#!/usr/bin/env bash
# kind-run.sh LOGFILE CMD... — run one kind acceptance in CI, keep its whole
# output in LOGFILE for the artifact upload, and say which kind of failure it
# was:
#
#   infrastructure failed  the harness's infra helper (tests/acceptance/kind/lib.sh)
#                          gave up on cluster creation, an image pull or load, or
#                          a third-party install or rollout. Re-run the job.
#   a check failed         anything else: a claim the scenario makes did not hold.
#
# It reads the INFRASTRUCTURE FAILED line rather than the exit status, because
# `make` turns every failing recipe into exit 2. The exit status is the command's.
set -uo pipefail
# ubuntu-26.04 runners boot with the kernel's inotify limits (128 instances):
# the image writes 1280 to /etc/sysctl.conf, which 26.04 no longer reads
# (actions/runner-images#15108). Two kind clusters run out, and kube-proxy
# dies with "too many open files". Restore what the image meant to set.
[ "${GITHUB_ACTIONS:-}" = true ] && sudo sysctl -qw fs.inotify.max_user_instances=1280 fs.inotify.max_user_watches=655360
log="$1"
shift
mkdir -p "$(dirname "$log")"

# PACTO_XPKG_CACHE (setup-crossplane package-cache) is the Crossplane package
# cache of every package the repository pins (tests/acceptance/kind/xpkgcache).
# Crossplane core fetching a package from xpkg.crossplane.io mid-run is what
# stalled the producers and crossplane scenarios; core never asks the registry
# for a digest-pinned package its cache already holds. So, every second, the
# cache goes into the package-cache volume of every Crossplane pod on every
# kind node, whichever scenario, chart or cluster created it, before core
# starts reconciling packages. A package outside the cache still fetches as
# before.
if [ -d "${PACTO_XPKG_CACHE:-}" ]; then
  (
    while :; do
      for node in $(docker ps -q --filter label=io.x-k8s.kind.cluster 2>/dev/null); do
        docker exec "$node" test -d /pacto-xpkg 2>/dev/null || docker cp "$PACTO_XPKG_CACHE/." "$node:/pacto-xpkg" >/dev/null 2>&1 || continue
        docker exec "$node" sh -c 'for d in /var/lib/kubelet/pods/*/volumes/kubernetes.io~empty-dir/package-cache; do [ -d "$d" ] && cp -n /pacto-xpkg/*.gz "$d"/; done' >/dev/null 2>&1 || true
      done
      sleep 1
    done
  ) &
  seeder=$!
  trap 'kill "$seeder" 2>/dev/null || true' EXIT
fi

"$@" 2>&1 | tee "$log"
rc=${PIPESTATUS[0]}
[ "$rc" -eq 0 ] && exit 0

if line="$(grep -m1 'INFRASTRUCTURE FAILED' "$log")"; then
  title="infrastructure failed"
  msg="${line#*INFRASTRUCTURE FAILED: } — the environment broke, not a check; re-run the job"
else
  title="a check failed"
  msg="$(grep -m1 'FAIL:' "$log" | sed 's/^ *FAIL: *//')"
  msg="${msg:-exit $rc with no FAIL line; see the log artifact}"
fi
echo "::error title=${title}::${msg}"
[ -z "${GITHUB_STEP_SUMMARY:-}" ] || echo "**${title}**: ${msg}" >> "$GITHUB_STEP_SUMMARY"
exit "$rc"
