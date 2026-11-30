<script lang="ts">
  // #/build/environments (#600, M10): the environments in the promotion order your Stages declare, read-only from the
  // delivery read, each with the tier its name says. Editing ladders, grouping on Delivery and the signed history of what
  // Pacto writes arrive with the building-block system.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import Station from '../../kit/Station.svelte';
  import Arrives from './Arrives.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { CF_STEPS, type Envs } from '../../data/api/arrives.ts';

  let { envs = null }: { envs?: Envs } = $props();
  const spec = promptOf({ kind: 'environments', name: 'the promotion order', goal: 'Explain the promotion order of the environments', cmd: 'pacto delivery environments', mcp: 'pacto_delivery_environments', scope: 'read-only',
    steps: ['Read the environments and their Stages with pacto_delivery_environments.', 'Explain the order and where a change waits; change nothing.'] });
</script>

<Crumb parts={[['Your platform', '#/build'], ['Environments']]} /><PageHeader title="Environments" asOf={envs?.asOf || undefined}>{#snippet actions()}<AgentPrompt {spec} />{/snippet}</PageHeader>
<ol class="pipe" aria-label="Build steps">{#each CF_STEPS as s, i (s)}<li class={i === 1 ? 'cur' : i < 1 ? 'done' : ''}><span class="pn">{i < 1 ? '✓' : i + 1}</span>{s}</li>{/each}</ol>
<section class="card lm-card" id="ed-graph" aria-labelledby="edg-h"><div class="lm-top"><h2 id="edg-h" class="h4">Combined graph <span class="more">environments in promotion order</span></h2></div>
  {#if envs?.names.length}<div class="flow">{#each envs.names as e, i (e)}{#if i}<span class="arrow" aria-hidden="true"></span>{/if}<Station name={e} sub={envs.tiers[e] || 'tier unknown'} state="reference" />{/each}</div>
  {:else}<p class="more">{envs ? 'No environment declares a Stage yet.' : 'Pacto could not read the environments: unknown, not none.'}</p>{/if}
  {#if envs && envs.completeness !== 'complete'}<p class="more">Partial: an environment on a cluster Pacto did not read is unknown.</p>{/if}
</section>
<section class="sec" aria-labelledby="edl-h"><h2 id="edl-h" class="h4">Ladders</h2><Arrives a="ladders" /></section>
<section class="sec" aria-labelledby="ede-h"><h2 id="ede-h" class="h4">Environments</h2><p class="more">{envs ? plural(envs.names.length, 'environment') : 'Unknown: Pacto could not read the environments.'}</p>
  {#if envs?.names.length}<ul class="rows">{#each envs.names as e (e)}<li><span class="t1">{e}</span><span class="s">{envs.tiers[e] || 'tier unknown: the name does not say'}</span></li>{/each}</ul>{/if}</section>
<section class="sec" aria-labelledby="edh-h"><h2 id="edh-h" class="h4">History and what Pacto writes</h2><Arrives a="history" /></section>
