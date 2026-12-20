# Choose an installation profile

The chart value `profile` is one ordered level of what Pacto may write in
your cluster: `observe` (reads only), `govern` (the default: contracts, gates
and approvals over the GitOps tool you run) or `platform` (Pacto also applies
and provisions). The separate value `scope` says where Pacto acts: `cluster`
(the default) or `namespace`, and combines with any level. Moving between levels
is a signed settings declaration (`pacto block plan settings`), never a
reinstall. The old names fail with the new spelling: `default` is `govern`, and
`hardened` is `scope: namespace`.

## govern

The operator watches the cluster with one ClusterRole and runs the managed
dashboard with sign-in. Probing and metrics observation are `auto`,
so a namespace owner turns them on with a label. Pacto delivery and the node
agent stay off until you turn them on.

## Scope namespace

For a reviewer who signs off on namespaced privilege only. Install into a
release namespace with the namespaces to watch:

```bash
kubectl create namespace pacto-operator-system
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system \
  --set scope=namespace \
  --set 'controller.watchNamespaces={payments,ledger}'
```

The chart renders no ClusterRole or ClusterRoleBinding, managed dashboard,
`pacto-viewer` ServiceAccount, node agent, Namespace object or Pacto
delivery. Without `controller.watchNamespaces` the install fails with
`scope namespace needs controller.watchNamespaces`; a value that adds
cluster-wide privilege fails with its own message.

## observe

A first look with no contract: Pacto writes nothing outside its release
namespace.

```bash
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set profile=observe
```

My work shows the inferred services, owners and first risks.

| Control | Under observe |
|---|---|
| Cluster-wide RBAC | `get`, `list` and `watch`, plus `create` on the reviews that persist nothing (SubjectAccessReviews, TokenReviews). Writes stay in release-namespace Roles |
| Managed dashboard | Runs; the chart renders its ClusterRole, and the operator applies none |
| Pacto objects in the cluster | Read, never reconciled: no status, PactoRevisions or Events. Their verdict reads `unknown` with the limitation `OBSERVE_PROFILE` |
| Pacto delivery, node agent, the Flux gate | Refused: `profile observe writes nothing outside its namespace: set delivery.enabled=false`, and likewise for `nodeAgent.enabled`, `adoption.flux.gate`, `delivery.environments.createNamespaces`, `platform.flux.install`, `platform.crossplane.install` and `dex.rbac.createClusterScoped` |
| A second level beside it | Refused: `profile is one level, observe, govern or platform: got observe,platform` |
| Namespaces the chart creates | None |
| Adoption declarations | Read and listed; the block plan of an OCI step refuses with `ReadOnlyProfile` |
| Combined with scope namespace | `--set profile=observe --set scope=namespace` reads only the watched namespaces |
| Next step | `helm upgrade` with another profile; see [From GitOps to OCIOps](../../gitops-to-ociops.md) |

## Platform

For a platform team that runs Pacto as its platform layer:

```bash
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set profile=platform
```

