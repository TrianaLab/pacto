# Inferred offerings

A platform that already describes its infrastructure, such as Crossplane with
its XRDs, should not have to describe it again in a contract. The operator
reads each XRD as an *inferred offering*: a signed record that lists the
offering, its classes and its parameters. A person reviews it and accepts it
as a declared [platform offering](platform-offerings.md). The principle is
infrastructure only through offerings; every change planned and checked
before it applies.

An inferred offering never counts as declared, never satisfies a range, never
clears a gate and is never offered to consumers. Only the declared offering a
person accepts does.

## What the operator publishes

With `--registry` set, a cluster-wide operator reads every
CompositeResourceDefinition and the Compositions that select it, once a
minute, and pushes one bundle per XRD, signed with the installation key, to
its own repository `<registry>/pacto-inferred/crossplane-<clusterID>/services`.
Two installations that share a registry write to different repositories. A
Crossplane installed after the operator is picked up on the next run. See
[Inferred offerings](integrations/kubernetes/profiles.md#inferred-offerings)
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

## Candidate interfaces

The operator also ranks the [canonical interfaces](interfaces-and-adapters.md)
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

## The format

Any tool may push an inferred offering: the operator is one producer. The
format is a [contribution](write-a-source.md) whose `pacto.yaml` also declares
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
| `pacto.inferred.yaml` | The [inferred record](contract-reference/inferred-record.md), citing the `source/` files with their digests |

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
the producer wrote them. [Contribute an offering](write-a-source.md#contribute-an-offering)
shows a producer script.

## List inferred offerings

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

## Accept an inferred offering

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
login, with a [declaration](contract-reference/inferred-record.md#declaration)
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

## Accept an inferred offering as an adapter

Accept an XRD that implements a [canonical interface](interfaces-and-adapters.md)
as an adapter of it:

```sh
pacto block plan adapter/acme-xpostgres \
  --start inferred:ghcr.io/acme/pacto-inferred/crossplane-6f1c/services:xpostgres_0.0.0-inferred.2.0 \
  --implements ghcr.io/trianalab/pacto/catalog/interfaces/postgresql:1.0.0@sha256:... \
  --detected k8s:pacto-system/pacto-operator-detected \
  --registry ghcr.io/acme/adapters --version 0.1.0 --owner team-platform
```

[Map your XRD to an interface](any-platform.md#map-your-xrd-to-an-interface)
describes the draft. The inferred row then reads `acceptedAsAdapter`, and no
declared offering exists for the XRD. The adapter retires an offering accepted
from the same XRD before: the plan's impact lists each consumer of that offering
with the canonical offering it moves to, and `pacto impact --removed
offering:<name>` names it once an offering binds the adapter.

## Close an open schema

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

## Drift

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

## Change an offering's parameters

When both revisions declare `service.offering`, `pacto diff` grades the
configuration schema as input a consumer sends: a removed field, a narrowed
bound or a removed class breaks, and a new optional field or a widened bound
is compatible. A field that moves from `tunable` to `contract`, or loses its
`tunable` mark, breaks a consumer that set it per environment; a move to
`tunable` is compatible. [Impact](impact.md) names the consumers whose current values
the new schema rejects.
