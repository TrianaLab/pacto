# Create infrastructure

Write the database your service needs into its contract: Pacto checks the
request before anything is provisioned and shows what was provisioned.

This page follows the [demo's](examples/dashboard-demo.md) PostgreSQL
offering from both sides: the platform team that offers it and the developer
who asks for one. Infrastructure comes only through offerings, and every
change is planned and checked before it applies.

Select a box for each step, from publishing an offering to retiring a resource:

```mermaid
flowchart LR
    %% caption: The consumer contract is the request; an adapter provisions and reports back.
    accTitle: Provisioning through contracts
    accDescr: The platform team publishes an offering. A service consumes it in its contract, which is the request. An adapter provisions the resource and reports its status. The service uses the resource, which can be updated or retired.
    publish[("Publish an offering")]:::registry --> consume("Consume it"):::service
    consume --> request{{"Request"}}:::gate
    request --> adapter("Adapter"):::external
    adapter --> status("Status"):::service
    status --> resources("What a service uses"):::service
    status --> use("Use the resource"):::service
    use --> retire[["Update or retire"]]:::stage
```

- An offering is a contract with a provisioning schema that says what consumers may ask for.
- A consumer contract references the offering and writes its values; `pacto validate` checks them against the schema.
- An adapter you choose provisions the resource and reports its status as signed evidence.
- Unknown means Pacto cannot say, and is never read as success.
- A new provider version lists every consumer whose values it would reject.

<div class="pd-details" markdown>
<section data-for="publish" data-kicker="Platform team" markdown>

## Publish an infrastructure contract

A platform team publishes a contract for each infrastructure it offers,
such as a PostgreSQL database.

An infrastructure contract describes what consumers may ask for:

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
  controls, their types, ranges and defaults. In the demo a consumer chooses
  `size` and `storageGi` and may turn on `highAvailability` and `backups`.
- `policies[]` holds the platform rules every consumer contract must meet.
- `service.lifecycle` announces a deprecation, a sunset date and a successor.
  Consumers are warned with `DEPENDENCY_SERVICE_DEPRECATED` and
  `DEPENDENCY_SERVICE_SUNSET`.
- `service.offering` and `service.summary` list the contract on the dashboard's
  Offerings page, in `pacto fleet search --offering postgresql` and in
  `pacto_fleet_search`.

Publish each version with `pacto push` or `pacto publish`; consumers pin each
published version.

</section>
<section data-for="consume" data-kicker="Developer" markdown>

## Consume it

Find the offering on the Offerings page or with
`pacto fleet versions postgresql --range '^16.0.0'` (`pacto_fleet_versions`).
The service's contract references it twice: a dependency carries the version
range and puts the service in impact answers, and a configuration reference
carries the request. Inline `values` are the defaults; each environment file
merges its own values on top.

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
environments:
  - name: production
    file: environments/production.yaml
```

```yaml
# environments/production.yaml
database:
  highAvailability: true
  backups:
    retentionDays: 14
```

`pacto validate` checks the inline and merged values against the offering's
schema, and fails with `CONFIG_REF_UNRESOLVED` when it cannot fetch the
offering. `pacto lock` pins the reference to a digest in `pacto.lock`.

</section>
<section data-for="request" data-kicker="Check" markdown>

## Request provisioning

The published consumer revision is the request: it names the offering
version, the configuration and the values for each environment. `pacto_edit`
with `add_configuration_refs` returns who the edit affects (`impact`), the
remaining steps with their tool and command (`chain`) and who acts on the
published revision (`executor`) before anything runs.

</section>
<section data-for="adapter" data-kicker="Provision" markdown>

## Write an adapter

An adapter is any program that turns a published consumer contract into a
resource: a CI job, a controller or a script. It maps the offering slug to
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
with its producer and report time. Unknown means Pacto cannot say, and is
neither failure nor success. The status is Unknown when:

- no provider has reported for that use;
- the newest report is older than 24 hours or about an older revision;
- two producers with current reports disagree (`PROVISIONING_CONFLICT`).

When nobody has reported, the status may suggest accepting the
[inferred offerings](contract-reference/index.md#accept-an-inferred-offering) of a
cluster that runs Crossplane, or writing an adapter.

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
and `PROVISIONING_EXPIRING` that the resource expires within 14 days.

</section>
<section data-for="use" data-kicker="Developer" markdown>

## Use the resource

Each status shows the provider's external reference, such as
`databases/orders-production`. The adapter delivers connection details as a
ConfigMap or Secret, and on Kubernetes the consumer's Pacto binds it with
`spec.target.configBindings`; the operator checks that the object exists and
never reads Secret values.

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

With `profile: idp`, Pacto's own Crossplane adapter takes the adapter box,
and every change it applies is a planned and gated `provision` operation:

```mermaid
flowchart LR
    %% caption: Every create, update and delete is planned, gated and recorded before it applies.
    accTitle: The first-party adapter
    accDescr: A running revision asks for a change, Pacto plans a provision operation, its gates check it, a person approves destructive or production changes, and the adapter applies the signed intent and reports back. A workload that ran before Pacto can be adopted observe-only, and a backup restore passes the same gates.
    fpplan("Provision plan"):::core --> fpgates{{"Gates"}}:::gate
    fpgates --> fpapply("Crossplane adapter"):::external
    fpapply --> fpcheck("Conformance"):::service
    fpwrap("Wrapped workload"):::service --> fpapply
    restore("Restore a backup"):::service --> fpgates
```

- Publishing never deletes anything: a delete is planned only when the running revision stops using the offering.
- A destructive change or a production environment always waits for a person.
- The adapter writes only objects it created and never one Argo CD, Flux or Helm owns.
- A workload that ran before Pacto can be adopted with no change to what runs.
- A backup is restored through the same plan, gates and approval.

<div class="pd-details" markdown>
<section data-for="fpplan" data-kicker="Plan" markdown>

## Read the plan

The adapter runs when the chart sets `profile: idp`, leaves
`crossplane.adapter.enabled` on and the cluster serves Crossplane, with the
[Evidence Server](integrations/kubernetes/delivery-setup.md#under-profile-idp)
and the delivery recorder running. The `Provisioner` row of
`pacto fleet providers` says whether it runs and why. The promoter raises one
`<stage>-provision-<10 hex>` operation whenever the revision running in an
environment asks for a change. Plan it yourself:

```bash
pacto delivery plan --type provision --stage invoices-staging -n team-billing
```

```text
type:      provision  invoices sha256:7c1e... (0.3.0) in staging
provision: delete  PostgreSQLInstance team-billing/invoices-database-staging-1f2e3d4c  offering postgresql class small  stateful (deletionPolicy Orphan)
gates:     pacto.provisionTarget Pass; pacto.offering Pass; pacto.parameters Pass; pacto.impact Pass; pacto.destructive Unknown (DestructiveNeedsPerson)
predicted: Held
```

</section>
<section data-for="fpgates" data-kicker="Gates" markdown>

## Provision gates

| Gate | Passes when | Code when it fails |
|---|---|---|
| `pacto.provisionTarget` | The revision to provision is the one running in the environment; a sandbox instance runs outside production and expires within 24 hours | `ProvisionNotRunning`, `SandboxInProduction` |
| `pacto.offering` | The reference pins a digest and the offering is accepted and in the dependency's range | `OfferingNotAccepted`, `ProviderCannotSatisfy` |
| `pacto.parameters` | Every value is inside the offering's parameters | `ParameterOutOfRange` |
| `pacto.impact` | No other consumer's current report names the resource | none: it asks the other consumer's owners |
| `pacto.destructive` | No change deletes, replaces or shrinks a stateful resource | `DestructiveNeedsPerson` (Unknown) |

A refused provision is kept as a signed record, listed by
`pacto delivery refusals` with its code and a `Next:` command. In a namespace
Pacto manages, a claim written by hand is refused with
[`NamespaceNotOwned`](refusal-reference.md#provision).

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
`PROVISIONING_EXPIRING` within 14 days, and the message of a `False` `Ready`
condition says why the resource is not ready.

</section>
<section data-for="fpwrap" data-kicker="Adopt" markdown>

## Adopt a wrapped workload

A Helm release or a group of plain objects that ran before Pacto can become an
offering that renders what runs today, with
`managementPolicies: ["Observe"]`, so adopting it changes nothing. A
difference raises `WrapWouldChangeWorkload`; once the render matches three
reads in a row, the report says `ready-to-manage`. Switching to managed is a
planned `provision` update with `wrap: manage` that passes the same gates, and
the workload outlives its offering (`deletionPolicy: Orphan`).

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
and refuses any other with
[`RestoreNotAllowed`](refusal-reference.md#provision). A restore that
replaces objects, or whose target Pacto cannot read, waits for a person. Once
approved, the adapter writes `spec.restore` on the claim and the offering's
Composition runs it. To undo a restore, restore an earlier backup.

</section>
</div>

## Try it

List the versions of the demo's PostgreSQL offering that satisfy a range:

```bash
pacto fleet versions postgresql --range '^16.0.0'
```

## Next

When something looks wrong, [investigate a problem](investigate-a-problem.md).
