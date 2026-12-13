#!/usr/bin/env bash
# shellcheck disable=SC2329 # poll helpers are invoked by name, which shellcheck cannot see
# Kind acceptance for the starter catalog on a fresh install (#452 Lane I):
# one helm install with a registry imports the starter catalog's canonical
# offerings through the one block path, a platform offering of the same name
# is kept, and an upgrade only proposes the newer catalog.
#
# The catalog is built from catalog/starter with cmd/gencatalogpack and pushed
# to <registry>/upstream signed with an upstream test key, as Pacto's release
# publishes it; the chart points starterCatalog.ref at it and trusts that key
# (starterCatalog.trustKey), as an installation reading a mirror does. Before
# the install the platform already publishes its own postgresql offering.
#
# Legs, in order:
#   fresh    the operator's Job (pacto block starter, signed with the
#            installation key) copies the catalog into <registry>/demo, keeps
#            the platform's postgresql, records "Pacto imported the starter
#            catalog 9.9.0" in <registry>/demo/pacto-starter-catalog, and
#            pacto fleet offerings lists the copies with the publisher
#            "Pacto starter catalog"
#   rerun    the Job run again changes nothing
#   upgrade  a newer catalog is a pending draft by Pacto that waits for a
#            person; nothing is copied and no import is recorded
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-starter-catalog}"
NS=pacto-system
REG_HOST="pacto-registry.${NS}.svc.cluster.local:5000"
LOCAL_REG_PORT=5695
LREG="127.0.0.1:${LOCAL_REG_PORT}"
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=tests/acceptance/kind/lib.sh
source "$HERE/lib.sh"
# shellcheck source=tests/acceptance/kind/delivery-lib.sh
source "$HERE/delivery-lib.sh"
# shellcheck source=tests/acceptance/kind/idp-catalog-lib.sh
source "$HERE/idp-catalog-lib.sh"

