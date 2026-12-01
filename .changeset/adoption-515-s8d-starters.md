---
"@pacto/starter-catalog": minor
---

The starter catalog gains the secrets-store, agent-sandbox, cache, observability, backup and model offerings and the agent-service golden path. Each offering has a closed schema, a producer and setup steps; the model offering's classes are its allowlist, its quota is kept per calling workload in the AI gateway and the gateway refuses calls when the quota cannot be checked. The vcluster chart is pinned by OCI digest through a byte-for-byte mirror each release publishes.
