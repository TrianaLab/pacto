# Start platform mode with the starter catalog

With `profile: platform`, the platform team publishes the offerings developers
consume and the golden paths they start from. Each Pacto release also
publishes a starter catalog: signed canonical interfaces, adapters, offerings
and golden paths, so developers have something to consume on the first day.
An installation with a `registry` imports it on first install; see
[What a fresh install holds](#what-a-fresh-install-holds).

Once imported, its entries are ordinary bundles in your registry: the same
[registry discovery](operational-graph-reference.md), acceptance rules, gates
and adapter apply to them as to anything your team writes. Platform mode works
with no catalog at all: set `starterCatalog.import=false` and
`pacto block list --kind offering` answers an empty, complete list.

## What it holds

| Entry | Kind | What a consumer gets |
|---|---|---|
| `postgresql` | offering | A PostgreSQL database run by CloudNativePG or Amazon RDS, picked per environment, with point-in-time recovery |
| `bucket` | offering | An S3-compatible bucket |
| `queue` | offering | A NATS JetStream queue |
| `http-route` | offering | An HTTP or HTTPS route through the Gateway API, behind a gateway of its own or a shared one; see [Expose a service over HTTPS](expose-a-service.md) |
| `grpc-route` | offering | A gRPC route to a service's gRPC interface through the Gateway API; see [Expose a gRPC interface](expose-a-service.md#expose-a-grpc-interface) |
| `gateway` | offering | One shared Gateway API gateway the routes of many services attach to; see [Share a gateway](expose-a-service.md#share-a-gateway) |
| `certificate` | offering | A cert-manager certificate from an allowed issuer |
| `oidc-auth` | offering | An OpenID Connect login in front of a route |
| `dns-record` | offering | A DNS record published by external-dns, pointed at a gateway's or a route's address when the gateway or route names it |
| `vcluster` | offering | A virtual cluster environment with the Pacto member baseline |
| `secrets-store` | offering | Secrets from OpenBao or a cloud secret manager, synced by External Secrets Operator |
| `agent-sandbox` | offering | Isolated sandboxes for an agent's code, under gVisor or Kata |
| `cache` | offering | A Valkey cache |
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

Each offering implements the canonical interface of its name, published
beside it under `interfaces/<name>`: the core every implementation honours,
the outputs a consumer reads and its guarantees. The offering's
`producers.yaml` binds an interface adapter per environment, published under
`adapters/<name>/<adapter>`, such as `cloudnativepg` or `awsRds` for
`postgresql` and `openbao` or a cloud secret manager for `secrets-store`.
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
is closed and tiered, as the [offering parameter rules](offering-schema.md)
require of any offering.
Every image, function and upstream chart a Composition uses is pinned by
digest. The vcluster chart has no upstream OCI release, so each Pacto
release mirrors its upstream archive byte for byte to
`ghcr.io/trianalab/pacto/mirror/vcluster-chart` and the Compositions pin
that digest.

## What a fresh install holds

When you install the operator chart with `registry` set, the operator runs a
Job once that imports the starter catalog of its own Pacto version into that
registry. The Job runs `pacto block starter`, which plans the catalog start of
the offering kind and publishes that plan, the same path as the manual copy
below, signed with the installation key:

- Every offering in [What it holds](#what-it-holds) lands at
  `<registry>/<name>` with its canonical interface and adapters, so the
  Offerings list and `pacto fleet offerings` show them right after the
  install.
- An offering your platform already published under the same name is kept,
  whatever its version, and so is every other entry whose repository holds a
  version. Your own offering of an interface always wins by name.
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

The upgrade never applies the newer catalog by itself.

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

## Before you start

- An installation with `profile: platform` and Crossplane, with
  `platform.crossplane.install=true` or one that already runs. See
  [Choose an installation profile](integrations/kubernetes/profiles.md#platform).
- A registry path your organization publishes to, such as
  `ghcr.io/acme/pacto`, and credentials that may push there.
- For routes, certificates and logins: the gateway, cert-manager and the
  installation's allowed lists, set up in
  [Expose a service over HTTPS](expose-a-service.md#before-you-start).

## Copy it into your registry

Plan the copy, review it, then publish exactly that plan:

```bash
pacto block plan offering --start catalog --registry ghcr.io/acme/pacto -o json > catalog.plan.json
pacto block publish --plan catalog.plan.json
```

`--start catalog` reads the catalog published with your Pacto version.
`--start catalog:oci://ghcr.io/trianalab/pacto/starter-catalog:<version>`
names one version.

Pacto first checks the catalog's signature: by default
against the Pacto release workflow, or against `--trust-publisher` and
`--trust-issuer`, or against a key or trust config with `--trust-key`. It
refuses a catalog whose own version differs from the tag you named. Each
entry is then judged as an import: its signer must be the catalog's or one
of the publishers your installation trusts (`blocks.publishers`), and the
conformance suite runs on it here. Give the publish the same trust flags: it
checks the catalog again. The
plan lists one row per entry:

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
  does not hold the catalog's revision of it. Copy it by hand, pinned to your
  own version.

The plan also lists `publishers`: the `blocks.publishers` entry your
installation adds to accept the copies. It trusts the catalog's signer for
the interfaces, copied byte for byte, and as the attester of each adapter's
conformance proof. Your copies of adapters and offerings are signed as you,
so the identity that attests them differs from their publisher.

A copy writes its version tag last, so a publish that fails half way leaves
the entry untagged and the next plan copies it again. The publish prints
each entry's action, where it landed and its organization index entry.

The copy writes with the credentials of the person who runs
`pacto block publish`.

The plan also holds one Crossplane `Configuration` per package it copies,
after its first document. Apply them once the publish succeeds:

```bash
jq -r .declarations catalog.plan.json | awk 'seen; /^---$/ { seen = 1 }' | kubectl apply -f -
```

## Accept what you copied

A copied offering is declared, and its publisher reads `trianalab`. Developers
cannot consume it until your installation accepts that signer: add a publisher
rule, pin or policy that covers the Pacto release identity, or re-sign the
bundles in your own CI. Until then it is listed with the reason
`not-accepted`; see
[Offerings you may consume](platform-offerings.md#offerings-you-may-consume).
The golden paths Pacto rewrote are already signed by you.

## Add your own

Your own offerings sit beside the copied ones with no Pacto change:

- Push an offering bundle to your registry, signed by your CI.
- Write an XRD and Compositions, and accept the
  [inferred offering](inferred-offerings.md#accept-an-inferred-offering) the
  operator reads from it.

Both follow the [offering parameter rules](offering-schema.md):
`pacto validate` refuses an open schema with `OfferingSchemaOpen` and a
default outside its own range with `DefaultOutOfRange`. Your offerings list
your organization as publisher.

## Replace or remove an entry

Versions decide which offering is yours. To replace a copied entry, remove
it, then push your own under the same name and version. An offering you push before the copy
is never touched, and copying the catalog again reads `keep` for each version
it already holds: "exists (yours)".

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

## Readiness from the start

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

## Who published an offering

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
