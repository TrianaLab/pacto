#!/usr/bin/env bash
# Tears a live-cloud run down through the oracle recipe's own Tear down:
# the commands a person runs, read from the signed recipe the plan names
# (pacto block get <ref> --setup oracle). With no oci-login in the state
# folder the run signed in to nothing, so it created nothing.
#
#   live-cloud-teardown.sh STATE_DIR     (REGION, COMPARTMENT and LIVE_PLAN set)
set -euo pipefail
state=$1
plan=${LIVE_PLAN:?set LIVE_PLAN to the plan file}
if [ ! -f "$state/oci-login" ]; then
  echo "nothing to tear down: the run never signed in to Oracle ($state/oci-login is missing)"
  exit 0
fi
bin="$RUNNER_TEMP/pacto-teardown"
go build -o "$bin" ./cmd/pacto
ref=$(jq -r '.block + "@" + .digest' "$plan")
"$bin" block get "$ref" --setup oracle |
  awk '/^## Tear down/ {t = 1; next} t && /^```bash/ {f = 1; next} f && /^```/ {exit} f' > "$RUNNER_TEMP/teardown.sh"
[ -s "$RUNNER_TEMP/teardown.sh" ] || { echo "the recipe $ref has no Tear down section" >&2; exit 1; }
bash -euo pipefail "$RUNNER_TEMP/teardown.sh"
