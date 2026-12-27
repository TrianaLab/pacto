# Inferred contracts for external systems

Pacto publishes inferred contracts for the
[external systems](external-catalog-reference.md) your services call that
nobody in your organization declares, such as Stripe or a legacy host. A consumer can point a dependency
at it, and Pacto never checks a version range against it.

## What the operator publishes

Once the chart's `registry` value is set, for example `ghcr.io/acme`, the
operator publishes one inferred contract for every external system with at
least one consumer, to `<registry>/pacto-inferred/<identity>`:

```sh
oras repo ls ghcr.io/acme | grep pacto-inferred
```

```text
acme/pacto-inferred/stripe
acme/pacto-inferred/host/corp-legacy.example
```

The operator publishes every 5 minutes and needs no flag, other chart key or
Git access. Without `registry`, or with a bare host such as `zot:5000`, it
publishes nothing and logs why: readers would take
`zot:5000/pacto-inferred/stripe` for an organization named `pacto-inferred`.
The metrics
`pacto_inferred_contracts_published_total` and
`pacto_inferred_contracts_publish_errors_total` count pushes and errors.

## The bundle

Each revision holds two files. `pacto.yaml` names the service, a version and
the external system it describes in
[`service.external`](contract-reference/sections.md#service):

```yaml
pactoVersion: "2.5"
service:
  name: stripe
  version: 0.0.3
  external: stripe
```

`pacto.inferred.yaml` holds the `surface`: the hosts, ports and client majors
the fleet sees, each with the sources that saw it, the digest of the catalog
that classified it and when it was first and last seen:

```yaml
format: pacto.inferred/v1
inputs:
  pacto: 4.6.0
  discovery: "1"
  sources: []
  catalog: ["default sha256:9c1f..."]
surface:
  identity: stripe
  class: vendor-api
  asOf: "2026-11-20T09:15:00Z"
  completeness: {state: complete}
  catalog: {origin: default, digest: "sha256:9c1f...", entry: stripe}
  hosts:
    - value: api.stripe.com:443
      sources: [prod-workloads]
      catalog: "sha256:9c1f..."
      firstSeen: "2026-11-02T08:00:00Z"
      lastSeen: "2026-11-20T09:10:00Z"
  ports:
    - {value: "443", sources: [prod-workloads], catalog: "sha256:9c1f..."}
  clients:
    - {value: stripe-go/76, sources: [org-repositories]}
```

When the system's entry in an organization catalog links the vendor's
[OpenAPI document](external-catalog-reference.md#catalog-format),
`pacto.yaml` records it under `metadata`, which every contract version reads:

```yaml
metadata:
  run.pacto.external.openapi: "https://docs.stripe.com/openapi.json@sha256:7c21..."
```

Only [`pacto fleet publish-inferred --external-catalog`](#publish-without-an-operator)
writes the link; the operator keeps the link of the last revision it signed.

The bundle never names a consumer. Who calls the system stays in the fleet,
where [restricted views](operational-graph-reference.md#query-semantics) apply.
The version is a count of surface changes and never a vendor version.

## When a revision is published

A new `0.0.<n>` tag is pushed only when a host, port or client is added or
removed, when the digest of the linked OpenAPI document moves or when a
[managed resource's](#managed-resources) observed engine moves. A document
re-hosted under the same digest publishes nothing, and neither does a new
caller (a new source) or a change of sources, times, `asOf` or
`completeness`. Tags are never overwritten.

`asOf` says when the surface was computed and `completeness` whether the fleet
snapshot was complete. A partial snapshot only adds values to those of the
last revision the operator signed; removing a value, or an OpenAPI link,
needs a complete run, whose organization catalog entry links none for the
link. An operator that watches only some namespaces always publishes a
partial snapshot, with `TARGET_SNAPSHOT_SCOPED`.

At most 20 contracts are pushed per run; the rest wait for the next run.

## The signer

The operator signs every revision with the installation key it creates once
in the Secret `pacto-operator-installation-key`, and annotates
the manifest with `run.pacto.contract.provenance: inferred` for registry UIs,
`oras` and other readers. Pacto itself reads the location and the signature,
never the annotation.

An operator signature never makes a publisher. Readers name the operator's
signer from the `snapshotKey` the `pacto-operator-detected` ConfigMap
advertises (`--detected` on the CLI, a file or the ConfigMap), even with
delivery off or no cluster. A revision only the operator signed shows its
signature as `unverified` with source `operator`, even when its `publish.sign`
names the operator. A declared revision that an accepted
publisher also signed keeps that publisher's verdict. A revision under
`pacto-inferred` reads as inferred from its location alone, signed or not.

The registry's ACL governs pull access to `pacto-inferred`; restricted views
cover only Pacto's own answers. A restricted view never shows the surface (`surfaceHidden: true`).

## A range against an inferred contract

A dependency whose ref names `<registry>/pacto-inferred/<identity>` joins that
external system. Its `compatibility` range reads
`rangeStatus: unknown` with `rangeReason: INFERRED_PROVIDER`, even when the
version would satisfy it:

```sh
pacto fleet get external:stripe --output-format json \
  | jq '.external.provider.rangeStatus,.external.provider.rangeReason'
```

```text
"unknown"
"INFERRED_PROVIDER"
```

Every gate reads it as unverified. [Impact](impact.md) gives each consumer the
verdict `unknown` and the gate `unverified`, and delivery's move-first checks
and the Stage environment gate never pass it. A range against a revision only
the operator signed, wherever it is published, reads the same way.

## Claim an external system

Each external system with such a range raises `INFERRED_PROVIDER` in the
knowledge category: "2 services check a range against stripe's inferred
contract". Each one with consumers and no owner raises
[`UNOWNED_EXTERNAL`](operational-graph-tallies.md#attention-categories),
routed to the installation's default approvers for routing only. Both name
the fix:

```text
$ pacto block publish service --start external:stripe --owner team-platform --registry ghcr.io/acme
claimed external:stripe -> oci://ghcr.io/acme/stripe:0.1.0
  signed by alice@acme.com (person), inferredFrom: stripe, no Git write
```

The `external:` start is the [`workload:` start](publishing.md#declare-a-running-service)
for a system with no workload; `pacto block plan` prints the plan. It
publishes `service.external` and `service.owner.team`, signed by your Sigstore
login, with a [record](contract-reference/inferred-record.md#declaration) that
names `inferredFrom: external:stripe`, to `<registry>/<name>` (the
`service/<name>` name, else the contract that already stands for the system,
else the identity's last segment), never under `pacto-inferred`. A claim of a
system a contract already stands for (`stripe-api` for `stripe`) continues
that contract's version series, and migrates it to the current `pactoVersion`
when it is older; the plan says so. Naming the first
owner takes a default approver of the [owner policy](owner-setting.md). An
agent's `pacto_block_publish` with start `external: {identity: stripe}`
writes a `draft-<n>` a person accepts with `--from-draft`. The External
page offers **Claim** in its Owner line.

## After a claim

The claimed contract wins: the fleet and impact name its owner and explain
says `EXTERNAL_CLAIMED`. The operator keeps publishing under
`pacto-inferred/stripe`. A range there stays `unknown` until it points at
the claimed repository. A ref-less
`external: true` dependency never resolves to the claimed contract, whose
versions say nothing about the vendor's API.

Only a declared claim counts. A service setting `service.external` with no
claim in its history, a claim whose owner the owner rule refused, two
claiming services (retract all but one) or an unreadable newest revision
links nothing and adds `INFERRED_LINK_IGNORED`. A claiming service with no
verified owner keeps `UNOWNED_EXTERNAL`.

The External page shows the inferred contract in a collapsed block after
Consumers.

## A change between revisions

When the provider has two revisions, its `change` says what moved between the
two shown first: `from` and `to` (their versions), `at`, the
surface values `added` and `removed`, `openapiFrom` and `openapiTo` when the
link's digest moved, and `engineFrom` and `engineTo` when the observed engine
moved. `checked` is `true` only when this installation's operator
signed both revisions. An unchecked change is shown as such and raises no
attention, because anyone with push access to the registry could
have written either revision. A checked change of the OpenAPI digest, from one engine to another or of the
clients raises [`EXTERNAL_CHANGED`](impact-what-if.md#an-external-system-changes-or-goes-down);
host and port moves raise nothing, since they are your own calls. A restricted
view drops `added`, `removed` and the engines and keeps the link. The External page shows
the change as one **Changed** line.

## Managed resources

A `managed-cloud` external system, such as `aws/rds`, lists under `resources`
the managed resources Pacto read for it, each inferred with its source,
cluster and read time. Pacto never changes one.

| Source | What Pacto reads | Row |
|---|---|---|
| Crossplane, ACK, Config Connector and ASO objects | The [`crossplane` kinds](external-catalog-reference.md#catalog-format) of the default catalog, listed by the [operator](integrations/kubernetes/detection.md#managed-resources) | `managed-resources` |
| Terraform or OpenTofu state | The remote states `controller.terraformStates` lists, or a local file `pacto fleet --tf-state` names | `terraform` |
| Cloud inventory | The catalog's `inventory` types, once `controller.cloudInventory` names the cloud | `cloud-inventory` |
| Connection Secret | The name of a resource's connection Secret in a workload's pod spec, which makes the workload a consumer through an inferred `connectionSecret` use | none |

Pacto keeps only a resource's type, name, account, region and engine, and
reads no Secret. Each resource is
[through an offering or outside contract](operational-graph-tallies.md#resources-through-offerings).
Its observed engine, such as `postgres 16`, goes into
`run.pacto.external.engine` metadata; a requested engine alone publishes
nothing.

## Publish without an operator

An installation with no operator, such as the
[Compose demo](examples/compose-demo.md) or a Docker host, publishes with
[`pacto fleet publish-inferred`](cli-reference.md#pacto-fleet-publish-inferred):

```sh
pacto fleet publish-inferred --registry ghcr.io/acme --key installation.key \
  --oci oci://ghcr.io/acme/checkout
```

`--key` takes a PEM private key or a `pacto evidence keygen` seed, whose
signature readers take for the operator's only when their `--detected`
advertisement names its public key. Never run it against a registry an
operator already writes. No MCP tool publishes inferred
contracts: agents never sign as the installation.

## Records a producer contributes

A producer the Evidence Server's trust config grants writes
[its own records](write-a-source.md) under
`<registry>/pacto-inferred/<producer>/services`. A dependency pinned at a record
names no service and its range reads `unknown`. The organization index
refuses any bundle under `pacto-inferred`.

## Evidence

A provisioning or usage key scoped with `allowedProviderRepos` never matches a
`pacto-inferred` repository, and the Evidence Server refuses provider evidence
about one; see [Evidence](evidence.md). Declare a contract for the external
system first.
