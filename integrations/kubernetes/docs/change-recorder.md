# Record changes made outside a plan

Pacto changes your platform through plans: a person or an agent plans a
block, a person reviews and publishes it and the installation applies it.
A write that skips that path, such as an agent running `kubectl scale` with
its own credentials, still lands in the Audit log. The change recorder
records it, names who made it and marks it **outside a plan**.

## How it works

The operator chart installs the change recorder on every cluster Pacto
manages: the hub and each member cluster, in every environment. A member
installed with `pacto cluster install` runs the same chart, so it gets the
recorder too.

The recorder is a second `ValidatingWebhookConfiguration`,
`<release>-change-recorder`, served by the operator Pods on port 9443. It
is record-only:

- It always allows the write. It never refuses or changes anything.
- `failurePolicy: Ignore`: when the operator is down, writes go on unrecorded.
- `timeoutSeconds: 2` and `sideEffects: NoneOnDryRun`: a dry run is never
  recorded.
- The handler only queues the request, so admission answers at once.

The admission policies that refuse writes outside a block are separate
`ValidatingAdmissionPolicy` objects. The recorder leaves them unchanged.

The recorder receives every `CREATE`, `UPDATE` and `DELETE` on every group
and resource and on every `scale` subresource, which `kubectl scale`
writes, and `CONNECT` on `pods/exec`, `pods/attach` and `pods/portforward`.
A scale record names the workload it scales. Match conditions leave out:

- events, leases, token reviews and access reviews, which change too often
  to record;
- the `kube-system`, `kube-public` and `kube-node-lease` namespaces;
- cluster machinery: nodes, the controller manager, the scheduler and the
  `kube-system` service accounts;
- Pacto's own controllers, in the release, delivery and node agent
  namespaces. Their writes already have their own records.

An update that changes only status or the API server's bookkeeping, such as
a GitOps tool applying what is already there, changes nothing and is not
recorded.

## What a record says

Each record is a signed in-toto statement of predicate
`delivery.pacto.trianalab.io/outside-plan/v1`. It names:

| Field | Meaning |
|---|---|
| Who | The user or ServiceAccount the API server authenticated. An agent that an agent-access grant names reads as `<agent> for <person>`, where the person is the one the grant was published for. |
| What | The kind, `namespace/name` and operation, and for an update the changed field paths, such as `spec.replicas`. Field values are never recorded, so a Secret's record holds no secret. |
| When | The time admission saw the write. |
| Where | The environment and the cluster. The environment comes from the object's `delivery.pacto.trianalab.io/environment` label, else from the one environment of the Stages in its namespace. |
| Outcome | `attempted` when admission saw the write, then `applied` once the recorder reads the object back and it shows the change. |

Admission cannot tell whether a write persisted, so every record starts as
`attempted`. About five seconds later the recorder reads the object back
with the operator's own permissions. When the object shows the change, the
recorder writes an `applied` record that points at the `attempted` one. An
object the operator may not read stays `attempted`.

## Where records go

Each cluster signs its records with its installation key and pushes them to
`<registry>/pacto-targets`, on the stream
`<cluster>/pacto-targets/outside-plan`. This is the registry and the key a
member already uses for its target snapshot and its requests, so the hub
reads a member's records the way it reads its other records. The hub's
Audit log and the `pacto_fleet_audit` MCP tool show them with the
**outside a plan** badge. Their action starts with `outsidePlan`, as in
`outsidePlanAttempted`.

## Load and lost records

The queue holds 4096 writes. When it is full, the recorder allows the write,
drops it and counts it in `pacto_change_recorder_dropped_total`. On its next
pass it records `some changes were not recorded` with the count and the
time the drops began.

When a cluster cannot reach the registry, it keeps up to 10000 signed
records in order. Once the registry answers again, the first record it
writes says `records from <cluster> are delayed`, with how many waited and
since when, and the kept records follow. Past that bound the oldest record
is dropped and counted. `pacto_change_recorder_buffered` shows how many
records wait.

`pacto_change_recorder_records_total{outcome}` counts the records written.

## Turn it off

The recorder needs `registry`. It is on by default:

```yaml
changeRecorder:
  enabled: true
```

Setting `changeRecorder.enabled: false` is a sensitive setting: only a
person publishes it, and the published settings block records who turned
it off. A namespace-scoped install (`scope: namespace`) renders no
cluster-scoped object, so it has no recorder.

## Limits

- No record is written while the webhook is unreachable, because the
  webhook fails open.
- The serving certificate is generated at install and kept on upgrade. A
  render without cluster access, such as `helm template`, generates a new
  one each time; the webhook configuration and the Secret always match.
- `applied` is marked only for kinds the operator reads.
