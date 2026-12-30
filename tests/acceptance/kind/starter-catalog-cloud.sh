#!/usr/bin/env bash
# Kind acceptance of the starter catalog's cloud-only adapters against a
# local provider emulator (#452 Lane J). The static and render legs of the
# conformance kit run for every adapter in go test (tests/catalog); this
# scenario adds the live leg and the block path for each cloud adapter a
# maintained emulator serves.
#
# The emulator: LocalStack 4.14.0, the last release of its free image (later
# tags need an account token), pinned by digest and run in the cluster
# (namespace localstack). The platform team points External Secrets
# Operator's AWS provider at it as it would for any emulator: the
# controller's AWS_SECRETSMANAGER_ENDPOINT and AWS_STS_ENDPOINT name
# LocalStack. The adapter's Composition is unchanged, workload identity
# included: the consumer's service account carries an IAM role annotation,
# External Secrets exchanges its token through LocalStack's STS
# (AssumeRoleWithWebIdentity) and reads Secrets Manager with what it gets.
#
# What it proves for awsSecretsManager (adapters/secrets-store/aws-secrets-manager):
#   1. live leg: pacto block test --live, run by a platform person in
#      pacto:live-testers without break-glass, provisions the adapter's
#      composite with the interface's core fixture and the platform values of
#      the organization's binding, reads Ready and the status the interface
#      requires (secretName) and only the kinds the adapter declares; a
#      person in no live test group is refused WrittenOutsideBlock;
#   2. block path: the organization publishes secrets-store-aws, the starter
#      secrets-store offering whose producers.yaml binds the adapter in
#      staging (adapters.staging, region us-east-1); shop from the
#      worker-queue golden path requests it, Pacto delivers shop to staging
#      (team-a) and the composite reads Ready within the secrets-store
#      budget (fixtures/starter-catalog/budgets.tsv, hub);
#   3. outputs and data path: status.secretName names <xr>-secrets, the
#      SecretStore External Secrets reads is the AWS one, a value written to
#      LocalStack's Secrets Manager is synced into the Secret and read by a
#      pod, and a new value written later is synced again;
#   4. retire: shop's next version drops the configuration and nothing of it
#      is left, the synced Secret included.
#
# What it cannot prove here, so the adapters stay on the static and render
# legs: awsRds (adapters/postgresql/aws-rds; its package stays out of the
# catalog import, IDP_SKIP_PACKAGES) needs RDS, which LocalStack serves only
# in its paid image; azureKeyVault and gcpSecretManager have no maintained
# emulator of the Key Vault and Secret Manager APIs with the Entra and Google
# workload identity exchange their Compositions authenticate with. Each needs
# a real account.
# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329
set -euo pipefail
CLUSTER="${KIND_CLUSTER:-pacto-sc-cloud}"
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
# shellcheck source=tests/acceptance/kind/starter-catalog-data-lib.sh
source "$(dirname "$0")/starter-catalog-data-lib.sh"
NS="$IDP_NS" # read by install_registry, wait_ready, deploy_exists, pf and dump_diag

# LocalStack 4.14.0 (docker.io/localstack/localstack:4.14.0, the multi-arch
# index digest).
LOCALSTACK_IMG=docker.io/localstack/localstack:4.14.0@sha256:3ebc37595918b8accb852f8048fef2aff047d465167edd655528065b07bc364a
LS_URL=http://localstack.localstack.svc:4566
LS_REGION=us-east-1
# The IAM role every service account here assumes; LocalStack's STS does not
# check it exists, as its free image enforces no IAM.
LS_ROLE=arn:aws:iam::000000000000:role/e2e-secrets-reader
SVC=shop
OFFERING=secrets-store-aws
XR="$(sc_xr_name "$SVC" secrets staging)"

dump_cloud() {
  echo "--- [$SC_CTX] secrets-store composites, External Secrets objects and LocalStack ---"
  kubectl get "secretsstores.$GROUP" -A -o yaml 2>/dev/null | tail -200 || true
  kubectl get secretstores.external-secrets.io,externalsecrets.external-secrets.io -A -o yaml 2>/dev/null | tail -200 || true
  kubectl -n external-secrets logs deploy/external-secrets --tail=200 2>/dev/null || true
  kubectl -n localstack logs deploy/localstack --tail=200 2>/dev/null || true
}
# shellcheck disable=SC2154  # rc is assigned by rc=$? inside the trap body
trap 'rc=$?; [ $rc -ne 0 ] && { echo "FAILED AT [$SC_CTX]" >&2; dump_diag "$NS"; dump_starter; dump_cloud; }; pkill -f "kubectl.*port-forward" 2>/dev/null || true; keep_or_teardown "$NS" "$CLUSTER" delete_cluster; exit $rc' EXIT

