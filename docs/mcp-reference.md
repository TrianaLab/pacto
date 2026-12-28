# MCP reference

This page lists the tools, inputs and limits of `pacto mcp`. For a
walkthrough, start with [Drive Pacto from an agent](mcp-integration.md).

## Three tool families and their boundaries

| Family | Tools | What they do | Safety boundary |
|--------|-------|--------------|-----------------|
| **Authoring** | `pacto_edit`, `pacto_check`, `pacto_schema` and the `pacto_block_list`, `pacto_block_get`, `pacto_block_check`, `pacto_block_plan`, `pacto_block_publish` and `pacto_block_test` tools | Edit and validate Pacto *contracts*, and plan and publish every block, a new contract included. | The contract-file tools operate on contract files only; `pacto_edit` writes only after validation. Over HTTP only `pacto_schema` is served from them, and `pacto_block_plan` answers every plan as a draft that waits for a person. |
| **Generated service** | Derived per operation from a bundle's OpenAPI interfaces (`getUser`, `createRefund`, …) | Invoke the *live service* the contract describes. | Read-only (`GET`/`HEAD`) unless you pass `--allow-writes`; every call has a 30-second timeout and follows no redirect, so a 3xx comes back to the agent as the result. |
| **Fleet query** | `pacto_fleet_search`, `pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_status`, `pacto_fleet_explain`, `pacto_fleet_entities`, `pacto_fleet_entity`, `pacto_fleet_attention`, `pacto_fleet_neighborhood`, `pacto_fleet_map`, `pacto_fleet_versions`, `pacto_fleet_cost`, `pacto_fleet_revision_document`, `pacto_fleet_overview`, [`pacto_impact`](impact.md#the-mcp-tool-and-the-dashboard) | Read-only queries over the *operational system*: services, revisions, targets, owners, business domains, offerings, [external systems](external-catalog-reference.md), relationships and what needs attention. `pacto_fleet_get`, `pacto_fleet_graph` and `pacto_fleet_explain` take `external:<identity>`, and `pacto_fleet_entities` lists them with `kind: external`, or with `outside_contract: true` those with a [managed resource outside contract](operational-graph-tallies.md#resources-through-offerings). `pacto_impact` projects a contract diff onto that system to report which consumers a change affects, or asks what happens if a service becomes unavailable, is removed or regresses. `pacto_fleet_get` returns each revision's bundle signature check and OCI referrers as `provenance`, and the service's `ownerProvenance`: where its owner comes from, `declared`, `declared-via-target`, `attested` or `inferred`, with `ownerSource`, the file, commit and CI signer an `attested` owner was read from. `pacto_fleet_revision_document` reads one document a revision's bundle carries, as the dashboard's revision page does. `pacto_fleet_map` answers the whole fleet as groups by `group_by` (`domain`, `team` or `environment`), with the declared ↔ observed `match` and contract completeness per group and for the fleet; `group` pages one group's services and `focus` lists one service's callers and callees, as `pacto fleet map` and the dashboard's [fleet map](fleet-map.md) do. `pacto_fleet_get` and `pacto_fleet_entity` carry a service's `contractCompleteness`, and `pacto_fleet_status` the fleet's ([contract completeness](operational-graph-tallies.md#contract-completeness)). `pacto_fleet_overview` answers "how healthy is the organization and how much do we know" in one call, as `pacto fleet overview` does: a target is failing when its own health check reports it is not healthy and unknown when Pacto cannot tell, and a failing check leaves compliance `Unknown`; see [Organizational health and knowledge](operational-graph.md#organizational-health-and-knowledge). The fleet tools mark target evidence older than 24 hours as stale unless `--freshness` says otherwise. `pacto_fleet_entities` takes `consumes` to list the services that use an [offering](platform-offerings.md#consumers), and with `phase` and `environment` only those whose provisioning status in that phase is in that environment. `pacto_fleet_entities` takes `consumable` to list the [offerings you may consume](platform-offerings.md#offerings-you-may-consume) with their parameters and a snippet. For a service, `pacto_fleet_entity` lists the [resources it consumes](provision-infrastructure.md#resources-a-service-consumes) with `providerOwner`, `providerAvailability`, `requested` (declared) and `consumption`, plus `hiddenProviders`, and its `changes` in version order; `reached: true` on a stdio server adds when each change reached a Stage, from delivery records, and any other server answers `times: not-read`; `pacto_fleet_attention` and `pacto_fleet_status` report `PROVISIONING_FAILED`, `PROVISIONING_STALE`, `PROVISIONING_NONCONFORMANT` (a signed report lists paths where the resource differs from the request) and `PROVISIONING_EXPIRING` (the provider says the resource expires within 14 days, or it expired) in the `provisioning` category. `pacto_fleet_status` also carries `providers`, the [providers Pacto detected](operational-graph-providers.md) with their evidence, what each is used for and their status, and `providersTruncated` when the list was cut. With `--detected`, `pacto mcp --fleet` adds the [rows the operator detected](operational-graph-providers.md#detected-rows), each `provenance: inferred` with its `asOf` and without its `hint`. Each [trace backend](operational-graph-providers.md#trace-backends) is its own row with its own status, and a source marked `cautionOnly`, such as the OTLP receiver, never corroborates a declared dependency. | Always read-only: they write nothing. They still make network calls, and the server that hosts them may also register write tools; see [Fleet query safety](#fleet-query-safety). Catalog mode is the only server with no write tool. |
| **Fleet query**: member clusters | `pacto_fleet_clusters` | Lists the member clusters that joined this hub through the registry: approved, pending with why and removed, and per approved member its `mappings`: the group mapping in force per issuer, with who approved it and when. Its `candidates` are the clusters the hub's Argo CD, Flux, Cluster API, OCM or Rancher know, each matched to a member only by a UID it states. See [Member clusters](member-clusters.md). | Always read-only; no tool approves or removes a member. It appears with `--fleet --k8s --detected k8s:<namespace>/<name>` when the operator advertises a registry, and on the dashboard's `/mcp` when the dashboard reads the hub's members; there a producer plan (`pacto_block_plan` with kind `producer`) resolves `install[].member` from the same list. A signed-in caller who may not approve `clusterjoins` sees the approved members only, the rest counted in `hidden` and the candidates in `hiddenCandidates`. Only a person writes a group mapping, with `pacto cluster map-groups`. Its old name `pacto_cluster_list` answers as a deprecated alias until the next minor release ([MCP tool review](maintainers/mcp-tool-review.md)). |
| **Fleet query**: installation export | `pacto_export` | With `format: helm`, renders what Pacto installed and governs on the hub and each member context as one umbrella Helm chart and returns its files, its version (the installation revision), `secretValues` (the Secret keys the installer supplies), `storePaths` (the Secrets read from a secret store), `missing`, `asOf`, `completeness` and the `actor` the hub names. A chart over 256 KiB answers with `fileList`, `truncated` and the `command` that writes the files. See [`pacto export helm`](cli-reference.md#pacto-export-helm). | Always read-only: it writes no file and pushes nothing, and Secret values are never in the answer. It appears over stdio with `--fleet`, read with the process's own kubeconfig, and reads the hub's approved members through the member list the server reads or, when it reads none, the operator detection the hub holds. Refuses `ArgumentInvalid` for a format other than `helm`, `ExportNeedsPerson` when those credentials may not list and get a kind Pacto writes in a namespace where its objects live (`pacto_namespace` names them) or may not list a cluster-scoped kind Pacto writes, and `ExportClusterUnreachable` for a cluster or approved member it cannot read; the cluster-scoped kinds and clusters are listed in `missing` instead with `allow_partial`. |
| **Fleet query**: statistics | `pacto_stats` | Totals the unsigned run records of a stats repository for a window; with `metric` (and `environment`) it lists the records behind one number, paged by `cursor` and `page_size`. See [the stats answer](run-record-reference.md#the-stats-answer). | Always read-only. Over HTTP it appears only when the server was started with `--stats-read-registry` and reads only that repository; a signed-in caller sees only records of services in their view. |

Outside these families: `pacto_capabilities` (what this server serves, see [Combine modes](#combine-modes)), `pacto_skill` (a bundle's skill files) and `pacto_catalog_revision` (one revision from the catalog, see [Catalog mode](#catalog-mode)). The publish and delivery tools, including the seven delivery read tools (`pacto_delivery_trust` among them: which publishers each service accepts), are listed in [MCP publish and delivery tools](mcp-delivery-tools.md).

These tasks are CLI-only: inspecting a registry contract, resolving a dependency
graph, diffing revisions, generating docs and the two non-query `pacto fleet`
operations, `reconcile` (declared dependencies against observed traffic) and
`snapshot` (the whole read model as one document). Only `pacto_publish` pushes,
and no tool deploys. In delivery mode an agent asks for a change; Pacto's
checks and people decide. [Server modes](cli-reference.md#server-modes) lists which tools each
invocation registers.

!!! warning "Annotations are hints"
    Every tool carries MCP
    [`annotations`](https://modelcontextprotocol.io/specification/2025-06-18/server/tools#tool-annotations).
    `pacto_check`, `pacto_schema`, `pacto_skill`, `pacto_fleet_*`, `pacto_impact`, `pacto_stats`, `pacto_fleet_clusters`, `pacto_export`,
    `pacto_catalog_revision`, `pacto_publish_plan` and the delivery reads set
    `readOnlyHint`. `pacto_edit` sets `destructiveHint`: it removes entries in
    place. A generated tool takes its hints from its
    HTTP method: `GET` and `HEAD` are read-only, `PUT` is idempotent and `DELETE` is
    destructive. Every other method leaves `destructiveHint` unset, which
    MCP clients read as destructive. Hints are advice to the client;
    `--allow-writes` and the stdio-only rules decide which write tools exist.
    A bundle cannot claim a `pacto_` name: Pacto skips every bundle operation
    whose name starts with `pacto_`.

### Fleet query safety

- **They are read-only.** They project the [Pacto Operational Graph](operational-graph.md) and write nothing. Every fleet tool, `pacto_impact` included, answers from one shared snapshot. Over stdio `pacto_impact` resolves both refs with your credentials; when no source holds the changed service, it rebuilds the snapshot with the new revision added, reaching every source (your cluster too if `--k8s` is on), and it reads the organization index, reported in `consumerIndex`; an HTTP server never reads it. An HTTP server, whether its callers sign in or not, reads no `traces` path and accepts only `oci://` refs that name a revision in the caller's view, by requested ref, resolved ref or digest; it then reads that revision's own digest-pinned ref. A revision read without a recorded digest has no pinned ref, so it is refused. It also reads no delivery evidence: a `regressed` event over HTTP carries `DELIVERY_EVIDENCE_UNAVAILABLE`. Run `pacto mcp --fleet` over stdio to read them with your own credentials. The fleet snapshot of an HTTP server holds local bundles only from the `--local` roots it was started with; over stdio `--local` defaults to the folder the server was started in.
- **Target snapshots are read over stdio only.** On a stdio server `pacto_impact` reads the change's signed [target snapshot](ci.md#where-consumers-come-from), as `pacto impact` does, unless the server names a target source of its own (`--k8s`, `--target-state`, `--evidence-url`, `--target-snapshot`) or was started with `--target-snapshot off`, and returns `registry` (the `pacto-targets` repositories it tried and the one it read) and `targetSnapshots` (each snapshot's pinned `ref`, `signer`, `cluster` and status). `pacto mcp --fleet --target-snapshot <oci://ref>` adds snapshots to every fleet tool. A server over HTTP refuses `--target-snapshot` at startup and its `pacto_impact` reads none, because restriction reviews a viewer in the local cluster only.
- **`running` needs the whole fleet.** `pacto_impact` with `running` and `new_ref` alone judges `new_ref` against the revisions of its service that run on known targets, as [`pacto impact --running`](impact.md#against-what-runs) does, and returns `running` naming each ref, the one judged and the unread ones. A server whose answers are restricted to your view refuses it, because a hidden target could hide a running revision. Over HTTP it takes only an `oci://` `new_ref` in your view.
- **They expose knowledge only.** They never grant, scope or revoke a permission.
- **A `nextAction` is a suggestion.** It is `{verb, tool, args, cli}`: the verb, such as `edit-contract`, `declare` or `provision`, the command a person runs in `cli`, always set, and the MCP tool in `tool`, named only when this server registers it, so an HTTP server never names `pacto_edit`; `args` holds the exact arguments when the call needs more than the item names, such as the Stage of a provision ([attention categories](operational-graph-tallies.md#attention-categories)); Pacto infers it from the item's code, and the edit itself decides.
- **`rangeReason: INFERRED_PROVIDER` is never a pass.** A `rangeStatus: unknown` with that reason means the provider is an [inferred contract](inferred-contracts.md); treat the range as unverified.
- **Partial or stale results are incomplete knowledge.** Every answer carries an `asOf` time, a `completeness` value and structured `limitations`. Branch on those before trusting an answer.
- **Each cluster has its own status.** When the snapshot knows a cluster, every fleet answer's meta lists `clusters`: each cluster's `id`, `name`, `status`, `access` (why a restricted view shows nothing of it), `targets` and, on a hub, `link`: a member's channel (`live` or `down`) and its identity model per token issuer (`shared-issuer`, `group-mapping` or `issuer-not-accepted`). `pacto_fleet_entities` takes `cluster`, a cluster id, to keep that cluster's targets and the services and revisions that run there. When `pacto_impact` reads more than one cluster, its answer carries `clusters` (each with `status` and `asOf`; `clustersTruncated` counts those past the list's bound), each consumer's `clusters` (ids into that list) and `unreadClusters`, how many clusters publish to this hub and are not members; the gate holds a `BREAKING` change with `CLUSTERS_UNREAD` while that count is not zero. See [Multi-cluster](multi-cluster.md).
- **Under partial coverage, a missing result means unknown.** If a source was unavailable, "not found" means "not known here".
- **The snapshot refreshes on demand.** A call 30 seconds or more after the last rebuild attempt rebuilds it first, reaching your sources again. Calls inside that interval share one `snapshotId`; a failed rebuild keeps the last good snapshot.
- **The server keeps no state.** Durable evidence lives in an [Evidence Server](evidence.md); the MCP server's state ends with its process.

`--fleet` names its sources the same way `pacto fleet` does; see the [`pacto mcp` reference](cli-reference.md#pacto-mcp):

```bash
pacto mcp --fleet --k8s --oci ghcr.io/acme/payments-api-pacto:2.1.0
```

- `--mira-source <url>` adds the calls [Mira](investigate-a-problem.md) saw.
- `--backstage-url <url>` adds what a
  [Backstage catalog](backstage-catalog.md) holds: `pacto_fleet_get` then
  carries `inferredOwner` and `inferredBusinessDomain`, each with its
  `source`, `where` and `asOf`. They never fill `owner` or `businessDomain`.

### Link answers to the dashboard

With `--dashboard-url <url>`, each entity in a `pacto_fleet_*` answer except
`pacto_fleet_get` and `pacto_fleet_explain` carries an `href` to its page on
that dashboard, as does each contracted `pacto_impact` consumer.

### Answer size and paging

- A fleet or delivery read answers within 8192 bytes of the encoded result
  (text plus structured content), or 65536 with `detail: full`.
- An answer over its cap says so in `capped`: `omitted` counts the items or
  keys of each part it left out and `rest` is the call that returns more, the
  next page by `cursor` or `detail: full`.
- `meta` keeps `asOf`, `completeness` and every limitation, and `pacto_impact`
  is never shortened.
- Every list takes `cursor` and `page_size` (50 by default, at most 500).

The committed budget per read, which `make test-fleet-budgets` checks:

<!-- budgets:start -->
| Surface | Read | Bytes | ms at 3000 | ms at 10000 | Note |
|---|---|---|---|---|---|
| mcp | `pacto_fleet_search` | 8192 | 100 | 100 |  |
| mcp | `pacto_fleet_get` | 8192 | 100 | 100 |  |
| mcp | `pacto_fleet_graph` | 8192 | 100 | 100 |  |
| mcp | `pacto_fleet_status` | 8192 | 150 | 250 |  |
| mcp | `pacto_fleet_facts` | 8192 | 150 | 250 |  |
| mcp | `pacto_fleet_explain` | 8192 | 200 | 450 |  |
| mcp | `pacto_fleet_entities` | 8192 | 200 | 500 |  |
| mcp | `pacto_fleet_entity` | 8192 | 200 | 450 |  |
| mcp | `pacto_fleet_attention` | 8192 | 100 | 150 |  |
| mcp | `pacto_fleet_neighborhood` | 8192 | 100 | 100 |  |
| mcp | `pacto_fleet_map` | 8192 | 150 | 350 |  |
| mcp | `pacto_fleet_cost` | 8192 | 100 | 100 | the generated fleet has no cost source: one page of spend rows |
| mcp | `pacto_fleet_status installation=<child>` | 8192 | 150 | 250 | 3 child installations of 3000 services each: the child list, then one page of one child's services by domain |
| mcp | `pacto_fleet_search installation=<child>` | 8192 | 150 | 250 | 3 child installations of 3000 services each: one page of one child's services whose name or domain holds the text |
| mcp | `pacto_fleet_get installation=<child>` | 8192 | 150 | 250 | 3 child installations of 3000 services each: one child service by name |
| mcp | `pacto_fleet_graph installation=<child>` | 8192 | 150 | 250 | 3 child installations of 3000 services each: one child service, partial: the child answers its own edges |
| mcp | `pacto_fleet_explain installation=<child>` | 8192 | 150 | 250 | 3 child installations of 3000 services each: one child service, partial: the child answers its own reasons |
| mcp | `pacto_fleet_versions` | 8192 | 100 | 100 | the generated fleet declares no offering: one offering's versions, bounded per provider |
| mcp | `pacto_fleet_affected` | 8192 | 300 | 1000 | summary first: a page of revisions, each with at most 10 targets and 10 consumers |
| mcp | `pacto_fleet_overview` | 8192 | 300 | 500 |  |
| mcp | `pacto_fleet_revision_document` | 8192 | 100 | 100 | the generated fleet publishes no document: one document a revision lists, as published |
| mcp | `pacto_block_list` | 8192 | 100 | 100 |  |
| mcp | `pacto_block_list touched` | 8192 | 100 | 100 | with touched: the first and the last page of an inventory of 2000 objects; the cluster read is bounded by the API server's own paging |
| mcp | `pacto_block_list source=catalogs` | 8192 | 100 | 100 | 16 catalogs of 64 entries each, whatever the fleet holds |
| mcp | `pacto_block_get` | 8192 | 100 | 100 |  |
| mcp | `pacto_block_get consumers` | 16384 | 100 | 100 | with detail consumers: the first page (50 consumers with long names) of a block used by every service of the fleet; the uses read is the kind's in-use rule, bounded by the fleet read |
| mcp | `pacto_block_get history` | 8192 | 100 | 100 | with detail history: one page of at most 20 versions; each version is one registry tag listing and one manifest read, bounded apart |
| mcp | `pacto_block_plan` | 8192 | 100 | 150 | measured for kind environment-offering: the planner reads every newest accepted revision's declarations |
| mcp | `pacto_block_drafts` | 16384 | 100 | 100 | the default page of 20 drafts, some 700 bytes each, at the bound of 500 pending ones; each draft is fetched once per server, whatever the fleet holds |
| mcp | `pacto_stats` | 8192 | 100 | 100 | with metric: one page of the records behind a number; the registry read is bounded apart |
| mcp | `pacto_export` | 262144 | 100 | 100 | the installation's chart, read from its clusters and not from the fleet: capped at 256 KiB, past it the file list and the command that writes the files |
| cli | `fleet search` | 53248 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet get` | 20480 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet graph` | 16384 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet status` | 69632 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet explain` | 24576 | 200 | 200 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet entities` | 204800 | 150 | 550 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet entity` | 376832 | 200 | 750 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet repositories` | 430080 | 150 | 550 | --output-format json prints the whole answer; --page-size pages a list; a repository row carries its CI facts and the count of its services you may not see (0 included), so a page of 500 prints about 405 KB |
| cli | `fleet attention` | 221184 | 100 | 150 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet neighborhood` | 28672 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet map` | 409600 | 100 | 600 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet overview` | 32768 | 200 | 600 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet offerings` | 4096 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet providers` | 4096 | 100 | 100 | --output-format json prints the whole answer; --page-size pages a list |
| cli | `fleet affected` | 69632 | 300 | 1000 | --output-format json prints one page of 50 revisions, each with its production flag and its vulnerability gate verdicts (R15-fields); --page-size pages it |
| http | `fleet-related` | 12288 | 100 | 100 | the dashboard reads the whole answer; detail full a page per list |
<!-- budgets:end -->

## Combine modes

A bundle reference, `--fleet` and `--delivery` combine in one server:

```bash
pacto mcp --fleet --k8s --delivery
```

`--root` and `--publish` each start a server of their own. Pacto registers
its own tools before a bundle's, so a bundle never replaces one, and the
instructions describe only the served modes.

`pacto_capabilities` reports `modes`, the contract tools in `authoring`,
`writes`, `transport`, `asOf` and the keys `fleet`, `impact`, `observed`,
`delivery` and `installation` of the dashboard's `GET /api/capabilities`.
`caller.callerSource` says how Pacto knows `caller.user`: `reviewed` by the
API server, a verified `token` (`user` is then `unknown`) or `local` (stdio or
the loopback launch bearer). With delivery, `caller.class` is the actor class as read at
`caller.classAsOf` (startup over stdio); `caller.policyError` marks policy
defaults.

| `installation` part | Provenance | Value |
|---|---|---|
| Every part | - | Carries `source`, `asOf`, `provenance` and `completeness` |
| `profile` | declared | The [chart's profile](integrations/kubernetes/profiles.md) names from the operator's detection; `null` with the reason in `source` without `--detected`, from an older operator, for a cluster your view hides or before a snapshot holds the cluster's Installation row |
| `registry` | declared | The operator's `registry` value, empty when set to nothing |
| `delivery` | observed | `enabled` says the cluster serves the delivery API, from this server's delivery probe (its `asOf` is when the probe last asked), `null` when it cannot tell; `partial` beside scope namespace, whose kept CRDs still serve it. `appliers` inferred from available Argo CD and Flux rows that count an Application, Kustomization or HelmRelease in the installation's cluster; `partial` when no snapshot or workload source read them |
| `provisioning` | inferred | `engine` stays `unknown` until a source detects one |
| `clusters` | observed | `joined` counts the clusters in your view of the snapshot; `pending` is `null` |
| `mcp` | host | `served` is `true` on the MCP server and `false` on the dashboard |

## Tool-call log

The server and the dashboard's `/mcp` write one `mcp tool call` audit line per
call to stderr: JSON with `"level":"AUDIT"`, at every log level. A call to a tool the server does not serve, or with
arguments its input schema refuses, runs nothing and logs no line. The line
holds:

- `tool`, `caller`, `callerSource`, `readOnly` and `durationMs`, with
  `snapshotId` for fleet answers;
- `session`: the MCP session id, empty over stdio and on the stateless protocol;
- `outcome`: `ok`, `error` or `failed`, and `code`, the refusal code, when the
  call refused; `failed` means `CallFailed`: whether the call wrote anything is
  unknown;
- `argsDigest`: an HMAC-SHA256 of the arguments under a per-process key, so the
  log holds no value an agent passed;
- `actorKind`: `agent` when the client named itself (`clientInfo`) or the HTTP
  request carries `User-Agent: agent-<tool>`; else, on a remote server with
  delivery, the class the apiserver review gave the caller, such as `agent`
  for a service account, since the stateless protocol keeps no session's
  `clientInfo`; else `unknown`;
- `actorClassifiedBy`: how `actorKind` was told: `client-info`, `user-agent`
  or the review's class source, such as `service-account`;
- `client` and `clientVersion`: the names the client sent, or the
  `User-Agent` when the review decided the kind, at most 64 bytes each with
  control characters removed.

A `pacto_feedback` report and a write from the dashboard (`declaration
written`, `acceptance written`) log an audit line the same way.

`actorKind`, `actorClassifiedBy`, `client` and `clientVersion` label the
line and grant or narrow nothing.

## Refusals

- A Pacto tool that refuses answers `isError: true` with a `refusal` object
  in its structured content. Its first text block reads the refusal as the
  CLI prints it, with its `Next:` line.
- Every Pacto tool's output schema lists the codes as an enum on
  `refusal.code`. The read-only resource `pacto://refusals` and the
  [refusal reference](refusal-reference.md) give each code's meaning, next
  step and MCP tool.
- `ArgumentInvalid`: an argument is missing or fails the tool's input schema,
  and `path` names it. Fix the argument and call again.
- `CallFailed`: Pacto could not finish the call, and whether it wrote
  anything is unknown. Read back before you retry: `mcp` names the read-back
  tool for the tool you called.
- Tools generated from a bundle's OpenAPI interfaces pass the live service's
  answer through unchanged and carry no `refusal`.

| Field | Holds |
|---|---|
| `code` | A code from the refusal reference |
| `subject` | What was refused, such as the service |
| `path` | The argument or input the refusal is about |
| `message` | What Pacto found |
| `closest` | The closest valid value, only when you may see it |
| `cli` | The command a person runs next |
| `mcp` | The tool to call next |

## Tool names, aliases and removed tools

Every name is `pacto_`, an area, then an optional object and verb; the
[MCP tool review](maintainers/mcp-tool-review.md) records each one.

| Old name | Now | Status |
|---|---|---|
| `pacto_cluster_list` | `pacto_fleet_clusters` | Deprecated alias until the next minor release; its description says so |
| `pacto_create` | `pacto_block_plan` with kind `service` and start `scratch` | Removed, no alias |
| `pacto_declare` | `pacto_block_plan` with start `workload`, `external` or `inferred`, then `pacto_block_publish` | Removed, no alias |
| `pacto_accept` | `pacto_block_plan` with `accept`, then `pacto_block_publish` | Removed, no alias |
| `pacto_create_service` | `pacto_block_plan` with kind `golden-path` and start `golden_path`, then `pacto_block_publish` | Removed, no alias |

- The `pacto_block_*` family writes every block; see
  [Plan and publish a block](#plan-and-publish-a-block).
- The dashboard serves the same reads and plans over `/api/block/*`.

## Explain an entity with what is related to it

`pacto_fleet_explain` takes:

| Input | Holds |
|---|---|
| `subject` | A service name, a target key or name or `external:<identity>`; with `kind`, the entity's key |
| `kind` | `service`, `target`, `owner`, `domain`, `offering` or `external`; absent resolves a service, then a target |
| `detail` | `summary` (the default) or `full` |
| `list` | One related list to page alone, with `cursor` and `page_size` |
| `cursor`, `page_size` | The page of `list` |

- `related` holds the entity, its owner and domain and one list per
  relation.
- Each list carries `items` with their `provenance`, `total`, `hidden`
  (counted, never named), `completeness` and `nextOffset` while it continues.
- Each attention item and pending change carries `drill.in` and `drill.out`;
  `drill.out` names the `pacto_impact` call where this server serves it.
- A summary carries 5 items per list, or 3 or 1 when 5 do not fit its cap.
- See [Ask for an entity and everything related to it](mcp-agent-flows.md#ask-for-an-entity-and-everything-related-to-it).

## Resources, prompts and change notices

| Resource | Holds | Served by |
|---|---|---|
| `pacto://agent-context` | The [agent context](glossary.md#agent-context) for this server's tools, the text of [llms.txt](llms.txt) and `pacto skills` | Every server |
| `pacto://refusals` | Every refusal code with its next step and MCP tool | Every server |
| `pacto://flows/attention` | The first page of `pacto_fleet_attention` | `--fleet` |
| `pacto://flows/offerings` | The first page of the offerings you may consume | `--fleet` |
| `pacto://flows/stages` | The first page of `pacto_delivery_environments` | `--delivery` |
| `pacto://changes/fleet`, `attention`, `delivery`, `clusters` | The changes of one topic you may read, subscribable | A server with a live source |
| `pacto://changes/{topic}{?since}` | The changes of one topic after `since`, an RFC 3339 time percent-encoded in the URI | A server with a live source |

- A flow resource answers `flow`, `limit` and `rest`, the call that pages
  the whole list.
- A topic read answers `since`, `complete` and `changes`; `complete: false`
  means the log no longer reaches `since`.
- A notification carries `_meta["pacto/changes"]` with `topic`, `count`,
  `asOf`, `snapshotId`, at most 20 `changes` within 2048 bytes and `more`
  when the resource holds the rest.
- A delivery change names the operation, its Stage, its outcome and the
  `correlationId` the agent proposed it with.

| Prompt | Arguments |
|---|---|
| `pacto_create_infrastructure` | `service` (required), `offering` |
| `pacto_promote` | `service`, `stage` (both required) |
| `pacto_investigate` | `service`, `attention_code` |

- Each prompt answers numbered steps over this server's tools; a step it
  cannot serve says where it runs.
- Its result carries `_meta["pacto/steps"]`: every call its steps make, in
  the order of the flow, as `{step, tool or resource, required, when,
  stopWhen}`. A call is `required: false` when the flow makes it only on a
  condition or this server does not serve it, and `when` says which.
  `stopWhen` names the plan result that ends the flow at that call. A
  harness scores an agent's calls against the required ones without reading
  the text, in order, with other calls allowed between them. A call one
  agent turn may not reach is conditional: in `pacto_create_infrastructure`
  the edit is skipped when the contract already uses the offering, and on a
  server that stores drafts the provision waits until a person publishes the
  draft.
- See [Get told when something changes](mcp-agent-flows.md#get-told-when-something-changes)
  and [Follow a flow](mcp-agent-flows.md#follow-a-flow).

## Report a tool that failed you

`pacto_feedback` takes `tool` and `outcome` (both required), `code`,
`message` and `correlation_id`.

- Each report lands in the server's audit log.
- With `--feedback-registry` it is published as an unsigned run record
  holding the message's length and a keyed digest; with `--feedback-file` it
  is written as one, and `--feedback-keep-message` keeps the message there
  with secrets redacted ([run record reference](run-record-reference.md)).
- Each caller sends at most 20 reports an hour, then gets
  `FeedbackRateLimited`.
- The dashboard's `/mcp` records reports in its audit log only.
- `CursorExpired`, `CursorInvalid`, `FeedbackRateLimited` and every other
  code are in the [refusal reference](refusal-reference.md).

## The authoring tools

Every mode except `--root` carries the contract-file tools below over stdio,
and the [building-block tools](#plan-and-publish-a-block) write every block.
Over HTTP only `pacto_schema` is served from the contract-file tools.

| Tool | Description |
|------|-------------|
| `pacto_edit` | Edit an existing contract, including its configuration references, environments and their values and the service lifecycle. Supports dry run. |
| `pacto_check` | Validate a contract and return errors, warnings and suggestions. A contract with an older `pactoVersion` gets the info warning `CONTRACT_BEHIND` and a suggestion that says whether raising it keeps the contract's meaning. Like `pacto validate`, it returns `contractCompleteness`: each of the eight [sections](operational-graph-tallies.md#contract-completeness) as declared, inferred, missing, unknown or not applicable, with `percentComplete`. |
| `pacto_schema` | Return the JSON Schema's parts, each with its path; `path`, a JSON pointer such as `/properties/service`, returns that part, capped like any read with `detail: full` as its rest. |

**Structured inputs are JSON-encoded strings.** Every input that carries structure has the MCP wire type `string`, and the value is JSON serialised into a string:

```json
{
  "name": "orders",
  "interfaces": "[{\"name\":\"api\",\"type\":\"openapi\"}]"
}
```

!!! warning
    Passing a real JSON array or object where the JSON-encoded string is expected is a **silent no-op**. The argument is discarded, the call still succeeds, `changes` comes back `null` and nothing is written. Check the result's `changes` and `summary`. `pacto_check`'s own "add an interface" suggestion carries `add_interfaces` as a real array, so an agent that forwards that tool call verbatim hits this case.

**`pacto_check` is `pacto validate`.** It runs the same validation, including `pacto.lock` verification and recursive `policies[].ref` resolution, so a contract it accepts passes CI. Its result carries the same `stages` and `next` as `pacto validate --output-format json`, and each error carries `line` and `column` when Pacto can locate it.

**`pacto_check` compares environments:**

- `environments` takes two or more distinct comma-separated names, such as `production,pr-482`, and the result also lists the configuration values those environments disagree on, as `pacto explain --environments` does.
- Left empty, it compares every declared environment when the contract declares two or more.
- `comparedEnvironments` names the environments compared. When it is present and `environmentDifferences` is absent, the environments agree.

**`add_config_properties` writes the schema.** `pacto_edit` merges the properties into the first configuration's local schema file (`configuration/schema.json` when it has to declare one). A property already in the schema is replaced and `required` names are unioned.

**`pacto_edit` edits configuration references, environments and the lifecycle:**

- `add_configuration_refs` adds references to published contracts whose configuration the service takes. Each entry's `configuration` picks one of the referenced contract's configurations and `values` holds the service's values for it. Either field raises `pactoVersion` to 2.4.
- `remove_configuration_refs` removes references by name or ref, and removes their values from every environment file.
- `add_environments` declares environments and creates each missing file holding `{}`. Each entry may set `lifetime` (`temporary` or `persistent`), `expires` (an RFC 3339 time, only with `temporary`) and `owner` (`{team, dri?, contacts?}`). It raises `pactoVersion` to 2.3, or to 2.4 when an entry sets `lifetime`, `expires` or `owner`; see [temporary environments](contract-reference/environments.md#temporary-environments).
- `remove_environments` removes environments by name, such as `["pr-482"]`, and deletes each file no remaining environment names. Nothing in a cluster changes.
- `set_environment_expires` moves the `expires` of declared temporary environments, such as `[{"name":"pr-482","expires":"2026-12-31T00:00:00Z"}]`. A later time renews one; the current time expires it, and the promoter retires it.
- `set_environment_values` merges values into environment files. Objects merge key by key and a `null` removes its key.
- `set_bindings` replaces `bindings.yaml`, which says where the service runs on Kubernetes: its Service, workload, interface ports and the ConfigMap or Secret behind each configuration. Each must be declared (`BINDINGS_INVALID` otherwise), and `{}` removes the file. For a service with no deploy artifact, the promoter writes each environment's Pacto resource from it.
- `set_publish` sets fields of the `publish` section, such as `{"artifacts": [{"name": "manifests", "type": "manifests", "ref": "oci://ghcr.io/acme/payments-manifests"}], "deploy": "manifests"}`, and a `null` field removes it. `deploy` names the artifact an applier deploys, which `pacto init --delivery` plans the cluster pieces from. It raises `pactoVersion` to 2.1, or to 2.5 when an artifact has no `build`.
- `lifecycle` sets `service.lifecycle` (`deprecated`, `sunset`, `successor`), and `{"clear": true}` removes it. Setting it raises `pactoVersion` to 2.4.
- `template` sets [`service.template`](contract-reference/sections.md#golden-path-template), which makes the contract a golden path: `{"plugins": [...]}` replaces it, an empty `plugins` list writes `template: {}` and `{"clear": true}` removes it. Either raises `pactoVersion` to 2.4. No input sets `service.origin`: only creation from a golden path writes it.
- A field that needs a newer `pactoVersion` raises it only when validation finds nothing new at that version, and `changes` reads `set pactoVersion to "2.4" (was "2.3")`. When the raise would add a finding, such as `ENVIRONMENT_VALUES_MISSING`, the edit fails with that finding and writes nothing. When the contract already fails validation, the edit fails naming its first error; run `pacto_check`.

**Value edits are checked first.** Adding configuration references or environments, or setting environment values, writes only after `pacto_check` passes.

### What an edit leads to

- `pacto_edit` returns `impact`, `chain` and `executor`, with `dry_run` or without. `impact` is who the edit affects, analysed like `pacto_impact` from the contract on disk (`oldVersion`) to the edited one (`newVersion`) for the service the fleet holds under that name: `classification`, `gate`, `gateReason`, `affected` (the consumer count), `hidden`, `owners`, `templates` (golden paths to review), `approvals`, `completeness`, `asOf`, `snapshotId` and `limitations`. `approvals` names the owners of the consumers the edit breaks and always ends with the promote's own plan deciding. A gate is never clear when the fleet holds no revision at `oldVersion` or no source holds the service. `impact` is present only on a server that also serves `pacto_impact` (`pacto mcp --fleet` over stdio); when the session has no snapshot, the snapshot holds no single service of that name or the analysis fails, it is absent and the first `chain` step says who the edit affects is not known.
- `chain`: the steps that carry the edit to running, in order: `pacto_impact` when impact is not known (after a dry run, run it once the edit is written), then `pacto_publish_plan`, `pacto_publish` and `pacto_delivery_operation_plan`. Each step has `command` (the CLI form), `why`, `tool` and, for the publish steps, `args` with the contract's `path`. A step whose tool this session does not register leaves `tool` empty and its `why` says so.
- `executor`: who acts on the published revision. For configuration references and environments it is the provider (an adapter or a GitOps tool); otherwise Flux or Argo applies the version a Stage points at.
- `pacto_edit` runs no step of the chain.

### Plan and publish a block

The building-block tools are the one way an agent writes a block: a new
contract, a declared workload, an accepted range, a service from a golden
path or any other kind the installation registers.

- `pacto_block_list`, `pacto_block_get`, `pacto_block_check` and
  `pacto_block_test` read, check and test published blocks.
  `pacto_block_list` defaults to the installation's registry. Over HTTP it
  lists the blocks of the services in your view and every offering, golden
  path, environment offering, interface and adapter of the registry, as
  `pacto_fleet_entities` does. `hidden` counts the rest; `hiddenReason` says why.
- `pacto_block_plan` plans one change and writes nothing. It returns the
  exact `declarations` it would publish, the `files` of a new draft, the codes
  that need a person and the `intentDigest`. `start` says where a new draft
  comes from: `scratch` (a new contract from `name` and `owner`, or with
  `dir` a service folder read as `pacto init` reads it), `workload` (a
  running workload, read with the caller's own cluster credentials),
  `external` (a claim of an external system), `inferred` (an inferred
  offering or golden path) or `golden_path` (a service created from a golden
  path, with its offering values under `values` and `environments`).
  `accept` takes the ranges a service accepts. With kind `service` and no
  start, `edit` changes a published service (see
  [Change a published service](#change-a-published-service)). An answer over its cap
  leaves the `files` out first and says so in `capped`: `omitted` counts
  them, and `rest` is the same tool with `intent_digest` and `detail: full`,
  which answers that plan again whole and plans nothing.
- `pacto_block_publish` writes the plan the agent reviewed, by its
  `intent_digest`. Every MCP caller is an agent, so it writes a write-once
  draft that names the person in `on_behalf_of` (asserted, never verified);
  that person signs it with `pacto block publish service --start workload:<workload> --from-draft` or `pacto block publish service/<ref>
  --from-draft`. A plan that holds codes that need a person writes nothing and
  answers the decision to prepare for them.
- `pacto_block_publish` with `intent_digests` publishes several plans one by
  one, in dependency order: ladder and placement, interface, adapter,
  offering, services in the order given, then policy and Stage. Every block
  goes through the same publish under one `change_set` id, which each audit
  record names (a fresh one when unset). The first failure stops the rest,
  and `steps` says what landed. A retry with `resume_from` at the failed step
  resumes there. `POST /api/block/publish/set` and repeated
  `pacto block publish --plan` do the same.
- `pacto_block_publish` with `preview` runs the plans `intent_digests` names,
  each an edit of a published service or a new service, in a temporary
  environment instead of publishing them: `{offering, compatibility, values, ttl_minutes}`, where
  `offering` is a name in your view (`vcluster` when unset) or an `oci://`
  reference with `compatibility`, and `ttl_minutes` is 15 to 4320 (240 when
  unset). Each change publishes as a draft prerelease
  `<version>-preview.<id>` with the environment added; the reviewed plans stay
  publishable unchanged. `discard_preview` takes the refs its steps answered
  and ends it; `extend_preview` takes them with `extend_minutes` and publishes
  each again with the later end as the preview's next revision. See [Preview a change](preview-a-change.md).
- Over stdio every start plans and `pacto_block_publish` writes. Over HTTP
  (the dashboard's `/mcp` and `pacto mcp --transport http`)
  `pacto_block_plan` plans every kind against what the registry publishes,
  read in the caller's view of the fleet, and reads a cluster only with the
  caller's own credential. Each answer is a draft: `draft` names the caller
  as its author (`actorClass: agent`), `waitsFor: person` and how a person
  accepts it, and `change` is what `pacto block publish --plan` reads from
  the saved answer. Nothing over HTTP publishes or approves it. A start that
  reads the server's folders (`scratch` with a `dir`) or another registry
  (`import`, `catalog`) answers `ExecuteNeedsStdio` and runs from `pacto mcp
  --transport stdio`. A block or a published subject outside the caller's
  view is `NotFound`.
- A server that stores drafts (the dashboard's `/mcp` with a push credential
  for its registry, `pacto mcp --registry <registry>` over stdio, or
  `pacto mcp --transport http --drafts-registry <registry>`) keeps each
  draft pending in `<registry>/pacto-drafts`:
  unsigned, with its author, `actorClass: agent`, its intent digest and the
  whole change, never applied. `draft.id` names it and `draft.expiresAt`
  says when it expires (7 days by default, at most 31, `--drafts-ttl` or the
  chart's `dashboard.declare.draftsTTL`). A repository keeps at most 50
  pending drafts per author and 500 in all; past either, `pacto_block_plan`
  answers `NotAllowed` with the next step. An expired, published or
  withdrawn draft stops counting at once, and the registry deletes its tags
  where it allows DELETE.
  `pacto_block_drafts` lists the pending drafts in the caller's view, 20 a
  page, and reads one whole by `id`; `pacto_block_withdraw` withdraws one
  the caller wrote. A person lists them with `pacto block drafts` or `GET
  /api/block/drafts`, publishes one of any kind with their own signature
  with `pacto block publish --pending <id>` or, on the dashboard, `POST
  /api/block/drafts/plan` then `POST /api/block/drafts/publish` (signed by
  their fresh login on a shared dashboard, where a service, offering or
  golden path draft is published from its subject with `serviceKey` and any
  other kind only by a person who may update pactos in the installation
  namespace), and withdraws any of them with
  `pacto block drafts --withdraw <id>` or `POST /api/block/drafts/withdraw`.
  A withdraw records the identity the apiserver or the sign-in names.
- On an installation with a private Sigstore, start the stdio server with
  `--trusted-root <trusted_root.json>`, as `pacto block plan --trusted-root`
  takes it: block imports and catalogs are verified with that root, so an
  agent and a person get the same digest for the same import.
- A new contract from scratch is a pending draft like any other: a person
  publishes it signed to `<registry>/<name>`.

Refusals of the plans behind these tools carry these codes, beside the
catalog's:

| Code | Meaning |
|---|---|
| `PlanStale` | The plan changed since the `intent_digest` was reviewed |
| `IntentRequired` | A write passed no `intent_digest` |
| `WorkloadNotFound` | No workload has that name, or `dir` holds no cluster draft |
| `WorkloadAmbiguous` | Several workloads have that name: pass `namespace/Kind/name` |
| `AlreadyDeclared` | A Pacto already describes the workload: change it with `pacto publish` |
| `RangeNotProposed` | An `accept` name has no proposed range |
| `NoRegistry` | No `registry`, or over HTTP one outside the installation's registries |
| `RegistryUnreadable` | Listing or reading the registry failed |
| `VersionConflict` | The version is taken, or no tag is signed by a publisher the installation trusts |
| `SignerNotAllowed` | The signer is outside the installation signer policy |
| `OfferingInvalid` | A claim's `offering` is not a lower-case slug of at most 63 characters, or differs from the offering its draft names |
| `SignerUnverified` | The pushed signature does not name the planned signer; nothing was tagged |
| `DraftNotFound` | The draft tag does not exist or holds no draft of the service |
| `ExecuteNeedsStdio` | Over HTTP, a start that reads the server's folders or another registry: run the `cli` command |
| `BaselineNeedsMigration` | The baseline is below `pactoVersion: "2.5"`: run `pacto migrate` |
| `BundleRepoMismatch` | The baseline publishes to another repository than `registry` |
| `RepositoryUnknown` | A pull request was asked for and no source names the service's repository |
| `RepositoryUnconfirmed` | A pull request was asked for and a person has to confirm the repository: an unsigned image label, or an agent's repository no signed provenance or GitOps source names |
| `GitHostUnknown` | Pacto cannot tell which Git host serves the repository: the `cli` command adds `--git-host` |
| `GitTokenMissing` | No Git token for that host in its environment variables or a git credential helper |
| `PullRequestFailed` | The Git host refused the pull request, the repository is public and needs a person's `--repository`, or the URL is plain HTTP or redirects; what was published stays |
| `PullRequestNeedsLocalToken` | Over HTTP: a pull request runs only where your Git token is, so run the `cli` command |
| `NotAllowed` | Over HTTP: the caller may not update the workload, names someone else in `on_behalf_of`, or the repository belongs to another workload |
| `ReviewFailed` | Over HTTP: the review of the caller failed or could not be evaluated |
| `VersionRequired` | An offering acceptance passed no `version` |
| `OfferingSchemaOpen` | The offering's parameter schema is open; the message names each open path |
| `OfferingSourceInvalid` | `from` is no inferred offering contribution |
| `OfferingSourceUnverified` | No key of the producer verified `from` |
| `OfferingMismatch` | `from` or the repository offers another name than the subject |
| `TemplateNotFound` | The catalog, read whole, holds no template with that name |
| `TemplateCatalogUnset` | A `template:` subject with no Backstage URL to read it from |
| `TemplateCatalogUnavailable` | The catalog could not be read whole, so a missing template is unknown |
| `NameInvalid` | The subject is no `template:<namespace>/<name>`, or the name is no name a contract can carry |
| `NameTaken` | A golden path or service already holds the name, or `<registry>/<name>` already holds a version |
| `TemplateSourceUnverified` | The template comes from a detected catalog: set `dashboard.backstage.url` to accept it |
| `OWNER_SIGNER_NOT_PERSON` | Only a person sets `service.owner`: an agent, CI or workload signer never does, whoever it acts for |
| `OWNER_SIGNER_NOT_ALLOWED` | The person is no member of the current owner and no default approver |
| `OWNER_POLICY_UNVERIFIED` | No verified owner policy was read, so who may set `service.owner` is unknown |
| `OWNER_SIGNER_UNVERIFIED` | No signature of the owner-setting version verified |

| Code | Meaning |
|---|---|
| `AcceptNothingProposed` | The newest published version proposes nothing to accept |
| `FieldNotAcceptable` | The field is no proposed dependency `ref` or `compatibility`: declare it with `pacto block publish service --start workload:<name>` |
| `BreakNotAnnounced` | The provider version announces no break for this service, published or in `from` |
| `NotPublished` | The service has no published version to attach the acceptance to |
| `PersonSigningUnavailable` | Accepting a draft needs a person's interactive Sigstore login |

## Bundle capabilities

Pass a bundle reference and Pacto turns that bundle's OpenAPI operations into executable agent tools:

```bash
pacto mcp ./my-service --base-url https://api.example.com
```

Each operation becomes a tool named by its `operationId` (or `<method>_<path>`).

**The `pacto_` names are reserved.** A contract declaring `operationId: pacto_check` would take over the authoring tool. Pacto skips such operations.

**Read-only by default.** Only `GET`/`HEAD` operations are exposed unless you pass `--allow-writes`. The live host comes from `--base-url`, falling back to the spec's `servers[0]` URL. When you supply credentials, `--base-url` is required.

**Service authentication (`--auth`).** Credentials are supplied per OpenAPI security scheme with `--auth name=value`:

| Scheme type | How the credential is applied |
|-------------|-------------------------------|
| `apiKey` | Sent as the declared header or query parameter |
| `http` `bearer` (and `oauth2` / `openIdConnect`) | `Authorization: Bearer <value>` |
| `http` `basic` | `Authorization: Basic <value>` (supply pre-encoded `user:pass`) |

**`pacto_skill`** lists a bundle's `skills/*.md` files and returns their content.

**What a session freezes.** Bundle mode and `--root` resolve their inputs once at startup; restart to pick up changes. Two exceptions: `pacto_skill` reads from disk on every call, and the authoring tools act on whatever is on disk.

## Catalog mode

`pacto mcp --root <ref>` starts a read-only contract catalog: the roots you name, plus their dependency closure, resolved once at startup and then frozen for the life of the process.

```bash
# One published platform, one contract you are still working on
pacto mcp \
  --root oci://ghcr.io/acme/platform:1.4.0 \
  --root ./experimental-platform
```

`--root` is repeatable and takes a local bundle directory or an `oci://` reference. It never crawls a registry, guesses repository names or reads a catalog file.

The surface is two MCP *resources* (`pacto://catalog` and `pacto://catalog/closure`) plus one tool (`pacto_catalog_revision`). The catalog resource carries the schema version (`pacto.dev/catalog/v1`), catalog id, generation time, bounds, completeness and every requested root, resolved or not and why. The closure resource carries every deduplicated revision (content identity, rank and retained paths), every dependency edge and every conflict and cycle.

Catalog mode registers nothing else, so it cannot modify a contract. A root or a dependency that could not be resolved stays visible with a category such as `NOT_FOUND`, `AUTH_FAILED` or `UNAVAILABLE` in place of the raw registry error, and the whole answer is marked `partial`. Under `partial`, a revision missing from the answer is *unknown*.

## Draft a new contract

`pacto_block_plan` with kind `service` and start `scratch` drafts a new
contract and writes nothing.

- With only `name` and `owner` it drafts the blank contract `pacto init`
  writes, reading no folder.
- With `interfaces` and no `dir` (each `{name, port, protocol}`, protocol
  `http` or `grpc`) the blank contract declares each interface on its port,
  with a blank spec. The `external` start takes `interfaces` the same way for
  an external system. The CLI spells them `--interface api:8080/http`.
- With `dir` it reads that service folder as `pacto init` does (the
  Dockerfile, Kubernetes files, interface specs and the rest; see
  [Pactify a service](pactify.md)) and returns the files it would add.
  External dependencies are classified with the catalog the server was
  started with (`--external-catalog`). Over HTTP `dir` is refused.
- The draft pins `service.version` 1.0.0 when the contract names none.
  `pacto_block_publish`, `pacto block publish` or, for a pending draft, a
  person's `pacto block publish --pending <id>` signs it and pushes it to
  `<registry>/<name>`. `pacto ci --publish` on the folder stays an
  alternative.

## Change a published service

`pacto_block_plan` with kind `service`, the service's `name` and `edit`
plans a new revision of a published service and writes nothing. Over HTTP,
where `pacto_edit` is not served, it is how an agent changes a service.

- `edit` takes `pacto_edit`'s fields as typed JSON: `add_configuration_refs`,
  `add_environments` (with `lifetime`, `expires` and `owner`),
  `set_environment_values`, `remove_environments`, `version`, `owner` and the
  rest the tool lists. A published service has no `path`, `dry_run` or
  `name` to set.
- The plan edits the newest published version that is no pre-release, or the
  version `start: {revision: {digest}}` pins, with `pacto_edit`'s engine and
  checks. `detail` holds the edit's changes, warnings and impact, and
  `impactUnknown` says why who it affects is unknown.
- An edit that deletes, replaces or shrinks a stateful offering's resource
  needs a person: the plan lists `DestructiveNeedsPerson`, with a note per
  change, by the provision gate's rule. A value set below the offering's
  default shrinks too.
- `version` defaults to the smallest version the change's grade needs above
  the newest. A version below it is `VersionBumpRequired`.
- A contract the edit references is `oci://`. A local reference is
  `ExecuteNeedsStdio`: a published revision has no folder beside it.
- Over HTTP the plan is a pending draft. A person publishes it with
  `pacto block publish --pending <id>`, which plans it again, signs the new
  bundle as them and refuses a plan that moved (`PlanStale`).

## Create a service from a golden path

- `pacto_block_plan` with kind `golden-path` and start `golden_path` (the
  path's pinned `oci://` reference) plans a service created from a
  [golden path](golden-paths.md), like `pacto init --from`. `name` and
  `owner` are required; `values` sets each offering's values once
  (`{<offering>: {<key>: <value>}}`) and `environments` per environment.
  Every value is checked against the offering's closed parameter space
  before anything is written.
- `pacto_edit` and `pacto_check` serve stdio only. Over HTTP every caller
  would read the server's directories and write to its paths, so an HTTP
  server offers only `pacto_schema` from the contract-file tools.
- `pacto_fleet_entities` with `template: only` lists golden paths.
- `text` on `pacto_fleet_search` also matches the pre-release part of a
  contract version, ignoring case and the separators `.`, `-` and `_`:
  `pr-482` finds `0.3.1-pr.482`, and the hit names it in `preReleases`. No
  Stage offers a pre-release, so `pacto_delivery_published` lists a
  service's pre-release revisions apart, in `preReleases`, each with its tag.
- Two Flux or Argo CD data sources that claim one namespace are one
  attention item, code `ApplierOverlap` in category `adoption`. On the
  dashboard's `/mcp`, each `pacto_delivery_status` row in that namespace
  lists the pair in `applierOverlap`.
- `declaration` on `pacto_fleet_entities` and `pacto_fleet_search` takes
  `inferred`, which keeps only the services Pacto infers from Kubernetes
  workloads no contract describes, or `declared`, which leaves them out. Empty
  lists every service and marks the inferred ones `declaration: inferred`.
  With `kind: offering` on `pacto_fleet_entities`, `inferred` lists the
  [inferred offerings](inferred-offerings.md#list-inferred-offerings)
  producers contributed instead of the declared ones.
- `group` on `pacto_fleet_entities` takes a group key, `workload.group.key`,
  and keeps the inferred services the cluster groups under it. An inferred
  service's `workload.group` says how the cluster groups it and where Pacto
  read that, `workload.repositories` lists the source repositories its Argo CD
  Application or Flux GitRepository names, and `workload.repositoryUnknown`
  says why none shows; see
  [Groups and repositories](operational-graph-inferred.md#groups-and-repositories).
  List rows carry `group` and `repository`.
- `pacto_fleet_graph` lists runtime calls with an inferred service on one end
  in `edges` as `inferred`, and `pacto_fleet_get` and `pacto_fleet_graph`
  answer the key of a
  [replaced inferred service](operational-graph-inferred.md#when-a-contract-takes-over)
  with the service that replaced it and `replacedFrom`.
- `pacto_fleet_get`, `pacto_fleet_explain` and `pacto_fleet_entity` carry,
  for a service whose current revision carries a declaration or that replaced
  an inferred service through one, `fields`: each field of its current revision as `declared`,
  `accepted` (with `by`), `attested` or `inferred`, with `source`, `asOf`,
  `completeness` and, for a range left `unknown`, `proposed`, and
  `replacesHidden`, the replacements whose workload the caller may not see.
  `replaces` on `pacto_fleet_get` and `pacto_fleet_entity` lists the inferred
  services the service replaced, with `link: inferred-from`, `revision`, `by`
  and `workload` when a person's declaration names one, or `link: observed`
  with `signal` and `value` when the operator
  [linked the running workload](integrations/kubernetes/linked-workloads.md).
  A linked target carries `link`: `signal` (`image-digest` or `annotation`),
  `value`, `since` and `otherVersions`.
  `pacto_fleet_explain` adds one `REPLACES_INFERRED` reason per replacement;
  see
  [When a declaration replaces an inferred service](operational-graph-inferred.md#when-a-declaration-replaces-an-inferred-service).

`pacto_edit` returns `warnings` for a value that validates
but is likely wrong, such as an owner written as `team/billing`.
`pacto_schema` returns the JSON Schema and, under `agents`, how to describe an
AI agent as a service.
