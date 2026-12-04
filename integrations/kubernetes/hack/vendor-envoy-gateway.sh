#!/usr/bin/env bash
# Pin the upstream Envoy Gateway chart the operator installs under
# platform.gateway.install: resolve <version> to its OCI digest and write
# files/envoy-gateway/VERSION, then vendor its RBAC (hack/vendor-idp-rbac.sh).
#
#   hack/vendor-envoy-gateway.sh <version> [<out dir>]
#
# Only the RBAC is vendored, which the Pacto chart creates; the rest is not:
# its CRDs alone would crowd Helm's 1 MiB release limit, and the chart cannot
# render a Flux object in the release that installs the Flux CRDs. The
# operator applies an OCIRepository pinned to this digest and a HelmRelease
# once Flux is served.
set -euo pipefail

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	echo "usage: $0 <version> [<out dir>]" >&2
	exit 2
fi
version=$1
out=${2:-"$(cd "$(dirname "$0")/.." && pwd)/charts/pacto-operator/files/envoy-gateway"}
chart=oci://docker.io/envoyproxy/gateway-helm

digest=$(crane digest "${chart#oci://}:$version")
mkdir -p "$out"
printf 'version: %s\nchart: %s\ndigest: %s\n' "$version" "$chart" "$digest" >"$out/VERSION"
echo "pinned Envoy Gateway $version ($digest) in $out"
"$(dirname "$0")/vendor-idp-rbac.sh" envoy-gateway "$out"
