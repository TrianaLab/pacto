# backup

Scheduled backups of one data store by [Velero](https://velero.io), an
open source backup tool for Kubernetes. A backup goes on the data: a
database or a bucket names the backup configuration in its `backup` input,
and the backup takes that data store alone.

## Before you use it

The platform team installs Velero with at least one backup storage location
(the `backup-velero` adapter's `docs/setup/generic.md`) and applies the
`backup` and `backup-velero` Configuration packages of this catalog.

## Placing a backup

A data store takes a backup through its `backup` input, which holds the
name of another configuration of the same service on this interface: the
`postgresql` core's `backup` field, or the `backup` extension of a bucket
on the seaweedfs adapter:

```yaml
configurations:
  - name: database
    ref: oci://<registry>/postgresql:<version>@sha256:<digest>
    configuration: provisioning
    values: {class: small, version: "17", backup: database-backup}
  - name: database-backup
    ref: oci://<registry>/backup:<version>@sha256:<digest>
    configuration: provisioning
    values: {method: csiSnapshot, storageLocation: default}
```

The cloudnativepg adapter labels the database's Cluster, volume claims and
Secrets `pacto.trianalab.io/backup: database-backup`, and the velero
adapter backs up what carries that label.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `method` | contract | `csiSnapshot` (default), `fileCopy` or `databaseNative`, set once |
| `storageLocation` | contract | the Velero backup storage location |
| `schedule` | tunable | a five-field cron expression, default `0 2 * * *` |
| `retentionDays` | tunable | 1 to 365, default 30 |

## Methods

- `csiSnapshot` takes CSI volume snapshots with the VolumeSnapshotClass the
  offering's binding names in the velero adapter's `volumeSnapshotClass`
  (platform-owned), or, unset, the class of each driver labelled
  `velero.io/csi-volumesnapshot-class: "true"`.
- `fileCopy` copies the files of each volume into the storage location.
- `databaseNative` keeps the data store's objects and leaves the data to
  the database's own backup, such as the `postgresql` offering's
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

## Outputs

Every adapter writes the status `schedule` and `phase`. `restore` follows
where the adapter reports it.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: high`).

## Adapters

- **velero** (the starter offering's binding): scheduled backups of one
  data store by Velero, as CSI snapshots, file copies or database-native
  backups. Extensions: `volumeSnapshotClass` (platform-owned).

The starter `backup` offering binds velero in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
