<script lang="ts">
  // The one fleet view (#600 M15n3): Home, the full-screen map and a service page draw the fleet with the same controls
  // (Search, Group by, Show, Only problems, Security), the same isometric stage and the same problems beside it. The
  // whole fleet is one platform per group (scenes.ts fleetScene, over the server's map answer and the first page of each
  // drawn group); a focus (a search hit, ?focus=, a model, a problem, the service page) is a state of the view that draws
  // the service's neighbourhood (scenes.ts neighbourhood). The problems list holds what the drawing shows: the whole
  // fleet, or the focused service and its neighbours. Controls write the address, so reload, back and share keep the view.
  import { untrack, type Snippet } from 'svelte';
  import IsoStage from '../iso/IsoStage.svelte';
  import QSuggest from './QSuggest.svelte';
  import MeQueueHTML from './MeQueueHTML.svelte';
  import { fleetScene, neighbourhood, drawnGroups } from '../iso/scenes.ts';
  import { scene, LOD_FLOOR, type INode, type St } from '../iso/geo.ts';
  import { areaHooks } from '../hooks.ts';
  import { fleetStore, groupOf, groupByOf, type FleetMapStore, type MapScope } from '../data/api/map.ts';
  import { problemsOf, itemPk, readAttention, readDecisions, type Decision } from '../data/api/home.ts';
  import type { ServiceModel } from '../data/api/entity.ts';
  import { focus, focusService, exitFocus, setFocus } from './focus.svelte.ts';
  import { LENS_SHOW } from '../kit/scope.ts';
  import { fmt, plural, q, withQ, pathOf, navTo } from '../kit/kit.ts';
  import { attentionCategoryLabel } from '../../lib/entityLabels';
  import type { GapKind } from '../../lib/fleetMap/modes';
  import type { ProductAttentionList } from '../../lib/api.ts';
  type Item = NonNullable<ProductAttentionList['items']>[number];

  // items and decisions: Home passes what it read; elsewhere the view reads them (the same cached reads). svc: the
  // service page's service, the view's focus on arrival. gaps: Home's Gaps mode. head: what the page shows between the
  // controls and the drawing (Home's mode bar and summary).
  // store: the shared fleet store (a test passes its own)
  type Props = { store?: FleetMapStore; scope?: MapScope; items?: Item[] | null; decisions?: Decision[] | null; done?: { t: string; at: string }[] | null; fs?: boolean; svc?: ServiceModel | null; revision?: Rev | null; gaps?: ReadonlySet<GapKind> | null; head?: Snippet };
  // revision: the contract-revision page's revision of svc (#600 M15r): the focus on svc draws that revision, its state and the
  // targets that run it, so the revision page uses this one view instead of a neighbourhood of its own
  type Rev = { ver: string; state: St; targets: ServiceModel['targets']; note?: string };
  let { store = fleetStore, scope = {}, items = null, decisions, done = null, fs = false, svc = null, revision = null, gaps = null, head }: Props = $props();

  const p = $derived(q());
  const group = $derived(groupOf(p));
  const groupBy = $derived(groupByOf(p));
  const lens = $derived((['expected', 'observed'].find((v) => v === (p.get('layer') || p.get('show'))) ?? 'both') as 'both' | 'expected' | 'observed');
  const scoped = $derived(!!p.get('show') && !LENS_SHOW.has(p.get('show') ?? ''));
  const only = $derived(p.get('only') === '1');
  const sec = $derived(p.get('lens') === 'security');
  const inf = $derived(p.get('inf') !== '0');
  // a team or domain picked in the find box (?domain=<name>, ?team=<name>) narrows the drawing to its group
  const pick = $derived(group === 'env' ? '' : p.get(group) ?? '');
  // a control writes the address of the page the view is on
  const go = (o: Record<string, string>) => (location.hash = withQ('#' + pathOf(), o));
  const layerGo = (v: string) => go({ layer: v, ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) });

  // the map answer and the pages of the groups drawn; every arrival redraws
  let rev = $state(0);
  untrack(() => (store.onChange = () => rev++));
  const scopeKey = $derived(`${scope.scope ?? ''}:${scope.teams ?? ''}`);
  $effect(() => { void scopeKey; const g = groupBy; void store.load(g, '', untrack(() => scope)).then(() => rev++); });
  const answer = $derived((void rev, store.answer));
  const groups = $derived((answer?.groups ?? []).filter((g) => !pick || g.label === pick || g.key === pick || g.key.endsWith(':' + pick)));
  $effect(() => { if (answer && !focus.S) store.request(1, drawnGroups(groups, lens)); });

  // the problems: Home's list, or the same read; a focus narrows them to the service and its neighbours
  let readItems = $state<Item[] | null>(null);
  let readDec = $state<Decision[] | null>(null);
  $effect(() => { if (items) return; let live = true; readAttention().then((a) => { if (live) readItems = a.items ?? []; }, () => { if (live) readItems = []; }); return () => { live = false; }; });
  $effect(() => { if (decisions !== undefined) return; let live = true; void readDecisions().then((d) => { if (live) readDec = d; }); return () => { live = false; }; });
  const its = $derived(items ?? readItems ?? []);
  const S = $derived(focus.S);
  const near = $derived(S ? new Set([S.name, ...S.consumers.map((c) => c.name), ...S.deps.map((d) => d.name), ...(S.seenCallers ?? []).map((c) => c.name)]) : null);
  const probs = $derived.by(() => {
    const all = problemsOf(its);
    if (!S || !near) return all;
    // the service's own problems (its page read them) after what the attention list holds, once per problem
    return [...new Map([...all.filter((x) => near.has(x.v.name)), ...S.problems].reverse().map((x) => [x.pk, x])).values()].reverse();
  });
  const decs = $derived.by(() => { const d = decisions !== undefined ? decisions : readDec; return d && near ? d.filter((x) => near.has(x.service)) : d; });

  // hover on a problem lights its model; selecting it (focus, click) focuses the drawing on its service
  let hiName = $state('');
  function onhi(pk: string | null, pan: boolean) {
    const pb = pk ? probs.find((x) => x.pk === pk) : undefined;
    hiName = pb?.v.name ?? '';
    if (!pan || !pb || S?.name === pb.v.name) return;
    void focusService(pb.v.name, { item: its.find((x) => itemPk(x) === pk) ?? null });
  }

  // this view owns the focus from now on; a focus another page left (a service page's) is not this page's
  const me = {};
  untrack(() => { focus.owner = me; if (!svc) exitFocus(); });
  // the focus: ?focus=<service> on arrival, the service page's own service, Escape or the crumb back to the whole fleet
  // the context bar's service (?ctx=svc:<name>) is a focus too: what is related to it is its neighbourhood
  $effect(() => { focus.store = store; const c = p.get('ctx') ?? '', f = p.get('focus') || (c.startsWith('svc:') ? c.slice(4) : ''); if (f) void untrack(() => focusService(f)); });
  $effect(() => { const m = svc; if (m) untrack(() => setFocus(m)); });
  let focusLive = $state('');
  $effect(() => { const s = focus.S; untrack(() => { focusLive = s ? `Focus on ${s.name}: ${plural(s.consumers.length, 'service')} call it, it calls ${plural(s.deps.length, 'dependency', 'dependencies')}. Escape returns to the whole fleet.` : ''; }); });
  function leaveFocus() {
    exitFocus(); hiName = '';
    if (q().has('focus')) history.replaceState(null, '', withQ(location.hash, { focus: null }));
  }
  // a model of the whole fleet focuses the drawing on it; one Pacto cannot focus opens its page
  function onPick(n: INode) {
    if (S || n.more || !n.href) return false;
    void focusService(n.pk || n.name).then((ok) => { if (!ok && n.href) navTo(n.href); });
    return true;
  }
  const mode = $derived(gaps ? { kind: 'gaps' as const, gaps } : sec ? { kind: 'security' as const } : only ? { kind: 'problems' as const } : null);
  const build = (o: { far: boolean }) => {
    if (S) {
      const mine = revision && svc && S.name === svc.name ? revision : null;
      const sc = neighbourhood(S, { far: o.far, by: groupBy === 'team' ? 'team' : groupBy === 'environment' ? 'env' : 'domain', ...(mine ? { ver: mine.ver, state: mine.state, targets: mine.targets } : {}) });
      return mine?.note ? { ...sc, note: mine.note } : sc;
    }
    void rev;
    return fleetScene({ groups, ribbons: answer?.ribbons ?? [], groupBy, lens, mode, hi: hiName, inferred: inf, clusterName: (id) => answer?.meta?.clusters?.find((c) => c.id === id)?.name, page: (k) => { const pg = store.page(k); return pg && { nodes: pg.nodes, total: pg.total }; } });
  };
  // the bench (window.__perf.bench): the time to lay out the drawing the view shows, p50, p95 and max over the runs
  function bench(runs = 240) {
    const t: number[] = [];
    for (let i = 0; i < runs; i++) { const t0 = performance.now(); scene(untrack(() => build({ far: false }))); t.push(performance.now() - t0); }
    const s2 = t.sort((a, b) => a - b), at = (f: number) => +s2[Math.min(s2.length - 1, Math.floor(s2.length * f))].toFixed(2);
    return { all: { n: s2.length, p50: at(0.5), p95: at(0.95), max: at(1) } };
  }
  $effect(() => { areaHooks.bench = bench; return () => { if (areaHooks.bench === bench) delete areaHooks.bench; }; });
  const crumb = $derived(S ? `${S.domain || 'no domain'} › ${focus.item ? `${attentionCategoryLabel(focus.item.category)}: ${S.name}` : S.name}` : pick ? pick : '');
  const label = $derived(S ? `Neighbourhood of ${S.name}` : `The fleet grouped by ${groupBy}`);

  // f toggles full screen unless the reader is typing; full screen keeps the query and the focus
  const fsHash = () => { const qs = new URLSearchParams(location.hash.split('?')[1] ?? ''); if (S && !fs) qs.set('focus', S.name); const s = qs.toString(); return (fs ? '#/' : '#/graph') + (s ? '?' + s : ''); };
  const toggleFs = () => (location.hash = fsHash());
  const keys = (e: KeyboardEvent) => {
    if (document.querySelector('.drill, [role=dialog][aria-modal=true]')) return;
    if (e.key === 'Escape' && focus.S && !svc) { e.preventDefault(); leaveFocus(); return; }
    if (e.key === 'Escape' && fs && !e.defaultPrevented && !document.querySelector('#search .spal')) { e.preventDefault(); toggleFs(); return; }
    const el = e.target as HTMLElement;
    if (e.key !== 'f' || e.metaKey || e.ctrlKey || e.altKey || el.closest?.('input, textarea, select, [contenteditable]')) return;
    e.preventDefault(); toggleFs();
  };
  $effect(() => { if (fs) requestAnimationFrame(() => document.getElementById('summary')?.scrollIntoView?.({ block: 'start' })); });
  $effect(() => () => { if (focus.owner === me) { exitFocus(); focus.store = null; focus.owner = null; } store.onChange = () => {}; });
  const GROUPS = [['domain', 'Domain'], ['team', 'Team'], ['env', 'Environment']] as const;
