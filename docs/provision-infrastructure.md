# Provision infrastructure through contracts

Write the database your service needs into its contract: Pacto checks the
request and shows what was provisioned.

This guide follows the [demo's](examples/dashboard-demo.md) PostgreSQL
offering from both sides: the platform team that offers it and the developer
who asks for one. Every request is checked before anything is provisioned.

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

A developer who needs one references that contract from the service's own
contract and writes the values the provider lets them control.

Developers find the offering on the Offerings page or with
`pacto fleet versions postgresql --range '^16.0.0'` and `pacto_fleet_versions`.
Each version shows its lifecycle and whether it satisfies the range. The list
comes from the fleet, and the registry may publish others.

A consumer uses both forms:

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

The dependency carries the version range and puts the consumer in impact
answers. The configuration reference carries the request. `configuration`
selects one of the provider's configurations and may be omitted when the
provider declares exactly one. Inline `values` are the defaults, and each
environment file merges its own values on top:

```yaml
# environments/production.yaml
database:
  highAvailability: true
  backups:
    retentionDays: 14
```

`pacto validate` fetches the referenced contract and checks the inline values
and every environment's merged values against the selected schema. When the
reference cannot be fetched, validation fails with `CONFIG_REF_UNRESOLVED`, so
values are never accepted unchecked. `pacto lock` pins the reference to a
digest in `pacto.lock`, which the fleet needs to resolve the reference.

</section>
<section data-for="request" data-kicker="Check" markdown>

## Request provisioning

Publish the consumer contract. That published revision is the request: it
names the provider version, the selected configuration and the values for each
environment. An adapter reads it and provisions the resource. Every provider is
optional: [inferred offerings](inferred-offerings.md) and the
[first-party adapter](first-party-adapter.md) come with the operator.

The request takes three steps: edit the contract, publish it and promote it.
`pacto_edit` with `add_configuration_refs` returns them before anything else
runs:

- `impact`: who the edit affects, read from the session's fleet snapshot, with
  `completeness` and `asOf`. Without a snapshot it is absent, and the first
  step says who the edit affects is not known.
- `chain`: each remaining step with its tool and its CLI command (`pacto impact`,
  `pacto publish --plan`, `pacto publish`, `pacto delivery plan`). A step this
  session does not serve leaves `tool` empty.
- `executor`: who acts on the published revision, here the provider's adapter.

</section>
<section data-for="adapter" data-kicker="Provision" markdown>

## Write an adapter

An adapter is any program that turns a published consumer contract into a
resource: a CI job, a controller or a script. It:

1. Maps the offering slug, `postgresql`, to your implementation. The mapping
   lives in the adapter; the contract carries no provider hints.
2. Reads the consumer's values for each environment from
   `pacto explain <consumer> --output-format json`. Each entry of
   `configurations` carries `environmentValues`: the inline `values` with that
   environment's file merged on top. Objects merge key by key, and a `null`
   removes its key.
3. Provisions the resource with your platform's tools.
4. Reports the result:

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
`Deleting`. Use `--dependency` instead of `--configuration` when the resource
answers a dependency. The subject defaults to the full repository path, the
environment (or `default`), the kind and the name, such as
`ghcr.io/acme/orders/production/configuration/database`. Keep one subject per
resource.

Give the adapter its own key. A key may report `ResourceProvisioned` only when
its trust entry lists it, so a team's runtime key cannot mark its own
database Ready. `allowedProviderRepos` scopes the key to the provider
repositories the adapter serves, so it cannot mark another team's resource
Ready:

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

The Evidence Server stores each report on the consumer revision it is about,
so that revision must be one of its `--subject` values or sit under a
`--subject-prefix`. With
`evidence.registry.subjectPrefixes: ["oci://<registry>/<org>/"]` every revision
published under it can receive reports with no restart. Keep its targets
endpoint behind the same network and auth boundary as the dashboard. See
[Evidence](evidence.md) for the trust store and the Evidence Server.

On Kubernetes, put that trust config in the operator's trust Secret next to
the public keys and set `evidence.trust.configKey` to its key; see
[Provisioning reports](integrations/kubernetes/evidence-server.md#provisioning-reports).
Without it, the operator's Evidence Server accepts runtime evidence only.

[Plugins](plugins.md) are another seam: `pacto generate` hands a contract to
a program that writes files, such as the manifests your provisioning tool
applies.

### Use the first-party adapter

Under profile `idp`, Pacto's Crossplane adapter applies each change through a
gated `provision` Operation and adopts
[wrapped workloads](first-party-adapter.md#adopt-a-wrapped-workload)
observe-only; see [Provision with the first-party adapter](first-party-adapter.md).

In a namespace Pacto manages, Pacto refuses a claim written by hand with
[`NamespaceNotOwned`](refusal-reference.md#provision); request the offering
as a dependency instead
([Namespace guard](integrations/kubernetes/profiles.md#namespace-guard)).

</section>
<section data-for="status" data-kicker="Report" markdown>

## Follow provisioning status

The dashboard's Offerings page, `pacto fleet entity offering postgresql` and
`pacto_fleet_entity` show each consumer's provisioning status per environment,
with its producer, source and report time. Every environment the consumer
declares has a status, and a consumer that points two entries at one provider
gets a status for each. Unknown means Pacto cannot say;
it is neither failure nor success. The status is Unknown when:

- no provider has reported for that use;
- the newest report is older than the freshness window, 24 hours by default;
- the provider reported an outcome other than Observed;
- the newest report is for an older revision of the consumer;
- two producers with current reports disagree, which also adds a
  `PROVISIONING_CONFLICT` limitation.

When no provider has reported, the status may carry one suggestion:

- `Crossplane detected in <cluster>: accept its inferred offerings`, when a
  cluster in your view runs Crossplane (see
  [Accept an inferred offering](inferred-offerings.md#accept-an-inferred-offering));
- `no provisioner found: see Write an adapter`, when every cluster in your
  view runs no Crossplane and no adapter has reported;
- nothing when Pacto cannot tell.

The CLI, `pacto_fleet_entity` (as `suggestion`) and the dashboard show it
beside the status.

Reports from a target-state file show as unsigned. A viewer restricted to some
namespaces sees a provider with no Kubernetes target, its owner and versions,
and none of its targets. Consumers the viewer may not read appear only as a
count, with their provisioning status hidden, and a conflict reflects only the
reports the viewer can see.

</section>
<section data-for="resources" data-kicker="View" markdown>

## Resources a service consumes

The service page's **Resources** section, `pacto fleet entity service <key>`
and `pacto_fleet_entity` list every resource a service consumes, one row per
provider and kind of use. A use of a provider that declares no offering
appears once a provider reports on it. Each row carries:

| Field | Shows | Provenance |
|---|---|---|
| `provider`, `offering` | The linked provider and its offering, or none | declared |
| `providerOwner`, `providerAvailability` | Who owns the provider and whether it answers where it runs, apart from this resource's phase | declared, observed |
| `requested` | The configuration entry, provider revision and values the service asks for, on the configuration-reference row only | declared |
| `provisioning` | The phase per environment, with the adapter, signed or unsigned and the report time | observed |
| `consumption` | Usage and cost per environment: `reported` with the provider's `figures`, `unknown` with a reason, or `not-reported` | observed |

The CLI prints the same facts in its Resources block. A provider adapter
reports usage and cost with [usage reports](provider-reports.md#usage-reports).
Only one signed, fresh report about the newest revision that uses the
resource (`revision`) reads `reported`. Any other reads `unknown`: an
untrusted report's figures sit under `reported`, disagreeing producers under
`conflict`. For live utilization, ask
[Mira](investigate-a-problem.md) once configured.

A resource's phase is its lifecycle, never the service's health: a Failed
resource leaves the service's compliance unchanged. It raises an item in the
`provisioning` attention category instead: `PROVISIONING_FAILED` when a
provider reports Failed and `PROVISIONING_STALE` when the last report about
the current revision is older than the freshness window. A resource that no
provider ever reported on stays Unknown and raises nothing.

A restricted viewer never sees a provider it may not read. The service's
`hiddenProviders` says at least that many resources come from such providers,
and an environment they may provision in reads Unknown.

</section>
<section data-for="use" data-kicker="Developer" markdown>

## Use the resource

Each status also shows the provider's external reference for that environment,
such as `databases/orders-production`, and links the resource to the consuming
service. The adapter delivers the connection details as a ConfigMap or Secret.
On Kubernetes, the consumer's Pacto CR binds that object to the configuration
with `spec.target.configBindings`:

```yaml
spec:
  target:
    configBindings:
      - configuration: database
        kind: Secret
        name: orders-database
```

The operator then checks that the object exists. It never reads Secret values.
See [Configuration and policy](contract-reference/configuration-and-policy.md#what-the-kubernetes-collector-validates).

</section>
<section data-for="retire" data-kicker="Lifecycle" markdown>

## Update or retire

- To change a request, edit its values and publish the consumer contract
  again; `pacto_edit` sets environment values with `set_environment_values`.
- To retire it, remove the configuration reference with
  `remove_configuration_refs` and publish.

Both edits return the same `impact`, `chain` and `executor`, also with
`dry_run`. pacto_edit refuses a request the provider's schema rejects, and
pacto validate and push fail on it. Where the first-party adapter runs, a
resize or delete follows the new revision through a `provision` Operation,
and a stateful delete or shrink waits for a person; elsewhere it runs in the
provider's tools.

When the platform team ships a new provider version, `pacto impact` and
`pacto_impact` list every consumer by dependency and by configuration
reference. Impact checks a reference consumer's values against the new schema,
also when it declares a dependency, so a breaking change never clears on its
behalf and values the new schema rejects block it where the consumer runs. Pacto shows the declared
lifecycle and the provider's latest report.

</section>
</div>

## Try it

List the versions of the demo's PostgreSQL offering that satisfy a range:

```bash
pacto fleet versions postgresql --range '^16.0.0'
```

## Next

Provision with the adapter that comes with Pacto: [the first-party adapter](first-party-adapter.md).
