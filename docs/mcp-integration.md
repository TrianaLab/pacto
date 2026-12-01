# Connect an agent

Connect your AI agent, such as Claude, Cursor or Copilot, and it writes and
checks contracts, answers who owns a service and what runs where and names
the consumers a change breaks.

Your agent runs Pacto beside it on your machine, or reaches an installed Pacto
over HTTP. Either way it gets the same answers and the same limits as a person,
and every tool is listed in the [MCP reference](mcp-reference.md).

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

- Over stdio, your agent starts `pacto mcp` itself on your machine.
- An installed Pacto serves MCP at `/mcp`, and every request carries a token.
- The agent's first call can be `pacto_capabilities`, which lists what the server serves and who the caller is.
- An agent never approves a change: no server has an approve tool.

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
`pacto-operator-delivery-agent`, with a token minted for both audiences:

```bash
kubectl create clusterrolebinding my-agent-delivery \
  --clusterrole=pacto-operator-delivery-agent --serviceaccount=agents:my-agent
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
| `pacto_block_list`, `pacto_block_get`, `pacto_block_check`, `pacto_block_test`, `pacto_block_plan`, `pacto_block_publish` | every mode but `--root`; over HTTP `pacto_block_plan` drafts only a new contract and `pacto_block_publish` is absent | Read, plan and write blocks. `pacto_block_plan` with start `scratch` and a `dir` does what `pacto init` does for a folder (see [What pacto init reads](contract-reference/index.md#pactify)) |
| `pacto_check` | every mode but `--root`, over stdio only | Read |
| `pacto_schema` | every mode but `--root` | Read |
| `pacto_capabilities` | every mode but `--root` | Read: what this server serves and who the caller is |
| `pacto_fleet_search`, `pacto_fleet_get`, `pacto_fleet_graph`, `pacto_fleet_status`, `pacto_fleet_explain`, `pacto_fleet_entities`, `pacto_fleet_entity`, `pacto_fleet_attention`, `pacto_fleet_neighborhood`, `pacto_fleet_map`, `pacto_fleet_versions`, `pacto_fleet_revision_document`, `pacto_fleet_overview`, `pacto_impact`, `pacto_stats` | `--fleet` (`pacto_stats` over HTTP only with `--stats-read-registry`) | Read |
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
the answer says `partial`, and "not found" then means "not known". In delivery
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

## Try it

Add Pacto to your project's `.mcp.json` for Claude Code, then ask your agent to check a contract:

```json
{
  "mcpServers": {
    "pacto": { "command": "pacto", "args": ["mcp"] }
  }
}
```

## Next

Look up every tool, input and answer: [MCP reference](mcp-reference.md).
