# Limitations

What the operator cannot see, what you must switch on yourself and where its
answers lag. Two rules sit behind all of it: the operator reports a violation only when it
can prove it, and it leaves the workloads it watches unchanged.

## Read-only towards your workloads

The operator never modifies the workloads it observes: it does not restart pods,
edit Deployments or change anything it was pointed at. Observation is read and
report only. Deciding which version runs is [Pacto delivery](delivery.md), an
opt-in component of the same chart (`delivery.enabled`); installing the
operator without it grants none of it.

The operator does write to its own components. At chart defaults it manages the Pacto
dashboard for you, which means creating a Deployment, Service, ServiceAccount,
Secret, ClusterRole and ClusterRoleBinding of its own. The grants that allow that
are broad enough to escalate privilege. With `controller.watchNamespaces` the
chart renders the dashboard's namespaced Roles itself, and the operator creates
a ClusterRole only for the dashboard's delivery views. [RBAC](rbac.md) has the
full rule list and the flags that switch the managed components off.

## Observation boundaries

When the operator has no reliable way to check something, it reports
`Unsupported`. `Unsupported` makes the contract `Unknown`,
never `NonCompliant`. That happens for:

- **External or non-Pacto Services** -- a dependency backed by an `ExternalName`
  Service, or a Service the operator does not manage, cannot be reached reliably
  and is reported `Unsupported`. Compliance evidence for them stays the same.
  When the target workload names an `ExternalName` Service, a selectorless
  Service or a host an Istio `ServiceEntry` lists, the operator also reports it
  in `status.externals`. It reads Services, EndpointSlices and ServiceEntries
  in the Pacto's own namespace only, plus ServiceEntries exported to every
  namespace (`exportTo: ["*"]`), which it reports as `serviceentry (exported)`
  without naming their namespace. A name that points into another namespace is
  classified as text and never looked up. A host such an object names that
  gives no identity, for example one under a private suffix such as
  `.corp.internal`, makes `status.externalsCoverage` partial
  (`object-host-unclassified`). `status.externals` shows every reader
  of the Pacto the normalized host and port that the referenced ConfigMap keys
  hold. It never reads a Secret. A Cilium `toFQDNs` rule that selects the
  target's pods adds its hosts as `ciliumFQDN` entries, inferred like a
  `ServiceEntry`, read from the Pacto's namespace and from every
  `CiliumClusterwideNetworkPolicy`. A cluster-wide policy shows as
  `ciliumclusterwidenetworkpolicy (cluster-wide)`, never by its name.
- **Non-HTTP capability bindings** -- health and metrics probing supports HTTP
  bindings only; gRPC capability probing is not implemented and returns
  `Unsupported`.
- **Unbound interfaces and capabilities** -- the target port cannot be resolved
  and the result is `Unsupported`. That happens when an interface has no
  `interfaceBindings` entry (and name-match discovery is off), or when a
  capability's owning interface has no binding.

