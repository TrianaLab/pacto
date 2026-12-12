#!/usr/bin/env bash
# Data-path helpers of the starter-catalog kind e2e for the network and
# runtime offerings: certificate, dns-record, http-route, oidc-auth,
# observability, agent-sandbox, model and pacto. Source it after lib.sh,
# delivery-lib.sh, idp-catalog-lib.sh, agent-lib.sh and starter-catalog-lib.sh,
# once idp_starter_install and idp_starter_platform ran: the service, its
# Stages, deliveries, budgets and retire come from starter-catalog-lib.sh.
#
# What a platform team adds for these offerings, each pinned:
#   net_dns_zone        an in-cluster DNS zone for apps.e2e.test: etcd, a
#                       CoreDNS that serves the zone from it, and the
#                       operator chart's own external-dns
#                       (platform.externalDNS) with provider coredns;
#   net_otel_operator   the OpenTelemetry Operator;
#   net_sandbox_runtime the agent-sandbox controller and gVisor (runsc) in
#                       every kind node with RuntimeClass gvisor; kata has
#                       no RuntimeClass, as on any kind node;
#   net_ai_gateway      Redis and Envoy Gateway's rate limit and extension
#                       server, Envoy AI Gateway and KServe's CRDs (kind has
#                       no GPU, so an inference stub serves in KServe's place);
#   net_child_cluster   a bare vcluster per environment, the cluster a child
#                       Pacto installation goes into.
# Each check takes the environment (ENV) and its namespace (ENS) and reads
# the composites Pacto names <service>-<configuration>-<environment>.
#
# ponytail: helpers the integrator may move into starter-catalog-lib.sh
# once the shared library lands.

# shellcheck disable=SC2329  # the waits run these through eventually and always
# shellcheck disable=SC2153  # HOST, DOMAIN and the rest come from idp-catalog-lib.sh
:
# shellcheck disable=SC2034  # read by the scenario that sources this file
{
NET_SVC=shop
NET_DNSNS=net-dns
NET_OTELNS=opentelemetry-operator-system
NET_AINS=envoy-ai-gateway-system
GVISOR_RELEASE=20251201.0
AGENT_SANDBOX_VERSION=v1.0.14
OTEL_OPERATOR_VERSION=v0.141.0
AI_GATEWAY_VERSION=v1.3.0
KSERVE_VERSION=v0.16.0
AGNHOST_IMG=registry.k8s.io/e2e-test-images/agnhost:2.53
BUSYBOX_IMG=busybox:1.37.0
STUB_IMG=python:3.13-slim@sha256:168d3a5d10f2152f8e8d77b6843ac82c22a846cfefeef7afdf9aa630404e82a7
VCLUSTER_CHART=https://charts.loft.sh/charts/vcluster-0.38.0.tgz
}

# net_xr ENV CFG — the composite Pacto names for configuration CFG of
# $NET_SVC in ENV (pkg/delivery.ResourceName: no domain, no dash).
net_xr() { echo "$NET_SVC-$2-$1"; }

# net_compose_rbac — the kinds the network and runtime Compositions compose
# or read, granted to Crossplane as starter_compose_rbac grants the others.
net_compose_rbac() {
  kubectl apply -f - >/dev/null <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: e2e-crossplane-compose-net
  labels: {rbac.crossplane.io/aggregate-to-crossplane: "true"}
rules:
- apiGroups: [externaldns.k8s.io]
  resources: [dnsendpoints]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [opentelemetry.io]
  resources: [opentelemetrycollectors, instrumentations]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [extensions.agents.x-k8s.io]
  resources: [sandboxtemplates, sandboxwarmpools]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [serving.kserve.io]
  resources: [inferenceservices]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [aigateway.envoyproxy.io]
  resources: [aiservicebackends, aigatewayroutes, backendsecuritypolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [gateway.envoyproxy.io]
  resources: [backends, backendtrafficpolicies]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [source.toolkit.fluxcd.io]
  resources: [ocirepositories]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [helm.toolkit.fluxcd.io]
  resources: [helmreleases]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [node.k8s.io]
  resources: [runtimeclasses]
  verbs: [get, list, watch]
YAML
}

# net_platform_values — sc_platform_values with what these offerings add:
# the model granite-3-1-8b allowed and Dex's client sent back to every
# environment's host.
net_platform_values() {
  local redirects ci
  redirects="$(printf 'https://%s/oauth2/callback\n' "$HOST" "net-staging.$DOMAIN" "net-production.$DOMAIN" | jq -R . | jq -sc .)"
  ci="$(jq -nc --argjson r "$redirects" \
    '[{id: "pacto-dashboard", name: "Pacto dashboard", secretEnv: "PACTO_DASHBOARD_CLIENT_SECRET", redirectURIs: ["http://localhost:3000/auth/callback"]},
      {id: "invoices", name: "invoices", secretEnv: "PACTO_DASHBOARD_CLIENT_SECRET", redirectURIs: $r}]')"
  sc_platform_values --set-json 'platform.allowed.models=["granite-3-1-8b"]' --set-json "dex.config.staticClients=$ci"
  allowed_now() { kubectl -n "$NS" get configmap pacto-operator-idp-allowed -o json | jq -e '.data.models | contains("granite-3-1-8b")' >/dev/null; }
  eventually 40 allowed_now || sc_fail "pacto-operator-idp-allowed never listed the model granite-3-1-8b"
  wait_ready pacto-dex 180s >/dev/null || sc_fail "Dex did not roll out with the environments' redirect URIs"
}

