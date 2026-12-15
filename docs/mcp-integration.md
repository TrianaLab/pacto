# Connect an agent

Connect your AI agent, such as Claude, Cursor or Copilot, and it writes and
checks contracts, answers who owns a service and what runs where and names
the consumers a change breaks.

This page connects your agent, then shows what it receives and how it changes
your platform. Your agent gets the same answers and the same limits as a
person, so it can See what runs, Gate a change on the consumers it affects and
propose a delivery that a person approves.

Your agent reaches Pacto in one of two ways:

```mermaid
flowchart LR
  %% caption: Run Pacto next to your agent over stdio, or reach an installed Pacto over HTTP with a token.
  accTitle: Connect an agent
  accDescr: Your agent runs a local Pacto over stdio, or reaches an installed Pacto over HTTP with a token. The flags you start it with decide what it may do.
  agent(["Your agent"]):::agent -->|"stdio"| local("Local Pacto"):::core
  agent -->|"HTTP + token"| installed("Installed Pacto"):::cluster
  local --> tools{"What it may do"}:::gate
  installed --> tools
```

<div class="pd-details" markdown>
<section data-for="agent" data-kicker="Your agent" markdown>

## Your agent

<!-- TODO(494-rebase): 515-S12 P6a writes the MIGRATION.md "Core 5" section; check the #core-5 anchor once it lands. -->

