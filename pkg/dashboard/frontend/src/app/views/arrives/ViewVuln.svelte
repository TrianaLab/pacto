<script lang="ts">
  // The mockup's viewVuln() (#600, M10): one advisory. Who it affects, where it runs, what to do and the gate into
  // production arrive with the security lens; until then the page names the advisory and says so.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Arrives from './Arrives.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  let { id }: { id: string } = $props();
  const VLENS = '#/?show=all&lens=security';
  const spec = $derived(promptOf({ kind: 'vulnerability', name: id, goal: `Find which services run an image that carries ${id}`, cmd: 'pacto fleet search', mcp: 'pacto_fleet_search', scope: 'read-only',
    steps: ['Search the fleet for the images and their owners.', 'Say plainly that Pacto does not match advisories to images yet: an image is unknown, never safe.'] }));
</script>

<Crumb parts={[['Security', VLENS], [id]]} /><div class="ph"><h1>{id}</h1><span class="ph-actions"><AgentPrompt {spec} /></span></div>
<Arrives a="security" /><p class="more"><a href={VLENS}>Show the Security lens</a></p>
