# Kubernetes

The reference for the operator and its chart. Each page is generated from the
code it describes, and the docs build fails when one falls behind.

- [Helm reference](helm-reference.md): every chart value with its default.
- [CRD reference](crd-reference.md): every field of the Pacto resources.
- [Operator configuration](operator-configuration.md): the operator's flags.
- [RBAC](rbac.md): every permission the chart grants.
- [Contract bindings](contract-bindings.md): the fields of a `Pacto` resource that bind a contract to the workloads to observe.
- [Runtime observations](runtime-observations.md): what the operator checks in your cluster and every status and finding it can report.
- [Field coverage](field-coverage.md): for every contract field, what checks it.
- [Published artifacts](artifact-hub.md): the images and the chart, with their signatures.
