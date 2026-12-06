<script lang="ts">
  // The mockup's Home and full-screen map (#v-overview .page: header, answer, headline tiles, map controls, summary, the
  // fleet map and its legend), markup character for character apart from Svelte syntax. The figures are the server's:
  // the match tally and totals of fleet-map, the attention list of fleet-attention, the asOf and sources of the poll. A
  // figure the server cannot answer says unknown, never zero. Controls write the address (the mockup's ovGo), so reload,
  // back and share keep the view.
  import FleetMap from '../../map/FleetMap.svelte';
  import QSuggest from '../../map/QSuggest.svelte';
  import ShowChip from './ShowChip.svelte';
  import HomeNow from './HomeNow.svelte';
  import WfyMount from './WfyMount.svelte';
  import FedSection from './FedSection.svelte';
  import RenderOvLead from './RenderOvLead.svelte';
  import WinsCard from './WinsCard.svelte';
  import MeLine from './MeLine.svelte';
  import MeQueueHTML from './MeQueueHTML.svelte';
  import MapList from './MapList.svelte';
  import OvFolds from './OvFolds.svelte';
  import OvChip from './OvChip.svelte';
  import RenderDrill from './RenderDrill.svelte';
  import RenderBelow from './RenderBelow.svelte';
  import { focus, focusService, exitFocus } from '../../map/focus.svelte.ts';
  import { svcLink } from '../../kit/selection.ts';
  import { SCOPE, LENS_SHOW } from '../../kit/scope.ts';
  import { GAP_KINDS, toggleGap, type GapKind } from '../../../lib/fleetMap/modes';
  import { problemsOf, itemPk, scopeQuery, type HomeExtra } from '../../data/api/home.ts';
  import { isSpecial } from '../../../lib/fleetMap/lens';
  import { fmt, plural, withQ, asOfText } from '../../kit/kit.ts';
  import { attentionCategoryLabel } from '../../../lib/entityLabels';
  import { live } from '../../../lib/live.svelte.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import type { FleetMapStore, GroupBy } from '../../data/api/map.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../../lib/api.ts';
  import type { Route } from '../../router.ts';
  type Props = { store: FleetMapStore; map: FleetMapAnswer; attention: ProductAttentionList; extra: HomeExtra; route: Route };
  let { store, map, attention, extra, route }: Props = $props();

  const fs = $derived(route.seg[0] === 'graph');
  const p = $derived(route.query);
  const group = $derived((['domain', 'team', 'cluster', 'env'].includes(p.get('group') ?? '') ? p.get('group') : 'domain') as string);
  const groupBy = $derived((group === 'env' ? 'environment' : group) as GroupBy);
  // the map lens is ?layer= (home-07): it once shared ?show= with the team scope, so picking Expected dropped the team;
  // an old link's ?show=expected still reads as the lens, and a lens click clears it
  const lens = $derived((['expected', 'observed'].find((v) => v === (p.get('layer') || p.get('show'))) ?? 'both') as 'both' | 'expected' | 'observed');
  const layerGo = (v: string) => ovGo({ layer: v, ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) });
  // show also carries the scope (Showing: everything is show=all), as in the mockup: Both is the pressed choice only on
  // the default scope, and pressing it under another scope leads back to the default, as the mockup does
  const scoped = $derived(!!p.get('show') && !LENS_SHOW.has(p.get('show') ?? ''));
  const only = $derived(p.get('only') === '1');
  // the mockup's setMode('gaps') on the headline tile: the map emphasises what is declared but not observed, observed but
  // not declared and what lacks evidence, on the Both lens, in place (the mockup's S.emph, never the address); a second
  // press clears it, and Only problems replaces it
  let gapsOn = $state(false);
  // the gap kinds the mode bar's chips keep (the mockup's S.gapKinds): the last one stays, so the mode always shows something
  let gapKinds = $state<Set<GapKind>>(new Set(GAP_KINDS));
  const gaps = $derived(gapsOn && lens === 'both' && !only);
  const GAPCHIP = [['eno', 'expected-only', 'dash', 'var(--c-info)', 'Expected, not observed'], ['one', 'observed-only', 'dot', 'var(--c-warn)', 'Observed, not expected'], ['ins', 'insufficient', 'dot', 'var(--c-neutral)', 'Insufficient evidence']] as const;
  function kpiPress() { if (gaps) { gapsOn = false; return; } gapsOn = true; if (lens !== 'both' || only) ovGo({ layer: '', only: '', ...(LENS_SHOW.has(p.get('show') ?? '') ? { show: '' } : {}) }); }
  const sec = $derived(p.get('lens') === 'security');
  const inf = $derived(p.get('inf') !== '0');
  const ovGo = (o: Record<string, string>) => (location.hash = withQ('#' + (fs ? '/graph' : '/'), o));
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
  // the mockup's afterHeadline: contract completeness from fleet-map's knowledge tally; none judged reads unknown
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
  const groups = $derived((map.groups ?? []).filter((g) => !isSpecial(g)).length);
  // the mockup's summary line: services, external, dependencies (every judged dependency of the match) and the groups
  const GN: Record<string, [string, string]> = { domain: ['domain', 'domains'], team: ['team', 'teams'], cluster: ['cluster', 'clusters'], env: ['environment', 'environments'] };
  const sumParts = $derived.by((): [number, string][] => {
    const w = (n: number, one: string, many: string) => [n, n === 1 ? one : many] as [number, string];
    const d = M?.dependencies; const deps = d ? d.matched + d.expectedOnly + d.observedOnly + d.insufficient : null;
    return [w(T?.services ?? 0, 'service', 'services'), w(T?.externals ?? 0, 'external', 'external'), ...(deps == null ? [] : [w(deps, 'dependency', 'dependencies')]), w(groups, ...GN[group])];
  });
  // the scope decides between what needs you (your team: the queue beside the map) and the whole fleet (installations,
  // the platform and its decisions first, coverage folded), as the mockup's renderView does
  const hash = $derived('#' + route.path + '?' + route.query.toString());
  const sc = $derived((void hash, SCOPE.get()));
  const sq = $derived((void hash, scopeQuery()));
  const fleet = $derived(sc === 'fleet');
  // the mockup's meMap/enterMe: Home with Me or My teams (and #/me) is the calm map beside your queue; its stylesheet hides
  // the answer, the tiles, the legend and the rail under body.me-mode, and the class never outlives Home
  $effect(() => {
    document.body.classList.toggle('me-mode', !fs && !fleet);
    return () => document.body.classList.remove('me-mode');
  });
  const probs = $derived(problemsOf(items));
  // the queue's highlighted item on the map (the mockup's meHi): pan counts the moves that fly to it
  let hiPk = $state<string | null>(null);
  let hiPan = $state(0);
  const hi = $derived.by(() => {
    const it = hiPk && !fleet && !fs ? items.find((x) => itemPk(x) === hiPk) : undefined, pb = it && probs.find((x) => x.pk === hiPk);
    return it && pb ? { name: pb.v.name, label: attentionCategoryLabel(it.category), pan: hiPan } : null;
  });
  const onhi = (pk: string | null, pan: boolean) => { hiPk = pk; if (pan) hiPan++; };
  const Fo = $derived(focus.L);
  const fi = $derived(focus.item);
