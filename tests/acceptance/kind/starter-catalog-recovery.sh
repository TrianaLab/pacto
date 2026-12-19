#!/usr/bin/env bash
# Kind acceptance for failure and recovery of starter-catalog offerings
# (#452 Lane J, item b), on the bucket and queue offerings (their adapters
# compose plain Kubernetes objects, so no other operator runs): a request
# survives its provisioners being killed mid-way, a reconcile after Ready
# changes nothing, a second consumer of the same offerings in the same
# namespace works and is isolated, a request with invalid parameters is
# refused before anything exists, and retiring leaves nothing but the data a
# stateful offering's deletionPolicy Orphan keeps by design.
#
# One install as idp-starter.sh makes it (idp_starter_install), the platform
# settings every starter-catalog scenario adds (sc_platform_values) and the
# starter catalog made available (starter_catalog_import, starter-catalog-lib.sh).
# shop and shop2 are created from the worker-queue golden path, each asking
# for a queue (jobs) and a bucket (files); shop runs in staging (team-a) and
# production (team-prod), shop2 in staging beside it.
#
# It proves, in this order, each step naming its offering and environment:
#   1. refused_first: shop 0.3.0 asks for a bucket of 100000 GiB and a queue
#      kept 24 hours: pacto init refuses ParameterOutOfRange, nothing is
#      published and no composite exists;
#   2. killed_mid_provision: shop 0.1.0 is delivered to staging; while its
#      composites are not Ready yet the adapter, Crossplane core and the
#      Functions are killed; both still read Ready within their budgets, one
#      composite per configuration and one provision Operation;
#   3. data_path: a message published to shop's stream is read back and an
#      object put into shop's bucket is listed and read back;
#   4. reconcile_noop: restarting the adapter and Crossplane after Ready
#      changes neither composite nor anything they composed;
#   5. second_consumer: shop2 0.1.0 runs beside shop with its own queue and
#      bucket, each working; shop2's credentials cannot read shop's bucket and
#      shop's message never reaches shop2's stream;
#   6. production: shop 0.1.0 runs in production, both read Ready within
#      their budgets and the queue answers;
#   7. retire: shop 0.2.0 asks for nothing; the deletes are planned Orphan
#      (both offerings are stateful), a person approves them and no
#      composite, no composed object but what the retire lists as kept is
#      left, in staging and in production; then a delete-data dave proposes
#      and carol approves deletes what was kept and nothing is left.
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-starter-recovery}"
LOCAL_REG_PORT=5651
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
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag
# The nats-jetstream adapter's own nats-box, so the check pulls nothing new;
# curl signs S3 requests itself (--aws-sigv4).
NATS_BOX=natsio/nats-box:0.20.2@sha256:5162fca0f56ebe6f78e612e1ded143ce978e088393476033020e6251358dba6f
CURL_IMG=docker.io/curlimages/curl:8.11.1@sha256:c1fe1679c34d9784c1b0d1e5f62ac0a79fca01fb6377cdd33e90473c6f9f9a69
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; echo "== exit $rc at [${SC_CTX:-}]" >&2; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]" >&2; dump_diag "$NS"; dump_starter; kubectl get "$(sc_kinds)" -A -o wide 2>/dev/null || true; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

section "SETUP: one helm install with profile platform, the platform settings and the starter catalog"
idp_starter_install
idp_starter_platform
sc_platform_values
starter_catalog_import
sc_xrd_established buckets queues

values() { # QUOTA_GI RETENTION_HOURS — shop's configurations: a queue and a bucket
  printf 'configurations:\n'
  printf '  - {name: jobs, ref: "%s", configuration: provisioning, required: true, values: {retentionHours: %s}}\n' "$(ref queue)" "$2"
  printf '  - {name: files, ref: "%s", configuration: provisioning, required: true, values: {quotaGi: %s}}\n' "$(ref bucket)" "$1"
}
# Both versions reach production, whose readiness gate wants the golden
# path's minScore: the team records the evidence it has (sc_readiness).
{ values 1 168; sc_readiness; } > "$WORK/shop.yaml"
{ printf 'configurations: []\nenvironments: []\n'; sc_readiness; } > "$WORK/retire.yaml"

