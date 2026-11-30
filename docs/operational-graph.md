# The Pacto Operational Graph

One view of who owns what, who calls whom and what runs where, that people and agents query the same way.

The first diagram shows where the graph's facts come from and who reads it; the
second shows the one answer it gives about the whole organization. Every answer
says how much of the world Pacto saw, so you know when "nothing found" means
nothing and when it means not known.

Every source feeds one graph:

```mermaid
flowchart LR
    %% caption: Every source feeds one graph, and every answer says how much of the world it saw.
    accTitle: The operational graph
    accDescr: Contracts from the registry, what runs in the clusters, signed reports from the Evidence Server and observed calls from traces feed one operational graph. Agents ask it over MCP and people ask it in the dashboard and the CLI.
    subgraph sources["Sources"]
        direction TB
        registry[("Registry")]:::registry
        clusters("Clusters"):::cluster
        evidence("Evidence Server"):::service
        traces("Traces"):::external
    end
    registry -- "contracts" --> opgraph("Operational graph"):::core
    clusters -- "what runs" --> opgraph
    evidence -- "reports" --> opgraph
    traces -- "calls" --> opgraph
    opgraph -- "MCP" --> agents(["Agents"]):::agent
    opgraph -- "dashboard and CLI" --> people(["People"]):::actor
```

- The graph keeps apart the service, the contract revision it publishes and the places each revision runs.
- Every relationship says whether a contract declares it, traffic shows it or Pacto inferred it.
- A source that stops answering turns every answer `partial`.
- Agents read the graph over MCP with read-only tools; people use the dashboard and `pacto fleet`.

<div class="pd-details" markdown>
<section data-for="registry" data-kicker="Source" markdown>

## Registry

Your OCI registry holds every published contract revision, and local folders add the contracts you have not published yet.

A **contract revision** is immutable. Its identity is the service plus a content digest: the source's own digest, or one computed from the whole bundle when the source has none. A tag or a version is never an identity, and Pacto leaves out a revision it can neither pin nor hash.

In the CLI
:   `pacto fleet search`

For agents
:   `pacto_fleet_search`

