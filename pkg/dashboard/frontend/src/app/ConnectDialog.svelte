<script lang="ts">
  // openConnect: connect an agent once; the optional ?scope= only narrows the agent's agent access.
  import Dialog from './Dialog.svelte';
  import { copyText } from './ui.svelte.ts';
  import { connJSON } from './kit/prompts.ts';
  import { frame } from './data/frame.svelte.ts';
  import { AGENT_LEVELS } from './kit/vocab.ts';
  // a host that serves no MCP endpoint (the browser demo) says so where the endpoint would be, with where one is served
  const mcp = $derived(frame.caps?.installation?.mcp);
  let { origin = location.origin }: { origin?: string } = $props();
  let scope = $state('');
  const json = $derived(connJSON(scope, origin));
  const SCOPES: [string, string][] = [['', 'As granted'], ['read-only', AGENT_LEVELS.read[0]], ['authoring', AGENT_LEVELS.propose[0]]];
</script>

<Dialog label="Connect an agent to Pacto" slide><div id="cn-body"><h2 tabindex="-1">Connect an agent to Pacto</h2><p class="more">Do this once per agent. After that, every Agent prompt in the dashboard pastes straight into it.</p>
    <div class="ap-cl"><span class="k" id="cn-sc-k">Narrow this connection</span><span class="seg" role="group" aria-labelledby="cn-sc-k">{#each SCOPES as [v, l] (v)}<button type="button" data-cnscope={v} aria-pressed={scope === v} onclick={() => (scope = v)}>{l}</button>{/each}</span><span class="more">{!scope ? 'Whatever the agent\'s agent access allows.' : scope === 'read-only' ? 'Narrows to fleet reads, impact and check; nothing is written.' : 'Narrows to drafts and contract edits; signing and approvals stay with a person.'} The optional <span class="mono">?scope=</span> only narrows its agent access: it grants nothing.</span></div>
    <p class="callout info" data-cn-grant>What an agent may do is granted in Settings, Agents. <a class="btn sm" href="#/settings/agents" data-dclose="1">Grant agent access</a></p>
    <h3 class="h4">1. Add it to your MCP client</h3>{#if mcp && !mcp.served}<p class="callout warn" role="note">{mcp.source}</p>{/if}<pre class="code" id="cn-json">{json}</pre><div class="actions"><button type="button" class="btn sm" data-cncopy="json" onclick={() => copyText(json, 'Configuration copied')}>Copy the JSON</button></div>
    <p class="more cn-op"><b>Operate through Pacto; use the cluster directly only under emergency access.</b></p>
    <p class="callout info">The agent signs in with its own identity through the installation's sign-in. No token or secret is included, and Pacto records the agent as the actor.</p>
    <p class="more">The platform builder tools (<span class="mono">pacto_block_list</span>, <span class="mono">pacto_block_plan</span>, <span class="mono">pacto_block_publish</span>) need agent access that proposes changes; publishing a gate still needs a person to approve.</p>
    <p class="more"><b>2. Test the connection:</b> ask your agent to call <span class="mono">pacto_fleet_attention</span>. It should answer with the source count and an asOf time.</p>
    <div class="actions"><button type="button" class="btn" data-dclose="1">Close</button></div></div></Dialog>
