# Install and upgrade

Install the operator with one Helm command, pick how much it may do in your
cluster and keep it current with `helm upgrade`.

Four steps take an empty cluster to a first verdict on the dashboard the
operator deploys for you. The same page covers the profiles, upgrades, the
standalone dashboard container and uninstalling. Chart coordinates are on the
[published artifacts](artifact-hub.md) page and every value is on the
[Helm reference](helm-reference.md).

Select a step for its commands and expected output:

```mermaid
flowchart LR
    %% caption: From an empty cluster to your first verdict, plus the paths you take later.
    accTitle: Install and upgrade the Kubernetes operator
    accDescr: Check the prerequisites, choose a profile, install the chart with Helm, verify the install and bind your first contract. Upgrading, running the dashboard as a container and uninstalling are separate paths.
    pre("Prerequisites"):::service --> profile{{"Pick a profile"}}:::gate
    profile --> helm("helm install"):::core
    helm --> verify{{"Verify"}}:::gate
    verify --> bind("Bind a contract"):::core
    subgraph other["Later"]
        direction TB
        upgrade[["helm upgrade"]]:::stage
        docker("Dashboard container"):::external
        uninstall("Uninstall"):::bad
    end
    upgrade -.-> helm
```

- One `helm install` installs the operator, its CRDs and a dashboard.
- The `profile` value decides how much the operator may do: `default`, `hardened` or `idp`.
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

The chart value `profile` selects how much the operator may do. It takes
`default`, `hardened` or `idp`, or the list `{hardened,idp}`, where hardened
wins. `default` watches the whole cluster with one ClusterRole and runs the
managed dashboard with sign-in; delivery and the node agent stay off.

### hardened

For a reviewer who signs off on namespaced privilege only:

```bash
kubectl create namespace pacto-operator-system
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system \
  --set profile=hardened \
  --set 'controller.watchNamespaces={payments,ledger}'
```

The chart renders no ClusterRole, no managed dashboard, no node agent and no
Pacto delivery. Without `controller.watchNamespaces` the install fails with
`profile hardened needs controller.watchNamespaces`, and a value that adds
cluster-wide privilege fails it with its own message.

#### Controls under hardened

| Control | Under hardened | How to turn it back on |
|---|---|---|
| Cluster-wide RBAC | Not rendered; each watched namespace gets a Role | Leave profile hardened and empty `controller.watchNamespaces` |
| Managed dashboard, its Service, Ingress and HTTPRoute | Off | Leave profile hardened; meanwhile run `pacto dashboard --detected k8s:<ns>/<fullname>-detected` |
| MCP endpoint at `/mcp` | Off with the managed dashboard | Leave profile hardened |
| Member review channel (`hub.url`) | Off | Leave profile hardened, then set `hub.url` |
| Anonymous dashboard | Refused | Leave profile hardened, then set `dashboard.auth.allowAnonymous=true` |
| Node agent | Refused | Leave profile hardened, then set `nodeAgent.enabled=true` |
| Pacto delivery and the packaged Flux | Refused | Leave profile hardened, then set `delivery.enabled=true` or `profile: idp` |
| CRDs | Installed | Set `crds.install=false` and apply them yourself |
| Evidence Server | Off until `evidence.enabled=true` | Set `evidence.enabled=true` |

### idp

<!-- TODO(494-rebase): 511-S9 renames profile idp to platform; write profile: platform (and its values) here once it lands. -->

