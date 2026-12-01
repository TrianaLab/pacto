<script lang="ts">
  // #/build/environments, the mockup's viewLadderEditor() (#600, M10b): the combined graph of every ladder through the
  // environments, then one card per ladder (its path and the gates on each step) and one per environment (the ladders
  // through it and its targets), all from the environments read. The kernel plans ladders with the declarative platform
  // update: until then the path controls are disabled with that reason, never hidden.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import MetroCore from '../delivery/MetroCore.svelte';
  import Arrives from './Arrives.svelte';
  import { plural } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { mFocus } from '../delivery/delivery.ts';
  import { CF_STEPS, ARRIVES, mapYaml, type PlatformMap } from '../../data/api/arrives.ts';
  import type { Ladder, Rung } from '../../data/api/delivery.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null }: { route: Route; map?: PlatformMap } = $props();
  const F = $derived(mFocus(route.query.get('focus') || ''));
  const nm = (id: string) => map?.rungs.find((r) => r.id === id)?.name ?? id;
  const ladIn = (r: Rung) => map?.ladders.filter((l) => l.path.includes(r.id)) ?? [];
  const why = ARRIVES.ladders.text;
  const spec = promptOf({ kind: 'ladder', name: 'the ladders', goal: 'Propose a change to the ladders and the environments they pass through', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan {kind: ladder} and fix every refusal code.', 'A person publishes; a second person approves a sensitive change.'] });
</script>

<Crumb parts={[['Your platform', '#/build'], ['Environments']]} />
<div class="ph"><h1>Environments</h1><span class="asof">{map ? `${plural(map.ladders.length, 'ladder')} · ${plural(map.rungs.length, 'environment')}` : 'Ladders unknown'}</span><span class="ph-actions"><AgentPrompt {spec} />{#if map}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code: { title: 'platform-map', ref: 'pacto block plan ladder/platform-map', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan', files: [{ name: 'platform-map.yaml', kind: 'declarations, read-only until ladders are planned', text: mapYaml(map!) }] } })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}</span></div>
<ol class="pipe" aria-label="Build steps">{#each CF_STEPS as s, i (s)}<li class={i === 1 ? 'cur' : i < 1 ? 'done' : ''}><span class="pn">{i < 1 ? '✓' : i + 1}</span>{s}</li>{/each}</ol>
<p class="purpose">Environments, the ladders through them and who follows each.</p>
{#if !map}<div class="empty"><b>Pacto could not read the environments</b>The ladders and environments are unknown, not none.</div>
{:else}
  {#if map.ladders.length}
    <section class="card lm-card" id="ed-graph" aria-labelledby="edg-h"><div class="lm-top"><h2 id="edg-h" class="h4">Combined graph <span class="more">{plural(map.ladders.length, 'ladder')} · {plural(map.rungs.length, 'environment')}</span></h2></div>
      {#snippet station(r: Rung, ls: Ladder[])}<button type="button" class="mt-sb" data-mst={r.id}><b>{r.name}</b><span class="more">{plural(ls.length, 'ladder')}</span></button>{/snippet}
      {#snippet marker(l: Ladder, k: number, a: string, b: string, pos: string)}{@const gs = l.gates[`${a}>${b}`] ?? []}{#if gs.length}<span class="mt-gate l{k % 6}" style={pos} title="{l.name}: {gs.map((g) => g.label).join(', ')}"><span aria-hidden="true">◆{gs.length > 1 ? gs.length : ''}</span><span class="visually-hidden">Gates on {l.name}, {a} to {b}: {gs.map((g) => g.label).join(', ')}</span></span>{/if}{/snippet}
      {#snippet card(f: NonNullable<typeof F>)}<h3 class="h4 mt-ch" id="mtc-h" tabindex="-1">{f.env ? nm(f.env) : map!.ladders.find((l) => l.id === f.ladder)?.name ?? f.raw}</h3>{/snippet}
      <MetroCore G={{ rungs: map.rungs, lads: map.ladders }} {F} mode="edit" root="All environments" {station} {marker} {card} listMeta={(r, ls) => ls.map((l) => l.name).join(', ') || 'no ladder'} />
    </section>
    <section class="sec" id="ed-ladders" aria-labelledby="edl-h"><h2 id="edl-h" class="h4">Ladders</h2><div class="ed-grid">{#each map.ladders as l (l.id)}
      <section class="card ed-l" data-edl={l.id} aria-label="Ladder {l.name}"><h3 class="lm-nh" id="edl-{l.id}">{l.name}</h3>
        <div class="fld"><span id="edp-{l.id}">Path</span><ol class="ed-path" aria-labelledby="edp-{l.id}">{#each l.path as id, i (id)}<li class="ed-chip"><b>{nm(id)}</b><span class="ed-cb"><button type="button" class="icon-btn" aria-label="Move {nm(id)} earlier" disabled title={why}>←</button><button type="button" class="icon-btn" aria-label="Move {nm(id)} later" disabled title={why}>→</button></span>{#if i}{@const gs = l.gates[`${l.path[i - 1]}>${id}`] ?? []}{#if gs.length}<span class="more">◆ {gs.map((g) => g.type).join(', ')}</span>{/if}{/if}</li>{/each}</ol></div>
        <p class="ed-pv"><b>{plural(l.services, 'service')}</b> <span class="more">follow it · {l.provenance}{l.source ? ` from ${l.source}` : ''}</span></p>
      </section>{/each}</div><Arrives a="ladders" /></section>
  {/if}
  <section class="sec" id="ed-order" aria-labelledby="ede-h"><h2 id="ede-h" class="h4">Environments</h2>{#if map.rungs.length}<div class="ed-grid">{#each map.rungs as r (r.id)}
    <section class="card lm-n ed-n" data-edk={r.id} aria-label="Environment {r.name}"><h3 class="lm-nh" id="ed-{r.id}">{r.name}{#if r.source === 'inferred'} <span class="tag dash">inferred</span>{/if}</h3>
      <p class="ed-pv">{plural(r.envs.length, 'target')}{r.envs.length ? `: ${r.envs.slice(0, 3).map((e) => e.name).join(', ')}${r.envs.length > 3 ? ' …' : ''}` : ''}</p>
      <p class="more">{ladIn(r).length ? `On ${ladIn(r).map((l) => l.name).join(', ')}` : 'On no ladder'}</p>
    </section>{/each}</div>{:else}<p class="more">No environment declares a Stage yet.</p>{/if}
    {#if map.completeness !== 'complete'}<p class="more">Partial: an environment on a cluster Pacto did not read is unknown.</p>{/if}</section>
{/if}
<section class="sec" aria-labelledby="edh-h"><h2 id="edh-h" class="h4">History and what Pacto writes</h2><Arrives a="history" /></section>
