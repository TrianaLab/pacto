---
# Contributor-internal: the record behind the MCP tool names.
search:
  boost: 0.5
---

# MCP tool review

This page records the decision on every tool a Pacto MCP server registers:
keep, merge or rename, with the reason. The tests in
`internal/mcp/review_test.go` read it. A tool or alias that a server
registers and this page does not list fails `TestToolReviewListsEveryTool`.

The count comes from `tools/list` over the widest composition: a stdio
server with the fleet, delivery, building-block, stats and cluster modes, a
server over HTTP, the publish server and the catalog server. Tools a bundle's interfaces generate are the service's own and are
not counted.

| Count | Tools | Aliases |
|---|---|---|
| Before the review | 49 | 0 |
| After the review | 52 | 1 |

## Naming pattern

Every tool name matches
`^pacto_(fleet|delivery|catalog|cluster|publish|stats|feedback|ci)(_[a-z]+)*$`
(an area, then an optional object and verb), is a contract-file verb
(`pacto_edit`, `pacto_check`, `pacto_schema`), is one of the building-block
tools (`pacto_block_list`, `pacto_block_get`, `pacto_block_check`,
`pacto_block_plan`, `pacto_block_publish`, `pacto_block_test`,
`pacto_block_drafts`, `pacto_block_withdraw`) or is listed
under naming exceptions. `TestToolNamesFollowPattern` checks it.

## Naming exceptions

- `pacto_impact`: the drill out of every problem names it as the one impact
  authority, and agents already call it by this name.
- `pacto_capabilities`: it spans every area; it says what this server serves.
- `pacto_export`: it renders the whole installation, hub and members, which
  no single area holds.
- `pacto_bundle_notes`: bundle servers only; it serves one bundle's domain skills.
  Pacto's own agent context is a separate resource.

## Descriptions

Every description ends with when to use the tool and which tool to use
instead: "Use it when ... Use `pacto_<other>` instead when ...". The text
lives in `internal/mcp/tooluse.go`, and
`TestToolDescriptionsSayWhenAndInstead` checks that the other tool is
registered. A deprecated alias says only which tool it aliases.

## Paging exemptions

- `pacto_delivery_inbox`: sectioned paging, one offset per section (held,
  frozen and errored), which one cursor cannot carry.
- `pacto_fleet_versions`: one offering's versions, bounded per provider and
  narrowed with `provider` and `range`.

## Aliases

A renamed tool keeps its old name for one minor release. The alias answers
with the same handler and annotations, and its description reads
"Deprecated alias of `<new name>`; removed in the next minor release."

| Alias | Tool | Removed in |
|---|---|---|
| `pacto_cluster_list` | `pacto_fleet_clusters` | 5.1.0 |

## Decisions

