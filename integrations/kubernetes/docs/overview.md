# Kubernetes integration

The Pacto operator tells you, for every service in your cluster, whether what is running still matches its contract.

```mermaid
flowchart LR
    %% caption: The operator joins what the contract declares with what runs, then reports it on the resource.
    accTitle: The Kubernetes operator
    accDescr: A Pacto resource points the operator at a contract in the registry and a workload. The operator reads the contract, what runs and, with the optional node agent, what the service does on the network, and writes the result to the resource status and to metrics.
    subgraph inputs["What it reads"]
        direction TB
        cr("Pacto resource"):::service
        registry[("Registry")]:::registry
        workloads("Your workloads"):::cluster
        agent("Node agent"):::service
    end
    cr --> operator("Operator"):::core
    registry -- "contract" --> operator
    workloads -- "what runs" --> operator
    agent -- "network" --> operator
    operator --> status("Status"):::service
    operator --> metrics("Metrics"):::service
```

<div class="pd-details" markdown>
<section data-for="cr" data-kicker="You write" markdown>

## Pacto resource

You deploy with Helm or Kustomize as usual, and nothing ties that deployment back to the contract, so the two drift apart. Point a small `Pacto` resource at a contract and a workload, and its status says `Compliant`, `NonCompliant` or `Unknown`, with a finding for each problem.

```bash
kubectl get pactos -A
```

- [Install the Kubernetes operator](installation.md)

</section>
<section data-for="registry" data-kicker="Source" markdown>

## Registry

The operator resolves the contract from an OCI registry, picking the highest semver tag, or reads inline YAML. It keeps each version it resolved as a `PactoRevision` named `<pacto>-<version>-<7 hex of the sha256 of the contract YAML>`, so the same bytes give one revision however often it checks them. Republishing a different contract under the same tag adds a second revision beside the first, which shows a tag that moved. `status.currentRevision` names the one in force.

Revisions belong to their `Pacto`: deleting it deletes its whole history. Nothing else removes them, so a long-lived resource whose contract changes often keeps every distinct version it has seen.

</section>
<section data-for="workloads" data-kicker="Source" markdown>

## Your workloads

**On your workloads the operator only reads (`get`, `list` and `watch`); it never changes them.** On its own components it holds more: at chart defaults it deploys Pacto's dashboard, which means creating a Deployment, Service, ServiceAccount, Secret and cluster-wide RBAC of its own. Those grants are broad enough to allow privilege escalation, and turning the managed components off removes them. Read [RBAC](rbac.md) before installing into a cluster where that matters. The Evidence Server, the operator's other managed component, is **off** by default; it needs `evidence.enabled=true` plus a trust store and a subject list (see [The Evidence Server](evidence-server.md)).

</section>
<section data-for="agent" data-kicker="Optional" markdown>

## Node agent

With the optional node agent, Pacto also checks what your service does on the network against what its contract says, and reports only what it observes. It catches a pod that reports ready while nothing listens on its port, a dependency it keeps failing to reach and a service it calls without declaring it. The node agent is [`pacto agent`](../../runtime-agent.md), the same watcher that checks Docker hosts and servers, deployed on every node.

- [Runtime conformance](runtime-conformance.md)

</section>
<section data-for="operator" data-kicker="Core" markdown>

## Operator

The operator checks each `Pacto` resource again on every change and on a timer. It compares the contract with what it saw and records a finding for each problem, plus coverage: what it could and could not check.

- [Runtime observations](runtime-observations.md)

</section>
<section data-for="status" data-kicker="Result" markdown>

## Status

The operator sets `status.contractStatus` to one of six values (`Compliant`, `Warning`, `NonCompliant`, `Reference`, `Unknown`, `Invalid`), derived from the findings, with structured conditions beside it. It measures whether the service matches its contract; health is a separate question. The schema accepts a seventh, [`NotEvaluated`, which the operator never writes](limitations.md#notevaluated-is-reserved).

`Unknown` here means *checked, and one required claim of the contract could not be decided*: a verdict about this contract. Elsewhere in Pacto, `unknown` describes how much of the world an **answer** saw (see [Knowledge](../../operational-graph.md#knowledge)). The two are separate fields.

`status.externals` lists the systems outside the cluster that the workload names: vendors, managed services and legacy hosts. The operator reads the pod spec's env names and values, its Secret names and `secretKeyRef` key names and the ConfigMap keys the pod spec references by env. It never reads a Secret, and each entry carries a host and port at most. `status.externalsCoverage` says when that list may be incomplete; see [Observation boundaries](limitations.md#observation-boundaries).

</section>
<section data-for="metrics" data-kicker="Result" markdown>

## Metrics

The operator exports five Prometheus gauges. Their names, labels and the scrape permission you grant yourself are in [Scraping the metrics](installation.md#scraping-the-metrics).

</section>
<section data-for="registry-to-operator" data-kicker="Arrow" markdown>

## Contract

The contract says what the service is: its interfaces, dependencies, configuration and workload.

</section>
<section data-for="workloads-to-operator" data-kicker="Arrow" markdown>

## What runs

The operator reads what runs from the Kubernetes API and turns it into typed observations.

</section>
<section data-for="agent-to-operator" data-kicker="Arrow" markdown>

## Network

The node agent publishes what the kernel saw on each socket, and the operator merges it with what the Kubernetes API shows.

</section>
</div>

## Next

Start with [Install the Kubernetes operator](installation.md).
