<script lang="ts">
  import { sameOwner, teamKey } from '../../../lib/team.ts';
  import type { FactRow } from '../../data/fact.svelte.ts';
  import { rowText } from '../../data/factRows.ts';
  import { ownerKey } from '../../kit/scope.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig, { factAttrs } from '../../kit/FactFig.svelte';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import type { ViewScope as FactAt } from '../../data/fact.svelte.ts';
  import { figAttrs } from '../../data/figures.ts';
  import Term from '../../kit/Term.svelte';
  import { envHref } from '../../kit/kit.ts';
  // mapList()/ovGroupSection(): the answer under the map follows the grouping, worst first: domains with the
  // links between them that have problems and the strongest ones, teams or environments (their clusters inside). Every figure is the
  // fleet map's own tally for the address's scope.
  import { fmt, plural, detailHref, withQ, pathOf } from '../../kit/kit.ts';
  import { SCOPE, lensHref, scopeLabel } from '../../kit/scope.ts';
  import { teamRows, unownedOf, homeScope } from '../../data/shell/home.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  import type { FleetMapAnswer } from '../../data/shell/types.ts';
  import type { HomeExtra } from '../../data/shell/home.ts';
  let { map, group, clusters, hash = '' }: { map: FleetMapAnswer; group: string; clusters: HomeExtra['clusters']; hash?: string } = $props();
  // teams: eight a page on ?olp=, the most errors first (pagedList over groupRows('team'), the entity pages' PagedList)
  // the folded rows read their served figures once opened: a closed fold asks the server for nothing (one read per row)
  const T = $derived(group === 'team' ? teamRows(map, attentionCategoryLabel) : []);
  const tMax = $derived(Math.max(1, ...T.map((x) => x.n)));
  const none = $derived((void hash, SCOPE.get() === 'fleet' ? unownedOf(map) : 0));
  // a service whose owners disagree ranks under no team: its OWNER_CONFLICT limitation says why and names the owners
  const disputes = $derived(group === 'team' ? (map.meta?.limitations ?? []).filter((l) => l.code === 'OWNER_CONFLICT').map((l) => l.message.charAt(0).toUpperCase() + l.message.slice(1)) : []);
  const all = $derived(map.groups ?? []);
  // RC12: the ranked list is the served teams.attention or domains.attention rows (the groups in scope, worst first), the
  // answer its figure counts; the map's group only dresses the row it names
  const FK = $derived(group === 'team' ? 'teams.attention' : 'domains.attention');
  const FA = $derived(fact(FK, homeScope()));
  // a page of the served rows (kit/FactList), each dressed by the map's group of that name
  const rankOf = (rows: readonly FactRow[]) => rows.map(rowText).map((n) => ({ n, g: G.find((x) => nm(x) === n) }));
  // a team row of the served teams.attention, dressed by the map's team row of that name
  const teamOf = (n: string) => T.find((x) => x.k === n || sameOwner(x.key, ownerKey(n)));
  const G = $derived([...all].filter((g) => !isSpecial(g)).sort((a, b) => b.attention.errors - a.attention.errors || b.attention.warnings - a.attention.warnings || b.services - a.services));
  const K: Record<string, string> = { domain: 'dom', team: 'team', env: 'stage' };
  // R11-01 (RC12): a row's ✕ and ▲ are the served facts services.error and services.warning of its team, domain or
  // environment (pkg/facts), the numbers its own page shows, never the map group's attention item tally
  // a group's figure is the page's Showing narrowed to the group (a team row is that team's)
  const scopeOf = (key: string): FactAt => (group === 'team' ? { team: key } : group === 'env' ? { ...homeScope(), env: key } : { ...homeScope(), domain: key });
  const nm = (g: (typeof all)[number]) => g.label || g.key;
  const worst = (g: (typeof all)[number]) => g.attention.worst?.[0] ? `${attentionCategoryLabel(g.attention.worst[0].category)} ${fmt(g.attention.worst[0].count)}` : '';
  // keyed by the ribbon's place: two groups can share a label (and a pair of labels two ribbons), never a ribbon its place
  const links = $derived((map.ribbons ?? []).filter((r) => all[r.from] && all[r.to]).map((r, i) => ({ k: i, a: nm(all[r.from]), b: nm(all[r.to]), n: r.total, bad: r.problems ?? 0 })).sort((x, y) => y.n - x.n));
  const bad = $derived(links.filter((l) => l.bad).sort((x, y) => y.bad - x.bad).slice(0, 6));
  const maxP = $derived(Math.max(1, ...links.map((l) => l.n)));
</script>

