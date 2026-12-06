# Delivery reference: environments and the installation ladder

With delivery on, a service needs no Stage, `environments[]` or Flux or
Argo CD object of its own: the promoter creates the
[Stages](../../glossary.md#stage) of each service with an accepted published
version along the installation ladder. Set up delivery first with
[Delivery reference: setup and gates](delivery-setup.md).

## The installation ladder

The installation ladder is the declared chain of environments every delivered
service goes through, in promotion order:

```yaml
delivery:
  environments:
    enabled: true
    ladder: [staging, production]
```

Each rung takes the versions the previous rung verified; the first takes them
from the registry. A cluster whose name names an environment, such as
`eu-prod`, hosts only that rung (`prod` reads as `production`); any other
cluster hosts every rung.

A contract that declares
[`environments`](../../contract-reference/environments.md) changes this:

- With no `environments[]`, the service gets every rung.
- With `environments[]`, the list is the exact set. A rung it leaves out is
  opted out, and an entry outside the ladder, such as a temporary `pr-412`, is
  a leaf that takes its versions from the registry.

## Several ladders

A platform map holds several named ladders over one set of environments and
the rules for which services follow each. A person publishes it with
`pacto block plan ladder/<name> --registry <registry>`, signed, as
`<registry>/pacto-ladder:ladder-<n>`, and gates to `<registry>/pacto-gates`.

The promoter verifies the newest map under the approver signers, and each
service promotes along the ladder of the first rule that matches, in the order
origin (the golden path it came from), domain, team, label, then default. With
no match, a map with one ladder uses it, then the ladder named `default`. The
chart's `ladder` seeds the installation until a person publishes a map, which
then holds the ladders. A map that fails verification holds every service,
since its path is unknown.

```yaml
environments: [{name: dev}, {name: staging}, {name: qa}, {name: production}]
ladders:
  - {name: web, path: [dev, staging, production]}
  - {name: data, path: [dev, qa, production]}
assignments:
  - {ladder: web, domain: shop}
  - {ladder: data, default: true}
```

## Proposed rungs

The promoter also proposes rungs it finds in the cluster: a suffix `-<x>`
shared by the namespaces `<service>-<x>` of two or more services, and the
environments cluster names advertise. A proposed rung changes nothing until a
person confirms it and then stays a leaf, so inference never decides what
reaches a declared rung.

`pacto delivery inbox` and the dashboard inbox show the proposal with the
exact command to confirm it:

```bash
pacto delivery ladder confirm --proposal sha256:<digest>
pacto delivery ladder confirm --proposal sha256:<digest> --drop qa
```

The command signs the confirmation keyless after a fresh login and pushes it to
the approvals repository, unless the proposal changed since the inbox showed
it. The promoter counts the newest record signed by a person under
`delivery.identities.signers` who may approve `environmentladders`, granted to
the user since a certificate names no group. No API serves
`environmentladders`, so apply the ClusterRole as a manifest:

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

Unless a signed rule declared it, the promoter refuses:

- the `kube-*`, delivery, `flux-system` and `argocd` namespaces;
- a namespace an earlier rung of the service took;
- a namespace holding a workload or Pacto of an unknown owner or another team.

A workload Helm, a platform or another tool manages
reads unknown: Pacto never adds a second applier. An unplaced environment says
why.

## The Stages Pacto creates

A placed environment gets the Stage `<service>-<environment>` in its
namespace, beside the adopted Argo CD Application or Flux object that applies
the workload. A later rung's Stage names the previous rung's Stage as
`upstreamStage`. Each carries the label
`delivery.pacto.trianalab.io/managed-by=pacto` and annotations with its
placement. Pacto sets `startLevel` and `approval` only at creation: an
applier labelled for it starts autonomous with every promote held for a
person, any other at `observe`. Pacto acts only on objects its private
state records as its own, never on a hand-written Stage.

## Adopted applications

An Argo CD Application, Flux Kustomization or Flux HelmRelease that
declares `pacto.trianalab.io/delivery: oci` gets the same managed Stage once
the ladder places its service. Its `Adopted` condition says where the switch
stands, with a refusal code as its reason when Pacto cannot plan it. Pacto
raises one adopt Operation and keeps the source to return to in its private
state. See
[From GitOps to OCIOps](../../gitops-to-ociops.md).

## The service-wide raise

Once every Stage of a service has earned it, the promoter opens one
`autonomy-ramp` operation on its first Stage, one inbox item such as "Raise payments to automatic staging and approval-gated
production (12 verified staging promotions, 0 rollbacks)?". A service earns it
when:

- every Stage is one Pacto created, autonomous with every promote held for a
  person, and recording;
- each Stage has `spec.autonomy.proposeAfter` (default 10) verified promotes in
  a row since its last level change, with no rollback, freeze or failure;
- the contract running in production declares a passing readiness
  (`pacto.readiness`).

A person from the service team who may update the workload of every listed
Stage approves it once. A rollback, a freeze, an expired readiness or a ladder
change since the approval rejects it; otherwise the promoter sets
`spec.approval.always: false` on each listed Stage. Production is never listed
and keeps asking a person. Production is the rung that ends a ladder of the
platform map (or of the chart seed), or one the policy or its name declares
production. A confirmed rung beside the ladder, such as `preview`, ends none,
and a temporary environment never ends a ladder. Step-down stays per Stage, and a service with a
hand-written Stage gets no raise. Reading `autonomy-ramp` records needs core
release C or later.

## When another tool promotes

Delivery only gates when another tool owns promotion; the chart lists the
promoters it detects under `fingerprints.promoters`. When the cluster serves a
promoter's CRD, or Pacto cannot tell, the whole installation
is gate-only: every plan runs its gates, and the promoter creates no Stage,
namespace or applier, writes no pointer and raises no automatic promote or
service-wide raise. The Environments view leads with
"promotion owned by Kargo: Pacto gates and writes no pointer". A workload
that carries a promoter's label or annotation makes only its own Stage
gate-only, as [`external: <product>`](delivery-reach.md#which-manager-applies-a-stage).

## Values per environment

A Stage's `spec.environment` is a DNS label, such as `production`, fixed at
creation: an update that changes it is refused with "environment is fixed at
creation; create a new Stage". An existing Stage keeps its value. The environment selects the values the
applier may apply from the one deploy digest every Stage runs:

| Applier | The selection Pacto accepts |
|---|---|
| Argo CD Application | `spec.source.helm.valueFiles: [values-<environment>.yaml]`, with nothing else under `helm` |
| Flux Kustomization | `spec.path` ending in `overlays/<environment>` |

The promoter records the applier's selection in `status.applier.values` as
observed, accepted or not; a failed read leaves `status.applier` as it was.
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

Under `profile: platform` with Flux, the promoter also creates the pointers,
deployer account and namespaces a service needs. See
[Delivery reference: platform mode](delivery-idp.md).

## Rungs built from offerings

Under `profile: platform` a rung can come with its own cluster. List it in
`delivery.environments.offerings`, by rung name, with the same
`{ref, compatibility, values}` a contract's `environments[].offering` takes:

```yaml
delivery:
  environments:
    offerings:
      staging:
        ref: oci://ghcr.io/acme/environment-cloud@sha256:<digest>
        compatibility: ^1.0.0
        values: {target: dev-eu}
```

The offering must declare that it produces a cluster. The promoter plans each
rung as a provision Operation with no Stage, which a person approves since a
rung is persistent. The produced cluster joins the hub as a member once it
reports Ready, and deliveries into the rung wait for it. A contract may not
use a rung's name. See
[Environment compositions](../../environment-compositions.md).

## Retirement and events

A Stage Pacto created is retired `delivery.environments.retireAfter` (default
`168h`) after its environment leaves the installation ladder or the contract,
or a temporary environment passes its `expires`. Retiring deletes the Stage,
the Flux objects Pacto created for it and, once the service has no Stage left
in that namespace, its deployer account. Pacto never deletes a namespace or a
workload, and a pass that read the index or ladder records in part retires
nothing.

The promoter reports `EnvironmentCreated` and `EnvironmentDeleted` once per
Stage it created, including a delete made while it was down, and posts them as
CDEvents to `delivery.recorder.cdeventsSink`.

## What the promoter publishes

| ConfigMap in the delivery namespace | Holds | Who reads it |
|---|---|---|
| `pacto-delivery-environments` | The declared and confirmed rungs, the open proposal and its digest, the count of unplaced environments, `asOf` and completeness. It names no service | Every authenticated user |
| `pacto-delivery-placements` | Each service's environments with their source, placement and Stage, the private state and the namespaces waiting to be created | Only the promoter and whoever the platform binds |

`pacto delivery environments` and the dashboard's Environments view show the
rows a reader may see and count the rest.

## The placement policy

For explicit placement, a security owner signs a placement policy: an
in-toto statement of predicate type `delivery.pacto.trianalab.io/placement/v1`
signed by a `role: policy` key of `delivery.publishers.policySigners` and
pushed as tag `placement` to the repository of the
[signed delivery policy](delivery-security.md#the-signed-delivery-policy).
An older promoter keeps reading the delivery policy.

```yaml
predicate:
  at: "2026-11-22T09:00:00Z"   # signed time; an older policy is ignored
  rules:                       # first match wins
    - name: payments-team
      services: ["pay*"]       # empty places every service
      environments: ["*"]
      namespace: "{service}-{environment}"
```
