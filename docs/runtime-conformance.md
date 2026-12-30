# Runtime conformance

Check that a running service really serves the ports and reaches the services
its contract declares, on a laptop, in a CI job, on a Docker host or on every
Kubernetes node.

A health check can pass while nothing listens on the port callers use. Pacto
watches what the service does on the network and names each gap against the
contract, with the same finding codes the operator and the dashboard report.
You need no SDK, no sidecar and no change to service code.

Pick one of three ways to run the same watcher; select a box for how each one
works:

```mermaid
flowchart LR
    %% caption: Three ways feed one kernel watcher, and every check ends kept, broken or don't know.
    accTitle: Runtime conformance
    accDescr: pacto run wraps one command, pacto agent watches a host and the node agent runs on every Kubernetes node. All three feed the same kernel watcher, which needs a recent Linux kernel. Every check ends kept, broken or don't know, and some fields stay unverified off Kubernetes.
    subgraph ways["Three ways in"]
        run("pacto run"):::core
        agent("pacto agent"):::core
        node("Node agent"):::cluster
    end
    ways --> watcher("Kernel watcher"):::core
    svc("Your service"):::service --> watcher
    req{{"Requirements"}}:::gate -.-> watcher
    svc ~~~ req
    watcher --> verdict{{"Verdict"}}:::gate
    verdict -.-> offk8s("Off Kubernetes"):::unknown
```

- `pacto run` wraps one command, `pacto agent` watches a host and the node agent runs on every Kubernetes node.
- All three run the same watcher and the same checks.
- Every check ends kept, broken or don't know, and don't know never counts as kept.
- Off Kubernetes some contract fields stay unverified, and the Off Kubernetes box lists which.

<div class="pd-details" markdown>
<section data-for="run" data-kicker="One command" markdown>

## Run a command under Pacto

`pacto run` starts your command, watches it while it runs and tells you
whether it kept its contract. Use it on a laptop or in a CI job:

```bash
pacto run --contract ./payments --bind api=8080 --dep postgres=127.0.0.1:5432 \
  --fail-on noncompliant -- ./payments-server --port 8080
```

`--bind` maps a contract interface to a port and `--dep` a dependency to an
address; a name the contract does not declare is rejected before the command
starts. Every 10 seconds (`--interval`) Pacto prints a round to stderr, and a
final round when the command exits:

```text
session/pacto-run-4121  NonCompliant  1/1 evaluated  ./payments
  - [error] INTERFACE_ABSENT interface/api: interface "api" is not being served (pacto-run+ebpf)
```