</script>

<!-- Esc leaves Gaps only, as the mockup's mode bar says -->
<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && gaps && !document.querySelector('.drill, [role=dialog][aria-modal=true]')) gapsOn = false; }} />

<div class="page">
  <div class="ph">
    <h1 id="title">{fs ? 'Fleet map' : 'Home'}</h1>
    <span class="asof">{#if live.asOf || map.meta?.asOf}as of <span class="asof-t">{asOfText(map.meta?.asOf || live.asOf)}</span>{/if}{#if sources}{' · '}{sources.current} of {sources.total} sources{/if}</span>
    <span class="ph-actions"><a class="btn" href="#/changes">Check a change</a></span>
  </div>
  {#if !fs}<ShowChip teams={extra.teams} />
  <HomeNow inflight={extra.inflight} now={extra.now} sec={extra.sec} />
  <!-- the queue beside the map holds Waiting for you on any scope but the fleet's: two lists with one heading and two counts was home-11 -->
  {#if fleet}<WfyMount decisions={extra.inflight?.decisions ?? null} />{/if}{/if}
  <p class="purpose" hidden={fleet}>The whole fleet: what is wrong and where.</p>
  <!-- full screen hides the lead, never the installations (the mockup's body.fs #ov-lead) -->
  {#if fleet}<FedSection {map} {group} kids={extra.installations} name={frame.portal?.name || 'this installation'} />{/if}
  {#if fleet && !fs}<RenderOvLead {extra} />{/if}
  {#snippet answerTiles()}
  <!-- the mockup's setLayout('graph') hides the answer and the tiles: full screen is the map -->
  <p class="answer" id="answer" hidden={fs}>{#if nErr}<strong>Yes.</strong> {plural(nErr, 'error')} and {plural(sev?.warnings ?? 0, 'warning')} need someone{#if top.length}. Most in {top.join(' and ')}{/if}.{:else if attention.meta?.completeness === 'complete'}<strong>No. All clear.</strong>{:else}<strong>No error is known.</strong> Pacto's view is {attention.meta?.completeness || 'unknown'}, so a missing problem is unknown.{/if}</p>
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
      <span class="tile-label">Needs attention</span>
      <span class="wide sev-row" id="att-row" style="margin-top:0">{#each SEV as [k, cls, g, word] (k)}{@const n = sev?.[k] ?? 0}<span class="sev {cls}"><span class="n">{fmt(n)}</span><span class="g" aria-hidden="true">{g}</span>{k === 'infos' ? 'Info' : word + (n === 1 ? '' : 's')}</span>{/each}</span>
      <span class="tile-sub" id="att-cats" style="--fg:var(--c-text-2)">{cats}</span>
    </div>
  </section>
  {/snippet}
  {#if fleet || fs}<div id="me-bar" class="mebar" aria-label="What needs you" role="region"></div><details class="fold" id="ov-cov"><summary><b>Coverage and match</b><span class="more">what runs vs its contract</span></summary><div class="fold-b">{@render answerTiles()}{@render tilesBlock()}</div></details>
  {:else}{@render answerTiles()}<div id="me-bar" class="mebar" aria-label="What needs you" role="region">{#if !fleet && !fs}<WinsCard wins={extra.wins} id="me" compact /><MeLine n={probs.length + (extra.inflight?.decisions ?? []).filter((d) => d.mayDecide).length} services={T?.services ?? 0} asOf={map.meta?.asOf || live.asOf} />{/if}</div>{@render tilesBlock()}{/if}

  <div class="bar" role="toolbar" aria-label="Map controls">
    <QSuggest />
    <span class="grp"><span class="k" id="grp-k">Group by</span>
      <span class="seg" role="group" aria-labelledby="grp-k" id="seg-group">
        {#each [['domain', 'Domain'], ['team', 'Team'], ['cluster', 'Cluster'], ['env', 'Environment']] as [v, l] (v)}<button type="button" data-v={v} aria-pressed={group === v} onclick={() => ovGo({ group: v, page: '' })}>{l}</button>{/each}
      </span></span>
    <span class="grp"><span class="k" id="lens-k">Show</span>
      <span class="seg" role="group" aria-labelledby="lens-k" id="seg-lens">
        <button type="button" data-v="both" aria-pressed={lens === 'both' && !scoped} title="What contracts declare and what runs, with the differences marked" onclick={() => ovGo({ layer: '', show: '' })}>Both</button><button type="button" data-v="expected" aria-pressed={lens === 'expected'} title="Only what contracts declare" onclick={() => layerGo('expected')}>Expected</button><button type="button" data-v="observed" aria-pressed={lens === 'observed'} title="Only what Pacto sees running and calling: observed and inferred" onclick={() => layerGo('observed')}>Observed</button>
      </span></span>
    <button type="button" class="btn" id="only-problems" aria-pressed={only} onclick={() => { gapsOn = false; ovGo({ only: only ? '' : '1' }); }}>Only problems</button><button type="button" class="btn" id="sec-lens" aria-pressed={sec} title="Colour services by their highest open vulnerability; Unknown is hatched" onclick={() => ovGo({ lens: sec ? '' : 'security', only: '' })}>Security</button>
    <label class="chk"><input type="checkbox" id="show-inf" checked={inf} onchange={(e) => ovGo({ inf: e.currentTarget.checked ? '' : '0' })}> <span id="inf-label">Show inferred ({fmt(T?.inferred ?? 0)})</span></label>
  </div>

  <OvChip {hash} />
  <div class="modebar" id="modebar" hidden={!sec && !Fo && !gaps} role="status">{#if Fo}{@const c1 = Fo.columns.find((c) => c.hop === -2)?.total ?? 0}{@const c2 = Fo.columns.find((c) => c.hop === 2)?.total ?? 0}{@const hid = Fo.columns.reduce((a, c) => a + c.total - c.n, 0)}<b>Focus: <bdi>{Fo.focus.name}</bdi></b>{#if fi}{' · '}<span style="--fg:var(--c-{fi.severity === 'error' ? 'err' : fi.severity === 'warning' ? 'warn' : 'info'})">{fi.severity === 'error' ? '✕' : fi.severity === 'warning' ? '▲' : 'i'} {attentionCategoryLabel(fi.category)}</span>{/if} · {fmt(Fo.callers)} call it · it calls {fmt(Fo.callees)}{#if Fo.hops > 1}{' · '}one more hop: {fmt(c1)} and {fmt(c2)}{/if}{#if hid}{' · '}{fmt(hid)} not shown{/if}
      <button type="button" class="btn" data-hops aria-pressed={Fo.hops > 1} onclick={() => focusService(Fo.focus.key, { item: fi, hops: Fo.hops > 1 ? 1 : 2 })}>{Fo.hops > 1 ? 'Direct neighbours only' : 'Show one more hop'}</button>
      <button type="button" class="btn" data-open onclick={() => (location.hash = svcLink({ name: Fo.focus.name, external: Fo.focus.external }))}>Open service</button>
      <button type="button" class="chip" data-back aria-pressed="true" onclick={() => exitFocus()}>← Back to whole fleet</button> <span class="more">Esc</span>{:else if gaps}<b>Gaps only.</b> Everything that matches is dimmed. {#each GAPCHIP as [k, g, ln, col, l] (k)}<button type="button" class="chip" data-gap={k} aria-pressed={gapKinds.has(g)} onclick={() => (gapKinds = toggleGap(gapKinds, g))}><span class="ln {ln}" style="--bd:{col}"></span>{l} {fmt(f[k])}</button>{/each} <button type="button" class="btn" data-clear onclick={() => (gapsOn = false)}>Show everything</button> <span class="more">Esc</span>{:else if sec}{@const V = extra.sec}{@const A = V?.advisories ?? []}<b>Security.</b> {#if V}{plural(V.total, 'open advisory', 'open advisories')} in the running revisions{#if A[0]}, the worst <a href="#/vulnerabilities/{encodeURIComponent(A[0].id)}">{A[0].id}</a> ({A[0].severity}){/if}; {plural(V.unknown, 'service')} Unknown (no SBOM or no fresh scan), never clean. The map does not colour services by vulnerability yet: each service's Security section reads its evidence.{:else}Pacto reads no vulnerability evidence for a running revision, so every service is Unknown, never clean.{/if} <a class="btn" href={withQ('#' + (fs ? '/graph' : '/'), { lens: '' })}>Show everything</a>{/if}</div>

  <p class="summary" id="summary">{#each sumParts as [n, w], i (w)}{i ? ' · ' : ''}<b>{fmt(n)}</b> {w}{/each}</p>

  <FleetMap {store} {groupBy} pick={p.get(group) ?? ''} scope={sq} {lens} problems={only} gaps={gaps ? gapKinds : null} security={sec} {fs} {items} {hi} onclearhi={() => (hiPk = null)}>{#snippet queue()}{#if !fleet && !fs}<MeQueueHTML {probs} decisions={extra.inflight?.decisions ?? null} done={extra.done} {onhi} />{/if}{/snippet}</FleetMap>

  <div class="legend" id="legend">
    <span><i style="--bg:var(--c-ok)"></i>Compliant</span>
    <span><i style="--bg:var(--c-warn)"></i>Warning</span>
    <span><i style="--bg:var(--c-err)"></i>Not compliant</span>
    <span><i style="--bg:var(--c-neutral)"></i>Unknown</span>
    <span><i style="--bg:var(--c-info)"></i>Not judged</span>
    <span><i class="ring"></i>External system</span>
    <span class="lsep"></span>
    <span><i class="r2"></i>✕ Error</span>
    <span><i class="r1"></i>▲ Warning</span>
    <span class="lsep"></span>
    <span><span class="ln solid" style="--bd:var(--c-text-3)"></span>Matched</span>
    <span><span class="ln dash" style="--bd:var(--c-info)"></span>Expected, not observed</span>
    <span><span class="ln dot" style="--bd:var(--c-warn)"></span>Observed, not expected</span>
    <span><i class="eno"></i>Declared, nothing running</span>
    <span><i class="inf"></i>Inferred (runs without a contract)</span>
    <span class="lsep"></span>
    <span><span class="ln solid" style="--bd:var(--c-accent)"></span>depends on</span>
    <span><span class="ln solid" style="--bd:var(--c-warn)"></span>depended on by</span>
  </div>
  <MapList {map} {group} clusters={extra.clusters} {hash} />
  {#if !fs}<OvFolds {items} externals={extra.externals} {group} {hash} {map} truncated={attention.truncated} total={attention.total} clusters={extra.clusters} carriers={extra.sec?.carriers} />{/if}
  {#if fleet && !fs}<RenderBelow {map} {attention} {extra} />{/if}
</div>
<RenderDrill {items} />
