# Delivery

Pacto delivery decides which version of each service runs in each environment, asks a person only when it must and rolls back a version that fails its checks.

The first diagram shows the path a version takes through your environments and
the second shows what happens to one change on that path. Delivery is opt-in:
only with it does Pacto change what runs, and Flux or Argo CD still applies
every version.

A version moves from the registry to prod one Stage at a time:

```mermaid
flowchart LR
  %% caption: A version reaches prod one Stage at a time, and each arrow is a check.
  accTitle: Delivery through Stages
  accDescr: A signed version from the registry enters test. It is promoted to prod once it passed in test, and a person approves a promote that is risky.
  registry[("Registry")]:::registry -- "signed" --> test[["test"]]:::stage
  test -- "passed in test" --> prod[["prod"]]:::stage
  approver(["A person"]):::actor -- "approves" --> prod
```

- Each service in each environment is a Stage, and a Stage takes only signed versions.
- prod takes a version only after it passed in test.
- A Stage promotes on its own only once a person has raised it up the autonomy ladder.
- Agents can plan, ask for and cancel changes; only people approve.

<div class="pd-details" markdown>
<section data-for="registry" data-kicker="Source" markdown>

## What delivery needs

Your container registry holds contracts and versions. Contracts work anywhere, and the [runtime checks](../../runtime-conformance.md) work on Linux. Delivery, the part that moves versions, is opt-in and a separate install. It needs:

