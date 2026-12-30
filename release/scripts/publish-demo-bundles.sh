#!/usr/bin/env bash
# publish-demo-bundles.sh — pack + push every demo OCI contract bundle
# (examples/demo/bundles) to a registry as the monorepo-owned v2 artifacts, so
# live `pacto validate` / `pacto lock` on the dependency-bearing bundles resolve
# to the v2 coordinate instead of an unowned/stale one.
#
# STAGING-ONLY BY DEFAULT. The target is $PACTO_DEMO_REGISTRY (default
# localhost:5001/pacto-demo, a disposable local registry). A production-looking
# target (ghcr.io / the trianalab namespace) is REFUSED unless PACTO_ALLOW_PROD=1
# — only the canonical release.yml `demo-bundles` publisher (the maintainer step)
# sets that. This script never publishes to production on its own.
#
# Pushing uses ./publishbundles (a validation-free pusher in the SAME OCI bundle
# format), NOT `pacto publish --ref`: the demo set is curated to showcase compliance
# states and deliberately includes contracts a strict `pacto publish --ref` rejects
# (policy violations, a gRPC .proto interface). Resolution is unaffected — the
# pushed artifacts are byte-identical to what `pacto publish --ref` would produce.
#
# What it does (staging mode):
#   1. Copy the bundles to a scratch tree, repoint their refs to the target
#      coordinate, drop committed locks, and push every bundle (auto-tagged by
#      each contract's version).
#   2. PROVE live resolution: `pacto lock` + `pacto validate` each dep-bearing
#      bundle and confirm every resolved pin is a digest we just pushed (never a
#      stale foreign artifact). A pre-push negative control shows the same lock
#      FAILS before the v2 artifacts exist.
#   3. Write the proof to release/proofs/demo-artifacts.txt.
#
# In production mode (PACTO_ALLOW_PROD=1) it only performs step 1 against the
# production coordinate; the live proof is a dev/PR concern.
#
# --check is the PR-time half of this script: it runs step 1's byte-exact
# immutability gate against the OWNED production coordinate, READ-ONLY, and stops
# before the push. It is the only way to learn on a pull request that a demo
# fixture edit has made a published immutable tag unpublishable — a fact that
# otherwise surfaces mid-release, after irreversible units have shipped.
# Exit: 0 clean, 1 conflict, 75 (EX_TEMPFAIL) the registry could not be read, so
# the gate proved nothing and the caller should warn rather than block.
#
# Usage:
#   release/scripts/publish-demo-bundles.sh            # staging + proof
#   release/scripts/publish-demo-bundles.sh --push     # same (explicit)
#   release/scripts/publish-demo-bundles.sh --check    # read-only gate, no push
#   PACTO_DEMO_REGISTRY=127.0.0.1:5002/pacto-demo release/scripts/publish-demo-bundles.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
PACTO_BIN="${PACTO_BIN:-/tmp/pacto}"
COORD="${PACTO_DEMO_REGISTRY:-localhost:5001/pacto-demo}"
BUNDLES="$ROOT/examples/demo/bundles"
OWNED="ghcr.io/trianalab/pacto"   # committed refs' coordinate (== demo-bundles unit coordinate)
PROOF="$ROOT/release/proofs/demo-artifacts.txt"

# rewrite_refs points every committed oci:// reference under $1 at the target
# coordinate $2. The demo's bundles are committed with the owned ghcr.io
# coordinate (a test asserts it, in two always-on jobs), so this is the single
# seam through which the demo is published anywhere else — a local registry for
# the Compose stack, a fork's namespace, or a staging run.
rewrite_refs() {
  local dir="$1" target="$2"
  [ "$target" = "$OWNED" ] && return 0
  find "$dir" -name pacto.yaml -exec sed -i.bak "s#$OWNED#$target#g" {} +
  find "$dir" -name '*.bak' -delete
}
EX_TEMPFAIL=75

CHECK=0
case "${1:-}" in
  --check) CHECK=1 ;;
  --push|"") ;;
  *) echo "usage: $(basename "$0") [--push|--check]" >&2; exit 2 ;;
esac
if [ "$CHECK" = "1" ]; then
  # The coordinate whose immutability is actually at stake is the owned one, and
  # checking it needs no permission to write it.
  COORD="${PACTO_DEMO_REGISTRY:-$OWNED}"
