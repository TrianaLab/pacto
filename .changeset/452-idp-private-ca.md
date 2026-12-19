---
"@pacto/k8s-module": minor
"@pacto/starter-catalog": minor
---

An identity provider behind a private certificate authority works with the oidc-auth envoyGateway adapter: each `platform.allowed.identityProviders` entry takes an optional `caConfigMapRef: {name, key}`, a ConfigMap in the release namespace holding the authority's PEM certificate (a CA is public, so never a Secret and never inline in the values). The composition copies it into the route's namespace and gives the SecurityPolicy's OIDC provider a Backend whose BackendTLSPolicy trusts it, so the gateway's proxy, not only the controller, trusts the provider for the token exchange; the chart turns on Envoy Gateway's Backend API when an entry names a CA, and lets Crossplane read that ConfigMap by name. A CA that cannot be read leaves the composite unready with `CertificateAuthorityUnread`.