dump_starter() {
  echo "--- starter catalog jobs ---"
  kubectl -n "$NS" get jobs,pods -l app.kubernetes.io/component=starter-catalog -o wide || true
  kubectl -n "$NS" logs -l app.kubernetes.io/component=starter-catalog --tail=200 || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { dump_diag "$NS"; dump_starter; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

for t in oras jq helm curl openssl go; do command -v "$t" >/dev/null 2>&1 || fail "$t is required"; done

VER="$(release_version kubernetes)"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
OP_IMG="${OP_REPO}:${VER}"
DL_REPO="localhost:5001/pacto-delivery"
DL_IMG="${DL_REPO}:${VER}"
DASH_IMG="localhost:5001/pacto-dashboard:$(release_version core)"
WORK="$(mktemp -d)"
KEYS="$WORK/keys"
mkdir -p "$KEYS" "$WORK/own"
REGISTRY="$REG_HOST/demo"

section "create the cluster and build the images and pacto"
cluster_start_bg
load_built_images "$OP_IMG" "$DL_IMG" "$DASH_IMG" || build_images
PACTO="$(build_pacto)"
OP_CHART="$(package_chart "$PACTO_CHART")"
ensure_cluster
infra "load the images into the cluster" load_images "$OP_IMG" "$DASH_IMG"
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null

section "an upstream publishes the starter catalog 9.9.0, signed with its key"
install_registry
REG_PF_PID="$(pf "$LOCAL_REG_PORT" svc/pacto-registry 5000)"
ed25519_key "$KEYS" upstream
PACK="$(idp_catalog_push "$REG_HOST/upstream" 9.9.0 "$KEYS/upstream.key")"
pass "the catalog is at $PACK"

section "the platform already publishes its own postgresql offering"
cat > "$WORK/own/pacto.yaml" <<'YAML'
pactoVersion: "2.6"
service:
  name: postgresql
  version: 0.9.0
  offering: postgresql
  summary: The platform team's own PostgreSQL
  owner:
    team: team-platform
workload: service
state:
  type: stateful
  persistence:
    scope: shared
    durability: persistent
  dataCriticality: high
YAML
OWN="$(push_bundle "$PACTO" "$LOCAL_REG_PORT" "$WORK/own" postgresql:0.9.0 "$REG_HOST")"
[ -n "$OWN" ] || fail "the platform's postgresql was not published"
pass "$REGISTRY/postgresql:0.9.0 is $OWN"

section "fresh: one helm install imports the starter catalog"
helm upgrade --install pacto-operator "$OP_CHART" -n "$NS" \
  --set global.imageRegistry= --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never \
  --set dashboard.enabled=false --set registry="$REGISTRY" --set "insecureRegistries[0]=$REG_HOST" \
  --set starterCatalog.ref="$PACK" --set-file starterCatalog.trustKey="$KEYS/upstream.pub" \
  --wait --timeout 300s >/dev/null || fail "the pacto-operator chart did not roll out"

# job_done — the newest starter catalog Job succeeded.
job_done() {
  kubectl -n "$NS" get jobs -l app.kubernetes.io/component=starter-catalog -o json |
    jq -e '[.items[] | select(.status.succeeded == 1)] | length > 0' >/dev/null
}
eventually 180 job_done || fail "the starter catalog Job never succeeded"
JOB="$(kubectl -n "$NS" get jobs -l app.kubernetes.io/component=starter-catalog -o jsonpath='{.items[0].metadata.name}')"
pass "the Job $JOB imported the catalog"

[ "$(repo_tags demo/postgresql)" = '["0.9.0"]' ] || fail "the platform's postgresql gained tags: $(repo_tags demo/postgresql)"
[ "$(digest_at demo/postgresql 0.9.0)" = "$OWN" ] || fail "the platform's postgresql was overwritten"
pass "the platform's own postgresql is kept: same tags, same digest"
for o in bucket queue cache certificate; do
  [ "$(repo_tags "demo/$o")" != '[]' ] || fail "the starter offering $o was not copied into $REGISTRY"
done
pass "the canonical offerings are copied into $REGISTRY"

ann="$(oras manifest fetch --plain-http "$LREG/demo/pacto-starter-catalog:9.9.0" | jq -c '.annotations')"
jq -e '.["io.pacto.action"] == "imported" and .["io.pacto.actor"] == "Pacto" and .["io.pacto.object"] == "the starter catalog 9.9.0"' <<<"$ann" >/dev/null \
  || fail "the import is not recorded as Pacto imported the starter catalog 9.9.0: $ann"
pass "the Audit log reads: Pacto imported the starter catalog 9.9.0"

starter_offerings() { reg "$PACTO" fleet offerings --discover "$REGISTRY" --local "" --output-format json 2>/dev/null; }
listed() {
  starter_offerings | jq -e '
    ([.offerings[] | select(.label == "bucket") | .publishers[]?] | index("Pacto starter catalog")) and
    ([.offerings[] | select(.label == "postgresql") | .publishers[]?] | index("Pacto starter catalog") | not)' >/dev/null
}
eventually 60 listed || fail "pacto fleet offerings does not list the copies with the starter publisher: $(starter_offerings | jq -c '[.offerings[] | {label, publishers}]')"
pass "pacto fleet offerings lists bucket with the publisher Pacto starter catalog, and postgresql as the platform's"

section "rerun: the Job run again changes nothing"
kubectl -n "$NS" delete job "$JOB" --wait >/dev/null
kubectl -n "$NS" rollout restart deploy/pacto-operator >/dev/null
kubectl -n "$NS" rollout status deploy/pacto-operator --timeout=180s >/dev/null
eventually 180 job_done || fail "the starter catalog Job did not run again"
kubectl -n "$NS" logs "job/$JOB" | grep -q "was imported already" || fail "the rerun did more than nothing: $(kubectl -n "$NS" logs "job/$JOB")"
[ "$(repo_tags demo/pacto-starter-catalog)" = '["9.9.0"]' ] || fail "the rerun recorded another import: $(repo_tags demo/pacto-starter-catalog)"
pass "the rerun reads the import and writes nothing"

section "upgrade: a newer catalog waits for a person"
NEXT="$(idp_catalog_push "$REG_HOST/upstream" 9.10.0 "$KEYS/upstream.key")"
helm upgrade pacto-operator "$OP_CHART" -n "$NS" --reuse-values --set starterCatalog.ref="$NEXT" \
  --wait --timeout 300s >/dev/null || fail "the upgrade did not roll out"
next_done() {
  kubectl -n "$NS" get jobs -l app.kubernetes.io/component=starter-catalog -o json |
    jq -e --arg j "$JOB" '[.items[] | select(.metadata.name != $j and .status.succeeded == 1)] | length > 0' >/dev/null
}
eventually 180 next_done || fail "the upgrade's starter catalog Job never succeeded"
drafts="$(reg "$PACTO" block drafts --registry "$REGISTRY" -o json)"
jq -e '[.drafts[] | select(.author == "Pacto" and .kind == "offering" and (.change.Start.Catalog.Repo | endswith("starter-catalog")))] | length == 1' <<<"$drafts" >/dev/null \
  || fail "the newer catalog is not one pending draft by Pacto: $drafts"
[ "$(repo_tags demo/pacto-starter-catalog)" = '["9.9.0"]' ] || fail "the upgrade recorded an import by itself: $(repo_tags demo/pacto-starter-catalog)"
pass "the starter catalog 9.10.0 waits as a pending draft a person publishes; nothing was applied"

kill "$REG_PF_PID" 2>/dev/null || true
echo
echo "STARTER-CATALOG E2E PASS"