- [OCIOps](ociops.md)
- [Operational graph reference](operational-graph-reference.md#sources)

</section>
<section data-for="clusters" data-kicker="Source" markdown>

## Clusters

Each cluster reports its **operational targets**: the concrete places a revision runs, written `scope/kind/name`, such as `production-eu/customer-a → kubernetes-workload payments/payments-api`.

A target can exist before Pacto knows which revision it runs, so every target records how it was matched:

| Match | What Pacto knows |
|-------|------------------|
| `exact` | The target's content digest matches a revision's. This is the revision running there. |
| `inferred` | A unique match by mutable tag or version suffix. Probably right and unproven. |
| `ambiguous` | Several revisions match that tag. Pacto links none, and the target carries `REVISION_LINK_AMBIGUOUS`. |
| `unresolved` | Nothing matched, or the target's identity contradicts itself. No link, and a limitation on the target says so. |

The snapshot and `pacto fleet get --target` JSON carry `revisionMatch`, set only to `exact` or `inferred`: **a missing `revisionMatch` means ambiguous or unresolved**, and the target's `limitations` say which. The entity API the dashboard reads (`GET /api/fleet/entities/target?key=…`) carries `linkState` with all four values.

In the CLI
:   `pacto fleet get --target`

For agents
:   `pacto_fleet_get`

- [Member clusters](member-clusters.md)

</section>
<section data-for="evidence" data-kicker="Source" markdown>

## Evidence Server

Places Pacto cannot watch, such as edge sites, air-gapped estates and CI runners, sign a report about themselves and push it here. Pacto checks each report against the contract it names, and your registry stores every accepted report.

In the CLI
:   `pacto evidence serve`

- [External evidence](evidence.md)

</section>
<section data-for="traces" data-kicker="Source" markdown>

## Observed dependencies and reconciliation

Traces show the calls services really make. `pacto otel observe <traces.json>` reads an exported OTLP/JSON trace file and reports the caller-to-callee calls its outbound spans show, and only those: a missing span says nothing about a dependency. The callee of a span is the first of `peer.service`, `rpc.service`, `server.address`, `net.peer.name`, `db.system`, `messaging.system` and `rpc.system` it carries. `pacto otel observe --evidence` writes signable reports, so observed calls travel the [evidence protocol](evidence.md) too. The dashboard also has a live [OTLP receiver](operational-graph-reference.md#sources).

Observed calls meet the contracts in three places:

- **The graph**: `pacto fleet --traces <file>` and `pacto dashboard --traces` match each callee name to exactly one domain-qualified service. A name no service carries goes through the [external catalog](external-catalog-reference.md#matching): a catalog value or host, or a host of three or more labels with a public registrable domain, becomes a call to that external system. A service name always wins over an external one. A name matching several services, or nothing, is reported as `OBSERVED_IDENTITY_UNRESOLVED`.
- **Reconciliation**: `pacto fleet reconcile --traces <file>` labels each dependency **matched**, **declared-not-observed** (dormant or unseen in the window) or **observed-not-declared** (a shadow dependency the contract never mentions), and lists what it could not resolve as **unresolved**. With no trace data it answers `insufficient`, so an empty Observed view never reads as no traffic.
- **Impact**: `pacto impact --traces <file>` adds observed callers to the affected consumers; see the [confidence model](impact.md#confidence-model).

</section>
<section data-for="opgraph" data-kicker="Core" markdown>

## Operational graph { #three-identities }

One read-only view of services, owners, calls and the places each revision runs, built from every source you have. A contract has no `kind: Fleet` and no `fleet:` section: the graph is computed on demand and versioned by its as-of time, so it never drifts from a hand-kept list.

It keeps three identities apart: the **logical service** (a stable name and owner, such as `payments-api` owned by payments), the **contract revision** it publishes and the **operational target** where a revision runs.

It answers five kinds of question: search, get, graph, status and explain. Impact analysis walks it to find every consumer of a change, direct and transitive. It collects the compliance findings each target already has and computes none of its own; see [the Pacto model](model.md#the-engine).

In the CLI
:   `pacto fleet graph payments-api --direction dependents`

For agents
:   `pacto_fleet_graph`

- [Operational graph reference](operational-graph-reference.md)
- [Impact analysis](impact.md)

</section>
<section data-for="agents" data-kicker="Reader" markdown>

## Agents

Agents read the graph over MCP with read-only fleet tools: `pacto_fleet_search`, `pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_status`, `pacto_fleet_explain`, `pacto_fleet_overview`, `pacto_fleet_entities`, `pacto_fleet_entity`, `pacto_fleet_attention`, `pacto_fleet_neighborhood`, `pacto_fleet_map`, `pacto_fleet_versions` and `pacto_fleet_revision_document`, plus [`pacto_impact`](impact.md) and `pacto_stats`.

For agents
:   `pacto mcp --fleet`

- [How fleet tools differ from authoring tools](mcp-reference.md#three-tool-families-and-their-boundaries)
- [MCP integration](mcp-integration.md)

</section>
<section data-for="people" data-kicker="Reader" markdown>

## People

The [fleet map](fleet-map.md) on the Overview draws every service and draws each call by what backs it: matched, expected but not observed, or observed but not expected. A revision, target, owner or external system has its own neighborhood view with a **Knowledge** control (Expected · Observed · Differences). A target links to the services it depends on; Pacto draws no target-to-target lines, because it has not observed that routing. [The service page](dashboard-service-page.md) gathers one service's owner, contract, dependencies, targets, delivery and signatures.

![The fleet map focused on payments-service: four callers on the left, orders-service outlined red and audit-log's call observed but not declared, three callees on the right](assets/screenshots/dashboard-graph-light.png#only-light)
![The fleet map focused on payments-service: four callers on the left, orders-service outlined red and audit-log's call observed but not declared, three callees on the right](assets/screenshots/dashboard-graph-dark.png#only-dark)

The CLI runs the same five queries with scriptable, deterministic output, plus `overview` for the organization in one answer, `entities`, `entity` and `attention` for owners, domains, offerings and what needs attention, `neighborhood` for the services around one service, `map` for the whole fleet as groups, `versions` for an offering's versions, and `reconcile` and `snapshot`.

In the CLI
:   `pacto fleet status`

- [Fleet tools](fleet-tools.md)

</section>
<section data-for="registry-to-opgraph" data-kicker="Arrow" markdown>

## Relationships: declared, observed, inferred

Every edge records where it came from:

- **declared**: from a contract, its `dependencies[]` and config or policy `ref`s.
- **observed**: seen in running traffic, kept apart from declared answers.
- **inferred**: an external system a source recognized in a service's configuration, such as the operator reading a workload's pod spec. The edge lists each source under `inferredSources` with what it read (`kind`, `where`), the `host`, `confidence`, the catalog `entry` and digest and `observedAt`. An inferred edge never clears a gate and never counts in impact.
- **declared+observed**: one edge backed by both. A consumer branching on provenance handles all four values.

A neighborhood edge reads `inferred` only when nothing declared or observed backs it, and `inferred: true` marks inferred evidence either way. An inferred-only edge shows in the Differences view with no `difference` value.

</section>
<section data-for="clusters-to-opgraph" data-kicker="Arrow" markdown>

## What runs

Each cluster reports its targets, the revision each one runs and the external systems it read in their configuration. A cluster that stops answering turns every answer `partial`.

</section>
<section data-for="evidence-to-opgraph" data-kicker="Arrow" markdown>

## Signed reports

Accepted reports become evidence on the target they describe. A report about a revision outside the subjects the server trusts is refused.

In the CLI
:   `pacto evidence send`

</section>
<section data-for="traces-to-opgraph" data-kicker="Arrow" markdown>

## Observed calls

Calls matched to a service become observed edges. Pacto reports a call only when a span shows it.

In the CLI
:   `pacto fleet reconcile --traces <file>`

</section>
<section data-for="opgraph-to-agents" data-kicker="Arrow" markdown>

## MCP

Fleet tools only observe. They never change a contract, deploy or call a service.

</section>
<section data-for="opgraph-to-people" data-kicker="Arrow" markdown>

## Dashboard and CLI

People read the same graph in the dashboard and with `pacto fleet`.

</section>
</div>

From that graph, one answer tells you how healthy the organization is and how much Pacto knows:

```mermaid
flowchart LR
    %% caption: One answer to how healthy the organization is, with what Pacto could not see kept apart.
    accTitle: Organizational health and knowledge
    accDescr: The overview splits into how much Pacto saw, the health of each target, what the contracts leave out and who owns each service.
    overview("Overview"):::core
    subgraph parts["What it shows"]
        direction TB
        knowledge("How much Pacto saw"):::unknown
        health("Target health"):::cluster
        gaps("Contract gaps"):::service
        owners("Owners"):::actor
    end
    overview --> knowledge
    overview --> health
    overview --> gaps
    overview --> owners
```

- Pacto computes no score: each count opens the list of exactly what it counts.
- Each target answers three questions apart: does it obey its contract, is its health check passing and how recently Pacto looked.
- A service with gaps in its contract is named, with the gap.
- Unknown is never a pass.

<div class="pd-details" markdown>
<section data-for="overview" data-kicker="One answer" markdown>

## Overview { #organizational-health-and-knowledge }

The dashboard overview, `pacto fleet overview` and `pacto_fleet_overview` answer one question: how healthy is the organization and how much does Pacto know? Pacto computes no score. Each count opens the list of exactly what it counts. Unknown is never a pass.

In the CLI
:   `pacto fleet overview`

For agents
:   `pacto_fleet_overview`

- [Operational graph tallies](operational-graph-tallies.md)

</section>
<section data-for="knowledge" data-kicker="Every answer" markdown>

## Knowledge

Every Pacto answer records how much of the world it saw. Each word below is a separate claim.

| Word | Claim |
|------|-------|
| **complete** | Every source answered. Nothing is missing. |
| **empty** | Every source answered and there is genuinely nothing. This is *complete* knowledge of an empty result. |
| **partial** | At least one source was unavailable, stale or itself partial. What you see is a floor. |
| **stale** | Every source answered, but one of them last saw the world a while ago. Its records are real and may have moved on since. |
| **unavailable** | A source did not answer at all. Whatever it knows is missing from this answer entirely. |
| **unknown** | No completeness value arrived. This differs from empty. |

Three of these travel in every answer's `meta.completeness`: `complete`, `partial` and `empty`. `stale` and `unavailable` come from the per-source health reported beside it, and `unknown` is what is left when no answer arrived. The dashboard takes the worst of the six and gates every all-clear on it, so a source that is down shows even when the snapshot calls itself complete.

**An unavailable source means missing data.** A partial answer with zero rows is a set Pacto could not finish building.

</section>
<section data-for="health" data-kicker="Each target" markdown>

## Target health

Each operational target answers three questions separately:

| Question | Answer | Where |
|----------|--------|-------|
| Does it obey its contract? | `Compliant`, `NonCompliant`, `Unknown` and the other compliance states | `compliantTargets` and its siblings |
| Is its own health check passing? | Healthy, Failing, Unknown or Not observed | `operationalHealth` |
| How recently did we look? | Fresh, stale or never observed | `evidence` |

A target is **Failing** when its declared health check answered and reports it is not healthy: the finding is `HEALTH_FAILING` and compliance stays `Unknown`, because a failing check neither satisfies nor contradicts the contract. It is **Unknown** when Pacto cannot tell, for example when no evidence arrived or it is stale. It is **Healthy** only when its revision declares a health check, a source evaluated it on fresh evidence and no finding names it. **Not observed** means the revision declares no health check.

In the demo, `gift-cards` is Failing and its compliance is `Unknown`. `audit-log` is Compliant on evidence older than the freshness window, so it counts in `staleCompliantTargets`, its health is Unknown and the dashboard draws it hatched.

![The overview's Operational health band for the demo: of 19 operational targets, 1 fails its health check, Pacto cannot tell the health of 6 and 12 declare no health check](assets/screenshots/dashboard-overview-health-light.png#only-light)
![The overview's Operational health band for the demo: of 19 operational targets, 1 fails its health check, Pacto cannot tell the health of 6 and 12 declare no health check](assets/screenshots/dashboard-overview-health-dark.png#only-dark)

</section>
<section data-for="gaps" data-kicker="Each service" markdown>

## What the contracts leave out

Knowledge sorts the services that are no golden path into Described, With gaps and Unknown. A service is Described only when Pacto read its current contract and the OpenAPI documents it names and nothing is missing. Pacto reads no gRPC or AsyncAPI document. The gaps are:

- **No summary**: no revision declares `service.summary`;
- **No domain**: the service has no business domain;
- **No interface document**: an interface declares no document. A declared document Pacto could not read is unknown, never a gap;
- **No readiness assessment**: the current revision carries none;
- **Runs nowhere**: the service has no target. Pacto counts it only when at least one target source is configured, every target source is available and your view sees every target;
- **Unverified capability**: the current revision declares an extension capability that no evaluator or trusted producer checks.

A service whose contract or OpenAPI document Pacto cannot read, whose summaries or business domains conflict or whose placement Pacto cannot see is Unknown, and its attention item names the cause.

![The overview's Contract completeness band for the demo: 44% complete on average and 0 of 48 judged services fully described; 40 have no summary, 40 no domain, 41 no readiness assessment and 27 run nowhere](assets/screenshots/dashboard-overview-knowledge-light.png#only-light)
![The overview's Contract completeness band for the demo: 44% complete on average and 0 of 48 judged services fully described; 40 have no summary, 40 no domain, 41 no readiness assessment and 27 run nowhere](assets/screenshots/dashboard-overview-knowledge-dark.png#only-dark)

- [Contract completeness checklist](operational-graph-tallies.md#contract-completeness)

</section>
<section data-for="owners" data-kicker="Each service" markdown>

## Owners

**No declared owner** means Pacto read the contracts and none declares one. **Owner unknown** means Pacto cannot read the contract, so it cannot tell whether an owner is declared.

- [Owner keys](operational-graph-reference.md)

</section>
</div>

## Try it

Ask which services depend on `payments-service` in the demo fleet, from a clone of the repository:

```bash
pacto fleet graph payments-service --direction dependents --local examples/demo/bundles
```

## Next

Check what a change does to the services in the graph: [Impact analysis](impact.md).
