#!/usr/bin/env bash
# Finalize the GitHub Release LAST, after every
# other unit for the transaction has published, so a finalized Release never
# advertises missing assets. Fail-closed immutability: an existing release with
# different asset checksums is a violation (never alter an immutable release); an
# existing release with matching checksums is an idempotent resume.
set -euo pipefail
TAG="${1:?tag required}"
SHA="${2:?sha required}"
OUT="${PACTO_DIST_DIR:-dist}"

if gh release view "$TAG" >/dev/null 2>&1; then
  tmp="$(mktemp -d)"
  if gh release download "$TAG" -p checksums.txt -D "$tmp" 2>/dev/null; then
    if ! diff -q "$tmp/checksums.txt" "${OUT}/checksums.txt" >/dev/null; then
      echo "::error::release ${TAG} already has different asset checksums — refusing to alter an immutable release"
      exit 1
    fi
    echo "release ${TAG} already finalized with matching assets — nothing to do"
  else
    echo "release ${TAG} exists without checksums — uploading assets"
    # --clobber so a resumed finalize overwrites any assets a prior interrupted run
    # already uploaded, instead of failing on the ones that already exist.
    gh release upload "$TAG" "${OUT}"/* --clobber
  fi
else
  # The header reads well on the Marketplace listing; GitHub appends the
  # generated notes below it.
  MAJOR="${TAG%%.*}"
  NOTES="Use it in GitHub Actions: \`uses: trianalab/pacto@${MAJOR}\`. Run \`pacto ci init\` to write the workflow that calls it."
  gh release create "$TAG" --title "$TAG" --target "$SHA" --notes "$NOTES" --generate-notes "${OUT}"/*
fi
echo "finalized release ${TAG}"
