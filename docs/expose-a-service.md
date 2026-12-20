# Expose a service over HTTPS

A service reaches users through three offerings of the
[starter catalog](starter-catalog.md): `http-route` serves it at a host,
`certificate` gives that host a TLS certificate and `oidc-auth` puts a login
in front of it. The service's contract asks for all three; the platform
decides which hosts, issuers and identity providers are allowed, and Pacto
refuses anything outside them before a resource exists.

## Before you start

The platform team installs the implementations and sets the installation's
allowed lists in the operator chart, under `profile: platform` with Flux:

```yaml
profile: platform
platform:
  flux: {install: true}
  crossplane: {install: true}
  gateway: {install: true}
  certManager: {install: true}
  allowed:
    domains: [apps.acme.io]
    issuers: [letsencrypt]
    identityProviders:
      - name: corp-sso
        issuer: https://sso.acme.io
        clientID: invoices
        clientSecret: {name: corp-sso-client, key: client-secret}
        namespaces: [invoices]
        # Only for a provider behind a private certificate authority: a
        # ConfigMap in the release namespace with its PEM certificate.
        caConfigMapRef: {name: corp-sso-ca, key: ca.crt}
```

- `platform.gateway.install` installs Envoy Gateway through Flux, pinned by
  digest, and the three GatewayClasses the reference compositions target:
  `pacto` (public, a LoadBalancer Service) and `pacto-internal` (a ClusterIP
  Service), each merging its Gateways into one proxy, and `pacto-models`
  (a ClusterIP Service per Gateway), which runs one proxy per model Gateway
  so Envoy AI Gateway can inject its extproc sidecar.
- `platform.certManager.install` installs cert-manager the same way. The issuers
  in `platform.allowed.issuers` are ClusterIssuers you create.
- Each install is refused outside profile platform, without Flux and when that
  implementation already runs. See the
  [Helm values reference](integrations/kubernetes/helm-reference.md).

## Ask for a route

The service names one configuration per offering, and the configurations
point at each other by name:

```yaml
configurations:
  - name: route
    ref: oci://ghcr.io/acme/pacto/http-route:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {host: invoices.apps.acme.io, visibility: public, tls: {certificate: tls}, auth: {policy: login}}
  - name: tls
    ref: oci://ghcr.io/acme/pacto/certificate:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {host: invoices.apps.acme.io, issuer: letsencrypt}
  - name: login
    ref: oci://ghcr.io/acme/pacto/oidc-auth:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {identityProvider: corp-sso, route: route}
```

`tls.certificate` names the configuration that provides the `certificate`
offering, and `route` the one that provides `http-route`: a name that points
at another offering is refused with `ParameterOutOfRange`, listing the
configurations that fit. The provider adapter renders each name as the object
it created for that configuration in the same environment.

A `public` route needs `tls`, or it is refused with `PublicRouteWithoutTLS`.
An offering whose producer ships a web UI may declare a `ui` block that
composes the same four offerings: `route`, `tls`, `hostname` (a
`dns-record`) and `login` (an `oidc-auth`). The UI stays inside the cluster
until `ui.expose` is on, and an exposed UI with no `login` slot is refused
with `UIExposedWithoutLogin`. The offering page's "Expose the UI" switch fills the four
slots from the catalog and shows the composite declaration.
A public route lands on the `pacto` GatewayClass and an `internal` one on
`pacto-internal`, so an internal route never reaches the public proxy.

## Share a gateway

Each route above runs a Gateway of its own. To put many services behind one
entry point with one certificate, create a gateway service and attach the
routes to it.

A gateway service runs no workload: it owns one configuration of the
`gateway` offering. Create it from the `shared-gateway` golden path and
place it in its environments like any other service. Its core sets the
GatewayClass (`class`: `public` or `internal`) and the `listeners`, each a
`protocol` (`http` or `https`), a `port` and a `hostname`. `tls.certificate`
and `dns.record` name configurations of the same service:

