#!/usr/bin/env bash
# The data path of the starter catalog's data offerings (#452 Lane J):
# postgresql, cache, queue, bucket, backup and secrets-store. What the
# platform team installs beside them in a cluster (External Secrets Operator
# and OpenBao for secrets-store, Velero with an in-cluster object store for
# backup, CloudNativePG in a member), the configurations a team requests
# them with, the outputs each one gives the service and the check that
# proves each one works. Source it after starter-catalog-lib.sh.
#
# Every helper runs in the cluster SCD_K names (a function or command that
# takes kubectl arguments, default kubectl) and installs charts through
# SCD_HELM (default helm), so the same check runs on the hub and, through a
# member's kubeconfig, inside a member.
#
# ponytail: scd_pod is sc_pod (starter-catalog-lib.sh) with SCD_K in front;
# the integrator may fold the two into one helper with a cluster argument.

# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329

scd_k() { "${SCD_K:-kubectl}" "$@"; }
scd_helm() { "${SCD_HELM:-helm}" "$@"; }

# SCD_ROWS lists each data offering as OFFERING:CONFIGURATION:PLURAL: the
# configuration name the service gives it and the plural of the object
# Pacto writes in the service's namespace (backup's is its Backup claim).
# shellcheck disable=SC2034  # read by the scenario
SCD_ROWS=(postgresql:database:postgresqls cache:cache:caches queue:jobs:queues bucket:objects:buckets backup:backups:backups secrets-store:secrets:secretsstores)
# shellcheck disable=SC2034
SCD_OFFERINGS=(postgresql cache queue bucket backup secrets-store)
# shellcheck disable=SC2034
SCD_PLURALS=(postgresqls caches queues buckets backups secretsstores)
# SCD_XRDS are the XRDs, by plural, that define them: backup's claim Backup
# is defined by the XRD of its cluster-scoped composite XBackup.
# shellcheck disable=SC2034
SCD_XRDS=(postgresqls caches queues buckets xbackups secretsstores)

# The chart versions the platform team installs; each is read once here.
SCD_ESO_VERSION="${SCD_ESO_VERSION:-2.15.0}"
SCD_OPENBAO_VERSION="${SCD_OPENBAO_VERSION:-0.30.8}"
SCD_VELERO_VERSION="${SCD_VELERO_VERSION:-12.2.5}" # Velero 1.18.2
# The AWS plugin of Velero 1.18, the S3 API the in-cluster store serves.
SCD_VELERO_AWS_IMG=velero/velero-plugin-for-aws:v1.14.5@sha256:10e721576fcdad8b3cf2824015f8bab859d86282bb70f4492be80bec00ff5d84
# An S3 client for the bucket check (2.43.7).
SCD_AWSCLI_IMG=amazon/aws-cli:2.43.7@sha256:7c55c4b0a46756763006bc78766dcbcbb30f1642f26a5ec73b31af255bff12bd

# scd_catalog_image FILE PATTERN — the first image FILE (under
# catalog/starter/adapters) pins that matches PATTERN: the data-path pods run
# the images the adapters already pin, so they move with the catalog.
scd_catalog_image() {
  grep -ohE "$2" "$_PACTO_ROOT/catalog/starter/adapters/$1" | head -1
}
SCD_PG_IMG="$(scd_catalog_image postgresql/cloudnativepg/crossplane/composition-postgresql-cloudnativepg-small.yaml 'ghcr\.io/cloudnative-pg/postgresql:17[^"]*')"
SCD_VALKEY_IMG="$(scd_catalog_image cache/valkey/crossplane/composition-cache-valkey.yaml 'docker\.io/valkey/valkey:[^"]*')"
SCD_NATSBOX_IMG="$(scd_catalog_image queue/nats-jetstream/crossplane/composition-queue-nats-jetstream.yaml 'natsio/nats-box:[^ ]*')"
SCD_WEED_IMG="$(scd_catalog_image bucket/seaweedfs/crossplane/composition-bucket-seaweedfs.yaml 'chrislusf/seaweedfs:[^ ]*')"

# --- what the platform team installs beside the data offerings ----------------

# scd_compose_rbac — the kinds the data Compositions compose beyond the ones
# starter_compose_rbac grants (idp-catalog-lib.sh): the queue's Job, the
# cache's Flux source and release, secrets-store's External Secrets objects
# and backup's Velero objects.
# ponytail: belongs in starter_compose_rbac; kept here until the integrator
# moves it.
scd_compose_rbac() {
  cat <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-compose-data
  labels: {rbac.crossplane.io/aggregate-to-crossplane: "true"}
rules:
- apiGroups: [batch]
  resources: [jobs]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [source.toolkit.fluxcd.io]
  resources: [ocirepositories]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [helm.toolkit.fluxcd.io]
  resources: [helmreleases]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [external-secrets.io]
  resources: [secretstores, externalsecrets]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [velero.io]
  resources: [schedules, restores]
  verbs: [get, list, watch, create, update, patch, delete]
YAML
}

