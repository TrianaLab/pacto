# certificate

A TLS certificate for one host under the installation's allowed domains,
issued by [cert-manager](https://cert-manager.io) from one of the
installation's allowed ClusterIssuers.

## Before you use it

The platform team runs cert-manager (`platform.certManager.install` in the
Pacto operator chart installs it) and creates the ClusterIssuers. It lists
their names in `platform.allowed.issuers` and the domains in
`platform.allowed.domains`, then applies the `certificate` and
`certificate-cert-manager` Configuration packages of this catalog.

The Composition reads the installation's lists from the ConfigMap
`pacto-operator-idp-allowed` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `host` | tunable | a host under one of the allowed domains; an environment may set its own |
| `issuer` | contract | one of the allowed issuers |
| `durationDays` | tunable | 2 to 397, default 90 |
| `renewBeforeDays` | tunable | 1 to 60, default 30, below `durationDays` |

A host outside the allowed domains is refused with `HostNotAllowed`, an
issuer outside the allowed issuers with `IssuerNotAllowed` and a
`renewBeforeDays` that is not below `durationDays` with `ParameterNotBelow`,
before anything is applied.

## What the service reads

The Secret `<resource>-tls` holds `tls.crt` and `tls.key`; the resource
status names it in `secretName`. An http-route of the same service names
this configuration in `tls.certificate` and serves the certificate.

## Expiry

The resource status carries `expiresAt`, the certificate's expiry. Pacto
raises an attention item 14 days before it and an error once it is past. A
certificate cert-manager cannot issue reads not Ready with cert-manager's
message as the reason.

## Outputs

Every adapter writes the connection Secret keys `tls.crt` and `tls.key` and
the status `secretName`. `expiresAt` follows where the adapter reports it.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **certManager** (the starter offering's binding): tLS certificates issued
  by cert-manager from an allowed ClusterIssuer. No extensions.

The starter `certificate` offering binds certManager in every environment;
an environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
