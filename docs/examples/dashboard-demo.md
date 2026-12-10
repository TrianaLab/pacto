---
# The three "Try it" pages are the fastest answer to "what is this?", so they
# outrank pages that merely mention a demo in passing.
search:
  boost: 3
---

# Live dashboard demo

This page runs the Pacto dashboard, Pacto's web page, in your browser. Pacto
and a set of demo contracts are compiled to WebAssembly, a format browsers run
directly. The demo needs no server, and all its data stays in the tab.

<a href="../../demo/#/" class="md-button md-button--primary">Open the live dashboard demo →</a>

The first visit downloads about 4.7 MB (19.3 MB unpacked). On a slow
connection give it a moment. The browser keeps a copy afterwards.

![The demo's Home page: Now with what is moving, at a gate and held, What Pacto did for you, then the dependency map grouped by domain beside Waiting for you](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's Home page: Now with what is moving, at a gate and held, What Pacto did for you, then the dependency map grouped by domain beside Waiting for you](../assets/screenshots/dashboard-overview-dark.png#only-dark)

The sidebar lists **Home**, with what needs attention, then **Build**,
**Offerings**, **Delivery** and **Metrics**, and at its foot **Data sources**,
**Audit log** and **Settings**. Its top button, or the `[` key, folds it to
icons, and a wide screen remembers the choice. On a phone, the menu button
opens the same list.

![The dashboard sidebar: Home with its attention count, then Build, Offerings, Delivery and Metrics, and at its foot Data sources with how many answered, Audit log and Settings](../assets/screenshots/dashboard-sidebar-light.png#only-light)
![The dashboard sidebar: Home with its attention count, then Build, Offerings, Delivery and Metrics, and at its foot Data sources with how many answered, Audit log and Settings](../assets/screenshots/dashboard-sidebar-dark.png#only-dark)

## Guided tours

Two tours walk the demo for you, and nothing starts until you press a button.
The buttons sit in the **Start here** strip at the top of the page. Once you
press **Got it** there, they move to a **Demo** strip in the same place, which
**Hide** removes for the rest of the tab.

- **Take the guided tour** asks about thirty questions about the fleet and
  opens the page that answers each one: what needs you, what runs and what
  state `payments-service` is in, who a change to it would break, what happens
  if `redis` goes down or `postgresql` is removed, why a policy answer is
  partial, whether a release regressed, who owns a service and when its
  changes reached a Stage, who signed an offering and whether it is
  available, and how a workload with no contract is declared.
- **Play the delivery story** plays the payments story in your tab, as
  pay-agent, an AI agent that may propose changes but not decide them. You
  read the contract `pacto init` wrote for fraud, propose the breaking
  payments 3.0.0 from its Stage page, update a caller first, press **Switch
  person** to decide as Carol of team orders, accept a check Pacto cannot
  judge, roll the change back and see autonomy earned one level at a time.
  The story starts from the world the tab loaded: if you already changed
  something, the page reloads first.

Some steps point at something to read, so you press **Continue**. The others
ask you to do one thing: type in a search box, pick a revision, press a button
such as **Promote**, **Request approval** or **Confirm placement**. The tour
moves on once you do it, and **Skip step** does it for you. **Back** returns to
the previous step, and **Escape** leaves the tour on the page you reached.

## What to look at

- **Fleet overview**: forty-five made-up services and who calls whom: the
  services of the [CLI tour](demo-tour.md), two from a partner registry (a
  second domain) and the services of the delivery story. The tour's golden path is listed apart, under Golden paths. The page opens on its answer to **Is anything wrong?**
  and says some of the information is missing. The
  [fleet map](../fleet-map.md) and the attention list follow; posture,
  ownership and data sources stay open below them. `?scale=services:3000` in
  the address grows the story by that many generated services, up to 10000. Pacto always reports what it could not see.
- **One service's dependency graph**: `payments-service` has six published
  versions. The graph shows which services call it and what a change would
  reach.
- **Change analysis**: the `v1.2.1 → v2.0.1` step removes the `/charges` API
  and shows which [consumers](../glossary.md#consumer) the break reaches.
- **Promises, schedules and environments**: `inventory-service` retires one
  interface past its sunset and one before it, and each consumer shows whether
  it gets the guarantees it requires: met, refused or not verified. Change
  analysis from 2.1.0 to 3.0.0 lists the consumers it refuses, and the
  operational graph marks the refused edges. `storefront-web` 1.2.0 checks three
  environments: one passes, one fails at a line of its values file and one is
  not verified. The guided tour stops on `inventory-service`.
- **Delivery, simulated**: press **Play the delivery story**. The ladders
  draw each service's environments in promotion order, **Needs you** lists the
  decisions that wait for a person and every step reads back as a signed
  record (see below). The demo signs you in as Alice of team payments.
  **Switch person**, at the foot of the sidebar, acts as the AI agent
  pay-agent or as Carol of team orders, to see who may decide what; `?as=`
  in the address picks one at load.

The demo includes two oddities on purpose. `platform-app-config` appears
twice because two different services share that name, and Pacto tells services
apart by more than their name. One
history shows a gap and one record is signed by a key nobody trusts, so you
can see how Pacto reports them.

## Metrics

**Metrics**, in the sidebar, draws the [run records](../run-record-reference.md)
in a stats repository as charts: headline tiles for breaking changes caught,
release gates and lead time to production, then charts of what Pacto stopped,
gate outcomes, delivery health by environment, lead time by environment and
coverage over time. Each chart has a table view, and every count is labelled
unsigned statistics and linked to the records behind it. In the demo it shows
about 90 days of generated run records that follow the payments story; [Measure what Pacto does](../measure-what-pacto-does.md)
explains how to record your own.

![The Metrics page with the demo's run records: what Pacto caught over time, labelled unsigned statistics](../assets/screenshots/dashboard-metrics-light.png#only-light)
![The Metrics page with the demo's run records: what Pacto caught over time, labelled unsigned statistics](../assets/screenshots/dashboard-metrics-dark.png#only-dark)

## What the delivery story shows

The delivery screens play the payments story, the scenario every demo shares.

![The Stages page: the ladders draw each service's environments in order, with what runs, what waits and the gates on each step](../assets/screenshots/dashboard-delivery-stages-light.png#only-light)
![The Stages page: the ladders draw each service's environments in order, with what runs, what waits and the gates on each step](../assets/screenshots/dashboard-delivery-stages-dark.png#only-dark)

Before the tour starts, the tab has already played its first steps, so the
screens show:

- **A new service that only watches.** `pacto init` wrote fraud's contract,
  and its Stages start on observe, the lowest level of the
  [autonomy ladder](../autonomy.md). GitOps shipped fraud 1.0.0 to test.
  Pacto moved nothing and noted it would have shipped it with nobody
  involved. That one verified version earns a proposal to move test up to
  advise: the demo sets the Stage to propose after one version, where the
  default is 10. **Raise to advise** on its Stage page opens the raise, and only a person on team risk
  may answer it. Nobody in the demo is on team risk, so it stays a proposal.
- **A step down after a failure.** payments 2.4.0 shipped to prod with nobody
  involved and failed its health check, so Pacto rolled it back and stepped
  the Stage down one level, to auto for non-breaking changes. Lowering a level
  needs no approval. payments in test stepped down the same way when 2.4.2
  failed.
- **A version that names no prod environment.** payments 2.4.1 is the first
  version to declare [environments](../contract-reference/environments.md#environments-and-stages),
  and it declares only test. It shipped to test, but its promote to prod
  waited for team payments, and Alice rejected it. 2.4.2 declares every
  environment, and its values pass the same check.
- **A caller with no contract.** ledger-export runs in test with no contract
  and calls payments. So the breaking payments 3.0.0 waited in test until
  Alice accepted that unknown, and the Autonomy tab lists the missing
  contract as one thing that keeps payments in test from autonomous.
- **An agent with a signed eval.** pay-agent, the AI agent, is a service like
  any other: its contract ships its eval suite as a check. Its test Stage ran
  the suite through a runner that signs its count. 1.0.0 passed 2 of 2.
  1.1.0 passed 1 of 2, so it rolled back and test stepped down. The
  **Checks** on the change page say who ran the suite and signed the result.
- **A re-check after release.** Pacto ran the checks again on each version
  that shipped verified, so its Stage reads watched. Once a Stage moves to a
  newer version, it reads not re-checked until the next re-check.
- **A frozen Stage with a held promote.** checkout in prod-us is frozen and
  advises, so its promote of 1.9.0 waits for a person of team checkout and,
  once approved, still waits until someone unfreezes the Stage.
- **A Stage that is not ready.** audit-log's candidate OCIRepository names no
  publisher to verify, so its Stage never promotes and says what to set.

## Limitations

The checks on running services and the delivery screens use recorded data, and every delivery screen says "simulated". The
plans, checks and history do come from Pacto's own code. Records are signed
with a key made in your tab, so nothing outside it can check them, and a
reload starts over. The eval runner is a stand-in in the tab whose key anyone
can derive, so its signature proves nothing outside the demo. On the
Autonomy tab, the share of services with a contract counts only the fleet
demo's services.

To run Pacto for real, the [Docker Compose demo](compose-demo.md) runs the same
dashboard on your machine and the [Kubernetes demo](kubernetes-demo.md) runs
delivery on a local cluster. The [guided tour](demo-tour.md) shows the same
facts from the command line, and the [Quickstart](../quickstart.md) has you
write a contract of your own. To run the dashboard against your own services,
see [Dashboard container](../dashboard-docker.md).
