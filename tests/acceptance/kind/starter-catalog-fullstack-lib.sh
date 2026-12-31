#!/usr/bin/env bash
# The full-stack scenario of the starter catalog (#452 Lane J): everything
# together in one environment. The platform pieces the catalog runs on come
# up (gateway, certificate issuer, DNS, observability collector, secrets
# store, backup); orders is started from the http-postgres golden path with
# the Go skeleton and extended to also request a cache (valkey) and a queue,
# then an HTTPS route with its certificate, telemetry and a backup schedule;
# it is built, published, promoted staging -> production through the ladder,
# and a real HTTPS request through the gateway proves the database write, the
# cache, the queue publish and the trace; a backup is taken and restored; an
# agent's kubectl edit is recorded outside a plan; then orders is retired and
# nothing of it is left.
#
# Every helper runs against the cluster KUBECONFIG names, so the same body
# runs on the hub's own environments (starter-catalog-fullstack.sh), inside
# a vcluster environment the environment offering produced
# (environment-offerings.sh, phase fullstack) and inside a joined member
# cluster (starter-catalog-fullstack.sh, SC_FULLSTACK_ENV=member). Source it
# after lib.sh, delivery-lib.sh, idp-catalog-lib.sh, agent-lib.sh,
# starter-catalog-lib.sh and starter-catalog-data-lib.sh, with
# idp_starter_install and starter_catalog_import done on the hub.
#
# FS_ENV_KIND names the environment kind the time-to-Ready budgets read
# (hub, vcluster or member); FS_STAGING_NS and FS_PROD_NS the namespaces of
# staging and production; FS_NODE_AGENT is false where Velero runs no node
# agent (a virtual cluster), so the backup copies objects only; FS_KIND_CLUSTER
# is the kind cluster the service's image is loaded into (default CLUSTER, the
# hub, whose nodes a virtual cluster's pods run on).

# The waits name local predicates eventually and always run (SC2329).
# shellcheck disable=SC2329

FS_SVC=orders
FS_ENV_KIND="${FS_ENV_KIND:-hub}"
FS_STAGING_NS="${FS_STAGING_NS:-$APP_NS}"
FS_PROD_NS="${FS_PROD_NS:-$SC_PROD_NS}"
FS_NODE_AGENT="${FS_NODE_AGENT:-true}"
FS_HOST="$FS_SVC.$DOMAIN"
# fs_host ENV — the public host of orders in ENV: production serves FS_HOST,
# staging its own name, set in its environment file (route.host and tls.host
# are tunable). The class pacto merges every Gateway into one proxy, so a
# second environment serving the same host would read HostClaimed.
fs_host() { if [ "$1" = production ]; then echo "$FS_HOST"; else echo "$FS_SVC-$1.$DOMAIN"; fi; }
FS_AGENT=system:serviceaccount:agents:deployer
FS_OTEL_OPERATOR_VERSION="${FS_OTEL_OPERATOR_VERSION:-0.131.0}"
FS_CURL_IMG=docker.io/curlimages/curl:8.11.1@sha256:c1fe1679c34d9784c1b0d1e5f62ac0a79fca01fb6377cdd33e90473c6f9f9a69
# The bare version's server: netexec answers /healthz on 8080 with no output,
# so the Pacto still observes the health capability the contract declares.
FS_BARE_IMG=registry.k8s.io/e2e-test-images/agnhost:2.53@sha256:99c6b4bb4a1e1df3f0b3752168c89358794d02258ebebc26bf21c29399011a85
# fs_ns ENV — the namespace an environment of orders runs in.
fs_ns() { case "$1" in staging) echo "$FS_STAGING_NS" ;; production) echo "$FS_PROD_NS" ;; *) sc_fail "no namespace for environment $1" ;; esac; }
# FS_ROWS lists orders' configurations as CONFIGURATION:OFFERING:PLURAL.
FS_ROWS=(database:postgresql:postgresqls backups:bucket:buckets cache:cache:caches queue:queue:queues
  route:http-route:routes tls:certificate:tlscertificates telemetry:observability:observabilities snapshots:backup:backups)
# FS_CONFIGURATIONS are the Configurations of orders' offerings and the
# adapter each binds, as the catalog plan names them: what a member applies
# (member_catalog, environment-lib.sh).
# shellcheck disable=SC2034  # read by the scenarios that run fs_run in a member
FS_CONFIGURATIONS="postgresql postgresql-cloudnativepg bucket bucket-seaweedfs cache cache-valkey queue queue-nats-jetstream
  http-route http-route-gateway-api certificate certificate-cert-manager observability observability-otel-collector backup backup-velero"

# --- the platform pieces -----------------------------------------------------------

