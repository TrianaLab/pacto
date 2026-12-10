# Related context, change notices and flows

This page is for an engineer whose agent is already connected to Pacto
([Drive Pacto from an agent](mcp-integration.md)). It covers how the agent
asks for one entity with everything around it, gets told when something
changes, keeps its answers small and follows a flow from start to end. Every
input is listed in the [MCP reference](mcp-reference.md).

## Ask for an entity and everything related to it

One `pacto_fleet_explain` call answers an entity with its context:

```json
{ "subject": "payments-service", "kind": "service" }
```

`related` holds the owner, the domain and one list per relation: consumers,
dependencies with their range and range status, offerings used, environments,
pending changes, evidence sources and attention. `kind` also takes
`target`, `owner`, `domain`, `offering` and `external`.

- Each item carries its `provenance`: declared, observed or inferred. An
  inferred provider never reads as compatible.
- Each list carries `total`, `completeness` and `hidden`: items your
  permissions hide are counted and never named.
- Each attention item and pending change carries a drill. `drill.in` names
  the revision, change or evidence source that raised it. `drill.out` counts
  the direct consumers it reaches and names the `pacto_impact` call that
  lists them all; explain never computes impact itself.
- When `completeness` reads `partial`, a missing relation is unknown, never
  absent. A zero in `drill.out` over a partial snapshot is unknown too.
- For a service, `readiness` says whether a production promote would pass.

To read more of one list, pass `list` with `cursor` and `page_size`.

## Get told when something changes

A server with a live source declares MCP resource subscriptions: the
dashboard's `/mcp`, or `pacto mcp --fleet` with a cluster, an Evidence Server,
Mira or a registry. A server that reads only local folders has nothing to
notify, so it declares none.

The agent subscribes to one or more topics:

| Topic | Notifies |
|---|---|
| `pacto://changes/fleet` | A version published, or a new service seen running without one |
| `pacto://changes/attention` | An attention item opened or closed |
| `pacto://changes/clusters` | A cluster turned unreachable or reachable again |
| `pacto://changes/delivery` | An environment running another version, and an operation the agent proposed, or read with `pacto_delivery_get` while it ran, concluding or being blocked |

A notification carries identities and `asOf`, never the whole entity, and
only for entities the caller may read. Read the entity to see what changed.
The delivery notice of an operation carries the `correlation_id` the agent
passed to `pacto_delivery_operation_propose`, so it can match the outcome to
its request.

After a reconnect, read `pacto://changes/<topic>?since=<asOf>` with the
last `asOf` the agent saw. The log keeps the last 512 changes of the last
hour. When it no longer reaches `since`, the answer reads `complete: false`:
read the entities again.

## Keep answers small

Every read answers summary first within 8192 bytes, counted over the text and
the structured content. `detail: full` raises the cap to 65536 bytes.

- An answer that reaches its cap says so in `capped`: `omitted` counts what
  it left out and `rest` is the call that returns it.
- A list page that holds one item still over its cap leaves out fields
  inside that item: `guarantees`, `schemaPaths`, `allowed`, `exposeUI` and
  `enum` first, `parameters`, `classes` and `snippet` last. With no next
  page, `rest` names the detail tool, such as `pacto_fleet_entity`, that
  answers the item whole.
- Every list takes `cursor` and `page_size` (50 by default, at most 500) and
  answers `nextCursor` while it continues. Pass it with the same arguments.
- A cursor is pinned to the snapshot it came from, so pages never skip or
  repeat an item. When that snapshot is gone, the call answers
  `CursorExpired`: start again without the cursor.
- Every answer keeps `meta` with `asOf`, `completeness` and its limitations.

The committed size and time of every read are in the
[budget table](mcp-reference.md#answer-size-and-paging).

## Follow a flow

Three MCP prompts lead an agent through a common flow over Pacto's own tools.
A prompt calls nothing itself; a step this server cannot serve says where it
runs.

| Prompt | Flow | First read |
|---|---|---|
| `pacto_investigate` | Start at the attention list, drill in to the origin and drill out to the consumers it affects | `pacto://flows/attention` |
| `pacto_promote` | Read readiness, plan the promote, name the consumers it affects, propose it and follow the outcome | `pacto://flows/stages` |
| `pacto_create_infrastructure` | Find an offering, add it with tunable parameters only, plan the provision and propose it unless a gate fails; a person decides what stays Unknown | `pacto://flows/offerings` |

Three more prompts hand an agent one problem, a whole scope or a decision:
`fix_problem`, `fix_all_in_scope` and `prepare_decision`. Each carries the
task alone. A code only a person clears becomes a decision the agent
prepares and never takes. `pacto fleet status --agent-prompt` and the
dashboard API give the same text.

Every write follows one pattern: plan, impact, confirm or sign, result and
the outcome by subscription with the correlation id. The agent plans and
proposes. A person approves every change, signs every draft an agent
publishes and approves production and destructive provisioning.

`pacto://agent-context` gives the agent the model, the rules every answer
follows, the tools, prompts and resources of the server it reads it from.
`pacto skills` prints the same text, and the docs site hosts it as
[llms.txt](llms.txt).

## How Pacto records agents

Pacto labels each tool call with an actor kind. A call is `agent` when the
MCP client names itself in `clientInfo` or the HTTP request carries
`User-Agent: agent-<tool>`, and `unknown` otherwise. The label appears on the
[tool-call log](mcp-reference.md#tool-call-log) line and on run records. It
grants and narrows nothing: the same call gets the same answer and the same
refusals with or without it.

On the command line, set `PACTO_AGENT` to the agent's name, such as
`claude-code`, so the run records of a CI run it drives carry
`actorClass: agent`. A run without it counts as `unknown`, never as a person;
see the [run record reference](run-record-reference.md).

When a tool or prompt fails, confuses or slows the agent, it can report it
with `pacto_feedback`. The report lands in the server's audit log and, when
the server was started with `--feedback-registry` or `--feedback-file`, in a
run record `pacto stats` counts. The message is kept only as its length and a
keyed digest unless the server keeps messages, and each caller sends at most
20 reports an hour.
