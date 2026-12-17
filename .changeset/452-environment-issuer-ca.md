---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/starter-catalog": minor
"@pacto/dashboard-image": patch
---

An environment offering may report `status.cluster.issuerCA`, the certificate authority its cluster's issuer serves with. The vcluster offering reports its API server's, and the operator lists each environment's issuer CA in `pacto-operator-idp-members` beside its issuer, so a stack's ingest verifies collector tokens from a vcluster or a member cluster environment as it verifies the hub's.
