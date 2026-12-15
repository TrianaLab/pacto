# Create infrastructure

Write the database your service needs into its contract: Pacto checks the
request before anything is provisioned and shows what was provisioned.

This page follows the [demo's](examples/dashboard-demo.md) PostgreSQL
offering from the platform team to the developer. Every change is planned
and checked before it applies.

An offering has four starts. Select a box for each:

```mermaid
flowchart LR
    %% caption: Four starts, one plan and one signed publish.
    accTitle: Where an offering comes from
    accDescr: An offering starts from what Pacto found, from the starter catalog, from scratch or from a workload that already runs. Every start goes through the same plan, which a person reviews and publishes to the registry.
    subgraph starts["Four starts"]
        found("What Pacto found"):::core
        catalog[("Starter catalog")]:::registry
        scratch("From scratch"):::actor
        wrap("Running workload"):::service
    end
    starts --> plan{{"Plan"}}:::gate
    plan --> publish[("Publish")]:::registry
```

- Start from the Crossplane APIs Pacto found, a signed catalog, your own files or a workload that runs today.
- Every start writes nothing until a person reviews its plan.
- The same plan answers in the CLI and over MCP, so an agent can prepare it.
- A published offering is a signed bundle in your registry; Pacto needs no Git access.

<div class="pd-details" markdown>
<section data-for="found" data-kicker="Start: inferred" markdown>

## From what Pacto found

When a cluster runs Crossplane, the operator publishes each XRD it reads as an
[inferred offering](contract-reference/index.md#inferred-offerings). An
inferred offering is offered to nobody until a person accepts it:

```bash
pacto block plan offering/xbucket \
  --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0 \
  --detected k8s:pacto-system/pacto-operator-detected \
  --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-storage
```

Agents call `pacto_block_plan` with start `inferred`.

</section>
<section data-for="catalog" data-kicker="Start: catalog" markdown>

## From the starter catalog

Each Pacto release publishes a signed
[starter catalog](contract-reference/index.md#starter-catalog) of offerings,
such as `postgresql`, `http-route`, `certificate` and `oidc-auth`, and golden
paths. Copy it into your registry:

```bash
pacto block plan offering --start catalog --registry ghcr.io/acme/pacto -o json > catalog.plan.json
pacto block publish --plan catalog.plan.json
```

Pacto checks its signature first and never overwrites a tagged repository.

</section>
<section data-for="scratch" data-kicker="Start: authored" markdown>

## From scratch

Write the contract next to your own XRD and Compositions:

```yaml
pactoVersion: "2.4"
service:
  name: postgresql
  version: 16.1.0
  offering: postgresql
  summary: Primary relational database for transactional data
  owner:
    team: infra-data
  lifecycle:
    deprecated: "2026-11-01"
    sunset: "2027-06-30"
    successor: oci://ghcr.io/trianalab/pacto/postgresql:17.0.0
workload: service
configurations:
  - name: provisioning
    schema: configuration/provisioning.schema.json
    required: true
policies:
  - name: database-standards
    schema: policy/schema.json
```

- `configurations[]` holds the provisioning schema: the fields a consumer
  controls, with their types, ranges and defaults, closed as the
  [offering parameter rules](contract-reference/index.md#offering-schema) require.
- `service.lifecycle` warns consumers of a deprecation, a sunset and a
  successor.
- `service.offering` lists it on the dashboard's Offerings page.

Plan each version with `pacto block plan offering/<name>` and publish it with
`pacto block publish`. Consumers pin each published version.

</section>
<section data-for="wrap" data-kicker="Start: wrapped" markdown>

## Adopt a wrapped workload

A Helm release or a group of plain objects that ran before Pacto becomes an
offering that renders what runs today. Read it into a file and choose the
values consumers may set:

```yaml
kind: helm
name: cache
namespace: team-a
chart: redis
chartVersion: 20.1.0
repository: oci://registry-1.docker.io/bitnamicharts
values:
  replica:
    replicaCount: 2
choices:
  - path: replica.replicaCount
    tier: tunable
    minimum: 1
    maximum: 5
```

`pacto block plan offering/cache --start wrap:cache.yaml -o json` drafts the
contract, schema, XRD and Composition, with today's values as defaults.
Publish them with `pacto block publish`. The resources start with
`managementPolicies: ["Observe"]`, so adopting changes nothing. A difference
is [refused](refusal-reference.md#provision); once the render matches three reads in a
row, switching to managed is a planned `provision` update, and the workload
outlives its offering (`deletionPolicy: Orphan`). A Helm release reports no
values, so a person confirms the switch (`WrapValuesUnobservable`).

</section>
<section data-for="plan" data-kicker="Check" markdown>

## Plan and check

`pacto block plan` prints the exact declarations a start would publish and
the codes that need a person, and writes nothing. `-o yaml` prints the
declarations alone, to read the code. `pacto block check` checks a block's
document and `pacto block test` runs its conformance suite. Agents call the tools of the same names, such as `pacto_block_plan`. See [Building blocks](contract-reference/index.md#building-blocks).

</section>
<section data-for="publish" data-kicker="Publish" markdown>

## Publish

`pacto block publish` publishes the plan you reviewed, bound to its intent
digest, and [refuses](refusal-reference.md#registry-writes) a plan that moved since. Only a
person's Sigstore login signs a published version. `pacto_block_publish`
writes a draft a person accepts.

</section>
</div>

A developer then consumes the offering. Select a box for each step:

```mermaid
flowchart LR
    %% caption: The consumer contract is the request; an adapter provisions and reports back.
    accTitle: Provisioning through contracts
    accDescr: A service consumes an offering in its contract, which is the request. An adapter provisions the resource and reports its status. The service uses the resource, which can be updated or retired.
    consume("Consume it"):::service --> request{{"Request"}}:::gate
    request --> adapter("Adapter"):::external
    adapter --> status("Status"):::service
    status --> resources("What a service uses"):::service
    status --> use("Use the resource"):::service
    use --> retire[["Update or retire"]]:::stage
```

- A consumer contract references the offering and writes its values; `pacto validate` checks them against the schema.
- An adapter you choose provisions the resource and reports its status as signed evidence.
- Unknown means Pacto cannot say, and is never read as success.
- A new provider version lists every consumer whose values it would reject.

<div class="pd-details" markdown>
<section data-for="consume" data-kicker="Developer" markdown>

## Consume it

Find the offering on the Offerings page. The service's contract references it twice: a dependency carries the version
range and puts the service in impact answers, and a configuration reference
carries the request. Set the values once in `values`; an environment file may
change only the fields the offering marks `tunable`, within their bounds
([offering parameters](contract-reference/index.md#offering-parameters)).

```yaml
pactoVersion: "2.4"
dependencies:
  - name: postgresql
    ref: oci://ghcr.io/trianalab/pacto/postgresql
    required: true
    compatibility: ^16.0.0
configurations:
  - name: database
    ref: oci://ghcr.io/trianalab/pacto/postgresql:16.1.0
    configuration: provisioning
    required: true
    values:
      size: medium
      storageGi: 50
```

`pacto validate` (`pacto_check` for an agent) checks the values against the
offering's parameters, and fails with `CONFIG_REF_UNRESOLVED` when it cannot
fetch the offering. `pacto lock` pins the reference to a digest in `pacto.lock`.

</section>
<section data-for="request" data-kicker="Check" markdown>

## Request provisioning

The published consumer revision is the request: it names the offering
version, the configuration and the values for each environment. An agent
follows the MCP prompt `pacto_create_infrastructure`: it finds the offering
with `pacto_fleet_entities`, adds it with `pacto_edit`, checks the contract
with `pacto_check`, plans the provision, proposes it for a person and follows
the outcome on `pacto://changes/delivery`. The agent never approves.

</section>
<section data-for="adapter" data-kicker="Provision" markdown>

## Write an adapter

An adapter is any program that turns a published consumer contract into a
resource: a CI job, a controller or a script. An offering binds an adapter per
environment ([interfaces and adapters](contract-reference/index.md#interfaces-and-adapters)). It maps the offering slug to
your implementation, reads each environment's values from
`pacto explain <consumer> --output-format json` (`environmentValues` in each
entry of `configurations`), provisions the resource and reports the result:

```bash
pacto evidence provisioned \
  --contract oci://ghcr.io/acme/orders@sha256:<digest> \
  --configuration database --environment production \
  --provider my-platform --phase Ready \
  --external-ref databases/orders-production > report.json
pacto evidence sign report.json --key adapter.key --key-id adapter-2026 \
  --producer platform-adapter --sequence 42 > envelope.json
pacto evidence send envelope.json \
  --url https://evidence.example.com/api/evidence/v1/envelopes
```

`--phase` is one of `Requested`, `Provisioning`, `Ready`, `Failed` or
`Deleting`. Give the adapter its own key: a key may report
`ResourceProvisioned` only when its trust entry lists it, and
`allowedProviderRepos` keeps it to the offerings it serves:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: adapter-2026
    producerId: platform-adapter
    publicKeyFile: platform-adapter__adapter-2026.pub
    allowedObservationKinds: [ResourceProvisioned]
    allowedContractRepos: [ghcr.io/acme]
    allowedProviderRepos: [ghcr.io/acme/platform/postgresql]
```

On Kubernetes, put that trust config in the operator's trust Secret and set
`evidence.trust.configKey`; see
[Provisioning reports](integrations/kubernetes/delivery-setup.md#provisioning-reports).

</section>
<section data-for="status" data-kicker="Report" markdown>

## Follow provisioning status

The Offerings page, `pacto fleet entity offering postgresql` and
`pacto_fleet_entity` show each consumer's provisioning status per environment,
with its producer, source and report time. The status is Unknown when:

- no provider has reported for that use;
- the newest report is older than 24 hours or about an older revision;
- its adapter has been [silent](operational-graph-reference.md#adapter-liveness) for three hours;
- two producers with current reports disagree (`PROVISIONING_CONFLICT`).

</section>
<section data-for="resources" data-kicker="View" markdown>

## Resources a service consumes

The service page's **Resources** section, `pacto fleet entity service <key>`
and `pacto_fleet_entity` list every resource a service consumes:

| Field | Shows |
|---|---|
| `provider`, `offering` | The linked provider and its offering |
| `requested` | The configuration, provider revision and values the service asks for |
| `provisioning` | The phase per environment, with the adapter and whether it is signed |
| `consumption` | Usage and cost: `reported`, `unknown` or `not-reported` ([usage reports](operational-graph-reference.md#usage-reports)) |

A Failed resource leaves the service's compliance unchanged and raises
`PROVISIONING_FAILED` in the `provisioning` attention category;
`PROVISIONING_STALE` means the last report is older than the freshness window,
`PROVISIONING_EXPIRING` that the resource expires within 14 days and
`PROVISIONING_NOT_READY` that the provider says why it is not ready yet.

</section>
<section data-for="use" data-kicker="Developer" markdown>

## Use the resource

Each status shows the provider's external reference, such as
`databases/orders-production`. The adapter delivers connection details as a
ConfigMap or Secret. On Kubernetes, bind it to the configuration with
`set_bindings` on the consumer's service block (`pacto_edit` or
`pacto_block_plan`) and publish the new revision; its Pacto resource carries
the binding:

```json
{"set_bindings": {"configurations": [{"configuration": "database", "kind": "Secret", "name": "orders-database"}]}}
```

The operator checks that the object exists, never its values. An offering that gives no keys needs no binding: its report
decides ([connection secrets](contract-reference/index.md#connection-secrets)).

</section>
<section data-for="retire" data-kicker="Lifecycle" markdown>

## Update or retire

Change a request with `set_environment_values` and publish again; retire it
with `remove_configuration_refs`. `pacto_edit` refuses values the offering's
schema rejects. When the platform team ships a new offering version,
`pacto impact` lists every consumer whose values the new schema rejects, so
the change blocks where they run.

</section>
</div>

With `profile: platform`, Pacto's own Crossplane adapter takes the adapter box,
and every change it applies is a planned and gated `provision` operation:

```mermaid
flowchart LR
    %% caption: Every create, update and delete is planned, gated and recorded before it applies.
    accTitle: The first-party adapter
    accDescr: A running revision asks for a change, Pacto plans a provision operation, its gates check it, a person approves destructive or production changes, and the adapter applies the signed intent and reports back. A backup restore passes the same gates.
    fpplan("Provision plan"):::core --> fpgates{{"Gates"}}:::gate
    fpgates --> fpapply("Crossplane adapter"):::external
    fpapply --> fpcheck("Conformance"):::service
    restore("Restore a backup"):::service --> fpgates
```

- Publishing never deletes anything: a delete is planned only when the running revision stops using the offering.
- A destructive change or a production environment always waits for a person.
- The adapter writes only objects it created and never one Argo CD, Flux or Helm owns.
- A backup is restored through the same plan, gates and approval.

<div class="pd-details" markdown>
<section data-for="fpplan" data-kicker="Plan" markdown>

## Read the plan

The adapter runs when the chart sets `profile: platform`, leaves
`crossplane.adapter.enabled` on and the cluster serves Crossplane, with the
[Evidence Server](integrations/kubernetes/delivery-setup.md#under-profile-platform)
and the delivery recorder running. The `Provisioner` row of
`pacto fleet providers` says whether it runs and why. The promoter raises one
`<stage>-provision-<10 hex>` operation whenever the revision running in an
environment asks for a change. Plan it yourself:

```bash
pacto delivery plan --type provision --stage invoices-production -n team-billing
```

Growing the database's storage in production plans, in part:

```text
predicted: Held
  pacto.provisionTarget Pass     sha256:7c1e0a2b3c4d runs in production
  pacto.offering    Pass     every offering is pinned, accepted and in range
  pacto.parameters  Pass     every value is inside its offering's parameters
  pacto.impact      Checked  no other consumer's report names these resources
  pacto.destructive Pass     no change deletes, replaces or shrinks a stateful resource
provision: update  PostgreSQLInstance  team-billing/invoices-database-production  offering postgresql@sha256:4b2a00000000...  class small  fields storageGi  stateful (deletionPolicy Orphan)
```

</section>
<section data-for="fpgates" data-kicker="Gates" markdown>

## Provision gates

| Gate | Passes when |
|---|---|
| `pacto.provisionTarget` | The revision to provision is the one running in the environment; a sandbox instance runs outside production and expires within 24 hours |
| `pacto.offering` | The reference pins a digest and the offering is accepted and in the dependency's range |
| `pacto.parameters` | Every value is inside the offering's parameters |
| `pacto.impact` | No other consumer's current report names the resource; otherwise it asks that consumer's owners |
| `pacto.destructive` | No change deletes, replaces or shrinks a stateful resource; otherwise it reads Unknown and waits for a person |

A refused provision is kept as a signed record, listed by
`pacto delivery refusals` with its
[code and a `Next:` command](refusal-reference.md#provision). In a namespace
Pacto manages, a claim written by hand is refused.

</section>
<section data-for="fpapply" data-kicker="Apply" markdown>

## Approve and apply

An approved operation plans again, then hands the adapter a signed intent.
The adapter creates only objects that do not exist yet and updates or deletes
only objects it labelled for this use. A stateful resource keeps its data:
its delete orphans the composed resources. Set
`crossplane.adapter.enabled=false` to remove the adapter; every resource stays,
and another adapter can take over from the same signed intents.

</section>
<section data-for="fpcheck" data-kicker="Check" markdown>

## Check conformance

After a resource reads Ready, the adapter compares the values it was asked for
with what it observes and reports the paths that differ, never their values,
as `PROVISIONING_NONCONFORMANT`. A composition can also set `status.expiresAt`
(RFC 3339), such as a certificate's end of validity, which raises
`PROVISIONING_EXPIRING` within 14 days.

</section>
<section data-for="restore" data-kicker="Restore" markdown>

## Restore a backup

An offering lists what it can restore under `x-pacto-restore` (`snapshot`,
`pointInTime`, `namespace`). Plan the restore of one configuration like any
other operation; agents call `pacto_delivery_operation_plan` and
`pacto_delivery_operation_propose` with the `restore_*` fields:

```bash
pacto delivery plan -n team-a --stage invoices-staging --type restore \
  --configuration database --point-in-time 2026-11-30T10:00:00Z
```

It targets the namespace the backup came from or a new one a person names,
and [refuses](refusal-reference.md#provision) any other. A restore that
replaces objects, or whose target Pacto cannot read, waits for a person. Once
approved, the Composition runs it. To undo a restore, restore an earlier backup.

</section>
</div>

## Build an environment

An environment offering produces a whole cluster for a preview environment
(`pactoVersion: "2.6"`):

```yaml
environments:
  - name: pr-482
    lifetime: temporary
    expires: "2026-11-30T18:00:00Z"
    offering:
      ref: oci://ghcr.io/acme/environment-vcluster@sha256:<digest>
      compatibility: ^1.0.0
      values: {target: in-cluster}
```

Once the platform accepts it, plan and publish it:

```sh
pacto block plan environment-offering/pr-482 --registry ghcr.io/acme
pacto block publish environment-offering/pr-482 --registry ghcr.io/acme
```

Each environment gets its own
[namespace](integrations/kubernetes/access-and-security.md#environment-namespaces).
Once Ready, the cluster joins as a [member](multi-cluster.md#member-clusters).
See [Environment compositions](integrations/kubernetes/delivery-setup.md#environment-compositions).

## Try it

List the versions of the demo's PostgreSQL offering that satisfy a range:

```bash
pacto fleet versions postgresql --range '^16.0.0'
```

## Next

When something looks wrong, [investigate a problem](investigate-a-problem.md).
