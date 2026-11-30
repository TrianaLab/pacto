# Ask questions about your organization

Ask who owns a service, what depends on it or what breaks if it goes down, and get one answer whether an agent, the CLI or the dashboard asks.

Five kinds of question go to one operational graph, and each has an MCP tool, a
CLI command and a dashboard view. Every answer says when it was true and how
much Pacto saw, so you can cite it and know when it is incomplete.

Select a question for its tool, command and view:

```mermaid
flowchart LR
    %% caption: Five kinds of question, one graph, one answer that says how much it saw.
    accTitle: Asking the operational graph
    accDescr: Questions about owners, dependencies, health, impact and delivery go to the operational graph. Its answer carries its time, sources and limitations, and can link to the dashboard.
    subgraph questions["Questions"]
        direction TB
        own(["Who owns what"]):::actor
        deps("Who calls whom"):::service
        health("What is wrong"):::bad
        impact{"What breaks"}:::gate
        deliv[["Delivery"]]:::stage
    end
    own --> opgraph("Operational graph"):::core
    deps --> opgraph
    health --> opgraph
    impact --> opgraph
    deliv --> opgraph
    opgraph --> answer("Answer"):::service
    answer --> dash("Dashboard page"):::service
```

- Agents, the CLI and the dashboard read the same graph and get the same answer.
- Every answer carries `asOf`, its `sources` and what Pacto could not see in `limitations`.
- When `completeness` is `partial`, a missing result means unknown.
- Each fact says whether a contract declares it, Pacto observed it at runtime or Pacto inferred it.

<div class="pd-details" markdown>
<section data-for="own" data-kicker="Questions" markdown>

## Who owns what

<!-- TODO(494-rebase): rename the dashboard views in this table to the #600 navigation (Overview, Needs attention and Operational graph merge into the fleet map). -->

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| Which services does my team own? | `pacto_fleet_entities` with `kind=owner` for the owner keys, then `pacto_fleet_search` with `owner` or `pacto_fleet_entities` with `owner_key` | `pacto fleet entities --kind owner`, `pacto fleet search --owner` | Owners |
| Which teams own services nobody can read? | `pacto_fleet_entities` with `gap=unknown` (each row names its owner), and `ownership=unknown` for those with no owner claim | `pacto fleet entities --gap unknown`, `pacto fleet entities --ownership unknown` | Services, filtered by Owner unknown |
| Which infrastructure capabilities are available? | `pacto_fleet_entities` with `kind=offering`, `pacto_fleet_entity` with `kind=offering` | `pacto fleet entities --kind offering` | Offerings |
| What can this server do? | `pacto_capabilities` | Not needed: the CLI runs every command as you | `GET /api/capabilities` |

</section>
<section data-for="deps" data-kicker="Questions" markdown>

## Who calls whom

```console
$ pacto fleet graph payments-service --direction dependents --local examples/demo/bundles
dependents of payments-service (aggregated across revisions) (2 node(s)):
    api-gateway (depth 1, declared)
    orders-service (depth 1, declared)
```

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| Which services depend on payments? | `pacto_fleet_graph` with `direction=dependents`; each node carries `provenance` | `pacto fleet graph payments-service --direction dependents` | Operational graph, in focus on the service |
| Which services have undocumented dependencies? | `pacto_fleet_attention` with `category=undeclared` | `pacto fleet attention --category undeclared` | The Overview tile "Undeclared runtime dependencies observed" |

</section>
<section data-for="health" data-kicker="Questions" markdown>

## What is wrong

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| What is unhealthy right now? | `pacto_fleet_attention` with `severity=error` | `pacto fleet attention --severity error` | Overview, Needs attention list |
| How healthy is the organization and how much do we know? | `pacto_fleet_overview` | `pacto fleet overview` | Overview |
| Which services are failing versus unknown? | `pacto_fleet_attention` with `category=health` for failing health checks, `category=unknown` for what Pacto cannot tell | `pacto fleet attention --category health`, `pacto fleet attention --category unknown` | The Overview's Operational health band |
| Where do our contracts leave knowledge out? | `pacto_fleet_attention` with `category=knowledge`, `pacto_fleet_entities` with `gap` | `pacto fleet attention --category knowledge`, `pacto fleet entities --gap no-summary` | The Overview's Contract completeness band |
| Where are the biggest operational risks? | `pacto_fleet_attention` (most severe first), `pacto_fleet_entities` with `sort=health` | `pacto fleet attention`, `pacto fleet entities --sort health` | Overview, Needs attention list |

</section>
<section data-for="impact" data-kicker="Questions" markdown>