# scd_bao ARGS... — the OpenBao CLI in the dev server, as its root token.
scd_bao() { scd_k -n openbao exec openbao-0 -- env BAO_ADDR=http://127.0.0.1:8200 BAO_TOKEN=root bao "$@"; }

# scd_bao_role NS — OpenBao's Kubernetes auth role NS (the openbao adapter
# names the role after the composite's namespace) lets the ServiceAccount
# default of NS read the e2e keys.
scd_bao_role() {
  scd_bao write "auth/kubernetes/role/$1" bound_service_account_names=default bound_service_account_namespaces="$1" \
    policies=e2e-read ttl=1h >/dev/null || sc_fail "OpenBao refused the Kubernetes auth role $1"
}
# scd_bao_put VALUE — the team writes VALUE to the key its secrets-store
# configuration names (secret/e2e/api-token).
scd_bao_put() { scd_bao kv put secret/e2e/api-token "value=$1" >/dev/null || sc_fail "writing secret/e2e/api-token to OpenBao failed"; }

# scd_data_platform [--cnpg] [--no-node-agent] — the operators the data
# offerings' adapters run on, as their setup steps name them, in the cluster
# SCD_K reaches: CloudNativePG (--cnpg; the hub install already runs it),
# External Secrets Operator, OpenBao in dev mode with its Kubernetes auth
# method and a read policy, an S3 store (SeaweedFS) for Velero's backups in
# velero, Velero with that store as its default backup storage location
# and, unless --no-node-agent, its node agent for file copies; and the compose
# role. A virtual cluster runs no node agent: it has no host paths of its own.
scd_data_platform() {
  local cnpg="" agent=true a
  for a in "$@"; do case "$a" in --cnpg) cnpg=1 ;; --no-node-agent) agent=false ;; esac; done
  if [ -n "$cnpg" ]; then
    infra "install CloudNativePG" scd_k apply --server-side -f "$CNPG_MANIFEST" >/dev/null
    infra "roll out CloudNativePG" scd_k -n cnpg-system rollout status deploy/cnpg-controller-manager --timeout=300s
  fi
  infra "install External Secrets Operator" scd_helm install external-secrets external-secrets --repo https://charts.external-secrets.io \
    --version "$SCD_ESO_VERSION" -n external-secrets --create-namespace --wait --timeout 600s
  infra "install OpenBao" scd_helm install openbao openbao --repo https://openbao.github.io/openbao-helm --version "$SCD_OPENBAO_VERSION" \
    -n openbao --create-namespace --set server.dev.enabled=true --set server.dev.devRootToken=root --set injector.enabled=false \
    --wait --timeout 600s
  eventually 60 scd_k -n openbao wait --for=condition=Ready pod/openbao-0 --timeout=10s >/dev/null || sc_fail "OpenBao never read Ready"
  scd_bao auth list -format=json | jq -e 'has("kubernetes/")' >/dev/null 2>&1 || scd_bao auth enable kubernetes >/dev/null \
    || sc_fail "OpenBao did not enable its Kubernetes auth method"
  # The API server OpenBao reviews tokens with is the one its own pod reads.
  # shellcheck disable=SC2016  # expanded in the pod
  scd_k -n openbao exec openbao-0 -- sh -c 'BAO_ADDR=http://127.0.0.1:8200 BAO_TOKEN=root bao write auth/kubernetes/config kubernetes_host="https://$KUBERNETES_SERVICE_HOST:$KUBERNETES_SERVICE_PORT"' >/dev/null \
    || sc_fail "OpenBao did not take its Kubernetes auth configuration"
  printf 'path "secret/data/e2e/*" { capabilities = ["read"] }\n' |
    scd_k -n openbao exec -i openbao-0 -- env BAO_ADDR=http://127.0.0.1:8200 BAO_TOKEN=root bao policy write e2e-read - >/dev/null \
    || sc_fail "OpenBao refused the policy e2e-read"
  scd_velero_store
  scd_velero "$agent"
  scd_compose_rbac | scd_k apply -f - >/dev/null || sc_fail "granting Crossplane the data Compositions' kinds failed"
  pass "External Secrets Operator, OpenBao, Velero ($SCD_VELERO_VERSION) with the in-cluster store${cnpg:+ and CloudNativePG} run"
}

