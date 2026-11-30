<script lang="ts">
  // The mockup's viewRepo() (#600, M10): one source repository. What it publishes, its CI runs and badges arrive with
  // the repository catalog; until then the page names the repository and says so.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Arrives from './Arrives.svelte';
  import { promptOf } from '../../kit/prompts.ts';
  let { path }: { path: string } = $props();
  const name = $derived(path.split('/').slice(-1)[0] || path);
  const spec = $derived(promptOf({ kind: 'repository', name: path, goal: `Find the services whose contract comes from ${path}`, cmd: 'pacto fleet search', mcp: 'pacto_fleet_search', scope: 'read-only',
    steps: ['Search the fleet for services whose contract names this repository.', 'List them with their owners; change nothing.'] }));
</script>

<Crumb parts={[['Repositories', '#/?fold=repos'], [name]]} /><div class="ph"><h1>{name}</h1><span class="asof mono">{path}</span><span class="ph-actions"><AgentPrompt {spec} /></span></div>
<Arrives a="repositories" />
