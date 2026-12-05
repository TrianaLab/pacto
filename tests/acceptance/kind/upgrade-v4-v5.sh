#!/usr/bin/env bash
# Real cross-major operator upgrade — v4 -> v6 chart + CRD migration
# Unlike reconcile.sh (which upgrades a 0.0.0-prev fixture that
# is just the NEW chart repackaged with an older number — same CRDs, no real
# schema change), this test installs the ACTUAL previous-major operator: the v4.7.0
# chart (byte-faithful fixture, see tests/acceptance/kind/fixtures/pacto-operator-v4/) with
# its v4 CRDs, driven by the real published v4 controller image 4.7.0. It then
# performs the DOCUMENTED CRD migration mechanism and upgrades to the v6 chart built
# from the working tree, proving an existing v4-stored Pacto survives the schema
# change and reconciles under v6.
#
# Flow:
#   1. clean slate -> install the v4 fixture chart (helm auto-installs its v4 CRDs
#      from crds/) with the real v4 image 4.7.0.
#   2. create a representative v4-shaped Pacto CR + its target workload; let the v4
#      operator reconcile; capture status.contractStatus + the CR UID.
#   3. hand the v4 CRDs (installed from crds/, so Helm never recorded them) to the
#      release with the documented label + annotate, since the v6 chart renders
#      every CRD as a template.
#   4. helm upgrade to the v6 chart built from the working tree. Prove the upgrade
#      migrated the CRDs (v4 Passed/Failed printer columns -> v6 Errors/Warnings,
#      the new NodeRuntimeObservation CRD created), and that the SAME CR
#      (unchanged UID) is still stored + readable under the new CRD (no decode /
#      conversion error, i.e. NOT silently dropped) and reconciles to a v6 status
#      that carries a post-v4 field (status.evaluationCoverage).
#   4b. the operator's storage migrator rewrites the stored objects as v1: every
#      pacto-group CRD ends with status.storedVersions ["v1"], the operator logs
#      the "storage migration" line for pactos, a v1alpha1 read returns the
#      deprecation warning and the same CR (unchanged UID) reads as v1.
#   5. clean uninstall, which keeps the CRDs (helm.sh/resource-policy: keep).
# Prints V4-TO-V6-UPGRADE PASS.
set -euo pipefail
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"

ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
CLUSTER="${KIND_CLUSTER:-pacto-mono}"
NS=pacto-upgrade
DEMO_NS=upgrade-demo
FIXTURE="$ROOT/tests/acceptance/kind/fixtures/pacto-operator-v4"
V4_REPO="ghcr.io/trianalab/pacto-operator/pacto-controller"
V4_TAG="4.7.0"
# Pin the historical v4 image by digest so a mutable/republished :4.7.0 tag cannot
# silently change what this cross-major migration test installs. Verified in
# SOURCE.md; the guard below fails closed if the live tag no longer resolves here.
V4_DIGEST="sha256:a2e8e27dd8b080e797436ab376cef3f95467c7f91c9408bacc09aad8ff769e7d"
NEW_REPO="pacto/operator"
NEW_TAG="6.0.0-e2e"
NEW_IMG="${NEW_REPO}:${NEW_TAG}"
CRD_PACTOS=pactos.pacto.trianalab.io
CRD_REVS=pactorevisions.pacto.trianalab.io
CRD_NROS=noderuntimeobservations.pacto.trianalab.io

