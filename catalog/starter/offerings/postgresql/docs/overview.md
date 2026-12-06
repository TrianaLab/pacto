# postgresql

A PostgreSQL database for one service. A team asks for the engine and a
named size; the platform team picks the producer per environment:
[CloudNativePG](https://cloudnative-pg.io) in the service's namespace (the
default) or Amazon RDS through the Crossplane AWS RDS provider.

## Before you use it

The platform team applies the `postgresql` Configuration package of this
catalog, then sets up the producer of each environment:

- **cloudnativepg** (default): install the CloudNativePG operator in the
  cluster. No cloud account is needed.
- **rds**: install the Crossplane AWS RDS provider
  (`xpkg.upbound.io/upbound/provider-aws-rds`) with its default provider
  configuration authenticated by workload identity (IRSA or EKS Pod
  Identity), never by static keys. Then pick the producer in the cluster:

```bash
kubectl -n crossplane-system create configmap pacto-producer-postgresql \
  --from-literal=producer=rds --from-literal=region=eu-west-1 \
  --from-literal=subnetGroup=<db-subnet-group> \
  --from-literal=securityGroups=<sg-id>,<sg-id>
```

With no ConfigMap the environment uses cloudnativepg. A pick Pacto cannot
use (an unknown producer, or rds without its network settings) composes
nothing and reads Ready False with reason `ProducerNotConfigured`.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `small` (one instance; RDS `db.t4g.small`), `medium` (a primary and one replica; RDS `db.m7g.large` Multi-AZ), `large` (a primary and two replicas; RDS `db.m7g.xlarge` Multi-AZ) |
| `version` | contract | `16`, `17` or `18`, default `17` |
| `storageGi` | tunable | 1 to 500, default 10 |
| `backupRetentionDays` | tunable | 1 to 35, default 7 |
| `backupBucket` | contract | the name of another configuration of the service that provisions a `bucket` (cloudnativepg only) |

## What the service reads

The Secret `<resource>-app` holds `uri`, `host`, `port`, `dbname`, `user` and
`password`. The resource status names it in `secretName`.

## Backups and recovery

With cloudnativepg and `backupBucket`, the database archives its write-ahead log continuously
and takes a base backup every day at 03:00 into that bucket, and keeps both
for `backupRetentionDays`. To recover to a point in time, run a restore
(below). Without
`backupBucket` the database keeps no backup.

With rds, the instance keeps automated snapshots and its transaction log
for `backupRetentionDays`, so it can be recovered to any point within them,
takes a final snapshot when it is deleted and has deletion protection on.

A restore, to a snapshot or a point in time, is the delivery operation
`delivery.pacto.trianalab.io/restore` (`pacto delivery plan --type restore
--configuration <name> --point-in-time <RFC 3339>` or `--snapshot <name>`).
It never writes over the running database: it creates a new one beside it,
in the same namespace, and `status.restored` names it. With cloudnativepg
the new Cluster bootstraps by recovery from the archive in `backupBucket`
(`recoveryTarget.targetTime`) or from a named CloudNativePG Backup. With rds
the new instance is restored to the point in time or from the snapshot;
CI does not exercise this path against AWS. A restore into another
namespace is refused (`RestoreNotAllowed`), and a person approves a restore
that replaces objects.