- Kubernetes 1.30 or later, with Flux or Argo CD.
- Your container registry, to hold contracts and versions.
- For signed records, and so for the two automatic levels, any OCI registry. Pacto checks whether it serves the OCI Referrers API (the feature that lets a registry list the files attached to an image) and otherwise writes each record as a write-once tag, as on GitHub's registry.
- For checks on error rates after a release, traces in [Mira](https://github.com/trianalab/mira), an OpenTelemetry trace store, or a check you call over HTTP. Without them Pacto still checks the contract.
- For a person to approve anything, a cluster that can tell how recently that person signed in to your company login. That works where you set the Kubernetes API server's flags yourself (tested on kind). EKS, GKE and AKS are not verified yet. Where it does not work, nobody can approve, so no Stage can move up the ladder. See [where approving works](delivery-identity.md#where-approving-works).

To set delivery up for a service, [pactify it](../../developers.md): give it a contract and connect it to delivery.

</section>
<section data-for="test" data-kicker="Stage" markdown>

## Stages and records

Each service in each environment is a **Stage**, and moving a Stage to a new version is promoting it. A Stage promotes on its own only once a person has raised it up [the autonomy ladder](../../autonomy.md). To try it, start a new service on observe, where Pacto moves nothing, or open the [live demo](../../examples/dashboard-demo.md).

**Every change that ends**, refusals included, can leave a signed [record](../../glossary.md#record) in your registry. The signature shows the record was not changed later. Anyone can check who asked for what, who approved and what each check said. Records are off until you turn on the [recorder](../../glossary.md#recorder), and they need a registry that serves [OCI Referrers](#what-delivery-needs) or takes write-once tags.

In the CLI
:   `pacto delivery status`

</section>
<section data-for="prod" data-kicker="Stage" markdown>

## prod

The last Stage. A version reaches it only after it passed in the Stage before it, here test. Words in links are defined in the [glossary](../../glossary.md).

- [Environments](delivery-environments.md)

</section>
<section data-for="approver" data-kicker="Person" markdown>

## Who may approve

AI agents can plan, ask for and cancel their own changes, and only people can approve. The person who asked cannot approve, and neither can the person an agent says it acts for (`--on-behalf-of`, which the agent claims and Pacto never checks). An agent that leaves it out hides who is behind it, so the two-person rule holds only for changes a person asks for directly or an agent asks for in their name.

A person approves with the sign-in they have, and the record names them. You can also [ask for a recent sign-in to decide](delivery-identity.md#a-recent-sign-in-to-decide). That needs a cluster that trusts your company login, untested on EKS, GKE and AKS; [where approving works](delivery-identity.md#where-approving-works) says how to check and what to do without it.

In the CLI
:   `pacto delivery approve`

For agents
:   There is no approve tool.

</section>
<section data-for="registry-to-test" data-kicker="Check" data-tone="gate" markdown>

## Signed

A Stage takes only a version published with `pacto publish`, Pacto's release command, and signed, which shows who published it.

- [Publishing](../../publishing.md)

</section>
<section data-for="test-to-prod" data-kicker="Check" data-tone="gate" markdown>

## Passed in test

prod names test as the Stage before it, so it takes a version only after its checks passed there. A breaking change for a consumer in prod waits for that consumer's team.

</section>
<section data-for="approver-to-prod" data-kicker="Arrow" markdown>

## Approves

A person approves a change that is risky or that a check could not judge. The record names who approved.

</section>
</div>

Each arrow in that path is one change, and every change takes the same steps:

```mermaid
flowchart LR
  %% caption: A person is asked only when a change is risky, and a version that fails after release rolls back once.
  accTitle: What happens to a change
  accDescr: A request is checked before it moves. A safe change is applied; a risky one waits for a person. After it applies it is checked again: it passes, rolls back once or freezes when there is nothing safe to go back to.
  request(["Request"]):::actor --> before{{"Checks before"}}:::gate
  before -->|safe| apply("Apply"):::external
  before -->|risky| person(["A person decides"]):::actor
  person -->|approved| apply
  apply --> after{{"Checks after"}}:::gate
  after -->|pass| done[["Done"]]:::stage
  after -->|fail| rolledback("Rolled back once"):::bad
  done -->|later fail| rolledback
  after -->|nothing safe to go back to| frozen{{"Frozen"}}:::gate
```

- A change no consumer would break goes ahead on its own on an automatic level.
- A risky change, or one a check could not judge, waits for a person.
- A check that fails after release rolls the version back once, even an hour later.
- With nothing safe to go back to, the Stage freezes and waits for a person.
- Each change can leave a signed record of who asked, who approved and what each check said.

<div class="pd-details" markdown>
<section data-for="request" data-kicker="Who asks" markdown>

## Where you follow it

A change is a request such as "run payments 2.4.0 in prod". A person, your build pipeline or an [AI agent](#who-may-approve) can ask for one, and every change takes the same path.

- **The dashboard**, the web page `pacto dashboard` starts, gains a Delivery tab once it knows who you are (you sign in, or run it on your own machine): the changes waiting for your team, what each environment runs, past changes with who asked and who approved, and the publishes Pacto refused.
- **The command line**: `pacto delivery status` shows where each Stage of a service stands and what you may ask for, `pacto delivery plan` what would happen before you ask, `pacto delivery history` what already did and `pacto delivery lifecycle` where one version went. `kubectl get pacto-delivery -A` lists every Stage, Operation and Approval; name a kind in full, such as `stages.delivery.pacto.trianalab.io`, where another tool also defines a Stage.
- **AI agents** get the same tools through `pacto mcp --delivery`. MCP is the common way AI agents call tools. There is no approve tool.

</section>
<section data-for="before" data-kicker="Check" markdown>

## What happens to a change

**Before it moves**, Pacto checks that this version was published with `pacto publish` and signed. It compares the new contract with the one running and looks at every service in that environment that uses this one.

In the CLI
:   `pacto delivery plan`

</section>
<section data-for="person" data-kicker="Person" markdown>

## A person decides

A person approves, rejects or accepts the unknown. Agents cannot approve; see [who may approve](#who-may-approve).

</section>
<section data-for="apply" data-kicker="Applier" markdown>

## Apply

[Flux](../../glossary.md#flux) does the actual switch from one version to the next, or Argo CD does it instead.

- [Appliers](delivery-reach.md)

</section>
<section data-for="after" data-kicker="Check" markdown>

## Checks after

**After Flux applies it**, Pacto checks that the running version does what its contract says. You can add health checks too, such as error rates from your monitoring. These checks keep running after release.

- [Health checks](delivery-health.md)

</section>
<section data-for="done" data-kicker="Result" markdown>

## Done

The Stage runs the new version. The change can leave a signed record of who asked, who approved and what each check said.

- [Signed records and history](delivery-records.md)

</section>
<section data-for="rolledback" data-kicker="Result" markdown>

## Rolled back once

The version that ran before is put back, whoever asked for the change. A failure of a version Pacto shipped with no person also costs the Stage one level: see [Step-down](../../autonomy.md#step-down-one-failure-costs-one-level). None of a Stage's last 50 failed versions is tried again there.

</section>
<section data-for="frozen" data-kicker="Result" markdown>

## Frozen

The Stage waits for a person to roll back or unfreeze it, from the dashboard or the command line.

</section>
<section data-for="before-to-apply" data-kicker="Arrow" data-tone="ok" markdown>

## Safe

No service that uses this one would break, so the change goes ahead on its own on an automatic [level](../../glossary.md#level).

</section>
<section data-for="before-to-person" data-kicker="Arrow" data-tone="bad" markdown>

## Who is asked and why

Each contract lists the services it depends on and the versions of each it accepts (its [consumer range](../../glossary.md#consumer-range)), for example "checkout accepts payments 2.x". That is how Pacto knows who a change can break. Say payments 3.0.0 removes a field and, in prod, checkout and orders still accept only payments 2.x: the change waits for the checkout and orders teams.

A breaking change that no contract depends on still waits for a person, who can [accept the unknown](#what-unknown-means), because a service without a contract may call it. A Stage whose every consumer has a contract can say so with `gates.impact.declaredConsumersOnly: true`.

Pacto also says what to update first. If checkout 1.9.0 accepts both payments 2.x and 3.0.0 and already passed in test, the plan says to ship it first; then only the orders team is asked. Pacto judges by declared version ranges, per consumer. Traffic shows which service calls which; Pacto has no view of the fields or endpoints each call uses. [Why you were asked](../../pactify-decide.md#why-you-were-asked) lists every case in which a change waits.

### What Unknown means

Every check answers Pass, Fail or Unknown. Unknown means Pacto could not see enough to say: too little monitoring data, a registry that did not answer, a breaking change that no contract depends on. An Unknown check holds the change for a person, who can reject it or accept the unknown. The record marks that check as accepted and names who accepted it.

</section>
<section data-for="person-to-apply" data-kicker="Arrow" markdown>

## Approved

The record names the person who approved, with the sign-in they used.

</section>
<section data-for="after-to-done" data-kicker="Arrow" data-tone="ok" markdown>

## Pass

The running version does what its contract and its health checks say.

</section>
<section data-for="after-to-rolledback" data-kicker="Arrow" data-tone="bad" markdown>

## Fail

A check after release fails, so Pacto rolls the version back once.

</section>
<section data-for="done-to-rolledback" data-kicker="Arrow" data-tone="bad" markdown>

## Later fail

The checks keep running, so a problem found an hour later still rolls the version back once.

</section>
<section data-for="after-to-frozen" data-kicker="Arrow" data-tone="gate" markdown>

## Nothing safe to go back to

The Stage freezes instead of rolling back when there is nothing safe to go back to, the rollback itself fails, someone chose the running version by hand (a rollback, or a promote during [auto-hold](../../glossary.md#auto-hold)) or someone else already took the name of the rollback Pacto raises.

</section>
</div>

??? note "Reference"

    - [Setup and gates](delivery-setup.md): install and Stages by hand
    - [Plan, propose and approve](delivery-operations.md): what moves first and who may do what
    - [Status, progress and lifecycle](delivery-status.md): where each Stage stands and why a version cannot move yet
    - [Health checks](delivery-health.md): monitoring, the suites a version ships and the calls a service makes
    - [Eval providers](delivery-evals.md): suite runners and their signed answers
    - [Approvals](delivery-identity.md): who may approve and the dashboard's delivery settings
    - [Agents](delivery-agents.md): the person an agent acts for and agents over the network
    - [Signed records and history](delivery-records.md): records, blame, undo and verification
    - [Record keys](delivery-record-keys.md): trust, key rotation and revocation
    - [Appliers](delivery-reach.md): Argo CD and Flux HelmRelease
    - [Several clusters](delivery-members.md): deliver through a member and follow Stages in other clusters
    - [Leave Pacto delivery](delivery-exit.md): turn delivery off or uninstall it and keep your services running
    - [Ladder reference](../../autonomy-reference.md): levels, proposals and blockers
    - [Publishing details](../../publishing.md) and the contract's [`publish` section](../../contract-reference/publish.md)
    - The [Kubernetes demo](../../examples/kubernetes-demo.md) runs all of it on your machine

## Try it

See where each Stage of a service stands and what you may ask for:

```bash
pacto delivery status --service payments
```

## Next

Plan, propose and approve your first change: [Plan, propose and approve](delivery-operations.md).
