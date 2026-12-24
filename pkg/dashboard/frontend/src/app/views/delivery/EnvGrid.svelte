<script lang="ts">
  import { heldFigure } from '../../data/facts.registry.ts';
  // envGrid(): an environment's targets grouped by the org's label, with a find box that filters in place.
  import EnvChip from './EnvChip.svelte';
  import { targetGroups } from './delivery.ts';
  import type { Target } from '../../data/api/delivery.ts';
  // own: the caller grouped the targets itself (the temporary environments by expiry), so the reader's grouping never folds them
  let { id, envs, env = null, own = false }: { id: string; envs: Target[]; env?: { name: string; prov: string } | null; own?: boolean } = $props();
  let s = $state('');
  const byOwn = (ts: Target[]) => { const m = new Map<string, Target[]>(); for (const e of ts) (m.get(e.group) || m.set(e.group, []).get(e.group)!).push(e); return [...m]; };
  // the find box hides what does not match: every chip stays in the page, so a control in it keeps its place
  const hit = (e: Target) => !s.trim() || e.name.includes(s.trim().toLowerCase());
  const groups = $derived(own ? byOwn(envs) : targetGroups(envs));
</script>

<input class="tsearch envf" type="search" data-envf={id} placeholder="Find among {heldFigure('environment.targetsFound', envs).total}" aria-label="Find a target or environment in {id}" bind:value={s}>{#each groups as [g, l] (g)}<div class="envg" hidden={!l.some(hit)}><h4>{g} <span class="more">{heldFigure('environment.targetsFound', l).total}</span></h4><div class="envcs">{#each l as e (e.name)}<EnvChip {e} rid={id} {env} hide={!hit(e)} />{/each}</div></div>{/each}
