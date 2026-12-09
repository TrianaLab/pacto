#!/usr/bin/env bash
# rename-core-major.sh FROM TO — move the core Go module path from
# github.com/trianalab/pacto/vFROM to /vTO across the tree (release/README.md,
# "A major bump needs the module path renamed first").
#
#   bash release/scripts/rename-core-major.sh 4 5
#
# Idempotent: re-run it after anything merges that adds a /vFROM import. It never
# runs `go mod tidy` (go.work's versioned replace is invisible to tidy in
# integrations/kubernetes) and never hand-edits release state: release-plan.json,
# release-manifest.json, the operator require and go.work's replace come from
# build-release-plan.mjs and apply-release-plan.mjs. The major changeset, the
# MIGRATION.md section and the support-policy rows are written by hand.
set -euo pipefail

from=${1:?usage: rename-core-major.sh FROM TO}
to=${2:?usage: rename-core-major.sh FROM TO}
[[ $from =~ ^[0-9]+$ && $to =~ ^[0-9]+$ && $to -gt $from ]] || { echo "FROM and TO must be majors with TO > FROM" >&2; exit 2; }
cd "$(git rev-parse --show-toplevel)"

old_re="github\\.com/trianalab/pacto/v${from}(?!\\d)"
new="github.com/trianalab/pacto/v${to}"
new_re="github\\.com/trianalab/pacto/v${to}"

# History stays as written; release state is regenerated below; published demo
# bundles are immutable. Checksum files are handled in step 3.
history=(':!CHANGELOG.md' ':!**/CHANGELOG.md' ':!MIGRATION.md' ':!release/release-transaction.json'
  ':!release/release-plan.json' ':!release/release-manifest.json' ':!examples/demo/bundles/**')

# 1. Imports, the root module line, nested go.mod files, go.work and every doc,
#    Makefile, Dockerfile, workflow and package.json coordinate. perl, because
#    BSD sed has no \b and no lookahead; (?!\d) keeps /v40 safe whatever follows.
files=$(git grep -lP "$old_re" -- . "${history[@]}" ':!*.sum' || true)
if [[ -n $files ]]; then
  printf '%s\n' "$files" | tr '\n' '\0' | xargs -0 perl -pi -e "s#${old_re}#${new}#g"
fi
echo "rewrote $(printf '%s' "$files" | grep -c . || true) files"

# 2. A require or versioned replace of the renamed path must carry vTO: the
#    nested modules (an unversioned replace keeps working), go.work and the
#    operator's require. apply-release-plan.mjs asserts the last two below.
git ls-files -z '*go.mod' 'go.work' | xargs -0 perl -pi -e "s#(${new_re}) v(?!${to}\\.)\\d+\\.\\d+\\.\\d+\\S*#\$1 v${to}.0.0#g"

# 3. No checksum for the old path, and none minted for the new one: the Version PR
#    stages it (apply-release-plan.mjs section 8, renamePending).
git ls-files -z '*.sum' | xargs -0 perl -ni -e "print unless m#^github\\.com/trianalab/pacto/v${from} #"

# 4. Release state, only through the repository's scripts.
node release/scripts/build-release-plan.mjs
node release/scripts/apply-release-plan.mjs

# 5. Self-check: nothing outside history still names the old path.
if left=$(git grep -nP "$old_re" -- . "${history[@]}"); then
  echo "rename incomplete:" >&2; echo "$left" >&2; exit 1
fi
echo "core module path is now ${new}"
