# Interface

`interface` marks a contract as a canonical interface: the common core every
implementation of one kind of infrastructure honours. An adapter implements
the interface for one technology, and an organization's offering binds an
adapter per environment. Consumers keep naming the offering. The other
sections are in [Contract sections](sections.md) and
[Configuration and policy](configuration-and-policy.md).

## `interface`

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

### Category and family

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

### The core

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

### Serves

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

### Attachments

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

### Implements

`service.implements` names the interface a contract implements.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `ref` | string | Yes | The `oci://` reference of the interface; [`pacto lock`](../lockfile.md) pins it |
| `adapter` | string | No | The adapter key, lowerCamelCase such as `awsRds`. Only an adapter carries it |

An adapter declares its extensions in the configuration named `extensions`;
see [Extensions](../offering-schema.md#extensions). An offering that
implements the interface names no `adapter` and keeps a byte-identical copy
of the core at the pinned digest as its parameter schema; a copy that
differs is `AdapterInterfaceMismatch`.

The schema refuses a contract that carries both `interface` and
`service.implements`, and `service.offering` beside `interface` or beside
`service.implements.adapter`.

### Changes

[`pacto diff`](diff.md) classifies these changes as breaking: an output key,
a required status path, a condition, a `creates` entry or a `serves` name
removed, a required status path added, the kind or group changed and the adapter key renamed. An
optional status path added and a `serves` name added are minor changes; a
`serves` entry whose protocol, port, route or allow changed is potentially
breaking. Between two revisions of an
interface, a readiness claim removed and a lower `dataCriticality` are
breaking too, and so is a restore the core no longer offers in any schema.
