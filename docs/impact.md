# Impact analysis (`pacto impact`)

Impact analysis answers the question a reviewer asks before merging: *if this
revision ships, who is affected?* Give it the old and new contract and it lists
the services that depend on this one, whether each still works with the new
version, where they run and who owns them.

```bash
pacto impact ./payments-api@1.4.0 ./payments-api@2.0.0 --local ./services
```

It joins two things Pacto already has. The semantic diff says *how* the contract
changed ([change classification](contract-reference/diff.md)). The
[operational graph](operational-graph.md) says *who depends on the service and
where it runs*. The CLI command, the MCP tool and the dashboard's
**Change analysis** workspace run the same analysis and, given the same
snapshot, return the same answer.

## Diff × graph → impact

```mermaid
flowchart LR
    OLD["Old revision<br/>contract + files"] --> DIFF["Semantic diff"]
    NEW["New revision<br/>contract + files"] --> DIFF
    DIFF --> CLASS["Classification<br/>NON_BREAKING · POTENTIAL_BREAKING · BREAKING<br/>breaking and potentially-breaking, kept separate"]

    SNAP["Operational graph<br/>immutable read model"] --> GRAPH["Dependents traversal<br/>direct + transitive"]

    CLASS --> IMPACT["Impact result"]
    GRAPH --> IMPACT
    IMPACT --> CONS["Affected consumers<br/>compatibility verdict · confidence"]
    IMPACT --> TARGETS["Active targets<br/>where the change lands"]
    IMPACT --> OWNERS["Owners to notify"]
```

