# oidc-auth

An OpenID Connect login in front of one of the service's routes, from one of
the installation's identity providers.

## Before you use it

The platform team runs Envoy Gateway (`platform.gateway.install` in the
Pacto operator chart installs it) and lists each identity provider in
`platform.allowed.identityProviders` with its issuer, client ID, client
Secret and the namespaces whose services may use it, then applies the
`oidc-auth` and `oidc-auth-envoy-gateway` Configuration packages of this
catalog. A route that admits users by claims needs the provider's `jwksURI`
too.

The reference Composition targets Envoy Gateway's SecurityPolicy. On another
gateway implementation it reads not Ready with the reason "Envoy Gateway
SecurityPolicy API not served", and that implementation brings its own
oidc-auth Composition.

The Composition reads the installation's lists from the ConfigMap
`pacto-operator-idp-allowed` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `identityProvider` | contract | one of the allowed identity providers |
| `route` | contract | the name of another configuration of the service that provisions the `http-route` |
| `claims` | contract | up to 8 claims, each with up to 16 values a user's ID token may carry |

An identity provider outside the list is refused with
`IdentityProviderNotAllowed` before anything is applied.

## The client secret

The Composition copies the identity provider's client secret into the
service's namespace as `<resource>-oidc-client`, and only into a namespace
the provider's entry lists. A resource in any other namespace composes
nothing and reads not Ready with the reason.

## Outputs

A consumer reads nothing from the resource: the adapter configures the route
it names.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **envoyGateway** (the starter offering's binding): openID Connect login
  through an Envoy Gateway SecurityPolicy on the route. No extensions.

The starter `oidc-auth` offering binds envoyGateway in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