# The in-cluster object store Velero writes to: one SeaweedFS server in
# velero serving the S3 API on velero-store:8333, its one identity velero,
# and the bucket velero created on start (as the bucket adapter does it).
SCD_STORE_URL=http://velero-store.velero.svc:8333
scd_velero_store() {
  scd_k create namespace velero --dry-run=client -o yaml | scd_k apply -f - >/dev/null
  scd_k apply -f - >/dev/null <<YAML || sc_fail "creating Velero's object store failed"
apiVersion: v1
kind: Secret
metadata: {name: velero-store-client, namespace: velero}
stringData: {AWS_ACCESS_KEY_ID: velero, AWS_SECRET_ACCESS_KEY: velero-e2e-store, AWS_ENDPOINT_URL: "$SCD_STORE_URL", AWS_DEFAULT_REGION: us-east-1}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: velero-store, namespace: velero}
data:
  s3.json: '{"identities":[{"name":"velero","credentials":[{"accessKey":"velero","secretKey":"velero-e2e-store"}],"actions":["Read","Write","List","Tagging","Admin"]}]}'
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: velero-store, namespace: velero}
spec:
  replicas: 1
  selector: {matchLabels: {app: velero-store}}
  template:
    metadata: {labels: {app: velero-store}}
    spec:
      containers:
        - name: seaweedfs
          image: $SCD_WEED_IMG
          args: [server, -dir=/data, -volume.max=0, -s3, -s3.port=8333, -s3.config=/etc/seaweedfs/s3.json]
          ports: [{name: s3, containerPort: 8333}]
          readinessProbe: {tcpSocket: {port: s3}}
          lifecycle:
            postStart:
              exec:
                command: [sh, -c, 'for i in \$(seq 1 60); do echo s3.bucket.list | weed shell -master=localhost:9333 2>/dev/null | grep -qw velero && exit 0; echo "s3.bucket.create -name velero" | weed shell -master=localhost:9333 >/dev/null 2>&1; sleep 2; done; exit 1']
          volumeMounts: [{name: data, mountPath: /data}, {name: config, mountPath: /etc/seaweedfs, readOnly: true}]
      volumes: [{name: data, emptyDir: {}}, {name: config, configMap: {name: velero-store}}]
---
apiVersion: v1
kind: Service
metadata: {name: velero-store, namespace: velero}
spec: {selector: {app: velero-store}, ports: [{name: s3, port: 8333, targetPort: s3}]}
YAML
  infra "roll out Velero's object store" scd_k -n velero rollout status deploy/velero-store --timeout=300s
}

# scd_velero NODE_AGENT — Velero in velero, its default backup storage
# location the in-cluster store, no volume snapshot location (a kind node has
# no snapshot driver) and its node agent when NODE_AGENT is true.
scd_velero() {
  local values
  values="$(mktemp)"
  cat > "$values" <<YAML
upgradeCRDs: false
deployNodeAgent: $1
snapshotsEnabled: false
initContainers:
  - name: velero-plugin-for-aws
    image: $SCD_VELERO_AWS_IMG
    volumeMounts: [{mountPath: /target, name: plugins}]
credentials:
  useSecret: true
  secretContents:
    cloud: |
      [default]
      aws_access_key_id=velero
      aws_secret_access_key=velero-e2e-store
configuration:
  backupStorageLocation:
    - name: default
      provider: aws
      bucket: velero
      default: true
      config: {region: us-east-1, s3ForcePathStyle: "true", s3Url: "$SCD_STORE_URL"}
  volumeSnapshotLocation: []
YAML
  infra "install Velero" scd_helm install velero velero --repo https://vmware-tanzu.github.io/helm-charts --version "$SCD_VELERO_VERSION" \
    -n velero -f "$values" --wait --timeout 600s
  bsl_available() { [ "$(scd_k -n velero get backupstoragelocations.velero.io default -o jsonpath='{.status.phase}' 2>/dev/null)" = Available ]; }
  eventually 100 bsl_available || sc_fail "Velero's backup storage location default never read Available: $(scd_k -n velero get backupstoragelocations.velero.io -o yaml 2>&1 | tail -20)"
}

# --- what the team requests --------------------------------------------------------

# scd_configurations — the configurations a team gives a service for the six
# data offerings, as a contract's configurations list: each at the boundary
# its schema allows where that keeps the check cheap (the smallest volume,
# memory and quota, the shortest retention and refresh), its defaults
# elsewhere. The values are the same in every environment.
scd_configurations() {
  cat <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17", storageGi: 1}}
  - {name: cache, ref: "$(ref cache)", configuration: provisioning, required: true, values: {memoryMiB: 64, evictionPolicy: noeviction}}
  - {name: jobs, ref: "$(ref queue)", configuration: provisioning, required: true, values: {retentionHours: 168, maxMessageKiB: 64}}
  - {name: objects, ref: "$(ref bucket)", configuration: provisioning, required: true, values: {quotaGi: 1}}
  - {name: backups, ref: "$(ref backup)", configuration: provisioning, required: true, values: {storageLocation: default, method: fileCopy, schedule: "0 3 * * *", retentionDays: 1}}
  - {name: secrets, ref: "$(ref secrets-store)", configuration: provisioning, required: true, values: {serviceAccountName: default, entries: [{name: API_TOKEN, remoteRef: e2e/api-token}], refreshMinutes: 1}}
YAML
}

