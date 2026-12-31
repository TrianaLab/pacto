# grpc-route

A route that exposes one service's gRPC interface at a host under the
installation's allowed domains, through a Gateway API GRPCRoute. Unset
`gateway`, the route runs a Gateway of its own; set, it attaches to the
shared Gateway of that gateway service.

## Before you use it

The platform team runs a Gateway API implementation that serves GRPCRoute
and the GatewayClasses `pacto` (public) and `pacto-internal` (inside the
cluster only), lists the domains in `platform.allowed.domains` and applies
the `grpc-route` and `grpc-route-gateway-api` Configuration packages of this
catalog.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `host` | tunable | a host under one of the allowed domains; an environment may set its own |
| `visibility` | contract | `public` or `internal` |
| `tls.certificate` | contract | the name of another configuration of the service that provisions a `certificate` for the host |
| `dns.record` | contract | the name of another configuration of the service that provisions a `dns-record` with the host as its name and no target |
| `gateway` | contract | `<service>`, `<service>/<configuration>` or either with `@<environment>`: the service that owns the shared `gateway` configuration the route attaches to |
| `interface` | contract | one of the service's `grpc` interfaces with a port; its port replaces `port` |
| `port` | tunable | the port of the service's Kubernetes Service, default 9090 |
| `backend` | contract | set by Pacto on a route that is part of another configuration: the head's claim, the name it serves and its port |

A public route needs `tls.certificate` or a `gateway` with a certificate;
otherwise the change is refused with `PublicRouteWithoutTLS`. An `interface`
that is none of the service's interfaces with a port is refused with
`RoutePortNotAnInterface`.

A public route serves its own certificate when `tls.certificate` names one,
else the gateway's. A route on a shared gateway that names its own
certificate gets a listener of its own for its host on the shared proxy,
serving the certificate from its own namespace. The route's host, the host of
the certificate it names and the name of the DNS record beside it must agree;
otherwise the change is refused with `HostsDisagree`.

A route that another configuration's `serves[].route` names is part of that
configuration: Pacto sets `backend`, and the route sends to the Kubernetes
Service the head's adapter labels with `pacto.trianalab.io/claim` and
`pacto.trianalab.io/serves`. Such a route sets no `interface`.

Every Gateway of a class shares one proxy, so two environments that share a
cluster each set a host of their own in their environment file. A route
whose host another route already serves on the same proxy composes nothing
and reads `Ready` False with the reason `HostClaimed`, naming that route.

## What the service gets

Calls to the host reach the Kubernetes Service named after the consuming
service on the interface's port. The resource status names the URL in
`url`.

With `dns.record` the DNS record of that name points the host at the
address of the route's gateway, and the route waits until the record
exists with the host as its name. Without it, external-dns publishes the
host from the route itself.

## Exposing a gRPC interface

```yaml
interfaces:
  - {name: rpc, type: grpc, ref: interfaces/orders.proto, port: 9090}
configurations:
  - name: rpc-route
    ref: oci://<registry>/grpc-route:1.0.0@sha256:<digest>
    configuration: provisioning
    values: {host: rpc.apps.example.io, visibility: public, gateway: edge-gw, interface: rpc}
```

## Outputs

Every adapter writes the status `url`.

## Adapters

- **gatewayApi** (the starter offering's binding): a Gateway API GRPCRoute,
  behind a Gateway of its own or the shared gateway. No extensions.
