# Troubleshooting and limits

Find out why a `Pacto` shows the status it does, what to change and where the
operator's view of your cluster ends.

Every answer starts on the `Pacto` object: its conditions name the stage that
produced the verdict, its events say what changed and its findings name each
problem. When a finding reads `Unknown`, the limits below tell you whether a
setting or a boundary of what the operator can see is the cause.

Start from the status and follow the box that matches it:

```mermaid
flowchart LR
    %% caption: Read the conditions first; Unknown usually points at a setting or a limit.
    accTitle: Troubleshoot a Pacto status
    accDescr: Describe the Pacto to read its conditions and events. An Unknown status points at opt-in features or known limits. Invalid and NonCompliant point at the contract or the workload. Delivery problems have their own checks.
    you(["kubectl describe"]):::actor --> cond{{"Conditions"}}:::gate
    you --> events("Events"):::service
    cond --> unknown("Unknown"):::unknown
    cond --> bad("Invalid or NonCompliant"):::bad
    cond --> delivery[["Delivery problems"]]:::stage
    unknown --> optin("Opt-in features"):::core
    unknown --> limits("Known limits"):::unknown
    bad ~~~ unknown
    delivery ~~~ unknown
```

- The conditions say which stage produced the verdict, and each `reason` is a fixed identifier you can match on.
- `Unknown` means something could not be observed; it never means a violation.
- Most `Unknown` results clear once you turn on an opt-in feature or bind an interface.
- Events expire after an hour; conditions and `status` are the durable record.

<div class="pd-details" markdown>
<section data-for="you" data-kicker="Start here" markdown>

## Read the status

```bash
kubectl describe pacto <name>
kubectl get pacto <name> -o yaml | yq '.status'
```

[Runtime observations](runtime-observations.md) lists every finding code. To
re-observe now, annotate the target Service: any update to it enqueues a check.

```bash
kubectl annotate service <target> reconcile-requested-at="$(date -u +%FT%TZ)" --overwrite
```

