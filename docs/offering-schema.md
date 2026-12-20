# Offering parameter rules

An offering's provisioning configuration schema is the space of values its
consumers may ask for. This page lists the rules Pacto applies to that schema
and the keywords an offering author may write into it. The same rules apply
to every offering: one your team writes, one accepted from an
[inferred offering](inferred-offerings.md) and one copied from the
[starter catalog](starter-catalog.md). `pacto validate`, `pacto_check`, the
acceptance and the provision gate answer with the same codes, listed in the
[refusal reference](refusal-reference.md).

## Closed, bounded and tiered

A schema is closed when every object sets `additionalProperties: false` and
every field has a type or an enum. An open schema is refused with
`OfferingSchemaOpen`, naming each open path, by `pacto validate` and at
acceptance, and its offering is never one you may consume.

| Rule | Refused with |
|---|---|
| The schema nests at most 32 schemas deep and declares at most 256 properties, checked before it is compiled | `SchemaTooLarge` |
| Every `default` is inside its own field's type, enum, bounds and pattern | `DefaultOutOfRange` |
| A consumer never writes a value inline for a `writeOnly` field or a field whose name holds `password`, `passwd`, `secret`, `token`, `key`, `credential`, `private` or `dsn`; the value is never echoed | `ParameterSensitive` |

