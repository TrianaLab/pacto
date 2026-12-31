# PostgreSQL

Primary relational database providing transactional storage for orders, payments and other domain services.

## Requesting a database

A consuming service requests a database by referencing this contract's `provisioning` configuration and giving the values it controls: `size`, `storageGi`, `highAvailability` and `backups.retentionDays`. Pacto validates those values against `configuration/provisioning.schema.json` wherever it checks the consumer, and the request is published with the consumer's contract.

## Fulfilment

The platform team runs an adapter that reads published consumer contracts, maps the `postgresql` offering to the database implementation the platform runs, and reports each resource's state back to Pacto as signed `ResourceProvisioned` evidence. The contract names no implementation, so the platform can change how it fulfils the offering without changing any consumer.

## Lifecycle

PostgreSQL 17 is the supported version and the successor PostgreSQL 16 names. A consumer whose range accepts 17.0.0 can move to it; a `^16.0.0` range cannot.

## Backups and TLS

A backup goes on the database: the consuming service names its `backup` configuration in the database's `backup` input, and the backup takes this database alone. On cloudnativepg, a certificate configuration named in `extensions.cloudnativepg.tls.certificate` becomes the database's TLS; Amazon RDS in prod does not take one.

## Persistence

Data is stored on persistent volumes with automated backups.
