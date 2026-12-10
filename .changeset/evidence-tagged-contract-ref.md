---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

The Crossplane adapter and `pacto evidence provisioned` and `pacto evidence usage` sign a consumer revision named `<repo>:<tag>@<digest>`, as Flux stamps a published artifact's contract, as `<repo>@<digest>`. The digest names the revision and the tag is dropped. Before, the Evidence Server refused such a report with `contract_ref_rejected` and the adapter dropped it, so a provisioned resource never showed its ResourceProvisioned evidence.
