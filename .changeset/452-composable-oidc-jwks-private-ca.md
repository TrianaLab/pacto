---
"@pacto/starter-catalog": patch
---

An oidc-auth resource with claims fetches its identity provider's JWKS through the Backend that trusts the provider's private CA, as its sign-in already did. Envoy could not verify the ID token behind a private CA and every signed-in user got 401.

The sign-in also asks for `email` and each claim (such as `groups`) as scopes: a provider such as Dex puts a claim in the ID token only when it is asked for, so a user in the allowed group was refused 403.

Its authorization admits a claim whether the ID token carries it as a string or as a list: Envoy Gateway matched `groups` only as a string, so no member of the group was ever admitted.
