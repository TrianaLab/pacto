<script lang="ts">
  // The mockup's openAgents: what an agent can do on this page through Pacto's MCP server. The tools come from the page
  // (registered MCP tools only); the dialog never lists a tool of its own.
  import Dialog from './Dialog.svelte';
  import AgentPrompt from './AgentPrompt.svelte';
  import type { AgentTool, PromptSpec } from './ui.svelte.ts';
  let { tools, page }: { tools: AgentTool[]; page?: PromptSpec } = $props();
  // the agent context is the docs site's llms.txt (pacto skills prints the same text); a dashboard host serves none
  const LLMS = 'https://pacto.run/latest/llms.txt';
  const h1 = (document.querySelector('.view.on h1')?.textContent || 'this page').trim();
</script>

<Dialog label="Agents on this page" slide><h2 tabindex="-1">Agents on this page</h2><p class="more">{h1}: what an agent can do here through Pacto's MCP server. Same data and the same rules as this page.</p>
   <ul class="rows agt">{#each tools as [t, w, s] (t)}<li><span class="t1 mono">{t}</span><span class="r"><span class="tag {s.startsWith('authoring') ? 'acc' : ''}">{s}</span></span><span class="s">{w}</span></li>{/each}</ul>
   <ul class="rows axn"><li><span class="s">Agents act under their own identity; Pacto records the agent as the actor.</span></li><li><span class="s">Approvals and signatures stay with a person; the agent gets a prompt to prepare them.</span></li><li><span class="s">Answers carry asOf and completeness and accept limit and cursor.</span></li><li><span class="s">Long operations return an operation id to follow with <span class="mono">pacto_fleet_get</span>.</span></li><li><span class="s">Hosted context: <a class="mono" href={LLMS} target="_blank" rel="noopener">{LLMS}</a></span></li></ul>
   <div class="actions">{#if page}<AgentPrompt spec={page} />{/if}<button type="button" class="btn" data-connect="1">Connect an agent</button><button type="button" class="btn" data-dclose="1">Close</button></div></Dialog>
