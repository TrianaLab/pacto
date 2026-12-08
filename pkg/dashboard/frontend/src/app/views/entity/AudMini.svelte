<script lang="ts">
  // The mockup's audSection(): an entity page's Audit log, the newest five events about the object (a team, domain or
  // cluster through its services). The server answers within the viewer's view, so what a role may not read is counted as
  // hidden; a registry that did not answer says its events are unknown, and a failed read is unknown, never empty.
  import Cli from '../../kit/Cli.svelte';
  import Fold from '../../kit/Fold.svelte';
  import AudRow from '../ops/AudRow.svelte';
  import ChainOne from '../ops/ChainOne.svelte';
  import { chainObjs } from '../ops/ops.ts';
  import { plural, withQ } from '../../kit/kit.ts';
  import type { Aud } from '../../data/api/entity.ts';
  // fold: in a zoom card the section folds, so the card keeps its size until the reader opens it (the mockup's fold: true)
  let { aud, ref, fold = false }: { aud: Aud; ref: string; fold?: boolean } = $props();
  const vis = $derived(aud.page?.events ?? []);
  const n = $derived(aud.page?.total ?? vis.length);
  const L = $derived(vis.slice(0, 5));
  const down = $derived((aud.page?.registries ?? []).filter((r) => r.state === 'unknown').map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${aud.label}${L.length && n > L.length ? `, newest ${L.length}` : ''}` : `about ${aud.label}`);
  const cmd = $derived(`pacto fleet audit --object ${ref}`);
  const href = $derived(withQ('#/audit', { obj: aud.objs.join(','), q: aud.match ?? '' }));
</script>

{#snippet body()}
  {#if !aud.page}<p class="more">Pacto could not read the Audit log, so events about {aud.label} are unknown.</p>
  {:else if L.length}<ul class="aud-list aud-mrows">{#each L as e (e.digest)}<AudRow {e} c mini />{/each}</ul>{@const c = chainObjs(aud.page.events ?? [])[0]}{#if c?.subj.length}<div class="ch aud-mchain"><ChainOne mini filtered o={c} max={3} window={!!aud.page.next} /></div>{/if}
  {:else}<p class="more">No event about {aud.label} in the connected registries yet.</p>{/if}
  {#if aud.page?.hidden}<p class="more aud-hid">{plural(aud.page.hidden, 'event')} about {aud.label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a {href}>Open in Audit log</a></p><Cli s={cmd} mcp={`pacto_fleet_audit {object: "${ref}"}`} />
{/snippet}
{#if fold}<section class="aud-mini aud-fold" aria-label="Audit log" data-aud-ref={ref} data-aud-cmd={cmd}><Fold title="Audit log" summary={sub}>{@render body()}</Fold></section>
{:else}<section class="sec aud-mini" aria-labelledby="audm-h" data-aud-ref={ref} data-aud-cmd={cmd}><h2 class="h4" id="audm-h">Audit log <span class="more">{sub}</span></h2>
{@render body()}</section>{/if}