A consumer sets a sensitive field to a Secret reference,
`{secretKeyRef: {name: <secret>, key: <key>}}`, with a Secret name and key
Kubernetes accepts. The [consume snippet](platform-offerings.md#consume-snippet)
writes one with the placeholder `<secret>`, which `pacto validate` refuses
until you name the Secret that holds the value. Pacto never reads the value
behind the reference: when the field has an enum, bounds, a pattern or an
installation list, the plan notes `SECRET_VALUE_UNCHECKED` and a person
decides.

## Keywords

JSON Schema validation ignores these keywords; Pacto reads them. A keyword
whose value names no known tier, list, offering or code makes the schema
open.

| Keyword | Value | Meaning |
|---|---|---|
| `x-pacto-tier` | `contract` or `tunable` | `contract` is set once for every environment and `tunable` may change per environment, within its bounds. A field with none reads `contract`. See [Offering parameters](contract-reference/environments.md#offering-parameters) |
| `x-pacto-allowed` | `domains`, `issuers`, `identity-providers`, `models` or `storage-locations` | The value must be in that list of the installation its environment targets. See [The allowed lists](expose-a-service.md#the-allowed-lists) |
| `x-pacto-dependency` | An offering name | The value names another configuration of the same consumer whose provider declares that offering; any other name is `ParameterOutOfRange`, and an unresolved one the note `DEPENDENCY_OFFERING_UNCHECKED` |
| `x-pacto-service` | A served name | On any property: the value names another service of the registry whose interface lists that name in `serves`. The plan reads that service at the head of its repository and pins it by digest; one the registry does not hold, or one that owns no configuration serving it, is `ParameterOutOfRange`. Today the plan resolves `gateway` alone, and an interface core with a use of another name is `InterfaceInvalid`. See [Share a gateway](expose-a-service.md#share-a-gateway) |
| `x-pacto-fills` | A map of sibling parameters to status paths | Beside `x-pacto-service`: names, for each sibling parameter, the status path of the used configuration that fills it. A value that is no map of strings, or one with no `x-pacto-service` beside it, makes the schema open |
| `x-pacto-interface` | The name of a sibling parameter | The value names one of the consumer's `interfaces[]` with a `port`, and that port fills the sibling when the configuration is provisioned; any other name is `RoutePortNotAnInterface` |
| `x-pacto-below` | The name of a sibling parameter | The value must stay below that parameter's, each read with its default when unset; otherwise `ParameterNotBelow`. The `certificate` offering keeps `renewBeforeDays` below `durationDays` with it |
| `x-pacto-owner` | `consumer` or `platform` | On an adapter's extensions field (pactoVersion 2.6): who sets it. See [Extensions](#extensions) |
| `x-pacto-refusal` | A code of the `parameters` family | On a `then` subschema: a value that fails it is refused with that code, and the subschema's `description` is the next step |

The `http-route` offering of the starter catalog uses four of them:

```json
{
  "properties": {
    "host": {"type": "string", "x-pacto-allowed": "domains", "x-pacto-tier": "contract"},
    "visibility": {"type": "string", "enum": ["internal", "public"], "x-pacto-tier": "contract"},
    "tls": {
      "type": "object",
      "additionalProperties": false,
      "properties": {"certificate": {"type": "string", "x-pacto-dependency": "certificate"}}
    }
  },
  "if": {"properties": {"visibility": {"const": "public"}}, "required": ["visibility"]},
  "then": {
    "required": ["tls"],
    "x-pacto-refusal": "PublicRouteWithoutTLS",
    "description": "name a certificate configuration in tls.certificate, or make the route internal"
  }
}
```

To give a node more than one coded rule, put each `if` and `then` pair in
its own member of an `allOf` that holds nothing else. Any other `allOf`
makes the fields under it read `contract`.

Pacto reads the lists from the installation's advertisement and the
promoter's flags only. A composition that enforces them for resources
created outside Pacto reads the same chart values from the ConfigMap
`<release>-idp-allowed`, as the
[reference compositions](expose-a-service.md#the-compositions-check-the-lists-too)
do.

## Extensions

An adapter of a [canonical interface](contract-reference/interface.md)
declares the fields only it understands, such as an RDS instance class, in
its configuration named `extensions`. A consumer sets them under
`values.extensions.<adapter key>`, beside the core values. `pacto check` and
the plan apply these rules:

- The extensions schema is closed (`OfferingSchemaOpen`).
- Each field keeps `x-pacto-tier` and declares its owner with
  `x-pacto-owner`: `consumer` (the default) or `platform`, which only the
  offering's binding sets.
- A consumer-owned field is optional: listing one in `required` is
  `ExtensionRequired`. An absent field leaves the adapter's own default.
- A field named like a core field is `ExtensionShadowsCore`.
- A value set by the other owner is `ExtensionOwnerMismatch`.
- A `writeOnly` or `format: password` field is sensitive: a literal is
  `ParameterSensitive` and no message carries its value.
- A consumer that sets an extension gets the warning
  `EXTENSION_NOT_PORTABLE`: its configuration works only where that adapter
  is bound.

## Pin by digest

A consumer names an offering by version and digest, such as
`oci://ghcr.io/acme/pacto/postgresql:1.0.0@sha256:<digest>`, so what it
asked for never changes under it. The consume snippet writes that form, and
[`pacto lock`](lockfile.md) pins a reference that lacks it. An offering
reference without a digest is `OfferingRefNotPinned`: an error with
`pacto validate --profile platform` and a warning without it. The provision gate
holds such a change for a person with the same code.

## Name the offering an XRD backs

An XRD names its offering with the annotation `pacto.trianalab.io/offering`
when no kind can spell it, such as `http-route` on the kind `Route`. The
operator's mapper and the provider adapter read it with the same rule; see
[Inferred offerings](inferred-offerings.md).

## What an adapter reports

A composition can publish `status.expiresAt` (RFC 3339), and the message of
a `Ready` condition that is `False` says why the resource is not ready. The
first-party adapter reads both into its report, and any adapter sends them
with `pacto evidence provisioned --expires-at` and `--reason`. See
[Provider reports](provider-reports.md#provisioning-reports).

## Setup steps

A block that needs a cloud account or an external service ships its setup
steps inside its bundle:

- `docs/setup/aws.md`, `docs/setup/gcp.md`, `docs/setup/azure.md` and
  `docs/setup/generic.md`: copy-paste commands for each provider, at most
  64 KiB each;
- `docs/setup/agent-prompt.md`: a prompt that has an agent run them.

The block's readiness claims check that the setup is done, such as a DNS
zone that answers. Read the steps with
`pacto block get offering/<name> --registry <registry> --setup <provider>`.
A provider outside the four, or one the block ships no steps for, is
`ArgumentInvalid`.