A change can break consumers while every spec stays identical, such as an
amount switching from cents to euros. Raise the interface's
[`compatibilityEpoch`](contract-reference/sections.md#compatibility-epoch) and
the diff classifies the revision `BREAKING`, so its consumers are listed.

The diff is computed once over the old→new revision. The changed service is then
looked up in the graph and traversed in the **dependents** direction, direct and
transitive, over declared dependencies and resolved
[configuration references](impact-consumers.md#configuration-reference-consumers). Each dependent becomes an *affected consumer*, annotated with the
evidence Pacto has for that edge, and the result rolls up the **active
targets** the change would land in and the **owners** to notify.

Every answer inherits the snapshot's `asOf` time, `completeness`,
`limitations` and `sources`, so a partial fleet always reads as partial. When no fleet source
holds the changed service, `pacto impact` adds the new revision to the snapshot
so the services that depend on it are found, and the answer carries
`newRevisionAdded: true`. A snapshot it cannot add to, such as the dashboard's
published snapshot, answers with a `SERVICE_NOT_IN_FLEET` limitation, no
consumer list and an `unverified` gate.

## What an affected consumer carries

For each dependent the analysis records:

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
| **confidence** | How strongly the evidence supports the claim (see below). |
| **status / targets** | The consumer's aggregate status and the operational targets it runs in. |
| **clusters** | The ids of the clusters the consumer's targets run in, when the answer reads more than one cluster. Names, status and age are in the answer's `clusters`. A stale or unreachable cluster turns a `compatible` verdict into `unknown`. The answer's `unreadClusters` counts the clusters that publish to this hub and are not members, never naming one. See [Multi-cluster](multi-cluster.md#consumers-and-delivery-across-clusters). |
| **unmet** | Each [guarantee](contract-reference/dependencies-and-state.md#required-guarantees) the consumer requires that the new version does not meet, with both values. |
| **evidence** | The facts behind the consumer and their age, newest first: its targets, observed calls, unreachable findings, the file its inferred record read the dependency from and, for a removal, the provider's declared lifecycle. Stale evidence is marked. |
| **effect** | In an [event answer](impact-what-if.md), what the event does to the consumer: `breaks`, `may-degrade` or `unknown`. |
| **resources** | In a removal answer, what the consumer asked the removed service for, with one provisioning status per environment, at most 20 (`resourcesTotal` counts them all). |
| **note** | A plain-words qualifier. On a `BREAKING` change a `compatible` verdict only means the range accepts the new version, so the note says to check that the consumer does not use what the change removes. An open range such as `>=1.0.0` accepts every new major version, and the note says so. |

### Confidence model

Confidence grades how strongly the available evidence supports each
affected-consumer claim.

| Confidence | Exact meaning |
|------------|---------------|
| **contractual** | A declared dependency **with** a usable compatibility range. The consumer's own contract says it depends on this service and pins the versions it accepts. |
| **declared** | A declared dependency **without** a usable compatibility range. The dependency is stated, but no version constraint was pinned, so Pacto cannot compute a compatibility verdict. |
| **observed** | Runtime use of the dependency was observed in a window. Requires `--include-observed`. |
| **corroborated** | The declared dependency and an observed one agree. This is the strongest grade: contract and runtime say the same thing. |
| **inferred** | A transitive effect reached *through* another affected service (`depth > 1`). It follows from the graph. |
| **unknown** | A direct edge with no declaration and no observation. The effect is possible but unverified. |

> **An inferred path is a lead to verify.** Pacto reaches a transitive consumer
> through the graph. It tells you where to *look*; confirm whether the consumer
> breaks before you act on it.
>
> **Observed evidence only raises confidence when you opt in.** Without
> `--include-observed` the analysis is declared-only. Runtime observations then
> let a direct edge become `observed` or `corroborated`.

A `partial` snapshot is incomplete knowledge, an `unknown` verdict is
uncertainty and an `inferred` consumer is a lead to verify. Evidence older than
24 hours before `asOf` makes confidence `unknown`; see
[evidence freshness](impact-consumers.md#evidence-freshness).

## CLI

```bash
pacto impact <old> <new> --local .
```

`<old>` and `<new>` are the two revisions to compare: bundle paths or refs. They
are separate from the fleet snapshot and may be `oci://` references either way.

`pacto impact` reads the fleet through the same
[source flags](operational-graph-reference.md#sources) `pacto fleet` does, `--local`
included, which defaults to `.`. Point it only at offline sources and the whole
analysis stays offline.

Turn on runtime corroboration with `--include-observed`, or supply an OTLP/JSON
trace export with `--traces`, which implies it:

```bash
pacto impact ./payments-api@1.4.0 ./payments-api@2.0.0 \
  --local ./services \
  --traces ./traces.json
```

The output reports the classification, then the breaking and potentially-breaking
changes in separate lists, so a potential break never counts as a confirmed one.
It then lists each affected consumer with its owner, verdict and confidence, the
active targets and a warning when the snapshot is partial. The JSON output also
carries `owners` and `completeness` as fields.

Pacto finds consumers only in the sources it reads. With an `oci://` revision
and no other source of targets, it reads the signed
[target snapshot](ci.md#where-consumers-come-from) each cluster publishes
beside that registry and prints a `Registry:` line saying where it looked;
`--target-snapshot off` turns that off. With `--local` alone it sees only the
contracts in those folders. A `BREAKING` change that none of them depends on
ends `clear` and exits `0`, so `No affected consumers.` covers only those
folders.

- An answer over more than one cluster, such as on a hub with `--k8s`, adds
  the clusters it read and where each consumer runs:

```console
$ pacto impact oci://ghcr.io/acme/payments:2.0.0 ./payments --k8s --detected k8s:pacto-system/pacto-operator-detected
...
Clusters read: eu-prod (complete), us-prod (stale 14m); 1 cluster is not a member yet
Affected consumers (2):
  checkout                     direct     confidence=contractual  compat=incompatible owner=shop
    path: checkout > payments  provenance: declared  via: dependency
    clusters: eu-prod
  ledger                       direct     confidence=contractual  compat=unknown      owner=ledger
    path: ledger > payments  provenance: declared  via: dependency
    clusters: us-prod (stale 14m)
    note: cluster us-prod last published 14m ago, so Pacto cannot tell which revision of ledger runs there now
Release gate: blocked
```

### Release gate and exit status

Every answer ends in a release gate, `gate`, with the reason in `gateReason`.
The CLI exits on it, and the MCP tool returns it:

| `gate` | Exit | When |
|--------|------|------|
| `blocked` | `1` | The change is `BREAKING` and reaches a consumer that does not accept the new version, or has an `unmet` guarantee, and is *active*. Or a policy referrer that fails the new policy is active, whatever the classification. Or a [`--policy`](ci.md#accept-proposed-ranges) set to `fail` meets an unknown range or an uncontracted caller. |
| `unverified` | `2` | Nothing is shown to block the change, but the answer cannot clear it: a `BREAKING` change whose answer is partial, whose consumers none is shown to be safe or with clusters that are not members of this hub (`CLUSTERS_UNREAD`), or a policy referrer that fails the new policy and runs nowhere known, could not be checked or could not be resolved. |
| `clear` | `0` | The change is not `BREAKING` and every policy referrer was checked and passes the new policy, or the snapshot is complete and no service depends on the changed one, or every consumer [accepted the announced break](impact-consumers.md#announced-breaks) (`BREAKING_ACCEPTED`). |

A command that could not run also exits `1`, with nothing on stdout.

The answer also carries:

- `ranges`: the [range coverage](impact-consumers.md#range-coverage) of the
  changed service's consumers
- each announced consumer's `break` state
- an [advisory](impact-consumers.md#a-possible-break-on-an-inferred-interface)
  when a changed spec is only inferred

**Active means the snapshot knows of somewhere that consumer is deployed**: at
least one operational target. Compatibility is a statement about contracts;
active is a statement about the world.

`unverified` exists because a breaking change with consumers is never safe by
default. A consumer can be incompatible on paper with no known target, declare
no range, or match only by range. `--local` bundles declare no targets, so a
declared-only run of a breaking change with consumers exits `2`:

```console
$ pacto impact ./api-v1 ./api-v2 --local ./fleet
Impact: api 1.0.0 -> 2.0.0
Classification: BREAKING
Breaking changes: 2
Potentially breaking changes: 0
Ranges: 1 declared and 0 accepted of 1 dependency edges (100%)
Affected consumers (1):
  web                          direct     confidence=contractual  compat=incompatible owner=frontend
    path: web > api  provenance: declared  via: dependency
By outcome: 1 incompatible, 0 unknown, 0 compatible
Most affected owners: frontend 1 (1 incompatible)
Release gate: unverified
unverified: the change is BREAKING and 1 consumer depends on api, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run (for example --target-state) to tell deployed impact apart
$ echo $?
2
```

Give the snapshot a source that knows where things run, with evidence from
the last 24 hours, and the same command blocks:

```console
$ pacto impact ./api-v1 ./api-v2 --local ./fleet --target-state ./targets.yaml
Impact: api 1.0.0 -> 2.0.0
Classification: BREAKING
Breaking changes: 2
Potentially breaking changes: 0
Ranges: 1 declared and 0 accepted of 1 dependency edges (100%)
Affected consumers (1):
  web                          direct     confidence=contractual  compat=incompatible owner=frontend
    path: web > api  provenance: declared  via: dependency
    evidence: target production/kubernetes-workload/shop%2Fweb 10m0s before asOf
By outcome: 1 incompatible, 0 unknown, 0 compatible
Most affected owners: frontend 1 (1 incompatible)
Active targets (1): [production/kubernetes-workload/shop%2Fweb]
Release gate: blocked
breaking changes affect active consumers, which run on known targets and do not accept api 2.0.0: web
$ echo $?
1
```

#### Gating in CI

In CI that is one of two deliberate choices. Fail on any non-zero exit and an
unverified breaking change stops the job as a blocked one does. A promotion
pipeline that gates on *deployed* impact alone can treat `2` as a pass, as long
as the job supplies targets. Gate on the JSON instead (`--output-format json`,
then `classification == "BREAKING"`) and you gate on the contract alone, which
is what you want before anything is deployed. That JSON carries
`schemaVersion: pacto.dev/impact/v1`, the compatibility contract to branch on
before reading any other field.
[Put it in your repository](ci.md#on-every-pull-request-who-breaks) has a
pull-request step that gates on the JSON. The file `--target-state` expects is
documented under
[target-state fixtures](operational-graph-reference.md#what-a-target-state-fixture-looks-like).

### Against what runs

`pacto impact --running <new>` judges `<new>` against every running revision
of its service, keeping the worst gate, as the
[Argo CD plugin](integrations/kubernetes/gitops.md#gate-every-argo-cd-sync) does:

```bash
pacto impact --running . \
  --target-snapshot oci://ghcr.io/acme/pacto-targets:cluster-<uid> \
  --delivery-trust trust.yaml
```

- **Domain.** A local `<new>` takes the fleet domain holding its service name;
  several exit `1` (judge the `oci://` reference instead), none is
  `unverified` with `SERVICE_NOT_IN_FLEET`.
- **Ranges.** A running consumer whose range rejects `<new>` blocks, whatever
  the classification. A partial answer never clears.
- **First version.** With nothing running, a consumer range that rejects
  `<new>` blocks; a complete answer clears.
- **Unread.** A revision Pacto could not link, pull or trust, a tag-only link,
  an inferred workload or an unreadable workload source makes the answer
  `unverified` at best. A failed pull names only the ref: a registry error can
  carry credentials.
- **Hosts.** Revisions are pulled only from the snapshot hosts, an `oci://`
  `<new>` and `PACTO_RUNNING_REGISTRIES` (or `running-registries` in the
  config file).
- **Itself.** A target already running the digest of an `oci://` `<new>` is
  never its baseline, so a post-deploy gate, such as a
  [Kargo verification](integrations/kubernetes/gitops-kargo.md#kargo), passes
  `oci://<repo>@<digest>`.
- **Bounds.** At most 8 running revisions are judged and 32 unread lines are
  listed; the last line counts the rest, and the answer never clears over them.
- **Output.** `running` lists the revisions that run and those Pacto could not read.

### Interface consumers

| Change | The `portability` section names |
|---|---|
| An implementing offering moves a `producers.yaml` path to another adapter | The live resources the old adapter holds there; any makes the change `BREAKING` |
| The same rebinding, for each consumer | `EXTENSION_NOT_APPLIED`, `ADAPTER_PARTIAL_COVERAGE` and adapter-prefixed keys its workloads read |
| An adapter narrows or removes an extension field | The consumers that set it; with none the change is `NON_BREAKING` |
| An offering accepted from an inferred one is removed | The canonical offering its consumers move to |
| A consumer references the interface | It counts wherever the platform map resolves it to the offering ([Impact on portability](interfaces-and-adapters.md#impact-on-portability)) |

## The MCP tool and the dashboard

Agents get the same analysis as the read-only `pacto_impact` MCP tool. It belongs
to the **fleet query**
[family](mcp-reference.md#three-tool-families-and-their-boundaries) and shares
that family's boundaries: it projects the operational graph and grants no permission.
It analyses over the same snapshot as the `pacto_fleet_*` tools, so an impact
answer and a graph answer from the same interval carry the same `snapshotId`,
unless the impact answer carries `newRevisionAdded: true`. Its `event` and
`external` arguments and the workspace's event mode
[ask what happens if](impact-what-if.md), also of
[an external system](impact-what-if.md#an-external-system-changes-or-goes-down).

In the dashboard the analysis is one half of the **Change analysis** workspace,
served by `/api/fleet/impact`. It is entered from the service or revision you are
looking at, and the pair is in the URL so the answer is
shareable. It opens on one line: what kind of change it is and who it
reaches. What changed, the affected consumers, owners and targets and the
evidence gaps are folded below it, each with its count. It reads the **published** snapshot, the same one the
Operational Graph shows, so its `snapshotId` matches the graph. The **include-observed** control is enabled only when the host
declares an observation source, because observed evidence needs a real source.
**Plan…** offers what you may do
([act on what you found](investigate-a-problem.md#act-on-what-you-found)).

![Change analysis for payments-service 1.2.1 to 2.0.1: the change is breaking and blocked, and the Incompatible lane names api-gateway and orders-service](assets/screenshots/dashboard-change-analysis-light.png#only-light)
![Change analysis for payments-service 1.2.1 to 2.0.1: the change is breaking and blocked, and the Incompatible lane names api-gateway and orders-service](assets/screenshots/dashboard-change-analysis-dark.png#only-dark)

### Which refs a shared dashboard reads

A dashboard that serves other people, signed in or open, takes only `oci://`
refs of revisions in your view and reads each one's digest-pinned ref, as
`pacto_impact` does over HTTP. Only a local dashboard reads local folders.

Over stdio `pacto_impact` also reads the
[organization index](impact-consumers.md#consumers-from-the-organization-index)
and reports it in `consumerIndex`; over HTTP and in the dashboard it is never read.

## What's next

- [Ask what happens if](impact-what-if.md): impact for a service that becomes
  unavailable, is removed or regresses
- [Impact consumers and evidence](impact-consumers.md): configuration and
  policy referrers, observed callers and evidence freshness
- [The Pacto Operational Graph](operational-graph.md): the read model impact
  projects onto, and the knowledge vocabulary every answer carries
- [Change classification rules](contract-reference/diff.md): the semantic diff
  impact composes with the graph
- [MCP integration](mcp-integration.md): the fleet query tool family
  `pacto_impact` belongs to