```yaml
service: {name: edge-gw, version: 1.0.0}
configurations:
  - name: gateway
    ref: oci://ghcr.io/acme/pacto/gateway:1.0.0@sha256:<digest>
    configuration: provisioning
    values:
      class: public
      listeners:
        - {protocol: https, port: 443, hostname: "*.apps.acme.io"}
      tls: {certificate: edge-gw-tls}
      dns: {record: edge-gw-dns}
  - name: edge-gw-tls
    ref: oci://ghcr.io/acme/pacto/certificate:2.0.0@sha256:<digest>
    configuration: provisioning
    values: {host: edge.apps.acme.io, issuer: letsencrypt}
  - name: edge-gw-dns
    ref: oci://ghcr.io/acme/pacto/dns-record:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {name: edge.apps.acme.io, type: CNAME}
```

A public gateway needs `tls.certificate`, or it is refused with
`PublicGatewayWithoutTLS`. The `dns-record` configuration leaves `target`
empty: the gateway points the record at the address it serves on.

### Attach a route

A route attaches to the gateway with two fields:

- `gateway` names the gateway service. When the change is planned, Pacto
  reads that service at the head of its repository in the same registry,
  pins it by digest and lists it in the plan's impact. If the gateway moves
  before you publish, the publish is refused with `PlanStale`. A name the
  registry does not hold, or a service that owns no gateway, is refused with
  `ParameterOutOfRange`.
- `interface` names one of the service's `interfaces[]`, and the route
  sends requests to that interface's `port`. An interface the service does
  not declare, or one with no `port`, is refused with
  `RoutePortNotAnInterface`.

```yaml
interfaces:
  - {name: api, type: openapi, ref: interfaces/openapi.yaml, port: 8080}
configurations:
  - name: route-edge-gw
    ref: oci://ghcr.io/acme/pacto/http-route:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {gateway: edge-gw, interface: api, host: invoices.apps.acme.io, visibility: public}
```

A public route behind a gateway takes the gateway's certificate, so it needs
no `tls` of its own; through a gateway with no certificate it is refused with
`PublicRouteWithoutTLS`. The composition then composes only the HTTPRoute,
attached to the shared Gateway of the gateway service in the same
environment. Until that Gateway exists the route reads `Composed` False with
the reason `GatewayMissing`.

### From the CLI

The same change as an edit of the service's published revision:

```bash
pacto block plan service/invoices --start revision:sha256:<digest> --registry ghcr.io/acme/pacto \
  --set 'add_configuration_refs=[{"name":"route-edge-gw","ref":"oci://ghcr.io/acme/pacto/http-route:2.1.0@sha256:<digest>","configuration":"provisioning","values":{"gateway":"edge-gw","interface":"api","host":"invoices.apps.acme.io","visibility":"public"}}]'
```

`pacto_block_plan` takes the same change as `edit.add_configuration_refs`.

While routes use a gateway, deleting or retiring the gateway service is
refused with `VersionInUse`, naming how many configurations still use it and
where they run, such as `3 configurations still use edge-gw`. A plan that
changes the gateway service lists every route behind it in its impact.

In an environment whose placement denies by default, the route renders a
NetworkPolicy that lets the gateway's pods reach the interface's port; see
[Allow only the traffic contracts declare](network-policies.md).

## Expose a gRPC interface

The `grpc-route` offering exposes a gRPC interface the way `http-route`
exposes an HTTP one, with a Gateway API GRPCRoute. It takes `host`,
`visibility`, `tls`, `gateway`, `interface` and `port`, with the same rules:

```yaml
interfaces:
  - {name: rpc, type: grpc, ref: interfaces/invoices.proto, port: 9090}
configurations:
  - name: rpc-edge-gw
    ref: oci://ghcr.io/acme/pacto/grpc-route:1.0.0@sha256:<digest>
    configuration: provisioning
    values: {gateway: edge-gw, interface: rpc, host: rpc.invoices.apps.acme.io, visibility: public}
```

## The allowed lists

Every value an offering field closes against a list is checked against the
list of the installation its environment targets. Lists are never merged
across installations.

| Field rule | Allowed when | Refused with |
|---|---|---|
| `x-pacto-allowed: domains` | The host equals an allowed domain or ends with `.` and one, ignoring case and a trailing dot; a host with `*` is refused | `HostNotAllowed` |
| `x-pacto-allowed: issuers` | The issuer is in the list | `IssuerNotAllowed` |
| `x-pacto-allowed: identity-providers` | The identity provider is in the list | `IdentityProviderNotAllowed` |
| `x-pacto-allowed: models` | The model class is in the list (`platform.allowed.models`); the `model` starter closes its `class` with it | `ClassNotOffered` |
| `x-pacto-allowed: storage-locations` | The backup storage location is in the list (`platform.allowed.storageLocations`); the `backup` starter closes its `storageLocation` with it | `StorageLocationNotAllowed` |

