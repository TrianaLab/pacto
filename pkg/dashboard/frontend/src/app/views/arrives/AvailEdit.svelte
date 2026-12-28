<script lang="ts">
  // Where an offering is available (#600 M15l D10): one chip per environment of the platform map, toggled in the shared
  // platform map draft the Build map edits (edAvail), so the offering page, the create flow's step 3 and the Build map
  // change the same draft and the Build unsaved changes bar reviews and publishes it once. An environment whose offerings Pacto
  // could not read is unknown and cannot be changed here: adding one would drop the offerings Pacto could not see. What an
  // environment offers is read as the Build map reads it (availIn: the draft, the platform map, else the catalog's facts),
  // so a chip the Build map can change is never disabled here (#600 M15p). cat: the host's catalog, else read here.
  import { mapPlan, availPlan, mapCount } from '../../data/builder/mapReview.ts';
  import { availDraft } from '../../data/builder/avail.ts';
  import { edAvail, edLoad, edSave, availIn, type EdDraft, type PlatformMap } from '../../data/builder/reads.ts';
  import { catalogWithFacts, type Catalog } from '../../data/builder/reads.ts';
  import Act from '../../kit/Act.svelte';
  import { andList } from '../../kit/kit.ts';
  import { PLATFORM_REF } from '../../kit/acting.ts';
  // picked: the environments the draft makes it available in, by name, so the page that collects it (the create flow) says
  // them in its summary and its review, with where they are kept (R5-03, RC64)
  // edits (R7-09, RC46): a host that sends the availability in its own Review (the create flow) binds it: the edits stay in
  // the host's draft, by environment id, and the shared platform map draft is never touched, so a send takes them along
  let { name, map, cat = undefined, picked = $bindable([]), edits = $bindable(undefined), own = false }: { name: string; map: PlatformMap; cat?: Catalog | null; picked?: string[]; edits?: Record<string, string[]>; own?: boolean } = $props();
  let read = $state<Catalog | null>();
  $effect(() => { if (cat === undefined) void catalogWithFacts().then((c) => (read = c), () => (read = null)); });
  const C = $derived(cat === undefined ? read ?? null : cat);
  let d = $state<EdDraft | null>(null);
  $effect.pre(() => { if (map) d = own ? availDraft(map, edits) : edLoad(map); });
  const have = (id: string, n: string): string[] | null => availIn(d, map, C, { id, name: n });
  // R11-07 (RC46): the map's one planned change (mapPlan), as the unsaved bar counts it
  const drafted = $derived(map && d ? mapCount(own ? availPlan(map, edits) : mapPlan(map, d)).objects : 0);
  $effect(() => { const on = (map?.rungs ?? []).filter((r) => !!have(r.id, r.name)?.includes(name)).map((r) => r.name); if (on.join() !== picked.join()) picked = on; });
  function toggle(id: string, n: string, on: boolean) {
    if (!map || !d) return;
    const x = $state.snapshot(d) as EdDraft;
    if (!edAvail(x, id, have(id, n), name, on)) return;
    d = x;
    if (own) edits = x.avail; else edSave(x);
  }
  const uid = $props.id();
</script>

{#if !map}<p class="more">Pacto could not read the platform map, so where {name} is available is unknown.</p>
{:else}<ul class="pe-chips" aria-label="Where {name} is available">{#each map.rungs as r (r.id)}{@const h = have(r.id, r.name)}{@const on = !!h?.includes(name)}<li class="pe-chip"><button type="button" class="apv" data-avail-on="{r.id}" aria-pressed={on} disabled={!h} aria-describedby={h ? undefined : `${uid}-why`} onclick={() => toggle(r.id, r.name, !on)}>{on ? '✓ ' : ''}{r.name}</button></li>{:else}<li class="more">The platform map has no environment yet.</li>{/each}</ul>
  <!-- R8-16: the reason a chip cannot be changed sits beside the chips, never in a hover tooltip alone -->
  {@const unknown = map.rungs.filter((r) => !have(r.id, r.name)).map((r) => r.name)}{#if unknown.length}<p class="more" id="{uid}-why" data-avail-why>{unknown.join(', ')}: which offerings {unknown.length === 1 ? 'it has' : 'they have'} is unknown, so {unknown.length === 1 ? 'it' : 'they'} cannot be changed here (adding one would drop the ones Pacto could not see). A person on team platform lists {unknown.length === 1 ? 'its' : 'their'} offerings in the platform map first.</p>{/if}
  <!-- R11-36: the line names the picked environments and what the Review does with them, never a done state -->
  {#if own}<p class="more" data-map-pending={drafted} data-avail-said>{drafted && picked.length ? `Teams can use ${name} in ${andList(picked)}: this Review sends it with the offering.` : 'Pick the environments where teams can use it.'}</p>
  {:else}<p class="more" data-map-pending={drafted}>{drafted ? 'In your platform map draft.' : 'Pick the environments where teams can use it.'} <Act action={{ ref: PLATFORM_REF, verb: 'publish', what: 'the platform map' }} href="#/build/path" data-avail-review="1">Review and publish the platform map</Act></p>{/if}{/if}
