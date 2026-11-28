# go-http-postgres

A golden path for a Go HTTP API with a PostgreSQL database. The database
archives its write-ahead log and takes daily backups into a bucket, so it
can be recovered to any point within the retention.

## What a new service starts with

- An OpenAPI interface with a health endpoint, to replace with its own.
- The `database` configuration on the `postgresql` offering (class `small`,
  version 17) and the `backups` configuration on the `bucket` offering.
- Environments `staging` and `production` with their storage and retention.
- A readiness section of four required checks with `minScore` 80: a valid
  certificate, a rehearsed recovery, a dashboard and a runbook. The service
  reads below its minimum until its owner adds evidence.
