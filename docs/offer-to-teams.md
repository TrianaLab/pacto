# Offer a building block to teams

Offer teams a database, a bucket, a route or a whole service they request in
their contract, made the way your platform makes it.

Building is choosing how deep to go. A team that only uses what you offer
stays at level 1, a [service](developers.md#service). This page goes down from
level 2, the offering, to level 5, the producer and its scope, in the order
the dashboard's **Build** > **The catalog** opens them. Stop at the highest
level that does the job; often that is a copy of the starter catalog with
your own offerings. [The levels of building](how-pacto-works.md#levels)
explains the whole model once.

Select a level for what you change there:

```mermaid
flowchart TB
    %% caption: Each level opens the one below it. Stop at the highest level that does the job.
    accTitle: The pieces of an offering
    accDescr: A golden path bundles a service with the offerings it uses. An offering answers one interface and binds an adapter per environment. An adapter turns a request into resources through a producer, which acts only inside its scope.
    golden("Golden path"):::service --> offering("2 Offering"):::core
    offering --> iface("3 Interface"):::registry
    offering --> adapter("4 Adapter"):::external
    adapter --> producer("5 Producer and scope"):::cluster
```

- An offering is what teams request: it answers one interface and binds an adapter per environment.
- The interface holds the fields a team fills, the same on every platform.
- The adapter and its producer decide how and where your platform makes the resources.
- A golden path bundles a ready service with the offerings it uses.
- Every level is a signed building block: a plan writes nothing until a person publishes it.

<div class="pd-details" markdown>
<section data-for="offering" data-kicker="Level 2" markdown>

## Level 2: offering { #offering }

An offering is what teams can request. You change which interface it
answers, which adapter each environment binds, its defaults, where it is
available and its lifecycle. The starter `postgresql` offering answers the
`postgresql` interface and binds the CloudNativePG adapter in every
environment, unless an environment binds Amazon RDS:

```yaml
# producers.yaml: the starter postgresql offering, with production on Amazon RDS
adapter: oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql/cloudnativepg:1.2.0
adapters:
  production:
    ref: oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql/aws-rds:1.2.0
    values: {region: eu-west-1, subnetGroup: <db-subnet-group>, securityGroups: [<sg-id>]}
```

An offering has four starts, each planned the same way:

- **The starter catalog.** Each Pacto release publishes a signed
  [starter catalog](contract-reference/index.md#starter-catalog). Pacto
  checks its signature and never overwrites a tagged repository. The
  operator imports it on install with `pacto block starter`, which you can
  also run: `pacto block starter --registry ghcr.io/acme/pacto --sign-key <installation key>`.
- **What Pacto found.** The operator publishes each Crossplane XRD it reads
  as an [inferred offering](contract-reference/index.md#inferred-offerings),
  offered to nobody until a person accepts it with `--start inferred:<ref>`.
- **A running workload.** See [Adopt a wrapped workload](#adopt-a-wrapped-workload).
- **Your own files.** `--start scratch` next to your XRD and Compositions.

In the dashboard
:   **Build** > **The catalog** > **Offer to teams**, in four steps: **What**,
    **Choices**, **Where and who** and **Review and publish**

In the CLI
:   `pacto block plan offering/<name>`, then `pacto block publish`

For agents
:   `pacto_block_plan` with kind `offering`; `pacto_block_publish` writes a draft a person signs

An offering can also be made of another one: every route that names the
same `gateway` service attaches to that one shared Gateway
([Share a gateway](contract-reference/index.md#share-a-gateway)). An
offering can name other configurations it needs and serve other services,
as the starter LGTM stack does: see [Compose blocks](compose-blocks.md).
**Combine blocks into one offering** on **Build** turns blocks a service
already uses into one offering. Its
availability, deprecation and successor are in
[Offering availability and lifecycle](contract-reference/index.md#offering-availability).

### Adopt a wrapped workload { #adopt-a-wrapped-workload }

A Helm release or a group of plain objects that ran before Pacto becomes an
offering that renders what runs today, with today's values as defaults.
`pacto block plan offering/cache --start wrap:cache.yaml` drafts the
contract, schema, XRD and Composition. The resources start observed only, so
adopting changes nothing; once the render matches three reads in a row,
switching to managed is a planned `provision` update. A Helm release
reports no values, so a person confirms the switch (`WrapValuesUnobservable`).

</section>
<section data-for="iface" data-kicker="Level 3" markdown>

## Level 3: interface { #interface }

An interface holds the fields a team fills and their versions, the same on
every platform. Consumers set its core and read the same connection keys
whichever adapter serves them. The starter `postgresql` interface gives the
keys `uri`, `host`, `port`, `dbname`, `user` and `password`, and its guarantees
bind every adapter. Add a field with a new revision:

```bash
pacto block plan interface/postgresql --registry <registry> \
  --set 'core.properties.maxConnections={"type":"integer","minimum":1}'
```

In the dashboard
:   **Build** > **The catalog** > **Add to the catalog from a reference**

For agents
:   `pacto_block_plan` with kind `interface`

The plan grades the edit against the revision it edits and raises the
version the grade needs. [Interfaces and adapters](contract-reference/index.md#interfaces-and-adapters)
lists every field.

</section>
<section data-for="adapter" data-kicker="Level 4" markdown>

## Level 4: adapter { #adapter }

An adapter is how your platform turns a request into resources, and it names
the producer it needs. It can be a Crossplane Composition per class, as in the
starter catalog, a wrapped Helm release or plain objects, or any program you
run, such as a CI job that applies Terraform, which reports what it made. The
starter CloudNativePG adapter maps each class to a Composition:

```yaml
# producers.yaml of the starter cloudnativepg adapter
producer: oci://ghcr.io/trianalab/pacto/catalog/crossplane/postgresql-cloudnativepg:1.1.0
target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}
classes:
  small: postgresql-cloudnativepg-small
outputs:
  keys: [uri, host, port, dbname, user, password]
  secret: "{name}-app"
```

`pacto block test <adapter ref> --live --binding <offering>@<environment> --attach`
provisions each class with your own kube credentials and attaches a signed
conformance proof. The offering gate refuses an adapter with no current proof
(`AdapterNotConformant`). To map an XRD you already run, see
[Map your XRD to an interface](any-platform.md#map-your-xrd-to-an-interface).

### Write an adapter { #write-an-adapter }

An adapter of your own reads each environment's values from
`pacto explain <consumer> --output-format json`, provisions the resource and
reports the result with its own key:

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

Give the adapter its own key: a key may report `ResourceProvisioned` only
when its trust entry lists it, and `allowedProviderRepos` keeps it to the
offerings it serves:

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

See [Provisioning reports](integrations/kubernetes/delivery-setup.md#provisioning-reports).

</section>
<section data-for="producer" data-kicker="Level 5" markdown>

## Level 5: producer and scope { #producer-and-scope }

A producer is the package or provider that creates the real resources, such
as a Crossplane provider. Its scope is where it may act: the clusters it is
installed on and the cloud principal it acts as on each one. A producer
never holds a cloud credential:

```yaml
kind: Producer
name: provider-aws
version: 1.14.0
spec:
  type: provider            # provider, function, configuration, chart or hosted
  package: xpkg.upbound.io/upbound/provider-aws@sha256:4b2a...
  install:
    - member: eu-prod
  identity:
    - member: eu-prod
      cloud: aws
      source: IRSA
      principal: arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod
```

Each environment target maps to one ProviderConfig. Under profile platform
a ProviderConfig that holds static keys is refused
(`StaticCredentialsRefused`), and a value outside an offering's targets is
`TargetNotAllowed`.

In the dashboard
:   **Build** > **The catalog** > **Add to the catalog from a reference** > **A producer**

In the CLI
:   `pacto block plan producer/provider-aws --registry ghcr.io/acme`

[Producers](contract-reference/index.md#producers) lists every field.

</section>
<section data-for="golden" data-kicker="Bundle" markdown>

## Save it as a golden path { #golden-path }

A golden path is a ready service with the offerings it uses, which every new
service of its kind starts from. `service.template` marks it, each entry of
`plugins` names a [plugin](contract-reference/index.md#plugins) the path
offers to run, and its dependencies and configuration references name the
offerings every new service requires:

```yaml
pactoVersion: "2.4"
service:
  name: http-service
  version: 1.0.0
  owner:
    team: platform
  summary: An HTTP API on the platform runtime with a PostgreSQL database
  template:
    plugins:
      - name: dockerfile
        description: A Dockerfile for a Go HTTP service
dependencies:
  - name: postgresql
    ref: oci://ghcr.io/trianalab/pacto/catalog/postgresql
    required: true
    compatibility: ^1.3.0
```

The starter catalog's `http-postgres` path adds a skeleton per language.
Publish each version with `pacto publish`, signed with the key under
`publish.sign`. Teams create services from it as
[Describe a service](developers.md#create-a-service) shows.

In the dashboard
:   **Build** > **The catalog** > **Save as a golden path**

For agents
:   `pacto_block_plan` with kind `golden-path`

[Golden paths reference](contract-reference/index.md#golden-paths-reference)
and [variables and upgrades](contract-reference/index.md#golden-path-templates)
list every field.

</section>
</div>

With `profile: platform`, Pacto's own Crossplane adapter applies what teams
request, and every change it applies is a planned and gated `provision`
operation:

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
its delete orphans the composed resources
([delete the data a retire kept](integrations/kubernetes/delivery-setup.md#delete-kept-data)).
Set `crossplane.adapter.enabled=false` to remove the adapter; every resource
stays, and another adapter can take over from the same signed intents.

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

`--type backup --configuration <name>` takes one backup outside the schedule;
it admits only a configuration whose offering keeps a backup
([`BackupNotAllowed`](refusal-reference.md#provision) otherwise). A data box's
page shows its Backups: the policy, the runs and the range a restore can
return to. Agents read them with `pacto_fleet_get` and `backups`.

</section>
</div>

An environment offering, such as the starter `vcluster`, makes a whole
cluster for a preview environment; see
[Environment compositions](integrations/kubernetes/delivery-setup.md#environment-compositions).

## Try it

From a clone of the repository, list the offerings of the demo fleet with
their owners and consumers:

```bash
pacto fleet entities --kind offering --local examples/demo/bundles
```

## Next

Move what teams request through your environments: [Deliver a change](integrations/kubernetes/delivery-operations.md).