An empty list allows nothing. Where no list was read, such as
`pacto validate` offline or `pacto_check`, the field gets the note
`ALLOWED_LIST_UNCHECKED`: the value is checked when the provision is planned,
against the list of its environment, and an unread list there holds the
change for a person. An unread list never passes. Each refusal names the
allowed values and the next step; see the
[refusal reference](refusal-reference.md).

## A host belongs to one service

A suffix rule alone would let any team claim another team's host. So the
provision gate also refuses a host another service already holds, with
`HostNotAllowed` and `host is held by <service> in <environment>`: a
current, signed provisioning report of that service's route or certificate
for the host, read through your view of the fleet. When the gate cannot read
the provisioning reports of the environment, the check reads Unknown and a
person decides.

`host` is tunable on `http-route`, `grpc-route` and `certificate`: the
contract sets the default and an environment file may set its own. Every
Gateway of a class shares one proxy, so give each environment that shares a
cluster a host of its own:

```yaml
# environments/staging.yaml
route: {host: invoices-staging.apps.acme.io}
tls: {host: invoices-staging.apps.acme.io}
```

The `http-route` and `grpc-route` compositions check the same on the
cluster: a route whose host another route of its kind already serves on the
same proxy composes nothing and reads `Ready` False with the reason
`HostClaimed`, naming the route that holds the host. The route created
first keeps it.

## The compositions check the lists too

The Pacto gate covers changes made through Pacto. Anyone with RBAC on the
`catalog.pacto.trianalab.io` kinds can create a resource directly, so every
reference composition reads the lists from the ConfigMap
`<release>-idp-allowed` and checks them again. A host, issuer or identity
provider outside them composes nothing, and the resource reads `Ready` False
with the reason, which the adapter reports.

The `oidc-auth` composition copies an identity provider's client secret only
into the namespaces its entry lists in `namespaces` (none by default). A
resource in any other namespace gets no secret and no login.

## Certificates that expire

The certificate composition publishes the certificate's end of validity as
`status.expiresAt`. The resource raises `PROVISIONING_EXPIRING`, a warning
within 14 days of it and an error once past. Both golden
paths of the starter catalog require a `tls-certificate` readiness claim, so
a created service keeps its readiness below `minScore` until its owner shows
the certificate is Ready and renewing.

## DNS records

`platform.externalDNS.install` installs external-dns through Flux. It publishes
the host of every route and the record of every `dns-record` resource, only
under `platform.allowed.domains`, and removes a record when its route or resource
goes. A name outside the allowed domains is `HostNotAllowed`.

external-dns reaches your DNS zone through federated identity
(`platform.externalDNS.serviceAccountAnnotations`); a Secret of static keys is
refused under profile platform. The `dns-record` offering ships setup steps for
AWS, Google Cloud, Azure and any other provider, plus a prompt for an agent:

```bash
pacto block get offering/dns-record --registry ghcr.io/acme/pacto --setup aws
```

## Bring another gateway

The reference `http-route` composition targets the GatewayClass names only.
To use another Gateway API implementation:

1. Set `platform.gateway.install=false`. Flux removes the Envoy Gateway release and
   keeps its CRDs.
2. Install your implementation and create the GatewayClasses `pacto` and
   `pacto-internal` for it. The model compositions run on Envoy AI Gateway
   and target `pacto-models`, an Envoy Gateway class that merges no Gateways.

Routes and certificates keep serving HTTPS with the same contracts. The
reference `oidc-auth` composition composes an Envoy Gateway `SecurityPolicy`,
so with another implementation it reads `Composed` False with the reason
`SecurityPolicyNotServed`, raised as `PROVISIONING_NOT_READY` naming it.
Replace it with an `oidc-auth` composition for your implementation: publish
it as your own `oidc-auth` package, as
[Replace or remove an entry](starter-catalog.md#replace-or-remove-an-entry)
describes. Contracts do not change.