fi

# ---- production guard (refuse a production-looking target unless PACTO_ALLOW_PROD) ----
host_path="${COORD#*/}"
if { printf '%s' "$COORD" | grep -qi 'ghcr\.io'; } || { printf '%s' "$host_path" | grep -qi 'trianalab'; }; then
  # --check is exempt: it is a read, and requiring the production opt-in to READ
  # would mean the gate could only ever run in the job that also publishes.
  if [ "${PACTO_ALLOW_PROD:-}" != "1" ] && [ "$CHECK" = "0" ]; then
    echo "REFUSED: production-looking target '$COORD' — point PACTO_DEMO_REGISTRY at a disposable local registry (or set PACTO_ALLOW_PROD=1 in the canonical publisher)" >&2
    exit 1
  fi
  PROD=1
else
  PROD=0
fi

# The pacto binary is only used by the staging proof (offline-lock regen + live
# resolution checks). Production mode pushes via `go run ./publishbundles` and
# never touches it, so only require it in staging.
# --check never resolves anything either: it reads digests and stops.
if [ "$PROD" = "0" ] && [ "$CHECK" = "0" ]; then
  command -v "$PACTO_BIN" >/dev/null 2>&1 || { echo "pacto binary not found at $PACTO_BIN (build: go build -o /tmp/pacto ./cmd/pacto)" >&2; exit 1; }
fi

export PACTO_NO_UPDATE_CHECK=1
# Hermetic cache so resolution can never fall back to a previously-cached ghcr pull.
export XDG_CACHE_HOME; XDG_CACHE_HOME="$(mktemp -d)"
WORK="$(mktemp -d)"
cleanup() { rm -rf "$WORK" "$XDG_CACHE_HOME"; }
trap cleanup EXIT

# ---- step 1: copy + repoint + push (no validation gate) ----
cp -R "$BUNDLES" "$WORK/bundles"
rewrite_refs "$WORK/bundles" "$COORD"
# A bundle that commits a pacto.lock pins a reference the fleet resolves only
# through that lock (catalog-service 1.3.0 -> postgresql 16.1.0). It is held out
# of the first push and the immutability gate, then locked with `pacto lock`
# against the live coordinate once its providers are pushed, and pushed with that
# lock (step 1b). Every other committed lock is dropped and regenerated fresh.
HELD="$WORK/held"
while IFS= read -r d; do
  rel="${d#"$WORK"/bundles/}"
  mkdir -p "$HELD/$(dirname "$rel")"
  mv "$d" "$HELD/$rel"
done < <(find "$WORK/bundles" -name pacto.lock -exec dirname {} \; | sort)
find "$WORK" -name pacto.lock -delete   # regenerated fresh against the live coordinate
# Reproducibility is a property of the packer now: pkg/oci/bundle.go canonicalizes
# every tar header, so a bundle's OCI digest depends only on content — no `touch -t`
# mtime normalization needed here or in real `pacto publish --ref`.

# ---- item 7: byte-EXACT immutability gate. Compute each bundle's deterministic OCI
# digest locally (publishbundles --print-digests -> the same digest Push produces)
# and compare to the remote:
#   absent            -> will publish
#   identical digest  -> no-op (a deterministic re-push yields the same digest).
#                        Either digest counts: the typed one a push writes now, or
#                        the legacy (untyped) one a Pacto before 4.7 wrote for the
#                        same content, so a published tag never moves.
#   different digest   -> CONFLICT: fail BEFORE pushing anything (no mutation). Bump
#                         the contract version, or set PACTO_DEMO_MIGRATE=1 for the
#                         deliberate one-time migration (records an audit inventory).
# This is byte-exact, not a semantic `pacto diff`: a change to any auxiliary,
# interface or unreferenced file moves the digest and is caught.
MIGRATE="${PACTO_DEMO_MIGRATE:-0}"
if [ "$CHECK" = "1" ]; then
  MIGRATE=0   # a read-only check must never be waved through by the migration escape hatch
