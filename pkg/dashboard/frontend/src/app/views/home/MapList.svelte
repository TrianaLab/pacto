<script lang="ts">
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { restFig } from '../../data/shell/facts.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Term from '../../kit/Term.svelte';
  import { envHref } from '../../kit/kit.ts';
  // mapList()/ovGroupSection(): the answer under the map follows the grouping, worst first: domains with the
  // links between them that have problems and the strongest ones, teams or environments (their clusters inside). Every figure is the
  // fleet map's own tally for the address's scope.
  import { fmt, plural, detailHref, withQ, pathOf } from '../../kit/kit.ts';
  import { SCOPE, lensHref, scopeLabel } from '../../kit/scope.ts';
  import { teamRows, unownedOf } from '../../data/shell/home.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  import type { FleetMapAnswer } from '../../data/shell/types.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  import PagedList from '../../kit/PagedList.svelte';
  let { map, group, clusters, hash = '' }: { map: FleetMapAnswer; group: string; clusters: HomeExtra['clusters']; hash?: string } = $props();
  // teams: eight a page on ?olp=, the most errors first (pagedList over groupRows('team'), the entity pages' PagedList)
  const T = $derived(group === 'team' ? teamRows(map, attentionCategoryLabel) : []);
  const tMax = $derived(Math.max(1, ...T.map((x) => x.n)));
  const none = $derived((void hash, SCOPE.get() === 'fleet' ? unownedOf(map) : 0));
  // a service whose owners disagree ranks under no team: its OWNER_CONFLICT limitation says why and names the owners
  const disputes = $derived(group === 'team' ? (map.meta?.limitations ?? []).filter((l) => l.code === 'OWNER_CONFLICT').map((l) => l.message.charAt(0).toUpperCase() + l.message.slice(1)) : []);
  const all = $derived(map.groups ?? []);
  const G = $derived([...all].filter((g) => !isSpecial(g)).sort((a, b) => b.attention.errorServices - a.attention.errorServices || b.attention.warningServices - a.attention.warningServices || b.services - a.services));
  // the services.error and services.warning facts of a domain or a team row, under the scope key its own page draws them with
  const SK: Record<string, string> = { domain: 'dom:', team: 'team:' };
  const K: Record<string, string> = { domain: 'dom', team: 'team', env: 'stage' };
  const nm = (g: (typeof all)[number]) => g.label || g.key;
  const worst = (g: (typeof all)[number]) => g.attention.worst?.[0] ? `${attentionCategoryLabel(g.attention.worst[0].category)} ${fmt(g.attention.worst[0].count)}` : '';
  // keyed by the ribbon's place: two groups can share a label (and a pair of labels two ribbons), never a ribbon its place
  const links = $derived((map.ribbons ?? []).filter((r) => all[r.from] && all[r.to]).map((r, i) => ({ k: i, a: nm(all[r.from]), b: nm(all[r.to]), n: r.total, bad: r.problems ?? 0 })).sort((x, y) => y.n - x.n));
  const bad = $derived(links.filter((l) => l.bad).sort((x, y) => y.bad - x.bad).slice(0, 6));
  const maxP = $derived(Math.max(1, ...links.map((l) => l.n)));
</script>