In CI, keep `--stabilization-window` (two minutes by default) shorter than the
job, or a missing listener is never reported. `--fail-on noncompliant` fails
the run on a broken contract and `unknown` also on a check Pacto could not
decide. `--report <file>` with `--output-format json` writes one round per
line. Without privileges `pacto run` reads the command's sockets from `/proc`:
it sees every listener but never a failed connection. Outside Linux every
check reads `OBSERVATION_UNSUPPORTED`. The
[CLI reference](cli-reference.md#pacto-run) lists every flag.

### Send the result to your platform {#send-the-result-to-your-platform}

Add `--evidence-url`, `--evidence-key`, `--evidence-key-id` and
`--evidence-producer` and every round is also signed and sent to an
[Evidence Server](how-pacto-works.md#collectors-and-the-evidence-boundary). Pin `--contract` by digest
(`oci://ghcr.io/acme/payments@sha256:...`): the server stores evidence only
about exact contract revisions.

</section>
<section data-for="agent" data-kicker="One host" markdown>

## Watch a host with pacto agent

`pacto agent` watches every workload on one Linux host, round after round. On
a Docker host, label each container with its contract and ports, then start
the agent from the Pacto runtime image:

```bash
docker run -d --name payments \
  --label dev.pacto.contract=oci://ghcr.io/acme/payments:1.4.0 \
  --label dev.pacto.bind.api=8080 \
  --label dev.pacto.dep.postgres=db.internal:5432 \
  ghcr.io/acme/payments:1.4.0
docker run -d --name pacto-agent --restart unless-stopped \
  --privileged --pid=host --cgroupns=host --network host --user 0 \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v /sys/fs/cgroup:/host/sys/fs/cgroup:ro \
  "ghcr.io/trianalab/pacto/dashboard:${PACTO_VERSION}" \
  agent --sink local --docker --cgroup-root /host/sys/fs/cgroup
```

`docker logs -f pacto-agent` shows one round every 30 seconds. For systemd
units and plain processes, list them in a YAML file and pass `--bindings`.
`--sink` picks where rounds go: `local` prints them, `evidence` sends them to
an Evidence Server and `stdout` prints raw observations. A call to another
checked workload that no dependency declares reads `DEPENDENCY_UNDECLARED`.
The [CLI reference](cli-reference.md#pacto-agent) lists every flag.

### Sending evidence {#sending-evidence}

Create a signing key on the host with
`pacto key generate --purpose evidence --producer host-eu-1 --key-id host-eu-1-2026`, give the
public half to whoever runs the Evidence Server and start the agent with
`--sink evidence`. Every contract must be pinned by digest.

</section>
<section data-for="node" data-kicker="Kubernetes" markdown>

## The Kubernetes node agent

On Kubernetes the operator deploys `pacto agent` on every node as an optional
DaemonSet and merges what it sees with what the Kubernetes API says. Results
land in the `Pacto` resource status. It adds three findings the API alone
cannot produce:

| Finding | What happened |
| --- | --- |
| `INTERFACE_ABSENT` | endpoints are ready but no backing pod listens on the interface port |
| `DEPENDENCY_UNREACHABLE` | the pod only fails to connect to a declared dependency |
| `DEPENDENCY_UNDECLARED` | the pod talks to another Pacto service that no dependency declares (a warning) |

A workload with no `Pacto` that runs a published contract is checked too
([linked workloads](operational-graph-reference.md#linked-workloads)).

### Turn it on {#turn-it-on}

The node agent is off by default. It needs Linux 5.11 or later with BTF on
every node that runs target pods, and runs in its own privileged namespace
(`nodeAgent.namespace`, default `pacto-node-agent`), which the chart creates:

```yaml
nodeAgent:
  enabled: true          # also turns on controller kernel evidence
controller:
  probing: "on"          # the protocol fact; also active health probing
```

`make test-acceptance-kind-runtime-conformance` runs every scenario against a
real kernel on kind. The [Helm reference](integrations/kubernetes/helm-reference.md)
lists every value.

</section>
<section data-for="svc" data-kicker="Why" markdown>

## Why it matters

The usual health signals miss the failures that hurt most. A process passes
its health check while nothing listens on the port its contract declares, so
every caller gets "connection refused". A service keeps failing to reach a
dependency it declared, and nobody notices until a user does. Pacto turns each
into a named finding, `INTERFACE_ABSENT` or `DEPENDENCY_UNREACHABLE`.

</section>
<section data-for="req" data-kicker="Linux" markdown>

## Requirements {#requirements}

Full observation needs:

- **Linux 5.11 or later**, or 5.8 to 5.10 with the `SYS_RESOURCE` capability
  (root has it). The node agent pod has no `SYS_RESOURCE`.
- **BTF**, the type information the kernel publishes at
  `/sys/kernel/btf/vmlinux`. Current distribution kernels ship it.
- **Root**, or the `BPF`, `PERFMON` and `SYS_PTRACE` capabilities.
- **cgroup v2** to tell apart workloads that share the host's network, such as
  systemd units and host-network containers.

`pacto run` has an unprivileged mode that reads `/proc`; `pacto agent` has none.

</section>
<section data-for="watcher" data-kicker="eBPF" markdown>

## What Pacto watches {#what-pacto-watches}

Pacto answers three questions about each service: which TCP ports it listens
on, which addresses it dials and whether each connection succeeded or failed.
A small eBPF program the kernel runs on every TCP state change sees
connections open, close and fail.

It never reads message contents, request bodies, files, environment variables
or secrets. The one exception is the DNS answers a service receives (UDP from
port 53, at most 512 bytes), which name the hosts it dials. The optional probes
call the health, metrics and interface ports and read only the response they
need.

</section>
<section data-for="verdict" data-kicker="Answer" markdown>

## Kept, broken or don't know

| Answer | Contract status | Example |
| --- | --- | --- |
| **Kept** | `Compliant` | the declared port is open and the declared dependency answered |
| **Broken** | `NonCompliant` | nothing listens on the declared port, or every recent connection to a dependency failed |
| **Don't know** | `Unknown` | the observer stopped reporting, or could not see enough to decide |

Silence is never a violation: when Pacto cannot see, it says why, for example
`EVIDENCE_STALE` or `COLLECTION_FAILED`. A negative must last for the
stabilization window (two minutes by default) before it is reported, so a
service has time to start.

</section>
<section data-for="offk8s" data-kicker="Unverified" markdown>

## What stays unverified off Kubernetes

On Kubernetes the operator also reads the cluster API. On a plain host these
fields stay unverified, listed in `coverage.unverified`:

| Contract field | On Kubernetes | Elsewhere |
| --- | --- | --- |
| `interfaces[].visibility` | read from the Service, Ingress and load balancer | unverified |
| `dependencies[].compatibility` | the provider's deployed contract version | unverified |
| `state.persistence.scope` | read from the pod's volume claims | unverified |
| `workload`, `state.persistence.durability: persistent`, required `configurations` | read from the workload, volumes and bound ConfigMaps | `Unknown` with `EVIDENCE_MISSING` |

The [field coverage](integrations/kubernetes/field-coverage.md) reference says,
for every contract field, what each way can verify.

### How exposure is decided {#how-exposure-is-decided}

On Kubernetes an interface is `external` only on positive evidence of a public
address: a public `spec.externalIPs` entry, a `LoadBalancer` Service with a
public IP or hostname and no internal load balancer annotation, or an Ingress
that routes to the port with such an address. It is `internal` only for a
`ClusterIP` Service that no Ingress or HTTPRoute routes to. Everything else,
such as a `NodePort` Service, leaves `interfaces[].visibility` unverified. An
`internal` interface that is `external` reads `INTERFACE_VISIBILITY_MISMATCH`.

</section>
</div>

## Try it

Run your service under the watcher and say which port serves its API:

```bash
pacto run --contract ./payments --bind api=8080 -- ./payments-server
```

## Next

When a check fails, find out why: [Troubleshooting and limits](integrations/kubernetes/troubleshooting.md).
