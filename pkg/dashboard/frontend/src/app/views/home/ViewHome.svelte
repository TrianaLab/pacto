<script lang="ts">
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  // The Home and full-screen map (#v-overview .page: header and headline, the to do list beside the drawing and its
  // controls, the folds and one closing line; the whole fleet adds its installations and coverage). The figures are the server's:
  // the match tally and totals of fleet-map, the attention list of fleet-attention, the asOf and sources of the poll. A
  // figure the server cannot answer says unknown, never zero. Controls write the address, so reload,
  // back and share keep the view.
  import FleetMap from '../../map/FleetMap.svelte';
  import ShowChip from './ShowChip.svelte';
  import FedSection from './FedSection.svelte';
  import RenderOvLead from './RenderOvLead.svelte';
  import MapList from './MapList.svelte';
  import OvFolds from './OvFolds.svelte';
  import SecLens from './SecLens.svelte';
  import OvChip from './OvChip.svelte';
  import RenderDrill from './RenderDrill.svelte';
  import RenderBelow from './RenderBelow.svelte';
  import { SCOPE, LENS_SHOW } from '../../kit/scope.ts';
  import { GAP_KINDS, toggleGap, type GapKind } from '../../../lib/fleetMap/modes';
  import { scopeQuery, type HomeExtra } from '../../data/api/home.ts';
  import HomeLead from './HomeLead.svelte';
  import { groupOf } from '../../data/api/map.ts';
  import { fmt, plural, withQ } from '../../kit/kit.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { frame, srcTally } from '../../data/frame.svelte.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../../lib/api.ts';
  import type { Route } from '../../router.ts';
  // extra: the lead, folds and closing line's reads; a promise paints the page first and fills them in once it answers (r4 M1)
  type Props = { map: FleetMapAnswer; attention: ProductAttentionList; extra: HomeExtra | Promise<HomeExtra>; route: Route };
  let { map, attention, extra: extraIn, route }: Props = $props();
  const UNREAD: HomeExtra = { inflight: null, wins: null, externals: null, teams: [], clusters: null };
  let read = $state<HomeExtra | null>(null);
  // a re-read (a live tick, a query change) keeps the last answer drawn until the new one lands: the folds patch in place
  $effect(() => { const e = extraIn; if (e instanceof Promise) void e.then((x) => { if (extraIn === e) read = x; }, () => {}); });
  const extra = $derived(extraIn instanceof Promise ? read ?? UNREAD : extraIn);

  const fs = $derived(route.query.get('full') === '1');
  const p = $derived(route.query);
  const group = $derived(groupOf(p));
  // the map lens is ?layer= (home-07): it once shared ?show= with the team scope, so picking Expected dropped the team;
  // an old link's ?show=expected still reads as the lens, and a lens click clears it
  const lens = $derived((['expected', 'observed'].find((v) => v === (p.get('layer') || p.get('show'))) ?? 'both') as 'both' | 'expected' | 'observed');
  const only = $derived(p.get('only') === '1');
  // setMode('gaps') on the headline tile: the map emphasises what is declared but not observed, observed but
  // not declared and what lacks evidence, on the Both lens, in place; a second
  // press clears it, and Only problems replaces it
  let gapsOn = $state(false);
  // the gap kinds the mode bar's chips keep: the last one stays, so the mode always shows something
  let gapKinds = $state<Set<GapKind>>(new Set(GAP_KINDS));
  const gaps = $derived(gapsOn && lens === 'both' && !only);
  const GAPCHIP = [['eno', 'expected-only', 'dash', 'var(--c-info)', 'Expected, not observed'], ['one', 'observed-only', 'dot', 'var(--c-warn)', 'Observed, not expected'], ['ins', 'insufficient', 'dot', 'var(--c-neutral)', 'Insufficient evidence']] as const;
  function kpiPress() { if (gaps) { gapsOn = false; return; } gapsOn = true; if (lens !== 'both' || only) ovGo({ layer: '', only: '', ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) }); }
  const sec = $derived(p.get('lens') === 'security');
  const ovGo = (o: Record<string, string>) => (location.hash = withQ('#/', o));
  $effect(() => {
    document.body.classList.toggle('fs', fs);
    document.title = (fs ? 'Fleet map, full screen' : 'Home') + ' - Pacto';
    return () => document.body.classList.remove('fs');
  });

  // the headline: matched over what Pacto can observe; with nothing observable the match is unknown, never 0%
  const M = $derived(map.match);
  const f = $derived.by(() => { const s = M?.services, d = M?.dependencies; const a = (k: 'matched' | 'expectedOnly' | 'observedOnly' | 'insufficient') => (s?.[k] ?? 0) + (d?.[k] ?? 0); return { matched: a('matched'), eno: a('expectedOnly'), one: a('observedOnly'), ins: a('insufficient') }; });
  const KSEG = [['matched', 'var(--c-ok)', 'Matched'], ['eno', 'var(--c-info)', 'Expected, not observed'], ['one', 'var(--c-warn)', 'Observed, not expected'], ['ins', null, 'Insufficient evidence']] as const;
  const T = $derived(map.totals);
  // afterHeadline: contract completeness from fleet-map's knowledge tally; none judged reads unknown
  const C = $derived(map.knowledge?.contractCompleteness);
  const SECT: Record<string, string> = { interfaces: 'interface documents', configuration: 'configuration schema' };
  const miss = $derived((C?.mostMissing ?? []).slice(0, 3).map((m) => `${SECT[m.section] ?? m.section} ${fmt(m.count)}`).join(' · '));
  const sev = $derived(attention.severities);
  const SEV = [['errors', 'err', '✕', 'Error'], ['warnings', 'warn', '▲', 'Warning'], ['infos', 'info', 'i', 'Info']] as const;
  const cats = $derived([...(attention.categories ?? [])].sort((a, b) => b.count - a.count).slice(0, 4).map((c) => `${attentionCategoryLabel(c.category)} ${fmt(c.count)}`).join(' · '));
  const items = $derived(attention.items ?? []);
  const nErr = $derived(sev?.errors ?? 0);
  // the answer sentence in the Overview's own pattern; the groups with most errors from the map's own tallies
  const top = $derived([...(map.groups ?? [])].filter((g) => g.attention?.errors).sort((a, b) => b.attention.errors - a.attention.errors).slice(0, 2).map((g) => g.label || g.key));
  const sources = $derived(frame.sources);
  // one line closes the page: what the gate stopped before prod in the last 24 hours, from the run records
  const stopped = $derived(extra.wins?.find((w) => w.k === 'breaking')?.n ?? 0);
  // the scope decides between what needs you (your team: the queue beside the map) and the whole fleet (installations,
  // the platform and its decisions first, coverage folded)
  const hash = $derived('#' + route.path + '?' + route.query.toString());
  const sc = $derived((void hash, SCOPE.get()));
  const sq = $derived((void hash, scopeQuery()));
  const fleet = $derived(sc === 'fleet');
  // meMap/enterMe: Home with Me or My teams (and #/me) is the calm map beside your queue; its stylesheet hides
  // the answer, the tiles, the legend and the rail under body.me-mode, and the class never outlives Home
  $effect(() => {
    document.body.classList.toggle('me-mode', !fs && !fleet);
    return () => document.body.classList.remove('me-mode');
  });
