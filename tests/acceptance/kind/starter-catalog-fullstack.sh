#!/usr/bin/env bash
# Kind acceptance for the starter catalog's full-stack scenario on the hub's
# own environments (#452 Lane J): staging in team-a and production in
# team-prod, namespaces of the installation's cluster, the environment kind
# every installation has with no environment offering. The same scenario
# runs inside a vcluster environment the environment offering produces in
# environment-offerings.sh, phase fullstack: together they run the whole
# stack in both environment implementations Pacto installs into.
#
# One install as idp-starter.sh makes it (idp_starter_install), the platform
# settings every starter-catalog scenario adds (sc_platform_values) and the
# starter catalog made available (starter_catalog_import). Then
# starter-catalog-fullstack-lib.sh, in this order, each step naming its
# offering, environment kind and step:
#   1. the platform pieces: External Secrets Operator, OpenBao, Velero with
#      its store, the OpenTelemetry Operator, the DNS publisher, beside the
#      chart's Envoy Gateway, cert-manager and the ClusterIssuer e2e-ca;
#   2. orders from http-postgres with the Go skeleton, extended with a cache
#      and a queue, a public route with its certificate, telemetry and a
#      backup schedule; its main.go replaced by tests/acceptance/kind/fullstack,
#      built into an image and published with its retire version;
#   3. the organization's CI signs the offerings and both deploy artifacts;
#   4. staging, then production through the ladder (candidates.upstreamStage):
#      each promote passes its gates, each configuration reads Ready within
#      its budget and orders' pod is Ready;
#   5. in each environment a real HTTPS request through the gateway, with the
#      certificate e2e-ca issued, writes to PostgreSQL, caches in Valkey,
#      publishes to the queue and sends a span: the answer, the row, the
#      message and the collector's accepted spans prove each, and the host
#      resolves;
#   6. a backup of production's namespace is restored through Pacto (a
#      person approves) and an agent's kubectl edit is recorded outside a plan;
#   7. orders 0.2.0 asks for nothing: nothing of orders is left in staging or
#      production but the data deletionPolicy Orphan keeps by design.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-starter-fullstack}"
LOCAL_REG_PORT=5660
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$(dirname "$0")/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$(dirname "$0")/idp-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/agent-lib.sh
source "$(dirname "$0")/agent-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-lib.sh
source "$(dirname "$0")/starter-catalog-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-data-lib.sh
source "$(dirname "$0")/starter-catalog-data-lib.sh"
# shellcheck source=tests/acceptance/kind/starter-catalog-fullstack-lib.sh
source "$(dirname "$0")/starter-catalog-fullstack-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
FS_ENV_KIND=hub
# The hub install already runs CloudNativePG (idp_starter_install).
FS_PLATFORM_ARGS=()
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]" >&2; dump_diag "$NS"; dump_starter; kubectl get "$(sc_kinds)" -A -o wide 2>/dev/null || true; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "SETUP: one helm install with profile platform, the platform settings and the starter catalog"
idp_starter_install
idp_starter_platform
sc_platform_values
starter_catalog_import
sc_xrd_established postgresqls buckets caches queues routes tlscertificates observabilities xbackups

fs_run
timing_end
echo
echo "STARTER CATALOG FULLSTACK (hub) PASS"
