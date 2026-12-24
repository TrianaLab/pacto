<script lang="ts">
  // renderView (#600, phase M3): the page for the address. A ported area's chunk loads, its data loads, then
  // the page renders with it; a change of query or a live update re-reads and patches the same page in place (it stays
  // mounted while its pageKey holds, so open panels, focus and scroll survive). An unported address shows the not-yet
  // state with a link to the same place on the current dashboard. Nothing renders data that did not come from the API.
  import { untrack } from 'svelte';
  import { live } from '../lib/live.svelte.ts';
  import type { Component } from 'svelte';
  import type { Resolved, Missing, Route } from './router.ts';
  import { titleFromPage } from './ui.svelte.ts';
  // Page not found is its own chunk (with PageHeader): the first load carries only what every page needs
  const NotYet = () => import('./NotYet.svelte');
  const Crumb = () => import('./kit/Crumb.svelte'), Header = () => import('./PageHeader.svelte'), Back = () => import('./kit/DrillBack.svelte');
  import Chunk from './kit/Chunk.svelte';
  // Home's skeleton (#600 M16 phase 6): its rows in both columns while its area loads and its first answers read, drawn
  // before the area's chunk arrives
  import HomeSkel from './HomeSkel.svelte';
  import Waiting from './kit/Waiting.svelte';
  import { pageFailure, chunkOk } from './kit/chunkLoad.ts';
  import LoadError from './kit/LoadError.svelte';
  import { failureOf, type Failure } from './data/errors.ts';
  import { scopeReady } from './data/frame.svelte.ts';
  import { unknownParams, without, newRead, refusedParams, refuseParam, missingNamed } from './data/urlParams.ts';
  import { badValues, badFocus } from './router.ts';
  import { human } from './kit/human.ts';
  import { SECTION_LABEL, navKey } from './ui.svelte.ts';
  // the page's title and trail while its read failed (R4-26): the object the address names ('Stage payments-service prod'),
  // else its section
  const NOUN: Record<string, string> = { services: 'Service', stages: 'Stage', teams: 'Team', people: 'Person', domains: 'Domain', externals: 'External system', clusters: 'Cluster', offerings: 'Offering', 'golden-paths': 'Golden path', vulnerabilities: 'Vulnerability', targets: 'Target', sources: 'Data source', repositories: 'Repository' };
  // R11-35 (RC74): a nested object (#/delivery/decisions/<ns>/<name>) is named by the deepest noun its address holds, so a
  // decision's error page reads "Decision <name>" under its section, never "Delivery" twice
  const NESTED: Record<string, string> = { decisions: 'Decision' };
  const nounAt = (r: Route) => { const i = r.seg.findIndex((x, k) => k > 0 && NESTED[x]); return i > 0 && r.seg.length > i + 1 ? { noun: NESTED[r.seg[i]], name: r.seg[r.seg.length - 1], section: i } : null; };
  const errTitle = (r: Route) => { const n = nounAt(r); if (n) return `${n.noun} ${n.name}`; const [a, ...rest] = r.seg; return a && NOUN[a] && rest.length ? `${NOUN[a]} ${rest.join(' ')}` : SECTION_LABEL[navKey(r.path)] ?? 'This page'; };
  const errParts = (r: Route): [string, string?][] => { const n = nounAt(r); if (n) return [[n.name]]; return r.seg.length > 1 && NOUN[r.seg[0]] ? [[r.seg.slice(1).join(' ')]] : []; };

  let { res }: { res: Resolved } = $props();
  // the address's parameters this page did not read, said once it has drawn and settled (U26, RC24): never applied silently
  let ignored = $state<string[]>([]);
  // the object a refused key names, in words (?dep= names a dependency)
  const PARAM_SAID: Record<string, string> = { dep: 'dependency', env: 'environment', svc: 'service', cl: 'cluster' };
  // and the values it read but could not use (refuseParam: ?metric=bogus), each with what the page did instead
  let refused = $state<[string, string][]>([]);
  $effect(() => { void shown; void res; ignored = []; refused = []; const h = location.hash; const t = setTimeout(() => { if (location.hash === h) { ignored = unknownParams(h); refused = refusedParams(); } }, 1500); return () => clearTimeout(t); });

  // the view of the area's first page whose match holds; none: nothing at this address
  let view = $state<Component<any> | null>(null);
  let pageProps = $state<Record<string, unknown>>({});
  // the object the address names that the read did not find (the page's missing check): the one NotFound draws it
  let gone = $state<Missing | null>(null);
  const NotFound = () => import('./kit/NotFound.svelte');
  // a failed read is one plain sentence with its real cause and one action (kit/LoadError.svelte, U25)
  let error = $state<Failure | null>(null);
  // the key of the address drawn; null until the first page is (Home's key is '')
  let shown = $state<string | null>(null);
  let seq = 0;

  // the page region says it is busy while its data reads (assistive technology and the suite's settle wait on it)
  const busy = (on: boolean) => { const a = document.getElementById('app'); if (on) a?.setAttribute('aria-busy', 'true'); else a?.removeAttribute('aria-busy'); };

  // A re-read of the page already reading waits for it and runs once after it: live moves can land faster than a slow
  // engine answers a page (WebKit with the browser demo's search-indexer, one move every 1.5 s), and stacking a read per
  // move grows the engine's queue until the page stops answering.
  let running: string | null = null;
  let queued: Extract<Resolved, { kind: 'area' }> | null = null;
  async function read(r: Extract<Resolved, { kind: 'area' }>) {
    if (running === r.key) { queued = r; return; }
    running = r.key;
    queued = null;
    // a new page keeps its own record of the parameters it reads (RC52)
    newRead(r.key !== shown);
    const my = ++seq;
    busy(true);
    live.page = 'busy';
    try {
      const { pages } = await r.load();
      await scopeReady;
      const pg = pages.find((x) => x.match(r.route));
      // a value the page does not take is said once, never applied silently (W05, RC52)
      for (const [k, ok] of badValues(pg?.values, r.route.query)) refuseParam(k, `it takes ${ok.split(', ').map((x) => human(x)).join(', ')}, so the page shows its default`);
      // R7-10 (RC52): a focus token of a kind the page does not open is said, never read as an object of another kind
      if (badFocus(r.route.path, r.route.query)) refuseParam('focus', 'it names nothing this page opens, so the page shows its map');
      // R6-09 (RC52): an object the address names that the fleet does not hold is the one NotFound before the page reads
      const named = await missingNamed(r.route.path, r.route.query);
      const p = named ? {} : pg?.load ? await pg.load(r.route) : {};
      const v = pg?.view ?? (await NotYet()).default;
      const miss = named ?? pg?.missing?.(p, r.route) ?? null;
      // R8-09 (RC52): one URL per page: another spelling of the same object is replaced by the page's own address
      const own = miss ? null : pg?.canonical?.(p, r.route);
      if (own && own !== location.hash) { if (my === seq) location.replace(own); return; }
      for (const [k, why] of (named ? null : pg?.refuse?.(p, r.route)) ?? []) refuseParam(k, why);
      if (miss) await NotFound();
      if (my !== seq) return;
      view = v;
      pageProps = p;
      gone = miss;
      error = null;
      live.page = 'ok';
      shown = r.key;
      chunkOk();
    } catch (e) {
      if (my !== seq) return;
      const f = await pageFailure(e);
      if (my !== seq) return;
      if (!f) return; // the page reloads
      error = f;
      live.page = 'error';
      shown = r.key;
    } finally {
      if (my === seq) {
        busy(false);
        running = null;
        const q = queued;
        queued = null;
        if (q) void read(q);
      }
    }
  }

  // Try again past the load bound (kit/Waiting.svelte): the read still waiting is dropped and the page reads afresh
  const retry = () => { if (res.kind !== 'area') return; seq++; running = null; queued = null; void read(res); };

  // re-read on every address and every live tick that lands (a held update waits behind the bar and moves no tick)
  $effect(() => {
    void live.tick;
    if (res.kind === 'area') {
      const r = res;
      untrack(() => read(r));
    } else { seq++; running = null; queued = null; }
  });

  // a new page takes the focus the top bar or nothing held (search, a link in the bar): the page region, so the search box
  // keeps no focus ring after a search opened a page and the keyboard starts on the page (cold test 2, M9)
  const toPage = () => { const a = document.activeElement; if (!a || a === document.body || a.closest('.topbar')) document.getElementById('main')?.focus({ preventScroll: true }); };
  // a new page starts at the top, titled by its heading, and so does the same page in a new mode (its edit mode or another
  // tab: cold test 3 C1); the same page under a new filter keeps the reader's place
  let top = '';
  const mode = (q: URLSearchParams) => ['edit', 'tab'].map((k) => q.get(k) ?? '').join('|');
  $effect(() => {
    const k = res.kind === 'area' ? (shown === null ? '' : `${shown}#${mode(res.route.query)}`) : res.kind === 'missing' ? res.route.path : '';
    if (!k) return;
    if (k !== top) { scrollTo(0, 0); queueMicrotask(toPage); }
    top = k;
    queueMicrotask(titleFromPage);
  });