# fs_platform [--cnpg] — what the platform team runs in the environment's
# cluster beside the Pacto chart's gateway and cert-manager: the data
# operators (scd_data_platform: External Secrets Operator, OpenBao, Velero
# with its store, CloudNativePG with --cnpg), the OpenTelemetry Operator
# (observability), the run's ClusterIssuer e2e-ca, the DNS publisher and the
# compose roles. The hub's ClusterIssuer and compose role come from
# idp_starter_platform; a produced cluster gets them here.
fs_platform() {
  sc_ctx platform "$FS_ENV_KIND" pieces
  local agent=()
  [ "$FS_NODE_AGENT" = true ] || agent=(--no-node-agent)
  scd_data_platform "$@" "${agent[@]}"
  infra "install the OpenTelemetry Operator" helm install opentelemetry-operator opentelemetry-operator \
    --repo https://open-telemetry.github.io/opentelemetry-helm-charts --version "$FS_OTEL_OPERATOR_VERSION" \
    -n opentelemetry-operator-system --create-namespace --set manager.collectorImage.repository=otel/opentelemetry-collector-contrib \
    --set-json 'manager.extraArgs=["--labels-filter=pacto.trianalab.io/service","--labels-filter=to.pacto.trianalab.io/*"]' \
    --wait --timeout 600s
  kubectl get crd opentelemetrycollectors.opentelemetry.io instrumentations.opentelemetry.io >/dev/null \
    || sc_fail "the OpenTelemetry Operator serves no OpenTelemetryCollector or Instrumentation"
  if ! kubectl get clusterissuers.cert-manager.io e2e-ca >/dev/null 2>&1; then
    kubectl -n cert-manager create secret tls e2e-ca-issuer --cert="$KEYS/e2e-ca.crt" --key="$KEYS/e2e-ca.key" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    eventually 60 kubectl apply -f - >/dev/null <<'YAML' || sc_fail "cert-manager never accepted the ClusterIssuer e2e-ca"
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata: {name: e2e-ca}
spec: {ca: {secretName: e2e-ca-issuer}}
YAML
  fi
  eventually 60 issuer_ready || sc_fail "the ClusterIssuer e2e-ca is not Ready"
  starter_compose_rbac | kubectl apply -f - >/dev/null
  # The test DNS publisher, shared with the dns-record family.
  sc_dns_platform
  local n
  for n in "$FS_STAGING_NS" "$FS_PROD_NS"; do
    kubectl create namespace "$n" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
    scd_bao_role "$n"
  done
  pass "in $FS_ENV_KIND: the data operators, the OpenTelemetry Operator $FS_OTEL_OPERATOR_VERSION, the ClusterIssuer e2e-ca and the DNS publisher run"
}

# --- the service ----------------------------------------------------------------------

# fs_values — orders' configurations: the golden path's database and backups,
# then a cache and a queue, a public route with its certificate, telemetry
# and a backup schedule of its namespace. Every value is in the offering's
# schema; the telemetry backend is never reached (the collector's receiver
# is what the trace check reads).
fs_values() {
  local method=fileCopy
  [ "$FS_NODE_AGENT" = true ] || method=databaseNative
  cat <<YAML
configurations:
  - {name: database, ref: "$(ref postgresql)", configuration: provisioning, required: true, values: {class: small, version: "17", backupBucket: backups}}
  - {name: backups, ref: "$(ref bucket)", configuration: provisioning, required: true, values: {quotaGi: 1}}
  - {name: cache, ref: "$(ref cache)", configuration: provisioning, required: true, values: {memoryMiB: 64}}
  - {name: queue, ref: "$(ref queue)", configuration: provisioning, required: true, values: {retentionHours: 168, maxMessageKiB: 64}}
  - {name: route, ref: "$(ref http-route)", configuration: provisioning, required: true, values: {host: $FS_HOST, visibility: public, tls: {certificate: tls}}}
  - {name: tls, ref: "$(ref certificate)", configuration: provisioning, required: true, values: {host: $FS_HOST, issuer: e2e-ca}}
  - {name: telemetry, ref: "$(ref observability)", configuration: provisioning, required: true, values: {endpoint: "https://otlp.$DOMAIN", samplingRatio: 1}}
  - {name: snapshots, ref: "$(ref backup)", configuration: provisioning, required: true, values: {storageLocation: default, method: $method, schedule: "0 3 * * *", retentionDays: 1}}
YAML
}

# fs_image DIR — build the service in DIR (the Go skeleton with the
# full-stack extension) for the kind node's architecture with its own go.mod
# and go.sum, and load it into the cluster as FS_IMAGE: a static binary on an
# empty image, so nothing is pulled.
fs_image() {
  local arch
  arch="$(docker version -f '{{.Server.Arch}}')" || sc_fail "docker reports no server architecture"
  # The binary is orders.bin: the extension's package lives in orders/, so
  # -o orders would write into that folder.
  (cd "$1" && GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o orders.bin .) \
    || sc_fail "the extended skeleton in $1 does not build"
  printf 'FROM scratch\nCOPY orders.bin /orders\nUSER 65532\nENTRYPOINT ["/orders"]\n' > "$1/Dockerfile.e2e"
  FS_IMAGE="localhost:5001/e2e-orders:$(cksum < "$1/orders.bin" | cut -d' ' -f1)"
  infra "build $FS_IMAGE" docker build -q -f "$1/Dockerfile.e2e" -t "$FS_IMAGE" "$1" >/dev/null
  CLUSTER="${FS_KIND_CLUSTER:-$CLUSTER}" infra "load $FS_IMAGE" load_images "$FS_IMAGE"
}

