<script lang="ts">
  // The mockup's audSection() on Delivery's views (maintainer amendment: a per-view Audit log section): the newest five
  // events of get-audit about one object, as the server answers them within the viewer's view. In a zoom card the
  // section folds, so the card keeps its size until the reader opens it. A registry that did not answer makes the
  // answer partial; a role that may not read an event sees it counted, never named.
  // ponytail: Delivery's own copy of the Audit log section until M9's ops/AudSection reaches this branch; then import it.
  import Cli from '../../kit/Cli.svelte';
  import { plural, withQ } from '../../kit/kit.ts';
  import { readAudit, type AuditPage } from '../../data/api/delivery.ts';
  let { object, ref = object, label = object, env = '', fold = false }: { object: string; ref?: string; label?: string; env?: string; fold?: boolean } = $props();
  let page = $state<AuditPage | null | undefined>(undefined);
  $effect(() => { const o = object; page = undefined; readAudit(o).then((p) => { if (o === object) page = p; }); });
  const vis = $derived(page?.events ?? []);
  const n = $derived(page?.total ?? vis.length);
  const L = $derived(vis.slice(0, 5));
  const down = $derived((page?.registries ?? []).filter((r) => r.state === 'unknown').map((r) => r.registry));
  const sub = $derived(n ? `${plural(n, 'event')} about ${label}${n > L.length ? `, newest ${L.length}` : ''}` : `about ${label}`);
  const cmd = $derived(`pacto fleet audit --object ${ref}`);
  const href = $derived(withQ('#/audit', { obj: object, env }));
  const SIG: Record<string, [string, string]> = { verified: ['ok', '✓'], unsigned: ['warn', '▲'], invalid: ['err', '✕'], untrusted: ['err', '✕'], unknown: ['unknown', '?'], dangling: ['warn', '▲'] };
  const when = (t: string) => (t || '').slice(0, 16).replace('T', ' ');
</script>

{#snippet body()}
  {#if page === undefined}<p class="more">Reading the Audit log…</p>
  {:else if page === null}<p class="more">Pacto could not read the Audit log, so events about {label} are unknown.</p>
  {:else if L.length}<ul class="aud-list aud-mrows">{#each L as e (e.digest)}{@const s = SIG[e.verdict] ?? SIG.unknown}<li class="aud-e" data-aev={e.digest}><span class="aud-w mono">{when(e.time)}</span><span class="aud-a"><span class="aud-l1"><b>{e.actor || 'unknown'}</b> <span class="tag">{e.action || 'stored'}</span> <a href={withQ('#/audit', { focus: e.digest })}>{e.object || e.repository}{e.tags?.[0] ? '@' + e.tags[0] : ''}</a></span><span class="more">{e.kind} · {e.registry}/{e.repository}</span></span><span class="aud-s"><span class="stw"><span class="g g-{s[0]}" aria-hidden="true">{s[1]}</span>{e.verdict || 'unknown'}</span></span></li>{/each}</ul>
  {:else}<p class="more">No event about {label} in the connected registries yet.</p>{/if}
  {#if page?.hidden}<p class="more aud-hid">{plural(page.hidden, 'event')} about {label} hidden: your role may not read them.</p>{/if}
  {#if down.length}<p class="more">{down.join(', ')} did not answer: events stored there are unknown.</p>{/if}
  <p class="more"><a {href}>Open in Audit log</a></p><Cli s={cmd} mcp={`pacto_fleet_audit {object: "${ref}"${env ? `, env: "${env}"` : ''}}`} />
{/snippet}

{#if fold}<section class="aud-mini aud-fold" aria-label="Audit log" data-aud-ref={ref} data-aud-cmd={cmd}><details class="fold"><summary><b>Audit log</b><span class="more">{sub}</span></summary><div class="fold-b">{@render body()}</div></details></section>
{:else}<section class="sec aud-mini" aria-labelledby="audm-h" data-aud-ref={ref} data-aud-cmd={cmd}><h2 class="h4" id="audm-h">Audit log <span class="more">{sub}</span></h2>{@render body()}</section>{/if}
