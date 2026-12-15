# Install and upgrade

Install the operator with one Helm command, pick how much it may do in your
cluster and keep it current with `helm upgrade`.

Four steps take an empty cluster to a first verdict on the dashboard the
operator deploys for you. Chart coordinates are on
[published artifacts](artifact-hub.md) and every value is on the
[Helm reference](helm-reference.md).

Select a step for its commands and expected output:

```mermaid
flowchart LR
    %% caption: From an empty cluster to your first verdict, plus the paths you take later.
    accTitle: Install and upgrade the Kubernetes operator
    accDescr: Check the prerequisites, choose a profile, install the chart with Helm, verify the install and bind your first contract. Upgrading, changing settings, running the dashboard as a container and uninstalling are separate paths.
    pre("Prerequisites"):::service --> profile{{"Pick a profile"}}:::gate
    profile --> helm("helm install"):::core
    helm --> verify{{"Verify"}}:::gate
    verify --> bind("Bind a contract"):::core
    subgraph other["Later"]
        direction TB
        upgrade[["helm upgrade"]]:::stage
        settings("Change settings"):::core
        docker("Dashboard container"):::external
        uninstall("Uninstall"):::bad
    end
    upgrade -.-> helm
```

- One `helm install` installs the operator, its CRDs and a dashboard.
- The `profile` value decides how much the operator may write (`observe`, `govern` or `platform`) and `scope` decides where (`cluster` or `namespace`).
- An upgrade is one `helm upgrade`, which updates the CRDs too.
- `Unknown` is the expected first verdict: nothing contradicted the contract and some claims could not be observed yet.

<div class="pd-details" markdown>
<section data-for="pre" data-kicker="Step 1 of 4" markdown>

## Prerequisites

