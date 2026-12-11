# From GitOps to OCIOps

Keep Argo CD or Flux. Pacto stops them shipping changes that break a
consumer, and moves delivery to signed artifacts when you are ready. Each
step is a declaration a person publishes, signed, to
`<registry>/pacto-adoptions`. The operator applies it to one application's
annotations, and a published revert undoes it. Git holds no declaration and
Pacto never writes Git.

OCIOps means Argo CD or Flux still applies the application, but from its
signed OCI bundle, pinned by digest, instead of a Git branch. Pacto moves the
digest after a plan, the impact check and, where the Stage asks for one, a
person's approval.

## The three steps

| Step | What you publish | What changes |
|---|---|---|
| Observe | Nothing: install with `--set profile=observe` | Pacto reads the cluster and writes nothing outside its namespace |
| Gate | `pacto.trianalab.io/gate: impact` | A render or a reconcile that breaks a consumer stops |
| OCI | `pacto.trianalab.io/delivery: oci` | A person approves the switch of the source to the signed bundle |

The operator sets the step's annotation on an Argo CD Application, a Flux
Kustomization or a Flux HelmRelease, with the tag of the declaration it
applied (`pacto.trianalab.io/adoption-tag`):

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: payments
  namespace: payments
  annotations:
    pacto.trianalab.io/delivery: oci
```

With delivery on, admission refuses both annotations from anyone but the
operator (`WrittenOutsideBlock`), so a hand edit or a Git manifest cannot set
them.
The OCI step keeps the gate. Any other value is refused with
`AdoptionDeclarationInvalid`, and the object stays gated. The chart values
`adoption.gate.selector` and `adoption.gate.namespaceSelector` declare the
gate for many objects at once. Only the annotation declares the OCI step,
because a source switch belongs next to its application.

Start with [Pacto with Argo CD](pacto-with-argo-cd.md) or
[Pacto with Flux](pacto-with-flux.md).

## Preview a step

`pacto block plan` prints the declaration and the plan it produces, and
changes nothing:

```console
$ pacto block plan adoption/payments -n payments --step oci
declaration   add pacto.trianalab.io/delivery: oci to Application payments/payments
plan          Stage payments-staging
  source      git https://git.acme.internal/payments.git@main path deploy/
           -> oci ghcr.io/acme/payments-deploy@sha256:9f2c...
  project     allowed
  objects     0 added, 0 removed, 0 changed, 0 unknown (complete)
  impact      clear
  approval    1 person (production follows in its own Stage)
applier       Argo CD (unchanged)
revert        publish a revert (pacto block plan adoption/payments --step revert); Pacto plans the return to the git source
asOf 2026-11-24T10:07:12Z  completeness complete
```

A person publishes the step with `pacto block publish` and the same
arguments, `--registry` and the plan's `--intent`. An agent's publish is
refused with `SettingNeedsPerson`. `-o patch` prints the annotation patch the
operator applies, and `--out` writes it to a file. An agent
calls `pacto_block_plan` with `{"kind": "adoption", "name": "payments"}` and
gets the same plan. The dashboard shows every declared application and its
step in the Adoption block of the Environments view.

## Compare GitOps and OCIOps

| Question | GitOps alone | With Pacto (gate, then OCI) |
|---|---|---|
| Where you review | The pull request | The plan of the step a person publishes, then the plan and objects diff on the Operation |
| How you roll back | Revert the commit | `pacto delivery undo`, a rollback Operation, or a published revert |
| When Pacto is down | Nothing changes | Argo CD or Flux keeps the last approved digest; views read `paused` with `asOf` |
| How you audit | Git history | Signed records per Stage and `pacto delivery history` |
| Air-gapped mirrors | A Git mirror | A registry mirror that keeps digests and signatures |
| How agents stay safe | Repository permissions | Agents draft; a person publishes and approves |
| Git credentials for Pacto | Not applicable | None |

## Where you review

You review twice. The declaration is a pull request in the repository that
holds the application, reviewed like any other change. Once it is applied,
the switch is an Operation of type `delivery.pacto.trianalab.io/adopt` on the
managed Stage beside the application. Its plan names the source it leaves,
the signed digest it moves to, the impact verdict and an
objects diff: what the bundle adds, removes or changes against the objects
the application runs now. An object Pacto cannot compare, such as a chart
template, reads `unknown` and makes the diff partial; a person then decides.
Every later promote and rollback shows the same plan and diff.

## How you roll back

A version that misbehaves rolls back like any delivered version:
`pacto delivery undo` or a rollback Operation, see
[Cancel and roll back](integrations/kubernetes/delivery-operations.md#cancel-and-roll-back).
To leave OCIOps, remove `pacto.trianalab.io/delivery: oci`. Pacto raises a
`delivery.pacto.trianalab.io/release` Operation that restores the source it
recorded when the switch was approved, and it waits for a person like the
switch did. The source to return to lives in the operator's private state,
so editing the Stage does not change it.

## When Pacto is down

Argo CD or Flux keeps applying the last approved digest; nothing in the
application depends on Pacto running. Nothing promotes while the promoter is
down. `pacto delivery status`, `pacto_delivery_status` and the dashboard read
the Stage as `paused` with the `asOf` of the last thing Pacto saw. The Argo
CD plugin keeps judging renders from the signed snapshots in the registry.
To stop using Pacto for good, see
[Leave Pacto delivery](integrations/kubernetes/delivery-exit.md).

## How you audit

With the recorder on, every Operation of a Stage, the switch and its revert
included, is a signed record in the registry: the source, the digest, the
gate verdicts, who approved and when. `pacto delivery history --stage
payments-staging` lists them, and `pacto delivery record verify` checks one.
The source URL that reaches a record carries no user, query or fragment:
Pacto refuses one with `SourceURLHasCredentials`. See
[signed records and history](integrations/kubernetes/delivery-records.md).

## Air-gapped mirrors

The bundle is addressed by digest, so a copy keeps its identity. Mirror the
signed bundles with their referrers, such as with `oras copy -r`, into the
registry the cluster reads, and point the chart's `registry` and
`delivery.publishers.registry` at it. A private Sigstore needs its trusted
root in `delivery.publishers.trustedRoot`, and Pacto puts it beside each Flux
pointer it creates. The CLI and the Argo CD plugin verify snapshots with a
trust config file you mount.

## How agents stay safe

An agent drafts. `pacto_block_plan` returns the declaration and the plan and
writes nothing; a person publishes the declaration. Only the promoter raises an
adopt or a release Operation, and each needs one person's approval whatever
the Stage's autonomy, so an agent's approval never counts toward it. An
admission policy refuses anyone else who adds the `apply-ref` label with an
`oci://` source.

## Why Pacto needs no Git write credential

Git holds no declaration: a person publishes it to OCI and the operator
writes its annotations, narrowed by admission policies to those keys. The
switch and the revert are writes to the Application, Kustomization or
HelmRelease in the cluster, made by the promoter's account and narrowed by
admission policies to the source fields. When a parent in Git applies the
object, such as an app of apps, the plan refuses with `SourceOwnedByParent`
and prints the patch to commit in the parent instead. Pacto never takes a Git
token for delivery.
