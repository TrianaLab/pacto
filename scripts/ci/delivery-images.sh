#!/usr/bin/env bash
# delivery-images.sh ARCHIVE — build this tree's operator, dashboard and
# pacto-delivery images, at once, and save them to ARCHIVE. CI builds them once
# (the delivery-images job); every kind shard and every delivery-demo shard
# loads the same archive (PACTO_KIND_IMAGES, DELIVERY_LOAD_IMAGES) instead of
# building. The image names are the ones the kind scenarios load: the
# operator and delivery tagged with the kubernetes release version, the
# dashboard with the core one (scenarios/profiles/*.yaml OP_IMG, DL_IMG,
# DASH_IMG; lib.sh build_operator_images).
set -euo pipefail
archive="${1:?usage: delivery-images.sh ARCHIVE}"
root="$(cd "$(dirname "$0")/../.." && pwd)"
node "$root/release/scripts/build-release-plan.mjs" >/dev/null
version() { node -e 'process.stdout.write(require(process.argv[1]).groups[process.argv[2]].version)' "$root/release/release-plan.json" "$1"; }
ver="$(version kubernetes)"
op="localhost:5001/pacto-operator/pacto-controller:$ver"
dl="localhost:5001/pacto-delivery:$ver"
dash="localhost:5001/pacto-dashboard:$(version core)"
logs="$(mktemp -d)"
docker build --load -f "$root/Dockerfile" -t "$dash" "$root" > "$logs/dashboard.log" 2>&1 &
pids=("$!")
docker build --load -f "$root/integrations/kubernetes/Dockerfile" --build-arg VERSION="$ver" \
  --build-arg DASHBOARD_IMAGE="$dash" -t "$op" "$root" > "$logs/operator.log" 2>&1 &
pids+=("$!")
docker build --load -f "$root/integrations/kubernetes/Dockerfile" --build-arg VERSION="$ver" \
  --target delivery --build-arg CMD=cmd/delivery -t "$dl" "$root" > "$logs/delivery.log" 2>&1 &
pids+=("$!")
rc=0
for i in 0 1 2; do
  name=(dashboard operator delivery)
  wait "${pids[$i]}" || { cat "$logs/${name[$i]}.log" >&2; echo "FAIL: the ${name[$i]} image did not build" >&2; rc=1; }
done
[ "$rc" = 0 ] || exit 1
docker save -o "$archive" "$op" "$dl" "$dash"
echo "saved $op $dl $dash to $archive"
