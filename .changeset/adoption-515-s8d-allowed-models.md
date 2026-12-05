---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": minor
---

An offering field can close against a fourth installation list, `x-pacto-allowed: models`, set through the chart value `platform.allowed.models` (the operator and the promoter take `--allowed-models`). The model starter closes its `class` with it, so each environment allows only the models its installation lists; the provision gate refuses any other with `ClassNotOffered` and the model Compositions check the same list again. The cache starter now installs the official Valkey Helm chart, pinned by OCI digest, through Flux, and ships setup steps and an agent prompt for it.
