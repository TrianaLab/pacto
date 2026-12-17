---
"@pacto/starter-catalog": patch
---

The otel-collector adapter creates the ServiceAccount a workload-identity collector sends as, and the observability interface lists ServiceAccount among what an adapter may create. The OpenTelemetry Operator runs a named ServiceAccount only once it exists, so the collector never started.
