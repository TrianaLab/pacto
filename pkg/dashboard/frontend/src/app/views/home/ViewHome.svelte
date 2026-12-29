<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, homeOf } from '../../data/facts.registry.ts';
  import { advisoryOfRow } from '../../data/factRows.ts';
  import { factNow } from '../../data/fact.svelte.ts';
  import { coverageSaid } from '../../data/figures.ts';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Legend from '../../kit/Legend.svelte';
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
  import LensBanner from '../../kit/LensBanner.svelte';
  import RenderDrill from './RenderDrill.svelte';
  import RenderBelow from './RenderBelow.svelte';
  import { SCOPE, homeHref, lensOf } from '../../kit/scope.ts';
  import { GAP_KINDS, toggleGap, type GapKind } from '../../../lib/fleetMap/modes';
  import { scopeQuery, homeScope, type HomeExtra } from '../../data/shell/home.ts';
  import HomeLead from './HomeLead.svelte';
  import Missing from '../../kit/Missing.svelte';
  import Spark from '../../kit/Spark.svelte';
  import { drill } from '../../kit/drill.ts';
  import { figServices, figMatch, figComplete, figSection } from '../../kit/homeFigs.ts';
  import { latest } from '../../kit/resource.svelte.ts';
  import { readStats } from '../../data/shell/home.ts';
  import { matchOfCoverage } from '../../../lib/fleetHeadline.ts';
  import { groupOf } from '../../data/shell/home.ts';
  import { fmt, plural, withQ, TAGLINE } from '../../kit/kit.ts';
  import { frame } from '../../data/frame.svelte.ts';
  import type { FleetMapAnswer, ProductAttentionList } from '../../data/shell/types.ts';
  import type { Route } from '../../router.ts';
  // extra: the lead, folds and closing line's reads; a promise paints the page first and fills them in once it answers (r4 M1)
  // missing: the parts Home could not read (R18-11: a failed attention read is that part's notice, never the whole page)
  type Props = { map: FleetMapAnswer; attention: ProductAttentionList; extra: HomeExtra | Promise<HomeExtra>; route: Route; missing?: readonly string[] };
  let { map, attention, extra: extraIn, route, missing = [] }: Props = $props();
  const UNREAD: HomeExtra = { inflight: null, externals: null, teams: [], clusters: null };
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
  // R13-18 (RC32): problems narrow through the one Problems lens (kit/scope lensOf)
  const only = $derived(lensOf(p) === 'problems');
  // Gaps only (the map's Show control, R13-18): the map emphasises what is declared but not observed, observed but not
  // declared and what lacks evidence, on the Both lens, in place; Both, Expected, Observed or the Problems lens leave it
  // R10-17 (RC32): Gaps only is page state in the address (?gap=1, a layer of Home's one page state), so a reload, Back and
  // a shared link keep it, and every door that writes the page state can clear it
  const gapsOn = $derived(p.get('gap') === '1');
  // the gap kinds the mode bar's chips keep: the last one stays, so the mode always shows something
  let gapKinds = $state<Set<GapKind>>(new Set(GAP_KINDS));
  const gaps = $derived(gapsOn && lens === 'both' && !only);
  const GAPCHIP = [['eno', 'expected-only', 'dash', 'var(--c-info)', 'Expected, not observed'], ['one', 'observed-only', 'dot', 'var(--c-warn)', 'Observed, not expected'], ['ins', 'insufficient', 'dot', 'var(--c-neutral)', 'Insufficient evidence']] as const;
  const sec = $derived(p.get('lens') === 'security');
  const lensOn = $derived(!!lensOf(p));
  const ovGo = (o: Record<string, string>) => (location.hash = homeHref(o));
  $effect(() => {
    document.body.classList.toggle('fs', fs);
    return () => document.body.classList.remove('fs');
  });

  // the headline: matched over what Pacto can observe; with nothing observable the match is unknown, never 0%
  const M = $derived(map.match);
  const f = $derived.by(() => { const s = M?.services, d = M?.dependencies; const a = (k: 'matched' | 'expectedOnly' | 'observedOnly' | 'insufficient') => (s?.[k] ?? 0) + (d?.[k] ?? 0); return { matched: a('matched'), eno: a('expectedOnly'), one: a('observedOnly'), ins: a('insufficient') }; });
  const KSEG = [['matched', 'var(--c-ok)', 'Matched'], ['eno', 'var(--c-info)', 'Expected, not observed'], ['one', 'var(--c-warn)', 'Observed, not expected'], ['ins', null, 'Insufficient evidence']] as const;
  const T = $derived(map.totals);
  // the services by how they are known: declared, inferred (no contract yet) and external
  // none while the map's totals are unread: the bar then draws no part, never a 0
  const svcN = $derived(T ? { dec: T.services - T.inferred, inf: T.inferred, ext: T.externals } : null);
  const SSEG = [['dec', 'var(--c-ok)'], ['inf', 'var(--c-info)'], ['ext', 'var(--c-neutral)']] as const;
  const HOME = { label: 'Home' };
  // the key figures, from the selectors their Metrics sections read (kit/homeFigs.ts), so both say one number
  const fS = $derived(figServices(map)), fM = $derived(figMatch(map)), fC = $derived(figComplete(map));
  // the services figure, drawn through FactFig from the served fact (pkg/facts services) of the Showing
  const FSv = $derived(fact('services', homeScope()));
  // the sparklines: the match and the completeness per bucket of the last 90 days, from the run records' coverage, for the
  // scope Home shows; read after the page draws, and none at all without run records (a figure with no history has no line).
  // After the page draws means after its headline fact lands: the engine answers one read at a time, so a 90-day stats read
  // asked with the first paint's reads puts every one of them behind it (the security lens drew past its budget at scale)
  const hist = latest(() => (fs || frame.caps?.stats === false ? null : factNow('services', homeScope()).then(() => readStats('90d')).catch(() => null)), () => JSON.stringify(sq));
  const B = $derived(hist.value?.buckets ?? []);
  // a series draws when it has two points or more: its first and last known points differ
  const series = (pts: (number | null)[]) => { const first = pts.findIndex((v) => v != null); return first >= 0 && pts.some((v, i) => i > first && v != null) ? pts : null; };
  const mPts = $derived(series(B.map((b) => matchOfCoverage(b.coverage?.match)?.percent ?? null)));
  const cPts = $derived(series(B.map((b) => (b.coverage?.contracts?.judged ? Math.round((100 * (b.coverage.contracts.fullyDescribed ?? 0)) / b.coverage.contracts.judged) : null))));
  // afterHeadline: contract completeness from fleet-map's knowledge tally; none judged reads unknown
  const C = $derived(map.knowledge?.contractCompleteness);
  // one figure, one place (2026-12-29): the sections most missing are named; their counts are Metrics' (the complete figure's home)
  const miss = $derived((C?.mostMissing ?? []).slice(0, 3).map((m) => wordOf('completeness.name', m.section, m.section)).join(', '));
  const items = $derived(attention.items ?? []);
  // R17-01 (rule 7, services.problem=sum): the answer counts the services with an error and with a warning, the served parts
  // of the services with a problem every other surface counts, never the attention list's findings (35 errors and 28
  // warnings beside "42 services with problems" and "46 open problems")
  const FE = $derived(fact('services.error', homeScope())), FWn = $derived(fact('services.warning', homeScope()));
  const nErr = $derived(FE.state === 'known' ? FE.total : null);
  // the answer sentence in the Overview's own pattern; the groups with most errors from the map's own tallies
  const top = $derived([...(map.groups ?? [])].filter((g) => g.attention?.errors).sort((a, b) => b.attention.errors - a.attention.errors).slice(0, 2).map((g) => g.label || g.key));
  const sources = $derived(frame.sources);
  // one line closes the page: what the gate stopped before prod in the last 24 hours, from the run records
  // what Pacto stopped before prod in the last day: the served metric.breaking over the Showing scope (RC13), never a stats total
  const FBK = $derived(fact('metric.breaking', { ...homeScope(), window: '1d' }));
  // the scope decides between what needs you (your team: the queue beside the map) and the whole fleet (installations,
  // the platform and its decisions first, coverage folded)
  const hash = $derived('#' + route.path + '?' + route.query.toString());
  const sc = $derived((void hash, SCOPE.get()));
  const sq = $derived((void hash, scopeQuery()));
  const fleet = $derived(sc === 'fleet');
  // meMap/enterMe: Home with Me or My teams (and #/me) is the calm map under your queue and the key figures; its
  // stylesheet hides the legend and the pillars under body.me-mode, and the class never outlives Home
  $effect(() => {
    document.body.classList.toggle('me-mode', !fs && !fleet);
    return () => document.body.classList.remove('me-mode');
  });
