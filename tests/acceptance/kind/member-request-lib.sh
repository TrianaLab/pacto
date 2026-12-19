#!/usr/bin/env bash
# The person who signs a member request or decision, shared by the scenarios
# that deliver to a member (delivery-member.sh and environment-offerings.sh).
# Source it after lib.sh. joinsign (tests/acceptance/kind/joinsign) plays one
# person against a private Sigstore of its own with no browser login: the
# Sigstore's root is written first, the scenario lists that signer where it
# must verify, and only then does joinsign sign.
#
# The scenario defines:
#   joinsign_run SUBCOMMAND ARGS... — run joinsign SUBCOMMAND with ARGS and
#     the scenario's registry, context and credentials;
#   add_signer WHERE ISSUER ROOT_FILE — list the signer of ISSUER, whose
#     trusted root is ROOT_FILE, on WHERE (hub or member);
# and sets WORK, a scratch directory.

# joinsign_person RUN WHERE SUBCOMMAND ARGS... — joinsign SUBCOMMAND as one
# person with a Sigstore of its own: once it wrote its root, the run's signer
# is listed on WHERE (member, both or none) and only then does it sign. Its
# output is in $WORK/joinsign-RUN.log.
joinsign_person() {
  local run="$1" base="$1" where="$2" cmd="$3" n=1; shift 3
  # Every joinsign has a Sigstore of its own, so a RUN taken before (two holds
  # decided in one pass) gets a fresh name: its old root and ready files would
  # let joinsign sign before its new root is listed, and the record would
  # never verify.
  while [ -e "$WORK/root-$run.json" ]; do n=$((n + 1)); run="$base-$n"; done
  local root="$WORK/root-$run.json" ready="$WORK/ready-$run" log="$WORK/joinsign-$run.log" iss="https://idp-$run.acme.test" pid
  joinsign_run "$cmd" -root "$root" -ready "$ready" -issuer "$iss" "$@" > "$log" 2>&1 &
  pid=$!
  eventually 20 test -s "$root" || { cat "$log" >&2; fail "joinsign $cmd ($run) wrote no trusted root"; }
  case "$where" in
    both) add_signer member "$iss" "$root"; add_signer hub "$iss" "$root" ;;
    member) add_signer member "$iss" "$root" ;;
  esac
  touch "$ready"
  wait "$pid" || { cat "$log" >&2; fail "joinsign $cmd ($run) failed"; }
  sed 's/^/  /' "$log"
}
