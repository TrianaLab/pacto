<script lang="ts">
  // The mockup's audSection(): an entity view's compact Audit log section about that object only, the newest five events
  // of get-audit filtered by object. The server answers within the viewer's view, so what a role may not read is not
  // here; a registry it cannot read makes the answer partial, never empty.
  import AudRow from './AudRow.svelte';
  import Cli from '../../kit/Cli.svelte';
  import ChainOne from './ChainOne.svelte';
  import { chainObjs } from './ops.ts';
  import { plural, withQ } from '../../kit/kit.ts';
  import type { AuditPage } from './ops.ts';
  let { page, objs, label = objs[0], home = '' }: { page: AuditPage | null; objs: string[]; label?: string; home?: string } = $props();
  const vis = $derived(page?.events ?? []);
  const n = $derived(page?.total ?? vis.length);
  const L = $derived(vis.slice(0, 5));
  const down = $derived((page?.registries ?? []).filter((r) => r.state === 'unknown').map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${label}${n > L.length ? `, newest ${L.length}` : ''}` : `about ${label}`);
  const cmd = $derived(`pacto fleet audit${objs.map((o) => ' --object ' + o).join('')}`);
</script>

<section class="sec aud-mini" aria-labelledby="audm-h" data-aud-ref={objs.join(',')} data-aud-cmd={cmd}><h2 class="h4" id="audm-h">Audit log <span class="more">{sub}</span></h2>
  {#if !page}<p class="more">Pacto could not read the Audit log, so events about {label} are unknown.</p>
  {:else if L.length}<ul class="aud-list aud-mrows">{#each L as e (e.digest)}<AudRow {e} c mini {home} />{/each}</ul>{@const c = chainObjs(page.events ?? [])[0]}{#if c?.subj.length}<div class="ch aud-mchain"><ChainOne mini filtered o={c} max={3} window={!!page.next} /></div>{/if}
  {:else}<p class="more">No event about {label} in the connected registries yet.</p>{/if}
  {#if page?.hidden}<p class="more aud-hid">{plural(page.hidden, 'event')} about {label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a href={withQ('#/audit', { obj: objs.join(',') })}>Open in Audit log</a></p><Cli s={cmd} mcp={`pacto_fleet_audit {object: ${JSON.stringify(objs)}}`} />
</section>
