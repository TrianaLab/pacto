---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": minor
---

A restore is now a governed delivery operation, `delivery.pacto.trianalab.io/restore`. It brings back the backup of one configuration, at a snapshot or a point in time, into the namespace the backup came from or a new namespace a person names. Plan and propose it with `pacto delivery plan|propose --type restore --configuration --snapshot|--point-in-time --target-namespace`, or with the `restore_*` fields of `pacto_delivery_operation_plan` and `pacto_delivery_operation_propose`. The new `pacto.restore` gate refuses any other namespace, or a restore the offering does not offer, with `RestoreNotAllowed`, a new refusal code. A restore that replaces objects lists them and waits for a person (`DestructiveNeedsPerson`), and a target Pacto cannot read is Unknown, never a pass. The promoter records a signed intent for the adapter, as it does for a provision, and the Crossplane adapter writes it on the claim as `spec.restore` and keeps it on later updates. Offerings list what they restore under `x-pacto-restore`. The starter `backup` composition restores a Velero backup with a namespace mapping, and the `postgresql` compositions create a new database beside the running one: a CloudNativePG recovery to `recoveryTarget.targetTime` or a named Backup, or an RDS restore to a point in time or from a snapshot.