echo "== build the v6 operator image from the working tree (root Dockerfile) =="
# The dashboard is incidental to this test but must be ENABLED: the real v4.7.0
# operator sets up a cached ClusterRoleBinding watch whose RBAC the chart grants
# only when dashboard.enabled=true, so with it disabled the v4 manager's caches
# never sync and the Pacto reconciler never runs. Enabling it is v4's default,
# fully supported config. The v6 image's baked-in dashboard image is a
# non-pullable placeholder (the dashboard pod is harmless ImagePullBackOff — this
# test asserts the operator + CR, never the dashboard), which keeps the build fast.
# In CI the operator image comes from the shared archive (PACTO_KIND_IMAGES, see
# lib.sh build_operator_images) and is retagged: its baked-in dashboard image is
# not loaded here either, and only the image name below is asserted.
ARCHIVE_OP=""
[ -z "${PACTO_KIND_IMAGES:-}" ] || ARCHIVE_OP="localhost:5001/pacto-operator/pacto-controller:$(release_version kubernetes)"
if [ -n "$ARCHIVE_OP" ] && load_built_images "$ARCHIVE_OP"; then
  docker tag "$ARCHIVE_OP" "$NEW_IMG"
else
  docker build --provenance=false -f "$ROOT/integrations/kubernetes/Dockerfile" \
    --build-arg VERSION="$NEW_TAG" --build-arg DASHBOARD_IMAGE="pacto-dashboard:disabled" \
    -t "$NEW_IMG" "$ROOT"
fi

echo "== package the v4 fixture chart (as 4.7.0) + the v6 chart (as 6.0.0) =="
# The v4.7.0 release was cut from a 0.1.0 source with a package-time version
# override; reproduce that exactly.
V4_CHART="$(package_chart "$FIXTURE" --version 4.7.0 --app-version 4.7.0)"
NEW_CHART="$(package_chart "$PACTO_CHART" --version 6.0.0 --app-version "$NEW_TAG")"

ensure_cluster
# Only the locally built v6 image is loaded. The real v4 image is a published,
# public, multi-arch one and the kind node pulls it directly from ghcr at install
# time (pullPolicy=IfNotPresent) — pulling it host-side first would only add a
# copy of what the node can fetch itself. (load_images could carry it: it narrows
# every export to the node's platform. Nothing here needs that.)
echo "== load the freshly built v6 image into kind =="
load_images "$NEW_IMG"

# Clean slate so helm's first install genuinely installs the v4 CRDs (helm skips
# crds/ that already exist). Also runs on EXIT so a rerun / failure leaves nothing.
# Cluster-scoped resources are deleted by name too, so a leftover from an aborted
# run does not block helm install with an ownership conflict. Pacto CRs carry no
# finalizers, so the namespace + CRD deletes do not hang.
cleanup() {
  helm_teardown "$NS"
  kubectl delete ns "$DEMO_NS" --wait=false >/dev/null 2>&1 || true
  kubectl delete crd "$CRD_PACTOS" "$CRD_REVS" "$CRD_NROS" --ignore-not-found --wait=false >/dev/null 2>&1 || true
  kubectl delete clusterrole,clusterrolebinding pacto-operator-manager pacto-dashboard \
    --ignore-not-found --wait=false >/dev/null 2>&1 || true
}
# On exit: dump diagnostics FIRST if we failed, then tear down — unless
# KEEP_E2E_CLUSTER is set, which leaves the state for inspection (see lib.sh).
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && dump_diag "$NS"; keep_or_teardown "$NS" "$CLUSTER" cleanup; exit $rc' EXIT
cleanup
# Wait for the CRDs to actually be gone before installing.
for _ in $(seq 1 30); do kubectl get crd "$CRD_PACTOS" >/dev/null 2>&1 || break; sleep 2; done

SETS=(--set image.pullPolicy=IfNotPresent --set dashboard.enabled=true)

