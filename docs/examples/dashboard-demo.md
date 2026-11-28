---
# The "Try the live demo" page is the fastest answer to "what is this?", so it
# outranks pages that merely mention a demo in passing.
search:
  boost: 3
---

# Try the live demo

This page opens the Pacto dashboard in your browser on a made-up fleet, then
asks the same questions of that fleet from a terminal.

Pacto and the demo contracts are compiled to WebAssembly, so the demo needs no
server and its data stays in the tab.

<a href="../../demo/#/fleet" class="md-button md-button--primary">Open the live dashboard demo →</a>

The first visit downloads about 4.7 MB; the browser keeps a copy afterwards.

![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-dark.png#only-dark)

## Step 1 of 3: Read the fleet

The overview opens on its answer to **Is anything wrong?** and says which
information is missing, because Pacto reports what it could not see. The
[fleet map](../fleet-map.md) and the attention list follow. Press **Take the
guided tour** in the strip at the top for a walk through the questions people ask about services they
did not build.

Then open `payments-service`. Its change analysis from `v1.2.1` to `v2.0.1`
removes the `/charges` API and shows which
[consumers](../glossary.md#consumer) the break reaches. `?fleet=3000` in the
address opens a generated fleet of that size.

## Step 2 of 3: Play the delivery story

Press **Play the delivery story** in the same strip. `pacto init` gives a
plain service a contract, a safe change ships on its own, a bad release rolls
back, a breaking change asks only the teams it would break and every step
reads back as a signed record. **Switch person** lets you act as an AI agent
or as a person to see who may decide what.

The delivery screens use recorded data and say "simulated". Records are signed
with a key made in your tab, and a reload starts over.

## Step 3 of 3: Ask the same questions from a terminal

The same fleet is committed to the repository, so these commands run offline
with the [Pacto CLI](../installation.md) from a clone:

```bash
git clone https://github.com/TrianaLab/pacto.git && cd pacto
```

### List the fleet and its state

--8<-- "examples/demo/generated/_beat-01.md"

`--target-state` adds what a platform observed about the running deployments,
from `examples/demo/fleet-targets.yaml`:

--8<-- "examples/demo/generated/_beat-02.md"

`Compliant` is backed by evidence, `NonCompliant` is a confirmed
contradiction, `Unknown` is evidence that never arrived and `NotEvaluated`
means nothing runs there.

### Find the reason behind a verdict

--8<-- "examples/demo/generated/_beat-03.md"

--8<-- "examples/demo/generated/_beat-04.md"

Missing evidence and an expired readiness assessment both count as Unknown.
`Coverage: 5/5 evaluated` makes the second verdict a conclusion.

### Check a change and who it affects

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

### Compare declared and observed dependencies

--8<-- "examples/demo/generated/_beat-10.md"

### Check what a provider promises

--8<-- "examples/demo/generated/_beat-13.md"

--8<-- "examples/demo/generated/_beat-14.md"

--8<-- "examples/demo/generated/_beat-15.md"

### Start a service from a golden path

--8<-- "examples/demo/generated/_beat-16.md"

--8<-- "examples/demo/generated/_beat-17.md"

A golden path never counts as a running service or as a consumer.

### Give an agent read-only tools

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

## Next

Write a contract of your own in the [Quickstart](../quickstart.md).
