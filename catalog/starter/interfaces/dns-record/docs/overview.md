# dns-record

A DNS record for one name under the installation's allowed domains,
published by [external-dns](https://kubernetes-sigs.github.io/external-dns/)
in the zone the platform team runs.

## Before you use it

The platform team runs external-dns with its `crd` source
(`platform.externalDNS.install` in the Pacto operator chart installs it,
limited to the allowed domains) and lists the domains in
`platform.allowed.domains`, then applies the `dns-record` and
`dns-record-external-dns` Configuration packages of this catalog.

The Composition reads the installation's lists from the ConfigMap
`pacto-operator-idp-allowed` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `name` | tunable | a name under one of the allowed domains; an environment may set its own |
| `type` | contract | `A`, `AAAA`, `CNAME` or `TXT` |
| `target` | tunable | the address, host or text, up to 255 characters; empty by default: leave it empty when a gateway's or a route's `dns.record` names the configuration, and it points the record at its address |
| `gateway` | contract | `<service>`, `<service>/<configuration>` or either with `@<environment>`: the shared gateway whose address the record points at |

With `gateway` set, Pacto fills `target` from the address in the gateway's
signed provisioning report when it plans the change. While no signed report
holds an address, the plan asks a person. A record that sets both `gateway`
and `target` is refused with `ParameterOutOfRange`.

A name outside the allowed domains is refused with `HostNotAllowed` before
anything is applied. A resource created directly outside the lists composes
nothing and reads not Ready with the same reason.

## What the service gets

The resource status names the record in `record`. external-dns removes the
record when the resource is deleted, so a record of a preview environment
goes when that environment does.

An http-route needs no dns-record: external-dns publishes its host from the
route.

## Outputs

Every adapter writes the status `record`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **externalDns** (the starter offering's binding): dNS records published by
  external-dns in the zone it manages. No extensions.

The starter `dns-record` offering binds externalDns in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
