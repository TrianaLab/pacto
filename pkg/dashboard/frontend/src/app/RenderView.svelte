<script lang="ts">
  // renderView (#600, phase M3): the page for the address. A ported area's chunk loads, its data loads, then
  // the page renders with it; a change of query or a live update re-reads and patches the same page in place (it stays
  // mounted while its pageKey holds, so open panels, focus and scroll survive). An unported address shows the not-yet
  // state with a link to the same place on the current dashboard. Nothing renders data that did not come from the API.
  import { untrack } from 'svelte';
  import { live } from '../lib/live.svelte.ts';
  import type { Component } from 'svelte';
  import type { Resolved } from './router.ts';
  import { titleFromPage } from './ui.svelte.ts';
  // Page not found is its own chunk (with PageHeader): the first load carries only what every page needs
  const NotYet = () => import('./NotYet.svelte');
  // Home's skeleton (#600 M16 phase 6): its rows in both columns while its area loads and its first answers read, drawn
  // before the area's chunk arrives
  import HomeSkel from './HomeSkel.svelte';
  import Waiting from './kit/Waiting.svelte';
  import { pageError, chunkOk, UPDATED } from './kit/chunkLoad.ts';
  import { scopeReady } from './data/frame.svelte.ts';
  // a failed read is one plain sentence (flow audit B3): never a code or a chunk's address
  import { whyText } from './data/errors.ts';

  let { res }: { res: Resolved } = $props();

  // the view of the area's first page whose match holds; none: nothing at this address
  let view = $state<Component<any> | null>(null);
  let pageProps = $state<Record<string, unknown>>({});
  let error = $state('');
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
    const my = ++seq;
    busy(true);
    try {
      const { pages } = await r.load();
      await scopeReady;
      const pg = pages.find((x) => x.match(r.route));
      const p = pg?.load ? await pg.load(r.route) : {};
      const v = pg?.view ?? (await NotYet()).default;
      if (my !== seq) return;
      view = v;
      pageProps = p;
      error = '';
      shown = r.key;
      chunkOk();
    } catch (e) {
      if (my !== seq) return;
      const said = await pageError(e);
      if (my !== seq) return;
      error = said;
      if (!error) return; // the page reloads
      if (error !== UPDATED) error = whyText(e).replace(/^./, (c) => c.toUpperCase());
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
  {#await NotYet() then M}<M.default />{/await}
{:else if res.kind === 'area' && shown !== res.key && !res.route.seg.length}
  <HomeSkel {retry} />
{:else if res.kind === 'area' && shown !== res.key}
  <div class="page-loading" data-page-loading><Waiting say="Loading this page…" {retry} /></div>
{:else if res.kind === 'area' && shown === res.key}
  {#if error}
    <div class="empty" role="alert">{#if error === UPDATED}<b>Pacto was updated.</b><button type="button" class="btn sm" onclick={() => location.reload()}>Reload</button>{:else}<b>This page could not load. {error}</b><button type="button" class="btn sm" onclick={() => res.kind === 'area' && read(res)}>Try again</button>{/if}</div>
  {:else if view}
    {@const View = view}
    <!-- the way back of the one drill-down pattern, above whichever page a figure, an event or a count opened; its
         chunk loads only when the address carries a way back, so it never weighs on the first load -->
    {#if res.route.query.has('from')}{#await import('./kit/DrillBack.svelte') then D}<D.default query={res.route.query} />{/await}{/if}
    {#key res.key}<View {...pageProps} route={res.route} />{/key}
  {/if}
{/if}
