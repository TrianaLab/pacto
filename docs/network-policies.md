# Allow only the traffic contracts declare

In an environment whose placement sets `limits.defaultDeny`, every pod in
the environment's namespace is denied ingress and egress, and Pacto renders
a NetworkPolicy for each connection the contracts declare. A call no
contract declares stays denied. Each service renders only its own half of
each connection, so publishing one service never changes the policies of
another.

## Turn on default deny

The limits of an environment live in the platform map:

```yaml
environments:
  - name: staging
    offerings: [postgresql, http-route]
    limits:
      defaultDeny: true
```

The namespace of each placement of `staging` then carries two policies:
`pacto-staging` denies all ingress and egress, and `pacto-staging-dns` lets
every pod reach kube-dns on port 53 over UDP and TCP.

An environment the dashboard's service builder adds denies by default: the
builder plans the ladder change with `origin: canvas`, and each environment the
change adds gets `limits.defaultDeny: true`. An environment that already
runs keeps its value, so turning default deny on is always a reviewed
change of its own.

## What each service renders

In each environment that denies by default, a service's plan renders these
policies, and under profile platform the promoter creates them in the
namespace beside the service's Flux objects. On every pass the promoter
keeps them as the service's edges render them now: a policy whose edge
changed is updated, and one whose edge is gone is deleted. A NetworkPolicy
Pacto did not create is never touched. Each peer names pods only in the
namespaces Pacto placed services in for that environment, so a pod in any
other namespace reaches nothing, whatever labels it sets; a plan, which
reads no placement, renders peers of the service's own namespace. Inside
those namespaces the `pod-labels` ValidatingAdmissionPolicy refuses
`pacto.trianalab.io/service` and every `to.pacto.trianalab.io/` label on a
pod or pod template unless the service's own `<service>-deployer` account
writes it, or the workload controllers create the pods from that template:

| Connection | Policy | Allows |
|---|---|---|
| Any | `<service>-dns` | Egress to kube-dns |
| A dependency | `<service>-to-<provider>-<interface>` | Egress to the provider's pods on the port of each interface the dependency requires |
| An interface with a port | `<service>-from-<interface>` | Ingress on that port from pods labelled `to.pacto.trianalab.io/<service>-<interface>` |
| A route | `<service>-route-<configuration>` | Ingress on the routed interface's port from the shared gateway's pods |
| A data offering | `<service>-to-<configuration>` | Egress to the adapter's `outputs.endpoint` |
| An external dependency | `<service>-to-<dependency>` | Egress to the dependency's `cidrs` |

### Pod labels

A consumer's pods carry `pacto.trianalab.io/service` and one
`to.pacto.trianalab.io/<provider>-<interface>` label per interface they
require; a label name past 63 characters keeps its first 54 and adds an
8-hex hash. The promoter adds these labels to every pod template through a
HelmRelease postRenderer, on the pods of Deployments, StatefulSets,
DaemonSets, Jobs and CronJobs. A Job that already ran keeps its labels
until the chart replaces it. A deploy artifact of plain manifests sets them
on its own pods. A controller that makes pods for an offering, such as
Envoy Gateway for a shared gateway's proxy or the OpenTelemetry Operator for
a collector, never gets these labels: the Gateway's
`spec.infrastructure.labels` carry only `pacto.trianalab.io/environment`,
and the operator filters them away (`--labels-filter`).

The adapters of the `postgresql`, `cache`, `queue` and `bucket` offerings
name their endpoint in `producers.yaml`:

```yaml
outputs:
  endpoint: {port: 5432, protocol: TCP, selector: {cnpg.io/podRole: instance}}
```

`selector` names the serving pods in the claim's own namespace and `cidr` names an
address range outside the cluster. A port the endpoint leaves out comes from
the interface's `interface.network`, which the `postgresql`, `cache` and
`queue` interfaces set to 5432, 6379 and 4222 over TCP.

## Pin what the policies read

A provider, offering or adapter is read only by a reference pinned by
digest. One named by tag alone is not read: the plan carries a note, and
the egress to a provider read that way goes on every port, in the plan and
on the promoter alike.

## The would-be-denied preview

Before default deny cuts a call that runs today, the plan compares the calls
Pacto observed with the connections the contracts declare. Each observed
call no contract declares is refused with `WouldDenyObservedFlow`, such as
`would be denied: web to orders`. The preview runs on a service plan in an
environment that denies by default, and on a ladder plan that turns
`defaultDeny` on. Declare the dependency in the caller's contract to allow
the call.

The observed calls come from a fleet source that records calls, such as a
service mesh or a trace store. A call whose ends run as targets of one
environment counts only in that environment; a call whose environment is
unknown counts in every environment. With no such source, the plan carries
a note that the list is partial.

## Reach an external dependency by name

An external dependency with `cidrs` gets an egress policy to those ranges.
One without them is refused with `NoEgressTarget`, unless the detection the
plan reads (`--detected`) reports a CNI that enforces FQDN policies, the
Cilium network policy API: then the plan carries the
`EgressUnenforceable` warning, and the CNI's FQDN policy allows the
egress.

## Refusals

| Code | When |
|---|---|
| `NoPortForPolicy` | A dependency requires a provider interface with no port, a route names an interface with no port, or an adapter endpoint names no port |
| `NoEgressTarget` | An external dependency names no `cidrs` and the cluster reports no CNI that enforces FQDN policies |
| `EgressUnenforceable` | A warning: an adapter endpoint names no pods or address range, so the egress goes to any destination on its port, or only the CNI's FQDN policy reaches an external dependency |
| `WouldDenyObservedFlow` | An observed call no contract declares |

See the [refusal reference](refusal-reference.md) for the next step of each.

## Find what a node or edge renders

Every object a plan renders carries the annotation
`pacto.trianalab.io/from`, which names the builder node or edge the object
comes from:

| Value | Names |
|---|---|
| `<kind>/<name>` | A block, such as `service/checkout` or `placement/staging` |
| `<service>/<configuration>` | A configuration, such as `checkout/db` |
| `<consumer>-><provider>/<interface>` | A dependency edge, such as `checkout->ledger/api` |
| `*-><provider>/<interface>` | The provider's half of every edge to that interface |
| `route:<service>/<configuration>` | A route edge, such as `route:checkout/public` |
| `environment/<name>` | An environment, such as the installer account of a temporary one |
| `settings/<key>` | An installation setting, such as `settings/delivery.publishers.trustedRoot` on the trusted root Secret |

The promoter's own objects carry it too: the Flux objects and the deployer
account of a service name `service/<service>`.

To list what one edge renders, filter the `render` of a JSON plan from
`pacto block plan -o json`, `pacto_block_plan` or `POST /api/block/plan`:

```sh
jq '.render[] | select(.metadata.annotations["pacto.trianalab.io/from"] == "checkout->ledger/api")' plan.json
```
