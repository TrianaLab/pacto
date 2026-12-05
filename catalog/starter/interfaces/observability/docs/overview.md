# observability

An OTLP endpoint for one service: an OpenTelemetry Collector run by the
[OpenTelemetry Operator](https://opentelemetry.io/docs/platforms/kubernetes/operator/)
(OpenTelemetry is a CNCF project) that exports to the backend the claim
names, plus the Instrumentation a workload opts into by annotation.

## Before you use it

The platform team installs the OpenTelemetry Operator
(`docs/setup/generic.md`) and applies the `observability` Configuration
package of this catalog.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `otel-collector` |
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
