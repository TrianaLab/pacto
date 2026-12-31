import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import RenderView from './RenderView.svelte';
import Probe from './testdata/Probe.svelte';
import { route, AREAS } from './router.ts';
import { live, resetLive } from '../lib/live.svelte.ts';

// an area of one page drawn by the probe with what load read
const one = (load: () => Promise<Record<string, unknown>>) => async () => ({ pages: [{ match: () => true, load, view: Probe }] });

const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

describe('RenderView', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => {
    if (app) unmount(app);
    app = undefined;
    for (const k of Object.keys(AREAS)) delete AREAS[k];
    resetLive();
    document.body.innerHTML = '';
  });

  it('says Page not found at an address no page serves, with search and the way Home', async () => {
    app = mount(RenderView, { target: document.body, props: { res: route('#/nowhere/acme') } });
    await vi.waitFor(() => expect(document.querySelector('h1')?.textContent).toBe('Page not found'));
    expect(document.querySelector('.empty button')?.textContent).toBe('Search for it');
    expect(document.querySelector('.empty a')?.getAttribute('href')).toBe('#/');
  });

  it('R14-13 (RC60): Page not found never says the page shows the latest data', async () => {
    live.page = 'ok';
    app = mount(RenderView, { target: document.body, props: { res: route('#/nowhere/acme') } });
    await vi.waitFor(() => expect(document.querySelector('h1')?.textContent).toBe('Page not found'));
    expect(live.page).toBe('none');
  });

  it('draws the one NotFound when the page\'s object check finds nothing at the address (W30, RC24)', async () => {
    AREAS.teams = async () => ({ pages: [{ match: () => true, load: async () => ({ n: 0 }), view: Probe, missing: () => ({ kind: 'Team', name: 'nope', back: ['Home', '#/'] as [string, string] }) }] });
    app = mount(RenderView, { target: document.body, props: { res: route('#/teams/nope') } });
    await vi.waitFor(() => expect(document.querySelector('h1')?.textContent).toBe('Team not found'));
    expect(document.querySelector('h1.probe')).toBeNull();
    expect(document.querySelector('[data-notfound="team"] [data-empty-act]')?.textContent).toBe('Search for it');
  });

  it('renders a ported page with what its load read, and re-reads in place on a live tick', async () => {
    let n = 0;
    AREAS.metrics = one(async () => ({ n: ++n }));
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics') } });
    await settle();
    const h = document.querySelector('h1.probe')!;
    expect(h.textContent).toBe('1');
    live.tick++;
    await settle();
    expect(document.querySelector('h1.probe')).toBe(h); // the same node: patched, never remounted
    expect(h.textContent).toBe('2');
  });

  it('draws Home\'s skeleton while its first answers read, and Home in its place once they do (#600 M16)', async () => {
    let done!: () => void;
    AREAS[''] = one(() => new Promise<Record<string, unknown>>((r) => (done = () => r({ n: 1 }))));
    app = mount(RenderView, { target: document.body, props: { res: route('#/') } });
    await settle();
    expect(document.querySelector('.home-skel')).not.toBeNull();
    // the page paints its title and says what it waits for, never grey rows alone (cold test 2, M9)
    expect(document.querySelector('.home-skel h1')?.textContent).toBe('Home');
    expect(document.querySelector('.home-skel [role=status]')?.textContent).toContain('Reading what needs you…');
    done();
    await settle();
    expect(document.querySelector('.home-skel')).toBeNull();
    expect(document.querySelector('h1.probe')?.textContent).toBe('1');
  });

  it('r4 M1: while the browser demo starts its engine, the skeleton says so, never only that it reads', async () => {
    const w = window as unknown as { __pactoReady?: Promise<void>; __pactoServe?: unknown };
    w.__pactoReady = new Promise(() => {}); delete w.__pactoServe;
    try {
      AREAS[''] = one(() => new Promise<Record<string, unknown>>(() => {}));
      app = mount(RenderView, { target: document.body, props: { res: route('#/') } });
      await settle();
      expect(document.querySelector('.home-skel [role=status]')?.textContent).toMatch(/Starting Pacto in your browser/);
    } finally { delete w.__pactoReady; }
  });

  it('says it is loading while any other page reads, never a blank page (cold test 3, M21)', async () => {
    let done!: () => void;
    AREAS.metrics = one(() => new Promise<Record<string, unknown>>((r) => (done = () => r({ n: 1 }))));
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics') } });
    await settle();
    expect(document.querySelector('[data-page-loading] [role=status]')?.textContent).toContain('Loading this page…');
    done();
    await settle();
    expect(document.querySelector('[data-page-loading]')).toBeNull();
    expect(document.querySelector('h1.probe')?.textContent).toBe('1');
  });

  it('moves focus from the top bar to the page once a new page draws, so search keeps no focus ring (cold test 2, M9)', async () => {
    AREAS.metrics = one(async () => ({ n: 1 }));
    AREAS.audit = one(async () => ({ n: 2 }));
    document.body.innerHTML = '<header class="topbar"><button id="top-search">Search</button></header><main id="main" tabindex="-1"><div id="app"></div></main>';
    app = mount(RenderView, { target: document.getElementById('app')!, props: { res: route('#/metrics') } });
    await settle();
    document.getElementById('top-search')!.focus();
    unmount(app);
    app = mount(RenderView, { target: document.getElementById('app')!, props: { res: route('#/audit') } });
    await settle();
    expect(document.activeElement?.id).toBe('main');
    // focus a person put inside the page stays where it is
    const b = document.createElement('button'); document.getElementById('app')!.append(b); b.focus();
    live.tick++;
    await settle();
    expect(document.activeElement).toBe(b);
  });

  it('says so when a page cannot load', async () => {
    AREAS.audit = one(async () => { throw new Error('forbidden'); });
    app = mount(RenderView, { target: document.body, props: { res: route('#/audit') } });
    await settle();
    expect(document.querySelector('[data-page-error] b')?.textContent).toBe('This page could not load.');
    expect(document.querySelector('[data-load-error]')?.textContent).toBe('Forbidden Try again');
  });

  it('draws Home\'s failure under the header Home draws, with no trail above its title (R8-34)', async () => {
    AREAS[''] = one(async () => { throw new Error('forbidden'); });
    app = mount(RenderView, { target: document.body, props: { res: route('#/') } });
    await settle();
    expect(document.querySelector('[data-page-error]')).not.toBeNull();
    for (let i = 0; i < 50 && !document.querySelector('h1'); i++) { await new Promise((r) => setTimeout(r, 20)); await settle(); }
    expect(document.querySelector('h1')?.textContent).toContain('Home');
    expect(document.querySelector('.crumb')).toBeNull();
  });

  it('marks the page region busy while the page\'s data reads', async () => {
    let done!: () => void;
    AREAS.metrics = one(() => new Promise((r) => (done = () => r({ n: 1 }))));
    const page = Object.assign(document.createElement('div'), { id: 'app' });
    document.body.append(page);
    app = mount(RenderView, { target: page, props: { res: route('#/metrics') } });
    await settle();
    expect(page.getAttribute('aria-busy')).toBe('true');
    done();
    await settle();
    expect(page.hasAttribute('aria-busy')).toBe(false);
  });

  it('draws the first page whose match holds, and nothing at this address when no page of the area answers', async () => {
    AREAS.metrics = async () => ({ pages: [{ match: (r) => r.seg[1] === 'runs', load: async () => ({ n: 1 }), view: Probe }, { match: (r) => !r.seg[1], load: async () => ({ n: 2 }), view: Probe }] });
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics/runs') } });
    await settle();
    expect(document.querySelector('h1.probe')?.textContent).toBe('1');
    unmount(app);
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics') } });
    await settle();
    expect(document.querySelector('h1.probe')?.textContent).toBe('2');
    unmount(app);
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics/nope') } });
    await settle();
    await vi.waitFor(() => expect(document.querySelector('h1')?.textContent).toBe('Page not found'));
  });

  it('renders Home, whose page key is the empty string', async () => {
    AREAS[''] = one(async () => ({ n: 7 }));
    app = mount(RenderView, { target: document.body, props: { res: route('#/') } });
    await settle();
    expect(document.querySelector('h1.probe')?.textContent).toBe('7');
  });

  it('runs live ticks that land while the page reads as one read after it, never one read each', async () => {
    let calls = 0; const pending: (() => void)[] = [];
    AREAS.metrics = one(() => { calls++; return new Promise((r) => pending.push(() => r({ n: calls }))); });
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics') } });
    await settle();
    for (let i = 0; i < 5; i++) { live.tick++; await settle(); }
    expect(calls).toBe(1);
    pending.shift()!();
    await settle();
    expect(calls).toBe(2);
    pending.shift()!();
    await settle();
    expect(calls).toBe(2);
    expect(document.querySelector('h1.probe')?.textContent).toBe('2');
  });
});

