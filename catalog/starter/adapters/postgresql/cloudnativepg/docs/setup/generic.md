# Set up postgresql-cloudnativepg on any cluster

The cloudnativepg adapter composes a CloudNativePG Cluster named after the
resource in the service's namespace (a name longer than 50 characters, which
CloudNativePG refuses, becomes its first 41 characters and 8 hex of a hash
of the whole name). CloudNativePG writes the connection Secret
`<cluster>-app` with `uri`, `host`, `port`, `dbname`, `user` and
`password`. No cloud account is needed.

1. Install the CloudNativePG operator:

   ```bash
   helm install cnpg oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg -n cnpg-system --create-namespace
   ```

2. Apply the `postgresql-cloudnativepg` Configuration package of this
   catalog. It depends on the `postgresql` package, which installs the
   interface's XRD.

## Backups and recovery

With `backupBucket`, the database archives its write-ahead log
continuously and takes a base backup every day at 03:00 into that bucket,
and keeps both for `backupRetentionDays`. When the database names a backup
configuration in `backup`, the base backups follow that configuration's
`schedule` and `retentionDays` instead. A governed restore creates a new
Cluster beside the running one, bootstrapped by recovery from the archive
at the point in time or from a named CloudNativePG Backup.

## Check the setup

```bash
kubectl get crd clusters.postgresql.cnpg.io scheduledbackups.postgresql.cnpg.io
```

When the CRDs answer, mark the readiness claim `setup-cloudnativepg` done.
