<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import FactList from '../../kit/FactList.svelte';
  import { unitOf } from '../../kit/marks.ts';
  import LoadError from '../../kit/LoadError.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { W } from '../../kit/words.ts';
  import Calm from '../../kit/Calm.svelte';

  import Fold from '../../kit/Fold.svelte';
  import { keptFold } from '../../kit/keep.ts';
  // ovFolds(): everything the list pages showed, one click away and closed by default: who needs someone
  // in this view and the outside systems and who owns them.
  // ?fold=externals|repos|needs|list opens its fold, as the old list addresses land here. The List fold is the fine
  // search: the services page by page from fleet-entities, then the teams or links of the grouping.
  import ProbRows from '../../kit/ProbRows.svelte';
  import Fig from '../../kit/Fig.svelte';
  import Table, { type Col } from '../../kit/Table.svelte';
  import Tv from '../../kit/Tv.svelte';
  import St from '../../kit/St.svelte';
  import Pv from '../../kit/Pv.svelte';
  import Fsegs from '../entity/Fsegs.svelte';
  import Filt from '../entity/Filt.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Sw from '../../kit/Sw.svelte';
  import NoMatch from '../../kit/NoMatch.svelte';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { fmt, plural, withQ, pathOf, detailHref, pageParam } from '../../kit/kit.ts';
  import { SCOPE, scopeLabel, showCur, homeHref, HOME_FOLDS, lensOf } from '../../kit/scope.ts';
  import { nav } from '../../ui.svelte.ts';
  import { problemsOf, teamRows, listPage, keyName, type HomeExtra, type ListPage, type ListRow, type TeamRow, homeScope } from '../../data/shell/home.ts';
  import type { Problem } from '../../kit/prompts.ts';
  import { problemOfRow, kindKeyOfRow } from '../../data/factRows.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../data/shell/types.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];
  // services: the server's count of the scope's services at their worst open finding (facts services.error, services.warning)
  type Props = { items: Item[]; externals: HomeExtra['externals']; group: string; hash: string; map: FleetMapAnswer; truncated?: boolean; total?: number; services?: ProductAttentionList['services'] | null };
  let { items, externals, group, hash, map, truncated = false, total = 0, services = null }: Props = $props();
  const p = $derived((void hash, new URLSearchParams(location.hash.split('?')[1] || '')));
  const fo = $derived(p.get('fold'));
  // what dresses a row of the Problems fold: each service once, by its worst problem, errors first. Which services the
  // fold lists is its lens's served fact (PK below), never this list, so no lens narrows it
  const probs = $derived.by(() => {
    const seen = new Set<string>(), all = problemsOf(items);
    return [...all.filter((x) => x.sev === 'err'), ...all.filter((x) => x.sev !== 'err')].filter((x) => !seen.has(x.v.name) && !!seen.add(x.v.name));
  });
  // the address opens a fold and never closes one, so a fold the reader opened stays open across a new query
  // (keep()); a bound open would be re-set by every update of the template
  const needsOpen = $derived(fo === 'needs' || lensOf(p) === 'problems');
  const extOpen = $derived(fo === 'externals' || !!p.get('owner'));
  // RC12: the Problems and External systems folds list a page of the served services.problem and services.external rows
  // (kit/FactList), the answers their figures count; the page's attention items and externals read only dress a row
  // the fold's population is the lens's: the services with a problem, those that carry an open advisory (security) or the
  // findings of no owner (unowned), each one key, its count the summary and its rows the list
  const PK = $derived(lensOf(p) === 'security' ? 'security.carriers' : lensOf(p) === 'unowned' ? 'findings.unowned' : 'services.problem');
  const FP = $derived(fact(PK, homeScope()));
  const PSAID: Record<string, string> = { 'security.carriers': 'carrying an open advisory in this view', 'findings.unowned': 'of no owner in this view', 'services.problem': 'with a problem in this view' };
  // a row the attention read holds is drawn with its problem; one it does not hold (past its first page) is named and
  // opened, never drawn with a problem made up for it
  const probOf = (k: FactRow): Problem | undefined => { const { name } = problemOfRow(k); return probs.find((x) => x.v.name === name); };
  const unread = (rows: readonly FactRow[]) => rows.filter((r) => !probOf(r)).map((r) => problemOfRow(r).name);
  type Ext = NonNullable<HomeExtra['externals']>['rows'][number];
  // an outside system the externals read holds is drawn with its consumers and owner; one it does not hold is named, its
  // consumers and owner unknown, never 0 consumers and no owner
  const extOf = (r: FactRow): Ext | undefined => (externals?.rows ?? []).find((e) => e.key === kindKeyOfRow(r).key);
  const extUnread = (rows: readonly FactRow[]) => rows.filter((r) => !extOf(r)).map(kindKeyOfRow);
  const ext = $derived(externals?.rows ?? []);
  // the fleet's outside systems and those no contract claims: the served facts (pkg/facts), never a count of the page listed
  const FX = $derived(fact('services.external', homeScope())), FU = $derived(fact('externals.unclaimed', homeScope()));
  const maxC = $derived(Math.max(1, ...ext.map((e) => e.consumers)));

  // the List fold reads its page only while open; a toggle by hand wins over the address until the page changes
  let toggled = $state<boolean | null>(null);
  const listOpen = $derived(toggled ?? (fo === 'list' || !!p.get('table') || !!p.get('q') || p.get('lens') === 'inferred'));
  const qt = $derived(p.get('q') ?? '');
  const go = (o: Record<string, string>) => (location.hash = homeHref(o));
  // R7-01 (RC32): a fold the address names opens and comes into view, so a door that lands on it (External systems) shows it
  $effect(() => { const id = fo ? HOME_FOLDS[fo] : ''; if (id) requestAnimationFrame(() => document.getElementById(id)?.scrollIntoView?.({ block: 'start' })); });
  let list = $state<ListPage | null>(null);
  let listErr = $state(false);
  $effect(() => {
    if (!listOpen) return;
    const t = qt, pg = pageParam('page', Infinity, p), ln = p.get('lens') ?? '';
    let gone = false;
    listPage(t, pg, ln).then((r) => { if (!gone) { list = r; listErr = false; } }, () => { if (!gone) listErr = true; });
    return () => { gone = true; };
  });
  // attention per service from the attention list; with the list cut short a service it does not name is unknown
  const attOf = (name: string) => (items.some((it) => (it.service || it.entity?.label) === name) ? 'needs attention' : truncated ? 'unknown' : 'none');
  type ExtRow = NonNullable<HomeExtra['externals']>['rows'][number] & { _muted?: boolean };
  const extCols: Col<ExtRow>[] = [{ l: 'External system', w: '40%', v: (e) => e.label }, { l: 'Consumers', w: '8rem', num: true, v: (e) => fmt(e.consumers) }, { l: 'Owner', w: '30%', v: (e) => (e.unclaimed ? 'unclaimed' : e.owner) }];
  const svcCols: Col<ListRow>[] = [
    { l: 'Service', w: '30%', cell: svcCell, t: (v) => v.name },
    { l: 'Status', w: '10rem', cell: stCell },
    { l: 'Team', w: '20%', cell: teamCell, t: (v) => v.team },
    { l: 'Domain', w: '14%', cell: domCell, t: (v) => v.domain },
    { l: 'Attention', w: '9rem', v: (v) => attOf(v.name) },
  ];
  const lq = $derived(qt.toLowerCase());
  const teams = $derived(group === 'team' ? teamRows(map, attentionCategoryLabel).filter((r) => !lq || r.k.toLowerCase().includes(lq)) : []);
  const un = (n: number | null) => (n == null ? 'unknown' : fmt(n));
  const teamCols: Col<TeamRow>[] = [
    { l: 'Team', w: '30%', cell: tCell, t: (r) => r.k },
    { l: 'Services', w: '7rem', num: true, v: (r) => fmt(r.n) },
    { l: 'In error', w: '7rem', num: true, v: (r) => un(r.err) },
    { l: 'Warning', w: '7rem', num: true, v: (r) => un(r.warn) },
    { l: 'Domains', w: '30%', v: (r) => r.dom },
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
  const tpage = $derived(pageParam('tpage', Infinity, p));
</script>

{#snippet svcCell(v: ListRow)}<a href={v.href || detailHref('svc', v.name)}><bdi>{v.name}</bdi></a>{#if v.inferred}<Pv kind="inferred" tip="Inferred: no contract declares it" />{/if}{/snippet}
{#snippet stCell(v: ListRow)}{#if v.inferred}<span class="st unk"><i></i>Not judged</span>{:else}<St s={v.status} />{/if}{/snippet}
{#snippet teamCell(v: ListRow)}{#if v.team}<a href={detailHref('team', v.team)}>{v.team}</a>{:else}<span class="more">Owner not declared</span>{/if}{/snippet}
{#snippet domCell(v: ListRow)}{#if v.domain}<a href={detailHref('dom', v.domain)}>{v.domain}</a>{:else}<span class="more">unknown</span>{/if}{/snippet}
{#snippet tCell(r: TeamRow)}<a href={detailHref('team', r.k)}>{r.k}</a>{/snippet}
{#snippet fromCell(r: Lk)}<a href={detailHref('dom', r.a)}>{r.a}</a>{/snippet}
<div id="ov-folds"><p class="more ov-scope">{(void hash, scopeLabel())}{#if (void hash, SCOPE.get()) !== 'fleet'}{' · '}<button type="button" class="ov-all" data-scopeto="fleet" onclick={() => go({ show: 'all' })}>show the whole fleet</button>{/if}</p>
  <Fold id="ov-needs" open={needsOpen} title="Problems">{#snippet summary()}<span {...figAttrs(PK)}><FactFig f={FP} /></span> {PSAID[PK]}{/snippet}<FactList k={PK} at={homeScope()} per={7} page="opp" label="Services with a problem">{#snippet list(rows)}<ProbRows list={rows.flatMap((r) => probOf(r) ?? [])} opts={{ max: 7, label: 'Services with a problem', empty: 'Every service in this view is free of problems.' }} />{@const un = unread(rows)}{#if un.length}<p class="more" data-prob-unread>Also listed: {#each un as n, i (n)}{i ? ', ' : ''}<a href={detailHref('svc', n)}>{n}</a>{/each}. Open each for its problem.</p>{/if}{/snippet}{#snippet none()}<Calm>Every service in this view is free of problems.</Calm>{/snippet}</FactList></Fold>
  <Fold id="ov-ext" open={extOpen} title="External systems">{#snippet summary()}<!-- a count states its scope (U13, RC12): the drawing's outside systems in this view, then the fleet's this list holds -->{#if externals}<!-- R13-18: the count leads with the list the fold draws (the fleet's, FX), the view's share after it --><FactFig f={FX} /> in the fleet and who owns them{#if (void hash, SCOPE.get()) !== 'fleet' && map.totals?.externals != null}, {plural(map.totals.externals, 'of them', 'of them')} in this view{/if}{:else}unknown{/if}{/snippet}<Fig question="Which outside systems do the services depend on, and who owns them?" answer={externals ? `${factSaid(FX)} external systems; disc size is the number of consumers. ${factSaid(FU)} of these have no owner.` : 'Pacto could not read the external systems, so they are unknown.'} long>{#if externals}<FactList k="services.external" at={homeScope()} per={60} page="oxp" label="External systems">{#snippet list(rows)}{@const ext = rows.flatMap((r) => extOf(r) ?? [])}{@const un = extUnread(rows)}<div class="constel"><section class="cgrp"><div class="cdots">{#each ext as e (e.key)}<a class="cdot{e.unclaimed ? ' unc' : ''}" data-ent="ext:{e.label}" href={e.href} style="--s:{Math.round(56 + (e.consumers / maxC) * 48)}px" title="{e.label}: {plural(e.consumers, 'consumer')}, {e.unclaimed ? 'no owner' : `owned by ${e.owner}`}"><span class="disc"><span>{fmt(e.consumers)}<small class="disc-u">{unitOf(e.consumers, 'consumer')}</small></span></span><span class="cn"><bdi>{e.label}</bdi></span>{#if e.unclaimed}<span class="cu">{W.noOwner}</span>{/if}</a>{/each}</div></section></div>{#if un.length}<p class="more" data-ext-unread>Also listed, their consumers and owners unknown here: {#each un as u, i (u.key)}{i ? ', ' : ''}<a href={detailHref('ext', u.name)}>{u.name}</a>{/each}.</p>{/if}<Tv><Table cols={extCols} rows={ext} label="External systems" /></Tv>{/snippet}{#snippet none()}<Calm>No service depends on an outside system Pacto knows.</Calm>{/snippet}</FactList>{/if}</Fig></Fold>
  <details class="fold" id="ov-list" use:keptFold={{ key: 'ov-list', open: listOpen }} ontoggle={(e) => (toggled = e.currentTarget.open)}><summary><span class="tv-ic" aria-hidden="true">⌕</span><b>List</b><span class="more" data-ov-count>fine search over the services in {(nav.hash, showCur() === 'Everything' ? 'the fleet' : showCur())}</span></summary><div class="fold-b">
    <div class="filters"><label class="grow">Search services, teams and domains<input type="search" data-f="q" value={qt} placeholder="Filter this list" onchange={(e) => go({ q: e.currentTarget.value, page: '' })} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); go({ q: e.currentTarget.value, page: '' }); } }}></label></div>
    {#if listErr}<LoadError f={{ kind: 'failed', text: 'Pacto could not read the services, so the list is unknown.', act: 'Try again' }} retry={() => location.reload()} />{:else if list && qt && !list.total}<NoMatch q={qt} where="service, team or domain" />{:else if list}<Table cols={svcCols} rows={list.rows} total={list.total} page={pageParam('page', Infinity, p)} label="Services" />{/if}
    <h3 class="h4">{group === 'team' ? 'Teams' : 'Links between domains'}</h3>{#if group === 'team'}<Table cols={teamCols} rows={teams} page={tpage} label="Teams" pageKey="tpage" />{:else}<Table cols={lkCols} rows={links} page={tpage} label="Domain links" pageKey="tpage" />{/if}</div></details>
</div>
