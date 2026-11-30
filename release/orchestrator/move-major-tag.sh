#!/usr/bin/env bash
# Move the action's major tag (vN) to a release commit.
#
# `uses: trianalab/pacto@vN` resolves this tag, so it follows the newest release
# of its major. The release job runs this last, after the GitHub Release is
# finalized. It refuses unless the release tag <tag> on the remote names <sha>,
# and moves vN forward only: when vN already names a commit that is not an
# ancestor of <sha> (a recovery of an older release), vN stays where it is. A
# pre-release never moves vN. Shared by release.yml and the dry run
# (PACTO_TAG_REMOTE selects the remote). Held by tests/release/major_tag_test.go.
set -euo pipefail
TAG="${1:?release tag required}"
SRC="${2:?source sha required}"
ORIGIN="${PACTO_TAG_REMOTE:-origin}"

if [[ ! "$TAG" =~ ^v([0-9]+)\.[0-9]+\.[0-9]+$ ]]; then
  echo "${TAG} is not a final release: the major tag is unchanged"
  exit 0
fi
MAJOR="v${BASH_REMATCH[1]}"

if ! git fetch -q "$ORIGIN" "+refs/tags/${TAG}:refs/tags/${TAG}"; then
  echo "::error::release tag ${TAG} is not on ${ORIGIN}; refusing to move ${MAJOR}"
  exit 1
fi
tagged="$(git rev-parse "${TAG}^{commit}")"
if [ "$tagged" != "$SRC" ]; then
  echo "::error::release tag ${TAG} names ${tagged}, not the release commit ${SRC}; refusing to move ${MAJOR}"
  exit 1
fi

current=""
if git ls-remote --exit-code --tags "$ORIGIN" "refs/tags/${MAJOR}" >/dev/null; then
  git fetch -q "$ORIGIN" "+refs/tags/${MAJOR}:refs/tags/${MAJOR}"
  current="$(git rev-parse "${MAJOR}^{commit}")"
  if [ "$current" = "$SRC" ]; then
    echo "${MAJOR} already at ${SRC}: nothing to do"
    exit 0
  fi
  if ! git merge-base --is-ancestor "$current" "$SRC"; then
    echo "::notice::${MAJOR} names ${current}, which ${TAG} does not follow: ${MAJOR} is unchanged"
    exit 0
  fi
fi

# The lease makes a concurrent move fail instead of being overwritten.
git push -q --force-with-lease="refs/tags/${MAJOR}:${current}" "$ORIGIN" "${SRC}:refs/tags/${MAJOR}"
echo "moved ${MAJOR} -> ${SRC} (${TAG})"