section "STEP 1 (refused_first): invalid parameters are refused before anything exists"
sc_ctx bucket hub refused_first
values 100000 24 > "$WORK/invalid.yaml"
golden_path_trust
mkdir -p "$WORK/invalid"
out="$(cd "$WORK/invalid" && reg "$PACTO" init shop --from "$(ref worker-queue)" --language go --owner "$APP_NS" \
  --registry "$REG_HOST/acme" --trust "$WORK/paths-trust.yaml" --values "$WORK/invalid.yaml" --set service.version=0.3.0 2>&1 || true)"
{ grep -q 'ParameterOutOfRange.*quotaGi' <<<"$out" && grep -q 'ParameterOutOfRange.*retentionHours' <<<"$out"; } \
  || sc_fail "pacto init with quotaGi 100000 and retentionHours 24 was not refused ParameterOutOfRange for both: $out"
[ "$(repo_tags acme/shop)" = '[]' ] || sc_fail "the refused create published acme/shop: $(repo_tags acme/shop)"
[ -z "$(kubectl get "$(sc_kinds)" -A -o name 2>/dev/null)" ] || sc_fail "a composite exists after the refused create: $(kubectl get "$(sc_kinds)" -A -o name)"
pass "pacto init refuses ParameterOutOfRange for quotaGi and retentionHours; nothing is published and no composite exists"
# Unverified (no template key), the golden path's Dockerfile waits for a
# person: TemplateFileSensitive, nothing written. Signed by a trusted key,
# every create below writes it with no prompt.
mkdir -p "$WORK/unverified"
out="$(cd "$WORK/unverified" && reg "$PACTO" init shop --from "$(ref worker-queue)" --language go --owner "$APP_NS" \
  --registry "$REG_HOST/acme" --values "$WORK/shop.yaml" --set service.version=0.3.0 2>&1 || true)"
{ grep -q 'only a person approves' <<<"$out" && grep -q 'Dockerfile' <<<"$out" && [ ! -e "$WORK/unverified/shop/pacto.yaml" ]; } \
  || sc_fail "pacto init from an unverified golden path wrote its Dockerfile with no confirmation: $out"
pass "pacto init from an unverified golden path is refused TemplateFileSensitive for its Dockerfile; nothing is written"

section "SETUP: shop and shop2 published, their artifacts and the offerings signed by the organization's CI"
sc_ctx catalog hub publish
sc_create shop 0.1.0 "$WORK/shop.yaml" >/dev/null
sc_create shop 0.2.0 "$WORK/retire.yaml" >/dev/null
sc_create shop2 0.1.0 "$WORK/shop.yaml" >/dev/null
for v in 0.1.0 0.2.0; do sc_artifact shop staging "$v"; sc_artifact shop production "$v"; done
sc_artifact shop2 staging 0.1.0
sc_accept shop shop2
sc_stage shop staging "$APP_NS"
sc_stage shop2 staging "$APP_NS"
sc_stage shop production "$SC_PROD_NS"