For a platform team that runs Pacto as its platform layer:
`--set profile=idp` turns probing and metrics observation `on` in every
watched namespace and turns Pacto delivery on, with the
[manifest inspector](delivery-setup.md#how-a-change-moves). It adds the read of
ServiceMonitors and PodMonitors, delivery's cluster roles, the promoter's Flux
grants and the Evidence Server lifecycle in the release namespace. To observe
only labelled namespaces, use `--set profile=default --set delivery.enabled=true`.

### The packaged Flux

`idp.flux.install=true` installs upstream Flux 2.10.1 with this release, with
cross-namespace references, remote bases and the notification-controller
turned off. The privilege is upstream's, listed in the chart README. The chart
refuses the value outside `idp` and when another Flux already runs
(`Flux is already installed: leave idp.flux.install false`); `helm template`
cannot look, so check first ([platform mode](delivery-setup.md#platform-mode)).

### What platform mode turns on when the cluster supports it {#what-platform-mode-turns-on}

Each piece runs only where its prerequisite holds. The rows of
`pacto fleet providers` and Detected providers on Data sources say whether
each one is on and why.

| Piece | Prerequisite | How to turn it off |
|---|---|---|
| Evidence Server | The registry serves OCI Referrers, a subject or subject prefix is set and the trust Secret holds a public key | Remove the public keys from the trust Secret, or leave profile idp |
| Recorder | Delivery renders, a streams repository and exactly one complete signing method | `delivery.recorder.enabled=false` |
| Crossplane | Installed only with `idp.crossplane.install=true` | `idp.crossplane.install=false` |
| Provider adapter | Crossplane serves its API, the Evidence Server runs and the recorder published its identity | `crossplane.adapter.enabled=false` |
| Namespace guard | The adapter, the recorder and a known Crossplane namespace | `idp.namespaceGuard.enabled=false` |

### Crossplane

Under idp with no Crossplane, the `Crossplane` row proposes the bootstrap:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set idp.crossplane.install=true
```

It installs upstream Crossplane with its own cluster-wide privilege, and the
install fails when another Crossplane runs. Turning it off removes the core and
keeps its CRDs and claims. The [first-party adapter](../../provision-infrastructure.md#read-the-plan)
then writes the claims of installed XRDs and never Secrets.

### Gateway, certificates and DNS

Each install is off by default, runs through Flux from a chart pinned by
digest and is refused over a running install. See
[Expose a service over HTTPS](../../contract-reference/index.md#expose-a-service).

| Value | What it does |
|---|---|
| `idp.gateway.install` | Installs Envoy Gateway and creates the GatewayClasses `pacto` (a LoadBalancer Service) and `pacto-internal` (a ClusterIP Service) |
| `idp.certManager.install` | Installs cert-manager. The ClusterIssuers stay yours |
| `idp.externalDNS.install` | Installs external-dns for the names under `idp.allowed.domains` only. Needs `idp.externalDNS.provider`; grant the zone through `idp.externalDNS.serviceAccountAnnotations`, since static keys are refused |
| `idp.allowed.domains`, `idp.allowed.issuers`, `idp.allowed.identityProviders`, `idp.allowed.models` | The installation's allowed lists, which the provision gate checks. An empty list allows nothing |

These installs run as the ServiceAccount `<fullname>-idp-installer`, which
holds no RBAC verb; the chart README lists the privilege each product adds.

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
- Off: `idp.namespaceGuard.enabled=false` keeps every resource in place.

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

Pin a chart version with `--version` for a reproducible install. The currently
published chart:

--8<-- "integrations/kubernetes/docs/generated/_install-command.md"

To manage the CRDs yourself, set `crds.install=false` and apply them first:

--8<-- "integrations/kubernetes/docs/generated/_crd-apply.md"

!!! warning "At chart defaults the operator can escalate its own privileges"

    Managing the dashboard means creating its RBAC, so the default install
    grants the operator `create` on `clusterroles` and `clusterrolebindings`.
    Use `--set dashboard.enabled=false` if that does not fit your threat model,
    and run the [dashboard container](#kubernetes-deployment) yourself.

### Common overrides

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set 'controller.watchNamespaces={payments,ledger}' \
  --set metrics.serviceMonitor.enabled=true \
  --set dashboard.enabled=false
```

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
The operator then publishes the cluster's signed target snapshot to
`<registry>/pacto-targets`, pushes inferred contracts to `pacto-inferred` and
signs both with the installation key Secret
`pacto-operator-installation-key`. Give `pacto-targets` its own read ACL: it
reads every namespace's Pacto status. Delivery stays off until
`delivery.enabled=true`, and its namespace (`pacto-delivery`) is for cluster
admins only.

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

The dashboard publishes its own contract, so you can bind a real one without
pushing anything. Save this as `pacto-dashboard.yaml`:

```yaml
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata:
  name: pacto-dashboard
  namespace: pacto-operator-system
spec:
  contractRef:
    oci: ghcr.io/trianalab/pacto/dashboard-contract
  target:
    serviceName: pacto-dashboard
    interfaceBindings:
      - interface: http-api
        servicePort: 3000
```

```bash
kubectl apply -f pacto-dashboard.yaml
kubectl get pactos -n pacto-operator-system
```

```text
NAME              STATUS    SERVICE           VERSION   ERRORS   WARNINGS   LAST RECONCILED   AGE
pacto-dashboard   Unknown   pacto-dashboard   3.2.1     0        0          19s               30s
```

`Unknown` with zero errors means nothing contradicted the contract and some
claims could not be observed. `kubectl describe pacto pacto-dashboard -n
pacto-operator-system` names each one; [Contract bindings](contract-bindings.md)
shows how to bind the rest.

</section>
<section data-for="upgrade" data-kicker="Upgrade" markdown>

## Upgrade with Helm

--8<-- "integrations/kubernetes/docs/generated/_upgrade-command.md"

`helm upgrade` rebuilds the controller arguments from the chart, so set opt-in
features through chart values: a hand-patched flag disappears. Within a major,
`helm rollback pacto-operator` reverts what the chart owns and leaves your
`Pacto` resources untouched. The [changelog](../../changelog.md) and the
[migration guide](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md)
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
<section data-for="docker" data-kicker="Standalone" markdown>

## Run the dashboard as a container

The same server as `pacto dashboard`, packaged as
`ghcr.io/trianalab/pacto/dashboard:<version>`. The tag matches the Pacto
release, with no `latest`. Without sign-in it refuses to serve beyond loopback
unless `PACTO_DASHBOARD_ALLOW_ANONYMOUS=true` allows it:

```bash
docker run -p 127.0.0.1:3000:3000 -e PACTO_DASHBOARD_ALLOW_ANONYMOUS=true \
  -e PACTO_DASHBOARD_REPO=ghcr.io/org/svc-a,ghcr.io/org/svc-b \
  ghcr.io/trianalab/pacto/dashboard:4.6.1
```

Most `PACTO_DASHBOARD_*` variables map to the CLI flag of the same name; the
CLI reference lists [every variable](../../cli-reference.md#environment-variables).
Mount a kubeconfig at `/home/pacto/.kube/config` for the Kubernetes source.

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

Without sign-in, anyone who reaches the port reads every contract and result.
Publish it to `127.0.0.1`, put an authenticating proxy in front of it or set
`PACTO_DASHBOARD_OIDC_ISSUER_URL` ([sign-in](access-and-security.md#sign-in)).
Cross-origin mutating requests get a `403` unless `--cors-origin` allows one
trusted client.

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
          livenessProbe:
            httpGet:
              path: /health
              port: 3000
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
