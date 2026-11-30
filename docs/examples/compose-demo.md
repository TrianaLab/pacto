---
# Same boost as examples/dashboard-demo.md: a demo answers "what is this?".
search:
  boost: 3
---
# Runnable demo (Docker Compose)

Watch Pacto catch real problems on real containers on your laptop, with one
command and no cluster: a call no contract declares, a declared call that never
happens and a service that says it is up but serves nothing.

The first diagram shows what the demo catches and the second shows what runs.
Each finding is one you would want to know about before a change ships. The
demo runs no delivery; the [Kubernetes demo](kubernetes-demo.md) does.

Four services, three calls and one silent container:

```mermaid
flowchart LR
    %% caption: Two calls where the contracts and the traffic disagree, and one service that serves nothing.
    accTitle: What the demo catches
    accDescr: orders calls checkout as declared. orders declares a call to payments that never happens. checkout calls payments with no declaration. inventory is up and serves nothing.
    orders("orders"):::service -->|"declared and seen"| checkout("checkout"):::service
    orders -.->|"declared, never seen"| payments("payments"):::service
    checkout ==>|"seen, never declared"| payments
    inventory("inventory<br/>up, serves nothing"):::bad
```

- A call the contract declares and the traces show is matched.
- A declared call no trace shows may be dormant or unseen in the window.
- A call no contract declares is a shadow dependency: a change to `payments` could break `checkout` with no one warned.
- `inventory` is up but serves nothing on its API port, and only the kernel view of `pacto agent` finds it.

One command starts the stack that finds all of this:

```mermaid
flowchart LR
    %% caption: One command starts the stack; the dashboard and your agent read the same registry.
    accTitle: The demo stack
    accDescr: docker compose up starts the stack. The demo registry and the inferred contracts feed the dashboard, and your agent reads the same fleet over MCP.
    run("compose up"):::core --> dash("Dashboard"):::core
    reg[("Demo registry")]:::registry --> dash
    inferred("Inferred contracts"):::unknown --> reg
    dash -- "MCP" --> mcp(["Your agent"]):::agent
```

- You need only Docker Compose 2.34 or newer and no login.
- The dashboard opens on <http://localhost:8080/#/fleet>.
- The registry holds the contracts, the signed target snapshots and the evidence.
- Your agent reads the same fleet over MCP that the dashboard shows.

<div class="pd-details" markdown>
<section data-for="orders" data-kicker="Service" markdown>

## orders

`orders` calls `checkout`, and its contract accepts `checkout` `^1.0.0`. When
`checkout` 1.1.0 drops a path, Pacto lists `orders` as the consumer the change
affects.