# ls_put KEY VALUE — the team writes VALUE to the secret KEY in LocalStack's
# Secrets Manager (created the first time) and reads it back.
ls_put() {
  local out
  out="$(sc_pod localstack "ls-put-$RANDOM" "$SCD_AWSCLI_IMG" secret:localstack-client \
    "aws secretsmanager put-secret-value --secret-id '$1' --secret-string '$2' >/dev/null 2>&1 ||
     aws secretsmanager create-secret --name '$1' --secret-string '$2' >/dev/null
     aws secretsmanager get-secret-value --secret-id '$1' --query SecretString --output text")"
  grep -qx "$2" <<<"$out" || sc_fail "LocalStack did not keep $2 in the secret $1: $out"
}
# reader_sa NS NAME — the service account NAME in NS, with the IAM role
# workload identity exchanges its token for.
reader_sa() {
  kubectl -n "$1" create serviceaccount "$2" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$1" annotate serviceaccount "$2" "eks.amazonaws.com/role-arn=$LS_ROLE" --overwrite >/dev/null \
    || sc_fail "annotating the service account $1/$2 with its IAM role failed"
}
# synced VALUE — the Secret shop reads holds VALUE as API_TOKEN.
synced() { [ "$(kubectl -n "$APP_NS" get secret "$XR-secrets" -o jsonpath='{.data.API_TOKEN}' 2>/dev/null | base64 -d 2>/dev/null)" = "$1" ]; }

section "STEP 1 (install): the cluster, one helm install with profile platform and the starter catalog"
idp_starter_install
idp_starter_platform
# shellcheck disable=SC2119  # the platform values need no extra helm arguments here
sc_platform_values
starter_catalog_import
sc_xrd_established secretsstores

section "STEP 2 (emulator): LocalStack in the cluster and External Secrets Operator pointed at it"
sc_ctx "$OFFERING" hub emulator
kubectl create namespace localstack --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f - >/dev/null <<YAML || sc_fail "creating LocalStack failed"
apiVersion: v1
kind: Secret
metadata: {name: localstack-client, namespace: localstack}
stringData: {AWS_ACCESS_KEY_ID: test, AWS_SECRET_ACCESS_KEY: test, AWS_ENDPOINT_URL: "$LS_URL", AWS_DEFAULT_REGION: $LS_REGION}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: localstack, namespace: localstack}
spec:
  replicas: 1
  selector: {matchLabels: {app: localstack}}
  template:
    metadata: {labels: {app: localstack}}
    spec:
      containers:
        - name: localstack
          image: $LOCALSTACK_IMG
          env: [{name: SERVICES, value: "secretsmanager,sts"}, {name: EAGER_SERVICE_LOADING, value: "1"}]
          ports: [{name: edge, containerPort: 4566}]
          readinessProbe: {httpGet: {path: /_localstack/health, port: edge}, periodSeconds: 5}
---
apiVersion: v1
kind: Service
metadata: {name: localstack, namespace: localstack}
spec: {selector: {app: localstack}, ports: [{name: edge, port: 4566, targetPort: edge}]}
YAML
infra "roll out LocalStack" kubectl -n localstack rollout status deploy/localstack --timeout=600s
helm upgrade --install external-secrets external-secrets --repo https://charts.external-secrets.io --version "$SCD_ESO_VERSION" -n external-secrets --create-namespace \
  --set-json "extraEnv=[{\"name\":\"AWS_SECRETSMANAGER_ENDPOINT\",\"value\":\"$LS_URL\"},{\"name\":\"AWS_STS_ENDPOINT\",\"value\":\"$LS_URL\"}]" \
  --wait --timeout 600s >/dev/null || sc_fail "installing External Secrets Operator pointed at LocalStack failed"
starter_compose_rbac | kubectl apply -f - >/dev/null || sc_fail "granting Crossplane the External Secrets kinds failed"
pass "LocalStack ${LOCALSTACK_IMG#*:} serves Secrets Manager and STS at $LS_URL; External Secrets Operator $SCD_ESO_VERSION reads AWS there"

