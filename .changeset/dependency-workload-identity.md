---
"@pacto/core": minor
---

A dependency with a `ref` may name the SPIFFE ID its provider's workload presents in `identity` (pactoVersion 2.6), for example `spiffe://acme.io/ns/payments/sa/payments-ledger`. A malformed SPIFFE ID, or one on a dependency without `ref`, fails with `INVALID_WORKLOAD_IDENTITY`, and an older contract that carries one is told it needs `pactoVersion: "2.6"`. The fleet's declared claims carry the identity a dependency names, and the dashboard shows it on the dependency row and drawer. The dashboard also reads a `vault://` configuration value as a secret reference, like `${...}`.
