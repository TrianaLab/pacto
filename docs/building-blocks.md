# Building blocks

A building block is one versioned, signed thing Pacto plans and publishes: a
service, an [offering](platform-offerings.md), a
[golden path](golden-paths.md) and the other kinds below. Every block goes
through one kernel, so every kind gets the same checks. `pacto block list`,
`get`, `check`, `plan`, `publish` and `test` are the commands over it; the
[CLI reference](cli-reference.md#pacto-block) lists their flags.

## What every kind declares

Each block kind is one data row in the kernel, naming:

- where the kind's schema of truth lives, read at the exact version a block
  names
- the field each parameter of a block sets
- who uses a block of the kind, and the one code a delete or retire of a used
  block is refused with
- the object kinds its adapter writes and the access it grants
- the changes that always need a person, such as a delete or a retire
- the record its publish writes

A field that does not apply records why; a test fails the build when a kind
lacks one. The kernel knows sixteen kinds: `service`, `offering`,
`golden-path`, `environment-offering`, `ladder`, `policy`, `agent-access`,
`settings`, `adoption`, `source`, `producer`, `cluster-member`, `catalog`,
`placement`, `interface` and `adapter`. A kind whose row is still being filled
has no planner: `pacto block plan` refuses it with `ArgumentInvalid`.

### Gates and access grants

A gate's `type` is `policy`, `impact`, `readiness`, `approval`, `runtime`,
`window`, `progressive` or `external`. An `impact` gate's `unknown` is `hold`
or `holdAndNotify`; both hold. The
[vulnerability gate](vulnerabilities.md#the-stage-gate) is set on a Stage. A
`policy` gate naming a provider or `team:<name>` approver absent from Settings
is refused with `NotFound`; its plan counts the changes it would hold now and
over the last 30 days. An `approval` gate counts one approval per listed
approver, from that person or a member of that team, whatever
`identities.teamGroupPrefix` says. A `progressive` gate judges
[waves](integrations/kubernetes/delivery-waves.md) and the
[error budget](integrations/kubernetes/delivery-error-budget.md) as a Stage's
gates do. An `agent-access` grant names only tools `tools/list` holds at the
running version and needs a person for a widening change; an agent may publish
a narrowing one. The operator applies the newest grant that verifies from
`<registry>/pacto-agent-access`: in each namespace the grant names, it binds
the grant's identities to the chart's read-only ClusterRole
`<release>-agent-read`, and it removes the bindings a newer grant drops.
Admission refuses a labelled binding written by anyone else
(`WrittenOutsideBlock`).

`pacto block get <ref> --detail schema --path <field>` explains a field from
the kind's schema: type, enum, bounds, default, description, deprecation, the
field a parameter binds to and its reference page.
`pacto block plan --explain <field>` answers the same for the block a start
pins, without planning. `--detail consumers` pages who uses any revision of a
block, each with its source revision, and `--detail history` pages published
versions with digests. Agents read both with `pacto_block_get`.

## Data sources are source blocks

A data source is a `source` block: one instance of one type (`kubernetes`,
`flux`, `argocd`, `crossplane`, `registry`, `ci`, `terraform-state`,
`cloud-inventory`, `grafana`, `pacto-installation`, `backstage` or `cost`),
each with its own closed schema. A cluster is named by its member, never by an
endpoint. A static token is a `secretKeyRef`, never a value.

```sh
pacto block plan source/argo-prod --registry ghcr.io/acme \
  --values-json '{"type":"argocd","url":"https://argo.acme.io","project":"payments","cluster":"eu-prod","namespace":"payments"}'
```

A source URL must name a host the chart value `sources.allowedHosts` lists;
otherwise, or with the settings unread, it is `HostNotAllowed`. Two Flux or Argo CD sources may not claim the same cluster
and namespace (`*` claims them all): the second is refused with
`ApplierOverlap`, which names both. A published source is signed and pinned by
digest under `<registry>/pacto-sources`. Deleting the registry the
installation publishes to, the only CI identity a Stage trusts, a source a
progressive gate reads or the applier Pacto delivers through is refused with
`BlockInUse`, as is a delete Pacto cannot yet judge. Deleting a
`pacto-installation` source or the last Flux or Argo CD source needs a
person.

`pacto block list --kind source --registry ghcr.io/acme` lists the instances,
each at its newest version, a page at a time. A cost source's spend is read with
[`pacto fleet cost`](fleet-tools.md#actual-spend).

## Canonical interfaces and adapters

An `interface` block is a canonical interface, such as `postgresql`: a
closed core of inputs, outputs, conditions and guarantees every
implementation honours. An `adapter` block implements one interface. Its
`service.implements` names the interface by digest and an adapter key, such
as `awsRds`, and its `producers.yaml` names the composite kind it writes and
where each core field lands. Consumers keep referencing an offering.

`pacto block test` runs the conformance kit on an adapter against its
interface. The kit refuses an unmapped core input (`AdapterCoreUnmapped`), a
target that is no typed spec field of the target XRD
(`AdapterFieldTargetInvalid`), a missing output (`AdapterOutputMissing`), an
unprefixed extra key (`AdapterOutputUndeclared`) and a weaker guarantee
(`ProviderCannotSatisfy`). It notes the classes an adapter leaves out
(`ADAPTER_PARTIAL_COVERAGE`). An interface of the same slug from a signer the
trust policy rejects is another interface (`AdapterInterfaceMismatch`).

## Parameters bind to real fields

A block's parameters are the values a consumer may set. Each one must set a
real field:

- An offering's class selects the Composition the claim uses.
- Any other parameter binds through the Composition patch that reads it, else
  to the composite field of the producer the offering's `producers.yaml`
  names, pinned to a digest.

A producer in `producers.yaml` may name the environments it makes the
offering in, so one claim shape has a producer per environment:

```yaml
producers:
  - {name: cloudnative-pg, ref: <ref>@sha256:<digest>, environments: [dev, staging]}
  - {name: rds, ref: <ref>@sha256:<digest>, environments: [production]}
```

An environment two producers name does not read. When every producer names
its environments, an environment the platform map makes the offering
available in and no producer names is `OfferingWithoutProducer` at
`producers.<env>`; with no platform map read the plan notes
`AVAILABILITY_UNCHECKED` and needs a person. A producer that names no
environment makes the offering everywhere.

Pacto checks each parameter against its bound field:

| Finding | Code |
|---|---|
| The parameter sets no field | `ParameterNotDeclared` |
| Its type, enum or bounds are wider than the field's | `ParameterOutOfRange` |
| A default lies outside its own parameter's schema | `DefaultOutOfRange` |
| It exposes a field that grants access, such as a service account, a role, a security context, a load balancer, labels or annotations, or a free object that holds one, other than as a fixed value or a tunable enum | `TierNotTunable` |
| It exposes such a field at all | `ParameterPrivileged`: a person publishes |

When the schema a parameter binds to cannot be read, every parameter is
unknown and the block is refused with `RegistryUnreadable` or
`ClusterUnreachable`. An offering whose bundle names no producer is refused
with `OfferingWithoutProducer`; [Producers](producers.md) describes the file.

## Deleting a block in use

A change that deletes or retires a block always needs a person
(`DestructiveNeedsPerson`). Before that, Pacto reads who uses the block and
refuses the change with the kind's in-use code, such as `VersionInUse` for a
service version or `OfferingInUse` for an offering. The refusal names up to
ten places and only counts those you may not see. When
the uses cannot be read, or a kind cannot tell yet, the change is refused
too: an unknown answer never counts as "not in use".

`pacto block publish` checks the uses again, so a consumer that appears after
the plan still blocks the delete. Publish also compares the block's registry
head with the head the plan read; if another publish moved it, publish
refuses with `PlanStale`: plan again and review.

`pacto block plan cluster-member/<name> --action delete` refuses with
`EnvironmentInUse` while an environment is placed on the member, and names
each one: the environments the member runs and each placement published
under `--registry` whose target is the member. Without a registry to read
the placements from, the plan refuses too. A person then removes the member
with `pacto cluster remove <uid>`.

## What Pacto labels

Every object Pacto writes for a block carries the same labels, so any object
leads back to its block, service and environment:

| Key | Value |
|---|---|
| `app.kubernetes.io/managed-by` | `pacto` |
| `pacto.trianalab.io/block` | the block's name |
| `pacto.trianalab.io/block-version` | the block's version |
| `pacto.trianalab.io/service` | the consuming service |
| `pacto.trianalab.io/environment` | the environment |
| `pacto.trianalab.io/source` (annotation) | the block as `<repository>@<digest>` |

`pacto block test` renders the block and refuses an object that lacks one of
these labels with `ObjectNotLabeled`.

`pacto block test <ref> --sandbox --stage <namespace>/<name>` starts a sandbox
instance of a published offering on that Stage. It is a provision operation
proposed with your identity, so provision gates and approval rules apply. A sandbox never runs in production (`SandboxInProduction`). Its
resource carries `pacto.trianalab.io/expires`, and the Crossplane adapter
deletes it once that time has passed.

Objects Pacto adopts or wraps are labelled only when their ownership moves to
Pacto. Objects Pacto only observes are never labelled.
`pacto block list --touched --relation <relation>` lists what Pacto touches
by relation: `managed`, `adopted`, `wrapped` or `observed`. With no inventory
source configured, the list is partial.

### The managed-by migration

Releases before this one wrote `app.kubernetes.io/managed-by: pacto-operator`.
The operator now writes `pacto`, reads both values until core 6 and relabels
the objects it owns on its next reconcile, with one `PactoRelabeled` Event and
one log line per batch. `pacto block list --touched --relation managed` marks
an object still carrying the old value as `legacy`. After the relabel,
downgrading is unsupported: earlier operators do not recognize objects
labelled `pacto`.