## What breaks

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| Which services does this deployment affect? | `pacto_impact` with `event=regressed`, `service` and `revision` (an artifact digest cites delivery's recorded failures), or old and new refs for a contract change | `pacto impact --regressed <service>@<digest>`, `pacto impact <old> <new>` | Change analysis |
| What breaks if payments goes down? | `pacto_impact` with `event=unavailable` and `service` | `pacto impact --unavailable payments-service` | Change analysis, What if this service… |
| What uses this resource before I remove it? | `pacto_impact` with `event=removed` and `service` | `pacto impact --removed postgresql` | Change analysis, What if this service… |
| Which services does this policy change reach? | `pacto_impact` with the policy provider's old and new refs | `pacto impact <old> <new>` | Change analysis |

</section>
<section data-for="deliv" data-kicker="Questions" markdown>

## Changes and delivery

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| What changed in this service, and when? | `pacto_fleet_entity` with `kind=service` (its `changes`; `reached: true` on a stdio server adds when each change reached a Stage), `pacto_delivery_history` with `at` for what each Stage ran at a past time | `pacto fleet entity service <key> --reached`, `pacto delivery history --all --at 24h` | The service page's Changes section, Delivery history's As of |
| What waits on me? | `pacto_delivery_inbox` (with `--delivery`) | `pacto delivery inbox` | Delivery, Inbox |
| Which environments run which version? | `pacto_delivery_environments` (with `--delivery`) | `pacto delivery environments` | Delivery, Stages |
| Which publishers may ship this service? | `pacto_delivery_trust` with `service` (with `--delivery`) | `pacto delivery trust <service>` | Delivery, Published |
| Who am I to delivery? | `pacto_delivery_caller` (with `--delivery`) | `pacto delivery caller` | `GET /api/delivery/caller` |

### Changes and their time

A service's `changes` list each declared change between the revisions Pacto
holds, in version order. A change carries a time only when a signed delivery
record shows when its revision reached a Stage; otherwise it reads "time not
recorded", or "time hidden" when you may not read delivery. A delivery history
line carries the `pacto.impact` verdict its record signed at the time. To see
who that change reaches today, run `pacto_impact` on the same two revisions:
that answer is against today's graph.

</section>
<section data-for="opgraph" data-kicker="One graph" markdown>

## Operational graph

Pacto joins your
contracts, the clusters they run in and the traffic it observes into one
[operational graph](operational-graph.md). An agent asks through the read-only
tools of `pacto mcp --fleet`, a person through `pacto fleet` or the dashboard.

</section>
<section data-for="answer" data-kicker="Every answer" markdown>

## Read the answer

Every fleet answer carries `meta`. `asOf` is the time it describes and
`snapshotId` shows two answers came from the same view. `sources` says what
each source contributed and `limitations` what Pacto could not see. `pacto_impact`
carries the same fields at the top level. Cite them when you repeat an answer.
When `completeness` is `partial`, a missing result means unknown. An event
answer grades each consumer's `effect` (`breaks`, `may-degrade` or `unknown`),
and evidence older than 24 hours before `asOf` lowers a consumer's confidence
to `unknown`.

Each fact says how Pacto knows it:

- **Declared**: a contract says so.
- **Observed**: Pacto saw it at runtime, in a trace or through the Kubernetes
  operator.
- **Inferred**: Pacto derived it. The word has three uses: a transitive
  consumer in `pacto_impact`, a target linked to a revision by tag or version
  match and an external use read from a workload's configuration or pod spec
  or named by the inferred record of a service's newest revision, which never
  clears a gate.

An edge carries `provenance` (`declared`, `observed`, `declared+observed` or
`inferred`),
and a graph node says how the edge that first reached it was known. A runtime
call no contract declares is listed under the `undeclared` attention category
as `DEPENDENCY_UNDECLARED`, and a caller with no contract as
`UNCONTRACTED_CALLER`.

</section>
<section data-for="dash" data-kicker="Links" markdown>

## Open the dashboard from an answer

Start the server with the URL of a running Pacto dashboard:

```bash
pacto mcp --fleet --k8s --dashboard-url https://pacto.example.com
```

Search, graph, status, entities, entity and attention answers then carry an
`href` to each entity's page on that dashboard, so
an agent can hand you a link to the service, owner or attention list it is
talking about. Without the flag, answers carry no links.

</section>
</div>

## Try it

Ask which services depend on `payments-service` in the demo fleet, from a clone of the repository:

```bash
pacto fleet graph payments-service --direction dependents --local examples/demo/bundles
```

## Next

When a service misbehaves, [investigate a problem with Mira](investigate-a-problem.md).
