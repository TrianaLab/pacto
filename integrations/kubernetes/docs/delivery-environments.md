# Delivery reference: environments and the installation ladder

With delivery on, a service needs no Stage, no `environments[]` and no Flux or
Argo CD object of its own. The promoter reads the organization index, finds
each service whose published version has an accepted publisher verdict and
creates its [Stages](../../glossary.md#stage) along the installation ladder.
Set up delivery first with
[Delivery reference: setup and gates](delivery-setup.md).

## The installation ladder

The installation ladder is the chain of environments every delivered service
goes through, in promotion order. It counts as declared:

```yaml
delivery:
  environments:
    enabled: true
    ladder: [staging, production]
```

Each rung takes the versions the rung before it verified; the first takes them
from the registry. A cluster whose name names an environment, such as
`eu-prod`, hosts only that rung (`prod` reads as `production`); any other
cluster hosts every rung.

A contract changes this only when it declares
[`environments`](../../contract-reference/environments.md):

- With no `environments[]`, the service gets every rung.
- With `environments[]`, the list is the exact set. A rung it leaves out is
  opted out, and an entry outside the ladder, such as a temporary `pr-412`, is
  a leaf that takes its versions from the registry.

## Proposed rungs

The promoter also proposes rungs it finds in the cluster: a suffix `-<x>`
shared by the namespaces `<service>-<x>` of two or more services, and the
environments cluster names advertise. A proposed rung is muted and changes
nothing until a person confirms it, and once confirmed it stays a leaf, so
inference never decides what reaches a declared rung.

`pacto delivery inbox` and the dashboard inbox show the proposal with the
exact command to confirm it:

```bash
pacto delivery ladder confirm --proposal sha256:<digest>
pacto delivery ladder confirm --proposal sha256:<digest> --drop qa
```

The command signs the confirmation keyless after a fresh login and pushes it to
the approvals repository the promoter reads. It signs nothing when the proposal
changed since the inbox showed it. The promoter counts the newest record a
person signed under one of `delivery.identities.signers` who may approve
`environmentladders`, granted to the user, since a certificate names no group.
No API serves `environmentladders`, so the ClusterRole is applied as a manifest:

```bash
kubectl apply -f - <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: pacto-ladder-approver}
rules: [{apiGroups: [delivery.pacto.trianalab.io], resources: [environmentladders], verbs: [approve]}]
YAML
kubectl create clusterrolebinding pacto-ladder-approver \
  --clusterrole=pacto-ladder-approver --user=<user>
```

A dropped rung is never proposed again.

## Where a service runs

For each rung, the promoter places the service in the first namespace that
applies:

1. The namespace of a hand-written Stage of the service for that environment.
2. A rule of the signed placement policy (declared).
3. Where a Pacto of the service runs, when its contract comes from the same
   repository and team (inferred, observed once an applier runs it).
4. The namespace of the workload the published contract was inferred from.
5. The namespace a GitOps source of the service's verified repository deploys to.
6. The namespace named after the environment (default).

The promoter refuses `kube-*`, the delivery, `flux-system` and `argocd`
namespaces, a namespace an earlier rung of the service took, and a namespace
holding a workload or Pacto of an unknown owner or of another team, unless a
signed rule declared it. A workload Helm, an IDP or another tool manages reads
unknown: Pacto never adds a second applier. An unplaced environment says why.

## The Stages Pacto creates

A placed environment gets the Stage `<service>-<environment>` in its
namespace, beside the adopted Argo CD Application or Flux object that already
applies the workload. The Stage of a later rung names the Stage of the rung
before it as `upstreamStage`. Each carries the label
`delivery.pacto.trianalab.io/managed-by=pacto` and annotations with its
placement. Pacto sets `startLevel` and `approval` only when it creates the
Stage: an applier labelled for it starts autonomous with every promote held
for a person, and any other starts at `observe`. Pacto never touches a
hand-written Stage, whatever its labels say: it acts only on the objects its
private state records it created.

## The service-wide raise

Once every Stage of a service has earned it, the promoter opens one
`autonomy-ramp` operation on the service's first Stage. The inbox shows it as
one item, such as "Raise payments to automatic staging and approval-gated
production (12 verified staging promotions, 0 rollbacks)?". A service earns it
when:

- every Stage is one Pacto created, autonomous with every promote held for a
  person, and recording;
- each Stage has `spec.autonomy.proposeAfter` (default 10) verified promotes in
  a row since its last level change, with no rollback, freeze or failure;
- the contract running in production declares a passing readiness
  (`pacto.readiness`).

A person from the service team who may update the workload of every listed
Stage approves it once. Before it applies, the promoter checks again: a
rollback, a freeze, an expired readiness or a ladder change since the
approval rejects it. Then it sets `spec.approval.always: false` on each
listed Stage. Production is never listed and keeps asking a person.
Step-down stays per Stage. A service with a hand-written Stage gets no raise.
Records of an `autonomy-ramp` need core release C or later to read.

## When another tool promotes

Delivery only gates when another tool owns promotion. The chart lists the
promoters it detects under `fingerprints.promoters`. When the cluster serves a
promoter's CRD, or Pacto cannot tell whether it does, the whole installation
is gate-only: the promoter creates no Stage, namespace or applier, writes no
pointer and raises no automatic promote or service-wide raise, while every
plan still runs its gates. The Environments view then leads with
"promotion owned by Kargo: Pacto gates and writes no pointer". A workload
that carries a promoter's label or annotation makes only its own Stage
gate-only, as [`external: <product>`](delivery-reach.md#which-manager-applies-a-stage).

## Values per environment

A Stage's `spec.environment` is a DNS label, such as `production`, fixed at
creation: an update that changes it is refused with "environment is fixed at
creation; create a new Stage". An existing Stage keeps its value. The
environment selects the values the applier may apply from the one deploy
digest every Stage runs:

| Applier | The selection Pacto accepts |
|---|---|
| Argo CD Application | `spec.source.helm.valueFiles: [values-<environment>.yaml]`, with nothing else under `helm` |
| Flux Kustomization | `spec.path` ending in `overlays/<environment>` |

The promoter records what the applier selects in `status.applier.values` as
observed, accepted or not, and a failed read leaves `status.applier` as it was.
Pacto never writes or renders the selection. Any other selection, such as two
value files or a Kustomization that builds `overlays/prod` for
`spec.environment: production`, sets `Mediated` `False` with
`OtherEnvironmentValues`. Rename the value file or overlay, or create a Stage
with the matching environment.

A promote waits for a person when:

- the selected file is missing from the digest;
- a HelmRelease's chart carries `values-<environment>.yaml`: a HelmRelease
  cannot select a file inside an OCI chart;
- the applied values differ from the contract's
  [environment file](../../contract-reference/environments.md#values-per-environment),
  or the environment declares no file while the applier applies one.

A promote stops, and no approval clears it, when the environment's values fail
with one of the four
[offering parameter codes](../../contract-reference/environments.md#offering-parameters).

## IDP mode

Under `profile: idp` with Flux (`idp.flux.install`), a service no applier runs
yet gets, in each placed environment, an `OCIRepository` and a Kustomization
or HelmRelease named `<service>-<environment>`. They are created suspended,
and the pointer has no `spec.ref`, so nothing applies before a person.

The first promote waits for a person, and its question starts with the
placement, such as "deploy payments to namespace staging?". Approving it
confirms the placement under that person's name, creates the
`<service>-deployer` ServiceAccount with a RoleBinding to the chart's
`pacto-operator-delivery-deployer` ClusterRole, which holds only namespaced
workload kinds, and unsuspends the objects. Flux then applies every version as
that account. An agent's approval confirms nothing, and a declared placement
needs no confirmation.

### Trusted root on created pointers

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

With `delivery.environments.createNamespaces=true` in IDP mode, the promoter
creates a missing namespace at once for a declared or observed placement. Any
other waits until a person runs
`pacto delivery ladder confirm --create-namespaces`, which signs the list of
candidates that person may read. Pacto labels the namespaces it creates and
deletes one only on `helm uninstall` with
`delivery.uninstall.deleteNamespaces=true`, and only when its private state
records it ([Leave Pacto delivery](delivery-exit.md)). `profile: hardened`
refuses the value.

## Retirement and events

A Stage Pacto created is retired `delivery.environments.retireAfter` (default
`168h`) after its environment leaves the installation ladder or the contract,
or a temporary environment passes its `expires`. Retiring deletes the Stage,
the Flux objects Pacto created for it and, once the service has no Stage left
in that namespace, its deployer account. Pacto never deletes a namespace or a
workload, and a pass that read the index or the ladder records only in part
retires nothing.

The promoter reports `EnvironmentCreated` and `EnvironmentDeleted` once for
each Stage it created, including a delete made while it was down, and posts
them to `delivery.recorder.cdeventsSink` as CDEvents.

## What the promoter publishes

| ConfigMap in the delivery namespace | Holds | Who reads it |
|---|---|---|
| `pacto-delivery-environments` | The declared and confirmed rungs, the open proposal and its digest, the count of unplaced environments, `asOf` and completeness. It names no service | Every authenticated user |
| `pacto-delivery-placements` | Each service's environments with their source, placement and Stage, the private state and the namespaces waiting to be created | Only the promoter and whoever the platform binds |

`pacto delivery environments` and the dashboard's Environments view show the
rows a reader may see and count the rest.

## The placement policy

A security owner who wants explicit placement signs a placement policy: an
in-toto statement of predicate type `delivery.pacto.trianalab.io/placement/v1`
signed by a `role: policy` key of `delivery.publishers.policySigners`, pushed
under the tag `placement` of the repository the
[signed delivery policy](delivery-security.md#the-signed-delivery-policy)
lives in. An older promoter keeps reading the delivery policy.

```yaml
predicate:
  at: "2026-11-22T09:00:00Z"   # signed time; an older policy is ignored
  rules:                       # first match wins
    - name: payments-team
      services: ["pay*"]       # empty places every service
      environments: ["*"]
      namespace: "{service}-{environment}"
```