[Managed resources](detection.md#managed-resources) stop at three boundaries.
A namespace-scoped install (`controller.watchNamespaces`) reads none, and its
`managed-resources` row reads `unknown`. A kind no `crossplane` row of the
default external catalog names is never read. A claim is read only through its
composite, so a claim label no composite's `spec.claimRef` confirms is ignored.

## Opt-in features

Some observation runs only where someone turns it on, because it costs cluster
calls or opens an in-cluster request surface:

- **Metrics observation** turns on with `controller.metricsObservation` (flag
  `--enable-metrics-observation`); otherwise the metrics dimension returns
  `Unsupported`.
- **Active health probing** turns on with `controller.probing` (flag
  `--enable-probing`): the operator issues an in-cluster HTTP GET against the
  health capability's own port and path. Without it, health falls back to what
  the cluster already knows: an `httpGet` readiness probe on the container
  behind that port, plus a Ready EndpointSlice endpoint. That observes the
  workload rather than the declared endpoint. The flag help and the
  [observation reference](runtime-observations.md) call these two *Tier A* and
  *Tier B*; nothing the operator reports uses those labels. The probe only
  follows Services with a selector: an ExternalName or selector-less Service
  falls back to Tier B.
- **Interface name-match discovery** turns on with
  `controller.interfaceNameMatchDiscovery` (flag
  `--interface-name-match-discovery`) and only ever assists positive
  availability -- it never produces an absent or error result.
- **Egress gateway logs** turn on with `controller.egressGatewayLogs=on`
  (flag `--egress-gateway-logs`): the operator reads the access log tail of
  the Istio egress gateways in `istio-system`, with a Role there that grants
  `pods/log get`. Under the default `auto` it reads no log and its detection
  row proposes the value.

See [Operator configuration](operator-configuration.md) for these flags.

Probing and metrics observation take `auto`, `on` or `off` and default to
`auto`. Under `auto` each feature runs only in namespaces whose owner labels
them `pacto.trianalab.io/observe` with `probing`, `metrics` or
`probing.metrics`; an unreadable or unlabelled namespace stays off, and the
`RuntimeObserved` condition names the reason. `on` runs the feature in every
namespace. Only `controller.metricsObservation=on` grants read access to
ServiceMonitors and PodMonitors, so a namespace opted in by label gets
annotation, named-port and contract discovery only.

!!! note "Metrics observation without the chart"
    An operator installed without the chart needs its own grant for
    `--enable-metrics-observation`. Add a separate ClusterRole, never a patch of
    `manager-role`, whose rules are an atomic list a strategic merge would wipe:

    ```yaml
    apiVersion: rbac.authorization.k8s.io/v1
    kind: ClusterRole
    metadata:
      name: metrics-observation-role
    rules:
      - apiGroups: ["monitoring.coreos.com"]
        resources: ["servicemonitors", "podmonitors"]
        verbs: ["get", "list", "watch"]
    ---
    apiVersion: rbac.authorization.k8s.io/v1
    kind: ClusterRoleBinding
    metadata:
      name: metrics-observation-rolebinding
    roleRef:
      apiGroup: rbac.authorization.k8s.io
      kind: ClusterRole
      name: metrics-observation-role
    subjects:
      - kind: ServiceAccount
        name: pacto-operator                  # the chart's ServiceAccount
        namespace: pacto-operator-system      # the release namespace
    ```

    The repository also carries a kustomize overlay at
    `config/rbac/metrics-observation/`, but `config/` is kubebuilder scaffolding:
    it is not published with a release, and no test or CI job deploys from it.
    Use it as a source for the YAML above; it is unsupported as an install path.

## Runtime conformance boundaries

The [node agent and the complementary checks](runtime-conformance.md) report
only violations they see. These things stay out of reach:

- **Visibility now defaults to internal.** An interface with no `visibility`
  is `internal`, so one served through a `LoadBalancer` Service or an Ingress
  that publishes a public address reports `INTERFACE_VISIBILITY_MISMATCH` after
  upgrading, node agent or not. Declare `visibility: public` for it.
- **`hostNetwork` pods** share the node's network namespace, so their sockets
  cannot be attributed. With the agent on, their interfaces read `Insufficient`
  unless another backing pod is seen listening. Their outbound calls cannot be
  attributed either, so a `hostNetwork` pod in a workload namespace makes the
  caller coverage of every Service partial (`shared-netns`) and delivery holds
  breaking changes for review. `hostNetwork` pods in `kube-system`,
  `kube-public`, `kube-node-lease` and the node agent's namespace do not
  count: kube-proxy is taken not to call your services. Other namespaces like
  that go in `controller.kernelEvidence.callerIgnoreNamespaces` (the operator
  flag `--caller-coverage-ignore-namespace`). The chart lists `kube-flannel`,
  `calico-system` and `tigera-operator` there by default. A call from a pod in
  a listed namespace goes unseen, so keep only namespaces that exist on your
  cluster and that you control: on a cluster without Calico, anyone who may
  create namespaces could create `calico-system` and call your services from
  it unseen.
- **Loopback-only listeners** do not serve the pod IP and do not count as
  serving the port.
- **TCP only.** UDP sockets are not observed, so a UDP or SCTP Service port
  gets no kernel opinion; the Kubernetes result stands.
- **Connection history.** A dependency is judged from the latest success and
  failure within the staleness bound. A dependency the workload has not called
  recently has no kernel opinion, and a recent success never overrides a
  provider with no ready endpoint; the two together read `Insufficient`.
- **TLS** hides the protocol inside, so a TLS port leaves `interfaces[].type`
  unverified, and `asyncapi` names no wire protocol to check.
- **Socket-level load balancing** (for example a kube-proxy replacement)
  connects to the backend pod directly. The operator matches every current
  endpoint IP too, so a connection to a backend that has since left the
  EndpointSlice no longer counts.
- **Exposure** is `external` only when a Service or Ingress status shows a
  public address ([how exposure is decided](runtime-conformance.md#how-exposure-is-decided)).
  The operator does not read node or gateway addresses, so a `NodePort`
  Service or an HTTPRoute leaves exposure unknown. A route outside its watch
  scope, another route kind or a mesh gateway is not seen, so `internal` can
  miss an exposure; it never invents one.
- **Kernel requirements.** A node without BTF (the kernel type information
  the agent needs) reports `Failed`, which turns its pods' interface checks
  into `COLLECTION_FAILED`. A kernel older than 5.11 can report it too, since
  the agent pod has no `SYS_RESOURCE`.
- **Calls that leave the cluster.** The node agent names a call only from the
  DNS answers its own pod received. Calls resolved over TCP, TLS or HTTPS, to
  a shared CDN address or to a legacy system reached by private IP stay
  unnamed and make
  `status.observedEgressCoverage` partial (`unnamed-public`, `ambiguous-peers`
  or `unnamed-private-peers`). Kernel egress is written only to the status of
  a `Pacto`, so a workload no `Pacto` targets has none; a mesh or Hubble covers
  it ([calls that leave the cluster](../../operational-graph-egress.md)).
- **Docker Compose and bare hosts.** The node agent is the Kubernetes way to
  run `pacto agent`. On a Docker host or a server, run
  [`pacto agent`](../../runtime-agent.md) yourself; the cluster-only checks
  then stay unverified ([what stays unverified off Kubernetes](../../runtime-conformance.md#what-stays-unverified-off-kubernetes)).
- **Private registries.** The agent's ServiceAccount carries the chart's
  `global.imagePullSecrets` and `imagePullSecrets`, which must also exist in the agent namespace
  (`nodeAgent.namespace`): a pull secret is read from the pod's own namespace.
  The dashboard, Evidence Server, provider adapter and producer installer pull
  with the same secrets in the operator namespace. An operator installed
  without the chart passes `--image-pull-secret` itself.

## Node agent heartbeat and identity

- **Heartbeat.** Every publish interval the agent renews a
  `coordination.k8s.io` Lease named after its node, held by the node and valid
  for three intervals. It rewrites its `NodeRuntimeObservation` only when the
  view changed (`lastPublished` aside) or every tenth interval, and renews the
  Lease only after the view is written, so a fresh Lease never vouches for a
  stale view. The operator takes the heartbeat from the Lease `renewTime`, or
  from `lastPublished` when there is no Lease. An observation deleted by hand
  on a quiet node comes back within ten intervals; until then the node reads
  stale.
- **One node, one writer.** RBAC cannot say which node's objects an agent may
  write. Where the API serves `ValidatingAdmissionPolicy`, the chart adds one
  that lets the agent's ServiceAccount create or update a
  `NodeRuntimeObservation` or Lease only under the node name its token carries
  (`authentication.kubernetes.io/node-name`). The policy refuses a token
  without that name, and the node then reads stale.
- **Kubernetes 1.30 or later.** Tokens carry the node name from 1.30, the
  release `ValidatingAdmissionPolicy` became generally available. On an older
  cluster the policy is not rendered and RBAC alone lets any agent write any
  node's object in the agent namespace.

## `NotEvaluated` is reserved

`NotEvaluated` is a valid `contractStatus` enum value that the operator does not
currently emit. A valid, targeted contract with no runtime evidence yields
`Unknown`. The value exists for parity with the engine
dashboard, which uses it for offline OCI or local sources that were never
runtime-evaluated.

## Stabilization delay

The stabilization window
([`--stabilization-window`](operator-configuration.md), default two minutes)
trades immediacy for resistance to transient blips: a single negative observation
reads `Unknown` until the negative streak spans the whole window.

It applies to **absences only**: something the operator expected to find and
did not:

- `INTERFACE_ABSENT`
- `DEPENDENCY_UNREACHABLE`
- `CAPABILITY_ABSENT` (active probing only)
- `CONFIGURATION_ABSENT`, for a declared Secret or ConfigMap

A **mismatch**, something that is there and contradicts the contract, is
`NonCompliant` on the first check that observes it, with no delay:
`WORKLOAD_MISMATCH`, `PERSISTENCE_MISMATCH`, `CONFIGURATION_MISMATCH`,
`INTERFACE_PROTOCOL_MISMATCH`, `INTERFACE_VISIBILITY_MISMATCH` and
`DEPENDENCY_VERSION_MISMATCH`. There
is nothing transient to wait out; the evidence is already conclusive.

This split matters if you gate deployments on the verdict. See
[GitOps promotion gates](gitops.md#timing).

## Configurations that take their schema by ref

A configuration can take its schema from another contract with `ref:
oci://...`. The operator pulls that contract and checks three things against
the schema of the configuration it selects: the configuration's values, the
values `spec.overrides` merges in and the content of a bound ConfigMap. A bound
Secret stays metadata-only.

The operator scopes credentials by registry host:

- A ref on the host of `spec.contractRef.oci` is pulled with the same
  credentials: the Secret named in `spec.contractRef.pullSecretRef`, or the
  operator's own when there is none.
- A ref on any other host is pulled anonymously, so a contract never sends your
  pull Secret to a registry of its choosing.
- A ref on any other host that names an internal address, such as a loopback,
  private or link-local IP, `localhost`, a single-label name or a `.svc`,
  `.local` or `.internal` name, is refused unless `PACTO_INSECURE_REGISTRIES`
  lists it. A pull from any other host also refuses to connect to an internal
  address after name resolution, so a public name that resolves to an internal
  address, a token realm and a redirect are refused the same way.
- With `HTTPS_PROXY` set, the operator connects to the proxy and the proxy
  reaches the registry, so the proxy decides which addresses a ref can reach.

The operator follows at most eight refs in a chain and spends at most two
minutes resolving the refs of one reconcile. A registry error appears in
`status.validation` as its first line, cut to 200 bytes.

When the pull fails, `status.validation` carries a `CONFIG_REF_UNVERIFIED`
warning, the contract stays valid and the bound ConfigMap reads `Insufficient`.
Values the provider's schema rejects make the contract `Invalid` with
`CONFIG_VALUES_VALIDATION_FAILED`.

The referenced contract's lifecycle (`DEPENDENCY_SERVICE_DEPRECATED` and
`DEPENDENCY_SERVICE_SUNSET`) and selection problems (`CONFIG_REF_AMBIGUOUS` and
`CONFIG_REF_UNKNOWN_CONFIGURATION`) appear as entries in `status.validation`,
with no status field of their own. To read a service's own `service.lifecycle`,
run [`pacto explain`](../../cli-reference.md#pacto-explain) or open the
dashboard.

## Secret-backed configuration evidence

A configuration bound to a Secret is checked for existence only: the operator
reads the Secret's metadata, never its data. It may read it in the release
namespace, in each of `controller.watchNamespaces` and wherever
`controller.secretGrants` names it as `namespace/name`. Anywhere else the
configuration reads `OBSERVATION_UNSUPPORTED`, which makes the contract
`Unknown`, and the finding names the grant to add. A cluster-wide install is
told to list the Secret in `controller.secretGrants`. A namespace-list install
reads Secrets in every listed namespace, so it is told to check the chart's
watch Role and RoleBinding in that namespace.

A refused read never fails the collection: `RuntimeObserved` stays `True`, and
the time the operator could not read the Secret never counts toward a later
absence. The operator reads the Secret again on every check, so a new grant
takes effect within one check interval.

## Delivery and private registries

Images can stay private with only a pull Secret. A private contract or deploy
repository needs a login in three places, or the checks that read it answer
Unknown, every change waits for a person to accept the unknown and an accepted
unknown never moves on to the next environment:

- delivery: set `delivery.promoter.registryCredentials.secretName` on the
  operator chart to a `kubernetes.io/dockerconfigjson` Secret in the release
  namespace;
- Flux: `secretRef` on each OCIRepository that applies the service;
- the operator: `spec.contractRef.pullSecretRef` in `delivery/pacto.yaml`.

`pacto init --delivery --registry-secret <name>` writes the last one, naming a
`kubernetes.io/dockerconfigjson` Secret you create in each namespace the
service runs in; the chart value and the OCIRepositories stay yours to set. See
[Pactify a service](../../pactify.md#4-connect-the-service-to-your-cluster) for
the commands.

## Delivery adopts Argo CD and Flux only

The promoter moves versions only through
[the manager that applies a Stage](delivery-reach.md#which-manager-applies-a-stage),
and refuses a promote it cannot tie to that manager:

- A workload owned by a manager Pacto does not support, such as an operator,
  kapp, Rancher Fleet, Spinnaker, Skaffold, Terraform, Pulumi or a plain Helm
  release, reads `Unknown` or `Conflict`. Moving it to Argo CD or Flux is
  yours to do.
- A workload without the marks of the Stage's applier reads `Unknown`: the
  promoter needs positive evidence, and a manager missing from its
  fingerprints looks like none.
- Argo CD Applications with several sources (`spec.sources`) and HelmReleases
  whose chart comes from `spec.chart` (a HelmChart) are not supported.
- A HelmRelease's chart `OCIRepository` must be in the Stage's namespace.
- An Argo CD Application in the Argo CD namespace never matches a Stage's
  `applyRef`, which names an Application in the Stage's namespace.
- An adoption declaration on an Application outside its workload's
  namespace refuses with `ApplierOutsideStageNamespace`: move it there with
  Argo CD's Applications in any namespace.
- An annotation or label gate can be removed by whoever edits the object;
  only `adoption.gate.namespaceSelector` declares a gate they cannot remove.
- The Flux gate holds the next reconcile: the revision that broke the
  contract is already applied.
- A plugin image from core 4.6 or earlier gates every Application it
  discovers, whatever `PACTO_GATE_SCOPE` says.
- Detection reads only the workloads a Pacto in the Stage's namespace
  reports, so a Stage with no Pacto yet reads `Unmanaged`.
- Detection reads a Kustomization outside the Stage's namespace only when it
  applies from the Stage's OCIRepository. For any other one a workload's
  labels name, it reads `Unknown` with the same message whether that
  Kustomization exists or not.

## Delivery records have no outside witness

The recorder does not send records to a transparency log such as Rekor. Your
registry is the only place they are kept. Anyone who can delete from it can
drop the newest records of a stream. Only a follower that already read those
records notices they are gone; a new follower, or one that never read them,
does not. See [signed records](delivery-records.md).

## API version

The CRDs store `v1` and serve the deprecated `v1alpha1` until chart 8.0.
Fields are added conservatively and additively; see the
[CRD reference](crd-reference.md) for the current schema.