</script>

<!-- Esc leaves Gaps only, as the mode bar says -->
<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && gaps && !document.querySelector('.drill, [role=dialog][aria-modal=true]')) ovGo({ gap: '' }); }} />

{#snippet keyFigures()}
  <section class="card kf" id="tiles" aria-label="Key figures">
    {#if fleet}<p class="answer" id="answer">{#if nErr}<strong><FactFig f={FE} /> {nErr === 1 ? 'has' : 'have'} an error and <FactFig f={FWn} /> a warning</strong>{#if top.length}. Most in {top.join(' and ')}{/if}.{:else if attention.meta?.completeness === 'complete'}<strong>Every error is closed: all clear.</strong>{:else}<strong>Pacto knows of no open error.</strong> Pacto's view is {attention.meta?.completeness || 'unknown'}, so a missing problem is unknown.{/if}</p>{/if}
    <div class="kf-r" role="group" aria-label={fS.label}>
      <div class="kf-h"><a class="kf-f" href={drill(figSection('services'), HOME)} data-fig="services" data-fig-scope="view" data-fig-value={FSv.state === 'known' ? FSv.total : undefined}><b class="kf-n" id="svc-v">{#if FSv.state === 'known'}<FactFig f={FSv} bare />{:else}{fS.value}{/if}</b> <span class="kf-l" id="svc-sub">{fS.label}</span></a></div>
      {#if svcN}<span class="segbar" aria-hidden="true">{#each SSEG as [k, c] (k)}<span style="--bg:{c};flex:{svcN[k]}"></span>{/each}</span>{/if}
    </div>
    <div class="kf-r" role="group" aria-label={fM.label}>
      <div class="kf-h"><a class="kf-f" id="kpi" href={drill(figSection('match'), HOME)} aria-describedby="kpi-sub"><b class="kf-n" id="kpi-v" data-fig="match" data-fig-scope="view">{fM.value}</b> <span class="kf-l">{fM.label}</span></a>{#if mPts}<a class="kf-spark" href={drill(figSection('match'), HOME)} aria-label="The match over the last 90 days, in Metrics"><Spark pts={mPts} tone="var(--c-flow-2)" /></a>{/if}</div>
      <span class="segbar" id="kpi-bar" aria-hidden="true">{#each KSEG as [k, c] (k)}{#if c}<span style="--bg:{c};flex:{f[k]}"></span>{:else}<span class="h" style="flex:{f[k]}"></span>{/if}{/each}</span>
      <Legend cls="keys" items={KSEG} key={(x) => x[0]}>{#snippet sample(x)}{#if x[1]}<i style="--bg:{x[1]}"></i>{:else}<i class="h"></i>{/if}{/snippet}{#snippet label(x)}<span title={fmt(f[x[0]])}>{x[2]}</span>{/snippet}</Legend>
      <!-- a figure over partial sources says so (U13, RC12): never 100% observed beside sources that did not answer, never 0 for unknown -->
      <span class="kf-sub" id="kpi-sub" data-kpi-partial={(M?.completeness === 'partial' && f.matched + f.eno + f.one + f.ins > 0) || !!sources?.down ? '1' : undefined}>{coverageSaid(M?.coverage, M?.completeness === 'partial', sources, M ? f.matched + f.eno + f.one + f.ins : undefined)} · unknown never counts as matched</span>
    </div>
    <div class="kf-r" id="cmp-tile">
      <div class="kf-h"><a class="kf-f" href={drill(figSection('complete'), HOME)} data-fig="complete"><b class="kf-n" data-fig="complete" data-fig-scope="view" data-fig-value={fC.value}>{fC.value}</b> <span class="kf-l">{fC.label}</span></a>{#if cPts}<a class="kf-spark" href={drill(figSection('complete'), HOME)} aria-label="Contract completeness over the last 90 days, in Metrics"><Spark pts={cPts} tone="var(--c-flow-1)" /></a>{/if}</div>
      <span class="segbar" aria-hidden="true"><span style="--bg:var(--c-ok);flex:{C?.fullyDescribed ?? 0}"></span><span style="--bg:var(--c-info);flex:{(C?.judged ?? 0) - (C?.fullyDescribed ?? 0)}"></span></span>
      {#if miss}<span class="kf-sub">Most missing: {miss}</span>{/if}
    </div>
  </section>
{/snippet}

<div class="page">
  <PageHeader title={fs ? 'Fleet map' : 'Home'} hId="title" asOf={map.meta?.asOf} purpose={fs ? undefined : TAGLINE}>
    <!-- the header stays one line, so the first thing to do sits above the fold at 1280x800: the tally links to Data sources,
         which names the sources that did not answer and what Pacto may miss because of them -->
    {#snippet tail()}{#if sources?.down}{' · '}<a href={homeOf('sources.down')} data-src-tally>Some data sources did not answer</a>{/if}{/snippet}
    {#snippet actions()}{#if !fs}<ShowChip teams={extra.teams} row={false} />{/if}{/snippet}
  </PageHeader>
  {#if !fs}<HomeLead />{/if}
  <Missing {missing} what="which services have a problem" />
  <!-- full screen hides the lead, never the installations -->
  <!-- R9-11 (RC32): a lens's answer comes first: under a lens the installations and Your platform follow the drawing -->
  {#if !lensOn}{@render around()}{/if}
  <!-- the key figures (direction A) top the to do rail, the fleet drawing beside the rail (feedback 6): a figure with its
  words beside it and its parts under both, each one step from what lies behind it (the match toggles the gaps in the
  drawing in place, the others open their list and a sparkline its chart in Metrics). Full screen is the map alone. -->
{#snippet around()}{#if fleet}<FedSection {map} {group} kids={extra.installations} name={frame.portal?.name || 'this installation'} />{/if}
  {#if fleet && !fs}<RenderOvLead />{/if}{/snippet}
<div class="home-grid">
<FleetMap scope={sq} items={fs ? null : items} done={extra.done} {fs} gaps={gaps ? gapKinds : null} rail={fs ? undefined : keyFigures} canGaps>{#snippet head()}
  <OvChip {hash} />
  {#if gaps}<div class="modebar" id="modebar" role="status"><b>Gaps only.</b> Everything that matches is dimmed. {#each GAPCHIP as [k, g, ln, col, l] (k)}<button type="button" class="chip" data-gap={k} aria-pressed={gapKinds.has(g)} onclick={() => (gapKinds = toggleGap(gapKinds, g))}><span class="ln {ln}" style="--bd:{col}"></span>{l}</button>{/each} <button type="button" class="btn" data-clear onclick={() => ovGo({ gap: '' })}>Leave Gaps only</button> <span class="more">Esc</span></div>{:else}<!-- R5-18 (RC32): every lens draws the one banner, with its one exit --><LensBanner lens={lensOf(p)}>{#snippet detail()}{#if sec}{@const V = extra.sec}{@const FW = fact('security.advisories', { ...homeScope(), rows: 1 })}{#if V}{@const SM = fact('sbom.missing', homeScope())}<span data-fact="security.advisories"><FactFig f={fact('security.advisories', homeScope())} many={'advisories'} /></span> open in the running revisions{#if FW.state === 'known' && FW.rows.length}{@const w0 = advisoryOfRow(FW.rows[0])}, the worst <a href="#/vulnerabilities/{encodeURIComponent(w0.id)}">{w0.id}</a> ({w0.severity}){/if}; {@const SU = fact('security.unknown', homeScope())}{#if SU.state !== 'known' || SU.total}<span data-fact="security.unknown"><FactFig f={SU} /></span> running with no SBOM or no fresh scan (Unknown, never clean); {/if}{#if SM.state !== 'known' || SM.total}<span data-fact="sbom.missing"><FactFig f={SM} /></span> with a contract ship no SBOM at all, so what they carry is unknown. {/if}The drawing shows the <span data-fact="security.carriers"><FactFig f={fact('security.carriers', homeScope())} /></span> that carry one in red, the rest as grey context; the lists below name the open advisories and the exceptions in force, and each service's Security section reads its evidence.{:else}Pacto reads no vulnerability evidence for a running revision, so every service is unknown, never clean.{/if}{/if}{/snippet}</LensBanner>{/if}
  {#if sec && extra.sec}<SecLens base={hash} asOf={map.meta?.asOf} exc={p.get('exc') ?? ''} />{/if}
{/snippet}</FleetMap>
</div>
  {#if lensOn}{@render around()}{/if}
  <!-- full screen is the map alone, the screen tall: the answer under it stays on Home -->
  {#if !fs}<MapList {map} {group} {hash} />{/if}
  {#if !fs}<OvFolds {items} externals={extra.externals} {group} {hash} {map} truncated={attention.truncated} services={attention.services} total={attention.total} />{/if}
  {#if fleet && !fs}<RenderBelow {map} {attention} {extra} />{/if}
  {#if !fs}<p class="home-stopped" id="home-stopped"><span>{#if FBK.state === 'loading'}Reading what Pacto stopped in the last 24 h…{:else if FBK.state === 'known'}<!-- one figure, one place: how many is Metrics' -->Last 24 h: {FBK.total ? 'Pacto stopped breaking changes before prod.' : 'no breaking change stopped before prod.'}{:else}Pacto reads no run records here, so what it stopped before prod is unknown.{/if}</span> <a class="btn sm" href="#/delivery">Open Delivery</a></p>{/if}
</div>
<RenderDrill {items} />
