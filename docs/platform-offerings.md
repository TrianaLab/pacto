# Platform offerings reference

This page covers how [the operational graph](operational-graph.md) groups
services by offering.
[Offering availability and lifecycle](offering-availability.md) covers
availability, deprecated providers and impact; the
[operational graph reference](operational-graph-reference.md)
covers sources and queries;
[Share building blocks between installations](share-building-blocks.md)
covers imported offerings.

## Providers

A service's platform offering and summary are the
[`service.offering`](contract-reference/sections.md#platform-offering) and
[`service.summary`](contract-reference/sections.md#summary) of its newest valid
revision, by the rule business domains use. With no such revision the service
takes the offering the operator read from each target's contract
(`status.contract.offering` and `status.contract.summary`). When
their offerings differ, the service has none and the graph raises
`OFFERING_CONFLICT`. Different summaries leave it empty, with no limitation.

Each distinct offering is an `offering` entity, returned only by an
`offering` kind query. The `offering` filter keeps the services that provide it.

An offering's detail lists its providers and its consumers:

- each provider with its owner, summary, current revision, versions,
  interfaces, configuration and policies, at most 25 providers with the true
  total;
- each consumer that reaches a provider through a dependency, a configuration
  reference or a policy reference, with the range status of a dependency, the
  provider's lifecycle and the [provisioning status](#provisioning-status) of
  each environment.

Each provider says where its membership comes from in `offeringProvenance`:

- `declared`: a contract revision declares the offering;
- `observed`: only the operators observing its targets report it.

The dashboard marks a provider owner no revision Pacto read declares.

A provider that runs nowhere is found in its registry, like
[golden paths](golden-paths-reference.md#discovery).

## The Offerings list

Each offering row of `pacto fleet entities --kind offering`,
`pacto_fleet_entities` and the dashboard's Offerings list carries:

- `owner`: the providers' owner, "2 owners claim it" when they disagree or
  "declared by contacts only" for one owner that names no team or DRI;
- `lifecycle`: the worst lifecycle over the providers' current revisions,
  each the newest revision a target runs, else the newest readable one
  (`supported`, `deprecated` or `sunset`); `unknown` when a provider is
  observed only, the revision a target runs is unreadable or a provider is
  hidden from the viewer;
- `hiddenProviders`: under a restricted view, the providers the viewer may
  not see, which `owner`, `consumers` and `failedRequests` leave out;
- `availability` and `availabilityProvenance`: the offering's
  [availability](offering-availability.md#is-an-offering-available) roll-up and where its worst
  environment comes from;
- `consumers`: distinct declared consumers, and `hiddenConsumers` under a
  restricted view, where `consumers` and `failedRequests` are lower bounds;
- `failedRequests`: distinct consumers with a `Failed` provisioning status;
- `targets`: the providers' observed targets, or `targetsUnknown: true` with
  no count when a provider's targets are hidden or a target source is
  incomplete. Pacto prints "observed targets unknown".

The `lifecycle` filter (`deprecated` or `sunset`) and the `failed` filter
narrow the list; `--sort failed` (the most consumers with a failed request
first) and `--sort consumers` order it. The
aggregate tallies every matched offering's provisioning statuses by phase in
`offeringPhases` and `offeringPhaseConsumers`, the dashboard's phase track, and
names the three offerings with the most failures in `failedByOffering`, where
`services` counts the consumers whose request failed.
The dashboard's **Inferred offerings** checkbox switches the list to the
[inferred offerings](inferred-offerings.md).

![The Offerings list: 20 provisioning requests across 5 offerings drawn as a phase track, with one failed postgresql request and the lifecycle and failed-request filters](assets/screenshots/dashboard-offerings-list-light.png#only-light)
![The Offerings list: 20 provisioning requests across 5 offerings drawn as a phase track, with one failed postgresql request and the lifecycle and failed-request filters](assets/screenshots/dashboard-offerings-list-dark.png#only-dark)

## Consumers

The `consumes` filter keeps the
services with a resolved dependency or configuration reference on an
offering's provider; the dashboard's View all consumers link,
`pacto fleet entities --consumes` and the `consumes` argument of
`pacto_fleet_entities` use it. With `--phase`, it keeps the consumers with a
provisioning status of that offering in that phase, and `--environment` narrows
those statuses to one environment, such as
`pacto fleet entities --kind service --consumes postgresql --phase failed --environment production`.
That answer carries a `PROVISIONING_ENVIRONMENT_SCOPED` limitation: consumers
whose current revision does not declare the environment have no provisioning
status there.

A service's detail lists the offerings it consumes (`consumedOfferings`) and,
separately, inferred suggestions (`inferredOfferings`). A suggestion is an
external or unresolved dependency whose name exactly matches an offering or a
provider's name, ignoring case, and never counts as consumption.
A use of a provider that declares no offering joins `consumedOfferings`, with
`offering` empty, once a provider reports on it. The service's
`hiddenProviders` is a lower bound on the resources from providers you may not
see. See [Resources a service consumes](provision-infrastructure.md#resources-a-service-consumes).

A [golden path](golden-paths.md) never consumes: the offerings its contract
reaches are the requirements of the services created from it. Its detail lists
them as requirements with the same entries a consumer's `consumedOfferings`
carries, and the `consumes` filter and the offering's consumer list leave it
out. See the [golden paths reference](golden-paths-reference.md).

### Unresolved uses

`unresolvedUses` counts declared dependency, configuration and policy
references that may name a provider but did not resolve, so the consumer list
leaves them out. The match is `inferred`. Each consumer counts once per
reference type and repository, hidden services included. Above 0 the answer
carries `OFFERING_USES_UNRESOLVED` and is `partial`.

## Consume snippet

Each provider carries a consume snippet for a contract, built from its
newest readable revision:

- a `dependencies` entry when it declares a workload or an interface,
  with `compatibility` set to the widest caret range that admits the newest
  version: `^<major>.0.0`, `^0.<minor>.0` for a 0.x version or the version
  itself for a prerelease. A version that is not semver gets an empty
  `compatibility` to fill in;
- a `configurations` entry per required configuration, with `ref` pinned to
  the current version, a `configuration` selector when it declares
  more than one and a `values` skeleton of the schema's required properties.
  Each property gets the first candidate the schema accepts: its default, its
  first enum value, the minimum of a number or the empty value of its type. A
  property no candidate satisfies is left out of `values`, written as a
  comment line such as `# storageGi: required integer, set a value` and named
  in `missingValues`;
- a `policies` entry named after the provider when it declares a
  policy or ships `policy/schema.json`, and neither entry above applies.

The snippet carries its entries as YAML in `yaml` and, on the offering page
and in `pacto_fleet_entity`, as contract entries in `entries` (`dependency`,
`configurations` and `policy`) an agent adds without parsing YAML. The
dependency `ref` is the provider's registry repository without a tag or
digest. A deprecated current revision adds a comment. A provider
no registry publishes has no snippet.

## Offerings you may consume

List them with
`pacto block list --kind offering --consumable` (details:
`pacto fleet offerings --consumable`), `pacto_fleet_entities` with
`consumable: true` or the Offerings view's **Only offerings you may
consume** filter. Each row lists the
providers in your view whose newest revision is accepted:

- `acceptance` and `publisher`: `declaration` for a person's verified
  declaration the signer policy allows, `publisher` for a verified signer an
  installation publisher rule, pin, policy or the release signer covers;
- `version`, `digest` and `lifecycle`;
- `parameters`: each field of the required configurations' closed schemas
  with its type, bounds, enum and `tier`: `contract` is the same in every
  environment and `tunable` may change per environment within its bounds. A
  field with no `x-pacto-tier` reads `contract`;
- `classes`: the enum of the `class` property, empty when the interface has
  none and each environment's adapter decides;
- `guarantees`: the interfaces that declare guarantees;
- `snippet`: the [consume snippet](#consume-snippet) without `entries`, which
  `pacto validate` accepts once its commented fields have values.

`pacto_fleet_entity` adds their service and revision.

Run pacto lock to pin the accepted digest.

A provider is left out, first reason wins, when it is `observed-only`,
`sunset`, `not-published`, `nothing-to-consume`, `not-accepted`,
`acceptance-unknown`, `schema-unreadable`, `schema-open` or
`schema-composed` (`allOf`, or non-const `oneOf` choices).
An invalid newest revision reads `acceptance-unknown`. Inferred and contributed offerings never appear.
`OfferingNotAccepted` counts the known exclusions per reason.
`OFFERING_ACCEPTANCE_UNKNOWN` counts the providers Pacto could not check and
makes the answer `partial`, so a missing offering means unknown. Discovered,
user-authored and starter offerings follow the same rule. An offering only
invalid revisions declare reads `OFFERING_INVALID` and makes the list
`partial`. A person
turns an inferred offering into one you may consume with
[Accept an inferred offering](inferred-offerings.md#accept-an-inferred-offering).

## Provider versions

`pacto fleet versions <offering>`, `pacto_fleet_versions` and the offering page
list each provider's versions, newest first, with whether a target runs each
one and the service lifecycle it declares. With a range, such as `^16.0.0`,
each version carries `rangeStatus` (`satisfied`, `unsatisfied` or `unknown`)
and each provider names its `latestCompatible` version, checked the way a
dependency's range is checked. The list comes from the contract revisions the
snapshot holds, and its `completeness` is `fleet`: the registry may publish
other versions. An OCI-sourced fleet lists what the registry holds, and
[`pacto lock`](lockfile.md) resolves a range against the registry.

## Provisioning status

A provider adapter reports the state of a resource a consumer asked for as
[`ResourceProvisioned`](provider-reports.md#provisioning-reports) evidence: a signed
EvidenceSet through an Evidence Server, or an unsigned report in a v2
target-state file. Pacto joins reports onto the offering's uses,
one status per environment, with the provider, external reference, producer, signing key,
source, report time and `verified`, true only for signed reports. Every
environment the consumer's current revision declares has a status. A use whose
consumer points more than one configuration or dependency at the provider has
one status per entry, named in `entry`.
Only a signed `Ready` is positive: badges and tallies show any other `Ready`
as "Ready (unsigned)" in the info tone, and `phases.readyUnsigned` counts them.

A status reads a phase only from a current report. It reads `Unknown`, with a
reason and the phase the newest report gave in `reportedPhase`, when:

- no provider has reported for that use;
- the newest report is older than the freshness window, or 24 hours when
  `--freshness` is 0;
- the adapter that signed the report has not reported anything for
  `--adapter-silence`, three hours by default (see
  [Adapter liveness](provider-reports.md#adapter-liveness));
- the report's outcome is not `Observed`;
- the newest report is about another revision of the consumer, so a provider
  switch never inherits the old provider's `Ready`, unless the current
  revision [asks for the same resource](provider-reports.md#unchanged-requests);
- two current reports, fresh and about the current consumer revision, from
  different producers or sources disagree, which also raises a
  `PROVISIONING_CONFLICT` limitation and lists their phases in `conflict`.

Reports are ordered by the time the Evidence Server accepted them, and reports
from a file by their `observedAt`. A report dated more than five minutes after
it was accepted, or after the snapshot time for a file, is rejected. Reports that name no
revision in the snapshot, or a use that revision does not resolve, are dropped
and counted in one `PROVISIONING_UNMATCHED` limitation, and a snapshot keeps at
most 10000 reports (`PROVISIONING_TRUNCATED`).

### Adapters

An offering's `adapters` lists up to 10 programs that report on its requests,
by slug, producer and signature, from current reports, else the newest.
Adapters are `observed`, from visible consumers' reports only.

| Field | Meaning |
|---|---|
| `provider` | The adapter slug the reports carry, free text the adapter picks. A report with no slug reads "unnamed adapter" |
| `producer`, `verified` | The producer that sent the reports and whether they were signed |
| `environments`, `phases` | The environments its reports cover and the phase of each request, as the badge shows it if its own current report agrees, else `Unknown` |
| `disagrees` | Requests where its report disagrees with another adapter's, so the status is `Unknown` |
| `lastReportedAt` | When its newest report was observed |
| `total`, `count`, `truncated` | Every adapter that reports, how many `items` lists and whether the list stops short of `total` |
| `items` | The adapters, signed first, then by slug (an empty slug last) and producer |
| `conflicting` | Requests whose adapters disagree; each of those adapters is listed |
| `unattributed` | Requests no adapter reported on |

## Offerings under a restricted view

A restricted view counts the providers and consumers the viewer cannot see
and never names them:
[Under a restricted view](offering-availability.md#under-a-restricted-view).

## Environment values

Environment files change only `tunable` fields (`x-pacto-tier`);
[Offering parameters](contract-reference/environments.md#offering-parameters)
lists the codes. [Offering parameter rules](offering-schema.md) covers
closed schemas, `x-pacto-allowed`, `x-pacto-dependency`, `x-pacto-refusal`,
digest pins and setup steps.
