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
| `endpoint` | contract | the backend's HTTPS endpoint |
| `headersRef` | contract | a Secret whose key `authorization` is sent; empty sends none |
| `samplingRatio` | tunable | 0 to 1, default 0.1 |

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
