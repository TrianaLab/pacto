# postgresql

The postgresql interface: a PostgreSQL database for one service, the same on
every adapter. A team asks for the engine and a named size; the platform's
postgresql offering binds the adapter each environment provisions through.
A consumer that sets only the core stays portable across adapters.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `small` (one instance), `medium` (a primary and one replica) or `large` (a primary and two replicas) |
| `version` | contract | `16`, `17` or `18`, default `17`, set once |
| `storageGi` | tunable | 1 to 500, default 10 |
| `backupRetentionDays` | tunable | 1 to 35, default 7 |
| `backupBucket` | contract | the name of another configuration of the service that provisions a `bucket`; without it the database keeps no backup |
| `backup` | contract | the name of another configuration of the service on the `backup` interface, which backs the database up |

Adapter-specific settings go under `extensions.<adapterKey>`, validated
against that adapter's schema, and make the configuration non-portable.

## Outputs

The connection Secret holds `uri`, `host`, `port`, `dbname`, `user` and
`password`. The resource status names it in `secretName` and, after a
restore, names the new database in `restored`.

Pacto wires each key into the workload as an environment variable named
by the configuration and the key in upper snake case, joined by `_`: a
configuration `database` reads `DATABASE_URI`, `DATABASE_HOST`,
`DATABASE_PORT`, `DATABASE_DBNAME`, `DATABASE_USER` and `DATABASE_PASSWORD`.

## Guarantees

Every adapter keeps the data (`state`: stateful, shared, persistent,
`dataCriticality: high`), recovers to a point in time within
`backupRetentionDays` and restores a snapshot or a point in time
(`x-pacto-restore`). A restore is the delivery operation
`delivery.pacto.trianalab.io/restore` (`pacto delivery plan --type restore
--configuration <name> --point-in-time <RFC 3339>` or `--snapshot <name>`).
It never writes over the running database: it creates a new one beside it,
in the same namespace, and `status.restored` names it. A restore into
another namespace is refused (`RestoreNotAllowed`), and a person approves a
restore that replaces objects.

## Adapters

- **cloudnativepg** (the starter offering's default): a
  [CloudNativePG](https://cloudnative-pg.io) Cluster in the service's
  namespace, with the write-ahead log archived and a daily base backup into
  `backupBucket`. With `backup`, the Cluster and every object
  CloudNativePG makes for it carry the label `pacto.trianalab.io/backup`
  that the backup selects, and with `backupBucket` the base backups follow
  that backup's `schedule` and `retentionDays`. Extensions: `instances`, `cpu`, `memory` and
  `tls` (the certificate configuration the database serves TLS with).
- **awsRds**: an Amazon RDS instance through the Crossplane AWS RDS
  provider, with automated snapshots and a final snapshot on delete. The
  instance lives outside the cluster, so a `backup` configuration has no
  object of it to select.
  Extensions: `instanceClass` and `multiAz`; the offering's binding sets
  `region`, `subnetGroup` and `securityGroups`.
- **gcpCloudSql**: a Cloud SQL for PostgreSQL instance through the
  Crossplane GCP SQL provider, with daily backups and point-in-time
  recovery. Extension: `tier`; the offering's binding sets `region` and
  `network`.
- **azureFlexibleServer**: an Azure Database for PostgreSQL flexible server
  through the Crossplane Azure DBforPostgreSQL provider, with automated
  backups and point-in-time recovery. Extension: `skuName`; the offering's
  binding sets `location`, `resourceGroup`, `delegatedSubnetId` and
  `privateDnsZoneId`.

Each adapter's `docs/setup/generic.md` lists what the cluster runs for it.
