<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { fact, homeOf } from '../../data/facts.registry.ts';
  import { advisoryOfRow } from '../../data/factRows.ts';
  import Fold from '../../kit/Fold.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { doorLinks } from '../../kit/docs.ts';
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
  import { drill } from '../../kit/drill.ts';
  import { figSection } from '../../kit/homeFigs.ts';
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
  $effect(() => { const e = extraIn; let on = true; if (e instanceof Promise) void e.then((x) => { if (on) read = x; }, () => {}); return () => { on = false; }; });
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

  const HOME = { label: 'Home' };
  const items = $derived(attention.items ?? []);
  // R17-01 (rule 7, services.problem=sum): the answer counts the services with an error and with a warning, the served parts
  // of the services with a problem every other surface counts, never the attention list's findings (35 errors and 28
  // warnings beside "42 services with problems" and "46 open problems")
  const FE = $derived(fact('services.error', homeScope())), FWn = $derived(fact('services.warning', homeScope()));
  const nErr = $derived(FE.state === 'known' ? FE.total : null);
  // one figure, one place: Home is the home of the open findings (pkg/facts homes.go "findings"), and the attention read
  // every lens dresses the rail and the folds from is their first page, so Home states their served total on every lens
  const FO = $derived(fact('findings.open', homeScope()));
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
    <p class="more kf-findings" data-kf-findings><FactFig f={FO} /> open in this view</p>
    <!-- fleet size, match and completeness are Metrics' figures (spec #706 4.1): Home links there with no number -->
    <p class="more kf-link" data-kf-metrics><a href={drill(figSection('services'), HOME)}>Fleet size, match and completeness in Metrics</a></p>
  </section>
{/snippet}

<div class="page">
  <PageHeader title={fs ? 'Fleet map' : 'Home'} hId="title" asOf={map.meta?.asOf} purpose={fs ? undefined : TAGLINE} links={fs ? undefined : doorLinks()}>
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
  {#if !fs}<OvFolds {items} externals={extra.externals} {group} {hash} {map} truncated={attention.truncated} />{/if}
  {#if fleet && !fs}<RenderBelow {map} {attention} {extra} />{/if}
  {#if !fs}<p class="home-stopped" id="home-stopped"><span>{#if FBK.state === 'loading'}Reading what Pacto stopped in the last 24 h…{:else if FBK.state === 'known'}<!-- one figure, one place: how many is Metrics' -->Last 24 h: {FBK.total ? 'Pacto stopped breaking changes before prod.' : 'no breaking change stopped before prod.'}{:else}Pacto reads no run records here, so what it stopped before prod is unknown.{/if}</span> <a class="btn sm" href="#/delivery">Open Delivery</a></p>{/if}
</div>
<RenderDrill {items} />