section "STEP 2 (killed_mid_provision): the provisioners die mid-way and shop still converges"
sc_ctx queue,bucket hub killed_mid_provision
JOBS="$(sc_xr_name shop jobs staging)" FILES="$(sc_xr_name shop files staging)"
exists_not_ready() { [ -n "$(sc_xr "$APP_NS" queues "$JOBS")$(sc_xr "$APP_NS" buckets "$FILES")" ]; }
# The promote waits for both composites before it verifies: they are killed
# while it waits, once the adapter wrote them and before both read Ready.
mid_provision() {
  eventually 60 exists_not_ready || sc_fail "the adapter wrote neither composite of shop"
  sc_xr_ready "$APP_NS" queues "$JOBS" && sc_xr_ready "$APP_NS" buckets "$FILES" && sc_fail "both composites read Ready before the kill: nothing was killed mid-provision"
  sc_kill_provisioners
  sc_after_kill
}
P1="$(SC_MID_PROVISION=mid_provision sc_deliver shop staging "$APP_NS" 0.1.0)"
sc_ctx queue hub killed_mid_provision; sc_ready_within queue hub sc_xr_ready "$APP_NS" queues "$JOBS"
sc_ctx bucket hub killed_mid_provision; sc_ready_within bucket hub sc_xr_ready "$APP_NS" buckets "$FILES"
sc_no_duplicates "$APP_NS" shop staging
n="$(APP_NS="$APP_NS" prov shop-staging "$(sc_c shop 0.1.0)" | wc -l | tr -d ' ')"
[ "$n" = 1 ] || sc_fail "the kill raised $n provision Operations of shop 0.1.0, want 1"
pass "killed mid-provision, $JOBS and $FILES read Ready with one composite each and one provision Operation ($P1)"

