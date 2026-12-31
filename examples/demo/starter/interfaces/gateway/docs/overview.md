# gateway

One shared gateway the routes of many services attach to, through a Gateway
API Gateway. A service that owns a `gateway` configuration is a gateway:
create one from the starter `gateway` golden path. It runs no workload.

## Before you use it

The platform team runs a Gateway API implementation that serves the
GatewayClasses `pacto` (public) and `pacto-internal` (inside the cluster
only), lists the domains in `platform.allowed.domains` and applies the
`gateway` and `gateway-gateway-api` Configuration packages of this catalog.
With `platform.gateway.install` the Pacto operator chart installs Envoy
Gateway and both classes.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `public` or `internal`: the GatewayClass `pacto` or `pacto-internal` |
| `listeners` | contract | 1 to 16 listeners, each a `protocol` (`http` or `https`), a `port` and a `hostname` under the allowed domains |
| `tls.certificate` | contract | the name of another configuration of the gateway service that provisions a `certificate` for the listeners' hosts |
| `dns.record` | contract | the name of another configuration of the gateway service that provisions a `dns-record` with no target |

A public gateway needs `tls.certificate`; without it the change is refused
with `PublicGatewayWithoutTLS` before anything is applied. An `https`
listener needs it too.

## What routes get

A route of another service names the gateway service in its `gateway`
field. The route attaches to this gateway instead of running its own, and a
public route takes the gateway's certificate. The plan that adds the route
pins the gateway service by digest. While routes use the gateway, deleting
or retiring the gateway service is refused, naming how many routes still
use it.

The DNS record `dns.record` names points at the address the gateway serves
on, so its `dns-record` configuration sets a `name` and a `type` and leaves
`target` out.

## Outputs

Every adapter writes the status `address` once the Gateway reports one.

## Adapters

- **gatewayApi** (the starter offering's binding): a Gateway API Gateway
  whose listeners accept routes from every namespace. No extensions.