fi
if command -v crane >/dev/null 2>&1; then
  CONFLICTS=() ; MIGRATED=() ; READABLE=0 ; UNREADABLE=()
  # rdig <ref>: prints the remote digest, prints nothing when the tag is genuinely
  # ABSENT, and exits non-zero when the registry could not be read at all. The old
  # `|| true` conflated the last two, so an outage, an expired token or a rate
  # limit read as "nothing published yet" and the byte-exact gate waved every
  # bundle straight through to an overwrite.
  rdig() {
    local out
    if out="$(crane digest "$1" 2>&1)" || out="$(crane digest --insecure "$1" 2>&1)"; then
      # only the digest: a read that succeeded after a retry also carries crane's retry line (a 503 it rode out),
      # which once read as a changed digest and refused an unchanged bundle
      printf '%s' "$out" | grep -oE 'sha256:[0-9a-f]{64}' | tail -n1; return 0
    fi
    case "$out" in
      *MANIFEST_UNKNOWN*|*NAME_UNKNOWN*|*[Nn]ot" "found*|*404*) return 0 ;;   # absent
    esac
    printf '%s' "$out" >&2
    return 1
  }
  while read -r tag local_d legacy_d; do
    [ -n "$tag" ] && [ -n "$local_d" ] || continue
    if ! remote_d="$(rdig "$COORD/$tag")"; then
      UNREADABLE+=("$COORD/$tag")
      continue
    fi
    [ -z "$remote_d" ] && continue                     # absent -> will publish
    READABLE=$((READABLE+1))
    if [ "$remote_d" = "$local_d" ] || [ "$remote_d" = "$legacy_d" ]; then
      continue                                          # identical digest -> no-op
    fi
    if [ "$MIGRATE" = "1" ]; then
      MIGRATED+=("$COORD/$tag: $remote_d -> $local_d")
    else
      CONFLICTS+=("$COORD/$tag: remote $remote_d != local $local_d")
    fi
  done < <(cd "$ROOT/examples/demo" && go run ./publishbundles --print-digests "$WORK/bundles" "$COORD")
  if [ "${#CONFLICTS[@]}" -gt 0 ]; then
    echo "REFUSED: demo bundle content changed under an existing immutable tag (bump the contract version or set PACTO_DEMO_MIGRATE=1 for the one-time migration):" >&2
    printf '    %s\n' "${CONFLICTS[@]}" >&2
    exit 1
  fi
  if [ "${#UNREADABLE[@]}" -gt 0 ]; then
    # Not "no conflict": no answer. Pushing on no answer is the overwrite this
    # gate exists to prevent, so the push path fails hard and --check reports
    # EX_TEMPFAIL so its caller can warn instead of blocking on someone else's outage.
    echo "could not read ${#UNREADABLE[@]} tag(s) from $COORD — the immutability gate proved nothing:" >&2
    printf '    %s\n' "${UNREADABLE[@]}" >&2
    [ "$CHECK" = "1" ] && exit "$EX_TEMPFAIL"
    exit 1
  fi
  if [ "$CHECK" = "1" ] && [ "$READABLE" = "0" ]; then
    # Every tag came back absent. Either this is a fresh coordinate or the check is
    # pointed somewhere it cannot see the published set — in both cases it compared
    # nothing, and a gate that compares nothing must not report success.
    echo "no published demo tag was found at $COORD — nothing was compared, so this check is not evidence of immutability" >&2
    exit "$EX_TEMPFAIL"
  fi
  [ "${#MIGRATED[@]}" -gt 0 ] && { echo "==> MIGRATION: replacing ${#MIGRATED[@]} tag(s) (audit inventory old->new):"; printf '    %s\n' "${MIGRATED[@]}"; }
  if [ "$CHECK" = "1" ]; then
    echo "==> immutability OK: $READABLE published demo tag(s) at $COORD are byte-identical to this tree; the rest are new"
    exit 0
  fi
elif [ "$CHECK" = "1" ]; then
  echo "REFUSED: crane is required for the byte-exact immutability check. Install it: go install github.com/google/go-containerregistry/cmd/crane@latest" >&2
  exit 1
elif [ "$PROD" = "1" ]; then
  # Never publish to a production coordinate without the byte-exact immutability gate:
  # a missing crane would otherwise let changed content overwrite an immutable tag.
  echo "REFUSED: crane is required for the byte-exact immutability gate when publishing to a production target. Install it: go install github.com/google/go-containerregistry/cmd/crane@latest" >&2
  exit 1
