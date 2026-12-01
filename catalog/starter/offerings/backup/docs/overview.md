# backup

Scheduled backups of one service's namespace and its stateful claims by
[Velero](https://velero.io), an open source backup tool for Kubernetes.

## Before you use it

The platform team installs Velero with at least one backup storage location
(`docs/setup/generic.md`) and applies the `backup` Configuration package of
this catalog.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `velero` |
| `method` | contract | `csiSnapshot` (default), `fileCopy` or `databaseNative`, set once |
| `storageLocation` | contract | the Velero backup storage location |
| `volumeSnapshotClass` | tunable | `name` and CSI `driver` of the VolumeSnapshotClass `csiSnapshot` uses; unset, Velero's labelled default |
| `schedule` | tunable | a five-field cron expression, default `0 2 * * *` |
| `retentionDays` | tunable | 1 to 365, default 30 |

## Methods

- `csiSnapshot` takes CSI volume snapshots with the VolumeSnapshotClass
  the claim names in `volumeSnapshotClass`, or, unset, the class of each
  driver labelled `velero.io/csi-volumesnapshot-class: "true"`.
- `fileCopy` copies the files of each volume into the storage location.
- `databaseNative` keeps the namespace's objects and leaves the data to
  the claimed database's own backup, such as the `postgresql` offering's
  point-in-time recovery.

## Restore

A restore is the delivery operation `delivery.pacto.trianalab.io/restore`,
planned and proposed like any other operation (`pacto delivery plan --type
restore --configuration <name>`, or `pacto_delivery_operation_plan` with the
`restore_*` fields). It restores a named Velero backup (`--snapshot`) or,
with none, the newest backup of the schedule. The target is the namespace
the backup came from or a new namespace a person names
(`--target-namespace`); Pacto refuses any other namespace
(`RestoreNotAllowed`). A restore that replaces objects lists them and waits
for a person (`DestructiveNeedsPerson`). The adapter writes `spec.restore`
on the claim, and the composition creates a Velero Restore that maps the
namespace and updates the objects already there; `status.restore` names it.
Velero restores whole backups, so this offering restores no point in time:
for that, restore the `postgresql` offering. Pair the offering with
`deletionPolicy: Orphan` on the claims it protects.