# net_dns_zone — the zone apps.e2e.test, served in $NET_DNSNS from etcd by
# CoreDNS, and external-dns writing DNSEndpoints into it. Sets NET_DNS_IP.
net_dns_zone() {
  kubectl create namespace "$NET_DNSNS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$NET_DNSNS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: etcd}
spec:
  selector: {matchLabels: {app: etcd}}
  template:
    metadata: {labels: {app: etcd}}
    spec:
      containers:
        - name: etcd
          image: registry.k8s.io/etcd:3.5.21-0
          command: [etcd, --data-dir=/tmp/etcd, --listen-client-urls=http://0.0.0.0:2379, --advertise-client-urls=http://etcd.$NET_DNSNS.svc:2379]
          ports: [{containerPort: 2379}]
---
apiVersion: v1
kind: Service
metadata: {name: etcd}
spec: {selector: {app: etcd}, ports: [{port: 2379}]}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: zone}
data:
  Corefile: |
    $DOMAIN:53 {
      etcd $DOMAIN {
        path /skydns
        endpoint http://etcd.$NET_DNSNS.svc:2379
      }
      errors
      log
    }
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: zone}
spec:
  selector: {matchLabels: {app: zone}}
  template:
    metadata: {labels: {app: zone}}
    spec:
      containers:
        - name: coredns
          image: registry.k8s.io/coredns/coredns:v1.12.1
          args: [-conf, /etc/coredns/Corefile]
          ports: [{containerPort: 53, protocol: UDP}, {containerPort: 53, protocol: TCP}]
          volumeMounts: [{name: zone, mountPath: /etc/coredns}]
      volumes: [{name: zone, configMap: {name: zone}}]
---
apiVersion: v1
kind: Service
metadata: {name: zone}
spec:
  selector: {app: zone}
  ports: [{name: dns, port: 53, protocol: UDP}, {name: dns-tcp, port: 53, protocol: TCP}]
YAML
  infra "roll out etcd and the zone's CoreDNS" kubectl -n "$NET_DNSNS" rollout status deploy/etcd deploy/zone --timeout=300s
  # The operator chart's own external-dns, its provider coredns reading the
  # zone's etcd from its environment.
  helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values \
    --set platform.externalDNS.install=true --set platform.externalDNS.provider=coredns \
    --set 'platform.externalDNS.env[0].name=ETCD_URLS' --set "platform.externalDNS.env[0].value=http://etcd.$NET_DNSNS.svc:2379" \
    --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with platform.externalDNS (provider coredns) did not roll out"
  eventually 200 hr_ready pacto-operator-external-dns \
    || sc_fail "the HelmRelease pacto-operator-external-dns never read Ready: $(kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
  kubectl -n external-dns rollout status deploy/external-dns --timeout=180s >/dev/null || sc_fail "the chart's external-dns is not Ready"
  NET_DNS_IP="$(kubectl -n "$NET_DNSNS" get svc zone -o jsonpath='{.spec.clusterIP}')"
  pass "the zone $DOMAIN is served at $NET_DNS_IP from etcd, the chart's external-dns (provider coredns) writes DNSEndpoints into it"
}

# net_resolve NAME — the A records of NAME in the zone, one per line, as a
# pod of the cluster resolves them; empty when NAME does not resolve.
net_resolve() {
  kubectl -n "$NET_DNSNS" run "dnsq-$RANDOM" --rm -i --restart=Never --quiet --image="$BUSYBOX_IMG" --command -- \
    nslookup -type=A "$1" "$NET_DNS_IP" 2>/dev/null | awk -v n="$1" '$1 == "Name:" && $2 == n { f = 1; next } f && $1 == "Address:" { print $2 }' || true
}

# net_otel_operator — the OpenTelemetry Operator (cert-manager issues its
# webhook certificate).
net_otel_operator() {
  infra "install the OpenTelemetry Operator" kubectl apply --server-side \
    -f "https://github.com/open-telemetry/opentelemetry-operator/releases/download/$OTEL_OPERATOR_VERSION/opentelemetry-operator.yaml" >/dev/null
  infra "roll out the OpenTelemetry Operator" kubectl -n "$NET_OTELNS" rollout status deploy/opentelemetry-operator-controller-manager --timeout=300s
  # Its webhook serves a little after the Deployment reads Available.
  sleep 5
  pass "the OpenTelemetry Operator $OTEL_OPERATOR_VERSION runs"
}

# net_sandbox_runtime — runsc and its containerd shim in every node, the
# runtime handler runsc in containerd, RuntimeClass gvisor and the
# agent-sandbox controller with its extensions. A node's containerd restart
# leaves running containers running.
net_sandbox_runtime() {
  local node arch base
  for node in $(kind get nodes --name "$CLUSTER"); do
    arch="$(docker exec "$node" uname -m)"
    base="https://storage.googleapis.com/gvisor/releases/release/$GVISOR_RELEASE/$arch"
    docker exec "$node" sh -ec "
      cd /usr/local/bin
      for f in runsc containerd-shim-runsc-v1; do
        curl -fsSL -o \$f $base/\$f && curl -fsSL -o \$f.sha512 $base/\$f.sha512
        sha512sum -c \$f.sha512 >/dev/null && chmod 0755 \$f && rm -f \$f.sha512
      done
      if grep -q '^version = 3' /etc/containerd/config.toml; then
        plugin='io.containerd.cri.v1.runtime'
      else
        plugin='io.containerd.grpc.v1.cri'
      fi
      grep -q 'runtimes.runsc' /etc/containerd/config.toml || printf '\n[plugins.\"%s\".containerd.runtimes.runsc]\n  runtime_type = \"io.containerd.runsc.v1\"\n' \"\$plugin\" >> /etc/containerd/config.toml
      systemctl restart containerd" || sc_fail "installing gVisor $GVISOR_RELEASE in $node failed"
  done
  kubectl apply -f - >/dev/null <<'YAML'
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata: {name: gvisor}
handler: runsc
YAML
  infra "install the agent-sandbox controller" kubectl apply --server-side \
    -f "https://github.com/kubernetes-sigs/agent-sandbox/releases/download/$AGENT_SANDBOX_VERSION/sandbox-with-extensions.yaml" >/dev/null
  infra "roll out the agent-sandbox controller" kubectl -n agent-sandbox-system rollout status deploy/agent-sandbox-controller --timeout=300s
  kubectl get runtimeclass kata >/dev/null 2>&1 && sc_fail "the kind cluster has a RuntimeClass kata: the kata refusal would prove nothing"
  pass "gVisor $GVISOR_RELEASE runs in every node (RuntimeClass gvisor) and the agent-sandbox controller $AGENT_SANDBOX_VERSION runs; there is no RuntimeClass kata"
}

