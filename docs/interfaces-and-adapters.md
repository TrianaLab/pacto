# Interfaces and adapters

A canonical interface publishes a closed core that every implementation
honours. An adapter implements one interface on one platform, and an
offering binds adapters per environment in its `producers.yaml`
([Producers](producers.md#an-offering-that-implements-an-interface)).

## How a provision picks the offering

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

## How a provision picks the adapter

A provision records the adapter bound for the Stage's environment and class
in the change's `adapter` and `adapterDigest`, and its `class` becomes that
adapter's Composition, or its `default` Composition when the interface has
no class. The rendered values keep the consumer's extensions for that
adapter and add the platform values the binding sets there. The change
lists the consumer's other extension keys in `droppedExtensions`, so a
reviewer sees what this environment renders without.

The workload reads the connection Secret the adapter's `outputs.secret`
names, the one the platform's Composition writes (see
[Connection Secrets](connection-secrets.md)). When the adapter's `outputs.keyMap` renames a key, such
as `user` from the platform's `username`, the connection patch reads each
key by name: an env var per canonical key through
`valueFrom.secretKeyRef`, and a volume named like the Secret whose `items`
put each platform key at its canonical path. Pacto writes no Secret of its
own.

The offering gate runs the conformance kit's static leg again and requires
a proof signed by an identity the trust policy lists with
`attests: [adapter]`. A missing, untrusted, stale or self-attested proof is
`AdapterNotConformant`. A proof Pacto could not read asks a person.

The offering plan applies the same rule before a binding is published: it
refuses to bind an adapter, or to move to an interface digest, while the
adapter has no current proof against that core. A proof attested only by
the adapter's own publisher needs a person to sign the binding.

## Rebinding and migration

A rebinding applies to new resources. An existing resource keeps the
adapter digest it was provisioned with: the change that moves it lists
`adapter` in its fields, is destructive and waits for a person's approval.
The provision intent refuses a revision that renders through another
adapter than the approved one.

## Change an interface or an adapter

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

## Category and family

Every interface declares `interface.category` and `interface.family` from the
closed table in the
[contract reference](contract-reference/interface.md#category-and-family).
They group interfaces for navigation, filters and policy selectors. The
interface itself carries the portability promise.

The same filter serves every surface:

- CLI: `pacto fleet offerings --category database` and
  `pacto fleet entities --family relational`.
- MCP: the `category` and `family` arguments of `pacto_fleet_entities`.
- Dashboard API: `GET /api/fleet/entities?category=database&family=relational`.

A filter with no kind lists interfaces, adapters and the offerings that
implement them.

## Interfaces and adapters in the fleet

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

Fleet runs the conformance kit's static leg again over the two bundles, then
judges the proofs a registry source read as the offering gate judges them.
The state is `conformant`, `notConformant` or `unknown`, with each guarantee
`verified` or `attested`. `brownfield` marks a proof taken on a platform's
XRD, and `selfAttested` a proof only the adapter's publisher signed. The
operator's detection reports the hash of each XRD and of its Compositions.
A change since the proof is drift, and the adapter reads `notConformant`
with the drift named.

`pacto fleet offerings --output-format json`, `pacto_fleet_get` with
`offering` and `GET /api/fleet/entities/offering` return the same
`implementation`.

## Consumer portability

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

## Impact on portability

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
