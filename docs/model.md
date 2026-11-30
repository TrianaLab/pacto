# The Pacto model

Pacto compares what a service's authors say it is with what a tool saw it do,
and reports every confirmed contradiction as an error and every check it could
not make as `Unknown`.

The three diagrams build on each other: one comparison, the collectors that
feed it and the loop a platform or an agent drives around it. Knowing the model
tells you what every verdict in Pacto means and what it never claims.

Every verdict comes from one comparison:

```mermaid
flowchart LR
    %% caption: The contract and the evidence meet in one comparison, which returns findings and a compliance state.
    accTitle: Declaration versus observation
    accDescr: pacto.yaml becomes the contract. A collector watches the environment and produces evidence. Pacto compares the two and reports findings, which give the compliance state.
    yaml("pacto.yaml"):::service --> contract("Contract"):::service
    environment("Environment"):::cluster --> collector("Collector"):::core
    collector --> evidence("Evidence"):::service
    contract --> compare{{"Pacto compares"}}:::gate
    evidence --> compare
    compare --> findings("Findings"):::service
    findings --> states("Compliance state"):::gate
```

- The contract says what the authors intend; evidence says what a tool saw running.
- A contradiction Pacto observed is an error.
- A check Pacto could not make is `Unknown`, and never counts as a pass.
- The findings give four states: Compliant, NonCompliant, Unknown and Invalid.

<div class="pd-details" markdown>
<section data-for="yaml" data-kicker="Declared" markdown>

## pacto.yaml

The file a service's authors write. Pacto reads it as the service's contract.

- [Contract sections](contract-reference/sections.md)

</section>
<section data-for="contract" data-kicker="Declared" markdown>

## Declaration versus observation

A **contract** is what the service's authors say it is (`pacto.yaml`). It
records *intent*: what a service is, whatever platform runs it. What it looks
like at runtime is an *observation*, and it lives outside the contract. A
contract carries only intent. Ports, scaling, images and other runtime settings
belong to delivery and the integrations own them. Runtime facts travel
separately, as evidence a collector produces, and Pacto reasons over the two
together.

</section>
<section data-for="environment" data-kicker="Observed" markdown>

## Environment

The running system a collector watches: a Kubernetes cluster, a host or a
remote site that reports on itself over the [evidence protocol](evidence.md).

</section>
<section data-for="collector" data-kicker="Observed" markdown>

## Collectors and the evidence boundary

A **collector** is the tool that gathers evidence: any component that observes
a real system and produces a valid `EvidenceSet`. That `EvidenceSet` is the
stable extension boundary. A collector and a plugin extend Pacto in opposite
directions: a plugin consumes a contract to generate an artifact, and a
collector observes a system to produce evidence. You integrate a collector by
producing an `EvidenceSet`. A collector is never installed as a plugin.

Across a trust boundary a remote environment reports a signed `EvidenceSet`
over the [evidence protocol](evidence.md) instead.

- [The collectors Pacto ships](#runtime-watcher)

</section>
<section data-for="evidence" data-kicker="Observed" markdown>

## Evidence

**Evidence** is what a tool saw in the running system, such as "a pod listens
on port 8080". Pacto carries it in an `EvidenceSet`: a list of observations
about one service.

Pacto records each observation as observed, unsupported, failed, stale or
insufficient. "We could not look" and "we looked and it was missing" are
different records.

</section>
<section data-for="compare" data-kicker="Pacto" markdown>

## How Pacto compares { #the-engine }

An *assertion* is one thing the contract claims, such as "the interface
`public-api` is served". For each required assertion (an interface's
availability, a capability, a dependency, a configuration, the workload or
persistence), Pacto looks for a matching observation and produces exactly one
of three results. Each observation's outcome is what the collector
recorded.

| Result | When | Finding |
|---|---|---|
| **Confirmed violation** | A matching observation was observed and contradicts the contract. | `error`, category `RuntimeDrift`, for example `CONFIGURATION_ABSENT`, `CONFIGURATION_MISMATCH`, `INTERFACE_ABSENT`, `DEPENDENCY_UNREACHABLE`. |
| **Uncertainty** | No usable observation exists: missing, unsupported, failed, stale or insufficient. A health check that answered and reports it is not healthy also lands here, since a failing endpoint does not contradict the contract. | `unknown`, category `Inconclusive`, for example `EVIDENCE_MISSING`, `COLLECTION_FAILED`, `HEALTH_FAILING`. |
| **Satisfied** | A matching observation is consistent with the contract. | None. |

