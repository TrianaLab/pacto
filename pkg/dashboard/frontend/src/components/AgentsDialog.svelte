<script>
  // "Agents on this page" (#600 P37a, the approved mockup's Agents button): what an agent
  // can do on the page the reader is on, through Pacto's MCP server, with the same data
  // and rules, then the page's agent prompt and Connect an agent. The tool and command
  // are the route registry's own (views.yaml cli and mcp), so this list never drifts from
  // the inventory. Loaded on first open, outside the first download.
  import { ROUTE_REGISTRY } from '../lib/routes.ts';
  import AgentPrompt from './AgentPrompt.svelte';
  import ConnectAgent from './ConnectAgent.svelte';
  import Drawer from './Drawer.svelte';

  let { open = false, onClose = () => {}, view = 'fleet-overview', mcp = undefined } = $props();

  const info = $derived(ROUTE_REGISTRY[view] ?? ROUTE_REGISTRY['fleet-overview']);
  // The page's own title, as the reader sees it; read when the drawer opens.
  const page = $derived(open ? (document.querySelector('main h1')?.textContent ?? '').trim() || info.title : info.title);
</script>

<Drawer {open} title="Agents on this page" {onClose} testid="agents-dialog">
  <p class="t-meta">{page}: what an agent can do here through Pacto's MCP server. Same data and the same rules as this page.</p>
  {#if info.mcp}
    <ul class="ag-tools">
      <li><code>{info.mcp}</code> <span class="t-meta">read-only</span>{#if info.cli} <span class="t-meta">· terminal: <code>pacto {info.cli}</code></span>{/if}</li>
    </ul>
  {:else}
    <p class="t-meta">This page has no agent tool of its own yet.</p>
  {/if}
  <ul class="ag-rules t-meta">
    <li>Agents act under their own identity; Pacto records the agent as the actor.</li>
    <li>Approvals and signatures stay with a person; the agent gets a prompt to prepare them.</li>
    <li>Answers carry asOf and completeness and accept limit and cursor.</li>
  </ul>
  <p><AgentPrompt goal={`Read what the Pacto page "${page}" shows and tell me what needs a person`} cli={info.cli ? `pacto ${info.cli}` : ''} tool={info.mcp ?? ''} /></p>
  <ConnectAgent {mcp} />
</Drawer>

<style>
  .ag-tools, .ag-rules { margin: 0; padding-inline-start: var(--sp-5); display: grid; gap: var(--sp-1); }
  .ag-tools li, .ag-rules li { overflow-wrap: anywhere; }
</style>
