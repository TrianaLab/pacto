<script lang="ts">
  // The mockup's viewBuild() (#600, M10): Your platform, the builder. Visual draws the platform map read-only from what the
  // API answers (the environments in promotion order and the offerings teams request); Code mode shows the draft
  // declarations. The block palette, drag and publish are writes and arrive with the building-block system.
  import PageHeader from '../../PageHeader.svelte';
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Station from '../../kit/Station.svelte';
  import Arrives from './Arrives.svelte';
  import AgentLine from './AgentLine.svelte';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import type { Route } from '../../router.ts';
  import type { Envs, Offerings } from '../../data/api/arrives.ts';

  let { route, envs = null, offerings = null }: { route: Route; envs?: Envs; offerings?: Offerings } = $props();
  const code = $derived(route.query.get('mode') === 'code');
  const n = $derived([envs ? plural(envs.names.length, 'environment') : 'environments unknown', offerings ? plural(offerings.count, 'offering') : 'offerings unknown'].join(' · '));
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Propose which block to build first for the platform', cmd: 'pacto block list', mcp: 'pacto_block_get, pacto_delivery_environments and pacto_fleet_entities', scope: 'read-only',
    steps: ['List the blocks the registry holds with pacto block list.', 'Read the environments and the offerings teams request.', 'Propose which block to build first and why; change nothing.'] });
  const go = (mode: string) => (location.hash = withQ(pathOf(), { mode }));
</script>

<PageHeader title="Your platform" {n}>
  {#snippet actions()}<span class="seg vc-switch" role="group" aria-label="Builder view, Alt+C switches" title="Alt+C switches"><button type="button" data-vc="visual" aria-pressed={!code} onclick={() => go('')}>Visual</button><button type="button" data-vc="code" aria-pressed={code} onclick={() => go('code')}><span aria-hidden="true">{'{ }'}</span> Code</button></span><AgentPrompt {spec} />{/snippet}
</PageHeader>
<p class="purpose">Where platform engineers create and arrange every kind: offerings, golden paths, environments, ladders and gates. Stations are environments, lines are ladders; drag an offering onto a station to make it available there.</p>
<div class="cvb" id="cvb">
  <aside class="cv-pal" aria-labelledby="cvp-h"><h2 id="cvp-h" class="h4">Blocks</h2><Arrives a="blocks" /></aside>
  {#if code}
    <section class="cv-main cv-codem" aria-labelledby="cvc-h"><h2 id="cvc-h" class="h4">Draft declarations <span class="more">edit them here; the map follows</span></h2><Arrives a="draft" /></section>
  {:else}
    <section class="cv-main" aria-labelledby="cvd-h"><div class="mt-top"><h2 id="cvd-h" class="visually-hidden">Platform map</h2></div>
      {#if envs?.names.length}<div class="flow">{#each envs.names as e, i (e)}{#if i}<span class="arrow" aria-hidden="true"></span>{/if}<Station name={e} sub={envs.tiers[e] || 'tier unknown'} state="reference" />{/each}</div>
      {:else}<p class="more">{envs ? 'No environment declares a Stage yet.' : 'Pacto could not read the environments: unknown, not none.'}</p>{/if}
      {#if offerings?.items.length}<h3 class="h4">Offerings <span class="more">{plural(offerings.count, 'offering')}</span></h3><ul class="rows">{#each offerings.items as o (o.href)}<li><a class="t1" href={o.href}>{o.name}</a></li>{/each}</ul>
      {:else}<p class="more">{offerings ? 'No offering is published yet.' : 'Pacto could not read the offerings: unknown, not none.'}</p>{/if}
      <Arrives a="draft" />
    </section>
  {/if}
</div>
<AgentLine tools={['pacto_block_get', 'pacto_delivery_environments', 'pacto_fleet_entities']} note="reads the same platform over MCP" />
<p class="more bk-how">How it works: <a href="#/build/registry">where your platform lives, from GitOps to OCIOps</a> · <a href="#/welcome">everything Pacto found</a></p>
