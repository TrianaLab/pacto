# Fleet views

See all your services at once with the dashboard in a browser or
`pacto fleet` in a terminal or CI job. Both read the [operational graph](operational-graph.md),
the joined view of your contracts, their versions and where they run. An AI
agent asks the same questions through the `pacto_fleet_*` tools of
[`pacto mcp --fleet`](mcp-integration.md).
The contract-to-infrastructure side is in [For platform
engineers](platform-engineers.md).

## Dashboard

`pacto dashboard` opens a web dashboard over the contracts the CLI manages
and the operator checks. Its four views are the Overview, led by the
[fleet map](fleet-map.md) and what needs attention, the service list, the
Operational graph and change analysis. Beside the Kubernetes operator it needs
no OCI arguments: it reads registry addresses from each Pacto resource's
`resolvedRef` status field and shows version history, interfaces,
configuration schemas and diffs. The [`pacto dashboard`
reference](cli-reference.md#pacto-dashboard) lists its flags and environment
variables; [the service page](dashboard-service-page.md) describes a service's
page and how it marks what Pacto does not know.
The Overview counts inferred services apart and the Services list filters them.

![The payments-service page: owner, domain, claim, four checks and what needs attention](assets/screenshots/dashboard-service-light.png#only-light)
![The payments-service page: owner, domain, claim, four checks and what needs attention](assets/screenshots/dashboard-service-dark.png#only-dark)

Its HTTP API is described at `/openapi.json`; see [Dashboard container](dashboard-docker.md#operational-endpoints).

## Fleet queries without a browser

`pacto fleet` answers the same questions from a terminal or CI: it builds
one snapshot from your sources and queries it with `search`, `get`,
`graph`, `status` and `explain`. [Ask questions about your
organization](ask-your-organization.md) maps common questions to these
commands. Other subcommands and flags:

- `entities`, `entity` and `attention` list owners, business domains and
  offerings, inspect one and list what needs attention, most severe first;
- `pacto fleet neighborhood <service>` lists who a service depends on
  and who depends on it, with their owners;
- `pacto fleet versions <offering>` lists each provider's versions of a
  platform offering and, with `--range`, which satisfy it;
  `pacto fleet entities --consumes <offering>` lists its consumers;
- `pacto fleet entity offering <slug>` shows each
  consumer's [provisioning status](platform-offerings.md#provisioning-status);
- `pacto fleet entities --kind external` lists the
  [external systems](external-catalog-reference.md) contracts name, and `get`,
  `graph` and `explain` take `external:<identity>`, such as `external:stripe`;
- `--index` also reads every service
  [the organization index](backstage-registry.md) lists.

Two source flags add what other tools know:

- `--mira-source <url>` adds the calls a Mira node saw as observed edges;
- `--backstage-url <url>` adds the owner, system and dependencies a Backstage
  catalog holds as inferred values; see
  [Read owners from your Backstage catalog](backstage-catalog.md).

For [inferred services](operational-graph-inferred.md):

- `pacto fleet entities --declaration inferred --k8s` lists them, as below,
  each with its cluster group, and `--group` takes a group key
  (`workload.group.key`) to list one group;
- `pacto fleet graph` lists the calls with no contract on one end as
  `inferred` edges, with the sources that saw them;
- `get` or `graph` on the key of an inferred service a contract
  [took over](operational-graph-inferred.md#when-a-contract-takes-over)
  first says which service replaced it.

```text
2 of 2 entit(ies):
  inferred    k8s:shop/Deployment/billing  k8s:shop%2FDeployment%2Fbilling  -
              namespace shop  kind Deployment  image registry.example/billing:1.4.2  group Argo CD Application shop
  inferred    k8s:shop/Deployment/cart     k8s:shop%2FDeployment%2Fcart     -
              namespace shop  kind Deployment  image registry.example/cart:2.0.1  group Helm release shop/cart
```

[Golden paths](golden-paths.md) have their own filters:

- `pacto fleet entities --template` lists golden paths, and
  `--template=exclude` leaves them out;
- `pacto fleet entities --created-from <key>` lists the services created from
  one golden path, `(none)` those that declare no origin and `(unresolved)`
  those whose origin resolves to no golden path; `--sort created` ranks golden
  paths by the services created from them;
- `pacto fleet search --template` filters a search the same way;
- the MCP tools take `template` and `created_from`, and the dashboard lists
  golden paths on its Golden paths page.

[Platform offerings](platform-offerings.md) answer the same questions on
every surface:

- `pacto fleet entities --kind offering --lifecycle deprecated` (or `sunset`)
  lists offerings by the worst provider version in use, so the demo lists
  postgresql, and services by their newest revision; `--failed` keeps
  offerings with a failed provisioning request. The
  `pacto_fleet_entities` tool takes `lifecycle` and `failed`, and the
  dashboard API takes the same query parameters;
- `pacto fleet entity offering <slug>` and `pacto_fleet_entity` add each
  provider's [availability](offering-availability.md#is-an-offering-available),
  `successor` and `latestSupported`, the offering's availability roll-up and
  its `observedConsumers`;
- `pacto fleet versions <offering>` and `pacto_fleet_versions` add each
  provider's `successor` and, with a range, whether the range accepts it in
  `successorRange`;
- `pacto fleet status --lifecycle` and the `lifecycle` argument of
  `pacto_fleet_status` report services that use a deprecated or past-sunset
  provider.

```bash
$ pacto fleet search --local ./contracts --oci ghcr.io/acme/unreachable-pacto:1.0.0
1 of 1 service(s):
  payments-api                 NotEvaluated owner=acme/payments  domain=-            offering=-            revs=1 targets=0
warning: answer is partial (as of 2026-08-23T01:30:40+02:00)
  - [SOURCE_PARTIAL] source oci returned a partial result
  - [SOURCE_RECORD_INVALID] ref ghcr.io/acme/unreachable-pacto:1.0.0 could not be resolved: artifact not found: ghcr.io/acme/unreachable-pacto:1.0.0
```

**Read the completeness before you read the rows.** A service missing from a
`partial` answer may be one the unreachable source knew about, and `1 of 1` is
*this page* of `total` matches. `--output-format json` carries the
same facts in a `meta` envelope for a CI job to branch on, and
[query semantics](operational-graph-reference.md#query-semantics) has the five operations
and the [knowledge vocabulary](operational-graph.md#knowledge) behind
`completeness`.

### Detected providers

`pacto fleet providers --k8s` lists the
[providers Pacto detected](operational-graph-providers.md) in each cluster.
`--detected k8s:<namespace>/<release>-detected` adds the
[rows the operator detected](operational-graph-providers.md#detected-rows),
marked `(inferred)`, here and in `pacto fleet status`.

- Each [trace backend](operational-graph-providers.md#trace-backends) is its
  own row with its own status.
- A source marked `cautionOnly`, such as the OTLP receiver, never corroborates
  a declared dependency.
- The same flag adds the
  [workloads the operator linked](integrations/kubernetes/linked-workloads.md)
  to a published contract with no Pacto. `pacto fleet get` prints
  each one's link, such as
  `observed: image digest sha256:ab12… since 3m ago; no Pacto`; JSON carries
  it as `link` on the target and as `signal` and `value` on the replacement.

### Namespace scope

A Kubernetes source that reads a list of namespaces (`--namespace
payments,ledger`, or an operator with `controller.watchNamespaces`) is always
`partial`. It names its scope in a `K8S_NAMESPACE_SCOPED` limitation, such as
`source kind-demo watches 2 namespaces (ledger and payments); services in any other
namespace are unknown`, and in its `namespaces` list. An unreadable listed
namespace is left out of `namespaces` and named in a
`K8S_NAMESPACE_UNREADABLE` limitation.

### A service's changes

A service's detail carries its `changes`: each declared change between the
revisions Pacto holds, in version order, with `provenance` and `source`.
`pacto fleet entity service <key> --reached` and `reached` on a stdio
`pacto_fleet_entity` add when each change's revision reached a Stage, from
delivery records read with your credentials; see
[a service's changes](service-changes.md).

## The organization in one answer

`pacto fleet overview` prints the answer the dashboard overview draws: the
first risks (undeclared calls, dependencies outside their range and services
with no owner, each a count with up to three items or `unknown` with the
reason; each item names its `kind`, `key` and attention `code`), target compliance with its stale Compliant subset, operational
health, knowledge gaps, ownership, evaluation coverage, the business domains
and where to look next. The MCP tool `pacto_fleet_overview` returns the same.
With no contract written the workloads are the fleet: an inferred service with
no `team` label or catalog owner counts as unowned, listed after the declared
ones with the code `UNOWNED_INFERRED`. On the demo fixture, abridged:

```console
$ pacto fleet overview --local examples/demo/bundles --target-state examples/demo/fleet-targets.yaml
asOf 2026-11-21T14:32:54+01:00  completeness complete
fleet     40 services, 0 inferred, 38 with an owner
risks     undeclared calls unknown (no trace source), 0 incompatible versions running, 1 service with no owner
next      open My work, or run pacto fleet attention
Targets 14: compliant 8 (8 stale) · not compliant 2 · unknown 4
Health: healthy 0 · failing 1 · unknown 13 · not observed 0
Contract completeness: 47% · 0 of 40 judged services fully described · most missing: domain 35, readiness 33, summary 32
Owners: 38 declared · 1 disputed · 1 none declared · 0 unknown
Next: pacto fleet attention --category health  (Operational targets failing their health check: 1)
```

Failing means a target's own health check reports it unhealthy; unknown
means Pacto cannot tell. [Organizational health and
knowledge](operational-graph.md#organizational-health-and-knowledge) explains
each count, and the [tallies reference](operational-graph-tallies.md) lists
every field. The CLI names each incomplete source, and the dashboard's
Incomplete sources entry point opens them.

`pacto fleet` and `pacto mcp --fleet` mark target evidence older
than 24 hours as stale by default, as the dashboard does.
`--freshness 0` skips the check; the answer then carries the
`FRESHNESS_NOT_EVALUATED` limitation and the CLI prints it as a note.

## Actual spend

`pacto fleet cost` reads the actual spend of the last seven days from each
OpenCost API you name with `--opencost name=<name>,url=<url>`. OpenCost
groups the spend by the `pacto.trianalab.io/service`, `/environment` and
`/block` labels, which attribute it to services, owners, offerings
and environments (`--by`). Each amount keeps its source's currency
(`currency=<ISO 4217 code>` or OpenCost's own); Pacto never adds or converts
across currencies. The reader token comes from
`PACTO_OPENCOST_TOKEN`. A token goes over plain `http://` only to a loopback
host or, from inside the cluster, to an in-cluster Service name; any other
`http://` URL with a token reads as unavailable and is not called.

Spend whose label names no service reads `unattributed`, idle capacity reads
`idle`, and cloud-managed cost reads `unknown` until OpenCost reads a cloud
billing export. An unreadable cost source is listed with its status and
makes the answer `partial`, so a missing figure means unknown.
`pacto_fleet_cost` and `GET /api/fleet/cost` answer the same.

`pacto dashboard` takes the same `--opencost` flag, also as
`PACTO_DASHBOARD_OPENCOST`. A fleet command with `--discover` and a
dashboard with `--registry` also read the cost data sources published under
that registry with `pacto block publish source/<name>`, each listed as one row
of `pacto fleet status`.
Two delivery appliers claiming one cluster and namespace both show
`ApplierOverlap`.

## Child installations

A parent installation reads its child installations into the same answers;
[Read child installations](fleet-federation.md) sets them up.

## One question, three surfaces

A person and an agent ask a question in the same words. Each row names the
command, [MCP tool](mcp-reference.md) and dashboard API route that answer it;
a flag, tool argument and route parameter with one meaning carry one name. A
dash marks a surface without the answer; the note says where it lives.

| Question | CLI | MCP tool | Dashboard route | Note |
|---|---|---|---|---|
| Which owners, domains, offerings or services match? | `pacto fleet entities` | `pacto_fleet_entities` | `GET /api/fleet/entities` | |
| What is this service, revision, owner, domain, offering or external system? | `pacto fleet entity` | `pacto_fleet_entity` | `GET /api/fleet/entities/{kind}` | |
| What changed in this service, and when did it reach each Stage? | `pacto fleet entity service <key> --reached` | `pacto_fleet_entity` with `reached` | `GET /api/fleet/entities/{kind}?reached=true` | Times only from delivery records read as you; an HTTP MCP server answers `times: not-read` |
| Which repositories run Pacto in CI, what did their last plan say and which have no CI connected? | `pacto fleet repositories` | `pacto_fleet_entities` with `kind: repository` | `GET /api/fleet/entities?kinds=repository` | `pacto fleet repositories` is `pacto fleet entities --kind repository` with its own table. `--caller`, `--plan` and `--no-ci` (`caller`, `plan`, `no_ci`; `noCi` on the route) filter them; the last plan comes from unsigned run records, read through `--stats-read-registry`, and is unknown without them. `pacto fleet explain --kind repository` says what calls Pacto in its CI |
| What needs attention? | `pacto fleet attention` | `pacto_fleet_attention` | `GET /api/fleet/attention` | |
| Who depends on this service, and on whom does it depend? | `pacto fleet neighborhood` | `pacto_fleet_neighborhood` | `GET /api/fleet/neighborhood` | |
| What does the whole fleet look like, and where are its problems? | `pacto fleet map` | `pacto_fleet_map` | `GET /api/fleet/map`, `GET /api/fleet/map/nodes`, `GET /api/fleet/map/focus` | `--group` (`group`) pages one group's services through `/api/fleet/map/nodes`; `--focus` (`focus`) is `/api/fleet/map/focus?service`. The dashboard orders environments by the Stages you may read; the CLI and MCP list them by name and say so |
| Which services match this text or filter? | `pacto fleet search` | `pacto_fleet_search` | `GET /api/fleet/services` | |
| How is the fleet doing? | `pacto fleet status` | `pacto_fleet_status` | `GET /api/fleet/status` | |
| How many services have an error, for the fleet or one team? | `pacto fleet facts` | `pacto_fleet_facts` | `GET /api/facts` | One function per figure answers all three, with the rows it counts |
| How healthy is the organization and how much do we know? | `pacto fleet overview` | `pacto_fleet_overview` | `GET /api/fleet/overview` | |
| What did Pacto detect in my cluster, and what does it use each for? | `pacto fleet providers` | `pacto_fleet_status` (`providers`) | `GET /api/fleet/providers` | No separate tool; the status answer carries the rows |
| What is this service or target? | `pacto fleet get` | `pacto_fleet_get` | `GET /api/fleet/service`, `GET /api/fleet/target` | |
| What backs up this data box, and what can I restore? | | `pacto_fleet_get` with `backups` | `GET /api/fleet/backups` | Runs Pacto cannot read are never listed; `unread` says why ([guide](restore-a-backup.md)) |
| How does my preview run, and where do I try it? | | `pacto_fleet_get` with `environment` | `GET /api/block/preview/state` | Each box reads ready, provisioning, failed or unknown, a route carries its address and each connection says whether it works; a state the fleet cannot read is unknown |
| How has this contract changed over its versions? | `pacto fleet entity revision` | `pacto_fleet_entity` | `GET /api/fleet/history` | The dashboard reads a long history in windows; the CLI and MCP read one revision at a time |
| What changed between these two revisions, and which version made each change? | `pacto diff` | - | `GET /api/fleet/compare` | The CLI compares two contracts; only the dashboard names the version behind each change |
| Who is on this team, and how do I reach them? | `pacto delivery trust`, `pacto delivery history` | `pacto_delivery_trust`, `pacto_delivery_history` | `GET /api/fleet/team` | The dashboard joins the contracts, the owner policy and the signed records you may read into one team |
| Which teams is this person on, and what did they decide? | `pacto delivery history` | `pacto_delivery_history` | `GET /api/fleet/people/{id}` | The dashboard joins the same sources for one person, newest decision first |
| What is this service's dependency tree? | `pacto fleet graph` | `pacto_fleet_graph` | `GET /api/fleet/services/{name}/graph` | |
| Why does Pacto say this, and what is related to it? | `pacto fleet explain` | `pacto_fleet_explain` | `GET /api/fleet/related` | The route answers the related entities with their drills; the dashboard explains the reasons on its entity pages |
| What changed since I last read? | - | `pacto://changes/fleet`, `pacto://changes/attention`, `pacto://changes/delivery`, `pacto://changes/clusters`; `pacto://changes/{topic}{?since}` | - | MCP resources on a server with a live source: subscribe to be notified, read with `since` after a reconnect. An open dashboard page listens on `GET /api/live/stream`, a Server-Sent Events stream whose events name the snapshot's `asOf` and the services, revisions and targets that changed, then rereads those; it polls when the stream is unavailable. The CLI reads the fleet again |
| How do I create infrastructure from an offering, promote through a Stage or investigate a problem? | - | prompts `pacto_create_infrastructure`, `pacto_promote` and `pacto_investigate` | - | MCP prompts that name only the tools the server serves, or say where a step runs. A person follows the same flows on the offerings view and declare panel, the delivery environments board, and the attention list and service page |
| Where does each flow start? | `pacto fleet attention`, `pacto delivery environments`, `pacto fleet entities --consumable` | `pacto://flows/attention`, `pacto://flows/stages`, `pacto://flows/offerings` | `GET /api/fleet/attention`, `GET /api/delivery/environments`, `GET /api/fleet/entities` | MCP resources: the first page that fits the answer cap, with `rest` naming the call that pages the whole list. `pacto://flows/stages` needs the delivery reads |
| How do I hand a problem, a whole scope or a decision to an agent? | `pacto fleet status --agent-prompt`, `pacto fleet explain --agent-prompt`, `pacto validate --agent-prompt`, `pacto delivery refusals --agent-prompt` | prompts `fix_problem`, `fix_all_in_scope` and `prepare_decision` | `GET /api/agent-prompt` | One copy-ready prompt with the task alone. A code only a person clears becomes a decision the agent prepares and never takes |
| How do I connect an agent to Pacto? | `pacto mcp config` | - | `GET /api/connect` | The MCP client configuration for a stdio server, or for a served `/mcp` narrowed by `scope`. It never holds a token |
| What does an agent need to know to work with Pacto? | `pacto skills` | `pacto://agent-context` | - | The docs site hosts the same text as [llms.txt](llms.txt); the resource lists only the tools its own server serves |
| Which child installations does this one read, and what runs there? | `pacto fleet search --installation` | `pacto_fleet_status` (`installations`, `installation`), `installation` on search, get, graph and explain | `GET /api/fleet/status`, `GET /api/fleet/installations` | Read with each [child's](#child-installations) fleet-read token |
| What do services, owners, offerings and environments spend? | `pacto fleet cost` | `pacto_fleet_cost` | `GET /api/fleet/cost` | Read from the [OpenCost](#actual-spend) sources; each currency apart |
| Which versions of this offering exist? | `pacto fleet versions` | `pacto_fleet_versions` | `GET /api/fleet/versions` | |
| Which revisions does this vulnerability or package range affect, and who depends on them? | `pacto fleet affected` | `pacto_fleet_affected` | `GET /api/fleet/affected` | A revision with no SBOM, no scan, a stale scan or unsigned evidence reads unknown with its reason, never clear ([guide](vulnerabilities.md)) |
| What does a document in this revision say? | `pacto doc` | `pacto_fleet_revision_document` | `GET /api/fleet/revisions/document` | The CLI reads the bundle itself |
| What is the whole read model? | `pacto fleet snapshot` | - | `GET /api/fleet/snapshot` | MCP answers through the fleet tools |
| Which services should Backstage show? | `pacto export backstage` | - | `GET /api/backstage/entities` | YAML for a Backstage catalog location, outside the OpenAPI document; agents read the same services through the fleet tools |
| Which consumers does this change affect? | `pacto impact` | `pacto_impact` | `GET /api/fleet/impact`, `POST /api/fleet/impact` | Over HTTP and on a shared dashboard, only revisions in your view |
| What did Pacto catch and deliver? | `pacto stats` | `pacto_stats` | `GET /api/stats` | Unsigned statistics; the dashboard reads the repository `pacto dashboard --stats-registry` names |
| Which building blocks does a registry offer? | `pacto block list` | `pacto_block_list` | `GET /api/block/list` | A shared dashboard lists the blocks your view of the fleet holds |
| What does this block take and produce? | `pacto block get` | `pacto_block_get` | `GET /api/block/get` | One view per call on MCP and the dashboard: `schema`, `input_schema`, `setup`, `code`, `graph` or `suite`; over HTTP only the blocks your view of the fleet holds |
| Where may this attachable go? | `pacto block plan service/<name> --attach <attachable>=<target>` | `pacto_block_plan` with `edit.attach` | `GET /api/block/attachments` | One rule for every surface: the plan refuses a pair the catalog does not declare with `AttachmentNotAccepted` and names the targets that take it |
| What does the app receive from an offering? | `pacto delivery plan` | `pacto_delivery_operation_plan` | `GET /api/block/connection` | Each output key of the offering's connection Secret and the environment variable the workload reads it as; `configurations[].env` renames it |
| Do these values fit the block? | `pacto block check` | `pacto_block_check` | `POST /api/block/check` | One code per mistake at its field |
| Is this a name, a reason or a selector Pacto takes? | - | - | `POST /api/field-check` | The rules every write applies (a name, one a draft or the hub already holds, the reason a record keeps, a cluster label selector, a release version, an OCI reference, where a chart is pushed, a saved view's label, a team, cluster, environment, service or offering Pacto reads, an OCI reference pinned by digest, where an environment runs, a resource quantity and a number of days), said as a form is typed; the CLI and MCP apply them where the value is written |
| Which of these versions is newer? | - | - | `POST /api/versions/order` | The one semver order every read sorts by, newest first; a version that is not semver is left out. |
| Which host does a certificate on a block suggest? | - | - | `GET /api/block/host-suggestion` | The name inside the cluster for an internal issuer, else the block under the first allowed domain by the host rule; the plan judges the host it is given. |
| What shape does a name take, and what does a source call each field? | - | - | `GET /api/field-rules` | The bounds a form states as hints (a name's shape and length, a reason's length, an exception's last day) and each source field's label; every verdict is the plan's. |
| What does a person read for this refusal? | - | resource `pacto://refusals` | `GET /api/refusal-words` | The cause and next step in plain words for each refusal code with words of its own; any other code reads by its message. |
| What does this revision need that Pacto does not make? | - | `pacto_fleet_get` with prerequisites | `GET /api/fleet/prerequisites` | A DNS record, the gateway running where the service runs, a gateway certificate that covers the address and the workload change a certificate needs, each with its words, its owning team and the request to send. The plan of a service change answers the same rule. |
| Can this service route through that shared gateway? | - | - | `GET /api/fleet/gateway-fit` | Why not, in words, or nothing when its certificates cover every address the service would answer at through it; the plan refuses a route whose address no certificate covers. |
| What would this block change publish? | `pacto block plan` | `pacto_block_plan` | `POST /api/block/plan` | Writes nothing; MCP plans over stdio; a shared dashboard plans only from a `serviceKey` in your view |
| Which applications declare an adoption step, and where does each stand? | `pacto block plan adoption/<name>` (one object) | `pacto_block_plan` `{kind: adoption}` (one object) | `GET /api/delivery/adoptions` | Only the kinds and namespaces you may list; the others are named and the answer is partial |
| Publish the plan a person reviewed | `pacto block publish` | `pacto_block_publish` | `POST /api/block/publish` | A local dashboard and MCP over stdio write a draft a person accepts; a shared dashboard signs with your fresh login |
| Publish several reviewed plans in order | `pacto block publish --plan <file> --plan <file>` | `pacto_block_publish` with `intent_digests` | `POST /api/block/publish/set` | Each block goes through the same publish, in dependency order and under one change set id its audit record names; the first failure stops the rest, and `--resume-from`, `resume_from` or `resumeFrom` at the failed step retries from there |
| Preview reviewed service changes in a temporary environment | `pacto block preview --plan <file>` | `pacto_block_publish` with `intent_digests` and `preview` | `POST /api/block/preview` | Each edit or new service publishes with the environment added, as a prerelease the reviewed plans never publish over; the environment is retired at its end ([preview a change](preview-a-change.md)) |
| Discard a preview | `pacto block preview --discard <ref>` | `pacto_block_publish` with `discard_preview` | `POST /api/block/preview/discard` | Each preview revision publishes again without the environment, and a person approves the retire |
| Extend a preview | `pacto block preview --extend <ref> --ttl <duration>` | `pacto_block_publish` with `extend_preview` and `extend_minutes` | `POST /api/block/preview/extend` | Each preview revision publishes again with the later `expires` as the preview's next revision; the environment stays and a later end needs no person |
| Does this block pass its conformance suite? | `pacto block test` | `pacto_block_test` | `POST /api/block/test` | A check that does not run keeps the verdict incomplete |
| Which agent drafts wait for a person? | `pacto block drafts` | `pacto_block_drafts` | `GET /api/block/drafts` | Drafts an agent planned over HTTP, unsigned and never applied; MCP and the dashboard list those in your view |
| Ask for a change you may not publish | - | `pacto_block_plan` | `POST /api/block/drafts/ask` | Kept as a pending draft named by you for a person who may publish it; an agent's plan is kept the same way |
| Preview an ask before you send it | - | `pacto_block_plan` | `POST /api/block/drafts/ask/plan` | Plans the change on top of the open draft it joins and writes nothing, so the dialog shows what changes field by field |
| Withdraw a pending draft | `pacto block drafts --withdraw` | `pacto_block_withdraw` | `POST /api/block/drafts/withdraw` | Over MCP only the draft's author withdraws it |
| Publish a pending draft | `pacto block publish --pending` | - | `POST /api/block/drafts/plan`, then `POST /api/block/drafts/publish` | A person publishes a draft of any kind with their own signature; nothing over MCP publishes |
| A tool or prompt failed or confused me: how do I say so? | - | `pacto_feedback` | - | Agents only: a person reports through the issue tracker; the Metrics page counts agent reports |
| Which run records are behind this number? | - | - | `GET /api/stats/records` | The Metrics page lists them; the CLI and MCP answer totals |
| What did Pacto install and govern, as a chart I can reinstall? | `pacto export helm` | `pacto_export` with `format: helm` | - | The tool returns the chart's files and writes nothing; `--push` (CLI only) pushes and signs it. The dashboard hands off the command |
| What did Pacto store in the registries, and who signed it? | `pacto fleet audit` | `pacto_fleet_audit` | `GET /api/audit` | The Audit log; an unreachable registry is unknown, never empty |
| Which events do these filters select, as a file? | `pacto fleet audit --format` | - | `GET /api/audit/export` | NDJSON or CSV, every row with its digest and signature verdict |
| Does this export still hold? | `pacto fleet audit verify` | - | `POST /api/audit/verify` | The dashboard verifies one event again; the CLI re-reads a whole file |
| Which member clusters joined this hub, and which wait for approval? | `pacto cluster list` | `pacto_fleet_clusters` | `GET /api/fleet/clusters` | Approved members always; pending and removed rows only for people who may approve `clusterjoins` |
| How do I install Pacto on every cluster my GitOps engine reaches? | `pacto cluster install` | - | `GET /api/fleet/clusters/install` | A person installs members; agents read candidate clusters with `pacto_fleet_clusters`. The dashboard download never sets `hub.url` |
| What does this server serve? | - | `pacto_capabilities` | `GET /api/capabilities` | The CLI runs every command as the local user |
| Which tools can an agent call? | - | `tools/list`, `pacto_capabilities` | `GET /api/agent-tools` | Every MCP tool this version registers: the names an agent-access grant binds to |
| Who am I to delivery? | `pacto delivery caller` | `pacto_delivery_caller` | `GET /api/delivery/caller` | |
| What waits on me? | `pacto delivery inbox` | `pacto_delivery_inbox` | `GET /api/delivery/inbox` | |
| Which break-glass grants are open? | `pacto delivery inbox` | `pacto_delivery_inbox` | `GET /api/delivery/breakglass` | The inbox lists the grants held for a person; Settings also names the approved ones still inside their window |
| Which environments run which version? | `pacto delivery environments` | `pacto_delivery_environments` | `GET /api/delivery/environments` | |
| How far is each Stage from autonomy? | `pacto delivery autonomy` | `pacto_delivery_autonomy` | `GET /api/delivery/autonomy` | |
| Which versions do the Stages know, and are they signed? | `pacto delivery published` | `pacto_delivery_published` | `GET /api/delivery/published` | |
| Which publishes, promotes and provisions did Pacto refuse? | `pacto delivery refusals` | `pacto_delivery_refusals` | `GET /api/delivery/refusals` | Refused provisions are in `provision`, each with every code and `next` |
| Which publishers does each service accept? | `pacto delivery trust` | `pacto_delivery_trust` | `GET /api/delivery/trust` | |
| What does each gate on the way into a Stage say about the change on it? | `pacto delivery steps` | `pacto_delivery_steps` | `GET /api/delivery/steps` | |
| Where is this service in delivery? | `pacto delivery status` | `pacto_delivery_status` | `GET /api/delivery/progress` | Progress is status with `--why` (`why` in MCP) |
| What happened on this Stage? | `pacto delivery history` | `pacto_delivery_history` | `GET /api/delivery/history` | |
| What does this service write in an environment? | | `pacto_delivery_logs` | `GET /api/delivery/logs` | |
| What did each Stage run at a past time? | `pacto delivery history --at` | `pacto_delivery_history` with `at` | `GET /api/delivery/history?at=` | From signed records; the CLI and MCP revision is derived, the dashboard's is the fleet's |
| Who put this digest there? | `pacto delivery blame` | `pacto_delivery_blame` | `GET /api/delivery/blame` | |
| Which versions may this Stage take? | `pacto delivery candidates` | `pacto_delivery_candidates` | - | The dashboard lists them in its propose panel |
| What does this delivery record say? | `pacto delivery record get` | `pacto_delivery_record_get` | `GET /api/delivery/record` | |
| Does this delivery record verify? | `pacto delivery record verify` | `pacto_delivery_record_verify` | - | The dashboard verifies on its record page |
| Where is this operation? | `pacto delivery get` | `pacto_delivery_get` | `GET /api/delivery/operations/{namespace}/{name}` | |
| Why is this operation where it is? | `pacto delivery explain` | `pacto_delivery_explain` | - | The dashboard explains on its operation page |
| How would I undo this operation? | `pacto delivery undo` | `pacto_delivery_undo_plan` | `GET /api/delivery/undo` | |
| Where is this service in its lifecycle? | `pacto delivery lifecycle` | `pacto_delivery_lifecycle` | `GET /api/delivery/lifecycle` | |
| Which operation types exist? | `pacto delivery types` | `pacto_delivery_operation_types` | - | The dashboard's propose panel lists them |
| What does this operation type check? | `pacto delivery describe <type>` | `pacto_delivery_operation_types` with `type` | - | |
| How far can a scale-override go, and which backups can a restore name? | - | `pacto_delivery_operation_plan` | `GET /api/delivery/day2-facts` | The Stage's replicas, the pod room its namespace's ResourceQuota leaves and the backups there; an agent plans the operation and reads its verdicts |
| What would this operation do? | `pacto delivery plan` | `pacto_delivery_operation_plan` | `POST /api/delivery/plan` | |
| Which resources would provisioning create, update or delete here? | `pacto delivery plan --type provision` | `pacto_delivery_operation_plan` with `type` | `POST /api/delivery/plan` | The plan lists each change in `provision`; a Succeeded provision reads "handed off, not yet reported" |
| Propose this operation | `pacto delivery propose` | `pacto_delivery_operation_propose` | `POST /api/delivery/operations` | |
| Cancel this operation | `pacto delivery cancel` | `pacto_delivery_cancel` | `DELETE /api/delivery/operations/{namespace}/{name}` | |
| Answer this operation | `pacto delivery approve` | - | `POST /api/delivery/operations/{namespace}/{name}/decision` | People answer; MCP has no approve tool |
| Confirm the installation ladder | `pacto delivery ladder confirm` | - | `POST /api/delivery/ladder/confirmation` | A person signs it; MCP has no ladder tool |
| Create a contract | `pacto init` | `pacto_block_plan` with kind `service` and start `scratch` | - | The tool writes nothing and returns the files; the dashboard writes no contract files |
| Edit a contract | - | `pacto_edit` | - | People edit `pacto.yaml` and run `pacto validate` |
| Is this contract valid? | `pacto validate` | `pacto_check` | - | The dashboard validates nothing |
| What may a contract say? | - | `pacto_schema` | - | The JSON Schema is published with the docs |
| Declare a running service | `pacto block publish service --start workload:<name>`, `pacto block publish service --start workload:<workload> --draft` | `pacto_block_plan` with start `workload`, then `pacto_block_publish`, over stdio | `POST /api/fleet/declare`, `POST /api/fleet/declare/accept` | An agent writes a draft a person accepts with `pacto block publish service --start workload:<workload> --from-draft`; `--draft` writes a person's own draft unsigned; the dashboard plans for the signed-in person, signs with their fresh login or saves a draft |
| Accept proposed ranges or a break | `pacto block publish service/<ref>` | `pacto_block_plan` with `accept`, then `pacto_block_publish`, over stdio | `POST /api/fleet/accept`, `POST /api/fleet/accept/execute` | An agent writes an acceptance draft a person signs with `pacto block publish service/<ref> --from-draft`; the dashboard accepts every proposed range: it plans for the signed-in person, signs with their fresh login or saves an acceptance draft, and lists the drafts waiting |
| Create a service from a golden path | `pacto init --from`, then `pacto publish` | `pacto_block_plan` with kind `golden-path` and start `golden_path`, then `pacto_block_publish`, over stdio | `POST /api/fleet/services`, `POST /api/fleet/services/accept` | Infrastructure only through offerings, every value planned and checked against the offering's closed parameter space before it applies; an agent writes a draft a person reviews and signs, and the dashboard signs `0.1.0` with the person's fresh login after a review of `create` on `services.pacto.trianalab.io` |

For one fleet, the three surfaces return the same `asOf`, `completeness`,
`limitations` and unknown counts. The dashboard, and MCP with `--dashboard-url`,
also add `href` links to dashboard pages.