echo
echo "== STEP 0: pin the v4 image by digest (fail closed if the tag was republished) =="
# Resolve the LIVE index digest of the historical tag; crane if present, else the
# docker fallbacks (same pattern as release/orchestrator/verify-oci.sh).
resolve_index_digest() {
  if command -v crane >/dev/null 2>&1; then crane digest "$1" 2>/dev/null && return; fi
  docker buildx imagetools inspect "$1" --format '{{json .Manifest}}' 2>/dev/null | grep -oE 'sha256:[a-f0-9]{64}' | head -1 && return
  docker manifest inspect -v "$1" 2>/dev/null | grep -oE 'sha256:[a-f0-9]{64}' | head -1
}
LIVE_DIGEST="$(resolve_index_digest "${V4_REPO}:${V4_TAG}")"
[ -n "$LIVE_DIGEST" ] || fail "could not resolve the live digest of ${V4_REPO}:${V4_TAG} (crane/docker registry unreachable)"
[ "$LIVE_DIGEST" = "$V4_DIGEST" ] || fail "v4 image tag drifted: ${V4_REPO}:${V4_TAG} now resolves to $LIVE_DIGEST, expected $V4_DIGEST (see SOURCE.md)"
echo "  v4 image pinned: ${V4_REPO}:${V4_TAG} == $V4_DIGEST"

echo
echo "== STEP 1: install the REAL v4 chart (4.7.0) + its v4 CRDs =="
helm install pacto-operator "$V4_CHART" -n "$NS" --create-namespace \
  --set image.repository="$V4_REPO" --set image.tag="$V4_TAG" "${SETS[@]}" --wait --timeout 180s
wait_ready pacto-operator 120s >/dev/null
kubectl get crd "$CRD_PACTOS" >/dev/null 2>&1 || fail "v4 install did not create the Pacto CRD"
# Prove the installed CRD is the v4 schema (its printer columns are v4-shaped).
V4COLS=$(kubectl get crd "$CRD_PACTOS" -o jsonpath='{.spec.versions[0].additionalPrinterColumns[*].name}')
echo "  installed CRD printer columns (v4): $V4COLS"
echo "$V4COLS" | grep -qw Passed || fail "installed CRD is not the v4 schema (no 'Passed' column): $V4COLS"
RUNNING_IMG=$(kubectl -n "$NS" get deploy pacto-operator -o jsonpath='{.spec.template.spec.containers[0].image}')
echo "  operator image: $RUNNING_IMG"
echo "$RUNNING_IMG" | grep -q ':4.7.0' || fail "operator not running the v4 image 4.7.0: $RUNNING_IMG"

echo
echo "== STEP 2: create a representative v4-shaped Pacto CR + let v4 reconcile =="
# The v4 operator embeds an older engine core, so it may report this contract as
# invalid (e.g. an unknown newer field) and land on NonCompliant — that is fine and
# faithful: the point is the v4 operator RECONCILES the CR and writes a status
# (surfaced, not dropped). The v6 operator resolves it to Compliant after upgrade.
kubectl create namespace "$DEMO_NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n "$DEMO_NS" create deployment orders --image=registry.k8s.io/pause:3.9@sha256:7031c1b283388d2c2e09b57badb803c05ebed362dc88d84b480cc47f72a21097 >/dev/null 2>&1 || true
kubectl -n "$DEMO_NS" rollout status deployment/orders --timeout=90s >/dev/null
kubectl apply -f - >/dev/null <<YAML
apiVersion: pacto.trianalab.io/v1alpha1
kind: Pacto
metadata: {name: orders, namespace: ${DEMO_NS}}
spec:
  checkIntervalSeconds: 30
  contractRef:
    inline: |
      pactoVersion: '2.0'
      service: {name: orders, version: 1.0.0, owner: {team: audit, dri: d, contacts: [{type: email, value: a@e.com, purpose: escalation}]}}
      workload: service
      state: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}
  target: {workloadRef: {name: orders, kind: Deployment}}
YAML
# Any verdict will do here (see above), so this waits for a NON-EMPTY status
# rather than a particular one — wait_pacto_status polls for a specific value.
wait_nonempty_status() {
  local s
  for _ in $(seq 1 60); do
    s="$(pacto_status "$DEMO_NS" orders)"
    [ -n "$s" ] && { echo "$s"; return 0; }
    sleep 3
  done
  return 1
}
V4_STATUS=$(wait_nonempty_status) || { kubectl -n "$DEMO_NS" get pacto orders -o yaml | tail -30; fail "v4 operator never wrote status.contractStatus"; }
V4_UID=$(kubectl -n "$DEMO_NS" get pacto orders -o jsonpath='{.metadata.uid}')
echo "  v4 reconciled: contractStatus=$V4_STATUS uid=$V4_UID"

