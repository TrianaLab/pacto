<script lang="ts">
  // The mockup's openAgents: what an agent can do on this page through Pacto's MCP server. The page picks the tools for
  // its area; the server says which tools this version registers (/api/agent-tools), so the dialog lists only those.
  // Until the server answers, nothing is listed as available.
  import { api } from '../lib/api.ts';
  import Dialog from './Dialog.svelte';
  import AgentPrompt from './AgentPrompt.svelte';
  import type { AgentTool, PromptSpec } from './ui.svelte.ts';
  import { frame } from './data/frame.svelte.ts';
  import { LLMS_URL } from './kit/prompts.ts';
  let { tools, page }: { tools: AgentTool[]; page?: PromptSpec } = $props();
  // a host that serves no MCP endpoint (the offline demo) says so instead of offering a connection that cannot answer
  const served = $derived(frame.caps?.installation?.mcp?.served === true);
  let registered = $state<string[] | null>(null), failed = $state(false);
  api.agentTools().then((a) => { registered = a.tools ?? []; }, () => { failed = true; });
  const shown = $derived(registered ? tools.filter(([t]) => registered!.includes(t)) : []);
  const h1 = (document.querySelector('.view.on h1')?.textContent || 'this page').trim();
</script>

<Dialog label="Agents on this page" slide><h2 tabindex="-1">Agents on this page</h2><p class="more">{h1}: what an agent can do here through Pacto's MCP server. Same data and the same rules as this page.</p>
   <ul class="rows agt">{#each shown as [t, w, s] (t)}<li><span class="t1 mono">{t}</span><span class="r"><span class="tag {s.startsWith('authoring') ? 'acc' : ''}">{s}</span></span><span class="s">{w}</span></li>{/each}</ul>
   {#if failed}<p class="more">Pacto did not answer which tools it registers, so this page lists none; reload to try again.</p>{/if}
   <ul class="rows axn"><li><span class="s">Agents act under their own identity; Pacto records the agent as the actor.</span></li><li><span class="s">Approvals and signatures stay with a person; the agent gets a prompt to prepare them.</span></li><li><span class="s">Answers carry asOf and completeness and accept limit and cursor.</span></li><li><span class="s">Long operations return an operation id to follow with <span class="mono">pacto_fleet_get</span>.</span></li><li><span class="s">Hosted context: <a class="mono" href={LLMS_URL} target="_blank" rel="noopener">{LLMS_URL}</a></span></li>{#if !served}<li><span class="s">This Pacto serves no MCP endpoint, so an agent cannot connect to it; the demo runs offline in your browser. Connect your agent to a Pacto installation that serves one.</span></li>{/if}</ul>
   <div class="actions">{#if page}<AgentPrompt spec={page} />{/if}<button type="button" class="btn" data-connect="1">Connect an agent</button><button type="button" class="btn" data-dclose="1">Close</button></div></Dialog>
