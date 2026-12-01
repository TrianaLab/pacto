#!/usr/bin/env bash
# Installs the pacto CLI for the trianalab/pacto action and puts it on PATH.
#
# The version is the core release this commit of the action belongs to
# (release/units/pacto-core/package.json next to action.yml), or
# PACTO_VERSION_INPUT. The binary must match the sha256 checksums.txt lists,
# and checksums.txt must carry the SLSA provenance release.yml attests, which
# `gh attestation verify` checks. PACTO_ARTIFACT_DIR (the pacto-artifact
# input) runs a binary from the same workflow run instead and skips both
# checks with a warning. PACTO_RELEASES_URL replaces the download base for
# tests only.
set -euo pipefail

fail() { echo "::error::$*"; exit 1; }

dir="${RUNNER_TEMP:?RUNNER_TEMP is not set}/pacto-bin"
mkdir -p "$dir"

if [ -n "${PACTO_ARTIFACT_DIR:-}" ]; then
  echo "::warning::pacto-artifact is set: running the pacto binary from this run's artifact with no checksum or provenance check"
  [ -f "$PACTO_ARTIFACT_DIR/pacto" ] || fail "the pacto-artifact artifact holds no file named pacto"
  cp "$PACTO_ARTIFACT_DIR/pacto" "$dir/pacto"
else
  version="${PACTO_VERSION_INPUT:-}"
  if [ "$version" = latest ]; then
    fail "pacto-version: latest is refused, since an unpinned CLI can change under a pinned action; set a release such as 4.6.1, or leave it empty for the release of this action"
  fi
  if [ -z "$version" ]; then
    version="$(jq -r '.version' "${GITHUB_ACTION_PATH:?GITHUB_ACTION_PATH is not set}/release/units/pacto-core/package.json")"
  fi
  version="${version#v}"
  [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fail "pacto-version $version is not a release version such as 4.6.1"

  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "the trianalab/pacto action runs on Linux and macOS runners, not $(uname -s)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) fail "pacto has no build for $(uname -m)" ;;
  esac
  asset="pacto_${os}_${arch}"
  base="${PACTO_RELEASES_URL:-https://github.com/TrianaLab/pacto/releases/download}/v${version}"

  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT
  cd "$work"
  curl -fsSL --retry 3 -o checksums.txt "$base/checksums.txt" || fail "pacto $version: cannot download checksums.txt"
  curl -fsSL --retry 3 -o "$asset" "$base/$asset" || fail "pacto $version: cannot download $asset"

  sum="$(awk -v f="$asset" '$2 == f { print $1 }' checksums.txt)"
  [ -n "$sum" ] || fail "pacto $version lists no checksum for $asset"
  if command -v sha256sum >/dev/null; then
    got="$(sha256sum "$asset" | cut -d' ' -f1)"
  else
    got="$(shasum -a 256 "$asset" | cut -d' ' -f1)"
  fi
  [ "$got" = "$sum" ] || fail "pacto $version: $asset has sha256 $got, checksums.txt lists $sum"

  gh attestation verify checksums.txt --repo TrianaLab/pacto \
    --signer-workflow TrianaLab/pacto/.github/workflows/release.yml >/dev/null \
    || fail "pacto $version: checksums.txt carries no provenance attestation from TrianaLab/pacto release.yml"

  cp "$asset" "$dir/pacto"
fi

chmod +x "$dir/pacto"
echo "$dir" >> "${GITHUB_PATH:?GITHUB_PATH is not set}"
installed="$("$dir/pacto" version 2>/dev/null | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.-]*' | head -n1 || true)"
echo "version=${installed:-unknown}" >> "${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"
echo "pacto ${installed:-unknown} installed"