</script>

<svelte:window onkeydown={keys} />
<div class="bar" role="toolbar" aria-label="Fleet controls">
  <QSuggest />
  <span class="grp"><span class="k" id="grp-k">Group by</span>
    <span class="seg" role="group" aria-labelledby="grp-k" id="seg-group">{#each GROUPS as [v, l] (v)}<button type="button" data-v={v} aria-pressed={group === v} title={v === 'env' ? 'Each environment with its clusters inside and the services where they run' : undefined} onclick={() => go({ group: v, page: '' })}>{l}</button>{/each}</span></span>
  <span class="grp"><span class="k" id="lens-k">Show</span>
    <span class="seg" role="group" aria-labelledby="lens-k" id="seg-lens">
      <button type="button" data-v="both" aria-pressed={lens === 'both' && !scoped} title="What contracts declare and what runs, with the differences marked" onclick={() => go({ layer: '', show: '' })}>Both</button><button type="button" data-v="expected" aria-pressed={lens === 'expected'} title="Only what contracts declare" onclick={() => layerGo('expected')}>Expected</button><button type="button" data-v="observed" aria-pressed={lens === 'observed'} title="Only what Pacto sees running and calling: observed and inferred" onclick={() => layerGo('observed')}>Observed</button>
    </span></span>
  <button type="button" class="btn" id="only-problems" aria-pressed={only} onclick={() => go({ only: only ? '' : '1' })}>Only problems</button><button type="button" class="btn" id="sec-lens" aria-pressed={sec} title="List the open advisories and the exceptions in force; the map does not colour services by vulnerability" onclick={() => go({ lens: sec ? '' : 'security', only: '' })}>Security</button>
  <label class="chk"><input type="checkbox" id="show-inf" checked={inf} onchange={(e) => go({ inf: e.currentTarget.checked ? '' : '0' })}> <span id="inf-label">Show inferred ({fmt(answer?.totals?.inferred ?? 0)})</span></label>
</div>
{@render head?.()}
<div class="mapwrap has-q fleet-view" id="mapwrap" data-group={groupBy} data-focus={S?.name ?? ''}>
  <MeQueueHTML {probs} decisions={decs} {done} {onhi} />
  <div class="graph">
    {#if answer || S}<IsoStage cls="iso-fleet" {label} floor={S ? undefined : LOD_FLOOR} up="Whole fleet" crumb={crumb || undefined} onUp={crumb ? (S ? leaveFocus : () => go({ [group]: '' })) : undefined} {build} {onPick}>{#snippet tools()}<button type="button" class="btn sm" id="map-fs" aria-keyshortcuts="f" onclick={toggleFs}>{fs ? '← Exit full screen' : 'Full screen'}</button>{/snippet}</IsoStage>
    {:else if store.error}<p class="empty" role="alert">Pacto could not read the fleet: {store.error}</p>{:else}<p class="empty">Reading the fleet…</p>{/if}
    <div class="visually-hidden" aria-live="polite" id="live">{focusLive}</div>
  </div>
</div>