else
  echo "warning: crane not found — skipping the byte-exact immutability gate (non-production target)" >&2
fi

echo "==> push demo bundles to $COORD"
PUSHED="$WORK/pushed.txt"   # lines: "<svc>:<version> <digest>[ unchanged]"
( cd "$ROOT/examples/demo" && go run ./publishbundles "$WORK/bundles" "$COORD" ) | tee "$PUSHED" | sed 's/^/    /'

# ---- step 1b: lock and push the held bundles ----
# Their lock records the Pacto version that wrote it, so a later run would never
# reproduce the published bytes: a held bundle already at its tag is left as it
# is, never overwritten and never compared. The production publisher has no
# pacto binary, so it locks through `go run`.
pacto_lock() {
  if [ -x "$PACTO_BIN" ]; then "$PACTO_BIN" lock "$1"; else ( cd "$ROOT" && go run ./cmd/pacto lock "$1" ); fi
}
if [ -d "$HELD" ]; then
  while IFS= read -r dir; do
    tag="$(cd "$ROOT/examples/demo" && go run ./publishbundles --print-digests "$dir" "$COORD" | awk '{print $1}')"
    if command -v crane >/dev/null 2>&1; then
      remote_d="$(rdig "$COORD/$tag")" || { echo "could not read $COORD/$tag" >&2; exit 1; }
      if [ -n "$remote_d" ]; then
        echo "    $tag already published with its lock; left as it is"
        echo "$tag $remote_d unchanged" >> "$PUSHED"   # the proof below resolves it too
        continue
      fi
    fi
    pacto_lock "$dir" >/dev/null
    ( cd "$ROOT/examples/demo" && go run ./publishbundles "$dir" "$COORD" ) | tee -a "$PUSHED" | sed 's/^/    /'
  done < <(find "$HELD" -name pacto.yaml -exec dirname {} \; | sort)
  cp -R "$HELD/." "$WORK/bundles/"   # the proof below covers them too
fi

if [ "$PROD" = "1" ]; then
  echo "==> production publish complete ($COORD)"; exit 0
fi

# ---- step 2: prove live resolution against the pushed v2 artifacts ----
dep_bearing() { grep -qE '^[[:space:]]*ref:[[:space:]]*oci://' "$1/pacto.yaml"; }

# negative control: the same lock FAILS when pointed at the SAME (reachable)
# registry host but an empty namespace with no v2 artifacts — proving resolution
# genuinely depends on the artifacts we pushed, not on the ref string alone.
NEG="$(mktemp -d)"; cp -r "$BUNDLES/auth-service" "$NEG/auth-service"
rewrite_refs "$NEG" "${COORD%%/*}/pacto-demo-absent"
# Negative control: this lock must FAIL against the absent namespace, and the
# run is worthless if it silently starts succeeding. Capturing with `|| true`
# and only printing the output into the proof file made this unfalsifiable.
if NEG_OUT="$("$PACTO_BIN" lock "$NEG/auth-service" 2>&1)"; then
  rm -rf "$NEG"
  printf '%s\n' "$NEG_OUT"
  echo "FAIL: the negative control locked cleanly against an absent namespace; it is no longer a control" >&2
  exit 1
fi
rm -rf "$NEG"
echo "  negative control failed as expected"