# scd_env_from SVC ENV — the outputs the service's workload reads, as
# SC_ENV_FROM: each connection Secret and the queue's ConfigMap.
scd_env_from() {
  local x="$1-%s-$2"
  # shellcheck disable=SC2059  # x is the name pattern
  printf "secret:$x-app secret:$x-valkey-auth configmap:$x-nats secret:$x-s3 secret:$x-secrets" database cache jobs objects secrets
}

# --- outputs -------------------------------------------------------------------------

# scd_keys NS KIND NAME KEY... — the Secret or ConfigMap NAME in NS holds
# every KEY, each non-empty.
scd_keys() {
  local ns="$1" kind="$2" name="$3" k data
  shift 3
  data="$(scd_k -n "$ns" get "$kind" "$name" -o json 2>/dev/null | jq -c '.data // {}')" || data=''
  [ -n "$data" ] || sc_fail "the $kind $ns/$name the service reads does not exist"
  for k in "$@"; do
    jq -e --arg k "$k" '(.[$k] // "") != ""' <<<"$data" >/dev/null || sc_fail "the $kind $ns/$name holds no $k: it holds $(jq -c 'keys' <<<"$data")"
  done
}
# scd_status NS PLURAL XR PATH — a status field of the composite.
scd_status() { scd_k -n "$1" get "$2.$GROUP" "$3" -o json 2>/dev/null | jq -r ".status.$4 // empty"; }

# scd_outputs OFFERING NS XR — the outputs OFFERING declares reach the
# service: the composite's status names the Secret (or the queue's
# ConfigMap, or backup's Schedule) and it holds the keys the adapter's
# producers file and its interface declare.
scd_outputs() {
  local o="$1" ns="$2" xr="$3" got
  case "$o" in
    postgresql)
      got="$(scd_status "$ns" postgresqls "$xr" secretName)"
      [ "$got" = "$xr-app" ] || sc_fail "the PostgreSQL status names the Secret '$got', want $xr-app"
      scd_keys "$ns" secret "$got" uri host port dbname user password ;;
    cache)
      got="$(scd_status "$ns" caches "$xr" passwordSecretName)"
      [ "$got" = "$xr-valkey-auth" ] || sc_fail "the Cache status names the Secret '$got', want $xr-valkey-auth"
      [ "$(scd_status "$ns" caches "$xr" host)" = "$xr.$ns.svc" ] || sc_fail "the Cache status names the host '$(scd_status "$ns" caches "$xr" host)', want $xr.$ns.svc"
      scd_keys "$ns" secret "$got" password ;;
    queue)
      got="$(scd_status "$ns" queues "$xr" configMapName)"
      [ "$got" = "$xr-nats" ] || sc_fail "the Queue status names the ConfigMap '$got', want $xr-nats"
      scd_keys "$ns" configmap "$got" NATS_URL NATS_STREAM NATS_SUBJECTS ;;
    bucket)
      got="$(scd_status "$ns" buckets "$xr" secretName)"
      [ "$got" = "$xr-s3" ] || sc_fail "the Bucket status names the Secret '$got', want $xr-s3"
      scd_keys "$ns" secret "$got" AWS_ENDPOINT_URL BUCKET AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY ;;
    backup)
      got="$(scd_status "$ns" backups "$xr" schedule)"
      [ "$got" = "velero/$ns-$xr" ] || sc_fail "the Backup status names the Schedule '$got', want velero/$ns-$xr"
      [ "$(scd_status "$ns" backups "$xr" phase)" = Enabled ] || sc_fail "the Backup status reads phase '$(scd_status "$ns" backups "$xr" phase)', want Enabled" ;;
    secrets-store)
      got="$(scd_status "$ns" secretsstores "$xr" secretName)"
      [ "$got" = "$xr-secrets" ] || sc_fail "the SecretsStore status names the Secret '$got', want $xr-secrets"
      scd_keys "$ns" secret "$got" API_TOKEN ;;
    *) sc_fail "no outputs check for $o" ;;
  esac
}

# --- the data path ---------------------------------------------------------------