Every finding carries `evidenceRefs`: which collector saw it and when.
`collector` reads `k8s-observer` for the Kubernetes API alone and
`k8s-observer+ebpf` when [node agent evidence](../../runtime-conformance.md#the-kubernetes-node-agent) decided
the result. Cluster status is a live reading, recomputed on every check; for a
record that outlives it, use the [Evidence Server](../../how-pacto-works.md#collectors-and-the-evidence-boundary), which
writes to your registry.

</section>
<section data-for="cond" data-kicker="Which stage" markdown>

## Reading the conditions

`status.contractStatus` says what the verdict is; the conditions say which
stage produced it:

| Condition | Status | Reason | What happened |
| --- | --- | --- | --- |
| `ContractValid` | `True` | `Parsed` | The contract loaded and passed validation. |
| `ContractValid` | `True` | `ReferenceOnly` | Same, and the contract declares no `spec.target`, so nothing further is observed. |
| `ContractValid` | `False` | `Invalid` | The contract is structurally wrong. `status.validation` names the errors. |
| `ContractValid` | `False` | `ContractUndeclared` | The contract does not declare its `pactoVersion`, `service.name` or `service.version`. |
| `ContractValid` | `Unknown` | `Unavailable` | The contract could not be obtained: registry unreachable, auth rejected, tag not found. |
| `ContractValid` | `Unknown` | `PullSecretNotGranted` | The operator may not read the pull secret; the message names the grant to add ([pull secrets](installation.md#pull-secrets-outside-granted-namespaces)). |
| `RuntimeObserved` | `True` | `Found` | Runtime evidence was collected. |
| `RuntimeObserved` | `False` | `ObservationFailed` | A cluster query errored. The message carries the API error. |
| `ReadinessSatisfied` | `True` | `Satisfied` | `score >= minScore`. |
| `ReadinessSatisfied` | `False` | `BelowMinScore` | The gate is not met. The message breaks the score down by claim status. |
| `ReadinessSatisfied` | `False` | `Expired` | The assessment is past its `expires:` date, which scores it 0. |
| `OwnerVerified` | `True` | `OwnerSignerAllowed` | A member of the current owner or a default approver signed the owner change. |
| `OwnerVerified` | `False` | `OwnerSignerNotPerson` | An agent, CI or workload identity signed the owner change. |
| `OwnerVerified` | `False` | `OwnerSignerNotAllowed` | A person outside the owner's members and the default approvers signed it. |
| `OwnerVerified` | `Unknown` | `OwnerSignerUnverified` | No signature verified, or what it is checked against could not be read. |

A missing `RuntimeObserved` means no observation ran; a missing
`ReadinessSatisfied` means the contract declares no `readiness:` block. A
condition whose `observedGeneration` is behind `metadata.generation` was not
re-evaluated on the latest spec.

</section>
<section data-for="events" data-kicker="What changed" markdown>

## Reading the events

The `Events:` block that closes `kubectl describe pacto <name>` says what
changed, including a tag force-pushed underneath you. The operator emits
exactly eight:

| Reason | Type | Emitted when | What it tells you |
| --- | --- | --- | --- |
| `ContractInvalid` | `Warning` | The contract was obtained and judged invalid | Fix the contract. |
| `ContractUnavailable` | `Warning` | The contract could not be obtained at all | Registry unreachable, auth rejected, tag missing. |
| `ValidationFailed` | `Warning` | A loaded contract ends as anything but `Compliant` or `Reference`, and the status changed | Carries the counts, such as `ContractStatus: NonCompliant, 2 errors, 1 warnings`. |
| `ContractRecovered` | `Normal` | The status returned to `Compliant` or `Reference` | The other half of the warnings above. |
| `RevisionCreated` | `Normal` | A `PactoRevision` was created for a newly resolved contract | Expected on every version change. |
| `TagOverwritten` | `Warning` | A tag that already resolved now points at a different digest | Someone force-pushed the tag ([reference forms](contract-bindings.md#choosing-a-reference-form)). |
| `ReadinessGateUnmet` | `Warning` | The readiness gate went from met to unmet | The message breaks the score down by claim status. |
| `ReadinessRecovered` | `Normal` | The readiness gate went from unmet to met | The other half of the pair above. |

On `Unknown`, `ValidationFailed` reads `0 errors, 0 warnings`: trust the counts
over the reason. Most events fire once per change of status, so a `Count`
above 1 means the status flapped.

</section>
<section data-for="unknown" data-kicker="Could not observe" markdown>

## Status is `Unknown`

A required assertion could not be evaluated. The finding code says why:

- **`EVIDENCE_MISSING`**: nothing was collected; check that
  `spec.target.serviceName` names a real Service.
- **`OBSERVATION_UNSUPPORTED`**: the dimension cannot be observed here, such as
  an `ExternalName` dependency or metrics while metrics observation is off.
- **`COLLECTION_FAILED`**: a cluster query errored or the node agent could not
  load its kernel program.
- **`HEALTH_FAILING`**: the declared health endpoint answered with a 5xx, or
  the readiness probe keeps every pod out of Ready.
- **`EVIDENCE_STALE`**: the node agent on the pod's node stopped reporting.
- **`EVIDENCE_INSUFFICIENT`**: some evidence arrived, but not enough to decide.

### Metrics or health always `Unknown`

Metrics need metrics observation on for the namespace and active health checks
need probing on ([opt-in features](#opt-in-features)). The `RuntimeObserved`
message ends with where each setting came from: `namespace has no
pacto.trianalab.io/observe label` means label the namespace or set the chart
value to `on`. With probing off, health falls back to an `httpGet` readiness
probe on the container behind the health port, and a workload scaled to zero
reads `EVIDENCE_INSUFFICIENT`.

### Node agent evidence is missing

```bash
kubectl -n pacto-node-agent get daemonset pacto-node-agent
kubectl -n pacto-node-agent get noderuntimeobservations,leases
```

No DaemonSet means `nodeAgent.enabled` is off. A node with no
`NodeRuntimeObservation` reads `EVIDENCE_STALE`: read the agent pod's log on
that node. Collection `Failed` usually means the kernel lacks BTF
([turn it on](../../runtime-conformance.md#turn-it-on)).

</section>
<section data-for="bad" data-kicker="Contract or workload" markdown>

## Status is `Invalid` or `NonCompliant`

`Invalid` means validation failed or the artifact could not be parsed.
Reproduce it locally:

```bash
pacto validate oci://ghcr.io/your-org/my-service-pacto:1.2.0
```

`NonCompliant` means at least one confirmed violation, such as a
`CONFIGURATION_MISMATCH`. `Reference` means the contract declares no
`spec.target`. A contract that does not resolve needs a reachable reference, a
pull secret for a private registry and, when it carries no tag, at least one
valid semver tag; `kubectl get pactorevisions` shows what resolved.

</section>
<section data-for="delivery" data-kicker="Delivery" markdown>

## Delivery problems

- **A Stage's applier is not adopted.** `status.applier` names the manager the
  promoter found: `ApplierConflict` means another manager owns a workload, and
  `ApplierUnknown` means Pacto could not tell. The promoter adopts Argo CD and
  Flux only ([which manager applies a Stage](delivery-setup.md#which-manager-applies-a-stage)).
- **Records are not written.** Read the Stage's `RecordStoreReady` reason.
  `WriteOnceTags` is healthy; `RegistryUnavailable` quotes the registry
  ([check it works](delivery-setup.md#check-it-works)).
- **An approval does not count.** An Approval counts once its record is
  written; an empty `status.record` means approve again
  ([signed approvals](delivery-setup.md#delivery-signed-approvals)).

`pacto impact` in CI prints one `Targets:` line per cluster snapshot:

| The line says | Fix |
|---|---|
| `unverified` | Set `PACTO_DELIVERY_TRUST` or pass `--delivery-trust` |
| `signed by <key> (not scoped to this cluster)` | Add `streams: ["<uid>/pacto-targets/snapshot"]` to the cluster's trust entry |
| `stale` | Check the operator logs for `target snapshot not published` |
| `unavailable, not used` | Check the operator runs with `registry` set and the trust entry holds its installation key |

### Delivery and private registries

A private contract or deploy repository needs a login in three places, or the
checks that read it answer Unknown: `delivery.promoter.registryCredentials.secretName`
on the chart, `secretRef` on each OCIRepository and
`spec.contractRef.pullSecretRef` in `delivery/pacto.yaml`, which
`pacto init --delivery --registry-secret <name>` writes.

Delivery records live only in your registry, with no transparency log as an
outside witness: anyone who can delete from it can drop the newest records of
a stream, and only a follower that already read them notices.

### A composition stays unready with `InstallerAccountRefused` { #a-composition-stays-unready-with-installeraccountrefused }

In each `pacto-env-<environment>` namespace and each namespace of
`platform.compositionInstaller.namespaces` only the writers in
[environment namespaces](access-and-security.md#environment-namespaces) write
what a composition uses. Crossplane never adopts an object another writer
created under a name the composition uses, and in a listed namespace an
installer release reads no `valuesFrom` or `postBuild.substituteFrom` and its
chart only from a `pacto-installer-*` source. Either way the composite stays
unready and its events name the object:

```bash
kubectl get events -n <namespace> --field-selector involvedObject.name=<composite>
```

Remove it and the composition creates its own. In
`pacto-env-<environment>` a person's delete is refused too: delete the composite
first, then the object as Crossplane core, which needs impersonation rights
(`kubectl delete --as system:serviceaccount:<crossplane-namespace>:crossplane`),
then create the composite again. For a release that reads values from a Secret
or ConfigMap, set the values in the release's own
spec in the composition.

</section>
<section data-for="optin" data-kicker="Turn it on" markdown>

## Opt-in features

Some observation runs only where you turn it on, because it costs cluster
calls or opens an in-cluster request surface:

- **Metrics observation**: `controller.metricsObservation` (flag
  `--enable-metrics-observation`).
- **Active health probing**: `controller.probing` (flag `--enable-probing`),
  an in-cluster HTTP GET against the health port and path.
- **Interface name-match discovery**:
  `controller.interfaceNameMatchDiscovery` binds an interface to the Service
  port of the same name.
- **Egress gateway logs**: `controller.egressGatewayLogs=on` reads the Istio
  egress gateways' access logs.

Probing and metrics observation take `auto`, `on` or `off`. Under `auto` each
runs only in namespaces labelled `pacto.trianalab.io/observe` with `probing`,
`metrics` or `probing.metrics`. Only `controller.metricsObservation=on` grants
read access to ServiceMonitors and PodMonitors; an operator installed without
the chart needs its own ClusterRole for them. See
[Operator configuration](operator-configuration.md) for the flags.

</section>
<section data-for="limits" data-kicker="Where the view ends" markdown>

## Known limits

The operator reports a violation only when it has evidence of one, and it
never modifies the workloads it watches.

### Observation boundaries

`ExternalName` and non-Pacto Services, non-HTTP capability bindings and
interfaces with no binding read `Unsupported`, which makes the contract
`Unknown`. External hosts show in `status.externals`, read from the Pacto's
own namespace only.

### Runtime conformance boundaries

The node agent misses `hostNetwork` pods, loopback-only listeners, UDP, the
protocol inside TLS and calls it never saw resolved by DNS. A `NodePort` or an
HTTPRoute leaves exposure unknown. A `hostNetwork` pod in a workload namespace
makes caller coverage partial, so delivery holds breaking changes for review;
list namespaces you control in `controller.kernelEvidence.callerIgnoreNamespaces`.
Off Kubernetes, run
[`pacto agent`](../../runtime-conformance.md#watch-a-host-with-pacto-agent) yourself.

### Adoption gate boundaries

An adoption declaration on an Application outside its workload's namespace
refuses with `ApplierOutsideStageNamespace`: move it there with Argo CD's
Applications in any namespace. Whoever edits an object can remove its
annotation or label gate; only `adoption.gate.namespaceSelector` declares one
they cannot. The Flux gate holds the next reconcile, so the revision that
broke the contract is already applied. A plugin image from core 4.6 or earlier
gates every Application it discovers, whatever `PACTO_GATE_SCOPE` says.

### Node agent heartbeat and identity

Each agent renews a Lease named after its node; a node whose Lease and
observation stop advancing reads stale. From Kubernetes 1.30 an admission
policy lets each agent write only its own node's objects.

### `NotEvaluated` is reserved

`NotEvaluated` is a valid `contractStatus` value the operator never writes: a
targeted contract with no evidence reads `Unknown`.

### Stabilization delay

An absence, such as `INTERFACE_ABSENT` or `CONFIGURATION_ABSENT`, reads
`Unknown` until it lasts the whole `--stabilization-window` (two minutes by
default). A mismatch is `NonCompliant` on the first check. Gate deployments
with that in mind ([timing](delivery-operations.md#timing)).

### Configurations that take their schema by ref

A configuration with `ref: oci://...` is checked against the referenced
schema. A ref on the contract's own registry host uses its pull Secret, any
other host is pulled anonymously and internal addresses are refused. A failed
pull reads `CONFIG_REF_UNVERIFIED`.

### Secret-backed configuration evidence

A configuration bound to a Secret is checked for existence only. The operator
reads Secret metadata where `controller.secretGrants` or the watched
namespaces allow it; elsewhere it reads `OBSERVATION_UNSUPPORTED` and names the
grant to add.

</section>
</div>

## Try it

```bash
kubectl describe pacto <name>
```

## Next

See what a running service does on the network: [Runtime conformance](../../runtime-conformance.md#the-kubernetes-node-agent).