echo
echo "== STEP 3: hand the v4 CRDs to the Helm release =="
# The v4 chart installed its CRDs from crds/, which Helm never records as part of
# the release. The v6 chart renders them as templates, so without Helm's ownership
# label and annotations helm upgrade stops with "invalid ownership metadata". This
# is the command upgrade.md documents, with no adoption logic in the chart.
CRDS=$(kubectl get crd -o name | grep -E '/[a-z]+\.pacto\.trianalab\.io$')
# shellcheck disable=SC2086  # one argument per CRD name
kubectl label $CRDS app.kubernetes.io/managed-by=Helm --overwrite >/dev/null
# shellcheck disable=SC2086
kubectl annotate $CRDS --overwrite \
  meta.helm.sh/release-name=pacto-operator meta.helm.sh/release-namespace="$NS" >/dev/null
echo "  handed to the release: ${CRDS//$'\n'/ }"

echo
echo "== STEP 4: helm upgrade to the v6 chart (built from the working tree) =="
helm upgrade pacto-operator "$NEW_CHART" -n "$NS" \
  --set global.imageRegistry= --set image.repository="$NEW_REPO" --set image.tag="$NEW_TAG" --set image.pullPolicy=Never \
  --set dashboard.enabled=true --set controller.stabilizationWindow=5s --wait --timeout 180s
wait_ready pacto-operator 120s >/dev/null
# helm upgrade itself migrates the CRDs now: the schema changed and the CRD v4
# never had (NodeRuntimeObservation, which the v6 manager cannot start without)
# exists.
kubectl get crd "$CRD_NROS" >/dev/null || fail "helm upgrade did not create the NodeRuntimeObservation CRD"
NEWCOLS=$(kubectl get crd "$CRD_PACTOS" -o jsonpath='{.spec.versions[0].additionalPrinterColumns[*].name}')
echo "  migrated CRD printer columns (v6): $NEWCOLS"
echo "$NEWCOLS" | grep -qw Errors || fail "helm upgrade did not migrate the CRD to the v6 schema (no 'Errors' column): $NEWCOLS"
# The stored v4 CR must remain readable under the new CRD (no decode/conversion
# error, same UID) — proof it was NOT silently dropped by the schema change.
POST_UID=$(kubectl -n "$DEMO_NS" get pacto orders -o jsonpath='{.metadata.uid}' 2>/dev/null) \
  || fail "existing Pacto CR is no longer readable after the CRD migration"
[ "$POST_UID" = "$V4_UID" ] || fail "CR UID changed across the CRD migration ($V4_UID -> $POST_UID)"
echo "  existing CR still stored + readable under the v6 CRD (uid unchanged)"
UP_IMG=$(kubectl -n "$NS" get deploy pacto-operator -o jsonpath='{.spec.template.spec.containers[0].image}')
echo "  operator rolled to: $UP_IMG"
echo "$UP_IMG" | grep -q "${NEW_REPO}:${NEW_TAG}" || fail "operator did not roll to the v6 image: $UP_IMG"
kubectl -n "$NS" get deploy pacto-operator -o jsonpath='{.spec.template.spec.containers[0].args}' \
  | grep -q 'stabilization-window=5s' || fail "v6 controller args missing --stabilization-window=5s"

echo "== the v6 operator reconciles the pre-existing CR to a v6 status =="
wait_pacto_status "$DEMO_NS" orders Compliant \
  || fail "v6 operator did not reconcile the pre-existing CR to Compliant"
