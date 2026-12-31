---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/starter-catalog": minor
"@pacto/dashboard-image": patch
---

An environment offering may report `status.cluster.issuerCA`, the certificate authority its cluster's issuer serves with. The vcluster offering reports its API server's, and the operator lists each cluster's issuer CA by uid in `pacto-operator-idp-members` (key `issuerCAs`). The lgtm stack's ingest verifies each issuer with its own cluster's CA, so collector tokens from a vcluster or a member cluster environment are verified as the hub's are.

The vcluster offering serves its JWKS under its issuer (`--service-account-jwks-uri`), so the host cluster reads it.