# fs_create — pacto init orders --from http-postgres --language go with
# fs_values, extended as a team extends it once it also asks for a cache and a
# queue: the skeleton's main.go (its /healthz and items on PostgreSQL) stays,
# and the extension in tests/acceptance/kind/fullstack adds POST /orders
# (orders/, and wire.go, which stores each order through the skeleton's
# database pool); built and loaded; orders 0.1.0 published. Sets FS_DIR.
fs_create() {
  sc_ctx http-postgres "$FS_ENV_KIND" create
  # production's readiness gate admits what meets the minScore (sc_readiness).
  { fs_values; sc_readiness; } > "$WORK/orders.yaml"
  # sc_create, with each environment's file naming its own host before the
  # bundle is pushed (fs_host).
  [ -f "$WORK/paths-trust.yaml" ] || golden_path_trust
  FS_DIR="$(PATH_REF="$(ref http-postgres)" create "$FS_SVC" 0.1.0 "$WORK/orders.yaml")"
  local e
  for e in staging production; do
    printf 'route:\n  host: %s\ntls:\n  host: %s\n' "$(fs_host "$e")" "$(fs_host "$e")" >> "$FS_DIR/environments/$e.yaml"
  done
  # shellcheck disable=SC2034  # SC_C is starter-catalog-lib.sh's (sc_c)
  SC_C["$FS_SVC:0.1.0"]="oci://$REG_HOST/acme/$FS_SVC@$(bundle "$FS_DIR" "$FS_SVC:0.1.0")"
  if [ ! -f "$FS_DIR/main.go" ] || [ ! -f "$FS_DIR/go.sum" ] || ! grep -q '^module example.com/service$' "$FS_DIR/go.mod"; then
    sc_fail "pacto init --language go wrote no Go skeleton in $FS_DIR"
  fi
  grep -q 'skeleton: go' "$FS_DIR/pacto.yaml" || sc_fail "the contract records no Go skeleton: $(cat "$FS_DIR/pacto.yaml")"
  mkdir -p "$FS_DIR/orders"
  cp "$_PACTO_ROOT/tests/acceptance/kind/fullstack/orders/orders.go" "$FS_DIR/orders/orders.go"
  cp "$_PACTO_ROOT/tests/acceptance/kind/fullstack/wire.go.txt" "$FS_DIR/wire.go"
  fs_image "$FS_DIR"
  local n
  # Each entry of configurations starts a list item, whichever key Pacto writes first.
  n="$(awk '/^configurations:/ { c = 1; next } c && /^[a-z]/ { c = 0 } c && /^  - / { n++ } END { print n + 0 }' "$FS_DIR/pacto.yaml")"
  [ "$n" = "${#FS_ROWS[@]}" ] || sc_fail "orders 0.1.0 holds $n configurations, want ${#FS_ROWS[@]}: $(cat "$FS_DIR/pacto.yaml")"
  pass "orders 0.1.0 from http-postgres (Go) with a cache, a queue, a route, its certificate, telemetry and backups; image $FS_IMAGE"
}

# fs_manifests VER CONTRACT_REF IMAGE [BARE] — orders' deploy artifact as a
# tarball, one for every environment: Flux substitutes ENV and NAMESPACE
# (fs_stage), so the artifact staging verified is the one production runs.
# The harness owns the Kustomization, so Pacto patches no connection in: the
# Deployment reads each output itself, under the very names Pacto's patch
# gives (delivery.EnvName, <CONFIGURATION>_<KEY>): DATABASE_URI from the
# database's Secret, CACHE_HOST, CACHE_PORT and CACHE_PASSWORD from the
# cache's and QUEUE_NATS_URL and QUEUE_NATS_SUBJECTS from the queue's, and
# the collector's OTLP endpoint (the observability status otlpEndpoint).
# Each reference is optional: Pacto provisions for the revision that runs, so
# the pod starts before its outputs exist and fs_promoted starts it again
# once they do. BARE set: the image runs netexec with no output, as a version
# that asks for nothing but still answers /healthz.
fs_manifests() {
  local tree tgz env="" args=""
  [ -z "${4:-}" ] || args='
        args: [netexec, --http-port=8080]'
  tree="$(mktemp -d)"; tgz="$(mktemp -t orders.XXXXXX)"
  if [ -z "${4:-}" ]; then
    # shellcheck disable=SC2016  # Flux substitutes ENV and NAMESPACE (postBuild)
    env='
        env:
          - {name: DATABASE_URI, valueFrom: {secretKeyRef: {name: "orders-database-${ENV}-app", key: uri, optional: true}}}
          - {name: CACHE_HOST, valueFrom: {secretKeyRef: {name: "orders-cache-${ENV}-valkey-auth", key: host, optional: true}}}
          - {name: CACHE_PORT, valueFrom: {secretKeyRef: {name: "orders-cache-${ENV}-valkey-auth", key: port, optional: true}}}
          - {name: CACHE_PASSWORD, valueFrom: {secretKeyRef: {name: "orders-cache-${ENV}-valkey-auth", key: password, optional: true}}}
          - {name: QUEUE_NATS_URL, valueFrom: {secretKeyRef: {name: "orders-queue-${ENV}-nats", key: NATS_URL, optional: true}}}
          - {name: QUEUE_NATS_SUBJECTS, valueFrom: {secretKeyRef: {name: "orders-queue-${ENV}-nats", key: NATS_SUBJECTS, optional: true}}}
          - {name: OTEL_EXPORTER_OTLP_ENDPOINT, value: "http://orders-telemetry-${ENV}-collector.${NAMESPACE}.svc:4318"}'
  fi
  cat > "$tree/orders.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata:
  name: orders
  labels: {delivery.pacto.trianalab.io/environment: "\${ENV}"}
spec:
  replicas: 1
  selector: {matchLabels: {app: orders}}
  template:
    metadata: {labels: {app: orders}, annotations: {version: "$1"}}
    spec:
      containers:
      - name: orders
        image: "$3"
        imagePullPolicy: IfNotPresent
        ports: [{containerPort: 8080}]$args$env
---
apiVersion: v1
kind: Service
metadata: {name: orders}
spec:
  selector: {app: orders}
  ports: [{name: http, port: 8080, targetPort: 8080}]
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: orders, labels: {delivery.pacto.trianalab.io/environment: "\${ENV}"}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$2"}
  # The team names the Service and the port that serves the api interface,
  # so the operator observes the interface and probes /healthz on it.
  target: {serviceName: orders, workloadRef: {name: orders, kind: Deployment}, interfaceBindings: [{interface: api, servicePort: http}]}
YAML
  tar -czf "$tgz" -C "$tree" .
  echo "$tgz"
}

