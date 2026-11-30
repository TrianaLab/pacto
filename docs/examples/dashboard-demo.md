---
# The "Try the live demo" page is the fastest answer to "what is this?", so it
# outranks pages that merely mention a demo in passing.
search:
  boost: 3
---
# Try the live demo

See what Pacto tells you about a made-up fleet: who owns each service, what
runs where and which consumers a breaking change reaches. You install nothing.

Three steps run in your browser, then the same questions run from a terminal.
Each box says what to look at and which command answers it, so you know what
Pacto would tell you about your own services.

Start with the three steps in your browser:

```mermaid
flowchart LR
    %% caption: Three steps, all in your browser, then the same questions from a terminal.
    accTitle: The live demo in three steps
    accDescr: Read the fleet, play the delivery story, then ask the same questions from a terminal.
    fleet("Read the fleet"):::core --> story[["Play the delivery story"]]:::stage
    story --> term("Ask from a terminal"):::service
```

- The demo runs in your browser and its data stays in the tab.
- The overview answers **Is anything wrong?** first and names what Pacto could not see.
- `payments-service` shows which consumers the removal of its `/charges` API reaches.
- The delivery story plays a safe change, a rollback and a breaking change that asks only the teams it breaks.

<div class="pd-details" markdown>
<section data-for="fleet" data-kicker="Step 1 of 3" markdown>

## Step 1 of 3: Read the fleet

The demo runs in your browser as WebAssembly, so its data stays in the tab. The
first visit downloads about 4.7 MB.

![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-dark.png#only-dark)

The overview answers **Is anything wrong?** first and names what Pacto could
not see. The [fleet map](../fleet-map.md) and the attention list follow. Press
**Take the guided tour** in the strip at the top to walk through the questions
people ask about services they did not build.

Then open `payments-service`. Its change analysis from `v1.2.1` to `v2.0.1`
removes the `/charges` API and shows which
[consumers](../glossary.md#consumer) the break reaches. `?fleet=3000` in the
address opens a generated fleet of that size.

</section>
<section data-for="story" data-kicker="Step 2 of 3" markdown>

## Step 2 of 3: Play the delivery story

Press **Play the delivery story** in the same strip. `pacto init` gives a
plain service a contract, a safe change ships on its own, a bad release rolls
back, a breaking change asks only the teams it would break and every step
reads back as a signed record. **Switch person** lets you act as an AI agent
or as a person to see who may decide what.

The delivery screens use recorded data and say "simulated". A reload starts
over.

</section>
<section data-for="term" data-kicker="Step 3 of 3" markdown>

## Step 3 of 3: Ask the same questions from a terminal

The same fleet is committed to the repository, so these commands run offline
with the [Pacto CLI](../installation.md) from a clone:

```bash
git clone https://github.com/TrianaLab/pacto.git && cd pacto
```

</section>
</div>

The terminal step asks the same fleet these questions, offline from a clone of the repository:

```mermaid
flowchart TB
    %% caption: Each question the terminal step asks, with the command that answers it.
    accTitle: Questions the terminal answers
    accDescr: List the fleet, find the reason behind a verdict, check a change, compare declared and observed dependencies, check what a provider promises, start from a golden path and give an agent read-only tools.
    list("List the fleet"):::service --> why("Reason for a verdict"):::gate
    why --> change("Who a change affects"):::bad
    change --> obs("Declared and observed"):::unknown
    obs --> prov("Provider promises"):::service
    prov --> gp("Golden path"):::core
    gp --> mcp(["Read-only agent"]):::agent
```

- Each target reads `Compliant`, `NonCompliant`, `Unknown` or `NotEvaluated`, and missing evidence counts as Unknown.
- `pacto impact` grades every consumer of a change and names the ones it breaks.
- Observed traffic adds `audit-log`, a consumer no contract declares.
- Knowing where the services run turns the gate from `unverified` to `blocked`.
- An agent gets the same answers through read-only tools.

<div class="pd-details" markdown>
<section data-for="list" data-kicker="Terminal" markdown>

## List the fleet and its state

--8<-- "examples/demo/generated/_beat-01.md"

`--target-state` adds what a platform observed about the running deployments,
from `examples/demo/fleet-targets.yaml`:

--8<-- "examples/demo/generated/_beat-02.md"

`Compliant` is backed by evidence, `NonCompliant` is a confirmed
contradiction, `Unknown` is evidence that never arrived and `NotEvaluated`
means nothing runs there.

</section>
<section data-for="why" data-kicker="Terminal" markdown>

## Find the reason behind a verdict

--8<-- "examples/demo/generated/_beat-03.md"

--8<-- "examples/demo/generated/_beat-04.md"

Missing evidence and an expired readiness assessment both count as Unknown.
`Coverage: 5/5 evaluated` makes the second verdict a conclusion.

</section>
<section data-for="change" data-kicker="Terminal" markdown>

## Check a change and who it affects

--8<-- "examples/demo/generated/_beat-05.md"

--8<-- "examples/demo/generated/_beat-06.md"

--8<-- "examples/demo/generated/_beat-07.md"

`confidence=contractual` means the consumer declares the dependency in its own
contract, and `compat=incompatible` means 2.0.1 falls outside its declared
range. The gate is `unverified` and the command exits 2, because the bundles
say nothing about where anything runs.

Observed traffic adds `audit-log`, a consumer no contract declares:

--8<-- "examples/demo/generated/_beat-08.md"

Where the services run turns the gate from `unverified` to `blocked`:

--8<-- "examples/demo/generated/_beat-09.md"

</section>
<section data-for="obs" data-kicker="Terminal" markdown>

## Compare declared and observed dependencies

--8<-- "examples/demo/generated/_beat-10.md"

</section>
<section data-for="prov" data-kicker="Terminal" markdown>

## Check what a provider promises

--8<-- "examples/demo/generated/_beat-13.md"

--8<-- "examples/demo/generated/_beat-14.md"

--8<-- "examples/demo/generated/_beat-15.md"

</section>
<section data-for="gp" data-kicker="Terminal" markdown>

## Start a service from a golden path

--8<-- "examples/demo/generated/_beat-16.md"

--8<-- "examples/demo/generated/_beat-17.md"

A golden path never counts as a running service or as a consumer.

</section>
<section data-for="mcp" data-kicker="Terminal" markdown>

## Give an agent read-only tools

Point a person and an agent at one process:

```bash
pacto dashboard examples/demo/bundles --port 8899
pacto mcp examples/demo/pacto-dashboard --base-url http://127.0.0.1:8899
```

Serving a bundle drops its mutating operations unless you pass
`--allow-writes`:

```bash
pacto mcp examples/demo/bundles/payments-service/v2.1.0 --base-url http://127.0.0.1:1
```

[MCP integration](../mcp-integration.md) has the full wiring. To run the
whole stack on your machine, use the [Docker Compose demo](compose-demo.md).

</section>
</div>

## Try it

Open the demo and press **Take the guided tour** in the strip at the top:

<a href="../../demo/#/fleet" class="md-button md-button--primary">Open the live dashboard demo →</a>

## Next

Write a contract of your own in the [Quickstart](../quickstart.md).