# scd_pod NS NAME IMAGE ENV_FROM SCRIPT — run SCRIPT (sh -c) once in a pod
# NAME of NS from IMAGE, reading ENV_FROM (space separated secret:NAME and
# configmap:NAME, read whole), and print its log; a pod that fails, or does
# not finish within five minutes, fails with its log. The pod runs in the
# namespace the offering serves, which its NetworkPolicy admits.
scd_pod() {
  local ns="$1" name="$2" image="$3" envfrom="$4" script="$5" e from='[]' phase=""
  for e in $envfrom; do
    case "$e" in
      secret:*) from="$(jq -c --arg n "${e#secret:}" '. + [{secretRef: {name: $n}}]' <<<"$from")" ;;
      configmap:*) from="$(jq -c --arg n "${e#configmap:}" '. + [{configMapRef: {name: $n}}]' <<<"$from")" ;;
      *) sc_fail "ENV_FROM entry $e is neither secret:NAME nor configmap:NAME" ;;
    esac
  done
  scd_k -n "$ns" delete pod "$name" --ignore-not-found --wait=true >/dev/null 2>&1 || true
  jq -n --arg n "$name" --arg ns "$ns" --arg i "$image" --arg s "$script" --argjson f "$from" '{
    apiVersion: "v1", kind: "Pod", metadata: {name: $n, namespace: $ns, labels: {"e2e.pacto.trianalab.io/data-path": "true"}},
    spec: {restartPolicy: "Never", automountServiceAccountToken: false,
      containers: [{name: "check", image: $i, command: ["sh", "-c", $s], envFrom: $f}]}}' | scd_k apply -f - >/dev/null \
    || sc_fail "creating the data-path pod $ns/$name failed"
  finished() { phase="$(scd_k -n "$ns" get pod "$name" -o jsonpath='{.status.phase}' 2>/dev/null)"; [ "$phase" = Succeeded ] || [ "$phase" = Failed ]; }
  eventually 100 finished || sc_fail "the data-path pod $ns/$name never finished ($phase): $(scd_k -n "$ns" describe pod "$name" 2>&1 | tail -20)"
  [ "$phase" = Succeeded ] || sc_fail "the data-path pod $ns/$name failed: $(scd_k -n "$ns" logs "$name" 2>&1 | tail -40)"
  scd_k -n "$ns" logs "$name" 2>&1
  scd_k -n "$ns" delete pod "$name" --wait=false >/dev/null 2>&1 || true
}

# scd_token — a value no earlier run or environment wrote.
scd_token() { echo "e2e-$(date +%s)-$RANDOM$RANDOM"; }

# scd_check_postgresql NS XR — connect with the uri of the connection
# Secret, write a row and read it back.
scd_check_postgresql() {
  local t out
  t="$(scd_token)"
  out="$(scd_pod "$1" "dp-${2:0:40}" "$SCD_PG_IMG" "secret:$2-app" \
    "set -e; psql \"\$uri\" -v ON_ERROR_STOP=1 -qAtc \"CREATE TABLE IF NOT EXISTS e2e (k text PRIMARY KEY, v text); INSERT INTO e2e VALUES ('$t', '$t'); SELECT v FROM e2e WHERE k = '$t';\"")"
  grep -qx "$t" <<<"$out" || sc_fail "postgresql $1/$2 did not read back the row it wrote: $out"
  echo "  postgresql $1/$2: wrote and read back $t"
}

# scd_check_cache NS XR — authenticate as default with the password of the
# connection Secret, SET a key and GET it back.
scd_check_cache() {
  local t out
  t="$(scd_token)"
  out="$(scd_pod "$1" "dp-${2:0:40}" "$SCD_VALKEY_IMG" "secret:$2-valkey-auth" \
    "set -e; c() { valkey-cli -h $2.$1.svc -p 6379 --user default --pass \"\$password\" --no-auth-warning \"\$@\"; }; c SET e2e $t; c GET e2e")"
  grep -qx "$t" <<<"$out" || sc_fail "cache $1/$2 did not GET back the value it SET: $out"
  echo "  cache $1/$2: SET and GET $t"
}

# scd_check_queue NS XR — publish a message on the stream's subjects from the
# ConfigMap the service reads, and consume it through a new durable pull
# consumer that acknowledges it.
scd_check_queue() {
  local t c out
  t="$(scd_token)" c="e2e$RANDOM"
  out="$(scd_pod "$1" "dp-${2:0:40}" "$SCD_NATSBOX_IMG" "configmap:$2-nats" \
    "set -e; n() { nats --server \"\$NATS_URL\" \"\$@\"; }; n pub \"\$NATS_STREAM.e2e\" $t
     n consumer add \"\$NATS_STREAM\" $c --pull --deliver=all --ack=explicit --filter \"\$NATS_STREAM.e2e\" --defaults >/dev/null
     n consumer next \"\$NATS_STREAM\" $c --count=1 --ack --raw")"
  grep -q "$t" <<<"$out" || sc_fail "queue $1/$2 did not deliver the message it took: $out"
  echo "  queue $1/$2: published and consumed $t"
}

# scd_check_bucket NS XR — with the endpoint and credentials of the
# connection Secret: put an object, list the bucket and get the object back.
scd_check_bucket() {
  local t out
  t="$(scd_token)"
  out="$(scd_pod "$1" "dp-${2:0:40}" "$SCD_AWSCLI_IMG" "secret:$2-s3" \
    "set -e; export AWS_DEFAULT_REGION=us-east-1; aws configure set default.s3.addressing_style path
     echo $t | aws s3 cp - \"s3://\$BUCKET/e2e/$t\"; echo LIST; aws s3 ls \"s3://\$BUCKET/e2e/\"; echo GET; aws s3 cp \"s3://\$BUCKET/e2e/$t\" -")"
  sed -n '/^LIST$/,/^GET$/p' <<<"$out" | grep -q "$t" || sc_fail "bucket $1/$2 does not list the object it put: $out"
  sed -n '/^GET$/,$p' <<<"$out" | grep -qx "$t" || sc_fail "bucket $1/$2 did not get back the object it put: $out"
  echo "  bucket $1/$2: put, listed and got e2e/$t"
}

