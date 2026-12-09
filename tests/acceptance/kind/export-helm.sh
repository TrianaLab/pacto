#!/usr/bin/env bash
# Kind round trip of `pacto export helm`: install the operator chart, export
# what Pacto installed and governs, delete it, install the exported chart with
# the Secret values supplied from outside it, and export again. The second
# export holds the same objects as the first: the reinstall is adopted, not
# fought. Every rendered file is checked for the Secret values. CI only.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-mono}"
NS=pacto-export
# shellcheck source=tests/acceptance/kind/lib.sh
source "$(dirname "$0")/lib.sh"
WORK="$(mktemp -d)"
teardown() {
  helm uninstall pacto-installation -n "$NS" --wait >/dev/null 2>&1 || true
  helm_teardown "$NS"
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && dump_diag "$NS"; keep_or_teardown "$NS" "$CLUSTER" teardown; exit $rc' EXIT
VER="$(release_version kubernetes)"
CORE="$(release_version core)"
OP_IMG="localhost:5001/pacto-operator/pacto-controller:${VER}"
OP_REPO="localhost:5001/pacto-operator/pacto-controller"
DASH_IMG="localhost:5001/pacto-dashboard:${CORE}"

build_operator_images "$OP_IMG" "$DASH_IMG" "$VER"
CHART="$(package_chart "$PACTO_CHART")"
PACTO="$(build_pacto)"
ensure_cluster
load_images "$DASH_IMG" "$OP_IMG"

section "install the starter chart"
helm install pacto-operator "$CHART" -n "$NS" --create-namespace --set global.imageRegistry= \
  --set image.repository="$OP_REPO" --set image.tag="$VER" --set image.pullPolicy=Never --wait --timeout 180s
wait_ready pacto-operator

section "export it"
"$PACTO" export helm -o "$WORK/first" --output-format json >"$WORK/first.json"
jq -e '.completeness == "complete" and .objects > 0' "$WORK/first.json" >/dev/null || fail "the export is empty or partial: $(cat "$WORK/first.json")"
pass "exported $(jq -r .objects "$WORK/first.json") objects as $(jq -r .version "$WORK/first.json")"

# The Secret values Pacto owns, kept outside the chart for the reinstall, and
# checked against every rendered file.
python3 - "$WORK/first/values.yaml" "$WORK/supplied.yaml" "$WORK/values.txt" <<'PY'
import base64, json, subprocess, sys, yaml
values = yaml.safe_load(open(sys.argv[1])) or {}
supplied, secrets = {}, []
for sub, v in values.items():
    for ref, keys in ((v or {}).get("secrets") or {}).items():
        ns, name = ref.split("/", 1)
        data = json.loads(subprocess.check_output(["kubectl", "-n", ns, "get", "secret", name, "-o", "json"])).get("data") or {}
        for k in keys:
            raw = data.get(k, "")
            plain = base64.b64decode(raw).decode("utf-8", "replace")
            supplied.setdefault(sub, {}).setdefault("secrets", {}).setdefault(ref, {})[k] = plain
            secrets += [s for s in (raw, plain) if len(s) >= 8]
yaml.safe_dump(supplied, open(sys.argv[2], "w"))
open(sys.argv[3], "w").write("\n".join(secrets))
PY
if [ -s "$WORK/values.txt" ] && grep -rFf "$WORK/values.txt" "$WORK/first" >/dev/null; then
  fail "a Secret value is in the exported chart"
fi
pass "no Secret value is in any rendered file"

section "delete what Pacto installed, then install the export"
helm uninstall pacto-operator -n "$NS" --wait --timeout 180s
# The namespace goes first: an operator still terminating in it could apply
# its ClusterRole again after a cluster-scoped delete. Deleting the namespace
# garbage-collects the dashboard's ClusterRole and binding (they name it as
# their owner); the selector sweep then catches anything left unowned.
kubectl delete ns "$NS" --wait --timeout=180s
for sel in "app.kubernetes.io/managed-by in (pacto,pacto-operator,pacto-delivery-recorder)" "app.kubernetes.io/part-of=pacto"; do
  kubectl delete clusterrole,clusterrolebinding -l "$sel" --ignore-not-found --wait >/dev/null
done
helm install pacto-installation "$WORK/first" -n "$NS" --create-namespace -f "$WORK/supplied.yaml" --wait --timeout 180s
wait_ready pacto-operator
pass "the exported chart installs"

section "export again: the reinstall is adopted"
# Runtime ConfigMaps (detection, linker) carry their own asOf; every other
# object reads back as it was exported, once the operator has applied its own.
same_objects() {
  rm -rf "$WORK/second"
  "$PACTO" export helm -o "$WORK/second" --output-format json >"$WORK/second.json" &&
    diff <(cd "$WORK/first" && find . -type f | sort) <(cd "$WORK/second" && find . -type f | sort) &&
    diff -r -x 'Chart.yaml' -x 'NOTES.txt' -x 'values.yaml' -x 'configmap-*' "$WORK/first" "$WORK/second"
}
eventually 30 same_objects || fail "the reinstalled installation differs from the export"
pass "the second export holds the same objects as the first"

echo
echo "EXPORT-HELM E2E PASS"
