<script lang="ts">
  // The mockup's envGrid(): an environment's targets grouped by the org's label, with a find box that filters in place.
  import EnvChip from './EnvChip.svelte';
  import { targetGroups } from './delivery.ts';
  import type { Target } from '../../data/api/delivery.ts';
  // own: the caller grouped the targets itself (the temporary environments by expiry), so the reader's grouping never folds them
  let { id, envs, env = null, own = false }: { id: string; envs: Target[]; env?: { name: string; prov: string } | null; own?: boolean } = $props();
  let s = $state('');
  const byOwn = (ts: Target[]) => { const m = new Map<string, Target[]>(); for (const e of ts) (m.get(e.group) || m.set(e.group, []).get(e.group)!).push(e); return [...m]; };
  const groups = $derived((own ? byOwn(envs) : targetGroups(envs)).map(([g, l]) => [g, l.filter((e) => !s || e.name.includes(s.trim().toLowerCase()))] as const));
</script>

<input class="tsearch envf" type="search" data-envf={id} placeholder="Find among {envs.length}" aria-label="Find a target or environment in {id}" bind:value={s}>{#each groups as [g, l] (g)}<div class="envg" hidden={!l.length}><h4>{g} <span class="more">{l.length}</span></h4><div class="envcs">{#each l as e (e.name)}<EnvChip {e} rid={id} {env} />{/each}</div></div>{/each}
