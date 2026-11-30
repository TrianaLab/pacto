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
| `schedule` | tunable | a five-field cron expression, default `0 2 * * *` |
| `retentionDays` | tunable | 1 to 365, default 30 |

## Methods

- `csiSnapshot` takes CSI volume snapshots through the cluster's
  VolumeSnapshotClass.
- `fileCopy` copies the files of each volume into the storage location.
- `databaseNative` keeps the namespace's objects and leaves the data to
  the claimed database's own backup, such as the `postgresql` offering's
  point-in-time recovery.

## Restore

A restore is the delivery operation `delivery.pacto.trianalab.io/restore`,
planned and proposed like any other operation; a person approves it. Pair
the offering with `deletionPolicy: Orphan` on the claims it protects.
