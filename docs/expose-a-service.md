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
  digest, and the two GatewayClasses the reference compositions target:
  `pacto` (public, a LoadBalancer Service) and `pacto-internal` (a ClusterIP
  Service).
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
    ref: oci://ghcr.io/acme/pacto/http-route:2.0.0@sha256:<digest>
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
2. Install your implementation and create both GatewayClasses, `pacto` and
   `pacto-internal`, for it.

Routes and certificates keep serving HTTPS with the same contracts. The
reference `oidc-auth` composition composes an Envoy Gateway `SecurityPolicy`,
so with another implementation it reads `Composed` False with the reason
`SecurityPolicyNotServed`, raised as `PROVISIONING_NOT_READY` naming it.
Replace it with an `oidc-auth` composition for your implementation: publish
it as your own `oidc-auth` package, as
[Replace or remove an entry](starter-catalog.md#replace-or-remove-an-entry)
describes. Contracts do not change.
