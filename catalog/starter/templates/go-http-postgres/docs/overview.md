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

## Exposing the service

The service starts internal. To serve it over HTTPS with a login, add three
configurations on the `http-route`, `certificate` and `oidc-auth` offerings
of the same catalog, pinned by digest, with a host under the installation's
allowed domains:

```yaml
configurations:
  - name: route
    ref: oci://<registry>/http-route:1.0.0@sha256:<digest>
    configuration: provisioning
    values: {class: gateway, host: <name>.<allowed domain>, visibility: public, tls: {certificate: certificate}, auth: {policy: login}}
  - name: certificate
    ref: oci://<registry>/certificate:1.0.0@sha256:<digest>
    configuration: provisioning
    values: {class: issued, host: <name>.<allowed domain>, issuer: <allowed issuer>}
  - name: login
    ref: oci://<registry>/oidc-auth:1.0.0@sha256:<digest>
    configuration: provisioning
    values: {class: oidc, identityProvider: <allowed identity provider>, route: route}
```

The certificate is what the `tls-certificate` readiness check asks for.
