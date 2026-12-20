# http-route

A route that exposes one service at a host under the installation's allowed
domains, through a Gateway API Gateway and HTTPRoute.

## Before you use it

The platform team runs a Gateway API implementation that serves the
GatewayClasses `pacto` (public) and `pacto-internal` (inside the cluster
only), lists the domains in `platform.allowed.domains` and applies the
`http-route` and `http-route-gateway-api` Configuration packages of this
catalog. With `platform.gateway.install` the Pacto operator chart installs
Envoy Gateway and both classes. Any conformant implementation works with no
contract change.

The Composition reads the installation's lists from the ConfigMap
`pacto-operator-idp-allowed` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `host` | tunable | a host under one of the allowed domains; an environment may set its own |
| `visibility` | contract | `public` or `internal` |
| `tls.certificate` | contract | the name of another configuration of the service that provisions a `certificate` for the host |
| `auth.policy` | contract | the name of another configuration of the service that provisions an `oidc-auth` login for this route |
| `dns.record` | contract | the name of another configuration of the service that provisions a `dns-record` with the host as its name and no target |
| `path` | tunable | a path prefix, default `/` |
| `rewrite` | tunable | the prefix the matched path prefix becomes |
| `timeoutSeconds` | tunable | 1 to 300, default 30 |
| `gateway` | contract | the name of another service that owns a `gateway` configuration: the route attaches to that shared gateway |
| `interface` | contract | one of the service's interfaces with a port; its port replaces `port` |
| `port` | tunable | the port of the service's Kubernetes Service, default 8080 |

A public route needs `tls.certificate` or a `gateway` with a certificate;
without either the change is refused with `PublicRouteWithoutTLS` before
anything is applied. An `interface` that is none of the service's
interfaces with a port is refused with `RoutePortNotAnInterface`. A host outside the
allowed domains is refused with `HostNotAllowed`, and so is a host another
service already holds.

Every Gateway of a class shares one proxy, so two environments that share a
cluster each set a host of their own in their environment file. A route
whose host another route already serves on the same proxy composes nothing
and reads `Ready` False with the reason `HostClaimed`, naming that route.

## What the service gets

Requests to the host under `path` reach the Kubernetes Service named after
the consuming service on `port`. The resource status names the URL in `url`.
With `auth.policy` the route is served only once that login exists and
targets it.

With `dns.record` the DNS record of that name points the host at the
address of the route's gateway, and the route waits until the record
exists with the host as its name. Without it, external-dns publishes the
host from the route itself.

## Exposing a service

```yaml
configurations:
  - name: route
    ref: oci://<registry>/http-route:2.1.0@sha256:<digest>
    configuration: provisioning
    values:
      host: invoices.apps.example.io
      visibility: public
      tls: {certificate: certificate}
      auth: {policy: login}
```

## Outputs

Every adapter writes the status `url`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: low`) and the guarantees of its `route`
interface (timeout 300s).

## Adapters

- **gatewayApi** (the starter offering's binding): hTTP and HTTPS routes to
  a service through a Gateway API Gateway and HTTPRoute. With `gateway` set
  it composes only the HTTPRoute, attached to the shared gateway. No
  extensions.

The starter `http-route` offering binds gatewayApi in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
