<script lang="ts">
  // The mockup's mapList()/ovGroupSection(): the answer under the map follows the grouping, worst first: domains with the
  // links between them that have problems and the strongest ones, teams, clusters or environments. Every figure is the
  // fleet map's own tally for the address's scope.
  import { fmt, plural, detailHref, withQ, pathOf, q } from '../../kit/kit.ts';
  import { SCOPE } from '../../kit/scope.ts';
  import { teamRows, unownedOf } from '../../data/api/home.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  import type { FleetMapAnswer } from '../../../lib/api.ts';
  import type { HomeExtra } from '../../data/api/home.ts';
  let { map, group, clusters, hash = '' }: { map: FleetMapAnswer; group: string; clusters: HomeExtra['clusters']; hash?: string } = $props();
  // teams: eight a page on ?olp=, the most errors first (the mockup's pagedList over groupRows('team'))
  const T = $derived(group === 'team' ? teamRows(map, attentionCategoryLabel) : []);
  const tMax = $derived(Math.max(1, ...T.map((x) => x.n)));
  const tPages = $derived(Math.max(1, Math.ceil(T.length / 8)));
  const tp = $derived((void hash, Math.min(tPages, Math.max(1, +(q().get('olp') ?? '') || 1))));
  const none = $derived((void hash, SCOPE.get() === 'fleet' ? unownedOf(map) : 0));
  const all = $derived(map.groups ?? []);
  const G = $derived([...all].filter((g) => !isSpecial(g)).sort((a, b) => b.attention.errors - a.attention.errors || b.attention.warnings - a.attention.warnings || b.services - a.services));
  const K: Record<string, string> = { domain: 'dom', team: 'team', cluster: 'cl', env: 'stage' };
  const nm = (g: (typeof all)[number]) => g.label || g.key;
  const worst = (g: (typeof all)[number]) => g.attention.worst?.[0] ? `${attentionCategoryLabel(g.attention.worst[0].category)} ${fmt(g.attention.worst[0].count)}` : '';
  const links = $derived((map.ribbons ?? []).filter((r) => all[r.from] && all[r.to]).map((r) => ({ a: nm(all[r.from]), b: nm(all[r.to]), n: r.total, bad: r.problems ?? 0 })).sort((x, y) => y.n - x.n));
  const bad = $derived(links.filter((l) => l.bad).sort((x, y) => y.bad - x.bad).slice(0, 6));
  const maxP = $derived(Math.max(1, ...links.map((l) => l.n)));
</script>