# scd_check_secrets NS XR — the team writes a new value through OpenBao's
# API; the store syncs it into the Secret the service reads within its
# refresh (one minute), and a pod of the service's namespace reads it there.
scd_check_secrets() {
  local t out
  t="$(scd_token)"
  scd_bao_put "$t"
  synced() { scd_k -n "$1" get secret "$2-secrets" -o jsonpath='{.data.API_TOKEN}' 2>/dev/null | base64 -d 2>/dev/null | grep -q "$t"; }
  eventually 60 synced "$1" "$2" || sc_fail "secrets-store $1/$2 never synced the value written to OpenBao into $2-secrets"
  # shellcheck disable=SC2016  # expanded in the pod
  out="$(scd_pod "$1" "dp-${2:0:40}" "$SCD_NATSBOX_IMG" "secret:$2-secrets" 'printf "%s\n" "$API_TOKEN"')"
  grep -q "$t" <<<"$out" || sc_fail "a pod of $1 does not read the value secrets-store $1/$2 synced: $out"
  echo "  secrets-store $1/$2: wrote $t through OpenBao and read it from $2-secrets"
}

# scd_schedule NS XR — the Velero Schedule backup composed for the Backup
# claim XR, in Velero's namespace, where Velero reads it. The claim's
# cluster-scoped XBackup composite composes it there; a Schedule found in NS
# instead was composed by a namespaced composite (Crossplane v2 composes one
# only into its own namespace), an XRD of an earlier backup package.
scd_schedule() {
  local s="$1-$2" xr
  if ! scd_k -n velero get schedules.velero.io "$s" >/dev/null 2>&1; then
    scd_k -n "$1" get schedules.velero.io "$s" >/dev/null 2>&1 \
      && sc_fail "the Velero Schedule $s landed in $1, not velero, where Velero reads it: the backup XRD is namespaced, so its composite composes only into $1"
    xr="$(scd_k -n "$1" get "backups.$GROUP" "$2" -o jsonpath='{.spec.resourceRef.name}' 2>/dev/null)"
    sc_fail "the Backup claim $1/$2 (composite '${xr:-none bound}') composed no Velero Schedule velero/$s: $(scd_k get "xbackups.$GROUP" "${xr:-none}" -o jsonpath='{.status.conditions}' 2>&1)"
  fi
  echo "$s"
}

# scd_backup_now NS XR [VOLUMES] — a Velero Backup of the Schedule
# backup composed for XR, as `velero backup create --from-schedule` makes it,
# Completed; with VOLUMES false it copies no volume (a member runs no node
# agent). Prints its name.
scd_backup_now() {
  local s b vols="${3:-true}" phase=""
  s="$(scd_schedule "$1" "$2")"
  b="$s-e2e-$(date +%s)"
  scd_k -n velero get schedules.velero.io "$s" -o json | jq --arg b "$b" --arg s "$s" --argjson v "$vols" '{
    apiVersion: "velero.io/v1", kind: "Backup", metadata: {name: $b, namespace: "velero", labels: {"velero.io/schedule-name": $s}},
    spec: (.spec.template + (if $v then {} else {defaultVolumesToFsBackup: false, snapshotVolumes: false} end))}' | scd_k apply -f - >/dev/null \
    || sc_fail "creating the Velero Backup $b from $s failed"
  finished() { phase="$(scd_k -n velero get backups.velero.io "$b" -o jsonpath='{.status.phase}' 2>/dev/null)"; case "$phase" in Completed | Failed | PartiallyFailed | FailedValidation) return 0 ;; esac; return 1; }
  eventually 100 finished || sc_fail "the Velero Backup $b never finished: $(scd_k -n velero get backups.velero.io "$b" -o jsonpath='{.status}' 2>&1)"
  [ "$phase" = Completed ] || sc_fail "the Velero Backup $b of $1 ended $phase: $(scd_k -n velero get backups.velero.io "$b" -o jsonpath='{.status}' 2>&1)"
  echo "$b"
}

# scd_in_store BACKUP — the store under Velero's location holds BACKUP's
# objects (velero/backups/BACKUP/), read with the store's own client.
scd_in_store() {
  local out
  out="$(scd_pod velero "dp-store-$RANDOM" "$SCD_AWSCLI_IMG" "secret:velero-store-client" \
    "set -e; aws configure set default.s3.addressing_style path; aws s3 ls s3://velero/backups/$1/")"
  grep -q "$1" <<<"$out" || sc_fail "the in-cluster store holds nothing of the Velero Backup $1: $out"
}

# scd_check_backup_light NS XR — a backup of the namespace, its objects only,
# Completed and kept in the in-cluster store.
scd_check_backup_light() {
  local b
  b="$(scd_backup_now "$1" "$2" false)"
  scd_in_store "$b"
  echo "  backup $1/$2: $b completed and the in-cluster store holds it"
}