// R17-11 (RC106): a background refresh never unmounts an open drawer or form, never resets what is typed in it and never
// re-runs a check derived from data that did not change: the page is patched in place (data/keepSame.ts)
describe('RenderView: a background refresh while a drawer is open', () => {
  afterEach(() => { for (const k of Object.keys(AREAS)) delete AREAS[k]; resetLive(); document.body.innerHTML = ''; delete (globalThis as { __drawerProbe?: unknown }).__drawerProbe; });
  it('refreshes 20 times: the drawer, its form and the typed sign-in stay; the check runs once; a real change still lands', async () => {
    const Drawer = (await import('./testdata/DrawerProbe.svelte')).default;
    let n = 0;
    AREAS.build = async () => ({ pages: [{ match: () => true, load: async () => ({ n: ++n > 15 ? 2 : 1, src: { fields: ['name', 'ep'] } }), view: Drawer }] });
    const app = mount(RenderView, { target: document.body, props: { res: route('#/build/path/sources/connect') } });
    await settle();
    const dlg = document.querySelector('[role=dialog]')!, input = dlg.querySelector('input')!;
    input.value = 'typed';
    for (let i = 0; i < 20; i++) { live.tick++; await settle(); }
    const c = (globalThis as { __drawerProbe?: { mounts: number; checks: number } }).__drawerProbe!;
    expect(document.querySelector('[role=dialog]')).toBe(dlg);
    expect(document.querySelector('input')!.value).toBe('typed');
    expect(c.mounts).toBe(1);
    expect(c.checks).toBe(1);
    expect(document.querySelector('h1.probe')!.textContent).toBe('2');
    unmount(app);
  });
});
