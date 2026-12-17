---
"@pacto/starter-catalog": patch
---

An oidc-auth resource with claims fetches its identity provider's JWKS through the Backend that trusts the provider's private CA, as its sign-in already did. Envoy could not verify the ID token behind a private CA and every signed-in user got 401.
