# Impact analysis (`pacto impact`)

Before you merge, `pacto impact` names every service your change affects, whether each still accepts the new version, where it runs and who owns it.

The first diagram shows the verdicts for one change, auth 3.0.0, and the second
shows where they come from. The CLI, agents and the dashboard get the same
answer, so a merge, a promotion and a review all read one verdict.

Three consumers of auth get three different verdicts:

```mermaid
flowchart LR
    %% caption: Each consumer gets its own verdict, and Unknown is never counted as fine.
    accTitle: Who breaks when auth ships 3.0.0
    accDescr: auth 3.0.0 is a breaking change. checkout accepts ^2.0.0 and is incompatible. reporting accepts every 2.x and 3.x version and is compatible. ledger declares no range and is unknown. checkout runs in production, so the release gate is blocked.
    change("auth 3.0.0<br><span class='sub'>breaking</span>"):::core
    subgraph consumers["Consumers"]
        direction TB
        checkout("checkout<br><span class='sub'>incompatible</span>"):::bad
        reporting("reporting<br><span class='sub'>compatible</span>"):::service
        ledger("ledger<br><span class='sub'>unknown</span>"):::unknown
    end
    change -- "^2.0.0" --> checkout
    change -- ">=2.0.0 <4.0.0" --> reporting
    change -- "no range" --> ledger
    checkout -- "runs in production" --> gate{{"Release gate<br><span class='sub'>blocked</span>"}}:::gate
    ledger -- "unknown" --> gate
```

- Each consumer's own range decides its verdict: `checkout` breaks and `reporting` does not.
- A consumer with no range is `unknown`, and unknown never clears a breaking change.
- An incompatible consumer that runs somewhere blocks the release gate.
- The gate sets the exit code: `1` blocked, `2` unverified and `0` clear.

<div class="pd-details" markdown>
<section data-for="change" data-kicker="The change" markdown>

## Check a change before it ships

Run impact on the revision you published last and the one you are about to ship:

```bash
pacto impact <old> <new> --local .
```

