---
"@pacto/core": minor
"@pacto/starter-catalog": patch
"@pacto/k8s-module": patch
---

The starter catalog's `backup` offering now works on Crossplane v2. Its XRD is an `apiextensions.crossplane.io/v2` XRD with `scope: Cluster`: for each service, configuration and environment that asks for a backup, the Pacto Crossplane adapter writes one cluster-scoped `Backup`, named after the service's namespace and the request and labelled `pacto.trianalab.io/namespace` with that namespace, and the composite composes the Velero Schedule, and the Restore of a governed restore, in the `velero` namespace, where Velero reads them. The `Backup` reads Ready once the Schedule is enabled and carries the `schedule`, `phase` and `restore` status. An installation that applied an earlier `backup` package deletes the XRD `backups.catalog.pacto.trianalab.io` and its composites before it applies this one, since a CRD keeps the scope it was created with. The Crossplane adapter now writes the XR of any Cluster v2 XRD cluster-scoped (named by the new `delivery.ClusterResourceName`), reports, observes, sweeps and deletes it by that name, and the provision impact gate reads the reports of such a composite. The conformance kit renders the composite of a Cluster XRD cluster-scoped, labelled with the fixture namespace (`adapterkit.LabelNamespace`).