| Tool | Decision | Reason |
|---|---|---|
| `pacto_block_drafts` | keep | Added after the review: lists the pending agent drafts an HTTP server stored, in the caller's view, one cursor page at a time. |
| `pacto_block_check` | keep | Checks a consumer's values against a block's closed parameters, one code per mistake. |
| `pacto_block_get` | keep | Reads one pinned block: its parameters, input schema, setup steps, declarations, graph or suite. |
| `pacto_block_list` | keep | Lists the blocks a registry's organization index holds, one cursor page at a time. |
| `pacto_block_plan` | keep | Plans any block change through the kernel and writes nothing. |
| `pacto_block_publish` | keep | Writes the draft of the plan a person reviewed, by its intent digest. |
| `pacto_block_test` | keep | Runs a block's conformance suite. |
| `pacto_block_withdraw` | keep | Added after the review: the author withdraws a pending draft of theirs, so no person publishes it. |
| `pacto_capabilities` | keep | Says what this server serves; an agent reads it before it plans. |
| `pacto_catalog_revision` | keep | Reads one revision by its full identity on the catalog server. |
| `pacto_check` | keep | Validates a contract file as CI does. |
| `pacto_ci_init` | keep | Added in release C: writes the CI caller pacto ci init writes, only when the file changes. |
| `pacto_cluster_list` | rename to `pacto_fleet_clusters` | It lists fleet clusters: the fleet area plus a plural object, as `pacto_fleet_entities` reads. |
| `pacto_fleet_clusters` | keep | The new name of `pacto_cluster_list`. |
| `pacto_fleet_audit` | keep | Reads the Audit log across the connected registries, one cursor page at a time. |
| `pacto_delivery_autonomy` | keep | Reports how much delivery runs without a person. |
| `pacto_delivery_caller` | keep | Says who the API server says the caller is. |
| `pacto_delivery_cancel` | keep | Stops an operation that has not moved the pointer. |
| `pacto_delivery_explain` | keep | Explains an operation gate by gate. |
| `pacto_delivery_get` | keep | Reads back an operation; the read-back of every delivery write. |
| `pacto_delivery_history` | keep | Lists what happened on one Stage. |
| `pacto_delivery_logs` | keep | Reads the newest lines each pod of a service writes, as the caller. |
| `pacto_delivery_inbox` | keep | Lists the held operations a person may decide. |
| `pacto_delivery_operation_plan` | keep | Plans an operation; the first step of every delivery write. |
| `pacto_delivery_operation_propose` | keep | Proposes a reviewed plan. |
| `pacto_delivery_operation_types` | keep | Lists the operation types and what each checks. |
| `pacto_delivery_published` | keep | Lists published versions across services. |
| `pacto_delivery_record_get` | keep | Reads one signed record. |
| `pacto_delivery_record_verify` | keep | Verifies a whole record stream. |
| `pacto_delivery_refusals` | keep | Lists recent refusals. |
| `pacto_delivery_status` | keep | Says why each Stage of one service stands where it does. |
| `pacto_delivery_trust` | keep | Says who may publish a service. |
| `pacto_delivery_undo_plan` | keep | Plans undoing an operation. |
| `pacto_edit` | keep | Changes a contract file. |
| `pacto_feedback` | keep | Added after the review: an agent reports a tool or prompt that failed or confused it; optional, rate limited and size bounded. |
| `pacto_fleet_affected` | keep | The revisions a vulnerability or a package range affects, with where each runs, its owner and its consumers. |
| `pacto_fleet_attention` | keep | Triage across the fleet, most severe first. |
| `pacto_fleet_cost` | keep | Actual spend by service, owner, offering or environment, each currency apart. |
| `pacto_fleet_entities` | keep | Lists entities of every kind with filters and totals. |
| `pacto_fleet_explain` | keep | Why an entity is in its state, with everything related to it. |
| `pacto_fleet_get` | keep | Inspects one thing: a service view or a target by default, one entity's full detail with `entity`, the services around a service with `depth`. |
| `pacto_fleet_map` | keep | The fleet grouped by domain, owner or environment. |
| `pacto_fleet_revision_document` | keep | Reads a document a revision publishes. |
| `pacto_fleet_search` | keep | Looks services up by text. |
| `pacto_fleet_facts` | keep | The figures the dashboard shows, by key and scope, with the rows each counts: one function per key that the dashboard and `pacto fleet facts` read too. |
| `pacto_fleet_versions` | keep | The provider versions of an offering against a range. |
| `pacto_impact` | keep | The one impact authority. |
| `pacto_publish` | keep | Publishes the contract's version. |
| `pacto_publish_plan` | keep | Plans the publish. |
| `pacto_schema` | keep | Serves the contract format. |
| `pacto_bundle_notes` | keep | One bundle's domain skills. |
| `pacto_export` | keep | The installation as a chart a person reviews, pushes and reinstalls; read-only, no file written. |
| `pacto_stats` | keep | Totals over run records; with `metric`, the records behind one number. |

## Merged in release C

One tool answers each question (product review #706, decision D10). The
old name answers the refusal `ToolMerged` with the new call for one
release, and no server lists it.

| Tool | Decision | Replaced by |
|---|---|---|
| `pacto_fleet_entity` | merged | `pacto_fleet_get {entity: true}` |
| `pacto_fleet_neighborhood` | merged | `pacto_fleet_get {depth}` |
| `pacto_fleet_graph` | merged | `pacto_fleet_map {traverse: true}` |
| `pacto_fleet_status` | merged | `pacto_fleet_attention {by_category: true}` |
| `pacto_fleet_overview` | merged | `pacto_fleet_attention {summary: true}` |
| `pacto_delivery_environments` | merged | `pacto_delivery_status {view: environments}` |
| `pacto_delivery_steps` | merged | `pacto_delivery_status {view: steps}` |
| `pacto_delivery_candidates` | merged | `pacto_delivery_status {view: candidates}` |
| `pacto_delivery_lifecycle` | merged | `pacto_delivery_history {view: lifecycle}` |
| `pacto_delivery_blame` | merged | `pacto_delivery_history {view: blame}` |

## Removed in 5.0.0

The building-block tools replaced every per-kind write tool in the core
major. None keeps an alias.

| Tool | Decision | Replaced by |
|---|---|---|
| `pacto_create` | removed | `pacto_block_plan` with kind `service` and start `scratch` (with `dir`, a folder read as `pacto init` reads it) |
| `pacto_declare` | removed | `pacto_block_plan` with start `workload`, `external` or `inferred`, then `pacto_block_publish` |
| `pacto_accept` | removed | `pacto_block_plan` with `accept`, then `pacto_block_publish` |
| `pacto_create_service` | removed | `pacto_block_plan` with kind `golden-path` and start `golden_path`, then `pacto_block_publish` |

The platform-block, settings and adoption tools drafted before the release
were folded into the building-block tools and never shipped.

| Count | Tools |
|---|---|
| Before the removal | 56 |
| After the removal | 52 |
