#!/usr/bin/env bash
# Mirror the upstream Helm charts the starter catalog pins by OCI digest.
#
# An upstream that publishes no OCI chart (vcluster serves only an HTTP Helm
# repository) is mirrored here byte for byte: the chart archive is the
# upstream file, checked against the sha256 the committed manifest names,
# and the config and manifest are committed, so the mirrored digest is the
# sha256 of release/mirror/<chart>/manifest.json and the compositions pin it.
#
#   release/mirror/push.sh check           download and check every archive
#   release/mirror/push.sh push <registry> push to <registry>/<chart>, by digest
#
# push writes to a remote registry only with PACTO_ALLOW_PROD=1 (the release
# job); a local one (127.0.0.1 or localhost, plain HTTP: the kind scenarios)
# needs no flag. A digest the registry already holds is left as it is.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
mode="${1:-check}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

for dir in "$here"/*/; do
  chart="$(basename "$dir")"
  manifest="$dir/manifest.json"
  source="$(jq -r '.annotations["org.opencontainers.image.source"]' "$manifest")"
  want="$(jq -r '.layers[0].digest' "$manifest")"
  cfg="$(jq -r '.config.digest' "$manifest")"
  digest="sha256:$(shasum -a 256 "$manifest" | cut -d' ' -f1)"
  [ "sha256:$(shasum -a 256 "$dir/config.json" | cut -d' ' -f1)" = "$cfg" ] || { echo "$chart: config.json is not $cfg" >&2; exit 1; }
  curl -fsSL --retry 3 -o "$tmp/$chart.tgz" "$source"
  got="sha256:$(shasum -a 256 "$tmp/$chart.tgz" | cut -d' ' -f1)"
  [ "$got" = "$want" ] || { echo "$chart: $source is $got, the manifest names $want" >&2; exit 1; }
  case "$mode" in
    check) echo "$chart $digest (archive $want checked)" ;;
    push)
      registry="${2:?push needs a registry}"
      plain=()
      case "$registry" in
        127.0.0.1:*|localhost:*) plain=(--plain-http) ;;
        *) [ "${PACTO_ALLOW_PROD:-}" = 1 ] || { echo "push writes to $registry: set PACTO_ALLOW_PROD=1 (the release job does)" >&2; exit 1; } ;;
      esac
      ref="$registry/$chart"
      if oras manifest fetch ${plain[@]+"${plain[@]}"} --descriptor "$ref@$digest" >/dev/null 2>&1; then
        echo "keep $ref@$digest"; continue
      fi
      oras blob push ${plain[@]+"${plain[@]}"} "$ref" "$dir/config.json" >/dev/null
      oras blob push ${plain[@]+"${plain[@]}"} "$ref" "$tmp/$chart.tgz" >/dev/null
      oras manifest push ${plain[@]+"${plain[@]}"} "$ref:$(jq -r '.annotations["org.opencontainers.image.version"]' "$manifest")" "$manifest"
      ;;
    *) echo "usage: $0 check | push <registry>" >&2; exit 2 ;;
  esac
done
