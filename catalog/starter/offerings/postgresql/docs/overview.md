# postgresql

A PostgreSQL database for one service, run by
[CloudNativePG](https://cloudnative-pg.io) in the service's namespace.

## Before you use it

The platform team installs the CloudNativePG operator in the cluster and
applies the `postgresql` Configuration package of this catalog. No cloud
account is needed.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `small` (one instance), `medium` (a primary and one replica), `large` (a primary and two replicas) |
| `version` | contract | `16`, `17` or `18`, default `17` |
| `storageGi` | tunable | 1 to 500, default 10 |
| `backupRetentionDays` | tunable | 1 to 35, default 7 |
| `backupBucket` | contract | the name of another configuration of the service that provisions a `bucket` |

## What the service reads

The Secret `<resource>-app` holds `uri`, `host`, `port`, `dbname`, `user` and
`password`. The resource status names it in `secretName`.

## Backups and recovery

With `backupBucket`, the database archives its write-ahead log continuously
and takes a base backup every day at 03:00 into that bucket, and keeps both
for `backupRetentionDays`. To recover to a point in time, create a new
CloudNativePG Cluster that bootstraps from the archive with a
`recoveryTarget`, as the CloudNativePG documentation describes. Without
`backupBucket` the database keeps no backup.
