# Install the Kubernetes operator

Install the operator with one Helm command, then point it at a contract and it
tells you whether the running service matches.

Four steps take an empty cluster to a first verdict, on the dashboard the
operator deploys for you. Chart coordinates are on the
[published artifacts](artifact-hub.md) page and every value is on the
[Helm reference](helm-reference.md).

Select a step for its commands and expected output:

```mermaid
flowchart LR
    %% caption: From an empty cluster to your first verdict in four steps.
    accTitle: Install the Kubernetes operator
    accDescr: Check the prerequisites, install the chart with Helm, verify the install and bind your first contract. Upgrade from 6.x and uninstall are separate paths.
    pre("Prerequisites"):::service --> helm("helm install"):::core
    helm --> verify{{"Verify"}}:::gate
    verify --> bind("Bind a contract"):::core
    subgraph other["Other paths"]
        direction TB
        upgrade[["Upgrade from 6.x"]]:::stage
        uninstall("Uninstall"):::bad
    end
    upgrade -.-> helm
```

- One `helm install` installs the operator, its CRDs and a dashboard.
- At chart defaults the operator can grant itself RBAC; `dashboard.enabled=false` removes that.
- Your first `Pacto` resource can bind the dashboard's own published contract, so you push nothing.
- `Unknown` is the expected first verdict: nothing contradicted the contract and some claims could not be observed yet.

<div class="pd-details" markdown>
<section data-for="pre" data-kicker="Step 1 of 4" markdown>

## Prerequisites

