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
#
# With PACTO_INSTALL_SCANNERS=1 (the scan input) it also installs each
# scanner tools.txt pins that is not already on PATH, from its GitHub
# release, checked against the sha256 tools.txt lists. PACTO_TOOLS_URL and
# PACTO_TOOLS_FILE replace the download base and the pins for tests only.
set -euo pipefail

fail() { echo "::error::$*"; exit 1; }

# platform sets os and arch to the runner's, as release assets name them.
platform() {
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
}

sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

dir="${RUNNER_TEMP:?RUNNER_TEMP is not set}/pacto-bin"
mkdir -p "$dir"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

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

  platform
  asset="pacto_${os}_${arch}"
  base="${PACTO_RELEASES_URL:-https://github.com/TrianaLab/pacto/releases/download}/v${version}"

  cd "$work"
  curl -fsSL --retry 3 -o checksums.txt "$base/checksums.txt" || fail "pacto $version: cannot download checksums.txt"
  curl -fsSL --retry 3 -o "$asset" "$base/$asset" || fail "pacto $version: cannot download $asset"

  sum="$(awk -v f="$asset" '$2 == f { print $1 }' checksums.txt)"
  [ -n "$sum" ] || fail "pacto $version lists no checksum for $asset"
  got="$(sha256 "$asset")"
  [ "$got" = "$sum" ] || fail "pacto $version: $asset has sha256 $got, checksums.txt lists $sum"

  gh attestation verify checksums.txt --repo TrianaLab/pacto \
    --signer-workflow TrianaLab/pacto/.github/workflows/release.yml --source-ref refs/heads/main >/dev/null \
    || fail "pacto $version: checksums.txt carries no provenance attestation from TrianaLab/pacto release.yml on main"

  cp "$asset" "$dir/pacto"
fi

chmod +x "$dir/pacto"
echo "$dir" >> "${GITHUB_PATH:?GITHUB_PATH is not set}"
installed="$("$dir/pacto" version 2>/dev/null | grep -oE 'v?[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.-]*' | head -n1 || true)"
echo "version=${installed:-unknown}" >> "${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"
echo "pacto ${installed:-unknown} installed"

if [ "${PACTO_INSTALL_SCANNERS:-}" = 1 ]; then
  platform
  pins="${PACTO_TOOLS_FILE:-${GITHUB_ACTION_PATH:?GITHUB_ACTION_PATH is not set}/integrations/github-action/tools.txt}"
  while read -r tool; do
    if command -v "$tool" >/dev/null; then
      echo "$tool is on PATH, not installed"
      continue
    fi
    version="" sum=""
    read -r version sum < <(awk -v t="$tool" -v p="${os}_${arch}" '$1 == t && $3 == p { print $2, $4; exit }' "$pins") || true
    [ -n "${version:-}" ] || fail "tools.txt pins no $tool for ${os}_${arch}"
    [ "$version" != latest ] || fail "tools.txt: $tool latest is refused, since an unpinned scanner can change under a pinned action"
    asset="${tool}_${version}_${os}_${arch}.tar.gz"
    curl -fsSL --retry 3 -o "$work/$asset" "${PACTO_TOOLS_URL:-https://github.com/anchore}/$tool/releases/download/v$version/$asset" \
      || fail "$tool $version: cannot download $asset"
    got="$(sha256 "$work/$asset")"
    [ "$got" = "$sum" ] || fail "$tool $version: $asset has sha256 $got, tools.txt lists $sum"
    mkdir -p "$work/$tool"
    tar -xzf "$work/$asset" -C "$work/$tool" "$tool" || fail "$tool $version: $asset holds no file named $tool"
    install -m 0755 "$work/$tool/$tool" "$dir/$tool"
    echo "$tool $version installed"
  done < <(awk '$1 !~ /^#/ && NF && !seen[$1]++ { print $1 }' "$pins")
fi
