# Delete the data a retire kept

When a revision drops a configuration whose offering is stateful, the
`provision` Operation deletes its resource with `deletionPolicy: Orphan`:
the data stays on purpose. The retire says exactly what it keeps, so
nothing stays behind unnoticed:

- the Operation's plan lists, per configuration, the objects the resource
  composed under `kept` (the volume, its workload, its Secrets and claims),
  read from the adapter's newest signed report;
- a [`DATA_KEPT`](refusal-reference.md#notes-pacto-reports) note names the configuration
  and the next step, and the `pacto.destructive` verdict, which the
  operation's signed record keeps, lists the same objects;
- the Crossplane adapter's signed `Deleting` report lists, under
  `composed`, what the delete kept.

`pacto delivery plan` and `pacto delivery get <operation>` print each
delete as `keeps <objects>`, and the dashboard shows the same line on the
change.

## Delete it

The delivery operation `delivery.pacto.trianalab.io/delete-data` deletes
what a retire kept, exactly as the adapter's signed report of that retire
lists it:

```bash
pacto delivery plan -n team-a --stage invoices-staging --type delete-data \
  --configuration database
```

Agents call `pacto_delivery_operation_plan` and
`pacto_delivery_operation_propose` with `delete_data_configuration`. The plan
lists every object it deletes, and a person always approves it
(`DestructiveNeedsPerson`): an agent may propose it but never approve it, and
no autonomy level lifts it. A configuration that is not retired, or whose
retire kept nothing, is refused with
[`NotFound`](refusal-reference.md#delivery). The plan reads the adapter's
reports from the Evidence Server: run the CLI with `--evidence-url` or
`PACTO_EVIDENCE_SOURCE_URL`.

Once approved, the adapter deletes each listed object in the Stage's
namespace while it still carries the service's and environment's labels and
no controller owns it, then reports `Deleting` with nothing kept. It names
any object it leaves. A delete-data cannot be undone.

The adapter needs `get` and `delete` on the kinds your offerings compose,
in the namespaces your Stages run in. List those namespaces in the chart
value `crossplane.adapter.dataNamespaces`: the chart binds the grant there
with a RoleBinding, never cluster-wide, and refuses an environment's own
namespace (`pacto-env-*`), which holds its cluster's admin kubeconfig.
Grant the kinds with a ClusterRole that carries the label
`pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"`:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: crossplane-adapter-data-starter
  labels: {pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"}
rules:
  - apiGroups: [""]
    resources: [secrets, persistentvolumeclaims]
    verbs: [get, delete]
  - apiGroups: [postgresql.cnpg.io]
    resources: [clusters]
    verbs: [get, delete]
```