# fs_artifact VER [BARE] — push orders VER's deploy artifact, held at
# acme/apps/orders:held-VER until fs_release tags it; sets FS_D_<ver>.
fs_artifact() {
  local c tgz digest image="$FS_IMAGE"
  c="$(sc_c "$FS_SVC" "$1")"
  [ -n "$c" ] || sc_fail "no contract of orders $1 was published"
  [ -z "${2:-}" ] || image="$FS_BARE_IMG"
  tgz="$(fs_manifests "$1" "$c" "$image" "${2:-}")"
  digest="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$c" --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/acme/apps/$FS_SVC:held-$1" "$tgz:$FLUX_LAYER_TYPE")"
  [ -n "$digest" ] || sc_fail "pushing the deploy artifact of orders $1 resolved no digest"
  printf -v "FS_D_${1//./_}" '%s' "$digest"
}
fs_d() { local n="FS_D_${1//./_}"; echo "${!n:-}"; }

# fs_stage ENV [UPSTREAM_NS] — the delivery pointer, deployer account,
# Kustomization (substituting ENV and NAMESPACE) and the Stage orders-ENV in
# ENV's namespace. staging takes candidates from acme/apps/orders; production
# takes only what the staging Stage in UPSTREAM_NS verified
# (candidates.upstreamStage): the ladder.
fs_stage() {
  local env="$1" ns bg cands
  ns="$(fs_ns "$env")"
  cands="{registry: {repository: \"$REG_HOST/acme/apps/$FS_SVC\"}}"
  [ -z "${2:-}" ] || cands="{upstreamStage: {name: $FS_SVC-staging, namespace: $2}}"
  mapfile -t bg < <(break_glass)
  kubectl "${bg[@]}" apply -f - >/dev/null <<YAML || sc_fail "creating the delivery pointer $ns/$FS_SVC under break-glass was refused"
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: $FS_SVC
  namespace: $ns
  labels: {delivery.pacto.trianalab.io/apply-ref: $FS_SVC-$env}
spec:
  interval: 1m
  url: oci://$REG_HOST/acme/apps/$FS_SVC
  insecure: true
  ref: {tag: unreleased}
YAML
  kubectl "${HAND[@]}" apply -f - >/dev/null <<YAML || sc_fail "creating the Stage $ns/$FS_SVC-$env was refused"
apiVersion: v1
kind: ServiceAccount
metadata: {name: $FS_SVC-deployer, namespace: $ns}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $FS_SVC-deployer, namespace: $ns}
rules:
  - {apiGroups: [apps], resources: [deployments], verbs: ["*"]}
  - {apiGroups: [""], resources: [services], verbs: ["*"]}
  - {apiGroups: [pacto.trianalab.io], resources: [pactos], verbs: ["*"]}
  - {apiGroups: [apps], resources: [replicasets], verbs: [get, list, watch]}
  - {apiGroups: [""], resources: [pods], verbs: [get, list, watch]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $FS_SVC-deployer, namespace: $ns}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $FS_SVC-deployer}
subjects: [{kind: ServiceAccount, name: $FS_SVC-deployer}]
---
apiVersion: kustomize.toolkit.fluxcd.io/v1
kind: Kustomization
metadata: {name: $FS_SVC, namespace: $ns}
spec:
  interval: 10m
  sourceRef: {kind: OCIRepository, name: $FS_SVC}
  path: ./
  prune: true
  targetNamespace: $ns
  serviceAccountName: $FS_SVC-deployer
  wait: true
  timeout: 10m
  postBuild:
    substitute: {ENV: $env, NAMESPACE: $ns}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: $FS_SVC-$env, namespace: $ns}