# net_ai_gateway — what the model adapters' setup steps ask a platform
# team for (docs/setup/generic.md): Envoy Gateway's rate limit on Redis,
# failing closed, and Envoy AI Gateway as its extension server, then KServe's
# CRDs.
net_ai_gateway() {
  kubectl create namespace "$NET_AINS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  kubectl -n "$NET_AINS" apply -f - >/dev/null <<'YAML'
apiVersion: apps/v1
kind: Deployment
metadata: {name: redis}
spec:
  selector: {matchLabels: {app: redis}}
  template:
    metadata: {labels: {app: redis}}
    spec:
      containers: [{name: redis, image: "redis:7.4-alpine", ports: [{containerPort: 6379}]}]
---
apiVersion: v1
kind: Service
metadata: {name: redis}
spec: {selector: {app: redis}, ports: [{port: 6379}]}
YAML
  infra "install Envoy AI Gateway $AI_GATEWAY_VERSION" sh -c "helm install aieg-crd oci://docker.io/envoyproxy/ai-gateway-crds-helm --version $AI_GATEWAY_VERSION -n $NET_AINS --wait >/dev/null &&
    helm install aieg oci://docker.io/envoyproxy/ai-gateway-helm --version $AI_GATEWAY_VERSION -n $NET_AINS --wait --timeout 300s >/dev/null"
  # The operator chart's own Envoy Gateway takes them (platform.gateway):
  # the operator applies them to its HelmRelease and the pod rolls.
  cat > "$WORK/net-gateway.yaml" <<YAML
platform:
  gateway:
    rateLimit: {backend: {type: Redis, redis: {url: "redis.$NET_AINS.svc.cluster.local:6379"}}, failClosed: true}
    extensionApis: {enableBackend: true, enableEnvoyPatchPolicy: true}
    extensionManager:
      hooks: {xdsTranslator: {translation: {listener: {includeAll: true}, route: {includeAll: true}, cluster: {includeAll: true}, secret: {includeAll: true}}, post: [Translation, Cluster, Route]}}
      service: {fqdn: {hostname: "ai-gateway-controller.$NET_AINS.svc.cluster.local", port: 1063}}
YAML
  helm upgrade "$IDP_RELEASE" "${IDP_CHART:-$PACTO_CHART}" -n "$NS" --reuse-values -f "$WORK/net-gateway.yaml" \
    --wait --timeout 300s >/dev/null || sc_fail "helm upgrade with platform.gateway's rate limit and extension server did not roll out"
  configured() {
    kubectl -n "$GWNS" get configmap envoy-gateway-config -o jsonpath='{.data.envoy-gateway\.yaml}' | grep -q ai-gateway-controller &&
      kubectl -n "$GWNS" get deploy envoy-gateway -o json | jq -e '.spec.template.metadata.annotations["checksum/config"]' >/dev/null
  }
  eventually 200 configured || sc_fail "Envoy Gateway never took platform.gateway's rate limit and extension server: $(kubectl -n "$NS" get helmreleases.helm.toolkit.fluxcd.io -o wide 2>&1)"
  eventually 100 hr_ready pacto-operator-envoy-gateway || sc_fail "the HelmRelease pacto-operator-envoy-gateway is not Ready after the upgrade"
  kubectl -n "$GWNS" rollout status deploy/envoy-gateway --timeout=180s >/dev/null || sc_fail "Envoy Gateway did not roll out with its rate limit and extension server"
  infra "install KServe's CRDs" helm install kserve-crd "https://github.com/kserve/kserve/releases/download/$KSERVE_VERSION/helm-chart-kserve-crd-minimal-$KSERVE_VERSION.tgz" -n "$NET_AINS" --wait
  pass "Envoy Gateway limits on Redis (failing closed) and calls Envoy AI Gateway $AI_GATEWAY_VERSION; KServe $KSERVE_VERSION's CRDs are served"
}

# net_child_cluster ENV ENS — a bare vcluster child-ENV in ENS whose
# kubeconfig Secret child-ENV-kubeconfig (key config) names it by its
# Service, the cluster the pacto offering installs a child Pacto into.
net_child_cluster() {
  helm upgrade --install "child-$1" "$VCLUSTER_CHART" -n "$2" \
    --set "controlPlane.proxy.extraSANs[0]=child-$1.$2.svc" \
    --set "exportKubeConfig.additionalSecrets[0].name=child-$1-kubeconfig" \
    --set "exportKubeConfig.additionalSecrets[0].server=https://child-$1.$2.svc:443" \
    --wait --timeout 600s >/dev/null || sc_fail "the child cluster child-$1 in $2 did not come up"
  eventually 60 kubectl -n "$2" get secret "child-$1-kubeconfig" >/dev/null 2>&1 || sc_fail "the child cluster child-$1 exported no kubeconfig Secret"
}

# net_child ENV ENS LPORT ARGS... — kubectl against the child cluster of ENV
# through a port-forward on 127.0.0.1:LPORT.
net_child() {
  local env="$1" ens="$2" lport="$3" kc
  shift 3
  kc="$WORK/child-$env.kubeconfig"
  [ -s "$kc" ] || kubectl -n "$ens" get secret "child-$env-kubeconfig" -o jsonpath='{.data.config}' | base64 -d > "$kc"
  port_open "$lport" || pf_tcp "$ens" "svc/child-$env" "$lport" 443 >/dev/null
  kubectl --kubeconfig "$kc" --server "https://127.0.0.1:$lport" --tls-server-name "child-$env.$ens.svc" "$@"
}

# net_child_admin ENV ENS LPORT — the child binds the parent's composition
# installer account to cluster-admin, as the pacto adapter's setup steps
# ask: helm-controller impersonates it in the child.
net_child_admin() {
  net_child "$1" "$2" "$3" apply -f - >/dev/null <<YAML || sc_fail "binding the composition installer in child-$1 failed"
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: pacto-composition-installer}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: cluster-admin}
subjects: [{kind: User, name: "system:serviceaccount:$2:pacto-composition-installer"}]
YAML
}

