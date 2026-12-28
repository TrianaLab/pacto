---
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

A member cluster or vcluster fills a part's need (such as the collector endpoint from the stack's signed `endpoints.otlp`) from the hub's provisioning reports. The delivery promoter takes `--remote-evidence-url` (repeatable) and verifies every signed report of those servers itself under `--evidence-trust`; a report whose signature does not verify is ignored and the fill holds for a person. `--evidence-url` repeats too. The chart sets them from `delivery.evidenceURLs` and `delivery.evidenceTrust.existingSecret` (with `configKey` for a structured trust config), a Secret in `delivery.namespace`.
