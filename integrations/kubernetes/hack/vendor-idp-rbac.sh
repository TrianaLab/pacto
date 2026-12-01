#!/usr/bin/env bash
# Vendor the RBAC of an upstream chart the operator installs through Flux
# (envoy-gateway, cert-manager, external-dns) into files/<product>/rbac.yaml,
# rendered from the chart pinned in files/<product>/VERSION with the release
# name, namespace and values the operator gives its HelmRelease
# (internal/idpinstalls). hack/vendor-<product>.sh calls it after the pin.
#
#   hack/vendor-idp-rbac.sh <product> [<out dir>]
#
# Kubernetes lets an account create a role only when it holds every right the
# role grants, or may escalate and bind. The upstream roles grant Secrets
# cluster-wide among much else, so the person who installs the Pacto chart
# creates them (templates/idp/upstream-rbac.yaml) and the HelmRelease's
# post-renderer drops every rbac.authorization.k8s.io object, hooks included:
# Flux installs only the workloads. Hook annotations are stripped so the roles
# are plain objects of the Pacto release. The script appends the sha256 of
# rbac.yaml to VERSION so a hand edit shows (TestVendoredUpstreamRBAC).
set -euo pipefail

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	echo "usage: $0 <product> [<out dir>]" >&2
	exit 2
fi
product=$1
out=${2:-"$(cd "$(dirname "$0")/.." && pwd)/charts/pacto-operator/files/$product"}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The release name and namespace are installs.go's suffix and namespace; the
# values are those that change the RBAC (external-dns's sources match the
# chart's pacto-operator.externalDNSValues, its provider is any valid one).
case $product in
envoy-gateway) ns=envoy-gateway-system values='{}' ;;
cert-manager) ns=cert-manager values='{"crds":{"enabled":true}}' ;;
external-dns) ns=external-dns values='{"provider":{"name":"aws"},"sources":["gateway-httproute","crd"],"policy":"sync","registry":"txt","txtOwnerId":"pacto"}' ;;
*)
	echo "unknown product $product" >&2
	exit 2
	;;
esac

field() { awk -v k="$1:" '$1 == k {print $2}' "$out/VERSION"; }
version=$(field version)
chart=$(field chart)
digest=$(field digest)
[ -n "$version" ] && [ -n "$chart" ] && [ -n "$digest" ] || {
	echo "$out/VERSION names no version, chart or digest: run hack/vendor-$product.sh" >&2
	exit 1
}

pulled=$(helm pull "$chart" --version "$version" --destination "$work" 2>&1)
echo "$pulled" | grep -q "^Digest: $digest$" || {
	echo "$chart $version does not have the pinned digest $digest: $pulled" >&2
	exit 1
}
echo "$values" >"$work/values.json"
helm template "$product" "$work"/*.tgz --namespace "$ns" -f "$work/values.json" >"$work/all.yaml"

# Keep the rbac.authorization.k8s.io documents; drop Helm's source comments,
# the hook annotations (and an annotations key they leave empty) and trailing
# spaces, which YAML ignores and `git diff --check` refuses.
awk '
function flush() {
	if (keep) { print "---"; for (i = 1; i <= n; i++) print lines[i] }
	n = 0; keep = 0; held = ""
}
/^---$/ { flush(); next }
/^# Source: / { next }
/^    "?helm\.sh\/hook/ { next }
{
	sub(/[[:space:]]+$/, "")
	if (held != "") { if ($0 ~ /^    /) lines[++n] = held; held = "" }
	if ($0 == "  annotations:") { held = $0; next }
	lines[++n] = $0
	if ($0 ~ /^apiVersion: rbac\.authorization\.k8s\.io\//) keep = 1
}
END { flush() }
' "$work/all.yaml" >"$work/rbac.yaml"
if grep -q '{{' "$work/rbac.yaml"; then
	echo "the render holds a template action; the chart emits it verbatim" >&2
	exit 1
fi

mv "$work/rbac.yaml" "$out/rbac.yaml"
{
	grep -v '  rbac.yaml$' "$out/VERSION"
	(cd "$out" && sha256 rbac.yaml)
} >"$work/VERSION"
mv "$work/VERSION" "$out/VERSION"
echo "vendored the RBAC of $product $version into $out/rbac.yaml"