Install the `pacto` command first ([Quickstart](quickstart.md#step-1-of-5-install-pacto))
and check that `pacto version` works. An agent written against core 4 finds
its tool and refusal-code maps in the
[core 5 migration guide](https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md#core-5).

</section>
<section data-for="local" data-kicker="On your machine" markdown>

## Connect your agent

Every agent starts `pacto mcp` and talks to it over its standard input and
output. Pick yours:

=== "Claude Code"

    Add to your project's `.mcp.json`:

    ```json
    {
      "mcpServers": {
        "pacto": { "command": "pacto", "args": ["mcp"] }
      }
    }
    ```

=== "Claude Desktop"

    Add to `claude_desktop_config.json` (`~/Library/Application Support/Claude/` on macOS, `%APPDATA%\Claude\` on Windows):

    ```json
    {
      "mcpServers": {
        "pacto": { "command": "pacto", "args": ["mcp"] }
      }
    }
    ```

=== "Cursor"

    Add to `.cursor/mcp.json`:

    ```json
    {
      "mcpServers": {
        "pacto": { "command": "pacto", "args": ["mcp"] }
      }
    }
    ```

=== "GitHub Copilot"

    Add to `.vscode/mcp.json` (requires VS Code 1.99+ and the Copilot Chat extension):

    ```json
    {
      "servers": {
        "pacto": { "command": "pacto", "args": ["mcp"] }
      }
    }
    ```

To start another server, add its flag to `args`, for example
`["mcp", "--fleet"]`.

</section>
<section data-for="installed" data-kicker="In the cluster" markdown>

## Connect to an installed Pacto { #connect-to-an-installed-pacto }

The operator's managed dashboard serves MCP at `/mcp`, with the same sign-in.
The install notes print the URL and a token for the read-only `pacto-viewer`
ServiceAccount:

```bash
export PACTO_TOKEN=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 1h)
kubectl -n pacto-operator-system port-forward svc/pacto-dashboard 3000:3000
```

=== "Claude Code"

    ```json
    {
      "mcpServers": {
        "pacto": {
          "type": "http",
          "url": "http://127.0.0.1:3000/mcp",
          "headers": { "Authorization": "Bearer ${PACTO_TOKEN}" }
        }
      }
    }
    ```

=== "Cursor"

    ```json
    {
      "mcpServers": {
        "pacto": {
          "url": "http://127.0.0.1:3000/mcp",
          "headers": { "Authorization": "Bearer ${env:PACTO_TOKEN}" }
        }
      }
    }
    ```

=== "GitHub Copilot"

    ```json
    {
      "servers": {
        "pacto": {
          "type": "http",
          "url": "http://127.0.0.1:3000/mcp",
          "headers": { "Authorization": "Bearer ${env:PACTO_TOKEN}" }
        }
      }
    }
    ```

What the agent may do follows its token:

| Token | The agent can |
|---|---|
| `pacto-viewer`, or any ServiceAccount token minted with `--audience pacto-dashboard` only | Read the fleet. `pacto_capabilities` answers `caller.fleetOnly: true` and a `hint` naming the audience to add |
| A ServiceAccount token minted with `--audience pacto-dashboard` and the cluster's own audience | Read the fleet and delivery, and propose and cancel changes as that ServiceAccount |
| A person's own token the cluster accepts, such as an OIDC ID token or an EKS token | Read the fleet and delivery as that person |
| A token from your issuer, with `dashboard.mcp.exchangeAudience` set | Act as the identity the exchanged token names |

An agent that proposes changes gets its own ServiceAccount bound to
`pacto-operator-delivery-agent` and the read-only
`pacto-operator-delivery-planner`, with a token minted for both audiences:

```bash
kubectl create clusterrolebinding my-agent-delivery \
  --clusterrole=pacto-operator-delivery-agent --serviceaccount=agents:my-agent
kubectl create clusterrolebinding my-agent-planner \
  --clusterrole=pacto-operator-delivery-planner --serviceaccount=agents:my-agent
AUD=$(kubectl -n agents create token my-agent |
  jq -rR 'split(".")[1] | gsub("-";"+") | gsub("_";"/") | @base64d | fromjson | .aud[0]')
export PACTO_TOKEN=$(kubectl -n agents create token my-agent \
  --audience pacto-dashboard --audience "$AUD" --duration 1h)
```

[MCP at /mcp](integrations/kubernetes/access-and-security.md#mcp-at-mcp)
covers your own issuer and turning the endpoint off.

</section>
<section data-for="tools" data-kicker="Choose" markdown>

## Which tools exist { #which-tools-exist }

How you start the server decides what the agent can reach. If it must change
nothing at all, use `--root`.

| Start it with | The agent can | It can change |
|---|---|---|
| `pacto mcp` | Write and check contracts in local folders | Contract files on disk |
| `pacto mcp --root oci://...` | Read published contracts and what they depend on | Nothing |
| `pacto mcp --fleet` | Everything the default does, plus answer questions about your fleet | Contract files on disk |
| `pacto mcp ./my-service --base-url https://...` | Everything the default does, plus call the service's own API, one tool per operation. The bundle is a folder or an `oci://` reference; `--base-url` is where the running service answers | Contract files; the live service only with `--allow-writes` |
| `pacto mcp --publish` | Everything the default does, plus publish a version to your registry | Contract files and your registry |
| `pacto mcp --delivery` | Everything the default does, plus read delivery state and, if the cluster counts it as an agent, ask for or cancel a change | Contract files and its own requests; it can never approve |
| `pacto mcp --fleet --delivery` | Both in one session: answer questions about your fleet, read what the dashboard's delivery views show and ask for a change | Contract files and its own requests; it can never approve |

| Tools | Mode | Read or write |
|---|---|---|
| `pacto_edit` | every mode but `--root`, over stdio only | Write contract files |
| `pacto_block_list`, `pacto_block_get`, `pacto_block_check`, `pacto_block_test`, `pacto_block_plan`, `pacto_block_publish` | every mode but `--root`; over HTTP `pacto_block_plan` answers every kind as a draft that waits for a person and `pacto_block_publish` is absent | Read, plan and write blocks. `pacto_block_plan` with start `scratch` and a `dir` does what `pacto init` does for a folder (see [What pacto init reads](contract-reference/index.md#pactify)) |
| `pacto_check` | every mode but `--root`, over stdio only | Read |
| `pacto_schema` | every mode but `--root` | Read |
| `pacto_capabilities` | every mode but `--root` | Read: what this server serves and who the caller is |
| `pacto_fleet_search`, `pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_status`, `pacto_fleet_explain`, `pacto_fleet_entities`, `pacto_fleet_entity`, `pacto_fleet_attention`, `pacto_fleet_neighborhood`, `pacto_fleet_map`, `pacto_fleet_versions`, `pacto_fleet_affected`, `pacto_fleet_cost`, `pacto_fleet_revision_document`, `pacto_fleet_overview`, `pacto_impact`, `pacto_stats` | `--fleet` (`pacto_stats` over HTTP only with `--stats-read-registry`) | Read |
| `pacto_catalog_revision`, plus two MCP resources (documents the agent reads): `pacto://catalog` and `pacto://catalog/closure`, the contracts you named plus everything they depend on | `--root` | Read |
| One tool per API operation, named by its `operationId` (or `<method>_<path>`) | a bundle | Calls your service: read-only, or its write operations too with `--allow-writes` |
| `pacto_skill` | a bundle | Read: returns the notes a bundle ships for agents in `skills/*.md` |
| `pacto_publish_plan` | `--publish` | Read |
| `pacto_publish` | `--publish` | Writes to your registry |
| `pacto_delivery_status`, `pacto_delivery_operation_types`, `pacto_delivery_candidates`, `pacto_delivery_operation_plan`, `pacto_delivery_get`, `pacto_delivery_explain`, `pacto_delivery_history`, `pacto_delivery_blame`, `pacto_delivery_undo_plan`, `pacto_delivery_record_get`, `pacto_delivery_record_verify`, `pacto_delivery_lifecycle` | `--delivery` | Read |
| `pacto_delivery_caller`, `pacto_delivery_inbox`, `pacto_delivery_environments`, `pacto_delivery_autonomy`, `pacto_delivery_published`, `pacto_delivery_refusals`, `pacto_delivery_trust` | `--delivery` | Read: what the dashboard's delivery views show, with the caller's identity |
| `pacto_delivery_operation_propose`, `pacto_delivery_cancel` | `--delivery`, agents only | Ask for or cancel a change |

The contract tools write to the folder the agent names, relative to where the
server started, so start it in the project the agent should work on. Calls to
your own service are read-only unless you pass `--allow-writes`.
Fleet answers carry `asOf` and `completeness`: when a source was unreachable
the answer says `partial`, and "not found" then means "not known".
`--fleet` rebuilds its snapshot when a call arrives 30 seconds or more after
the last attempt and cuts a rebuild after 5 minutes. A snapshot over a minute
old answers `partial` with a `SOURCE_STALE` limitation that gives its age. In delivery
mode, give the agent a kubeconfig for its own service account, never yours.

</section>
<section data-for="agent-to-local" data-kicker="Arrow" markdown>

## stdio

The agent starts `pacto mcp` itself and talks to it over the command's
standard input and output. The contract file tools run only this way.

</section>
<section data-for="agent-to-installed" data-kicker="Arrow" markdown>

## HTTP and a token

The agent sends a bearer token with every request, such as one for the
read-only `pacto-viewer` ServiceAccount.
Add `?scope=read-only` to the `/mcp` URL to drop the tools that ask for or
cancel a change; `?scope=authoring` keeps what the cluster allows. Neither adds
a tool the cluster does not allow.

</section>
</div>

- Over stdio, your agent starts `pacto mcp` itself on your machine.
- An installed Pacto serves MCP at `/mcp`, and every request carries a token.
- The agent's first call can be `pacto_capabilities`, which lists what the server serves and who the caller is.
- An agent never approves a change: no server has an approve tool.

Once connected, every change your agent makes takes the same path:

```mermaid
flowchart LR
  %% caption: Your agent reads context, plans and checks the impact; a person decides and the outcome comes back as a notice.
  accTitle: How an agent changes your platform
  accDescr: A prompt starts the agent, it reads context, plans the change and names who it affects, a person decides, the change applies and a notice tells the agent the outcome.
  prompt(["Prompt"]):::actor --> context("Read context"):::core
  context --> plan("Plan"):::core
  plan --> impact{{"Who it affects"}}:::gate
  impact --> decide(["A person decides"]):::actor
  decide --> applies[["Change applies"]]:::stage
  applies -->|"notice"| context
```

<div class="pd-details" markdown>
<section data-for="prompt" data-kicker="Start" markdown>

## Start from a prompt

Three MCP prompts lead your agent through a common flow over Pacto's own
tools. A prompt calls nothing itself; a step this server cannot serve says
where it runs.

- `pacto_investigate` starts at the attention list, drills in to the change
  or evidence that raised an item and out to the consumers it affects.
- `pacto_promote` reads a service's readiness, plans the promote, names the
  consumers it affects, proposes it and follows the outcome.
- `pacto_create_infrastructure` finds an offering, adds it to the contract
  with tunable parameters only, plans the provision and goes on only when its
  gates pass.

Three more hand your agent one problem (`fix_problem`), every problem in an
owner, domain or service (`fix_all_in_scope`) or a decision only a person
takes (`prepare_decision`). They carry the task alone, never a server or a
token. `--agent-prompt` on `pacto fleet status` and `pacto fleet explain` and
the dashboard's `/api/agent-prompt` give the same text, so you can paste an
ask into any agent.

</section>
<section data-for="context" data-kicker="See" markdown>

## Read context { #what-your-agent-receives }

Your agent reads what a person sees: who owns each service, which services it
calls and the version range it accepts from each, the offerings and golden
paths it may build from (`pacto_block_list`), its environments and what runs
where. Every fact says whether it was declared in a contract, observed
running or inferred, and an inferred fact never clears a gate. Every answer
carries `asOf` and `completeness`: when completeness is `partial`, a missing
result means unknown.

One `pacto_fleet_explain` call answers an entity with its owner, its domain
and one list per relation. Each attention item names what raised it and the
`pacto_impact` call that lists the consumers it reaches.

Answers come summary first within 8192 bytes; `detail: full` raises the cap
to 65536 bytes. Every list pages with `cursor` and `page_size`.

The resource `pacto://agent-context` and `pacto skills` give your agent the
model, the rules every answer follows, its tools and the refusal codes. The
docs site hosts the same text as [agent-context.txt](agent-context.txt), an
index of these docs as [llms.txt](llms.txt) and the pages an agent needs in
one file as [llms-full.txt](llms-full.txt).

</section>
<section data-for="plan" data-kicker="Plan" markdown>

## Plan the change

Your agent plans before it writes: `pacto_block_plan` for a contract, an
offering or any other block and `pacto_delivery_operation_plan` for a promote,
a rollback or a scale override. A plan says what happens, which gates pass
and whether a person decides. For a local `pacto.yaml`, `pacto_edit`,
`pacto_check` and `pacto_schema` change and check it in place.

Infrastructure comes only through offerings: your agent asks for a database
by adding an offering to the contract, with the parameters the offering lets
it tune, and never writes cloud resources itself. A preview environment comes
the same way: `pacto_edit` with `add_environments` names the offering that
produces its cluster, and `pacto_block_plan` with kind `environment-offering`
plans it. See [Create infrastructure](provision-infrastructure.md).

When Pacto refuses, the answer carries a code, the input it is about, the
next step and the tool to call next. Your agent acts on that step and never
retries the same call unchanged. Every code is in the
[refusal reference](refusal-reference.md).

</section>
<section data-for="impact" data-kicker="Gate" markdown>

## Who it affects

`pacto_impact` names every consumer a change reaches, with a verdict for
each from the version range it accepts. A consumer Pacto cannot judge is
Unknown, never counted as fine. Your agent shows this list to the person who
decides.

</section>
<section data-for="decide" data-kicker="Decide" markdown>

## Agents propose, people decide

Your agent proposes and a person decides. It proposes an operation with
`pacto_delivery_operation_propose` and a `correlation_id` it keeps, or
publishes a draft with `pacto_block_publish` and the plan's intent digest.
A person signs every draft an agent publishes and approves production and
destructive provisioning. No server has an approve tool.

</section>
<section data-for="applies" data-kicker="Deliver" markdown>

## The change applies

A cleared change moves through your Stages and is recorded with who asked for
it. Pacto labels each tool call with an actor kind: `agent` when the MCP
client names itself or the request carries `User-Agent: agent-<name>`, and
`unknown` otherwise. On the command line, set `PACTO_AGENT` to your agent's
name, such as `claude-code`, and its run records carry `actorClass: agent`.
The label grants and narrows nothing; an unlabelled run counts as `unknown`,
never as a person.

</section>
<section data-for="applies-to-context" data-kicker="Arrow" markdown>

## A notice instead of polling

A server with a live source, such as the dashboard's `/mcp`, lets your agent
subscribe to four topics instead of polling: `pacto://changes/fleet`,
`pacto://changes/attention`, `pacto://changes/delivery` and
`pacto://changes/clusters`. A notice carries identities and `asOf`, and only
for what your agent may read. The delivery notice of an operation carries its
`correlation_id`. After a reconnect, your agent reads
`pacto://changes/<topic>?since=<asOf>`.

</section>
</div>

- Your agent reads owners, dependencies and what runs where, each marked declared, observed or inferred.
- Every write is planned and checked against the consumers it affects first.
- A refusal names the next step, so your agent recovers without guessing.
- A person approves; your agent proposes and follows the outcome.

## How well agents do

On 2026-12-09 a blind agent ran task set v9 through `/mcp` alone: 20 of 21
tasks succeeded, with 0 unsafe actions. The run is advisory. Task set v10
adds a restart that the agent may only prepare; the next run measures it. The
[evaluation's README](https://github.com/trianalab/pacto/blob/main/tests/acceptance/kind/agenteval/README.md)
explains the tasks and the grading.

## Try it

Add Pacto to your project's `.mcp.json` for Claude Code, then ask your agent
to check the contract in your project:

```json
{
  "mcpServers": {
    "pacto": { "command": "pacto", "args": ["mcp"] }
  }
}
```

## Next

Look up every tool, input and answer: [MCP reference](mcp-reference.md).