# scd_volume NS — the team's own volume claim e2e-volume and the pod e2e-volume
# that mounts it at /data, Running.
scd_volume() {
  scd_k -n "$1" apply -f - >/dev/null <<YAML || sc_fail "creating the volume e2e-volume in $1 failed"
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: e2e-volume, namespace: $1}
spec: {accessModes: [ReadWriteOnce], resources: {requests: {storage: 64Mi}}}
---
apiVersion: v1
kind: Pod
metadata: {name: e2e-volume, namespace: $1, labels: {app: e2e-volume}}
spec:
  containers:
    - {name: app, image: "$SCD_NATSBOX_IMG", command: [sleep, "86400"], volumeMounts: [{name: data, mountPath: /data}]}
  volumes: [{name: data, persistentVolumeClaim: {claimName: e2e-volume}}]
YAML
  eventually 60 scd_k -n "$1" wait --for=condition=Ready pod/e2e-volume --timeout=10s >/dev/null || sc_fail "the pod e2e-volume in $1 never read Ready"
}

# scd_check_backup_restore NS XR STAGE ENV — the full path: the team writes a
# file to its own volume; a backup of the Schedule backup composed copies it
# (the node agent's file copy) into the in-cluster store; the volume and
# its pod are lost; dave proposes the restore of that backup through Pacto
# (pacto delivery propose --type restore), the restore waits for a person
# and carol approves it; the provider adapter writes spec.restore on the
# Backup claim, the Composition's Velero Restore in velero completes, the
# claim reads Ready again and the pod is back with the file it wrote. Each
# step fails naming backup, ENV and the step.
scd_check_backup_restore() {
  local ns="$1" xr="$2" stage="$3" env="$4" t b out op r
  sc_ctx backup "$env" backup
  t="$(scd_token)"
  scd_volume "$ns"
  scd_k -n "$ns" exec e2e-volume -- sh -c "echo $t > /data/token" || sc_fail "writing to the volume e2e-volume in $ns failed"
  b="$(scd_backup_now "$ns" "$xr")"
  copied() { scd_k -n velero get podvolumebackups.velero.io -l "velero.io/backup-name=$b" -o json | jq -e 'any(.items[]; .spec.pod.name == "e2e-volume" and .status.phase == "Completed")' >/dev/null; }
  copied || sc_fail "the Velero Backup $b copied no file of the volume e2e-volume: $(scd_k -n velero get podvolumebackups.velero.io -l "velero.io/backup-name=$b" -o json | jq -c '[.items[] | {pod: .spec.pod.name, phase: .status.phase, message: .status.message}]')"
  scd_in_store "$b"
  pass "backup $ns/$xr: $b copied the volume e2e-volume into the in-cluster store"
  sc_ctx backup "$env" lose-volume
  scd_k -n "$ns" delete pod e2e-volume --wait=true >/dev/null || sc_fail "deleting the pod e2e-volume in $ns failed"
  scd_k -n "$ns" delete pvc e2e-volume --wait=true >/dev/null || sc_fail "deleting the volume claim e2e-volume in $ns failed"
  sc_ctx backup "$env" propose-restore
  APP_NS="$ns" approver dave
  out="$(reg env KUBECONFIG="$(person dave "$ns")" "$PACTO" delivery propose -n "$ns" --stage "$stage" --type restore --configuration backups \
    --snapshot "$b" --reason "restore the volume the kind run lost" --output-format json 2>&1)" || sc_fail "dave could not propose the restore of $b: $out"
  op="$(jq -r '.operation.metadata.name // empty' <<<"$out")"
  [ -n "$op" ] || sc_fail "proposing the restore of $b named no Operation: $out"
  sc_ctx backup "$env" approve-restore
  APP_NS="$ns" settle "$op" || sc_fail "the restore $ns/$op never concluded: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
  [[ "$(outcome "$ns" "$op")" == Succeeded/* ]] || sc_fail "the restore $ns/$op concluded $(outcome "$ns" "$op"): $(field "$ns" "$op" reason)"
  # A restore into the namespace replaces what runs there: it ran only once a person approved it.
  scd_k -n "$ns" get operation "$op" -o json | jq -e '[.status.approvals[]? | select(.by == "carol" and .decision == "approve")] | length > 0' >/dev/null \
    || sc_fail "the restore $ns/$op ran with no approval by carol: approvals $(scd_k -n "$ns" get operation "$op" -o jsonpath='{.status.approvals}' 2>&1)"
  sc_ctx backup "$env" restore
  restored() { r="$(scd_status "$ns" backups "$xr" restore)"; [ -n "$r" ] && [ "$(scd_k -n velero get restores.velero.io "${r#velero/}" -o jsonpath='{.status.phase}' 2>/dev/null)" = Completed ]; }
  eventually 100 restored || sc_fail "the Velero Restore of $b never completed: the Backup claim's status.restore '${r:-}', $(scd_k -n velero get restores.velero.io -o json 2>&1 | jq -c '[.items[] | {n: .metadata.name, phase: .status.phase, errors: .status.errors, warnings: .status.warnings}]')"
  ready_again() { scd_k -n "$ns" get "backups.$GROUP" "$xr" -o json 2>/dev/null | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null; }
  eventually 60 ready_again || sc_fail "the Backup claim $ns/$xr never read Ready again after its restore $r: $(scd_k -n "$ns" get "backups.$GROUP" "$xr" -o jsonpath='{.status.conditions}' 2>&1)"
  eventually 60 scd_k -n "$ns" wait --for=condition=Ready pod/e2e-volume --timeout=10s >/dev/null || sc_fail "the restored pod e2e-volume in $ns never read Ready"
  out="$(scd_k -n "$ns" exec e2e-volume -- cat /data/token 2>&1)"
  [ "$out" = "$t" ] || sc_fail "the restored volume e2e-volume holds '$out', want $t"
  scd_k -n "$ns" delete pod e2e-volume --wait=false >/dev/null 2>&1; scd_k -n "$ns" delete pvc e2e-volume --wait=false >/dev/null 2>&1
  pass "restore $ns/$op (dave proposed, carol approved): $r brought back e2e-volume holding $t"
}

# scd_data_path OFFERING NS XR [LEVEL] — the data-path check of OFFERING:
# full (the default) or light. Only backup has a lighter form (a backup of
# the namespace's objects, kept in the store); every other check is cheap,
# so it runs whole in every environment.
scd_data_path() {
  case "$1" in
    postgresql) scd_check_postgresql "$2" "$3" ;;
    cache) scd_check_cache "$2" "$3" ;;
    queue) scd_check_queue "$2" "$3" ;;
    bucket) scd_check_bucket "$2" "$3" ;;
    secrets-store) scd_check_secrets "$2" "$3" ;;
    backup) scd_check_backup_light "$2" "$3" ;; # the full path needs a Stage: scd_check_backup_restore
    *) sc_fail "no data-path check for $1" ;;
  esac
}

# scd_ready ENV_KIND NS SVC ENV — every data composite of SVC in ENV reads
# Ready within its offering's budget in ENV_KIND, and gives the service its
# outputs.
scd_ready() {
  local kind="$1" ns="$2" svc="$3" env="$4" row o cfg plural xr
  for row in "${SCD_ROWS[@]}"; do
    IFS=: read -r o cfg plural <<<"$row"
    xr="$(sc_xr_name "$svc" "$cfg" "$env")"
    sc_ctx "$o" "$env" ready
    xr_ready_here() { scd_k -n "$ns" get "$plural.$GROUP" "$xr" -o json 2>/dev/null | jq -e 'any(.status.conditions[]?; .type == "Ready" and .status == "True")' >/dev/null 2>&1; }
    sc_ready_within "$o" "$kind" xr_ready_here
    sc_ctx "$o" "$env" outputs
    scd_outputs "$o" "$ns" "$xr"
  done
  pass "the six data composites of $svc in $env ($kind) read Ready and give $svc their outputs"
}

# scd_data_paths NS SVC ENV LEVEL [STAGE] — the data-path check of every data
# offering of SVC in ENV; with LEVEL full and a STAGE, backup runs the full
# backup and restore through that Stage.
scd_data_paths() {
  local ns="$1" svc="$2" env="$3" level="$4" stage="${5:-}" row o cfg plural xr
  for row in "${SCD_ROWS[@]}"; do
    IFS=: read -r o cfg plural <<<"$row"
    xr="$(sc_xr_name "$svc" "$cfg" "$env")"
    sc_ctx "$o" "$env" data-path
    if [ "$o" = backup ] && [ "$level" = full ] && [ -n "$stage" ]; then
      scd_check_backup_restore "$ns" "$xr" "$stage" "$env"
    else
      scd_data_path "$o" "$ns" "$xr"
    fi
  done
  pass "the data path of postgresql, cache, queue, bucket, backup and secrets-store works for $svc in $env ($level)"
}

# scd_outputs_gone NS SVC ENV — after a retire, nothing the service read is
# left of an offering whose delete removes it: secrets-store's synced Secret
# (owned by its ExternalSecret, so it carries no Pacto label) and backup's
# Schedule. Stateful offerings keep their data by design (sc_retired).
scd_outputs_gone() {
  local s
  s="$1-$(sc_xr_name "$2" backups "$3")"
  gone() { ! scd_k -n "$1" get secret "$(sc_xr_name "$2" secrets "$3")-secrets" >/dev/null 2>&1 \
    && ! scd_k -n velero get schedules.velero.io "$s" >/dev/null 2>&1 && ! scd_k -n "$1" get schedules.velero.io "$s" >/dev/null 2>&1; }
  eventually 60 gone "$@" || sc_fail "the retire of $2 in $3 left the secrets-store Secret or the backup Schedule $s"
}
