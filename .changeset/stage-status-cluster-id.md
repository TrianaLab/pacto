---
"@pacto/core": patch
"@pacto/k8s-module": minor
---

The promoter publishes the cluster it runs in on each Stage as `status.cluster.id` (the kube-system namespace uid), where a caller bound in the Stage's namespace can read it. `pacto delivery plan`, the stdio and remote MCP servers, the dashboard and its `/mcp` plan on it first, then on the cluster id the server reads, then on the caller's own read of kube-system, so a namespace-bound agent or person plans a provision that renders on the workload cluster with the same plan digest the promoter computes, instead of being refused `PlanStale`. The plan digest still binds the render cluster. The Stage CRD gains `status.cluster.id`; no RBAC changes.