# net_values ENV FAMILY — the configurations $NET_SVC asks for in ENV, for
# FAMILY: edge (certificate, http-route behind oidc-auth, dns-record) or
# runtime (observability, agent-sandbox on gVisor and on the organization's
# kata offering, model, pacto).
net_values() {
  local host="net-$1.$DOMAIN" target
  [ "$1" = staging ] && target=192.0.2.10 || target=192.0.2.20
  echo "configurations:"
  case "$2" in
    edge)
      echo "  - {name: tls, ref: \"$(ref certificate)\", configuration: provisioning, required: true, values: {host: $host, issuer: e2e-ca}}"
      echo "  - {name: route, ref: \"$(ref http-route)\", configuration: provisioning, required: true, values: {host: $host, visibility: public, tls: {certificate: tls}, auth: {policy: login}}}"
      echo "  - {name: login, ref: \"$(ref oidc-auth)\", configuration: provisioning, required: true, values: {identityProvider: dex, route: route}}"
      echo "  - {name: dns, ref: \"$(ref dns-record)\", configuration: provisioning, required: true, values: {name: rec-$1.$DOMAIN, type: A, target: $target}}"
      ;;
    runtime)
      echo "  - {name: otel, ref: \"$(ref observability)\", configuration: provisioning, required: true, values: {endpoint: \"https://otlp.$DOMAIN\", samplingRatio: 1}}"
      echo "  - {name: sandbox, ref: \"$(ref agent-sandbox)\", configuration: provisioning, required: true, values: {warmPoolSize: 1, cpuMillis: 100, memoryMiB: 128}}"
      echo "  - {name: kata, ref: \"$KATA_REF\", configuration: provisioning, required: true, values: {warmPoolSize: 1, cpuMillis: 100, memoryMiB: 128}}"
      echo "  - {name: llm, ref: \"$(ref model)\", configuration: provisioning, required: true, values: {class: granite-3-1-8b, maxContextTokens: 1024}}"
      echo "  - {name: child, ref: \"$(ref pacto)\", configuration: provisioning, required: true, values: {profile: default, registry: \"$REG_HOST/child-$1\", cluster: {kubeconfigRef: child-$1-kubeconfig, kubeconfigEntry: config}}}"
      ;;
    *) sc_fail "no family $2: edge or runtime" ;;
  esac
}

# net_kata_offering — the organization publishes agent-sandbox-kata: the
# copied agent-sandbox offering bound to the kata adapter, signed with its
# own key, as any offering it writes. Sets KATA_REF.
net_kata_offering() {
  local v dir
  v="$(entry_version offering agent-sandbox)"
  dir="$WORK/agent-sandbox-kata"
  reg "$PACTO" pull "oci://$REG_HOST/acme/agent-sandbox:$v" -o "$dir" >/dev/null || sc_fail "pacto pull acme/agent-sandbox:$v failed"
  # The contract names the offering; its producers.yaml binds the adapter.
  perl -pi -e 's|^(  name:) agent-sandbox$|$1 agent-sandbox-kata|; s|^(  offering:) agent-sandbox$|$1 agent-sandbox-kata|' "$dir/pacto.yaml"
  local kv kd
  kv="$(entry_version adapter agent-sandbox-kata)"
  kd="$(digest_at acme/adapters/agent-sandbox/kata "$kv")"
  [ -n "$kd" ] || sc_fail "the catalog copy holds no acme/adapters/agent-sandbox/kata:$kv"
  # The copy pins the gvisor adapter by digest: the kata binding names kata's own.
  KD="$kd" KV="$kv" perl -pi -e 's|(^adapter: .*/adapters/agent-sandbox/)gvisor:[^\s]*|${1}kata:$ENV{KV}\@$ENV{KD}|' "$dir/producers.yaml"
  grep -q '^adapter: .*/adapters/agent-sandbox/kata[:@]' "$dir/producers.yaml" || sc_fail "the copied agent-sandbox offering binds no adapter the run could move to kata: $(grep '^adapter' "$dir/producers.yaml")"
  reg "$PACTO" push "oci://$REG_HOST/acme/agent-sandbox-kata:$v" -p "$dir" --sign-key "$KEYS/org.key" >/dev/null 2>&1 \
    || sc_fail "pushing agent-sandbox-kata signed with the organization's key failed"
  KATA_REF="oci://$REG_HOST/acme/agent-sandbox-kata:$v@$(digest_at acme/agent-sandbox-kata "$v")"
}

# net_manifests ENV CONTRACT_REF — the deploy artifact of $NET_SVC in ENV:
# an HTTP server on 8080 (agnhost netexec) behind the Service the route's
# backend names, instrumented by the observability offering's
# Instrumentation, and its Pacto labelled with ENV; prints the tarball.
net_manifests() {
  local tree tgz
  tree="$(mktemp -d)"; tgz="$(mktemp -t "$NET_SVC.XXXXXX")"
  cat > "$tree/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $NET_SVC}
spec:
  replicas: 1
  selector: {matchLabels: {app: $NET_SVC}}
  template:
    metadata:
      labels: {app: $NET_SVC}
      annotations: {instrumentation.opentelemetry.io/inject-sdk: "$(net_xr "$1" otel)"}
    spec:
      containers:
        - name: app
          image: $AGNHOST_IMG
          args: [netexec, --http-port=8080]
          ports: [{containerPort: 8080}]
          readinessProbe: {httpGet: {path: /hostname, port: 8080}}
---
apiVersion: v1
kind: Service
metadata: {name: $NET_SVC}
spec: {selector: {app: $NET_SVC}, ports: [{port: 8080, targetPort: 8080}]}
---
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: $NET_SVC, labels: {delivery.pacto.trianalab.io/environment: $1}}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "$2"}
  target: {workloadRef: {name: $NET_SVC, kind: Deployment}}
YAML
  tar -czf "$tgz" -C "$tree" .
  echo "$tgz"
}

