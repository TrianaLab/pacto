<script lang="ts">
  // The mockup's audSection(): a catalog page's compact Audit log section about its objects only, the newest five events
  // of get-audit filtered by object. The server answers within the viewer's view, so what a role may not read is a hidden
  // count; a registry it cannot read makes the answer partial, and an answer Pacto could not read says unknown, never none.
  // ponytail: a private copy of the ops area's AudSection (phase M9) while both areas port in sibling worktrees.
  import Cli from '../../kit/Cli.svelte';
  import ChainOne from '../ops/ChainOne.svelte';
  import { chainObjs } from '../ops/ops.ts';
  import Sw from '../../kit/Sw.svelte';
  import { plural, withQ } from '../../kit/kit.ts';
  import { audWhen, actorShort, onBehalf, kindWord, audObjHref, audSigOf } from './aud.ts';
  import type { AuditPage } from '../../../lib/api.ts';
  let { page, objs, label = objs[0], ref }: { page: AuditPage | null; objs: string[]; label?: string; ref: string } = $props();
  const L = $derived((page?.events ?? []).slice(0, 5));
  const n = $derived(page?.total ?? L.length);
  const down = $derived((page?.registries ?? []).filter((r) => r.state === 'unknown').map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${label}${n > L.length ? `, newest ${L.length}` : ''}` : `about ${label}`);
  const cmd = $derived(`pacto fleet audit --object ${ref}`);
  // the object's page, unless it is this page: then the event itself in the Audit log (never a link to the page it is on)
  const objHref = (e: NonNullable<AuditPage['events']>[number]) => { const h = audObjHref(e); return h.split('?')[0] === location.hash.split('?')[0] ? withQ('#/audit', { focus: e.digest }) : h; };
</script>

<section class="sec aud-mini" aria-labelledby="audm-h" data-aud-ref={ref} data-aud-cmd={cmd}><h2 class="h4" id="audm-h">Audit log <span class="more">{sub}</span></h2>
  {#if !page}<p class="more">Pacto could not read the Audit log, so events about {label} are unknown.</p>
  {:else if L.length}<ul class="aud-list aud-mrows">{#each L as e (e.digest)}{@const sig = audSigOf(e)}{@const ver = e.tags?.[0] ?? ''}<li class="aud-e" data-aev={e.digest}><span class="aud-w mono">{audWhen(e.time)}</span><span class="aud-a"><span class="aud-l1"><b>{actorShort(e.actor)}</b>{#if onBehalf(e.actor)}{' '}<span class="more">on behalf of {onBehalf(e.actor)}</span>{/if} <span class="tag">{e.action || 'stored'}</span> <a href={objHref(e)}>{e.object || e.repository}{ver ? '@' + ver : ''}</a></span><span class="more">{kindWord(e.kind)} · {e.registry}/{e.repository}</span></span><span class="aud-s"><Sw status={sig[0]} word={sig[1]} /></span></li>{/each}</ul>{@const c = chainObjs(page.events ?? [])[0]}{#if c?.subj.length}<div class="ch aud-mchain"><ChainOne mini filtered o={c} max={3} window={!!page.next} /></div>{/if}
  {:else}<p class="more">No event about {label} in the connected registries yet.</p>{/if}
  {#if page?.hidden}<p class="more aud-hid">{plural(page.hidden, 'event')} about {label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a href={withQ('#/audit', { obj: objs.join(',') })}>Open in Audit log</a></p><Cli s={cmd} mcp={`pacto_fleet_audit {object: "${ref}"}`} />
</section>