TOTAL_REFS=0 MATCHED=0 ; PROVEN=() ; RESOLVE_FAIL=() ; CONFLICTED=()
while IFS= read -r dir; do
  dep_bearing "$dir" || continue
  rel="${dir#"$WORK"/bundles/}"
  ok=1
  if ! lout="$("$PACTO_BIN" lock "$dir" 2>&1)"; then
    # LOCK_CONFLICT is a fact about the closure, not about resolution: every ref
    # resolved, but two edges picked different versions of one provider
    # (ticketing-service 1.2.0 reaches postgresql 17.0.0 itself and 16.1.0 through
    # inventory-service). Those bundles are published and immutable, so the lock
    # can never be written. Resolution is still proven: the graph must resolve
    # every edge with no error. A conflict that hides an unresolved ref fails here.
    if ! printf '%s' "$lout" | grep -q 'LOCK_CONFLICT' ||
       ! gout="$("$PACTO_BIN" graph --with-references --output-format json "$dir" 2>&1)" ||
       printf '%s' "$gout" | grep -q '"error"'; then
      RESOLVE_FAIL+=("lock: $rel"); continue
    fi
    CONFLICTED+=("$rel: ${lout##*LOCK_CONFLICT: }")
    ok=0
  else
    # every pinned digest in the generated lock must be one we just pushed.
    while IFS= read -r d; do
      TOTAL_REFS=$((TOTAL_REFS+1))
      if grep -qF " $d" "$PUSHED"; then MATCHED=$((MATCHED+1)); else ok=0; fi
    done < <(grep -oE 'sha256:[a-f0-9]+' "$dir/pacto.lock")
  fi
  # validate must not report a ref-RESOLUTION failure (policy/interface content
  # errors are unrelated pre-existing demo-fixture concerns and are ignored here).
  vout="$("$PACTO_BIN" validate "$dir" 2>&1 || true)"
  if printf '%s' "$vout" | grep -qE 'POLICY_REF_UNRESOLVED|POLICY_REF_CYCLE|ARTIFACT_NOT_FOUND|not found in bundle registry|could not resolve'; then
    RESOLVE_FAIL+=("validate-resolve: $rel")
  fi
  [ "$ok" = "1" ] && PROVEN+=("$rel")
done < <(find "$WORK/bundles" -name pacto.yaml -exec dirname {} \; | sort)

# ---- step 3: write the proof ----
mkdir -p "$(dirname "$PROOF")"
{
  echo "# PROOF - demo OCI bundles resolve to the monorepo-owned v2 coordinate"
  echo "#"
  echo "# Defect: 16 dep-bearing local v2 demo bundles declared refs under an UNOWNED"
  echo "# coordinate, so live pacto validate/lock resolved them to stale v1 artifacts."
  echo "# Fix: demo-bundles is now an owned release unit (release/release-manifest.json)"
  echo "# with a single publisher; this script republishes the bundles as v2 and proves"
  echo "# live resolution hits those v2 artifacts. Staging-only; production is refused."
  echo
  echo "owned coordinate (demo-bundles unit): $OWNED"
  echo "staging coordinate (this proof):      $COORD"
  echo "pacto:                                $("$PACTO_BIN" version 2>/dev/null | awk 'NR==1{print $2}')"
  echo
  echo "## negative control (defect is real): lock BEFORE the v2 artifacts exist"
  echo "  target repointed to an empty coordinate -> resolution FAILS:"
  printf '%s\n' "$NEG_OUT" | sed 's/^/    /' | head -4
  echo
  echo "## after staging-republish: every pinned digest is one we pushed as v2"
  echo "  dep-bearing bundles proven: ${#PROVEN[@]}"
  echo "  pinned refs checked:        $TOTAL_REFS   matched-to-pushed-v2: $MATCHED"
  if [ "${#RESOLVE_FAIL[@]}" -eq 0 ]; then
    echo "  ref-resolution failures:    0"
  else
    echo "  ref-resolution FAILURES:    ${#RESOLVE_FAIL[@]}"
    printf '    %s\n' "${RESOLVE_FAIL[@]}"
  fi
  echo "  resolved, closure conflicts (no lock, no pins): ${#CONFLICTED[@]}"
  [ "${#CONFLICTED[@]}" -eq 0 ] || printf '    %s\n' "${CONFLICTED[@]}"
  echo
  echo "  proven bundles:"
  printf '    %s\n' "${PROVEN[@]}" | sort
  echo
  echo "## pushed v2 artifacts (service:version -> content digest)"
  sort "$PUSHED" | sed 's/^/    /'
} > "$PROOF"

echo "==> wrote $PROOF (proven ${#PROVEN[@]} dep-bearing bundles, $MATCHED/$TOTAL_REFS pins matched)"
if [ "$TOTAL_REFS" -ne "$MATCHED" ] || [ "${#RESOLVE_FAIL[@]}" -ne 0 ]; then
  echo "FAIL: not every pin resolved to a pushed v2 artifact" >&2; exit 1
fi