echo "  contractStatus=Compliant (v6)"
FINAL_UID=$(kubectl -n "$DEMO_NS" get pacto orders -o jsonpath='{.metadata.uid}')
[ "$FINAL_UID" = "$V4_UID" ] || fail "CR was recreated across the upgrade ($V4_UID -> $FINAL_UID)"
COV=$(kubectl -n "$DEMO_NS" get pacto orders -o jsonpath='{.status.evaluationCoverage}' 2>/dev/null || true)
[ -n "$COV" ] || fail "post-v4 status field evaluationCoverage missing — CR not re-reconciled under v6"
echo "  same CR (uid=$FINAL_UID) now carries the post-v4 status.evaluationCoverage: $COV"
echo "  migration summary: v4 contractStatus='$V4_STATUS' -> v6 contractStatus='Compliant'"

echo
echo "== STEP 4b: the operator migrates storage to v1 =="
# The v4 CRDs stored objects as v1alpha1; the upgraded CRDs store v1. The
# migrator (leader-elected, all namespaces) rewrites every object and then
# drops v1alpha1 from status.storedVersions. NodeRuntimeObservation did not
# exist under v4, so the upgrade created it fresh with storedVersions ["v1"].
stored_versions() { kubectl get crd "$1" -o jsonpath='{.status.storedVersions}' 2>/dev/null; }
only_v1_stored() { [ "$(stored_versions "$1")" = '["v1"]' ]; }
migration_failed() { # CRD — what was observed, then the operator log tail
  echo "  $1 storedVersions: $(stored_versions "$1")" >&2
  kubectl -n "$NS" logs deploy/pacto-operator --tail=50 >&2 || true
  fail "$2"
}
for crd in "$CRD_PACTOS" "$CRD_REVS" "$CRD_NROS"; do
  eventually 40 only_v1_stored "$crd" \
    || migration_failed "$crd" "$crd still stores a version other than v1 after 120s"
  echo "  $crd storedVersions: $(stored_versions "$crd")"
done
MIGRATED_RE='storage migration: pactos\.pacto\.trianalab\.io rewrote [1-9][0-9]* objects as v1'
grep -qE "$MIGRATED_RE" <<<"$(kubectl -n "$NS" logs deploy/pacto-operator)" \
  || migration_failed "$CRD_PACTOS" "operator log has no line matching '$MIGRATED_RE'"
echo "  operator logged: $(kubectl -n "$NS" logs deploy/pacto-operator | grep -oE "$MIGRATED_RE" | head -1)"
WARNING='pacto.trianalab.io/v1alpha1 is deprecated; use v1 (removed in chart 8.0)'
OLD_READ=$(kubectl get pactos.v1alpha1.pacto.trianalab.io -n "$DEMO_NS" 2>&1) || fail "v1alpha1 read failed: $OLD_READ"
grep -qF "$WARNING" <<<"$OLD_READ" || fail "v1alpha1 read did not return the deprecation warning: $OLD_READ"
echo "  v1alpha1 read warns: $WARNING"
V1_READ=$(kubectl -n "$DEMO_NS" get pactos.v1.pacto.trianalab.io orders -o jsonpath='{.apiVersion} {.metadata.uid}')
[ "$V1_READ" = "pacto.trianalab.io/v1 $V4_UID" ] || fail "the CR does not read as v1 with its original uid $V4_UID: $V1_READ"
echo "  same CR reads as v1: $V1_READ"

echo
echo "== STEP 5: clean uninstall =="
helm uninstall pacto-operator -n "$NS" --wait >/dev/null
sleep 3
deploy_exists pacto-operator \
  && fail "operator Deployment survived uninstall" || echo "  operator runtime resources removed"
kubectl get crd "$CRD_PACTOS" "$CRD_REVS" "$CRD_NROS" >/dev/null \
  || fail "helm uninstall deleted a CRD despite helm.sh/resource-policy: keep"
echo "  CRDs kept on uninstall"

echo
echo "V4-TO-V6-UPGRADE PASS"