spec:
  service: {name: $FS_SVC}
  environment: $env
  applyRef: {kind: OCIRepository, name: $FS_SVC}
  workload: {kind: Deployment, name: $FS_SVC}
  candidates: $cands
  startLevel: auto-nonbreaking
  # staging offers production only a verified version, and the Pacto judges
  # the resources some checks after they read Ready: a long window (a Pass
  # ends it at once) lets it.
  gates: {impact: {declaredConsumersOnly: true}, verify: {window: 10m}}
YAML
  APP_NS="$ns" approver carol
}

# fs_promoted ENV VER — orders VER runs in ENV: the promote concludes
# Succeeded with no gate failed (carol approving a hold), the provision
# concludes handed to the adapter, each configuration's composite reads Ready
# within its offering's budget and a new pod of orders, which reads the
# outputs, is Ready. Prints the provision.
fs_promoted() {
  local env="$1" ver="$2" ns d op p row cfg off plural xr
  ns="$(fs_ns "$env")" d="$(fs_d "$ver")"
  sc_ctx http-postgres "$FS_ENV_KIND" "promote-$env"
  if [ "$env" = production ]; then
    # production takes what staging verified and offers downstream.
    offered() { kubectl -n "$FS_STAGING_NS" get stage "$FS_SVC-staging" -o json | jq -e --arg d "$d" '.status.offered // [] | index($d)' >/dev/null; }
    eventually 200 offered || sc_fail "staging never offered orders $ver downstream: $(kubectl -n "$FS_STAGING_NS" get stage "$FS_SVC-staging" -o json | jq -c .status); the staging promotes' verify verdicts: $(kubectl -n "$FS_STAGING_NS" get operations.delivery.pacto.trianalab.io -o json | jq -c '[.items[] | select(.spec.type == "delivery.pacto.trianalab.io/promote") | {name: .metadata.name, reason: .status.reason, verify: [.status.verdicts[]? | select(.phase == "verify") | {gate, result, message, findings: (.citation // {} | with_entries(select(.key | endswith(".findings"))))}]}]'); the Pacto's findings: $(kubectl -n "$FS_STAGING_NS" get pactos.pacto.trianalab.io "$FS_SVC" -o json | jq -c '[.status.findings[]? | select(.severity != "info") | {code, severity, subject, message}]')"
  else
    eventually 200 published_in "$ns" "$FS_SVC-$env" "$d" || sc_fail "orders $ver never reached status.published of $ns/$FS_SVC-$env: $(kubectl -n "$ns" get stage "$FS_SVC-$env" -o json | jq -c .status)"
  fi
  op="$(wait_op "$ns" "$FS_SVC-$env" "$d")"
  # The pod read its environment before the outputs existed: once the
  # promote's resources read Ready (its verify window opens), a new pod
  # reads them, so verify judges the version that uses them (the
  # Deployment, which Flux owns, is left as it is).
  local restarted=""
  # shellcheck disable=SC2329  # settle runs it
  fs_restart_once() {
    [ -z "$restarted" ] && [ -n "$(kubectl -n "$ns" get operation "$op" -o jsonpath='{.status.times.verifyStarted}' 2>/dev/null)" ] || return 0
    kubectl -n "$ns" delete pod -l app=orders --wait=false >/dev/null
    restarted=1
  }
  SETTLE_EACH=fs_restart_once APP_NS="$ns" settle "$op" >&2 || sc_fail "the promote $ns/$op never concluded: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
  [[ "$(outcome "$ns" "$op")" == Succeeded/* ]] || sc_fail "the promote $ns/$op concluded $(outcome "$ns" "$op"): $(field "$ns" "$op" reason)"
  kubectl -n "$ns" get operation "$op" -o json | jq -e '[.status.plan.verdicts[]? | select(.result == "Fail")] | length == 0' >/dev/null \
    || sc_fail "the promote $ns/$op passed a failed gate: $(APP_NS="$ns" plan_of "$op")"
  runs "$ns" "$FS_SVC-$env" "$d" || sc_fail "$ns/$FS_SVC-$env points at $(pointer "$ns" "$FS_SVC-$env"), want $d"
  p="$(APP_NS="$ns" wait_prov "$FS_SVC-$env" "$(sc_c "$FS_SVC" "$ver")")"
  APP_NS="$ns" settle "$p" >&2 || sc_fail "the provision $ns/$p never concluded: $(APP_NS="$ns" plan_of "$p")"
  [ "$(outcome "$ns" "$p")" = Succeeded/Unverified ] || sc_fail "the provision $ns/$p concluded $(outcome "$ns" "$p"): $(APP_NS="$ns" plan_of "$p")"
  if [ -z "${FS_RETIRING:-}" ]; then
    for row in "${FS_ROWS[@]}"; do
      IFS=: read -r cfg off plural <<<"$row"
      xr="$(sc_xr_at "$ns" "$plural" "$(sc_xr_name "$FS_SVC" "$cfg" "$env")")"
      sc_ctx "$off" "$FS_ENV_KIND" "ready-$env"
      sc_ready_within "$off" "$FS_ENV_KIND" sc_xr_ready "$ns" "$plural" "$xr" >&2
    done
    sc_ctx http-postgres "$FS_ENV_KIND" "rollout-$env"
    kubectl -n "$ns" rollout status deploy/orders --timeout=600s >/dev/null \
      || sc_fail "orders never read Ready in $ns: $(kubectl -n "$ns" get pods -l app=orders -o wide 2>&1; kubectl -n "$ns" describe deploy orders 2>&1 | tail -20)"
  fi
  echo "$p"
}

# fs_release VER — tag orders VER's deploy artifact with its version: the
# staging Stage sees it.
fs_release() { oras tag --plain-http "$LREG/acme/apps/$FS_SVC@$(fs_d "$1")" "$1" >/dev/null || sc_fail "tagging orders $1 failed"; }

# --- the request through the gateway -------------------------------------------------

# fs_gateway_pf NS PORT — forward PORT to the public proxy of the Gateway the
# route composed in NS; prints the port-forward's pid.
fs_gateway_pf() {
  local svc
  find_svc() {
    # The class pacto merges its Gateways into one proxy (mergeGateways), so
    # its Service carries the class, never one Gateway's namespace.
    svc="$(kubectl -n "$GWNS" get svc -l "gateway.envoyproxy.io/owning-gatewayclass=pacto" \
      -o jsonpath='{.items[*].metadata.name}' 2>/dev/null)"
    svc="${svc%% *}"
    [ -n "$svc" ]
  }
  eventually 100 find_svc "$1" || sc_fail "Envoy Gateway runs no public proxy for the Gateway in $1"
  pf_tcp "$GWNS" "svc/$svc" "$2" 443
}

# fs_request HOST PORT ID — POST https://HOST/orders?id=ID through the
# proxy forwarded to PORT, trusting only the run's CA; prints the answer.
fs_request() {
  curl -sS --max-time 20 -X POST --cacert "$KEYS/e2e-ca.crt" --connect-to "$1:443:127.0.0.1:$2" \
    "https://$1/orders?id=$3" 2>&1 || true
}

# fs_answers ENV ID — the answer proves each piece: postgres holds one row of
# ID, the cache returned ID, the queue's stream of ENV stored it, the trace
# has an id.
fs_answers() {
  jq -e --arg id "$2" --arg s "$(sc_xr_name "$FS_SVC" queue "$1")" '.order == $id and .postgres.rows == 1 and .cache.value == $id
    and .queue.stream == $s and .queue.seq >= 1 and (.trace.traceId | test("^[0-9a-f]{32}$"))' >/dev/null 2>&1
}

# fs_collector_spans NS ENV — the spans the collector of ENV accepted, read
# from its own metrics (the operator's <name>-collector-monitoring Service).
fs_collector_spans() {
  local out
  out="$(sc_pod "$1" "fs-spans-$RANDOM" "$FS_CURL_IMG" "" \
    "curl -fsS http://orders-telemetry-$2-collector-monitoring.$1.svc:8888/metrics")"
  awk '/^otelcol_receiver_accepted_spans/ { s += $NF } END { print s + 0 }' <<<"$out"
}

# fs_https ENV PORT — the stack works in ENV: a real HTTPS request through
# the gateway reaches orders, which writes to PostgreSQL, caches in Valkey,
# publishes to the queue and sends a span; the answer proves each, the row
# is in the database, the message is in the stream and the collector
# accepted the span. The certificate is the one the certificate offering
# issued from e2e-ca for ENV's host (fs_host), which resolves through the DNS publisher.
fs_https() {
  local env="$1" port="$2" ns id out pid spans host
  ns="$(fs_ns "$env")" id="e2e-$env-$RANDOM" host="$(fs_host "$1")"
  sc_ctx http-route "$FS_ENV_KIND" "https-$env"
  pid="$(fs_gateway_pf "$ns" "$port")"
  answered() { out="$(fs_request "$host" "$port" "$id")"; fs_answers "$env" "$id" <<<"$out"; }
  eventually 100 answered || sc_fail "POST https://$host/orders through the gateway in $ns did not prove every piece: $out"
  pass "in $env: HTTPS through the gateway answered $out"
  # The skeleton's own endpoints, unchanged by the extension: an item stored
  # with PUT reads back with GET.
  local at=(--cacert "$KEYS/e2e-ca.crt" --connect-to "$host:443:127.0.0.1:$port" --max-time 20)
  curl -fsS "${at[@]}" -X PUT -H 'Content-Type: text/plain' --data "$id" "https://$host/items/$id" >/dev/null \
    || sc_fail "PUT https://$host/items/$id through the gateway in $ns failed"
  out="$(curl -fsS "${at[@]}" "https://$host/items/$id" 2>&1)"
  [ "$out" = "$id" ] || sc_fail "GET https://$host/items/$id through the gateway in $ns answered '$out', want $id"
  sc_ctx postgresql "$FS_ENV_KIND" "row-$env"
  out="$(sc_pod "$ns" "fs-pg-$RANDOM" "$SCD_PG_IMG" "secret:$(sc_xr_name "$FS_SVC" database "$env")-app" \
    "psql \"\$uri\" -tAc \"SELECT count(*) FROM orders WHERE id = '$id'\"")"
  [ "$(tr -d '[:space:]' <<<"$out")" = 1 ] || sc_fail "the database of $env holds no row of $id: $out"
  sc_ctx queue "$FS_ENV_KIND" "stream-$env"
  local c="fs$RANDOM"
  # A new pull consumer from the stream's first message reads what orders
  # published (the message orders' own request carried), as scd_check_queue reads.
  out="$(sc_pod "$ns" "fs-nats-$RANDOM" "$SCD_NATSBOX_IMG" "secret:$(sc_xr_name "$FS_SVC" queue "$env")-nats" \
    "set -e; n() { nats --server \"\$NATS_URL\" \"\$@\"; }
     n consumer add \"\$NATS_STREAM\" $c --pull --deliver=all --ack=explicit --defaults >/dev/null
     n consumer next \"\$NATS_STREAM\" $c --count=100 --ack --raw --timeout=5s 2>/dev/null || true")"
  grep -qF "\"order\":\"$id\"" <<<"$out" || sc_fail "the stream of $env holds no message of $id: $out"
  sc_ctx observability "$FS_ENV_KIND" "trace-$env"
  spans_in() { spans="$(fs_collector_spans "$ns" "$env")"; [ "${spans:-0}" -ge 1 ]; }
  eventually 40 spans_in || sc_fail "the collector of $env accepted no span (otelcol_receiver_accepted_spans ${spans:-0})"
  sc_ctx dns-record "$FS_ENV_KIND" "dns-$env"
  sc_dns_resolves "$host" || sc_fail "$host does not resolve through the DNS publisher"
  kill "$pid" 2>/dev/null || true
  pass "in $env: the row of $id is in PostgreSQL, its message in the stream, the collector accepted $spans span(s) and $host resolves"
}

# --- backup and restore -------------------------------------------------------------

# fs_backup_restore ENV — the backup schedule of orders' namespace takes a
# backup now (scd_backup_now) holding the team's marker ConfigMap; the marker
# is lost; dave proposes the restore of that backup through Pacto (pacto
# delivery propose --type restore --configuration snapshots) and carol
# approves it; the Composition's Velero Restore completes and the marker is
# back with its value.
fs_backup_restore() {
  local env="$1" ns xr t b out op r
  ns="$(fs_ns "$env")" t="$(scd_token)"
  xr="$(sc_cluster_name "$ns" "$(sc_xr_name "$FS_SVC" snapshots "$env")")"
  sc_ctx backup "$FS_ENV_KIND" "backup-$env"
  # labelled as a data store that names the backup: the Schedule selects only what carries it (scd_selects)
  kubectl -n "$ns" create configmap e2e-marker --from-literal=token="$t" --dry-run=client -o yaml \
    | kubectl label --local -f - -o yaml "pacto.trianalab.io/backup=$(scd_selects "$xr")" | kubectl apply -f - >/dev/null
  b="$(scd_backup_now "$ns" "$xr" "$FS_NODE_AGENT")"
  scd_in_store "$b"
  kubectl -n "$ns" delete configmap e2e-marker --wait=true >/dev/null || sc_fail "deleting the marker in $ns failed"
  sc_ctx backup "$FS_ENV_KIND" "restore-$env"
  APP_NS="$ns" approver dave
  out="$(reg env KUBECONFIG="$(person dave "$ns")" "$PACTO" delivery propose -n "$ns" --stage "$FS_SVC-$env" --type restore \
    --configuration snapshots --snapshot "$b" --reason "restore the marker the kind run lost" --output-format json 2>&1)" \
    || sc_fail "dave could not propose the restore of $b: $out"
  op="$(jq -r '.operation.metadata.name // empty' <<<"$out")"
  [ -n "$op" ] || sc_fail "proposing the restore of $b named no Operation: $out"
  APP_NS="$ns" settle "$op" || sc_fail "the restore $ns/$op never concluded: $(field "$ns" "$op" phase) $(field "$ns" "$op" reason)"
  [[ "$(outcome "$ns" "$op")" == Succeeded/* ]] || sc_fail "the restore $ns/$op concluded $(outcome "$ns" "$op"): $(field "$ns" "$op" reason)"
  restored() { r="$(scd_status "$ns" backups "$xr" restore)"; [ -n "$r" ] && [ "$(kubectl -n velero get restores.velero.io "${r#velero/}" -o jsonpath='{.status.phase}' 2>/dev/null)" = Completed ]; }
  eventually 100 restored || sc_fail "the Velero Restore of $b never completed: status.restore '${r:-}'"
  out="$(kubectl -n "$ns" get configmap e2e-marker -o jsonpath='{.data.token}' 2>&1)"
  [ "$out" = "$t" ] || sc_fail "the restored marker in $ns holds '$out', want $t"
  pass "in $env: backup $b held the marker and restore $op (dave proposed, carol approved) brought it back"
}

# --- outside a plan ------------------------------------------------------------------

# fs_outside_plan ENV — an agent's kubectl edit of orders in ENV is recorded
# outside a plan by the cluster's change recorder (#624): its stream
# <uid>/pacto-targets/outside-plan in the registry holds a record naming the
# agent, the Deployment and the environment, and the edit was not refused.
fs_outside_plan() {
  local env="$1" ns uid name tag
  ns="$(fs_ns "$env")"
  sc_ctx pacto "$FS_ENV_KIND" "outside-plan-$env"
  kubectl -n "$ns" create rolebinding agent-edit --clusterrole=edit --user="$FS_AGENT" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$ns" --as="$FS_AGENT" annotate deployment orders e2e.pacto.trianalab.io/edited-by=agent --overwrite >/dev/null \
    || sc_fail "the agent could not edit orders in $ns: the recorder must never refuse a write"
  uid="$(kubectl -n "$IDP_NS" get configmap pacto-operator-detected -o jsonpath='{.data.detected\.json}' | jq -r .cluster)"
  name="$(kubectl -n "$IDP_NS" get configmap pacto-operator-detected -o jsonpath='{.data.detected\.json}' | jq -r '.clusterName // .cluster')"
  tag="stream-$(printf '%s' "$uid/pacto-targets/outside-plan" | sha256sum | cut -d' ' -f1)"
  records() {
    local d
    d="$(digest_at acme/pacto-targets "$tag")"
    [ -n "$d" ] || return 1
    curl -fsS "http://$LREG/v2/acme/pacto-targets/referrers/$d" | jq -e --arg a "$FS_AGENT" --arg o "Deployment $ns/orders" --arg c "$name" --arg e "$env" \
      'any(.manifests[]?.annotations // {}; ."io.pacto.action" == "outsidePlanAttempted" and ."io.pacto.actor" == $a
        and ."io.pacto.object" == $o and ."io.pacto.cluster" == $c and ."io.pacto.environment" == $e)' >/dev/null
  }
  eventually 60 records || sc_fail "the change recorder of $name recorded no outside-plan edit of $ns/orders by $FS_AGENT in acme/pacto-targets ($tag)"
  pass "in $env: $FS_AGENT's edit of orders is recorded outside a plan by $name"
}

# --- retire ------------------------------------------------------------------------------

# fs_retire_version — orders 0.2.0 asks for nothing and runs netexec, which
# answers /healthz: published with 0.1.0, so one signing run covers both. It keeps the
# golden path's environments without their files, which set values for the
# database and backups it no longer declares (ENVIRONMENT_UNKNOWN_CONFIGURATION).
fs_retire_version() {
  { printf 'configurations: []\nenvironments:\n  - {name: staging}\n  - {name: production}\n'; sc_readiness; } > "$WORK/orders-retire.yaml"
  sc_create "$FS_SVC" 0.2.0 "$WORK/orders-retire.yaml" http-postgres >/dev/null
  fs_artifact 0.2.0 bare
}

# fs_retire — orders 0.2.0 runs in staging and then production: each plans
# the deletes, carol approves them, and nothing of orders is left in either
# (sc_retired), but the data a stateful offering's deletionPolicy Orphan
# keeps by design.
fs_retire() {
  local env p
  fs_release 0.2.0
  for env in staging production; do
    p="$(FS_RETIRING=1 fs_promoted "$env" 0.2.0)"
    sc_ctx http-postgres "$FS_ENV_KIND" "retire-$env"
    sc_retired "$(fs_ns "$env")" "$FS_SVC" "$env" "$p"
  done
}

# --- the scenario ------------------------------------------------------------------------

# fs_run — the whole scenario in the cluster KUBECONFIG names. FS_SIGN names
# the command that has the organization's CI sign REPO@DIGEST... and the
# installation trust it (default sc_accept), run once with both of orders'
# deploy artifacts.
fs_run() {
  section "FULLSTACK ($FS_ENV_KIND): the platform pieces"
  fs_platform "${FS_PLATFORM_ARGS[@]}"
  section "FULLSTACK ($FS_ENV_KIND): orders from http-postgres (Go) with a cache and a queue, built and published"
  fs_create
  fs_artifact 0.1.0
  fs_retire_version
  "${FS_SIGN:-sc_accept}" "acme/apps/$FS_SVC@$(fs_d 0.1.0)" "acme/apps/$FS_SVC@$(fs_d 0.2.0)"
  fs_stage staging
  fs_stage production "$FS_STAGING_NS"
  section "FULLSTACK ($FS_ENV_KIND): staging, then production through the ladder"
  fs_release 0.1.0
  fs_promoted staging 0.1.0 >/dev/null
  fs_https staging 5661
  fs_promoted production 0.1.0 >/dev/null
  fs_https production 5662
  section "FULLSTACK ($FS_ENV_KIND): backup and restore, an edit outside a plan"
  fs_backup_restore production
  fs_outside_plan production
  section "FULLSTACK ($FS_ENV_KIND): retire orders"
  fs_retire
  pass "FULLSTACK ($FS_ENV_KIND): every piece worked together and nothing of orders is left"
}