</script>

<!-- Esc leaves Gaps only, as the mode bar says -->
<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && gaps && !document.querySelector('.drill, [role=dialog][aria-modal=true]')) gapsOn = false; }} />

<div class="page">
  <PageHeader title={fs ? 'Fleet map' : 'Home'} hId="title" asOf={map.meta?.asOf}>
    <!-- full screen keeps the header one line, so the map is the screen tall: what the down sources may miss stays on Home -->
    {#snippet tail()}{#if sources}{' · '}<a href="#/sources" data-src-tally>{srcTally(fs ? { total: sources.total, down: sources.down } : sources)}</a>{/if}{/snippet}
    {#snippet actions()}{#if !fs}<ShowChip teams={extra.teams} row={false} />{/if}{/snippet}
  </PageHeader>
  {#if !fs}<HomeLead />{/if}
  <!-- full screen hides the lead, never the installations -->
  {#if fleet}<FedSection {map} {group} kids={extra.installations} name={frame.portal?.name || 'this installation'} />{/if}
  {#if fleet && !fs}<RenderOvLead />{/if}
  {#snippet answerTiles()}
  <!-- setLayout('graph') hides the answer and the tiles: full screen is the map -->
  <p class="answer" id="answer" hidden={fs}>{#if nErr}<strong>Yes.</strong> {plural(nErr, 'error')} and {plural(sev?.warnings ?? 0, 'warning')} are open{#if top.length}. Most in {top.join(' and ')}{/if}.{:else if attention.meta?.completeness === 'complete'}<strong>No. All clear.</strong>{:else}<strong>No error is known.</strong> Pacto's view is {attention.meta?.completeness || 'unknown'}, so a missing problem is unknown.{/if}</p>
  {/snippet}
  {#snippet tilesBlock()}
  <section class="tiles" id="tiles" aria-label="Headline figures" hidden={fs}>
    <button type="button" class="tile" id="kpi" aria-pressed={gaps} aria-describedby="kpi-sub" onclick={kpiPress}>
      <span class="tile-label">Declared ↔ observed match</span>
      <span class="tile-value" id="kpi-v">{#if M?.percent != null}{M.percent}%<small>of what Pacto can observe</small>{:else}Unknown<small>Pacto observes nothing it can match yet</small>{/if}</span>
      <span class="tile-fig" id="kpi-spark"><svg width="120" height="40" aria-hidden="true"></svg></span>
      <span class="tile-sub" id="kpi-sub">{M?.coverage ?? 0}% observed coverage · unknown never counts as matched</span>
      <span class="wide"><span class="segbar" id="kpi-bar" aria-hidden="true">{#each KSEG as [k, c] (k)}{#if c}<span style="--bg:{c};flex:{f[k]}"></span>{:else}<span class="h" style="flex:{f[k]}"></span>{/if}{/each}</span><span class="keys" id="kpi-keys">{#each KSEG as [k, c, l] (k)}<span>{#if c}<i style="--bg:{c}"></i>{:else}<i class="h"></i>{/if}{l} <b>{fmt(f[k])}</b></span>{/each}</span></span>
    </button>
    <a id="cmp-tile" class="tile" href="#/services?gap=any"><span class="tile-label">Contract completeness</span><span class="tile-value">{#if C?.judged}{Math.round((C.fullyDescribed / C.judged) * 100)}%<small>of judged services fully described</small>{:else}Unknown<small>Pacto judges no contract yet</small>{/if}</span><span class="tile-fig"><svg width="120" height="40" aria-hidden="true"></svg></span>
    <span class="tile-sub">{fmt(C?.fullyDescribed ?? 0)} of {fmt(C?.judged ?? 0)} judged services{#if miss}. Most missing: {miss}{/if}</span>
    <span class="wide"><span class="segbar" aria-hidden="true"><span style="--bg:var(--c-ok);flex:{C?.fullyDescribed ?? 0}"></span><span style="--bg:var(--c-info);flex:{(C?.judged ?? 0) - (C?.fullyDescribed ?? 0)}"></span></span><span class="keys"><span><i style="--bg:var(--c-ok)"></i>Fully described <b>{fmt(C?.fullyDescribed ?? 0)}</b></span><span><i style="--bg:var(--c-info)"></i>Partly described <b>{fmt((C?.judged ?? 0) - (C?.fullyDescribed ?? 0))}</b></span></span></span></a>
    <div class="tile">
      <span class="tile-label">Services</span>
      <span class="tile-value" id="svc-v">{fmt((T?.services ?? 0) + (T?.externals ?? 0))}</span>
      <span class="tile-sub" id="svc-sub">{fmt((T?.services ?? 0) - (T?.inferred ?? 0))} declared, {fmt(T?.inferred ?? 0)} inferred, {fmt(T?.externals ?? 0)} external</span>
      <span class="wide"><span class="segbar" id="svc-bar" aria-hidden="true"></span><span class="keys" id="svc-keys"></span></span>
    </div>
    <div class="tile">
      <span class="tile-label">Problems</span>
      <span class="wide sev-row" id="att-row" style="margin-top:0">{#each SEV as [k, cls, g, word] (k)}{@const n = sev?.[k] ?? 0}<span class="sev {cls}"><span class="n">{fmt(n)}</span><span class="g" aria-hidden="true">{g}</span>{k === 'infos' ? 'Info' : word + (n === 1 ? '' : 's')}</span>{/each}</span>
      <span class="tile-sub" id="att-cats" style="--fg:var(--c-text-2)">{cats}</span>
    </div>
  </section>
  {/snippet}
  {#if fleet && !fs}<Fold id="ov-cov" title="Coverage and match" summary="what runs vs its contract">{@render answerTiles()}{@render tilesBlock()}</Fold>{/if}

<FleetMap scope={sq} items={fs ? null : items} done={extra.done} {fs} gaps={gaps ? gapKinds : null}>{#snippet head()}
  <OvChip {hash} />
  <div class="modebar" id="modebar" hidden={!sec && !gaps} role="status">{#if gaps}<b>Gaps only.</b> Everything that matches is dimmed. {#each GAPCHIP as [k, g, ln, col, l] (k)}<button type="button" class="chip" data-gap={k} aria-pressed={gapKinds.has(g)} onclick={() => (gapKinds = toggleGap(gapKinds, g))}><span class="ln {ln}" style="--bd:{col}"></span>{l} {fmt(f[k])}</button>{/each} <button type="button" class="btn" data-clear onclick={() => (gapsOn = false)}>Show everything</button> <span class="more">Esc</span>{:else if sec}{@const V = extra.sec}{@const A = V?.advisories ?? []}<b>Security.</b> {#if V}{plural(V.total, 'open advisory', 'open advisories')} in the running revisions{#if A[0]}, the worst <a href="#/vulnerabilities/{encodeURIComponent(A[0].id)}">{A[0].id}</a> ({A[0].severity}){/if}; {plural(V.unknown, 'service')} Unknown (no SBOM or no fresh scan), never clean. The drawing does not colour services by vulnerability: the lists below name the open advisories and the exceptions in force, and each service's Security section reads its evidence.{:else}Pacto reads no vulnerability evidence for a running revision, so every service is Unknown, never clean.{/if} <a class="btn" href={withQ('#/', { lens: '' })}>Show everything</a>{/if}</div>
  {#if sec && extra.sec}<SecLens V={extra.sec} base={hash} asOf={map.meta?.asOf} exc={p.get('exc') ?? ''} />{/if}
{/snippet}</FleetMap>
  <!-- full screen is the map alone, the screen tall: the answer under it stays on Home -->
  {#if !fs}<MapList {map} {group} clusters={extra.clusters} {hash} />{/if}
  {#if !fs}<OvFolds {items} externals={extra.externals} {group} {hash} {map} truncated={attention.truncated} total={attention.total} carriers={extra.sec?.carriers} />{/if}
  {#if fleet && !fs}<RenderBelow {map} {attention} {extra} />{/if}
  {#if !fs}<p class="home-stopped" id="home-stopped"><span>{#if extra.wins}Last 24 h: {stopped ? `${plural(stopped, 'breaking change')} stopped before prod.` : 'no breaking change stopped before prod.'}{:else}Pacto reads no run records here, so what it stopped before prod is unknown.{/if}</span> <a class="btn sm" href="#/delivery">Open Delivery</a></p>{/if}
</div>
<RenderDrill {items} />
