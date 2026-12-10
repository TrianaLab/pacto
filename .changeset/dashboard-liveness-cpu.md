---
"@pacto/k8s-module": patch
---

The managed dashboard no longer restarts while a fleet build starves it of CPU. Its liveness probe waits 5 seconds for `/health` and restarts the pod only after three misses in a row, which still catches a real hang; the readiness probe is unchanged. `dashboard.resources.requests.cpu` defaults to `100m`, up from `50m`, the controller's and the promoter's request, still with no CPU limit. A release upgraded with `--reuse-values` keeps its earlier request.