section "STEP 3 (offering): the organization binds the awsSecretsManager adapter in staging"
sc_ctx "$OFFERING" hub publish
V="$(entry_version offering secrets-store)"
AD_REF="oci://$REG_HOST/acme/adapters/secrets-store/aws-secrets-manager:$(entry_version adapter secrets-store-aws-secrets-manager)"
AD_REF="$AD_REF@$(digest_at acme/adapters/secrets-store/aws-secrets-manager "${AD_REF##*:}")"
[ "${AD_REF##*@}" != "" ] || sc_fail "the catalog import holds no copy of the awsSecretsManager adapter"
dir="$WORK/$OFFERING"
reg "$PACTO" pull "oci://$REG_HOST/acme/secrets-store:$V" -o "$dir" >/dev/null || sc_fail "pacto pull acme/secrets-store:$V failed"
perl -pi -e 's/^(\s+(?:name|offering):\s*)"?secrets-store"?\s*$/${1}'"$OFFERING"'\n/' "$dir/pacto.yaml"
grep -qE "^\s+offering:\s*$OFFERING$" "$dir/pacto.yaml" || sc_fail "the copied secrets-store offering names no offering the run could rename: $(cat "$dir/pacto.yaml")"
! grep -q '^adapters:' "$dir/producers.yaml" || sc_fail "the copied secrets-store offering already binds adapters per environment: $(cat "$dir/producers.yaml")"
printf '\nadapters:\n  staging:\n    ref: %s\n    values: {region: %s}\n' "$AD_REF" "$LS_REGION" >> "$dir/producers.yaml"
reg "$PACTO" publish --ref "oci://$REG_HOST/acme/$OFFERING:$V" -p "$dir" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
  || sc_fail "pushing $OFFERING signed with the organization's key failed"
OFFERING_REF="oci://$REG_HOST/acme/$OFFERING:$V@$(digest_at "acme/$OFFERING" "$V")"
pass "published $OFFERING: the secrets-store offering bound to the awsSecretsManager adapter in staging (region $LS_REGION)"

section "STEP 4 (publish): shop requests $OFFERING; the organization's CI signs the catalog, $OFFERING and shop"
sc_ctx "$OFFERING" hub accept
cat > "$WORK/shop.yaml" <<YAML
configurations:
  - {name: secrets, ref: "$OFFERING_REF", configuration: provisioning, required: true, values: {serviceAccountName: $SVC, entries: [{name: API_TOKEN, remoteRef: e2e/api-token}], refreshMinutes: 1}}
environments:
  - {name: staging}
YAML
printf 'configurations: []\nenvironments:\n  - {name: staging}\n' > "$WORK/shop-retire.yaml"
sc_create "$SVC" 0.1.0 "$WORK/shop.yaml" >/dev/null
sc_create "$SVC" 0.2.0 "$WORK/shop-retire.yaml" >/dev/null
for ver in 0.1.0 0.2.0; do SC_ENV_FROM="secret:$XR-secrets" sc_artifact "$SVC" staging "$ver"; done
SIGNED=("acme/$OFFERING@${OFFERING_REF##*@}")
for e in "${SC_OFFERINGS[@]}"; do SIGNED+=("acme/$e@$(digest_at "acme/$e" "$(entry_version offering "$e")")"); done
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(canonical_refs "${SC_OFFERINGS[@]}")
mapfile -t -O "${#SIGNED[@]}" SIGNED < <(sc_signed_refs "$SVC")
idp_trust_ci "${SIGNED[@]}"
consumable() { offerings --consumable | jq -e --arg o "$OFFERING" '[.offerings[].label] | index("secrets-store") and index($o)' >/dev/null; }
eventually 60 consumable || sc_fail "$OFFERING is not consumable: $(offerings --consumable | jq -c '{offerings: [.offerings[].label], limitations}')"
pass "shop 0.1.0 (secrets on $OFFERING) and 0.2.0 (none) published; signed by $CI_SUBJECT, $OFFERING is consumable"

section "STEP 5 (live leg): the conformance kit provisions the adapter against LocalStack"
sc_ctx "$OFFERING" staging live
# The interface's core fixture reads fixture/api-key as the service account
# fixture.
reader_sa "$APP_NS" fixture
ls_put fixture/api-key "$(scd_token)"
# A platform person runs the live leg, never break-glass: composite-writes
# admits a catalog composite in the live test scope (pacto-live-*, labelled
# live-test and expires, annotated with its tester) from a person in
# crossplane.adapter.liveTestGroups (pacto:live-testers by default). dana is
# one; erin holds the same RBAC in no such group. The RBAC is what a platform
# grants a live tester: read the XRDs and Compositions, write SecretsStores
# and read Secrets in $APP_NS.
kubectl apply -f - >/dev/null <<YAML || sc_fail "granting the live testers' RBAC failed"
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: live-tester-read}
rules:
- {apiGroups: [apiextensions.crossplane.io], resources: [compositeresourcedefinitions, compositions], verbs: [get, list]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: live-tester-read}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: live-tester-read}
subjects:
- {apiGroup: rbac.authorization.k8s.io, kind: User, name: dana}
- {apiGroup: rbac.authorization.k8s.io, kind: User, name: erin}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: live-tester, namespace: $APP_NS}
rules:
- {apiGroups: [catalog.pacto.trianalab.io], resources: [secretsstores], verbs: [create, get, delete]}
- {apiGroups: [""], resources: [secrets], verbs: [get]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: live-tester, namespace: $APP_NS}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: live-tester}
subjects:
- {apiGroup: rbac.authorization.k8s.io, kind: User, name: dana}
- {apiGroup: rbac.authorization.k8s.io, kind: User, name: erin}
YAML
live_as() { # USER GROUP NAME — the live leg as USER in GROUP, into $WORK/NAME.json and .err
  KUBECONFIG="$(person "$1" "$2")" reg "$PACTO" block test "$AD_REF" --live --namespace "$APP_NS" --binding "$OFFERING_REF@staging" \
    --registry "$REG_HOST/acme" -o json > "$WORK/$3.json" 2> "$WORK/$3.err" || true
}
live_as erin team-shop live-refused
jq -e '.live.result == "failed" and ([.live.refusals[]?.message | contains("WrittenOutsideBlock: a live test composite")] | any)' "$WORK/live-refused.json" >/dev/null 2>&1 \
  || sc_fail "composite-writes did not refuse erin's live test outside crossplane.adapter.liveTestGroups: $(jq -c '.live // .' "$WORK/live-refused.json" 2>/dev/null || cat "$WORK/live-refused.json") $(cat "$WORK/live-refused.err")"