- A Kubernetes cluster, watched whole or as a list of namespaces
  ([run with least privilege](least-privilege.md)). The
  chart declares no `kubeVersion` floor. The acceptance suite runs on whatever
  [kind](https://kind.sigs.k8s.io/) ships by default, so older clusters are
  untested. The chart still installs on them.
- Helm 3.8 or newer (OCI registry support).
- Cluster-admin permissions to install the CRDs, the operator's `ClusterRole`
  and its namespaced `Role` (see [RBAC](rbac.md)). A CRD (custom resource
  definition) teaches Kubernetes a new kind of object, here `Pacto`.
- No Pod Security exemption for the release namespace: the operator, the
  dashboard and the Evidence Server run under `restricted`. The optional
  [node agent](runtime-conformance.md#turn-it-on) gets its own namespace,
  which the chart creates privileged.
- The [`pacto` CLI](../../installation.md) for the steps after the install. The
  Helm install itself does not need it.
- Network access from the cluster to the registry holding your contracts. For a
  private repository, put credentials in a Secret and name it in
  `spec.contractRef.pullSecretRef` on each `Pacto` resource; without one the
  operator pulls anonymously and a private contract reports `Unknown`.

</section>
<section data-for="helm" data-kicker="Step 2 of 4" markdown>

## Install with Helm

The chart lives in an OCI registry. Installing it also installs the CRDs and,
by default, a dashboard the operator runs for you. The CRDs are part of the
release: `helm upgrade` updates them and `helm uninstall` keeps them.

!!! warning "At chart defaults the operator can escalate its own privileges"

    Managing the dashboard means creating the dashboard's own RBAC, so the
    default install grants the operator unrestricted `create` on `clusterroles`
    and `clusterrolebindings`, enough to grant itself anything in the cluster.
    Its *observation* of your workloads is read-only, and the install as a whole
    can write. Use `--set dashboard.enabled=false` if that does not fit your
    threat model, and deploy the dashboard yourself from the
    [container manifest](../../dashboard-docker.md#kubernetes-deployment).
    [RBAC](rbac.md) lists every rule, generated from the chart.

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace
```

Pin a chart version with `--version` for a reproducible install (see the
[compatibility table](upgrade.md#version-compatibility)). The currently
published chart:

--8<-- "integrations/kubernetes/docs/generated/_install-command.md"

To manage the CRDs yourself, for example from a separate GitOps source, set
`crds.install=false` and apply them before the install. The operator does not
start without them:

--8<-- "integrations/kubernetes/docs/generated/_crd-apply.md"

With `delivery.enabled=true`, also apply the
[delivery CRDs](delivery-setup.md#install). `crds.install` covers them too.

For an evaluation cluster, use the [quickstart profile](quickstart.md).

### Common overrides

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set 'controller.watchNamespaces={payments,ledger}' \
  --set metrics.serviceMonitor.enabled=true \
  --set dashboard.enabled=false
```

- `profile` selects `default`, `hardened` or `idp`
  ([Choose an installation profile](profiles.md)).
- `controller.watchNamespaces` watches only the listed namespaces (empty means
  the whole cluster).
- `metrics.serviceMonitor.enabled` creates a Prometheus `ServiceMonitor`.
- `dashboard.enabled` turns the operator-managed dashboard on or off.
- `registry` names the installation registry. The managed dashboard lists
  every [golden path](../../golden-paths.md#find-one) and platform offering
  published under it, so they show on the Golden paths and Offerings pages
  with no list to keep. A private registry needs `dashboard.ociSecrets`.
- `dashboard.repositories` is deprecated and still read: `oci://` references
  the dashboard reads beside the contracts it finds through Pacto resources.
- `hub.url` makes an approved member dial its hub and answer the hub's
  per-person reviews with this cluster's RBAC, with no inbound port;
  `hub.caConfigMap` trusts a private CA
  ([Member clusters](../../member-clusters.md#review-people-through-a-live-channel)).

The CRDs are cluster-wide and belong to one release. For a second release, for
example one per watched namespace, set `crds.install=false`, or its install
fails with `invalid ownership metadata`. The same happens on a reinstall under
a new release name after an uninstall, because the kept CRDs still name the old
release. Point them at the new one first:

```bash
for crd in $(kubectl get crd -o name | grep pacto.trianalab.io); do
  kubectl annotate "$crd" --overwrite \
    meta.helm.sh/release-name=NEW_RELEASE \
    meta.helm.sh/release-namespace=NEW_NAMESPACE
done
```

Probing and metrics observation default to `auto`; a namespace owner turns
them on with a label:

```bash
kubectl label ns payments pacto.trianalab.io/observe=probing
```

- The label value is `probing`, `metrics` or `probing.metrics`; unlabelled
  namespaces stay passive. The label also works with
  `controller.watchNamespaces`.
- The operator reads the label at each Pacto's next check
  (`spec.checkIntervalSeconds`, default 5 minutes); see
  [Troubleshooting](troubleshooting.md#metrics-or-health-always-unknown) to apply it sooner.
- `controller.probing` sends requests to your Services to check health and
  protocol; `on` probes every namespace. An explicit `auto` overrides the
  [deprecated keys](upgrade.md#deprecated-observation-keys).
- `controller.metricsObservation` checks the metrics capability;
  ServiceMonitor discovery needs `on`.
- `nodeAgent.enabled` runs an agent on every node that sees which ports your
  pods listen on and which services they call; see
  [Runtime conformance](runtime-conformance.md).
- `controller.interfaceNameMatchDiscovery` binds an interface to the Service
  port of the same name.

[Opt-in features](limitations.md#opt-in-features) explains each one.

!!! warning "Keep the dashboard private unless sign-in protects it"

    By default anyone who can reach the dashboard reads every contract,
    dependency and compliance result. The chart therefore defaults
    `dashboard.service.type` to `ClusterIP` with `dashboard.ingress.enabled`
    and `dashboard.httpRoute.enabled` off. Reach it with `kubectl
    port-forward`. Before you turn any of those on, put an authenticating proxy
    in front of it or configure
    [sign-in](dashboard-authentication.md). See
    [Security](../../dashboard-docker.md#security).

### Resources and probes

The controller, the delivery promoter and the delivery recorder set CPU
requests and memory limits, and no CPU limit, which would throttle a busy
process until its liveness probe fails. The liveness probe allows
5 seconds per answer and restarts a process after 2 minutes of failures. Set
`resources`, `delivery.promoter.resources` or `delivery.recorder.resources` to
change the defaults, listed in the [Helm reference](helm-reference.md).

The promoter wakes a Stage when an object it reads changes and rechecks it
once per `delivery.promoter.resync` (1m by default). An operation waiting on
Flux is checked once per `delivery.promoter.poll` (3s by default), so the
promoter's CPU grows with the number of waiting operations. On a large fleet
raise the poll or the promoter's CPU request.

### Offline trace sources for the dashboard

Observed dependencies reach the dashboard as **offline OTLP/JSON trace exports**.
The operator mounts them for you:

```yaml
dashboard:
  enabled: true
  observation:
    sources:
      - name: orders                      # stable Data Source identity
        file: traces.json                 # relative to this source's mount
        existingClaim: orders-trace-export
```

Each source is mounted **read-only** at `/var/lib/pacto/observation/<name>/` and
read as exactly `<mount>/<file>`. Give each
source either `existingClaim` (real exports) or
`configMap` (small static exports), never both. `name` is the Data Source
identity and must be unique across *every* source the dashboard assembles, so
`local`, `catalog`, `target-state`, `evidence-http`, `oci` and `cache` are
already taken, as is the Kubernetes source's identity: your current kube
context name, or `k8s` when no context is set. A collision is refused, naming
both claimants. The storage owner produces and rotates the exports.

The dashboard also receives OTLP traces:

- It is the fallback for a Collector with no Prometheus: OTLP/HTTP JSON on
  port 4318 of the operator-applied `pacto-dashboard` Service. The Ingress and HTTPRoute Service keep port 3000 alone, and nothing
  listens on 4317.
- The chart renders the `<release>-dashboard` NetworkPolicy, which admits 4318
  from pods in the cluster only.
- Point a Collector at `http://pacto-dashboard.<release namespace>:4318` with
  `encoding: json`. [Trace backends](../../operational-graph-providers.md#trace-backends)
  has the snippet and the service graph Pacto prefers.

[Sources](../../operational-graph-reference.md#sources) lists every source the graph reads,
and [Knowledge](../../operational-graph.md#knowledge) tells an unreadable source
from a stale one.

### The Evidence Server is off by default

`evidence.enabled` is `false`. See [The Evidence Server](evidence-server.md).

### Turn on the registry-backed features

`--set registry=europe-docker.pkg.dev/acme/pacto` is the one trust decision.
Delivery stays off until `delivery.enabled=true`.

- **Snapshot:** the operator publishes the cluster's signed target snapshot to
  `<registry>/pacto-targets` for CI, with the Evidence Server's accepted
  targets when `evidence.enabled` is set.
- **Advertisement:** the `pacto-operator-detected` ConfigMap names the
  registry, the snapshot, index and inferred refs and the snapshot key.
- **Pushes:** the operator pushes only to `pacto-targets` and
  `pacto-inferred`, CI writes `pacto-index` and, with delivery on, the
  recorder writes `pacto-streams`. Every other tag, delete and manifest push
  is refused. Outside these repositories only referrers are written, by
  digest onto an existing manifest, by the Evidence Server and the recorder.
  With `evidence.registry.subjectPrefixes`, the Evidence Server also tags
  `<prefix>pacto-evidence` with its own credential; see
  [the Evidence Server](evidence-server.md).
- **Read ACL:** pull on `pacto-targets` reads every namespace's Pacto status
  and workload shape, so give that repository its own read ACL.
- **Installation key:** the operator creates the Secret
  `pacto-operator-installation-key` once. It signs the target snapshot and
  the [inferred contracts](../../inferred-contracts.md) of external systems,
  and readers name the operator signer from the advertised `snapshotKey`.
  An operator signature never makes a publisher. To rotate the key, delete the
  Secret and run
  `kubectl -n pacto-operator-system rollout restart deploy/pacto-operator`.
  Until the restart the old key still signs. Every reader then updates its
  trust entry from the new `snapshotKey`.
- **Proposals:** Pacto proposes a registry and a pull Secret it saw running
  pods use, in the upgrade notes and on Data sources, and sets neither.
- **Member:** a hub that reads the same registry lists this cluster as a
  pending member, and a person approves it there; see
  [Member clusters](../../member-clusters.md).

The operator reaches the registry with the pod's workload identity:

| Registry | Credential |
|---|---|
| GAR or GCR | GKE workload identity on the operator ServiceAccount |
| ECR | EKS IRSA or EKS Pod Identity |
| ACR | Azure workload identity |
| GHCR or other | `registryPullSecret: <namespace>/<name>`, with push on `<registry>/pacto-*` |

### Keep the delivery namespace to cluster admins

With `delivery.enabled`, the promoter and the recorder run in
`delivery.namespace` (`pacto-delivery`). Anyone who can create a pod there can
run it as the promoter's service account, which moves any labelled pointer and
writes every Stage's and Operation's status, or as the recorder's, which signs
records. Anyone who can edit a ConfigMap there can change the identity policy
and the upstream trust config. Grant write access in that namespace to cluster
admins only, and give nobody else a binding there.

</section>
<section data-for="verify" data-kicker="Step 3 of 4" markdown>

## Verify the install

```bash
kubectl -n pacto-operator-system get deploy
```

```text
NAME              READY   UP-TO-DATE   AVAILABLE   AGE
pacto-dashboard   1/1     1            1           16s
pacto-operator    1/1     1            1           21s
```

Two Deployments: `pacto-operator` is the controller Helm created,
`pacto-dashboard` is the one the controller created. With
`nodeAgent.enabled=true` you also get a `pacto-node-agent` DaemonSet (one pod
per node). **With `--set
dashboard.enabled=false` you get `pacto-operator` alone**: the log below has no
dashboard reconciler lines, you skip the port-forward and [Bind your first
contract](#bind-your-first-contract) needs a contract of your own. The three
CRDs are registered either way:

```bash
kubectl get crds | grep pacto.trianalab.io
```

```text
noderuntimeobservations.pacto.trianalab.io   2026-08-22T21:24:59Z
pactorevisions.pacto.trianalab.io   2026-08-22T21:24:59Z
pactos.pacto.trianalab.io           2026-08-22T21:24:59Z
```

If a Deployment never becomes available, read the controller's log:

```bash
kubectl -n pacto-operator-system logs deploy/pacto-operator
```

A healthy start ends with the workers and the dashboard reconciler:

```text
INFO  dashboard  Starting dashboard reconciler  {"enabled": true, "image": "ghcr.io/trianalab/pacto/dashboard:4.6.1", ...}
INFO  Starting Controller  {"controller": "pacto", "controllerKind": "Pacto"}
INFO  Starting workers     {"controller": "pacto", "worker count": 1}
INFO  dashboard  Dashboard resources reconciled successfully
```

Forward its Service (no Ingress by default) and open the printed sign-in link:

```bash
kubectl port-forward -n pacto-operator-system svc/pacto-dashboard 3000:3000 &
echo "http://127.0.0.1:3000/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
```

Then read [what Pacto detects](detection.md).

### Scraping the metrics

`metrics.enabled` is `true`, so the install already publishes a
`pacto-operator-metrics` Service on port 8443. Five gauges are exported, all
labelled `name` and `namespace` after the `Pacto` resource:

| Metric | What it is |
|---|---|
| `pacto_contract_status` | Info-style: `1` for the resource's current status, `0` for every other. The `status` label takes all seven CRD values, so `NotEvaluated` is always `0`: the operator [never writes it](limitations.md#notevaluated-is-reserved). |
| `pacto_readiness_score` | The derived readiness score, 0-100. |
| `pacto_readiness_gate` | `1` when the gate passes, `0` when it does not. |
| `pacto_readiness_status` | Info-style over the gate state: `Satisfied`, `BelowMinScore` or `Expired`. |
| `pacto_readiness_checks` | How many claims sit at each declared `status`: `done`, `partial`, `not-done`, `deferred`. |

The four readiness gauges are emitted only for contracts that declare a
`readiness:` block. For a contract without one the series is **absent**, so
write alerting rules that tolerate a missing series.

Two things the chart does not do for you. `metrics.serviceMonitor.enabled` is
`false`, so nothing is scraped until you turn it on. And `metrics.secure` is
`true`, so the endpoint sits behind the controller-runtime authn/authz filter:
**an unauthorised scrape gets `403`.** The chart packages no
reader role, so grant one to the ServiceAccount that scrapes:

```bash
kubectl create clusterrole pacto-metrics-reader \
  --non-resource-url=/metrics --verb=get
kubectl create clusterrolebinding pacto-metrics-reader \
  --clusterrole=pacto-metrics-reader \
  --serviceaccount=monitoring:prometheus-k8s
```

`metrics.secure=false` also works and is the wrong trade for a shared cluster:
the gauges name every contract and namespace you have bound.

</section>
<section data-for="bind" data-kicker="Step 4 of 4" markdown>

## Bind your first contract

A `Pacto` resource points at a contract and at the Service to observe. The
dashboard the operator just deployed publishes its own contract, so you can bind
a real one without pushing anything. Save this as `pacto-dashboard.yaml`:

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
```

```bash
kubectl apply -f pacto-dashboard.yaml
kubectl get pactos -n pacto-operator-system
```

```text
NAME              STATUS    SERVICE           VERSION   ERRORS   WARNINGS   LAST RECONCILED   AGE
pacto-dashboard   Unknown   pacto-dashboard   3.2.1     0        0          19s               30s
```

The reference carries no tag, so the operator resolved the highest semver tag
(`3.2.1`) and wrote `status.contractStatus`.

**`Unknown` is the expected first result.** Zero errors
and zero warnings means nothing contradicted the contract; the operator could
not observe four of the things it declares. `kubectl describe pacto
pacto-dashboard -n pacto-operator-system` names each one:

```text
message: interface "http-api" cannot be observed in this environment
code:    OBSERVATION_UNSUPPORTED
```

An interface has no port until the binding names the Service port that serves
it. Add the binding and the interface and its health capability resolve:

```yaml
  target:
    serviceName: pacto-dashboard
    interfaceBindings:
      - interface: http-api
        servicePort: 3000
```

Two findings remain: the `metrics` capability needs
`controller.metricsObservation` or the namespace label (see
[Opt-in features](limitations.md#opt-in-features)), and the `default` configuration needs a
`configBindings` entry naming the ConfigMap or Secret behind it. See
[Contract bindings](contract-bindings.md) for both, and [Runtime
observations](runtime-observations.md) for how a finding maps to a status.

</section>
<section data-for="upgrade" data-kicker="Upgrade" markdown>

## Upgrading from 6.x

- **What changes.** Chart 7.0.0 stores all six Pacto CRDs as `v1`.
  `v1alpha1` stays served with a deprecation warning until chart 8.0. The
  [migration guide](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md#operator-7-crds-at-v1)
  covers the log lines, failed objects, Go importers and older CLIs.
- **What the operator does.** On startup the operator rewrites every stored
  `pacto.trianalab.io` object as `v1`, the delivery promoter does the same for
  the delivery group, and each sets the CRD's `status.storedVersions` to
  `["v1"]`. With `crds.install=false`, apply the new CRDs before or after the
  upgrade: both retry with backoff until the new CRDs are served, so no
  restart is needed.
- **How to check.** The migration of a CRD is done when this prints `["v1"]`:

```bash
kubectl get crd pactos.pacto.trianalab.io -o jsonpath='{.status.storedVersions}'
```

- **A later chart cannot strand objects.** `helm install` and `helm upgrade`
  refuse to render a CRD that no longer lists a version the cluster still
  stores. `helm template` and template-based GitOps renders skip that check,
  and the apiserver refuses the CRD update instead. Either way, run the check
  above before you move to a later chart:

```text
The CustomResourceDefinition "pactos.pacto.trianalab.io" is invalid: status.storedVersions[0]: Invalid value: "v1alpha1": missing from spec.versions; v1alpha1 was previously a storage version, and must remain in spec.versions until a storage migration ensures no data remains persisted in v1alpha1 and removes v1alpha1 from status.storedVersions
```

- **Scoped installs migrate by hand.** With `controller.watchNamespaces` set,
  the operator cannot list other namespaces and skips the migration. Run this
  script as a cluster admin after the upgrade. If any object fails, do not
  patch `storedVersions`: fix the object and run the script again. The last
  command of each iteration must print `["v1"]`. It confirms the patch, not
  how each object is stored: on a control plane with several apiservers, wait
  until every apiserver serves the upgraded CRDs (a minute is usually enough)
  before you run the script.

```bash
set -euo pipefail
for crd in pactos.pacto.trianalab.io pactorevisions.pacto.trianalab.io noderuntimeobservations.pacto.trianalab.io \
           stages.delivery.pacto.trianalab.io operations.delivery.pacto.trianalab.io approvals.delivery.pacto.trianalab.io; do
  kubectl get crd "$crd" >/dev/null 2>&1 || continue
  kubectl get "$crd" -A -o json | kubectl replace -f - \
    && kubectl patch crd "$crd" --subresource=status --type=merge -p '{"status":{"storedVersions":["v1"]}}'
  kubectl get crd "$crd" -o jsonpath='{.status.storedVersions}'; echo
done
```

</section>
<section data-for="uninstall" data-kicker="Remove" markdown>

## Uninstall

```bash
helm uninstall pacto-operator --namespace pacto-operator-system
```

That removes the controller and everything owner-referenced to it, dashboard and
Evidence Server included. Six things survive, in any order:

- **The CRDs and your `Pacto` resources.** The chart marks every CRD
  `helm.sh/resource-policy: keep`, because deleting one takes every `Pacto`,
  `PactoRevision` and `NodeRuntimeObservation` with it. With delivery enabled
  this includes the delivery CRDs, so every `Stage`, `Operation` and
  `Approval` and their history stay too. A pre-delete hook releases the
  delivery record finalizers first, so the delete returns within
  `delivery.uninstall.wait`. To leave delivery and keep your services running,
  see [Leave Pacto delivery](delivery-exit.md).
- **The dashboard's cluster-scoped RBAC**, which a namespaced owner cannot own.
- **Anything you created by hand**: the Evidence Server's trust Secret, your
  registry-credentials Secret, a `metrics-observation-role` ClusterRole you
  applied yourself.
- **The leader-election Lease** `a4917283.pacto.io`, inert once the controller
  is gone and reused on reinstall.
- **The namespace**, if `--create-namespace` created it.
- **The delivery namespace** (`delivery.namespace`, `pacto-delivery` by
  default), if delivery was on, as with `profile: idp` and the quickstart. The
  chart marks it `helm.sh/resource-policy: keep`, so it keeps what Helm did not
  create in it: the trust config, the promoter's pins, the approvers policy and
  the recorder's signing key Secret. It still names the old release, so a
  release under another name cannot create it until you delete it.

```bash
# Look first: everything that answers is on the list above, plus Kubernetes'
# own default ServiceAccount and kube-root-ca.crt ConfigMap.
kubectl get all,sa,secret,lease,role,rolebinding -n pacto-operator-system
kubectl get clusterrole,clusterrolebinding | grep pacto
```

Then remove what is left:

```bash
kubectl delete crd pactos.pacto.trianalab.io pactorevisions.pacto.trianalab.io \
  noderuntimeobservations.pacto.trianalab.io
kubectl delete crd stages.delivery.pacto.trianalab.io \
  operations.delivery.pacto.trianalab.io approvals.delivery.pacto.trianalab.io  # if delivery was enabled
kubectl delete clusterrole,clusterrolebinding pacto-dashboard
kubectl delete clusterrole metrics-observation-role               # if granted
kubectl delete clusterrolebinding metrics-observation-rolebinding # if granted
kubectl delete namespace pacto-operator-system   # takes the Lease and Secrets
kubectl delete namespace pacto-delivery          # if delivery was on: takes its trust config and key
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

Check what a running service does on the network: [Runtime conformance](runtime-conformance.md).