</script>

{#if res.kind === 'missing'}
  <Chunk load={NotYet}>{#snippet children(M)}<M.default />{/snippet}</Chunk>
{:else if res.kind === 'area' && shown !== res.key && !res.route.seg.length}
  {#key res.key}<HomeSkel {retry} />{/key}
{:else if res.kind === 'area' && shown !== res.key}
  <!-- keyed by the page: its elapsed seconds and its load bound start again on each page (W08), never carried across routes -->
  {#key res.key}<div class="page-loading" data-page-loading><Waiting say="Loading this page…" {retry} /></div>{/key}
{:else if res.kind === 'area' && shown === res.key}
  {#if error}
    <!-- R4-26 (RC24): a page that could not load keeps its trail and its title, so the person still knows where they are -->
    <!-- R8-34 (RC74): the same header as the page draws when it loads: Home has no trail, so its failure draws none ("Home"
         above "Home"); any other page keeps its trail -->
    {#if res.route.seg.length}<Chunk load={Crumb}>{#snippet children(C)}<C.default parts={errParts(res.route)} />{/snippet}</Chunk>{/if}<Chunk load={Header}>{#snippet children(H)}<H.default title={errTitle(res.route)} stamp={false} ask={null} />{/snippet}</Chunk>
    <div class="empty" data-page-error><b>This page could not load.</b><LoadError f={error} {retry} /></div>
  {:else if gone}
    <Chunk load={NotFound}>{#snippet children(N)}<N.default kind={gone!.kind} name={gone!.name} back={gone!.back} add={gone!.add} />{/snippet}</Chunk>
  {:else if view}
    {@const View = view}
    <!-- the way back of the one drill-down pattern, above whichever page a figure, an event or a count opened; its
         chunk loads only when the address carries a way back, so it never weighs on the first load -->
    {#if res.route.query.has('from')}<Chunk load={Back}>{#snippet children(D)}<D.default query={res.route.query} />{/snippet}</Chunk>{/if}
    <!-- R8-26 (RC22): the address's own keys stay out of the sentence (data-unknown-params keeps them for a reader that needs them) -->
    {#if ignored.length}<p class="callout info" role="note" data-unknown-params={ignored.join(',')}>This link carries {ignored.length === 1 ? 'a setting' : 'settings'} this page does not use, so Pacto left {ignored.length === 1 ? 'it' : 'them'} out. <a href={without(location.hash, ignored)}>Open the page without {ignored.length === 1 ? 'it' : 'them'}</a></p>{/if}
    {#each refused as [k, why] (k)}<p class="callout info" role="note" data-refused-param={k}>This link asks for the {PARAM_SAID[k] ?? human(k)} “{new URLSearchParams(location.hash.split('?')[1] ?? '').get(k) ?? ''}”, which this page does not know: {why}. <a href={without(location.hash, [k])}>Open the page without it</a></p>{/each}
    <!-- R9-06 (RC75): a page that throws while it draws (a draft no clone takes) reaches the one failed state, never an
         endless Loading: the boundary draws LoadError with the human sentence (errors.ts failureOf) -->
    {#key res.key}<svelte:boundary onerror={(e) => console.error(e)}><View {...pageProps} route={res.route} />{#snippet failed(e, reset)}<div class="empty" data-page-error><b>This page could not load.</b><LoadError f={failureOf(e)} retry={() => { reset(); retry(); }} /></div>{/snippet}</svelte:boundary>{/key}
  {/if}
{/if}
