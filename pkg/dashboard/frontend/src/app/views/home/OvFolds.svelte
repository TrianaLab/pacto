<script lang="ts">
  // The mockup's ovFolds(): everything the list pages showed, one click away and closed by default: who needs someone
  // in this view, the repositories (the repository kind, 508-S9) and the outside systems and who owns them.
  // ?fold=externals|repos|needs|list opens its fold, as the old list addresses land here. The List fold is the fine
  // search: the services page by page from fleet-entities, then the teams, clusters or links of the grouping.
  import ProbRows from '../../kit/ProbRows.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Cli from '../../kit/Cli.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import Tv from '../../kit/Tv.svelte';
  import St from '../../kit/St.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import Filt from '../entity/Filt.svelte';
  import PagedList from '../entity/PagedList.svelte';
  import Sw from '../entity/Sw.svelte';
  import { callerWord, planWord } from '../../data/api/arrives.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { fmt, plural, withQ, pathOf, detailHref } from '../../kit/kit.ts';
  import { SCOPE, scopeLabel } from '../../kit/scope.ts';
  import { problemsOf, teamRows, listPage, reposOf, type ReposAnswer, type HomeExtra, type ListPage, type ListRow, type TeamRow } from '../../data/api/home.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  type Props = { items: Item[]; externals: HomeExtra['externals']; group: string; hash: string; map: FleetMapAnswer; truncated?: boolean; total?: number; clusters?: HomeExtra['clusters']; carriers?: string[] | null };
  let { items, externals, group, hash, map, truncated = false, total = 0, clusters = null, carriers = null }: Props = $props();
  const p = $derived((void hash, new URLSearchParams(location.hash.split('?')[1] || '')));
  const fo = $derived(p.get('fold'));
  // who needs someone, as the mockup's worstP: each service once, by its worst problem, errors first; the lens narrows
  // it as the mockup's ovList does, to services with no owner or whose running revision carries an open advisory (the
  // overview's carriers; none read is no service)
  const probs = $derived.by(() => {
    const ln = p.get('lens'), cs = new Set(carriers ?? []), seen = new Set<string>();
    const all = problemsOf(items).filter((x) => (ln === 'unowned' ? !x.v.team : ln === 'security' ? cs.has(x.v.name) : true));
    return [...all.filter((x) => x.sev === 'err'), ...all.filter((x) => x.sev !== 'err')].filter((x) => !seen.has(x.v.name) && !!seen.add(x.v.name));
  });
  // the address opens a fold and never closes one, so a fold the reader opened stays open across a new query (the
  // mockup's keep()); a bound open would be re-set by every update of the template
  const opens = (node: HTMLDetailsElement, v: boolean) => { if (v) node.open = true; return { update: (w: boolean) => { if (w) node.open = true; } }; };
  const needsOpen = $derived(fo === 'needs' || p.get('lens') === 'problems');
  const reposOpen = $derived(fo === 'repos' || !!p.get('rf'));
  const extOpen = $derived(fo === 'externals' || !!p.get('owner'));
  const LENS_L: Record<string, string> = { problems: 'services that need someone', inferred: 'inferred services', linked: 'running with no Pacto object', unowned: 'services with no owner', security: 'services with open vulnerabilities' };
  const ext = $derived(externals?.rows ?? []);
  const unclaimed = $derived(ext.filter((e) => e.unclaimed).length);
  const maxC = $derived(Math.max(1, ...ext.map((e) => e.consumers)));

  // the List fold reads its page only while open; a toggle by hand wins over the address until the page changes
  let toggled = $state<boolean | null>(null);
  const listOpen = $derived(toggled ?? (fo === 'list' || !!p.get('table') || !!p.get('q') || p.get('lens') === 'inferred'));
  const qt = $derived(p.get('q') ?? '');
  const go = (o: Record<string, string>) => (location.hash = withQ(pathOf(), o));
  // the Repositories fold reads its count with the page, and its filtered list from the address
  let repos = $state<ReposAnswer | null>(null);
  let reposErr = $state(false);
  $effect(() => {
    const t = p.get('rq') ?? '', rf = p.get('rf') ?? '';
    let gone = false;
    reposOf(t, rf).then((r) => { if (!gone) { repos = r; reposErr = false; } }, () => { if (!gone) reposErr = true; });
    return () => { gone = true; };
  });
  const reposAns = $derived.by(() => { const t = repos?.tally; if (!repos || !t) return ''; return `${plural(repos.all, 'repository', 'repositories')}: ${fmt(t.byCaller.workflow)} run Pacto in CI from their own workflow, ${fmt(t.byCaller.old)} use the retired pacto-actions, ${fmt(t.gaps)} have a pacto.yaml but no CI run (an adoption gap)${t.byCaller.unknown ? `, and for ${fmt(t.byCaller.unknown)} Pacto cannot tell` : ''}.`; });
  let list = $state<ListPage | null>(null);
  let listErr = $state(false);
  $effect(() => {
    if (!listOpen) return;
    const t = qt, pg = +(p.get('page') ?? '') || 1, ln = p.get('lens') ?? '';
    let gone = false;
    listPage(t, pg, ln).then((r) => { if (!gone) { list = r; listErr = false; } }, () => { if (!gone) listErr = true; });
    return () => { gone = true; };
  });
  // attention per service from the attention list; with the list cut short a service it does not name is unknown
  const attOf = (name: string) => { const n = items.filter((it) => (it.service || it.entity?.label) === name).length; return n || !truncated ? fmt(n) : 'unknown'; };
  type ExtRow = NonNullable<HomeExtra['externals']>['rows'][number] & { _muted?: boolean };
  const extCols: Col<ExtRow>[] = [{ l: 'External system', w: '40%', v: (e) => e.label }, { l: 'Consumers', w: '8rem', num: true, v: (e) => fmt(e.consumers) }, { l: 'Owner', w: '30%', v: (e) => (e.unclaimed ? 'unclaimed' : e.owner) }];
  const svcCols: Col<ListRow>[] = [
    { l: 'Service', w: '30%', cell: svcCell, t: (v) => v.name },
    { l: 'Status', w: '10rem', cell: stCell },
    { l: 'Team', w: '20%', cell: teamCell, t: (v) => v.team },
    { l: 'Domain', w: '14%', cell: domCell, t: (v) => v.domain },
    { l: 'Attention', w: '7rem', num: true, v: (v) => attOf(v.name) },
  ];
  const lq = $derived(qt.toLowerCase());
  const teams = $derived(group === 'team' ? teamRows(map, attentionCategoryLabel).filter((r) => !lq || r.k.toLowerCase().includes(lq)) : []);
  const un = (n: number | null) => (n == null ? 'unknown' : fmt(n));
  const teamCols: Col<TeamRow>[] = [
    { l: 'Team', w: '30%', cell: tCell, t: (r) => r.k },
    { l: 'Services', w: '7rem', num: true, v: (r) => fmt(r.n) },
    { l: 'Errors', w: '7rem', num: true, v: (r) => un(r.err) },
    { l: 'Warnings', w: '7rem', num: true, v: (r) => un(r.warn) },
    { l: 'Domains', w: '30%', v: (r) => r.dom },
  ];
  type Cl = { _muted?: boolean; k: string; role: string; n: number; err: number };
  const cls = $derived(group === 'cluster' ? (map.groups ?? []).filter((g) => g.kind === 'cluster').map((g) => ({ k: g.label || g.key, role: clusters?.hub === (g.label || g.key) ? 'hub' : clusters ? 'member' : 'cluster', n: g.services, err: g.attention.errors })) : []);
  const clCols: Col<Cl>[] = [
    { l: 'Cluster', w: '30%', cell: clCell, t: (r) => r.k },
    { l: 'Role', w: '20%', v: (r) => r.role },
    { l: 'Services', w: '8rem', num: true, v: (r) => fmt(r.n) },
    { l: 'Errors', w: '7rem', num: true, v: (r) => fmt(r.err) },
  ];
  type Lk = { _muted?: boolean; a: string; b: string; n: number; bad: number };
  const all = $derived(map.groups ?? []);
  const nm = (g: (typeof all)[number]) => g.label || g.key;
  const links = $derived((map.ribbons ?? []).filter((x) => all[x.from] && all[x.to]).map((x) => ({ a: nm(all[x.from]), b: nm(all[x.to]), n: x.total, bad: x.problems ?? 0 })).filter((x) => !lq || x.a.toLowerCase().includes(lq) || x.b.toLowerCase().includes(lq)));
  const lkCols: Col<Lk>[] = [
    { l: 'From', w: '30%', cell: fromCell, t: (r) => r.a },
    { l: 'To', w: '30%', v: (r) => r.b },
    { l: 'Dependencies', w: '9rem', num: true, v: (r) => fmt(r.n) },
    { l: 'With problems', w: '9rem', num: true, v: (r) => fmt(r.bad) },
  ];
  const tpage = $derived(+(p.get('tpage') ?? '') || 1);