{#snippet sevOf(sc: FactAt)}{@const e = fact('services.error', sc)}{@const w = fact('services.warning', sc)}{#if e.state === 'loading' || w.state === 'loading'}<span {...factAttrs(e)}>…</span>{:else if e.state !== 'known' || w.state !== 'known'}<span class="more" {...factAttrs(e.state !== 'known' ? e : w)}>unknown</span>{:else}<!-- each count is its own figure: a warning count is never read as the errors' -->{#if e.total}<span {...factAttrs(e)}><span class="g g-err" aria-hidden="true">✕</span> {fmt(e.total)}</span>{/if} {#if w.total}<span {...factAttrs(w)}><span class="g g-warn" aria-hidden="true">▲</span> {fmt(w.total)}</span>{/if}{#if !e.total && !w.total}<span class="g g-ok" aria-hidden="true">✓</span> fine{/if}{/if}{/snippet}
{#snippet row(g: (typeof all)[number])}<li><a class="t1" href={detailHref(K[group], nm(g))} data-ent="{K[group]}:{nm(g)}">{nm(g)}</a><span class="r">{@render sevOf(scopeOf(g.key))}</span><span class="s" title={worst(g)}>{worst(g)}</span></li>{/snippet}
<section id="map-list" aria-labelledby="ml-h" class="card">
  {#if group === 'env'}<h2 class="h2" id="ml-h">Environments <span class="more">in promotion order · their clusters: {#if clusters}1 hub, {clusters.members} <Term k="member" text={clusters.members === 1 ? 'member' : 'members'} />{:else}unknown{/if} · <a href="#/sources/add-cluster">Add a cluster</a></span></h2><ol class="rows">{#each all.filter((g) => !isSpecial(g)) as g (g.key)}{@const SE = fact('services', { ...homeScope(), env: nm(g) })}<li><a class="t1" href={envHref(nm(g))} data-env-link={nm(g)} title="Open {nm(g)} on the Delivery map: its panel, gates and placements">{nm(g)}</a><span class="s" {...figAttrs('services', nm(g))} data-fig-value={SE?.state === 'known' ? SE.total : undefined}><span {...figAttrs('services', `${(void hash, scopeLabel())} · ${nm(g)}`)} data-fig-value={SE?.state === 'known' ? SE.total : undefined}><FactFig f={SE} bare /></span> running</span></li>{/each}</ol><p class="more"><a href="#/delivery">Where each change is, on the Delivery map</a></p>
  {:else if group === 'team'}{#if none}<p class="ov-unowned"><span class="g g-warn" aria-hidden="true">▲</span> <a href={lensHref('unowned')}>{plural(none, 'service')} declare no owner</a></p>{/if}
    {#each disputes as d (d)}<p class="ov-unowned ov-conflict"><span class="g g-warn" aria-hidden="true">▲</span> {d}</p>{/each}
    <h2 class="h2" id="ml-h">Teams by attention <span class="more" {...figAttrs('teams.attention')}><FactFig f={FA} /></span></h2>
    <FactList k={FK} at={homeScope()} per={8} page="olp" label="teams">{#snippet row(n)}{@const t = rowText(n)}{@const x = teamOf(t)}<li class="orow"><span class="k"><!-- R17-20 (RC38): a team reads its one name (teamKey: commerce-team is commerce), as the map and the team page read it --><a href={detailHref('team', t)} data-ent="team:{teamKey(t)}">{teamKey(t)}</a></span>{#if x}<span class="ldb" role="img" aria-label={plural(x.n, 'service')}><i style="inline-size:{(x.n / tMax) * 100}%"></i><b>{x.n}</b></span>{:else}<span class="more">services unknown here: open the team</span>{/if}<span>{@render sevOf({ team: x ? x.key : ownerKey(t) })}</span>{#if x}<span class="more">{x.dom}</span>{#if x.worst}<span class="sub" title={x.worst}>{x.worst}</span>{/if}{:else}<span class="more"></span>{/if}</li>{/snippet}</FactList>
    {#if T.some((x) => x.err)}<h3 class="h4 ofoot-h">Most errors</h3><div class="ofoot"><span class="chips">{#each T.filter((x) => x.err).slice(0, 5) as x (x.k)}{@const E = fact('services.error', { team: x.key })}<a class="chipl" href={detailHref('team', x.k)} data-ent="team:{x.k}" {...factAttrs(E)}><span class="g g-err" aria-hidden="true">✕</span>{E.state === 'known' ? fmt(E.total) : E.state === 'loading' ? '…' : 'unknown'} · {x.k}</a>{/each}</span></div>{/if}
  {:else}<h2 class="h2" id="ml-h">{group === 'team' ? 'Teams' : 'Domains'} by attention <span class="more" {...figAttrs(group === 'team' ? 'teams.attention' : 'domains.attention')}><FactFig f={FA} /></span></h2><div class="ml-g"><div><FactList k={FK} at={homeScope()} per={7} page="mlp" label="{group === 'team' ? 'teams' : 'domains'} by attention">{#snippet list(rows)}<ol class="rows ranked">{#each rankOf(rows) as r (r.n)}{#if r.g}{@render row(r.g)}{:else}<li>{r.n}</li>{/if}{/each}</ol>{/snippet}</FactList></div>
   <div class="ml-links"><h3 class="h4">Links with problems</h3>{#each bad as l (l.k)}<a class="chipl" href={detailHref(K[group], l.a)} data-ent="{K[group]}:{l.a}" title="{l.a} → {l.b}: {l.bad} with problems"><span class="g g-err pmark-in" aria-hidden="true">✕</span>{l.a} → {l.b} · {fmt(l.bad)}</a>{:else}<span class="more">none</span>{/each}<h3 class="h4">Strongest links</h3>{#each links.slice(0, 6) as l (l.k)}<span class="lk"><span title="{l.a} → {l.b}: {plural(l.n, 'dependency', 'dependencies')}">{l.a} → {l.b}</span><span class="bar"><i style="inline-size:{(l.n / maxP) * 100}%"></i></span><span>{fmt(l.n)}</span></span>{:else}<span class="more" data-links-none>none: no {group === 'team' ? 'team' : 'domain'} calls another in this view</span>{/each}</div></div>{/if}
</section>
