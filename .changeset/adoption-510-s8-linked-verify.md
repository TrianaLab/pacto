---
"@pacto/k8s-module": patch
"@pacto/operator-chart": patch
---

The `pacto.contract` and `pacto.runtime` verify gates now read the workloads the operator's linker evaluated with no Pacto, so a service delivered with no Pacto object gets a verdict instead of staying Unknown. The promoter reads the `linked.json` key of the operator's detection ConfigMap (new flag `--linked-configmap`, set by the chart, which grants `get` on that one ConfigMap) only when the linker's field manager owns it and it is no older than three link cycles, and counts only workloads linked by image digest: a link by annotation names a contract but does not prove the running image is the published one, so it never verifies.
