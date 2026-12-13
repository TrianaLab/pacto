# worker-queue

A golden path for a worker that consumes a durable message queue.

## What a new service starts with

- A skeleton in the language picked with `--language`: `go`, `python`,
  `java` (Spring), `node` (TypeScript) or `dotnet`. Its files land at the
  service root and `service.origin.skeleton` records it. Each consumes the
  queue's JetStream stream through the durable consumer `worker`, logs each
  message's payload and acknowledges it, and ships a `Dockerfile`. Signed by
  a publisher your trust config names, `pacto init` writes it with no
  prompt; unverified, a person approves it (`pacto init` asks, or takes
  `--confirm-sensitive`).
- The `jobs` configuration on the `queue` interface (a week of retention),
  provisioned in each environment through the offering your platform map
  names for the interface there.
- Environments `staging` and `production` with their largest message.
- A readiness section of four required checks with `minScore` 80: a valid
  certificate, a tested idempotent handler, a dashboard and a runbook. The
  service reads below its minimum until its owner adds evidence.

## What the skeleton reads

Pacto wires the queue into the workload as `JOBS_NATS_URL`,
`JOBS_NATS_STREAM` and `JOBS_NATS_SUBJECTS`: the configuration name `jobs`
and each key of the `queue` interface's outputs. Renaming the configuration
renames the variables. A message is delivered at least once, so the
skeleton's handler must be idempotent; one it fails is delivered again.

## The ladder it follows

Services created from the path follow the ladder named `default`. Rename it
to a ladder of your platform map in your copy: every environment of that
ladder must serve the `queue` interface under the platform map's
`interfaces`, or a provision there is refused with `InterfaceNotServed`.

## Exposing the service

The service starts internal. To serve it over HTTPS with a login, add three
configurations on the `http-route`, `certificate` and `oidc-auth` offerings
of the same catalog, pinned by digest, with a host under the installation's
allowed domains:

```yaml
configurations:
  - name: route
    ref: oci://<registry>/http-route:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {host: <name>.<allowed domain>, visibility: public, tls: {certificate: certificate}, auth: {policy: login}}
  - name: certificate
    ref: oci://<registry>/certificate:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {host: <name>.<allowed domain>, issuer: <allowed issuer>}
  - name: login
    ref: oci://<registry>/oidc-auth:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {identityProvider: <allowed identity provider>, route: route}
```

The certificate is what the `tls-certificate` readiness check asks for.