live_as dana pacto:live-testers live
jq -e '.live.result == "passed"' "$WORK/live.json" >/dev/null 2>&1 \
  || sc_fail "the live leg of the awsSecretsManager adapter did not pass for dana: $(jq -c '.live // .' "$WORK/live.json" 2>/dev/null || cat "$WORK/live.json") $(cat "$WORK/live.err")"
gone_live() { sc_xr_absent "$APP_NS" secretsstores pacto-live-default; }
eventually 60 gone_live || sc_fail "the live leg left its composite $APP_NS/pacto-live-default"
pass "dana (pacto:live-testers, no break-glass) ran the live leg: it provisioned the awsSecretsManager composite with the core fixture, read Ready and secretName, and deleted it; erin, in no live test group, was refused WrittenOutsideBlock"

section "STEP 6 (staging): Pacto delivers shop; the composite reads Ready and the data path works"
sc_ctx "$OFFERING" staging deliver
reader_sa "$APP_NS" "$SVC"
T1="$(scd_token)"
ls_put e2e/api-token "$T1"
sc_stage "$SVC" staging "$APP_NS"
P="$(sc_deliver "$SVC" staging "$APP_NS" 0.1.0)"
sc_ctx "$OFFERING" staging ready
sc_ready_within secrets-store hub sc_xr_ready "$APP_NS" secretsstores "$XR"
sc_ctx "$OFFERING" staging outputs
got="$(sc_xr "$APP_NS" secretsstores "$XR" | jq -r '.status.secretName // empty')"
[ "$got" = "$XR-secrets" ] || sc_fail "the SecretsStore status names the Secret '$got', want $XR-secrets"
[ "$(kubectl -n "$APP_NS" get secretstores.external-secrets.io "$XR" -o jsonpath='{.spec.provider.aws.service}' 2>/dev/null)" = SecretsManager ] \
  || sc_fail "the SecretStore $APP_NS/$XR does not read AWS Secrets Manager: $(kubectl -n "$APP_NS" get secretstores.external-secrets.io "$XR" -o jsonpath='{.spec.provider}' 2>&1)"
sc_ctx "$OFFERING" staging data_path
eventually 60 synced "$T1" || sc_fail "the value written to LocalStack never reached $APP_NS/$XR-secrets"
# shellcheck disable=SC2016  # expanded in the pod
out="$(sc_pod "$APP_NS" "dp-$XR" "$SCD_AWSCLI_IMG" "secret:$XR-secrets" 'printf "%s\n" "$API_TOKEN"')"
grep -qx "$T1" <<<"$out" || sc_fail "a pod of $APP_NS does not read the value $XR synced: $out"
T2="$(scd_token)"
ls_put e2e/api-token "$T2"
eventually 60 synced "$T2" || sc_fail "the new value written to LocalStack never reached $APP_NS/$XR-secrets within its refresh"
pass "$P: $XR read Ready, names $XR-secrets, syncs from LocalStack's Secrets Manager through workload identity and a pod reads the value; a new value synced again"

section "STEP 7 (retire): shop 0.2.0 drops the configuration and nothing of it is left"
sc_ctx "$OFFERING" staging retire
R="$(sc_deliver "$SVC" staging "$APP_NS" 0.2.0)"
sc_retired "$APP_NS" "$SVC" staging "$R"
secret_gone() { ! kubectl -n "$APP_NS" get secret "$XR-secrets" >/dev/null 2>&1; }
eventually 60 secret_gone || sc_fail "retiring $XR left the synced Secret $APP_NS/$XR-secrets"
pass "retiring shop's secrets left nothing in staging, the synced Secret included"

echo
echo "STARTER CATALOG CLOUD PASS"
