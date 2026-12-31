# observability

An OTLP endpoint for one service: an OpenTelemetry Collector run by the
[OpenTelemetry
Operator](https://opentelemetry.io/docs/platforms/kubernetes/operator/)
(OpenTelemetry is a CNCF project) that exports to the backend the claim
names, plus the Instrumentation a workload opts into by annotation.

## Before you use it

The platform team installs the OpenTelemetry Operator (the
`observability-otel-collector` adapter's `docs/setup/generic.md`) and
applies the `observability` and `observability-otel-collector` Configuration
packages of this catalog.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `exporter` | contract | `otlp` (traces, metrics and logs, the default) or `prometheusRemoteWrite` (metrics only) |
| `endpoint` | contract | the backend's HTTPS endpoint; set it or `backend` |
| `backend` | contract | a stack service that serves `otlp`, as `<service>`, `<service>/<configuration>` or either with `@<environment>`; Pacto fills `endpoint` from its signed report |
| `auth.mode` | contract | `workloadIdentity` (a projected ServiceAccount token, no copied secret) or `header` (`headersRef`) |
| `auth.serviceAccount` | contract | written by Pacto with `workloadIdentity` |
| `headersRef` | contract | a Secret whose key `authorization` is sent; empty sends none |
| `samplingRatio` | tunable | 0 to 1, default 0.1 |

## Sending to a stack

Name the stack in `backend` and set `auth.mode: workloadIdentity`. The
stack's owner adds this service to the stack's allow list, as
`<domain>/<service>`, or `<domain>/<service>@<environment>` from another
environment. Until both are published, the plan is refused with
`UseNotAllowed`. Pacto names the collector's ServiceAccount, and the stack
trusts its token on the clusters placement names for this service. The
collector sends through the stack's ingest route with TLS from every
environment, the stack's own cluster included.

## What the service reads

The resource status names `otlpEndpoint`, the value of
`OTEL_EXPORTER_OTLP_ENDPOINT`, and `instrumentation`. Set
`OTEL_SERVICE_NAME` to the service name, or add the annotation
`instrumentation.opentelemetry.io/inject-<language>: <instrumentation>` to
the workload. Request and prompt bodies are deleted before export.

## Outputs

Every adapter writes the status `otlpEndpoint` and `instrumentation`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **otelCollector** (the starter offering's binding): an OpenTelemetry
  Collector and an Instrumentation per service through the OpenTelemetry
  Operator. No extensions.

The starter `observability` offering binds otelCollector in every
environment; an environment binds another adapter under
`adapters.<environment>` in the offering's `producers.yaml`.