- [See what CI sees](#see-what-ci-sees)

</section>
<section data-for="checkout" data-kicker="Service" markdown>

## checkout { #try-the-cli-in-the-demo }

`checkout` has two published revisions, and 1.1.0 drops an API path 1.0.0 exposed.

The dashboard container has the Pacto CLI, so these commands run inside it.

Ask which version `checkout` 1.1.0 should have been. It drops a path 1.0.0
served, so Pacto answers `Required bump: major` (and exits non-zero, as a CI
step would):

```sh
docker compose -p pacto-demo exec dashboard pacto diff \
  oci://registry:5000/demo/checkout:1.0.0 oci://registry:5000/demo/checkout:1.1.0
```

Pactify a plain `checkout` that has only a Dockerfile. `--plan` shows the
contract `pacto init` would write and changes nothing:

```sh
docker compose -p pacto-demo exec dashboard sh -c \
  'mkdir -p /tmp/checkout && printf "FROM nginx:1.27\nEXPOSE 8080\n" >/tmp/checkout/Dockerfile &&
   pacto init --plan --owner commerce /tmp/checkout'
```

Total the run records behind the Metrics page:

```sh
docker compose -p pacto-demo exec -e PACTO_STATS_REGISTRY=registry:5000/demo/pacto-stats \
  dashboard pacto stats
```

### See what CI sees

The `targets` service publishes a signed target snapshot of the demo cluster
to `registry:5000/demo/pacto-targets` every 5 minutes, as the operator
does on Kubernetes. `pacto impact` finds it from the provider ref and needs no
kubeconfig:

```sh
docker compose -p pacto-demo exec dashboard pacto impact \
  oci://registry:5000/demo/checkout:1.0.0 oci://registry:5000/demo/checkout:1.1.0
```

With no trust file the Targets line says `unverified`, so the answer stays
partial and the BREAKING change exits 2. To verify the snapshot, copy the
public key the service wrote and trust it for the demo cluster only. A bare
PEM trusts every cluster, so Pacto reads it as unscoped and partial:

```sh
docker compose -p pacto-demo cp targets:/home/pacto/targets/compose-targets.key.pub.pem .
{ echo 'keys:'; echo '  - name: compose-targets'
  echo '    streams: ["compose-demo-0000-0000-0000-000000000001/*/*"]'
  echo '    publicKey: |'; sed 's/^/      /' compose-targets.key.pub.pem; } >trust.yaml
docker compose -p pacto-demo cp trust.yaml dashboard:/tmp/trust.yaml
docker compose -p pacto-demo exec dashboard pacto impact --delivery-trust /tmp/trust.yaml \
  oci://registry:5000/demo/checkout:1.0.0 oci://registry:5000/demo/checkout:1.1.0
```

```text
Registry: registry:5000/demo (found registry:5000/demo/pacto-targets, 1 cluster read)
Targets: registry:5000/demo/pacto-targets@sha256:1be6... (cluster compose-, asOf 0m, complete, signed by compose-targets (publisher key:a59f...))
Affected consumers (1):
  orders                       direct     ...   compat=compatible   owner=commerce
...
Release gate: unverified
```

`orders` runs and its range `^1.0.0` accepts 1.1.0, so the gate stays
unverified (exit 2) until someone checks that `orders` does not call the
removed path. [CI](../ci.md) shows the same check in a pipeline.

</section>
<section data-for="payments" data-kicker="Service" markdown>

## payments

`payments` reaches the fleet as signed evidence from a pretend remote
environment. An [Evidence Server](../glossary.md#evidence-server) holds that
evidence, and the registry stores every accepted report.

</section>
<section data-for="inventory" data-kicker="Live check" markdown>

## inventory { #the-live-runtime-check }

`inventory` is the live part. Its container is running and labelled with its
contract and the port its API is bound to (`dev.pacto.contract`,
`dev.pacto.bind.api=8080`), but nothing in it listens there. The `agent` service
runs [`pacto agent`](../runtime-agent.md) with `--sink evidence --docker`: it
reads those labels, watches every container's TCP sockets with eBPF, and sends
what it sees, signed with its own key, to the Evidence Server. About half a
minute after start, `inventory` shows `INTERFACE_ABSENT` on `api`, seen by
`pacto-agent+ebpf` (the kernel). Docker reports only that the container is
up, so the kernel view is what finds this.

The agent needs more access than the rest of the demo: a privileged container in
the host's PID and cgroup namespaces, running as root, with the Docker socket
and `/sys/fs/cgroup` mounted. Those two paths are the only host paths the demo
mounts. On Linux that means kernel 5.8 or later with BTF and cgroup v2. On
Docker Desktop (macOS and Windows) the "host" is Docker's own Linux VM. On macOS
its current kernel ships BTF and cgroup v2. Where the kernel cannot load the
program, the agent says so in `docker compose -p pacto-demo logs agent` and
`inventory` stays without that finding; everything else works unchanged.

</section>
<section data-for="orders-to-checkout" data-kicker="Arrow" data-tone="ok" markdown>

## Declared and seen

The contract of `orders` declares this call and the recorded traces show it.
The fleet map draws it as matched.

</section>
<section data-for="orders-to-payments" data-kicker="Arrow" data-tone="unknown" markdown>

## Declared, never seen

The contract of `orders` declares a call to `payments` that no trace shows.
The call may be dormant, or unseen in the window the traces cover.

</section>
<section data-for="checkout-to-payments" data-kicker="Arrow" data-tone="bad" markdown>

## Seen, never declared

The traces show `checkout` calling `payments`, and no contract declares it.
This is a shadow dependency: a change to `payments` could break `checkout`
with no one warned.

</section>
<section data-for="run" data-kicker="Start" markdown>

## Run it

You need only [Docker Compose](https://docs.docker.com/compose/) 2.34 or
newer, the release that added `-f oci://…`. The demo's registry is public, so
no login is needed. Resolve the release to the digest it published, then run
that digest:

```sh
DEMO=$(docker manifest inspect -v ghcr.io/trianalab/pacto/demo:4.6.1 \
  | sed -n 's/.*"digest": "\(sha256:[a-f0-9]*\)".*/\1/p' | head -1)

docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" \
  -p pacto-demo up -d --wait -y
```

`-p pacto-demo` names the project, so `docker compose -p pacto-demo ps`,
`logs`, `stop`, `start` and `down -v` address the stack by name. `-y` answers
yes to the question Compose asks before it runs a stack fetched from a
registry.

Then open <http://localhost:8080/#/fleet>.

### Ports

`8080` (dashboard), `8686` (Evidence Server) and `5051` (the demo's registry).
Override with `PACTO_DEMO_DASHBOARD_PORT`, `PACTO_DEMO_EVIDENCE_PORT` and
`PACTO_DEMO_REGISTRY_PORT`:

```sh
PACTO_DEMO_DASHBOARD_PORT=8081 PACTO_DEMO_EVIDENCE_PORT=8687 \
PACTO_DEMO_REGISTRY_PORT=5052 \
  docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" \
    -p pacto-demo-next up -d --wait -y
```

Both projects run at once, and `down -v` on one leaves the other untouched.

### Offline

The service images are pulled once and cached by Docker, so `--pull never` runs
the demo without reaching for them again:

```sh
docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" \
  -p pacto-demo up -d --wait -y --pull never
```

Creating the project reads the artifact from the registry, once. After that
`stop`, `start`, `restart`, `logs` and `down -v` work by project name with no
network beyond the stack's own.

Evidence lives in the registry, as an OCI 1.1 referrer of the contract
revision it reports on, so `docker compose -p pacto-demo down -v` removes the
evidence with the registry volume.

</section>
<section data-for="dash" data-kicker="Dashboard" markdown>

## What you get

To run the dashboard against your own services, see
[Dashboard container](../dashboard-docker.md).

`checkout` has two published revisions, and 1.1.0 drops an API path 1.0.0
exposed. `payments` reaches the fleet as signed evidence from a remote
environment. The observed calls come from a recorded trace file. Follow the
graph from `orders` to `checkout`, open a revision to read its contract and
compare `checkout` 1.0.0 with 1.1.0 to see a change analysed.

The Metrics page totals the run records the demo's seed published to its own
registry, as unsigned statistics: diffs, impact checks and publishes.
[Measure what Pacto does](../measure-what-pacto-does.md) explains recording.

</section>
<section data-for="reg" data-kicker="Registry" markdown>

## Demo registry

A registry holds the published contracts, the signed target snapshots and the
evidence. `pacto agent` watches every container's network connections and
sends what it sees to the Evidence Server.

</section>
<section data-for="inferred" data-kicker="Unknown" markdown>

## See an inferred contract

The `inferred` service publishes the [inferred contract](../inferred-contracts.md)
of every external system the demo knows to
`registry:5000/demo/pacto-inferred/<identity>` every 5 minutes, as the
operator does once `registry` is set. A Compose-only contract, `card-payments`,
pins `stripe`'s inferred contract with `^0.0.1`, and that range stays
`unknown`:

```sh
docker compose -p pacto-demo exec inferred pacto fleet get external:stripe \
  --local /demo/inferred/card-payments \
  --oci oci://registry:5000/demo/pacto-inferred/stripe --output-format json \
  | jq '.external.provider.rangeStatus,.external.provider.rangeReason'
```

```text
"unknown"
"INFERRED_PROVIDER"
```

</section>
<section data-for="mcp" data-kicker="Agent" markdown>

## Connect an agent

[`pacto mcp`](../mcp-integration.md) serves the demo's fleet to an agent over
stdio. Run it in the dashboard container, so it reads the registry and the
Evidence Server at the addresses the dashboard reads them:

```sh
docker compose -p pacto-demo exec -T dashboard pacto mcp --fleet --local "" \
  --oci oci://registry:5000/demo/checkout --oci oci://registry:5000/demo/orders \
  --oci oci://registry:5000/demo/inventory --evidence-url http://evidence:8686 \
  --stats-read-registry registry:5000/demo/pacto-stats
```

Give that command to your agent as a stdio MCP server. `--local ""` keeps the
container's working directory out of the fleet, and `--stats-read-registry`
gives `pacto_stats` the run records the Metrics page totals. The agent's first call can be
`pacto_capabilities`: it lists the modes, tools and caller this server serves.

</section>
<section data-for="dash-to-mcp" data-kicker="Arrow" markdown>

## MCP

Your agent reads the same fleet the dashboard shows, over stdio, with
`pacto mcp --fleet`.

</section>
</div>

## Try it

Resolve the demo release to its digest and start the stack, then open <http://localhost:8080/#/fleet>:

```sh
DEMO=$(docker manifest inspect -v ghcr.io/trianalab/pacto/demo:4.6.1 \
  | sed -n 's/.*"digest": "\(sha256:[a-f0-9]*\)".*/\1/p' | head -1)
docker compose -f "oci://ghcr.io/trianalab/pacto/demo@$DEMO" -p pacto-demo up -d --wait -y
```

## Next

Write a contract of your own in the [Quickstart](../quickstart.md).
