# http-postgres

A golden path for an HTTP API with a PostgreSQL database. The database
archives its write-ahead log and takes daily backups into a bucket, so it
can be recovered to any point within the retention.

## What a new service starts with

- A skeleton in the language picked with `--language`: `go`, `python`,
  `java` (Spring), `node` (TypeScript) or `dotnet`. Its files land at the
  service root and `service.origin.skeleton` records it. Each serves
  `GET /healthz`, which pings the database, and `PUT /items/{id}` and
  `GET /items/{id}`, which store and read a text item in it, on port 8080,
  and ships a `Dockerfile`. Signed by a publisher your trust config names,
  `pacto init` writes it with no prompt; unverified, a person approves it
  (`pacto init` asks, or takes `--confirm-sensitive`).
- An OpenAPI interface of those endpoints, to replace with its own.
- The `database` configuration on the `postgresql` interface (class `small`,
  version 17), the `backups` configuration on the `bucket` interface and
  the `database-backup` configuration on the `backup` interface, which the
  database names in its `backup` field so the backup goes on the
  database. Each environment provisions them
  through the offering your platform map names for the interface there.
- The database's connection reaches the app as the environment variable
  `DATABASE_URL`, which every skeleton reads: the `database` configuration
  maps the connection key `uri` to it under `env`. Rename it there to the
  name your app expects, such as `DB_URL`.
- Environments `staging` and `production` with their storage and retention.
- A readiness section of four required checks with `minScore` 80: a valid
  certificate, a rehearsed recovery, a dashboard and a runbook. The service
  reads below its minimum until its owner adds evidence.

## What the skeleton reads

Pacto wires the database into the workload as `DATABASE_URI`,
`DATABASE_HOST`, `DATABASE_PORT`, `DATABASE_DBNAME`, `DATABASE_USER` and
`DATABASE_PASSWORD`: the configuration name `database` and each key of the
`postgresql` interface's outputs. The Go, Python and Node skeletons read
`DATABASE_URI`; the Java and .NET skeletons read the other five. Renaming
the configuration renames the variables. The `backups` bucket is the
database's own; the skeleton reads none of its `BACKUPS_*` variables.

## The ladder it follows

Services created from the path follow the ladder named `default`. Rename it
to a ladder of your platform map in your copy: every environment of that
ladder must serve the `postgresql`, `bucket` and `backup` interfaces under
the platform map's `interfaces`, or a provision there is refused with
`InterfaceNotServed`.

## Exposing the service

The service starts internal. To serve it over HTTPS with a login, add three
configurations on the `http-route`, `certificate` and `oidc-auth` offerings
of the same catalog, pinned by digest, with a host under the installation's
allowed domains:

```yaml
configurations:
  - name: route
    ref: oci://<registry>/http-route:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {host: <name>.<allowed domain>, visibility: public, tls: {certificate: certificate}, auth: {policy: login}}
  - name: certificate
    ref: oci://<registry>/certificate:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {host: <name>.<allowed domain>, issuer: <allowed issuer>}
  - name: login
    ref: oci://<registry>/oidc-auth:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {identityProvider: <allowed identity provider>, route: route}
```

The certificate is what the `tls-certificate` readiness check asks for.
