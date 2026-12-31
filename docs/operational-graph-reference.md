# Operational graph

This page describes the sources of [the operational graph](how-pacto-works.md#three-identities),
the target-state file format, what each query returns, how owners are keyed
and how services are grouped by domain.

## Sources

The graph is assembled from **sources**, each contributing the revisions and
targets it can observe right now. The dashboard lists them as **Data sources**. A
source is where the graph reads records *from*. A
[collector](how-pacto-works.md#collectors-and-the-evidence-boundary) produces the
compliance evidence that a source carries.

- **Local bundles** (`--local`): the revision a developer is editing. The scan
  defaults to the working directory, descends 8 levels and skips hidden
  directories, `node_modules` and `vendor`. A directory the operating system
  refuses is reported as a gap and stepped over.
- **A contract root and its closure** (`--root <path|oci://ref>`): the root you
  name *plus every revision it declares*, followed transitively. It is the same
  discovery [`pacto mcp --root`](mcp-integration.md) freezes into a catalog,
  through the same resolver. Roots and dependencies that fail to resolve stay
  visible as limitations.
- **Contracts in OCI** (`--oci <ref>`): the published revision catalogue,
  resolved cache-first so a pulled ref works offline.
- **The organization index** (`--index <registry>/pacto-index`): every service
  [the index lists](any-platform.md#export-services-to-backstage), pulled by digest with the `--oci`
  checks, as source `registry-index` of kind `index`. It lists each inferred
  contract it could not read as `INFERRED_CONTRACT_UNREAD`, which never makes
  the answer partial.
- **Local OCI cache** (`--cache`): every bundle already pulled to disk. Opt-in,
  because on a machine that has pulled contracts for months the cache holds
  everything anyone ever fetched. That is a useful offline baseline but a poor
  picture of the running fleet.
- **Live Kubernetes** (`--k8s [--namespace]`): Pacto CRs read from a running
  cluster: which revision runs in which target, and its operator-computed
  compliance, findings, coverage and observed runtime. The operator also
  reports runtime calls no contract declares and callers with no contract,
  which join the graph as `observed`. It reports only undeclared calls, so
  this observation alone leaves every declared edge `insufficient`. The
  source id is the cluster UID when the source can read the `kube-system`
  namespace, otherwise the context name. With more than one cluster, target
  keys gain a cluster component; see
  [Clusters and target keys](#operational-graph-clusters).
  The externals the operator reads from a workload's pod spec (`status.externals`)
  join as `inferred` edges to external systems. A Pacto whose status predates
  them, reports incomplete coverage or is stale adds `EXTERNALS_UNREPORTED` to
  its target, and the external answers that consume it read `partial`.
- **Kubernetes workloads** (`--k8s`): workloads no Pacto resource targets join
  as [inferred services](#operational-graph-inferred), `declaration: inferred`.
  A runtime call with an inferred service on one end joins as an `inferred`
  edge in `inferredRelationships`, and a Pacto target that takes over one
  records a replacement in `replacements`.
  Both report [detected providers](#operational-graph-providers).
- **Service mesh** (`--k8s`): the calls Istio, Linkerd or Cilium Hubble
  already record in the last hour, read from the cluster's Prometheus or
  Hubble Relay as `observed` edges of source kind `mesh` (`<cluster>-mesh`).
  Like operator detection the source is advisory: a partial mesh never makes
  the answer partial. See
  [Calls a service mesh records](#operational-graph-mesh).
- **Operator detection** (`--detected k8s:<namespace>/<name>` or a file,
  `PACTO_DASHBOARD_DETECTED` for `pacto dashboard`): what the operator
  [detected in a cluster](#detection),
  read from its `<release>-detected` ConfigMap as source kind `detection`. It
  adds only [provider rows](#detected-rows),
  each with `provenance: inferred`. The source is advisory: a missing,
  unreadable, foreign or future-dated ConfigMap leaves it `unavailable` with
  the reason and one older than 15 minutes leaves it `stale`. Neither makes
  the answer partial. The same reference also reads the
  [workloads the operator linked](#linked-workloads)
  to a published contract with no Pacto, from the ConfigMap's `linked.json`
  key (or a `linked.json` file beside the detection file), as source kind
  `kubernetes-linked`: each is a target of its contract revision with a
  `link` (`signal`, `value`, `since` and `otherVersions`), stale after three
  minutes. This source counts toward completeness: an operator that has
  written no `linked.json` key yet, such as one older than the linker, leaves
  it `unavailable` with `NOT_FOUND` and the answer partial.
- **Ingested external evidence** (`--evidence-url <url>`): a running [Evidence
  Server](how-pacto-works.md#collectors-and-the-evidence-boundary)'s read-only contribution over HTTP, exposing a
  remote environment's signed `EvidenceSet` reports as operational targets.
- **Target snapshots** (`--target-snapshot <oci://ref>`, repeatable): the
  signed snapshot each cluster's operator publishes to
  `<registry>/pacto-targets:cluster-<uid>`, read with registry access and no
  kubeconfig. A repository reads every `cluster-*` tag (at most 32); a tag or
  digest pins one cluster. Each snapshot becomes up to three sources with the
  same cluster: `targets-<uid>` of kind `target-snapshot` (its Pacto
  resources), `targets-<uid>-workloads` of kind `kubernetes-workloads` (its
  inferred services) and `targets-<uid>-evidence` of kind `evidence-http` (its
  Evidence Server's targets). `pacto impact` and `pacto ci` derive the
  repository from the change's `oci://` ref; see
  [Where consumers come from](ci.md#where-consumers-come-from) and
  [Target snapshots](#target-snapshots).
- **Offline target-state fixtures** (`--target-state`): an unsigned demo and
  test adapter for supplying targets without a cluster.
- **Offline trace exports** (`--traces`, or `--trace-source NAME=PATH` on `pacto
  dashboard` only): observed dependency edges read from an OTLP/JSON file a
  Collector you own exports.
- **Trace backends** (`pacto dashboard --detected`): when the operator
  [detected](#trace-backends) Jaeger, or Tempo
  or an OpenTelemetry Collector with a Prometheus next to it, the dashboard
  reads their calls of the last 15 minutes every 30 seconds as `observed`
  edges of source kind `traces`: `detected-jaeger` from Jaeger's
  `/api/dependencies` and `detected-service-graph` from the
  `traces_service_graph_request_total` series in Prometheus. Both are advisory
  and read-only, and like Mira they see only instrumented traffic, so a
  declared edge they did not see stays `insufficient`. A backend that does not
  answer leaves the source partial with its row `unavailable`. `pacto fleet`
  and `pacto mcp` show the detected rows and read no backend.
- **OTLP receiver** (`pacto dashboard --otlp-receiver http://HOST:PORT`, set by
  the operator to port 4318): a fallback for a Collector with no Prometheus.
  Collectors in the cluster export OTLP/HTTP JSON to `POST /v1/traces`; the
  dashboard maps spans to calls, keeps no span and serves nothing else on that
  port. Source `otlp-receiver`, of kind `otlp-receiver`, reports the calls of
  the last 15 minutes. Anything in the cluster can send to it, so its source is
  `cautionOnly`: its edges add uncontracted callers and undeclared calls, and
  never mark a declared dependency matched or raise impact confidence to
  `corroborated`. It turns off while the service graph or Jaeger proved
  complete coverage in the last minute. Nothing listens on 4317 and protobuf
  requests are refused.
- **Mira** (`--mira-source <url>`, or `PACTO_DASHBOARD_MIRA_SOURCES` for `pacto
  dashboard`): the calls between services that a
  [Mira](investigate-a-problem.md) node saw in its last 15 minutes of traces,
  read from its service map as `observed` edges of source kind `mira`. Like
  the operator, Mira sees only part of the traffic, so a declared edge it did
  not see stays `insufficient`. A failed read leaves the source unavailable; a
  truncated or empty map, or calls Pacto cannot attribute to a named service,
  leave it partial.
- **Backstage catalog** (`--backstage-url <url>`, or
  `PACTO_DASHBOARD_BACKSTAGE_URL` for `pacto dashboard`, with the reader token
  in `PACTO_BACKSTAGE_TOKEN`): the owner, system and component dependencies
  the catalog holds for each service Pacto knows, as `inferredOwner`,
  `inferredBusinessDomain` and `inferred` edges of source kind `serviceFact`.
  Source `backstage-catalog` is advisory: an unreachable or capped catalog is
  its own state and never makes an answer partial. See
  [Read owners from your Backstage catalog](any-platform.md#read-owners-from-your-backstage-catalog).

`pacto fleet` and `pacto impact` read every source flag above. `pacto mcp
--fleet` reads all but `--root`, which on `pacto mcp` selects a frozen catalog
server and takes no other mode. Two are narrower: `impact` takes a single
`--traces` file, and `--trace-source` is `pacto dashboard` only.

### Target snapshots

Snapshot sources carry:

| Field or code | Meaning |
|---|---|
| `ref` | The snapshot read, pinned as `<repository>@<digest>` |
| `signer` | The trust entry that verified it: its `name`, or `key:<fingerprint>`; empty when unverified. Never the `publisher` the payload claims |
| `publisher` | Who the payload says published it, such as the operator's ServiceAccount; a claim, with control characters dropped like the publisher's limitations |
| `cluster` | The cluster the snapshot describes, its id the `kube-system` UID |
| `lastSuccessfulSync` | The snapshot's `asOf` |
| `TARGET_SNAPSHOT_UNVERIFIED` | Read with no delivery trust config (`--delivery-trust` or `$PACTO_DELIVERY_TRUST`); the source is `partial` |
| `TARGET_SNAPSHOT_UNSCOPED` | Verified only by a key whose `streams` do not name the cluster's UID (a bare PEM included); `partial` |
| `TARGET_SNAPSHOT_STALE` | Its `asOf` is more than 15 minutes old; `stale` |
| `TARGET_SNAPSHOT_INVALID` | Missing (a pinned tag), a bad signature, a cluster other than its tag, an unknown predicate or an `asOf` in the future; not used, `unavailable` |
| `TARGET_SNAPSHOT_BOUND` | More than 32 cluster tags, a snapshot over 8 MiB or the 20 second read timeout; `partial` or `unavailable` |
| `TARGET_SNAPSHOT_SCOPED` | The publishing operator watches only the namespaces the message names (`controller.watchNamespaces`), so any other namespace is unknown; `partial` |
| `ladder` | The installation ladder's declared and confirmed rungs, which the operator reads in the delivery namespace. `pacto ci` states what merging triggers from it when a key scoped to the cluster verified a fresh snapshot; clusters whose ladders differ leave it unknown, and no such snapshot falls back to the current cluster |
| `accepted` | Per bundle repository, the newest version the installation's promoter ever accepted. An edit never starts below the highest mark any cluster's snapshot carries, on any machine, even after a registry writer deletes or overwrites that tag. When the delivery trust scopes a key to a cluster and its snapshot cannot be read, the edit is refused |
| Text line | `pacto fleet status` and `pacto fleet snapshot` print one per source, such as `Source targets-<uid> (target-snapshot): available, ref <repository>@<digest>, signed by <signer>, asOf <time>`; `unverified` replaces the signer when no trust entry verified it, and a source that is not available ends with its reason |

### Observed calls under a restricted view

A declared edge any source saw is `matched`. A restricted view hides each
caller with no namespace, from any source, and each unresolved observed name,
counting them in `hiddenDependents` and one `OBSERVED_IDENTITY_UNRESOLVED`
limitation per source.

- A declared external dependency is `matched` when an observed call maps to
  the same identity through the
  [external catalog](#matching).
- Only a name that matches more than one service, or that is neither a
  service nor an external system, is unresolved.
- An observed or inferred edge to an external system follows its caller: when
  the caller is hidden, the edge is dropped and counted among the external
  system's hidden consumers.
- An inferred edge whose inferred end is hidden is dropped and that end counted
  once, and a replacement shows only when both of its services do.

### Clusters under a restricted view

| Limitation | Raised when |
|------------|-------------|
| `CLUSTER_HIDDEN` | The view hides one cluster: you may read no namespace there, its review failed or Pacto cannot review you there ([Multi-cluster](multi-cluster.md)). A [member](multi-cluster.md#member-clusters) reads "cluster eu-prod joined through the registry and has no live channel yet, so its services are hidden from signed-in readers". Its `source` is the cluster id; the answer is partial |
| `CLUSTERS_UNREAD` | Clusters publish to this hub's targets repository and are not members, once a person approved or removed a member. Informational: it counts clusters and never names one, it is never a listed source and completeness is unchanged. Gates read the count through `unreadClusters`, so a `BREAKING` change stays `unverified` ([Multi-cluster](multi-cluster.md#consumers-and-delivery-across-clusters)) |
| `CLUSTER_FILTER_UNKNOWN` | A list filtered by a cluster id that no cluster of the answer has, such as a display name or a retired cluster, so its empty list says nothing about it. Completeness is unchanged |

| `meta.clusters[]` field | Meaning |
|------------|-------------|
| `id`, `name`, `nameSource` | The `kube-system` UID and a display name with how it was found |
| `status`, `access`, `targets` | The worst source status, why a restricted view shows nothing of the cluster and how many targets it shows |
| `link.channel` | A [member](multi-cluster.md#member-clusters)'s outbound channel: `live`, or `down` when it dropped in the last 15 minutes; absent when it has none |
| `link.since` | When the channel last came up or dropped |
| `link.issuers[]` | Per token issuer, `model`: `shared-issuer`, `group-mapping` (with `mappedBy`, `mappedAt` and `mapping`) or `issuer-not-accepted`. Such issuers raise `CLUSTER_ISSUER_DIFFERS` in Home's Fix list ([tallies](#operational-graph-tallies)) |

### What a target-state fixture looks like

`--target-state` is the only source you author yourself: a single YAML or JSON
document with `schemaVersion: pacto.dev/fleet-targets/v1`, or
`pacto.dev/fleet-targets/v2` when it also carries `provisioning` reports. Pacto
rejects a second `---` document, an unknown field, `provisioning` in a v1 file
or any other `schemaVersion`.

```yaml
schemaVersion: pacto.dev/fleet-targets/v1
cluster:                             # optional: the cluster of every target
  id: 9f1c4e2a-5b7d-4c1e-8a3f-2d6b0e9c7a41   # required in the block: kube-system UID
  name: eu-prod                      # a display name
targets:
  - service: orders-service          # required: the service this target runs
    domain: ghcr.io/acme             # the service's registry domain, when its revisions come from a registry
    name: commerce/orders-service    # required: unique within the scope
    scope: production-eu             # the environment, for example a cluster
    kind: kubernetes-workload        # what sort of target it is
    labels: { env: production, region: eu }
    requestedRef: oci://ghcr.io/acme/orders-service:1.2.0
    resolvedRef: oci://ghcr.io/acme/orders-service:1.2.0
    digest: sha256:…
    compliance: NonCompliant
    coverage: { evaluated: 5, required: 5 }
    evidenceAt: 2026-07-29T09:40:00Z     # when the evidence was gathered
    reconciledAt: 2026-07-29T09:41:00Z   # when the target was last reconciled
    observedRuntime: { replicas: 3 }     # free-form; surfaced as a bounded preview
    findings:
      - code: STATELESS_PERSISTENT_CONFLICT   # required within a finding
        severity: error
        category: RuntimeDrift
        subjectKind: state
        subjectName: orders-db
        message: declared stateless but the observed workload mounts a volume
state:                               # optional: the source's own health
  status: available
  message: ""
```

Only `service` and `name` are required. Omit `evidenceAt` to model a target the
collector could not observe. A file may declare at most
5000 targets. An entry that fails validation is skipped with a
`SOURCE_RECORD_INVALID` limitation and the rest is kept. A failure of the *file*
drops the whole source with `SOURCE_UNAVAILABLE` and marks the snapshot
`partial`. Three fields are closed sets:

- `compliance`: `Compliant`, `NonCompliant`, `Unknown`, `Invalid`, `Reference`,
  `NotEvaluated`, `Warning` or empty
- `findings[].severity`: `error`, `warning`, `info`, `unknown` or empty
- `state.status`: `available`, `stale`, `partial` or `unavailable`. A value
  outside this set is **silently coerced to `available`**, so a typo here reads
  as a healthy source

!!! warning "A malformed fixture is reported the same way as a missing one"
    Both produce exactly `SOURCE_UNAVAILABLE`, and the output omits the parse
    error, even with `-v`. If the source drops and the path is right,
    suspect the file: check `schemaVersion` first, then field spelling and the
    closed sets above.

A v2 file adds `provisioning`, one entry per report about a resource a
consumer revision asked for:

```yaml
schemaVersion: pacto.dev/fleet-targets/v2
provisioning:
  - service: catalog-service       # required: the consumer
    digest: sha256:32b570087a9cd70b16772e9cb5d3cbc1a6aea6fc31b1c021d9d848c10424b518  # required
    kind: configuration            # required: configuration or dependency
    name: database                 # required: the consumer's entry
    environment: production
    provider: platform-db          # a lowercase slug
    externalRef: databases/catalog-production
    phase: Ready                   # Requested, Provisioning, Ready, Failed or Deleting
    outcome: Observed              # the default; any other outcome carries no phase
    producer: platform-adapter
    observedAt: 2026-11-06T09:00:00Z
    expiresAt: 2026-12-06T09:00:00Z # optional: when it stops being usable unless renewed
    reason: renewal pending        # optional: why it is not Ready, in the provider's words
```

The file is unsigned, so every surface shows its reports as unverified. See
[Provisioning status](contract-reference/index.md#provisioning-status) for how reports join the graph.

[`examples/demo/fleet-targets.yaml`](https://github.com/TrianaLab/pacto/blob/main/examples/demo/fleet-targets.yaml)
is the complete fixture the live demo runs on.

## Query semantics

The read model answers five kinds of question, each a pure operation with no
I/O. A single snapshot serves concurrent queries.

| Query | Answers |
|-------|---------|
| **search** | Which logical services match this filter (owner, label, status, compliance, capability, dependency, readiness). Bounded and deterministically ordered. |
| **get** | Everything about one service (its owner, revisions, targets, declared dependencies, dependents, tools and skills, and the inferred services it `replaces`) or one target. The key of a [replaced inferred service](#when-a-contract-takes-over) answers with the service that replaced it and `replacedFrom`, as does **graph**. |
| **graph** | Traverse dependencies or dependents from a service, direct or transitive, cycle-safe, with unresolved edges surfaced. Resolved [configuration references](#configuration-reference-consumers) count as dependencies. The CLI and MCP graph also follow observed-only edges, and each node's `provenance` (`declared`, `observed`, `declared+observed` or `inferred`) says how the edge that first reached it was known. `inferred` has two producers: an external system read from configuration, and a runtime call one of whose ends is an [inferred service](#calls-with-no-contract-on-one-end). Inferred edges are listed in `edges` and never count as dependencies or consumers. Rooted at a revision or target, a dependencies traversal takes its first step over that revision's declared edges only; deeper steps are service-level and include observed edges. |
| **status** | What needs attention, in the [attention categories](#attention-categories). With no category selected it reports every category. `total` counts every match and `truncated` says the limit cut the list. |
| **explain** | Deterministic, structured reasons for a subject's state. An agent can turn them into prose; Pacto itself embeds no model. |

Two more operations sit beside the queries: `snapshot` emits the whole read model and
`reconcile` compares declared dependencies with observed ones. Every answer
carries a `meta` envelope, here from
`pacto fleet search --output-format json` with an unreachable OCI source:

```json
{
  "meta": {
    "schemaVersion": "pacto.dev/fleet/v1",
    "snapshotId": "sha256:c81df8fd572ecaa7c884968e728daff5b47c40b8e8c5cbcf1926c19740db95a9",
    "asOf": "2026-07-29T10:00:00Z",
    "completeness": "partial",
    "limitations": [
      { "code": "SOURCE_UNAVAILABLE", "source": "oci",
        "message": "source oci is unavailable; its records are missing from this snapshot" }
    ],
    "sources": [
      { "id": "local", "kind": "local", "status": "available",
        "lastSuccessfulSync": "2026-07-29T10:00:00Z",
        "revisionCount": 25, "targetCount": 0 },
      { "id": "oci", "kind": "oci", "status": "unavailable",
        "error": { "code": "UNAVAILABLE", "message": "the source is unavailable" },
        "revisionCount": 0, "targetCount": 0 }
    ]
  },
  "total": 1,
  "count": 1,
  "services": [
    { "key": "payments-service", "name": "payments-service",
      "owner": { "team": "payments" }, "status": "NotEvaluated",
      "revisionCount": 6, "targetCount": 0, "sources": ["local"] }
  ]
}
```

`schemaVersion` is the compatibility contract to branch on and `snapshotId` the
content digest that shows two answers share one system view. `count` is the
rows on this page and `total` the whole matched population. Match on `key`,
because `name` can repeat across domains. A bounded preview nested in a `get`
answer omits `total` when its walk was bounded: an absent `total` means "we
stopped counting".

Beside the rows, answers carry tallies over the complete matched population,
computed before paging. The [tallies reference](#operational-graph-tallies)
lists them, the knowledge-gap filters and the attention categories.

`get`, `graph` and `explain` name a single subject and carry no envelope, so
no `completeness`: a missing subject is a *failure*. `pacto fleet get ghost`
exits 1 with `service "ghost" not found in the fleet snapshot` on stderr. Read
`completeness` from `search` before you treat a miss as an absence.

### Where a service runs

| `placement` | Detail |
|---|---|
| Read from | A service's detail: `pacto fleet entity service <key>`, `pacto_fleet_entity` and the dashboard's service page. Targets cover services delivered without Pacto delivery too |
| Groups | The union of the environments the current revision (`currentRevision`) declares and the `delivery.pacto.trianalab.io/environment` labels the targets report; no label or conflicting labels form one unlabelled group |
| Order | Alphabetical (natural order), unlabelled last; never a promotion order, which [delivery status](integrations/kubernetes/delivery-operations.md#status-and-why) gives |
| Declaration | `declaration`: the current revision's entry with its values check, `lifetime` (`not-declared` when absent), `expires`, `owner` and `expired`, inferred against `asOf`. Absent for an environment only targets report |
| Owner | `owner` with `provenance`: `declared` on the environment, `inferred` from the service owner, or `unknown` with a `reason` |
| Counts | `targets` (observed), then `declared`, `notDeclared` and `unknown`: whether the revision each target runs declares that environment. `targetsComplete` is false, with `targetsReason`, when you may not see every target |
| Provisioning | `provisioning`, a tally by phase of the statuses of the service's uses there (`consumedOfferings`, including reported uses of providers with no offering); `provisioningTracked` is false, with `provisioningReason`, when no provider is asked about it there, so the tally is never a zero. When a provider you may not see may provision there, the reason says its status is unknown |
| Revisions | The newest 8 distinct revisions, with `revisionsTotal` and `revisionsTruncated` |
| Differences | `differences`: each value the declared environments disagree on, by configuration and path, with `differencesTotal`, or `differencesError` saying why they are unknown. `pacto explain --environments` computes the same list |
| Restricted | Only targets, revisions and provisioning your view may see count; on a partial answer the CLI heading reads "Environments (targets Pacto can see)" |

| `changes` | Detail |
|---|---|
| Items | Every declared change across the revisions the answer holds, newest first in version order. `kind` is `owner`, `domain`, `offering`, `dependency`, `lifecycle`, `environment` or `finding` (a validation finding that appeared or resolved); `subject` names the dependency, environment or finding; `change` is `present`, `added`, `removed` or `changed`, with `fields`, `from` and `to`. `revision` is the first held revision that shows the change and `previous` the one it was compared with; `provenance` is `declared` and `source` is `contract` or `validation` |
| Times | A change carries a time only in `reached`: per Stage you may read, when its revision first arrived there (`at`), with the `record`, `verified`, `fromStatus` and the recorded `impact` verdict. It is read from delivery records as you when asked (`--reached`, `reached`, `?reached=true`); `times` says whether they were read: `not-read`, `read`, `partial` (with `timesUnreadable`) or `hidden`, with `timesReason` |
| Gaps | `gaps` counts revisions whose contract could not be read; no change is reported across them |
| Completeness | `partial` when your view or a source holds only some of the service's revisions, or when two versions are compared: no source lists every version, so a change is placed between the versions held |

### Configuration-reference consumers

A service that takes a configuration schema from another contract by `ref`
consumes that contract. Once the reference resolves to a revision in the
snapshot, by digest or through the consumer's `pacto.lock`, the edge counts
like a declared dependency: graph traversal, `dependents`, the neighborhood
and hidden counts include it, and [impact](#impact-consumers-configuration-reference-consumers)
judges the consumer. A neighborhood edge carries the relation
`configuration_reference` and no declared-against-observed comparison, because
a reference never produces runtime calls. Policy references stay out: a policy
checks the consumer's own contract.

The fleet validates configuration references against the revisions it holds.
A reference it cannot place reads `CONFIG_REF_UNVERIFIED`, so a missing
provider never makes a revision invalid and never passes its values. A
relationship carries the provider's
[service lifecycle](contract-reference/index.md#service-lifecycle) as
`providerLifecycle`.

### Resolved dependencies and accepted ranges

A declared dependency has two separate answers. `resolved: true` means a
service with that name exists in the fleet. `rangeStatus` says whether the
version the fleet holds satisfies the consumer's `compatibility` range:

| `rangeStatus` | Meaning |
|---------------|---------|
| `satisfied` | Every revision of the provider in the fleet (or the one `pacto.lock` pins) is inside the range. |
| `unsatisfied` | None is. `status` reports it as `DEPENDENCY_RANGE_UNSATISFIED` in the `out-of-range` category. |
| `unknown` | The range or a version cannot be read as semver, the provider has no revision in the fleet, or its revisions disagree. With `rangeReason: INFERRED_PROVIDER` the provider is an [inferred contract](#inferred-contracts) or a revision only the operator signed, which no range is checked against and `fleet versions` never names `latestCompatible`; a view that hides the provider blanks both fields. |
| *absent* | The dependency declares no range, is unresolved or joins an [external system](#external-systems) without a ref, which is never ranged. |

A consumer that asks for `ledger ^2.0.0` while the fleet holds `ledger 1.6.2`
is resolved and unsatisfied.

A dependency that declares [`requires`](contract-reference/index.md#required-guarantees)
also carries `guaranteeStatus`, checked against every provider revision it can
reach: the one `pacto.lock` pins, or else every revision inside its range.

| `guaranteeStatus` | Meaning |
|-------------------|---------|
| `met` | Every revision it can reach offers what it requires. |
| `unmet` | None does. `unmet` lists what the newest one refuses. |
| `unknown` | The provider is not in the fleet, no revision is in range, its revisions disagree or the caller cannot see it. `guaranteeReason` says which. |
| *absent* | The dependency requires nothing. |

`deprecatedInterfaces` lists each deprecated interface of the newest provider
revision the dependency reaches, with its `deprecated`, `sunset` and
`successor`. The dashboard shows both on the dependency, on the consumer's page
and on the provider's.

## Ownership and the canonical owner key

The graph aggregates and navigates by a canonical owner key **namespaced by which
field named the owner**, written `kind:name`:

1. If owner has `team` → `team:<team>`
2. If owner has `dri` (no team) → `dri:<dri>`
3. If owner has only contacts → no canonical key. The service still counts as
   owned, but has no owner to rank or link to.

The namespace is part of the identity, so `team:payments` and `dri:payments` are
different owners, and only the name is shown on screen, with a `Team` / `DRI` badge
where two owners would otherwise be indistinguishable. The free-text `owner`
filter searches team, DRI and contacts and can match several owners.

`search` and `get` return `owner` in one shape, the contract's own
`{team, dri, contacts}`, and leave it out when no contract declares one. The
owner comes from the newest revision that declares one. A service known only
from Kubernetes takes the owner the operator read from the running contract (`status.contract.owner`). A service
counts as `unowned`, in the ownership tally and in attention, only when no
revision declares an owner and no source reports one. A service with no owner
claim whose contract Pacto cannot read counts as `unknown` instead: the
dashboard labels it Owner unknown and never No declared owner.

`get` also returns where the owner comes from; see
[Who may set a service owner](integrations/kubernetes/access-and-security.md#the-owner-rule):

| Field or code | Meaning |
|---|---|
| `ownerProvenance` | `declared` (a revision's `pacto.yaml`), `attested`, `declared-via-target` (the running contract the operator read) or `inferred`, in that precedence |
| `inferredOwner`, `inferredBusinessDomain` | An owner or business domain a source outside every contract reports, such as a [Backstage catalog](any-platform.md#read-owners-from-your-backstage-catalog) or, for an inferred service, its workload's `team` label (`team:<value>`, where `metadata.labels.team`; a catalog's owner wins), as `value`, `source`, `where` and `asOf`. `ownerProvenance` is `inferred` only when no other owner exists; `owner` stays empty and the value never becomes an owner claim |
| `SERVICE_FACT_AMBIGUOUS` | A name a source reports matches more than one service, or two of its records give one service different values, so those values are left out |
| `ownerSource` | For `attested` only: the file and line, the commit and the CI identity that signed it, such as `CODEOWNERS:7 at a1b2c3, signed by github.com/acme/invoices/.github/workflows/ci.yml` |
| `provenance.signature.signerRepository`, `signerCommit` | On a revision, the repository and commit an accepted CI signer's certificate names |
| `provenance.ownerRight` | On a revision, the owner rule's verdict on the owner it sets: `allowed`, `code` and `message` |
| `OWNER_CONFLICT` | Also raised when attested revisions of the service were signed from different repositories; no attested owner is set |
| `OWNER_DECLARATION_REFUSED` | A registry revision sets an owner its signer may not set, so its owner is not used |
| `OWNER_DECLARATION_UNVERIFIED` | A registry revision sets an owner the rule could not check (no verified signer or policy, or no earlier owner read), so its owner is not used and the answer is `partial` |

## Business domains

A service's business domain is the [`service.domain`](contract-reference/index.md#business-domain)
of its newest revision by semver that is valid. An older revision that declares
another domain is a move.
When no revision declares a domain, the service takes the domain the operator
read from the contract each target runs (`status.contract.domain`), as it does
for owners. A value that is not a lowercase slug is never a domain.

Each service is in exactly one group:

- a named domain;
- **No domain**, when a valid revision or the operator says the contract
  declares none;
- **Domain unknown**, when Pacto cannot tell. Pacto has no valid revision of
  the service and no source that reports the domain, such as an operator that
  writes a `status.statusFormat` below 2, or the operators observing its
  targets report different domains. A disagreement also raises a
  `DOMAIN_CONFLICT` limitation.

No domain and Domain unknown are listed and counted like any other domain and
never read as healthy. The API filters them with `businessDomain=(none)` and
`businessDomain=(unknown)`, and marks an unknown domain with
`businessDomainUnknown`. A contract revision's own row shows the domain that
revision declares, while the filter groups it by its service's domain.
Domains are returned only to a query that asks for the `domain` kind.

The registry path in the service key, such as `ghcr.io/acme`, is a different
value: `domain` in the API and Registry on the dashboard.

## Golden paths

See the [golden paths reference](contract-reference/index.md#golden-paths-reference).

## Platform offerings

See the [platform offerings reference](contract-reference/index.md#platform-offerings) and
[offering availability and lifecycle](contract-reference/index.md#offering-availability).

| `AvailabilityState` | Meaning |
|---------------------|---------|
| `available` | Fresh provider targets serve and no consumer reports the provider unreachable. |
| `degraded` | Some provider targets report `INTERFACE_ABSENT`, or some consumer targets cannot reach it. |
| `unavailable` | Every fresh provider target serves none of its interfaces, or with no fresh provider target every consumer target that declares it cannot reach it. |
| `unknown` | Targets are hidden, a target source is incomplete, no fresh evidence exists or no interface was seen answering. |

| Limitation | Raised when |
|------------|-------------|
| `SUCCESSOR_UNRESOLVED` | A provider's declared successor names no revision in the fleet. |
| `HIDDEN_PROVIDERS` | An offering event has providers the viewer cannot see. |
| `OFFERING_NOT_IN_FLEET` | No visible service provides the offering an event names. |

| A service's `consumedOfferings` item | Detail |
|---|---|
| Rule | Every declared dependency or configuration reference on a provider with an offering, plus one on a provider with no offering once a provider reports on it (`offering` empty) |
| `providerOwner` | Who owns the provider, as its offering page names it |
| `providerAvailability` | Whether the provider answers where it runs; separate from the resource's phase |
| `requested` | On the `configuration_reference` row only: each entry, configuration, provider `revision` and `values` the current revision declares, with `provenance: declared`; `requestedTruncated` when the configuration preview was cut |
| `consumption` | On every use that provisions: one entry, `state: not-reported`, `provenance: observed` and a `reason`. A policy reference carries none |
| `hiddenProviders` | On the service detail: at least this many resources come from providers you may not see, counted from the service's own contract and reports and never named; omitted at zero |

The `capability` filter and facet count each declared capability by its key:
`health`, `metrics` or, for an extension, its ref, such as `acme.io/cost`.

## External systems

A ref-less `external: true` dependency joins an entity of kind `external`, one
per canonical identity. The [external catalog reference](#external-catalog-reference)
covers identities, the join order and catalogs.

| Surface | Behaviour |
|---|---|
| Relationship | `toExternal` names the identity and `resolved` stays `false`, because no fleet service delivers it. It never gets `resolvedRevision` and never counts in a service's impact, dependents or delivery; the external subject, `pacto impact --changed external:<identity>`, lists its consumers. Only a dependency whose ref names `pacto-inferred/<identity>` gets `rangeStatus: unknown` with `rangeReason: INFERRED_PROVIDER` |
| Provider | `provider` on the record holds the system's [inferred contract](#inferred-contracts): `repository`, `revisions` (operator-signed first, each group newest first, each with `version`, `digest`, `ref`, `surface` and `signature`), `revisionsTotal`, `rangeStatus: unknown` with `rangeReason: INFERRED_PROVIDER` and `change`, what moved between the two revisions shown first (`from`, `to`, `at`, `checked`, `added`, `removed`, `openapiFrom`, `openapiTo`; see [a change between revisions](#a-change-between-revisions)). A restricted view that hides any source or consumer drops every `surface` and the `added` and `removed` of `change`. A contract under `pacto-inferred` whose `service.external` disagrees with its path is attached nowhere and raises `INFERRED_IDENTITY_MISMATCH` |
| Attention | One `INFERRED_PROVIDER` item in the `knowledge` category per inferred contract that ranges check against, counting only visible consumers. One `EXTERNAL_CHANGED` item in the `knowledge` category per external system whose `change` is checked, moved the linked OpenAPI digest or the clients, and is at most 7 days old: `warning` when both digests are present and differ, `info` otherwise. A checked move from one observed engine of its [managed resources](#managed-resources) to another raises a `warning` item, such as "aws/rds/123456789012/eu-west-1/orders-db engine postgres 15 -> postgres 16: 3 consumers to review"; a first engine or a requested one raises none. Its next step is `pacto impact --changed external:<identity>`. A clients-only change raises none in a restricted view. One `UNOWNED_EXTERNAL` item in the `unowned` category per external system with consumers and no owner; see [attention categories](#attention-categories) |
| Snapshot | `externals`, one record per identity, and `externalCatalogs`, the catalogs used with `digest`, `origin`, `copy`, `signature` and `reason`; every answer's meta repeats `externalCatalogs` |
| Record | `key`, `label`, `class`, `aliases`, `sources` (one per consumer and dependency position, each with `provenance`, `match` and `superseded` when a newer consumer revision no longer declares it), `sourcesTotal`, `catalog` (origin, digest and entry; absent when no entry classifies it), `joinedBy` (`identity`, `catalog-alias`, `host` or `normalized-name`), `consumers`, `consumersTotal`, `hiddenConsumers` and `claim` once a declared contract [claims it](#claim-an-external-system) (`service`, `ref` and `version` of its newest revision, `by`, the person whose declaration established it, `declaredVersion`, the version they declared, then `owner` and `ownerKey`, the owner Pacto uses for that service, absent when it has none or its owners conflict); `claimants` counts the services that claim it when more than one does, and then no claim counts; a viewer who may not read the claiming service gets only `hidden: true` |
| Entities | `--kind external` (MCP `kind: external`) lists them, `--class` keeps one class; the default listing leaves them out |
| Get | `pacto fleet get external:<identity>` and `pacto_fleet_get` with `service: external:<identity>` |
| Search | A search on text alone, first page, adds up to 20 matching `externals`, by identity, label or alias, with `externalsTotal`; any other filter or a later page lists none |
| Explain | `EXTERNAL_DECLARED` per source, then `EXTERNAL_CATALOG_MATCH`, `EXTERNAL_UNCLASSIFIED` (joined by identity or host) or `EXTERNAL_NAME_ONLY`, `EXTERNAL_SOURCES_TRUNCATED` when consumers are cut or hidden, `EXTERNAL_CLAIMED` naming the claiming service or `EXTERNAL_UNCLAIMED` with where it is routed (except for `other-egress`), and `EXTERNAL_CAP` when folded; status is always `Unknown` |
| Graph | Rooted at `external:<identity>`, it walks the consumers and their dependents (an unset direction means `dependents`); an explicit `direction: dependencies` is an invalid query |
| Neighborhood | External systems are leaves beside the services that declare them; focusing one shows its consumers |
| Overview | `externals`, `hiddenExternals` and `unownedExternals`, the `UNOWNED_EXTERNAL` items the unowned tile adds to the services with no owner |
| Repository | An external system a revision's [inferred record](contract-reference/index.md#inferred-record-external-dependencies) names joins as an inferred edge whose sources have kind `repository` and name that `revision`, never as a service dependency, impact or gate input |
| Managed resources | `resources`, at most 20 per answer, with `resourcesTotal` and `hiddenResources`. Each carries `source` (`crossplane`, `ack`, `config-connector`, `aso`, `terraform`, `aws-resource-explorer`, `gcp-cloud-asset` or `azure-resource-graph`), `type`, `namespace`, `name`, `cluster`, `clusterName`, `location` (a state URL or file name), `claim` (a verified claim), `engine` (observed) or `engineRequested`, `missing`, `provenance: inferred`, `observedAt` and `contract`: `offering`, with `offering` and `evidence`, or `outside`; see [resources through offerings](#resources-through-offerings). A resource with a cluster shows only to a caller who may read its namespace in that cluster, or the cluster scope for a cluster-scoped object, a state and an inventory item; one a CLI `--tf-state` file read needs the scope a service with no placement needs. An external system whose only resources and consumers are hidden is left out. `--outside-contract` on `pacto fleet entities` (MCP `outside_contract`) keeps the external systems with a resource outside contract |
| Connection Secret | A workload whose pod spec names a managed resource's connection Secret, from the same cluster and namespace, joins it as a consumer through a source of kind `connectionSecret`, match `resource` and confidence `likely`. No Secret is read. The use is inferred: it never resolves a dependency, counts in impact or clears a gate |
| Managed codes | `MANAGED_GROUP_UNREAD` (attention, `knowledge`, `info`): a managed-resource group the operator may not list; `helm upgrade` grants a provider group served after install, and a claim or composite group stays unread on a `helm template` install. `MANAGED_RESOURCES_CAPPED` (limitation): a reader found more managed resources than its bound of 500 per cluster keeps, so the managed rows are partial. `MANAGED_RESOURCES_UNCLASSIFIED` (note): a reader skipped managed resources whose cluster kind or Terraform type no catalog row names. The source keeps its state, since what the catalog does not name is outside the graph; a catalog row classifies them. `SECRET_REFS_CAPPED` (limitation): the Secret names the running pods reference were not all kept or read, so a connection-secret consumer may be missing and the managed-resources row is partial. `MANAGED_RESOURCE_INVALID` (limitation): a source reported managed resources with an identity that is not one; they are dropped. `MANAGED_CLAIM_UNVERIFIED` (a `managed-resources` row detail): resources whose claim labels no composite Pacto read confirms, whose labels are ignored. `TERRAFORM_BACKEND` (discovery finding): a repository's `s3`, `gcs` or `azurerm` backend block, proposed for `controller.terraformStates`; nothing is read |
| Cap | An answer that names more than 200 external systems folds the rest into `other-egress` and is partial with `EXTERNAL_CAP`; see [the cap](#the-cap) |

## Operational graph tallies

This page lists the counts the [operational graph](how-pacto-works.md#three-identities)
returns beside its rows: the overview summary, the entity list aggregate, the
owner and domain summaries and the attention categories.
[Organizational health and knowledge](how-pacto-works.md#organizational-health-and-knowledge)
explains what they mean. Every tally is a partition with its own unknown
bucket, and Pacto computes no score from them. Under a restricted view each
tally counts only what your view sees.

### Entity list aggregate

The dashboard's entity list carries an aggregate over the complete
matched population, computed before paging:

| Tally | Partitions | Buckets |
|-------|-----------|---------|
| `serviceCompliance` | matched services | compliance states, rolled up from each service's targets, plus the `staleCompliant` subset |
| `targetCompliance` | matched operational targets | compliance states as observed per target, plus the `staleCompliant` subset |
| `targetHealth` | matched operational targets | `available` · `degraded` · `unavailable` · `unknown` · `notObserved` |
| `ownership` | matched services | `consistent` · `conflicting` · `unowned` · `unknown` |
| `readiness` | matched contract revisions | `passing` · `belowThreshold` · `expired` · `notDeclared` |
| `knowledge` | matched services that are no golden path | `described` · `withGaps` · `unknown`, and `gaps` per kind |

`notDeclared` is its own readiness bucket so that a missing assessment stays
separate from a failing one. `staleCompliant` counts, of `compliant`, how many
rest on stale evidence; it is a subset and is never subtracted from
`compliant`. `ownership.unowned` counts only services whose read contracts
declare no owner; a service whose contract Pacto cannot read counts in
`ownership.unknown`.

### Operational health and knowledge

| Field | Buckets | Meaning |
|-------|---------|---------|
| `operationalHealth` (overview), `health` (owner and domain) | `available` | The revision declares a health check, a source evaluated it on fresh evidence and no finding names it. The dashboard and CLI call it Healthy |
| | `unavailable` | The health check answered and reports it is failing (`HEALTH_FAILING`). Shown as Failing |
| | `unknown` | Pacto cannot tell: no evaluation, stale or no evidence, an unresolved or quarantined target or another finding on the health capability |
| | `notObserved` | The revision declares no health check |
| | `degraded` | No source reports degradation yet, so it reads 0 |
| `knowledge` | `described`, `withGaps`, `unknown` | Partitions `services`. A service with two gaps counts in two kinds and once in `withGaps` |
| `knowledge.gaps` | `noSummary`, `noDomain`, `noInterfaceDocs`, `noReadiness`, `notDeployed`, `unverifiedCapability` | Services per gap kind. `notDeployed` counts only when every source reporting targets is complete |
| `knowledgeItems` | | How many `knowledge` attention items the gaps and recent takeovers raise; the count on the overview tile |
| `match` | `services`, `dependencies`, each `matched` · `expectedOnly` · `observedOnly` · `insufficient`; `percent`, `coverage`, `completeness`; `resources` (see [resources through offerings](#resources-through-offerings)) | How far what the contracts declare is from what runs. `percent` is matched over what Pacto can observe and `coverage` is what Pacto can observe over everything counted; both are absent when their base is 0. An inferred service and a runtime call no contract declares are `observedOnly`; a stale or quarantined target is never proof a service runs |
| `crossEnvironmentCalls` | | How many `cross-environment` attention items there are; the count on the overview tile |
| `coverage` | `evaluated`, `required`, `reporting`, `notReporting` | Assertions summed over the targets that report coverage; `notReporting` counts targets whose source reported none |
| `staleCompliantTargets` | | Of `compliantTargets`, how many rest on stale evidence |

### Declared and observed match

The overview's `match`, each group of the [fleet map](impact-what-if.md#the-headline-figures) and each
coverage record count services and dependencies in four states:

| State | A service | A dependency |
|-------|-----------|--------------|
| `matched` | Declared, with a visible target that is neither stale nor quarantined | Declared and observed |
| `expectedOnly` | Declared and running nowhere, counted only when Pacto sees every place it could run | Declared and never observed by a source that could see it |
| `observedOnly` | Inferred: running with no contract | Observed and declared by no contract, or with an inferred service on one end |
| `insufficient` | Anything else, such as a service whose only targets are stale | No observation can judge it |

`percent` is `matched` over `matched`, `expectedOnly` and `observedOnly`, and
`coverage` is that sum over every service and dependency counted. With nothing
observable neither is given, so the dashboard reads "Pacto observes nothing
yet". Golden paths, external systems and dependencies on services you cannot
see are left out, and a configuration reference has no verdict.

Grouped by environment, a node is a service running in that environment. It
is `matched` when its revision declares the environment or declares none, and
`observedOnly` when it declares other environments only. A revision that
declares an environment it runs nowhere in is `expectedOnly` only when Pacto
sees every place it could run, else `insufficient`. A dependency counts in an
environment when both ends run there; its observation stays per service.

### Resources a service consumes { #resources-a-service-consumes }

The service page's **Resources** section, `pacto fleet entity service <key>`
and `pacto_fleet_entity` list every resource a service consumes:

| Field | Shows |
|---|---|
| `provider`, `offering` | The linked provider and its offering |
| `requested` | The configuration, provider revision and values the service asks for |
| `provisioning` | The phase per environment, with the adapter and whether it is signed |
| `consumption` | Usage and cost: `reported`, `unknown` or `not-reported` ([usage reports](#usage-reports)) |

A Failed resource leaves the service's compliance unchanged and raises
`PROVISIONING_FAILED` in the `provisioning` attention category;
`PROVISIONING_STALE` means the last report is older than the freshness window,
`PROVISIONING_EXPIRING` that the resource expires within 14 days and
`PROVISIONING_NOT_READY` that the provider says why it is not ready yet.

#### Follow provisioning status { #follow-provisioning-status }

The Offerings page, `pacto fleet entity offering postgresql` and
`pacto_fleet_entity` show each consumer's provisioning status per environment,
with its producer, source and report time. The status is Unknown when:

- no provider has reported for that use;
- the newest report is older than 24 hours or about an older revision;
- its adapter has been [silent](#adapter-liveness) for three hours;
- two producers with current reports disagree (`PROVISIONING_CONFLICT`).

### Resources through offerings

Each [managed resource](#managed-resources) of an
external system is **through an offering** only when a verified, current
`ResourceProvisioned` record names it, by its object, its verified Crossplane
claim or its full identity, and comes from the provider of the offering its
consumer uses. An object or claim matches only a record whose environment
places the consumer on the resource's cluster. Every other resource is
**outside contract**, including one whose record is stale, unsigned or from
another provider, so an unknown never counts as through an offering. The
record's `provider` must be the offering provider's service name: an adapter
slug such as `aws` or `crossplane` leaves the resource outside contract.

When a source read any managed resource, the overview's `match` carries
`resources`: `throughOfferings` over `discovered`, with `percent`, which the
Overview reads as "Resources through offerings: 3 of 7". The
[fleet map](impact-what-if.md#the-headline-figures) badges an external system that has resources
outside contract, and `pacto fleet entities --outside-contract` (MCP
`outside_contract`) lists those systems.

Two paths lead into a contract, both through `pacto block publish service --start external:<identity> --offering` or the
External page: join an offering that already has providers, or propose a new
one. The claim records the offering as intent in
`run.pacto.external.offering`, never as `service.offering`, and joining an
offering another team provides, or one whose providers were not all read,
writes a `draft-<n>` a member of that team accepts. The
resource stays outside contract until the offering's adapter reports it.

### Contract completeness

`pacto validate`, `pacto_check`, a service's detail and the fleet answers
carry `contractCompleteness`: how much of a service its contract declares, in
eight sections. A section reads `declared`, `inferred` (the contract does not
fully declare it and the inferred record holds a field for it), `missing`,
`unknown` or `not-applicable`, and a gap the inferred record can fill carries `declare`,
the YAML to add.

| Section | Applies when | Declared when |
|---------|--------------|---------------|
| `interfaces` | the contract declares an interface or Pacto infers one or a port | every interface names a document (`ref`) |
| `configuration` | the contract declares a configuration or Pacto infers configuration fields | every configuration has a schema or a reference (`ref`); values alone read `missing` |
| `dependencies` | the contract declares a dependency or Pacto infers one | every dependency accepts a version range |
| `owner` | always | the contract names an owner |
| `summary` | always | the contract declares `service.summary` |
| `domain` | always | the contract declares a business domain |
| `runtime` | the contract declares a workload or Pacto infers the workload or a health check (an image alone does not count) | it declares the workload and a health capability |
| `readiness` | the service is no golden path | the contract carries a readiness assessment with at least one claim |

`percentComplete` is declared sections over sections that apply; `inferred`
and `unknown` count only in the base, so neither is ever complete. An owner
that only an attestation or an inference names reads `inferred`. A section
the contract declares only in part (an interface with no `ref`, a workload
with no health capability) reads `missing`, even when Pacto infers more of it. The fleet
figure is the mean over the services Pacto can judge, with `judged`,
`unknown`, `fullyDescribed` (every section that applies is declared) and the
three sections most often `missing` as `mostMissing` (an `inferred` or
`unknown` section never counts there, so each figure matches the services its
link selects).

The knowledge gaps keep their filters and attention items and land in the
checklist:

| Gap or cause | Section |
|--------------|---------|
| `no-summary`, `SUMMARY_UNKNOWN` | `summary` missing, or unknown |
| `no-domain`, `DOMAIN_UNKNOWN` | `domain` missing, or unknown |
| `no-interface-docs`, `INTERFACE_DOCS_UNREAD` | `interfaces` missing, or unknown |
| `no-readiness` | `readiness` missing |
| `not-deployed`, `PLACEMENT_UNKNOWN` | a note on `runtime` |
| `unverified-capability` | a note on `runtime`: declared, not verified |
| `CONTRACT_UNREADABLE` | every section unknown |

### Owner and domain summaries

Each row of the overview's `byDomain` carries `services`, `targets`,
`nonCompliant`, `failingHealth`, `unknown`, `stale`, `unowned`,
`ownerUnknown`, `notDeployed` and `withGaps`. Domains are ranked by
non-compliant targets, then failing, unknown, unowned and services with gaps.

An owner or domain page's summary adds `health`, `knowledge`, `readiness`,
`notDeployed`, `placementUnknown` (services with no visible target whose
placement Pacto cannot see, never counted in `notDeployed`),
`unresolvedDependencies` (declared dependencies that resolve to no known
service) and `undeclaredDependencies` (observed calls no contract declares).

Owner and domain list rows carry `unknown`, `stale`, `failingHealth` and
`withGaps` service counts beside `nonCompliant`, over the services an owner
owns outright or every service of a domain. `sort=health` ranks them by
non-compliant, failing, unknown, stale and gap services; `sort=gaps` puts the
rows with the most services that leave knowledge out first.

### Filters

| Filter | Values | Lists |
|--------|--------|-------|
| `gap` (`--gap`) | `no-summary`, `no-domain`, `no-interface-docs`, `no-readiness`, `not-deployed`, `unverified-capability`, `unknown` | Services with that gap, or those whose knowledge Pacto cannot judge |
| `ownership` (`--ownership`) | adds `unknown` | Services with no owner claim whose contract Pacto cannot read |
| `sourceHealth` | adds `incomplete` | Sources that are partial, stale or unavailable; the overview's Incomplete sources entry point opens it |
| `sort` (`--sort`) | adds `gaps` | Owners and domains with the most services that leave knowledge out first |

### Attention categories

Attention items fall into these categories, worst first. The dashboard's
sidebar badge counts only items above `info`.

| Category | Code | Severity |
|----------|------|----------|
| `non-compliant` | `NON_COMPLIANT` | error |
| `non-compliant` | `CAPABILITY_ABSENT`, a trusted producer reports an extension capability absent | error |
| `invalid` | `INVALID_CONTRACT` | error |
| `cross-environment` | `CROSS_ENVIRONMENT_CALL`, a workload in one environment calls a workload in another; a warning when last seen outside the recent window | error |
| `cross-environment` | `CROSS_ENVIRONMENT_PREVIEW_CALL`, the callee's environment is a preview | warning |
| `health` | `HEALTH_FAILING`, a target whose own health check is failing | warning |
| `provisioning` | `PROVISIONING_FAILED`, a provider reports a resource Failed | error |
| `provisioning` | `PROVISIONING_STALE`, the last report about the current revision is stale | warning |
| `provisioning` | `PROVISIONING_EXPIRING`, the provider says the resource expires within 14 days, or it expired | warning within 14 days, error once past |
| `provisioning` | `PROVISIONING_NOT_READY`, a current report says the resource is `Requested` or `Provisioning` and gives the provider's reason, such as a composition's `Composed` `False` reason; the item names it | warning |
| `provisioning` | `NoBackup`, a database whose offering keeps backups runs with no backup attached and records its changes in no bucket, so its data cannot be restored if it is lost | warning |
| `unknown` | the cause: `COLLECTION_FAILED`, `HEALTH_FAILING`, `EVIDENCE_STALE`, `OBSERVATION_UNSUPPORTED`, `EVIDENCE_INSUFFICIENT` or `EVIDENCE_MISSING`, else `UNKNOWN` | warning |
| `stale` | `STALE_EVIDENCE` | warning |
| `unknown`, `stale` | `EXTENSION_UNREPORTED`, no fresh producer report on an extension capability of a revision in use | warning |
| `unresolved` | `UNRESOLVED_DEPENDENCY` | warning |
| `out-of-range` | `DEPENDENCY_RANGE_UNSATISFIED` | warning |
| `lifecycle` | `DEPENDENCY_SERVICE_DEPRECATED`, a provider the consumer's range reaches is deprecated | warning |
| `lifecycle` | `DEPENDENCY_SERVICE_SUNSET`, that provider is past its sunset | error |
| `lifecycle` | `SUCCESSOR_OUT_OF_RANGE`, the consumer's range excludes the provider's successor | error |
| `undeclared` | `DEPENDENCY_UNDECLARED`, a runtime call no contract declares | warning |
| `undeclared` | `UNCONTRACTED_CALLER`, a caller with no contract | info |
| `golden-path` | `GOLDEN_PATH_DEPLOYED` | warning |
| `readiness` | `MISSING_READINESS` | info |
| `knowledge` | the gap: `NO_SUMMARY`, `NO_DOMAIN`, `NO_INTERFACE_DOCS`, `NOT_DEPLOYED` or `UNVERIFIED_CAPABILITY`; or the cause of an unknown service: `CONTRACT_UNREADABLE`, `INTERFACE_DOCS_UNREAD`, `SUMMARY_UNKNOWN`, `DOMAIN_UNKNOWN` or `PLACEMENT_UNKNOWN`; or `INFERRED_REPLACED`, an inferred service a contract took over: a Pacto target's takeover shows for 24 hours, a declaration's hand-over stays while the declaration holds; or `INFERRED_PROVIDER`, services check a range against an [inferred contract](#inferred-contracts); or `EXTERNAL_CHANGED`, an external system's checked inferred contract moved its OpenAPI digest (warning) or clients | info |
| `unowned` | `UNOWNED_SERVICE` | info |
| `cluster` | `CLUSTER_ISSUER_DIFFERS`, member clusters read under a group mapping: their apiservers refuse the hub's sign-in issuer, or the hub exchanges no token | warning |
| `unowned` | `UNOWNED_EXTERNAL`, an external system with consumers that no declared contract claims, or whose claiming service has no verified owner | info |
| `vulnerability` | `VULNERABILITY_OPEN`, a running revision carries an open advisory that no trusted VEX statement clears and no signed exception accepts; the item names the package, its version, the fixed version and the exceptions and VEX statements in force | error for critical or high, warning for medium or unknown, info for low |

A revision with no readiness assessment raises a `readiness` item, so
`noReadiness` raises no `knowledge` item. A service whose contract Pacto cannot
read raises one `knowledge` item and no `unowned` item. The Overview tile
"Undeclared runtime dependencies observed" opens both kinds of `undeclared`
item. `UNOWNED_EXTERNAL` items rank by how many services use the system, most
first, ahead of the services with no owner; a restricted view counts the
consumers it hides and never names them. Each one is routed to the
installation's default approvers for routing only, which grants no right. The
Overview tile "Services and external systems with no owner" counts both kinds
of `unowned` item.

`nextAction` names the operation that fixes an item, `{verb, tool, args, cli}`:
`cli` is the command a person runs (always set) and `tool` the MCP tool,
named only when the answering server registers it.

- `edit-contract` (`pacto_edit`, `pacto ci`) on `DEPENDENCY_UNDECLARED`,
  `UNOWNED_SERVICE` (when a contract could be read), `INVALID_CONTRACT`,
  `MISSING_READINESS`, `DEPENDENCY_RANGE_UNSATISFIED`, `GOLDEN_PATH_DEPLOYED`,
  `INFERRED_REPLACED`, an `UNCONTRACTED_CALLER` with no workload Pacto can
  name and a range that excludes a provider's successor.
- `declare` (`pacto_block_plan`, `pacto block plan service --start workload:<workload> --namespace <ns>`) on
  an inferred service's `INFERRED_PROVIDER` and an `UNCONTRACTED_CALLER` whose
  workload Pacto can name. The dashboard links it to the inferred service's
  [Declare panel](investigate-a-problem.md#declare-an-inferred-service).
- `claim` (`pacto_block_plan`, `pacto block plan service --start external:<identity> --owner <team>`) on
  `UNOWNED_EXTERNAL` and an unclaimed external system's `INFERRED_PROVIDER`
  ([claim an external system](#claim-an-external-system)).
  A claimed one's `INFERRED_PROVIDER` carries `edit-contract`, to point the
  ranges at the claimed contract, and one a service you cannot see claims
  carries none.
- `provision` (`pacto_delivery_operation_plan` with `args` `{type, namespace, stage}`,
  `pacto delivery plan --type provision --stage <stage> -n <ns>`) on
  `PROVISIONING_FAILED`, `PROVISIONING_EXPIRING` and a resource that differs
  from its request. The tool and `args` appear only when an MCP server that
  serves delivery finds the one Stage of the service in that environment;
  otherwise `cli` is `pacto delivery status --service <name>`, which lists
  the Stages.
- `accept` and `approve-cluster` are reserved verbs.

Pacto infers it from the item's code, beside the `nextStep` prose. It grants
nothing, and an unknown, stale, unresolved or non-compliant item carries
none.

### Freshness

`pacto fleet`, `pacto mcp` and `pacto impact` mark target
evidence older than 24 hours as stale by default, like the dashboard.
`--freshness 0` skips the check, and every answer then carries the
`FRESHNESS_NOT_EVALUATED` limitation, so a stale count of zero never reads as
"nothing is stale". The limitation does not change `completeness`.

## Clusters and target keys { #operational-graph-clusters }

This page describes how the [operational graph](how-pacto-works.md#three-identities) keys
targets when it reads more than one cluster, how old keys keep resolving and
where each cluster name comes from. The live Kubernetes source, a
[target-state file](#what-a-target-state-fixture-looks-like)
with a `cluster` block and an [Evidence Server](#clusters-that-accept-evidence) each
report a cluster. [Multi-cluster](multi-cluster.md) covers reading several
clusters and what each signed-in person sees in each.

### Key forms

A target key names one target as `<scope>/<kind>/<name>`. The cluster
component appears only when the snapshot holds more than one cluster: then each
target with a known cluster gains a leading component, the UID of that
cluster's `kube-system` namespace. Every component is escaped the same way. A
snapshot that reads a cluster lists it in `clusters`, with the sources that
reported it.

| Snapshot | Key of the `payments` Deployment |
|---|---|
| Zero or one cluster | `payments/kubernetes/payments` |
| Two or more clusters | `9f1c4e2a-…/payments/kubernetes/payments` |
| Two or more clusters, target with no known cluster | `_/payments/kubernetes/payments` |

The `_` component never names a real cluster, so a target with no known
cluster keeps a key of its own.

### Resolving a key

| You ask for | Answer |
|---|---|
| A 3-part key with zero or one cluster | That target |
| A 3-part key that one cluster matches | That target, under its 4-part key |
| A 3-part key that one cluster matches while a source is unavailable or partial | That one candidate to choose; the missing source may hold another |
| A 3-part key that several clusters match | The candidates; nothing is guessed |
| A 4-part key with zero or one cluster | The 3-part target in that cluster |
| A 4-part key whose target has no known cluster | That target as the one candidate, with the reason |
| A `_` key with zero or one cluster | The 3-part target with no known cluster |

On an ambiguous key the dashboard API answers `409 Conflict` with one
`candidates` detail per target (the key as `value`, its label as `message`),
and the dashboard page lets you choose. Name ambiguity keeps `422`. The CLI
and MCP print the candidates; the CLI exits 1:

```text
ambiguous target key: this target key names targets in more than one cluster; choose one; candidates:
  us-prod / payments / payments   77ad01b3-…/payments/kubernetes/payments
  eu-prod / payments / payments   9f1c4e2a-…/payments/kubernetes/payments
```

A candidate list holds only targets your view may see, and every candidate
key opens its own target.

### Cluster names

A target with a cluster component is shown as `eu-prod / payments / payments`.
The name is display only, and `clusterNameSource` says where it came from:

| `clusterNameSource` | Name |
|---|---|
| `node-label` | A node label that holds the cluster name, such as `alpha.eksctl.io/cluster-name` |
| `context` | The kubeconfig context name |
| `file` | The `cluster.name` of a target-state file |
| `uid` | The first 8 characters of the UID |

A name the live source read always wins over a name another source reported,
and a reported name carries `clusterNameReportedBy`. A reported name is at most
63 bytes; a name the live source read is at most 253, so an EKS ARN context
name fits. When two clusters resolve to the same name, each name gains the
first 8 characters of its UID, such as `eu-prod (9f1c4e2a)`. Renaming a cluster keeps
its UID; a rebuilt cluster has a new UID and so new keys.

### Targets with no cluster

`CLUSTER_UNKNOWN` names a source whose targets carry no cluster id. With
several clusters it makes that source partial. With one cluster it does so
only when such a target merged into a clustered one; otherwise it is
informational. With no known cluster it never appears.

### Migrating stored keys

A stored 3-part key keeps working while one cluster matches it, and an old
dashboard link redirects to the canonical one. Store the key an answer
returns. A 4-part key never becomes ambiguous.

### Clusters that accept evidence

The operator sets `--cluster-id`, the UID of the `kube-system` namespace, and a
name when it has one. Each accepted record carries the id of the cluster that
accepted it, which may differ from where the subject runs. One subject has
exactly one accepting server, the single-writer rule behind replay protection.
Two sources that report one record with two clusters raise `CLUSTER_CONFLICT`.

The targets endpoint answers `pacto.dev/evidence-source/v5` when it carries a
cluster, and older readers accept only v2 to v4: upgrade them before you set
`--cluster-id`.

With the operator chart's `registry` set, accepted targets reach CI through
the operator's signed target snapshot. The server still needs
`evidence.enabled`, its subjects and its trust config.

### How a target matches a revision

A target can exist before Pacto knows which revision it runs, so every target records how it was matched:

| Match | What Pacto knows |
|-------|------------------|
| `exact` | The target's content digest matches a revision's. This is the revision running there. |
| `inferred` | A unique match by mutable tag or version suffix. Probably right and unproven. |
| `ambiguous` | Several revisions match that tag. Pacto links none, and the target carries `REVISION_LINK_AMBIGUOUS`. |
| `unresolved` | Nothing matched, or the target's identity contradicts itself. No link, and a limitation on the target says so. |

The snapshot and `pacto fleet get --target` JSON carry `revisionMatch`, set only to `exact` or `inferred`: **a missing `revisionMatch` means ambiguous or unresolved**, and the target's `limitations` say which. The entity API the dashboard reads (`GET /api/fleet/entities/target?key=…`) carries `linkState` with all four values.

## Inferred services { #operational-graph-inferred }

This page describes how the [operational graph](how-pacto-works.md#three-identities) shows
the workloads a cluster runs before anyone writes a contract for them, what
Pacto reads from each one and what an inferred service never does. The other
sources are in the [operational graph reference](#sources).

### The workload source

With `--k8s`, and in the dashboard next to the operator, a second source reads
every Deployment, StatefulSet, DaemonSet and CronJob of the cluster, or of the
namespaces you name. Its id is the Kubernetes source id followed by
`-workloads`, `k8s-workloads` without one, and its kind is
`kubernetes-workloads`. Each workload no Pacto resource targets joins the graph
as an inferred service with its image, its
container ports and its readiness, liveness and startup probes, each with the
object path Pacto read it from.

The source needs `list` on `deployments`, `statefulsets` and `daemonsets` in
the `apps` group and on `cronjobs` in the `batch` group, plus the
[grouping](#what-pacto-reads-to-group) kinds.
Listing a workload also returns every inline `env[].value` of its pod
template, `kube-system` included. Pacto reads no environment variable, Secret,
ConfigMap, command, argument or header, and no annotation other than the
[grouping](#groups-and-repositories) ones, and drops those values before
anything is stored or served. It cuts a probe path at the first `?` or
`#`, because probes often carry tokens there, and drops an image or a probe
path that holds a control character or runs past 512 or 256 characters. The
workload lists each such field in `dropped`, and one `SOURCE_RECORD_INVALID`
limitation per source counts those workloads.

| Limitation | Meaning |
|---|---|
| `PACTO_CRD_NOT_INSTALLED` | The cluster serves no Pacto CRD. The Kubernetes source reads no target and is partial; the workloads still show as inferred services |
| `INFERRED_SERVICES_CAPPED` | A source reported more than 5000 workloads. The rest are left out and the source is partial |
| `DECLARATION_UNVERIFIED` | Pacto could not read the Pacto resources of the inferred service's namespace, so a contract may describe it. The service carries `declarationUnverified`, one limitation per source counts them and the Overview counts them as `inferredUnverified` |
| `INFERRED_REPLACEMENT_AMBIGUOUS` | More than one declared service targets the workload or names it in its declaration, a target of unknown cluster names it in a snapshot of several clusters, or a declaration names it with no cluster in a fleet of several clusters. The workload stays an inferred service; see [When a contract takes over](#when-a-contract-takes-over) |
| `INFERRED_LINK_IGNORED` | A declaration names the workload but hands nothing over: no accepted person signed it or the source checks no signatures, a Pacto target runs as the workload, the workload is in a namespace where the service has no target, its cluster contradicts the fleet's, or a newer revision ships an inferred record Pacto cannot read. The workload stays an inferred service; see [When a declaration replaces an inferred service](#when-a-declaration-replaces-an-inferred-service) |
| `LINK_VERSION_AMBIGUOUS` | Several release versions of a service record the images a linked workload runs, or its pods run the images of different versions. The newest is linked and `pacto impact` reads the workload as an unverified consumer. A `pacto` older than this release reads a target snapshot's linked workload as a consumer at the newest version; see [When a running image links a contract](#when-a-running-image-links-a-contract) |
| `SUBJECT_REPLACED` | `pacto impact --event` was asked about the key of an inferred service a declared service replaced, and answers for the declared service |
| `SERVICE_INFERRED` | The answer is about an inferred service. `pacto fleet graph` and `pacto impact --event` answer partial, since no contract can depend on it; `pacto fleet explain` lists it as a reason |
| `SERVICE_GROUP_AMBIGUOUS` | Two groups of one rule claim the workload, so it stays ungrouped; see [Groups and repositories](#groups-and-repositories) |

The check is conservative. A Kubernetes source that reads every namespace
verifies its workloads only when it is `available`, so one invalid Pacto
resource leaves every inferred service of that cluster unverified. A source
scoped to a namespace list verifies the namespaces it read.

### Declared and inferred services

Every service record carries `declaration`: `declared` when a contract revision
or a Pacto target describes it, `inferred` when Pacto only sees a
workload. An inferred service's name is the workload's
`k8s:<namespace>/<kind>/<name>`, such as `k8s:shop/Deployment/billing`; with
more than one cluster the cluster id comes first, as in
`k8s:<cluster>/shop/Deployment/billing`. Its domain and summary read unknown
and its status is empty.

- `--declaration inferred` on `pacto fleet entities` and `pacto fleet search`,
  and `declaration` on `pacto_fleet_entities` and `pacto_fleet_search`, keep
  only inferred services; `declared` leaves them out. With no filter the
  listing marks them. Entity and search rows carry `declaration` and inferred
  rows carry `image`.
- An inferred service never satisfies a dependency, never counts as a consumer
  in impact and never clears a gate or a promotion. A dependency named exactly
  like one stays unresolved.
- A workload source reports no consumer, so when it is unavailable or capped
  the snapshot reads partial but impact and promotion answers do not; its
  limitation still shows.
- An inferred caller of a declared service stays an uncontracted caller, so
  `BlockerMissingContract` still fires. The caller carries the inferred
  service's key in `entity` and its `UNCONTRACTED_CALLER` attention item in
  `caller`.
- The facts `services.declared` and `services.inferred` count the declared
  and the inferred services; every other service tally counts declared
  services only.
- The detail lists the declared services the workload was seen calling.
  `callsObserved` is `false` when no source that reports calls covers its
  cluster, and an empty list then means unknown.
- A restricted view shows an inferred service only to a viewer whom Kubernetes
  lets list both Pactos and that workload kind in its namespace. Hidden ones
  are counted and never named. An uncontracted caller whose inferred service
  is hidden is left out too, and the declared service it calls counts it in
  `hiddenDependents`, even when you may list Pactos in the caller's namespace.

### Contributed services

A tool that [writes a source](any-platform.md#write-a-source) contributes inferred services
as signed records.

- A contributed service is `declaration: inferred` too, keyed under its
  producer's repository, such as `ghcr.io/acme/pacto-inferred/my-platform/checkout`.
  Its record carries `contribution`: the producer, the record's ref and key,
  when the producer made it (`asOf`), when Pacto read it and whether it is
  `stale`.

- `pacto fleet get` prints `Contributed by my-platform from <ref>, recorded 3h ago,
  read 2m ago; inferred, never clears a gate`. The dashboard opens it on the
  service page with one discreet mark beside its name and only the
  `open-graph` action.
- Its `dependencies[<name>]` fields resolve against the services declared in
  the producer's registry. They are inferred edges with `compatibility:
  unknown`: impact lists the service as an inferred consumer and the verdict
  never moves.
- It has no target and its status is `Unknown`, so it never reads Compliant.
- A record older than the freshness window, one that says no creation time or
  is dated in the future, and one read because a newer version was refused,
  reads stale.
- When a contract declares the same name in the producer's registry, the
  contract wins: the record is dropped and `CONTRIBUTION_SUPERSEDED` counts it.
  A record whose `pacto.yaml` declares more than its name and version, carries
  a `declaration` or sits in another producer's repository is refused with
  `CONTRIBUTION_REFUSED`.

### Groups and repositories

Every inferred service carries `workload.group`, the group the cluster already
puts its workload in. Pacto reads it from the workload's own labels,
annotations and field managers, and the first rule with a claim wins:

| Rule | Read from | Label |
|---|---|---|
| `argocd` | The `argocd.argoproj.io/tracking-id` annotation or the `argocd.argoproj.io/instance` label; with neither, `app.kubernetes.io/instance` written by an `argocd` field manager | `Argo CD Application argocd/cart` |
| `flux-kustomization` | The `kustomize.toolkit.fluxcd.io/name` and `/namespace` labels | `Flux Kustomization flux-system/apps` |
| `flux-helmrelease` | The `helm.toolkit.fluxcd.io/name` and `/namespace` labels | `Flux HelmRelease observability/log-shipper` |
| `helm` | The `meta.helm.sh/release-name` and `/release-namespace` annotations, unless a Flux HelmRelease claims the workload | `Helm release shop/exporter` |
| `part-of` | The `app.kubernetes.io/part-of` label, in the workload's namespace | `part-of checkout in shop` |
| `instance` | The `app.kubernetes.io/instance` label, in the workload's namespace | `instance cart in shop` |
| `workload` | None of the above | `This workload only` |

The group carries `rule`, `namespace`, `name`, `from` (what Pacto read),
`label` and `key`, `rule/namespace/name`, with the cluster first in a snapshot
of several clusters. `pacto fleet entities --group`, `group` on
`pacto_fleet_entities` and `GET /api/fleet/entities?group` take the key, which
`pacto fleet entity` prints on its `group key` line. The
dashboard shows the group and repository in the Workload section of the
inferred service page.

#### Ambiguous groups

When two claims of one rule name different owners, such as a tracking id and
an instance label naming two Applications, Pacto merges nothing. The workload
keeps its own `workload` group, reads `Ungrouped` and says in `ambiguous`
which claims disagree. A lower rule never decides instead. The service carries
`SERVICE_GROUP_AMBIGUOUS`, and one limitation per source counts those
workloads. An Argo CD instance with no namespace that matches several
Applications stays ungrouped the same way, and the reason says neither how
many match nor where.

#### Repositories

`workload.repositories` lists at most five source repositories, each with
`url`, `path`, `from`, `namespace` and `kind`; `dropped` names each one past
five. An Argo CD Application gives
`spec.source.repoURL` and each `spec.sources[].repoURL`, read as in
`Application argocd/cart spec.source.repoURL`. A Flux Kustomization or
HelmRelease gives the `spec.url` of the GitRepository it deploys from. Every
grouping label is metadata the workload's writer controls, so a repository
attaches only when the object's own status lists the workload: the
Application's `status.resources`, the Kustomization's inventory or a
HelmRelease that installs into the workload's namespace. Helm releases and
label groups name no repository. Pacto drops the credentials, query and
fragment of every URL and never writes to Git.

When a group names a repository Pacto cannot show, `repositoryUnknown` says
why, for example:

- `Application payments/payments-api does not list this workload`;
- `the source is Helm chart redis, not a Git repository`;
- `the source is OCIRepository manifests, not a GitRepository`;
- `no Application named cart was read`;
- `Applications outside the namespaces this source reads`;
- `the cluster does not serve Applications`;
- `Pacto read only the first 10000 entries Kustomization flux-system/apps lists`;
- `Pacto could not discover the Argo CD and Flux APIs`.

A restricted view shows a repository only to a viewer whom Kubernetes lets
list its `kind`, such as `applications.argoproj.io` or
`gitrepositories.source.toolkit.fluxcd.io`, in its `namespace`, whether or not
they can read Pactos there. Anyone else
reads `hidden by your permissions`. A `repositoryUnknown` reason read from a
GitOps object follows the same rule; one that names no object, such as `the
cluster does not serve Applications`, shows to everyone. The group of a workload you can see always
shows.

#### What Pacto reads to group

To group, Pacto reads only the labels and annotations in the table and the
names of the workload's field managers. From Applications, Kustomizations,
HelmReleases and GitRepositories it decodes only names, source fields, Argo CD
`status.resources` and Flux inventory entries, never inline Helm values or
substitutions. The source needs `list` on those four kinds and reports Argo
CD, Flux and Helm as [detected providers](#operational-graph-providers).

### Calls with no contract on one end

A runtime call between two workloads, from a source that reports calls, joins
the graph as an `inferred` edge when at least one of its ends is an inferred
service. The other end can be a declared service, another inferred service or
an external system. The edge carries the call count, the first and last time it
was seen and each source that saw it.

- Inferred edges live in the snapshot's `inferredRelationships`, apart from
  `relationships`. They never satisfy a dependency, never count as a consumer
  in impact and never clear a gate or a promotion.
- An inferred caller of a declared service is both an inferred edge and an
  uncontracted caller, so `BlockerMissingContract` still fires.
- An end Pacto cannot resolve still raises `OBSERVED_IDENTITY_UNRESOLVED`, and
  a call from a workload to itself is dropped. In a snapshot of several
  clusters, both `k8s:` ends of a call gain the cluster of the source that saw
  it.
- When impact reads trace edges, an inferred caller of the changed service is
  never a consumer: the answer names it in an `OBSERVED_IDENTITY_UNRESOLVED`
  limitation and stays partial.
- `pacto fleet graph` and `pacto_fleet_graph` list these edges with their
  sources, and the dashboard graph draws them in the inferred style. The
  neighborhood shows them in the default expected and observed views.
- A restricted view drops an edge whose inferred end it hides and counts that
  end once in `hiddenDependents` or `hiddenDependencies`, even when the same
  workload is also an uncontracted caller.

Calls Istio, Linkerd or Cilium Hubble record join inferred services the same
way; see [Calls a service mesh records](#operational-graph-mesh).

### When a contract takes over

When a Pacto resource's target runs as a workload Pacto showed as an inferred
service, that workload stops being one. Its observed calls resolve to the
declared service from then on, even when no source lists the workload. When the workload's `creationTimestamp` is
more than 10 minutes earlier than that of every Pacto of the service that
targets it, the cluster shows the workload ran with no contract first, and the
snapshot records a replacement in `replacements`: `from` the
inferred key, `to` the declared service, `link: pacto-target`, the `target` and
`at`, when the Pacto was created. A Pacto created before its workload, or
within 10 minutes after it as an install that applies the Pacto last does, or
a missing creation time, records nothing. Pacto keeps no snapshot history, so a
Pacto deleted and created again records a fresh replacement.

- The service answer and page list `replaces`, the newest first. For 24 hours after `at`, an
  `INFERRED_REPLACED` attention item in the `knowledge` category names the
  replacement, and the Overview knowledge tile counts it.
- `pacto fleet get`, `pacto fleet graph`, their MCP tools and the dashboard
  entity page answer an old inferred key with the declared service and
  `replacedFrom`. `pacto impact --event` and `pacto_impact` answer for the
  declared service and add `SUBJECT_REPLACED`. Other queries, the dashboard's
  impact event among them, answer not found for it.
- When two declared services target the workload (counting a target of
  unknown cluster that names it), or a target's cluster is unknown in a
  snapshot of several clusters, nothing is merged: the workload
  stays inferred and the answer carries `INFERRED_REPLACEMENT_AMBIGUOUS`.
- A restricted view shows a replacement only when it shows both services.

```text
$ pacto fleet graph k8s:shop/Deployment/cart --k8s
k8s:shop/Deployment/cart was replaced by shop/cart 3m ago (linked by Pacto shop/cart target)
dependencies of shop/cart (1 node(s)):
    k8s:shop/StatefulSet/ledger (depth 1, inferred)
  cart -> k8s:shop/StatefulSet/ledger  inferred (observed by kernel, mesh)
```

### When a declaration replaces an inferred service

When a person declares a service from its inferred twin with
[`pacto block publish service --start workload:<name>`](integrations/kubernetes/delivery-setup.md#declare-a-running-service), the declared
bundle's `pacto.inferred.yaml` names that twin in `declaration.inferredFrom`.
The fleet then shows one service: the inferred service stops being listed, its
observed calls as caller and as callee resolve to the declared service, and
`replacements` records `link: inferred-from` with the `revision`, `by` (the
person who signed it) and `workload` (what the twin showed, when a source
reported it).

- **Signer rule.** A hand-over needs a signature the fleet verified whose
  subject and issuer are those of the declaration's asker signing as a person.
  The installation signer rule must also allow that person
  ([`delivery.identities.signers`](integrations/kubernetes/delivery-setup.md#delivery-signed-approvals)).
  The same rule accepts an offering revision a person declared, on the
  provision gate and the consumable list, scoped by the entry: its
  `repositories` patterns name the registry repositories its people may
  declare offerings at, and an entry with none covers only the offerings at
  a repository the owner policy's `teamRepositories` give to a team the
  person belongs to. The owner comes from that cluster-held policy, never
  from the team a bundle names. A repository no team claims is covered by no
  such entry, two teams claiming one repository make the owner policy
  unreadable, and an unread owner policy reads as unknown.
  Only a registry read checks signatures, so a hand-over never happens in a
  `--local` fleet or from the Kubernetes source alone. Otherwise the twin stays
  inferred and `INFERRED_LINK_IGNORED` says why and names the fix.
- **Name and repository.** An offering revision is accepted only when its
  service name is the last segment of the repository it was read at. The
  consumable list, the provision and environment gates and a binding's base
  all apply this rule, so a bundle never joins another service's offerings
  under a name its repository does not hold.
- **Publisher rules.** A CI signer that a publisher rule, the derived rule
  or the signed policy accepts publishes an offering only into the registry
  repositories of its own team, the scope a person's declaration has. A
  pin belongs to a Stage and covers the services that Stage delivers, so it
  never accepts an offering. The owner policy maps each team to its
  registry repositories (`teamRepositories`) and to its source code
  repositories (`teamSourceRepositories`). Each source entry names an exact
  repository URL, the repository's immutable id and the protected ref its CI
  publishes from:
  `{repository: https://github.com/acme/ledger, id: "689473120", ref: refs/heads/main}`.
  The chart fills `ref` with `refs/heads/` and `delivery.publishers.defaultBranch`
  when an entry names none. The
  owner policy also names the organization's immutable id
  (`sourceOwnerId`). A CI publish is accepted only when all of these hold:
  - the team that owns the offering's registry repository is the one team
    that lists the certificate's source repository;
  - the entry's id equals the certificate's source repository id;
  - the certificate's ref equals the entry's ref, so a feature branch or a
    pull request of the repository publishes nothing;
  - the workflow that signed (the certificate's Build Signer URI) is the
    entry's `workflow`: a path in the repository such as
    `.github/workflows/release.yml`, or a reusable workflow's whole identity
    pinned by commit SHA. With no `workflow`, any workflow of the source
    repository itself at the entry's ref signs, and a shared workflow of
    another repository never does;
  - the event that ran it (the certificate's Build Trigger) is one of the
    entry's `triggers`, `push` when it names none: a `pull_request_target`,
    `issue_comment` or `workflow_run` run carries the protected ref while it
    may build code nobody merged;
  - the certificate's source repository owner id equals `sourceOwnerId`.

  The same rule accepts a service version another edit builds on. An owner
  policy that was not read, or a repository no team or two teams own,
  accepts no CI publish of either kind.

  A pattern is refused when the policy is read. Any org member who can
  create a repository could otherwise match one. So is a source repository
  that two teams list, an entry with no id, and an entry whose ref is not
  one exact `refs/heads/` or `refs/tags/` ref. With the repository id, a
  repository that is renamed away and recreated under the same name, by
  any member of the organization, publishes nothing. With the owner
  id, an organization recreated under a freed name publishes nothing. A
  repository no team owns accepts no CI publish and no person's
  declaration. A rule's `services` and `repository` can narrow this
  further but never widen it. A signer whose certificate attests no source
  repository, such as a person a rule names, never publishes an offering:
  a person's offering is accepted through their declaration. When a
  revision's declarer is not accepted, the same scoped CI signer can still
  accept it.
- **Upgrading.** An installation that publishes offerings from CI must add
  `declare.teamSourceRepositories`, `declare.sourceOwnerId` (for example
  `gh api orgs/acme --jq .id`) and `declare.teamRepositories`, if unset, to
  its chart values. Until then the gate refuses every CI publish of an
  offering, naming the missing mapping, and the operator logs a warning at
  start. A policy that lists a pattern is not read at all.
- **Ambient tokens.** A keyless certificate names the same person for an
  interactive login and for that person's ambient token, such as a cached
  device or application-default credential. An agent that holds such a token
  could sign and push a declaration outside pacto. List in
  [`delivery.identities.interactiveIssuers`](integrations/kubernetes/delivery-setup.md#delivery-signed-approvals)
  the issuers that issue tokens to an interactive login alone: only their
  people may then declare an offering or a service's cluster facts. With the
  list empty, no person's declaration is accepted unless the installation sets
  `declare.allowAnyIssuer: true`, and the chart warns at install. An
  installation upgrading from an earlier release that relied on the empty
  list must set one of the two.
- **Edits start from an accepted version.** A person's edit of an offering,
  a binding, a revision edit or a lifecycle change, starts from the newest
  version the installation accepts. The version it edits never passes on
  its declaration or the cluster facts only a declaration vouches for: the
  new version's declaration is written fresh in the plan and names the
  adapters the person vouches for. An adapter whose conformance rests on its
  own publisher's attestation alone is accepted on that attestation only
  when the declaration names it: the version adds or changes it, a
  person-declared base vouched for it, or the plan named it for the person
  to acknowledge. The base of an offering is always an offering: a newer
  version that drops `service.offering` never stands in for it. When the
  fleet knows an accepted version newer than the base, a newer tag was
  deleted or hidden, and the edit is refused until the tag is restored.
- **Owner-policy revocation window.** A client with no mounted owner policy
  reads it from the signed target snapshots, each fresh for 15 minutes. It
  keeps the newest snapshot time it read per cluster beside its bundle
  cache, so it never takes an older one again. A client that has not read a
  newer snapshot can still take a copy from before a policy change, pushed
  by someone with registry write, for up to 15 minutes after the change.
  Revoke a team member's write access to the registry together with the
  policy change; the operator's gate reads its own mount and has no window.
- **A Pacto target wins.** When a Pacto target runs as the workload, or may run
  as it (two targets name it, or its cluster is unknown), the
  [Pacto target link](#when-a-contract-takes-over) decides and the declaration
  hands nothing over.
- **Ambiguity.** When the declarations of two services name one workload,
  nothing merges: the workload stays inferred with
  `INFERRED_REPLACEMENT_AMBIGUOUS`. In a fleet of several clusters, a claim with
  no cluster merges nothing either.
- **One claim per service.** Only the newest declared revision of a service
  counts. A newer declaration that names no workload retracts the claim; a CI
  publish without a declaration keeps it. A newer revision whose inferred
  record Pacto cannot read may have retracted it, so the claim hands nothing
  over. A service with Kubernetes targets
  claims a workload only in a namespace where one of its targets runs.
- **Attention.** Each hand-over raises an `INFERRED_REPLACED` item in the
  `knowledge` category that asks you to confirm the workload is the service.
  It carries no time and stays while the declaration holds.
- **Fields.** `pacto fleet get`, `pacto fleet explain`, their MCP tools and the
  dashboard read `fields` for a service whose current revision
  carries a declaration or that replaced an inferred service through one: each
  field of the current revision as
  `declared`, `accepted` (with `by`, who signed the accepted declaration),
  `attested` or `inferred`, with its source and `asOf`. A proposed range stays
  `unknown` beside `proposed`. Inferred fields never clear a gate.
- **Restricted viewers.** A viewer sees the replacement only when they may see
  both the declared service and the workload. Otherwise `replacesHidden`
  counts it and no workload key, image, port, probe or cluster source reaches
  them.
- **Dashboard.** The service page keeps the **Replaces** line and adds one
  closed fold, **Where the values come from**; see
  [The service page](investigate-a-problem.md#owner-and-contract).

```text
$ pacto fleet get invoices
Service: invoices
Declared by ana@acme.com from inferred k8s:billing/Deployment/invoices (revision invoices@sha256:...)
Owner: billing
Fields:
  owner         billing    declared
  ledger range  ^2.3.0     accepted by ana@acme.com
  audit range   unknown    proposed ^1.4.0 (fleet, partial)
```

### When a running image links a contract

The operator [links a workload](#linked-workloads)
no Pacto targets to the published contract it runs, by its image digest or its
`pacto.trianalab.io/contract` annotation. With `--detected`, the fleet reads
each such workload as a target of that contract's revision, with a `link`, and
hands its inferred twin over to the declared service.

- **Order.** A Pacto target that runs as the workload, or may run as it, wins
  and the linked target is dropped. A declaration that names the workload
  wins next. A link to another service then adds
  `INFERRED_REPLACEMENT_AMBIGUOUS`.
- **Replacement.** When the workload's `creationTimestamp` is more than 10
  minutes before the operator first linked it, `replacements` records
  `link: observed` with `signal` (`image-digest` or `annotation`), `value`,
  the `target`, the `revision` and `at`, when it was linked. An
  `INFERRED_REPLACED` item names it for 24 hours.
- **Restricted viewers.** A viewer who may not list the workload's namespace
  sees neither the linked target, its link nor its limitations.

```text
$ pacto fleet get payments --k8s --detected k8s:pacto-system/pacto-operator-detected
...
k8s:shop/Deployment/payments is linked to payments by its running image digest sha256:ab12cd34ef56… (observed, 3m ago)
```

## Detected providers { #operational-graph-providers }

This page describes the providers Pacto detected: the systems each
[source](#sources) read evidence from, what
Pacto uses each one for and how sure it is.

### The rows

`pacto fleet providers`, `GET /api/fleet/providers`, `pacto_fleet_status`
(`providers`) and the Detected providers block on Data sources show the same
rows. Each row carries `id`, `source`, `cluster`, `name`, `evidence`,
`usedFor`, `status` and `limitations`, plus `objects` and `objectsTotal` when
the evidence names objects. The evidence never names a namespace.

Each cluster reports at least two rows, from two sources: the Kubernetes
source (such as `prod`) and its workload source (`prod-workloads`).

- **Pacto CRD**: `served (pacto.trianalab.io/v1)` or `not installed`.
  Pacto uses it for declared targets.
- **Kubernetes workloads**: how many Deployments, StatefulSets, DaemonSets and
  CronJobs the [workload source](#operational-graph-inferred) listed. A kind
  it could not list is `unreadable`, never 0, and one it listed in only some
  namespaces reads `at least 12 Deployments (some unreadable)`. Pacto uses it
  for inferred services.
- **Argo CD** and **Flux**: when the cluster serves their APIs, how many
  Applications (Argo CD) or Kustomizations, HelmReleases and GitRepositories
  (Flux) the workload source listed, such as `1 GitRepository, 1 HelmRelease`
  or `no Applications found`. A kind it could not list is `unreadable` and the
  row `partial`. Pacto uses them for service grouping and repository
  provenance; see [Groups and repositories](#groups-and-repositories).
  A cluster that serves neither shows no row.
- **Helm**: how many Helm releases group at least one workload. Pacto reads no
  release Secret, so it uses them for service grouping only. A workload read
  cut short or an unreadable workload kind makes the row `partial`.
- **Promotion**: one row per promoter the installation names in its
  [fingerprints](#fingerprints) and the cluster shows, by the API group of a
  CRD it serves or a workload label or annotation, such as
  `promotion owned by Kargo (API group kargo.akuity.io served)`, which tells
  delivery another tool promotes. When
  discovery fails, a promoter named only by its CRD shows a `partial` row
  that says Pacto could not check. A restricted view lists only the workloads
  you may list.
- **Reporting adapters**: one row per adapter, signed or unsigned, that
  reports provisioning in the target-state file or signed envelopes. A
  producer the Evidence Server's trust config allows to report
  `ResourceProvisioned` or `ResourceUsage` shows in its
  [producer row](#producers) instead.
- **Istio**, **Linkerd** and **Cilium Hubble** (ids `istio`, `linkerd` and
  `hubble`): one row per mesh the cluster's API discovery shows, from its
  mesh source (`prod-mesh`), such as `serves networking.istio.io; calls read
  from Prometheus` or `serves cilium.io; no Hubble Relay found`. Pacto uses
  them for observed edges and external egress. Uncovered namespaces, an
  unreadable Prometheus or Relay and unattributed calls make the row `partial`;
  see [Calls a service mesh records](#operational-graph-mesh).
- **Kernel egress** (`kernel-egress`): when the node agent runs, how many
  nodes that run target pods have one, such as `node agent on 3/4 nodes`.
  Pacto uses it for external egress. Its status is the worst egress coverage
  of the Pactos it read; it names those services, so a view hiding all of
  them shows no row. It is cluster-wide; see
  [Calls that leave the cluster](#operational-graph-egress).

```bash
$ pacto fleet providers --k8s
PROVIDER              EVIDENCE                                             USED FOR
Pacto CRD             served (pacto.trianalab.io/v1)                       declared targets
Kubernetes workloads  412 Deployments, DaemonSets unreadable, 31 CronJobs  inferred services (partial: source prod-workloads could not list DaemonSets in any namespace: forbidden)
```

With two or more clusters the table gains a leading `CLUSTER` column. With no
row and no Kubernetes source it prints `No providers detected: this
view reads no Kubernetes cluster (add --k8s)`. When no source reported a
service or a target, completeness is `empty` and the CLI also prints
`warning: answer is empty` on stderr.

A row can carry `offers`: Pacto integrations that fit the detected provider,
each with an `id`, a one-sentence `text` and a setup guide in `doc`. The Argo CD row offers "Gate every Argo CD sync with one
repo-server plugin" ([setup](integrations/kubernetes/delivery-operations.md#gate-every-argo-cd-sync)),
which the CLI prints as an `offer:` line under the row and the dashboard as a
**Set up** link.

### Fingerprints

`--fingerprints <file>` on `pacto fleet`, `pacto dashboard`, `pacto mcp` and
the other fleet commands, and the chart's `fingerprints` value, name the
workload managers and promoters an installation runs. Each entry names a
`product` and exactly one matcher: a `fieldManager`, `label` or `annotation`
for a manager, and a `crd` (`<plural>.<group>`), `label` or `annotation` for a
promoter. A file holds at most 64 entries. Pacto names no product in code:
the chart's three defaults are entries of an open list, and a private platform is
one more. A promoter entry can also carry an `offer` (an `id`, a `text` that
starts with "Gate every " and an `https` `doc`), which its row lists under
`offers`; the Kargo entries offer
"Gate every Kargo promotion with one shared AnalysisTemplate"
([setup](integrations/kubernetes/delivery-operations.md#kargo)).

```yaml
managers:
  - product: Internal Deployer
    fieldManager: acme-deployer
promoters:
  - product: Kargo
    crd: stages.kargo.akuity.io
    offer:
      id: kargo-analysis-template
      text: Gate every Kargo promotion with one shared AnalysisTemplate
      doc: https://pacto.run/latest/integrations/kubernetes/delivery-operations/#kargo
  - product: Kargo
    crd: warehouses.kargo.akuity.io
    offer:
      id: kargo-analysis-template
      text: Gate every Kargo promotion with one shared AnalysisTemplate
      doc: https://pacto.run/latest/integrations/kubernetes/delivery-operations/#kargo
  - product: Argo CD Image Updater
    annotation: argocd-image-updater.argoproj.io/image-list
  - product: Flux ImageUpdateAutomation
    crd: imageupdateautomations.image.toolkit.fluxcd.io
  - product: Acme Release Train
    annotation: release-train.acme.example/stage
```

A workload one of the managers applies reads `external: <product>` in the
[Stage applier verdict](integrations/kubernetes/delivery-setup.md#which-manager-applies-a-stage).

### Producers

An [Evidence Server source](how-pacto-works.md#collectors-and-the-evidence-boundary) adds one `producer/<id>` row per
producer that reported a target, may report provisioning or usage, or may
contribute records (see [Write a source](any-platform.md#write-a-source)). Its `usedFor`
lists `reported-targets`, `reporting` and `contributed-records`, and its
`asOf` is the newest report or record. The evidence names the repository a
producer contributes from and counts no service, so the row reads the same in
a restricted view.

- **available**: everything it said was read.
- **stale**: its newest target is older than the freshness window (`last
  reported 26h ago`), or its newest record is (`recorded 40d ago`) or says no
  creation time.
- **partial**: its repository holds no record yet, or some records were
  refused, unsigned, tagged with another name or version, or over the bound
  of 200 services.
- **unavailable**: its repository could not be listed, so the evidence source
  reads `partial` with `CONTRIBUTION_UNREAD`.

A producer the server lists with nothing to show gets no row. One read takes
at most 32 contributing producers.

### Registry rows

An [OCI source](#sources) adds one
`Registry <host>` row per registry host it read a contract from. Pacto probes
each host once per process, with the first contract it resolved there, and
keeps the answer until the process restarts.

- **Evidence**: what the probe saw, such as `no Referrers, no _catalog` or
  `Referrers, _catalog`.
- **Used for**: `native-referrers` or `write-once-tags`, then
  `index-listed-by-catalog` or `index-listed-by-tag`. The CLI prints them with
  spaces.
- **Details**: `mode: referrers=<mode> listing=<mode>`, the `auth` scheme of
  the `/v2/` challenge, `artifactType: not checked (read-only probe)` and
  `cosign signatures: not checked`. `asOf` is when the probe ran.

```bash
$ pacto fleet providers --oci oci://ghcr.io/trianalab/pacto/postgresql:17.0.0
PROVIDER          EVIDENCE                   USED FOR
Registry ghcr.io  no Referrers, no _catalog  write once tags, index listed by tag
```

The `_catalog` answer depends on the probe's credentials; the output above is
anonymous. With a GHCR token, which Pacto finds through `gh auth`,
GHCR serves `_catalog` with every public repository on ghcr.io, and the row
reads `no Referrers, _catalog` and `write once tags, index listed by catalog`.

A probe that cannot tell (a network or server error, an answer that is not an
OCI index) reads `capabilities unknown`, is `partial` and carries
`REGISTRY_PROBE_FAILED`. A host whose contracts all
failed to resolve has no row. A registry row never changes the answer's
completeness. A restricted view drops a registry row when it hides every
service read from that host. The
[delivery records reference](integrations/kubernetes/delivery-setup.md#write-once-tags)
explains what each mode means for records.

### Detected rows

With `--detected`, the rows the operator
[detected in a cluster](#detection)
join from a source of kind `detection`: Registry, Cloud, Sign-in, Exposure,
Metrics, Nodes, the Applier, the [trace backends](#trace-backends), the egress readers and the managed-resource readers. Each carries five more fields:

| Field | Meaning |
|---|---|
| `provenance` | Always `inferred` |
| `asOf` | When the operator read it; older than 15 minutes is `stale` |
| `hint` | A command to review, set only when one candidate holds most namespaces, or the Applier proposal. MCP omits it |
| `details` | Other candidates or facts, at most 5 |
| `scope` | `cluster` for a row read cluster-wide |

Detected rows list after the rows a source reported and never clear a gate or
change the answer's completeness. An entry the operator could not read is `unavailable` with a
`DETECTION_<KIND>_UNKNOWN` limitation, and a partial one carries
`DETECTION_<KIND>_PARTIAL`. A row naming a cluster no Kubernetes source of
the snapshot reads carries `DETECTION_CLUSTER_MISMATCH`, and its source
reads `stale`. A restricted
view clears the evidence, hint and details of a row that names a namespace
you cannot read, or of a cluster-wide row when you cannot read the cluster
scope.

The **Applier** row (`applier`) appears only when the cluster serves none of
`kustomize.toolkit.fluxcd.io/v1`, `helm.toolkit.fluxcd.io/v2` and
`argoproj.io/v1alpha1`: it reads
`none found`, since nothing would apply what Pacto delivery promotes. A failed
discovery reads `unavailable`, never `none found`. Under profile platform at cluster scope, its hint
proposes one value of the Pacto release you run, at the chart version it
runs, and nothing else:

```text
Set platform.flux.install=true on this Pacto release, at the chart version it runs: helm upgrade <release> oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version <version> -n <namespace> --reset-then-reuse-values --set platform.flux.install=true
```

Every reader shows this text from Pacto itself, whatever the detected row
holds. Pacto installs nothing: you set the value on your release
([platform mode](integrations/kubernetes/delivery-setup.md#platform-mode)).

The three egress readers are cluster-wide and read calls leaving the cluster
([Calls that leave the cluster](#operational-graph-egress)):

- **Istio egress** (`istio-egress`): `ServiceEntry CRD present` or
  `no ServiceEntry CRD`.
- **Cilium FQDN** (`cilium-fqdn`): `CiliumNetworkPolicy CRD present` or
  `no CiliumNetworkPolicy CRD`.
- **Egress gateway** (`egress-gateway`): only when Istio egress gateways run,
  such as `1 Istio egress gateway found; logs: auto`. With `auto` the row is
  `partial` and its hint is the command that sets
  `controller.egressGatewayLogs=on`.

- **Managed resources** (`managed-resources`): how many Crossplane, ACK,
  Config Connector and ASO objects of the catalog kinds the operator listed,
  such as `14 managed resources`, or `none found`. A kind the cluster began to
  serve after install is `unread <group>/<plural>` in the details, makes the
  row `partial` with a `helm upgrade` hint and raises `MANAGED_GROUP_UNREAD`.
  A namespace-scoped install reads `unknown`.
- **Terraform state** (`terraform`): only when `controller.terraformStates`
  lists a state, such as `2 listed states read`. A state it could not read
  makes the row `partial`, or `unknown` when it read none.
- **Cloud inventory** (`cloud-inventory`): the cloud
  `controller.cloudInventory` names, read with the operator's workload
  identity. With the value `"off"` and an identity bound, the row reads `off`
  and names the value to set; with a cloud and no identity, it names the
  missing identity. Beyond 500 resources per cluster the managed rows are
  `partial` with `MANAGED_RESOURCES_CAPPED`. A resource whose kind or type no
  catalog row names is skipped and counted in the note
  `MANAGED_RESOURCES_UNCLASSIFIED`. See
  [Managed resources](#detection-managed-resources)
  for the grants and the identity.

### Trace backends

The operator detects four trace backends from the pods and Services it
already reads, with a row only for each one it found. A failed read is
one `Traces` row that is `unavailable`. It reads no pod in `kube-system`,
`kube-public`, `kube-node-lease` or the namespaces of the operator and its node
agent, so a backend running there is not detected.

- **OTel Collector** (`otel-collector`): a running
  `opentelemetry-collector` image.
- **Tempo** (`tempo`): a running `grafana/tempo` image.
- **Jaeger** (`jaeger`): a Service with port 16686 in a namespace that runs a
  `jaegertracing/` image. With several candidates the details name the others
  and the dashboard never reads them as complete coverage.
- **Datadog** (`datadog`): the Agent DaemonSet, its `DD_SITE` and the name of
  the Secret its `DD_API_KEY` comes from. Pacto reads no Secret and holds no
  Datadog client, so the row stays `partial`: Pacto reads Datadog calls
  through an OpenTelemetry Collector, or a script maps its service
  dependencies export to records; see [Write a source](any-platform.md#write-a-source).

`pacto fleet` and `pacto mcp` show these as detected rows used for `observed
edges, read by the dashboard`. On `pacto dashboard` each backend the dashboard
reads becomes the row of its live source instead, dated by the last read and
saying how many edges it read:

- **Jaeger** (source `detected-jaeger`) is `available` once Jaeger returned a
  dependency. With none it is `partial`: Cassandra and Elasticsearch storage
  need the spark-dependencies job.
- **Service graph in Prometheus** (source `detected-service-graph`) reads the
  series Tempo's metrics-generator and the Collector's `servicegraph`
  connector write. With no series it is `partial` and names the processor or
  connector to turn on. The operator picks the Prometheus Service by its labels
  and only when it is the one Prometheus of its kind; with several the row is
  `partial`.
- **OTel Collector** (source `otlp-receiver`) is `available` once Collectors
  sent calls in the last 15 minutes, and counts the senders. Otherwise it is
  `partial`, such as `not exporting to pacto-dashboard.pacto-system:4318`, and
  its hint is one line of Collector configuration. With no Collector
  detected, an **OTLP receiver** row appears once something was sent.

A live row that is not available carries `EDGE_SOURCE_PARTIAL` with the
reason. When the service graph or Jaeger reported complete coverage
in the last minute, its row says `won: the OTLP receiver is off` and the
receiver's row says which source won. If the receiver saw calls the winner
misses, the receiver turns back on and both rows say how many.

When the Collector has a Prometheus, prefer the service graph: add the
connector, keep the other exporters and let Prometheus scrape the new one.

```yaml
connectors:
  servicegraph: {}
exporters:
  prometheus:
    endpoint: 0.0.0.0:8889
service:
  pipelines:
    traces:
      exporters: [servicegraph]  # add to the exporters already listed
    metrics/servicegraph:
      receivers: [servicegraph]
      exporters: [prometheus]
```

Otherwise export traces to the receiver as JSON:

```yaml
exporters:
  otlphttp/pacto:
    endpoint: http://pacto-dashboard.pacto-system:4318
    encoding: json
service:
  pipelines:
    traces:
      exporters: [otlphttp/pacto]  # add to the exporters already listed
```

### Not read and not installed

A cluster Pacto could not reach contributes no row; every surface names its
source `not read` with the error, such as `prod  not read (connection
refused)`. Only a cluster that answered without the Pacto CRD says `not
installed`.

A row is never healthier than its source, and one that is not available
always carries a limitation that says why. `PROVIDER_SOURCE_DEGRADED` says so when the
source itself is partial or stale, when the source marked the row partial
without a reason or when a restricted view hid every other reason.

### Restricted views

A restricted view keeps every row except a [registry row](#registry-rows) whose every service it hides. Objects in namespaces you cannot read and
cluster-scoped objects are hidden, as are limitations that name them, and so is
the name of a cluster where you can see no target. A count stays only where you
can read the namespace and list its kind there; a Helm release needs every
workload kind. The rest becomes one hidden
total, such as `12 Deployments (+30 hidden by your permissions)`, and never
makes the answer partial.

## See calls that leave the cluster { #operational-graph-egress }

Pacto turns the calls your workloads make to vendors and legacy systems into
edges of the operational graph, including calls that no configuration, trace
or contract names. It reads what the cluster already records: the node agent,
a service mesh, Cilium and an Istio egress gateway. Each one is optional, and
without any of them every answer reads as before.

### The sources

| Source | What it needs | Provenance | Row |
|---|---|---|---|
| Node agent | `nodeAgent.enabled: true` ([runtime conformance](runtime-conformance.md#the-kubernetes-node-agent)) | observed | `kernel-egress` |
| Istio and Linkerd telemetry | the mesh and the cluster's Prometheus ([mesh calls](#operational-graph-mesh)) | observed | `istio`, `linkerd` |
| Cilium Hubble flows | Hubble Relay, with DNS visibility for names | observed | `hubble` |
| Istio egress gateway logs | `controller.egressGatewayLogs=on` and gateway access logs | observed | `egress-gateway` |
| Istio `ServiceEntry` hosts | the `networking.istio.io/v1` API | inferred | `istio-egress` |
| Cilium `toFQDNs` rules | the `cilium.io/v2` API | inferred | `cilium-fqdn` |

Every source shows as a row in [Detected providers](#operational-graph-providers),
with `external egress` among its uses:

```text
GET /api/sources  (egress rows)
kernel-egress   enabled   node agent on 3/4 nodes           coverage partial
istio-egress    enabled   ServiceEntry CRD present          coverage complete
cilium-fqdn     disabled  no CiliumNetworkPolicy CRD        coverage unavailable
egress-gateway  enabled   1 Istio egress gateway found; logs: auto   coverage partial
```

`GET /api/sources` marks these rows `egress: true` with a `coverage` of
`complete`, `partial` or `unavailable`. They read your restricted view, and
the dashboard leaves them out of its data source count.

### From a call to an External

Each observed call becomes an edge from the calling service to the host it
reached. The [external catalog](#matching)
classifies the host, so `api.stripe.com` joins the External `stripe`. A host
no entry matches joins `host/<registrable domain>`, such as
`host/corp-legacy.com`, and the graph keeps at most
[200 Externals](#the-cap).

A Cilium `toFQDNs` rule and an Istio `ServiceEntry` state intent. Their hosts
show as inferred uses on the External page, and an inferred use never clears a
gate. Neither shows that a call happened or that it is safe.

### The node agent

The node agent reads the DNS answers its pods receive, and only those: UDP
datagrams from port 53, at most 512 bytes each. It names a connection only
from the answers its own pod received, and only when every name for that
address shares one registrable domain. A shared CDN address therefore stays
unnamed. The operator reads each pod from the node object of the node it runs
on, so one node never speaks for another node's pod.

The operator writes what it found to the `Pacto` status, at most 32 Externals,
one per identity:

```yaml
observedEgress:
  - identity: stripe
    class: vendor-api
    host: api.stripe.com
    port: 443
    source: ebpf
    firstSeen: "2026-11-21T09:12:44Z"
observedEgressCoverage:
  state: partial
  reason: node-without-agent
  nodes: 4
  nodesWithAgent: 3
```

Kernel egress covers workloads that a `Pacto` targets. A mesh or Hubble covers
the rest.

### Coverage

Each source reports its own coverage and never claims more than it read.
While the node agent's egress coverage of a service is not complete, every
answer about Externals turns partial with `EXTERNALS_UNREPORTED`, and the rest
of the snapshot stays complete. The node reasons (`node-without-agent`,
`stale-node` and the others) are those of
[caller coverage](runtime-conformance.md#the-kubernetes-node-agent). The egress
reasons are:

| Reason | Meaning |
|---|---|
| `dns-unavailable` | a node agent reads no DNS answers, or is too old to report them |
| `ambiguous-peers` | an address answers for more than one domain |
| `unnamed-public` | a call reached a public address with no DNS answer |
| `unnamed-private-peers` | a call reached a private address outside every node's pod CIDR |
| `egress-host-unclassified` | a call reached a host whose name gives no identity, such as `legacy-db` |
| `services-unreadable` | the operator could not tell in-cluster addresses apart |
| `no-running-pods` | the workload runs no pod to watch |
| `pod-unobserved` | a target pod is missing from its node agent's last scan |
| `shared-netns` | a target pod shares its network namespace, such as a host network pod |
| `truncated` | more than 32 Externals |
| `gateway-access-log-off` | an egress gateway wrote no access log line in the window |
| `gateway-log-format` | more than half of the log lines could not be read |
| `gateway-log-unreadable` | the operator could not read a gateway log |
| `gateway-log-truncated` | a gateway read hit its 2000-line or 1 MiB bound before it covered the window |
| `cilium-unreadable` | the Cilium policies could not be read |
| `fqdn-pattern-unbounded` | a `toFQDNs` pattern such as `*` names no registrable domain |
| `cilium-selector-unevaluated` | a Cilium policy selects pods by a label the operator does not model, such as a namespace label |

Legacy systems are often reached by private IP with no lookup, so an unnamed
private address outside every node's pod CIDR lowers coverage.

### Egress gateway logs

Reading pod logs is a privilege, so a person turns it on.
`controller.egressGatewayLogs` takes `auto` (the default), `on` or `"off"`.
With `auto` the operator reads no log, and the `egress-gateway` row is partial
with a hint that sets the value. To turn it on:

```bash
helm upgrade <release> <chart> --reset-then-reuse-values --set controller.egressGatewayLogs=on
```

With `on` the chart grants `pods/log get` and `pods list` in a Role in
`istio-system`, never in a ClusterRole. The operator trusts only pods labelled
`istio=egressgateway` in `istio-system` that a Deployment there owns. Once a
minute it reads the last 2000 lines, at most 1 MiB, of each gateway's
`istio-proxy` container. A line counts when its downstream address is the IP
of a target pod, it was logged after that pod started and the gateway sent it
upstream: a line with no upstream host or a refusal flag such as `NR` or `RBAC`
names no call. The operator reads Istio's default format, as text or JSON, and
skips a text line whose fields do not all have their expected shape. Istio
writes no access log by default. The operator reads gateway logs only with
kernel evidence on; with `on` and kernel evidence off the `egress-gateway` row
is partial.

### Mesh egress

The mesh source reads calls that leave the mesh beside the calls inside it:

- **Istio**: series whose destination workload is `unknown` or an egress
  gateway in `istio-system`, named by a dotted `destination_service_name`.
  Calls through `PassthroughCluster` name no host and make the row partial.
- **Linkerd**: outbound series with no destination workload, named by their
  `authority`.
- **Hubble**: flows to the `world` identity, named by their first
  `destination_names` entry. Flows without names make the row partial.

Each mesh reads at most the 2000 busiest calls to external hosts per window;
beyond that the row carries `EGRESS_SERIES_CAP`.

### What stays unnamed

DNS over TCP, TLS or HTTPS gives Pacto no name, and neither does an egress
gateway other than Istio's. Those calls show as `unnamed-public` or
`unnamed-private-peers`, or not at all.

## Calls a service mesh records { #operational-graph-mesh }

Pacto joins the calls Istio, Linkerd or Cilium Hubble already record to the
operational graph, with no node agent, no collector and no chart value.

### When Pacto reads a mesh

Every `--k8s` source of `pacto fleet`, `pacto impact`, `pacto mcp --fleet` and
`pacto dashboard` comes with a mesh source, `<cluster>-mesh`, of kind `mesh`.
It uses API discovery to find a mesh:

| Mesh | Found when the cluster serves | Calls read from |
|---|---|---|
| Istio | `networking.istio.io` | The cluster's Prometheus |
| Linkerd | `policy.linkerd.io` or `linkerd.io` | The cluster's Prometheus |
| Cilium Hubble | `cilium.io` | Hubble Relay |

When the cluster serves none of these groups, the source makes no other call
and reports no row. Otherwise it lists Services and Namespaces and reads the calls of the last hour. It reads no
Pod, Secret or custom resource and writes nothing. The only requests it sends
outside the Kubernetes API are `GET /api/v1/query` to Prometheus and the
`ServerStatus` and `GetFlows` calls to Hubble Relay.

Each mesh found is one more row in
[Detected providers](#operational-graph-providers), with the id `istio`,
`linkerd` or `hubble` and `observed edges` as its use:

```text
$ pacto fleet providers --k8s
PROVIDER  EVIDENCE                                                USED FOR
Istio     serves networking.istio.io; calls read from Prometheus  observed edges (partial: 3 namespaces without sidecars)
```

| Evidence ends with | Meaning |
|---|---|
| `calls read from Prometheus`, `flows read from Hubble Relay` | Pacto read the calls |
| `Prometheus found, calls not read`, `Hubble Relay found, flows not read` | The server failed to answer; a limitation says why |
| `no Prometheus found`, `no Hubble Relay found` | No server Pacto trusts was found |
| `Services not read` | A Services list failed, so Pacto did not look for a server |

The row's objects name the mesh's control-plane Services, the Prometheus or
Relay Service Pacto read and the namespaces the mesh does not cover. The
evidence and the limitations never name a namespace or a Service, so a
[restricted view](#restricted-views) hides
exactly the objects you cannot read.

### What Pacto reads

For Istio, Pacto asks Prometheus for `increase(istio_requests_total[1h])`
summed by reporter, cluster, workload and namespace of both ends, or
`istio_tcp_connections_opened_total` for TCP traffic. A call both sidecars
reported counts once. For Linkerd it asks for the outbound
`increase(response_total[1h])`, or `tcp_open_total`, summed by the workload
labels of both ends. For Hubble it reads Relay's status and at most the newest
10000 flows of the last hour, keeping forwarded egress flows with a workload
on both ends.

Pacto skips calls between two clusters, and an answer holding several clusters
reads partial with no edge. Pacto tells clusters apart by a series' `cluster`
label, else by Istio's own cluster labels. Linkerd labels only calls to a
mirrored service, so without a `cluster` label Pacto cannot spot its calls of
another cluster. A Hubble flow that does not say whether it replies is no edge.

Each call pair becomes an observed edge with its call count, first seen one
hour before the read and last seen at the read. For Hubble, first and last
seen are the times of the earliest and latest flow.

### How names map

Linkerd and Hubble name each end with its namespace, kind and workload name,
which is the key of the [inferred service](#operational-graph-inferred) that
workload already is. Istio names only the namespace and the workload name, so
Pacto looks the name up among the workloads it knows. One workload of that name
resolves to its service, a declared service whose Pacto target runs as that
workload included. Two workloads of different kinds with that name are
`ambiguous: more than one workload of this name`, and no workload leaves the
end unresolved, as does a cluster whose workload list is incomplete.

Mesh calls join inferred services like every runtime call; see
[Calls with no contract on one end](#calls-with-no-contract-on-one-end).

### Coverage { #operational-graph-mesh-coverage }

Pacto expects every namespace that holds a Service to be covered, except
`kube-system`, `kube-public`, `kube-node-lease` and the mesh's own namespaces.
Istio covers a namespace labelled `istio-injection=enabled`,
`istio.io/dataplane-mode=ambient` or with an `istio.io/rev` label and no
`istio-injection` label, which wins over it. Linkerd
covers a namespace annotated `linkerd.io/inject=enabled`. Pacto reads no Pod,
so a workload injected only by its own pod template in an unlabelled namespace
counts as uncovered. Each uncovered namespace is an object on the row, and the
row reads `3 namespaces without sidecars`.

Hubble covers each node Cilium runs on. A node Relay cannot reach reads
`1 node not reachable through Hubble Relay`. Each node keeps its flows in a
ring buffer, 4095 flows by default, so on a busy node Relay holds minutes of
flows rather than the hour. When any node's earliest flow is more than a minute
later than the start of the hour, the row says how much it read, such as
`Hubble Relay kept only the last 12 minutes of flows`.

### Which Prometheus and Relay Pacto trusts

A tenant who can create a Service must not be able to feed Pacto calls. Pacto
never asks a Service of type `ExternalName` or one with no selector, since
either can point anywhere. It looks for Prometheus Services in this order and
asks at most three:

1. For Linkerd only, the viz extension's Prometheus
   (`linkerd.io/extension=viz`, `component=prometheus`).
2. `operated-prometheus=true`, the Prometheus Operator.
3. `app.kubernetes.io/name=prometheus`.
4. `app=prometheus`.

A candidate in a namespace of the mesh's control plane is trusted. Any other
candidate is trusted only when every Service of its label class sits in its
namespace, and is asked only when no trusted candidate exists. When a class has
candidates in two or more other namespaces, Pacto asks none of them. The first
answer that holds at least one series is used.

Pacto reads Hubble Relay only from a Service labelled `k8s-app=hubble-relay`,
or named `hubble-relay`, in `kube-system` or in the namespace of Cilium's own
Services.

Anyone who can create a Service can copy a label, so a control-plane or
Cilium label counts only when every Service carrying it sits in one namespace.
A copy elsewhere marks neither namespace and lists no control-plane Service:
the mesh may go unread, but Pacto never reads a tenant's server. When a Services
list fails, no Service is trusted for being alone in it. A scoped installation
that cannot see the real control plane still trusts a lone copy.

An installation that watches some namespaces reads only those. It counts any
call that reaches another namespace without naming it.

### How often Pacto reads

Each process reads a mesh at most once every 5 minutes, however often the
dashboard refreshes. Each mesh row's `asOf` and the source's `observedAt` stay the time of
the real read. Each query has a
10-second timeout and the whole read has one 15-second deadline, after which
Pacto asks no further candidate. A Prometheus answer is limited to 16 MiB and
the 5000 busiest call pairs.

### Partial reasons

A mesh Pacto found but could not read in full makes its row `partial`, never
complete and empty. A series with no call in the hour is a read with no edge.
Pacto reports the source `unavailable` only when API discovery fails.

| Code | Messages |
|---|---|
| `MESH_TELEMETRY_UNREAD` | `no Prometheus found in the namespaces this installation reads`; `several Prometheus servers could record this mesh; Pacto cannot tell which one does`; `the Prometheus Pacto found holds no istio_requests_total series for the last hour, so it does not record this mesh's calls`; `the Prometheus Pacto found refused the query (HTTP 503)`, `timed out`, `answered more than 16 MiB`, `answered with an unreadable body`, `is not reachable from here` or `is not reachable from here and you may not proxy to it`; `this Prometheus holds calls of several clusters; Pacto cannot tell which is this one`; `only the 5000 busiest call pairs were read`; `Services could not be read in every namespace, so Pacto did not look for the Prometheus that records this mesh`; `the mesh's control plane could not be told apart from a copy in another namespace`; `no Hubble Relay found`; `Services could not be read in every namespace, so Pacto may miss Hubble Relay`; `Hubble Relay serves TLS; Pacto reads no Secret for a client certificate, so its flows are not read`; `Hubble Relay is not reachable from here`, `timed out` or `refused the request`; `Hubble Relay served no flow for the last hour`; `Hubble Relay holds flows of several clusters; Pacto cannot tell which is this one`; `only the newest 10000 flows of the last hour were read` |
| `EGRESS_SERIES_CAP` | `only the 2000 busiest calls to external hosts were read` |
| `MESH_COVERAGE_PARTIAL` | `3 namespaces without sidecars`; `sidecar coverage is unknown because namespaces could not be read`; `2 nodes not reachable through Hubble Relay`; `Hubble Relay did not say how many nodes it reaches`; `40 flows were lost before Hubble Relay could serve them`; `Hubble Relay kept only the last 12 minutes of flows` |
| `MESH_CALLS_UNATTRIBUTED` | `4 call series had an end Pacto could not name`; `2 call series reach namespaces this installation does not read`; `1 cross-cluster call was not attributed`; `3 flows reach namespaces this installation does not read`; `1 cross-cluster flow was not attributed`; `2 flows had no request direction`; `3 call series went through the passthrough cluster, which names no host; add a ServiceEntry`; `5 flows left the cluster with no name; enable DNS visibility for egress names` |

An end Pacto cannot name is `unknown` in Istio, a workload label left empty in
Linkerd, a Job pod or a peer outside the mesh.

### Why a partial mesh leaves the answer complete

The mesh source is advisory, like [operator detection](#sources).
It turns on by itself, so were it counted, a cluster with one uninjected
namespace would make every fleet and impact answer partial and every CI impact
gate unverified. Its edges still join the graph. Its silence never counts against a declared
edge and an inferred edge never clears a gate.

Data sources lists the mesh source with its state. While it is not available,
the state bar, the overview's chips and the Incomplete sources tile leave it
out, as does each state filter, and the bar names it.

### Outside the cluster

Inside the cluster Pacto reads Prometheus and Relay directly. Outside it, Pacto
never resolves a cluster address and reaches Prometheus through the API
server's service proxy with your own
kubeconfig credentials, which need `get` on `services/proxy`. Without it the
row reads `is not reachable from here and you may not proxy to it`. Hubble
Relay is read only inside the cluster, so outside it the row reads
`Hubble Relay is not reachable from here`. The dashboard's ServiceAccount is
never granted `services/proxy`.

### What Pacto does not read

| Left out | Why |
|---|---|
| Calls to hosts outside the cluster that carry no host name, such as Istio `PassthroughCluster` calls or Hubble flows to `world` without DNS visibility | They name no host; [Calls that leave the cluster](#mesh-egress) covers the ones that do |
| A Hubble Relay that serves only TLS | Its client certificate sits in a Secret Pacto does not read |
| A Prometheus, Thanos or Mimir outside the cluster | Its address would be a chart value |

## Impact consumers and evidence { #impact-consumers }

[How Pacto works](how-pacto-works.md#check-a-change-before-it-ships) walks the declared dependencies of the changed
service. This page covers the consumers it finds through other edges and how it
judges the age of the evidence behind each one.

### Configuration-reference consumers { #impact-consumers-configuration-reference-consumers }

A service that takes a configuration schema from the changed service by `ref`
is a consumer too. Pacto selects its configuration in the new revision and
checks its inline and environment values against that schema. With a
dependency too, the stricter of the range and values verdicts speaks.

- Values that pass give `compatible`.
- Values that fail give `incompatible`, and the note lists each violation as
  `configuration <name>: <violation> against <provider>@<version>`.
- A selection that fails in a 2.4 consumer gives `incompatible`.
- `unknown` remains when the consumer's values or the new schema cannot be
  read, or an older consumer's selection fails, and the note says why.

These consumers carry `declared` confidence and feed the
[release gate](how-pacto-works.md#release-gate-and-exit-status): a `BREAKING` change with one of
them never ends `clear`.

A configuration reference that is neither digest-pinned nor locked cannot be
placed on a revision. When such references name the changed service, by
repository or by name, the
answer adds a `CONFIG_REF_CONSUMERS_UNRESOLVED` limitation and its
completeness is `partial`, so the gate stays `unverified`.

#### Policy referrers

A service that references a policy the changed service publishes is a
consumer too, with `via: policy_reference`. Pacto checks the referrer's
contract against the new revision's policy:

- A contract that passes gives `compatible`.
- A contract that fails gives `incompatible`, whatever the classification. The
  gate is `blocked` when the referrer runs on a known target and `unverified`
  otherwise.
- `unknown` remains when the check cannot decide, and the answer adds a counted
  `POLICY_REFERRERS_UNCHECKED` limitation.

A `BREAKING` change with referrers never ends `clear`. Policy references that
are neither digest-pinned nor locked add `POLICY_REF_CONSUMERS_UNRESOLVED` and
make the answer `partial`. A change of any classification with an unchecked or
unresolved referrer ends `unverified`: the diff can miss a policy the provider
tightened, so a referrer Pacto could not check is never taken as safe. A
referrer the viewer may not see is never named; the answer counts it in
`hidden` (`consumers.hidden` in the dashboard).

A golden path that references the policy runs nowhere, so it is never a
consumer and never holds the gate. The answer lists it in `templates` to
review: a service created from it checks against the new policy.

#### Observed consumers

Observed edges come from OpenTelemetry traces via `--traces <file>`. Beyond
corroborating declared consumers, traces surface **observed-only (shadow)
consumers**: services seen calling the changed service without declaring the
dependency. With traces they appear as direct consumers at `observed` confidence.

### Consumers from the organization index

Every `pacto publish`, `pacto push` and `pacto ci --publish` writes one entry
per published version to `<registry>/pacto-index`. `<registry>` comes from the
provider reference as for the [target snapshot](ci.md#where-consumers-come-from):
`ghcr.io/acme/contracts/ledger` tries `ghcr.io/acme/pacto-index`, then
`ghcr.io/pacto-index`. `--index` names another `<registry>/pacto-index`, with
no tag or digest, and `--index none` reads none. Any `--root` skips it, since
`--root` names the consumers. A `--local` tree that holds the changed service
also skips it: impact judges that local copy, which the published consumers
do not depend on.

`pacto impact` lists the index by tag and reads each service's newest entry.
It refuses an entry not bound to its tag, its index host and its service's
bundle repository, then pulls each selected consumer's bundle by digest and
judges its declared dependency. Each code below makes the answer partial, so a
`BREAKING` change never ends `clear` on the index alone:

| Code | Meaning |
|---|---|
| `CONSUMER_INDEX_NOT_FOUND` | No candidate holds an index |
| `CONSUMER_INDEX_UNAVAILABLE` | The registry refused or failed the listing |
| `CONSUMER_INDEX_TRUNCATED` | A read bound or the timeout stopped the read |
| `CONSUMER_INDEX_ENTRY_INVALID` | Entries malformed, unbound or unconfirmed by their own repository were not used; a service whose newest entry is refused counts as not indexed |
| `CONSUMER_INDEX_UNCHECKED` | No target snapshot to check the index against: only a snapshot adds the running revisions with their dependencies |
| `CONSUMER_NOT_INDEXED` | A published declared consumer the fleet holds has no usable entry; it stays in the answer |

The answer reports the read in `consumerIndex`. `pacto_impact` over stdio reads
the index; over HTTP and in the dashboard it is never read.

### Target snapshot consumers

The operator of each cluster publishes a signed target snapshot to
`<registry>/pacto-targets:cluster-<uid>` every 5 minutes, where `<registry>`
is the operator chart's top-level `registry` value; with no `registry` it
publishes none. It publishes whether or not delivery runs. `pacto impact` and `pacto ci` read it with registry read
access alone, so CI finds the consumers that run without a kubeconfig. See
[Where consumers come from](ci.md#where-consumers-come-from) for how Pacto
finds the repository and pins a cluster.

A snapshot carries every target source the installation accepted, each as
its own fleet source with its own `asOf` and completeness:

- `targets-<uid>`, kind `target-snapshot`: the Pacto resources of the cluster,
  read from their status. Their consumers carry `declared` confidence.
- `targets-<uid>-workloads`, kind `kubernetes-workloads`: workloads no Pacto
  targets, as [inferred services](#operational-graph-inferred). An inferred
  service never counts as a consumer and its health never gates impact.
- `targets-<uid>-evidence`, kind `evidence-http`: the targets the cluster's
  [Evidence Server](how-pacto-works.md#collectors-and-the-evidence-boundary) accepted from any producer, `pacto agent`
  included. They count as observed targets, as `--evidence-url` does.

The installation key signs the snapshot. Build the cluster's trust entry from
the public key in the installation key Secret, which only the operator writes,
or copy the one the `helm upgrade` notes print. The detected ConfigMap names
the cluster:

```shell
kubectl -n pacto-operator-system get secret pacto-operator-installation-key \
  -o jsonpath='{.data.public\.b64}' | base64 -d
kubectl -n pacto-operator-system get configmap pacto-operator-detected \
  -o jsonpath='{.data.detected\.json}' | jq -r .cluster
```

Wrap the key at 64 characters between `-----BEGIN PUBLIC KEY-----` and
`-----END PUBLIC KEY-----` for `publicKey`, name the entry
`installation-<first 8 characters of cluster>` and scope it with
`streams: ["<cluster>/pacto-targets/snapshot"]`.

A snapshot counts only when a trust entry scoped to its cluster verified its
signature and its `asOf` is less than 15 minutes old. Otherwise every section
reads `partial`, `stale` or `unavailable` with a `TARGET_SNAPSHOT_*`
limitation (see
[Sources](#target-snapshots)), and a
`BREAKING` change with consumers ends `unverified`. A section the publisher
could only read in part, such as an Evidence Server that did not answer,
makes its own source and the answer partial, and the other sections still
answer.

### Announced breaks

A provider announces a deliberate break in
[`breaks`](contract-reference/index.md#breaks). On a
`BREAKING` change each announced, direct and declared consumer carries a
`break` state, printed under it:

```text
    break: announced for reports, not accepted; waiting for the owner of reports: ana@acme.com
```

- `accepted`: the consumer's declared owner signed a counted acceptance of
  exactly this break (provider, version and the digest of its announcement)
  with [`pacto block publish service/<ref> --break`](ci.md#ship-a-breaking-change), or the
  consumer's own published ranges admit the new version, a source shows where
  it runs and no revision that refuses it runs there. An accepted consumer
  never blocks.
- `announced`: nothing accepts it. A record by somebody other than the
  declared owner, or signed by CI or an agent, names who may accept.
- `expired`: the announcement's `expires`, else the date `pacto ci` recorded
  (commit time + 30 days), has passed, or no date is recorded
  (`expiry unknown: run pacto ci or declare expires`).

A listing of acceptances that could not all be read makes the answer partial
(`ACCEPTANCES_TRUNCATED`), never accepted. An HTTP MCP server and a dashboard
viewer who is not signed in read no acceptances: the answer notes
`ACCEPTANCES_NOT_READ` and the break reads `acceptances not read`.

### Range coverage

`ranges` counts the direct declared consumers of the changed service:
`declared` when the consumer declares a range, `accepted` when a counted
acceptance accepts it and is not yet published, else `unknown`, listed with the
range its inferred record proposes (20 at most):

```text
Ranges: 3 declared and 1 accepted of 5 dependency edges (80%)
  unknown: reports -> ledger (proposed ^2.4.0)
```

`policy` echoes the [`--policy`](ci.md#accept-proposed-ranges) the answer was
held to, and a `warn` policy that applies adds a `POLICY_WARNING` note.

### A possible break on an inferred interface

When a spec file is only inferred (an `interfaces[api]`, `interfaces[events]`
or `interfaces[grpc]` entry in `pacto.inferred.yaml` and no interface of that
name in `pacto.yaml`), Pacto runs the same spec diff it runs on a declared
interface, between the old and the new file. Its breaking findings become an
advisory in `advisories`: the interface, the inferred source `path:line`, the
findings, the direct consumers (each `inferred`, with compatibility `unknown`)
and the YAML that declares the interface. The CLI prints one line after the
gate:

```text
possible break (inferred) payments api openapi/v1.yaml:1: openapi.paths[/payments].methods[GET].parameters[currency:query] GET /payments query param 'currency' added; consumers (inferred, unknown): web
```

An advisory never blocks and never clears. It never changes the
classification or the version `pacto publish` requires. A change that is not
`BREAKING` reads `unverified` with the gate code `INFERRED_POSSIBLE_BREAK`; a
`BREAKING` change keeps its own gate. Without the old record or a spec file
that reads, Pacto reports no advisory. To classify the change, add the `declare` YAML to
`pacto.yaml`. `pacto diff`, `pacto ci`, `pacto_impact` and the dashboard's Impact page
show the same advisory.

### Evidence freshness

Impact judges evidence against the 24 hours before the snapshot's `asOf`.
A consumer whose target evidence is older, or missing, gets confidence
`unknown`, an `evidence` entry that says how old it is and a counted
`CONSUMER_EVIDENCE_STALE` limitation. Stale evidence never raises confidence.
An observed call last seen before that window, in the snapshot or in a
`--traces` file, no longer corroborates. Its caller stays in the list with
confidence `unknown`, so it cannot drop out of the answer. A live source such
as Mira reports no window, and its evidence says "no observation window".

With `--include-observed` and no observed edge anywhere, the answer adds
`OBSERVED_EVIDENCE_ABSENT`: observed-only consumers cannot be found. An
observed call to a name that matches more than one service, or that is neither
a service nor an external system, raises `OBSERVED_IDENTITY_UNRESOLVED` and
makes the answer `partial`. A call to an external system that the
[external catalog](#matching) or a host name
identifies, such as `api.stripe.com`, is no consumer of a service and raises
nothing.

### What an affected consumer carries

| Field | Meaning |
|-------|---------|
| **service / domain / owner** | Who is affected and who owns them. `owner` is the display label. |
| **ownerKey** | The owner's canonical key, such as `team:shop`. Group and link by it: two owners can share a label. |
| **via** | The edge types that make the service a consumer: `dependency`, `configuration_reference`, `policy_reference` or `observed`. |
| **depth / direct / path** | `depth` is the shortest distance from the consumer to the changed service: 1 is a direct dependent and `>1` is transitive. A consumer that depends on the changed service directly is direct even when it also reaches it through another dependent. `path` is a shortest dependency chain from the consumer to the changed service. |
| **required** | Whether the consumer declared this dependency as required. |
| **compatibility** | The consumer's declared compatibility range against the changed service. |
| **compatibilityVerdict** | Whether the new version satisfies that range. `compatible` and `incompatible` both need a declared range *and* a range and version `semver` can parse; without all three the verdict is `unknown`, because an unreadable or absent range is uncertainty. |
| **provenance** | Where the edge came from: `declared`, `observed`, `declared+observed` or `inferred`. |
| **confidence** | How strongly the evidence supports the claim (see the [confidence model](how-pacto-works.md#confidence-model)). |
| **status / targets** | The consumer's aggregate status and the operational targets it runs in. |
| **clusters** | The ids of the clusters the consumer's targets run in, when the answer reads more than one cluster. Names, status and age are in the answer's `clusters`. A stale or unreachable cluster turns a `compatible` verdict into `unknown`. The answer's `unreadClusters` counts the clusters that publish to this hub and are not members, never naming one. See [Multi-cluster](multi-cluster.md#consumers-and-delivery-across-clusters). |
| **unmet** | Each [guarantee](contract-reference/index.md#required-guarantees) the consumer requires that the new version does not meet, with both values. |
| **evidence** | The facts behind the consumer and their age, newest first: its targets, observed calls, unreachable findings, the file its inferred record read the dependency from and, for a removal, the provider's declared lifecycle. Stale evidence is marked. |
| **effect** | In an [event answer](impact-what-if.md), what the event does to the consumer: `breaks`, `may-degrade` or `unknown`. |
| **resources** | In a removal answer, what the consumer asked the removed service for, with one provisioning status per environment, at most 20 (`resourcesTotal` counts them all). |
| **note** | A plain-words qualifier. On a `BREAKING` change a `compatible` verdict only means the range accepts the new version, so the note says to check that the consumer does not use what the change removes. An open range such as `>=1.0.0` accepts every new major version, and the note says so. |

### Against what runs

`pacto impact --running <new>` judges `<new>` against every running revision of its service and keeps the worst gate:

```bash
pacto impact --running . \
  --target-snapshot oci://ghcr.io/acme/pacto-targets:cluster-<uid> \
  --delivery-trust trust.yaml
```

- **Domain.** A local `<new>` takes the fleet domain holding its service name; several exit `1` (judge the `oci://` reference instead), none is `unverified` with `SERVICE_NOT_IN_FLEET`.
- **Ranges.** A running consumer whose range rejects `<new>` blocks, whatever the classification. A partial answer never clears.
- **First version.** With nothing running, a consumer range that rejects `<new>` blocks; a complete answer clears.
- **Unread.** A revision Pacto could not link, pull or trust, a tag-only link, an inferred workload or an unreadable workload source makes the answer `unverified` at best. A failed pull names only the ref: a registry error can carry credentials.
- **Hosts.** Revisions are pulled only from the snapshot hosts, an `oci://` `<new>` and `PACTO_RUNNING_REGISTRIES` (or `running-registries` in the config file).
- **Itself.** A target already running the digest of an `oci://` `<new>` is never its baseline, so a post-deploy gate, such as a [Kargo verification](integrations/kubernetes/delivery-operations.md#kargo), passes `oci://<repo>@<digest>`.
- **Bounds.** At most 8 running revisions are judged and 32 unread lines are listed; the last line counts the rest, and the answer never clears over them.
- **Output.** `running` lists the revisions that run and those Pacto could not read.

### What's next

- [How Pacto works](how-pacto-works.md#check-a-change-before-it-ships): the analysis these consumers feed, its
  confidence model and its release gate
- [Ask what happens if](impact-what-if.md): impact for a service that becomes
  unavailable, is removed or regresses

## Inferred contracts for external systems { #inferred-contracts }

Pacto publishes inferred contracts for the
[external systems](#external-catalog-reference) your services call that
nobody in your organization declares, such as Stripe or a legacy host. A consumer can point a dependency
at it, and Pacto never checks a version range against it.

### What the operator publishes

Once the chart's `registry` value is set, for example `ghcr.io/acme`, the
operator publishes one inferred contract for every external system with at
least one consumer, to `<registry>/pacto-inferred/<identity>`:

```sh
oras repo ls ghcr.io/acme | grep pacto-inferred
```

```text
acme/pacto-inferred/stripe
acme/pacto-inferred/host/corp-legacy.example
```

The operator publishes every 5 minutes with no flag, other chart key or
Git access. Without `registry`, or with a bare host such as `zot:5000`, it
publishes nothing and logs why: readers would take
`zot:5000/pacto-inferred/stripe` for an organization named `pacto-inferred`.
`pacto_inferred_contracts_published_total` and
`pacto_inferred_contracts_publish_errors_total` count pushes and errors.

### The bundle

Each revision holds two files. `pacto.yaml` names the service, a version and
its external system in
[`service.external`](contract-reference/index.md#service):

```yaml
pactoVersion: "2.5"
service:
  name: stripe
  version: 0.0.3
  external: stripe
```

`pacto.inferred.yaml` holds the `surface`: the hosts, ports and client majors
the fleet sees, each with the sources that saw it, the digest of the catalog
that classified it and when it was first and last seen:

```yaml
format: pacto.inferred/v1
inputs:
  pacto: 4.6.0
  discovery: "1"
  sources: []
  catalog: ["default sha256:9c1f..."]
surface:
  identity: stripe
  class: vendor-api
  asOf: "2026-11-20T09:15:00Z"
  completeness: {state: complete}
  catalog: {origin: default, digest: "sha256:9c1f...", entry: stripe}
  hosts:
    - value: api.stripe.com:443
      sources: [prod-workloads]
      catalog: "sha256:9c1f..."
      firstSeen: "2026-11-02T08:00:00Z"
      lastSeen: "2026-11-20T09:10:00Z"
  ports:
    - {value: "443", sources: [prod-workloads], catalog: "sha256:9c1f..."}
  clients:
    - {value: stripe-go/76, sources: [org-repositories]}
```

When the system's entry in an organization catalog links the vendor's
[OpenAPI document](#catalog-format),
`pacto.yaml` records it under `metadata`, which every contract version reads:

```yaml
metadata:
  run.pacto.external.openapi: "https://docs.stripe.com/openapi.json@sha256:7c21..."
```

Only [`pacto fleet publish-inferred --external-catalog`](#publish-without-an-operator)
writes the link; the operator keeps the link of the last revision it signed.

The bundle never names a consumer: callers stay in the fleet, where [restricted views](#query-semantics) apply.
The version counts surface changes, never vendor versions.

### When a revision is published

A new `0.0.<n>` tag is pushed only when a host, port or client is added or
removed, when the digest of the linked OpenAPI document moves or when a
[managed resource's](#managed-resources) observed engine moves. A document
re-hosted under the same digest publishes nothing, and neither does a new
caller (a new source) or a change of sources, times, `asOf` or
`completeness`. Tags are never overwritten.

`asOf` says when the surface was computed and `completeness` whether the fleet
snapshot was complete. A partial snapshot only adds values to those of the
last revision the operator signed; removing a value, or an OpenAPI link,
needs a complete run, whose organization catalog entry links none for the
link. An operator that watches only some namespaces always publishes a
partial snapshot, with `TARGET_SNAPSHOT_SCOPED`.

At most 20 contracts are pushed per run; the rest wait for the next.

### The signer

The operator signs every revision with the installation key it creates once
in the Secret `pacto-operator-installation-key`, and annotates
the manifest with `run.pacto.contract.provenance: inferred` for registry UIs,
`oras` and other readers. Pacto itself reads the location and the signature,
never the annotation.

An operator signature never makes a publisher. Readers name the operator's
signer from the `snapshotKey` the `pacto-operator-detected` ConfigMap
advertises (`--detected` on the CLI, a file or the ConfigMap), even with
delivery off or no cluster. A revision only the operator signed shows its
signature as `unverified` with source `operator`, even when its `publish.sign`
names the operator. A declared revision that an accepted
publisher also signed keeps that publisher's verdict. A revision under
`pacto-inferred` reads as inferred from its location alone, signed or not.

The registry's ACL governs pull access to `pacto-inferred`; restricted views
cover only Pacto's own answers. A restricted view never shows the surface (`surfaceHidden: true`).

### A range against an inferred contract

A dependency whose ref names `<registry>/pacto-inferred/<identity>` joins that
external system. Its `compatibility` range reads
`rangeStatus: unknown` with `rangeReason: INFERRED_PROVIDER`, even when the
version would satisfy it:

```sh
pacto fleet get external:stripe --output-format json \
  | jq '.external.provider.rangeStatus,.external.provider.rangeReason'
```

```text
"unknown"
"INFERRED_PROVIDER"
```

Every gate reads it as unverified. [Impact](how-pacto-works.md#check-a-change-before-it-ships) gives each consumer the
verdict `unknown` and the gate `unverified`, and delivery's move-first checks
and the Stage environment gate never pass it. A range against a revision only
the operator signed, wherever it is published, reads the same way.

### Claim an external system

Each external system with such a range raises `INFERRED_PROVIDER`
(knowledge): "2 services check a range against stripe's inferred
contract". Each one with consumers and no owner raises
[`UNOWNED_EXTERNAL`](#attention-categories),
routed to the installation's default approvers for routing only. Both name
the fix:

```text
$ pacto block publish service --start external:stripe --owner team-platform --registry ghcr.io/acme
claimed external:stripe -> oci://ghcr.io/acme/stripe:0.1.0
  signed by alice@acme.com (person), inferredFrom: stripe, no Git write
```

The `external:` start is the [`workload:` start](integrations/kubernetes/delivery-setup.md#declare-a-running-service)
for a system with no workload; `pacto block plan` prints the plan. It
publishes `service.external` and `service.owner.team`, signed by your Sigstore
login, with a [record](contract-reference/index.md#declaration)
naming `inferredFrom: external:stripe`, to `<registry>/<name>`, never under
`pacto-inferred`. The name is `service/<name>`, else the contract standing for
the system, else the identity's last segment. A claim continues the standing
contract's versions (`stripe-api` for `stripe`), migrated to the current
`pactoVersion` when older; the plan says so. Naming the first
owner takes a default approver of the [owner policy](integrations/kubernetes/access-and-security.md#the-owner-rule). An
agent's `pacto_block_publish` with start `external: {identity: stripe}`
writes a `draft-<n>` a person accepts with `--from-draft`. The External
page offers **Take ownership** in its Owner line.

### After a claim

The claimed contract wins: the fleet and impact name its owner and explain
says `EXTERNAL_CLAIMED`. The operator keeps publishing under
`pacto-inferred/stripe`, where a range stays `unknown` until it points at the claimed repository. A ref-less
`external: true` dependency never resolves to the claimed contract, whose
versions say nothing about the vendor's API.

Only a declared claim counts. A service setting `service.external` with no
claim in its history, a claim whose owner the owner rule refused, two
claiming services (retract all but one) or an unreadable newest revision
links nothing and adds `INFERRED_LINK_IGNORED`. A claiming service with no
verified owner keeps `UNOWNED_EXTERNAL`.

The External page shows the inferred contract collapsed after Consumers.

### A change between revisions

When the provider has two revisions, its `change` says what moved between the
two shown first: `from` and `to` (their versions), `at`, the
surface values `added` and `removed`, `openapiFrom` and `openapiTo` when the
link's digest moved, and `engineFrom` and `engineTo` when the observed engine
moved. `checked` is `true` only when this installation's operator
signed both revisions. An unchecked change is shown as such and raises no
attention: anyone with push access could have written either revision. A checked change of the OpenAPI digest, from one engine to another or of the
clients raises [`EXTERNAL_CHANGED`](impact-what-if.md#an-external-system-changes-or-goes-down);
host and port moves raise nothing, since they are your own calls. A restricted
view drops `added`, `removed` and the engines and keeps the link. The External page shows
the change as one **Changed** line.

### Managed resources

A `managed-cloud` external system, such as `aws/rds`, lists under `resources`
the managed resources Pacto read for it, each inferred with its source,
cluster and read time. Pacto never changes one.

| Source | What Pacto reads | Row |
|---|---|---|
| Crossplane, ACK, Config Connector and ASO objects | The [`crossplane` kinds](#catalog-format) of the default catalog, listed by the [operator](#detection-managed-resources) | `managed-resources` |
| Terraform or OpenTofu state | The remote states `controller.terraformStates` lists, or a local file `pacto fleet --tf-state` names | `terraform` |
| Cloud inventory | The catalog's `inventory` types, once `controller.cloudInventory` names the cloud | `cloud-inventory` |
| Connection Secret | The name of a resource's connection Secret in a workload's pod spec, which makes the workload a consumer through an inferred `connectionSecret` use | none |

Pacto keeps only a resource's type, name, account, region and engine, and
reads no Secret. Each resource is
[through an offering or outside contract](#resources-through-offerings).
Its observed engine, such as `postgres 16`, goes into
`run.pacto.external.engine` metadata; a requested engine alone publishes
nothing.

### Publish without an operator

An installation with no operator, such as the
[Compose demo](examples/dashboard-demo.md#docker-compose) or a Docker host, publishes with
[`pacto fleet publish-inferred`](cli-reference.md#pacto-fleet-publish-inferred):

```sh
pacto fleet publish-inferred --registry ghcr.io/acme --key installation.key \
  --oci oci://ghcr.io/acme/checkout
```

`--key` takes a PEM private key or a `pacto evidence keygen` seed, whose
signature readers take for the operator's only when their `--detected`
advertisement names its public key. Never run it where an operator already writes. No MCP tool publishes inferred
contracts: agents never sign as the installation.

### Records a producer contributes

A producer the Evidence Server's trust config grants writes
[its own records](any-platform.md#write-a-source) under
`<registry>/pacto-inferred/<producer>/services`. A dependency pinned at a record
names no service and its range reads `unknown`. The organization index
refuses any bundle under `pacto-inferred`.

### Evidence

A provisioning or usage key scoped with `allowedProviderRepos` never matches a
`pacto-inferred` repository, and the Evidence Server refuses provider evidence
about one; see [Evidence](how-pacto-works.md#collectors-and-the-evidence-boundary). Declare a contract for the external
system first.

## Provider reports

A provider adapter tells Pacto about the resources a consumer's contract asks
for: their phase with the `ResourceProvisioned` observation kind and their
usage and cost with `ResourceUsage`. Both arrive as signed
[EvidenceSets](how-pacto-works.md#collectors-and-the-evidence-boundary), and each needs a key granted that kind by name.
Every provider is optional: with no report a resource reads Unknown and its
usage reads not reported.

### Provisioning reports

A provider adapter reports the state of a resource with the
`ResourceProvisioned` observation kind. The report is about the consumer's
contract revision, and its observation subject is the consumer's
`configuration` or `dependency` that asked for the resource. Decoding rejects
any key beyond these:

| Key | Meaning |
|-----|---------|
| `provider` | A lowercase slug of at most 63 bytes naming the provider. Pacto keeps no list of providers. |
| `externalRef` | Optional. An opaque handle of the resource at the provider, at most 253 printable bytes. Viewers of the consumer see it; a URL with credentials is rejected. |
| `phase` | `Requested`, `Provisioning`, `Ready`, `Failed` or `Deleting`. |
| `environment` | Optional. The consumer environment the resource serves, a lowercase slug. |
| `usageNotReported` | Optional. `true` when this adapter reports no usage for the resource by design. Resources then reads "not reported by" and the producer instead of a gap. |
| `mismatches` | Optional. At most 20 dot paths where the resource observed after apply differs from the request, such as `spec.storageGi`. Paths only: a value with a colon, an equals sign or a space is rejected. A current signed report with mismatches raises `PROVISIONING_NONCONFORMANT`. |
| `wrap` | Optional. On a report about a [wrapped workload](offer-to-teams.md#adopt-a-wrapped-workload) adopted read-only: `observe` while its render differs from what runs (`mismatches` lists the paths and raises `WrapWouldChangeWorkload` instead) or has matched too few times, `ready-to-manage` once it matched, `values-unobservable` for a Helm release whose values its provider does not report (`mismatches` then lists, as evidence only, where the render differs from the values captured at draft and raises `WrapValuesUnobservable`). A `ready-to-manage` report plans the switch to managed; a `values-unobservable` report with no paths offers it as unknown for a person. |
| `connectionSecret` | Optional. The name of the Secret, in the consumer's namespace, that holds the resource's connection keys, for an offering that gives its keys to the workload. Resources reads `wired: yes` when a workload of the consumer references it, `no` when the workloads were read and none does (a provisioning attention item) and `unknown` when they could not be read in full. A name, never a value. |
| `expiresAt` | Optional. When the resource stops being usable unless renewed (RFC 3339), such as a certificate's end of validity. Within 14 days of it the resource raises `PROVISIONING_EXPIRING` as a warning, and as an error once past. |
| `reason` | Optional. Why the resource is not Ready, in the provider's words: at most 256 printable bytes, and a URL with credentials is rejected. A `Failed` report's reason reaches its attention item, and a current `Requested` or `Provisioning` report with a reason raises `PROVISIONING_NOT_READY` naming it. |
| `objects` | Optional. At most 32 native objects the resource composed, each with `kind` (`Claim` for the resource itself, `Gateway`, `HTTPRoute`, `GRPCRoute`, `NetworkPolicy`, `Certificate` or `DNSEndpoint`), `name` (`namespace/name`), `hash` (`sha256:` of its spec) and one `condition` with its `status` (`True`, `False` or `Unknown`): `Programmed` for a Gateway, `Accepted` then `ResolvedRefs` for a route (the first that is not `True`), `Enforced` for a NetworkPolicy, `Ready` for a Certificate and the claim, `Synced` for a DNSEndpoint. A NetworkPolicy reads `Enforced` `True` only when the provider found a running CNI that implements NetworkPolicy (Cilium or Calico), and `Unknown` otherwise. The first-party Crossplane adapter watches these kinds when the cluster serves them and reports again when a condition or a spec changes. |
| `cluster` | Optional. On the report of an environment whose offering produces a cluster, that cluster's identity once Ready: `uid`, `oidcIssuer`, `memberKeyID` and `kubeconfigSecret` (namespace/name of the Secret holding its kubeconfig, which Pacto names and never reads). Every field is required, at most 253 printable bytes with no space, and a URL with credentials is rejected ([Keys, chart and kubeconfig of a produced cluster](integrations/kubernetes/delivery-setup.md#keys-chart-and-kubeconfig-of-a-produced-cluster)). |

Any other outcome carries no payload; the observation's
`subject.environment` names its environment. `pacto evidence
provisioned` writes the EvidenceSet; sign and send it like any other:

```bash
pacto evidence provisioned \
  --contract oci://registry.example.com/acme/orders@sha256:<digest> \
  --configuration database --environment production \
  --provider my-platform --phase Ready \
  --external-ref databases/orders-production > report.json
```

`--usage-not-reported` sets `usageNotReported`, each `--mismatch-path`
adds a path to `mismatches`, and `--expires-at` and `--reason` set
`expiresAt` and `reason`. An Evidence Server older than these fields
rejects them, so upgrade the server first.

The subject defaults to `<repository>/<environment or default>/<kind>/<name>`,
one per resource: the server keeps the latest report per producer and subject.

The server accepts a provisioning report only when:

- its key lists `ResourceProvisioned` in
  [`allowedObservationKinds`](#trust-store-and-trust-config);
- the EvidenceSet carries only `ResourceProvisioned` observations;
- its subject starts with the consumer's repository path, so the key's
  `allowedSubjects` globs scope which consumers it reports for;
- each observation names a configuration reference or a dependency the
  consumer declares, in an environment it declares;
- when its key sets `allowedProviderRepos`, that configuration reference or
  dependency is an `oci://` ref to a provider repository under one of them;
- it is dated no more than five minutes after the server accepted it.

The server evaluates no compliance findings for a provisioning report and
lists it under `provisioning` on the targets endpoint, never as a target. The
[operational graph](contract-reference/index.md#provisioning-status) joins it onto
the offering's uses. A v2 target-state file carries the same reports unsigned,
for tests and demos.

#### Unchanged requests

A new revision that asks for the same resources as the one before raises no
provision, so no adapter reports about it. A report about an earlier revision
covers a configuration of the current revision only when all of these hold:

- it is signed, fresh and `Observed` `Ready`;
- the earlier revision lives in the current revision's repository;
- the resource its `externalRef` names (`<Kind> <namespace>/<name>`) is in the
  namespace the current revision runs in, in that environment;
- both revisions ask the same of the configuration in that environment: the
  same `ref`, pinned by digest and resolving to an offering, never an
  interface, and the same values, with the environment's values file applied.
  Both declare the environment, unless one declares none;
- no report is about the current revision itself, and every other fresh
  report on the configuration in that environment covers it too.

The current revision's own report always speaks for it, so a `Failed`,
`Deleting` or `Provisioning` report about it is never covered by the past. A
newer `Deleting` or `Failed` report about the earlier revision, from any
adapter, leaves the configuration `Unknown`.

The operational graph then reads the report's phase and names the earlier
revision in `revision`. The Kubernetes integration's `contractStatus` and the
promoter's verify gate apply the same rule to the contract as published,
before the Pacto's `spec.overrides`, as the provision plan compares it. If any
condition fails, the configuration stays `Unknown`, and a required
configuration reads `EVIDENCE_INSUFFICIENT`.

An adapter that deletes a resource reports `Deleting` about the revision whose
request the resource served, which replaces that revision's last `Ready`
report. The first-party adapter reads that revision from the resource's
`pacto.trianalab.io/revision` annotation.

#### Resources deleted outside Pacto

A `Ready` report stands until a newer report replaces it, the provisioning
window of 24 hours passes or its adapter falls silent. So when someone deletes a resource outside Pacto,
for example with `kubectl delete`, its adapter must report it. Every adapter
must follow this rule:

- when a resource it reported on no longer exists, report `Deleting` about the
  revision whose request the resource served, with a `reason`;
- report it only after it reads the resource as not found. A resource it
  cannot read keeps its last report: the adapter cannot observe it, which
  contradicts nothing;
- remember the resources it reports on across restarts, so it also reports a
  resource deleted while it was down.

The `Deleting` report makes a configuration about the current revision
NonCompliant with the reason. It leaves a configuration whose earlier
revision's report carried it `Unknown`. While an adapter is down, nothing
replaces its last report, so its reports read `Unknown` once the adapter
falls silent (see [Adapter liveness](#adapter-liveness)).

The first-party adapter checks on every tick and reports `Deleting` with the
reason `the resource no longer exists on the cluster`. It keeps the resources
it reports on in its state ConfigMap.

#### Adapter liveness

A signed `Ready` report is evidence only while its adapter keeps observing
the resource. Pacto reads when an adapter last reported from its reports
themselves: the newest provisioning report signed by the same key, about any
consumer, resource, phase or outcome. An unsigned report never renews a signed
one, and only the freshness window ages it.

When an adapter has not reported for longer than the adapter silence, three
hours by default, every report it signed reads `Unknown`, stale, with the reason
`the provisioning adapter has not reported since <T>`. This includes a report
about an earlier revision that would otherwise cover an
[unchanged request](#unchanged-requests). A required configuration then reads
`EVIDENCE_INSUFFICIENT` in the Kubernetes integration's `contractStatus`, and
the operational graph raises `PROVISIONING_STALE` for it.

To set a longer or shorter bound, use the `controller.adapterSilence` chart
value, which sets `--adapter-silence` on the operator and the promoter, or the
`--adapter-silence` flag of every command that takes `--freshness`, such as
`pacto fleet`, `pacto impact` and `pacto mcp`. A program sets `BuildOptions.AdapterSilence` or
`ConfigurationsRead.AdapterSilence`. The bound must be positive.

Every adapter must follow this rule:

- report again at least once an hour, even when nothing changed, so a running
  adapter never falls silent;
- sign every report with the same key, so each one renews the others.

The first-party adapter reports every unchanged resource again each hour.

### Usage reports

A provider adapter reports how much of a resource a consumer uses, and what it
costs, with the `ResourceUsage` observation kind. Its subject is the
consumer's `configuration` or `dependency`, as in a provisioning report.
Decoding rejects any key beyond these five:

| Key | Meaning |
|-----|---------|
| `provider` | A lowercase slug of at most 63 bytes naming the provider. |
| `externalRef` | Optional. The resource's handle at the provider, with the provisioning report's rules. |
| `environment` | Optional. The consumer environment the resource serves, a lowercase slug. |
| `metrics` | Up to 16 of `{name, value, unit}`: a lowercase slug, a number from 0 to 10^18 and an optional unit of at most 16 printable bytes. |
| `cost` | Optional. `{amount, currency, period}`: a decimal string such as `212.40`, an ISO 4217 code and an ISO 8601 period of one unit (`D`, `W`, `M` or `Y`) from `P1D` to `P1Y`, so `P30D` or `P1M` but never `P1M15D`. |

A report carries at least one metric or a cost. `pacto evidence usage` writes
the EvidenceSet:

```bash
pacto evidence usage \
  --contract oci://registry.example.com/acme/orders@sha256:<digest> \
  --configuration database --environment production --provider my-platform \
  --metric storage-used=31:Gi --cost 212.40:USD:P30D > usage.json
```

The subject defaults to `<repository>/<environment or default>/usage/<kind>/<name>`.
The server keeps the latest report per producer and subject, so only usage
subjects hold the `usage` segment and a usage report never replaces a
provisioning report. Otherwise the provisioning rules above apply, with
`ResourceUsage` in place of `ResourceProvisioned`.

The targets endpoint lists usage under `usage` with schema
`pacto.dev/evidence-source/v4` (v5 when the response also names a
cluster), written only when it holds usage, so a v3 reader keeps working. The operational graph shows a figure as reported only
when one signed, fresh report about the newest consumer revision that uses
the resource, named as `revision`, is contradicted by no other producer. An
unsigned, stale or foreign report reads unknown, with its figures apart as
reported; disagreeing reports read unknown, name the producers under
`conflict` and give no figures. Pacto never sums or converts a cost, and
usage never changes a service's compliance. A v2 target-state file carries
usage reports unsigned, so they always read unknown.

### Extension capability reports

A producer that checks an `extension` capability the contract declares
reports with `CapabilityObserved` under a key granted that ref by
`allowedExtensionRefs`. Its verdict feeds compliance on a revision the service
runs, or on its current revision when none runs: reported absent makes the
service NonCompliant, and a stale report reads Unknown. A provisioning or
usage report never changes compliance. The steps:

1. Pacto has no built-in evaluator for an `extension` capability, so your own
   tool checks it. Give that producer its own key that names each ref it
   checks:

   ```yaml
   apiVersion: pacto.dev/evidence-trust/v1
   keys:
     - keyId: acme-backup-2026
       producerId: acme-backup
       publicKeyFile: acme-backup__acme-backup-2026.pub
       allowedObservationKinds: [CapabilityObserved]
       allowedExtensionRefs: [x.acme.io/backup]
       allowedContractRepos: [registry.example.com/acme/payments]
   ```

2. The producer signs one EvidenceSet about the contract revision with
   `pacto evidence sign` and sends it with `pacto evidence send`:

   ```json
   {
     "subject": {"kind": "service", "name": "registry.example.com/acme/payments/prod/extension/backup"},
     "contractRef": "oci://registry.example.com/acme/payments@sha256:<digest>",
     "source": "acme-backup",
     "observedAt": "2026-11-22T03:00:00Z",
     "observations": [{
       "kind": "CapabilityObserved",
       "subject": {"kind": "capability", "name": "x.acme.io/backup"},
       "outcome": "Observed",
       "value": {"present": true, "details": {"lastBackup": "2026-11-22T03:00:00Z"}},
       "provenance": {"collector": "acme-backup", "detectedAt": "2026-11-22T03:00:00Z"}
     }]
   }
   ```

3. The server accepts the report when:
   - the contract revision is one of its `--subject` values and declares every
     ref the set names, each named once;
   - the subject is `<contract repository>/<segment>/extension/<name>`, such as
     `<repository>/<environment>/extension/<name>`;
   - `details`, when present, is a JSON object of at most 2 KiB. Pacto passes
     it through unread;
   - it is dated no more than five minutes after the server accepted it.
   - Otherwise it answers 401 `unauthorized_producer` to a key without the ref
     and to a granted key that sends any other observation, and 422
     `invalid_evidence` to an undeclared or repeated ref, a subject outside the
     repository and a report dated too far ahead.
   - It keeps the latest report per producer and subject, so send every ref you
     check on one revision in one set, or give each ref its own subject.

4. The fleet shows each reported extension of a revision as one check that
   names the producer and its `asOf`:
   - **covered**: every fresh report says `present: true`.
   - **failing**: a fresh report says `present: false`. The service is
     NonCompliant with `CAPABILITY_ABSENT`.
   - **unknown**: the producer is silent, its last report being older than the
     24-hour freshness window or about another revision, or it reported
     another outcome. The service reads Unknown.
   - **no check**: no producer reports on the extension. It stays in
     `coverage.unverified` and never counts against compliance.
   - A check moves the service status only on a revision the service runs, or
     on its current revision when none runs.

- The Pacto resource status reports only what the operator observes in its cluster.
- Extension verdicts from producers appear in the fleet: pacto fleet get, the dashboard and MCP.

### Trust store and trust config

A trust store is a single `.pub` file or a directory of `.pub` files (base64 Ed25519 public keys). The filename binds the producer: `<producerId>__<keyId>.pub` authorizes key `keyId` for producer `producerId`, while a bare `<keyId>.pub` binds the producer whose id equals the key id.

**Authentication and authorization are separate.** An envelope whose `keyId` is not in the trust store is rejected as an unknown key. An unsigned envelope, an unsupported algorithm or a bad signature is rejected. The envelope's `producer.id` must then match the key's bound producer, so a trusted key cannot sign as another producer.

**Rotation.** Add a new `<producerId>__<newKeyId>.pub`, sign with the new `keyId` and remove the old entry. The producer identity survives the key change.

**Structured trust configuration** for per-key allowlists:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: edge-eu-west-2026
    producerId: edge-eu-west
    publicKeyFile: edge-eu-west__edge-eu-west-2026.pub
    allowedSubjects: [payments-*]                  # glob patterns; empty = any
    allowedContractRepos: [registry.example.com/acme/contracts]  # prefixes; empty = any
    allowedObservationKinds: [ResourceProvisioned]  # empty = every runtime kind
    allowedProviderRepos: [ghcr.io/acme/platform/postgresql]  # prefixes of provider repositories; empty = any provider
    # allowedExtensionRefs: [x.acme.io/backup]     # exact extension refs, on an extension-only key; empty = none
```

- `allowedExtensionRefs` lists the exact extension refs a key may report on
  ([Extension capabilities](#extension-capability-reports)). A key that lists any is
  extension-only and lists exactly `allowedObservationKinds: [CapabilityObserved]`.

An empty `allowedObservationKinds` withholds `ResourceProvisioned` and
`ResourceUsage`, so a team's runtime key cannot mark its own resources Ready.
Give a provider adapter its own key that lists them. A key that lists only `ResourceProvisioned` cannot
send an empty EvidenceSet.

`allowedProviderRepos` scopes a provisioning or usage key to its providers (Pacto core
4.5.0 or later):

- The Evidence Server accepts a report only when the consumer's declared configuration or
  dependency ref is an `oci://` ref to a repository under one of the prefixes, and refuses any
  other, a local path or a dependency with no ref included, with HTTP 403 and the code `provider_not_allowed`.
- A scope requires `ResourceProvisioned` or `ResourceUsage` in `allowedObservationKinds`.
- No key, scoped or not, accepts a report whose ref names a `pacto-inferred`
  repository, and loading refuses a prefix under one: an
  [inferred contract](#inferred-contracts) never anchors provisioning or
  usage evidence.
- The server logs a warning at startup for every provisioning or usage key with no scope.
- The scope applies to reports accepted after the change. Reports already
  accepted stay until a newer report replaces them or they pass the
  provisioning window, so after narrowing a key have the right adapter report
  again.
- `pacto evidence verify` holds no consumer contract, so it checks the
  signature, producer, subject and kind only.

- A contribution grant ([Write a source](any-platform.md#write-a-source)): an `allowedContractRepos` entry of exactly `<registry>/pacto-inferred/<producerId>`
  lets the producer contribute signed records to
  `<registry>/pacto-inferred/<producerId>/services`. `GET
  /api/evidence/v1/producers` advertises the grant with the producer's public
  keys.
- Loading refuses an entry under `pacto-inferred` that names another
  producer, a deeper path or the bare root.
- The server refuses an envelope whose contract ref is a contribution with
  `contract_ref_rejected`: a record is never a compliance subject.
- The endpoint shares the dashboard's network boundary, so CI reads it over
  https only.

Loading validates the schema version, identifier grammar, duplicate key ids, contradictory producer bindings, missing or traversing key files and malformed patterns.

**Distributing the trust store is an out-of-band operator responsibility.** The protocol verifies against whatever keys the host trusts and never fetches them. In Kubernetes the trust store is a Secret mounted read-only (`evidence.trust.existingSecret`).

For Kubernetes deployment (trust store, trust config, subjects, registry credentials), see [The Evidence Server](integrations/kubernetes/delivery-setup.md#evidence-server).

## External catalog reference

This page describes how [the operational graph](how-pacto-works.md#three-identities) names
the systems outside your Pacto system that contracts depend on: vendor APIs,
managed cloud services and legacy hosts. Each one is a single graph node of
kind `external`, so "who depends on Stripe?" has an answer before anyone
[claims](#claim-an-external-system) Stripe. The
[operational graph reference](#external-systems)
covers how queries return them.

![Home with the External systems fold open: each external system with its consumers](assets/screenshots/dashboard-fleet-externals-light.png#only-light)
![Home with the External systems fold open: each external system with its consumers](assets/screenshots/dashboard-fleet-externals-dark.png#only-dark)

An external system never clears a gate. Pacto delivers none, never checks a
version range against one and reports its status as `Unknown`.

### Identities

An identity is a path of lower-case segments. The same string is the graph key
and the CLI and MCP subject `external:<identity>`.

| Form | Example | Used for |
|---|---|---|
| `<vendor>` | `stripe` | A vendor API, one global segment |
| `<provider>/<service>/<account-or-project>/<region>/<id>` | `aws/rds/123456789012/eu-west-1/orders-db` | A managed cloud resource |
| `host/<registrable-domain>` | `host/corp-legacy.example` | A host no catalog entry classifies |

Rules:

- at most five segments and 253 bytes;
- each segment is 1 to 63 lower-case letters, digits, `.`, `_` or `-`, starts
  and ends with a letter or digit and never contains `..`;
- a `host` identity has exactly two segments;
- `other-egress` is reserved for the [cap](#the-cap) node.

An identity carries no cluster: a vendor is the same system whichever cluster
calls it. The operator reports a host that an `ExternalName` Service, a
selectorless Service or a `ServiceEntry` names, and no catalog entry
classifies, as `legacy`.

### How a declared external joins

A dependency with `external: true` and no `ref` joins the first identity that
applies, in this order:

| Order | Match | Rule |
|---|---|---|
| 1 | `identity` | The dependency's [`identity`](contract-reference/index.md#name-an-external-system) field (`pactoVersion: "2.5"`) |
| 2 | `catalog-alias` | A catalog alias equal to the dependency name, or to its normalized form (`Stripe API` is `stripe-api`), ignoring case; organization entries first |
| 3 | `host` | The registrable domain of a name that is a hostname with a public suffix: `api.corp-legacy.example` joins `host/corp-legacy.example` |
| 4 | `normalized-name` | The name lower-cased, a numeric `:port` dropped, with spaces, `_` and `/` turned into `-` and other characters dropped: `Legacy MQ` and `legacy-mq` join `legacy-mq` |

A dependency with a `ref` resolves through its provider contract and never
joins. A name that normalizes to nothing, or to `other-egress`, stays an
unresolved external dependency. Consumers write nothing new: two contracts that
declare `Stripe` and `stripe-api` join one `stripe` node through the default
catalog. Two unrelated systems that share a generic name, such as `model`, also
join by name; set `identity` or add an organization alias to tell them apart.
A managed resource such as `aws/rds/123456789012/eu-west-1/orders-db` takes
the class of its provider and service entry (`aws/rds`) and keeps its own name.
The external page says how its consumers join it: by a declared identity, by a
registrable domain or by name only.

### Catalog format

A catalog is one YAML file. Pacto decodes it strictly and rejects unknown keys.

```yaml
apiVersion: catalog.pacto.trianalab.io/v1
entries:
  - identity: stripe
    class: vendor-api
    label: Stripe
    aliases: [stripe, stripe-api]
    hosts: [api.stripe.com, "*.stripe.com"]
    sdkModules: [github.com/stripe/stripe-go, npm:stripe, pypi:stripe, "maven:com.stripe:stripe-java"]
    keyPatterns: ["STRIPE_*"]
    openapi: "https://docs.stripe.com/openapi.json@sha256:7c21..."
  - identity: aws/rds
    class: managed-cloud
    hosts: ["*.rds.amazonaws.com"]
    terraform: ["aws_db_instance:identifier"]
    crossplane: [rds.aws.upbound.io/Instance, rds.services.k8s.aws/DBInstance]
    inventory: ["rds:db"]
```

| Field | Required | Rule |
|---|---|---|
| `apiVersion` | Yes | Exactly `catalog.pacto.trianalab.io/v1` |
| `entries[].identity` | Yes | A valid [identity](#identities), unique in the file; a `managed-cloud` entry names exactly `<provider>/<service>` |
| `entries[].class` | Yes | `vendor-api`, `managed-cloud`, `legacy` or `unclassified` |
| `entries[].label` | No | The name the dashboard shows |
| `entries[].aliases` | No | Dependency names that join this entry; non-empty |
| `entries[].hosts` | No | Lower-case DNS names with an optional leading `*.` |
| `entries[].sdkModules` | No | Client libraries: a bare Go module path without its `/vN` suffix, `npm:<package>`, `pypi:<normalized name>` (lower case, runs of `-`, `_` and `.` as one `-`) or `maven:<groupId>:<artifactId>` |
| `entries[].terraform` | No | `managed-cloud` only. A lower-case resource type, optionally with the attribute that holds the resource id: `aws_sqs_queue` or `aws_db_instance:identifier`. An id attribute named like a password, secret, token, key, credential, private key or DSN is refused |
| `entries[].crossplane` | No | `managed-cloud` only. `<api group>/<Kind>` of a managed resource of Crossplane, ACK, Config Connector or ASO, or of a claim or composite resource of your own XRD. The default catalog's rows are the only kinds the operator's chart grants `list` on to read [managed resources](#managed-resources); a kind an organization catalog adds classifies what other sources report and is never listed |
| `entries[].inventory` | No | `managed-cloud` only. A cloud inventory resource type: an AWS Resource Explorer type such as `rds:db`, a Google Cloud Asset Inventory type such as `sqladmin.googleapis.com/Instance` (case kept) or an Azure Resource Graph type such as `microsoft.dbforpostgresql/flexibleservers`. AWS and Azure types are lower case; at most 200 bytes. A catalog that sets it needs this release or later |
| `entries[].keyPatterns` | No | Environment and secret key names: `A-Z`, `0-9` and `_`, with at most one trailing `*` |
| `entries[].otel` | No | `dbSystem`, `messagingSystem` and `rpcSystem` lists of OpenTelemetry system values |
| `entries[].openapi` | No | The vendor's published OpenAPI document, pinned by digest: `<oci:// or https:// reference>@sha256:<64 lower-case hex>`, at most 512 bytes. An `https://` reference needs a host and carries no credentials, query or fragment; an `oci://` one is `repository@digest`. See [the OpenAPI link](#the-openapi-link) |

An alias, host, key pattern, SDK module, Terraform resource type,
Crossplane kind or inventory type claimed by two entries of one file is an error, and the error
names the entry.
A file holds at most 2000 entries and 1 MiB. Pacto joins declared dependencies
by `aliases`. `hosts`, `keyPatterns`, `sdkModules`, `terraform`, `crossplane`,
`inventory` and `otel` classify what `pacto init`, the operator and trace sources
recognize, as [Matching](#matching) describes.

#### The OpenAPI link

Pacto never fetches the document; the digest is the change signal:

- When the digest moves, the system's
  [inferred contract](#the-bundle) publishes a new
  revision and the fleet raises `EXTERNAL_CHANGED`; see
  [an external system changes or goes down](impact-what-if.md#an-external-system-changes-or-goes-down).
- Only `pacto fleet publish-inferred --external-catalog` reads the key. The
  operator loads no organization catalog yet, and the default catalog links
  no document.
- An organization entry without `openapi` removes a link an earlier revision
  recorded, on the next complete run.
- Catalogs decode strictly, so a catalog that sets `openapi` needs this
  release or later.

### Matching

`pacto init`, the operator and the fleet all classify through the same
matcher, and so do the hosts of
[calls that leave the cluster](#operational-graph-egress).

| Input | Rule | Confidence |
|-------|------|------------|
| A host | The longest catalog host rule wins, an exact host over a `*.` wildcard of the same length. An exact rule matches only that name, and `*.example.com` matches its subdomains and never `example.com` itself | `likely` |
| A host no rule names | Three or more labels and a public registrable domain give `host/<registrable-domain>`. A two-label name matches only a catalog rule, because a namespace short form such as `orders.shop` reads like a vendor's domain | `likely` |
| A configuration key name | Compared without case against the entries' key patterns, with `-` and `.` read as `_`, so the Secret name `stripe-credentials` reads like `STRIPE_CREDENTIALS` | `possible` |
| An SDK a folder's manifest or lockfile lists | The package name in its ecosystem. A Go module matches with its `/vN` suffix dropped, and so does any package under a listed module | `possible` |
| A Terraform `resource` or a Crossplane object in the folder | Its resource type, or its `<group>/<Kind>`, equals an entry's row | `possible`; `likely` for a Crossplane object whose connection Secret the workload reads |
| An OpenTelemetry `db.system`, `messaging.system` or `rpc.system` value | Compared exactly, without case, against the entries' values. A protocol no entry claims, such as `grpc`, gives no match. The default catalog claims only values that name one managed service, such as `aws_sqs` or `dynamodb`, so a generic `postgresql` or `kafka` callee stays unresolved | `likely` |

A configuration value is a host candidate only when it has a scheme
(`https://`), a port or a key named like a host: one that contains `url`,
`uri`, `host`, `endpoint`, `addr`, `address`, `server` or `broker`. A
value that names no host can still match by its key name. `likely` means a
host or a system value matched. `possible` means only a key name did, and
nothing else confirms it.

#### Redaction

The matcher reads a host and a port and nothing else:

- A URL keeps only its host and port. The user name, password, path, query and
  fragment are never read, so
  `postgres://user:pass@db.xyz.rds.amazonaws.com:5432/app?password=x` shows as
  `db.xyz.rds.amazonaws.com:5432`.
- A value under a key that names a password, secret, token, key, credential,
  private key or DSN is never parsed. Only its key name is matched. The rule
  reads parts of a name, so a `DATABASE_DSN` or `KEYCLOAK_URL` value gives no
  host either.
- A Secret contributes its name and key names, never a value.
- A comma-separated seed list, such as Kafka brokers, gives one host per entry,
  and a `jdbc:` prefix is dropped.

#### Names that never match

An IP address, a single label, `localhost`, a name with a `svc` label (such as
`orders.shop.svc.corp.local`), a `*.cluster.local` name and a name with a label
outside RFC 1123 give no match. In-cluster names stay dependencies on services.
A value that does not parse gives no match, never part of the string.

#### Managed resource identities

- A Terraform resource or Crossplane object gets the identity
  `<provider>/<service>/<account>/<region>/<id>` only when the provider,
  account, region and id are all literals in the folder.
- The id is the entry's id attribute (Terraform) or the
  `crossplane.io/external-name` annotation, else the object's
  `metadata.name` (Crossplane). A Terraform resource whose id attribute is
  not a literal is named by its label, and the id is listed as missing.
- When a part is missing, Pacto never invents it: the dependency keeps the
  entry's identity and the inferred record names the resource and the parts
  it misses, as below.
- A five-segment identity takes the class, label and aliases of its
  `<provider>/<service>` entry.

```yaml
external:
  identity: aws/sqs
  resource: {type: aws_sqs_queue, name: newsletter-signups, missing: [account, region]}
```

### The default catalog

Every Pacto binary embeds a default catalog of well-known vendors (Stripe,
Twilio, SendGrid, Anthropic, OpenAI, GitHub, Slack, PagerDuty, Datadog, Auth0,
Algolia and Mailgun) and the AWS, Google Cloud and Azure managed services.
Each host, SDK module, Terraform resource type, Crossplane kind and inventory
type cites the vendor documentation it comes from.

Each core release publishes the same bytes as an OCI artifact at
`ghcr.io/trianalab/pacto/external-catalog:<core version>` and signs it with
Cosign keyless signing, as [Installation](support-policy.md#supply-chain-what-is-signed-and-what-is-not)
lists. The digest is the sha256 of a manifest that depends only on the catalog
bytes, so the embedded copy and the published artifact have one digest. Every
answer records that digest in `externalCatalogs`, whichever copy was used.

Pacto checks the default catalog's signature only when a configured source
already reads `ghcr.io`, so a private-registry or air-gapped installation never
calls it. The check runs in the background and never delays a build: the first
answer reports `signature: unknown` with a reason saying the check is running,
and a later refresh reports the result. A one-shot command such as
`pacto fleet` never starts the check; the dashboard and `pacto mcp`
report the result. When the signature verifies, `copy` reads `registry`: the
embedded copy matches the signed artifact. Otherwise `copy` reads `embedded`: Pacto classifies with the copy
compiled into the binary and `reason` says why the signature was not checked.
A release run from a branch other than `main` signs with another identity, so
that version's default catalog reads `unverified` and the embedded copy still
classifies.

### Organization catalogs

An organization catalog adds entries and overrides default ones. An entry with
the identity of a default entry replaces it, and an alias, host, key pattern, SDK
module, Terraform resource type, Crossplane kind or inventory type the
organization claims is taken from any default entry that also claims it.

Give it by digest:

| Surface | Setting |
|---|---|
| `pacto fleet`, `pacto impact`, `pacto mcp`, `pacto stats` | `--external-catalog oci://REPOSITORY@sha256:DIGEST` |
| `pacto init` | `--external-catalog` or `PACTO_EXTERNAL_CATALOG`, which `pacto pack`, `pacto push` and `pacto explain` also read |
| `pacto dashboard` | `--external-catalog` or `PACTO_DASHBOARD_EXTERNAL_CATALOG` |
| The operator-managed dashboard | Chart value `dashboard.externalCatalog` |

A tag is refused, because a tag can move. The digest pin is what Pacto trusts
the catalog by: its signature is reported as `unknown` with the reason and
never decides whether it loads. A catalog Pacto cannot pull or parse is
skipped, the default catalog alone classifies and the answer is partial with
`EXTERNAL_CATALOG_UNAVAILABLE`.

Publish one with [ORAS](https://oras.land/) and pin the digest it prints:

```bash
oras push registry.example.com/platform/external-catalog:2026-11 \
  --artifact-type application/vnd.pacto.external-catalog.v1 \
  catalog.yaml:application/vnd.pacto.external-catalog.v1+yaml
```

Pacto reads any manifest with that `artifactType`, the OCI empty config
descriptor (ORAS writes it when no `--config` is given) and one layer of the
media type `application/vnd.pacto.external-catalog.v1+yaml`. From a Pacto
checkout, `go run ./cmd/genexternalcatalog check -f catalog.yaml` validates the
file merged over the default and prints the entry count. The digest it prints
belongs to Pacto's own minimal manifest; ORAS adds annotations, so pin the
digest the registry returns.

### The cap

One answer names at most 200 external systems. Beyond that, the least-consumed
fold into one `other-egress` node of class `other-egress`, whose `folded`
counts them; a relationship to a folded system keeps its real `toExternal` and
gains `foldedInto: other-egress`. The answer is partial with `EXTERNAL_CAP`.
The snapshot itself keeps every identity. A list answer shows at most 50
consumers of one external system, with `consumersTotal` and `sourcesTotal`
counting them all.

### Restricted views { #external-catalog-reference-restricted-views }

A caller who cannot see a consumer never learns its name. An external system
lists only visible consumers and counts the rest in `hiddenConsumers`, and its
totals count visible data only. An external system that only hidden services
declare, call or use is left out and counted in the Overview's
`hiddenExternals`. An observed or inferred edge follows its caller, and
evidence read on a hidden target is dropped even when its service stays
visible. The cap
ranks on visible consumers, so two callers with the same view get the same
answer.

### Limitations

| Limitation | Raised when |
|---|---|
| `EXTERNAL_CATALOG_UNAVAILABLE` | The organization catalog could not be pulled or is not a valid catalog |
| `EXTERNAL_CAP` | An answer folds external systems into `other-egress` |
| `EXTERNAL_USE_UNATTRIBUTED` | A source reported external uses of a service the snapshot does not hold, or with an invalid identity; they are dropped |
| `EXTERNAL_CATALOG_MISMATCH` | A source classified external uses with a catalog other than the one the snapshot classifies with |
| `EXTERNALS_UNREPORTED` | A target's source cannot say which external systems it uses (an older operator, partial coverage or a stale status) |

![The page of one external system: the services that call it and the catalog entry that classified it](assets/screenshots/dashboard-external-entity-light.png#only-light)
![The page of one external system: the services that call it and the catalog entry that classified it](assets/screenshots/dashboard-external-entity-dark.png#only-dark)

### What's next { #external-catalog-reference-whats-next }

- [What pacto init reads](contract-reference/index.md#pactify-external-dependencies): the externals
  `pacto init` finds in a folder
- [Operational graph](how-pacto-works.md#relationships-declared-observed-inferred):
  how observed and inferred edges to external systems join the graph

## What Pacto detects { #detection }

On start and every 5 minutes the operator reads what the cluster provides
and writes it to the `<release>-detected` ConfigMap in its namespace, such as
`pacto-operator-detected`. Each row is inferred and carries its source and
when it was read. Nothing is turned on:
detection changes no argument, rule or feature.

| Row | Read from | Example |
|---|---|---|
| Registry | Running pods, one vote per namespace | `ghcr.io/acme in 9 of 11 namespaces, 87% of workloads` |
| Cloud | Node `providerID` and labels | `GKE on 6 of 6 nodes` |
| Sign-in | API discovery | `Dex serves dex.coreos.com/v1` |
| Exposure | HTTPRoutes and Ingresses, one vote per namespace | `Gateway API with HTTPRoutes in 4 of 5 namespaces` |
| Metrics | API discovery | `Prometheus Operator serves monitoring.coreos.com/v1` |
| Nodes | Node kernels | `kernel 6.1 on 6 of 6 with BTF likely` |
| Istio egress and Cilium FQDN | API discovery; see [Calls that leave the cluster](#operational-graph-egress) | `ServiceEntry CRD present` |
| Egress gateway | Pods labelled `istio=egressgateway` in `istio-system`, only when found | `1 Istio egress gateway found; logs: auto` |
| OTel Collector, Tempo, Jaeger and Datadog | Running pods and Services, only when found; see [Trace backends](#trace-backends) | `query API on port 16686` |
| Managed resources | Crossplane, ACK, Config Connector and ASO objects of the external catalog's kinds; see [Managed resources](#detection-managed-resources) | `14 managed resources` |
| Terraform state | The states `controller.terraformStates` lists, only when set | `2 listed states read` |
| Cloud inventory | The cloud `controller.cloudInventory` names, only with a workload identity | `aws` |
| Namespace guard | Under profile platform, the chart's guard state and, when it renders, the guard's ValidatingAdmissionPolicy and binding by name; see [Namespace guard](integrations/kubernetes/installation.md#namespace-guard). `on` only while the binding denies and the policy fails closed, is current and has no type warnings; `off` with why (a chart value, a binding that only warns or a missing policy); `unknown` when the read fails | `refuses hand-written claims and namespaced XRs (kinds the Crossplane adapter may create) with NamespaceNotOwned` |
| Backstage | A running Backstage image and a Service on port 7007 in its namespace; see [A detected catalog](any-platform.md#a-detected-catalog). With no Backstage image in a watched namespace the row reads `not detected`, partial, because an external Backstage is invisible to the cluster | `Backstage` |

The rows show under Data sources in the dashboard, in `helm upgrade` notes
and in the CLI:

```bash
pacto fleet status --k8s --detected k8s:pacto-operator-system/pacto-operator-detected
```

A registry or exposure row prints a command to review only when one
candidate holds most namespaces and leads every other one. Docker Hub
official images are never proposed as a push target. BTF reads likely,
unlikely or unknown and is never confirmed. A missing or stale detection shows on its own row and never
makes an answer partial.

With `controller.watchNamespaces` the registry row is partial and names the
watched namespaces, and cloud and nodes are unknown. Beyond the ConfigMap it
writes and the operator Deployment that owns it, the only grant detection adds
is `nodes list` in the cluster-wide ClusterRole; see
[Run with least privilege](integrations/kubernetes/access-and-security.md#what-detection-reads-and-writes).

### Managed resources { #detection-managed-resources }

The operator lists the objects of the `crossplane` kinds of the
[default external catalog](#the-default-catalog)
and writes their names, verified claim and engine to the ConfigMap, at most
500 per cluster; the fleet shows them as
[managed resources](#managed-resources). The chart
grants `list`, and no other verb, on those kinds' plurals in each catalog group
the cluster serves when `helm` runs. It never grants a group by suffix, so a
kind that holds key material, such as Config Connector's
`IAMServiceAccountKey`, is never read. When the cluster serves
`apiextensions.crossplane.io/v1`, the chart also grants `list` on the XRDs and
on the composite and claim plurals of each XRD it can look up. Under
`helm template` the lookup is empty and the row names the claim kinds it
cannot list. A claim label counts only when the composite's `spec.claimRef`
names that claim. A group the cluster serves after install reads `unread` and
raises `MANAGED_GROUP_UNREAD` until you run:

```bash
helm upgrade <release> oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version <version> -n <namespace> --reset-then-reuse-values
```

#### Terraform state and cloud inventory

The operator reads Terraform and OpenTofu states and the cloud inventory only
when you name them, and only through the workload identity on
`serviceAccount.annotations`, never a node identity:

```yaml
controller:
  terraformStates:
    - s3://acme-tf/prod/terraform.tfstate?region=eu-west-1
    - gs://acme-tf/prod/default.tfstate
    - azurerm://acmetf/tfstate/prod.terraform.tfstate
  cloudInventory: aws  # aws, gcp, azure or "off" (the default)
```

From a state it keeps the resource type, id, region and engine, and no other
attribute value. Repository discovery reports an `s3`, `gcs` or `azurerm` backend block as the
finding `TERRAFORM_BACKEND`, and the operator reads that state once you list it.
The same identity often pulls from the registry, so `cloudInventory` stays
`"off"` until you name the cloud. Bind the identity a read-only role:

| Cloud | Annotation | Read-only grants |
|---|---|---|
| AWS | `eks.amazonaws.com/role-arn`, or EKS Pod Identity | `resource-explorer-2:Search` on the default view of `AWS_REGION`, `s3:GetObject` on the listed states |
| Google Cloud | `iam.gke.io/gcp-service-account` | `roles/cloudasset.viewer` on the service account's project, `roles/storage.objectViewer` on the state bucket |
| Azure | `azure.workload.identity/client-id` | `Reader` on the subscriptions to read, `Storage Blob Data Reader` on the state container |

On Google Cloud the operator refuses to read when the metadata server answers
with a service account other than the annotated one.

A key the [Evidence Server](integrations/kubernetes/delivery-setup.md#evidence-server) accepts `ResourceProvisioned`
from must set `allowedProviderRepos` to the offering provider's repository, so
a consumer team's own key cannot put its resource through an offering. The
ConfigMap holds the inventory for anyone who may read ConfigMaps in the
operator namespace, so keep that namespace admin-only.

## Evaluate a workload with no Pacto { #linked-workloads }

A team publishes `payments` 2.3.0 with `pacto ci --publish` (or
`pacto publish --image`) and deploys it with Argo CD, Flux or any other tool.
The operator sees the Deployment run an image that the published bundle
records, and checks that workload against the `payments` 2.3.0 contract with
the same evaluation and finding codes a `Pacto` resource gets. Nobody writes a
`Pacto` resource, and the operator creates none.

### How the operator links a workload

Every minute the operator lists the Deployments, StatefulSets and CronJobs in
the namespaces it watches, with their running pods, and links each workload to a published contract by one of two signals:

| Signal | When it links | Example |
|---|---|---|
| Image digest | A running container's image digest is in the signed images record of a bundle the [organization index](ci.md#consumers-from-the-organization-index) names, and the record's image repository is the container's | `observed: image digest sha256:ab12… since 3m ago; no Pacto` |
| `pacto.trianalab.io/contract` annotation | The workload carries the annotation, set by the team's own chart. Use it for an image several services share | `pacto.trianalab.io/contract: oci://ghcr.io/acme/contracts/payments:2.3.0` |

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: payments
  namespace: shop
  annotations:
    pacto.trianalab.io/contract: oci://ghcr.io/acme/contracts/payments:2.3.0
```

The rules, in order:

- **A `Pacto` resource wins.** A workload a `Pacto` targets is never linked;
  the `Pacto` evaluates it. A declaration that names the workload
  ([`pacto block publish`](#when-a-declaration-replaces-an-inferred-service))
  wins over a link too.
- **The annotation wins over the digest.** Its value must be a strict OCI
  reference, `oci://host/repo:tag` or `oci://host/repo@sha256:<64 hex>`, with
  no user info and at most 255 characters. Anything else links nothing and
  reports `LINK_ANNOTATION_INVALID`, which names the workload and never repeats
  the value.
- **Credentials.** The operator pulls an annotated contract with the
  credentials it loads `Pacto` contracts with only when the organization index
  names its repository. It pulls every other annotated contract anonymously,
  so writing a Deployment never borrows the operator's registry access. It
  reads the organization index with the installation credentials, and the
  images records with the contract loader's.
- **Recent versions.** By digest, a workload links when it runs one of the
  five newest release versions of its service, or the version its image tag
  names. A workload that runs an older version with a changed image stays an
  inferred service.
- **Ambiguity never merges.** A digest the images records of two services
  hold, or containers whose digests point to two services, link nothing and
  report `INFERRED_REPLACEMENT_AMBIGUOUS`. When several release versions
  of one service record every digest a workload runs, or its pods run the
  images of different versions mid-rollout, it links to the newest with
  `LINK_VERSION_AMBIGUOUS`. Its version is then unknown: `pacto impact` reads
  it as an unverified consumer, and a dependency on it reads no version.
- **No registry, no digest.** With no `registry` value the operator links by
  annotation only, and the source state says `LINK_DIGEST_OFF`.

An images record carries a signature, and the operator does not verify it
yet. Until it does, any publisher with write access to a
contract repository can claim another team's digest from the same image
repository. The link tip in the dashboard says the record is unverified. A link only judges a workload by observation; it never
wins over a `Pacto` or a declaration.

### What the evaluation sees

The operator judges the linked workload as if a `Pacto` named it, with
`spec.target.workloadRef` set and `serviceName` set to the one Service whose
selector matches the pod template labels. With no matching Service, or more
than one, the interfaces read unknown.

- Dependencies are judged in full: a dependency on a linked provider reads
  reachable or `DEPENDENCY_UNREACHABLE`. A `Pacto` that matches the provider
  always wins over a linked workload.
- A linked workload carries no `interfaceBindings`, so each interface reads
  `OBSERVATION_UNSUPPORTED` (unknown) unless `controller.interfaceNameMatchDiscovery`
  is on and a Service port is named after the interface. To get
  `INTERFACE_ABSENT`, write a `Pacto` resource with `interfaceBindings`.
- Observation windows live in operator memory. A restart starts them again,
  so a negative becomes a violation only after a full stabilization window.

### Where the result lives

The operator writes the linked workloads to the `linked.json` key of the
`<release>-detected` ConfigMap, beside what [detection](#detection) writes,
under its own field manager `pacto-linker`. A reader trusts that key only when
that manager owns it. The linker adds no RBAC rule and no Helm value; it runs
whenever the operator runs from the chart.

- `pacto fleet --detected k8s:<namespace>/<release>-detected` and the managed
  dashboard read the key as source kind `kubernetes-linked`. Each linked
  workload is a target of its contract revision, and the inferred service it
  showed before is [handed over](#when-a-running-image-links-a-contract)
  to the declared service.
- The signed [target snapshot](integrations/kubernetes/delivery-setup.md#target-snapshot) carries
  the linked targets, so `pacto impact` and `pacto ci` count them as
  consumers.
- The linked workloads hold no workload a `Pacto` targets, so `pacto ci`
  never clears a row when `--detected` is its only consumer source: add
  `--k8s` or a target snapshot. An operator that runs no linker leaves the
  linked source advisory, so it changes no answer.
- Linked targets older than three minutes read stale.

| Limitation | Meaning |
|---|---|
| `LINK_INDEX_PARTIAL` | Some index entries or images records were not read this cycle (at most 200 reads per cycle). An unread entry may hold another version or service that records the same digest, so no new workload is linked by digest until they are read; a workload linked before keeps its link; partial |
| `LINK_DIGEST_OFF` | The operator has no registry, so it links by annotation only. Informational: it never makes the source partial |
| `SOURCE_PARTIAL` | A namespace could not be read, a linked contract could not be loaded, or the operator sampled the first 20000 running pods of a scope; partial |
| `LINKED_TARGETS_CAPPED` | More linked workloads than `linked.json` holds: 640 KiB, or less when the detection key leaves less room in the 1 MiB ConfigMap. The rest are left out and the source is partial |
| `LINK_VERSION_AMBIGUOUS` | Several release versions of the service record every running digest, or its pods run the images of different versions; the newest is evaluated, impact reads the workload as an unverified consumer and a dependency on it reads no version |
| `LINK_ANNOTATION_INVALID` | The workload's `pacto.trianalab.io/contract` value is not a strict OCI reference; the workload stays inferred |
| `LINK_ANNOTATION_UNREADABLE` | The contract the annotation names could not be pulled, so the workload is unknown; partial |

With no operator, as with `pacto fleet --k8s` from a laptop and no
`--detected`, nothing observes the running digest, so the workload stays an
[inferred service](#operational-graph-inferred).

## Read child installations { #fleet-federation }

A parent installation reads the fleet of each child installation, so one
dashboard, `pacto fleet` command or MCP fleet tool answers for all of them.

### Connect a child { #connect-a-child }

A parent installation reads each child that a `pacto-installation` data
source names under its registry, with the child's fleet-read token from
`PACTO_FEDERATION_TOKEN_<NAME>`, sent over plain `http://` only as the
[OpenCost token](mcp-reference.md#actual-spend) is. Set `PACTO_FEDERATION_HOST_<NAME>` to the host[:port]
you approved the token for: the token goes to that host only.

A fleet read uses a data source, child or cost, only when `sources.allowedHosts`
lists its host and the source is signed by a publisher `blocks.publishers`
lists with kind `source` or by a person the installation signer policy allows.
It dials an internal address only for a host an entry names exactly, never
for one a `*.<domain>` entry matches. Anything else is a row with
`BlockSignatureUnverified` or `HostNotAllowed`. List the catalogs this
installation reads from the child under the source's `catalogs`: deleting the
source names them to remove from `blocks.catalogs`.

### Give the parent a token { #give-the-parent-a-token }

The token is a `pacto-viewer` token for the dashboard audience only, so the
read writes nothing to the child. Set the child's chart value
`dashboard.auth.tokenSignIn.fleetReadSecret` and its operator mints one into
that Secret, valid 24 hours and renewed at half its life; sync it to the
parent as you sync other Secrets. Without the value,
mint one by hand:

```bash
kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 24h
```

### Ask a child { #ask-a-child }

`pacto_fleet_status` lists each child under `installations` with its `asOf`
and completeness; an unreadable child is listed with its error and makes
the answer `partial`. With `installation`, it pages one child's services
by domain, as `GET /api/fleet/installations` does. `pacto_fleet_search`,
`pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_explain` and
`--installation` on the matching `pacto fleet` commands take it too. Search
matches a child service's name or domain. A graph or an explain of a child
service is `partial`, because the parent reads only its status.

Each read names the installations it went through by installation key. A
child already on that path answers `FederationCycle`, and a read past four
installations answers `FederationDepthExceeded`.

## Know who a vulnerability affects { #vulnerabilities }

When a new CVE lands, ask Pacto one question: which revisions carry the
vulnerable package, where each one runs, who owns it and which services
depend on it. The answer comes from evidence your CI attached to each image.
Pacto never scans an image itself and ships no vulnerability database.

### How evidence gets attached { #how-evidence-gets-attached }

[`pacto ci --publish`](ci.md) builds each image a contract declares, then runs
the tools already on the runner's `PATH`. It makes an SBOM from the pushed
digest with `syft`, else `trivy`, when the contract declares none, and scans
that SBOM with `grype`, else `trivy`, else `osv-scanner`. It attaches the SBOM,
the scan and every VEX document in the contract directory's `vex/` folder to
the image digest as signed OCI referrers. With no tool on `PATH`, the publish
still succeeds, attaches nothing and names each image in its notes: those
images read unknown.

Each image artifact of the contract decides with two keys
([publish reference](contract-reference/index.md#vulnerability-evidence)):

- `sbom`: the SBOM file your build writes, attached instead of a generated one.
- `scan`: the scan result your build writes (`.json` or `.sarif`), or `none`
  to turn off generation and scanning for that artifact.

Pacto reads OSV, Trivy JSON, Grype JSON, SARIF, OpenVEX and CycloneDX VEX
into one model, whatever tool attached them. A VEX statement applies to the
image it is attached to; one whose products name another image digest is
ignored.

New vulnerabilities appear after a release, so run
[`pacto ci scan`](cli-reference.md#pacto-ci-scan) on a daily schedule. It
scans the newest and running versions again from their signed SBOMs and
attaches the checkout's VEX documents an image lacks. The
[GitHub Action](ci.md#github-actions) runs it on a `schedule`.

### Ask the question { #ask-the-question }

The same question has one name on every surface and returns the same JSON:

| CLI | MCP | Dashboard API |
| --- | --- | --- |
| `pacto fleet affected CVE-2026-0001` | `pacto_fleet_affected` with `query: CVE-2026-0001` | `GET /api/fleet/affected?query=CVE-2026-0001` |

A query is a vulnerability id, such as a CVE or GHSA id, matched against signed
scans, or a package range, matched against signed SBOMs:

```bash
pacto fleet affected CVE-2026-0001 --running
pacto fleet affected 'openssl@<3.0.14'
pacto fleet affected 'pkg:golang/golang.org/x/net@<0.23.0' --status affected,unknown
```

A range is a semver constraint, or `=<version>` for a version semver cannot
read. Each item names the revision, the matching packages, the severity, the
fixed version, the VEX statement or exception that covers it, the targets
that run it, its owner and the consumers that depend on it. Affected items
come first, running revisions first, then by severity. A scan older than
`--max-scan-age`, else the installation's `vulnerabilities.scanMaxAge`, reads
`scanTooOld`, and the answer names that age in `maxScanAge`. Every answer carries
`asOf` and `completeness`, and pages 50 items at a time with a cursor.

### Statuses and reasons { #statuses-and-reasons }

| Status | Meaning |
| --- | --- |
| `affected` | Trusted evidence shows the vulnerability or the package |
| `underInvestigation` | A trusted VEX statement says so; it still counts as affected |
| `notAffected` | A trusted VEX statement says `not_affected` or `fixed` |
| `notFound` | A trusted, fresh scan or SBOM has no match. The CLI prints "no match in the scan of" its time |
| `unknown` | Pacto cannot tell, and `reason` says why |

| Reason | When |
| --- | --- |
| `noSbom` | No trusted SBOM is attached |
| `notScanned` | A vulnerability query against an SBOM with no scan |
| `scanTooOld` | The newest trusted scan is older than `maxScanAge` (default `168h`), or carries no time |
| `evidenceUnsigned` | Evidence is attached and none is signed by a publisher the installation trusts |
| `evidenceUnreadable` | Evidence could not be read, or a scan or the revision's evidence is over a bound |
| `sbomTooLarge` | The SBOM is over a bound, such as 20 000 packages or 4 MiB |
| `versionUnreadable` | A package query whose version semver cannot read and that is no exact match |
| `indexIncomplete` | The registry index had not read the repository |

Unknown is never safe. No surface says a query affects nothing while the
answer holds an unknown item. Only evidence signed by a publisher the
installation trusts counts: an unsigned clean scan or VEX statement can
neither clear nor mark a revision, and the summary counts it as `untrusted`.

SARIF from a tool that writes no package lines yields findings with no
package, so a package query never matches them.

### The service security state { #the-service-security-state }

A service's entity carries `security` for each running revision, the worst
first, and for its newest revision. Each lists its packages, open
vulnerabilities by severity, VEX statements, accepted exceptions and the last
scan with its scanner. Its status is `scanned`, or `unknown` with the reason.
Read it with
`pacto fleet entity service <key>`, `pacto_fleet_entity` or the
[service page](investigate-a-problem.md#vulnerability-state).

### The Stage gate { #the-stage-gate }

The installation sets the gate's limits in the operator chart's values:

```yaml
vulnerabilities:
  severityThreshold: critical   # critical, high, medium or low
  scanMaxAge: 168h              # a Go duration
```

A Stage opts into the `pacto.vulnerabilities` gate, and may tighten either
limit. A looser value is ignored and named in the verdict:

```yaml
spec:
  gates:
    vulnerabilities:
      minSeverity: high
      maxScanAge: 72h
```

On a promote, a revision whose contract declares no `image` artifact passes. A finding at or above
`minSeverity` in trusted evidence, with no trusted VEX statement and no
unexpired exception covering it, rejects the promote. A finding of unknown
severity meets every threshold. Otherwise, an image with no SBOM, no trusted
scan, a stale scan or only unsigned evidence holds the promote for a person,
who can [accept the unknown](how-pacto-works.md#what-unknown-means).
A rejection beats a hold, and nobody approves a rejection.

A Stage is a building block. Change its gate through the same plan and
publish as any other block, and the promoter applies the newest signed Stage
from `<registry>/pacto-stages`:

```bash
pacto block plan stage/payments-production --registry ghcr.io/acme \
  --set spec.gates.vulnerabilities.minSeverity=critical
```

Only a person publishes it; an agent writes a draft. The same limits on a
ladder step are a gate block of type `vulnerability`.

### Exceptions { #exceptions }

The service's owner accepts one vulnerability until a date, at most 30 days
ahead; an exception signed with a later date covers nothing:

```bash
pacto block plan service/oci://ghcr.io/acme/reports \
  --accept-vulnerability CVE-2026-0001 --until YYYY-MM-DD --reason 'not reachable'
```

On MCP, `pacto_block_plan` takes `accept_vulnerability: {id, until, reason}`.

The newest record per service, version and vulnerability wins. To extend or
shorten an exception, plan it again with a new `--until`. To end it, withdraw
it:

```bash
pacto block plan service/oci://ghcr.io/acme/reports \
  --withdraw-vulnerability CVE-2026-0001 --reason 'fixed in 1.6.1'
```

On MCP, send `accept_vulnerability: {id, reason, withdraw: true}`. A withdrawal
with no exception in force is refused with `ExceptionNotFound`.
Only a person who owns the service signs the exception; an agent writes a
draft a person accepts. The exception is attached to the newest published
version and covers that version only: a later version needs its own. An
expired exception covers nothing. The promoter and every client read the same
exceptions, and only from a person the installation's
`delivery.identities` signers name. Under the chart's `declare` owner policy
the promoter and every client also count a member of the owner's team, or of
the team the bundle's record attests when the contract declares no owner.

### Refusal codes { #refusal-codes }

The gate and `pacto ci` cite four codes from the
[refusal reference](refusal-reference.md#delivery):

- `VulnerabilityBlocksPromotion`: a vulnerability at or above the threshold
  that nothing covers.
- `VulnerabilityUnknown`: no SBOM, no scan or unread evidence.
- `ScanTooOld`: a scan older than `maxScanAge`, or a declared scan file older
  than the build.
- `EvidenceUnsigned`: only evidence no trusted publisher signed.