</script>

{#snippet svcCell(v: ListRow)}<a href={v.href || detailHref('svc', v.name)}><bdi>{v.name}</bdi></a>{#if v.inferred}<Pv kind="inferred" tip="Inferred: no contract declares it" />{/if}{/snippet}
{#snippet stCell(v: ListRow)}{#if v.inferred}<span class="st unk"><i></i>Not judged</span>{:else}<St s={v.status} />{/if}{/snippet}
{#snippet teamCell(v: ListRow)}{#if v.team}<a href={detailHref('team', v.team)}>{v.team}</a>{:else}<span class="more">No owner declared</span>{/if}{/snippet}
{#snippet domCell(v: ListRow)}{#if v.domain}<a href={detailHref('dom', v.domain)}>{v.domain}</a>{:else}<span class="more">unknown</span>{/if}{/snippet}
{#snippet tCell(r: TeamRow)}<a href={detailHref('team', r.k)}>{r.k}</a>{/snippet}
{#snippet clCell(r: Cl)}<a href={detailHref('cl', r.k)}>{r.k}</a>{/snippet}
{#snippet fromCell(r: Lk)}<a href={detailHref('dom', r.a)}>{r.a}</a>{/snippet}
<div id="ov-folds"><p class="more ov-scope">{(void hash, scopeLabel())}{#if (void hash, SCOPE.get()) !== 'fleet'}{' · '}<button type="button" class="ov-all" data-scopeto="fleet" onclick={() => go({ show: 'all' })}>show the whole fleet</button>{/if}</p>
  <details class="fold" id="ov-needs" use:opens={needsOpen}><summary><b>Needs someone</b><span class="more">{#if truncated}at least {fmt(probs.length)} services in this view, from the first {fmt(items.length)} of {fmt(total)} findings{:else}{fmt(probs.length)} services in this view{/if}</span></summary><div class="fold-b"><ProbRows list={probs} opts={{ max: 7, label: 'Services that need someone', moreHref: withQ(pathOf(), { lens: 'problems', table: '1' }), empty: 'Nothing in this view needs someone.' }} /><p class="more">Lenses: {#each Object.entries(LENS_L) as [k, l], i (k)}{i ? ' · ' : ''}<a href={withQ(pathOf(), { lens: p.get('lens') === k ? '' : k })} aria-current={p.get('lens') === k ? 'true' : undefined}>{l}</a>{/each}</p></div></details>
  <details class="fold" id="ov-repos" use:opens={reposOpen}><summary><b>Repositories</b><span class="more">{#if repos}{fmt(repos.all)} publish contracts; CI status{:else if reposErr}unknown{:else}CI status{/if}</span></summary><div class="fold-b">{#if reposErr}<p class="empty">Pacto could not read the repositories, so which repositories publish contracts and run Pacto in CI is unknown.</p>{:else if repos}{@const t = repos.tally}<Fig question="Which repositories publish contracts, and is their CI connected?" answer={reposAns} key={false}><Fsegs key="rf" opts={[['workflow', 'CI from its own workflow', t?.byCaller.workflow], ['old', 'CI on an old version (pacto-actions) · move to v5', t?.byCaller.old], ['gap', '▲ No CI run', t?.gaps], ['blocked', '✕ last plan blocked', t?.byPlan.blocked], ['unverified', '? unverified', t?.byPlan.unverified]]} /><div class="bar"><Filt key="rq" ph="Search {fmt(repos.all)} repositories" /></div>
    {#if repos.rows.length}<PagedList items={repos.rows} key="rpp" per={25} label="repositories">{#snippet row(r)}<li><span class="k"><a href="#/repositories/{r.k}" title={r.k}>{r.k}</a></span><span>{#if r.caller === 'none'}<span class="g g-warn">▲</span> No CI run{:else}{callerWord(r.caller)}{/if}</span><span>{#if r.plan === 'none'}<span class="more">no CI run</span>{:else}<Sw status={r.plan === 'clear' ? 'ok' : r.plan === 'blocked' ? 'err' : 'unknown'} word={planWord(r.plan)} />{/if}</span><span>{plural(r.n, 'service')}{r.owners.length ? ' · ' + r.owners.slice(0, 2).map((o) => o.replace(/^team:/, '')).join(', ') : ''}</span></li>{/snippet}</PagedList>{#if repos.total > repos.rows.length}<p class="more">The first {fmt(repos.rows.length)} of {fmt(repos.total)} repositories; search to narrow them.</p>{/if}
    {:else}<p class="empty">No repository in this view matches.</p>{/if}{#if repos.partial}<p class="more">Pacto read part of the fleet: a repository it does not list is unknown.</p>{/if}</Fig>{/if}</div></details>
  <details class="fold" id="ov-ext" use:opens={extOpen}><summary><b>External systems</b><span class="more">{#if externals}{plural(externals.total, 'outside system')} and who owns them{:else}unknown{/if}</span></summary><div class="fold-b"><Fig question="Which outside systems do the services depend on, and who owns them?" answer={externals ? `${fmt(externals.total)} external systems; disc size is the number of consumers. ${fmt(unclaimed)} of these have no owner.` : 'Pacto could not read the external systems, so they are unknown.'} long>{#if ext.length}<div class="constel"><section class="cgrp"><div class="cdots">{#each ext as e (e.key)}<a class="cdot{e.unclaimed ? ' unc' : ''}" data-ent="ext:{e.label}" href={e.href} style="--s:{Math.round(56 + (e.consumers / maxC) * 48)}px" title="{e.label}: {plural(e.consumers, 'consumer')}, {e.unclaimed ? 'unclaimed' : `owned by ${e.owner}`}"><span class="disc"><span>{fmt(e.consumers)}</span></span><span class="cn"><bdi>{e.label}</bdi></span>{#if e.unclaimed}<span class="cu">Unclaimed</span>{/if}</a>{/each}</div></section></div>{#if externals && externals.total > ext.length}<p class="more">{fmt(externals.total - ext.length)} more, with fewer consumers.</p>{/if}<Tv n={plural(ext.length, 'row')}><Table cols={extCols} rows={ext} label="External systems" /></Tv>{:else if externals}<p class="calm">No service depends on an outside system Pacto knows.</p>{/if}</Fig><Cli s="pacto fleet search --kind external" mcp="pacto_fleet_search" /></div></details>
  <details class="fold" id="ov-list" use:opens={listOpen} ontoggle={(e) => (toggled = e.currentTarget.open)}><summary><span class="tv-ic" aria-hidden="true">⌕</span><b>List</b><span class="more">fine search over {plural(map.totals?.services ?? 0, 'service')}</span></summary><div class="fold-b">
    <div class="filters"><label class="grow">Search services, teams and domains<input type="search" data-f="q" value={qt} placeholder="Service, team or domain" onchange={(e) => go({ q: e.currentTarget.value, page: '' })} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); go({ q: e.currentTarget.value, page: '' }); } }}></label></div>
    {#if listErr}<p class="empty">Pacto could not read the services, so the list is unknown.</p>{:else if list}<Table cols={svcCols} rows={list.rows} total={list.total} page={+(p.get('page') ?? '') || 1} label="Services" />{/if}
    <h3 class="h4">{group === 'team' ? 'Teams' : group === 'cluster' ? 'Clusters' : 'Links between domains'}</h3>{#if group === 'team'}<Table cols={teamCols} rows={teams} page={tpage} label="Teams" pageKey="tpage" />{:else if group === 'cluster'}<Table cols={clCols} rows={cls} label="Clusters" />{:else}<Table cols={lkCols} rows={links} page={tpage} label="Domain links" pageKey="tpage" />{/if}</div></details>
  <Cli s="pacto fleet search --group-by {group === 'env' ? 'environment' : group}{qt ? ' ' + qt : ''}" mcp="pacto_fleet_search" />
</div>
