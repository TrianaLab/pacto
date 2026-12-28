---
"@pacto/k8s-module": minor
"@pacto/starter-catalog": minor
---

The operator lists its API server's certificate authority under `ca.crt` in `pacto-operator-idp-members`, and the lgtm/helm adapter's ingest verifies each issuer's discovery document with it, so a collector on the stack's own cluster is admitted without a public certificate.
