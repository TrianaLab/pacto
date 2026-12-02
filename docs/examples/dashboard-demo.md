---
# The three "Try it" pages are the fastest answer to "what is this?", so they
# outrank pages that merely mention a demo in passing.
search:
  boost: 3
---

# Live dashboard demo

The live demo follows one change an AI agent makes to a platform. You watch
Pacto refuse the change that breaks production, let the safe change through and
hand a database request to a person for production. It runs the Pacto dashboard
and the real Pacto engine, compiled to WebAssembly, in your browser. The demo
needs no server, and nothing you do leaves the tab.

<a href="../../demo/" class="md-button md-button--primary">Start the live demo →</a>
<a href="../../demo/#/fleet" class="md-button">Open the dashboard without the story</a>

The story takes about three minutes. The opening screen states the download
size the build measured, and the browser keeps a copy afterwards.

## How the story works

Each screen asks for one action, such as selecting an operation or opening a
proposal. The demo detects the action, confirms it and waits for you to press
**Next** when the result is worth reading. **Skip** performs the action for you.
**Back** and **Next**, the arrow keys and, on a phone, a swipe move between
screens. **Esc** leaves the story. The demo bar shows which act you are in.

The agent works for `alice@acme.io`. It has no chat window or panel: you see it
the way you would see it on your own platform, in the actor lines and in the
Audit log.

## Act 1: See

1. **The proposal.** The agent proposed payments-api 5.0.0. The contract view
   marks `POST /v1/refunds` as removed in 5.0.0, and the actor line says an
   agent proposed it for `alice@acme.io`. Select the operation.
2. **The callers.** The service page draws who calls payments-api.
   checkout-api accepts `^4.0` and support-portal accepts `^4.1`, and both
   called it in production. ledger-sync stays unknown because Pacto has no
   traffic data for it, and the page says how many sources answered. Unknown
   never counts as safe. Select a caller.

## Act 2: Gate

1. **The refusal.** Open the proposal from the banner on payments-api. Change
   analysis refuses it with one code, `DependencyRangeBroken`, names the two
   services that would break, gives the next command and states that nothing
   was applied. The Audit log card lists the proposal and the refusal.
2. **Why it was refused.** Select checkout-api's red mark. The drill shows the
   range checkout-api accepts on a version axis, the call Pacto saw in
   production, the digest that runs and who owns it. The shorter story leaves
   this screen out.
3. **The safe change.** The agent follows the next command and publishes
   payments-api 4.3.0, which marks the operation deprecated and keeps it.
   Select the new Audit log entry. The same drawing is clear: 4.3.0 breaks
   nobody, every owner is told and dev is the next Stage.

## Act 3: Deliver

1. **The request.** The agent asks for a database for refunds-worker through
   the platform's postgresql offering. Open the request from the Offerings
   page. It chose `size: small` from the fields the offering exposes, and the
   offering sets the rest.
2. **The approval.** Dev and staging applied on their own. Production waits
   for a person. The agent tried to approve it and was refused with
   `AgentsMayNotApprove`. Approve as `alice@acme.io`, and the Audit log records
   your approval.

## After the story

The last screen lists the three changes the story made and the platform's
counts. **Explore freely** removes the story and leaves the full dashboard with
the same data. **Replay the story** starts again, and **Install Pacto** opens the
[installation](../installation.md) page.

![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-dark.png#only-dark)

## Open one screen directly

Add `?frame=` to the demo address with a screen's name: `proposal`,
`callers`, `refused`, `why`, `published`, `request`, `approve` or `explore`.
For example, `demo/?frame=refused` opens the refusal. Add `&short=1` for the
shorter story. A reload reopens the screen you were on. Any address with a
dashboard route, such as `demo/#/fleet`, opens the dashboard with the whole
story already played and no story controls.

## What is simulated

The engine, the refusal codes, the drawings and the decisions are Pacto's own
code. Around them, the demo simulates four things:

- **The registry.** Contracts, proposals and Audit log entries live in memory
  in the tab. A reload rebuilds them, so it loses an approval you made.
- **The signing key.** The tab makes its own key, so nothing outside the tab
  can verify what it signs.
- **The clock.** The agent's first change is stamped a minute before you open
  the demo. The others are stamped when the story reaches them.
- **The sign-in.** You act as `alice@acme.io`. When the dashboard asks you to
  sign in, you can switch person to see who may decide what.

The checks on running services use recorded data.

To run Pacto for real, the [Docker Compose demo](compose-demo.md) runs the same
dashboard on your machine and the [Kubernetes demo](kubernetes-demo.md) runs
delivery on a local cluster. The [command-line walkthrough](demo-tour.md)
shows the same kind of facts in a terminal, and the [Quickstart](../quickstart.md) has
you write a contract of your own. To run the dashboard against your own
services, see [Dashboard container](../dashboard-docker.md).