# net_artifact ENV VERSION — push $NET_SVC VERSION's deploy artifact for
# ENV where sc_artifact would (acme/apps/$NET_SVC-ENV:held-VERSION) and record
# it in SC_D, so sc_deliver releases it: sc_manifests runs one image with no
# arguments and no Service, and the route needs an HTTP backend.
net_artifact() {
  local tgz digest c
  c="$(sc_c "$NET_SVC" "$2")"
  [ -n "$c" ] || sc_fail "no contract of $NET_SVC $2 was published before its $1 artifact"
  tgz="$(net_manifests "$1" "$c")"
  digest="$(oras push --plain-http --disable-path-validation --format go-template='{{.digest}}' \
    --annotation "delivery.pacto.trianalab.io/contract=$c" --annotation "org.opencontainers.image.source=$SOURCE" \
    "$LREG/$(sc_repo "$NET_SVC" "$1"):held-$2" "$tgz:$FLUX_LAYER_TYPE")"
  [ -n "$digest" ] || sc_fail "pushing the $1 deploy artifact of $NET_SVC $2 resolved no digest"
  # shellcheck disable=SC2034,SC2004  # SC_D is starter-catalog-lib.sh's associative array
  SC_D[$NET_SVC:$1:$2]="$digest"
}

# net_deployer_services ENS — the deployer account sc_stage writes may also
# apply the Service of the artifact net_artifact pushes.
net_deployer_services() {
  kubectl "${HAND[@]}" -n "$1" apply -f - >/dev/null <<YAML || sc_fail "granting $NET_SVC-deployer Services in $1 failed"
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: $NET_SVC-deployer-services}
rules: [{apiGroups: [""], resources: [services], verbs: ["*"]}]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: $NET_SVC-deployer-services}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: $NET_SVC-deployer-services}
subjects: [{kind: ServiceAccount, name: $NET_SVC-deployer}]
YAML
}

# net_https ENV PATH [CURL_ARGS...] — curl https://net-ENV.$DOMAIN/PATH through
# the public proxy forwarded on $NET_PUB_PORT, Dex on $NET_DEX_PORT, trusting
# only the run's certificate authority.
net_https() {
  local env="$1" path="$2"
  shift 2
  curl -sS --max-time 15 --cacert "$KEYS/e2e-ca.crt" \
    --connect-to "net-$env.$DOMAIN:443:127.0.0.1:$NET_PUB_PORT" \
    --connect-to "pacto-dex.$IDP_NS.svc:5554:127.0.0.1:$NET_DEX_PORT" "$@" "https://net-$env.$DOMAIN$path"
}

# net_check_certificate ENV — the certificate is issued by e2e-ca for the
# environment's host and is the one the gateway serves for it.
net_check_certificate() {
  local env="$1" host="net-$1.$DOMAIN" secret issued served
  sc_ctx certificate "$env" data_path
  secret="$(net_xr "$env" tls)-tls"
  kubectl -n "$APP_NS" get secret "$secret" -o jsonpath='{.data.tls\.crt}' | base64 -d > "$WORK/$env-issued.crt" \
    || sc_fail "no Secret $secret holds the issued certificate"
  openssl verify -CAfile "$KEYS/e2e-ca.crt" "$WORK/$env-issued.crt" >/dev/null 2>&1 \
    || sc_fail "the certificate in $secret does not verify against e2e-ca"
  openssl x509 -in "$WORK/$env-issued.crt" -noout -ext subjectAltName 2>/dev/null | grep -q "DNS:$host" \
    || sc_fail "the issued certificate does not name $host: $(openssl x509 -in "$WORK/$env-issued.crt" -noout -ext subjectAltName 2>&1)"
  issued="$(openssl x509 -in "$WORK/$env-issued.crt" -noout -serial)"
  served_serial() {
    served="$(openssl s_client -connect "127.0.0.1:$NET_PUB_PORT" -servername "$host" -CAfile "$KEYS/e2e-ca.crt" -verify_return_error </dev/null 2>/dev/null \
      | openssl x509 -noout -serial 2>/dev/null)"
    [ "$served" = "$issued" ]
  }
  eventually 40 served_serial || sc_fail "the gateway serves ${served:-no verified certificate} for $host, want the issued $issued"
  pass "certificate in $env: e2e-ca issued $host ($issued) and the gateway serves exactly that certificate"
}

# net_check_route ENV — HTTPS through the gateway reaches the route's
# backend: unauthenticated it is sent to Dex, which proves the route, its
# TLS and its policy are programmed (the oidc-auth check follows it in).
net_check_route() {
  local env="$1" r
  sc_ctx http-route "$env" data_path
  to_dex() { r="$(net_https "$env" / -o /dev/null -w '%{http_code} %{redirect_url}' 2>/dev/null || true)"; [[ "$r" == "302 $DEX_ISSUER/"* ]]; }
  eventually 100 to_dex || sc_fail "GET https://net-$env.$DOMAIN/ through the public gateway answered ${r:-nothing}, want a redirect to Dex"
  pass "http-route in $env: HTTPS to net-$env.$DOMAIN is served and sent to Dex: ${r:0:100}"
}