{#snippet sev(err: number, warn: number)}{#if err}<span class="g g-err" aria-hidden="true">✕</span> {fmt(err)}{/if} {#if warn}<span class="g g-warn" aria-hidden="true">▲</span> {fmt(warn)}{/if}{#if !err && !warn}<span class="g g-ok" aria-hidden="true">✓</span> fine{/if}{/snippet}
{#snippet row(g: (typeof all)[number])}<li><a class="t1" href={detailHref(K[group], nm(g))} data-ent="{K[group]}:{nm(g)}">{nm(g)}</a><span class="r">{@render sev(g.attention.errors, g.attention.warnings)}</span><span class="s" title={worst(g)}>{worst(g)}</span></li>{/snippet}
<section id="map-list" aria-labelledby="ml-h" class="card">
  {#if group === 'cluster'}<h2 class="h2" id="ml-h">Clusters <span class="more">{#if clusters}1 hub, {clusters.members} members{:else}{plural(G.length, 'cluster')}{/if} · <a href="#/sources/add-cluster">Add a cluster</a></span></h2><ol class="rows ranked">{#each G as g (g.key)}<li><a class="t1" href={detailHref('cl', nm(g))} data-ent="cl:{nm(g)}">{nm(g)}</a><span class="r">{#if g.services}{@render sev(g.attention.errors, g.attention.warnings)}{:else}<span class="more">no services yet</span>{/if}</span><span class="s">{clusters?.hub === nm(g) ? 'hub' : clusters ? 'member' : 'cluster'} · {plural(g.services, 'service')}</span></li>{/each}</ol>
  {:else if group === 'env'}<h2 class="h2" id="ml-h">Environments <span class="more">in promotion order</span></h2><ol class="rows">{#each all.filter((g) => !isSpecial(g)) as g (g.key)}<li><span class="t1">{nm(g)}</span><span class="s">{fmt(g.services)} running</span></li>{/each}</ol><p class="more"><a href="#/delivery">Where each change is, on the Delivery map</a></p>
  {:else if group === 'team'}<h2 class="h2" id="ml-h">Teams by attention <span class="more">{plural(T.length, 'team')}</span></h2>
    {#if none}<p class="ov-unowned"><span class="g g-warn" aria-hidden="true">▲</span> <a href={withQ(pathOf(), { lens: 'unowned' })}>{plural(none, 'service')} declare no owner</a></p>{/if}
    <ul class="plist" aria-label="teams">{#each T.slice((tp - 1) * 8, tp * 8) as x (x.k)}<li class="orow"><span class="k"><a href={detailHref('team', x.k)} data-ent="team:{x.k}">{x.k}</a></span><span class="ldb" role="img" aria-label="{x.n} services"><i style="inline-size:{(x.n / tMax) * 100}%"></i><b>{x.n}</b></span><span>{#if x.err == null}<span class="more">unknown</span>{:else}{@render sev(x.err, x.warn ?? 0)}{/if}</span><span class="more">{x.dom}</span>{#if x.worst}<span class="sub" title={x.worst}>{x.worst}</span>{/if}</li>{/each}</ul>{#if tPages > 1}<div class="pager" data-key="olp"><span>{fmt((tp - 1) * 8 + 1)}–{fmt(Math.min(T.length, tp * 8))} of {fmt(T.length)} teams</span><span class="sp" role="navigation" aria-label="teams pages"><button type="button" data-page={tp - 1} data-pager="olp" data-step="prev" disabled={tp === 1} aria-label="Previous page" onclick={() => (location.hash = withQ(pathOf(), { olp: tp - 1 }))}>‹</button><span>page {tp} of {tPages}</span><button type="button" data-page={tp + 1} data-pager="olp" data-step="next" disabled={tp === tPages} aria-label="Next page" onclick={() => (location.hash = withQ(pathOf(), { olp: tp + 1 }))}>›</button></span></div>{/if}
    {#if T.some((x) => x.err)}<div class="ofoot"><b>Most errors</b><span class="chips">{#each T.filter((x) => x.err).slice(0, 5) as x (x.k)}<a class="chipl" href={detailHref('team', x.k)} data-ent="team:{x.k}"><span class="g g-err" aria-hidden="true">✕</span>{x.err} · {x.k}</a>{/each}</span></div>{/if}
  {:else}<h2 class="h2" id="ml-h">{group === 'team' ? 'Teams' : 'Domains'} by attention <span class="more">{plural(G.length, group === 'team' ? 'team' : 'domain')}</span></h2><div class="ml-g"><div><ol class="rows ranked">{#each G.slice(0, 7) as g (g.key)}{@render row(g)}{/each}</ol>{#if G.length > 7}<details class="bmore"><summary>{G.length - 7} more {group === 'team' ? 'teams' : 'domains'}</summary><ol class="rows ranked" start="8">{#each G.slice(7) as g (g.key)}{@render row(g)}{/each}</ol></details>{/if}</div>
   <div class="ml-links"><h3 class="h4">Links with problems</h3>{#each bad as l (l.a + l.b)}<a class="chipl" href={detailHref(K[group], l.a)} data-ent="{K[group]}:{l.a}" title="{l.a} → {l.b}: {l.bad} with problems"><span class="g g-err pmark-in" aria-hidden="true">✕</span>{l.a} → {l.b} · {fmt(l.bad)}</a>{:else}<span class="more">none</span>{/each}<h3 class="h4">Strongest links</h3>{#each links.slice(0, 6) as l (l.a + l.b)}<span class="lk"><span title="{l.a} → {l.b}: {l.n} dependencies">{l.a} → {l.b}</span><span class="bar"><i style="inline-size:{(l.n / maxP) * 100}%"></i></span><span>{fmt(l.n)}</span></span>{/each}</div></div>{/if}
</section>
