# lgtm

A Grafana LGTM stack: Loki for logs, Grafana, Tempo for traces and Mimir for
metrics. The stack receives OpenTelemetry over gRPC from the services it
admits and runs no workload of its own service. It is composed: its
database, bucket, routes, certificates, DNS records and login are other
configurations of the same service, which the core's slots name. Create one
from the starter `observability-stack` golden path.

## Before you use it

The platform team applies the `lgtm` and `lgtm-helm` Configuration packages
of this catalog and sets up each adapter (for helm, provider-helm). The
parts come from the catalog's `postgresql`, `bucket`, `grpc-route`,
`http-route`, `certificate`, `dns-record` and `oidc-auth` offerings.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `database` | contract | the `postgresql` configuration Grafana keeps its data in (required) |
| `storage` | contract | the `bucket` configuration Loki, Tempo and Mimir keep their data in, each under a prefix of its own (required) |
| `ingest.route` | contract | the `grpc-route` configuration collectors send through (required) |
| `ingest.tls` | contract | the `certificate` configuration for the ingest host |
| `ingest.hostname` | contract | the `dns-record` configuration that publishes the ingest host |
| `ingest.allow` | contract | up to 64 services, each `<domain>/<service>` or `<domain>/<service>@<environment>` |
| `ui.expose` | contract | serve Grafana outside the cluster, off by default |
| `ui.route`, `ui.tls`, `ui.hostname`, `ui.login` | contract | the `http-route`, `certificate`, `dns-record` and `oidc-auth` configurations that serve Grafana |
| `retentionDays.traces`, `.logs`, `.metrics` | tunable | 1 to 365 days; 7, 7 and 30 by default |
| `size` | tunable | `small` (the default), `medium` or `large` |

An exposed UI needs `ui.route`, `ui.tls`, `ui.hostname` and `ui.login`;
without a login the change is refused with `UIExposedWithoutLogin` before
anything is applied. An `ingest.allow` entry holds no `*`: each admitted
service is named, and each is a tenant of its own.

## What it serves

- `otlp` (gRPC, port 4317) through the route `ingest.route` names, to the
  services `ingest.allow` admits. A collector names the stack's service in
  its `backend` field; until the stack lists the collector's service, the
  collector's change is refused with `UseNotAllowed`.
- `ui` (HTTP, port 3000) through the route `ui.route` names, to the stack's
  own service.

Collectors prove who they are with a ServiceAccount token, never a copied
secret. Pacto writes `ingest.trust` from `ingest.allow` and placement: for
each admitted service, the clusters placement names for it in its
environment, its ServiceAccount subject there and its tenant. A value
written by hand is replaced. The stack trusts each (issuer, subject) pair
and nothing else, sets the tenant of the pair on everything it stores and
ignores a tenant a client sends. Collectors on the stack's own cluster send
through the ingest route too. Removing an entry from `ingest.allow` removes
its pairs on the next provision.

A route that a slot names is a part of the stack: it sends to the stack's
Service for what it serves, never to the workload of its service.

## Outputs

Every adapter writes the status `endpoints.otlp` (`https://<ingest
host>:443`), where collectors send, and `endpoints.ui`, where Grafana
serves. A collector's `backend` fills its endpoint from `endpoints.otlp`.

## Adapters

- **helm** (the starter offering's binding): provider-helm Releases of the
  Grafana, Loki, Tempo, Mimir and OpenTelemetry Collector charts, each
  pinned by digest. No extensions.
