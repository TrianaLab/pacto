---
# The three "Try it" pages are the fastest answer to "what is this?", so they
# outrank pages that merely mention a demo in passing.
search:
  boost: 3
---

# Live dashboard demo

The live demo follows one change from Home to production. You fix a service
that cannot take the platform's new PostgreSQL, publish the fix, watch it
reach the gate into production and approve it there, then find the signed
record in the Audit log. It runs the Pacto dashboard and the real Pacto engine,
compiled to WebAssembly, in your browser. The demo needs no server, and nothing
you do leaves the tab.

<a href="../../demo/?story" class="md-button md-button--primary">Start the live demo →</a>
<a href="../../demo/#/" class="md-button">Open the dashboard without the story</a>

The story takes about three minutes. The opening screen states the download
size the build measured, and the browser keeps a copy afterwards.

## How the story works

The story has five chapters. Each one scrolls a control into view, highlights
it and asks for one action. The demo detects the action, confirms it and waits
for you to press **Next**: you decide when to go on. **Skip** performs the
action for you. **Back** and **Next**, the arrow keys and, on a phone, a swipe
move between chapters. **Esc** leaves the story. The demo bar names the
chapter you are in.

You act as Alice, a person of team payments and of team payments-leads.

## The five chapters

1. **Fix.** Home lists what your team has to do. payments-service accepts
   postgresql `^16.0.0`, which excludes the platform's 17.0.0. Open its
   **Fix**: it shows the one contract line it changes and the range that fixes
   it.
2. **Publish.** Review the change in plain words, then publish
   payments-service 2.2.1, signed as you.
3. **Reach prod.** The promoter takes 2.2.1 through test and stops at the
   gate into prod, where a person of team payments-leads approves. 2.2.1
   replaces 2.2.0, which waited there before. The service page says when it
   waits; open the decision.
4. **Approve.** The decision says why it waits and lists the gates it passed.
   Approve it. You have 10 seconds to undo before the decision is signed.
5. **Audit log.** Open the Audit log from the decision: your approval and your
   publish of 2.2.1 are at the top, each with its signature.

## Show me how

The opening screen lists one short demo for each thing you do with Pacto. The
first is the long tour above. The others take three to six steps each, with
the same highlights and the same **Next**:

- **Ship a change through Delivery.** payments-service 2.2.0 waits at the gate
  into prod. Read why it waits, approve it, watch it reach prod and find your
  approval in the Audit log.
- **Offer something to teams.** As Pat of the platform team, open **Build** >
  **Offer something to teams** > **+ New offering**, pick queue under
  **Starters**, continue through what teams choose, where they can use it and
  who owns it, and publish it. Teams can request it in **Offerings** at once.
- **Request infrastructure.** Request PostgreSQL for settlement-reports, a
  payments service with no database yet. The request goes from Creating to
  Ready once test runs it, and the service then lists PostgreSQL under Data.
- **Add an environment.** As Pat, press **+** between test and prod on the main
  ladder in **Path to production**, name it staging and publish. Delivery then
  draws main as test, staging, prod.

**Show me how** on the main page of Home, Delivery, Offerings and Build opens
the demo for that area. `demo/?story=delivery`, `offer`, `request` or
`environment` opens one directly.

## After the story

The last screen lists what you changed and the platform's counts.
**Explore freely** removes the story and leaves the full dashboard with the
same data. **Replay the story** starts again, and **Install Pacto** opens the
[installation](../installation.md) page.

![The demo's Home page: Now with what is moving, at a gate and held, What Pacto did, then the dependency map grouped by domain beside Waiting for you](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's Home page: Now with what is moving, at a gate and held, What Pacto did, then the dependency map grouped by domain beside Waiting for you](../assets/screenshots/dashboard-overview-dark.png#only-dark)

## Open one chapter directly

Add `?frame=` to the demo address with a chapter's name: `fix`, `publish`,
`prod`, `approve`, `audit` or `explore`. For example, `demo/?frame=approve`
opens the decision. A chapter that needs the fix publishes it first, as you
would have. A reload reopens the chapter you were on. Any address with a
dashboard route, such as `demo/#/`, opens the dashboard with no story
controls.

## What is simulated

The engine, the refusal codes, the drawings and the decisions are Pacto's own
code. Around them, the demo simulates four things:

- **The registry.** Contracts, proposals and Audit log entries live in memory
  in the tab. A reload rebuilds them, so it loses an approval you made.
- **The signing key.** The tab makes its own key, so nothing outside the tab
  can verify what it signs.
- **The clock.** The promoter's steps are seconds apart, so a change reaches
  the gate into prod while you watch, and a requested resource is Ready a few
  seconds after you request it.
- **The sign-in.** You act as Alice, or as Pat in the platform demos. **Switch person**, in the user menu,
  shows who may decide what.

The checks on running services use recorded data.

To run Pacto for real, the [Docker Compose demo](compose-demo.md) runs the same
dashboard on your machine and the [Kubernetes demo](kubernetes-demo.md) runs
delivery on a local cluster. The [command-line walkthrough](demo-tour.md)
shows the same kind of facts in a terminal, and the [Quickstart](../quickstart.md) has
you write a contract of your own. To run the dashboard against your own
services, see [Dashboard container](../dashboard-docker.md).
