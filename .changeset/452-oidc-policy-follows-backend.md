---
"@pacto/starter-catalog": patch
---

The oidc-auth offering on Envoy Gateway composes its SecurityPolicy once Crossplane observes the Backend that reaches an identity provider behind a private CA. A policy created together with its Backend could read `Accepted` False with "backend not found" and never recover, so the login never read `Ready`.
