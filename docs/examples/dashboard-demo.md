---
# The "Try the demo" page is the fastest answer to "what is this?", so it
# outranks pages that merely mention a demo in passing.
search:
  boost: 3
---
# Try the demo

See what Pacto tells you about a fleet: who owns each service, what runs where
and which consumers a breaking change reaches.

Pick the demo that fits the time you have. The browser demo needs nothing
installed, the Docker Compose demo runs real containers on your laptop and the
Kubernetes demo ships a service through real Stages on a local cluster.

Three demos, from a browser tab to a cluster:

```mermaid
flowchart LR
    %% caption: Start in the browser; run real containers or a real cluster when you want more.
    accTitle: Three ways to try Pacto
    accDescr: Try the demo in your browser, run it on your laptop with Docker Compose, or run the delivery story on a local Kubernetes cluster.
    you(["You"]):::actor --> browser("In your browser"):::core
    you --> compose("Docker Compose"):::service
    you --> kube[["Kubernetes"]]:::stage
```

- The browser demo runs in the tab and keeps its data there.
- The Compose demo catches a call no contract declares and a container that serves nothing.
- The Kubernetes demo ships `payments` through Stages, rolls a bad release back and asks only the teams a breaking change breaks.

<div class="pd-details" markdown>
<section data-for="you" data-kicker="Start" markdown>

## Pick a demo

Every demo shows the same fleet questions. Start in the browser; the other two
take a few minutes to start.

</section>
<section data-for="browser" data-kicker="No install" markdown>

## In your browser

The live demo follows one change an AI agent makes to a platform. You watch
Pacto refuse the change that breaks production, let the safe change through and
hand a database request to a person for production. It runs the Pacto dashboard
and the real Pacto engine, compiled to WebAssembly, in your browser. The demo
needs no server, and nothing you do leaves the tab.

<a href="../../demo/" class="md-button md-button--primary">Start the live demo →</a>
<a href="../../demo/#/fleet" class="md-button">Open the dashboard without the story</a>

The story takes about three minutes. The opening screen states the download
size the build measured, and the browser keeps a copy afterwards.

### How the story works

Each screen asks for one action, such as selecting an operation or opening a
proposal. The demo detects the action, confirms it and waits for you to press
**Next** when the result is worth reading. **Skip** performs the action for you.
**Back** and **Next**, the arrow keys and, on a phone, a swipe move between
screens. **Esc** leaves the story. The demo bar shows which act you are in.

The agent works for `alice@acme.io`. It has no chat window or panel: you see it
the way you would see it on your own platform, in the actor lines and in the
Audit log.

### Act 1: See

1. **The proposal.** The agent proposed payments-api 5.0.0. The contract view
   marks `POST /v1/refunds` as removed in 5.0.0, and the actor line says an
   agent proposed it for `alice@acme.io`. Select the operation.
2. **The callers.** The service page draws who calls payments-api.
   checkout-api accepts `^4.0` and support-portal accepts `^4.1`, and both
   called it in production. ledger-sync stays unknown because Pacto has no
   traffic data for it, and the page says how many sources answered. Unknown
   never counts as safe. Select a caller.

### Act 2: Gate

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

### Act 3: Deliver

1. **The request.** The agent asks for a database for refunds-worker through
   the platform's postgresql offering. Open the request from the Offerings
   page. It chose `size: small` from the fields the offering exposes, and the
   offering sets the rest.
2. **The approval.** Dev and staging applied on their own. Production waits
   for a person. The agent tried to approve it and was refused with
   `AgentsMayNotApprove`. Approve as `alice@acme.io`, and the Audit log records
   your approval.

### After the story

The last screen lists the three changes the story made and the platform's
counts. **Explore freely** removes the story and leaves the full dashboard with
the same data. **Replay the story** starts again, and **Install Pacto** opens the
[installation](../integrations/kubernetes/installation.md) page.

