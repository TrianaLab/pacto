<script lang="ts">
  // Where an offering is available (#600 M15l D10): one chip per environment of the platform map, toggled in the shared
  // platform map draft the Build map edits (edAvail), so the offering page, the create flow's step 3 and the Build map
  // change the same draft and Build > Environments reviews and publishes it once. An environment whose offerings Pacto
  // could not read is unknown and cannot be changed here: adding one would drop the offerings Pacto could not see.
  import { edAvail, edDiff, edLoad, edSave, slugName, type EdDraft, type PlatformMap } from '../../data/api/arrives.ts';
  let { name, map }: { name: string; map: PlatformMap } = $props();
  let d = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map) d = edLoad(map); });
  const have = (id: string, n: string): string[] | null => d?.avail?.[id] ?? map?.avail?.[slugName(n)] ?? null;
  const drafted = $derived(map && d ? edDiff(map, d).length : 0);
  function toggle(id: string, n: string, on: boolean) {
    if (!map || !d) return;
    const x = $state.snapshot(d) as EdDraft;
    if (edAvail(x, id, have(id, n), name, on)) { d = x; edSave(x); }
  }
</script>

{#if !map}<p class="more">Pacto could not read the platform map, so where {name} is available is unknown.</p>
{:else}<ul class="pe-chips" aria-label="Where {name} is available">{#each map.rungs as r (r.id)}{@const h = have(r.id, r.name)}{@const on = !!h?.includes(name)}<li class="pe-chip"><button type="button" class="apv" data-avail-on="{r.id}" aria-pressed={on} disabled={!h} title={h ? undefined : `Which offerings ${r.name} has is unknown: adding one would drop the ones Pacto could not see`} onclick={() => toggle(r.id, r.name, !on)}>{on ? '✓ ' : ''}{r.name}</button></li>{:else}<li class="more">The platform map has no environment yet.</li>{/each}</ul>
  <p class="more">{drafted ? 'In your platform map draft.' : 'Pick the environments where teams can use it.'} <a href="#/build/environments?step=3" data-avail-review="1">Review and publish the platform map</a></p>{/if}
