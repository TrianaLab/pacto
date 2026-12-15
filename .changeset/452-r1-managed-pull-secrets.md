---
"@pacto/k8s-module": patch
"@pacto/operator-chart": patch
---

The managed dashboard, Evidence Server, provider adapter and producer installer now pull their images with the chart's `global.imagePullSecrets` and `imagePullSecrets`, as the node agent already did, so they start from a private registry. The operator takes them as `--image-pull-secret` (repeatable); `--node-agent-image-pull-secret` is a deprecated alias that adds to the same list.