- A Kubernetes cluster, watched whole or as a list of namespaces
  ([run with least privilege](access-and-security.md#the-operators-own-rights)). The chart declares no
  `kubeVersion` floor; the acceptance suite runs on the default
  [kind](https://kind.sigs.k8s.io/) release.
- Helm 3.8 or newer (OCI registry support).
- Cluster-admin permissions to install the CRDs and the operator's roles (see
  [RBAC](rbac.md)).
- No Pod Security exemption for the release namespace: the operator, the
  dashboard and the Evidence Server run under `restricted`.
- The [`pacto` CLI](../../quickstart.md#step-1-of-5-install-pacto) for the steps after the install.
- Network access from the cluster to the registry holding your contracts. For a
  private repository, name a pull Secret in `spec.contractRef.pullSecretRef`;
  without one a private contract reports `Unknown`.

</section>
<section data-for="profile" data-kicker="Step 2 of 4" markdown>

## Pick a profile

The chart value `profile` is one ordered level of what Pacto may write:
`observe` reads only, `govern` (the default) adds contracts, gates and
approvals over your GitOps tool and `platform` also applies and provisions.
The value `scope` says where Pacto acts, `cluster` (the default) or
`namespace`, and `namespace` wins where they disagree. A signed
[settings declaration](#change-settings) moves between levels. The chart
refuses `default` (now `govern`) and `hardened` (now `scope: namespace`).

Under `govern` one ClusterRole watches the cluster and the managed dashboard
runs with sign-in; delivery and the node agent stay off.

### observe { #observe }

A first look with no contract: `--set profile=observe` writes nothing outside
the release namespace and shows the inferred services, owners and first risks.

| Control | Under observe |
|---|---|
| Cluster-wide RBAC | `get`, `list` and `watch`, plus `create` on SubjectAccessReviews and TokenReviews. Writes stay in release-namespace Roles |
| Managed dashboard | Runs; the chart renders its ClusterRole and the operator applies none |
| Pacto objects | Read, never reconciled. Their verdict reads `unknown` with the limitation `OBSERVE_PROFILE` |
| Delivery, node agent, the Flux gate | Refused: `profile observe writes nothing outside its namespace: set delivery.enabled=false`, and likewise for `nodeAgent.enabled`, `adoption.flux.gate`, `delivery.environments.createNamespaces`, `platform.flux.install`, `platform.crossplane.install` and `dex.rbac.createClusterScoped` |
| A second level beside it | Refused: `profile is one level, observe, govern or platform: got observe,platform` |
| Adoption declarations | Read and listed; the block plan of an OCI step refuses with `ReadOnlyProfile` |

### Scope namespace { #scope-namespace }

For a reviewer who signs off on namespaced privilege only:

```bash
kubectl create namespace pacto-operator-system
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system \
  --set scope=namespace \
  --set 'controller.watchNamespaces={payments,ledger}'
```

The chart renders no ClusterRole, managed dashboard, node agent or Pacto
delivery. Without `controller.watchNamespaces` the install fails with
`scope namespace needs controller.watchNamespaces`; a value that adds
cluster-wide privilege fails with its own message.

#### Controls under scope namespace { #controls-under-scope-namespace }

| Control | Under scope namespace | How to turn it back on |
|---|---|---|
| Cluster-wide RBAC | Not rendered; each watched namespace gets a Role | Set `scope: cluster` and empty `controller.watchNamespaces` |
| Managed dashboard, its Service, Ingress and HTTPRoute | Off | Set `scope: cluster`; meanwhile run `pacto dashboard --detected k8s:<ns>/<fullname>-detected` |
| MCP endpoint at `/mcp` | Off with the managed dashboard | Set `scope: cluster` |
| Member review channel (`hub.url`) | Off | Set `scope: cluster`, then `hub.url` |
| Anonymous dashboard | Refused | Set `scope: cluster`, then `dashboard.auth.allowAnonymous=true` |
| Node agent | Refused | Set `scope: cluster`, then `nodeAgent.enabled=true` |
| Pacto delivery and the packaged Flux | Refused | Set `scope: cluster`, then `delivery.enabled=true` or `profile: platform` |
| CRDs | Installed | Set `crds.install=false` and apply them yourself |
| Evidence Server | Off until `evidence.enabled=true` | Set `evidence.enabled=true` |

### Platform { #platform }

`--set profile=platform` turns probing and metrics observation `on` in every
watched namespace and turns on Pacto delivery with the
[manifest inspector](delivery-setup.md#how-a-change-moves). It adds the read of
ServiceMonitors and PodMonitors, delivery's cluster roles, the promoter's Flux
grants and the Evidence Server lifecycle. To observe only labelled namespaces,
use `--set profile=govern --set delivery.enabled=true`.

### The packaged Flux

`platform.flux.install=true` installs upstream Flux 2.10.1, images pinned by
digest, with cross-namespace references and remote bases off. The chart
refuses it outside `platform`, under scope namespace and when another Flux
runs (`Flux is already installed: leave platform.flux.install false`), which
`helm template` cannot see ([platform mode](delivery-setup.md#platform-mode)).

<a id="what-platform-turns-on-when-the-cluster-supports-it"></a>

### What platform turns on when the cluster supports it {#what-platform-mode-turns-on}

Each piece runs only where its prerequisite holds. The rows of
`pacto fleet providers` and Detected providers on Data sources say whether
each one is on and why.

| Piece | Prerequisite | How to turn it off |
|---|---|---|
| Evidence Server | The registry serves OCI Referrers, a subject or subject prefix is set and the trust Secret holds a public key | Remove the public keys from the trust Secret, or leave profile platform |
| Recorder | Delivery renders, a streams repository and exactly one complete signing method | `delivery.recorder.enabled=false` |
| Crossplane | Installed only with `platform.crossplane.install=true` | `platform.crossplane.install=false` |
| Provider adapter | Crossplane serves its API, the Evidence Server runs and the recorder published its identity | `crossplane.adapter.enabled=false` |
| Namespace guard | The adapter, the recorder and a known Crossplane namespace | `platform.namespaceGuard.enabled=false` |

### Crossplane

Under platform with no Crossplane, the `Crossplane` row proposes the bootstrap:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set platform.crossplane.install=true
```

It fails when another Crossplane runs. Turning it off removes the core and
keeps its CRDs and claims. The [first-party adapter](../../provision-infrastructure.md#read-the-plan)
writes the claims of installed XRDs and never Secrets. It reads Gateways,
HTTPRoutes, GRPCRoutes, NetworkPolicies, Certificates and DNSEndpoints, so
each report names the objects a composite composed with one condition each,
and gets the `cilium` and `calico-node` DaemonSets by name, the evidence a
NetworkPolicy is enforced.

### Gateway, certificates and DNS

Each install is off by default, runs through Flux from a pinned chart and is
refused over a running install
([expose a service](../../contract-reference/index.md#expose-a-service)).

| Value | What it does |
|---|---|
| `platform.gateway.install` | Installs Envoy Gateway and creates the GatewayClasses `pacto` (a LoadBalancer Service) and `pacto-internal` (a ClusterIP Service) |
| `platform.certManager.install` | Installs cert-manager. The ClusterIssuers stay yours |
| `platform.externalDNS.install` | Installs external-dns for the names under `platform.allowed.domains` only. Needs `platform.externalDNS.provider`; grant the zone through `platform.externalDNS.serviceAccountAnnotations`, since static keys are refused |
| `platform.allowed.domains`, `platform.allowed.issuers`, `platform.allowed.identityProviders`, `platform.allowed.models` | The installation's allowed lists, which the provision gate checks. An empty list allows nothing |

They run as `<fullname>-idp-installer`, which holds no RBAC verb.

### Namespace guard

In the namespaces Pacto manages (labelled
`delivery.pacto.trianalab.io/managed-by=pacto`), infrastructure comes only
through offerings:

- A create, or a `spec` change, of a claim or namespaced XR by anyone but the
  adapter, Crossplane and break-glass is refused with
  [`NamespaceNotOwned`](../../refusal-reference.md#provision).
- Labels, finalizers, status and deletes pass, so Argo CD, Flux and the garbage
  collector keep working.
- The next step: `pacto block list --kind offering --consumable`, add one as a dependency
  and run `pacto block plan service/<name>`.
- Off: `platform.namespaceGuard.enabled=false`, profile observe or govern and
  scope namespace remove the policies and keep every resource in place.

### Inferred offerings

Under every profile, a cluster-wide operator with `registry` set reads each
XRD and pushes it as a signed [inferred offering](../../contract-reference/index.md#inferred-offerings).
Turn it off with `crossplane.offerings.enabled=false`.

</section>
<section data-for="helm" data-kicker="Step 3 of 4" markdown>

## Install with Helm

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace
```

Pin the published chart with `--version`:

--8<-- "integrations/kubernetes/docs/generated/_install-command.md"

To manage the CRDs yourself, set `crds.install=false` and apply them first:

--8<-- "integrations/kubernetes/docs/generated/_crd-apply.md"

!!! note "At chart defaults the operator writes the dashboard's own RBAC"

    The operator writes the `pacto-dashboard` ClusterRole and binding by name
    and holds no `escalate` or `bind`, so it grants only rights it holds. Use
    `--set dashboard.enabled=false` and run the
    [dashboard container](#kubernetes-deployment) yourself.

### Common overrides

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set 'controller.watchNamespaces={payments,ledger}' \
  --set metrics.serviceMonitor.enabled=true \
  --set dashboard.enabled=false
```

- `profile` selects `observe`, `govern` or `platform`, and `scope` selects
  `cluster` or `namespace` ([pick a profile](#pick-a-profile)).
- `controller.watchNamespaces` watches only the listed namespaces.
- `registry` names the installation registry; the dashboard lists every
  golden path and offering published under it.
- `hub.url` makes an approved member dial its hub
  ([Member clusters](../../multi-cluster.md#review-people-through-a-live-channel)).
- `nodeAgent.enabled` runs the [runtime conformance](../../runtime-conformance.md#the-kubernetes-node-agent)
  agent on every node.
- `controller.probing` and `controller.metricsObservation` default to `auto`:
  a namespace owner turns them on with
  `kubectl label ns payments pacto.trianalab.io/observe=probing`
  ([opt-in features](troubleshooting.md#opt-in-features)).

The CRDs belong to one release: a second release needs `crds.install=false`,
or its install fails with `invalid ownership metadata`. Keep the dashboard
private (`ClusterIP`, reached with `kubectl port-forward`) until
[sign-in](access-and-security.md#sign-in) protects it.

### Turn on the registry-backed features

`--set registry=europe-docker.pkg.dev/acme/pacto` is the one trust decision.
The operator then pushes the cluster's signed target snapshot to
`<registry>/pacto-targets` and inferred contracts to `pacto-inferred`, signed
with the Secret `pacto-operator-installation-key`. Give `pacto-targets` its own
read ACL: it reads every namespace's Pacto status. The delivery namespace
(`pacto-delivery`) is for cluster admins only. On first install a Job imports
the starter catalog's canonical offerings into `<registry>`, signed with the
installation key, and keeps every offering you already published under the
same name. After an upgrade the newer catalog waits as a pending draft a
person publishes. `starterCatalog.import=false` turns it off; see
[What a fresh install holds](../../contract-reference/index.md#what-a-fresh-install-holds).

| Registry | Credential |
|---|---|
| GAR or GCR | GKE workload identity on the operator ServiceAccount |
| ECR | EKS IRSA or EKS Pod Identity |
| ACR | Azure workload identity |
| GHCR or other | `registryPullSecret: <namespace>/<name>`, with push on `<registry>/pacto-*` |

### Offline trace sources for the dashboard

Observed dependencies can come from offline OTLP/JSON trace exports the
operator mounts read-only:

```yaml
dashboard:
  enabled: true
  observation:
    sources:
      - name: orders                      # stable Data Source identity
        file: traces.json                 # relative to this source's mount
        existingClaim: orders-trace-export
```

The dashboard also receives OTLP/HTTP JSON on port 4318 of the
`pacto-dashboard` Service, from pods in the cluster only.

</section>
<section data-for="verify" data-kicker="Step 4 of 4" markdown>

## Verify the install

```bash
kubectl -n pacto-operator-system get deploy
```

```text
NAME              READY   UP-TO-DATE   AVAILABLE   AGE
pacto-dashboard   1/1     1            1           16s
pacto-operator    1/1     1            1           21s
```

`pacto-operator` is the controller Helm created and `pacto-dashboard` is the
one the controller created. If a Deployment never becomes available, read
`kubectl -n pacto-operator-system logs deploy/pacto-operator`. A healthy start
ends with the dashboard reconciler:

```text
INFO  dashboard  Starting dashboard reconciler  {"enabled": true, "image": "ghcr.io/trianalab/pacto/dashboard:4.6.1", ...}
INFO  Starting Controller  {"controller": "pacto", "controllerKind": "Pacto"}
INFO  dashboard  Dashboard resources reconciled successfully
```

Forward the Service and open the printed sign-in link:

```bash
kubectl port-forward -n pacto-operator-system svc/pacto-dashboard 3000:3000 &
echo "http://127.0.0.1:3000/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
```

### Scraping the metrics

The `pacto-operator-metrics` Service exports five gauges on port 8443,
labelled `name` and `namespace`:

| Metric | What it is |
|---|---|
| `pacto_contract_status` | `1` for the resource's current status, `0` for every other. `NotEvaluated` is always `0`: the operator [never writes it](troubleshooting.md#notevaluated-is-reserved). |
| `pacto_readiness_score` | The derived readiness score, 0-100. |
| `pacto_readiness_gate` | `1` when the gate passes, `0` when it does not. |
| `pacto_readiness_status` | `Satisfied`, `BelowMinScore` or `Expired`. |
| `pacto_readiness_checks` | How many claims sit at each declared `status`. |

The readiness gauges exist only for contracts with a `readiness:` block.
`metrics.serviceMonitor.enabled` is `false`, and an unauthorised scrape gets
`403`, so grant a reader role to the ServiceAccount that scrapes:

```bash
kubectl create clusterrole pacto-metrics-reader \
  --non-resource-url=/metrics --verb=get
kubectl create clusterrolebinding pacto-metrics-reader \
  --clusterrole=pacto-metrics-reader \
  --serviceaccount=monitoring:prometheus-k8s
```

</section>
<section data-for="bind" data-kicker="Your first verdict" markdown>

## Bind your first contract

A `Pacto` resource points at a published contract and at the Service and
workload to observe. It is an output of the service block, so nobody writes
one with `kubectl`: admission refuses it with `WrittenOutsideBlock`. The
operator applies one for itself, the dashboard and the Evidence Server, each
pinned to the bundle of the running version (`selfContracts`; empty turns it
off). For your services, one of two paths writes it:

- **A service whose version ships a deploy artifact** carries its Pacto
  resource inside that artifact (`pacto init --delivery` writes
  `delivery/pacto.yaml`), and what applies the version applies it.
- **A service published only through its block** gets one in each environment
  it is placed in, written by the promoter from the block's `bindings.yaml`
  against the accepted version. It creates no Stage: Pacto checks the service
  and delivers nothing.

Set the bindings through the service block with `set_bindings` (`pacto_edit`
or `pacto_block_plan` take the same field), then a person publishes the plan:

```bash
pacto block plan service/orders --registry reg.example/acme \
  --set=set_bindings='{"interfaces": [{"interface": "http-api", "servicePort": "3000"}],
    "configurations": [{"configuration": "default", "kind": "ConfigMap", "name": "orders-config"}]}'
```

An interface has no port until a binding says which Service port serves it.
That is Kubernetes knowledge, so the platform-agnostic contract leaves it to
`bindings.yaml`. **`Unknown` is the expected first result** of a Pacto
resource with no bindings: nothing contradicts the contract, but the operator
cannot observe what it declares. `kubectl describe pacto <name>` names each
finding. See [Contract bindings](contract-bindings.md) for each binding, and
[Runtime observations](runtime-observations.md) for how a finding maps to a
status.

</section>
<section data-for="upgrade" data-kicker="Upgrade" markdown>

## Upgrade with Helm

--8<-- "integrations/kubernetes/docs/generated/_upgrade-command.md"

`helm upgrade` rebuilds the controller arguments from the chart, so a
hand-patched flag disappears. Within a major, `helm rollback pacto-operator`
leaves your `Pacto` resources untouched. The [changelog](../../changelog.md)
and the [migration guide](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md)
list what each release changes.

### Upgrading from 6.x

Chart 7.0.0 stores all six Pacto CRDs as `v1` and the operator rewrites every
stored object on startup. A CRD is migrated when this prints `["v1"]`:

```bash
kubectl get crd pactos.pacto.trianalab.io -o jsonpath='{.status.storedVersions}'
```

With `controller.watchNamespaces` the operator cannot migrate other
namespaces: run `kubectl get <crd> -A -o json | kubectl replace -f -` for each
CRD as a cluster admin, then patch its `status.storedVersions` to `["v1"]`.

### Hand older CRDs to Helm

CRDs from an older chart's `crds/` directory stop `helm upgrade` with
`invalid ownership metadata`. Hand them to your release once:

```bash
for crd in $(kubectl get crd -o name | grep -E '/[a-z]+\.pacto\.trianalab\.io$'); do
  kubectl label "$crd" app.kubernetes.io/managed-by=Helm --overwrite
  kubectl annotate "$crd" --overwrite \
    meta.helm.sh/release-name=pacto-operator \
    meta.helm.sh/release-namespace=pacto-operator-system
done
```

### Deprecated observation keys

`controller.enableProbing` and `controller.enableMetricsObservation` still
work. `controller.probing` and `controller.metricsObservation` replace them,
and the new key wins, even `auto` over a deprecated `true`.

### Pull secrets outside granted namespaces

The operator reads a pull secret only in the release namespace, the watched
namespaces and wherever `controller.secretGrants` names it as
`namespace/name`. Any other one reads `ContractValid=Unknown` with reason
`PullSecretNotGranted`. List the ones in use before you upgrade:

```bash
kubectl get pactos -A \
  -o jsonpath='{range .items[*]}{.metadata.namespace}/{.spec.contractRef.pullSecretRef}{"\n"}{end}'
```

--8<-- "integrations/kubernetes/docs/generated/_compatibility.md"

</section>
<section data-for="settings" data-kicker="Settings" markdown>

## Change settings { #change-settings }

A settings change is a signed declaration of the whole chart values document
that the operator applies. Plan it, then publish it:

```bash
pacto block plan settings --values settings.yaml --registry ghcr.io/acme \
  --detected k8s:pacto-operator-system/pacto-operator-detected
pacto block publish settings --values settings.yaml --registry ghcr.io/acme \
  --intent sha256:...
```

The plan diffs against the newest declaration in `<registry>/pacto-settings`
and checks the chart's schema. A key marked `x-pacto-tier: sensitive-person`
reads `SettingNeedsPerson`: only a person publishes it. The publish pushes the
next `settings-<n>` tag, or refuses a moved plan with `PlanStale`. The
operator applies the newest verified declaration to the ConfigMap
`<deployment>-settings` and restarts for a key marked `x-pacto-restart`.
To roll back, plan an earlier one with `--start revision:<digest>`.

The settings block still wins when a GitOps tool applies Pacto's own Helm
release: Git holds no setting. `--detected` lets the plan see the tool. The
operator also pushes the values to `<registry>/pacto-settings-values:values`,
a one-layer OCI artifact that holds `values.yaml`. Wire the tool once, and
every published change reaches the release with no `helm upgrade`. Flux reads
the ConfigMap, which the operator labels `reconcile.fluxcd.io/watch: Enabled`;
keep the HelmRelease in the release namespace:

```yaml
spec:
  valuesFrom:
    - kind: ConfigMap
      name: pacto-operator-settings
      valuesKey: values.yaml
```

Argo CD reads the values artifact as a second source of the Application:

```yaml
spec:
  sources:
    - repoURL: oci://ghcr.io/trianalab/pacto/charts
      chart: pacto-operator
      targetRevision: <chart version>
      helm:
        valueFiles: [$values/values.yaml]
    - repoURL: oci://ghcr.io/acme/pacto-settings-values
      targetRevision: values
      ref: values
```

The plan's `gitOpsPath` and the ConfigMap's state name the wiring. A release
that `helm` applies by hand takes the keys the operator applies itself; for
the others, such as `profile`, the state names the `helm upgrade` a person
runs. The dashboard's Settings page shows the same form, the plan, its code
and keys that need a second person.

</section>
<section data-for="docker" data-kicker="Standalone" markdown>

## Run the dashboard as a container

The same server as `pacto dashboard`, packaged as
`ghcr.io/trianalab/pacto/dashboard:<version>` with no `latest` tag. Without
sign-in it serves beyond loopback only with `PACTO_DASHBOARD_ALLOW_ANONYMOUS=true`:

```bash
docker run -p 127.0.0.1:3000:3000 -e PACTO_DASHBOARD_ALLOW_ANONYMOUS=true \
  -e PACTO_DASHBOARD_REPO=ghcr.io/org/svc-a,ghcr.io/org/svc-b \
  ghcr.io/trianalab/pacto/dashboard:4.6.1
```

Most `PACTO_DASHBOARD_*` variables map to the CLI flag of the same name; the
CLI reference lists [every variable](../../cli-reference.md#environment-variables).
Mount a kubeconfig at `/home/pacto/.kube/config` for the Kubernetes source.
A view older than a minute (rebuilt every 30 seconds) answers `partial` with
`SOURCE_STALE`.

### Operational endpoints

| Endpoint | Description |
|---|---|
| `GET /health` | Returns `{"status": "ok", "version": "..."}`. Use for liveness and readiness probes. |
| `GET /metrics` | Returns `{"serviceCount": N, "sourceCount": N}`. |
| `GET /api/stats` | Pacto outcomes over a window, from the run records in `PACTO_STATS_REGISTRY`. |
| `GET /badge/<service>/<metric>.svg` | The `ci-plan`, `match` or `completeness` badge of a service opted in with `PACTO_DASHBOARD_BADGES` ([badges](../../ci.md#add-a-badge)). It answers from the caller's view, and a missing, hidden or not opted-in service gets the same `404`. |
| `GET /openapi.json` | OpenAPI 3.1 specification, also at `/openapi.yaml` and `/openapi-3.0.json`. |
| `GET /docs` | Interactive API documentation. |

### Security

Without sign-in, anyone who reaches the port reads everything. Publish it to
`127.0.0.1`, put an authenticating proxy in front or set
`PACTO_DASHBOARD_OIDC_ISSUER_URL` ([sign-in](access-and-security.md#sign-in)).
Cross-origin writes get a `403` unless `--cors-origin` allows one client. Any
`Host` beyond loopback, IP addresses, cluster-internal names and
`PACTO_DASHBOARD_ALLOWED_HOSTS` gets a `403`, which stops DNS rebinding.

### Kubernetes deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: pacto-dashboard
spec:
  replicas: 1
  selector:
    matchLabels:
      app: pacto-dashboard
  template:
    metadata:
      labels:
        app: pacto-dashboard
    spec:
      containers:
        - name: dashboard
          image: ghcr.io/trianalab/pacto/dashboard:4.6.1
          ports:
            - containerPort: 3000
          env:
            # No sign-in here: put an authenticating proxy in front of it.
            - name: PACTO_DASHBOARD_ALLOW_ANONYMOUS
              value: "true"
            - name: PACTO_DASHBOARD_REPO
              value: "ghcr.io/org/svc-a,ghcr.io/org/svc-b"
          # A fleet build can starve /health of CPU: give liveness a few
          # seconds and three misses before a restart.
          livenessProbe:
            httpGet:
              path: /health
              port: 3000
            initialDelaySeconds: 10
            periodSeconds: 30
            timeoutSeconds: 5
            failureThreshold: 3
          # No CPU limit: a throttled dashboard misses its liveness probe.
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              memory: 512Mi
          securityContext:
            runAsNonRoot: true
            readOnlyRootFilesystem: true
            allowPrivilegeEscalation: false
          volumeMounts:
            - name: cache
              mountPath: /home/pacto/.cache
            - name: tmp
              mountPath: /tmp
      volumes:
        - name: cache
          emptyDir: {}
        - name: tmp
          emptyDir: {}
```

</section>
<section data-for="uninstall" data-kicker="Remove" markdown>

## Uninstall

```bash
helm uninstall pacto-operator --namespace pacto-operator-system
```

That removes the controller and everything owner-referenced to it. These
survive on purpose:

- **The CRDs and your `Pacto` resources**, marked
  `helm.sh/resource-policy: keep`, delivery CRDs and their history included.
  To leave delivery and keep your services running, see
  [Leave Pacto delivery](delivery-operations.md#leave-pacto-delivery).
- **The dashboard's cluster-scoped RBAC** and anything you created by hand.
- **The namespace** and **the delivery namespace** (`pacto-delivery`), which
  keeps its trust config and the recorder's signing key.

```bash
kubectl delete crd pactos.pacto.trianalab.io pactorevisions.pacto.trianalab.io \
  noderuntimeobservations.pacto.trianalab.io
kubectl delete crd stages.delivery.pacto.trianalab.io \
  operations.delivery.pacto.trianalab.io approvals.delivery.pacto.trianalab.io  # if delivery was enabled
kubectl delete clusterrole,clusterrolebinding pacto-dashboard
kubectl delete namespace pacto-operator-system
kubectl delete namespace pacto-delivery          # if delivery was on
```

</section>
</div>

## Try it

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace
kubectl -n pacto-operator-system get deploy
```

## Next

Find out why a status reads the way it does: [Troubleshooting and limits](troubleshooting.md).
