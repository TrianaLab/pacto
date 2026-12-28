---
"@pacto/core": minor
"@pacto/starter-catalog": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/dashboard-image": patch
---

Collectors send to a stack by workload identity. The `observability` interface (1.1.0, offering 2.1.0, package 2.1.0) gains `backend`, a use of a service that serves `otlp` whose signed report fills `endpoint`, and `auth.mode` (`workloadIdentity` or `header`, the default and today's `headersRef`); `endpoint` and `backend` are one or the other. With `workloadIdentity` the plan writes `auth.serviceAccount`, and the `otelCollector` adapter (1.1.0) runs the collector as that ServiceAccount, mounts a projected token whose audience is the endpoint's host and sends it as a bearer token over gRPC. On the serving side, the plan writes `trust` beside every allow list an interface serves: for each entry, the (cluster, subject) pairs on the clusters the verified placement policy names for the admitted service and environment, and the entry's tenant. A value written by hand is replaced, the change records the pairs so the approved plan digest covers a cluster move, and the trust reads no revision of the admitted service, so it is the same before and after that service publishes. The `agent-service` golden path (2.1.0) references observability 1.1.0. An interface core field a use fills needs no default.
