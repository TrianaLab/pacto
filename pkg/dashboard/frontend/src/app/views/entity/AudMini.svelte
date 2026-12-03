<script lang="ts">
  // The mockup's audSection(): an entity page's Audit log, the newest five events about the object (a team, domain or
  // cluster through its services). The server answers within the viewer's view, so what a role may not read is counted as
  // hidden; a registry that did not answer says its events are unknown, and a failed read is unknown, never empty.
  import Sw from './Sw.svelte';
  import Cli from '../../kit/Cli.svelte';
  import ChainOne from '../ops/ChainOne.svelte';
  import { chainObjs } from '../ops/ops.ts';
  import { plural, withQ, asOfText } from '../../kit/kit.ts';
  import type { Aud } from '../../data/api/entity.ts';
  let { aud, ref }: { aud: Aud; ref: string } = $props();
  const vis = $derived(aud.page?.events ?? []);
  const n = $derived(aud.page?.total ?? vis.length);
  const L = $derived(vis.slice(0, 5));
  const down = $derived((aud.page?.registries ?? []).filter((r) => r.state === 'unknown').map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${aud.label}${L.length && n > L.length ? `, newest ${L.length}` : ''}` : `about ${aud.label}`);
  const cmd = $derived(`pacto fleet audit --object ${ref}`);
  const SIG: Record<string, [string, string]> = { verified: ['ok', 'verified'], unsigned: ['unknown', 'unsigned'], unknown: ['unknown', 'unknown'], invalid: ['err', 'invalid signature'], untrusted: ['err', 'untrusted signer'] };
  const href = $derived(withQ('#/audit', { obj: aud.objs.join(','), q: aud.match ?? '' }));
</script>

<section class="sec aud-mini" aria-labelledby="audm-h" data-aud-ref={ref} data-aud-cmd={cmd}><h2 class="h4" id="audm-h">Audit log <span class="more">{sub}</span></h2>
  {#if !aud.page}<p class="more">Pacto could not read the Audit log, so events about {aud.label} are unknown.</p>
  {:else if L.length}<ul class="aud-list aud-mrows">{#each L as e (e.digest)}{@const s = SIG[e.verdict] ?? SIG.unknown}<li class="aud-e" data-aev={e.digest}><span class="aud-w mono">{asOfText(e.time)}</span><span class="aud-a"><span class="aud-l1"><b>{(e.actor || 'unknown').replace(/ on behalf of .*/, '')}</b>{#if / on behalf of /.test(e.actor ?? '')}{' '}<span class="more">on behalf of {(e.actor ?? '').split(' on behalf of ')[1]}</span>{/if} <span class="tag">{e.action || 'stored'}</span> <a href={withQ('#/audit', { focus: e.digest })}>{e.object || e.repository}{e.tags?.[0] ? '@' + e.tags[0] : ''}</a></span><span class="more">{e.kind} · {e.registry}/{e.repository}</span></span><span class="aud-s"><Sw status={s[0]} word={s[1]} /></span></li>{/each}</ul>{@const c = chainObjs(aud.page.events ?? [])[0]}{#if c?.subj.length}<div class="ch aud-mchain"><ChainOne o={c} max={3} window={!!aud.page.next} /></div>{/if}
  {:else}<p class="more">No event about {aud.label} in the connected registries yet.</p>{/if}
  {#if aud.page?.hidden}<p class="more aud-hid">{plural(aud.page.hidden, 'event')} about {aud.label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a {href}>Open in Audit log</a></p><Cli s={cmd} mcp={`pacto_fleet_audit {object: "${ref}"}`} />
</section>