# net_check_oidc ENV — a login round trip: GET the route, follow it to Dex,
# post the admin's password to Dex's login form, follow the code back to
# the route's callback, where Envoy exchanges it, and land on the backend
# with the session cookie; agnhost answers /hostname with its pod's name.
net_check_oidc() {
  local env="$1" jar="$WORK/$1-cookies" login form pw body
  sc_ctx oidc-auth "$env" data_path
  pw="$(kubectl -n "$IDP_NS" get secret pacto-dashboard-oidc -o jsonpath='{.data.admin-password}' | base64 -d)"
  [ -n "$pw" ] || sc_fail "the chart generated no Dex admin password in pacto-dashboard-oidc"
  rm -f "$jar"
  # Dex with only its password database sends the browser straight to its
  # login form; the form posts back to the URL it was served from.
  login="$(net_https "$env" /hostname -L -c "$jar" -b "$jar" -o "$WORK/$env-login.html" -w '%{url_effective}' 2>/dev/null || true)"
  [[ "$login" == "$DEX_ISSUER/auth/local"* ]] || sc_fail "the route did not lead to Dex's login form: ${login:-nothing}"
  form="$(sed -n 's/.*<form[^>]*action="\([^"]*\)".*/\1/p' "$WORK/$env-login.html" | head -1 | sed 's/&amp;/\&/g')"
  case "$form" in http*) ;; /*) form="https://pacto-dex.$IDP_NS.svc:5554$form" ;; *) form="$login" ;; esac
  body="$(curl -sS --max-time 20 --cacert "$KEYS/e2e-ca.crt" -L -c "$jar" -b "$jar" \
    --connect-to "net-$env.$DOMAIN:443:127.0.0.1:$NET_PUB_PORT" \
    --connect-to "pacto-dex.$IDP_NS.svc:5554:127.0.0.1:$NET_DEX_PORT" \
    --data-urlencode "login=admin@example.com" --data-urlencode "password=$pw" "$form" 2>&1 || true)"
  grep -q "^$NET_SVC-" <<<"$body" || sc_fail "the login round trip did not land on the backend: ${body:0:300}"
  net_https "$env" /hostname -o /dev/null -w '%{http_code}' -b "$jar" 2>/dev/null | grep -qx 200 \
    || sc_fail "the session cookie does not let a second request through"
  pass "oidc-auth in $env: admin logs in at Dex and reaches $body through net-$env.$DOMAIN with the session the gateway set"
}

# net_check_dns ENV — the DNSEndpoint is published in the zone and the
# name resolves to the record's target.
net_check_dns() {
  local env="$1" host="rec-$1.$DOMAIN" want got
  sc_ctx dns-record "$env" data_path
  [ "$env" = staging ] && want=192.0.2.10 || want=192.0.2.20
  resolves() { got="$(net_resolve "$host")"; [ "$got" = "$want" ]; }
  eventually 60 resolves || sc_fail "$host resolves to '${got:-nothing}' in the zone, want $want"
  pass "dns-record in $env: external-dns published $host A $want and the zone resolves it"
}

# net_check_observability ENV — an OTLP span and a metric posted to the
# collector the offering composed are accepted, and its own telemetry
# counts them as received.
net_check_observability() {
  local env="$1" xr port span metric got
  sc_ctx observability "$env" data_path
  xr="$(net_xr "$env" otel)"
  port="$NET_OTLP_PORT"
  kubectl -n "$APP_NS" get svc "$xr-collector" >/dev/null 2>&1 || sc_fail "no collector Service $xr-collector"
  local pid
  pid="$(pf_tcp "$APP_NS" "svc/$xr-collector" "$port" 4318)"
  span="$(jq -nc --arg t "$(date +%s)000000000" '{resourceSpans: [{resource: {attributes: [{key: "service.name", value: {stringValue: "e2e"}}]},
    scopeSpans: [{spans: [{traceId: "5b8efff798038103d269b633813fc60c", spanId: "eee19b7ec3c1b174", name: "e2e", kind: 1, startTimeUnixNano: $t, endTimeUnixNano: $t}]}]}]}')"
  metric="$(jq -nc --arg t "$(date +%s)000000000" '{resourceMetrics: [{resource: {attributes: [{key: "service.name", value: {stringValue: "e2e"}}]},
    scopeMetrics: [{metrics: [{name: "e2e.requests", sum: {aggregationTemporality: 2, isMonotonic: true, dataPoints: [{asInt: "1", timeUnixNano: $t}]}}]}]}]}')"
  for kv in "traces:$span" "metrics:$metric"; do
    got="$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "${kv#*:}" "http://127.0.0.1:$port/v1/${kv%%:*}" 2>/dev/null || true)"
    [ "$got" = 200 ] || { kill "$pid" 2>/dev/null || true; sc_fail "the collector answered ${got:-nothing} to an OTLP ${kv%%:*} post, want 200"; }
  done
  kill "$pid" 2>/dev/null || true
  # The collector's own telemetry, on the monitoring Service the operator
  # runs beside it, counts what its OTLP receiver accepted.
  pid="$(pf_tcp "$APP_NS" "svc/$xr-collector-monitoring" "$port" 8888)"
  counted() {
    curl -sS --max-time 5 "http://127.0.0.1:$port/metrics" 2>/dev/null \
      | awk '/^otelcol_receiver_accepted_(spans|metric_points)(_total)?\{.*receiver="otlp"/ { n[$1 ~ /spans/ ? "s" : "m"] += $NF } END { exit !(n["s"] > 0 && n["m"] > 0) }'
  }
  if ! eventually 20 counted; then
    kill "$pid" 2>/dev/null || true
    sc_fail "the collector's telemetry counts no accepted OTLP span and metric point"
  fi
  kill "$pid" 2>/dev/null || true
  pass "observability in $env: a span and a metric reached the collector $xr-collector, which counts them as accepted"
}

# net_check_sandbox ENV — the warm pool's sandbox runs under gVisor: its pod
# names RuntimeClass gvisor and its kernel is gVisor's, not the node's.
net_check_sandbox() {
  local env="$1" xr pod kernel node_kernel
  sc_ctx agent-sandbox "$env" data_path
  xr="$(net_xr "$env" sandbox)"
  running() {
    pod="$(kubectl -n "$APP_NS" get pods -l "agents.x-k8s.io/sandbox-template=$xr" -o json \
      | jq -r '[.items[] | select(.status.phase == "Running")][0].metadata.name // empty')"
    [ -n "$pod" ]
  }
  eventually 100 running || sc_fail "no sandbox of $xr runs: $(kubectl -n "$APP_NS" get pods -l "agents.x-k8s.io/sandbox-template=$xr" -o wide 2>&1)"
  [ "$(kubectl -n "$APP_NS" get pod "$pod" -o jsonpath='{.spec.runtimeClassName}')" = gvisor ] || sc_fail "$pod does not run under RuntimeClass gvisor"
  kernel="$(kubectl -n "$APP_NS" exec "$pod" -- cat /proc/version 2>&1 || true)"
  node_kernel="$(docker exec "$CLUSTER-control-plane" cat /proc/version)"
  # gVisor's Sentry answers for the kernel: it never reports the host's.
  if [ -z "$kernel" ] || [ "$kernel" = "$node_kernel" ] || ! grep -q '^Linux version 4\.4\.0' <<<"$kernel"; then
    sc_fail "$pod does not run in gVisor's kernel: '$kernel' (the node runs '$node_kernel')"
  fi
  pass "agent-sandbox in $env: $pod runs under RuntimeClass gvisor in gVisor's kernel ($(cut -c1-40 <<<"$kernel"))"
}

# net_check_kata_refused ENV — the kata adapter refuses on a cluster with
# no RuntimeClass kata: its composite reads Composed False
# RuntimeClassNotFound and not Ready, and nothing was composed.
net_check_kata_refused() {
  local env="$1" xr c
  sc_ctx agent-sandbox-kata "$env" data_path
  xr="$(net_xr "$env" kata)"
  refused() { c="$(xr agentsandboxes "$xr" | jq -c '[.status.conditions[]? | select(.type == "Composed" or .type == "Ready") | {type, status, reason}] | sort_by(.type)')"; \
    jq -e 'any(.[]; .type == "Composed" and .status == "False" and .reason == "RuntimeClassNotFound") and any(.[]; .type == "Ready" and .status == "False")' <<<"$c" >/dev/null; }
  eventually 60 refused || sc_fail "the composite $xr was not refused RuntimeClassNotFound: ${c:-no composite}"
  always 5 sh -c "! kubectl -n $APP_NS get sandboxtemplates.extensions.agents.x-k8s.io/$xr sandboxwarmpools.extensions.agents.x-k8s.io/$xr networkpolicies.networking.k8s.io/$xr-egress >/dev/null 2>&1" \
    || sc_fail "the refused composite $xr composed a template, a warm pool or a NetworkPolicy"
  pass "agent-sandbox kata in $env: the kata adapter refuses RuntimeClassNotFound and composes nothing"
}

# net_inference_stub ENV — KServe's part on a cluster with no GPU: an
# OpenAI-compatible stub as the predictor Service the InferenceService
# names, and the InferenceService's Ready condition once it serves.
# ponytail: the stub stands in for KServe's controller and vLLM; a cluster
# with GPUs runs the real ones and this function is not called.
net_inference_stub() {
  sc_ctx model "$1" inference_stub
  local xr
  xr="$(net_xr "$1" llm)"
  kubectl -n "$APP_NS" apply -f - >/dev/null <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: $xr-predictor}
spec:
  selector: {matchLabels: {app: $xr-predictor}}
  template:
    metadata: {labels: {app: $xr-predictor}}
    spec:
      containers:
        - name: stub
          image: $STUB_IMG
          command: [python3, -c]
          args:
            - |
              import json, http.server
              class H(http.server.BaseHTTPRequestHandler):
                  def do_POST(self):
                      req = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
                      body = json.dumps({"id": "e2e", "object": "chat.completion", "model": req.get("model", ""),
                          "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": "pong from the inference stub"}}],
                          "usage": {"prompt_tokens": 1, "completion_tokens": 5, "total_tokens": 6}}).encode()
                      self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
              http.server.ThreadingHTTPServer(("", 8080), H).serve_forever()
          ports: [{containerPort: 8080}]
---
apiVersion: v1
kind: Service
metadata: {name: $xr-predictor}
spec: {selector: {app: $xr-predictor}, ports: [{port: 80, targetPort: 8080}]}
YAML
  kubectl -n "$APP_NS" rollout status "deploy/$xr-predictor" --timeout=180s >/dev/null || sc_fail "the inference stub did not start"
  isvc() { kubectl -n "$APP_NS" get inferenceservices.serving.kserve.io "$xr" >/dev/null 2>&1; }
  eventually 100 isvc || sc_fail "the model composed no InferenceService $xr"
  kubectl -n "$APP_NS" patch inferenceservices.serving.kserve.io "$xr" --subresource=status --type=merge \
    -p '{"status":{"conditions":[{"type":"Ready","status":"True","lastTransitionTime":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}]}}' >/dev/null \
    || sc_fail "marking the InferenceService $xr served failed"
}

# net_check_model ENV — a chat completion from a workload of the
# environment, with its ServiceAccount token for the model's audience, to
# the endpoint the composite reports: the gateway admits it and the
# inference stub answers.
net_check_model() {
  local env="$1" xr endpoint model token out unauthenticated
  sc_ctx model "$env" data_path
  xr="$(net_xr "$env" llm)"
  endpoint="$(xr models "$xr" | jq -r '.status.endpoint // empty')"
  model="$(xr models "$xr" | jq -r '.status.model // empty')"
  [ -n "$endpoint" ] && [ -n "$model" ] || sc_fail "the composite $xr reports no endpoint or model: $(xr models "$xr" | jq -c .status)"
  token="$(kubectl -n "$APP_NS" create token default --audience "$xr" --duration 10m)"
  ask() {
    out="$(kubectl -n "$APP_NS" run "llmq-$RANDOM" --rm -i --restart=Never --quiet --image="$AGNHOST_IMG" --command -- \
      curl -sS --max-time 10 -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H "x-ai-eg-model: $model" \
      -d "{\"model\": \"$model\", \"messages\": [{\"role\": \"user\", \"content\": \"ping\"}]}" "$endpoint/chat/completions" 2>&1 || true)"
    jq -e '.choices[0].message.content == "pong from the inference stub"' <<<"$out" >/dev/null 2>&1
  }
  eventually 40 ask || sc_fail "$endpoint/chat/completions did not answer through the gateway: ${out:0:300}"
  unauthenticated="$(kubectl -n "$APP_NS" run "llmq-$RANDOM" --rm -i --restart=Never --quiet --image="$AGNHOST_IMG" --command -- \
    curl -sS -o /dev/null -w '%{http_code}' --max-time 10 -H 'Content-Type: application/json' -H "x-ai-eg-model: $model" \
    -d '{"messages": []}' "$endpoint/chat/completions" 2>&1 || true)"
  [ "$unauthenticated" = 401 ] || sc_fail "a call with no workload token answered '$unauthenticated', want 401"
  pass "model in $env: $endpoint serves $model to a workload token (the inference stub answers) and refuses a call without one (401)"
}

# net_check_pacto ENV — the child installation comes up in its cluster and
# answers: its operator is Available, its dashboard Service answers, the
# HelmRelease is suspended once Ready (the child governs itself) and the
# composite names the child's endpoint.
net_check_pacto() {
  local env="$1" xr port="$NET_CHILD_PORT" code
  sc_ctx pacto "$env" data_path
  xr="$(net_xr "$env" child)"
  available() { [ "$(net_child "$env" "$APP_NS" "$port" -n pacto-operator-system get deploy pacto-operator -o jsonpath='{.status.conditions[?(@.type=="Available")].status}' 2>/dev/null)" = True ]; }
  eventually 200 available || sc_fail "the child operator never read Available in child-$env: $(net_child "$env" "$APP_NS" "$port" -n pacto-operator-system get deploy,pods 2>&1 | tail -10)"
  answers() {
    code="$(net_child "$env" "$APP_NS" "$port" get --raw "/api/v1/namespaces/pacto-operator-system/services/pacto-operator-dashboard:http/proxy/" 2>/dev/null | head -c 200 || true)"
    [ -n "$code" ]
  }
  eventually 100 answers || sc_fail "the child's dashboard Service pacto-operator-dashboard does not answer"
  suspended() { [ "$(kubectl -n "$APP_NS" get helmreleases.helm.toolkit.fluxcd.io "$xr-pacto" -o jsonpath='{.spec.suspend}')" = true ]; }
  eventually 60 suspended || sc_fail "the HelmRelease $xr-pacto was not suspended once the child was Ready"
  [ "$(xr pactoinstallations "$xr" | jq -r .status.endpoint)" = "http://pacto-operator-dashboard.pacto-operator-system.svc:3000" ] \
    || sc_fail "the composite $xr reports another endpoint: $(xr pactoinstallations "$xr" | jq -c .status)"
  pass "pacto in $env: the child Pacto runs in child-$env, its dashboard answers and the parent let go of its release"
}

# net_child_kept ENV — retiring the pacto configuration left the child
# installation running in its cluster: it governs itself, as the pacto
# adapter promises. Its pods, synced into the environment's namespace, carry
# shop's labels, so the run removes the child cluster before sc_retired.
net_child_kept() {
  sc_ctx pacto "$1" retire
  net_child "$1" "$APP_NS" "$NET_CHILD_PORT" -n pacto-operator-system get deploy pacto-operator >/dev/null 2>&1 \
    || sc_fail "retiring the pacto configuration removed the child installation, which governs itself"
  helm uninstall "child-$1" -n "$APP_NS" --wait >/dev/null || sc_fail "removing the child cluster child-$1 failed"
  pass "pacto in $1: the child installation outlived its retire and the run removed its cluster"
}

# net_retired ENV FAMILY — beside sc_retired, which reads the labelling
# contract: nothing named after a configuration of the family in ENV is left
# either (the kinds sc_left does not list, such as sandbox templates, AI
# gateway routes and inference services), no DNS record resolves and no
# sandbox pod runs.
net_retired() {
  local env="$1" leftover kinds
  sc_ctx "$2" "$env" retire
  case "$2" in
    edge)
      kinds="tlscertificates.$GROUP,routes.$GROUP,oidcauths.$GROUP,dnsrecords.$GROUP,certificates.cert-manager.io,gateways.gateway.networking.k8s.io,httproutes.gateway.networking.k8s.io,securitypolicies.gateway.envoyproxy.io,dnsendpoints.externaldns.k8s.io"
      ;;
    runtime)
      kinds="observabilities.$GROUP,agentsandboxes.$GROUP,models.$GROUP,pactoinstallations.$GROUP,opentelemetrycollectors.opentelemetry.io,instrumentations.opentelemetry.io,sandboxtemplates.extensions.agents.x-k8s.io,sandboxwarmpools.extensions.agents.x-k8s.io,inferenceservices.serving.kserve.io,aigatewayroutes.aigateway.envoyproxy.io,aiservicebackends.aigateway.envoyproxy.io,gateways.gateway.networking.k8s.io,securitypolicies.gateway.envoyproxy.io,backendtrafficpolicies.gateway.envoyproxy.io,helmreleases.helm.toolkit.fluxcd.io,ocirepositories.source.toolkit.fluxcd.io,configmaps,services"
      ;;
  esac
  gone() {
    # Everything named after a configuration of $NET_SVC in ENV (the
    # Stage's own pointer and the run's inference stub aside) and the pacto
    # adapter's chart source.
    leftover="$(kubectl -n "$APP_NS" get "$kinds" -o json 2>/dev/null | jq -r --arg p "$NET_SVC-" --arg e "-$env" --arg st "$NET_SVC-$env" \
      '[.items[] | .metadata.name as $n | select((($n | startswith($p)) and ($n | contains($e)) and $n != $st and ($n | endswith("-predictor") | not))
        or ($n | startswith("pacto-installer-" + $p))) | "\(.kind)/\($n)"] | join(" ")')"
    [ -z "$leftover" ] && [ -z "$(kubectl -n "$APP_NS" get secrets -o name | grep -E "/$NET_SVC-[a-z]+-$env" || true)" ]
  }
  eventually 120 gone || sc_fail "left behind: $leftover $(kubectl -n "$APP_NS" get secrets -o name | grep -E "/$NET_SVC-[a-z]+-$env" || true)"
  case "$2" in
    edge)
      local got
      no_record() { got="$(net_resolve "rec-$env.$DOMAIN")"; [ -z "$got" ]; }
      eventually 60 no_record || sc_fail "rec-$env.$DOMAIN still resolves to $got"
      ;;
    runtime)
      [ -z "$(kubectl -n "$APP_NS" get pods -l agents.x-k8s.io/sandbox-template -o name)" ] || sc_fail "a sandbox pod is left"
      ;;
  esac
  pass "retire in $env: nothing the $2 family composed in $env is left"
}