![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-light.png#only-light)
![The demo's fleet overview: "Is anything wrong?" answered yes, the declared ↔ observed match and contract completeness tiles, then the fleet map with the attention list beside it](../assets/screenshots/dashboard-overview-dark.png#only-dark)

</section>
<section data-for="compose" data-kicker="Your laptop" markdown>

## Docker Compose

You need Docker Compose 2.34 or newer, the release that added `-f oci://`,
and no login. Resolve the release to
its digest and run that digest:

```sh
DEMO=$(docker manifest inspect -v ghcr.io/trianalab/pacto/demo:4.6.1 \
  | sed -n 's/.*"digest": "\(sha256:[a-f0-9]*\)".*/\1/p' | head -1)
docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" \
  -p pacto-demo up -d --wait -y
```

Open <http://localhost:8080/#/fleet>. The fleet map shows `checkout` calling
`payments` with no contract declaring it, so a change to `payments` could
break `checkout` with no one warned. Within a minute `inventory` shows
`INTERFACE_ABSENT`: its container is up but nothing listens on its API port,
and only [`pacto agent`](../runtime-conformance.md#watch-a-host-with-pacto-agent) sees that. `--pull never` reruns
it offline, a second project name runs another version beside it and
`down -v` removes everything:

```sh
docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" \
  -p pacto-demo-next up -d --wait -y --pull never
docker compose -p pacto-demo down -v
```

Give your agent the same fleet over stdio:

```sh
docker compose -p pacto-demo exec -T dashboard pacto mcp --fleet --local "" \
  --oci oci://registry:5000/demo/checkout --oci oci://registry:5000/demo/orders \
  --oci oci://registry:5000/demo/inventory --evidence-url http://evidence:8686 \
  --stats-read-registry registry:5000/demo/pacto-stats
```

</section>
<section data-for="kube" data-kicker="A local cluster" markdown>

## Kubernetes

From a clone, with Docker, kind, kubectl, Helm, Go, Node, oras, cosign, jq
and openssl:

```sh
make e2e-delivery-demo-up      # about 20 minutes
make e2e-delivery-demo-story   # about 8 minutes, checks every step
make e2e-delivery-demo-down
```

Open <http://127.0.0.1:3300> and sign in through Dex as `carol@example.com`
(password `password`), the team asked about `payments` 3.0.0. Every step reads
back as a signed record that `pacto delivery record verify` checks.

</section>
</div>

The browser demo's last step asks the same fleet questions from a terminal:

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

- Missing evidence counts as Unknown, never as fine.
- `pacto impact` grades every consumer of a change and names the ones it breaks.
- Knowing where services run turns the gate from `unverified` to `blocked`.

<div class="pd-details" markdown>
<section data-for="list" data-kicker="Terminal" markdown>

## Ask the same questions from a terminal { #step-3-of-3-ask-the-same-questions-from-a-terminal }

The fleet is committed to the repository, so these commands run offline from a
clone:

```bash
git clone https://github.com/TrianaLab/pacto.git && cd pacto
```

--8<-- "examples/demo/generated/_beat-01.md"

--8<-- "examples/demo/generated/_beat-02.md"

</section>
<section data-for="why" data-kicker="Terminal" markdown>

## Find the reason behind a verdict

--8<-- "examples/demo/generated/_beat-03.md"

--8<-- "examples/demo/generated/_beat-04.md"

</section>
<section data-for="change" data-kicker="Terminal" markdown>

## Check a change and who it affects

--8<-- "examples/demo/generated/_beat-05.md"

--8<-- "examples/demo/generated/_beat-06.md"

--8<-- "examples/demo/generated/_beat-07.md"

Observed traffic adds `audit-log`, a consumer no contract declares:

--8<-- "examples/demo/generated/_beat-08.md"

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

</section>
<section data-for="mcp" data-kicker="Terminal" markdown>

## Give an agent read-only tools

```bash
pacto dashboard examples/demo/bundles --port 8899
pacto mcp examples/demo/pacto-dashboard --base-url http://127.0.0.1:8899 --allow-self-api
```

`--allow-self-api` opts in to the dashboard's API as one tool per operation:
Pacto otherwise serves its own API as curated tools.

Serving a bundle drops its mutating operations unless you pass
`--allow-writes`:

```bash
pacto mcp examples/demo/bundles/payments-service/v2.1.0 --base-url http://127.0.0.1:1
```

</section>
</div>

## Try it

=== "Browser"

    Open the demo and press **Take the guided tour**:

    <a href="../../demo/#/fleet" class="md-button md-button--primary">Open the live dashboard demo →</a>

=== "Docker Compose"

    ```sh
    DEMO=$(docker manifest inspect -v ghcr.io/trianalab/pacto/demo:4.6.1 \
      | sed -n 's/.*"digest": "\(sha256:[a-f0-9]*\)".*/\1/p' | head -1)
    docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" -p pacto-demo up -d --wait -y
    ```

=== "Kubernetes"

    ```sh
    make e2e-delivery-demo-up && make e2e-delivery-demo-story
    ```

## Next

Write a contract of your own in the [Quickstart](../quickstart.md).
