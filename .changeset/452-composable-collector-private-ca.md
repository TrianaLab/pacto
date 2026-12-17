---
"@pacto/starter-catalog": patch
---

The otel-collector adapter takes `extensions.otelCollector.caConfigMap`: a ConfigMap in the service's namespace whose `ca.crt` the exporter trusts, for a stack whose ingest is behind a private certificate authority.