section "STEP 3 (data_path): a message through the queue and an object through the bucket"
# queue_roundtrip NS XR PAYLOAD — publish PAYLOAD to the stream XR's
# ConfigMap names and read it back from the stream.
queue_roundtrip() {
  sc_pod "$1" "check-$2" "$NATS_BOX" "configmap:$2-nats" \
    "nats --server \"\$NATS_URL\" pub \"\$NATS_STREAM.check\" '$3' && nats --server \"\$NATS_URL\" stream get \"\$NATS_STREAM\" --last-for \"\$NATS_STREAM.check\" -j"
}
# bucket_roundtrip NS XR CRED_XR KEY — with CRED_XR's credentials, put KEY
# into XR's bucket, list it and read it back.
bucket_roundtrip() {
  local endpoint="http://$2.$1.svc:8333/$2"
  sc_pod "$1" "check-$2" "$CURL_IMG" "secret:$3-s3" "set -e
    s() { curl -fsS --aws-sigv4 aws:amz:us-east-1:s3 --user \"\$AWS_ACCESS_KEY_ID:\$AWS_SECRET_ACCESS_KEY\" \"\$@\"; }
    echo '$4-body' > /tmp/obj
    s -T /tmp/obj '$endpoint/$4'
    s '$endpoint?list-type=2' | grep -q '<Key>$4</Key>'
    s '$endpoint/$4'"
}
sc_ctx queue hub data_path
got="$(queue_roundtrip "$APP_NS" "$JOBS" "order-1")"
grep -Eq 'order-1|b3JkZXItMQ' <<<"$got" || sc_fail "the message order-1 published to $JOBS was not read back: $got"
pass "queue $JOBS: order-1 published and read back from the stream"
sc_ctx bucket hub data_path
got="$(bucket_roundtrip "$APP_NS" "$FILES" "$FILES" invoice-1)"
grep -q 'invoice-1-body' <<<"$got" || sc_fail "the object invoice-1 put into $FILES was not read back: $got"
pass "bucket $FILES: invoice-1 put, listed and read back"

section "STEP 4 (reconcile_noop): a reconcile after Ready changes nothing"
sc_ctx queue hub reconcile_noop; sc_reconcile_noop "$APP_NS" queues "$JOBS"
sc_ctx bucket hub reconcile_noop; sc_reconcile_noop "$APP_NS" buckets "$FILES"

section "STEP 5 (second_consumer): shop2 beside shop, with its own queue and bucket"
sc_ctx queue,bucket hub second_consumer
sc_deliver shop2 staging "$APP_NS" 0.1.0 >/dev/null
JOBS2="$(sc_xr_name shop2 jobs staging)" FILES2="$(sc_xr_name shop2 files staging)"
sc_ready_within queue hub sc_xr_ready "$APP_NS" queues "$JOBS2"
sc_ready_within bucket hub sc_xr_ready "$APP_NS" buckets "$FILES2"
got="$(queue_roundtrip "$APP_NS" "$JOBS2" "order-2")"
grep -Eq 'order-2|b3JkZXItMg' <<<"$got" || sc_fail "shop2's queue did not read back order-2: $got"
got="$(bucket_roundtrip "$APP_NS" "$FILES2" "$FILES2" invoice-2)"
grep -q 'invoice-2-body' <<<"$got" || sc_fail "shop2's bucket did not read back invoice-2: $got"
# shellcheck disable=SC2016  # the pod's shell expands them
messages() { sc_pod "$APP_NS" "count-$1" "$NATS_BOX" "configmap:$1-nats" 'nats --server "$NATS_URL" stream info "$NATS_STREAM" -j' | sed -n '/^{/,$p' | jq -r .state.messages; }
[ "$(messages "$JOBS2")" = 1 ] || sc_fail "shop2's stream holds $(messages "$JOBS2") messages, want only its own order-2"
# The refused write fails its data-path pod, and sc_pod fails the run with
# exit: in a subshell, so the refusal is this check's answer, not the end of
# the run with every message (and the EXIT trap's) sent to /dev/null.
if refused="$( (bucket_roundtrip "$APP_NS" "$FILES" "$FILES2" stolen-1) 2>&1)"; then
  sc_fail "shop2's credentials wrote into shop's bucket $FILES"
fi
grep -q "the data-path pod .* failed" <<<"$refused" && grep -qE "40[13]" <<<"$refused" \
  || sc_fail "shop2's write into $FILES ended otherwise than refused: $refused"
pass "shop2's queue and bucket work; its stream holds only its own message and its credentials are refused by shop's bucket"

section "STEP 6 (production): shop runs in production too"
sc_ctx queue,bucket hub production
sc_deliver shop production "$SC_PROD_NS" 0.1.0 >/dev/null
PJOBS="$(sc_xr_name shop jobs production)" PFILES="$(sc_xr_name shop files production)"
sc_ctx queue hub production; sc_ready_within queue hub sc_xr_ready "$SC_PROD_NS" queues "$PJOBS"
sc_ctx bucket hub production; sc_ready_within bucket hub sc_xr_ready "$SC_PROD_NS" buckets "$PFILES"
got="$(queue_roundtrip "$SC_PROD_NS" "$PJOBS" "order-p")"
grep -Eq 'order-p|b3JkZXItcA' <<<"$got" || sc_fail "the production queue did not read back order-p: $got"
got="$(bucket_roundtrip "$SC_PROD_NS" "$PFILES" "$PFILES" invoice-p)"
grep -q 'invoice-p-body' <<<"$got" || sc_fail "the production bucket did not read back invoice-p: $got"
pass "production: $PJOBS and $PFILES are Ready and answer"

section "STEP 7 (retire): shop 0.2.0 asks for nothing and nothing is left"
for env_ns in "staging:$APP_NS" "production:$SC_PROD_NS"; do
  env="${env_ns%%:*}" ns="${env_ns#*:}"
  sc_ctx queue,bucket "$env" retire
  R="$(sc_deliver shop "$env" "$ns" 0.2.0)"
  kubectl -n "$ns" get operation "$R" -o json | jq -e '[.status.plan.provision.changes[] | select(.action == "delete")] | length == 2 and all(.[]; .deletionPolicy == "Orphan")' >/dev/null \
    || sc_fail "the retire $ns/$R does not plan two Orphan deletes: $(APP_NS="$ns" plan_of "$R")"
  sc_retired "$ns" shop "$env" "$R"
  sc_delete_kept "$ns" shop "$env" jobs files
done
[ -n "$(sc_xr "$APP_NS" queues "$JOBS2")" ] || sc_fail "retiring shop deleted shop2's queue"

echo
echo "STARTER CATALOG RECOVERY PASS"