{#snippet sev(err: number, warn: number, k: string)}{#if err}<span class="g g-err" aria-hidden="true">✕</span> <span {...(k ? figAttrs('services.error', k) : {})}>{fmt(err)}</span>{/if} {#if warn}<span class="g g-warn" aria-hidden="true">▲</span> <span {...(k ? figAttrs('services.warning', k) : {})}>{fmt(warn)}</span>{/if}{#if !err && !warn}<span class="g g-ok" aria-hidden="true">✓</span> fine{/if}{/snippet}
{#snippet row(g: (typeof all)[number])}<li><a class="t1" href={detailHref(K[group], nm(g))} data-ent="{K[group]}:{nm(g)}">{nm(g)}</a><span class="r">{@render sev(g.attention.errorServices, g.attention.warningServices, SK[group] ? SK[group] + nm(g) : '')}</span><span class="s" title={worst(g)}>{worst(g)}</span></li>{/snippet}
<section id="map-list" aria-labelledby="ml-h" class="card">
  {#if group === 'env'}<h2 class="h2" id="ml-h">Environments <span class="more">in promotion order · their clusters: {#if clusters}1 hub, {clusters.members} <Term k="member" text={clusters.members === 1 ? 'member' : 'members'} />{:else}unknown{/if} · <a href="#/sources/add-cluster">Add a cluster</a></span></h2><ol class="rows">{#each all.filter((g) => !isSpecial(g)) as g (g.key)}<li><a class="t1" href={envHref(nm(g))} data-env-link={nm(g)} title="Open {nm(g)} on the Delivery map: its panel, gates and placements">{nm(g)}</a><span class="s"><span {...figAttrs('services.byEnv', `${(void hash, scopeLabel())} · ${nm(g)}`)} data-fig-value={g.services}>{fmt(g.services)}</span> running</span></li>{/each}</ol><p class="more"><a href="#/delivery">Where each change is, on the Delivery map</a></p>
  {:else if group === 'team'}<h2 class="h2" id="ml-h">Teams by attention <span class="more" {...figAttrs('teams.attention')}>{factSaid(fact('teams.attention', T))}</span></h2>
    {#if none}<p class="ov-unowned"><span class="g g-warn" aria-hidden="true">▲</span> <a href={lensHref('unowned')}>{plural(none, 'service')} declare no owner</a></p>{/if}
    {#each disputes as d (d)}<p class="ov-unowned ov-conflict"><span class="g g-warn" aria-hidden="true">▲</span> {d}</p>{/each}
    <PagedList items={T} key="olp" per={8} label="teams">{#snippet row(x)}<li class="orow"><span class="k"><a href={detailHref('team', x.k)} data-ent="team:{x.k}">{x.k}</a></span><span class="ldb" role="img" aria-label={plural(x.n, 'service')}><i style="inline-size:{(x.n / tMax) * 100}%"></i><b>{x.n}</b></span><span>{#if x.err == null}<span class="more">unknown</span>{:else}{@render sev(x.err, x.warn ?? 0, 'team:' + x.k)}{/if}</span><span class="more">{x.dom}</span>{#if x.worst}<span class="sub" title={x.worst}>{x.worst}</span>{/if}</li>{/snippet}</PagedList>
    {#if T.some((x) => x.err)}<div class="ofoot"><b>Most errors</b><span class="chips">{#each T.filter((x) => x.err).slice(0, 5) as x (x.k)}<a class="chipl" href={detailHref('team', x.k)} data-ent="team:{x.k}"><span class="g g-err" aria-hidden="true">✕</span>{x.err} · {x.k}</a>{/each}</span></div>{/if}
  {:else}<h2 class="h2" id="ml-h">{group === 'team' ? 'Teams' : 'Domains'} by attention <span class="more" {...figAttrs(group === 'team' ? 'teams.attention' : 'domains.attention')}>{factSaid(group === 'team' ? fact('teams.attention', G) : fact('domains.attention', G))}</span></h2><div class="ml-g"><div><ol class="rows ranked">{#each G.slice(0, 7) as g (g.key)}{@render row(g)}{/each}</ol>{#if G.length > 7}<details class="bmore"><summary>{restFig(G, 7)} more {group === 'team' ? 'teams' : 'domains'}</summary><ol class="rows ranked" start="8">{#each G.slice(7) as g (g.key)}{@render row(g)}{/each}</ol></details>{/if}</div>
   <div class="ml-links"><h3 class="h4">Links with problems</h3>{#each bad as l (l.k)}<a class="chipl" href={detailHref(K[group], l.a)} data-ent="{K[group]}:{l.a}" title="{l.a} → {l.b}: {l.bad} with problems"><span class="g g-err pmark-in" aria-hidden="true">✕</span>{l.a} → {l.b} · {fmt(l.bad)}</a>{:else}<span class="more">none</span>{/each}<h3 class="h4">Strongest links</h3>{#each links.slice(0, 6) as l (l.k)}<span class="lk"><span title="{l.a} → {l.b}: {plural(l.n, 'dependency', 'dependencies')}">{l.a} → {l.b}</span><span class="bar"><i style="inline-size:{(l.n / maxP) * 100}%"></i></span><span>{fmt(l.n)}</span></span>{:else}<span class="more" data-links-none>none: no {group === 'team' ? 'team' : 'domain'} calls another in this view</span>{/each}</div></div>{/if}
</section>