Probing and metrics observation go from `auto` to `on` in every watched
namespace. A value you set to `off` stays `off`. Pacto delivery turns on, with
the [manifest inspector](delivery-setup.md#how-a-change-moves)
(`delivery.manifestInspector`, on wherever delivery is enabled). Dashboard
sign-in keeps its OIDC settings. No profile installs Flux until you set
`platform.flux.install=true` ([platform mode](delivery-setup.md#platform-mode)).

Under platform an explicit `auto` also reads `on`. To observe only labelled
namespaces, use `--set profile=govern --set delivery.enabled=true`.

### What platform adds

It adds:

- The read of ServiceMonitors and PodMonitors (`get`, `list`, `watch`), in the
  operator ClusterRole, or in each watch Role with `controller.watchNamespaces`.
- Pacto delivery's cluster roles: the `-promoter`, `-agent`, `-approver`,
  `-view` and `-edit` ClusterRoles, plus the recorder's ClusterRole when the
  recorder runs (the table below). See [Delivery](delivery.md).
- The promoter's Flux grants: `delivery.flux.enabled: auto` reads `true`, so
  they render before Flux arrives, in the same release or a later upgrade.
- The Evidence Server lifecycle in the release namespace: `create`, `delete`,
  `get`, `patch` and `update` on Deployments and Services.
- With `platform.flux.install=true`, upstream Flux and its privilege, below.
- With `platform.crossplane.install=true` only, the upstream Crossplane chart's
  RBAC (see [Crossplane](#crossplane)).
- With the [namespace guard](#namespace-guard), `get` by name on its one
  ValidatingAdmissionPolicy and binding, for the `Namespace guard` row.
- In the release namespace, the operator's `get`, `create`, `patch` and
  `delete` on OCIRepositories and HelmReleases, used only for an install
  value of [Gateway, certificates and DNS](#gateway-certificates-and-dns).
- With one of those values, the HelmReleases' ServiceAccount
  `<fullname>-idp-installer` with what the upstream workloads need: CRDs,
  webhook configurations, Deployments and Services cluster-wide, Secrets in
  the release namespace, and no RBAC verb. The chart itself renders each
  product's upstream ClusterRoles, Roles and bindings, vendored from the
  pinned chart and bound only to that product's own ServiceAccounts, and its
  namespace; each HelmRelease drops them from what Flux installs. `platform.gateway.install` also lets the
  operator create and patch EnvoyProxies there and only the GatewayClasses
  `pacto`, `pacto-internal` and `pacto-models`.

### The packaged Flux

`platform.flux.install=true` installs upstream Flux 2.10.1 with this release: the
source-controller, kustomize-controller and helm-controller in `flux-system`,
their CRDs and RBAC.
The chart renders the upstream release manifests vendored under `files/flux/`,
pinned in `files/flux/VERSION`, and changes only Pacto's labels,
`helm.sh/resource-policy: keep`, each image, pinned by digest, and these
arguments:

- `--no-cross-namespace-refs=true` and `--default-service-account=default` on
  kustomize-controller and helm-controller: an applier object reads sources
  only in its own namespace, and one without `serviceAccountName` applies as
  the namespace's `default` account, never as cluster-admin.
- `--no-remote-bases=true` on kustomize-controller: a kustomization pulls no
  base the manifest inspector did not read.
- No `--events-addr`: no notification-controller runs.

The privilege is upstream's: the Flux ClusterRoles and the cluster-admin
binding of kustomize-controller and helm-controller, listed in the chart
README. Each Pacto chart version pins one Flux version, named in its release
notes.

The chart refuses the value outside `platform` (`platform.flux.install needs profile
platform`) and with scope namespace (`scope namespace renders no ClusterRole: leave
platform.flux.install false`). When a `source-controller` or `kustomize-controller`
Deployment that this release did not install already runs, it refuses with
`Flux is already installed: leave platform.flux.install false`. `helm template`
cannot look, so check that no other Flux runs first.

### What platform turns on when the cluster supports it

Each piece below runs only where its prerequisite holds. The `Evidence`,
`Recorder`, `Crossplane`, `Provisioner` and `Namespace guard` rows of
`pacto fleet providers`, `pacto_fleet_status.providers` and Detected providers
on Data sources say whether each piece is on and why.

| Piece | Prerequisite | How to turn it off |
|---|---|---|
| Evidence Server | The registry serves OCI Referrers; a subject or subject prefix is set, on that registry; the trust Secret holds a non-empty `.pub` key, or the `evidence.trust.configKey` key when that is set | Remove the public keys from the trust Secret, or leave profile platform |
| Recorder | Pacto delivery renders; a streams repository (`registry` or `delivery.recorder.streamsRepository`); exactly one complete signing method; `delivery.recorder.enabled` left unset | `delivery.recorder.enabled=false` |
| Crossplane | Detected under every profile; platform installs it only with `platform.crossplane.install=true` | `platform.crossplane.install=false` (see [Crossplane](#crossplane)) |
| Provider adapter | Crossplane serves `apiextensions.crossplane.io/v1`, the Evidence Server runs and the recorder has published its identity | `crossplane.adapter.enabled=false`, which removes its Deployment and keeps every XR (see [Crossplane](#crossplane)) |
| Namespace guard | `crossplane.adapter.enabled`, the recorder on and a known Crossplane namespace: `platform.crossplane.install=true` or `platform.namespaceGuard.crossplaneNamespace` | `platform.namespaceGuard.enabled=false`, which keeps every resource (see [Namespace guard](#namespace-guard)) |

The trust Secret defaults to `<fullname>-evidence-trust`, or
`evidence.trust.existingSecret`. Pacto never creates a key. With no subjects
or prefixes set, the subject prefix defaults to `oci://<registry>/` when
`registry` has a path, such as `ghcr.io/acme`. A bare host gets none, and the
row asks for `evidence.registry.subjectPrefixes`. A prerequisite the operator cannot judge reads `unknown` and leaves the
Evidence Server as it was. Each registry is probed once, so one that later
serves Referrers is seen after an operator restart. See
[The Evidence Server](evidence-server.md#under-profile-platform).

A running recorder changes how approvals count, and older CLIs and promoters
refuse its records: upgrade them first, or set
`delivery.recorder.enabled=false`. An upgrade that reuses an earlier chart's
values keeps its default `false` until you set
`delivery.recorder.enabled=null`.

### Crossplane

The operator reads Crossplane from its running core Deployment, so CRDs left
behind never read as a running Crossplane. A Crossplane that runs before it
serves its APIs reads `Crossplane starting` until the next detection run, and
a core Deployment with no available replica reads `Crossplane not available`.
Under platform with no Crossplane, the row proposes the bootstrap, except under
scope namespace, which refuses it. The bootstrap installs upstream
Crossplane into the release namespace with this release:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set platform.crossplane.install=true
```

The install fails with `platform.crossplane.install needs profile platform` outside
platform, with `scope namespace renders no ClusterRole: leave
platform.crossplane.install false` under scope namespace, and with `Crossplane is already
installed: leave platform.crossplane.install false` when another release or a hand
install runs a Crossplane Deployment. Under `helm template` and Argo CD the
chart cannot see another Crossplane, so check first.

The bootstrap adds the upstream chart's privilege: the `crossplane`
ServiceAccount writes CRDs, Secrets, ServiceAccounts, Services, Deployments and
webhook configurations cluster-wide, the `rbac-manager` ServiceAccount may escalate
and bind ClusterRoles, and the `crossplane:masters` group gets
`crossplane-admin`.

Under platform, the [first-party adapter](../../first-party-adapter.md) runs
wherever Crossplane is served, and adds:

- its own ServiceAccount `<fullname>-crossplane-adapter`, whose ClusterRole
  aggregates only the per-XRD aggregate-to-edit ClusterRoles Crossplane's RBAC
  manager creates, so it writes the XRs and Claims of installed XRDs and never
  Secrets or Crossplane packages;
- read on XRDs and Compositions, and `get` and `update` by name on its key
  Secret and state ConfigMap, which the operator creates;
- `get`, `list` and `watch` on Gateways, HTTPRoutes, GRPCRoutes,
  NetworkPolicies, Certificates and DNSEndpoints, so each report names the
  objects a composite composed with one condition each, and `get` by name on
  the `cilium` and `calico-node` DaemonSets, the evidence a NetworkPolicy is
  enforced;
- a trust entry that lets its key report `ResourceProvisioned` only.

The chart README lists every rule under Privileges.

### Turn the Crossplane bootstrap off

Crossplane creates its CRDs and webhook configurations at runtime, so Helm
never owns them. `platform.crossplane.install=false` removes the Crossplane core
and keeps its CRDs, XRDs, Compositions, Providers and claims. To keep
Crossplane running, install it as its own release before you turn the value
off. If Helm refuses objects this release owns, such as the `crossplane`
ClusterRole, turn the value off and run the install right after:

```bash
helm repo add crossplane-stable https://charts.crossplane.io/stable
helm install crossplane crossplane-stable/crossplane \
  --namespace crossplane-system --create-namespace
```

If you remove it instead, the leftover webhook configurations call the
deleted `crossplane-webhooks` Service and refuse writes of Crossplane
objects. Delete them:

```bash
kubectl get validatingwebhookconfigurations,mutatingwebhookconfigurations -o json |
  jq -r '.items[] | select(any(.webhooks[]?; .clientConfig.service.name? == "crossplane-webhooks"))
    | "\(.kind | ascii_downcase)/\(.metadata.name)"' |
  xargs kubectl delete
```

### Namespace guard

In the namespaces Pacto manages, infrastructure comes only through offerings,
enforced by a ValidatingAdmissionPolicy `<fullname>-offering-only`:

- Scope: namespaces labelled `delivery.pacto.trianalab.io/managed-by=pacto`,
  and in them every namespaced kind the adapter's ServiceAccount may create
  cluster-wide. Today that is the claims and namespaced XRs of installed
  XRDs; a new XRD widens it with no Pacto change. Built-in groups (the core
  group, `*.k8s.io`, `apps`, `batch`, `policy` and `autoscaling`) never reach
  the check.
- Refused: a create, and an update that changes `spec` or any `crossplane.io/`
  annotation, such as `crossplane.io/external-name` or `crossplane.io/paused`,
  from anyone else. The cluster answers with
  [`NamespaceNotOwned`](../../refusal-reference.md#provision) and the next step.
  When the cluster cannot tell whether the adapter may create a kind, it
  refuses too.
- Still written: the adapter `<fullname>-crossplane-adapter`, every
  ServiceAccount in the Crossplane namespace (core, providers and functions,
  which run under generated names) and `delivery.identities.breakGlassGroups`.
  Other labels and annotations, finalizers, status and deletes pass, so Argo
  CD, Flux and the garbage collector keep working.
- Crossplane namespace: the release namespace with `platform.crossplane.install=true`,
  else `platform.namespaceGuard.crossplaneNamespace`. It has no default, since
  whoever could create a namespace of that name would be exempt; with neither
  set no guard renders.
- The label: a second policy, `<fullname>-offering-only-label`, lets only the
  promoter or break-glass change or remove the managed label on a namespace,
  so nobody unlabels a namespace to step around the guard.
- Privilege: the apiserver evaluates the policy, so it adds no rule. The
  operator reads the policy and binding by name for the `Namespace guard` row,
  which reads `on` only while the binding denies and the policy fails closed.
- Next step after `NamespaceNotOwned`: list the offerings you may consume with
  `pacto block list --kind offering --consumable`, add one as a dependency of the service
  contract and run `pacto block plan service/<name>`.
- Off: `platform.namespaceGuard.enabled=false`, profile observe or govern, scope namespace
  and uninstalling Pacto remove the two policies and their bindings and leave
  every resource in place.

### Inferred offerings

Under every profile, a cluster-wide operator with `registry` set reads each
XRD and the Compositions that select it and pushes it as an
[inferred offering](../../inferred-offerings.md), signed with the installation
key, to `<registry>/pacto-inferred/crossplane-<clusterID>/services`. Each
installation, member clusters included, writes its own repository, so several
installations can share one registry. The detection ConfigMap advertises that
repository, the offerings the last complete run observed and when.

The chart adds one read-only rule: `get`, `list` and `watch` on
`compositeresourcedefinitions` and `compositions` in
`apiextensions.crossplane.io`. Without Crossplane the
operator reads nothing and checks again on the next run. Turn it off with
`crossplane.offerings.enabled=false` (`--crossplane-offerings=false`).

### Gateway, certificates and DNS

Each install is off by default, runs through Flux from a chart pinned by
digest and is refused over a running install. See
[Expose a service over HTTPS](../../expose-a-service.md).

| Value | What it does |
|---|---|
| `platform.gateway.install` | Installs Envoy Gateway and creates the GatewayClasses `pacto` (a LoadBalancer Service) and `pacto-internal` (a ClusterIP Service), which merge their Gateways, and `pacto-models` (a ClusterIP Service per Gateway), which does not. Off, Flux removes the release, keeps the CRDs and the operator keeps the classes |
| `platform.certManager.install` | Installs cert-manager. The ClusterIssuers stay yours |
| `platform.externalDNS.install` | Installs external-dns for the names under `platform.allowed.domains` only. Needs `platform.externalDNS.provider`; static keys are refused, so grant the zone through `platform.externalDNS.serviceAccountAnnotations` |
| `platform.allowed.domains`, `platform.allowed.issuers`, `platform.allowed.identityProviders`, `platform.allowed.models`, `platform.allowed.storageLocations` | The installation's allowed lists. The operator advertises the names, the provision gate checks them and the chart renders them into the ConfigMap `<fullname>-idp-allowed` for the compositions. An empty list allows nothing |

## Combine scope namespace and platform

Pass both names as a list:

```bash
--set profile=platform --set scope=namespace
```

A bare `--set scope=namespace,platform` is a Helm parse error; in a values file,
Where the two disagree, scope namespace wins:
probing and metrics observation are `on`, the monitor read lands in each
watch Role and Pacto delivery stays off.

## Controls under scope namespace

| Control | Under scope namespace | How to turn it back on |
|---|---|---|
| Cluster-wide RBAC (operator ClusterRole and ClusterRoleBinding) | Not rendered; each watched namespace gets a Role | Leave scope namespace and empty `controller.watchNamespaces` |
| Managed dashboard, its Service, Ingress and HTTPRoute | Off | Leave scope namespace; meanwhile run `pacto dashboard --detected k8s:<ns>/<fullname>-detected` with your own credentials |
| `pacto-viewer` ServiceAccount and the TokenReview grant | Not rendered | Leave scope namespace; they follow the managed dashboard |
| MCP endpoint at `/mcp` | Off with the managed dashboard | Leave scope namespace; elsewhere it is on by default, and `dashboard.mcp.enabled=false` turns it off |
| Member review channel (`hub.url`) | Off: answering the hub's reviews needs a cluster-wide SubjectAccessReview grant | Leave scope namespace, then set `hub.url` |
| Anonymous dashboard | Refused | Leave scope namespace, then set `dashboard.auth.allowAnonymous=true` |
| Node agent | Refused: it needs a privileged namespace and cluster-wide reads | Leave scope namespace, then set `nodeAgent.enabled=true` |
| Dex subchart's cluster-scoped RBAC | Refused | Set `dex.rbac.createClusterScoped=false` or `dex.enabled=false`; otherwise leave scope namespace |
| Namespaces the chart creates (node agent, delivery) | None rendered | Leave scope namespace; outside it, `nodeAgent.createNamespace` and `delivery.createNamespace` |
| Pacto delivery | Refused, because its roles are cluster-wide | Leave scope namespace, then set `delivery.enabled=true` or `profile: platform` |
| Packaged Flux (`platform.flux.install`) | Refused: upstream Flux binds cluster-admin | Leave scope namespace, set `profile: platform`, then `platform.flux.install=true` |
| The delivery namespace after delivery is dropped | Kept with its trust config, pins and keys | Turn delivery back on to adopt it again, or `kubectl delete namespace <ns>` |
| Watch Roles, with `namespaces get` on the watched namespace while a mode is `auto` | Kept: one Role per watched namespace | Already on; set probing and metrics to `on` or `off` to drop the `namespaces get` |
| Release-namespace grants: leader election, events, `secrets` `get`, and `secrets` `create` with `registry` | Kept | Already on; leave `registry` empty to drop `create` |
| Teardown grants in the release namespace: `get` and `delete` by name on the `pacto-dashboard`, `pacto-evidence` and `pacto-node-agent` objects | Kept, so an upgrade to scope namespace removes what an earlier release created | Always on |
| `controller.secretGrants` and `registryPullSecret` | Kept: one Role per named Secret | Already on; empty the values to drop them |
| Cluster-identity Role in `kube-system` (`get` on `namespaces/kube-system` only) | Rendered with `registry` | Leave `registry` empty to drop it; the installer needs RBAC rights in `kube-system` |
| CRDs | Installed | Set `crds.install=false` and apply them yourself |
| Evidence Server | Off until `evidence.enabled=true`, in the release namespace | Set `evidence.enabled=true` |
| Probing and metrics observation | `auto`, `on` with `platform` | Set `controller.probing` and `controller.metricsObservation` |

The operator stops without a cluster id when `registry` is set, because the
target snapshot it publishes names the cluster. A namespace list renders no
ClusterRole to read it, so the chart reads the `kube-system` Namespace through
the cluster-identity Role and nothing else.

When an upgrade drops Pacto delivery, Helm keeps its namespace and CRDs, and
the release notes print how to delete the namespace, which `helm uninstall`
keeps too; see [Uninstall](installation.md#uninstall).

## Read the mode

`pacto_capabilities` and `GET /api/capabilities` answer `installation`: the
profile, the registry value, whether the cluster serves the Pacto delivery
API, the clusters in your view and whether the server serves MCP. The delivery
CRDs outlive a chart that dropped delivery, so beside scope namespace a served
API reads `partial`. Each part carries its `source`,
`asOf`, `provenance` and `completeness`. A part Pacto cannot read is `null`
with the reason. The Installation row on Data sources names the profile.