`<old>` and `<new>` are bundle paths or refs, either may be an `oci://` reference, and they are separate from the fleet Pacto reads. `pacto impact` reads the fleet through the same [source flags](operational-graph-reference.md#sources) as `pacto fleet`, `--local` included, which defaults to `.`. Point it only at offline sources and the whole analysis stays offline.

The output lists breaking and potentially breaking changes apart, then each affected consumer with its owner, verdict and confidence, the active targets and a warning when the answer is partial.

Pacto finds consumers only in the sources it reads. With an `oci://` revision and no other source of targets, it reads the signed [target snapshot](ci.md#where-consumers-come-from) each cluster publishes beside that registry and prints a `Registry:` line saying where it looked; `--target-snapshot off` turns that off. With `--local` alone it sees only those folders: a `BREAKING` change nothing there depends on ends `clear`, exits `0` and prints `No affected consumers.`

In the CLI
:   `pacto impact`

For agents
:   `pacto_impact`

</section>
<section data-for="checkout" data-kicker="Consumer" markdown>

## What an affected consumer carries

Every affected consumer carries:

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
| **confidence** | How strongly the evidence supports the claim (see the [confidence model](#confidence-model)). |
| **status / targets** | The consumer's aggregate status and the operational targets it runs in. |
| **clusters** | The ids of the clusters the consumer's targets run in, when the answer reads more than one cluster. Names, status and age are in the answer's `clusters`. A stale or unreachable cluster turns a `compatible` verdict into `unknown`. The answer's `unreadClusters` counts the clusters that publish to this hub and are not members, never naming one. See [Multi-cluster](multi-cluster.md#consumers-and-delivery-across-clusters). |
| **unmet** | Each [guarantee](contract-reference/dependencies-and-state.md#required-guarantees) the consumer requires that the new version does not meet, with both values. |
| **evidence** | The facts behind the consumer and their age, newest first: its targets, observed calls, unreachable findings, the file its inferred record read the dependency from and, for a removal, the provider's declared lifecycle. Stale evidence is marked. |
| **effect** | In an [event answer](impact-what-if.md), what the event does to the consumer: `breaks`, `may-degrade` or `unknown`. |
| **resources** | In a removal answer, what the consumer asked the removed service for, with one provisioning status per environment, at most 20 (`resourcesTotal` counts them all). |
| **note** | A plain-words qualifier. On a `BREAKING` change a `compatible` verdict only means the range accepts the new version, so the note says to check that the consumer does not use what the change removes. An open range such as `>=1.0.0` accepts every new major version, and the note says so. |

- [Consumers and ranges](impact-consumers.md)

</section>
<section data-for="reporting" data-kicker="Consumer" markdown>

## reporting is compatible

reporting accepts `>=2.0.0 <4.0.0`, which admits 3.0.0. On a `BREAKING` change its `note` asks you to check that reporting does not use what the change removes.

</section>
<section data-for="ledger" data-kicker="Consumer" markdown>

## Confidence model

ledger depends on auth with no range, so its verdict is `unknown`. Confidence grades how strongly the evidence supports each affected-consumer claim.

| Confidence | Exact meaning |
|------------|---------------|
| **contractual** | A declared dependency **with** a usable compatibility range. The consumer's own contract says it depends on this service and pins the versions it accepts. |
| **declared** | A declared dependency **without** a usable compatibility range. The dependency is stated, but no version constraint was pinned, so Pacto cannot compute a compatibility verdict. |
| **observed** | Runtime use of the dependency was observed in a window. Requires `--include-observed`. |
| **corroborated** | The declared dependency and an observed one agree. This is the strongest grade: contract and runtime say the same thing. |
| **inferred** | A transitive effect reached *through* another affected service (`depth > 1`). It follows from the graph. |
| **unknown** | A direct edge with no declaration and no observation. The effect is possible but unverified. |

**Observed evidence only raises confidence when you opt in.** Without `--include-observed` the analysis is declared-only; with it, runtime observations let a direct edge become `observed` or `corroborated`. `--traces <file>` supplies an OTLP/JSON trace export and implies it.

A `partial` answer is incomplete knowledge, an `unknown` verdict is uncertainty and an `inferred` consumer is a lead: confirm whether it breaks before you act on it. Evidence older than 24 hours before `asOf` makes confidence `unknown`; see [evidence freshness](impact-consumers.md#evidence-freshness).

</section>
<section data-for="gate" data-kicker="Release gate" markdown>

## Release gate and exit status

Every answer ends in a release gate, `gate`, with the reason in `gateReason`. The CLI exits on it, and the MCP tool returns it:

| `gate` | Exit | When |
|--------|------|------|
| `blocked` | `1` | The change is `BREAKING` and reaches a consumer that does not accept the new version, or has an `unmet` guarantee, and is *active*. Or a policy referrer that fails the new policy is active, whatever the classification. Or a [`--policy`](ci.md#accept-proposed-ranges) set to `fail` meets an unknown range or an uncontracted caller. |
| `unverified` | `2` | Nothing is shown to block the change, but the answer cannot clear it: a `BREAKING` change whose answer is partial, whose consumers none is shown to be safe or with clusters that are not members of this hub (`CLUSTERS_UNREAD`), or a policy referrer that fails the new policy and runs nowhere known, could not be checked or could not be resolved. |
| `clear` | `0` | The change is not `BREAKING` and every policy referrer was checked and passes the new policy, or the snapshot is complete and no service depends on the changed one, or every consumer [accepted the announced break](impact-consumers.md#announced-breaks) (`BREAKING_ACCEPTED`). |

A command that could not run also exits `1`, with nothing on stdout. The answer also carries `ranges`, the [range coverage](impact-consumers.md#range-coverage) of the changed service's consumers, each announced consumer's `break` state and an [advisory](impact-consumers.md#a-possible-break-on-an-inferred-interface) when a changed spec is only inferred.

`--local` bundles say nothing about where consumers run, so a breaking change with consumers exits `2`:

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

</section>
<section data-for="change-to-checkout" data-kicker="Accepted range" data-tone="bad" markdown>

## checkout accepts ^2.0.0

checkout's contract declares `compatibility: "^2.0.0"` on its auth dependency. The caret admits any 2.x and refuses 3.0.0, so the verdict is `incompatible` and the confidence `contractual`.

</section>
<section data-for="change-to-reporting" data-kicker="Accepted range" data-tone="ok" markdown>

## reporting accepts >=2.0.0 <4.0.0

3.0.0 is inside the range: `compatible`.

</section>
<section data-for="change-to-ledger" data-kicker="Accepted range" data-tone="unknown" markdown>

## No range declared

ledger declares no `compatibility`, so the verdict is `unknown` and the confidence `declared`. Add a range to turn it into a real verdict.

</section>
<section data-for="checkout-to-gate" data-kicker="Counts toward the gate" data-tone="bad" markdown>

## Active consumers block

**Active means the snapshot knows of somewhere that consumer is deployed**: at least one operational target. Compatibility is a statement about contracts; active is a statement about the world. Give the snapshot a source that knows where things run, with evidence from the last 24 hours, and the same command blocks:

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

The file `--target-state` expects is described under [target-state fixtures](operational-graph-reference.md#what-a-target-state-fixture-looks-like).

</section>
<section data-for="ledger-to-gate" data-kicker="Counts toward the gate" data-tone="gate" markdown>

## Unknown is never a pass

An unknown verdict does not block on its own, and it never clears a breaking change either. With [`--policy fail`](ci.md#accept-proposed-ranges) an unknown range blocks.

</section>
</div>

Each of those verdicts comes from two inputs, the diff and the graph:

```mermaid
flowchart LR
    %% caption: The diff says how the contract changed and the graph says who that reaches.
    accTitle: How pacto impact works
    accDescr: The old and the new revision go into a semantic diff. The diff and the operational graph make one impact answer, which the CLI and CI, agents and the dashboard's Change analysis read.
    oldrev("Old revision"):::service --> diff("Semantic diff"):::core
    newrev("New revision"):::service --> diff
    diff --> answer("Impact answer"):::core
    opgraph("Operational graph"):::core --> answer
    subgraph readers["Readers"]
        direction TB
        cli(["CLI and CI"]):::actor
        agents(["Agents"]):::agent
        dashboard(["Change analysis"]):::actor
    end
    answer --> cli
    answer --> agents
    answer --> dashboard
```

- The diff classifies the change as breaking, potentially breaking or not.
- The graph follows every dependent, direct and transitive, to the places it runs and the owners to tell.
- A partial graph gives a partial answer, never a clear one.
- Agents call the read-only `pacto_impact` tool and the dashboard opens **Change analysis**.

<div class="pd-details" markdown>
<section data-for="oldrev" data-kicker="Input" markdown>

## Old revision

The revision you published last: a bundle path or a ref.

```bash
pacto impact ./payments-api@1.4.0 ./payments-api@2.0.0 --local ./services
```

</section>
<section data-for="newrev" data-kicker="Input" markdown>

## New revision

The revision you are about to ship. A change can break consumers while every spec stays identical, such as an amount switching from cents to euros: raise the interface's [`compatibilityEpoch`](contract-reference/sections.md#compatibility-epoch) and the diff classifies the revision `BREAKING`, so its consumers are listed.

</section>
<section data-for="diff" data-kicker="How it changed" markdown>

## Semantic diff

The diff says how the contract changed: `BREAKING`, potentially breaking or not; see [change classification](contract-reference/diff.md).

In the CLI
:   `pacto diff`

</section>
<section data-for="opgraph" data-kicker="Who it reaches" markdown>

## Operational graph

The [operational graph](operational-graph.md) says who depends on the changed service and where it runs. Pacto follows its dependents, direct and transitive, over declared dependencies and resolved [configuration references](impact-consumers.md#configuration-reference-consumers). Each dependent becomes an affected consumer, and the answer rolls up the **active targets** the change would land in and the **owners** to notify.

Every answer inherits the graph's `asOf`, `completeness`, `limitations` and `sources`, so a partial fleet always reads as partial. When no source holds the changed service, `pacto impact` adds the new revision so the services that depend on it are found, and the answer carries `newRevisionAdded: true`. An answer that cannot add it, such as one over the dashboard's published snapshot, carries `SERVICE_NOT_IN_FLEET`, no consumer list and an `unverified` gate.

</section>
<section data-for="answer" data-kicker="One answer" markdown>

## Impact answer

The CLI, the MCP tool and the dashboard's **Change analysis** return the same answer over the same snapshot, and the JSON output carries `owners` and `completeness`. An answer over more than one cluster, such as on a hub with `--k8s`, adds the clusters it read and where each consumer runs:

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

</section>
<section data-for="cli" data-kicker="Reader" markdown>

## Gating in CI

Pick one of two gates. Fail on any non-zero exit to stop an unverified breaking change as a blocked one. A promotion pipeline that gates on deployed impact alone can treat `2` as a pass, as long as the job supplies targets. Gate on the JSON instead (`--output-format json`, then `classification == "BREAKING"`) to gate on the contract alone, which is what you want before anything is deployed. That JSON carries `schemaVersion: pacto.dev/impact/v1`: branch on it before reading any other field. [Put it in your repository](ci.md#on-every-pull-request-who-breaks) has a pull-request step that gates on the JSON.

### Against what runs

`pacto impact --running <new>` judges `<new>` against every running revision of its service, keeping the worst gate, as the [Argo CD plugin](integrations/kubernetes/gitops.md#gate-every-argo-cd-sync) does:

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
- **Itself.** A target already running the digest of an `oci://` `<new>` is never its baseline, so a post-deploy gate, such as a [Kargo verification](integrations/kubernetes/gitops-kargo.md#kargo), passes `oci://<repo>@<digest>`.
- **Bounds.** At most 8 running revisions are judged and 32 unread lines are listed; the last line counts the rest, and the answer never clears over them.
- **Output.** `running` lists the revisions that run and those Pacto could not read.

### Ask what happens if

The same analysis answers what happens if a service becomes unavailable, is removed or regresses, with no contract change: `pacto impact --unavailable <service>`, `--removed <service>` or `--regressed <service>@<digest>`. `--unavailable` and `--removed` also take `offering:<name>`, and `--changed` and `--unavailable` take `external:<identity>`. Each consumer then carries an `effect`, and an event never blocks. [Ask what happens if](impact-what-if.md) lists every event, its gate and the evidence it reads.

</section>
<section data-for="agents" data-kicker="Reader" markdown>

## The MCP tool and the dashboard

Agents get the same analysis from the read-only `pacto_impact` tool. It is a **fleet query** [tool](mcp-reference.md#three-tool-families-and-their-boundaries): it reads the operational graph and grants no permission. An impact answer and a graph answer from the same interval carry the same `snapshotId`, unless the impact answer carries `newRevisionAdded: true`.

For agents
:   `pacto_impact`

</section>
<section data-for="dashboard" data-kicker="Reader" markdown>

## Change analysis

In the dashboard the analysis is one half of the **Change analysis** workspace. It opens from a service or revision, with the pair in the URL to share. The **include-observed** control is enabled only when the host declares an observation source. **Plan…** offers what you may do ([act on what you found](investigate-a-problem.md#act-on-what-you-found)).

![Change analysis for payments-service 1.2.1 to 2.0.1: the change is breaking and blocked, and the Incompatible lane names api-gateway and orders-service](assets/screenshots/dashboard-change-analysis-light.png#only-light)
![Change analysis for payments-service 1.2.1 to 2.0.1: the change is breaking and blocked, and the Incompatible lane names api-gateway and orders-service](assets/screenshots/dashboard-change-analysis-dark.png#only-dark)

A dashboard that serves other people takes only `oci://` refs of revisions in your view, as `pacto_impact` does over HTTP. Only a local dashboard reads local folders, and only `pacto_impact` over stdio reads the [organization index](impact-consumers.md#consumers-from-the-organization-index).

</section>
</div>

## Try it

Compare the revision you published last with the one you are about to ship:

```bash
pacto impact ./payments-api@1.4.0 ./payments-api@2.0.0 --local ./services
```

## Next

Run this check on every pull request: [Put it in your repository](ci.md#on-every-pull-request-who-breaks).
