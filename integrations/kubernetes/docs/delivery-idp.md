# Delivery reference: platform mode

This page covers what the promoter creates under `profile: platform`, on top of the
placement and Stages in
[Delivery reference: environments](delivery-environments.md).

Under `profile: platform` with Flux (`platform.flux.install`), a service no applier runs
yet gets, in each placed environment, an `OCIRepository` and a Kustomization
or HelmRelease named `<service>-<environment>`. They are created suspended,
and the pointer has no `spec.ref`, so nothing applies before a person.
The Kustomization or HelmRelease labels every object it applies, the
service's Pacto included, with `delivery.pacto.trianalab.io/environment` through
`spec.commonMetadata`, so the operator matches provisioning reports to that
environment.

The first promote waits for a person, and its question starts with the
placement, such as "deploy payments to namespace staging?". Approving it
confirms the placement under that person's name, creates the
`<service>-deployer` ServiceAccount with a RoleBinding to the chart's
`pacto-operator-delivery-deployer` ClusterRole, which holds only namespaced
workload kinds, and unsuspends the objects. Flux then applies every version as
that account. An agent's approval confirms nothing, and a declared placement
needs no confirmation.

## Trusted root on created pointers

With `delivery.publishers.trustedRoot` set, every `OCIRepository` Pacto
creates verifies signatures against it through
`spec.verify.trustedRootSecretRef`. The promoter copies the root into a Secret
`pacto-trusted-root` (key `trusted_root.json`) in each namespace it creates a
pointer in. No ClusterRole names Secrets, so list those namespaces in
`delivery.publishers.trustedRootNamespaces`: each gets a Role and RoleBinding
for that one Secret. In a namespace not listed, the promoter creates no
pointer and its reason names the namespace to add. Only the promoter or
break-glass writes that Secret. On every pass
the promoter puts back a root that differs from the configured one, and a
`pacto-trusted-root` it did not create stops it from creating a pointer in
that namespace. The Secret stays until the last pointer Pacto created in the
namespace is retired.

To rotate the root, run `helm upgrade` with the new
`--set-file delivery.publishers.trustedRoot=<file>`. On its next pass the
promoter updates `pacto-trusted-root` in each namespace, and Flux verifies the
next version against the new root. Check it with
`kubectl get secret pacto-trusted-root -n <namespace>`. Setting the root on an
existing install adds `trustedRootSecretRef` to the pointers Pacto created,
and removing it clears the reference. Keep a namespace in
`trustedRootNamespaces` until its last pointer is retired, so the promoter can
delete the copy.

The `verify.secretRef` Secret of a pointer you label yourself stays the
namespace's responsibility. Rotate a public key in place in that Secret: a
change to `spec.verify` itself needs break-glass (see
[What only break-glass may change](delivery-setup.md#what-only-break-glass-may-change)).

## Namespaces

With `delivery.environments.createNamespaces=true` in platform mode, the promoter
creates a missing namespace at once for a declared or observed placement. Any
other waits until a person runs
`pacto delivery ladder confirm --create-namespaces`, which signs the list of
candidates that person may read. Pacto labels the namespaces it creates and
deletes one only on `helm uninstall` with
`delivery.uninstall.deleteNamespaces=true`, and only when its private state
records it ([Leave Pacto delivery](delivery-exit.md)). `scope: namespace`
refuses the value.

## Environment targets and limits

An environment runs on one or more targets: a cluster member, a namespace on
one, or an environment offering such as a vcluster, pinned by digest. Each
target is one placement, planned with `pacto block plan placement/<name>`:

```yaml
environment: staging
target: {cluster: team-a, namespace: team-a-staging}
```

An environment's `limits` in the platform map say what its namespace carries:
`resourceQuota.hard`, `limitRange`, `defaultDeny`, `nodeSelector` and
`namespaceLabels`. `ingressClassName` names the IngressClass its services
use, and the plan refuses one the target cluster does not serve with
`NotFound`. The plan renders those objects, judged against the target
cluster's OpenAPI when a kubeconfig context named like the cluster reaches it.
Otherwise the plan notes them as `LIMITS_UNCHECKED`. Under `profile: platform`
the promoter creates them with each namespace it creates. Under `govern` the
plan's objects are the code you apply. Through the same context the plan also
reports each object as `missing`, `differs` or `same` on the cluster, which is
all it does under `observe`. When the cluster cannot be read, the drift is
unknown. A system namespace is refused with
`NamespaceNotOwned`. On an environment offering target, `limits.offering`
holds the offering's own values, checked against its schema.

### Publish a placement

`pacto block publish placement/<name>` signs the placement as you and pushes
it to `<registry>/pacto-placements`. Only a person publishes one. The
promoter of the cluster named in `target.cluster` reads it and places every
service of that environment in `target.namespace`, as a declared placement.
When a placement cannot be read or does not verify, the placement of that
environment reads unknown until it does. A placement policy pushed by hand at
the tag `placement` is named by the plan (`PLACEMENT_HAND_WRITTEN`); set
`adopts` to its digest to adopt it into the block.

### Publish a Stage

A Stage is a block too. `pacto block plan stage/<name>` takes the Stage's
namespace and spec, or one gate set over the newest one, such as
`--set spec.gates.vulnerabilities.minSeverity=critical`.
`pacto block publish stage/<name>` signs it as you and pushes it to
`<registry>/pacto-stages`; only a person publishes one. The promoter creates
the Stage, labelled with the block and its version, on the `startLevel` the
block declares, and applies each newer declaration over it. The start level is
fixed once the Stage exists: a newer one is reported, and an autonomy operation
moves the level. A Stage written by hand stays as it is: the plan says
so (`STAGE_HAND_WRITTEN`), and the promoter adopts it only when the document's
`adopts` names its uid. A person's `--action delete` deletes the Stage the
block created, and is refused with `BlockInUse` while an operation on that
Stage is open.

Admission holds every Stage to its block: only the promoter writes one
(`stage-writes` in [the security model](delivery-security.md#what-each-admission-policy-checks)).
The promoter owns every field of a Stage block's Stage, so a direct write is
put back on its next pass. On a Stage it creates from a placement it puts back
the fields the placement derives and keeps the approval the autonomy ramp lifts. A block no longer
published at all retires its Stage, and `helm uninstall` deletes the Stages
blocks created.

### Appliers

The Flux objects the promoter creates are an output of the service block:
it derives them from the deploy artifact of the accepted version, signed in
OCI, and admission lets only the promoter or break-glass change them. A
Stage block names its applier in `spec.applyRef`. When the block and its
`applyRef` are both named `<service>-<environment>`, the promoter creates
those Flux objects suspended, the first promote unsuspends them and the
block's retirement deletes them. An applier a GitOps tool
already runs, such as an Argo CD Application or a Flux Kustomization, keeps
applying from Git. The managed Stage beside it starts at observe and moves
nothing until a person raises its level with an operation. To switch that
applier to OCI, plan its adoption
([From GitOps to OCIOps](../../gitops-to-ociops.md)).

The platform map's `maxLifetime` (such as `14d`) caps temporary
environments. The promoter retires one once that time has passed since its
first Stage was created, even when the contract's `expires` is later.
