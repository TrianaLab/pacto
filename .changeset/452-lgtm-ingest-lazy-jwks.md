---
"@pacto/starter-catalog": patch
---

The lgtm adapter's ingest fetches each trusted issuer's keys from `<issuer>/openid/v1/jwks` when a token of that issuer arrives, instead of running OIDC discovery for every issuer at start. One unreachable member issuer no longer keeps the ingest from starting for every tenant: it fails only its own cluster's tokens.
