---
# Why the <h1 hidden> below: see the note beside the visible heading in
# overrides/home.html. Keep this note here, in the YAML front matter — an HTML
# comment in the body is served to every visitor.
template: home.html
# The left sidebar would list only this page; the hero spans the width above.
hide:
  - navigation
---

<h1 hidden>Let agents change your platform safely.</h1>

## See, gate, deliver { #see-gate-deliver }

<!-- pacto:promise-next -->
Start on your laptop: `pacto impact` tells you which services a change breaks, with no account.

**[Try it on your laptop (no account)](quickstart.md#step-5-of-5-find-the-affected-consumers)** · **[Start as a small team](run-alone-or-small-team.md)**
<!-- /pacto:promise-next -->

```mermaid
flowchart LR
  %% caption: Start with the first step and add the next when you are ready.
  accTitle: See, gate, deliver
  accDescr: An agent or a person asks Pacto what runs, the change is gated against its consumers, a cleared change is delivered through Stages and a change that breaks someone or cannot be judged goes to a person.
  ask(["Agent or person"]):::actor -- "asks" --> see("See what runs"):::core
  see -- "who it affects" --> gate{{"Gate the change"}}:::gate
  gate -- "cleared" --> deliver[["Deliver in Stages"]]:::stage
  gate -- "breaks or unknown" --> decide(["A person decides"]):::actor
```

- **See:** ask who owns a service, what it calls and what runs where, from the dashboard, the CLI or an agent.
- **Gate:** every change gets a verdict for each consumer before it ships.
- **Deliver:** when you opt in, cleared versions move through your Stages and the rest wait for a person.
- What Pacto cannot observe is Unknown, and Unknown is never counted as safe.

<div class="pd-details" markdown>
<section data-for="ask" data-kicker="Who changes" markdown>

## An agent or a person

Every change starts here: a person in the dashboard or the CLI, or an agent over MCP. Both take the same path and meet the same checks.

For agents
:   `pacto mcp --fleet`

- [Connect an agent over MCP](mcp-integration.md)
- [Try the live demo](examples/dashboard-demo.md)

</section>
<section data-for="see" data-kicker="Step one" markdown>

## See what runs

Pacto reads your contracts, registries and clusters and answers who owns a service, what it calls and what runs where. Every answer says what is declared, observed or inferred.

A contract is one YAML file per service. Two lines make a valid one:

```yaml title="pacto.yaml"
pactoVersion: "2.6"
service: {name: checkout}
```

In the CLI
:   `pacto fleet search`

For agents
:   `pacto_fleet_search`

- [The operational graph](how-pacto-works.md#three-identities)

</section>
<section data-for="gate" data-kicker="Step two" markdown>

## Who breaks when a dependency ships a new version

Each dependency records the versions of it a service accepts, so a change gets a verdict per consumer before it ships:

```yaml title="pacto.yaml"
pactoVersion: "2.6"
service: {name: checkout, owner: {team: commerce}}
dependencies:
  - ref: oci://ghcr.io/acme/auth-pacto
    compatibility: "^2.0.0"            # the auth versions checkout accepts
```

When auth is about to ship 3.0, `pacto impact` reads each consumer's range and answers per consumer:

```console
$ pacto impact ./auth-2.1.0 ./auth-3.0.0 --local .
Impact: auth 2.1.0 -> 3.0.0
Classification: BREAKING
Breaking changes: 1
Potentially breaking changes: 0
Ranges: 2 declared and 0 accepted of 2 dependency edges (100%)
Affected consumers (2):
  checkout                     direct     confidence=contractual  compat=incompatible owner=commerce
    path: checkout > auth  provenance: declared  via: dependency
  reporting                    direct     confidence=contractual  compat=compatible   owner=analytics
    path: reporting > auth  provenance: declared  via: dependency
    note: compatible only means the range >=2.0.0 <4.0.0 accepts 3.0.0; this change is BREAKING, so check that reporting does not use what it removes or changes
By outcome: 1 incompatible, 0 unknown, 1 compatible
Most affected owners: commerce 1 (1 incompatible), analytics 1
Release gate: unverified
unverified: the change is BREAKING and 2 consumers depend on auth, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run (for example --target-state) to tell deployed impact apart
```

`direct` means each consumer declares auth itself and `contractual` means the verdict comes from the declared ranges alone. Nothing in the folder says where the consumers run, so the release gate is `unverified` and the command exits 2. What Pacto cannot observe is Unknown, never counted as fine.

In the CLI
:   `pacto impact`

For agents
:   `pacto_impact`

- [Impact analysis](how-pacto-works.md#check-a-change-before-it-ships)

</section>
<section data-for="deliver" data-kicker="Step three" markdown>

## Two ways to run it

When you opt in, Pacto promotes the versions the contracts clear through your Stages and holds the rest for a person to decide. Both ways to run it are stable and get the same three rungs:

- **On top of your platform.** Pacto sits on the platform you already run, public such as Port, Humanitec or Backstage or one your organization built in house.
- **Platform mode.** When you have no platform, platform mode (`profile: platform`) provisions infrastructure through Crossplane and Flux applies every version.

The chart's `profile` is one level: `observe` reads only, `govern` (the default) adds gates and approvals over your GitOps tool and `platform` also applies and provisions.

Either way your registry is the source of truth, a model called OCIOps: signed artifacts and evidence decide what runs where, and Git is optional.

In the CLI
:   `pacto delivery plan`

For agents
:   `pacto_delivery_operation_plan`

- [Delivery](how-pacto-works.md#stages-and-records)
- [OCIOps](why-pacto.md#ociops-the-registry-is-the-source-of-truth)

</section>
<section data-for="decide" data-kicker="Held for a person" markdown>

## A person decides

A change that would break a consumer, or that a check could not judge, waits for the teams it affects. They approve, reject or accept the unknown. The person who asked cannot approve their own change.

In the CLI
:   `pacto delivery approve`

For agents
:   Agents read the answer with `pacto_delivery_record_get`. No tool approves.

- [Why you were asked](integrations/kubernetes/delivery-operations.md#why-you-were-asked)

</section>
<section data-for="ask-to-see" data-kicker="Arrow" markdown>

## Asks the graph

Before anything moves, the change is read against the operational graph: the service, its consumers and the places each runs.

For agents
:   `pacto_fleet_neighborhood`

</section>
<section data-for="see-to-gate" data-kicker="Arrow" markdown>

## Who it affects

The graph hands the gate every consumer of the changed service, the range each accepts and whether it runs anywhere Pacto can see. A partial answer stays partial: a missing consumer means unknown.

</section>
<section data-for="gate-to-deliver" data-kicker="Arrow" data-tone="ok" markdown>

## Cleared

No consumer breaks and every check could judge the change. On an automatic level the Stage promotes it with no person asked.

- [The autonomy ladder](how-pacto-works.md#the-four-levels)

</section>
<section data-for="gate-to-decide" data-kicker="Arrow" data-tone="bad" markdown>

## Breaks or unknown

A consumer that does not accept the new version, or a check that answered Unknown, sends the change to a person. Unknown is reported as unknown and is never counted as safe.

- [What Unknown means](how-pacto-works.md#what-unknown-means)

</section>
</div>

Pacto runs on top of the platform you already run, or in platform mode when you have none.
