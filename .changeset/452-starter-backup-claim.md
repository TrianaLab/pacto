---
"@pacto/core": patch
"@pacto/starter-catalog": patch
"@pacto/k8s-module": patch
---

The starter catalog's `backup` offering now works on Crossplane v2. Its XRD defines a cluster-scoped `XBackup` composite with a `Backup` claim: the Pacto Crossplane adapter writes the claim in the service's namespace, and the composite composes the Velero Schedule, and the Restore of a governed restore, in the `velero` namespace, where Velero reads them. The claim reads Ready once the Schedule is enabled and carries the `schedule`, `phase` and `restore` status. An installation that applied an earlier `backup` package deletes the XRD `backups.catalog.pacto.trianalab.io` and its composites before it applies this one. The Crossplane adapter now judges a claim's composed resources against the offering's allowlist on the composite the claim is bound to, so a claim reads Ready instead of reporting that its composed resources cannot be read. The conformance kit renders the composite of a claim-offering XRD cluster-scoped and bound to its claim.
