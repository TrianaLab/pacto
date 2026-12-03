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

## Several ladders

A platform map holds several named ladders over one set of environments, and
the rules that say which services follow each. A person publishes it with
`pacto block plan ladder/<name> --registry <registry>`, signed, as
`<registry>/pacto-ladder:ladder-<n>`. Gates go to `<registry>/pacto-gates`.

The promoter verifies the newest map under the approver signers. Each service
then promotes along its own ladder. The first rule that matches picks it, in
the order origin (the golden path it came from), domain, team, label, then
default. With no match, a map with one ladder uses it, then the ladder named
`default`. The chart's `ladder` only seeds the installation until a person
publishes a map; the map is then the one store of the ladders. A map that
does not verify holds every service, since its path is unknown.

```yaml
environments: [{name: dev}, {name: staging}, {name: qa}, {name: production}]
ladders:
  - {name: web, path: [dev, staging, production]}
  - {name: data, path: [dev, qa, production]}
assignments:
  - {ladder: web, domain: shop}
  - {ladder: data, default: true}
```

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
`namespaceLabels`. The plan renders those objects, judged against the target
cluster's OpenAPI when a kubeconfig context named like the cluster reaches it.
Otherwise the plan notes them as `LIMITS_UNCHECKED`. Under `profile: platform`
the promoter creates them with each namespace it creates. Under `govern` the
plan's objects are the code you apply. A system namespace is refused with
`NamespaceNotOwned`. On an environment offering target, `limits.offering`
holds the offering's own values, checked against its schema.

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
signed rule declared it. A workload Helm, a platform or another tool manages reads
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

## Adopted applications

An Argo CD Application, a Flux Kustomization or a Flux HelmRelease that
declares `pacto.trianalab.io/delivery: oci` gets the same managed Stage once
the ladder places its service. The Stage's `Adopted` condition says where
the switch stands, with a refusal code as its reason when Pacto cannot plan
it. Pacto raises one adopt Operation on that Stage and records the source to
return to in its private state, never on the Stage. See
[From GitOps to OCIOps](../../gitops-to-ociops.md).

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

## Platform mode

Under `profile: platform` with Flux, the promoter also creates the pointers, the
deployer account and the namespaces a service needs. See
[Delivery reference: platform mode](delivery-idp.md).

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
