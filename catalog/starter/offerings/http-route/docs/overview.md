# http-route

A route that exposes one service at a host under the installation's allowed
domains, through a Gateway API Gateway and HTTPRoute.

## Before you use it

The platform team runs a Gateway API implementation that serves the
GatewayClasses `pacto` (public) and `pacto-internal` (inside the cluster
only), lists the domains in `platform.allowed.domains` and applies the
`http-route` Configuration package of this catalog. With
`platform.gateway.install` the Pacto operator chart installs Envoy Gateway and
both classes. Any conformant implementation works with no contract change.

The Composition reads the installation's lists from the ConfigMap
`pacto-operator-idp-allowed` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `gateway` |
| `host` | contract | a host under one of the allowed domains |
| `visibility` | contract | `public` or `internal` |
| `tls.certificate` | contract | the name of another configuration of the service that provisions a `certificate` for the host |
| `auth.policy` | contract | the name of another configuration of the service that provisions an `oidc-auth` login for this route |
| `path` | tunable | a path prefix, default `/` |
| `rewrite` | tunable | the prefix the matched path prefix becomes |
| `timeoutSeconds` | tunable | 1 to 300, default 30 |
| `port` | tunable | the port of the service's Kubernetes Service, default 8080 |

A public route needs `tls.certificate`; without it the change is refused
with `PublicRouteWithoutTLS` before anything is applied. A host outside the
allowed domains is refused with `HostNotAllowed`, and so is a host another
service already holds.

## What the service gets

Requests to the host under `path` reach the Kubernetes Service named after
the consuming service on `port`. The resource status names the URL in
`url`. With `auth.policy` the route is served only once that login exists
and targets it.

## Exposing a service

```yaml
configurations:
  - name: route
    ref: oci://<registry>/http-route:1.0.0@sha256:<digest>
    configuration: provisioning
    values:
      class: gateway
      host: invoices.apps.example.io
      visibility: public
      tls: {certificate: certificate}
      auth: {policy: login}
```
