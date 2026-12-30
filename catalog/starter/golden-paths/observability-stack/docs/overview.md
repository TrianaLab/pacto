# observability-stack

A golden path for a Grafana LGTM stack: a service that owns one `lgtm`
configuration and runs no workload. Grafana, Loki, Tempo and Mimir receive
OpenTelemetry from the collectors of the services the stack admits, through
one ingest route on the shared gateway.

## What a new service starts with

- The `lgtm` configuration on the `lgtm` interface, the head of the stack.
  Its slots name the ten other configurations, its parts:
  - `grafana-db`, a PostgreSQL database Grafana keeps its users and
    dashboards in, with its backups in the `backups` bucket;
  - `telemetry`, the bucket Loki, Tempo and Mimir keep their data in;
  - `ui-route`, `ui-cert`, `ui-dns` and `ui-login`: Grafana on its own host,
    behind a sign-in through your identity provider;
  - `ingest-route`, `ingest-cert` and `ingest-dns`: the gRPC host collectors
    send to.
- Both routes and both DNS records name the gateway service the `gateway`
  variable chooses, `shared-gateway` by default. Create that service from
  the shared-gateway golden path first, or set `gateway` to the gateway
  service your platform runs.
- A host per environment: `environments/staging.yaml` and
  `environments/production.yaml` set the hosts of the routes, certificates
  and DNS records of each. A route, its certificate and its DNS record keep
  one host, or the check refuses the contract with `HostsDisagree`.
- No skeleton and no workload: the stack is infrastructure only. The plan
  provisions 11 changes, 10 of them parts of `lgtm`.
- A readiness section of four required checks with `minScore` 80.

## Admit a collector

A service sends to the stack with an `observability` configuration whose
`backend` names the stack's service, `obs-platform` below:

```yaml
configurations:
  - name: telemetry
    ref: oci://<registry>/observability:1.1.0@sha256:<digest>
    configuration: provisioning
    values:
      backend: obs-platform
      auth: {mode: workloadIdentity}
```

The stack admits it when its owner adds the service to `ingest.allow`, as
`<domain>/<service>` for the stack's own environment or
`<domain>/<service>@<environment>` for another one. Each entry is a tenant
of its own in Grafana. A collector the stack does not admit is refused with
`UseNotAllowed`; its owner may store an "Ask for access" draft on the stack
for the stack's owner to publish.

## A second stack

A service holds one stack: a second one would plan 22 changes, past the 20
a plan provisions, and is refused with `ProvisionTooLarge`. Create another
service from this golden path instead.

## Retire the stack

Removing `lgtm` while a collector still names the service is refused with
`BlockInUse`, naming each user with its environment and cluster. With no
users, the plan proposes removing the parts only the stack uses. The
database and both buckets are kept (`DeletionPolicy: Orphan`) with a
`DATA_KEPT` note; deleting their data always needs a person.
