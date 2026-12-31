# Contract

A Pacto contract is one YAML file, `pacto.yaml`, that says what a service is and
what it needs to run: its interfaces, dependencies, configuration, capabilities
and readiness. This section is the field-by-field reference. An empty
`pacto.yaml` is a valid contract; see [the smallest contract](#the-smallest-contract).

The fields are split across [contract sections](#sections), [configuration and policy](#configuration-and-policy), [dependencies and state](#dependencies-and-state), [readiness](#readiness), [publish](#publish), [checks](#checks) and [environments](#environments). The rules are in [validation layers](#validation), [overrides](#overrides) and [change classification](#diff), and what Pacto infers beside the contract in the [inferred record](#inferred-record). This page covers the bundle layout all of them assume.

Each `interfaces`, `configurations` and `policies` entry points at a schema you already have: an OpenAPI document, an AsyncAPI event definition, a gRPC service descriptor or a JSON Schema. Every referenced file must parse as JSON or YAML; see [interface types](#interface-types).

[The model](../how-pacto-works.md#declaration-versus-observation) explains what the
contract states and what it leaves to the platform.

---

## Schemas

The canonical JSON Schemas, one per `pactoVersion`:

| Schema | Changes | Supported |
|---|---|---|
| [`pacto-v2.0.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.0.schema.json) | the first 2.x format | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.1.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.1.schema.json) | `publish`, `checks`, external dependencies and the `mcp` interface type | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.2.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.2.schema.json) | the interface `lifecycle`, `compatibilityEpoch` and `guarantees` and dependency `requires` | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.3.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.3.schema.json) | `environments` | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.4.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.4.schema.json) | `service.domain`, `service.offering`, `service.summary`, `service.lifecycle`, `service.template` and `service.origin`, and `values` and a `configuration` selector beside a configuration `ref` | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.5.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.5.schema.json) | makes `pactoVersion`, `service`, `service.name` and `service.version` optional and adds an interface `port` and `breaks` | [window](../support-policy.md#contract-versions) |
| [`pacto-v2.6.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.6.schema.json) | the newest; makes `environments[].file` optional and adds [`interface`](#interface) and `service.implements` | [window](../support-policy.md#contract-versions) |

A contract is validated against the schema of its [`pactoVersion`](#pactoversion), or of the newest version when it declares none.

---

## Bundle structure

A Pacto bundle is a self-contained directory (or OCI artifact) with the following layout:

```text
/
├── pacto.yaml
├── interfaces/              ← optional
│   ├── openapi.yaml
│   ├── service.yaml
│   └── events.yaml
├── configuration/           ← optional
│   └── schema.json
├── environments/            ← optional
│   ├── staging.yaml
│   └── production.yaml
├── policy/                  ← optional
│   └── schema.json
├── docs/                    ← optional
│   ├── README.md
│   ├── architecture.md
│   ├── runbook.md
│   └── integration.md
└── sbom/                    ← optional
    └── sbom.spdx.json
```

Only `pacto.yaml` is required. All other directories are optional. Include a directory when your contract references files in it. Validation checks that every file referenced by `pacto.yaml` exists within the bundle.

When you run `pacto push`, Pacto packages the bundle as a versioned, content-addressed OCI artifact. You can store it in any OCI registry and pull it from any team, service or environment.

### `docs/`: optional documentation

Files in `docs/` are **informational metadata**. They travel with the contract and are ignored by validation and diff classification.

Typical content:

- Service overview: what the service does and its purpose within the platform
- Architecture notes: internal design, data flow and key dependencies
- Operational runbooks: incident response, scaling procedures and known failure modes
- Integration guides: how consumers use the service's interfaces

### `sbom/`: optional Software Bill of Materials

Files in `sbom/` are also **informational metadata**. They travel with the contract and are ignored by validation.

`pacto diff` includes SBOM files in its output. When both the old and new bundles contain an SBOM, `pacto diff` reports package-level changes (added, removed, version, license or supplier modified). These changes are informational and leave the overall diff classification unchanged.

**Supported formats:**

| Format | File extension | Spec version |
|--------|---------------|--------------|
| [SPDX](https://spdx.dev/) | `.spdx.json` | 2.3 |
| [CycloneDX](https://cyclonedx.org/) | `.cdx.json` | 1.5 |

Pacto auto-detects the format by file extension. Place one or more SBOM files directly in the `sbom/` directory. Pacto reads only the top level of `sbom/`.

**Generating an SBOM:**

Use any standard tool ([Syft](https://github.com/anchore/syft), [Trivy](https://github.com/aquasecurity/trivy), [cdxgen](https://github.com/CycloneDX/cdxgen)) writing SPDX/CycloneDX JSON into `sbom/`.

---

## The smallest contract

An empty `pacto.yaml` is a valid contract. One line names the service:

```yaml
service: {name: payments}
```

Pacto fills what the file leaves out and says where each value came from. An
empty `pacto.yaml` beside a chart named `payments` reads:

```console
$ pacto validate .
. is valid (pactoVersion 2.6 from this CLI, service.name payments from chart/Chart.yaml:2, service.version not declared)
```

An absent `pactoVersion` reads as the newest version the CLI supports. An
absent `service.name` is read from the first of these that names it:

1. `name` in a `Chart.yaml`
2. `metadata.name` in a `kustomization.yaml`, or the single service of a Compose file
3. the `org.opencontainers.image.title` label in a `Dockerfile`
4. the `app.kubernetes.io/name` label in a Kubernetes manifest
5. the folder name

A file `.pactoignore` leaves out is never read. When two folders end up with
the same name and at least one of them was inferred, the operational graph
drops the inferred ones and reports a `SERVICE_NAME_COLLISION` limitation, so
an inferred name never joins another service. In `pacto ci`, a folder whose
inferred name is the one its own published baseline declares is that service,
so it joins it without a collision.

`pacto pack`, `pacto push` and `pacto publish` need a declared `service.name`
(`PUBLISH_NEEDS_SERVICE_NAME`) and `service.version`
(`PUBLISH_NEEDS_SERVICE_VERSION`), and write `pactoVersion` into the bundled
`pacto.yaml`. Every published contract declares all three. Every other section
is optional.

---

## Contract sections { #sections }

The fields that name a service, say who owns it and list what it exposes:
`pactoVersion`, `service`, `interfaces`, `capabilities`, `metadata` and
`extensions`. Configuration and policy are in [Configuration and policy](#configuration-and-policy);
dependencies and state are in
[Dependencies and state](#dependencies-and-state); readiness is in
[Readiness](#readiness).

### `pactoVersion`

The contract specification version: `"2.0"`, `"2.1"`, `"2.2"`, `"2.3"`, `"2.4"`, `"2.5"` or `"2.6"`.

- 2.1 adds [`publish`](#publish), [`checks`](#checks), external
  dependencies and the `mcp` interface type.
- 2.2 adds the [interface lifecycle](#interface-lifecycle), an interface's
  [`compatibilityEpoch`](#compatibility-epoch), its [`guarantees`](#guarantees) and
  [`dependencies[].requires`](#required-guarantees).
- 2.3 adds [`environments`](#environments).
- 2.4 adds [`service.domain`](#business-domain),
  [`service.offering`](#platform-offering), [`service.summary`](#summary), the
  [service lifecycle](#service-lifecycle),
  [`service.template`](#golden-path-template) and
  [`service.origin`](#service-origin), and `values` and a
  [`configuration`](#selecting-a-configuration) selector
  beside a configuration `ref`.
- 2.5 makes `pactoVersion`, `service`, `service.name` and `service.version`
  optional (see [the smallest contract](#the-smallest-contract)),
  derives a dependency `name` from its `ref`, defaults `required` to `true`,
  accepts `compatibility: unknown` and adds an interface `port` and
  [`breaks`](#breaks).
- 2.6 makes [`environments[].file`](#an-environment-without-a-values-file)
  optional.

Each version accepts every contract of the version before it.
[Versions](../support-policy.md#versions) lists the Pacto core and operator
releases each version needs.

```yaml
pactoVersion: "2.0"
```

The version picks the JSON Schema the contract is validated against:
[`pacto-v2.0.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.0.schema.json),
[`pacto-v2.1.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.1.schema.json),
[`pacto-v2.2.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.2.schema.json),
[`pacto-v2.3.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.3.schema.json),
[`pacto-v2.4.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.4.schema.json),
[`pacto-v2.5.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.5.schema.json)
or
[`pacto-v2.6.schema.json`](https://github.com/TrianaLab/pacto/blob/main/pkg/validation/schema/pacto-v2.6.schema.json).
Any other value fails to load with `PARSE_ERROR` (`unsupported pactoVersion "3.0"; supported: 2.0,
2.1, 2.2, 2.3, 2.4, 2.5, 2.6`). See [Validation layers](#validation).

---

### `service`

Identifies the service. A `"2.5"` contract may leave out `service`, `name`
and `version`; see [the smallest contract](#the-smallest-contract).

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes (2.0 to 2.4) | Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$` |
| `version` | string | Yes (2.0 to 2.4) | Parses as semver (for example `2.1.0`). See the note below |
| `owner` | [OwnerInfo](#ownerinfo) | No | Object only (string form removed) |
| `domain` | string | No | Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 63 characters. pactoVersion 2.4 |
| `offering` | string | No | Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 63 characters. pactoVersion 2.4 |
| `summary` | string | No | 1 to 200 characters on one line with no control characters. pactoVersion 2.4 |
| `lifecycle` | object | No | pactoVersion 2.4. See [service lifecycle](#service-lifecycle) |
| `template` | object | No | pactoVersion 2.4. See [golden path template](#golden-path-template) |
| `origin` | object | No | pactoVersion 2.4. See [service origin](#service-origin) |
| `implements` | object | No | The canonical interface the contract implements. pactoVersion 2.6. See [Implements](#implements) |
| `external` | string | No | The canonical identity of the external system the contract describes, for example `stripe` or `host/corp-legacy.example`; the `dependencies[].identity` pattern, at most 253 characters. pactoVersion 2.5 |

`service` carries identity only. The contract has no `image` or `chart` field:
how you build and deploy a service is a delivery concern that lives outside the
contract.

!!! note "`version` is parsed leniently, so write it strictly"
    Pacto accepts any version that
    [Masterminds/semver](https://github.com/Masterminds/semver) can parse. That
    parser fills in the parts you leave out and accepts a leading `v`, so `1`, `0.1` and `v0.1`
    all validate and all mean `0.1.0`-style coerced versions. `1.2.3.4`, `abc`, a
    capital `V1.0.0` and anything with surrounding whitespace are rejected with
    `INVALID_SEMVER`.

    Later steps keep the coerced string as written, so that string is what gets
    published. `pacto push` tags the artifact with the literal string, and two
    contracts written `1` and `1.0.0` become two different tags of the same
    version. Write the full `MAJOR.MINOR.PATCH` and skip the `v`.

#### Business domain

`service.domain` names the business domain the service belongs to, such as
`payments`. The [operational graph](../operational-graph-reference.md#business-domains)
groups services by it. Use the same value in every contract of the domain. The
value is a lowercase slug, so `Payments` and `payments` can never become two
domains.

```yaml
pactoVersion: "2.4"
service:
  name: payments-service
  version: 2.1.2
  domain: payments
```

The business domain differs from the registry path in a service's key, such as
`ghcr.io/acme`, which the dashboard shows as Registry. A `"2.0"` to `"2.3"`
contract that sets `domain` reports `NEEDS_PACTO_2_4`.

#### Platform offering

`service.offering` names the kind of offering a service provides to other
teams, such as `postgresql` or `shared-config`. The
[operational graph](../operational-graph-reference.md#platform-offerings) lists
providers of the same offering together. The value is an open lowercase slug:
a new kind of offering needs no change to Pacto. The offering is unrelated to
[`capabilities`](#capabilities), which are assertions the service makes about
itself.

#### Summary

`service.summary` is a one-line purpose that the graph shows next to the
service, such as on an offering's provider list.

```yaml
pactoVersion: "2.4"
service:
  name: postgresql
  version: 16.0.1
  offering: postgresql
  summary: Primary relational database for transactional data
```

A `"2.0"` to `"2.3"` contract that sets `offering` or `summary` reports
`NEEDS_PACTO_2_4`.

#### Service lifecycle

`service.lifecycle` retires a whole service on a schedule its consumers can
see, with the fields of the [interface lifecycle](#interface-lifecycle):

```yaml
pactoVersion: "2.4"
service:
  name: postgresql
  version: 16.1.0
  offering: postgresql
  lifecycle:
    deprecated: "2026-11-01"
    sunset: "2027-06-30"
    successor: oci://ghcr.io/acme/pacto/postgresql:17.0.0
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `deprecated` | string | Yes | `YYYY-MM-DD`. The date the service was deprecated |
| `sunset` | string | No | `YYYY-MM-DD`, not before `deprecated`. The date from which the service may be retired |
| `successor` | string | No | An absolute URL, such as the `oci://` reference of the service that replaces this one |

Consumers that reach the service through a dependency or a configuration
reference are warned with `DEPENDENCY_SERVICE_DEPRECATED`, then
`DEPENDENCY_SERVICE_SUNSET` from the sunset date; see
[Validation layers](#configuration-references-stage).
`pacto diff` reports the schedule
([change classification](#service-identity)). A `"2.0"` to `"2.3"`
contract that sets `lifecycle` reports `NEEDS_PACTO_2_4`.

#### Golden path template

`service.template` marks the contract as a
[golden path](../developers.md#golden-paths), which `pacto init --from` copies into a new
service:

```yaml
pactoVersion: "2.4"
service:
  name: http-service
  version: 1.0.0
  owner: {team: platform}
  summary: An HTTP API on the platform runtime with a PostgreSQL database and the HTTP baseline policy
  template:
    plugins:
      - name: dockerfile
        description: A Dockerfile for a Go HTTP service
      - name: github-actions
        description: A CI workflow that validates and publishes the contract
        options: {go-version: "1.27"}
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `plugins` | array | No | 1 to 32 [generate plugins](#plugins) a person may run when they create a service. `template` may be `{}` |
| `plugins[].name` | string | Yes | Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 63 characters. Pacto runs the `pacto-plugin-<name>` binary it finds. Listed once: a repeat reports `DUPLICATE_TEMPLATE_PLUGIN` |
| `plugins[].description` | string | No | 1 to 200 characters on one line with no control characters |
| `plugins[].options` | map of string | No | At most 32 entries, each value at most 1024 characters. Passed to the plugin |
| `ladder` | string | No | `"2.6"`. Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 63 characters. The ladder the services created from the path follow. The platform map stores the assignment, so a created service's contract never names it |
| `skeletons` | array | No | `"2.6"`. 1 to 16 languages a service may start from. `pacto init --from --language <id>` picks one |
| `skeletons[].id` | string | Yes | Pattern: `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, at most 63 characters, such as `go`, `python`, `java`, `node` or `dotnet`. Listed once: a repeat reports `DUPLICATE_TEMPLATE_SKELETON` |
| `skeletons[].name` | string | No | 1 to 63 characters with no control characters, such as `.NET` |
| `skeletons[].ref` | string | Yes | A folder of the bundle (`skeletons/<id>`), an `oci://` reference pinned by digest or an `https://` git repository pinned by a full commit (`#<40 hex>`). A tag or a branch is refused |

- `service.summary` describes the golden path.
- Creation removes the path's `service.offering`, and the
  [operational graph](#golden-paths-reference) gives a golden path no
  offering membership.

#### Service origin

`service.origin` records the golden path a service was created from:

```yaml
pactoVersion: "2.4"
service:
  name: gift-cards
  version: 0.1.0
  owner: {team: checkout}
  domain: commerce
  origin:
    ref: oci://ghcr.io/trianalab/pacto/catalog/http-postgres:1.3.1
    digest: sha256:077937b6249c6a7e1e47d7affdc54e6d4c57c14f3e339e0092d43a12b2659649
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `ref` | string | Yes | 1 to 512 characters with no control characters. An `oci://` reference or a directory path: any other scheme or an `oci://` reference that does not parse reports `INVALID_ORIGIN_REF` |
| `digest` | string | Yes | Pattern: `^sha256:[a-f0-9]{64}$`. The content digest of the golden path bundle, as `pacto.lock` records it |
| `skeleton` | string | No | `"2.6"`. The id of the skeleton the service started from, which an upgrade merges again |

- `pacto init --from` and `pacto_block_plan` with start `golden_path` write it, and the graph shows it
  labelled declared.
- A golden path derived from another golden path sets both fields.
- Changes to either field are non-breaking
  ([change classification](#service-identity)).
- A `"2.0"` to `"2.3"` contract that sets `template` or `origin` reports
  `NEEDS_PACTO_2_4`.

#### OwnerInfo

Structured ownership metadata. All fields are optional but at least one must be present. The field you set decides the canonical owner key that the graph groups by. See [Ownership and the canonical owner key](../operational-graph-reference.md#ownership-and-the-canonical-owner-key).

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `team` | string | No | The team's bare name, such as `billing`: usually the `team` label on its workloads. `pacto init` and `pacto_check` flag a `team/` prefix |
| `dri` | string | No | Directly Responsible Individual |
| `contacts` | [OwnerContact](#ownercontact)[] | No | Contact points |

#### OwnerContact

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `type` | string | Yes | One of: `email`, `url`, `group`, `oncall`, `chat`, `other` |
| `value` | string | Yes | Non-empty |
| `purpose` | string | No | One of: `ownership`, `support`, `escalation`, `oncall`, `notifications` |

**Examples:**

```yaml
# Structured form (the owner is always an object)
service:
  owner:
    team: foundations
    dri: eduardo.diaz
    contacts:
      - type: email
        value: foundations@acme.com
        purpose: ownership
      - type: chat
        value: "#foundations"

# Minimal object form (at least one field required)
service:
  owner:
    team: payments
```

---

### `interfaces`

Declares the service's communication boundaries. Optional: a service with no network interfaces, such as a batch job or shared library, can omit this section. The `ref` field points at the spec you already publish: an OpenAPI document, an AsyncAPI document, a gRPC service descriptor or the MCP tools a service exposes. Pacto reads that spec in place.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes | Non-empty. Must be unique across interfaces |
| `type` | string | Yes | Enum: `openapi`, `asyncapi`, `grpc`, `mcp` (2.1) |
| `ref` | string | Yes | Non-empty. Path to the spec file within the bundle |
| `visibility` | string | No | Enum: `public`, `internal`. Default: `internal` |
| `lifecycle` | object | No | 2.2. See [interface lifecycle](#interface-lifecycle) |
| `guarantees` | object | No | 2.2. Behavior consumers may rely on. See [Guarantees](#guarantees) |
| `compatibilityEpoch` | integer | No | 2.2. Minimum `0`. Default: `0`. See [Compatibility epoch](#compatibility-epoch) |
| `port` | integer | No | 2.5. `1` to `65535`. The port the interface listens on. Several interfaces may share one port |

#### Interface types

| Value | Spec kind |
|---|---|
| `openapi` | OpenAPI document for HTTP/REST traffic |
| `asyncapi` | AsyncAPI document for event-driven communication |
| `grpc` | gRPC service descriptor |
| `mcp` | The tools a service such as an AI agent exposes, as an MCP `tools/list` result. See [an agent is a service](#an-agent-is-a-service) |

!!! note
    Interface names must be unique within a contract. Every interface requires a non-empty `ref` (`SCHEMA_VIOLATION` otherwise), and the referenced file must exist in the bundle (`FILE_NOT_FOUND` otherwise). A `.json`, `.yaml` or `.yml` ref must also parse (`INVALID_INTERFACE_SPEC` otherwise). For any other extension, such as a gRPC `.proto`, Pacto checks only that the file exists. `pacto diff` reports a declared or dropped `port` as non-breaking and a moved one as potentially breaking. Declare health and metrics endpoints as [capabilities](#capabilities).

#### Interface lifecycle

A provider retires an interface on a schedule its consumers can see. A
`lifecycle` marks the interface deprecated:

```yaml
interfaces:
  - name: orders-v1
    type: openapi
    ref: interfaces/orders-v1.yaml
    lifecycle:
      deprecated: "2026-10-01"
      sunset: "2027-04-01"
      successor: orders-v2
  - name: orders-v2
    type: openapi
    ref: interfaces/orders-v2.yaml
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `deprecated` | string | Yes | `YYYY-MM-DD`. The date the interface was deprecated |
| `sunset` | string | No | `YYYY-MM-DD`, not before `deprecated`. The date from which the interface may be removed |
| `successor` | string | No | Another interface of this service, or an absolute URL such as an `oci://` reference to another service |

`pacto validate --closure` warns a consumer about each deprecated interface of
the services it depends on; see [Dependency closure](#dependency-closure).
A dependency names a service and not an interface, so the consumer is warned about
every deprecated interface of that service. `pacto diff` reports the schedule;
see [change classification](#diff-interfaces).

#### Guarantees

`guarantees` declares the behavior a consumer may rely on, in a closed
vocabulary: an unknown key fails to load.

| Guarantee | Value | For | Stronger value |
|---|---|---|---|
| `delivery` | `at-most-once` or `at-least-once` | events | Neither: they trade loss for duplicates |
| `ordering` | `per-key` or `global` | events | `global`, which also orders every key |
| `dedupeWindow` | duration | events | Longer |
| `retention` | duration | events | Longer |
| `idempotent` | boolean | calls | `true` |
| `timeout` | duration | calls | Shorter |
| `profile` | `"1"` | both | The vocabulary version. Omitted means `1` |

A duration is written like `500ms`, `5m` or `168h`.

```yaml
interfaces:
  - name: order-events
    type: asyncapi
    ref: interfaces/events.yaml
    guarantees:
      delivery: at-least-once
      ordering: per-key
      dedupeWindow: 10m
      retention: 168h
```

A consumer lists what it relies on in
[`dependencies[].requires`](#required-guarantees).
[`pacto diff`](#diff-interfaces) classifies a removed or weakened guarantee as
breaking.

#### Compatibility epoch

Raise `compatibilityEpoch` when an interface's behavior changes incompatibly
while its spec stays the same, for example when an `amount` field switches from
cents to euros. `pacto diff` reports the change as `BREAKING` with the
interface's name in the reason, so `pacto impact` lists the consumers to review.

```yaml
interfaces:
  - name: payments-api
    type: openapi
    ref: interfaces/openapi.yaml
    compatibilityEpoch: 2
```

An epoch only goes up. Lowering it is also `BREAKING`, because consumers that
adapted to the higher epoch break in turn. A `"2.0"` or `"2.1"` contract that
sets it reports `NEEDS_PACTO_2_2`.

#### Interfaces at runtime

The Kubernetes operator checks two fields of a running interface: `type` and
`visibility`.

- **`type`.** The operator sends a probe to the port and looks at the protocol
  that answers. `openapi` accepts HTTP/1 or HTTP/2 and `grpc` accepts HTTP/2.
  Anything else is `INTERFACE_PROTOCOL_MISMATCH`. A TLS port, no answer and
  `asyncapi` stay unverified.
- **`visibility`** (`internal` when omitted). It is contradicted only when the
  operator sees an address outside private networks: a public `externalIPs`
  entry, or a `LoadBalancer` Service (without an internal load balancer
  annotation) or an Ingress whose status carries a public IP or hostname. That
  is `INTERFACE_VISIBILITY_MISMATCH`. A `NodePort` Service, an internal or
  address-less load balancer and an HTTPRoute leave exposure unknown, so the
  field stays unverified. A `public` interface seen only in-cluster also stays
  unverified, because a gateway the operator cannot see may expose it.

A field the operator cannot check leaves the contract status unchanged. See
[Runtime conformance](../runtime-conformance.md#the-kubernetes-node-agent).

---

### `capabilities`

Optional. Declares standard observability capabilities (`health`, `metrics`) or custom `extension` capabilities. Use this section to tell the platform that a service exposes health and metrics endpoints.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `type` | string | Yes | Enum: `health`, `metrics`, `extension` |
| `ref` | string | Conditional | Required for `extension` only. A namespaced identifier (e.g. `example.com/custom`). Not allowed for `health`/`metrics` |
| `binding` | [Binding](#capability-binding) | No | Standard types only (`health`/`metrics`). Binds the endpoint to a declared interface. Not allowed for `extension` |

#### Capability binding

Binds a standard capability endpoint (`health`/`metrics`) to a declared interface so a collector can probe it. `binding.type` is a **closed set** and `http` is the only supported transport in this release. Any other transport fails structural validation.

A binding resolves as follows:

- `binding.type: http` means the capability is probed over **HTTP**.
- `binding.interface` names the declared interface that provides the **address and port** for the probe. It is the platform-neutral counterpart of the Kubernetes CR's `spec.target.interfaceBindings[].interface`, which resolves to a concrete Kubernetes Service port. The capability path is independent of that interface's OpenAPI, AsyncAPI or gRPC specification.
- `binding.path` is relative to the resolved endpoint.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `type` | string | Yes | Enum: `http` (only supported transport; any other value fails validation) |
| `interface` | string | Yes | Must match a declared `interfaces[].name`: the interface whose platform binding provides the address and port (`CAPABILITY_INTERFACE_UNKNOWN` otherwise) |
| `path` | string | No | Application path relative to the resolved endpoint. Must start with a single `/` and carry no scheme/host/fragment (`CAPABILITY_PATH_INVALID` otherwise) |

```yaml
capabilities:
  - type: health
    binding:
      type: http
      interface: rest-api
      path: /health
  - type: metrics
    binding:
      type: http
      interface: rest-api
      path: /metrics
  - type: extension
    ref: example.com/tracing
```

You can declare a `health` or `metrics` capability with no binding, for another collector to verify. The Kubernetes integration, with no endpoint to probe, reports an unbound capability as Unsupported/Unknown. An `extension` capability requires a namespaced `ref` and cannot declare a binding. Pacto lists each extension in `coverage.unverified` as `capabilities[ref=<ref>]` until a producer trusted for that ref [reports on it](../operational-graph-reference.md#extension-capability-reports). A reported extension is a required assertion on a running revision, or the current one when none runs: absent is NonCompliant; stale or about another revision is Unknown.

---

### `metadata`

Optional. Free-form key-value pairs for organizational use. Pacto validates only the type.

```yaml
metadata:
  team: payments
  tier: critical
  on-call: "#payments-oncall"
```

The schema sets `additionalProperties: false` at every level except inside `metadata`, so an unknown field fails validation.

!!! tip
    `metadata` is a deliberate extension point for tooling. Platform teams use it to attach signals that their CI or deployment systems read from a contract. Provisioning adapters map a provider's `service.offering` to their implementation, so infrastructure contracts need no provider labels. See [Infrastructure contracts](#infrastructure-contracts).

---

### `extensions`

Optional. A free-form object for forward-compatible, namespaced extension data outside the core contract model. Use `metadata` for organizational key-value pairs and `extensions` for structured data that future Pacto features or third-party tools interpret. Namespace each key, for example with a domain, to avoid collisions. In this release Pacto validates only the type.

```yaml
extensions:
  example.com/custom-tool:
    enabled: true
```

## Configuration and policy

Two fields: `configurations` lists the settings a service reads at runtime, and
`policies` lists the rules its contract must follow. Both point at a JSON Schema,
so tools can check values and contracts before anything ships. The other sections are in [Contract sections](#sections),
[Dependencies and state](#dependencies-and-state) and
[Readiness](#readiness).

### `configurations`

Declares the named configuration **inputs** the service reads at runtime. Platform provisioning APIs, Helm deployment values and Kubernetes ConfigMaps describe related but separate things; see [Reusing a schema you already have](#reusing-a-schema-you-already-have). Optional: a service with no configuration input can omit this section.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes | Non-empty identifier for the configuration entry |
| `required` | boolean | Yes | Whether the configuration is mandatory. `true` = its confirmed absence at runtime is a violation; `false` = optional. Has no default, so every entry must set it |
| `schema` | string | Conditional | Non-empty. Must reference a file in the bundle. Required if `ref` is not set |
| `ref` | string | Conditional | Non-empty. OCI or local reference to another Pacto contract. Required if `schema` is not set |
| `configuration` | string | No | Non-empty, only with `ref`. Names the configuration of the referenced contract this entry takes values for. pactoVersion 2.4. See [Selecting a configuration](#selecting-a-configuration) |
| `values` | object | No | Must conform to the schema: the local `schema`, or the selected configuration schema of the `ref`. Beside a `ref`, pactoVersion 2.4 |
| `env` | map of string | No | Only with `ref`. The environment variable the workload reads each connection key as, keyed by the key. pactoVersion 2.6. See [Name what the app reads](#name-what-the-app-reads) |

With `schema`, the configuration schema is a local file, and validation checks that it exists in the bundle and parses. With `ref`, the entry points at another Pacto contract that owns the schema. Pacto fetches that contract, checks the values against the schema of the configuration it selects, records the reference as an edge in the graph and pins it by digest in [`pacto.lock`](#lockfile); see [External configuration schema reference](#external-configuration-schema-reference). **`schema` and `ref` are mutually exclusive**, and `configuration` needs a `ref`.

Required configuration keys are derived from the JSON Schema's `required` array.

The optional `values` field provides default configuration values validated against the schema. Beside a `ref`, `values` need pactoVersion 2.4 (`NEEDS_PACTO_2_4` otherwise). Values document expected defaults or provide environment-specific overrides through the `--set` and `--values` flags (see [Contract overrides](#overrides)). To check the values each environment uses against the schema, list them in [`environments`](#environments).

!!! tip
    `pacto push` packages every file the contract references, the configuration schema included, into a self-contained OCI artifact.

#### External configuration schema reference

You can reference another Pacto contract that owns a configuration schema, so you keep only one copy of it. By convention the referenced bundle keeps that schema at `configuration/schema.json`, which is where `pacto init` scaffolds it:

```yaml
configurations:
  - name: platform
    ref: oci://ghcr.io/acme/platform-config-pacto:1.0.0
    required: true
```

A platform team publishes one configuration contract and every service references it. [`pacto lock`](#lockfile) follows the chain with cycle detection, so a referenced contract that has its own `configurations[].ref` is resolved and pinned to the end of the closure.

In 2.4, `values` beside the `ref` are the defaults, each
[environment](#environments) file merges on top and Pacto checks the result
against the referenced schema:

```yaml
pactoVersion: "2.4"
configurations:
  - name: database
    ref: oci://ghcr.io/trianalab/pacto/catalog/postgresql:1.3.0
    configuration: provisioning
    required: true
    values:
      class: medium
      version: "17"
      storageGi: 50
```

In a `"2.0"` to `"2.3"` contract, environment values for a `ref` are checked
too. Only 2.4 reports `ENVIRONMENT_VALUES_MISSING` for a required `ref`
configuration an environment leaves out, because only 2.4 can give defaults.

#### Selecting a configuration

The referenced contract may declare several configurations. Pacto picks one:

| The entry | The referenced contract | Result |
|---|---|---|
| Sets `configuration` | Declares that configuration | That configuration |
| Sets `configuration` | Declares no such configuration | `CONFIG_REF_UNKNOWN_CONFIGURATION`, with a suggestion |
| Omits `configuration` | Declares exactly one | That configuration |
| Omits `configuration` | Declares none | `CONFIG_REF_UNKNOWN_CONFIGURATION` |
| Omits `configuration` | Declares more than one | `CONFIG_REF_AMBIGUOUS` |

Both codes are errors in 2.4 and warnings in older contracts, which can carry
no selector. A selected configuration that is itself a `ref` is followed up to
eight refs deep, and a cycle reports `CONFIG_REF_CYCLE`.

#### Resolution and versions

A configuration reference has no `compatibility`: it pins the exact schema its
values were checked against, by digest, tag or `pacto.lock`. Choose the
provider's version on a `dependencies[]` entry for the same repository. When
that dependency's range excludes the version the reference resolves,
validation reports `CONFIG_REF_VERSION_OUTSIDE_RANGE`.

A reference that cannot be fetched fails `pacto validate` and `pacto push`
when a check depends on it, like a policy reference. The [configuration-refs
stage](#configuration-references-stage) lists every code and
caller.

!!! tip
    Configuration references create **reference edges** in the dependency graph, separate from `dependencies[].ref` edges. `pacto graph --with-references` shows them alongside dependencies, `--only-references` shows them alone and the dashboard graph draws them dashed. `pacto graph` traverses only `dependencies[].ref`. The [operational graph](../operational-graph-reference.md#configuration-reference-consumers) counts a resolved configuration reference as a consumer, so traversal, dependents and `pacto impact` include services coupled only through a referenced schema. [`pacto.lock`](#lockfile) resolves and pins the transitive reference closure.

!!! warning
    `pacto push` rejects local configuration references (`file://` and bare paths). Use them for development and switch every ref to `oci://` before you publish.

#### Secret references

Keep secrets out of a contract. Store a reference that the platform resolves at deployment time. The contract declares *what* the service needs; the platform decides *how* to provide it.

```yaml
configurations:
  - name: default
    required: true
    schema: configuration/schema.json
    values:
        DB_HOST: prod-db.internal
        DB_PORT: 5432
        DB_PASSWORD: secret://vault/payments/db-password
        API_KEY: secret://vault/payments/stripe-api-key
```

The `secret://` prefix is a convention. Pacto treats it as an opaque string value. Your platform tooling (Kubernetes operators, Terraform modules, deployment scripts) interprets these references and injects the actual secret at runtime. This keeps sensitive values out of the contract while making the dependency on secrets explicit and auditable.

Your configuration JSON Schema should declare secret fields as strings:

```json
{
  "type": "object",
  "properties": {
    "DB_PASSWORD": { "type": "string", "writeOnly": true, "description": "Database password (secret reference)" },
    "API_KEY": { "type": "string", "writeOnly": true, "description": "Stripe API key (secret reference)" }
  },
  "required": ["DB_PASSWORD", "API_KEY"]
}
```

- `writeOnly` is standard JSON Schema. The dashboard, the fleet API, the
  consume snippet, the operator status and `pacto diff` show the default and
  any other schema value of such a key as `(sensitive)`.
- A value you set under `values` or in an environment file is shown as
  written, so keep secrets out of it and use a reference such as
  `secret://vault/...`.

#### Reusing a schema you already have

These artifacts are related, and some of them use JSON Schema, but each one
describes something different:

| Artifact | Describes |
|----------|-----------|
| Service runtime configuration | keys the running service reads (for example a ConfigMap it mounts) |
| Platform provisioning API | inputs a platform's provisioning tool reads |
| Helm deployment values | inputs to `helm install`/`upgrade` |
| Kubernetes ConfigMap/Secret content | the runtime configuration object itself |

A Helm chart's `values.schema.json` may be reused as a `configurations[].schema`
**only when** the named scope has the same semantic shape as those values, **or**
when an explicit mapping exists between them. [Composition patterns](#configuration-schema-ownership)
explains whether the service or the platform owns that schema.

#### What the Kubernetes collector validates

The Kubernetes integration binds a `configurations[]` scope to a runtime object
only when the Pacto CR sets `spec.target.configBindings`. When it does, it
validates the **decoded content of the bound ConfigMap key** against the
declared schema, or against the referenced schema for a configuration that
takes its schema by `ref`.
For a `Secret` it verifies only that the object exists and never reads Secret
values. A `required`
scope whose bound object or key is confirmed absent is a violation
(NonCompliant), and so is a schema mismatch on observed content. A binding that
the operator cannot observe is insufficient evidence (Unknown).

An unbound `required` scope backed by an offering reads its signed
provisioning report instead.

---

### `policies`

Defines or references policy constraints for the contract. Optional: a service with no policy can omit this section. A policy is a JSON Schema that validates the contract itself, so an organization can state its standards as rules. Examples: require a health capability, require a declared owner, restrict interface visibility or require a readiness gate.

When present, each entry must have a `name` and either `schema` or `ref` specified.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes | Non-empty identifier for the policy entry |
| `schema` | string | Conditional | Non-empty. Path to a JSON Schema file in the bundle (convention: `policy/schema.json`). Required if `ref` is not set |
| `ref` | string | Conditional | Non-empty. OCI or local reference to another Pacto contract. If the referenced contract declares `policies[]`, those schemas are used directly; otherwise Pacto uses the fixed path `policy/schema.json`. Required if `schema` is not set |
| `target` | string | No | What the policy is evaluated against. `contract` is the only accepted value and the default. The field exists so a later release can add a second target without a breaking change. Any other value fails Layer 1 with `SCHEMA_VIOLATION` |

**`schema` and `ref` are mutually exclusive.** An entry defines its policy inline or references an external one.

#### Policy as a contract author

To define a policy, create a JSON Schema that describes constraints on `pacto.yaml` contracts and place it at `policy/schema.json` in the bundle:

```yaml
# pacto.yaml: a policy contract
pactoVersion: "2.0"
service:
  name: platform-policy
  version: 1.0.0
  owner:
    team: platform
policies:
  - name: platform-policy
    schema: policy/schema.json
```

Example policy schema (`policy/schema.json`) requiring every contract to declare an owner:

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "required": ["service"],
  "properties": {
    "service": {
      "type": "object",
      "required": ["owner"]
    }
  }
}
```

A policy schema validates the contract itself, so it can require any contract
field, for example a [health capability](#capabilities) through a `capabilities`
`contains` rule or a [readiness](#readiness) gate. A contract is always checked
against its own inline `schema` policies, so this policy contract satisfies the
rule above by declaring `service.owner`.

#### Policy as a contract consumer

To adopt a policy, reference the policy contract via OCI:

```yaml
policies:
  - name: platform-policy
    ref: oci://ghcr.io/acme/platform-policy-pacto:1.0.0
```

The `ref` row above lists the schemas a referenced contract contributes. [Layer 3](#layer-3-policy-checks) lists the commands that walk that chain and what happens when a link in it fails to fetch.

The policies apply to the contract that references them. `pacto validate --closure` also checks every contract in its dependency closure against them; see [Dependency closure](#dependency-closure).

!!! tip
    Like `configurations[].ref`, policy references create **reference edges** in the dependency graph (`pacto graph --with-references`) and are pinned in [`pacto.lock`](#lockfile) alongside dependencies.

!!! warning
    `pacto push` rejects local `policies[].ref` values (`file://` and bare paths). Use them for development and switch every ref to `oci://` before you publish.

!!! info
    `pacto push` resolves every remote `policies[].ref` before publishing and rejects the push if the contract violates one of those schemas.

A policy author's own bundle carries the schema at `policy/schema.json`, the
fixed path a `policies[].ref` resolves against; see
[bundle structure](#bundle-structure) for where that sits among the
other optional directories.

## Dependencies and state

Four fields: `dependencies` lists the other services this one calls, `breaks`
announces deliberate breaking changes to its consumers, `workload`
says how it runs (a long-running service, a job or a scheduled job) and `state`
says what data it keeps. Impact analysis, the lockfile and the Kubernetes
operator all read them. The other sections are
in [Contract sections](#sections),
[Configuration and policy](#configuration-and-policy) and
[Readiness](#readiness).

### `dependencies`

Declares dependencies on other services via their Pacto contracts.

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes, unless `ref` | Non-empty identifier for the dependency. In 2.5, derived from `ref` when absent. See [Name from `ref`](#name-from-ref) |
| `ref` | string | Yes, unless `external` or, in 2.5, a [dependency by name](#depend-on-a-service-by-name) | Non-empty. OCI reference (`oci://...`) or local path (`file://...` or bare path) |
| `required` | boolean | Yes (2.0 to 2.4) | Whether the dependency is mandatory. In 2.5 an absent `required` is `true` |
| `compatibility` | string | With `ref`; optional by name | Non-empty. Valid semver constraint, or `unknown` in 2.5. See [Unknown compatibility](#unknown-compatibility) |
| `external` | boolean | No | `true` when something outside this Pacto system delivers the dependency. Needs `pactoVersion: "2.1"` |
| `version` | string | Only for `external` without `ref` | The version it runs against, as free text |
| `identity` | string | No | On `external` without `ref`, the canonical identity of the external system. See [Name an external system](#name-an-external-system). Needs `pactoVersion: "2.5"`. With `ref`, the SPIFFE ID the provider's workload presents. See [Name the provider's workload](#name-the-providers-workload). Needs `pactoVersion: "2.6"` |
| `cidrs` | string list | No | Only for `external`. The address ranges the dependency is reached at, which an environment that denies by default allows egress to. See [Allow only the traffic contracts declare](../network-policies.md). Needs `pactoVersion: "2.6"` |
| `requires` | list | No | Guarantees this service relies on from the provider. See [Required guarantees](#required-guarantees). Needs `pactoVersion: "2.2"` |

!!! note
    `true` means the service cannot function without the dependency. `false` means it degrades gracefully when the dependency is unavailable. The field is declared *intent*: consumers read it and the dashboard uses it to work out the affected consumers. Pacto checks nothing about it at deployment time.

#### Name from `ref`

In a `"2.5"` contract a dependency may leave out `name`. Pacto takes the last
path segment of the repository in `ref`, so
`ref: oci://ghcr.io/acme/pacto/payments:1.4.0` is named `payments`. A
dependency with neither `name` nor `ref` fails with `DEPENDENCY_NAME_REQUIRED`.

A derived name is a guess from a path. The operational graph resolves it only
against a provider published at that same repository, never against another
service that happens to share the name, and a local `ref` never resolves by a
derived name. The dashboard and the fleet tools mark it as a
name from `ref`. An unresolved derived name that matches a changed service
keeps its impact `partial` (`DERIVED_NAME_CONSUMERS_UNRESOLVED`).

#### Depend on a service by name

In a `"2.5"` contract a dependency on a service of your own may leave out
`ref`. Pacto resolves it by name in your domain, and `pacto ci` proposes the
`ref` from the organization index:

```yaml
pactoVersion: "2.5"
dependencies:
  - name: ledger                 # resolved in this service's domain
  - name: fraud
    compatibility: "^2.0.0"      # optional; without it the range reads unknown
```

- A dependency by name gives no `version`: Pacto reads it from the fleet,
  and `version` beside it fails with `VERSION_WITHOUT_REF`.
- Without `compatibility` the range is `unknown`, so impact cannot tell
  whether a change breaks this service. `pacto ci` proposes a range, which the
  owner accepts with
  [`pacto block publish service/<ref>`](../ci.md#accept-proposed-ranges).
- `pacto graph` shows the dependency as resolved by name, and a catalog
  closure that meets it reads `partial` (`DEPENDENCY_BY_NAME`).
- `pacto lock` and `pacto validate --closure` cannot follow it: they fail
  naming the dependency (`LOCK_UNRESOLVED`,
  `CLOSURE_DEPENDENCY_UNRESOLVED`) until you declare its `ref`.
- An older contract fails with `NEEDS_PACTO_2_5`.

#### Unknown compatibility

`compatibility: unknown` says that a range has not been decided yet. It needs
`pactoVersion: "2.5"`. Everything that reads a
range reads it as unknown, never as compatible: impact analysis gives the
consumer the verdict `unknown` and keeps a breaking change `unverified`,
delivery holds a promotion that depends on it and the operator reports the
dependency as unverified. An `oci://` reference without a tag cannot be
resolved, since there is no range to pick a tag with: pin a tag or declare a
range. `pacto diff` reports `unknown` to a range as non-breaking and a range to
`unknown` as potentially breaking.

```yaml
pactoVersion: "2.5"
service: {name: reports, version: 1.0.0}
dependencies:
  - ref: oci://ghcr.io/acme/pacto/payments:1.4.0
    compatibility: unknown
```

#### Required guarantees

Each `requires` entry names a provider `interface` and the
[guarantees](#guarantees) this service relies on. The provider must
declare each one at least as strong as written.

```yaml
dependencies:
  - name: orders
    ref: oci://ghcr.io/acme/pacto/orders
    compatibility: "^2.0.0"
    required: true
    requires:
      - interface: order-events
        delivery: at-least-once
        dedupeWindow: 5m
```

- `pacto validate` reads the provider contract and reports every unmet
  guarantee in one run as `GUARANTEE_UNMET`, naming both services, the
  guarantee and both values: an error on a required dependency, a warning on
  an optional one.
- When Pacto cannot read the provider contract, validation warns with
  `GUARANTEE_UNVERIFIED` and reports the `guarantees` stage as `SKIP`, naming
  the dependency.
- `pacto publish` and `pacto push` run the same check and refuse an unmet
  guarantee of a required dependency. `pacto pack` works offline and fetches
  no providers. `pacto graph` marks each refused edge.
- [`pacto impact`](../how-pacto-works.md#check-a-change-before-it-ships) lists the consumers whose requirement a
  change breaks and blocks the release when one of them runs.
- [Delivery](../how-pacto-works.md#stages-and-records) holds a promote that
  leaves a consumer's required guarantee unmet, wherever the consumer runs. A
  status an older operator wrote records no guarantees, so delivery reads it
  as unknown until the new operator reconciles it: a breaking or possibly
  breaking change to such a provider waits for a person to accept the unknown.

#### External dependencies

`external: true` marks a dependency that something outside this Pacto
installation delivers. Your company may still run it. Pacto expects no running
instance of it, never proposes moving it first and leaves it out of the
unresolved list. It takes one of two forms:

```yaml
dependencies:
  - name: ledger                 # someone wrote a contract for it
    ref: oci://ghcr.io/acme/pacto/ledger
    compatibility: "^4.0.0"      # compared like any other dependency
    required: true
    external: true
  - name: model                  # no contract: name the version instead
    external: true
    version: anthropic/claude-sonnet-4-5
    required: true
```

With `ref`, versions are compared as usual. Without it, `version` is required:
it shows in the graph and in [`pacto diff`](#diff), where any change is
potentially breaking. Pacto has no contract to compare it with, so anything
that relies on it is Unknown and never passes. Before `"2.5"`, a dependency with
no `ref` and no `external: true` fails validation with `DEPENDENCY_REF_REQUIRED`
(`NEEDS_PACTO_2_5` when it gives no `version`). An external
dependency with no `ref` and no `version` fails with `EXTERNAL_VERSION_REQUIRED`.

#### Name an external system

Each ref-less external dependency joins one graph node per external system. A
catalog alias joins its entry (`stripe-api` joins `stripe`); any other name
gets a node of its own. When the name says what the dependency does,
set `identity` to the system it calls:

```yaml
pactoVersion: "2.5"
dependencies:
  - name: payments-provider
    external: true
    version: "2024-06-20"
    required: true
    identity: stripe             # or host/corp-legacy.example
```

- An identity is lower-case path segments: a vendor (`stripe`),
  `host/<registrable-domain>` or `<provider>/<service>/<account>/<region>/<id>`
  (`aws/rds/123456789012/eu-west-1/orders-db`).
- An identity other than `spiffe://` needs `external: true` and no `ref`
  (`IDENTITY_WITHOUT_EXTERNAL`). An
  unparseable identity or the reserved `other-egress` fails with
  `INVALID_EXTERNAL_IDENTITY`. Changing it is never breaking. See the
  [external catalog reference](../operational-graph-reference.md#external-catalog-reference).
- `pacto init` records the external systems a folder names in the
  [inferred record](#inferred-record-external-dependencies), never here, and
  the fleet shows them as inferred edges of source kind `repository` until you
  declare them.

#### Name the provider's workload

On a dependency with `ref`, `identity` is the SPIFFE ID the provider's
workload presents when this service calls it. The dashboard shows it on the
dependency:

```yaml
pactoVersion: "2.6"
dependencies:
  - ref: oci://ghcr.io/acme/payments-ledger
    compatibility: "^1.0.0"
    required: true
    identity: spiffe://acme.io/ns/payments/sa/payments-ledger
```

- A SPIFFE ID is `spiffe://`, a lower-case trust domain and a path, with no
  port, query or fragment. Anything else, or a SPIFFE ID on a dependency
  without `ref`, fails with `INVALID_WORKLOAD_IDENTITY`.
- Pacto does not check the ID against the running workload. Changing it is
  never breaking.

#### A dependency whose contract is not published yet

For a service your Pacto system delivers whose contract nobody has published
yet, leave `external` out. Set `ref` to the repository its contract will be
published at and `compatibility` to the versions you accept:

```yaml
dependencies:
  - name: ledger
    ref: oci://ghcr.io/acme/contracts/ledger   # published later
    compatibility: "^1.0.0"
    required: true
```

The contract validates. Until `ledger` publishes, Pacto lists it as
unresolved, so the gap stays visible. With `external: true` and a `version`
instead, compatibility stays Unknown for good.

#### Dependency reference schemes

| Scheme | Example | Description |
|--------|---------|-------------|
| `oci://` | `oci://ghcr.io/acme/auth-pacto:1.0.0` | OCI registry reference (required for `pacto push`) |
| `oci://` (no tag) | `oci://ghcr.io/acme/auth-pacto` | Resolved to the highest semver tag satisfying `compatibility` |
| `file://` | `file://../shared-db` | Local filesystem path |
| *(bare path)* | `../shared-db` | Local filesystem path (shorthand for `file://`) |

When an `oci://` reference omits the tag, Pacto picks the highest semver tag that satisfies `compatibility`: with `^2.0.0` and tags `1.0.0`, `2.0.0`, `2.3.0` and `3.0.0` it resolves to `2.3.0`. Tag listings are cached for the duration of the command, so dependencies on the same repository share one registry query.

!!! warning "`compatibility` applies only to untagged references"
    Pacto reads the constraint **only** when the reference omits its tag. A `ref`
    that names a tag or a digest resolves to exactly that version, and validation
    skips the `compatibility` check. This example validates with no warning:

    ```yaml
    dependencies:
      - name: auth
        ref: oci://ghcr.io/acme/auth-pacto:1.0.0   # resolves to 1.0.0 …
        required: true
        compatibility: "^2.0.0"                    # … which this does not satisfy
    ```

    If you pin, the pin wins. Keep `compatibility` accurate anyway: consumers
    and the [lockfile](#lockfile) read it as your declared range.

    At runtime the Kubernetes operator does check the range: when the provider
    runs under its own Pacto resource, the contract version it reports outside
    `compatibility` is `DEPENDENCY_VERSION_MISMATCH`, an error for a required
    dependency and a warning for an optional one. An unknown version stays
    unverified.

!!! note
    Validation rejects OCI references whose tag or digest is malformed. Tags must follow the OCI tag grammar (`[A-Za-z0-9_][A-Za-z0-9._-]{0,127}`), and digests must be well-formed (`sha256:<64 hex>` or `sha512:<128 hex>`). The same check applies to config and policy refs.

#### Compatibility constraint examples

Pacto uses [Masterminds/semver](https://github.com/Masterminds/semver#checking-version-constraints) constraint syntax:

| Constraint | Matches | Use case |
|------------|---------|----------|
| `^2.0.0` | `>= 2.0.0`, `< 3.0.0` | Accept patches and minors within a major version |
| `~2.1.0` | `>= 2.1.0`, `< 2.2.0` | Accept only patches within a minor version |
| `>= 2.0.0` | `2.0.0` and above (including `3.x`, `4.x`, …) | Track the latest version above a floor |
| `>= 2.0.0, < 4.0.0` | `2.x` and `3.x` only | Constrain to a range of major versions |
| `*` | Any version | Always resolve to the absolute latest |

!!! warning
    Use local dependency references (`file://` and bare paths) during development. `pacto push` rejects contracts with local dependencies, so switch every ref to `oci://` before you publish.

Practices:

- **Pin by digest in production.** Use `oci://...@sha256:...`. A tag-based reference produces a validation warning.
- **Give cloud-managed resources a contract when you can.** A lightweight Pacto contract for GCP Cloud SQL, AWS SNS or Azure Service Bus, referenced as an external dependency, makes it version-tracked alongside your own. When nobody writes one, name its version with `version`.
- **Pin the whole closure with `pacto lock`.** When a `pacto.lock` file is present, every resolved dependency must match the pinned digest or the command fails. See [Lockfile](#lockfile).

---

### `breaks`

Announces a deliberate breaking change to the consumers it affects. Needs
`pactoVersion: "2.5"`. An announcement changes no interface: `pacto diff` reports
every change to `breaks` as non-breaking.

Each consumer owner accepts the break with
[`pacto block publish service/<ref> --break`](../ci.md#ship-a-breaking-change). Without `expires`,
`pacto ci` records the commit time plus 30 days, and an expired announcement
blocks again.

```yaml
breaks:
  - consumers: [reports]
    reason: Amounts move from cents to euros; read amount_eur.
    expires: "2026-12-14"
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `consumers` | list | Yes | Non-empty, unique service names. A consumer appears in one entry at most (`DUPLICATE_BREAK_CONSUMER`) and the service never names itself (`BREAK_NAMES_SELF`) |
| `reason` | string | Yes | Non-empty. Why the break is needed and what the consumers change |
| `expires` | string | No | `YYYY-MM-DD` date the announcement stops applying (`INVALID_BREAK_EXPIRES` otherwise) |

---

### `workload`

Top-level string describing the execution pattern of the workload. Optional. Enum: `service`, `job`, `scheduled`.

| Value | Description |
|-------|-------------|
| `service` | A long-running process that serves requests continuously |
| `job` | A one-shot task that runs to completion and then exits |
| `scheduled` | A task that runs on a recurring schedule (for example cron) |

```yaml
workload: service
```

---

### `state`

Top-level section declaring how the service manages state. Optional: a minimal contract can omit it. The contract tells the platform whether the service needs persistent storage or a stable network identity.

| Field | Type | Required | Enum values |
|-------|------|----------|-------------|
| `type` | string | Yes | `stateless`, `stateful`, `hybrid` |
| `persistence` | [Persistence](#persistence) | Yes | |
| `dataCriticality` | string | Yes | `low`, `medium`, `high` |

**State types:**

| Value | What it means | Example services |
|-------|---------------|------------------|
| `stateless` | No data retained between requests. Any instance can handle any request. Instances are interchangeable. | REST APIs, reverse proxies, API gateways |
| `stateful` | Retains data between requests. Requires stable storage or instance affinity. | Databases, message brokers, distributed caches |
| `hybrid` | Handles requests statelessly but keeps selective in-memory or local state that enriches behavior. Losing that state degrades the service but leaves it running. | APIs with local caches, services with in-memory session stores |

**How platforms interpret state:**

The combination of `state.type`, `persistence.scope` and `persistence.durability` tells a platform what infrastructure a service needs. These signals are platform-agnostic. See [Platform engineers](../quickstart.md#run-it-on-a-cluster) for the full contract-field → platform-decision mapping (Deployment, StatefulSet, PVC and the equivalents on Nomad, ECS or a custom platform).

**Data criticality:**

| Value | What it means |
|-------|---------------|
| `low` | Loss of data has minimal impact. Can be regenerated or is non-essential. |
| `medium` | Loss has moderate impact. May require manual recovery. |
| `high` | Loss has severe business impact. Must be prevented. Implies backups, replication, stricter disruption budgets. |

#### Persistence

| Field | Type | Required | Enum values |
|-------|------|----------|-------------|
| `scope` | string | Yes | `local`, `shared` |
| `durability` | string | Yes | `ephemeral`, `persistent` |

- **`local`**: data stays on a single instance. Each replica has its own.
- **`shared`**: all instances share data through a common store.
- **`ephemeral`**: data can be lost on restart without impact. Caches, temp files and reconstructible state.
- **`persistent`**: data must survive restarts. Requires durable storage.

At runtime the Kubernetes operator reads `scope` from the workload: one
PersistentVolumeClaim in the pod template of a workload with more than one
replica is shared, so `local` scope with such a claim is `PERSISTENCE_MISMATCH`.
`shared` scope with per-replica storage stays unverified, because the shared
store may live outside the cluster.

#### State invariants

| Condition | Constraint |
|---|---|
| `type: stateless` | `durability` must be `ephemeral` |

The JSON Schema rejects a stateless service with persistent storage.

```yaml
state:
  type: stateful
  persistence:
    scope: shared
    durability: persistent
  dataCriticality: high
```

## Readiness

`readiness` is a checklist a team fills in about its own service, such as "we
have a runbook" or "we load-tested it". Pacto turns it into a score and flags it
when the score is too low or the assessment has expired. The other sections
are in [Contract sections](#sections),
[Configuration and policy](#configuration-and-policy) and
[Dependencies and state](#dependencies-and-state).

### `readiness` field { #readiness_1 }

Optional. A `pactoVersion: "2.0"` feature. Declares operational readiness
state for the service in a provider-neutral way. Each claim has a completion status,
optional category and weight. The assessment includes an expiry date and scoring
configuration. Pacto computes a readiness score from claim statuses and weights.

Readiness is a **declared self-assessment**: it records what the service's
authors say they have done. Pacto checks the arithmetic and the expiry. The
underlying work stays the authors' claim. **Compliance** is a separate verdict,
decided from observed [evidence](../how-pacto-works.md#collectors-and-the-evidence-boundary) about a running workload. The
dashboard shows readiness on a revision and as a *Fix* item on Home,
and keeps it out of compliance verdicts.

```yaml
readiness:
  expires: "2027-06-30"  # assessment-level expiry (YYYY-MM-DD)
  minScore: 80           # gate: the derived score must be >= this (omitted ⇒ 100)
  partialCredit: 0.5     # weight multiplier for partial claims (omitted ⇒ 0.5)

  claims:
    - id: dashboard
      type: url
      status: done
      category: observability
      weight: 20
      evidence: https://grafana.example.com/d/service-dashboard
      description: Main production dashboard

    - id: runbook
      type: document
      status: partial
      category: documentation
      weight: 15
      evidence: docs/runbook.md
      description: Incident runbook exists but missing escalation procedures

    - id: security-review
      type: ticket
      status: not-done
      category: security
      weight: 25
      evidence: JIRA-1234
      description: Security assessment pending

    - id: legacy-cleanup
      type: ticket
      status: deferred
      category: code-quality
      weight: 10
      evidence: TECH-5678
      description: Post-launch cleanup task

  history:
    - date: "2026-12-15"
      version: 1.0.0
      author: alice
      description: Initial readiness assessment
```

`readiness.expires`, `readiness.claims[]` and per-claim `status` are required when `readiness`
is present. `readiness.minScore`, `readiness.partialCredit` and `readiness.history[]` are optional.

**`readiness` fields:**

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `expires` | string | Yes | Assessment-level expiry as a strict `YYYY-MM-DD` date. If the current date is past this date, ALL claims earn 0 weight regardless of status. Parsing is exact round-trip: zero-padded fields required and the value must re-serialize unchanged, so `2026-1-1`, RFC 3339 timestamps and dates that do not exist (for example `2026-02-30`) are rejected. |
| `minScore` | integer | No | Gate threshold on the same 0–100 scale as the score. Omitted ⇒ `100` (every claim must be complete). Checked by `pacto validate --readiness` and the operator. |
| `partialCredit` | number | No | Multiplier for `partial` status claims (0.0–1.0). Omitted ⇒ `0.5` (half credit). |
| `claims` | [Claim](#claim-fields)[] | Yes | At least one claim. |
| `history` | [HistoryEntry](#history-entry)[] | No | Audit trail of readiness assessment changes. |

#### Claim fields

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `id` | string | Yes | Stable readiness requirement id. Pattern: `^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`. Unique within the contract. Policies usually target this field. |
| `type` | string | Yes | Enum: `url`, `document`, `ticket`, `report`, `artifact`, `identifier`, `other`. Evidence type. |
| `status` | string | Yes | Enum: `done`, `partial`, `not-done`, `deferred`. Completion state for the claim. |
| `category` | string | No | Enum: `architecture`, `testing`, `code-quality`, `observability`, `security`, `documentation`, `infrastructure`, `ci-cd`, `deployment`, `resilience`, `backup-recovery`, `incident-response`, `compliance`, `other`. Categorizes the requirement type. |
| `weight` | integer | Yes | Contribution to the readiness score. Range `0`–`100`. |
| `evidence` | string | Yes | Where the evidence lives: a URL, a bundle-relative file path, a ticket ID or any other string. Pacto checks only that it is non-empty. It never fetches the value, resolves a path or verifies that the target exists, so the evidence is your claim. `interfaces[].ref` and `configurations[].schema`, by contrast, must exist in the bundle. |
| `description` | string | No | Optional human-readable explanation (non-blank when present). |

#### History entry

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `date` | string | Yes | Date of the change as `YYYY-MM-DD`. |
| `version` | string | Yes | Contract version at the time of the change. Non-blank. |
| `author` | string | Yes | Person or system that made the change. Non-blank. |
| `description` | string | Yes | Description of what changed. |

The service owner is declared at the contract level, so readiness claims carry no
per-claim owner. Tooling computes the readiness score (`pacto explain`, the dashboard and the
operator) from claim statuses, weights, the assessment expiry and the current
time. The contract stores no score.

#### Readiness score and gate

```text
If assessment is expired (today > readiness.expires):
  score = 0

Otherwise:
  earnedWeight = sum of earned weights for all in-scope claims
    - deferred claims: excluded from both numerator and denominator
    - done: full weight
    - partial: round(weight × partialCredit)
    - not-done: 0

  totalWeight = sum of weights for all in-scope claims (excluding deferred)
  score = round(earnedWeight / totalWeight × 100)

passing = score >= minScore          # minScore defaults to 100
```

**Worked example.** Using the four claims from the example above (weights `20`, `15`, `25`, `10`):

- `legacy-cleanup` has `status: deferred` → excluded from both numerator and denominator
- In-scope weights: `20 + 15 + 25 = 60` (total)
- `dashboard` (`done`, weight `20`) → earns `20`
- `runbook` (`partial`, weight `15`) → earns `round(15 × 0.5) = 8`
- `security-review` (`not-done`, weight `25`) → earns `0`
- Earned weight: `20 + 8 + 0 = 28`
- Score: `round(28 / 60 × 100) = round(46.7) = 47`

**Weights are relative.** The score normalizes by `totalWeight`, so only the
*ratio* of weights matters. A `weight` of `20` reads as "20%" only when the
weights sum to 100. Weights can sum to any value. When they sum to 100, each one
reads as a percentage. `pacto explain` and the dashboard show each claim's
normalized contribution.

**The gate (`minScore`)** is a readiness threshold. With `minScore: 80` you
require 80% weighted completion, and a lower score fails the gate. Tooling
evaluates the gate separately from contract validity:

- `pacto explain` shows `Gate: PASS/FAIL (score N / minScore M)`.
- `pacto validate --readiness` (off by default) **fails** when `score < minScore`.
  It is opt-in because it depends on the current time, which would make plain
  `validate` non-deterministic.
- The operator sets `status.readiness.passing` and the `ReadinessSatisfied`
  condition from the same rule.

Because `minScore` is an authored literal, a [policy](#policies) can require
it org-wide, for example `readiness.minScore >= 80`. Presence rules live in
policies and the threshold lives here.

#### Requiring claims with policies

The base schema requires no specific claim. You express organizational standards
as [policies](#policies) using standard JSON Schema. For example, to
require a `dashboard` claim with `status: done`, `category: observability` and `weight >= 20`:

```json
{
  "type": "object",
  "required": ["readiness"],
  "properties": {
    "readiness": {
      "type": "object",
      "required": ["claims"],
      "properties": {
        "claims": {
          "type": "array",
          "contains": {
            "type": "object",
            "required": ["id", "status", "category", "weight"],
            "properties": {
              "id": { "const": "dashboard" },
              "status": { "const": "done" },
              "category": { "const": "observability" },
              "weight": { "minimum": 20 }
            }
          }
        }
      }
    }
  }
}
```

Combine multiple `contains` under `allOf` to require several claims (for example
`dashboard`, `runbook` and `security-review`). JSON Schema cannot express some
constraints, such as "total weight must equal 100", and Pacto has no other
policy engine for them yet.

## Publish

`publish` says what a service publishes, where each artifact goes and how it
is built. Only [`pacto publish`](../integrations/kubernetes/delivery-setup.md#publishing) and
[`pacto ci --publish`](../integrations/kubernetes/delivery-setup.md#publish-from-ci) read it. Leave it out and
`pacto ci --publish` derives one from the folder. The other
sections are in [Contract sections](#sections),
[Configuration and policy](#configuration-and-policy),
[Dependencies and state](#dependencies-and-state) and
[Readiness](#readiness).

### `publish` field { #publish_1 }

Optional. Needs `pactoVersion: "2.1"`: a 2.0 contract with a `publish` section
fails validation with `NEEDS_PACTO_2_1`. Every other 2.0 contract keeps working
unchanged. Pacto core older than 4.1.0 and operator older than 6.1.0 reject a
2.1 contract, and that includes your consumers. Once you publish a 2.1 bundle,
a consumer on an older Pacto or operator fails to resolve it as a
dependency. Have your consumers upgrade first.

```yaml
pactoVersion: "2.1"
service: {name: payments, version: 2.4.0}  # every tag is this version
publish:
  bundle: oci://ghcr.io/acme/pacto/payments  # the contract bundle
  deploy: manifests                          # the artifact an applier deploys
  artifacts:
    - name: api
      type: image
      ref: oci://ghcr.io/acme/payments       # no tag
      build:
        command: [./hack/build-image.sh]     # an OCI layout to $PACTO_OUT, and the SBOM
      sbom: sbom/api.spdx.json               # sbom/ is listed in .pactoignore
    - name: manifests
      type: manifests
      ref: oci://ghcr.io/acme/deploy/payments
      build:
        command: [./hack/render.sh]          # writes a directory to $PACTO_OUT
  sign: {key: cosign.key}
```

| Field | Meaning |
|---|---|
| `bundle` | Required. The repository the contract bundle goes to, as `oci://host/path` with no tag |
| `deploy` | The name of the `manifests` or `chart` artifact any applier deploys. Pacto adds the `delivery.pacto.trianalab.io/contract` annotation to it and tags it last |
| `artifacts[].name` | Unique. Later builds see the digest as `PACTO_DIGEST_<NAME>` (upper case, `-` becomes `_`) |
| `artifacts[].type` | `image`, `chart` or `manifests` |
| `artifacts[].ref` | The repository, as `oci://host/path` with no tag |
| `artifacts[].build` | Deprecated in `pactoVersion: "2.5"`, where it is optional: leave it out and `pacto ci --publish` detects the build, the folder's build tool for an image and Pacto's own assembly for manifests or a chart. A 2.5 contract that declares it gets a `PUBLISH_BUILD_DEPRECATED` warning; an older contract without it fails with `NEEDS_PACTO_2_5` |
| `artifacts[].build.dockerfile` | `context`, optional `file` and `platforms`. Runs `docker buildx` into an OCI image layout. Images only. Deprecated in 2.5 |
| `artifacts[].build.command` | A command run in the contract directory that writes the artifact to `$PACTO_OUT`: an OCI image layout for an image, one `.tgz` for a chart, files for manifests |
| `artifacts[].sbom` | The SPDX (`.spdx.json`) or CycloneDX (`.cdx.json`) JSON file the build writes, relative to the contract directory. Pacto attaches it to the image and signs it. The image's build command must write it, for example with `syft dir:. -o spdx-json=sbom/api.spdx.json` inside the command. Pacto refuses a file older than the build, and refuses `sbom` on a `dockerfile` build because that build writes no SBOM. A path inside the contract directory must be in `.pactoignore` (`publish --plan` names the line). Leave it out and Pacto makes one with a generator on `PATH` unless `scan` is `none`. Images only |
| `artifacts[].scan` | New in `pactoVersion: "2.6"`. The scan result the build writes (`.json` or `.sarif`), relative to the contract directory, attached to the image and signed like `sbom`; Pacto refuses a file older than the build with `ScanTooOld`. Or `none`, which turns off SBOM generation and scanning for the artifact; a declared `sbom` is still attached. Leave it out and Pacto scans the SBOM with a scanner on `PATH`. Images only |
| `sign` | Exactly one of `keyless: true`, `key` (a PEM key file, such as a cosign key) or `kms` (a KMS key URI, which needs a `pacto` built with `-tags kms`). `transparencyLog: false` keeps signatures out of the public log (`pacto init --from <golden path> --no-transparency-log` writes it); keyless signing refuses it. Optional: without `sign`, Pacto signs keyless as the identity the CI's OIDC token names ([Signing](../integrations/kubernetes/delivery-setup.md#publish-from-ci-signing)) |
| `sign.identity`, `sign.issuer` | Required with `keyless: true`: the certificate identity the signature carries and its OIDC issuer. Pacto keeps or adopts only what this identity signed |

Builders write to `$PACTO_OUT` and Pacto does all the pushing. It pushes every
artifact to a new tag, signs each digest with Sigstore and stamps
`org.opencontainers.image.version` and `org.opencontainers.image.revision` on
each manifest it pushes. `deploy` names a `manifests` or `chart` artifact,
never an image.

#### Vulnerability evidence

Pacto never scans an image itself. For each image a publish builds, it runs
the tools already on the runner's `PATH`: `syft`, else `trivy`, makes the SBOM
from the pushed digest when the contract declares none, and `grype`, else
`trivy`, else `osv-scanner`, scans the SBOM. Pacto attaches the SBOM, the scan
and every VEX document in the contract directory's `vex/` folder
(`*.openvex.json` and `*.vex.cdx.json`) to the image digest as signed
referrers. With no tool on `PATH`, the publish still succeeds, attaches
nothing and its notes name each image, which reads Unknown. New
vulnerabilities appear after a release, so run
[`pacto ci scan`](../cli-reference.md#pacto-ci-scan) on a daily schedule: it
scans the newest and running versions again from their signed SBOMs.
[Know who a vulnerability affects](../operational-graph-reference.md#vulnerabilities)
reads this evidence.

## Checks

`checks` lists the test and eval suites a version ships. Delivery runs them
after release through the same Stages as any other check. The other sections
are in [Contract sections](#sections) and
[Dependencies and state](#dependencies-and-state).

### `checks` field { #checks_1 }

Optional. Needs `pactoVersion: "2.1"`: a 2.0 contract with it fails
validation with `NEEDS_PACTO_2_1`. 2.1 needs Pacto core 4.1.0 or later and
operator 6.1.0 or later; see [Versions](../support-policy.md#versions).

```yaml
pactoVersion: "2.1"
service:
  name: support-agent
  version: 1.3.0
  owner: {team: support}
checks:
  - name: evals                  # a Stage runs it by this name
    file: evals/suite.yaml       # ships in the bundle
  - name: smoke
    file: tests/smoke.yaml
```

| Field | Meaning |
|---|---|
| `name` | The suite's name, unique in the contract (`DUPLICATE_CHECK_NAME` otherwise). A Stage names it to run it |
| `file` | The suite's file in the bundle (`FILE_NOT_FOUND` when missing) |

Pacto treats a suite as opaque. It packs the file in the bundle, records a
sha256 of the suite and hands file and digest to the runner the Stage names. It
accepts only a verdict about that exact digest. No verdict, a timeout or an
answer about another suite is Unknown, and Unknown never passes. The
environment picks the runner for a suite.

A suite is every file in the directory that holds its `file`, because a runner
may read cases, fixtures or golden answers from beside it. Keep each suite in its
own directory, such as `evals/`. A suite file at the bundle root takes in the
whole bundle. The digest is what
`sha256sum` prints for those files, sorted by path, hashed once more:

```bash
cd evals && find . -type f | sed 's|^\./||' | LC_ALL=C sort | xargs sha256sum | sha256sum
```

#### What a change needs

[`pacto diff`](#diff) compares the suites by name:

| Change | Classification |
|---|---|
| A suite added | Non-breaking: it only adds a check |
| A suite removed, moved or edited | Potentially breaking: a release that drops the cases it fails would loosen the check it ships behind, so a person reviews it |

`pacto diff` compares the suite's digest, including every file beside it. It
detects an edit, and the reviewer decides whether the suite got stricter or
weaker.

In delivery, any suite change (added, removed, moved or edited) holds the
version for a person on every level, including autonomous.

#### Running a suite in delivery

A Stage runs a suite with an `eval` provider, configured in the delivery chart
like any other check (see
[health checks](../integrations/kubernetes/delivery-setup.md#delivery-health)):

```yaml
gates:
  verify:
    checks:
      - name: evals
        provider: evals                # gates.providers: {name: evals, type: eval, url: ...}
        suite: evals                   # the checks[].name to run
        suiteDigest: sha256:...        # optional: the exact suite to accept
        params: {minPassRate: "0.95"}
```

`suite` names the check to run. You can omit it when the version ships exactly
one suite. A version that lacks the named suite is held before it ships, with a
message that names the missing suite, until a person accepts it. The check
records no verdict. `pacto delivery plan` and the dashboard predict this hold
too: the chart publishes each provider's name and type (and keeps its URL and
keys private) beside the identity policy, so a client knows which checks run
on an `eval` provider. The runner says how many cases passed and the
sha256 of the suite it ran, and only an answer about that exact sha256 counts.
`minPassRate` must be above 0.

The runner signs its answer, and the provider lists the runner keys it
trusts. An unsigned answer, or one signed by a key outside the provider's
list, is Unknown. The signed answer stays in the delivery record, so an
auditor can see who ran the exam and check that runner's signature.

`suiteDigest` pins the suite to bytes the Stage owner chose. A version that
ships a suite with another sha256 is held for a person before it ships, and its
eval check is Unknown, never Pass.

#### An agent is a service

An AI agent uses the same sections as any other service:

- The tools it exposes are an interface of type `mcp`: a `tools/list` result
  such as `{"tools": [{"name": "refund", "inputSchema": {...}}]}`, every tool
  named once (`INVALID_MCP_TOOLS` otherwise). Removing a tool is breaking,
  adding one is non-breaking, and Pacto compares tool schemas like an OpenAPI
  request and response.
- The model it calls is a dependency. A model with a contract is compared by
  its range; one without is an
  [external dependency](#external-dependencies) named
  by its version, so swapping it is potentially breaking.
- Its eval suite is a `checks` entry, run by an eval runner that signs its
  result.

To pin an agent completely:

- Put its prompt and its agent policy (allowed tools, safety rules) as files in
  the bundle. The contract digest then covers their bytes.
- Declare its tools in the `mcp` interface.
- Name the model by an exact version, such as a dated model ID, and avoid
  aliases such as `latest`. Set it in the deploy manifests, which delivery moves
  by digest. A ConfigMap or Secret outside them escapes the digest.
- Have the eval runner report the model that answered (`observedModel`).
  The eval check then fails when no external dependency version in the
  contract names that model, and a Stage check with `requireObservedModel: true` stays
  Unknown until the runner says.

Two things stay outside the pin: a prompt or tool list the agent fetches at
runtime, and the model the agent calls in production. The eval runner's
`observedModel` records what it saw during the exam, signed with its own key.
Pacto compares it only with the contract's external dependency versions.

## Environments

`environments` lists the environments a service runs in and the configuration
values each one uses. `pacto validate` checks those values against the schema of
every [configuration](#configurations) they name, on
every change. The other sections are
in [Contract sections](#sections) and
[Configuration and policy](#configuration-and-policy).

### `environments` field { #environments_1 }

Optional. Needs `pactoVersion: "2.3"`: an older contract with it fails
validation with `NEEDS_PACTO_2_3`. 2.3 needs Pacto core 4.4.0 or later and
operator 6.4.0 or later; see [Versions](../support-policy.md#versions).

```yaml
pactoVersion: "2.3"
service:
  name: web
  version: 1.4.0
configurations:
  - name: app
    schema: configuration/schema.json
    required: true
    values:
      LOG_LEVEL: info
  - name: chart
    schema: chart/values.schema.json
    required: true
environments:
  - name: staging
    file: environments/staging.yaml
  - name: production
    file: environments/production.yaml
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `name` | string | Yes | Lowercase alphanumeric and hyphens, at most 63 characters. Unique in the contract (`DUPLICATE_ENVIRONMENT_NAME` otherwise) |
| `file` | string | No (2.6). Yes before 2.6 | Path to a YAML or JSON file, from the bundle root, with no leading `/` or `./` and no `..` (`FILE_NOT_FOUND` otherwise, or when the file is missing) |
| `lifetime` | string | No | `temporary` or `persistent`. Needs `pactoVersion: "2.4"`. Absent reads "not declared", never persistent |
| `expires` | string | No | An RFC 3339 time, such as `2026-11-20T00:00:00Z`, and only with `lifetime: temporary` (`INVALID_ENVIRONMENT_EXPIRES`, `ENVIRONMENT_EXPIRES_NOT_TEMPORARY` otherwise). Needs `pactoVersion: "2.4"` |
| `owner` | object | No | Who owns this environment when it is not the service owner, in the shape of [`service.owner`](#service) (`team`, `dri`, `contacts`). Needs `pactoVersion: "2.4"` |
| `offering` | object | No | The offering that produces this environment's cluster. Needs `pactoVersion: "2.6"`; see [Environments built from an offering](#environments-built-from-an-offering) |

A contract older than 2.4 that sets `lifetime`, `expires` or `owner` fails
with `NEEDS_PACTO_2_4` at that field.

The file maps each configuration name to the values that environment uses for
it:

```yaml
# environments/production.yaml
app:
  LOG_LEVEL: warn
chart:
  replicaCount: 5
  ingress:
    host: shop.example.com
```

`-f`/`--values` and `--set` change the contract, never an environment's file.

The file is part of the bundle, so `pacto pack` and `pacto push` ship it with
the contract. A [`.pactoignore`](#pactoignore) entry that hides it makes
validation report `FILE_NOT_FOUND`.

#### An environment without a values file

From `pactoVersion: "2.6"` an environment may leave out `file`. It adds no
values of its own, so each configuration runs on its defaults, and validation
checks it like that. A required configuration whose defaults leave out a key
its schema needs reports `ENVIRONMENT_VALUES_MISSING` at `environments[i]`,
for example `environment pr-412 declares no values file: chart needs
ingress.host`. Diff, impact, the fleet and the delivery plan read it as an
environment with no values, never as a file they could not read. A contract
older than 2.6 still requires `file`.

```yaml
pactoVersion: "2.6"
environments:
  - name: production
    file: environments/production.yaml
  - name: pr-412
    lifetime: temporary
    expires: "2026-11-20T00:00:00Z"
```

`pacto_edit` declares one with `add_environments` and `noFile`, such as
`[{"name":"pr-412","noFile":true}]`, and raises the contract to 2.6.

#### Environments and the installation ladder

With delivery on, Pacto creates a service's Stages from the
[installation ladder](../integrations/kubernetes/delivery-setup.md#delivery-environments),
the chain of environments the installation declares, such as `staging` then
`production`. A contract with no `environments` gets every rung. Declaring
`environments` makes the list the exact set: a rung the list leaves out is
opted out, and an entry outside the ladder, such as `pr-412`, is an addition
that takes its versions from the registry. Once a temporary entry passes its
`expires`, or an entry leaves the list, Pacto retires the Stage it created for
it after `delivery.environments.retireAfter`. Pacto deletes no workload and
retires only the Stages it created.

#### Temporary environments

A preview or pull-request environment lives hours or days. Declare it
`temporary`, give it an `expires` time and, when another team runs it, an
`owner`:

```yaml
pactoVersion: "2.4"
environments:
  - name: production
    file: environments/production.yaml
    lifetime: persistent
  - name: pr-482
    file: environments/pr-482.yaml
    lifetime: temporary
    expires: "2026-11-20T00:00:00Z"
    owner: {team: storefront-qa}
```

Once `expires` is at or before the clock of the run, `pacto validate` and
`pacto_check` add an `ENVIRONMENT_EXPIRED` warning to the `environments` stage:

```console
WARN  [ENVIRONMENT_EXPIRED] environments[1].expires: environment pr-482 expired at 2026-11-20T00:00:00Z; nothing was deleted: remove it with pacto_edit remove_environments or move expires
```

The verdict stays the same, and validation deletes nothing. Only a Stage Pacto
created from the installation ladder retires, as
[above](#environments-and-the-installation-ladder). The fleet and the dashboard's
service page show it as expired (inferred), as of the time of their answer. An
environment with no `owner` shows the service owner, labelled inferred.

#### Environments built from an offering

From `pactoVersion: "2.6"` an environment can name the accepted offering that
produces its cluster, which Pacto plans like any other infrastructure:

```yaml
pactoVersion: "2.6"
environments:
  - name: pr-482
    lifetime: temporary
    expires: "2026-11-30T18:00:00Z"
    offering:
      ref: oci://ghcr.io/acme/offerings/environment-vcluster:1.0.0@sha256:4b2a...
      compatibility: ^1.0.0
      values: {target: in-cluster}
```

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `ref` | string | Yes | The OCI reference of the offering's contract. `pacto lock` pins its digest |
| `compatibility` | string | Yes | A semver range of the offering versions this environment accepts (`CONFIG_REF_VERSION_OUTSIDE_RANGE` otherwise) |
| `values` | object | No | The values this environment sets on the offering's parameters, checked against its closed parameters (`ParameterOutOfRange`, `ParameterRequired`) |

- A contract older than 2.6 that sets `offering` fails with `NEEDS_PACTO_2_6`.
- A ref that does not resolve fails with `CONFIG_REF_UNRESOLVED`.
- An offering without the extension capability `pacto.trianalab.io/cluster`
  fails with `ENVIRONMENT_OFFERING_NOT_CLUSTER`.

#### Create, list, compare and retire

| Task | Command |
|---|---|
| Add environments to a contract | `pacto_edit` with `add_environments`, such as `[{"name":"pr-482","lifetime":"temporary","expires":"2026-11-20T00:00:00Z"}]` |
| Renew or expire a temporary environment | `pacto_edit` with `set_environment_expires`, such as `[{"name":"pr-482","expires":"2026-12-31T00:00:00Z"}]`. A later time renews it; the current time expires it. The dashboard's Temporary environments panel plans the same edit |
| Retire an environment | `pacto_edit` with `remove_environments`, such as `["pr-482"]`. A file no other environment names is deleted. Once that version is published, a Stage Pacto created for it retires. An environment built from an offering retires through a plan a person approves, which for a temporary one also deletes its namespace and volume claims ([what retires](../integrations/kubernetes/delivery-setup.md#what-retires-and-what-orphans)) |
| List a service's environments | `pacto fleet entity service <name>`, `pacto_fleet_entity` or the [service page](../investigate-a-problem.md#environments) |
| Compare two environments | `pacto explain <bundle> --environments production,pr-482` or `pacto_check` with `environments` |
| See the Stages that deliver it | `pacto delivery status --service <name>` |

Adding an environment without an `offering` changes nothing in a cluster until a Stage
exists for it, one you write or one Pacto creates from the installation ladder. `pacto_edit` returns the steps that get there in `chain`:
publish the contract, then plan a promote on the environment's Stage. Its
`executor` names who acts on the published revision, an adapter or a GitOps
tool, and `impact` says who the edit affects when the session has a fleet
snapshot.

`pacto explain --environments` lists only the values the environments disagree
on:

```console
Differences between production, pr-482 (1):
  chart.replicaCount
    production  6
    pr-482      1
```

When a Stage is created or deleted, the delivery promoter emits a Kubernetes
Event (`EnvironmentCreated`, `EnvironmentDeleted`) and the recorder posts a
CDEvent (`environment.created`, `environment.deleted`); see
[delivery setup](../integrations/kubernetes/delivery-setup.md) and
[delivery records](../integrations/kubernetes/delivery-setup.md#delivery-records). Each names
one Stage and leaves the other Stages of the environment alone. The Event
`EnvironmentCreated` carries the Stage's creation time. A promoter restart
emits neither Event again, a Stage whose status was reset emits
`EnvironmentCreated` again with its original creation time, and a Stage deleted
while the promoter is down emits no Event.

#### How values are checked

For each environment, and for each configuration its file names, Pacto merges
the environment's values over the configuration's default `values` and checks
the result against the configuration's `schema`. Objects merge key by key, and
the environment's value wins. A `null` removes its key from the merged values,
at any depth, so an environment can drop a default:

```yaml
# environments/staging.yaml
chart:
  ingress:
    className: null  # staging uses the cluster's default ingress class
```

A configuration named with no values, such as `app:`, keeps its defaults. A
`required: true` configuration that the file leaves out must pass its schema
with its defaults alone. A configuration that is optional and left out is not
checked.

| Condition | Code |
|---|---|
| The file names a configuration the contract does not declare | `ENVIRONMENT_UNKNOWN_CONFIGURATION` |
| The merged values fail the configuration's schema, or the file does not parse, is not a mapping of configuration names or has a key that is not a string | `ENVIRONMENT_VALUES_INVALID` |
| A required configuration has no values in the file and its defaults fail its schema | `ENVIRONMENT_VALUES_MISSING` |
| The configuration names its schema by `ref` and the referenced contract cannot be resolved, or there are no bundle files to read. A resolved `ref` has its values checked against the referenced contract's configuration schema like a local one | `ENVIRONMENT_VALUES_UNVERIFIED` (warning) |

Each error names the environment, the configuration and the JSON Pointer of
the value, and points at its line in the environment's file. A key that holds a
dot or a slash, such as `prometheus.io/scrape`, is one step of the pointer, with
`/` written as `~1` and `~` as `~0`. The checks run in the `environments`
stage of [`pacto validate`](#environments-stage).

Values hold references to secrets, such as a Secret or ExternalSecret name.
Keep secret material out of the environment files, as you keep it out of the
contract; see [Secret references](#secret-references).

#### Offering parameters

When a configuration's `ref` reaches a [platform offering](#environment-values),
an environment may change only the fields its schema marks `tunable`
(`x-pacto-tier`), within the offering's bounds. A field
with no tier is `contract`, tiered offering or not: set it once in
`configurations[].values`, which apply everywhere, skip the tier check and get
the same parameter codes. An inferred offering leaves the values `ENVIRONMENT_VALUES_UNVERIFIED`.
The generic codes (`CONFIG_VALUES_VALIDATION_FAILED`,
`ENVIRONMENT_VALUES_INVALID` and `ENVIRONMENT_VALUES_MISSING`) stay for a
service's own configuration schema.

`pacto validate`, `pacto ci`, `pacto_check` and the delivery plan refuse the
rest with a code at its field, the closest valid value and a `Next:` step.

| Code | Example (`class` and `replicas` tunable) |
|---|---|
| `TierNotTunable` | `storageGB is contract-tier in this offering, so it cannot change per environment` |
| `ParameterOutOfRange` | `replicas is outside this offering's parameters: use a value <= 5; closest accepted value: 5` |
| `ParameterNotDeclared` | `replica is not a parameter of this offering; closest accepted value: replicas` |
| `ClassNotOffered` | `class names a class this offering does not offer: use one of small, large` |
| `ParameterRequired` | `region is required by this offering and has no value` |
| `ParameterSensitive` | `password is sensitive: set it through a Secret reference, never a literal` |

An open parameter schema refuses every value with `OfferingSchemaOpen`.

#### Catch a chart change that breaks an environment

A Helm chart's `values.schema.json` is a JSON Schema, so you can reference it as
a configuration and keep one file per environment. Version 1.4.0 of the
`web` service ships this chart schema:

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "properties": {
    "replicaCount": {"type": "integer", "minimum": 1},
    "ingress": {
      "type": "object",
      "properties": {"host": {"type": "string"}}
    }
  }
}
```

The contract references it and lists two environments:

```yaml
pactoVersion: "2.3"
service:
  name: web
  version: 1.4.0
  owner: {team: storefront}
configurations:
  - name: chart
    schema: chart/values.schema.json
    required: true
environments:
  - name: staging
    file: environments/staging.yaml
  - name: production
    file: environments/production.yaml
```

Staging sets an ingress host. Production sets only a class name:

```yaml
# environments/staging.yaml
chart:
  replicaCount: 1
  ingress:
    host: staging.example.com
```

```yaml
# environments/production.yaml
chart:
  replicaCount: 5
  ingress:
    className: nginx
```

Version 1.5.0 updates the chart, and its schema makes `ingress.host` required.
`pacto validate` reports the environment it breaks before you deploy it:

```console
$ pacto validate web-1.5.0
web-1.5.0 is invalid
PASS load
SKIP lock               no pacto.lock
PASS structural
  INFO  [CONTRACT_BEHIND] pactoVersion: pactoVersion "2.3" is behind "2.6"; fix the errors this run reports before Pacto can tell whether raising pactoVersion keeps its meaning
PASS cross-field
PASS policy
SKIP configuration-refs no configuration references
FAIL environments
  web-1.5.0/environments/production.yaml:3:3: ERROR [ENVIRONMENT_VALUES_INVALID] environments[1].file: environment production: configuration chart at /chart/ingress: missing property 'host'
SKIP guarantees         no dependency declares requires
SKIP readiness          not requested (--readiness)
SKIP closure            not requested (--closure)
Next: fix environments[1].file at web-1.5.0/environments/production.yaml:3:3 [ENVIRONMENT_VALUES_INVALID], then run pacto validate web-1.5.0
validation failed with 1 error(s)
```

The command exits 1. Add the host to the production file and run
`pacto validate` again. `pacto diff` then lists the schema change and the new
value:

```console
$ pacto diff web-1.4.0 web-1.5.0
Classification: BREAKING
Required bump: major
Changes (4):
  [NON_BREAKING] service.version (modified): service.version modified [1.4.0 -> 1.5.0]
  [POTENTIAL_BREAKING] schema.properties.ingress.properties.className (added): schema.properties.ingress.properties.className added [+ map[type:string]]
  [BREAKING] schema.properties.ingress.required (added): schema.properties.ingress.required added [+ [host]]
  [NON_BREAKING] environments[production].chart.ingress.host (added): environments[production].chart.ingress.host added [+ shop.example.com]
breaking changes detected
```

#### What a change needs { #environments-what-a-change-needs }

[`pacto diff`](#diff) compares environments by name:

| Change | Classification |
|---|---|
| An environment added | Non-breaking: it only adds values to check |
| An environment removed | Potentially breaking: the environment may still run the service |
| An environment's `file`, `lifetime`, `expires` or `owner` added, removed or changed, at `environments[<name>].<field>` | Non-breaking: they describe this service's own environment, and no consumer reads them |
| A value in an environment's file added, removed or changed, at `environments[<name>].<configuration>.<path>` | Non-breaking: the values are this service's own inputs, and only the service reads them |

#### Environments and Stages

When [delivery](../how-pacto-works.md#stages-and-records) promotes a version, it
matches the Stage's `spec.environment` against the environment names the
version's contract declares. The `pacto.environment` check runs the same
`environments` stage as `pacto validate`, on the version's own bundle:

| The version's contract | The promote |
|---|---|
| Declares no `environments` | Goes on. The check says it does not apply |
| Declares environments, but none named like the Stage's `spec.environment` | Waits for the service's team to approve it |
| Declares that environment, and its values fail with an error from [How values are checked](#how-values-are-checked) | Waits for the service's team to approve it, with each error located in the file |
| Declares that environment, and its values are `ENVIRONMENT_VALUES_UNVERIFIED` | Waits for a person to [accept the unknown](../glossary.md#accept-the-unknown) |
| Declares that environment, and its values fail with one of the four [offering parameter codes](#offering-parameters) | Stops. No approval clears it |
| Declares that environment, and the applier applies values that differ from its file, or it declares no file while the applier applies one | Waits for a person to accept the unknown |
| Declares that environment, and its values pass | Goes on |

Name each environment after the `spec.environment` of the Stages that deliver
the service there, such as `staging`. A Stage Pacto creates has the `spec.environment` of
its installation ladder rung.

#### Values per environment

One deploy digest carries every environment's values, such as a chart with
`values-staging.yaml` and `values-production.yaml`, so production is offered
only what staging verified. The Stage's applier selects the file for its
`spec.environment`. Pacto reads that selection and never writes or renders it.

Keep the environment file's `chart:` entry equal to the chart's
`values-<environment>.yaml`. The delivery plan cites the selected file and its
sha256 from the promoted digest, and `pacto.environment` passes when those
values equal the values Pacto checked. A missing file waits for a person.

| Applier | The selection Pacto accepts |
|---|---|
| Argo CD Application | `spec.source.helm.valueFiles: [values-<environment>.yaml]`, with nothing else under `helm` |
| Flux Kustomization | `spec.path` ending in `overlays/<environment>` |
| Flux HelmRelease | None: it cannot select a values file inside an OCI chart, so a chart that carries `values-<environment>.yaml` waits for a person |

Any other selection sets `Mediated` `False` with `OtherEnvironmentValues`; see
the [operator reference](../integrations/kubernetes/delivery-setup.md#values-per-environment).

## Interface

`interface` marks a contract as a canonical interface: the common core every
implementation of one kind of infrastructure honours. An adapter implements
the interface for one technology, and an organization's offering binds an
adapter per environment. Consumers keep naming the offering. The other
sections are in [Contract sections](#sections) and
[Configuration and policy](#configuration-and-policy).

### `interface` field { #interface_1 }

Optional. Needs `pactoVersion: "2.6"`: an older contract with it, or with
[`service.implements`](#implements), fails validation with `NEEDS_PACTO_2_6`.

```yaml
pactoVersion: "2.6"
service: {name: postgresql, version: 1.0.0, owner: {team: platform}}
interface:
  apiVersion: catalog.pacto.trianalab.io/v1
  kind: PostgreSQL
  xrd: crossplane/xrd.yaml
  category: database
  family: relational
  outputs:
    keys: [host, port, dbname, user, password, uri]
    status:
      - {path: secretName, required: true}
      - {path: restored, required: true, echoes: restore}
  conditions: [Ready]
  creates: [{group: postgresql.cnpg.io}]
configurations:
  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}
```

| Field | Type | Required | Meaning |
|---|---|---|---|
| `apiVersion` | string | Yes | The group and version of the embedded XRD. A new major publishes a new XRD under group `v<N>.catalog.pacto.trianalab.io` |
| `kind` | string | Yes | The composite kind the XRD defines |
| `category` | string | Yes | The interface's category: `database`, `cache`, `messaging`, `storage`, `network`, `identity`, `security`, `observability`, `compute`, `ai` or `platform` |
| `family` | string | Yes | The interface's family, from the list its category allows |
| `xrd` | string | Yes | The path of the embedded XRD in the bundle |
| `outputs.keys` | string list | No | The keys of the connection Secret every adapter writes |
| `outputs.status[]` | object list | No | A status path (`path`), whether every adapter writes it (`required`) and the core input it echoes (`echoes`) |
| `conditions` | string list | Yes | The conditions every adapter reports; `Ready` is always one |
| `creates[]` | object list | Yes | The `group`, and optionally the `kind`, any adapter may compose: the ceiling of each adapter's own `creates` |
| `network` | object | No | The `port` a consumer reaches every adapter on, and its `protocol` (`TCP`, the default, `UDP` or `SCTP`). An adapter's `outputs.endpoint` that names no port takes this one; see [Allow only the traffic contracts declare](../network-policies.md) |
| `serves[]` | object list | No | What the interface offers to other services, at most 8 entries: the `name` a use names with `x-pacto-service`, its `protocol` (`http` or `grpc`), the `port` of the Kubernetes Service an adapter composes for it, the core path of the need that names its `route` and `allow`, the core path of the list of services that may use it or `any`. An entry with no `allow` serves only its own service. See [Serves](#serves) |
| `attaches` | object | No | What a configuration of the interface attaches to: `to`, a list of target interface names, families or the reserved `service` and `environment`, and `hint`, the one of `to` a canvas offers first. See [Attachments](#attachments) |

#### Category and family { #interface-category }

`category` and `family` classify the interface for catalog navigation,
fleet filters and policy selectors. Portability comes from the interface
itself. Each category allows a closed list of families:

| Category | Families |
|---|---|
| `database` | `relational`, `document`, `keyValue`, `wideColumn`, `graph`, `timeSeries` |
| `cache` | `keyValue` |
| `messaging` | `queue`, `stream` |
| `storage` | `object`, `block`, `file`, `backup` |
| `network` | `route`, `dns`, `gateway` |
| `identity` | `authentication`, `oidc`, `workloadIdentity` |
| `security` | `certificate`, `secrets`, `policy` |
| `observability` | `telemetry` |
| `compute` | `cluster`, `sandbox` |
| `ai` | `model`, `agent` |
| `platform` | `controlPlane` |

A category or family outside this table fails validation with
`InterfaceTaxonomyUnknown`.

#### The core { #interface-core }

The configuration named `provisioning` is the core: the inputs a consumer
sets on every adapter. `pacto check` refuses a core with `InterfaceInvalid`
when it breaks one of these rules:

- It is closed (`additionalProperties: false` everywhere).
- It reserves one property, `extensions: {"type": "object"}`, whose keys are
  adapter keys. The core never describes their content.
- Every property carries `x-pacto-tier` and is listed in `required` or
  carries a `default`. A property that names another configuration
  (`x-pacto-dependency`), another service by what it serves
  (`x-pacto-service`) or one of
  the consumer's interfaces (`x-pacto-interface`) needs neither: absent, it
  names none.
- No property carries `x-pacto-owner`.
- Every property but `class` and `extensions` is declared with the same type
  in the `v<major>` spec of the embedded XRD.
- Every `outputs.status` path is in the XRD's status, and each `echoes` names
  a core property, or `restore` on a core that declares `x-pacto-restore`.

The interface also carries the guarantees every adapter owes: `state`,
`readiness` claims, `x-pacto-restore` in the core and `interfaces[].guarantees`.

#### Serves

An interface lists in `serves` each name another service may use. The
`gateway` interface serves `gateway` to any service:

```yaml
interface:
  serves:
    - {name: gateway, protocol: http, port: 443, allow: any}
```

`pacto check` refuses an entry with `InterfaceInvalid` when its name is
served twice, when its `route` names no need (`x-pacto-dependency`) of the
core, or when its `allow` is neither `any` nor the path of a list of strings
whose items `pattern` refuses `*`.

#### Attachments

An attachable interface, such as a certificate or a DNS record, declares in
`attaches` what a configuration of it attaches to. A target takes it through
an input: a property of its interface's core, or of its adapter's
`extensions`, marked `x-pacto-dependency` with the attachable's interface or
offering name. The input holds the name of the attachable configuration.

```yaml
interface:
  # ...
  attaches:
    to: [gateway, http-route, postgresql, service]
    hint: gateway
```

`pacto block plan service/<name> --attach <attachable>=<target>` (edit
`attach: [{attachable, target}]` on `pacto_block_plan` and `POST
/api/block/plan`) sets the attachable's name at the target's input. An empty
target attaches it to the service itself: the service's own claim is the
attachment, and its workload reads the claim's connection Secret. The plan
refuses a pair the attachable's interface does not list, or one no input
takes, with `AttachmentNotAccepted` and names the targets of the service
that take it. A target whose input only some environments' adapters declare
is refused for the others, naming them. `GET /api/block/attachments` lists
every pair the catalog in your view allows, with the same rule. A `hint`
outside `to` fails validation with `InterfaceInvalid`.

#### Implements { #implements }

`service.implements` names the interface a contract implements.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `ref` | string | Yes | The `oci://` reference of the interface; [`pacto lock`](#lockfile) pins it |
| `adapter` | string | No | The adapter key, lowerCamelCase such as `awsRds`. Only an adapter carries it |

An adapter declares its extensions in the configuration named `extensions`;
see [Extensions](#adapter-extensions). An offering that
implements the interface names no `adapter` and keeps a byte-identical copy
of the core at the pinned digest as its parameter schema; a copy that
differs is `AdapterInterfaceMismatch`.

The schema refuses a contract that carries both `interface` and
`service.implements`, and `service.offering` beside `interface` or beside
`service.implements.adapter`.

#### Changes { #interface-changes }

[`pacto diff`](#diff) classifies these changes as breaking: an output key,
a required status path, a condition, a `creates` entry or a `serves` name
removed, a required status path added, the kind or group changed and the adapter key renamed. An
optional status path added and a `serves` name added are minor changes; a
`serves` entry whose protocol, port, route or allow changed is potentially
breaking. Between two revisions of an
interface, a readiness claim removed and a lower `dataCriticality` are
breaking too, and so is a restore the core no longer offers in any schema.

## Interfaces and adapters { #interfaces-and-adapters }

A canonical interface publishes a closed core that every implementation
honours. An adapter implements one interface on one platform, and an
offering binds adapters per environment in its `producers.yaml`
([An offering that implements an interface](#an-offering-that-implements-an-interface)).
The [`interface`](#interface) section describes the interface contract.

### How a provision picks the offering { #how-a-provision-picks-the-offering }

A configuration can reference the interface instead of an offering. The
provision then reads the platform map: the offering named under the
environment's `interfaces` serves it, at its newest published version.
An environment with no offering for the interface fails with
`InterfaceNotServed`, and an offering of another interface or major fails
with `AdapterInterfaceMismatch`. The provision intent renders the offering
digest the approved plan names, even after a newer version is published.

The promoter reads the platform map it verifies and each offering's newest
release at `<registry>/<offering>`. `pacto delivery plan --detected` reads
the same map and offerings under the registry the operator advertises, so
its plan predicts the promoter's. Without `--detected` the configuration
stays unknown and the plan asks a person.

### How a provision picks the adapter { #how-a-provision-picks-the-adapter }

A provision records the adapter bound for the Stage's environment and class
in the change's `adapter` and `adapterDigest`, and its `class` becomes that
adapter's Composition, or its `default` Composition when the interface has
no class. The rendered values keep the consumer's extensions for that
adapter and add the platform values the binding sets there. The change
lists the consumer's other extension keys in `droppedExtensions`, so a
reviewer sees what this environment renders without.

The workload reads the connection Secret the adapter's `outputs.secret`
names, the one the platform's Composition writes (see
[Connection Secrets](#connection-secrets)). When the adapter's
`outputs.keyMap` renames a key, such as `user` from the platform's
`username`, the connection patch reads each key by name: an env var per
canonical key through `valueFrom.secretKeyRef`, and a volume named like the
Secret whose `items` put each platform key at its canonical path. Pacto
writes no Secret of its own.

The offering gate runs the conformance kit's static leg again and requires
a proof signed by an identity the trust policy lists with
`attests: [adapter]`. A missing, untrusted, stale or self-attested proof is
`AdapterNotConformant`. A proof Pacto could not read asks a person.

The offering plan applies the same rule before a binding is published: it
refuses to bind an adapter, or to move to an interface digest, while the
adapter has no current proof against that core. A proof attested only by
the adapter's own publisher needs a person to sign the binding.

### The conformance kit { #adapter-conformance-kit }

`pacto block test` runs the conformance kit on an adapter against its
interface. Its `service.implements` names the interface by digest and an
adapter key, such as `awsRds`, and its `producers.yaml` names the composite
kind it writes and where each core field lands. The kit refuses an unmapped
core input (`AdapterCoreUnmapped`), a target that is no typed spec field of
the target XRD (`AdapterFieldTargetInvalid`), a missing output
(`AdapterOutputMissing`), an unprefixed extra key
(`AdapterOutputUndeclared`) and a weaker guarantee (`ProviderCannotSatisfy`).
It notes the classes an adapter leaves out (`ADAPTER_PARTIAL_COVERAGE`). An
interface of the same slug from a signer the trust policy rejects is another
interface (`AdapterInterfaceMismatch`).

### Change an interface or an adapter { #change-an-interface-or-an-adapter }

A new revision of a published interface or adapter is a block plan with
edit paths and no start, published signed like every block:

```bash
pacto block plan interface/postgresql --registry <registry> \
  --set 'core.properties.maxConnections={"type":"integer","minimum":1}'
pacto block plan adapter/postgresql-aws-rds --registry <registry> \
  --set outputs.keyMap.user=username
```

- An interface takes `interface.<field>` (outputs, conditions, creates),
  `core.properties.<property>` and `core.required`. A core property is
  declared on the spec of the embedded XRD too, and the interface-core
  suite judges the result.
- An adapter takes its `producers.yaml` mapping (`producer`, `target`,
  `classes.<class>`, `creates`, `outputs.<field>`, `outputs.keyMap.<key>`)
  and its Compositions as `compositions.<name>` (`crossplane/<name>.yaml`;
  null removes one).
- Either takes `version`, `summary` and `owner`. The plan grades the edit
  against the revision it edits and raises the version the grade needs.

A brand-new one takes the same paths with `--start scratch`. A new
interface's plan writes its XRD from the core and the outputs, and refuses
one that disagrees with them (`InterfaceInvalid`).

### Rebinding and migration { #rebinding-and-migration }

A rebinding applies to new resources. An existing resource keeps the
adapter digest it was provisioned with: the change that moves it lists
`adapter` in its fields, is destructive and waits for a person's approval.
The provision intent refuses a revision that renders through another
adapter than the approved one.

### Filter by category and family { #category-and-family }

Every interface declares `interface.category` and `interface.family` from the
[closed table](#interface-category). The same filter serves every surface:

- CLI: `pacto fleet offerings --category database` and
  `pacto fleet entities --family relational`.
- MCP: the `category` and `family` arguments of `pacto_fleet_entities`.
- Dashboard API: `GET /api/fleet/entities?category=database&family=relational`.

A filter with no kind lists interfaces, adapters and the offerings that
implement them.

### Interfaces and adapters in the fleet { #interfaces-and-adapters-in-the-fleet }

`pacto fleet entities --kind interface` and `--kind adapter` list them as
entity kinds of one shape. Each row carries `canonical`: the version, the
interface an adapter implements, its adapter key and target, an interface's
adapters and the offerings that use either. `pacto fleet offerings` lists the
organization's offerings only.

An offering that implements an interface carries `implementation`:

- `interface`: the pinned reference, version, category and family.
- `adapters`: one entry per `producers.yaml` path, with its environment,
  class, adapter key, target and `conformance`.
- `resources`: the existing composites of a bound adapter's target. They join
  the offering and stay portable.
- `portability`: the portable and non-portable consumer configurations, each
  with its reasons.

`pacto fleet offerings --output-format json`, `pacto_fleet_get` with
`offering` and `GET /api/fleet/entities/offering` return the same
`implementation`.

#### Conformance in the fleet { #fleet-conformance }

Fleet runs the conformance kit's static leg again over the two bundles, then
judges the proofs a registry source read as the offering gate judges them.
The state is `conformant`, `notConformant` or `unknown`, with each guarantee
`verified` or `attested`. `brownfield` marks a proof taken on a platform's
XRD, and `selfAttested` a proof only the adapter's publisher signed. The
operator's detection reports the hash of each XRD and of its Compositions.
A change since the proof is drift, and the adapter reads `notConformant`
with the drift named.

### Consumer portability { #consumer-portability }

A configuration that references the interface resolves per environment
through the platform map, by the resolver the provision uses. Its
`environments` lists where it resolves to the offering. These reasons make
a configuration non-portable:

| Code | Reason |
|---|---|
| `OFFERING_NOT_PORTABLE` | It references the offering instead of the interface |
| `EXTENSION_NOT_PORTABLE` | It sets `values.extensions.<adapter>`, or a workload reads an adapter-prefixed output key such as `awsRds.readerHost` |
| `ADAPTER_PARTIAL_COVERAGE` | A bound adapter does not serve its class |

Pacto reads the key names a workload reads from its pod spec and never reads
Secret data. A workload that reads a connection Secret whole sets
`keysUnread` with the reason, since the keys it uses are unknown.

### Impact on portability { #impact-on-portability }

`pacto impact` and `pacto_impact` add a `portability` section for an
implementing offering or an adapter:

- A `producers.yaml` path that moves to another adapter is a rebinding. It
  lists the live resources the old adapter holds there, and any live
  resource makes the change `BREAKING`.
- A consumer whose extensions the new adapter drops gets
  `EXTENSION_NOT_APPLIED`, and one whose class it does not serve gets
  `ADAPTER_PARTIAL_COVERAGE`. Both are warnings.
- A workload that reads a key only the old adapter writes gets a breaking
  `EXTENSION_NOT_PORTABLE` line.
- An adapter release that narrows or removes an extension field is
  `BREAKING` when a consumer sets that field, and `NON_BREAKING` otherwise.
- Removing an offering accepted from an inferred one names, in `movesTo`, the
  canonical offering its consumers move to.

## Connection Secrets { #connection-secrets }

A claim gives the consuming workload what the `outputs` of the binding that
renders it declare in `producers.yaml`: connection keys in a Secret, an
identity binding or a secrets-store. That is the offering's own file, or
the file of the adapter it binds when it implements an interface. Pacto
wires a connection only for declared keys and their Secret.

### Declare the outputs { #declare-the-outputs }

```yaml
outputs:
  keys: [host, port, username, password]
  secret: "{name}-conn"     # {name} is the claim's resource name
  keyMap: {username: user}  # optional: username is read from the Secret's key user
```

- `keys` names the connection keys the Secret holds.
- `secret` names the Secret the producer writes them to in the service's
  namespace. `{name}` stands for the claim's resource name, the composite's
  `metadata.name`.
- `keyMap` names the Secret key each connection key is read from when they
  differ. An adapter maps its interface's keys to the platform's.

A file that declares only `outputs` names no producer: a catalog package the
platform team installs makes the offering. An offering that implements an
interface declares no `outputs`; its adapters do. The adapters of the
starter `postgresql`, `oidc-auth`, `cache`, `bucket`, `queue` and `vcluster`
interfaces declare `<resource>-app`, `<resource>-oidc-client`,
`<resource>-valkey-auth`, `<resource>-s3`, `<resource>-nats` and
`<resource>-kubeconfig`. A hosted producer composes the Secret named from the composite's
`metadata.name`, so its offering declares `secret: "{name}"`.

#### The only Secret a producer composes { #connection-secret-only }

The connection Secret `outputs.secret` names is the only core Secret a
producer may compose. The offering plan checks it before apply, the
conformance kit checks it in its render and live legs, and the provider
adapter checks it after apply. Any other composed Secret, an internal one
too, is `ProducerResourceNotAllowed`. Outputs that name keys but no `secret`
allow no composed Secret.

The live leg reads the keys of that same Secret, whichever status field
reports it, such as `secretName` or vcluster's `kubeconfigSecret`. For
outputs that name no `secret` it reads the Secret at the composite's
`secretName` status, else its `writeConnectionSecretToRef`.

A configuration whose offering declares no keys and Secret, no identity and
no secrets-store gets no connection. `pacto check`, `pacto validate` and the
provision plan of `pacto delivery plan` note it with
`ConnectionOutputsUndeclared`, an info code that names the configuration and
how to declare the outputs. For an implementing offering the note names
each bound adapter that declares none. The starter `http-route` and
`certificate` adapters declare no Secret.

### How Pacto wires a connection { #how-pacto-wires-a-connection }

In platform mode Pacto adds one patch to the Kustomization it created for a
managed Stage, and mediation accepts no other patch there. For each
connection the patch gives an `env` entry per key and a pod volume named like
the Secret that projects each key at its own name, for a workload that mounts
it. The consuming configuration's `env` can rename the variable a key lands
in (see [Name what the app reads](#name-what-the-app-reads)).

The patch goes to the workload's only container, whatever its name, at the
pod template of its kind (a CronJob's under `jobTemplate`). When the workload
has several containers it goes to the one named like the service. With none
of that name the promote is refused with `ConnectionContainerAmbiguous`.

When Pacto cannot read the containers, or the Secrets the version gives, the
promote holds for a person with `ConnectionContainersUnread` and the existing
patch stays. Pacto removes the patch only for a version that gives no
connection Secret.

Anywhere else `pacto delivery plan` prints the snippet to add, and Resources
reads `wired: yes`, `no` or `unknown` from whether the workload references
the Secret.

### How the variables are named { #how-the-variables-are-named }

Pacto names each variable by the configuration and the key, each in upper
snake case (upper case, each run of other characters one `_`), joined by
`_`:

| Configuration | Key | Variable |
|---|---|---|
| `database` | `uri` | `DATABASE_URI` |
| `cache` | `password` | `CACHE_PASSWORD` |
| `backups` | `AWS_ENDPOINT_URL` | `BACKUPS_AWS_ENDPOINT_URL` |
| `jobs` | `NATS_URL` | `JOBS_NATS_URL` |

The prefix is the configuration's name, which a contract gives once, so two
databases never share a variable, and a key two offerings both give, such as
`password`, lands in two variables. The patch reads each key by name with
`secretKeyRef`: an `envFrom` entry would give every key of the Secret
unprefixed, and its `prefix` keeps a key such as `uri` in lower case.

### Name what the app reads

A claim of an offering gives the workload the connection keys its outputs
declare, in the Secret they land in. The workload reads each key as the
environment variable [named above](#how-the-variables-are-named). `env`
gives a key another name, the one the app expects:

```yaml
configurations:
  - name: database
    ref: oci://ghcr.io/acme/catalog/interfaces/postgresql:1.1.0
    required: true
    env:
      uri: DB_URL    # the app reads the key uri as DB_URL
```

Each key must be one the offering gives the workload: the `outputs.keys` of
the interface the ref names or the offering implements, else the keys and
`keyMap` of the offering's `producers.yaml`. Each name must be a valid
environment variable name that no other key is read as. A key the offering
does not give, or a name another key already has, is
`ConnectionEnvInvalid`. A key left out keeps the name Pacto gives it. The promoter's
connection patch then gives the workload's container one `env` entry per
key, each a `secretKeyRef` to the Secret's key. `env` needs pactoVersion 2.6
(`NEEDS_PACTO_2_6` otherwise).

The dashboard reads what a connection gives the app from
`GET /api/block/connection`, and the service builder sets `env` through the
service edit `add_configuration_refs`.

## Validation layers { #validation }

`pacto validate` tells you whether a contract is well-formed before anyone
relies on it. Run it in the bundle directory:

```bash
pacto validate .
```

It runs three checks in order and then the
[configuration-refs stage](#configuration-references-stage) and the
[environments stage](#environments-stage), and so does anything else that has
to trust a contract. `pack`, `push` and `publish` refuse before they write or
transmit a byte, and the operator revalidates every bundle it loads.
Each layer short-circuits: if it fails, the layers after it are skipped, so one
broken field can hide the rest. A failed configuration-refs stage skips
nothing.

### Layer 1: Structural (JSON Schema)

Validates against the embedded schema of the contract's version, from `pacto-v2.0.schema.json` to `pacto-v2.6.schema.json`:

- Field types match
- Required fields are present (including the mandatory `required` on `configurations[]` and `dependencies[]`, and `environments[].file` before 2.6)
- Enum values are valid (for example interface `type` is `openapi`/`asyncapi`/`grpc`/`mcp`, `capabilities[].type` is `health`/`metrics`/`extension`, `policies[].target` is `contract`)
- Fields that must carry a value are non-empty (for example `interfaces[].ref` and `checks[].file`)
- Discriminated shapes hold: a `configurations[]` entry has exactly one of `schema` or `ref`, a `capabilities[]` `extension` requires a namespaced `ref` and `health` or `metrics` sets no `ref`
- State invariants hold (`stateless` requires `ephemeral` durability)
- A `pacto.inferred.yaml` in the bundle parses, and every file it cites is in the bundle with the digest it records, and a `surface` section names the identity `service.external` names (`INFERRED_RECORD_INVALID`)
- A [declaration](#declaration) in that record agrees with `pacto.yaml`: each range it accepts or requests is the declared `compatibility` (`DECLARATION_ACCEPTED_MISMATCH`) and each other proposed range stays `unknown` (`DECLARATION_RANGE_NOT_ACCEPTED`)
- An `inferredFrom` of `external:<identity>` in that declaration names the identity `service.external` names (`DECLARATION_EXTERNAL_MISMATCH`)
- An `inferredFrom` of `offering:<producer>/<service>@sha256:<hex>` in that declaration names the offering `service.offering` names (`DECLARATION_OFFERING_MISMATCH`)
- Each key that record's `inputs.declaration` says was [carried from a registry declaration](#format) is declared in `pacto.yaml` (`CARRIED_FIELD_NOT_DECLARED`)

Structural failures report `SCHEMA_VIOLATION`. A field a later version adds,
in an older contract, reports that version's code for each use instead: set
`pactoVersion` to that version, which keeps every older field.

| Field | Version | Code |
|---|---|---|
| `publish`, `checks`, an external dependency, an `mcp` interface | `"2.1"` | `NEEDS_PACTO_2_1` |
| An interface `lifecycle`, `compatibilityEpoch` or `guarantees`, a dependency `requires` | `"2.2"` | `NEEDS_PACTO_2_2` |
| `environments` | `"2.3"` | `NEEDS_PACTO_2_3` |
| `service.domain`, `service.offering`, `service.summary`, `service.lifecycle`, `service.template`, `service.origin`, `values` or a `configuration` selector beside a configuration `ref` | `"2.4"` | `NEEDS_PACTO_2_4` |
| `service.external`, a dependency `compatibility: unknown` or `identity`, an interface `port`, `breaks`, a `pacto.inferred.yaml` in the bundle | `"2.5"` | `NEEDS_PACTO_2_5` |
| An environment `offering`, `interface`, `service.implements`, `x-pacto-owner` in a configuration schema | `"2.6"` | `NEEDS_PACTO_2_6` |
| No field: the contract declares a `pactoVersion` older than the CLI's newest | any older 2.x | `CONTRACT_BEHIND` (info, never fails `pacto validate`) |

- `pacto validate` and `pacto_check` report `CONTRACT_BEHIND` on the
  structural stage, in `warnings`, with `valid` and the exit code unchanged.
- Its message says what raising `pactoVersion` does. Validation checks the
  `pacto.yaml` you wrote, without `-f` or `--set` values, again at the newest
  version. The message says the raise keeps what the contract means, or names
  the finding it would add (usually `ENVIRONMENT_VALUES_MISSING`, because from
  `"2.4"` a required configuration taken by `ref` has its defaults checked) or
  says to fix the errors the run reports before Pacto can tell.
- When raising a contract older than `"2.4"` that takes a configuration by
  `ref` adds no finding, the message says the operator then also accepts
  `ContractOverrides` values for those configurations.
- The fleet revision detail (`pacto fleet entity`, `pacto_fleet_entity` and
  the dashboard revision page) shows the declared `pactoVersion` as
  `2.3 (behind 2.6)`. In JSON, `pactoVersionCurrent` is the newest version the
  Pacto that answered knows, and `pactoVersionUnknown` marks a version it does
  not know. A revision [`pacto ci`](../ci.md#older-contracts) raised in memory
  reads `2.6 (migrated from 2.4, inferred)`, or
  `2.6 (behind <newer>; migrated from 2.4, inferred)` for a newer Pacto. In
  JSON, `migratedFrom` holds the version the authored `pacto.yaml` declared. It
  is inferred, read only from a verified `pacto.inferred.yaml`.
- When the message says the raise keeps what the contract means, it ends with
  "run `pacto migrate` to rewrite the file". `pacto migrate` rewrites every
  behind `pacto.yaml` in a repository, and only in that case.
- A 1.x contract follows
  [MIGRATION.md](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md)
  and is never raised automatically.

A contract that fails to **load**, because of malformed YAML, an unknown field or a
`pactoVersion` other than `"2.0"`, `"2.1"`, `"2.2"`, `"2.3"`, `"2.4"`, `"2.5"` or `"2.6"`, fails before any layer runs and reports
`PARSE_ERROR`. Loading is the parse step that turns `pacto.yaml` into a
contract. Validation starts once it succeeds.

An absent `pactoVersion` reads as the newest version the CLI supports. In a
`"2.5"` contract `service`, `service.name` and `service.version` may be absent
too, so an empty `pacto.yaml` is valid. `pack`, `push` and `publish` write the
version into the bundled `pacto.yaml` and refuse a contract that does not
declare `service.version` (`PUBLISH_NEEDS_SERVICE_VERSION`) or `service.name`
(`PUBLISH_NEEDS_SERVICE_NAME`). A bundle read from a registry, and an inline
contract in a Pacto resource, must declare all three.

The operational graph drops an inferred name another service also claims
(`SERVICE_NAME_COLLISION`). `pacto impact` keeps a breaking change to a
contract with an inferred name `unverified` (`SERVICE_NAME_INFERRED`).

### Layer 2: Cross-field

Validates semantic references and consistency:

| Rule | Code |
|---|---|
| `service.version` [parses as semver](#service), leniently: `1`, `0.1` and `v0.1` all pass | `INVALID_SEMVER` |
| Interface names are unique | `DUPLICATE_INTERFACE_NAME` |
| `interfaces[].lifecycle` dates are strict `YYYY-MM-DD` and `sunset` is not before `deprecated` | `INVALID_INTERFACE_LIFECYCLE` |
| `interfaces[].lifecycle.successor` names another interface or is an absolute URL | `INTERFACE_SUCCESSOR_UNKNOWN` |
| `service.lifecycle` dates are strict `YYYY-MM-DD` and `sunset` is not before `deprecated` | `INVALID_SERVICE_LIFECYCLE` |
| `service.lifecycle.successor` is an absolute URL | `SERVICE_SUCCESSOR_INVALID` |
| `service.template.plugins[].name` values are unique | `DUPLICATE_TEMPLATE_PLUGIN` |
| `service.origin.ref` is a valid `oci://` reference or a directory path | `INVALID_ORIGIN_REF` |
| Configuration names are unique | `DUPLICATE_CONFIGURATION_NAME` |
| Policy names are unique | `DUPLICATE_POLICY_NAME` |
| Dependency names are unique | `DUPLICATE_DEPENDENCY_NAME` |
| Interface spec file exists in the bundle | `FILE_NOT_FOUND` |
| Interface spec file parses, if the ref ends `.json`, `.yaml` or `.yml` (for any other extension, only existence is checked) | `INVALID_INTERFACE_SPEC` |
| An `mcp` interface file lists tools, each with a name used once | `INVALID_MCP_TOOLS` |
| Check names are unique | `DUPLICATE_CHECK_NAME` |
| `checks[].file` exists in the bundle | `FILE_NOT_FOUND` |
| `extension` capability `ref` is well-formed | `CAPABILITY_REF_INVALID` |
| Each standard capability type is declared once | `DUPLICATE_CAPABILITY` |
| `capabilities[].binding.interface` matches a declared interface | `CAPABILITY_INTERFACE_UNKNOWN` |
| `capabilities[].binding.path` is a safe application path | `CAPABILITY_PATH_INVALID` |
| OCI dependency refs (`oci://`) are valid OCI references | `INVALID_OCI_REF` |
| A dependency has a `name`, or a `ref` its name is derived from | `DEPENDENCY_NAME_REQUIRED` |
| A dependency without `ref` is `external`, or from 2.5 a dependency by name | `DEPENDENCY_REF_REQUIRED`, `NEEDS_PACTO_2_5` |
| A dependency by name gives no `version` | `VERSION_WITHOUT_REF` |
| An external dependency without `ref` has a `version` | `EXTERNAL_VERSION_REQUIRED` |
| `compatibility` appears only with `ref`, and `version` only without it | `COMPATIBILITY_WITHOUT_REF`, `VERSION_WITH_REF` |
| An `identity` other than `spiffe://` appears only on an `external` dependency without `ref` | `IDENTITY_WITHOUT_EXTERNAL` |
| `identity` and `service.external` are canonical external identities, other than `other-egress` | `INVALID_EXTERNAL_IDENTITY` |
| A `spiffe://` `identity` appears only on a dependency with `ref` and is a SPIFFE ID | `INVALID_WORKLOAD_IDENTITY` |
| A dependency with `ref` has a `compatibility` range | `EMPTY_COMPATIBILITY` |
| Compatibility ranges are valid semver constraints | `INVALID_COMPATIBILITY` |
| OCI dependency pins a digest | `TAG_NOT_DIGEST` (warning) |
| `configurations[].ref` is a valid OCI reference | `INVALID_CONFIG_REF` |
| `configurations[].schema` file exists in the bundle | `FILE_NOT_FOUND` |
| `configurations[].schema` file is valid JSON | `INVALID_CONFIG_JSON` |
| `configurations[].schema` file is valid JSON Schema | `INVALID_CONFIG_SCHEMA` |
| `configurations[].values` match the local schema (values beside a `ref` are checked by the [configuration-refs stage](#configuration-references-stage)) | `CONFIG_VALUES_VALIDATION_FAILED` |
| `policies[].schema` file exists in the bundle | `FILE_NOT_FOUND` |
| `policies[].schema` file is valid JSON | `INVALID_POLICY_JSON` |
| `policies[].schema` file is valid JSON Schema | `INVALID_POLICY_SCHEMA` |
| `policies[].ref` is a valid OCI reference | `INVALID_POLICY_REF` |
| Environment names are unique | `DUPLICATE_ENVIRONMENT_NAME` |
| `environments[].file` is a path in the bundle and the file exists | `FILE_NOT_FOUND` |
| `environments[].expires` appears only with `lifetime: temporary` | `ENVIRONMENT_EXPIRES_NOT_TEMPORARY` |
| `environments[].expires` is an RFC 3339 time such as `2026-11-20T00:00:00Z` | `INVALID_ENVIRONMENT_EXPIRES` |
| `bindings.yaml`, when the bundle ships one, binds only declared interfaces and configurations, each once, to a port and a ConfigMap or Secret | `BINDINGS_INVALID` |
| `readiness.claims[].id` are unique within the contract | `DUPLICATE_READINESS_ID` |
| `readiness.claims[].evidence` has non-whitespace content | `EMPTY_READINESS_EVIDENCE` |
| `readiness.claims[].description` (when present) has non-whitespace content | `EMPTY_READINESS_DESCRIPTION` |
| `readiness.expires` is a strict `YYYY-MM-DD` date | `INVALID_READINESS_EXPIRES` |
| `readiness.history[].{date,version,author,description}` are valid/non-blank | `INVALID_READINESS_REVISION` |
| A consumer appears in one `breaks[]` entry at most | `DUPLICATE_BREAK_CONSUMER` |
| `breaks[].consumers` never names the service itself | `BREAK_NAMES_SELF` |
| `breaks[].expires` is a strict `YYYY-MM-DD` date | `INVALID_BREAK_EXPIRES` |

This table lists the codes you can see. Layer 1 rejects the contract first and
reports `SCHEMA_VIOLATION` wherever the JSON Schema already constrains a field. That covers the interface and capability `type` enums, a non-empty
`interfaces[].ref` or `dependencies[].compatibility`, the `configurations[]`
`schema`/`ref` choice, `policies[].target` and the stateless/ephemeral
invariant. Layer 2 has
its own check for each of those, but a contract that breaks them never gets past
Layer 1. Build CI rules only on codes in this table.

### Layer 3: Policy checks

Resolves every declared policy and checks the contract against it. Policies apply with strict **AND semantics**: the contract must satisfy all of them. Policies have no precedence or override logic, so contradictory policies fail.

| Condition | Code |
|---|---|
| `policies[].ref` cannot be resolved (resolver unavailable, network error, bundle not found) | `POLICY_REF_UNRESOLVED` |
| Cycle detected in recursive policy resolution chain | `POLICY_REF_CYCLE` |
| Contract violates a policy constraint | `POLICY_VIOLATION` |
| `policies[].ref` was skipped because no resolver was configured | `POLICY_REF_NOT_ENFORCED` (warning) |

`POLICY_REF_UNRESOLVED` is a **hard error**. Validation fails closed when a referenced policy cannot be resolved.

**When ref-based policies are resolved.** Recursive resolution of
`policies[].ref` happens only when a resolver is configured. `pacto validate` and
`pacto push` both supply one, since they can reach OCI/file refs. A `ref` policy
that cannot be fetched then fails closed with `POLICY_REF_UNRESOLVED`, which is
how `pacto push` checks remote policies before publishing. `pacto pack` and the **operator** pass no resolver. They check only the
locally compiled `schema`-based policies and skip `ref` policies, so they never
report the unresolved error. Cycle detection is per chain: a `ref` is a
cycle only when it reappears in its own resolution chain (`A → B → A`); two
sibling policies pointing at the same `ref` resolve independently.

#### Dependency closure

By default Layer 3 checks the root contract only. `pacto validate --closure`
also checks every contract in the dependency closure against the policies the
root resolves. Each dependency's own `policies[]` is left to its owner's
validation. The closure resolves the same way `pacto graph` does, with one fetch
per dependency. External dependencies carry no contract and are skipped.

| Condition | Code |
|---|---|
| A dependency violates a policy the root resolves | `CLOSURE_POLICY_VIOLATION` |
| A dependency cannot be resolved, sits in a dependency cycle or has an unreadable contract | `CLOSURE_DEPENDENCY_UNRESOLVED` |
| A direct dependency declares a [deprecated interface](#interface-lifecycle) | `DEPENDENCY_INTERFACE_DEPRECATED` (warning) |
| That interface has reached its sunset | `DEPENDENCY_INTERFACE_SUNSET` (warning) |
| A direct dependency declares a [service lifecycle](#service-lifecycle) | `DEPENDENCY_SERVICE_DEPRECATED` (warning) |
| That service has reached its sunset | `DEPENDENCY_SERVICE_SUNSET` (warning) |

A policy finding names the dependency in its path, for example
`dependencies[ledger@1.0.0]`. A dependency that cannot be resolved is named in
the message. When a dependency declared it, the path names that dependency. An
unresolvable dependency fails the run, so the check fails closed.

A deprecated interface is a warning that names the interface, its sunset and its
successor, with the path of the dependency that resolved to it, for example
`dependencies[1]`. Both codes stay warnings so the verdict does not change with
the date the check runs. To fail a pipeline after the sunset, gate on
`DEPENDENCY_INTERFACE_SUNSET` in `--output-format json`. When `pacto.lock` is present, the lock is verified first and
a drifted closure fails with the lock error before the closure is checked.

### Configuration-references stage

After the policy layer, the `configuration-refs` stage resolves each
configuration that takes its schema by `ref`. It fetches the referenced
contract, selects one of its configurations and checks the inline `values`
against that configuration's schema. A selected configuration that is itself a
`ref` is followed to the end of the chain. The stage reports `SKIP no
configuration references` for a contract without one.

[Selecting a configuration](#selecting-a-configuration)
describes how the stage picks a configuration from the referenced contract.

| Condition | Code |
|---|---|
| The ref cannot be fetched, read or compiled, or its chain runs past eight refs, and something depends on it (see below) | `CONFIG_REF_UNRESOLVED` |
| The ref cannot be resolved and nothing depends on it, or the caller is a gate | `CONFIG_REF_UNVERIFIED` (warning) |
| Values for the ref were not checked because the caller has no resolver | `CONFIG_REF_NOT_ENFORCED` (warning) |
| The referenced contract declares several configurations and no `configuration` names one | `CONFIG_REF_AMBIGUOUS` |
| `configuration` names no configuration of the referenced contract, or it declares none | `CONFIG_REF_UNKNOWN_CONFIGURATION` |
| The chain of refs comes back to a ref it already followed | `CONFIG_REF_CYCLE` |
| A dependency on the same repository has a `compatibility` the resolved version is outside of | `CONFIG_REF_VERSION_OUTSIDE_RANGE` |
| The inline `values` fail the selected schema | `CONFIG_VALUES_VALIDATION_FAILED` |
| `env` maps a key the offering does not give the workload, or a name another key is read as | `ConnectionEnvInvalid` |
| The referenced contract declares a [service lifecycle](#service-lifecycle) | `DEPENDENCY_SERVICE_DEPRECATED` (warning) |
| That service has reached its sunset | `DEPENDENCY_SERVICE_SUNSET` (warning) |

In a `"2.0"` to `"2.3"` contract, `CONFIG_REF_AMBIGUOUS` and
`CONFIG_REF_UNKNOWN_CONFIGURATION` are warnings, because an older contract can
carry no selector, and values for that configuration stay unchecked.

**Who resolves refs.** `pacto validate`, `pacto push`, `pacto publish` and
`pacto_check` fail closed: a ref reports `CONFIG_REF_UNRESOLVED` when its
resolution protects a check. That is the case when the contract is 2.4, when an
environment gives values for the configuration or when the contract also
declares a ranged dependency on the same repository. A `"2.0"` to `"2.3"` ref
with nothing to check reports `CONFIG_REF_UNVERIFIED` and the stage reports
`SKIP could not verify:`. The fleet, the delivery gate and `pacto doc` report
every unresolved ref as `CONFIG_REF_UNVERIFIED` and skip the stage, so a
missing provider never makes a contract invalid there and never passes its
values. `pacto pack` resolves nothing and warns `CONFIG_REF_NOT_ENFORCED` for
each ref with values to check. The [operator](../integrations/kubernetes/troubleshooting.md#configurations-that-take-their-schema-by-ref)
pulls referenced contracts itself.

Values the resolved schema rejects and selection errors in a 2.4 contract are
errors for every caller: two declarations contradict each other.

### Environments stage

After the policy layer, the `environments` stage checks each environment's
file against the schema of every configuration it names. It runs when the
structural, cross-field and policy layers passed, whatever the
configuration-refs stage reported, and reports `SKIP no environments declared`
for a contract without `environments`. [Environments](#how-values-are-checked)
lists the rules and the codes it reports:

- `ENVIRONMENT_UNKNOWN_CONFIGURATION`, `ENVIRONMENT_VALUES_INVALID`,
  `ENVIRONMENT_VALUES_MISSING` and the `ENVIRONMENT_VALUES_UNVERIFIED` warning;
- `TierNotTunable`, `ParameterOutOfRange`, `ParameterNotDeclared` and
  `ClassNotOffered` for values outside the parameters of an offering whose
  schema declares tiers; see [Offering parameters](#offering-parameters);
- `ENVIRONMENT_OFFERING_NOT_CLUSTER` and the parameter codes for an
  environment's `offering`; see [Environments built from an offering](#environments-built-from-an-offering).

An error in an environment's file carries that file in `file`, with `line` and
`column` pointing into it, also when `--set` or `-f` is given. The stage passes
only when Pacto checked every value set and found no error. A configuration
whose schema is behind a `ref` is checked against the schema the
configuration-refs stage resolved. A `ref` that stage could not resolve leaves
its values unchecked, and so does a run with no bundle files to read, such as
the operator loading an inline contract.
A stage with no error and an unchecked value set reports
`SKIP could not verify:` and names each environment and configuration.

`pacto validate` and `pacto_check` also add an `ENVIRONMENT_EXPIRED` warning to
this stage for each temporary environment whose `expires` is at or before the
clock of the run. The stage keeps its status and verdict. Validation deletes
nothing: remove the environment with `pacto_edit remove_environments` or move
`expires`. For one built from an
offering the warning says its retirement is planned. The fleet, the
delivery gate and `pacto doc` never report this warning.

---

## Contract overrides { #overrides }

Overrides change contract values at the command line without editing `pacto.yaml`, the same way Helm values work:

```bash
pacto validate . --set service.version=2.0.0 -f values-prod.yaml
```

Overrides are available on all commands that take a contract reference: `validate`, `explain`, `doc`, `generate`, `graph`, `pack`, `push` and `lock`. The two commands that take a pair of contracts (`diff`, `impact`) use the prefixed flags in [Diff overrides](#diff-overrides). See the [CLI reference](../cli-reference.md) for the complete command and flag listing.

### Override flags

| Flag | Short | Description |
|------|-------|-------------|
| `--values <file>` | `-f` | Merge a YAML values file into the contract |
| `--set <key=value>` | | Set an individual value using dot-notation |

!!! note
    On `pacto push`, `-f` is the shorthand for `--force`, so spell out `--values`.

### Precedence

Overrides follow the same precedence logic as Helm (lowest to highest):

1. Base `pacto.yaml`
2. Values files (`-f`), in the order they are specified
3. `--set` values

Later sources override earlier ones. Multiple `-f` flags apply in order, and the last file wins for any conflicting key.

### `--set` type inference

`--set key=value` infers the value's type from the string, trying in order:
integer (`int64`) → float (`float64`) → boolean → string. The first parse that
succeeds wins, and a value that matches none stays a string. For example:

- `--set readiness.minScore=80` → integer `80`; `--set ratio=1.5` → float `1.5`.
- `--set flag=true` → boolean `true` (but `--set flag=1` → integer `1`).
- A multi-dot semver like `--set service.version=1.0.0` has two dots, so it matches
  none of the numeric or boolean types and **stays a string**.
  A two-segment value like `1.0` parses as the float `1.0`. Set values that must
  stay strings in a `-f` values file with explicit YAML typing.

### Examples { #overrides-examples }

```bash
# Override the service version
pacto validate my-service --set service.version=2.0.0

# Use a values file for environment-specific overrides
pacto validate my-service -f staging-values.yaml

# Combine both (--set takes precedence over -f)
pacto validate my-service -f staging-values.yaml --set service.version=3.0.0

# Set configuration values validated against the config schema
pacto validate my-service --set configurations[0].values.DB_HOST=localhost

# Set array elements using bracket notation
pacto validate my-service --set interfaces[0].visibility=internal
```

[Configurations as composable claims](#configurations-as-composable-claims) shows a worked per-environment layout: one values file per environment, the array-replacement caveat and this precedence rule applied end to end.

### Diff overrides

`diff` and `impact` each take two contract references, an old one and a new one. To override each side independently, use these prefixed flags:

| Flag | Description |
|------|-------------|
| `--old-values <file>` | Values file for the old (first) contract |
| `--old-set <key=value>` | Set value for the old contract |
| `--new-values <file>` | Values file for the new (second) contract |
| `--new-set <key=value>` | Set value for the new contract |

```bash
# Override only the new contract
pacto diff oci://ghcr.io/acme/svc-pacto:1.0.0 my-service --new-set service.version=2.0.0

# Override both contracts
pacto diff old-service new-service \
  --old-values old-env.yaml \
  --new-values new-env.yaml \
  --new-set service.version=3.0.0

# The same four flags work on impact
pacto impact old-service new-service --new-set service.version=2.0.0
```

### Schema validation

Every command validates the contract against the Pacto JSON Schema after it applies overrides, so every command rejects invalid enum values, unknown fields and type mismatches.

```bash
# Rejected: "invalid" is not a valid enum value for state.type
pacto explain my-service --set state.type=invalid

# Rejected: "unknownField" is not defined in the schema
pacto doc my-service --set service.unknownField=value
```

## pacto diff and change classification: what counts as a breaking change { #diff }

`pacto diff` compares two versions of a contract and tells you which changes can break the services that depend on it. Run it in CI to catch a breaking change before it merges:

```bash
pacto diff oci://ghcr.io/acme/payments-api:1.4.0 ./payments-api
```

Every change goes through a fixed rule table, so the same two contracts always give the same answer. The tables below list every field Pacto compares and its verdict.

Each change is classified as:

- **`BREAKING`**: a change that breaks consumers or platforms relying on the previous contract
- **`POTENTIAL_BREAKING`**: a change that *may* break consumers, depending on how they use the field
- **`NON_BREAKING`**: a safe change that keeps compatibility

A change that matches no specific rule below defaults to **POTENTIAL_BREAKING**. Inside an interface schema the default is **BREAKING**; see [Schema position](#schema-position).

### Service identity

| Field | Change | Classification |
|-------|--------|----------------|
| `service.name` | Modified | **BREAKING** |
| `service.version` | Modified | NON_BREAKING |
| `service.owner.team` | Added / Modified / Removed | NON_BREAKING |
| `service.owner.dri` | Added / Modified / Removed | NON_BREAKING |
| `service.owner.contacts[]` | Added / Modified / Removed | NON_BREAKING |
| `service.domain` | Added / Modified / Removed | NON_BREAKING |
| `service.offering` | Added / Modified / Removed | NON_BREAKING |
| `service.summary` | Added / Modified / Removed | NON_BREAKING |
| `service.lifecycle` | Added / Removed | NON_BREAKING |
| `service.lifecycle.deprecated` | Modified | NON_BREAKING |
| `service.lifecycle.sunset` | Added / Removed | NON_BREAKING |
| `service.lifecycle.sunset` | Modified, earlier | POTENTIAL_BREAKING |
| `service.lifecycle.sunset` | Modified, later | NON_BREAKING |
| `service.lifecycle.successor` | Added / Modified / Removed | NON_BREAKING |
| `service.template` | Added | NON_BREAKING |
| `service.template` | Removed | NON_BREAKING |
| `service.template.plugins` | Modified | NON_BREAKING |
| `service.origin` | Added | NON_BREAKING |
| `service.origin` | Modified | NON_BREAKING |
| `service.origin` | Removed | NON_BREAKING |
| `service.external` | Added / Modified / Removed | NON_BREAKING |

The owner block is compared field by field, so changing a `dri` or adding a
contact while the `team` is unchanged reports that specific change. Contacts are
keyed by `type:value`, and a `purpose` change on an existing contact is a
modification. `service` carries identity only, so the contract has no `image` or
`chart` field to diff. A `pactoVersion` change, such as `"2.0"` to `"2.1"`, is
`NON_BREAKING`.

### Interfaces { #diff-interfaces }

| Field | Change | Classification |
|-------|--------|----------------|
| `interfaces` | Added | NON_BREAKING |
| `interfaces` | Removed | **BREAKING** |
| `interfaces.type` | Modified | **BREAKING** |
| `interfaces.ref` | Modified | POTENTIAL_BREAKING |
| `interfaces.visibility` | Modified | POTENTIAL_BREAKING |
| `interfaces.lifecycle` | Added / Removed | NON_BREAKING |
| `interfaces.lifecycle.deprecated` | Modified | NON_BREAKING |
| `interfaces.lifecycle.sunset` | Added / Removed | NON_BREAKING |
| `interfaces.lifecycle.sunset` | Modified, earlier | POTENTIAL_BREAKING |
| `interfaces.lifecycle.sunset` | Modified, later | NON_BREAKING |
| `interfaces.lifecycle.successor` | Added / Modified / Removed | NON_BREAKING |
| `interfaces.guarantees` | Added | NON_BREAKING |
| `interfaces.guarantees` | Removed | **BREAKING** |
| `interfaces.guarantees.weakened` | Modified | **BREAKING** |
| `interfaces.guarantees.strengthened` | Modified | NON_BREAKING |
| `interfaces.compatibilityEpoch` | Modified (raised or lowered) | **BREAKING** |
| `interfaces.port` | Added / Removed | NON_BREAKING |
| `interfaces.port` | Modified | POTENTIAL_BREAKING |

Interfaces are keyed by `name`. The `type` enum is `openapi`/`asyncapi`/`grpc`/`mcp`, and the spec pointer is `ref`. Deprecating an interface changes nothing a
consumer calls, so it is a notice. An earlier sunset shortens the time consumers
have to migrate. Removing an interface before its sunset is still **BREAKING**,
and the reason says that the sunset has not been reached.

Each [guarantee](#guarantees) is compared on its own: a longer `dedupeWindow` or `retention`, a shorter
`timeout`, `global` ordering in place of `per-key` and a new `idempotent: true`
are stronger. A `delivery` change is weaker in both directions, because a
consumer relying on the old value breaks.

A [`compatibilityEpoch`](#compatibility-epoch) change marks a behavior change that no spec diff can see.

### Configurations { #diff-configurations }

| Field | Change | Classification |
|-------|--------|----------------|
| `configurations[]` | Added | NON_BREAKING |
| `configurations[]` | Removed | **BREAKING** |
| `configurations[]` | One becomes several, so a selector-less `ref` turns ambiguous | **BREAKING** |
| `configurations[].schema` | Added | POTENTIAL_BREAKING |
| `configurations[].schema` | Modified | POTENTIAL_BREAKING |
| `configurations[].schema` | Removed | **BREAKING** |
| `configurations[].ref` | Added | NON_BREAKING |
| `configurations[].ref` | Modified | POTENTIAL_BREAKING |
| `configurations[].ref` | Removed | **BREAKING** |
| `configurations[].configuration` | Added | NON_BREAKING |
| `configurations[].configuration` | Modified / Removed | POTENTIAL_BREAKING |
| `configurations[].values.*` | Added / Modified / Removed | NON_BREAKING |

Dropping a `schema` is `BREAKING`: the configuration a consumer supplies stops
being validated. Introducing a schema where there was none is
`POTENTIAL_BREAKING`, because a configuration that was unchecked before can now
fail validation.

Inline configuration `values` and [environment](#environments-what-a-change-needs)
values are the provider's own inputs. Pacto diffs them key by key (for example
`configurations[app].values.replicas`) and classifies each change `NON_BREAKING`.
Values beside a `ref` are a request the provider's schema checks.
Removing the `configuration` selector can leave the `ref` ambiguous.

### Environments { #diff-environments }

| Field | Change | Classification |
|-------|--------|----------------|
| `environments[]` | Added | NON_BREAKING |
| `environments[]` | Removed | POTENTIAL_BREAKING |
| `environments[].file` | Modified | NON_BREAKING |
| `environments[].file` | Added / Removed (an environment without a values file, 2.6) | POTENTIAL_BREAKING |
| `environments[].*`, a value in the environment's file, for example `environments[production].chart.ingress.host` | Added / Modified / Removed | NON_BREAKING |

### Policy

| Field | Change | Classification |
|-------|--------|----------------|
| `policies[]` | Added | NON_BREAKING |
| `policies[]` | Removed | POTENTIAL_BREAKING |
| `policies[].schema` | Added / Modified / Removed | POTENTIAL_BREAKING |
| `policies[].ref` | Added | NON_BREAKING |
| `policies[].ref` | Modified | POTENTIAL_BREAKING |
| `policies[].ref` | Removed | POTENTIAL_BREAKING |

Introducing a policy `schema` where there was none is `POTENTIAL_BREAKING` for
the same reason it is on a configuration: a contract that no policy checked before
can now fail against it.

### Workload and state

| Field | Change | Classification |
|-------|--------|----------------|
| `workload` | Modified | **BREAKING** |
| `workload` | Added / Removed | NON_BREAKING |
| `state.type` | Modified | **BREAKING** |
| `state.persistence.scope` | Modified | **BREAKING** |
| `state.persistence.durability` | Modified | **BREAKING** |
| `state.dataCriticality` | Modified | POTENTIAL_BREAKING |
| `state.dataCriticality` | Added / Removed | NON_BREAKING |

`workload` and `state` are top-level sections. Scheduling and scaling are
delivery concerns, so the contract has no `runtime`, `lifecycle` or `scaling`
section to diff.

### Capabilities { #diff-capabilities }

| Field | Change | Classification |
|-------|--------|----------------|
| `capabilities` | Added | NON_BREAKING |
| `capabilities` | Removed | POTENTIAL_BREAKING |

Capabilities (`health`, `metrics`, `extension`) are compared as a set, keyed by
`type`, plus `ref` for an `extension`. Adding a capability is a new signal
(`NON_BREAKING`). Removing one loses an observability guarantee
(`POTENTIAL_BREAKING`). The diff ignores `binding`, so re-pointing a
capability's `binding.interface` or `binding.path` produces no change.

### Dependencies { #diff-dependencies }

| Field | Change | Classification |
|-------|--------|----------------|
| `dependencies` | Added | NON_BREAKING |
| `dependencies` | Removed | **BREAKING** |
| `dependencies.ref` | Modified | POTENTIAL_BREAKING |
| `dependencies.compatibility` | Modified | POTENTIAL_BREAKING |
| `dependencies.compatibility.declared` | Modified (from `unknown` to a range) | NON_BREAKING |
| `dependencies.compatibility.unknown` | Modified (from a range to `unknown`) | POTENTIAL_BREAKING |
| `dependencies.required` | Modified | POTENTIAL_BREAKING |
| `dependencies.requires` | Added / Modified | POTENTIAL_BREAKING |
| `dependencies.requires` | Removed | NON_BREAKING |
| `dependencies.identity` | Added / Removed / Modified | NON_BREAKING |

### Breaks { #diff-breaks }

| Field | Change | Classification |
|-------|--------|----------------|
| `breaks` | Added / Removed | NON_BREAKING |
| `breaks.reason` | Modified | NON_BREAKING |
| `breaks.expires` | Added / Modified / Removed | NON_BREAKING |

### OpenAPI

`pacto diff` performs deep comparison of referenced OpenAPI specs, detecting changes at the path, method, parameter, request body and response level.

#### Paths

| Field | Change | Classification |
|-------|--------|----------------|
| `openapi.paths` | Added | NON_BREAKING |
| `openapi.paths` | Removed | **BREAKING** |

#### Methods

| Field | Change | Classification |
|-------|--------|----------------|
| `openapi.methods` | Added | NON_BREAKING |
| `openapi.methods` | Removed | **BREAKING** |

#### Parameters

| Field | Change | Classification |
|-------|--------|----------------|
| `openapi.parameters` | Added (optional) | POTENTIAL_BREAKING |
| `openapi.parameters` | Added (`required: true`) | **BREAKING** |
| `openapi.parameters` | Removed | **BREAKING** |
| `openapi.parameters` | Modified (optional → required) | **BREAKING** |
| `openapi.parameters` | Modified (schema narrowed) | **BREAKING** |
| `openapi.parameters` | Modified (any other) | POTENTIAL_BREAKING |

Introducing a new `required` parameter, or flipping an existing one from
optional to required, is `BREAKING` because existing clients omit it. A
parameter's `schema` sits in [request position](#schema-position), so narrowing
it, for example dropping an `enum` value or lowering a `maxLength`, is
`BREAKING` too. Relaxing required to optional is `POTENTIAL_BREAKING`.

Parameters are identified by `name` + `in` (location: query, path, header, cookie). A parameter renamed or moved to a different location counts as a removal plus an addition.

#### Request body

| Field | Change | Classification |
|-------|--------|----------------|
| `openapi.request-body` | Added | POTENTIAL_BREAKING |
| `openapi.request-body` | Removed | POTENTIAL_BREAKING |

#### Responses

| Field | Change | Classification |
|-------|--------|----------------|
| `openapi.responses` | Added | NON_BREAKING |
| `openapi.responses` | Removed | **BREAKING** |

Neither table has a Modified row. A request body or a status code present on
both sides is deep-diffed field by field. A request body schema sits in request
position and a response schema in response position, and the
[schema position rules](#schema-position) classify each inner difference. A
documentation edit, such as a response `description` or an `example`, is
`NON_BREAKING`. Any other change around the schema, such as a media type or a
header, is `POTENTIAL_BREAKING`, except that removing a response's whole
`content`, one of its media types or its schema is `BREAKING`.

Change paths pinpoint the exact location, for example:

```text
openapi.paths[/users].methods[GET].parameters[filter:query]
openapi.paths[/users].methods[POST].request-body.content.application/json.schema.required[email]
openapi.paths[/users].methods[GET].responses[200].content.application/json.schema.properties.email
```

### AsyncAPI

`pacto diff` compares referenced AsyncAPI documents at the channel and operation level. Both AsyncAPI 2.x and 3.x are supported, in YAML or JSON.

#### Channels

| Field | Change | Classification |
|-------|--------|----------------|
| `asyncapi.channels` | Added | NON_BREAKING |
| `asyncapi.channels` | Removed | **BREAKING** |
| `asyncapi.channels.publish`, `subscribe` (a 2.x flip removes one) | Removed | **BREAKING** |

A channel present on both sides is compared field by field, so each payload difference surfaces as its own change. Old and new publishers and subscribers run side by side, so a message's `payload` and `headers` schemas sit in [record position](#schema-position): a new optional property is `NON_BREAKING` and every other schema difference is `BREAKING`. Documentation, `tags` included, and a new 2.x `publish` or `subscribe` operation are `NON_BREAKING`. Any other difference, such as a binding or a message `name`, is `POTENTIAL_BREAKING`. For that reason the table has no `asyncapi.channels` Modified row.

#### Operations

| Field | Change | Classification |
|-------|--------|----------------|
| `asyncapi.operations` | Added | NON_BREAKING |
| `asyncapi.operations` | Removed | **BREAKING** |
| `asyncapi.operations.action`, `channel.$ref` | Modified | **BREAKING** |

An operation present on both sides is deep-diffed exactly like a channel, so flipping `action` from `send` to `receive` surfaces as `asyncapi.operations[sendOrder].action` (`BREAKING`).

Top-level `operations` are an AsyncAPI 3.x concept. A 2.x document has no `operations` map, so only its channels are compared.

The diff ignores `info`, `servers` and `defaultContentType`, which change on most releases and leave what a consumer can publish or subscribe to unchanged. Components are compared [where they are used](#references).

Change paths pinpoint the exact location, for example:

```text
asyncapi.channels[payment.completed]
asyncapi.channels[payment.refunded].publish.message.payload.required[charge_id]
asyncapi.operations[sendOrder].action
```

### gRPC

`pacto diff` compares referenced `.proto` files at the service, rpc, message, field and enum level.

| Field | Change | Classification |
|-------|--------|----------------|
| `grpc.services` | Added | NON_BREAKING |
| `grpc.services` | Removed | **BREAKING** |
| `grpc.rpcs` | Added | NON_BREAKING |
| `grpc.rpcs` | Removed | **BREAKING** |
| `grpc.rpcs` | Modified | **BREAKING** |
| `grpc.messages` | Added | NON_BREAKING |
| `grpc.messages` | Removed | **BREAKING** |
| `grpc.messages.fields` | Added | NON_BREAKING |
| `grpc.messages.fields` | Removed | **BREAKING** |
| `grpc.messages.fields` | Modified | **BREAKING** |
| `grpc.enums` | Added | NON_BREAKING |
| `grpc.enums` | Removed | **BREAKING** |
| `grpc.enums.values` | Added | POTENTIAL_BREAKING |
| `grpc.enums.values` | Removed / Modified | **BREAKING** |

proto3 has no `required`, so an added rpc, message or field is always wire-compatible with existing clients. An added enum value is `POTENTIAL_BREAKING`: the scan cannot tell whether the enum reaches a reader that switches over every value. A removed or renumbered value is `BREAKING`. Everything else here is `BREAKING`. Removing a service, rpc, message or field breaks every caller. A changed rpc signature (including a switch between unary and streaming), or a field whose type or number changed, breaks the wire format for clients built against the old descriptor. For that reason a modified field is `BREAKING`.

Change paths pinpoint the exact location, for example:

```text
grpc.services[FraudService]
grpc.rpcs[FraudService.EvaluateTransaction]
grpc.messages[EvaluateTransactionRequest].fields[metadata]
```

#### Limits of the proto comparison

The comparison scans proto3 source as text. It runs no protobuf compiler, which has these effects:

- **`import`s stay unresolved.** Pacto compares only the declarations in the referenced file. A message that moves into an imported file reads as a removal.
- **Nested messages, nested enums and `oneof` bodies are skipped.** Their fields are left out of the enclosing message, so a change inside one produces no change entry.
- **Identity is the declared name.** A renamed field or rpc reads as a removal plus an addition even when the field number is unchanged.
- **Type identity is textual.** The scanner compares names as written, without `package` or `import` resolution, so fully qualifying a type (`Inner` → `pkg.v1.Inner`) reads as a modified field even though the descriptor is unchanged.
- **Inline field options are ignored.** Adding or removing `[deprecated = true]` produces no change entry, while a retype behind one still does. A field whose option block contains braces (a nested text-format value such as `[(validate.rules).string = {min_len: 1}]`) is dropped from the revision that carries it, and only from that one. Adding such an option to an existing field therefore reads as a removal and is classified **BREAKING**.
- **Comments and string literals are inert.** A `//`, a `}` or a `/*` inside a string literal, such as a URL in an `option` line, is read as part of the string.

### JSON Schema (configuration & policy schemas)

Schema files referenced by `configurations[].schema`, `policies[].schema` or the auto-detected `policy/schema.json` are compared recursively. Pacto detects and classifies every structural difference, including properties, types, constraints, defaults and enums.

| Field | Change | Classification |
|-------|--------|----------------|
| `schema.properties.*` | Added | POTENTIAL_BREAKING |
| `schema.properties.*` | Removed | POTENTIAL_BREAKING |
| `schema.properties.*` | Modified | POTENTIAL_BREAKING |
| `schema.required` | Added / Removed | **BREAKING** |
| `schema.description`, `title`, `examples` and other documentation | Added / Removed / Modified | NON_BREAKING |
| `schema.*` (any other path) | Added / Removed / Modified | POTENTIAL_BREAKING |

A configuration or policy schema carries no position. A configuration schema
constrains a value the platform supplies, so both `required` transitions take
the conservative answer and stay `BREAKING`.

### Schema position

An interface schema is judged by the position it sits in, because the same
edit helps one side of an exchange and hurts the other.

| Position | Where | Who reads it | Widening | Narrowing |
|----------|-------|--------------|----------|-----------|
| request | OpenAPI request bodies and parameters, MCP `inputSchema` | the new provider, from an old caller | NON_BREAKING | **BREAKING** |
| response | OpenAPI responses, MCP `outputSchema` | an old consumer, which may switch over every `enum` value | **BREAKING** | NON_BREAKING |
| record | AsyncAPI message `payload` and `headers` schemas | old and new code at once, in both directions | **BREAKING** | **BREAKING** |

| Edit | Effect |
|------|--------|
| `enum` value added, `oneOf` or `anyOf` variant added or `type` member added | widens |
| `type` changed from `integer` to `number`, or `nullable: true` set | widens |
| `maxLength`, `maximum`, `maxItems` or `maxProperties` raised, or a `min*` bound lowered | widens |
| a bound, `pattern`, `format`, `const`, `enum`, `allOf` or `items` removed | widens |
| `additionalProperties: false` relaxed to a schema or removed | widens |
| `required` entry or the whole `required` list removed, or `allOf` member removed | widens |
| the mirror of each row above | narrows |
| `enum` or `required` entries reordered | no change |
| `pattern`, `format`, `const` or `multipleOf` rewritten, or `type` changed to an unrelated type | breaks in every position |
| anything inside `not` or `if`, a `default`, `readOnly` or `discriminator` changed, any other keyword | breaks in every position |
| a `$ref` Pacto cannot resolve | POTENTIAL_BREAKING in every position |
| an `x-` extension keyword added, removed or changed | POTENTIAL_BREAKING in every position |
| `description`, `title`, `summary`, `example`, `examples`, `$comment`, `externalDocs`, `deprecated` or `tags` | NON_BREAKING in every position |

Properties have their own rules:

- Adding an optional property is `NON_BREAKING` in every position, because a reader tolerates a field it does not know.
- Removing an optional property is `BREAKING` from a response or a record whether or not `required` listed it. Most payload schemas list nothing, and the field is data a reader may use.
- Removing one from a request is `POTENTIAL_BREAKING`: the provider drops the caller's field unread.
- An object with `additionalProperties: false` accepts no undeclared field, so adding a property widens it and removing one narrows it.
- Inside a response's `headers` map every grade stops at `POTENTIAL_BREAKING`, because removing the whole header is `POTENTIAL_BREAKING`.

#### References and components { #references }

Each `$ref` is resolved first, so a component is judged where it is used:

- A component used in more than one position, such as a schema in a request body and in a response, is judged in each one. Pacto reports one change with the worst grade, at the usage path where that grade applies. The reason names the component and its usages.
- Pacto compares what a ref resolves to. Renaming a component with identical content is no change, and a ref pointed at a different schema is graded by the structural difference.
- Local refs (`#/components/...`, `#/definitions/...`, `#/$defs/...`) and relative file refs inside the bundle resolve, and a ref inside another file resolves against that file. Request bodies, responses, parameters and headers resolve the same way as schemas.
- A remote (`http` or `https`) ref, or one whose target is missing, is `POTENTIAL_BREAKING`, and the reason says Pacto could not resolve it. The same unresolved ref in both revisions reports no change, because Pacto sees nothing change. A ref whose text stays the same while its target goes away, such as a renamed component or a file dropped from the bundle, is `POTENTIAL_BREAKING` at the usage path.
- A ref to another ref resolves through the chain. A chain that loops never resolves.
- A path item written as a `$ref`, local or to a file, is followed to the operations it holds.
- A recursive schema is compared once per position, so cycles terminate.
- A component that no path, channel or operation reaches through a `$ref` is reported as one `NON_BREAKING` change, because no consumer reads it. Security schemes are named without a `$ref`, so that report leaves them out.
- In AsyncAPI 3 a ref from an operation to its channel or message is compared as text, because the channel is compared on its own.

### Readiness { #diff-readiness }

| Field | Change | Classification |
|-------|--------|----------------|
| `readiness` | Added / Removed | NON_BREAKING |
| `readiness.expires` | Added / Modified / Removed | NON_BREAKING |
| `readiness.minScore` | Added / Modified / Removed | NON_BREAKING |
| `readiness.partialCredit` | Added / Modified / Removed | NON_BREAKING |
| `readiness.claims[]` | Added / Modified / Removed | NON_BREAKING |

All readiness changes are `NON_BREAKING`, because readiness tracks operational
maturity and leaves runtime compatibility unchanged. Adding or removing the whole
`readiness` block surfaces as a single `readiness` change; otherwise the gate
fields (`expires`, `minScore`, `partialCredit`) are compared individually. Claims
are keyed by `id`, and a claim whose `status`, `weight`, `evidence` or any other
field changed is reported as a modification of that claim (for example
`readiness.claims[dashboard]`). The diff skips the `readiness.history` revision
log, an append-only changelog that changes on every release.

### Inferred record { #diff-inferred-record }

| Field | Change | Classification |
|-------|--------|----------------|
| `inferred.<field>` | Added / Modified / Removed | NON_BREAKING |

- A field of the bundle's [inferred record](#inferred-record) is something
  Pacto read from the folder, outside the declared contract, so a change to it
  never asks for more than a patch.
- `pacto diff` leaves out changes to the record's `inputs`.

### Fields the diff skips

| Section | Behavior |
|---------|--------|
| `metadata` | Skipped. Free-form `metadata` keys appear in documentation and the dashboard. |
| `capabilities[].binding` | Skipped. Capabilities are keyed by `type` (and `ref`), so `pacto diff` reports no change for a new `binding.interface` or `binding.path` on an otherwise unchanged capability. |
| `readiness.history[]` | Skipped. An append-only changelog that changes on every release; see [Readiness](#diff-readiness). |

To flag changes to these fields in CI, gate on them separately, for example with
a policy or a custom check.

### SBOM

SBOM changes are reported separately from contract changes. They are **informational** and leave the overall diff classification unchanged.

| Change | Description |
|--------|-------------|
| Package added | A new package appears in the SBOM |
| Package removed | A package left the SBOM |
| Package version modified | A package's version changed |
| Package license modified | A package's license changed |
| Package supplier modified | A package's supplier changed |

## Inferred record

`pacto.inferred.yaml` holds what Pacto completes for a service from its folder,
apart from what `pacto.yaml` declares. Pacto writes it into the bundle of a
`pactoVersion: "2.5"` contract when it packs, pushes or publishes, and never
into `pacto.yaml`. Only a `--cluster` draft gets a copy in its folder. Each value names the file and line it
was read from, how sure Pacto is and the YAML that would declare it.

A declared value always wins: Pacto never records a field that `pacto.yaml`
already declares, and it never changes `pacto.yaml`. The other sections are in
[Contract sections](#sections) and
[Dependencies and state](#dependencies-and-state).

### Format

```yaml
format: pacto.inferred/v1
inputs:
  commit: 4e1a9c0d...          # left out when the folder is not a git checkout
  pacto: 4.6.0                 # the Pacto that completed it
  discovery: "5"               # raised when what Pacto reads from a folder changes
  sources:                     # every file a field cites, sorted by path
    - {path: deploy/app.yaml, digest: "sha256:..."}
    - {path: openapi/v1.yaml, digest: "sha256:..."}
    - {path: "repository:.github/CODEOWNERS", digest: "sha256:..."}
  chartDependencies:           # each chart dependency Chart.lock pins
    - {chart: chart, name: redis, version: 19.0.1, repository: "https://charts.example", digest: "sha256:..."}
fields:                        # sorted by field, then source
  - field: capabilities[health]
    value: GET /healthz (readinessProbe)
    source: deploy/app.yaml:31
    confidence: likely
    declare: |
      capabilities:
        - type: health
  - field: configuration.DB_PASSWORD
    value: string, writeOnly
    source: deploy/app.yaml:24
    confidence: likely
    declare: '"DB_PASSWORD": {"type":"string","writeOnly":true,"description":"..."}'
  - field: ports[8080]
    value: 8080/tcp
    source: Dockerfile:12
    confidence: likely
    outranks: [deploy/app.yaml:18]
  - field: service.owner
    value: payments
    source: catalog-info.yaml:7
    confidence: likely
    declare: |
      service:
        owner:
          team: payments
    class: ownerFile
    outranks: ["repository:.github/CODEOWNERS:4"]
findings:                      # what Pacto recognized and could not read
  - code: DISCOVERY_CHART_DEPENDENCY_UNLOCKED
    source: chart/Chart.yaml:9
    message: chart dependency 'redis' has no Chart.lock digest, not read
```

- `value` is a short summary for people. A configuration key carries its type
  only, never its value, and a dependency carries the host name only, never
  the URL.
- `source` is `path:line`, or the path alone when the whole file counts, such
  as an OpenAPI document. A file at the repository root outside the folder,
  only CODEOWNERS, is `repository:<path>:<line>`, relative to the repository
  root. It is not in the bundle, so `inputs.sources` cites it with its digest
  and a change to it changes the record. A version derived by
  `pacto ci --publish` cites `registry:<repo>@sha256:<digest>`, the verified
  baseline it was raised from, or `registry:<repo>` when the repository held
  no version. An image passed on the command line cites `flag:--image`.
- `class: ownerFile` marks a `service.owner` read from CODEOWNERS or
  `catalog-info.yaml`, the only value and the only field it goes on.
  `pacto init` shows it as "attested". The marker alone raises no trust: the
  owner stays inferred unless a CI identity the publisher rule accepts signed
  the bundle at the commit `inputs.commit` names, which makes it
  [attested](../integrations/kubernetes/access-and-security.md#attested-owners). Neither ever clears a gate.
- `outranks` lists, sorted, the other sources that gave the same field. The
  ranks are in
  [What Pacto reads from your folder](#what-pacto-reads-from-your-folder).
- `findings` lists each file Pacto recognized and could not read, with a code,
  a `path:line` and a fixed message that never quotes a value.
  `DISCOVERY_TRUNCATED` comes first, then the rest by code and source. At most
  100 are kept; `findingsDropped` counts the rest.
- `inputs.chartDependencies` lists each chart dependency `Chart.lock` pins,
  with the repository URL stripped of credentials. Pacto never downloads one.
- `inputs.acceptances` lists each signed acceptance `pacto ci --publish`
  carried from the previous version: the record as `<repository>@sha256:<hex>`,
  its signer and the fields it pinned into the published `pacto.yaml` (or the
  break it accepts). The next run reads them again and drops one that no longer
  verifies.
- `inputs.declaration` cites the [registry declaration](../integrations/kubernetes/delivery-setup.md#fields-declared-in-the-registry)
  `pacto ci --publish` carried fields from: `record`, the declaration bundle as
  `<repository>@sha256:<64 hex>`; `signer`, as `<subject> (<issuer>)`; and
  `fields`, the keys it pinned into the published `pacto.yaml`, comma-separated
  and sorted, each `service.owner`, `dependencies[<name>]` or
  `dependencies[<name>].compatibility`. Each later carry cites the same
  declaration, and a key it lists that `pacto.yaml` does not declare fails
  validation (`CARRIED_FIELD_NOT_DECLARED`):

  ```yaml
  inputs:
    declaration:
      record: ghcr.io/acme/invoices@sha256:5a54bebec06a5e0c1f8d2b3a4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f
      signer: ines@acme.com (https://accounts.google.com)
      fields: dependencies[ledger],service.owner
  ```

- `confidence` is `likely` (read from a file in the repository) or `possible`.
- `declare` is the YAML to add to `pacto.yaml`. For a configuration key it is
  the property to add to the configuration's JSON Schema.
- A record completed from a folder has no timestamp: the same folder at the
  same commit gives the same bytes. Only a `--cluster` draft's record carries
  read times ([Cluster facts](#cluster-facts)).

| Field | Read from | Recorded unless `pacto.yaml` |
|---|---|---|
| `workload` | The Kubernetes workload kind | declares `workload` |
| `service.owner` | `catalog-info.yaml`, CODEOWNERS or the workload's team label | declares `service.owner` |
| `service.summary` | The Dockerfile's `org.opencontainers.image.description` label | declares `service.summary` |
| `service.domain` | `spec.system` in `catalog-info.yaml` | declares `service.domain` |
| `interfaces[api]`, `interfaces[events]`, `interfaces[grpc]` | An OpenAPI, AsyncAPI or gRPC file at any path | declares an interface of that name or whose `ref` is that file |
| `ports[<n>]` | `EXPOSE`, a `containerPort`, Helm values or Compose `ports` | declares an interface on that `port`; a port reaches `interfaces[].port` only when a person declares it |
| `image` | Helm values, Kustomize `images`, Compose or a manifest | is never compared |
| `environments[<env>].file` | `environments/<env>.yaml`, a Helm values file or a Kustomize overlay, confirmed by an Argo CD or Flux object | declares an environment of that name |
| `capabilities[health]` | A readiness, liveness or startup probe, else the Dockerfile `HEALTHCHECK` | declares a `health` capability |
| `configuration.<KEY>` | Each environment key, ConfigMaps included | declares the key in a configuration's `values` or schema `properties`, or declares a configuration whose keys Pacto cannot list (a `ref`, or a schema it cannot read or that uses `allOf`, `anyOf`, `oneOf`, `$ref` or `patternProperties`) |
| `dependencies[<name>]` | A service name inside the cluster in an environment value, or `spec.dependsOn` in `catalog-info.yaml` | declares a dependency of that name or `ref` |
| `service.version` | The verified baseline and the change since it, when `pacto ci --publish` or `pacto publish` derives it, such as `1.4.3 (1.4.2 + patch, NON_BREAKING)` or `1.0.0 (no versions in <repo>)`. The bundle's `pacto.yaml` carries the same version | declares `service.version` |
| `publish.build` | The build tool the folder shows, or `image supplied, not built by Pacto: <ref>` for `--image` or a workload image pinned by digest | declares `publish` |
| `publish.deploy` | The folder's Kustomization, Helm chart or manifests, and the image pinned by digest | declares `publish` |

#### External dependencies { #inferred-record-external-dependencies }

A vendor API, managed cloud service or legacy host the folder names is a
`dependencies[<name>]` field with an `external` member, one per identity, or
per identity and resource name for a managed resource whose account, region or
id the folder does not show. The field's `value` is the identity, its `source` the
first place that names it and its `confidence` the strongest source's.
`inputs.catalog` lists the digest of each catalog that classified, default
first:

```yaml
inputs:
  catalog:
    - default sha256:385565ae...
fields:
  - field: dependencies[stripe]
    value: stripe
    source: chart/values.yaml:9
    confidence: likely
    external:
      identity: stripe
      catalog: default              # the catalog that classified it: default or organization
      sources:                      # sorted; every file is also in inputs.sources
        - {kind: helmValues, path: chart/values.yaml, line: 9, key: STRIPE_API_BASE, host: api.stripe.com}
        - {kind: sdk, path: requirements.txt, line: 1}
      client: {sdk: stripe, major: 11}   # major left out when no lockfile or exact range gives it
  - field: dependencies[newsletter-signups]
    value: aws/sqs
    source: infra/main.tf:1
    confidence: possible
    external:
      identity: aws/sqs
      catalog: default
      sources:
        - {kind: terraform, path: infra/main.tf, line: 1, key: aws_sqs_queue.signups}
      resource: {type: aws_sqs_queue, name: newsletter-signups, missing: [account, region]}
```

- `kind` is `env`, `configMap`, `secretKeyRef`, `secretRef`, `helmValues`,
  `compose`, `kustomize`, `sdk`, `terraform` or `crossplane`.
- `host` is a host and an optional port, `key` a configuration key name and
  `path` a relative path inside the folder. Pacto refuses a record that holds a
  user name, a password, a query or a path outside the folder in any of them.
- `missing` names only `account`, `region` and `id`; the
  [external catalog reference](../operational-graph-reference.md#managed-resource-identities)
  says when a managed resource gets its full identity.
- How `pacto init` finds them is in
  [External dependencies](#pactify-external-dependencies).

#### Migrations

When [`pacto ci`](../ci.md#older-contracts) raises an older `pactoVersion` in
memory, the bundle's record says so. A record can hold `migrations` and an
empty `fields`:

```yaml
format: pacto.inferred/v1
inputs:
  commit: 4e1a9c0d...
  pacto: 4.6.0
  discovery: "1"
  sources: []
fields: []
migrations:
  - from: "2.4"                # the version pacto.yaml declares in your folder
    to: "2.5"                  # the version the bundled copy declares
    source: pacto.yaml
    by: pacto ci 4.6.0
```

- Entries are sorted by `source`, then `from`. Each needs all four keys, a
  `from` and `to` this Pacto knows with `from` older than `to`, and a `source`
  no other entry names.
- Every entry must match the bundle it sits in: `source` is a file in the
  bundle and the `pactoVersion` it declares equals `to`. A stale or edited
  entry makes the record `INFERRED_RECORD_INVALID`, and the fleet then shows
  no migration.
- `source` is not listed in `inputs.sources`: its bytes are the raised ones.

#### Cluster facts

A [`--cluster` draft](#the-inferred-record-of-a-draft)
writes its record into the draft folder, completed from the folder and then
from what the cluster showed. A cluster entry is added only for a field the
folder did not give.

```yaml
inputs:
  cluster:
    asOf: 2026-11-14T10:02:00Z     # when the cluster was read
    object: shop/Deployment/invoices
    callWindow: 24h
    maxItems: 10000
fields:
  - field: dependencies[ledger].compatibility
    value: compatibility unknown
    proposed: ^2.3.0
    source: cluster:fleet reported versions 2.3.1
    confidence: likely
    asOf: 2026-11-14T09:58:12Z
    completeness: partial
    declare: 'compatibility: "^2.3.0"'
coverage:                          # always in this source order
  - {source: workloads, state: complete}
  - {source: endpointslices, state: complete}
  - {source: runtime-calls, state: partial, reason: 2 of 3 nodes observed}
hidden: {services: 1, callers: 2}
```

| Field | Read from | Source | Recorded unless `pacto.yaml` |
|---|---|---|---|
| A field of the table above | The draft's `manifests.yaml` | `cluster:manifest <object> <file>:<n>` (or `<file>` alone when the line was not found), or `cluster:label <object> <label key>` for the team label | declares it, as for a folder |
| `image.digest[<container>]` | The running pods' image digests, sorted and joined | `cluster:runtime pods of <object>` | is never compared: a digest is never declared |
| `dependencies[<name>]` | A Service the pods were seen calling | `cluster:runtime calls from <object>` | declares a dependency of that name or `ref` |
| `dependencies[<name>].compatibility` | The versions the Pactos describing the called Service report | `cluster:fleet reported versions <v>[, <v>...]` | declares that dependency with a range |

- `<object>` is always `inputs.cluster.object`, the drafted workload, as
  `<namespace>/<Kind>/<name>`. A source never names another object, a value,
  an argument or a URL, and Pacto refuses a record whose source does.
- `asOf` is required on every cluster entry, in UTC to the second. Entries
  from `manifests.yaml` and image digests carry the read time. `runtime` and
  `fleet` entries carry the oldest node observation they rest on.
- `completeness` is `complete` or `partial`, on `runtime` and `fleet` entries
  only. It is `partial` when a node the workload ran on was not observed, when
  a source they rest on was cut short or failed, or when a called Service is
  hidden. An image digest is `partial` when the pods, ReplicaSets or Jobs list
  was cut short.
- `proposed` is a range, on a `dependencies[<name>].compatibility` entry with a
  `cluster:fleet` source only.
  The dependency keeps `compatibility: unknown` until a person declares one.
- `coverage` lists the sources `workloads`, `pods`, `replicasets`, `jobs`,
  `services`, `endpointslices`, `pactos` and `runtime-calls`, each `complete`,
  `partial` or `failed`. A source that is not `complete` has a fixed reason
  that names no namespace and no object: `stopped at the item bound (<n>)`,
  `forbidden`, `not found`, `timed out`, `the continue token expired`,
  `listing failed (<HTTP status>)`, `listing failed (no response)` when the
  API server never answered, `listing failed (malformed observation)`,
  `<k> of <m> nodes observed`, `no node runtime observations`,
  `<x> called services you may not read`, `the pods were not all read` or
  `no running pods observed` when no pod of the workload ran on a node.
- `hidden` counts the Services the workload called and the callers of its own
  Services that a read on behalf of a viewer drops. It never names them.
- Bundle verification accepts these keys only beside a
  [`declaration`](#declaration): a bundle whose record holds a cluster source,
  `inputs.cluster`, `coverage` or `hidden` without one is
  `INFERRED_RECORD_INVALID`.

#### Declaration

[`pacto block publish service --start workload:<name>`](../integrations/kubernetes/delivery-setup.md#declare-a-running-service) adds a
`declaration` block after `fields`, and so does
[`pacto block publish service --start external:<identity>`](../operational-graph-reference.md#claim-an-external-system). It says who
declared the service, which workload or external system it came from and which
proposed ranges the signer accepted.

```yaml
declaration:
  state: declared
  asker: {subject: ana@acme.com, issuer: https://accounts.google.com, class: human}
  inferredFrom: k8s:billing/Deployment/invoices
  cluster: 3f1c0b6e-...
  baseline:
    version: 1.4.0
    bundle: ghcr.io/acme/invoices@sha256:...
    deploy: ghcr.io/acme/invoices-deploy@sha256:...
  accepted:
    - {field: dependencies[ledger].compatibility, range: ^2.3.0}
  draft: {tag: draft-3, digest: sha256:..., asker: {subject: "", issuer: none, class: agent}, onBehalfOf: ana}
  repository:
    url: https://github.com/acme/invoices
    rung: signed-provenance
    signer: https://github.com/acme/invoices/.github/workflows/ci.yml@refs/heads/main
    folder: deploy
    folderRung: gitops
```

| Key | Meaning |
|---|---|
| `state` | `declared`, signed through a person's Sigstore login, or `draft`, written by anyone else |
| `asker` | The identity that signed: `subject`, `issuer` and `class` (`human`, `agent` or `ci`). A declared record needs `human`, a draft never has it. An unsigned draft has exactly `{subject: "", issuer: none, class: agent}`, a draft signed with a key `{subject: "", issuer: key, class: agent}`, and a draft whose token names no readable identity has issuer `unknown` |
| `onBehalfOf` | On a draft only: the person an agent asserts it acts for, never verified |
| `inferredFrom` | What it came from: `k8s:<namespace>/<Kind>/<name>` for an inferred service, `external:<identity>` (such as `external:stripe`) for the external system a [claim](../operational-graph-reference.md#claim-an-external-system) names, which must match `service.external` (`DECLARATION_EXTERNAL_MISMATCH`) or `offering:<producer>/<service>@sha256:<hex>` for the [inferred offering](#accept-an-inferred-offering) a person accepted, the producer's record by digest, which must name the offering `service.offering` names (`DECLARATION_OFFERING_MISMATCH`) |
| `cluster` | The uid of the cluster's `kube-system` namespace, left out when it could not be read |
| `baseline` | The published version it starts from, its bundle and its deploy artifact, each pinned by digest |
| `accepted` | On a declared record only: each proposed range the signer accepted, which `pacto.yaml` declares |
| `requested` | On a draft only: each proposed range the agent asks a person to accept |
| `draft` | On a declared record that accepted a draft: the draft's tag, digest, signer and `onBehalfOf` |
| `repository` | The service's source repository and how Pacto found it ([Open a pull request](../integrations/kubernetes/delivery-setup.md#open-a-pull-request)); left out when no source names one |
| `repository.url` | `https://<host>/<path>`, with no credentials, query, fragment or `.git`, at most 512 bytes |
| `repository.rung` | `signed-provenance`, `gitops`, `image-label`, `repository-map` or `given` (`--repository`) |
| `repository.signer` | Exactly when `rung` is `signed-provenance`: the CI certificate subject that named the repository, at most 512 bytes |
| `repository.folder` | A slash path inside the repository, `.` for the root, with no `..` and no leading `/`, at most 256 bytes |
| `repository.folderRung` | `gitops`, `repository-map`, `given` (`--folder`) or `default` (the root, when no source names a folder) |

- Validation checks the block against `pacto.yaml`: each accepted or
  requested range is the declared `compatibility`
  (`DECLARATION_ACCEPTED_MISMATCH`), and each other proposed range stays
  `unknown` (`DECLARATION_RANGE_NOT_ACCEPTED`). A draft's `pacto.yaml`
  declares the ranges it requests; accepting it sets them back to `unknown`
  unless the person accepts them again.
- A reader shows the cluster facts of a declared record only when the bundle
  carries a signature it verified naming exactly `asker` and its installation
  signer policy allows that person. Otherwise the cluster facts, `coverage`
  and `hidden` are dropped with `DECLARATION_SIGNER_UNVERIFIED` or
  `DECLARATION_SIGNER_NOT_ALLOWED`, and the answer is `partial`.
- A draft is never a version: the fleet leaves it out with
  `DECLARATION_DRAFT_IGNORED`.
- `repository` is inferred: it names no Application, namespace or object,
  never changes a publisher verdict, a pin or a gate, and a viewer who may not
  read the workload's namespace does not see it.

#### Surface

The inferred contract of an [external system](../operational-graph-reference.md#inferred-contracts) holds
a `surface` block: the hosts, ports and client majors the
fleet sees of it. [The bundle](../operational-graph-reference.md#the-bundle) shows an
example.

| Key | Meaning |
|---|---|
| `identity` | The external identity; it equals the contract's `service.external` (`INFERRED_RECORD_INVALID` otherwise) |
| `class` | The external class, required |
| `asOf`, `completeness` | When the surface was computed and whether the fleet snapshot was complete |
| `catalog` | The catalog entry that classified it: `origin`, `digest` and `entry`, all required when present |
| `hosts`, `ports`, `clients` | Each value once, with the `sources` that saw it, the catalog digest and `firstSeen` and `lastSeen`, both set or both left out |

- A client is `<name>/<major>`, such as `stripe-go/76` or
  `npm:@stripe/stripe-js/4`: up to 500 letters, digits and `@._~:/-`, then a
  major of up to 9 digits.
- A source is 1 to 253 characters with no whitespace or control character.
- A value listed twice is `INFERRED_RECORD_INVALID`.

### When Pacto writes it

- `pacto init` and the MCP tool `pacto_block_plan` (start `scratch` with a `dir`) on a
  folder that holds a `pactoVersion: "2.5"` `pacto.yaml` say how many values
  it declares and how many Pacto completed. They write no file: the record is
  generated, so a committed copy would go stale on the next commit.
- An older `pactoVersion` is never completed, so its bundle keeps the same
  bytes. `init` says to set `pactoVersion: "2.5"`. `pacto ci` completes a
  contract it raised in memory and adds a `migrations` entry.
- A `--cluster` draft completes its contract and writes `pacto.inferred.yaml`
  into the draft folder, because its cluster facts cannot be read from the
  folder again. It keeps a record already there.
- `pacto validate`, `pacto diff`, `pacto explain`, `pacto impact` and
  `pacto fleet --local` compute the record in memory for a local folder.
- `pacto pack`, `pacto push` and `pacto publish` put a fresh record into the
  bundle and replace any copy in the folder. With nothing inferred, the bundle
  holds no record.
- [Validation](#layer-1-structural-json-schema) refuses a record beside an older
  `pactoVersion` (`NEEDS_PACTO_2_5`), and one that is malformed or cites a file
  the bundle lacks or holds with another digest (`INFERRED_RECORD_INVALID`).

### Publishing again

When a published tag differs from the new bundle only in its inferred record,
and both records cite the same files with the same digests, `pacto publish`
reports the bundle as adopted (`only the inferred record differs ... not
republished`). Pacto first checks that the tag is signed by the identity in
`publish.sign`, or the CI token's identity when it declares none. An unsigned tag, or one signed by someone else, is a conflict
that needs the next version.

The cited files are part of the bundle, so editing one changes the bundle and
needs a new version. When the declared files match but the record cites a
different set of files, for example after a newer Pacto reads more of the
folder, the plan asks for a patch version. A record whose digests do not match
its own bundle never counts as a record-only change. A contract with
`publish.artifacts` takes a patch on every new commit, because each artifact is
built from that commit.

### Reading it

- `pacto explain` lists each inferred field with its source under
  **Inferred (not part of the contract)**, then the YAML to copy into
  `pacto.yaml` to declare them.
- [`pacto diff`](#diff-inferred-record) classifies every change in the record
  as `NON_BREAKING`, so it never asks for more than a patch.
- The operational graph reads a dependency in the record as an `inferred`
  relationship with `compatibility: unknown`. Impact counts its consumer with
  confidence `inferred`, so a breaking change reads `unverified` and never
  `clear`. Dependents and the dashboard's expected dependencies list declared
  ones only.
- The dashboard shows inferred values in a collapsed **Inferred by Pacto**
  block on the service page, or in its **Where the values come from** fold
  when the revision carries a declaration, and in the **Inferred** block of a
  revision. A
  mark beside each value gives its source and confidence.
- A record Pacto cannot read or verify shows as "Pacto could not read the
  inferred record", never as an empty list, and the fleet answer is `partial`.

## What pacto init reads { #pactify }

`pacto init` reads the files a service folder already holds, or the workloads a
cluster runs, and writes a contract from them. This page lists what it reads
and where it records each value; [Write a contract and check a change](../developers.md)
walks through using it.

Init keeps a `pacto.yaml` that is already there. On a folder whose
`pacto.yaml` declares `pactoVersion: "2.5"` or later, it completes the contract
and never changes it: what the folder adds goes into the
[inferred record](#inferred-record), published with the
bundle, each value with its source.

### What becomes the contract

| Input | Contract fields |
|---|---|
| `Dockerfile` (or `Dockerfile.*`, `*.Dockerfile`) | `publish.build` in the inferred record: [`pacto ci --publish`](../integrations/kubernetes/delivery-setup.md#publish-from-ci) builds the image with it |
| Kubernetes YAML with a Deployment, StatefulSet, DaemonSet, Job or CronJob | `service.name` and `workload` from the workload; `publish.deploy` in the inferred record, and a `found` line naming the image tag as the version a first publish can declare |
| The `team` label on the workload | `service.owner.team` |
| The workload's environment, with the ConfigMaps in the folder that it reads | a configuration schema at `configuration/schema.json` with each key and its type, no values; sensitive keys are `writeOnly` |
| An environment value that names another in-cluster service | `dependencies`, each with `compatibility: unknown` and, from that service's contract in `--fleet`, a proposed range in a comment |
| A readiness, liveness or startup probe | a `health` capability |
| An OpenAPI document at any path in the folder | one `openapi` interface; AsyncAPI and gRPC files go to the inferred record |
| `kustomization.yaml` | `publish.deploy` in the inferred record: the deploy artifact keeps the folder layout |

These fill in the contract. For a new contract, init lists what the folder
shows beyond the `pacto.yaml` it writes; `pacto pack` publishes that record only
once `pacto.yaml` declares `pactoVersion: "2.5"` or later, and init says so under
**Next** when it writes an older version. Init also reads Helm charts, Kustomize, Compose,
CODEOWNERS, `catalog-info.yaml` and environment files into the inferred record
([the full list](#what-pacto-reads-from-your-folder)). State stays
for you to write. Every dependency range is a proposal: init writes
`compatibility: unknown` with the proposal in a comment, and the dependency is
named under `unknown`.

Init skips the files and folders that the service's
[`.pactoignore`](#pactoignore) lists. When it looks for manifests, it also
skips every folder that holds a `Chart.yaml`, and documents in the `backstage.io` and `skaffold` API groups,
such as `catalog-info.yaml` and `skaffold.yaml`.

Init also adds a Pacto section to `AGENTS.md` once: operate through Pacto; use
the cluster directly only under emergency access.

For an image `registry.example/acme/my-service:1.0.0` and the files
`k8s/deployment.yaml` and `k8s/service.yaml`, `pacto init --owner payments`
writes:

```yaml
pactoVersion: "2.6"        # 2.5 and later hold compatibility: unknown
service:
  name: my-service         # no version: pacto ci --publish derives it
  owner:
    team: payments
workload: service           # from the Kubernetes workload kind
capabilities:               # from a readiness, liveness or startup probe
  - type: health
dependencies:               # one per service a URL in the environment names
  - name: billing
    ref: oci://registry.example/acme/contracts/billing   # where its contract would be published
    required: true                              # yours cannot run without it
    compatibility: unknown   # no range proposed: no contract or running version of billing was read
configurations:             # the environment, ConfigMaps included: keys and types, no values
  - name: env
    schema: configuration/schema.json
    required: true
```

This contract, like the blank template, has no `publish` section and no
`service.version`:
[`pacto ci --publish`](../integrations/kubernetes/delivery-setup.md#publish-from-ci) derives both, building the image
with the tool the folder shows and assembling the deploy artifact from your
Kubernetes files. The image tag, `1.0.0` here, is named under **Found** as the
version to declare for a first publish.

### The plan as JSON

```bash
pacto init --plan --output-format json services/* > plan.json
jq -r '.results[] | .service as $s | .unknown[] | "\($s): \(.)"' plan.json
```

Each entry in `results` has a `mode`: `pactify` when init read the contract
from the folder, `blank` for a folder with no service in it, `complete` for a
`pacto.yaml` it completed and `template` for a golden path. Its `found`,
`dependencies`, `unknown` and `next` lists say what init read, which services
the workload calls, what it could not tell and what a person still has to do.

### Flags that shape the contract

- `--owner` names the team that owns the service: the name of its group in
  your company login, whose members Pacto asks about this service. Pass it
  once for a run when one team owns every folder.
- `--registry` names where `pacto ci --publish` publishes. Init reads the
  registry from the image name in your Deployment; pass it when it cannot, or
  when the image is a bare name such as `checkout`: a Docker Hub official image
  only Docker can push to.
- `--delivery` also writes `delivery/pacto.yaml`, the Pacto resource that tells
  the operator to check the service. It ships inside every version, so you
  never apply it. Init declares no
  [`environments`](#environments) and writes no Stage:
  Pacto creates each environment's Stage once delivery is on, and `--env` is
  deprecated and ignored.
- `--registry-secret registry-creds` makes the Pacto resource log in to a
  private registry; add `imagePullSecrets: [{name: registry-creds}]` under
  `spec.template.spec` in your Deployment too. A read-only token is enough; see
  [Private registries](../integrations/kubernetes/troubleshooting.md#delivery-and-private-registries).
- `--insecure-registry` is for a local registry that speaks plain HTTP.
- `--no-transparency-log` applies with `--from` only: it writes
  `transparencyLog: false` under the golden path's `publish.sign`.
- `--describe-only` changes only the next steps, which say how to validate the
  contract instead of how to publish it.
- `--plan` shows exactly what init would write and changes nothing.

### Configuration keys and sensitive values

Init reads the environment values to find types and dependencies and writes
only keys and types. A key is sensitive when its name holds password, passwd,
secret, token, key, credential, private or dsn in any case, when the workload reads it
from a Secret or when its value is a URL with a password. A sensitive key is a
`string` with `writeOnly: true` and a description. Schema summaries and schema
diffs show its default and any other schema value as `(sensitive)`. A value
you declare under `configurations[].values` or in an environment file is shown
as written, so keep secrets out of it. Init never reads the values of a Secret.

When a manifest or ConfigMap in the folder sets a sensitive key to a literal
value, init names the file and the key under next steps. The bundle publishes
that file to anyone who can pull it, so read the key from a Secret instead.
Init keeps a `configuration/schema.json` that is already there: remove any
default that holds a secret and publish a new version.

### Folders init cannot read whole

Prepare these folders before you run init.

**Helm charts.** Init reads charts statically and never renders them. It
skips each chart's templates, subcharts and CRDs as manifests, and reads its
`Chart.yaml`, values files and templates into the inferred record
([what init reads](#what-pacto-reads-from-your-folder)). A chart-only folder plans as `blank`. To have init write the workload
from the chart, render the chart into the folder, then init reads the result:

```bash
mkdir -p services/ledger/k8s
helm template --include-crds ledger services/ledger/chart \
  > services/ledger/k8s/rendered.yaml
```

Once init has written the contract, delete the rendered file:
[`pacto ci --publish`](../integrations/kubernetes/delivery-setup.md#publish-from-ci) publishes the chart itself as the
deploy artifact, and a folder with both a chart and manifests is a finding
that asks for a `publish` section.

**Compose files.** A Compose-only folder gets the blank template, and what
init reads from `compose.yaml` goes into the inferred record.

!!! warning "Check the build command before you publish"
    Init treats any other YAML file with an `apiVersion` and a `kind` as a
    Kubernetes manifest, such as a kind cluster configuration, and lists it in
    the manifests artifact's `build.command`. List such a file in the folder's
    `.pactoignore` before you run init. In a `pacto.yaml` that init already
    wrote, read the `cp` list and remove any file that is not a manifest your
    cluster applies.

### What Pacto reads from your folder

`pacto init`, `pacto explain` and `pacto pack` read these files at any depth of
the service folder. Each value goes into the
[inferred record](#inferred-record) with its `path:line`,
never into `pacto.yaml`.

| Format | Files | What it records | What it never reads | When it cannot read it |
|---|---|---|---|---|
| Dockerfile | `Dockerfile`, `Dockerfile.*`, `*.Dockerfile` | ports from `EXPOSE`, `service.summary` from the `org.opencontainers.image.description` label, a health check from a localhost URL in `HEALTHCHECK` | the `HEALTHCHECK` command and the URL query | `DISCOVERY_UNRESOLVED` for a port set through a variable or a range |
| OpenAPI, AsyncAPI and gRPC | any `.yaml`, `.yml`, `.json` or `.proto` file that parses as one | one interface per kind: `api`, `events` or `grpc` | GraphQL (`*.graphql`, `*.graphqls`, `*.gql`), which has no Pacto interface type, and package tool files such as `package-lock.json` | `DISCOVERY_AMBIGUOUS` when two files hold one kind, and no interface for that kind |
| Helm chart | `Chart.yaml`, `Chart.lock`, `values.yaml`, `values-<env>.yaml` and `templates/*.yaml`, up to two folders deep | image, ports and configuration keys, also under each dependency's alias or name; environments; each locked dependency under `inputs.chartDependencies`; a dependency per in-cluster values URL | a configuration value beyond the host it names; it never renders a template, downloads a dependency, opens a vendored `charts/*.tgz` or reads a subchart unpacked under `charts/` | `DISCOVERY_CHART_DEPENDENCY_UNLOCKED` for a dependency with no `Chart.lock` digest; `DISCOVERY_AMBIGUOUS` when several components set an image; `pacto init` refuses a library chart (`type: library`), which deploys nothing; `DISCOVERY_UNRESOLVED` once per template with an expression it does not resolve |
| Test and example folders | `tests/`, `test/`, `testdata/`, `fixtures/`, `__fixtures__/` and `examples/` | nothing: `pacto init` lists them as not read as the service | any file in them | |
| Kubernetes manifests | Deployment, StatefulSet, DaemonSet, Job and CronJob outside a chart's `templates/`, `charts/` and `crds/` folders | image, container ports and environment key names | an environment value beyond the host it names | `DISCOVERY_UNREADABLE` for YAML that does not parse |
| Kustomize | `kustomization.yaml` and its local `resources` | image from `images`, an environment per `overlays/<env>/` | remote resources and `helmCharts` | `DISCOVERY_UNSUPPORTED_FILE`, naming a remote resource without its credentials |
| Compose | `compose.yaml` or `docker-compose.yaml` at the folder root | image, container ports and environment keys of the service named like yours (the `service.name` in `pacto.yaml`, else the folder's name), else of the only one | `include`, `extends` from another file and `env_file`; an environment value only for the host it names | `DISCOVERY_AMBIGUOUS` when it lists several services and none is named like yours |
| Owner files | `catalog-info.yaml` in the folder; `.github/CODEOWNERS`, `CODEOWNERS` or `docs/CODEOWNERS` at the repository root, the last rule that matches `pacto.yaml` | `service.owner` with the marker `class: ownerFile`, shown as "attested" by `pacto init`; from `catalog-info.yaml` also `service.domain` (`spec.system`) and dependencies (`spec.dependsOn`) | `spec.lifecycle`. The owner is unverified until a signed commit is checked, so it never routes a decision or clears a gate | `DISCOVERY_UNRESOLVED` for a CODEOWNERS rule with email owners only |
| Environments | `environments/<env>.yaml`, Helm values files, overlays and Argo CD `Application` and Flux `Kustomization` and `HelmRelease` objects in the folder | `environments[<env>].file`; a GitOps object confirms it | an Argo CD `ApplicationSet`, and the paths of a Flux object whose source is an OCI artifact, a bucket or a Helm repository, such as the `delivery/` files `pacto init` writes | `DISCOVERY_UNRESOLVED` for an invalid environment name, or for a path outside the folder or one the folder does not hold (an Argo CD `Application` that deploys from another repository) |
| Other formats | `helmfile.yaml`, `helmfile.yml`, `Tiltfile`, `*.jsonnet`, `*.libsonnet`, `*.cue` | nothing | the whole file, a program or a template for another tool | `DISCOVERY_UNSUPPORTED_FILE` |

- When two files give one value, the more direct one wins and the record
  lists the others under `outranks`: for a port `EXPOSE`, then a manifest or
  template, then Compose; for the owner `catalog-info.yaml`, then CODEOWNERS,
  then the workload's team label.
- A file over 1 MiB is never read, and a link, a FIFO or a device is never
  opened.
- A finding names the file and line, never a value. It changes no validation
  result and no gate, and the record keeps at most 100.

| Finding | Meaning |
|---|---|
| `DISCOVERY_UNSUPPORTED_FILE` | Pacto recognizes the file, or a part of it, and does not read it |
| `DISCOVERY_AMBIGUOUS` | several files or services fit, so none is recorded |
| `DISCOVERY_CHART_DEPENDENCY_UNLOCKED` | a chart dependency has no `Chart.lock` digest, so it is not read |
| `DISCOVERY_UNREADABLE` | the file is over 1 MiB, is not valid YAML, is not a regular file or has a `:` in its name |
| `DISCOVERY_UNRESOLVED` | a template expression, an invalid environment name, a path outside the folder or missing from it, or a CODEOWNERS rule with email owners only |
| `DISCOVERY_TRUNCATED` | discovery stopped after 5000 files, so results are partial; always listed first |

### External dependencies { #pactify-external-dependencies }

`pacto init`, `pacto explain` and `pacto pack` record the systems a folder
names outside the cluster, and a `--cluster` draft lists them the same way:

- Each vendor API, managed cloud service or legacy host becomes a
  `dependencies[<name>]` field of the
  [inferred record](#inferred-record-external-dependencies),
  with every file and line that names it.
- Pacto never writes one into `pacto.yaml`, and an inferred external never
  clears a gate. To declare one, copy its `declare` YAML into `pacto.yaml` and
  set the version you call.

| Source | What is read | Confidence |
|---|---|---|
| Workload environment, ConfigMaps included | Each value that names a host, and each key name | `likely` for a host, `possible` for a key name alone |
| `secretKeyRef` and `envFrom` `secretRef` | The Secret name and key names, never a value | `possible` |
| Helm `values.yaml` and `values-<env>.yaml` | Every string value, read as data, and its key | `likely` for a host, `possible` for a key name alone |
| Compose `environment` | Each value, as a map or a `KEY=VALUE` list | `likely` for a host, `possible` for a key name alone |
| Kustomize `configMapGenerator` | `literals` and the `envs` files | `likely` for a host, `possible` for a key name alone |
| SDK manifests and lockfiles | `go.mod` (direct requires), `package.json` (`dependencies` and `optionalDependencies`) with `package-lock.json`, `requirements*.txt`, `poetry.lock` (no dev packages), `pom.xml` (no `test` or `provided` scope) and `gradle.lockfile` (no test-only lines): each package name and its major version | `possible` |
| Terraform `*.tf` | Each `resource` whose type the catalog lists: its id attribute and `region` when they are literals, and the region and account of its `provider` block | `possible` |
| Crossplane objects | Each object whose `<group>/<Kind>` the catalog lists: its `crossplane.io/external-name` or name, `spec.forProvider.region` and connection Secret name | `likely` when the workload reads that Secret, else `possible` |

- A library in a manifest or a resource in the folder shows no call, so those
  sources stay `possible`.
- The SDK major is the client version the service uses. Without a lockfile or
  an exact range, Pacto leaves it out and never guesses it.
- A managed resource gets the identity
  `<provider>/<service>/<account>/<region>/<id>` only when all four parts are
  literals in the folder. Otherwise it keeps the catalog identity, such as
  `aws/sqs`, and the record lists the parts it misses. A Terraform resource
  whose id attribute is not a literal is named by its label, and the record
  lists the id as missing.

#### What Pacto never reads

- A URL keeps its host and port. The user name, password, path and query are
  stripped before anything stores it.
- A value under a key named like a password, secret, token, key, credential,
  private key or DSN is never parsed, and a Secret's values are never read.
- Compose `env_file`, `.tfstate` and `.tfstate.backup` files, a
  `package-lock.json` `resolved` URL, `pom.xml` repositories and every
  Terraform attribute other than the id, region and account are never read.
- A catalog can never make Pacto read a secret attribute: a sensitive
  Terraform id attribute is refused when the catalog loads and again before
  the scan reads it.
- A symlinked or ignored `envs` file is never followed.

#### The plan line

`init` prints one line, then where each external comes from:

```text
External dependencies: 2 (sqs:newsletter-signups, stripe), inferred
  dependencies[newsletter-signups]  external, from infra/main.tf:1 (aws_sqs_queue newsletter-signups, possible)
  dependencies[stripe]              external, from chart/values.yaml:9 (STRIPE_API_BASE) and requirements.txt:1 (stripe, possible)
  catalog default sha256:385565ae...
```

- A `possible` external is also named under **Unknown**, such as
  `infra/main.tf:1 suggests aws/sqs: nothing else in the folder confirms it`.
- Each file Pacto recognizes and does not read is a finding and is counted, so
  an unread input never reads as "calls nothing":
  `External dependencies: none found in what was read, 2 sources not read, inferred`.
  That covers `yarn.lock`, `pnpm-lock.yaml`, a Gradle build without
  `gradle.lockfile`, `setup.py`, `Pipfile`, `Pipfile.lock`, a `pyproject.toml`
  without `poetry.lock`, a Terraform `module`, `*.tf.json`, Terraform state, a
  symlinked `envs` file and an organization catalog Pacto cannot pull. A
  folder too large to read whole, or with more findings than a record keeps,
  is counted too.
- A host outside the cluster that no catalog entry identifies is a
  `DISCOVERY_UNRESOLVED` finding; declare it in `pacto.yaml` if the service
  calls it.

#### Choose the catalog

- The [external catalog](../operational-graph-reference.md#matching) decides what
  each host, package, resource type or kind belongs to.
- `init` classifies with the default catalog, plus an organization catalog
  pinned by digest with `--external-catalog oci://REPOSITORY@sha256:DIGEST` or
  `PACTO_EXTERNAL_CATALOG`. A tag is refused.
- `pacto pack`, `pacto push` and `pacto explain` read `PACTO_EXTERNAL_CATALOG`
  too, so they classify alike.
- The record lists each catalog digest under `inputs.catalog`, so a new
  catalog changes the record and nothing else.
- When the organization catalog cannot be read, the default classifies alone
  and **Unknown** says so.
- MCP `pacto_block_plan` uses the catalog the server was started with.

### Draft from a running cluster

`pacto init --cluster --namespace <ns> --out <dir>` drafts a contract for each
workload in the namespace that no Pacto resource describes, in
`<dir>/<ns>/<name>`, from your current kubeconfig context. Without
`--namespace` it reads every namespace, `kube-system` included. It lists
Services, EndpointSlices, Pactos and node runtime observations in every
namespace even with `--namespace`. It never lists or reads a Secret or a
ConfigMap.

- The read lists each kind of object in pages and stops at `--max-items` items
  per kind (10000 by default).
- `--call-window` sets how far back a call counts as a dependency (24h by
  default).
- A run `--max-items` stopped while listing workloads prints a `Continue:`
  line with the same command and `--continue <token>`. Another kind of object
  cut short stays `partial`, and a resumed run lists it again. Run it to resume the read where it
  stopped. A token made for other namespaces is refused.
- A kind of object your identity may not list reads as `failed` with
  `forbidden`, and the run goes on. The run fails only when it reads no
  workload at all.
- The `Coverage:` line names each kind of object the read did not see whole,
  with its state, `partial` or `failed`, and a reason. A draft built from a
  partial read can miss dependencies and callers, so treat what it lacks as
  unknown.

Each draft holds a `manifests.yaml` with the workload and its Services as the
cluster returns them, without namespace, uid or status. It also holds a
`pacto.yaml` and a `.pactoignore`. `--plan` writes nothing. A workload that a
Pacto targets is skipped. When the Pactos were not all read, the draft of a
workload says under `Unknown` that a Pacto may already describe it. A container environment variable that sets a
sensitive key to a literal value is read in the draft from the Secret
`<name>-env`; create it before you apply the draft with
`kubectl -n <ns> create secret generic <name>-env --from-env-file=<file>`, from
a file of `KEY=value` lines. When such a value is a URL, the draft no longer
lists the service it names as a dependency, and next steps ask you to add it.
A literal secret in a container's `command` or `args`, such as
`--db-password=hunter2`, moves to the same Secret: the draft reads it through
`$(DB_PASSWORD)` from an environment variable of that container.

#### The inferred record of a draft

Each draft also holds a `pacto.inferred.yaml`, completed by the engine
`pacto ci` uses, with one entry per field Pacto could tell
([Inferred record](#cluster-facts)).

- Each entry names its source: `manifest` or `label` for what the draft's
  `manifests.yaml` shows, `runtime` for what the pods ran and called, and
  `fleet` for the versions the Pactos of a called Service report.
- Each cluster entry carries `asOf`, when it was read. A `runtime` or `fleet`
  entry also carries its completeness: `partial` when not every node the
  workload ran on was observed or a source was cut short.
- `coverage` gives the state of each kind of object read, and `hidden` counts
  the callers and Services a read on behalf of a viewer may not show.
- The running image digest of each container is recorded as
  `image.digest[<container>]`. It is never declared and never becomes a
  deploy artifact.
- A proposed range sits in a `proposed` value beside
  `compatibility: unknown`, never declared.
- When the draft folder already holds a `pacto.inferred.yaml`, it is kept and
  next steps say to delete it to record what the cluster shows now.
- `pacto validate`, `pacto explain` and `pacto publish` recompute the record
  from the folder, so the cluster facts stay in the draft. A published bundle
  whose record carries cluster facts fails validation with
  `INFERRED_RECORD_INVALID`, unless the record holds a declaration.
- `pacto block publish service --start workload:<workload> --registry <registry>` publishes the draft as a
  contract-only version you sign, with its cluster facts; a key or an ambient
  token writes a `draft-<n>` tag a person accepts
  ([Declare a running service](../integrations/kubernetes/delivery-setup.md#declare-a-running-service)).

#### Dependencies of a draft

With the [node agent](../runtime-conformance.md#watch-a-host-with-pacto-agent), the Services a workload's pods were
seen calling become dependencies with `compatibility: unknown`. Each gets a
proposed range from the lowest version the reconciled Pactos describing the
called Service report, and none when those Pactos disagree on the contract.
Without the agent, dependencies come only from
environment values, as in a folder. The draft holds no ConfigMaps, so each one
the workload reads is named under `unknown` and its keys stay out of the
configuration schema. A value such as `host:6443` matches whether or not `host`
is a Service, so a control-plane endpoint can become a dependency. Check each
one.

### From an agent

The MCP tool `pacto_block_plan` with kind `service` and start `scratch` and a
`dir` plans the contract of one folder for an agent and writes nothing
([AI assistants](../mcp-integration.md)). Several folders or a whole cluster are
drafted with `pacto init` on the command line.

- `pacto_block_plan` with start `workload` plans a declaration of a running
  workload, and `pacto_block_publish` writes it as a `draft-<n>` tag the
  person it acts for accepts with
  `pacto block publish service --start workload:<workload> --from-draft draft-<n>`
  ([plan and publish a block](../mcp-reference.md#plan-and-publish-a-block)).

### Declare a running workload

`pacto block publish service --start workload:<workload>` publishes a contract-only version of a running
workload without a repository, signed by you
([declare a running service](../integrations/kubernetes/delivery-setup.md#declare-a-running-service)).

- `pacto block publish service --start workload:<workload> --draft` writes an unsigned `draft-<n>` tag with
  no login, for someone to accept later with `--from-draft draft-<n>`. Every
  plan lists the drafts waiting.
- The dashboard does the same from an inferred service's page:
  [Declare this service](../investigate-a-problem.md#declare-an-inferred-service)
  signs with a fresh login of yours or saves a draft, and accepts the drafts
  that `--draft`, an agent or the panel wrote.
- An external system has no workload: name its owner with
  [`pacto block plan service --start external:<identity> --owner <team>`](../operational-graph-reference.md#claim-an-external-system),
  which publishes through the same declaration.

### What's next

- [Write a contract and check a change](../developers.md): the developer guide
  that uses these sources
- [Inferred record](#inferred-record): every field init
  records beside the contract

## Lockfile

`pacto.lock` pins the exact version of every contract yours depends on, so every build and every teammate resolves the same thing. Run `pacto lock`, commit the file and Pacto refuses to continue if a dependency later changes under you. It plays the same role as other lockfiles:

| Tool | Lockfile | What it pins |
|------|----------|--------------|
| Go | `go.sum` | Module hashes |
| Helm | `Chart.lock` | Chart versions and repository URLs |
| npm | `package-lock.json` | Exact package versions and integrity hashes |
| Pacto | `pacto.lock` | OCI digests for dependencies and references |

It records a digest (a content hash) for every dependency and every configuration or policy reference, including the ones your dependencies pull in. When the lock is present, Pacto checks each one against its pinned digest. Any mismatch is an error: you cannot validate, graph, diff or push a bundle whose lock no longer matches.

The lock is optional. Without a `pacto.lock` next to `pacto.yaml`, Pacto resolves dependencies fresh each time. With one, `pacto pack` and `pacto push` include it in the bundle, so the dashboard can show pinned digests and drift for services read from a registry or a cluster too. To keep the lock out of a pushed bundle, list it in [`.pactoignore`](#pactoignore).

---

### What the lockfile pins

A `pacto.lock` file records:

- **Every dependency, all the way down**: every dependency declared in `dependencies[]`, recursively resolved through the dependency tree, pinned by OCI digest.
- **Every reference, all the way down**: every config/policy reference declared in `configurations[].ref` and `policies[].ref`, followed through each referenced bundle, pinned by OCI digest. One entry per declared reference *occurrence*, tagged with the contract that declared it, so a root contract's `settings` reference and a referenced bundle's own `settings` reference stay distinct pins.
- **Local dependencies and references**: file-based deps and refs pinned by their content hash (`sha256:...`) so local changes invalidate the lock.

The lock does not capture configuration values (`configurations[].values`), runtime metadata or scaling parameters. It only pins the structural dependencies and references that form the contract's external boundary.

---

### Commands

See the [CLI reference](../cli-reference.md#pacto-lock) for the full flag list; this section explains what each mode does.

#### `pacto lock`

Creates or refreshes `pacto.lock` in the current directory. Resolves the full dependency and reference closures and writes the result to disk. Existing pins are preserved on rewrite when the dependency's constraint is unchanged; a consistent lock is left untouched.

```bash
# Create or refresh the lockfile
pacto lock

# Operate on a specific directory
pacto lock ./my-service
```

The lock command respects `--values` and `--set` overrides like `validate` and `graph`, so the lock you generate matches the contract as it would be evaluated at command time.

#### `pacto lock --update`

Re-resolves the entire closure from scratch, ignoring existing pins. Use this when you want to bump all dependencies and references to their latest compatible versions.

```bash
# Re-resolve everything
pacto lock --update
```

The `--update-name` flag re-resolves only the named dependency (repeatable) to the newest version its constraint allows, leaving every other dependency pin untouched.

#### `pacto lock --check`

Checks that the lockfile is up to date without changing it, and exits non-zero if it is stale or has conflicts. Run it in CI: the step fails until someone runs `pacto lock` after editing dependencies or references.

If a dependency points at a tag (not a digest) and that tag is republished, its digest changes and `lock --check` fails. Fix it with `pacto lock --update` or `--update-name <dep>`. Plain `pacto lock` keeps pins whose constraint did not change, so it does not clear this drift.

```bash
pacto lock --check
```

---

### Verification

When a `pacto.lock` file exists in a contract directory, the following commands verify the lock before proceeding:

- `pacto validate`
- `pacto graph`
- `pacto diff`
- `pacto push`
- `pacto publish`

If any resolved dependency or reference produces a digest that does not match the pin in the lock, the command fails with one of these error codes:

| Code | Description |
|------|-------------|
| `LOCK_DIGEST_MISMATCH` | A resolved OCI ref's digest does not match the lockfile |
| `LOCK_LOCAL_DRIFT` | A local file's content hash changed since the lock was written |
| `LOCK_STALE` | The lockfile is missing a newly added dependency or reference |
| `LOCK_CONFLICT` | The dependency closure requires the same service at two incompatible versions |
| `LOCK_UNRESOLVED` | A ref in the lockfile could not be resolved (network error, registry unreachable, bundle deleted) |
| `LOCK_MISSING` | `pacto lock --check` was run but no `pacto.lock` file exists. It is the only command that treats a missing lock as an error; the commands listed above skip verification entirely when there is no lock to verify |
| `LOCK_AMBIGUOUS_REFERENCE` | One declared reference would have to be pinned to two different destinations, so the lock cannot record it |
| `LOCK_DUPLICATE_DECLARATION` | A contract in the closure declares the same configuration or policy name twice, so it holds two declarations the lock cannot tell apart |
| `LOCK_ERROR` | Fallback for a lock failure that carries no more specific `LOCK_*` code, for example a `lockVersion` outside the supported range |

A lock below `lockVersion` 3 is reported as `LOCK_STALE`: re-run `pacto lock` to
rewrite it. Rewriting is the whole migration: Pacto re-resolves the closure from the
contract and ignores the old lock's content.

---

### Example `pacto.lock`

```yaml
lockVersion: 3
pacto:
  version: v3.2.1
root:
  name: payments-api
  version: 2.1.0
dependencies:
  - name: auth-service
    source: oci
    ref: oci://ghcr.io/acme/auth-service-pacto
    constraint: ^2.0.0
    version: 2.5.1
    digest: sha256:abc123...
    dependsOn:
      - crypto-lib
  - name: crypto-lib
    source: oci
    ref: oci://ghcr.io/acme/crypto-pacto
    constraint: ~1.2.0
    version: 1.2.0
    digest: sha256:def456...
  - name: shared-lib
    source: local
    path: ../shared-lib
    constraint: ^1.0.0
    version: 1.5.0
    contentHash: sha256:789abc...
references:
  - kind: policy
    name: org-security
    source: oci
    ref: oci://ghcr.io/acme/org-security-policy
    version: 1.3.0
    digest: sha256:fff111...
  - kind: config
    name: shared-config
    source: oci
    ref: oci://ghcr.io/acme/shared-config
    version: 2.0.0
    digest: sha256:222eee...
  - from: oci:sha256:222eee...
    kind: config
    name: limits
    source: oci
    ref: oci://ghcr.io/acme/platform-limits
    version: 4.0.0
    digest: sha256:333ddd...
```

The lockfile starts with `lockVersion` (schema version), `pacto.version` (the CLI version that wrote the lock) and `root` (the contract's name and version).

Each `dependencies[]` entry records the `source` (oci or local), the full ref or path as written in the contract, the constraint and resolved version and the digest (for OCI) or contentHash (for local). The lockfile's `constraint` is the dependency's `compatibility` range copied from `pacto.yaml`. The `dependsOn` field captures the dependency chain so Pacto can rebuild the full graph structure from the lock without re-resolving upstream refs.

The `references[]` section records config and policy refs with their `kind`, `source` and digest. Only dependencies carry a `constraint`. Local file-based refs appear here with a contentHash instead of an OCI digest. A contract that declares no config or policy refs produces a lock with no `references` key at all.

---

### Non-goals

- **The operator does not gate on the lock.** The lockfile is a CLI-side reproducibility guarantee. The Kubernetes operator resolves contracts independently from CRD specs and does not consult the lockfile.

## Packaging ignore { #pactoignore }

Keep files out of the contract you publish. Put a `.pactoignore` file next to `pacto.yaml`, write patterns the way you would in `.gitignore`, and `pacto pack` and `pacto push` leave the matching files out. Use it for build output, editor files and anything secret, such as the sample config you inferred a schema from.

### Example `.pactoignore`

```text
# Build artifacts
dist/
build/
*.log

# Editor files
.vscode/
.idea/
*.swp

# Temporary files
tmp/
*.tmp

# Large binaries not needed in the bundle
data/*.bin

# Include specific exception
!data/config.bin
```

The final `!data/config.bin` re-includes one file that an earlier pattern excluded (negation).

---

### Syntax

`.pactoignore` follows the same pattern matching rules as `.gitignore`:

| Pattern | Behavior |
|---------|----------|
| `#` at start of line | Comment (ignored) |
| Blank lines | Ignored |
| `*` | Match any number of characters except `/` |
| `?` | Match a single character except `/` |
| `[abc]` | Character class: match `a`, `b` or `c` |
| `**` | Match zero or more directories |
| `/` at start | Anchor to the contract root |
| `/` at end | Match directories only |
| `!` at start | Negate the pattern (include matching files even if earlier patterns excluded them) |

The last matching pattern wins: if a file matches several, the last one decides whether it is left out or kept.

---

### Default ignores

These patterns are always applied, even when no `.pactoignore` file exists:

- `.git/`
- `.pactoignore`
- `.DS_Store`
- `pacto-plan.md`, the plan `pacto ci` writes on GitLab CI

**Note:** `pacto.lock` is **not** in the default ignore list. When a lockfile is present it ships inside the bundle by default (see [the lockfile](#lockfile)). To keep it out of a pushed bundle, add an explicit `pacto.lock` line to `.pactoignore`.

---

### Immutable files

`pacto.yaml` is **never ignorable**. Listing it in `.pactoignore` has no effect, because the bundle always includes the contract file.

---

### Referenced file validation

Ignoring a file that is referenced by the contract makes `pacto validate`, `pacto pack` and `pacto push` fail. You cannot ship a bundle missing a file it declares.

For example, if your contract references `interfaces/openapi.yaml` and your `.pactoignore` contains:

```text
interfaces/openapi.yaml
```

Then `pacto pack` and `pacto push` exit with `contract validation failed with 1 error(s):` followed by each error, here the `FILE_NOT_FOUND` error (`interface spec file "interfaces/openapi.yaml" not found in bundle`). `pacto validate` prints the same error. Neither command reports which ignore pattern excluded it.

The same rule applies to `configurations[].schema`, `policies[].schema` and any other file path declared in `pacto.yaml`.

---

### At the repository root

A `.pactoignore` at the repository root also hides folders from discovery. A
directory pattern there, such as `services/legacy/`, keeps that folder out of
`pacto ci`, `pacto fleet --local` and `pacto dashboard --local`. `pacto ci`
names each folder it skips and the line that skipped it:

```text
skipped: services/legacy (from .pactoignore:1)
```

Discovery also stops 8 levels below the root, and `pacto ci` and
`pacto migrate` name each folder that limit cuts, as
`skipped: <folder> (from depth limit 8)`. Hidden folders, `node_modules` and
`vendor` are skipped without a line.

Only folders are matched, so `pacto.yaml` is still always kept inside a
bundle. When the repository root is itself a service, its bundle and discovery
share this one file. A root `.pactoignore` that cannot be read stops these
commands with an error.

---

### Commands affected

`.pactoignore` is applied by:

- **`pacto pack`**: files matching ignore patterns are excluded from the tar.gz archive
- **`pacto push`**: files matching ignore patterns are excluded from the OCI artifact
- **`pacto init`**: files matching ignore patterns are not read when it drafts a contract from the folder, so none of them lands in the `manifests` artifact's build command
- **`pacto ci`** and **`pacto fleet --local`**: folders matching a directory pattern of the root `.pactoignore` are not searched for services

Every command that loads a local bundle reads through the ignore filter, so ignored files are invisible to all of them. The commands that validate the bundle (`validate`, `pack`, `push`) hard-fail on a missing referenced file, while `graph`, `diff`, `doc` and `explain` do not see the file and produce incomplete output. Only `pacto pack` and `pacto push` additionally package the filtered file set into the shipped artifact.

---

### Pattern examples

- `/docs/`: anchored: matches `docs/` at the contract root only
- `*.log`: unanchored: matches `build.log` and `output/build.log`
- `tmp/`: trailing slash matches only the directory `tmp/`
- `!README.md` after `*.md`: re-includes `README.md`; place negations after the broader exclude

## Example Contracts { #examples }

Copy-ready contracts for common services: databases, a message broker, a proxy, a cron job and more. Start from the one closest to your service, or use them as dependencies. New to writing contracts? Read the [developer guide](../developers.md) first.

!!! tip
    A contract describes what a service exposes and how it behaves. Deployment details stay in your manifests. A contract points at the specs you already have (OpenAPI, AsyncAPI, a gRPC descriptor, JSON Schema for `configurations`) and adds what they lack: owner, dependencies, compatibility and state. Every referenced spec file must parse as JSON or YAML (see [interface types](#interface-types)).

To see contracts in action, try a demo:

- [Live dashboard demo](../examples/dashboard-demo.md): the dashboard in your browser, nothing to install. Its source is in [`examples/demo`](https://github.com/TrianaLab/pacto/tree/main/examples/demo). Its runtime conformance finding is recorded.
- [Docker Compose demo](../examples/dashboard-demo.md#docker-compose): a registry, an Evidence Server and the dashboard on your machine, from one OCI artifact. A host agent checks runtime conformance live.
- [Ask the same questions from a terminal](../examples/dashboard-demo.md#step-3-of-3-ask-the-same-questions-from-a-terminal): the demo fleet from the command line, offline. Its runtime conformance finding is recorded.

### Available examples

| Service | Type | State | Description |
|---------|------|-------|-------------|
| [PostgreSQL](#postgresql) | service | stateful/persistent | Relational database |
| [Redis](#redis) | service | stateful/persistent | In-memory data store |
| [RabbitMQ](#rabbitmq) | service | stateful/persistent | Message broker |
| [NGINX](#nginx) | service | stateless/ephemeral | Reverse proxy / web server |
| [Cron Worker](#cron-worker) | scheduled | stateless/ephemeral | Scheduled batch job |
| [Event Processor](#event-processor) | service | stateless/ephemeral | Event-driven message consumer |
| [gRPC Service](#grpc-service) | service | stateless/ephemeral | Microservice exposing a gRPC service descriptor |
| [Hybrid Cache API](#hybrid-cache-api) | service | hybrid/persistent | API with local cache and upstream rebuild |

### PostgreSQL

A stateful, persistent relational database with high data criticality.

```yaml
pactoVersion: "2.0"

service:
  name: postgresql
  version: 16.4.0
  owner:
    team: databases

interfaces:
  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    schema: configuration/schema.json
    required: true

workload: service

state:
  type: stateful
  persistence:
    scope: local
    durability: persistent
  dataCriticality: high

capabilities:
  - type: health
    binding:
      type: http
      interface: metrics
      path: /health
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: critical
  backup: required
  storage-class: ssd
```

!!! note
    PostgreSQL's binary wire protocol and Redis's RESP below have no `openapi`, `asyncapi` or `grpc` spec, so neither contract declares them as interfaces. In both contracts the only declared interface is the HTTP endpoint the metrics exporter exposes, which the `health` and `metrics` capabilities bind to (see [interface types](#interface-types)).

- **`state.type: stateful`** with **`durability: persistent`**: persistent storage survives pod restarts
- **`dataCriticality: high`**: backups and strict disruption budgets expected
- **Single instance**: replication is handled externally; replica counts belong to the deployment
- **Capabilities over ports**: health and metrics are declared as [capabilities](#capabilities) bound to the exporter interface

### Redis

A stateful in-memory data store with persistent durability.

```yaml
pactoVersion: "2.0"

service:
  name: redis
  version: 7.4.0
  owner:
    team: caching

interfaces:
  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    schema: configuration/schema.json
    required: true

workload: service

state:
  type: stateful
  persistence:
    scope: local
    durability: persistent
  dataCriticality: medium

capabilities:
  - type: health
    binding:
      type: http
      interface: metrics
      path: /health
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: high
  eviction-policy: allkeys-lru
```

- **`state.type: stateful`** with **`durability: persistent`**: Redis with AOF/RDB persistence enabled needs durable storage
- **`dataCriticality: medium`**: data is important but can be rebuilt from source if needed
- **Capabilities over ports**: health and metrics are declared as [capabilities](#capabilities) bound to the exporter interface

For a pure cache without persistence:

```yaml
state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
```

### RabbitMQ

A stateful message broker with persistent durability and multiple protocol interfaces.

```yaml
pactoVersion: "2.0"

service:
  name: rabbitmq
  version: 3.13.7
  owner:
    team: messaging

interfaces:
  - name: amqp
    type: asyncapi
    ref: interfaces/amqp.yaml
    visibility: internal

  - name: management
    type: openapi
    ref: interfaces/management-api.yaml
    visibility: internal

  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    schema: configuration/schema.json
    required: true

workload: service

state:
  type: stateful
  persistence:
    scope: local
    durability: persistent
  dataCriticality: high

capabilities:
  - type: health
    binding:
      type: http
      interface: management
      path: /api/health/checks/alarms
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: critical
  cluster: required
  quorum-queues: enabled
```

!!! note
    RabbitMQ's AMQP is a message-oriented protocol, so the `amqp` interface uses `type: asyncapi` with an AsyncAPI document (see [interface types](#interface-types)). The management REST API is `openapi`, and the Prometheus metrics endpoint is a separate `openapi` interface the `metrics` capability binds to.

- **`dataCriticality: high`**: message loss can cause data integrity issues across the system
- **`state.type: stateful` with `durability: persistent`**: queues and messages must survive restarts
- **Clustering is external**: quorum-queue cluster sizing belongs to the deployment and is recorded in `metadata`
- **Multiple interfaces**: AsyncAPI for messaging, OpenAPI for the management API and metrics

### NGINX

A stateless reverse proxy and web server.

```yaml
pactoVersion: "2.0"

service:
  name: nginx
  version: 1.27.3
  owner:
    team: networking

interfaces:
  - name: proxy
    type: openapi
    ref: interfaces/openapi.yaml
    visibility: public

  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    schema: configuration/schema.json
    required: true

workload: service

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low

capabilities:
  - type: health
    binding:
      type: http
      interface: proxy
      path: /health
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: critical
  edge: true
```

- **`state.type: stateless`**: any instance can serve any request
- **`durability: ephemeral`**: no persistent storage needed
- **`visibility: public`**: the `proxy` interface is externally reachable; HTTP/HTTPS termination and ports belong to the deployment
- **Capabilities over ports**: health and metrics are declared as [capabilities](#capabilities) bound to the declared interfaces
- **No replica scaling**: high availability and autoscaling belong to the deployment, and v2 has no `scaling` section

### Cron Worker

A scheduled batch job: a stateless worker that runs on a cron schedule.

```yaml
pactoVersion: "2.0"

service:
  name: report-generator
  version: 1.2.0
  owner:
    team: analytics

interfaces:
  - name: health
    type: openapi
    ref: interfaces/health.yaml
    visibility: internal

workload: scheduled

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low

capabilities:
  - type: health
    binding:
      type: http
      interface: health
      path: /ready

metadata:
  schedule: "0 2 * * *"
  timeout: 3600
```

- **`workload: scheduled`**: runs on a cron schedule
- **No replica scaling**: batch workloads scale in the deployment, and v2 has no `scaling` section
- **Schedule in `metadata`**: the cron expression is platform-specific, so it lives in `metadata`
- **Health as a capability**: the readiness probe binds to the `health` interface (see [capabilities](#capabilities))

For a job that runs once (e.g., a database migration):

```yaml
workload: job

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low

capabilities:
  - type: health
    binding:
      type: http
      interface: health
      path: /ready
```

### Event Processor

An event-driven service: a stateless consumer that processes messages from a message broker and exposes an HTTP health endpoint.

```yaml
pactoVersion: "2.0"

service:
  name: order-processor
  version: 1.4.0
  owner:
    team: orders

interfaces:
  - name: order-events
    type: asyncapi
    ref: interfaces/order-events.yaml
    visibility: internal

  - name: health
    type: openapi
    ref: interfaces/health.yaml
    visibility: internal

configurations:
  - name: default
    required: true
    schema: configuration/schema.json
    values:
      BROKER_HOST: rabbitmq.internal
      BROKER_PORT: 5672
      BROKER_CREDENTIALS: secret://vault/order-processor/broker-credentials
      DEAD_LETTER_QUEUE: orders.dlq
      MAX_RETRIES: 3

dependencies:
  - name: rabbitmq
    ref: oci://ghcr.io/acme/rabbitmq-pacto@sha256:0000000000000000000000000000000000000000000000000000000000000000
    required: true
    compatibility: "^3.13.0"

workload: service

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: medium

capabilities:
  - type: health
    binding:
      type: http
      interface: health
      path: /health
  - type: metrics
    binding:
      type: http
      interface: health
      path: /metrics

metadata:
  tier: standard
  consumer-group: order-processing
```

- **`type: asyncapi`**: declares an event-driven interface; the service consumes messages from a broker
- **`ref: interfaces/order-events.yaml`**: the AsyncAPI event schema is bundled and versioned with the service
- **`dataCriticality: medium`**: event processing failures have moderate impact; dead-letter queues provide a safety net
- **Capabilities on the HTTP interface**: health and metrics bind to the `health` OpenAPI interface (see [capabilities](#capabilities))
- **Dependency target**: the `rabbitmq` dependency points to the [RabbitMQ example](#rabbitmq), which publishes version `3.13.7` and satisfies the `^3.13.0` compatibility range
- **Secret reference**: broker credentials use `secret://`, an opaque convention the platform resolves at deployment time (see [Secret references](#secret-references))

### gRPC Service

A gRPC microservice: a user service exposing a gRPC API with internal visibility.

```yaml
pactoVersion: "2.0"

service:
  name: user-service
  version: 3.2.0
  owner:
    team: identity

interfaces:
  - name: grpc-api
    type: grpc
    ref: interfaces/user-service.yaml
    visibility: internal

  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    required: true
    schema: configuration/schema.json
    values:
      DB_HOST: user-db.internal
      DB_PORT: 5432
      DB_PASSWORD: secret://vault/user-service/db-password
      CACHE_TTL_SECONDS: 300

dependencies:
  - name: postgres
    ref: oci://ghcr.io/acme/postgres-pacto@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    required: true
    compatibility: "^16.0.0"

workload: service

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low

capabilities:
  - type: health
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: critical
```

- **`type: grpc`**: the gRPC service descriptor is bundled in the OCI artifact, so the API contract travels with the service version. The `ref` file must parse as JSON or YAML (see [interface types](#interface-types))
- **Health as a capability with no binding**: a `health` capability without an HTTP binding declares that the service implements the [gRPC Health Checking Protocol](https://github.com/grpc/grpc/blob/master/doc/health-checking.md) (see [capabilities](#capabilities))
- **Metrics over HTTP**: the gRPC interface serves application traffic while the `metrics` capability binds to a separate HTTP interface exposing Prometheus metrics
- **`stateless`**: the service itself holds no state; data lives in PostgreSQL (the `postgres` dependency resolves to the [PostgreSQL example](#postgresql))

### Hybrid Cache API

A service with hybrid state: an API that caches data locally for performance and can rebuild its cache from an upstream source. Losing local state slows the service down until the cache warms up again.

```yaml
pactoVersion: "2.0"

service:
  name: product-catalog
  version: 2.0.1
  owner:
    team: catalog

interfaces:
  - name: rest-api
    type: openapi
    ref: interfaces/openapi.yaml
    visibility: public

  - name: metrics
    type: openapi
    ref: interfaces/metrics.yaml
    visibility: internal

configurations:
  - name: default
    required: true
    schema: configuration/schema.json
    values:
      UPSTREAM_API: https://inventory.internal/api
      CACHE_MAX_SIZE_MB: 512
      CACHE_TTL_SECONDS: 3600
      WARMUP_ON_START: true
      API_KEY: secret://vault/product-catalog/upstream-api-key

dependencies:
  - name: inventory
    ref: oci://ghcr.io/acme/inventory-pacto@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
    required: true
    compatibility: "^1.0.0"

workload: service

state:
  type: hybrid
  persistence:
    scope: local
    durability: persistent
  dataCriticality: low

capabilities:
  - type: health
    binding:
      type: http
      interface: rest-api
      path: /health
  - type: metrics
    binding:
      type: http
      interface: metrics
      path: /metrics

metadata:
  tier: standard
  cache-strategy: write-through
```

- **`state.type: hybrid`**: the service caches product data locally for fast reads, but can reconstruct the cache from the upstream inventory service on restart
- **`durability: persistent`**: persisting the cache across restarts avoids cold-start latency, and without it the service warms up first
- **`dataCriticality: low`**: the cache is reconstructible; losing it has no business impact beyond temporary performance degradation
- **Capabilities over ports**: health binds to the public `rest-api` interface and metrics to a separate internal interface (see [capabilities](#capabilities))
- **Secret reference**: the API key for the upstream service uses `secret://` so the contract holds a reference to the credential

#### When to use `hybrid`

Choose `hybrid` over `stateless` when local state persists across restarts to avoid warm-up but the service still functions after losing it; a purely in-memory cache rebuilt on every start is `stateless`/`ephemeral`. The [state.type table](#state) has the full breakdown.

### Using examples as dependencies

You can reference these contracts (once published to a registry) as dependencies in your own `pacto.yaml`:

```yaml
dependencies:
  - name: postgres
    ref: oci://ghcr.io/acme/postgres-pacto@sha256:abc1230000000000000000000000000000000000000000000000000000000000
    required: true
    compatibility: "^16.0.0"

  - name: redis
    ref: oci://ghcr.io/acme/redis-pacto@sha256:def4560000000000000000000000000000000000000000000000000000000000
    required: false
    compatibility: "^7.0.0"
```

The `ghcr.io/acme/…` refs above are placeholders. The one Pacto contract anyone can pull is the dashboard's own, and `pacto explain` prints it:

```bash
pacto explain oci://ghcr.io/trianalab/pacto/dashboard-contract
```

See the [contract reference](#dependencies) for the full dependency schema.

Then run `pacto graph` from the bundle directory to see the resolved tree:

```bash
pacto graph .
```

It prints the service and one line per dependency. A ref it cannot resolve, such as the placeholders above, becomes an error node in the tree, and the command still exits 0.

### One contract, many sections

This contract declares most optional sections at once. Use it as a field
checklist. Only `pactoVersion` and `service` are required. The three sections
it leaves out, `readiness`, `metadata` and `extensions`, are in
[Contract sections](#sections), which is the complete list.

```yaml
pactoVersion: "2.0"

service:
  name: payments-api
  version: 2.1.0
  owner:
    team: payments
    dri: alice

interfaces:
  - name: rest-api
    type: openapi
    ref: interfaces/openapi.yaml
    visibility: public

capabilities:
  - type: health
    binding:
      type: http
      interface: rest-api
      path: /health
  - type: metrics
    binding:
      type: http
      interface: rest-api
      path: /metrics

configurations:
  - name: default
    schema: configuration/schema.json
    required: true

policies:
  - name: platform-policy
    schema: policy/schema.json

dependencies:
  - name: auth
    ref: oci://ghcr.io/acme/auth-pacto:2.0.0
    required: true
    compatibility: "^2.0.0"

workload: service

state:
  type: stateful
  persistence:
    scope: shared
    durability: persistent
  dataCriticality: high
```

Writing a contract like this is the first step. Next, tools read it:
[`pacto explain` and MCP](../mcp-integration.md) for people and AI assistants.
Then, on Kubernetes, the [operator](../integrations/kubernetes/runtime-observations.md)
checks the running service against it. [The model](../how-pacto-works.md#the-engine)
shows the whole loop.

## Composition Patterns { #patterns }

Tested ways to arrange contracts once you have more than one: several services in one repository, infrastructure your platform offers, shared configuration and platform rules. Each pattern names the problem, the Pacto building blocks it uses ("primitives": bundles, references, configurations, policies and metadata) and a minimal example.

The patterns are independent. Use the ones you need.

---

### Root + component contracts

**Problem.** A repository ships several deployable units that release together, such as an HTTP API and a background worker, a Prefect server and its workers, or a service and its CLI shim. You want one deployment unit (one ArgoCD Application, one Helm release) but distinct runtime semantics, dependencies and configurations for each component.

**Primitives:**

- **Multiple bundles in one repository**, each with its own `pacto.yaml`
- **Root contract**: declares the application boundary and lists components as `dependencies[]`
- **Component contracts**: declare workload, state, interfaces and configurations for a single deployable

**Layout.**

```text
my-service/
├── charts/
│   └── my-service/                         # service chart (one per repo)
│       ├── Chart.yaml                      # depends on the per-component chart, aliased
│       └── values.yaml
└── pactos/
    ├── my-service-root/
    │   └── pacto.yaml                      # components as deps
    ├── my-service-api/
    │   ├── pacto.yaml                      # workload, state, configurations
    │   └── overrides/
    │       └── values.<env>.yaml
    └── my-service-worker/
        ├── pacto.yaml
        └── overrides/
            └── values.<env>.yaml
```

**Root contract.**

```yaml
pactoVersion: "2.0"

service:
  name: my-service-root
  version: 1.2.0
  owner:
    team: example

dependencies:
  # Components: built from this repo and deployed with the root
  - name: api
    ref: oci://ghcr.io/example/pactos/my-service-api:1.2.0
    required: true
    compatibility: "^1.0.0"
  - name: worker
    ref: oci://ghcr.io/example/pactos/my-service-worker:1.2.0
    required: true
    compatibility: "^1.0.0"

  # External services this app talks to at runtime
  - name: auth
    ref: oci://ghcr.io/example/pactos/auth-root:4.0.0
    required: true
    compatibility: "^4.0.0"
```

**Component contract.**

```yaml
pactoVersion: "2.0"

service:
  name: my-service-api
  version: 1.2.0
  owner:
    team: example

interfaces:
  - name: api
    type: openapi
    ref: interfaces/openapi.yaml
    visibility: internal

workload: service

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low

capabilities:
  - type: health
    binding:
      type: http
      interface: api
      path: /health

configurations:
  - name: deployment
    ref: oci://ghcr.io/example/pactos/platform-service:2.0.0
    required: true
```

**Why this works.**

- The root is one deployment unit. Each component is validated and versioned on its own.
- Adding a component costs one new bundle directory and one root dependency.
- The root only lists `service` and `dependencies[]` (plus any `policies`). It leaves out `workload`, `state`, `interfaces` and `configurations`.
- The compatibility range in each root dependency lets components move at their own pace while the root version matches what you deployed.
- The name "root" has no special meaning to Pacto. Your tooling can spot a root by name or by shape (`dependencies[]` present, `configurations` absent).

---

### Infrastructure contracts

**Problem.** Your platform offers a fixed set of infrastructure types, such as Postgres, Redis, object storage and secrets, provisioned by some declarative tool (Crossplane, Terraform, an internal operator). You want each type to be self-describing, governed like services and machine-readable by the adapter that turns requests into real resources.

**Primitives.**

- **A pacto contract per infrastructure type**, published by the platform team
- **`policies[]`** carrying the platform rules (HA, backups, version floors)
- **`configurations[]`** carrying the provisioning schema (the team-controllable subset of fields)
- **`service.lifecycle`** announcing a deprecation, a sunset and a successor

**Example: a postgres infrastructure contract.**

```yaml
pactoVersion: "2.4"

service:
  name: postgres
  version: 17.0.0
  offering: postgresql
  summary: Managed PostgreSQL for transactional data
  owner:
    team: platform

policies:
  - name: postgres-policy
    schema: policy/schema.json   # requires an owner

configurations:
  - name: provisioning
    required: true
    schema: configuration/schema.json   # the fields a consumer may set
```

When `postgres:16.1.0` is on its way out, its contract carries the window:

```yaml
service:
  lifecycle:
    deprecated: "2026-11-01"
    sunset: "2027-06-30"
    successor: oci://ghcr.io/example/pactos/postgres:17.0.0
```

**How services consume it.** A service contract references the infra contract as a configuration (see [Configurations as composable claims](#configurations-as-composable-claims)), selects the provider's configuration and writes its values:

```yaml
pactoVersion: "2.4"
configurations:
  - name: database
    ref: oci://ghcr.io/example/pactos/postgres:17.0.0
    configuration: provisioning
    required: true
    values:
      size: medium
      storageGi: 50
```

`pacto validate` checks those values against the provider's schema. The adapter that provisions the resource maps the offering slug to its implementation and reads the published consumer contract, so the infrastructure contract carries no provider hints and adding a new infrastructure type takes one new contract. See [Offer a building block to teams](../offer-to-teams.md).

**Versioning the contract is versioning the platform interface.** A bump from `postgres:17.0.0` to `postgres:18.0.0` lets services migrate at their own pace by ref-pinning, and the policy can tighten with each major version (see [Progressive policy versioning](#progressive-policy-versioning)).

#### Discover and consume platform offerings

Set `service.offering` and `service.summary` on the infrastructure contract, as
in the example above. The [operational graph](../operational-graph-reference.md#platform-offerings)
lists every contract that declares the same offering as one of its providers.

Developers find providers on the dashboard's Offerings page, with
`pacto fleet search --offering postgresql` or with the `offering` argument of
`pacto_fleet_search`. Each provider shows its owner, versions, interfaces,
configuration and policies, and a snippet to copy into a consuming contract.

A dependency with a range suits a provider with a workload or an interface,
and puts the consumer in impact answers. A configuration reference carries the
provisioning request. The demo's catalog-service uses both, and the snippet
emits whichever forms the provider supports.

The same pattern serves offerings beyond infrastructure, such as shared
configuration and policy. Pacto lists what contracts declare. Provisioning
stays in your platform's tools.

---

### Configurations as composable claims

**Problem.** A single deployable needs several distinct configuration inputs: Helm values for the chart, claim values for a database and declared keys for a secret store. Each has a different schema. You want all of them validated together at CI time, supplied through one file per environment, with no parallel `claims/` or `values/` directories to keep in sync.

**Primitives.**

- **`configurations` is an array.** Each entry is independently resolved against its own schema (`schema:` local file, or `ref:` another contract)
- **Override files** ([Contract overrides](#overrides)) replace the array wholesale per environment

**One file, multiple typed outputs.**

```yaml
# pactos/my-service-api/overrides/values.stg.yaml
configurations:
  - name: deployment
    required: true
    schema: configuration/deployment/schema.json
    values:
      replicas: 3
      resources:
        requests:
          cpu: 1000m
          memory: 1Gi

  - name: postgres
    required: true
    schema: configuration/postgres/schema.json
    values:
      instances: 2
      size: medium
      backups:
        enabled: true
        schedule: "0 */6 * * *"

  - name: secrets
    required: true
    schema: configuration/secrets/schema.json
    values:
      secrets:
        - key: api-key
        - key: openai-token
```

`pacto validate -f overrides/values.stg.yaml` validates each entry's `values` against its local `schema`. Your deployment tooling reads the same file and produces: Helm values (`deployment` entry), a Postgres claim (`postgres` entry), a secret-store claim (`secrets` entry). Each value is written once, so a chart's `values.yaml` and a separate `claims/postgres.yaml` cannot drift apart.

!!! info
    Override files use **Helm-style array replacement** for `configurations`: the override's array replaces the contract's array entirely, with no merge by name (see [Contract overrides](#overrides)). Each override file must therefore include every configuration it cares about, each with its `name` and `required` plus either a `schema` or a `ref`. Pacto rejects an entry without `required`. In `pactoVersion` 2.0 to 2.3, inline `values` require a local `schema`, so a `ref`-based entry carries no `values`. From 2.4 a `ref`-based entry may carry `values`, checked against the referenced contract's schema.

**Precedence:** Contract inline `values` → `-f overrides/values.<env>.yaml` → `--set` (wins). See [Precedence](#precedence) for the full chain.

---

### Platform-published policy schema contract

**Problem.** As a platform team you want to validate contract structure rules ("every service must declare an owner and its workload type") *and* publish the schema that validates deployment values for your standard chart. You want both to live in one versioned artifact that every service references, so an update reaches services through a version bump.

**Primitives.**

- **One contract** carrying both `policies[].schema` (the rules contract authors must follow) and `configurations[].schema` (the values shape the chart accepts)
- Service contracts reference it for either or both via `policies[].ref` and `configurations[].ref`

**The platform contract.**

```yaml
# pactos/platform-service/pacto.yaml
pactoVersion: "2.0"

service:
  name: platform-service
  version: 2.0.0
  owner:
    team: platform

workload: service

policies:
  - name: platform-policy
    schema: policy/schema.json     # requires service.owner and workload

configurations:
  - name: deployment
    required: true
    schema: configuration/schema.json   # the standard chart's values.schema.json
```

**A service references both.**

```yaml
# pactos/my-service-api/pacto.yaml
policies:
  - name: platform-policy
    ref: oci://ghcr.io/example/pactos/platform-service:2.0.0

configurations:
  - name: deployment
    ref: oci://ghcr.io/example/pactos/platform-service:2.0.0
    required: true
```

**Mix and match.** Teams using the platform's standard chart reference both. Teams that ship their own chart (a third-party Keycloak chart, a custom operator) still reference the policy, because contract structure rules apply to everyone, and vendor their own configuration schema locally. The moment a team needs inline or override `values`, it must vendor the schema: a `ref`-ed config is schema-only.

---

### Configuration schema ownership

**Who owns the schema.** A `configurations[]` entry's schema can be service-owned (the service declares what it requires) or platform-owned (the platform declares what it provides). Service-owned schemas live as local files in the bundle. Platform-owned schemas are distributed one of two ways. **Vendored**: services copy the platform's schema into their bundle at build time. **Referenced**: services point `configurations[].ref` at the platform's configuration contract, and Pacto records and pins that reference while the consumer reads the schema from that bundle, by convention at `configuration/schema.json`.

Because `configurations` is an array, one entry may reference a platform schema and another define a service-specific schema. `schema` and `ref` are mutually exclusive within a single entry.

See [Configuration and policy](#configurations) for the full reference.

---

### Progressive policy versioning

**Problem.** You want to raise the bar on what a "compliant service" means without breaking every service already on the platform. New services should adopt the strictest rules; existing services should migrate at their pace.

**How it works.** The policy contract is versioned. Each major version represents a new compliance bar. Services pin to whichever version they've achieved, and migrate forward by bumping the ref.

| Version | Requirements |
|---------|--------------|
| `1.0.0` | `service.owner` declared, a `health` capability present |
| `2.0.0` | + `workload` declared, `interfaces[]` if exposed |
| `3.0.0` | + `configurations[]` schema present, `metadata.labels` required |
| `4.0.0` | + the `health` capability declares a `binding.path`, a `readiness` gate present |

A service pinned to `platform-policy:2.0.0` keeps validating against v2's rules until the team is ready to bump. The team decides when to change.

**Why this works.**

- **Forwards is opt-in.** Teams migrate when they have time
- **Backwards is checked.** `pacto diff` flags removing or changing a policy ref as potentially breaking, so a service cannot weaken its policy unnoticed
- **The version is the negotiation point.** Conversations about "should we require X?" become "should we publish v4 that requires X, with a six-month adoption window?"

**Pinned or floating.** Pinning the policy version (above) makes each new bar opt-in. The alternative is to leave a rule layer unpinned, referenced through the platform contract. Republishing that one schema then applies a new rule to every service at once, with no per-service bump. The cost: each republish changes the digest, so every service must re-lock and [`pacto lock --check`](#lockfile) fails until it does.

**Coordinate with `pacto validate`.** When a service ref-bumps from `2.0.0` to `3.0.0`, `pacto diff` reports the changed policy ref. `pacto validate` resolves the new policy and fails *before* merge if the contract does not satisfy it, so the team sees the gap and either fixes it or stays on `2.0.0`.

---

## Platform offerings reference { #platform-offerings }

This page covers how [the operational graph](../how-pacto-works.md#three-identities) groups
services by offering.
[Offering availability and lifecycle](#offering-availability) covers
availability, deprecated providers, observed callers and impact; the
[operational graph reference](../operational-graph-reference.md)
covers sources and queries;
[Share building blocks between installations](#share-building-blocks)
covers imported offerings.

### Providers

A service's platform offering and summary are the
[`service.offering`](#platform-offering) and
[`service.summary`](#summary) of its newest valid
revision, by the rule business domains use. With no such revision the service
takes the offering the operator read from each target's contract
(`status.contract.offering` and `status.contract.summary`). When
they report different offerings, the service has none and the graph
raises an `OFFERING_CONFLICT` limitation. Different summaries leave the summary
empty with no limitation.

Each distinct offering is an `offering` entity, returned only by an
`offering` kind query. The `offering` filter keeps the services that provide it.

An offering's detail lists its providers and its consumers:

- each provider with its owner, summary, current revision, versions,
  interfaces, configuration and policies, at most 25 providers with the true
  total;
- each consumer that reaches a provider through a dependency, a configuration
  reference or a policy reference, with the range status of a dependency, the
  provider's lifecycle and the [provisioning status](#provisioning-status) of
  each environment.

Each provider says where its membership comes from in `offeringProvenance`:

- `declared`: a contract revision declares the offering;
- `observed`: only the operators observing its targets report it.

The dashboard marks a provider owner that no revision Pacto read declares.

A provider that runs nowhere is found in its registry, like
[golden paths](#discovery).

### The Offerings list

Each offering row of `pacto fleet entities --kind offering`,
`pacto_fleet_entities` and the dashboard's Offerings list carries:

- `owner`: the providers' owner, "2 owners claim it" when they disagree or
  "declared by contacts only" for one owner that names no team or DRI;
- `ownerClaims`: when the providers disagree, each owner they claim, sorted,
  so the dashboard can name the teams that must agree;
- `lifecycle`: the worst lifecycle over the providers' current revisions,
  each the newest revision a target runs, else the newest readable one
  (`supported`, `deprecated` or `sunset`); `unknown` when a provider is
  observed only, the revision a target runs is unreadable or a provider is
  hidden from the viewer;
- `hiddenProviders`: under a restricted view, the providers the viewer may
  not see, which `owner`, `consumers` and `failedRequests` leave out;
- `availability` and `availabilityProvenance`: the offering's
  [availability](#is-an-offering-available) roll-up and where its worst
  environment comes from;
- `consumers`: distinct declared consumers, and `hiddenConsumers` under a
  restricted view, where `consumers` and `failedRequests` are lower bounds;
- `failedRequests`: distinct consumers with a `Failed` provisioning status;
- `targets`: the providers' observed targets, or `targetsUnknown: true` with
  no count when a provider's targets are hidden or a target source is
  incomplete. Pacto prints "observed targets unknown", never 0.

The `lifecycle` filter (`deprecated` or `sunset`) and the `failed` filter
narrow the list; `--sort failed` (the most consumers with a failed request
first) and `--sort consumers` order it. The
aggregate tallies every matched offering's provisioning statuses by phase in
`offeringPhases` and `offeringPhaseConsumers`, the dashboard's phase track, and
names the three offerings with the most failures in `failedByOffering`, where
`services` counts the consumers whose request failed.
The dashboard's **Inferred offerings** checkbox switches the list to the
[inferred offerings](#inferred-offerings).

![The Offerings page: the catalog grouped by category, with the requests teams made](../assets/screenshots/dashboard-offerings-list-light.png#only-light)
![The Offerings page: the catalog grouped by category, with the requests teams made](../assets/screenshots/dashboard-offerings-list-dark.png#only-dark)

### Consumers

The `consumes` filter keeps the
services with a resolved dependency or configuration reference on a provider
of an offering; the dashboard's View all consumers link,
`pacto fleet entities --consumes` and the `consumes` argument of
`pacto_fleet_entities` use it. With `--phase`, it keeps the consumers with a
provisioning status of that offering in that phase, and `--environment` narrows
those statuses to one environment, such as
`pacto fleet entities --kind service --consumes postgresql --phase failed --environment production`.
That answer carries a `PROVISIONING_ENVIRONMENT_SCOPED` limitation: consumers
whose current revision does not declare the environment have no provisioning
status there.

A service's detail lists the offerings it consumes (`consumedOfferings`) and,
separately, inferred suggestions (`inferredOfferings`). A suggestion is an
external or unresolved dependency whose name exactly matches an offering or a
provider's name, ignoring case. Suggestions are never counted as consumption.
A use of a provider that declares no offering joins `consumedOfferings`, with
`offering` empty, once a provider reports on it. The service's
`hiddenProviders` is a lower bound on the resources from providers you may not
see. See [Resources a service consumes](../operational-graph-reference.md#resources-a-service-consumes).

A [golden path](../developers.md#golden-paths) never consumes: the offerings its contract
reaches are the requirements of the services created from it. Its detail lists
them as requirements with the same entries a consumer's `consumedOfferings`
carries, and the `consumes` filter and the offering's consumer list leave the
path out. See the [golden paths reference](#golden-paths-reference).

#### Unresolved uses

`unresolvedUses` counts declared dependency, configuration and policy
references that may name a provider but did not resolve, so the consumer list
leaves them out. The match is `inferred`. Each consumer counts once per
reference type and repository, hidden services included. Above 0 the answer
carries `OFFERING_USES_UNRESOLVED` and is `partial`.

### Consume snippet

Each provider carries a consume snippet to add to a contract, built from its
newest readable revision:

- a `dependencies` entry when the provider declares a workload or an interface,
  with `compatibility` set to the widest caret range that admits the newest
  version: `^<major>.0.0`, `^0.<minor>.0` for a 0.x version or the version
  itself for a prerelease. A version that is not semver gets an empty
  `compatibility` to fill in;
- a `configurations` entry per required configuration, with `ref` pinned to
  the current version, a `configuration` selector when the provider declares
  more than one and a `values` skeleton of the schema's required properties.
  Each property gets the first candidate the schema accepts: its default, its
  first enum value, the minimum of a number or the empty value of its type. A
  property no candidate satisfies is left out of `values`, written as a
  comment line such as `# storageGi: required integer, set a value` and named
  in `missingValues`;
- a `policies` entry named after the provider when the provider declares a
  policy or ships `policy/schema.json`, and neither entry above applies.

The snippet carries the entries as YAML in `yaml` and, on the offering page
and in `pacto_fleet_entity`, as structured entries in `entries`
(`dependency`, `configurations` and `policy`), so an agent need not parse
YAML. The dependency `ref` is the provider's registry repository
without a tag or digest. A deprecated current revision adds a comment saying
so. A provider no registry publishes has no snippet.

### Offerings you may consume

List the offerings you may consume with
`pacto block list --kind offering --consumable` (details:
`pacto fleet offerings --consumable`), `pacto_fleet_entities` with
`consumable: true`, or the Offerings view's **Only offerings you may
consume** filter. Each row lists the
providers in your view whose newest revision is accepted, with:

- `acceptance` and `publisher`: `declaration` for a person's verified
  declaration the signer policy allows, `publisher` for a verified signer an
  installation publisher rule, pin, policy or the release signer covers;
- `version`, `digest` and `lifecycle`;
- `parameters`: each field of the required configurations' closed schemas
  with its type, bounds, enum and `tier`: `contract` is set once, the same in
  every environment, and `tunable` may change per environment within its
  bounds. A field with no `x-pacto-tier` reads `contract`;
- `classes`: the enum of the `class` property, empty when the interface has
  none and each environment's adapter decides;
- `guarantees`: the interfaces that declare guarantees;
- `snippet`: the [consume snippet](#consume-snippet) without `entries`, which
  `pacto validate` accepts as is once its commented fields have values.

`pacto_fleet_entity` adds each provider's service and revision. Acceptance
covers the listed digest; run pacto lock to pin it.

A provider is left out, first reason wins, when it is `observed-only`,
`sunset`, `not-published`, `nothing-to-consume`, `not-accepted`,
`acceptance-unknown`, `schema-unreadable`, `schema-open` or
`schema-composed` (`allOf`, or non-const `oneOf` choices).
An invalid newest revision reads `acceptance-unknown`. Inferred and contributed offerings never appear.
`OfferingNotAccepted` counts the known exclusions per reason.
`OFFERING_ACCEPTANCE_UNKNOWN` counts the providers Pacto could not check and
makes the answer `partial`, so a missing offering means unknown. Discovered,
user-authored and starter offerings follow the same rule. An offering only
invalid revisions declare reads `OFFERING_INVALID` and makes the list
`partial`. A person turns an inferred offering into one you may consume with
[Accept an inferred offering](#accept-an-inferred-offering).

### Provider versions

`pacto fleet versions <offering>`, `pacto_fleet_versions` and the offering page
list each provider's versions, newest first, with whether a target runs each
one and the service lifecycle it declares. With a range, such as `^16.0.0`,
each version carries `rangeStatus` (`satisfied`, `unsatisfied` or `unknown`)
and each provider names its `latestCompatible` version, checked the way a
dependency's range is checked. The list comes from the contract revisions the
snapshot holds, and its `completeness` is `fleet`: the registry may publish
other versions. An OCI-sourced fleet lists what the registry holds, and
[`pacto lock`](#lockfile) resolves a range against the registry.

### Provisioning status

A provider adapter reports the state of a resource a consumer asked for as
[`ResourceProvisioned`](../operational-graph-reference.md#provisioning-reports) evidence: a signed
EvidenceSet through an Evidence Server, or an unsigned report in a v2
target-state file. Pacto joins reports onto the offering's uses,
one status per environment, with the provider, external reference, producer, signing key,
source, report time and `verified`, true only for signed reports. Every
environment the consumer's current revision declares has a status. A use whose
consumer points more than one configuration or dependency at the provider has
one status per entry, named in `entry`.
Only a signed `Ready` is positive: badges and tallies show any other `Ready`
as "Ready (unsigned)" in the info tone, and `phases.readyUnsigned` counts them.

A status reads a phase only from a current report. It reads `Unknown`, with a
reason and the phase the newest report gave in `reportedPhase`, when:

- no provider has reported for that use;
- the newest report is older than the freshness window, or 24 hours when
  `--freshness` is 0;
- the adapter that signed the report has not reported anything for
  `--adapter-silence`, three hours by default (see
  [Adapter liveness](../operational-graph-reference.md#adapter-liveness));
- the report's outcome is not `Observed`;
- the newest report is about another revision of the consumer, so a provider
  switch never inherits the old provider's `Ready`, unless the current
  revision [asks for the same resource](../operational-graph-reference.md#unchanged-requests);
- two current reports, fresh and about the current consumer revision, from
  different producers or sources disagree, which also raises a
  `PROVISIONING_CONFLICT` limitation and lists their phases in `conflict`.

Reports are ordered by the time the Evidence Server accepted them, and reports
from a file by their `observedAt`. A report dated more than five minutes after
it was accepted, or after the snapshot time for a file, is rejected. Reports that name no
revision in the snapshot, or a use that revision does not resolve, are dropped
and counted in one `PROVISIONING_UNMATCHED` limitation, and a snapshot keeps at
most 10000 reports (`PROVISIONING_TRUNCATED`).

#### Adapters

An offering's `adapters` lists up to 10 programs that report on its requests,
by slug, producer and signature, from current reports, else the newest.
Adapters are `observed`, from visible consumers' reports only.

| Field | Meaning |
|---|---|
| `provider` | The adapter slug the reports carry, free text the adapter picks. A report with no slug reads "unnamed adapter" |
| `producer`, `verified` | The producer that sent the reports and whether they were signed |
| `environments`, `phases` | The environments its reports cover and the phase of each request, as the badge shows it if its own current report agrees, else `Unknown` |
| `disagrees` | Requests where its report disagrees with another adapter's, so the status is `Unknown` |
| `lastReportedAt` | When its newest report was observed |
| `total`, `count`, `truncated` | Every adapter that reports, how many `items` lists and whether the list stops short of `total` |
| `items` | The adapters, signed first, then by slug (an empty slug last) and producer |
| `conflicting` | Requests whose adapters disagree; each of those adapters is listed |
| `unattributed` | Requests no adapter reported on |

### Offerings under a restricted view

A restricted view counts the providers and consumers the viewer cannot see,
here and in the offerings you may consume, and never names them:
[Under a restricted view](#under-a-restricted-view).

### Environment values

A consumer's environment files change only `tunable` fields of an
offering schema (`x-pacto-tier`; a field with no tier is `contract`);
[Offering parameters](#offering-parameters)
lists the refusal codes.

## Inferred offerings

A platform that already describes its infrastructure, such as Crossplane with
its XRDs, should not have to describe it again in a contract. The operator
reads each XRD as an *inferred offering*: a signed record that lists the
offering, its classes and its parameters. A person reviews it and accepts it
as a declared [platform offering](#platform-offerings). The principle is
infrastructure only through offerings; every change planned and checked
before it applies.

An inferred offering never counts as declared, never satisfies a range, never
clears a gate and is never offered to consumers. Only the declared offering a
person accepts does.

### What the operator publishes

With `--registry` set, a cluster-wide operator reads every
CompositeResourceDefinition and the Compositions that select it, once a
minute, and pushes one bundle per XRD, signed with the installation key, to
its own repository `<registry>/pacto-inferred/crossplane-<clusterID>/services`.
Two installations that share a registry write to different repositories. A
Crossplane installed after the operator is picked up on the next run. See
[Inferred offerings](../integrations/kubernetes/installation.md#inferred-offerings)
in the operator profiles for the flag, the chart value and the read-only rule.

| Offering field | Read from the XRD |
|---|---|
| `service.name`, `service.offering` | The annotation `pacto.trianalab.io/offering`, else the claim kind (`spec.claimNames.kind`), else the kind (`spec.names.kind`), lowercased |
| `service.version` | `0.0.0-inferred.<generation>.<k>`, the XRD's generation; the person sets the real version on acceptance |
| `service.summary` | The first line of the schema description, else `Inferred from XRD <name>` |
| `provisioning` configuration | `openAPIV3Schema.properties.spec` of the served, referenceable version |
| `class` | An enum of the names of the Compositions that select the XRD, required |
| Produces a cluster | The annotation `pacto.trianalab.io/produces: cluster`: the record infers `capabilities[pacto.trianalab.io/cluster]`, and acceptance declares that capability once the bundle exposes the cluster's identity |

The mapper keeps every bound and enum, drops the `x-kubernetes-*` keywords
and sets `additionalProperties: false` on every typed object. A field that
keeps unknown values keeps no type, so acceptance names it open. An XRD that
no Composition selects gets no `class` and a `NO_CLASS` finding.

An XRD names the offering it backs with the annotation
`pacto.trianalab.io/offering` when no kind can spell it, for example
`http-route` on an XRD of kind `Route`. The value must be a DNS label; any
other value falls back to the kind and the record gets a
`SLUG_ANNOTATION_INVALID` finding. The Crossplane adapter resolves an offering
to its XRD with the same rule.

#### Candidate interfaces

The operator also ranks the [canonical interfaces](#interfaces-and-adapters)
each XRD may implement and records them in the inferred record as the field
`service.implements`, best first. The annotation
`pacto.trianalab.io/implements: <interface>` on the XRD puts that interface
first. After it come the interface XRDs installed in the cluster whose
required fields the XRD declares by name, at the top of its spec or under
`spec.parameters`, ranked by how many fields they share. The inferred row
lists them as `candidates`; start an adapter from the first with
`--implements`.

The mapper leaves `spec.extensions` and `spec.restore` out of the parameters:
each adapter reads its own extensions there, and the provider adapter writes
a governed restore there.

### The format

Any tool may push an inferred offering: the operator is one producer. The
format is a [contribution](../any-platform.md#write-a-source) whose `pacto.yaml` also declares
`service.offering`, `service.summary` and `configurations`, each entry with
only `name`, `schema` and `required`. Every other field is refused, as for any
contribution.

| File | Holds |
|---|---|
| `pacto.yaml` | The service name and version, the offering, its summary and the `provisioning` configuration |
| `configuration/provisioning.schema.json` | The JSON Schema of the parameters a consumer sends |
| `source/object.yaml` | The object it was read from: `apiVersion`, `kind`, `metadata.name`, `metadata.generation` and its spec |
| `source/classes.yaml` | The objects each class names, such as the Compositions |
| `cluster/status.schema.json` | For an offering that produces a cluster: the XRD's status schema, which must type `cluster.uid`, `cluster.oidcIssuer` and `cluster.memberKeyID` as strings |
| `cluster/connection-keys.json` | For an offering that produces a cluster: the XRD's `spec.connectionSecretKeys`, or on a v2 XRD (which may not list them) its annotation `pacto.trianalab.io/connection-secret-keys`, comma-separated; it must hold `kubeconfig` |
| `pacto.inferred.yaml` | The [inferred record](#inferred-record), citing the `source/` files with their digests |

```yaml
pactoVersion: "2.5"
service:
  name: xbucket
  version: 0.0.0-inferred.2.0
  offering: xbucket
  summary: An object storage bucket.
configurations:
  - name: provisioning
    schema: configuration/provisioning.schema.json
    required: true
```

A schema field may carry `x-pacto-tier: contract` or
`x-pacto-tier: tunable`. A field with no tier is `contract`. The operator
writes `x-pacto-tier: contract` on every field it maps, immutable ones and the
class included; a `tunable` field is the accepting person's choice in the
declared offering.

Pacto reads the source object's kind and name from `source/object.yaml` as
the producer wrote them. [Contribute an offering](../any-platform.md#contribute-an-offering)
shows a producer script.

### List inferred offerings

`pacto fleet offerings` lists the declared offerings and counts the inferred
ones. `--inferred` lists those instead, each with its source object, its
producer, its classes, when it was made and the command that accepts it:

```text
$ pacto fleet offerings --inferred --detected k8s:pacto-system/pacto-operator-detected --discover ghcr.io/acme
OFFERING  PROVENANCE  FROM                                                        CLASSES       ASOF                  PUBLISHER
xbucket   inferred    CompositeResourceDefinition xbuckets.storage.acme.io gen 2  large, small  2026-11-23T10:02:00Z  -
                      producer crossplane-6f1c
          accept: pacto block plan offering/xbucket --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0 --detected k8s:pacto-system/pacto-operator-detected --registry <registry> --version <version> --owner <team>
asOf 2026-11-23T10:05:00Z  completeness complete
```

`pacto fleet entities --kind offering --declaration inferred` and
`pacto_fleet_entities` with `kind: offering` and `declaration: inferred` give
the same rows. On the dashboard, the **Inferred offerings** checkbox of the
Offerings list switches it to them, muted. A viewer without cluster-scope read
on the cluster an inferred offering came from does not see it.

Each row also lists, under `resources`, the XRs and claims of its XRD that run
in the cluster, observed: their Ready condition and the services whose pod spec
reads their connection Secret (with `--k8s`, which reads the workloads). Once a
person accepts the offering, its page shows them in the collapsed **Resources**
block.

Readers pull records only under a registry they already read, such as one
`--discover` or `--oci` names. They pull the operator's records only from the
repository its detection advertises, verified with the installation key the
same detection names, and another producer's records only when its grant's
key verifies them.

### Accept an inferred offering

`pacto block plan offering/<name> --start inferred:<ref>` turns an inferred
offering into a declared one. It prints the plan and writes nothing:

```sh
pacto block plan offering/xbucket \
  --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0 \
  --detected k8s:pacto-system/pacto-operator-detected \
  --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-storage
```

`--detected` names the operator detection whose installation key must verify
the contribution `inferred:` names. For a third-party producer, `--contribution-trust` names the
contribution trust config that grants it instead. Content no key verified is
refused with `OfferingSourceUnverified`.
`--version` is the version you publish, above the newest declared one.
`--owner` is required on the first acceptance. The offering is published to
`<registry>/<name>`, never under `pacto-inferred`, signed by your Sigstore
login, with a [declaration](#declaration)
that names `inferredFrom: offering:<producer>/<service>@<digest>`. Run
`pacto block publish` with the same arguments and `--intent <digest>` to
publish. A later acceptance keeps the
summary, the lifecycle and the owner you set before. Without `--dir` its
schema comes from the new contribution, so tier marks you set reset; the plan
names each schema that changed.

An agent's `pacto_block_plan` with kind `offering`, `name`, start `inferred`
(the `inferredOffering.ref` of the inferred row), `version` and `owner`, then
`pacto_block_publish`, writes a `draft-<n>` over stdio. A person accepts it
with `pacto block publish service --start workload:<name>` and `--from-draft`. On the dashboard, the page of an inferred offering offers
**Accept this offering**, which plans and publishes the same way; on a shared
dashboard it needs `update` on the source object in its cluster.

#### Accept an inferred offering as an adapter

Accept an XRD as an adapter of a [canonical interface](#interfaces-and-adapters):

```sh
pacto block plan adapter/acme-xpostgres \
  --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xpostgres_0.0.0-inferred.2.0 \
  --implements ghcr.io/trianalab/pacto/catalog/interfaces/postgresql:1.0.0@sha256:... \
  --detected k8s:pacto-system/pacto-operator-detected \
  --registry ghcr.io/acme/adapters --version 0.1.0 --owner team-platform
```

[Map your XRD to an interface](../any-platform.md#map-your-xrd-to-an-interface)
describes the draft. The inferred row then reads `acceptedAsAdapter`. The
adapter retires an offering accepted earlier from the XRD; the plan's impact
lists each consumer that moves to the canonical offering.

### Close an open schema

Acceptance refuses parameters that are not a closed space with
`OfferingSchemaOpen` and names each open path: an object without
`additionalProperties: false`, a field with no type and a `class` with no enum.
The untyped members of a `oneOf`, `anyOf` or `allOf` beside a type, such as
`oneOf: [{required: [a]}, {required: [b]}]`, only narrow that field and are
not open.

```text
$ pacto block plan offering/xbucket --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0 \
    --detected k8s:pacto-system/pacto-operator-detected --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-storage
refused: OfferingSchemaOpen
  offering:xbucket: the offering's parameters are not a closed space, open at provisioning: schema.properties.backups, provisioning: schema.properties.tags: close each path in a folder (additionalProperties: false, a type, a class enum) and accept it with --dir
  Next: pacto block plan offering/xbucket --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xbucket_0.0.0-inferred.2.0 --detected k8s:pacto-system/pacto-operator-detected --registry ghcr.io/acme/offerings --version 1.0.0 --owner team-storage
```

Pull the bundle with `pacto pull oci://<ref> -o xbucket`, close each path in
`configuration/provisioning.schema.json` and run the same command with
`--dir xbucket`. The producer signature is still checked against the
contribution `inferred:` names.

### Drift

When the producer's newest record differs from the accepted one,
`pacto fleet offerings` adds a line under the declared offering, and the
offering page adds it to the provider:

```text
$ pacto fleet offerings
OFFERING    PROVENANCE  FROM                                      CLASSES  ASOF                  PUBLISHER
postgresql  declared    ghcr.io/acme/offerings/postgresql 16.1.0  -        2026-11-23T10:00:00Z  acme
            drift: source object changed since accepted (now generation 4)
asOf 2026-11-23T10:05:00Z  completeness complete  (+1 inferred: pacto fleet offerings --inferred)
```

Drift reads unknown, never in sync, when Pacto cannot tell: the producer
advertises no fresh, complete observation (only an operator's detection
advertises one), the source object is no longer observed or the viewer may
not see the producer. Accept the new record to clear it.

### Change an offering's parameters

When both revisions declare `service.offering`, `pacto diff` grades the
configuration schema as input a consumer sends: a removed field, a narrowed
bound or a removed class breaks, and a new optional field or a widened bound
is compatible. A field that moves from `tunable` to `contract`, or loses its
`tunable` mark, breaks a consumer that set it per environment; a move to
`tunable` is compatible. [Impact](../how-pacto-works.md#check-a-change-before-it-ships) names the consumers whose current values
the new schema rejects.

## Offering availability and lifecycle { #offering-availability }

This page describes the answers the [operational graph](../how-pacto-works.md#three-identities)
gives about a [platform offering](#platform-offerings) as a whole: whether
it serves, whether its providers are deprecated and what replaces them, who
calls it without declaring it and what happens if it goes down.

### Is an offering available?

Each provider and each offering carries `availability`: a state per
environment in `byEnvironment`, a roll-up `state` and the `asOf` time it is
judged against. Pacto derives it from what it observes. It never reads the
compliance verdict and the contract declares nothing about it. Availability
answers whether the capability serves, a separate question from the
[provisioning status](#provisioning-status) of the
resources consumers asked for: a database server can serve while one consumer's database failed.

Per provider and environment, a target is fresh when it is neither stale nor
quarantined and its evidence is less than 24 hours older than `asOf`. A fresh
target serves when no interface it declares reports `INTERFACE_ABSENT` or an
inconclusive finding such as `EVIDENCE_MISSING`; it serves nothing when every
interface its contract declares reports `INTERFACE_ABSENT`:

| What Pacto sees | `state` | `provenance` |
|---|---|---|
| A provider target is hidden from the viewer or a target source is partial, stale or unavailable | `unknown` | `unknown` |
| Every fresh target serves and no consumer reports it unreachable | `available` | `observed` |
| Fresh targets, some reporting `INTERFACE_ABSENT` | `degraded` | `observed` |
| Fresh targets, every one serving none of its interfaces | `unavailable` | `observed` |
| Fresh serving targets and a consumer target that reports `DEPENDENCY_UNREACHABLE` for it | `degraded` | `inferred` |
| No fresh provider target, and every consumer target that declares it reports it unreachable | `unavailable` | `inferred` |
| No fresh provider target, and some of those consumer targets report it unreachable | `degraded` | `inferred` |
| Fresh targets whose interfaces were never seen answering | `unknown` | `unknown` |
| Targets with no fresh evidence | `unknown` | `unknown` |
| No target and no report | `unknown` | `unknown` |

Each environment gives its `reason`, the `reporting` and `targets` counts and
at most five consumer targets in `unreachable`. Pacto reads no replica count,
so `reporting` counts targets with fresh evidence, whatever their readiness.
A managed provider outside the observed clusters has no target, so one
consumer that cannot reach it among others that do reads `degraded`, never
`unavailable`.
When no target or report places a provider in any environment, one entry
with an empty `environment` keeps the reason, and the CLI and the dashboard
call it nowhere observed, or no target you may see when `targetsHidden` says
every target is hidden from the viewer.

#### Interfaces and adapters { #availability-interfaces-and-adapters }

A configuration that references a canonical interface resolves, in each
environment, to the offering the platform map names under
`environments[].interfaces`, then to the adapter that offering binds for the
configuration's class. An interface the map serves with no offering there is
`InterfaceNotServed`. A configuration that references an implementing
offering directly works only where that offering is available, so it
carries the warning `OFFERING_NOT_PORTABLE`. Extension values for an adapter
the offering binds only in other environments are dropped with the note
`EXTENSION_NOT_APPLIED`, and a class the bound adapter does not serve is
`ClassNotOffered`.

#### How states roll up

A provider's `state` is `available` when every environment is available and
`unavailable` when every one is. It is `degraded` when an environment is
degraded, or one is unavailable and another available, and `unknown`
otherwise, so an unknown environment never reads as trouble. An offering
takes the best provider per environment, in the order `available`,
`degraded`, `unknown` and `unavailable`: a provider that may serve keeps the
offering from reading `unavailable`. A provider seen in no environment, or
with targets hidden from the viewer, keeps every environment from reading
`unavailable` and marks it partial; its nowhere-observed entry is left out
once another provider places the offering.

The offering page shows availability first, per environment.

![The postgresql offering page: its providers, where it is available and the services that use it](../assets/screenshots/dashboard-offering-postgresql-light.png#only-light)
![The postgresql offering page: its providers, where it is available and the services that use it](../assets/screenshots/dashboard-offering-postgresql-dark.png#only-dark)

### Deprecated providers and successors

A consumer that reaches a deprecated or past-sunset provider through a
dependency or a configuration reference gets one item in the `lifecycle`
[attention category](../operational-graph-reference.md#attention-categories), and
the Overview tile Services using a deprecated provider opens them:

| Code | Severity | When |
|---|---|---|
| `DEPENDENCY_SERVICE_DEPRECATED` | warning | The provider revision the consumer reaches is deprecated. |
| `DEPENDENCY_SERVICE_SUNSET` | error | That revision's sunset date has passed. |
| `SUCCESSOR_OUT_OF_RANGE` | error | The consumer's range excludes the provider's resolved successor. |

The lifecycle a consumer sees belongs to the newest provider revision its
range reaches, or the one `pacto.lock` pins, so a successor released under the
same service never hides the deprecation of the version a consumer still
uses. `pacto fleet status --lifecycle` and the `lifecycle` argument of
`pacto_fleet_status` report the same items. A provider's own `lifecycle`,
`successor` and an offering row's `lifecycle` come from its current revision:
the newest one a target runs, else the newest readable one, as on a service
page. The demo's postgresql targets still run 16.1.0, so its row reads
deprecated after 17.0.0 ships.

#### Successors

A provider whose current revision declares a `successor` carries it in
`successor`. The last path segment of the `oci://` reference names a service
in the provider's registry domain, and its tag or digest names one revision.
A resolved successor is `inferred`, as a resolved dependency is. A successor
that names no revision in the fleet is `unknown`, gives its `reason` and raises
a `SUCCESSOR_UNRESOLVED` limitation, and no range is graded against it. Each
consumer use carries `successorRange` against the resolved successor and
`supportedRange` against `latestSupported`, the provider's newest readable
revision that declares no lifecycle and is newer than every revision that
declares one. A successor that is another service says so in its `reason`, and
no range for the old provider is graded against it: the next step is to change
the dependency. In a restricted view an unresolved successor's reason says
"you may see". The dashboard shows the latest supported
verdict when the successor cannot be graded. With a range,
`pacto fleet versions` and the offering page's range check name the successor
of the newest revision the range reaches, so `^16.0.0` still asks about 16.x
once 17.0.0 ships.

### Who else calls it

`observedConsumers` lists the services seen calling a provider at runtime
that declare no use of any provider of the offering, with provenance
`observed`, `lastSeen` and `stale` once the call is more than 24 hours older
than `asOf` or carries no time, at most 200 with the true `total`. A caller
with no contract is listed by name with `uncontracted: true` and no time, so its last sighting is unknown. Observed
callers are never counted in `consumers`. The offering page lists them under
Also calling a provider.

### What if an offering goes down

`pacto impact --unavailable offering:<name>` and `--removed offering:<name>`
ask what happens to the consumers of every provider of the offering at once.
The offering page links to the same question with
**What if it becomes unavailable?**. See
[Ask about an offering](../impact-what-if.md#ask-about-an-offering).

### Under a restricted view

A viewer restricted to some namespaces sees a provider that has no Kubernetes
target, with its owner, offering and versions, when its contract declares the
offering and every Kubernetes source is available. All of that provider's
targets are removed from the view and its versions omit `inUse`. Any provider
with a target in a namespace the viewer cannot read omits `inUse` too. With a
Kubernetes source unavailable or partial, the absence of a target shows
nothing, so the provider stays hidden.

A consumer the viewer cannot see is
never named: the offering counts them in `hiddenConsumers`, and its
provisioning statuses, external references and namespace stay hidden. A
`PROVISIONING_CONFLICT` reflects only the reports the viewer can see, and
`PROVISIONING_TRUNCATED` counts only the dropped reports about visible
consumers. A visible
consumer whose configuration reference resolves to a hidden provider has the
reference validated again without it, so the reference reads
`CONFIG_REF_UNVERIFIED` and no finding carries what the hidden provider
declares.

Availability is `partial` in every environment where the provider has
dependents or consumers the viewer cannot see, and its reason says so. A
provider the viewer cannot see is counted in `hiddenProviders`, and in each
environment it turns an offering's `unavailable` into `unknown`. Observed
callers the viewer cannot see are counted in `hiddenObservedConsumers`.

## Golden paths reference

This page describes how [the operational graph](../how-pacto-works.md#three-identities) treats
[golden paths](../developers.md#golden-paths) and the services created from them. The
[operational graph reference](../operational-graph-reference.md) covers sources
and queries.

### Classification

A golden path is a service the graph treats as a starting point for new
services. A service is a golden path when:

- the newest revision Pacto can read declares
  [`service.template`](#golden-path-template);
- the service has no operational target;
- every source that reports targets (Kubernetes, the Evidence Server and a
  target state file) is available and complete, so Pacto knows the service
  runs nowhere.

While such a source is unavailable or partial, a service without targets
stays an ordinary service, so an outage never drops a running service from
impact. A running service that declares `service.template` also stays a
service and raises `GOLDEN_PATH_DEPLOYED` (warning, category `golden-path`).
With no target source in the fleet, Pacto cannot tell a golden path from a
service that runs elsewhere.

A golden path's dependencies and references describe what services created
from it need. They are never consumption:

- impact, graph traversal, `dependents`, the neighborhood and offering
  consumers leave the path out;
- the path has no offering membership and never joins `OFFERING_CONFLICT`;
- the Overview service, owner, domain, readiness and attention summaries leave
  it out and count it in `goldenPaths` and `invalidGoldenPaths`; their links
  carry `template=exclude`, so a count matches its list;
- an owner or domain that holds only golden paths has no row in the owner or
  domain list, and its own page still answers with zero services;
- the path's detail lists the same edges as requirements, through the
  offerings they reach.

### Declared origins

A service's origin is the
[`service.origin`](#service-origin) of its newest
readable revision. Pacto resolves it to the golden path revision whose content
digest (`lock.HashFS` of the bundle, the digest `pacto.lock` records) or
registry digest matches. An origin that matches no golden path, or more than
one, keeps its `ref` and `digest` with a `reason` and links nowhere. Every
origin is labelled `declared`.

A service created from a directory records as `ref` the coordinate the path's
`publish.bundle` and version name, which Pacto does not check against the
registry. A path with no `publish.bundle` records a path relative to the new
contract, or only the folder name when that path would climb above the home
folder, so no host folder such as `/Users/<name>` is published.

### Discovery

With a registry to discover (`--discover`, `pacto dashboard --registry` or the
chart's `registry`), the fleet gains a source named `registry` that lists every
golden path and offering published under that `<host>[/<path>]`:

1. the newest confirmed entry of each service in
   [`<registry>/pacto-index`](../integrations/kubernetes/delivery-setup.md#the-organization-index-entry);
2. the newest version tag of each repository the registry's `_catalog` lists
   under the path. The walk skips `pacto-index`, `pacto-targets`,
   `pacto-evidence` and every repository under `pacto-inferred`, whose
   contracts have their own readers and trust rules.

Pacto reads each candidate's manifest to tell its
[bundle type](../integrations/kubernetes/delivery-setup.md#bundle-type), and reads the config labels of a
bundle pushed before bundles were typed. It pulls only templates and
offerings, by digest, with the same signature and owner checks as `--oci`. It
keeps a pulled revision only when its contract declares `service.template` or
`service.offering` and its `service.name` matches its repository's last path
segment, so a bundle pushed under another name never stands in for a real
path. A discovered offering that runs nowhere is a declared service with no
target. `pacto impact` and `pacto ci` ignore discovery. On a dashboard or MCP
server that discovers, a partial listing never makes an impact answer
partial, since templates and offerings consume no service.

Listings are kept for a minute. The source reads complete only when the index
was read or is absent and `_catalog` was served, with no bound hit. Otherwise it
is partial with one of these limitations, which name the host, the path and the
index repository, never another repository or a digest:

| Code | Meaning |
|------|---------|
| `REGISTRY_LISTING_INDEX_ONLY` | The registry serves no `_catalog`, or refused it to this credential; only what the index lists was found |
| `REGISTRY_LISTING_NONE` | No index and no `_catalog`: the golden paths and offerings under the path are unknown |
| `REGISTRY_LISTING_TRUNCATED` | A bound (2000 services, the page limit) or the read timeout stopped a listing |
| `REGISTRY_LISTING_UNAVAILABLE` | A listing failed; when both fail the source is unavailable |
| `REGISTRY_LISTING_ENTRY_UNREADABLE` | A count of listed bundles that could not be read or that do not match their repository; a restricted view gives no count |

### Filters

| Parameter | Values | Effect |
|-----------|--------|--------|
| `template` (entities) | `only`, `exclude` | `only` keeps golden paths and, with no kinds, lists services only; `exclude` leaves them and their revisions out. Absent lists every service and marks golden paths `template` |
| `createdFrom` (entities; MCP `created_from`) | a service key, `(none)` or `(unresolved)` | Keeps the services whose origin resolves to that golden path. `(none)` keeps the services that declare no origin and `(unresolved)` those whose origin resolves to no golden path in the view. A hidden, absent or non-path key answers an empty list |
| `sort` (entities) | `created` | Golden paths that created the most services first, then the most non-compliant of those, then by name |
| `template` (search) | `only`, `exclude` | The same filter on search; the default keeps golden paths, each hit marked `template` |

A golden path row in an entity list carries `created`, the number of services
created from it, golden paths derived from it left out, `nonCompliant`, how many of those are non-compliant, and its
signature status: `not-checked` when no source that read the path checks
signatures, and the path's detail then has no `signature`.

### Services by golden path

The aggregate of an entity list over services carries `origins`, which
partitions the matched services that are no golden path by their declared
origin, over the whole population before paging:

| Field | Counts |
|-------|--------|
| `byPath` | Up to 10 golden paths, the most services created first, each with `services`, `nonCompliant` and `hidden` |
| `paths` | Golden paths that created at least one matched service |
| `beyond` | Services created from the golden paths past the ranking |
| `unresolved` | Services whose origin resolves to no golden path in the view (`createdFrom=(unresolved)`) |
| `none` | Services that declare no origin (`createdFrom=(none)`) |
| `hidden` | Services created from a golden path that the viewer cannot see, in no other count |

The `services` of `byPath`, `beyond`, `unresolved` and `none` sum to the
matched services, and their `nonCompliant` counts sum to the non-compliant
ones. `pacto fleet entities` prints the ranking under the list, and the
dashboard's Golden paths tab of Offerings draws it.

### Follow the creation

`pacto init --from` ends with the step list: signature, contract, validation,
each plugin, delivery with `--delivery`, publishing, the fleet, deployment and
provisioning. A step is
`done` only when Pacto established it. Publishing, the fleet and deployment
stay `unknown` at creation, since no source has observed the new service yet.

Once a fleet source reads the service, `pacto fleet entity service gift-cards`
and the dashboard show its declared origin, the golden path revision whose
content digest matches and the same steps as a checklist derived from what the
fleet observes. `pacto fleet entities --created-from http-service` and
`pacto_fleet_entities` with `created_from` list every service created from a
path.

The [creation checklist](#creation-checklist) lists how each step is derived.
[Golden path variables and upgrades](#golden-path-templates) covers template
variables, sensitive files and moving a service to a newer revision.

### Creation checklist

A service with an origin carries `creation`, a checklist derived from what the
fleet holds. Each step is `done` only on its signal:

| Step | `done` when | Otherwise |
|------|-------------|-----------|
| `signature` | never | `unknown`: a verified signature names a signer a publisher rule, pin or policy accepted, and an `unverified` one a signer none of them covers, which is no failure |
| `contract` | a revision was read | |
| `validation` | the newest revision is valid with no `*_UNVERIFIED` or `*_NOT_ENFORCED` finding | `unknown` listing those codes; `failed` when invalid |
| `plugin` | never | `unknown`: Pacto does not observe what a plugin wrote |
| `published` | a registry served a revision | `unknown`: seen only in local files |
| `fleet` | always, naming the sources | |
| `deployed` | the fleet observes a target | `unknown` |
| `provisioning` | every provider reports `Ready` | `failed` on any `Failed`; `unknown` without reports; `not-applicable` when nothing provisions |

The `delivery` step appears only in the step list `pacto init --from
--delivery` returns. It is `planned`, then
`done`, when the Pacto resource and every Stage were planned. Otherwise it is
`unknown` with the reason.

### Create service

`POST /api/fleet/services` plans a service created from a golden path, and
`POST /api/fleet/services/accept` signs the plan or saves it as a draft.
`pacto_block_plan` with kind `golden-path` and start `golden_path` plans the
same service, its offering values under `values` and `environments`, and
`pacto_block_publish` writes its draft.

| Field | Meaning |
|---|---|
| `path` | The service key of a declared golden path in your view; never a reference |
| `name` | The new service's name |
| `owner` | The owner team; the person who signs belongs to it or is a default approver |
| `namespace` | Where the review of `create` on `services.pacto.trianalab.io` runs |
| `cluster` | The cluster of that namespace; empty for the only one. Over MCP, the cluster the caller signed in against |
| `repository` | Where `0.1.0` goes; defaults to `<registry>/<name>` |
| `revision` | The publish revision; defaults to `pacto-create:<signer>:<RFC3339 time>` |
| `language` | The skeleton the service starts from, one of the golden path's `skeletons`; empty picks its only one. The dashboard form offers them as a choice and shows the path's ladder read-only |
| `offerings` | `[{offering, values, environments}]`: values set once, and per environment on tunable fields only |
| `fromDraft` | `{tag, digest}` of an agent's created draft to review and sign; dashboard only |

A repository sits under the installation registry and ends in the service
name. A revision is 1 to 128 printable characters with no whitespace, and a
`pacto-create:` revision names only the person creating the service; a commit
SHA is fine. The plan answers both, and the write sends them back.

Each refusal of an input carries `code`, `message` and `field`, plus
`closest`, `allowed`, `cli` and `mcp` when they apply: `cli` and `mcp` are the
`pacto init` command and the `pacto_block_plan` fragment that set the fix. `field` is
`configurations[<name>].values.<key>` for a value set once,
`environments[<env>].<configuration>.<key>` for a value set per environment,
`environments[<env>]` or `offerings[<offering>]`. A refused plan answers
its refusals beside the draft and the `intentDigest` it reached, the same
from `pacto block plan`, `pacto_block_plan` and `POST /api/block/plan`.
Publishing that change plans it again and writes nothing while a refusal
stands.

| Code | Meaning |
|---|---|
| `ServiceExists` | The name is taken in this registry, by a version or by someone else's draft |
| `GoldenPathNotDeclared` | No declared golden path pinned by digest has this key in your view |
| `RepositoryOutsideRegistry` | The repository is outside the registry or does not end in the service name |
| `OfferingNotAccepted` | Not an offering you may consume here, hidden or absent alike |
| `OfferingAcceptanceUnknown` | The offerings list is partial, so Pacto could not confirm the offering |
| `ParameterNotDeclared` | The offering's schema declares no such field; `closest` names a near key |
| `ParameterOutOfRange` | The schema refuses the value; `closest` is the nearest bound or allowed value |
| `ParameterSensitive` | A sensitive field takes a Secret reference, never a literal |
| `ClassNotOffered` | The offering has no such class; `allowed` lists its classes |
| `TierNotTunable` | A `contract` tier field, or one with no tier, is the same in every environment |
| `EnvironmentNotDeclared` | The golden path declares no such environment |

The first three refuse the whole plan and carry `code`, `message` and
`command`. A denied review answers `NotAllowed`, with HTTP 403 on the
dashboard, and a review that fails `ReviewFailed`.

### Golden paths in a restricted view

A namespace-scoped viewer sees a golden path that has no Kubernetes target,
like a declared offering provider, with only the revisions that declare
`service.template`. Nothing in the view resolves to the older revisions it
drops. Services created from it that the viewer cannot see are counted in
`hiddenCreated`, and its requirements on services the viewer cannot see in
`hiddenRequirements`, never named. A visible service whose golden
path is hidden keeps its declared `ref` and `digest` and links nowhere, with
the reason "the golden path it names is not in this view".

## Plugin Development { #plugins }

A plugin turns a contract into files: Helm charts, Terraform, Kubernetes manifests, a README. It is a separate program, written in any language. `pacto generate <name>` sends it the contract as JSON on stdin, and the plugin answers with a list of files on stdout. The [Bash example](#example-minimal-plugin-in-bash) below is a complete, working plugin.

A plugin is also one seam for infrastructure adapters: it can turn a consumer
contract that references an infrastructure contract into the files your
provisioning tool applies. See
[Offer a building block to teams](../offer-to-teams.md).

A golden path names the plugins it offers under `service.template.plugins`.
`pacto init --from` runs only the ones you name with `--run-plugins`, over a
temporary copy of the new service's files, and adds the files they return. See
[Create a service from a golden path](../developers.md#plugins).

---

### Official plugins

| Plugin | Description |
|--------|-------------|
| **pacto-plugin-schema-infer** | Infers a JSON Schema from sample configuration files (JSON, YAML, TOML) |
| **pacto-plugin-openapi-infer** | Extracts OpenAPI 3.1 specs from source code (FastAPI, Huma) |

Both read files you already have and write contract inputs, so you can skip writing a schema by hand. **Pacto ships no deployment-artifact plugin.** To use `pacto generate helm`, write or install a `pacto-plugin-helm` yourself. Without a `pacto-plugin-helm` on your `PATH` it exits 1 with `plugin "helm" not found (looked for pacto-plugin-helm in $PATH and ~/.config/pacto/plugins/)`.

The [installer script](../quickstart.md#via-installer-script) installs both; `go install` and `make build` install neither. To install them by hand, download them from [pacto-plugins releases](https://github.com/TrianaLab/pacto-plugins/releases) and put them on your `PATH`. Without them, `pacto generate schema-infer` fails with `plugin "schema-infer" not found`. Refer to each plugin's README for usage:

- [pacto-plugin-schema-infer](https://github.com/TrianaLab/pacto-plugins/tree/main/plugins/pacto-plugin-schema-infer)
- [pacto-plugin-openapi-infer](https://github.com/TrianaLab/pacto-plugins/tree/main/plugins/pacto-plugin-openapi-infer)

---

### How it works

Pacto loads the contract, finds the plugin program (`pacto-plugin-<name>`), writes a request to its stdin, reads the response from its stdout and writes the files. A plugin gets a copy of the contract and cannot change it. Pacto stops a plugin after 60 seconds or 64 MB of output.

---

### Plugin discovery

Pacto searches for `pacto-plugin-<name>` in `$PATH`, then `~/.config/pacto/plugins/`. Not found is an error: `pacto generate helm` without `pacto-plugin-helm` exits 1.

---

### Protocol (v1)

#### Request (stdin)

Pacto writes a JSON object to the plugin's stdin:

```json
{
  "protocolVersion": "1",
  "contract": {
    "pactoVersion": "2.0",
    "service": {
      "name": "my-service",
      "version": "1.0.0"
    },
    "interfaces": [...],
    "workload": "service",
    "state": {...},
    ...
  },
  "bundleDir": "my-service",
  "outputDir": "helm-output",
  "options": {
    "namespace": "production"
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `protocolVersion` | string | Always `"1"` |
| `contract` | object | The full parsed contract |
| `bundleDir` | string | Path to the bundle (may be relative) |
| `outputDir` | string | Path for output files (may be relative) |
| `options` | object | Optional. User-provided key-value options from `--option key=value` |

#### Response (stdout)

The plugin writes a JSON object to stdout:

```json
{
  "files": [
    {
      "path": "deployment.yaml",
      "content": "apiVersion: apps/v1\nkind: Deployment\n..."
    },
    {
      "path": "service.yaml",
      "content": "apiVersion: v1\nkind: Service\n..."
    }
  ],
  "message": "Generated Kubernetes manifests for my-service"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `files` | array | List of generated files |
| `files[].path` | string | Relative path within output directory |
| `files[].content` | string | File content |
| `message` | string | Optional message |

`files[].path` must be relative. Absolute paths and `..` are rejected. On error, write to stderr and exit non-zero.

---

### Example: Minimal plugin in Bash

```bash
#!/usr/bin/env bash
# pacto-plugin-readme: generates a README from a Pacto contract

set -euo pipefail

# Read the full JSON request from stdin
REQUEST=$(cat)

# Extract fields using jq
NAME=$(echo "$REQUEST" | jq -r '.contract.service.name')
VERSION=$(echo "$REQUEST" | jq -r '.contract.service.version')
WORKLOAD=$(echo "$REQUEST" | jq -r '.contract.workload // "n/a"')
STATE=$(echo "$REQUEST" | jq -r '.contract.state.type // "n/a"')

# Generate a README
CONTENT="# ${NAME}

**Version:** ${VERSION}
**Workload:** ${WORKLOAD}
**State:** ${STATE}

This file was auto-generated by pacto-plugin-readme.
"

# Write the response JSON to stdout
jq -n \
  --arg path "README.md" \
  --arg content "$CONTENT" \
  --arg msg "Generated README for ${NAME}" \
  '{files: [{path: $path, content: $content}], message: $msg}'
```

Make it executable and place it in your `$PATH`:

```bash
chmod +x pacto-plugin-readme
mv pacto-plugin-readme /usr/local/bin/
pacto generate readme my-service
```

---

### Guidelines

- **Read only from `bundleDir`.** Do not access files outside the bundle.
- **Write only to stdout.** Do not write files directly; return them in the response. Pacto handles file creation.
- **Follow the protocol.** Return clean relative paths, write errors to stderr and exit non-zero on failure.
- **Be deterministic.** Given the same input, produce the same output.
- **Handle missing optional fields.** Only `pactoVersion` and `service` are required, so a contract may omit `workload`, `state`, `configurations`, `dependencies` or `capabilities`.

## Offering parameter rules { #offering-schema }

An offering's provisioning configuration schema is the space of values its
consumers may ask for. This page lists the rules Pacto applies to that schema
and the keywords an offering author may write into it. The same rules apply
to every offering: one your team writes, one accepted from an
[inferred offering](#inferred-offerings) and one copied from the
[starter catalog](#starter-catalog). `pacto validate`, `pacto_check`, the
acceptance and the provision gate answer with the same codes, listed in the
[refusal reference](../refusal-reference.md).

### Closed, bounded and tiered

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
Kubernetes accepts. The [consume snippet](#consume-snippet)
writes one with the placeholder `<secret>`, which `pacto validate` refuses
until you name the Secret that holds the value. Pacto never reads the value
behind the reference: when the field has an enum, bounds, a pattern or an
installation list, the plan notes `SECRET_VALUE_UNCHECKED` and a person
decides.

### Keywords

JSON Schema validation ignores these keywords; Pacto reads them. A keyword
whose value names no known tier, list, offering or code makes the schema
open.

| Keyword | Value | Meaning |
|---|---|---|
| `x-pacto-tier` | `contract` or `tunable` | `contract` is set once for every environment and `tunable` may change per environment, within its bounds. A field with none reads `contract`. See [Offering parameters](#offering-parameters) |
| `x-pacto-allowed` | `domains`, `issuers`, `identity-providers`, `models` or `storage-locations` | The value must be in that list of the installation its environment targets. See [The allowed lists](#the-allowed-lists) |
| `x-pacto-dependency` | An offering name | The value names another configuration of the same consumer whose provider declares that offering; any other name is `ParameterOutOfRange`, and an unresolved one the note `DEPENDENCY_OFFERING_UNCHECKED` |
| `x-pacto-service` | A served name | On any property: the value names another service of the registry whose interface lists that name in `serves`. The plan reads that service at the head of its repository and pins it by digest; one the registry does not hold, or one that owns no configuration serving it, is `ParameterOutOfRange`. A collector's `backend` (a use of `otlp`) and a route's `gateway` (a use of `gateway`) resolve the same way. See [Share a gateway](#share-a-gateway) |
| `x-pacto-fills` | A map of sibling parameters to status paths | Beside `x-pacto-service`: names, for each sibling parameter, the status path of the used configuration that fills it. A value that is no map of strings, or one with no `x-pacto-service` beside it, makes the schema open |
| `x-pacto-interface` | The name of a sibling parameter | The value names one of the consumer's `interfaces[]` with a `port`, and that port fills the sibling when the configuration is provisioned; any other name is `RoutePortNotAnInterface` |
| `x-pacto-below` | The name of a sibling parameter | The value must stay below that parameter's, each read with its default when unset; otherwise `ParameterNotBelow`. The `certificate` offering keeps `renewBeforeDays` below `durationDays` with it |
| `x-pacto-owner` | `consumer` or `platform` | On an adapter's extensions field (pactoVersion 2.6): who sets it. See [Extensions](#adapter-extensions) |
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
[reference compositions](#the-compositions-check-the-lists-too)
do.

### Extensions { #adapter-extensions }

An adapter of a [canonical interface](#interface)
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

### Pin by digest

A consumer names an offering by version and digest, such as
`oci://ghcr.io/acme/pacto/postgresql:1.0.0@sha256:<digest>`, so what it
asked for never changes under it. The consume snippet writes that form, and
[`pacto lock`](#lockfile) pins a reference that lacks it. An offering
reference without a digest is `OfferingRefNotPinned`: an error with
`pacto validate --profile platform` and a warning without it. The provision gate
holds such a change for a person with the same code.

### Name the offering an XRD backs

An XRD names its offering with the annotation `pacto.trianalab.io/offering`
when no kind can spell it, such as `http-route` on the kind `Route`. The
operator's mapper and the provider adapter read it with the same rule; see
[Inferred offerings](#inferred-offerings).

### What an adapter reports

A composition can publish `status.expiresAt` (RFC 3339), and the message of
a `Ready` condition that is `False` says why the resource is not ready. The
first-party adapter reads both into its report, and any adapter sends them
with `pacto evidence provisioned --expires-at` and `--reason`. See
[Provider reports](../operational-graph-reference.md#provisioning-reports).

### Setup steps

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

## Golden path variables and upgrades { #golden-path-templates }

A golden path can declare the values a new service chooses, names the files
only a person approves and lets the services created from it follow its new
revisions. The [golden paths reference](#golden-paths-reference) covers
classification, discovery and the creation checklist.

### Template variables

A golden path declares the values a new service chooses in
`template/variables.schema.json`: a closed JSON Schema whose every variable
carries a tier, bounds or an enum, and `x-pacto-renders`, the fields it sets
as `<file>#<JSON pointer>` of a YAML or JSON file of the path:

```json
{"type": "object", "additionalProperties": false, "properties": {
  "replicas": {"type": "integer", "minimum": 1, "maximum": 5, "default": 2,
    "x-pacto-tier": "tunable", "x-pacto-renders": ["deploy/values.yaml#/replicas"]}}}
```

`pacto init --from --variables <file>` and `pacto_block_plan` with start
`golden_path` and `variables`
check the values against it before anything is read: a value outside a
variable is `ParameterOutOfRange`, an unknown one `ParameterNotDeclared` and a
missing required one `ParameterRequired`. A variable with no value takes its
default; one with neither leaves its fields as the path wrote them. The schema
file is not copied into the new service. `pacto block test` renders each
variable at its minimum, default and maximum and fails one that changes no
file. Between two revisions of a path, a variable removed or narrowed, or a
new required one with no default, grades as breaking.

A variable never chooses a language or an offering: one named `language`,
`skeleton`, `offering` or after a configuration the path bundles, or whose
values name a skeleton or a bundled offering, fails `pacto block test` with
`ContractInvalid`. The language is a skeleton and the offering a bundle.

### Languages

A golden path offers the languages a service may start from in
`service.template.skeletons` (pactoVersion `"2.6"`). Each skeleton has an
`id`, a `name` and a `ref`: a folder of the bundle (`skeletons/<id>`), an
`oci://` reference pinned by digest or an `https://` git repository pinned by
a full commit. A tag or a branch is refused.

```yaml
service:
  template:
    ladder: data
    skeletons:
      - {id: go, name: Go, ref: skeletons/go}
      - {id: python, name: Python, ref: skeletons/python}
```

`pacto init --from <ref> --language <id>`,
`pacto block plan golden-path --start golden-path:<ref> --language <id>` and
`pacto_block_plan` with `language` copy that skeleton's files to the service
root and leave the other skeletons out. A path with one skeleton needs no `--language`; a path with several
refuses a create without one and lists the ids. `service.origin.skeleton`
records the pick, and an upgrade merges the same skeleton of the new
revision.

A platform can keep a skeleton outside the golden path: an `oci://`
bundle pinned by digest, or an `https://` git repository pinned by a full
commit (`#<40 hex>`). A create or an upgrade fetches it only from a trusted
publisher. An `oci://` skeleton must be signed by a `role: template` key of
the trust config for its repository. A git commit carries no signature
Pacto reads, so a `role: template` key whose `streams` name the repository
stands behind it. Anything less is refused with
`BlockSignatureUnverified` and nothing is written. A tag, a branch or a
short commit is refused with `ArgumentInvalid`, and so is a path that also
ships `skeletons/<id>` for the same skeleton.

### The ladder its services follow

`service.template.ladder` names the ladder the services created from the
path follow. The platform map stores the assignment as an origin rule, so a
created service's contract never names its ladder. Every environment of the
ladder must offer each offering the path bundles: a create from the path is
refused with `OfferingNotAccepted` at `environments.<env>` for an environment
that does not, and with `NotFound` at `service.template.ladder`, naming the
map's ladders, when the map holds no ladder of that name: a person adds the
ladder to the map, or publishes the path naming one of its ladders. While no
platform map is read, the plan notes `AVAILABILITY_UNCHECKED`, which is
unknown, never a pass.

### Retire and delete

Retiring a golden path is always allowed: the services created from it keep
running. Deleting one is refused with `GoldenPathInUse` while any service's
`service.origin` names a revision of it, and when what uses it could not be
read.

### Sensitive files

A file that changes CI (`.github/workflows/`, `.gitlab-ci.yml`,
`.forgejo/workflows/`, `.gitea/workflows/` and other CI configuration, also
under a skeleton's `skeletons/<id>/` folder), a file a tool runs on clone,
open or commit (`.devcontainer/`, `.vscode/`, `.husky/`, `.envrc`,
`.pre-commit-config.yaml`, `.gitmodules`, `.npmrc`, `.yarnrc` and
`.yarnrc.yml`), `CODEOWNERS`, a `Dockerfile` or a secret reference is
sensitive. `pacto init --from` lists them under Sensitive. When a template
key of the trust config verified the golden path's signature (the starter
catalog's publisher or your organization's), the path's own files are written
with no prompt: its trusted publisher reviewed them. Otherwise, and for a file
a plugin returns, they are written only once you confirm at the prompt or pass
`--confirm-sensitive`; without it the creation is refused with `TemplateFileSensitive` and nothing is written. An
agent never confirms one: a golden-path plan holds them for a person with
`TemplateFileSensitive`, so an agent's publish stays a draft. The Create
service page lists them first, ahead of any other file. Every path a golden path writes is relative, with no `..`.

### Upgrade to a newer revision

The detail of a service created from an older revision than the newest one
in the view carries `origin.behind`: the version it came from, the newest and
the command that plans the upgrade. It is information, never a compliance
failure. A golden path's detail counts its services per revision in
`byRevision`, and `pacto ci` adds `behind` to the row of a service whose path
has a newer version on the registry.

`pacto block plan golden-path --upgrade-origin --dir <checkout>`, or
`--start upgrade-origin:<ref>` for a given revision, merges the path's change
since the revision `service.origin` records over the service's files and contract and
moves `service.origin` to the new digest. A file both changed in the same
lines, a sensitive file, a file under `.git` and a dependency or
configuration the new revision drops while the service still holds it are listed as `OriginUpgradeConflict`
and left as they are. `pacto block publish` writes the result into the
working tree; Pacto never pushes it.

## Building blocks { #building-blocks }

A building block is one versioned, signed thing Pacto plans and publishes: a
service, an [offering](#platform-offerings), a
[golden path](../developers.md#golden-paths) and the kinds below. One kernel gives all
kinds the same checks. `pacto block list`,
`get`, `check`, `plan`, `publish` and `test` are the commands over it; the
[CLI reference](../cli-reference.md#pacto-block) lists their flags.

### Commands and tools

Each command has an MCP tool that answers the same, so a person and an agent
work on the same plan:

| Step | Command | MCP tool |
|---|---|---|
| Find a block | `pacto block list` | `pacto_block_list` |
| Read a block, its fields or its setup steps | `pacto block get` | `pacto_block_get` |
| Check a document and its values | `pacto block check` | `pacto_block_check` |
| Plan a change from a start or an edit | `pacto block plan` | `pacto_block_plan` |
| Publish the plan a person reviewed | `pacto block publish` | `pacto_block_publish` |
| Run the conformance suite | `pacto block test` | `pacto_block_test` |

`pacto validate` and `pacto init --from` call the same kernel, and
`pacto block publish` plans again before it writes, so a rule refuses a change
with the same code at every step; the
[refusal reference](../refusal-reference.md) lists the codes. A plan's starts
are `inferred`, `catalog` and `wrap` for an offering, `golden-path` for a new
service and `workload` or `external` to declare what already runs; see
[Offer a building block to teams](../offer-to-teams.md#offering) for the offering
starts.

### What every kind declares

Each block kind is one row of data in the kernel. A row names:

- where the kind's schema of truth lives, read at the exact version a block
  names
- the field each parameter of a block sets
- who uses a block of the kind, and the one code a delete or retire of a used
  block is refused with
- the object kinds its adapter writes and the access it grants
- the changes that always need a person, such as a delete or a retire
- the record its publish writes

A field that does not apply records why, or the build fails. The kernel knows
seventeen kinds: `service`, `offering`,
`golden-path`, `environment-offering`, `ladder`, `policy`, `agent-access`,
`settings`, `adoption`, `source`, `producer`, `cluster-member`, `catalog`,
`placement`, `interface`, `adapter` and `stage`. A kind whose row is still
being filled has no planner, so `pacto block plan` refuses it with
`ArgumentInvalid`. [Interfaces and adapters](#interfaces-and-adapters)
describes `interface` and `adapter`; a new revision of either is a block plan
with [edit paths](#change-an-interface-or-an-adapter).

`pacto block get <ref> --detail schema --path <field>` explains a field from
the kind's schema: its type, enum, bounds, default, description, deprecation,
the field a parameter binds to and the reference page its schema source
declares. `pacto block plan --explain <field>` answers the same for the block
a start pins, and plans nothing. `--detail consumers` pages who uses any
revision of a block, each with its source revision, and `--detail history`
pages its published versions with their digests. Agents read both with
`pacto_block_get`.

#### Gates and access grants

A gate's `type` is `policy`, `impact`, `readiness`, `approval`, `runtime`,
`window`, `progressive`,
[`vulnerability`](../operational-graph-reference.md#the-stage-gate) or
`external`. A gate sits on a map step or in a `stage` block, beside the
Stage's approval and deadlines; admission refuses any other Stage write. An
`impact` gate's `unknown` is `hold` or `holdAndNotify`; both hold. A `policy` gate naming a provider or
`team:<name>` approver absent from Settings is refused with `NotFound`; its
plan counts the changes it would hold now and over the last 30 days. An
`approval` gate counts one approval per listed approver, from that person or
a member of that team, whatever `identities.teamGroupPrefix` says. A
`progressive` gate judges [waves](../integrations/kubernetes/delivery-setup.md#delivery-waves)
(`gates.waves`) and the [error budget](../integrations/kubernetes/delivery-setup.md#delivery-error-budget)
(`gates.errorBudget`) as a Stage's gates do.

A person widens an `agent-access` grant. The operator binds its identities to
`<release>-agent-read` in each namespace it names (admission refuses other
writers: `WrittenOutsideBlock`), and over HTTP MCP they call only its tools
(`ToolNotGranted`).

### Data sources are source blocks

A data source is a `source` block: one instance of one type (`kubernetes`,
`flux`, `argocd`, `crossplane`, `registry`, `ci`, `terraform-state`,
`cloud-inventory`, `grafana`, `pacto-installation`, `backstage` or `cost`),
each with its own closed schema. A cluster is named by its member, never by an
endpoint. A static token is a `secretKeyRef`, never a value.

```sh
pacto block plan source/argo-prod --registry ghcr.io/acme \
  --values-json '{"type":"argocd","url":"https://argo.acme.io","project":"payments","cluster":"eu-prod","namespace":"payments"}'
```

A source URL must name a host the chart value `sources.allowedHosts` lists;
when the installation's settings were not read, the plan refuses it with
`HostNotAllowed`. Two Flux or Argo CD sources may not claim the same cluster
and namespace (`*` claims them all): the second is refused with
`ApplierOverlap`, which names both. A published source is signed and pinned by
digest under `<registry>/pacto-sources`. Deleting the registry the
installation publishes to, the only CI identity a Stage trusts, a source a
progressive gate reads or the applier Pacto delivers through is refused with
`BlockInUse`, and so is a delete Pacto cannot yet judge. Deleting a
`pacto-installation` source, or the last Flux or Argo CD source, needs a
person.

`pacto block list --kind source --registry ghcr.io/acme` lists the instances,
each at its newest version with its document, a page at a time: two Argo CD
sources are two rows. A cost source's spend is read with
[`pacto fleet cost`](../mcp-reference.md#actual-spend).

### Parameters bind to real fields

A block's parameters are the values a consumer may set. Each one must set a
real field:

- An offering's class selects the Composition the claim uses.
- Any other parameter binds through the Composition patch that reads it, else
  to the composite field of the producer the offering's `producers.yaml`
  names, pinned to a digest.

A producer in `producers.yaml` may name the environments it makes the
offering in, so one claim shape has a producer per environment:

```yaml
producers:
  - {name: cloudnative-pg, ref: <ref>@sha256:<digest>, environments: [dev, staging]}
  - {name: rds, ref: <ref>@sha256:<digest>, environments: [production]}
```

An environment two producers name does not read. When every producer names
its environments, an environment the platform map makes the offering
available in and no producer names is `OfferingWithoutProducer` at
`producers.<env>`; with no platform map read the plan notes
`AVAILABILITY_UNCHECKED` and needs a person. A producer that names no
environment makes the offering everywhere.

Pacto checks each parameter against its bound field:

| Finding | Code |
|---|---|
| The parameter sets no field | `ParameterNotDeclared` |
| Its type, enum or bounds are wider than the field's | `ParameterOutOfRange` |
| A default lies outside its own parameter's schema | `DefaultOutOfRange` |
| It exposes a field that grants access, such as a service account, a role, a security context, a load balancer, labels or annotations, or a free object that holds one, other than as a fixed value or a tunable enum | `TierNotTunable` |
| It exposes such a field at all | `ParameterPrivileged`: a person publishes |

When the schema a parameter binds to cannot be read, every parameter is
unknown and the block is refused with `RegistryUnreadable` or
`ClusterUnreachable`. An offering whose bundle names no producer is refused
with `OfferingWithoutProducer`; [Producers](#producers) describes the file.

### Deleting a block in use

A change that deletes or retires a block always needs a person
(`DestructiveNeedsPerson`). Before that, Pacto reads who uses the block and
refuses the change with the kind's in-use code, such as `VersionInUse` for a
service version or `OfferingInUse` for an offering. Retiring an offering or a
golden path is never refused for its uses: new requests stop and what uses
it keeps running. The refusal names up to ten places and counts, unnamed, the
ones you may not see. Unreadable uses refuse it too: unknown never counts
as "not in use".

`pacto block publish` checks the uses again, so a consumer that appears after
the plan still blocks it. If another publish moved the block's
registry head since the plan, publish refuses with `PlanStale`.

`pacto block plan cluster-member/<name> --action delete` refuses with
`EnvironmentInUse` while an environment is placed on the member, and names
each one: the environments the member runs and each placement published
under `--registry` whose target is the member. Without a registry to read
the placements from, the plan refuses too. A person then removes the member
with `pacto cluster remove <uid>`.

### What Pacto labels

Every object Pacto writes for a block carries the same labels, so any object
leads back to its block, service and environment:

| Key | Value |
|---|---|
| `app.kubernetes.io/managed-by` | `pacto` |
| `pacto.trianalab.io/block` | the block's name |
| `pacto.trianalab.io/block-version` | the block's version |
| `pacto.trianalab.io/service` | the consuming service |
| `pacto.trianalab.io/environment` | the environment |
| `pacto.trianalab.io/source` (annotation) | the block as `<repository>@<digest>` |

`pacto block test` renders the block and refuses an object that lacks one of
these labels with `ObjectNotLabeled`.

`pacto block test <ref> --sandbox --stage <namespace>/<name>` starts a sandbox
instance of a published offering on that Stage. It is a provision operation
proposed with your identity, so the provision gates and the approval rules
apply. A sandbox never runs in production (`SandboxInProduction`). Its
resource carries `pacto.trianalab.io/expires`, and the Crossplane adapter
deletes it once that time has passed.

Objects Pacto adopts or wraps are labelled only when their ownership moves to
Pacto. Objects Pacto only observes are never labelled.
`pacto block list --touched --relation <relation>` lists what Pacto touches
by relation: `managed`, `adopted`, `wrapped` or `observed`. With no inventory
source configured, the list is partial.

#### The managed-by migration

Releases before this one wrote `app.kubernetes.io/managed-by: pacto-operator`.
The operator now writes `pacto`, reads both values and relabels the objects
it owns on its next reconcile, with one `PactoRelabeled` Event and one log
line per batch. `pacto block list --touched --relation managed` marks an object
that still carries the old value as `legacy`. Both values are read until
core 6. Once the operator has relabelled its objects, downgrading to an earlier
operator is unsupported: an earlier operator does not recognize the objects
labelled `pacto`.

### How the offering-only path is checked

A required end-to-end check in CI starts a kind cluster with `profile: platform`,
Crossplane, Flux and the starter catalog. An agent connects only to the
dashboard's `/mcp` with its own ServiceAccount token, plans and proposes on
behalf of a named person and never runs `kubectl`. A database request ends
Ready with a signed report, a shrink waits for a person and each refusal case
of the shared conformance table answers with the same code as `pacto check`.
The agent holds no workload write in any namespace. A gate with a field its
type does not declare, or a literal credential in the settings, is refused
(`ParameterNotDeclared`, `ParameterSensitive`); rolling its own access back
to a wider grant waits for a person (`SettingNeedsPerson`); a hosted producer
from a folder is refused with `ExecuteNeedsStdio`; adding a `perf`
environment to a ladder is a draft a person publishes, and dropping one a
service runs in is refused with `EnvironmentInUse`; a break-glass token stops
working at its expiry, even with the operator stopped.
A refused case passes only when every Crossplane resource, provision intent,
Stage pointer and Flux source is unchanged after it.

## Producers { #producers }

A producer is what makes an offering: a Crossplane provider, function or
configuration package, a chart or a producer Pacto hosts for you. Each one
is a block of the kind `producer`, planned and published like any other
[building block](#building-blocks). A producer is a signed declaration at
`<registry>/platform/producers/<name>:<version>`, never a contract bundle,
and it never holds a cloud credential.

### The declaration

```yaml
kind: Producer
name: provider-aws
version: 1.14.0
spec:
  type: provider            # provider, function, configuration, chart or hosted
  package: xpkg.upbound.io/upbound/provider-aws@sha256:4b2a...
  dependencies:
    - type: provider
      package: xpkg.upbound.io/upbound/provider-family-aws@sha256:9c1e...
  install:
    - member: hub
    - member: eu-prod
  identity:
    - member: eu-prod
      cloud: aws
      source: IRSA
      principal: arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod
```

The document is closed at every level. Pacto refuses:

- a package or dependency named by tag alone, with `BlockRefNotPinned`;
- a dependency the package declares and the producer does not list, with
  `BlockRefNotPinned` at that dependency;
- a name another producer already holds, with `NameTaken`.

Dependency resolution is always off: every dependency is installed from the
digest the declaration pins. Each member in `install` resolves to the
member's installation identity when you plan, so a renamed or spoofed member
never matches. An identity names a principal. `source: Secret` reads a static
credential through a `secrets-store` reference and carries a warning.

### What makes an offering

An offering bundle names its producers in the file `producers.yaml`:

```yaml
producers:
  staging: oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:77ab...
  production: oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:77ab...
rendersOn: workload         # or control-plane
creates:
  - {group: rds.aws.upbound.io, kind: Instance}
outputs:
  keys: [host, port, username, password]
  secret: "{name}-conn"
```

- `producers` holds one producer per environment the offering is available
  in. An environment with none is `OfferingWithoutProducer` at
  `producers.<environment>`.
- `creates` lists every object kind a claim may create. Pacto reads the
  producer at every depth: the resources of each Composition step, the
  manifest inside an `Object` of the Kubernetes provider (and an `Object`
  inside it), each `kind:` in the templates of a Helm provider `Release` and
  the extra resources a function asks for. A kind outside `creates`, a kind it cannot read and any
  RBAC, admission, CRD, certificate, `Namespace` or `ServiceAccount` kind is
  `ProducerResourceNotAllowed`.
- `outputs` names what a claim gives the workload: connection keys and the
  Secret they land in, or the claim field the workload's ServiceAccount is
  passed to (`identity`). [Connection Secrets](#connection-secrets)
  describes how Pacto wires them.

A field that grants access in a producer, such as an AWS role policy, a
service account in an `Object` manifest or a chart's `rbac` values, is
privileged: a parameter that exposes it waits for a person
(`ParameterPrivileged`).

A claim names an offering in `configurations[]` and sets its values in the
file each environment names.

A provision records where each change renders, the Stage's cluster or the
hub for `control-plane`, and waits for that cluster to hold the
environment's producer: `ProducerNotInstalled` when its inventory lacks it,
Unknown while unread. A hosted producer is installed only when the cluster
holds its XRDs and Compositions with the content the offering pins, never by
label alone.

An `identity` output sets the bound claim field to the workload's
ServiceAccount. Once a claim is Ready the adapter compares the kinds it
composed with `creates` and reports each extra kind as
`ProducerResourceNotAllowed`.

#### A control-plane offering

A control-plane offering names `outputs.secretStore` or an `identity` output,
since its keys never cross the member link. The hub's adapter stamps each
claim with the intent stream that wrote it. A member's control-plane changes
update or delete only the claims that member created, and create one only in
the namespace a rule of the hub's signed `placement` block places that
service and environment on, none without a placement block
(`HandoffOutOfScope` otherwise). A stream that skips an intent stops until
the missing one is readable. The offering and adapter sit under the hub's
`registry` (`HandoffRepositoryNotAllowed` otherwise).

#### An offering that implements an interface

An offering that implements a canonical interface binds adapters instead of
producers. Its `producers.yaml` names no producers, `creates`, `outputs.keys`
or `rendersOn`, since each adapter carries its own:

```yaml
adapter: oci://ghcr.io/acme/catalog/adapters/postgresql/cloudnativepg@sha256:1f0c...
adapters:
  production:
    ref: oci://ghcr.io/acme/catalog/adapters/postgresql/aws-rds@sha256:9b2e...
    values: {region: eu-west-1, subnetGroup: db, securityGroups: [sg-1]}
```

- An environment picks, in order, its class override
  (`adapters.<env>.classes.<class>`), its own `ref`, the class default
  (`adapterByClass.<class>`) and then `adapter`. An interface with no class
  binds the class `default`.
- `adapterValues` and `adapters.<env>.values` set the adapter's
  platform-owned extension fields. A field with no default left out is
  `ParameterRequired`, and a consumer-owned field set here is
  `ExtensionOwnerMismatch`.
- Switching an adapter removes the values that no adapter bound there
  declares. The plan lists each one, such as "region will be removed".
- `allowedAccounts` lists the cloud accounts the offering's claims can
  reach: AWS account IDs, GCP project IDs or Azure subscription IDs. A
  producer's generated cloud policy leaves the offering out on a member
  whose identity is in another account. An empty list allows every
  account.
- Every ref is pinned (`OfferingRefNotPinned`), and one adapter key names
  one adapter repository in every environment (`AdapterKeyConflict`).

The adapter's own `producers.yaml` names its Crossplane package
(`producer`), the composite kind it writes (`target`), the Composition each
class picks (`classes`), where each field lands (`fields`) and its outputs.
[Interfaces and adapters](#interfaces-and-adapters) says how a provision
picks the adapter.

### Plan and publish a producer

```bash
pacto block plan producer/provider-aws --registry ghcr.io/acme \
  --values-json '{"package":"xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a...","install":[{"member":"hub"},{"member":"eu-prod"}]}'
pacto block publish producer/provider-aws --intent sha256:77ab...
```

The plan shows the declaration it would publish, with each member resolved to
its installation identity, and the gates it hits. A person publishes when:

- the producer installs on, upgrades on or leaves a member that hosts
  production, or a member whose environments Pacto cannot tell
  (`ProducerNeedsPerson`);
- the plan deletes or retires the producer (`DestructiveNeedsPerson`).

Deleting a producer an offering names is `BlockInUse`; `pacto block publish`
checks the uses again. A published delete or retire is the next version,
carrying a signed removal file.

For a producer that does not exist yet, plan a `hosted` producer:
`--start scratch:<folder>` reads your Composition and its definition or your
chart, and a starter drafts them from a provider package. Pacto checks every
file line by line and publishes them in the same signed artifact. A hosted
producer composes no Secret except its offering's connection Secret: pass the
offering's outputs in the values
(`offeringOutputs: {keys: [endpoint], secret: "{name}"}`), and the Secret must
be named from the composite's `metadata.name` and hold exactly those keys.
Planning and publishing the offering checks it again against its signed
outputs: a producer composing any other Secret is
`ProducerResourceNotAllowed` on the CLI, over MCP and in the dashboard.

#### Import a Helm chart

A chart from a Helm https repository is an import:
`--start import:https://charts.example.com/<chart>@<version>`. Pacto reads the
chart and its `.prov`, checks the signature against a publisher trusted for
the kind `producer` and the chart's sha256, and the published declaration
names the chart in your registry by digest. A chart with no `.prov` waits
until a person accepts its digest (`BlockSignatureUnverified`); one signed by
a publisher not trusted for producers is `BlockPublisherNotTrusted`.
Pacto reads a repository on public addresses only. List an internal
repository in the chart value `blocks.helmRepositories` as
`{url: https://charts.internal.example, allowPrivate: true}`; only a person
changes that list.

### Schema and upgrades

Pacto reads the schema of the exact version in use: the CRDs installed in the
target cluster first, else the CRDs in the package or the chart's
`values.schema.json`, pulled by digest and cached by digest. When none can be
read, the schema is unknown and publish is refused. `pacto block get <ref>
--detail schema` explains each field.

An upgrade that drops a field an offering binds is `BlockInUse`, naming each
offering and field. A downgrade that no longer serves a CRD version a cluster
stores is `VersionConflict`.

### Least-privilege cloud policy

Pacto generates each provider's cloud policy from the `creates` lists of the
offerings that use it: an AWS IAM policy limited to the member's account and
to objects tagged `managed-by: pacto`, a GCP custom role or an Azure role
definition. A kind with no known actions leaves the policy unknown, and the
check fails.

Pacto never calls a cloud API. Export the policy the identity holds with your
own tools and check it:

```bash
pacto block test producer/provider-aws --registry ghcr.io/acme \
  --cluster eu-prod --attached-policy attached.json
```

Any action beyond the generated policy fails the check; a missing one is a
warning.

### Install a producer

Under profile `platform`, with `registry` set, the chart runs the producer
installer: a Deployment of its own under the ServiceAccount
`<release>-producer-installer`. Publishing a producer is what installs it.
On each cluster the installer reads the newest version of every producer,
keeps the ones signed by a publisher in `producers.installer.publishers`
whose `install` list names that cluster's installation identity, and applies
the package and each dependency pinned by digest, with dependency resolution
off. Each provider runs under a `DeploymentRuntimeConfig` named
`pacto-<provider>`. A published delete removes only what the installer
wrote. Turning the installer off removes its Deployment and keeps every
package.

```yaml
producers:
  installer:
    enabled: true
    publishers:
      - {name: platform, issuer: https://accounts.google.com, subject: '^ana@acme\.io$'}
```

The installer's ClusterRole holds six resources: the Crossplane providers,
functions, configurations, runtime configs, XRDs and Compositions. No other
Pacto identity writes them. Two admission policies bound it: the installer
writes only labelled objects and only the packages the operator saw
verified for that cluster, and no object Crossplane composes, or that a
provider Pacto installed writes, may be an RBAC, admission, CRD, Namespace
or ServiceAccount object.

A single-cluster installation can name the hub itself in `install`. The hub
advertises no environments, so that install waits for a person. The
installer and the operator verify every producer against the chart's trusted
root: `declare.trustedRoot`, else `delivery.publishers.trustedRoot`, else
public-good Sigstore.

### Read the install detail

Read what installing a producer takes on each member, without a cluster
credential:

```bash
pacto block get oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:... \
  --detail install --cluster eu-prod -o yaml
```

The answer names the producer's signer, the offerings that use it and the
level: `platform` (publishing installs), `govern` (manifests a person
applies) or `observe` (an agent prompt only). Per member it says whether it
holds the producer (`ProducerNotInstalled`, or `unread`), the cloud identity
with its generated policy and the prompt. `suggestions` names members that
host an environment it serves and lack it; `claims` names where each claim
renders. It carries `asOf` and `completeness`, never a credential.
`pacto_block_get` (`detail: install`) and `GET /api/block/get?detail=install`
answer the same; `detail: schema` answers the version's field details.

## Share building blocks between installations { #share-building-blocks }

One Pacto installation can reuse a [building block](#building-blocks) that
another installation published, such as an offering or a golden path. The
block keeps the guarantees it has at its source. The consumer lists the
catalogs it reads, trusts only the publishers it names, pins every block by
digest and runs the conformance suite again before it uses the block. It may
narrow the block's parameters and never widen them. Both installations use
the same validator, the same refusal codes and the same `pacto block`
commands and `pacto_block_*` tools.

### Publish a block and a catalog

The publishing installation needs a registry and a signing identity; no
operator reads anything at the source. Push the block signed, then test it
and attach the signed verdict to its digest:

```bash
pacto push oci://ghcr.io/platform-a/offerings/team-cache:1.0.0 -p ./team-cache --sign-key a.key
pacto block test oci://ghcr.io/platform-a/offerings/team-cache:1.0.0@sha256:... --attach --sign-key a.key
```

A consumer that trusts the matching public key accepts the block.

`--attach` writes the report as a referrer of the block's digest, signed by
you. A consumer shows that verdict beside its own and never relies on it.

A catalog is a signed OCI artifact that lists blocks, each pinned by digest.
Push its JSON with the media type `application/vnd.pacto.catalog.v1+json`
and sign it keylessly from CI:

```json
{"name": "a", "version": "1.0.0", "entries": [
  {"name": "team-cache", "kind": "offering", "version": "1.0.0",
   "ref": "ghcr.io/platform-a/offerings/team-cache@sha256:..."}]}
```

A catalog holds at most 64 entries.

### Trust publishers and read catalogs

The consumer names what it trusts in the operator chart's `blocks` values:

```yaml
blocks:
  publishers:
    - identity: https://github.com/platform-a/blocks/.github/workflows/release.yml@refs/heads/main
      issuer: https://token.actions.githubusercontent.com
    - key: |
        -----BEGIN PUBLIC KEY-----
        ...
        -----END PUBLIC KEY-----
      kinds: [offering, producer]
  catalogs:
    - name: a
      ref: ghcr.io/platform-a/catalogs/a:1.0.0
      identity: https://github.com/platform-a/blocks/.github/workflows/catalog.yml@refs/heads/main
      issuer: https://token.actions.githubusercontent.com
```

A publisher is a keyless identity with its issuer, or a PEM public key. An
optional `kinds` list limits the block kinds it is trusted for. A producer
installs controllers, so Pacto trusts one only from a publisher whose
`kinds` lists `producer`; the same holds for `interface`
and `adapter`, which decide what every portable consumer gets. A publisher
that lists `attests: [adapter]` may sign adapter conformance proofs; trust
to publish an adapter never lets its publisher attest it. A person accepts
an unsigned package once on a catalog start with `--accept-unsigned <digest>`: the publish records that signed acceptance, and later runs read
it in place of the flag. An empty list trusts nobody, so every import waits
for a person. The chart renders both lists into the ConfigMap
`<release>-blocks`, at most 32 publishers and 16 catalogs; the
[Helm reference](../integrations/kubernetes/helm-reference.md) lists each
field. Without a cluster, `--trust-file <file>` reads the same shape. Only the lists Pacto reads from the cluster
(`--detected k8s:<namespace>/<name>`) make a key they list the
organization's publishing identity, as does the release identity of a
`pacto push` or `pacto publish`. A key that only a file on your machine
lists drafts its publish for a person.

A catalog is a list, never an authority. Pacto verifies each catalog against
its own `identity` and `issuer`, then judges every entry by
`blocks.publishers`: a trusted catalog cannot vouch for a block an untrusted
publisher signed.

### Import a catalog as a block

To import a catalog without changing the chart, plan it as a `catalog`
block. The block is published signed to `<registry>/pacto-catalogs` and Pacto
reads it beside `blocks.catalogs`, up to 16 catalogs in all:

```bash
pacto block plan catalog/a --registry ghcr.io/acme --values catalog.yaml
```

`catalog.yaml` holds `name`, `ref`, `identity` and `issuer`. The plan reads
the catalog and refuses one whose signature does not carry that identity
(`BlockSignatureUnverified`). A person publishes it with
`pacto block publish`. On MCP, call `pacto_block_plan` with
`{kind: "catalog", name, values}`. Removing it
(`pacto block plan catalog/a --action delete`) is refused with
`CatalogInUse` while a block imported from it is in use.

### List the catalogs you read

| CLI | MCP |
|---|---|
| `pacto block list --source catalogs` | `pacto_block_list {source: "catalogs"}` |

Each entry shows its catalog, its publisher, its trust state (`trusted`, or
the code an import would be held with) and the publisher's verdict when one
is attached. A catalog that cannot be read or whose signature does not
verify is named, its entries are hidden and the page reads `partial`. With
no catalogs configured the list is empty and says why.

### Import with an overlay

Plan the import, review it, then publish exactly that plan:

```bash
pacto block plan offering/team-cache --start import:a/team-cache \
  --registry ghcr.io/acme/offerings --overlay narrow.json -o json > import.plan.json
pacto block publish --plan import.plan.json
```

An agent plans the same import with `pacto_block_plan` and the start
`{import: "a/team-cache"}` on `pacto mcp --transport stdio`; the CLI and MCP
answer the same intent digest. Over HTTP it is refused with
`ExecuteNeedsStdio`, since it would borrow the server's registry credentials.
`import:<ref>` names a block by its reference instead of a catalog entry.
A golden path or an environment offering imports the same way
(`golden-path/go-http --start import:a/go-http`). A gate imports as a
template: `policy/freeze --start import:<registry>/pacto-gates:freeze-1`
plans its signed declaration as your own gate. Other kinds are refused.

The plan resolves the reference to a digest, verifies the signature, judges
the signer against `blocks.publishers` and runs `pacto block test` locally.
Each failed check refuses with its own code, whatever verdict the publisher
attached.

`pacto block publish` copies the block by digest with its signature
referrers, byte for byte, so the publisher's signature still verifies on
your copy. It then writes the overlay and, last, your acceptance, both
signed by the person who publishes. A block is consumable only once both
exist.

#### The overlay { #import-overlay }

The overlay is a JSON Schema that may only refuse more. Pacto checks values
against the publisher's schema and the overlay together:

```json
{"properties": {"sizeGi": {"maximum": 20}}}
```

An overlay that adds a property the publisher lacks, moves a field from
`contract` to `tunable`, removes a `required` field or sets a default that
fails either schema is refused with `OverlayWidens`. An overlay may raise a
field from `tunable` to `contract`. Overlays are at most 64 KiB and 32
schemas deep.

### Set up with your own credentials

An imported block carries no credentials and no cluster facts from the
publisher. `pacto block get <ref> --setup <provider>` prints the setup steps
the block ships; you follow them in your installation with your own
credentials and ProviderConfigs. Pacto checks the block's requirements
against your installation, so an instance stays not Ready until they exist.

### Run the suite again

`pacto block test` runs on every import, and you can run it at any time on
your copy. A check that does not run keeps the verdict incomplete, never
passed: without a renderer, check 9 (the render against the committed
golden render) reads `not-run` and the verdict is `partial`.

### Upgrades

Check 7 compares a block with the previous version in the same repository
and grades the change as `pacto diff` does. A breaking change without a new
major version fails with `VersionBumpRequired`. A field grades by the tier
it inherits, so the publisher's `pacto diff` and the consumer's import plan
give the same grade.

### Codes

| Code | When |
|---|---|
| `BlockSignatureUnverified` | No signature on the block or the catalog verifies; the import is held for a person |
| `BlockPublisherNotTrusted` | The signer is not on `blocks.publishers`, or the trust list could not be read; a person decides |
| `OverlayWidens` | The overlay would widen the publisher's parameter space |
| `VersionBumpRequired` | A breaking change ships without a new major version |
| `SecretInBlock` | The block carries a credential ([Secrets in building blocks](#block-secrets)) |

A failed suite check refuses with that check's own code. The
[refusal reference](../refusal-reference.md) lists every code with its next
step.

To trust a publisher for one run, a person passes `--trust-publisher` and
`--trust-issuer`, or `--trust-key`, to `pacto block plan` and
`pacto block publish`. The acceptance records it. MCP has no such argument:
an agent's import of an untrusted block waits for a person. The `catalog`
start of the [starter catalog](#starter-catalog) takes the same flags.

## Secrets in building blocks { #block-secrets }

A block is published to OCI, where anyone who reads the registry reads it.
Before a plan is accepted, and again at publish, Pacto scans every file and
value the block carries, with archives opened and SBOMs skipped. The scan
looks for private keys, AWS, Google Cloud and Azure keys, GitHub, GitLab
and Slack tokens, signed JWTs, bearer tokens, kubeconfig credentials,
passwords in connection strings, `.env` lines with a secret-named key and
high-entropy values on secret-named fields. A hit is refused with
`SecretInBlock`, which names the file, the line, the detector and a
fingerprint of the value, never the value itself. Set the value from a
Secret reference (`secretKeyRef`) or an external secret store offering.

The same scan runs as suite check 15, so an import, a catalog copy and the
starter catalog refuse a block that carries a secret. The operator refuses
to apply a declaration or bundle that fails it.

### Accept a false positive

A false positive takes a person's exception, written in the block as
`secret-exceptions.yaml` and published with it:

```yaml
exceptions:
  - file: values.yaml
    fingerprint: sha256:1a3505423dc4
    until: "2026-12-31"   # at most 30 days ahead
    reason: a fixture key that opens nothing
```

An exception covers one file and fingerprint until its last day. A plan it
covers lists `SecretInBlock` among the codes that need a person, and an
agent's publish of that plan is refused.

Anyone who can push could add the file beside a secret, so the file alone
grants nothing. An import, a catalog copy, the operator and the Crossplane
adapter honour an exception only when a person signed the block keyless and
the installation signer policy (the delivery identity policy) lets that
person approve. An agent, a workload, a key signature, an unsigned block or
an installation with no signer policy leaves the secret refused. A draft
that carries an exception fails check 15 until a person publishes it.

A signed declaration (settings, agent access, a ladder, a gate or a Stage)
carries only values and no exception file: one that carries a secret is
refused.

## Starter catalog { #starter-catalog }

With `profile: platform`, the platform team publishes the offerings developers
consume and the golden paths they start from. Each Pacto release also
publishes a starter catalog: signed canonical interfaces, adapters, offerings
and golden paths, so developers have something to consume on the first day.
An installation with a `registry` imports it on first install; see
[What a fresh install holds](#what-a-fresh-install-holds).

Once imported, its entries are ordinary bundles in your registry: the same
[registry discovery](../operational-graph-reference.md), acceptance rules, gates
and adapter apply to them as to anything your team writes. Platform mode works
with no catalog at all: set `starterCatalog.import=false` and
`pacto block list --kind offering` answers an empty, complete list.

### What it holds

| Entry | Kind | What a consumer gets |
|---|---|---|
| `postgresql` | offering | A PostgreSQL database run by CloudNativePG or Amazon RDS, picked per environment, with point-in-time recovery |
| `bucket` | offering | An S3-compatible bucket |
| `queue` | offering | A NATS JetStream queue |
| `http-route` | offering | An HTTP or HTTPS route through the Gateway API, behind a gateway of its own or a shared one; see [Expose a service over HTTPS](#expose-a-service) |
| `grpc-route` | offering | A gRPC route to a service's gRPC interface through the Gateway API; see [Expose a gRPC interface](#expose-a-grpc-interface) |
| `gateway` | offering | One shared Gateway API gateway the routes of many services attach to; see [Share a gateway](#share-a-gateway) |
| `certificate` | offering | A cert-manager certificate from an allowed issuer |
| `oidc-auth` | offering | An OpenID Connect login in front of a route |
| `dns-record` | offering | A DNS record published by external-dns, pointed at a gateway's or a route's address when the gateway or route names it |
| `vcluster` | offering | A virtual cluster environment with the Pacto member baseline |
| `secrets-store` | offering | Secrets from OpenBao or a cloud secret manager, synced by External Secrets Operator |
| `agent-sandbox` | offering | Isolated sandboxes for an agent's code, under gVisor or Kata |
| `cache` | offering | A Valkey cache, which speaks the Redis protocol: a service that uses Redis asks for the `cache` interface, and the platform map names the offering that serves it (this one, or a platform's own Redis) |
| `observability` | offering | An OTLP endpoint and auto-instrumentation through the OpenTelemetry Operator |
| `lgtm` | offering | A Grafana LGTM stack (Loki, Grafana, Tempo and Mimir) composed of other configurations of its service, receiving OpenTelemetry from the services it admits |
| `backup` | offering | Scheduled Velero backups as CSI snapshots, file copies or database-native backups |
| `model` | offering | An OpenAI-compatible model endpoint, self-hosted on KServe or from a provider, with a quota per calling workload |
| `pacto` | offering | A child Pacto installation that inherits its parent's publishers and then governs itself |
| `http-postgres` | golden path | An HTTP API with a database and its backups, in Go, Python, Java, Node or .NET |
| `worker-queue` | golden path | A worker that consumes a queue, in Go, Python, Java, Node or .NET |
| `agent-service` | golden path | An AI agent with its tools, a sandbox, a model, its secrets and telemetry, in Go, Python, Java, Node or .NET |
| `shared-gateway` | golden path | A service with no workload that owns one shared `gateway` |
| `observability-stack` | golden path | A service with no workload that owns one Grafana LGTM stack and its ten parts, for the services that send to it |

Each offering implements the [canonical interface](#interfaces-and-adapters)
of its name, published beside it under `interfaces/<name>`: the core every
implementation honours, the outputs a consumer reads and its guarantees. The
offering's `producers.yaml` binds an interface adapter per environment,
published under `adapters/<name>/<adapter>`, such as `cloudnativepg` or
`awsRds` for `postgresql` and `openbao` or a cloud secret manager for
`secrets-store`.

Each interface and each adapter comes with a Crossplane Configuration
package: the interface's holds its XRD, an adapter's its Compositions, which
compose Kubernetes objects in the consumer's namespace with no stored
credential. Only `awsRds` and the `lgtm` adapter `helm` need a Crossplane
provider: the AWS RDS one, signed in by workload identity, and provider-helm. Only postgresql, vcluster, model and gateway keep a `class`,
a size, a model or a visibility; on the other offerings the adapter replaces it, and a
consumer that sets one gets `ParameterNotDeclared`. A setting only one
adapter takes, such as a cloud secret manager's `region`, is that adapter's
extension, which the offering's binding sets. Each adapter that needs
another project ships setup steps:
`pacto block get adapter/<interface>-<adapter> --setup generic`. Every core
is closed and tiered, as the [offering parameter rules](#offering-schema)
require of any offering.
Every image, function and upstream chart a Composition uses is pinned by
digest. The vcluster chart has no upstream OCI release, so each Pacto
release mirrors its upstream archive byte for byte to
`ghcr.io/trianalab/pacto/mirror/vcluster-chart` and the Compositions pin
that digest.

### What a fresh install holds { #what-a-fresh-install-holds }

When you install the operator chart with `registry` set, the operator runs a
Job once that imports the starter catalog of its own Pacto version into that
registry. The Job runs `pacto block starter`, the one way to import the
catalog, signed with the installation key. Underneath, it plans the catalog
start of the offering kind and publishes that plan:

- Every offering in [What it holds](#what-it-holds) lands at
  `<registry>/<name>` with its canonical interface and adapters, so the
  Offerings list and `pacto fleet offerings` show them right after the
  install.
- An offering your platform already published under the same name is kept,
  whatever its version, and so is every other entry whose repository holds a
  version. Your own offering of an interface always wins by name.
- The catalog's gates `impact`, `readiness`, `approval` and `vulnerability`
  become the installation's own gates, each unless a gate of its name
  exists.
- The catalog's ladder `default` becomes the installation's path to
  production: staging, then production, with every starter offering and
  all four gates on the step into production, so a promote to production
  waits for an approval from `team:platform`. It is
  not published when a path to production exists, or when delivery is on
  and `delivery.environments.ladder` names other environments than staging
  and production: the promoter then keeps following that seed.
- The import is recorded in `<registry>/pacto-starter-catalog`, signed with
  the installation key, and the Audit log reads it as
  "Pacto imported the starter catalog `<version>`".
- Running the Job again changes nothing: the record says the version is
  imported.

After an upgrade, the Job of the new version finds the earlier import and
writes nothing. It stores the newer catalog as a pending draft by `Pacto`
instead, which a person reviews and publishes:

```bash
pacto block drafts --registry ghcr.io/acme/pacto
pacto block publish --pending <id> --registry ghcr.io/acme/pacto
```

The upgrade never applies the newer catalog by itself. A gate or the path
to production the import published and nobody changed since takes the newer
catalog's values in that draft; one you changed is kept.

The chart values that control the import:

| Value | Default | What it does |
|---|---|---|
| `starterCatalog.import` | `true` | Import the starter catalog on first install. `false` skips it |
| `starterCatalog.ref` | `""` | The catalog to import, as `<repository>:<version>`, such as a mirror |
| `starterCatalog.trustKey` | `""` | The PEM public key a mirror at `ref` is signed with. Empty verifies the Pacto release workflow |

The Job runs the dashboard image with the installation key mounted and no
ServiceAccount token, and pushes with
`dashboard.declare.registryCredentials` when you set it, else with the
operator's workload identity. Under profile observe it does not run. To hide
an imported offering, replace its adapter per environment or publish your own
of the same interface, use the block flow, as with any offering.

### Before you start

- An installation with `profile: platform` and Crossplane, with
  `platform.crossplane.install=true` or one that already runs. See
  [Choose an installation profile](../integrations/kubernetes/installation.md#platform).
- A registry path your organization publishes to, such as
  `ghcr.io/acme/pacto`, and credentials that may push there.
- For routes, certificates and logins: the gateway, cert-manager and the
  installation's allowed lists, set up in
  [Expose a service over HTTPS](#before-you-ask-for-a-route).

### Copy it into your registry

Where no Job imports it, run the command the Job runs:

```bash
pacto block starter --registry ghcr.io/acme/pacto --sign-key <installation key> -o json > starter.json
```

With no `--catalog` it reads the catalog published with your Pacto version.
`--catalog ghcr.io/trianalab/pacto/starter-catalog:<version>` names one
version, and any other signed catalog works the same way. Underneath, it
runs the catalog start of the offering kind
(`pacto block plan offering --start catalog`) and publishes that plan.

Before it reads a byte of the catalog, Pacto checks its signature: by default
against the Pacto release workflow, or against `--trust-publisher` and
`--trust-issuer`, or against a key or trust config with `--trust-key`. It
refuses a catalog whose own version differs from the tag you named. Each
entry is then judged as an import: its signer must be the catalog's or one
of the publishers your installation trusts (`blocks.publishers`), and the
conformance suite runs on it here, and again when the plan is published.
Its `entries` hold one row per entry:

- `copy`: the entry lands at `<registry>/<name>`, and a Crossplane package at
  `<registry>/crossplane/<name>`, byte for byte with its signatures. Your
  copy still reads as signed by TrianaLab.
- `keep`: the repository already holds the entry's version, so the copy
  never overwrites it. A newer catalog copies its new versions beside the
  ones you hold, and the plan refuses with `BlockInUse` to drop a Composition
  a composite resource still names.
- `rewrite`: a golden path whose references name other entries of the same
  catalog. Pacto points them at your copies, pinned by digest, and signs the
  rewritten golden path as you on publish, with your login or `--sign-key`.
- `skip`: a golden path that references an entry you `keep`, whose repository
  does not hold the catalog's revision of it. Pacto does not copy it: pinned
  to your own offering, it would name a revision that is not there. Copy it
  by hand, pinned to your own version.

#### Publish the copies { #starter-catalog-publishers }

The plan it runs also lists `publishers`: the `blocks.publishers` entry your
installation adds to accept the copies. It trusts the catalog's signer for
the interfaces, copied byte for byte, and as the attester of each adapter's
conformance proof. Your copies of adapters and offerings are signed as you,
so the identity that attests them differs from their publisher.

A copy writes its version tag last, so a publish that fails half way leaves
the entry untagged and the next plan copies it again. The publish prints
each entry's action, where it landed and its organization index entry.

The copy writes with the credentials of the person who runs
`pacto block starter`.

The import's `declarations` hold one Crossplane `Configuration` per package it
copies, after their first document. Apply them once the import succeeds:

```bash
jq -r .declarations starter.json | awk 'seen; /^---$/ { seen = 1 }' | kubectl apply -f -
```

### Accept what you copied

A copied offering is declared, and its publisher reads `trianalab`. Developers
cannot consume it until your installation accepts that signer: add a publisher
rule, pin or policy that covers the Pacto release identity, or re-sign the
bundles in your own CI. Until then it is listed with the reason
`not-accepted`; see
[Offerings you may consume](#offerings-you-may-consume).
The golden paths Pacto rewrote are already signed by you.

### Add your own

Your own offerings sit beside the copied ones with no Pacto change:

- Push an offering bundle to your registry, signed by your CI.
- Write an XRD and Compositions, and accept the
  [inferred offering](#accept-an-inferred-offering) the
  operator reads from it.

Both follow the [offering parameter rules](#offering-schema):
`pacto validate` refuses an open schema with `OfferingSchemaOpen` and a
default outside its own range with `DefaultOutOfRange`. Your offerings list
your organization as publisher.

### Replace or remove an entry

Versions decide which offering is yours. To replace a copied entry, remove
it, then push your own under the same name and version. An offering you push
before the copy is never touched, and copying the catalog again reads `keep`
for each version it already holds: "exists (yours)".

To remove an entry, delete it from the registry and the cluster: every tag of
its repository, the organization index tags (`<registry>/pacto-index`) whose
entry names it and its Crossplane `Configuration`.

```bash
oras manifest delete --force ghcr.io/acme/pacto/queue:1.0.0
oras manifest delete --force ghcr.io/acme/pacto/pacto-index:<tag naming queue>
kubectl delete configurations.pkg.crossplane.io <configuration of queue>
```

An index entry left behind whose bundle is gone reads
`REGISTRY_LISTING_ENTRY_UNREADABLE`, and the answer reads `partial`, so the
offering reads unknown, never absent.

### Readiness from the start

Both golden paths declare a readiness section with `minScore: 80`, including
a `tls-certificate` claim: the route's certificate is Ready and not expiring.
A service created from a golden path with `pacto init --from` or
`pacto block plan golden-path` starts with those claims as required checks:
each claim keeps its `id`, `type`, `category`, `weight` and `description`,
reads `not-done` with the evidence
`required by golden path <name> <version>; add evidence` and expires 90 days
after creation.

The new service therefore scores below its `minScore` until its owner adds
evidence, and promotion to production holds with `READINESS_BELOW_MINIMUM`.
A golden path without a readiness section reads "no readiness checks" on its
row, and the services created from it carry the `no-readiness` gap.

### Who published an offering

`pacto fleet offerings` prints a `PUBLISHER` column, and the dashboard's
Offerings list shows the publisher as one muted line under the offering name,
with the signer, issuer and signature status in its provenance mark. The
label is the GitHub owner of a workflow identity, an email, `key:` and the
first 12 hex digits of a public key's fingerprint, `unsigned` or
`not checked`. An offering the installation imported on first install reads
`Pacto starter catalog`. The label names who signed; whether your installation accepts
that signer is the acceptance, read separately.

```text
$ pacto fleet offerings
OFFERING     PROVENANCE  FROM                                      CLASSES   ASOF                  PUBLISHER
certificate  declared    ghcr.io/acme/pacto/certificate 1.0.0      issued    2026-12-02T10:00:00Z  trianalab
http-route   declared    ghcr.io/acme/pacto/http-route 1.0.0       gateway   2026-12-02T10:00:00Z  trianalab
redis-cache  declared    ghcr.io/acme/offerings/redis-cache 1.0.0  small     2026-12-02T10:00:00Z  acme
asOf 2026-12-02T10:05:00Z  completeness complete
```

## Expose a service over HTTPS { #expose-a-service }

A service reaches users through three offerings of the
[starter catalog](#starter-catalog): `http-route` serves it at a host,
`certificate` gives that host a TLS certificate and `oidc-auth` puts a login
in front of it. The service's contract asks for all three; the platform
decides which hosts, issuers and identity providers are allowed, and Pacto
refuses anything outside them before a resource exists.

### Before you ask for a route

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
- Each install is refused outside profile `platform`, without Flux and when that
  implementation already runs. See the
  [Helm values reference](../integrations/kubernetes/helm-reference.md).

### Ask for a route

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

### Share a gateway { #share-a-gateway }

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

#### Attach a route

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

#### From the CLI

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
[Allow only the traffic contracts declare](../network-policies.md).

### Expose a gRPC interface { #expose-a-grpc-interface }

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

### The allowed lists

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
[refusal reference](../refusal-reference.md).

### A host belongs to one service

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

### The compositions check the lists too

The Pacto gate covers changes made through Pacto. Anyone with RBAC on the
`catalog.pacto.trianalab.io` kinds can create a resource directly, so every
reference composition reads the lists from the ConfigMap
`<release>-idp-allowed` and checks them again. A host, issuer or identity
provider outside them composes nothing, and the resource reads `Ready` False
with the reason, which the adapter reports.

The `oidc-auth` composition copies an identity provider's client secret only
into the namespaces its entry lists in `namespaces` (none by default). A
resource in any other namespace gets no secret and no login.

### Certificates that expire

The certificate composition publishes the certificate's end of validity as
`status.expiresAt`. The resource raises `PROVISIONING_EXPIRING`, a warning
within 14 days of it and an error once past. Both golden
paths of the starter catalog require a `tls-certificate` readiness claim, so
a created service keeps its readiness below `minScore` until its owner shows
the certificate is Ready and renewing.

### DNS records

`platform.externalDNS.install` installs external-dns through Flux. It publishes
the host of every route and the record of every `dns-record` resource, only
under `platform.allowed.domains`, and removes a record when its route or resource
goes. A name outside the allowed domains is `HostNotAllowed`.

external-dns reaches your DNS zone through federated identity
(`platform.externalDNS.serviceAccountAnnotations`); a Secret of static keys is
refused under profile `platform`. The `dns-record` offering ships setup steps for
AWS, Google Cloud, Azure and any other provider, plus a prompt for an agent:

```bash
pacto block get offering/dns-record --registry ghcr.io/acme/pacto --setup aws
```

### Bring another gateway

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
[Replace or remove an entry](#replace-or-remove-an-entry)
describes. Contracts do not change.