A required assertion Pacto cannot observe never counts as a pass.
**Coverage** reports how many required assertions were evaluated versus
declared. Coverage leaves the compliance state unchanged, because a check
Pacto could not make is uncertainty.

### Distinctions the model keeps

The model keeps each of these pairs apart. Merging a pair turns an uncertain
answer into a wrong one.

- **A requested reference and a resolved identity.** `payments-api:latest` is
  a question; `payments-api@sha256:…` is an answer. A tag is mutable, so resolve
  the reference before you treat it as exact content.
- **The same name in two domains.** Identity is domain-qualified, so two
  organizations that both run a `payments-api` stay two services. A repository
  basename or a path leaf is a label.
- **An exact revision match and retrievable content.** A target can pin a
  digest that names a revision unambiguously while that content sits in a
  registry Pacto cannot read. A feature that needs the content reports it as
  missing; a feature that needs only the identity works as usual.
- **Declared ownership and a canonical owner identity.** An owner identity
  carries both its kind and its value, so a team and a person who share a string
  stay separate. An email address is a contact for an owner.
- **Readiness and compliance.** Readiness is a team's own scored
  self-assessment of a revision. Compliance comes from evidence. A revision that
  passes every readiness check can run on a target that is non-compliant.
- **No evidence and evidence of absence.** See [Evidence](#evidence).

</section>
<section data-for="findings" data-kicker="Result" markdown>

## Findings

Pacto reports **findings**: one line per problem, each with a code such as
`INTERFACE_ABSENT`. One rule governs them: **a confirmed contradiction is an
error, and a check Pacto could not make is `Unknown`**.

- [Validation layers](contract-reference/validation.md): whether a contract is
  *valid*, a separate question from whether it *matches reality*

</section>
<section data-for="states" data-kicker="Result" markdown>

## Compliance model { #compliance-model }

The compliance model consumers derive from these findings has four substantive
states, **Compliant**, **NonCompliant**, **Unknown** and **Invalid**, plus three
informational ones:

| State | Meaning |
|---|---|
| **Warning** | A non-blocking finding. |
| **Reference** | The contract declares no workload, so there is nothing to run and nothing to observe. |
| **NotEvaluated** | The contract declares a workload but was never runtime-evaluated *at all*. This is what an offline OCI, cache or local source looks like, and what `pacto doc`, `pacto fleet` and the dashboard report for a bundle read off disk or out of a registry. |

A workload that *is* being evaluated but has no usable evidence yet resolves to
`Unknown`. The two answer different questions: `Unknown` means "we looked and
could not tell" and `NotEvaluated` means "nothing has looked". The Kubernetes
operator reports only `Unknown`. `NotEvaluated` is in the CRD enum for parity
(see [Kubernetes limitations](integrations/kubernetes/limitations.md#notevaluated-is-reserved)).

- [The Pacto Operational Graph](operational-graph.md): the read model over many
  such evaluations, and the vocabulary for how much of the world an answer saw
- [Impact analysis](impact.md): the confidence model over a change

</section>
</div>

The evidence on the right of that comparison comes from collectors:

```mermaid
flowchart LR
    %% caption: Every collector fills the same evidence, so every path ends in the same comparison.
    accTitle: The collectors
    accDescr: The runtime watcher, the Kubernetes collector and a custom collector all produce evidence, which Pacto compares with the contract.
    subgraph collectors["Collectors"]
        direction TB
        watcher("Runtime watcher"):::core
        k8s("Kubernetes<br/>collector"):::cluster
        custom("Custom<br/>collector"):::external
    end
    watcher --> evidence("Evidence"):::service
    watcher -.-> k8s
    k8s --> evidence
    custom -.-> evidence
    evidence --> compare{{"Pacto compares"}}:::gate
```

- The runtime watcher sees listeners and connections on Linux and names the workload behind each socket.
- The Kubernetes operator reads the API server and adds what its node agents see.
- Your own tool can report signed evidence for a system Pacto does not watch.

<div class="pd-details" markdown>
<section data-for="watcher" data-kicker="Collector" markdown>

## Runtime watcher

Pacto ships one general runtime collector and plugs it into each platform. The
watcher observes TCP listeners and connection outcomes with eBPF and names the
workload behind each socket: a pod, a container, a systemd unit, a `pacto run`
session or a plain process. Its facts are platform neutral, and so are its
health, metrics and protocol probes. It runs on Linux hosts that meet its
[requirements](runtime-conformance.md#requirements). Three front ends put it to
work (see [runtime conformance](runtime-conformance.md)):

- `pacto run` wraps one command and evaluates it locally.
- `pacto agent` watches a host, binds workloads to contracts from Docker labels
  or a bindings file and evaluates them locally or sends signed evidence.
- The Kubernetes operator can deploy `pacto agent` on every node (opt-in:
  `nodeAgent.enabled`).

</section>
<section data-for="k8s" data-kicker="Collector" markdown>

## Kubernetes collector

The Kubernetes operator reads the API server with its own collector and merges
what the node agents publish into the same evidence for each target.

- [Kubernetes operator](integrations/kubernetes/overview.md)

</section>
<section data-for="custom" data-kicker="Collector" markdown>

## Custom collector

Your own tool observes a system Pacto does not watch and produces an
`EvidenceSet`. From another environment, it signs that evidence and sends it
over the [evidence protocol](evidence.md). Contributors who embed Pacto read
[ARCHITECTURE.md](https://github.com/TrianaLab/pacto/blob/main/ARCHITECTURE.md#the-evaluation-engine).

</section>
</div>

The comparison is one step of a larger loop, where your own systems decide and act:

```mermaid
flowchart LR
    %% caption: Pacto declares, reads, observes and evaluates; your own systems constrain and act.
    accTitle: The operational control loop
    accDescr: Declare a contract, read it, constrain what may happen with your own policies, act through your own tools, observe the running system and evaluate it against the contract.
    declare("Declare"):::service --> read("Read"):::core
    read --> constrain{{"Constrain"}}:::external
    constrain --> act("Act"):::external
    act --> observe("Observe"):::core
    observe --> evaluate("Evaluate"):::core
    evaluate -.-> declare
```

- Pacto declares, reads, observes and evaluates.
- Your policies, permissions and IAM decide what may happen.
- Your controllers and deploy tools act, and delivery is one such actor when you opt in.

<div class="pd-details" markdown>
<section data-for="declare" data-kicker="Step 1 of 6" markdown>

## The operational control loop { #the-operational-control-loop }

The roles above compose into a loop a platform or an agent can drive. Pacto
does steps 1, 2, 5 and 6 with the CLI, the dashboard and its collectors. Steps
3 and 4 belong to systems you already run.

**Declare.** A contract states the service's identity, interfaces,
capabilities, configuration, dependencies and policies.

</section>
<section data-for="read" data-kicker="Step 2 of 6" markdown>

## Read

A platform, a controller or an agent inspects the contract (`pacto explain`,
the dashboard API or generated tools over MCP). Reading a contract grants no
permission: finding and reading it changes nothing and performs no action.

</section>
<section data-for="constrain" data-kicker="Step 3 of 6, external" markdown>

## Constrain

Policies, permissions, admission and IAM decide which actions are allowed.

### Scope

Pacto records what a service revision guarantees, so that people and tools can
compute against it. These limits hold for the contract engine and the operator.
The opt-in [delivery component](integrations/kubernetes/delivery.md) changes two
of them, as noted.

- **Pacto complements your developer portal and service catalog.** A portal
  decides what people see and a catalog lists services to browse. Pacto keeps
  the contracts and their golden paths: contracts a platform team publishes
  and `pacto init --from` copies into a new service. See
  [Create a service from a golden path](golden-paths.md).
- **Pacto publishes to the OCI registries you already run.**
- **Pacto models one service's operational intent.** Your databases, queues and
  networks stay in the tools that manage them.
- **Permissions stay with your runtime controls.** Pacto validates a contract
  against policy schemas. OPA, Kyverno, admission and IAM decide whether an
  action is *permitted*. Delivery adds its own admission policies, which decide
  who may move or approve a change to a Stage.

</section>
<section data-for="act" data-kicker="Step 4 of 6, external" markdown>

## Act

Controllers, deploy systems, plugins or agents act through existing
infrastructure. Pacto compares only the contract and the evidence; collectors
observe and actors act. Delivery is one such actor: it picks the version a
Stage runs, rolls back and freezes, and Flux or Argo CD applies it.

</section>
<section data-for="observe" data-kicker="Step 5 of 6" markdown>

## Observe

Collectors obtain runtime evidence from the real system and produce an
`EvidenceSet`.

</section>
<section data-for="evaluate" data-kicker="Step 6 of 6" markdown>

## Evaluate

Pacto reports whether observed reality is consistent with the declared
contract.

</section>
</div>

## Try it

Run a service under the runtime watcher and get its verdict, on a Linux host:

```bash
pacto run --contract ./payments --bind api=8080 -- ./payments-server
```

## Next

Report evidence from a place Pacto cannot watch: [External evidence](evidence.md).
