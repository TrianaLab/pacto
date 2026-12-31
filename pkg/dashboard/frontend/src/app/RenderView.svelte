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
  import { pageFailure, chunkOk, renderFailure } from './kit/chunkLoad.ts';
  import LoadError from './kit/LoadError.svelte';
  import type { Failure } from './data/errors.ts';
  import { scopeReady } from './data/frame.svelte.ts';
  import { unknownParams, without, newRead, refusedParams, refuseParam, onRefused, missingNamed, unknownFocus } from './data/urlParams.ts';
  // the platform map's environments and ladders a focus names (R18-10), read only when a focus names one
  const focusNames = async () => (await import('./data/api/arrives.ts')).readMap();
  import { badValues, badFocus, hrefFor } from './router.ts';
  import { human } from './kit/human.ts';
  import { patchState } from './data/keepSame.ts';
  import { routeTitle } from './ui.svelte.ts';
  // the page's title and trail while its read failed come from the route record (ui.svelte.ts routeTitle, R11-35 RC74)
  const errTitle = (r: Route) => routeTitle(r.path).title;
  const errParts = (r: Route): [string, string?][] => routeTitle(r.path).parts.map(([t, h]) => (h ? [t, hrefFor(h as `/${string}`)] : [t]));

  let { res }: { res: Resolved } = $props();
  // the address's parameters this page did not read, said once it has drawn and settled (U26, RC24): never applied silently
  let ignored = $state<string[]>([]);
  // the object a refused key names, in words (?dep= names a dependency)
  const PARAM_SAID: Record<string, string> = { dep: 'dependency', env: 'environment', svc: 'service', cl: 'cluster' };
  // and the values it read but could not use (refuseParam: ?metric=bogus), each with what the page did instead
  let refused = $state<[string, string][]>([]);
  // the refused values are the page's own decisions, said as it takes them (onRefused); the settings no read took are only
  // known once the page has read what it reads, so those wait for it to settle
  $effect(() => { void shown; void res; ignored = []; refused = shown === (res as { key?: string }).key ? refusedParams() : []; const h = location.hash; const off = onRefused(() => { if (location.hash === h) refused = refusedParams(); }); const t = setTimeout(() => { if (location.hash === h) ignored = unknownParams(h); }, 1500); return () => { clearTimeout(t); off(); }; });

  // the view of the area's first page whose match holds; none: nothing at this address
  let view = $state<Component<any> | null>(null);
  // a re-read of the page drawn is patched into it leaf by leaf (patchState); raw is what it holds, the was of the next patch
  let pageProps = $state<Record<string, unknown>>({});
  let rawProps: Record<string, unknown> = {};
  // each read that lands counts once: a failed draw resets on the next read, though a patch keeps pageProps the same object
  let reads = $state(0);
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
      // a read another address has overtaken refuses nothing: its refusals are its address's, not the page drawn now
      const refuse = (k: string, why: string) => { if (my === seq) refuseParam(k, why); };
      // a value the page does not take is said once, never applied silently (W05, RC52)
      for (const [k, ok] of badValues(pg?.values, r.route.query)) refuse(k, `it takes ${ok.split(', ').map((x) => human(x)).join(', ')}, so the page shows its default`);
      // R7-10 (RC52): a focus token of a kind the page does not open is said, never read as an object of another kind
      if (badFocus(r.route.path, r.route.query)) refuse('focus', 'it names nothing this page opens, so the page shows its map');
      else if (r.route.query.get('focus')) { const why = await unknownFocus(r.route.path, r.route.query, focusNames); if (why) refuse('focus', why); }
      // R6-09 (RC52): an object the address names that the fleet does not hold is the one NotFound before the page reads
      const named = await missingNamed(r.route.path, r.route.query);
      const p = named ? {} : pg?.load ? await pg.load(r.route) : {};
      const v = pg?.view ?? (await NotYet()).default;
      const miss = named ?? pg?.missing?.(p, r.route) ?? null;
      // R8-09 (RC52): one URL per page: another spelling of the same object is replaced by the page's own address
      const own = miss ? null : pg?.canonical?.(p, r.route);
      if (own && own !== location.hash) { if (my === seq) location.replace(own); return; }
      for (const [k, why] of (named ? null : pg?.refuse?.(p, r.route)) ?? []) refuse(k, why);
      if (miss) await NotFound();
      if (my !== seq) return;
      const same = r.key === shown && v === view;
      view = v;
      // R17-11 (RC106): a re-read of the page drawn (a live tick, a follow, Try again) patches it in place: what did not
      // change stays the same reference, so an open form, drawer, sign-in or field check never re-runs or remounts
      if (same) rawProps = patchState(pageProps, rawProps, p);
      else pageProps = rawProps = p;
      reads++;
      gone = miss;
      error = null;
      live.page = miss ? 'none' : 'ok';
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

  // R14-11 (RC98): the boundary's failed state belongs to the address it failed at (path and query, an open drill aside):
  // any navigation, a new step or goal of the same page included, clears it and draws the page afresh, so a render error on
  // one route never carries to the next
  // A new read of the same address (Try again, a live tick) draws afresh too, once its props land.
  let failedAt: string | null = null, failedProps: unknown = null, resetBoundary: (() => void) | null = null;
  const routeKey = (r: Route) => { const q = new URLSearchParams(r.query); q.delete('drill'); q.delete('dp'); return `${r.path}?${q}`; };
  $effect(() => {
    const k = res.kind === 'area' ? routeKey(res.route) : '', p = reads;
    if (failedAt !== null && (k !== failedAt || p !== failedProps)) { const r = resetBoundary; failedAt = null; resetBoundary = null; r?.(); }
  });
  const caught = (e: unknown, reset: () => void) => { console.error(e); live.page = 'error'; if (res.kind === 'area') { failedAt = routeKey(res.route); failedProps = reads; resetBoundary = reset; } };

  // re-read on every address and every live tick that lands (a held update waits behind the bar and moves no tick)
  $effect(() => {
    void live.tick;
    if (res.kind === 'area') {
      const r = res;
      untrack(() => read(r));
    } else { seq++; running = null; queued = null; live.page = 'none'; }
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
    {#if res.route.seg.length}<Chunk quiet load={Crumb}>{#snippet children(C)}<C.default parts={errParts(res.route)} />{/snippet}</Chunk>{/if}<Chunk quiet load={Header}>{#snippet children(H)}<H.default title={errTitle(res.route)} stamp={false} ask={null} />{/snippet}</Chunk>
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
         endless Loading: the boundary draws LoadError with the human sentence (kit/chunkLoad.ts renderFailure) -->
    {#key res.key}<svelte:boundary onerror={caught}><View {...pageProps} route={res.route} />{#snippet failed(_e, reset)}<div class="empty" data-page-error data-render-error><b>This page could not load.</b><LoadError f={renderFailure()} retry={() => { failedAt = null; resetBoundary = null; reset(); retry(); }} /></div>{/snippet}</svelte:boundary>{/key}
  {/if}
{/if}
