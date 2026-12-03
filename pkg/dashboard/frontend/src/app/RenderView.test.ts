import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import RenderView from './RenderView.svelte';
import Probe from './testdata/Probe.svelte';
import { route, AREAS } from './router.ts';
import { live, resetLive } from '../lib/live.svelte.ts';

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

  it('shows the not-yet state, linking to the same place on the current dashboard', () => {
    app = mount(RenderView, { target: document.body, props: { res: route('#/nowhere/acme') } });
    expect(document.body.innerHTML).toContain('<div class="empty" data-port="pending"><b>This page is not on the new dashboard yet</b><a href="./#/fleet/nowhere/acme">Open it on the current dashboard</a></div>');
  });

  it('renders a ported page with what its load read, and re-reads in place on a live tick', async () => {
    let n = 0;
    AREAS.metrics = async () => ({ default: Probe, load: async () => ({ n: ++n }) });
    app = mount(RenderView, { target: document.body, props: { res: route('#/metrics') } });
    await settle();
    const h = document.querySelector('h1.probe')!;
    expect(h.textContent).toBe('1');
    live.tick++;
    await settle();
    expect(document.querySelector('h1.probe')).toBe(h); // the same node: patched, never remounted
    expect(h.textContent).toBe('2');
  });

  it('says so when a page cannot load', async () => {
    AREAS.audit = async () => ({ default: Probe, load: async () => { throw new Error('forbidden'); } });
    app = mount(RenderView, { target: document.body, props: { res: route('#/audit') } });
    await settle();
    expect(document.querySelector('.empty[role=alert] b')?.textContent).toBe('This page could not load: forbidden');
  });

  it('marks the page region busy while the page\'s data reads', async () => {
    let done!: () => void;
    AREAS.metrics = async () => ({ default: Probe, load: () => new Promise((r) => (done = () => r({ n: 1 }))) });
    const page = Object.assign(document.createElement('div'), { id: 'app' });
    document.body.append(page);
    app = mount(RenderView, { target: page, props: { res: route('#/metrics') } });
    await settle();
    expect(page.getAttribute('aria-busy')).toBe('true');
    done();
    await settle();
    expect(page.hasAttribute('aria-busy')).toBe(false);
  });

  it('renders Home, whose page key is the empty string', async () => {
    AREAS[''] = async () => ({ default: Probe, load: async () => ({ n: 7 }) });
    app = mount(RenderView, { target: document.body, props: { res: route('#/') } });
    await settle();
    expect(document.querySelector('h1.probe')?.textContent).toBe('7');
  });

  it('runs live ticks that land while the page reads as one read after it, never one read each', async () => {
    let calls = 0; const pending: (() => void)[] = [];
    AREAS.metrics = async () => ({ default: Probe, load: () => { calls++; return new Promise((r) => pending.push(() => r({ n: calls }))); } });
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
