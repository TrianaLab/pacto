# See who a change affects

Ask who owns a service, who calls it and who breaks if it changes, goes down or is removed, and get the same answer from the dashboard, the CLI or an agent.

Pacto joins your contracts, the clusters they run in and the traffic it
observes into one [operational graph](how-pacto-works.md#three-identities). Every answer
says when it was true and how much Pacto saw, so you can cite it and know
when it is incomplete.

Each kind of question goes to the same graph; select one for its tool, command and view:

```mermaid
flowchart LR
    %% caption: Every question goes to one graph and comes back as one answer that says how much it saw.
    accTitle: Asking who a change affects
    accDescr: Questions about owners, callers, what-if events, external systems and a service's history go to the operational graph. It answers as text or JSON and draws the fleet map in the dashboard.
    subgraph ask["Questions"]
        own(["Who owns what"]):::actor
        deps("Who calls whom"):::service
        whatif{{"What if"}}:::gate
        ext("External system"):::external
        hist[["Changes and history"]]:::stage
    end
    ask --> opgraph("Operational graph"):::core
    opgraph --> answer("Answer"):::service
    opgraph --> map("Fleet map"):::core
```

- Agents, the CLI and the dashboard read the same graph and get the same answer.
- Every answer carries `asOf`, its `sources` and what Pacto could not see in `limitations`.
- When `completeness` is `partial`, a missing result means unknown.
- A what-if event never blocks: only a contract change has a version a consumer can refuse.

<div class="pd-details" markdown>
<section data-for="own" data-kicker="Questions" markdown>

## Who owns what and what is wrong

<!-- TODO(494-rebase): rename the dashboard views in this table to the #600 navigation (Overview, Needs attention and Operational graph merge into the fleet map). -->

| Question | MCP tool | CLI command | Dashboard view |
|---|---|---|---|
| Which services does my team own? | `pacto_fleet_entities` with `kind=owner`, then `pacto_fleet_search` with `owner` | `pacto fleet entities --kind owner`, `pacto fleet search --owner` | Owners |
| Which services have no owner claim? | `pacto_fleet_entities` with `ownership=unknown` | `pacto fleet entities --ownership unknown` | Services, filtered by Owner unknown |
| Which infrastructure capabilities are available? | `pacto_fleet_entities` with `kind=offering` | `pacto fleet entities --kind offering` | Offerings |
| What is unhealthy right now? | `pacto_fleet_attention` with `severity=error` | `pacto fleet attention --severity error` | Overview, Needs attention list |
| How healthy is the organization and how much do we know? | `pacto_fleet_overview` | `pacto fleet overview` | Overview |
| Where do our contracts leave knowledge out? | `pacto_fleet_attention` with `category=knowledge` | `pacto fleet attention --category knowledge` | The Overview's Contract completeness band |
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

Each node carries `provenance`: a contract declares the call, Pacto observed
it or both. `pacto fleet attention --category undeclared` lists the calls
Pacto saw that no contract declares.

</section>
<section data-for="whatif" data-kicker="Questions" markdown>

## What if it changes, goes down or is removed

A contract change takes the old and the new revision:
`pacto impact <old> <new>` grades every consumer against the range it
accepts ([Check a change in CI](ci.md)). Three flags ask about the service as
it is, with no contract change:

```bash
pacto impact --unavailable redis --local examples/demo/bundles
pacto impact --removed postgresql --local examples/demo/bundles
pacto impact --regressed payments-service@sha256:<digest> --local examples/demo/bundles
```

Each consumer carries an `effect`: `breaks` when some path holds only
required dependencies, `may-degrade` when every path holds an optional one
and `unknown` when a hop is only observed or the caller has no contract. A
removal also lists what each consumer asked the service for, and a regression
of an artifact digest cites delivery's recorded failures of that digest.

The event gate is `unverified` (exit `2`) when anything depends on the
service or the answer is partial, and `clear` (exit `0`) only when the
complete snapshot holds no consumer. In the dashboard, switch Change analysis
to **What if this service…**; the service page links to it with **What if it
becomes unavailable?**.

![Change analysis event mode for redis becoming unavailable: 14 consumers break, 2 may degrade and the gate needs a person](assets/screenshots/dashboard-change-analysis-event-light.png#only-light)
![Change analysis event mode for redis becoming unavailable: 14 consumers break, 2 may degrade and the gate needs a person](assets/screenshots/dashboard-change-analysis-event-dark.png#only-dark)

### Ask about an offering { #ask-about-an-offering }

`--unavailable` and `--removed` also take `offering:<name>`, which asks the
same question of every service that provides a
[platform offering](contract-reference/index.md#platform-offerings). Each consumer appears once, with
the worst effect over the providers it reaches:

```bash
pacto impact --unavailable offering:postgresql --local examples/demo/bundles
```

An agent asks with the `pacto_impact` MCP tool: `event` (`unavailable`,
`removed` or `regressed`) with `service`, `offering` or `external` in place of
`old_ref` and `new_ref`.

### Who a vulnerability affects { #who-a-vulnerability-affects }

`pacto fleet affected CVE-2026-0001` lists every revision that carries a
vulnerability (a CVE or GHSA id) or a package range, with where it runs, its
owner and the services that depend on it. A revision with no scan, a stale
scan or unsigned evidence reads `unknown` with its reason, never clear. Agents
call `pacto_fleet_affected`. See
[vulnerabilities](operational-graph-reference.md#vulnerabilities).

</section>
<section data-for="ext" data-kicker="Questions" markdown>

## An external system changes or goes down { #an-external-system-changes-or-goes-down }

`--changed` and `--unavailable` take `external:<identity>`, for an
[external system](operational-graph-reference.md#external-catalog-reference) such as a vendor API nobody
in your organization controls:

```text
$ pacto impact --changed external:stripe
Event: stripe changed (inferred external, vendor-api): 2 consumers, 2 declared, 0 observed only  asOf 2026-11-22T09:15:00Z  completeness complete
gate: unverified (provider is inferred)
Affected consumers (2):
ATTENTION (2):
  CONSUMER  SOURCE              CLIENT MAJOR                RANGE                                    OUTCOME
  billing   declared            stripe-go v76 (possible)    unknown                                  attention
  payments  declared, observed  stripe-go v76 (possible)    ^2023.10 (unknown: INFERRED_PROVIDER)    attention
```

Consumers are every service that declares, calls or uses the system. A
change puts every consumer in `attention`; an outage breaks a declared
required use. The gate is always `unverified`, since an
[inferred contract](operational-graph-reference.md#inferred-contracts) never clears a gate. When a
consumer pins no range, the answer ends with the `dependencies` block that
pins one.

</section>
<section data-for="hist" data-kicker="Questions" markdown>

## A service's changes and history

The **What changed in this service?** section of the service page,
`pacto fleet entity` and `pacto_fleet_entity` list each declared change
between the revisions Pacto holds, in version order: the owner, the domain, a
dependency, the lifecycle, an environment or a validation finding. The
**Reached** column says when the revision first reached each Stage you may
read, from its signed delivery records; with no record it reads **time not
recorded**.

![The Changes section of a service page: domain, environment and owner changes by version, each with the revision it was compared with and when it reached a Stage or time not recorded](assets/screenshots/dashboard-service-changes-light.png#only-light)
![The Changes section of a service page: domain, environment and owner changes by version, each with the revision it was compared with and when it reached a Stage or time not recorded](assets/screenshots/dashboard-service-changes-dark.png#only-dark)

### Recorded impact and today's graph { #recorded-impact-and-todays-graph }

A delivery history line carries the `pacto.impact` verdict its record signed
when the change shipped, labelled **Impact recorded**. **Analyse against
today's graph** opens Change analysis for the same two revisions: who the
change reaches today, which may differ from the record. Pacto never rebuilds
a past graph. The **As of (UTC)** field of Delivery history shows what each
Stage ran at a past time.

### From the CLI and MCP { #from-the-cli-and-mcp }

```bash
pacto fleet entity service payments-service --reached
pacto delivery history --all --service payments --at 24h --trust recorder.pub
```

`--reached` reads the times with your cluster credentials, as `reached: true`
does on a stdio `pacto_fleet_entity`. `at` in `pacto_delivery_history` follows
the rules of `--at` ([history](integrations/kubernetes/delivery-setup.md#history-blame-and-undo)).

</section>
<section data-for="opgraph" data-kicker="One graph" markdown>

## Operational graph

An agent asks through the read-only tools of `pacto mcp --fleet`, a person
through `pacto fleet` or the dashboard. Start the MCP server with
`--dashboard-url https://pacto.example.com` and every answer carries an `href`
to the entity's page, so an agent can hand you a link.

</section>
<section data-for="answer" data-kicker="Every answer" markdown>

## Read the answer

Every fleet answer carries `meta`: `asOf` is the time it describes, `sources`
what each source contributed and `limitations` what Pacto could not see.
`pacto_impact` carries the same fields at the top level. Cite them when you
repeat an answer.

Each fact says how Pacto knows it:

- **Declared**: a contract says so.
- **Observed**: Pacto saw it at runtime, in a trace or through the Kubernetes
  operator.
- **Inferred**: Pacto derived it, such as a transitive consumer or an
  inferred contract; an inferred contract never clears a gate.

</section>
<section data-for="map" data-kicker="Dashboard" markdown>

## The fleet map { #the-headline-figures }

The dashboard draws every service on one map, with what needs attention
beside it, whether the fleet has 40 services or 10000.

![The Operational graph page for the demo: the toolbar groups by Domain, Owner team or Environment and shows Both, Expected or Observed; the map draws the commerce, fulfillment and payments domains with their error and warning counts, the external systems and the services with no domain](assets/screenshots/dashboard-fleet-map-light.png#only-light)
![The Operational graph page for the demo: the toolbar groups by Domain, Owner team or Environment and shows Both, Expected or Observed; the map draws the commerce, fulfillment and payments domains with their error and warning counts, the external systems and the services with no domain](assets/screenshots/dashboard-fleet-map-dark.png#only-dark)

- **Declared ↔ observed match** is how much of what Pacto can observe matches
  the contracts; with no observation source it reads "Pacto observes nothing
  yet", never 100%.
- **Group by** places services by domain, owner team or environment, and
  **Show** draws what is declared, observed or both.
- Zoom from groups to services to cards; **Find a service** (`/`) focuses one,
  with its callers on the left and what it calls on the right.
- An attention item about a service focuses it on the map, and the address
  keeps the view, so a link opens the same map.

`pacto fleet map` and the MCP tool `pacto_fleet_map` give the same answer as
text and JSON, with `--group <key>` and `--focus <service>`.

</section>
</div>

## Try it

Ask what breaks if `redis` goes down in the demo fleet, from a clone of the repository:

```bash
pacto impact --unavailable redis --local examples/demo/bundles
```

## Next

When a service misbehaves, [investigate a problem](investigate-a-problem.md).
