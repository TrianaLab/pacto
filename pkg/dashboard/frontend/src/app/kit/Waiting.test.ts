import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import Waiting, { LOAD_BOUND_MS, withoutScale, waitingFor } from './Waiting.svelte';

type W = Window & { __pactoReady?: unknown; __pactoServe?: unknown; __pactoScale?: string };
describe('Waiting (U01: every load has a time bound)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.useRealTimers(); const w = window as W; delete w.__pactoReady; delete w.__pactoServe; delete w.__pactoScale; });
  it('says what it waits for past the bound, with Try again', () => {
    vi.useFakeTimers();
    const retry = vi.fn();
    app = mount(Waiting, { target: document.body, props: { say: 'Loading this page…', retry } }); flushSync();
    expect(document.querySelector('[data-waiting-late]')).toBeNull();
    vi.advanceTimersByTime(LOAD_BOUND_MS); flushSync();
    expect(document.querySelector('[data-waiting-late]')?.textContent).toContain('still waiting for the answers this page reads');
    document.querySelector<HTMLButtonElement>('[data-waiting-retry]')!.click(); flushSync();
    expect(retry).toHaveBeenCalledOnce();
    expect(document.querySelector('[data-waiting-late]')).toBeNull();
  });
  it('names the large fleet while the engine builds it and offers the usual one', () => {
    vi.useFakeTimers();
    const w = window as W; w.__pactoReady = Promise.resolve(); w.__pactoScale = '1000';
    app = mount(Waiting, { target: document.body, props: { say: 'Starting' } }); flushSync();
    vi.advanceTimersByTime(LOAD_BOUND_MS); flushSync();
    expect(waitingFor()).toContain('large fleet');
    expect(document.querySelector('[data-waiting-out]')?.textContent).toBe('Open the usual fleet');
  });
  // R4-12 (RC23): while the engine downloads, the notice reads the bytes that arrived, so a slow load reads as moving
  it('reads the engine download as it arrives', () => {
    const w = window as W & { __pactoLoad?: { got: number; total: number; done?: boolean } };
    w.__pactoReady = Promise.resolve(); w.__pactoLoad = { got: 0, total: 0 };
    app = mount(Waiting, { target: document.body, props: { say: 'Starting' } }); flushSync();
    w.__pactoLoad = { got: 12 * 1048576, total: 30 * 1048576 }; dispatchEvent(new Event('pacto:load-progress')); flushSync();
    expect(document.querySelector('[data-waiting-load]')?.textContent).toBe('(12.0 of 30.0 MB downloaded)');
    w.__pactoLoad = { got: 30 * 1048576, total: 30 * 1048576, done: true }; dispatchEvent(new Event('pacto:load-progress')); flushSync();
    expect(document.querySelector('[data-waiting-load]')?.textContent).toMatch(/the [0-9.]+ MB engine is downloaded, starting it/);
    delete w.__pactoLoad;
  });
  it('drops the scale from the query and the hash', () => {
    expect(withoutScale('http://x/index.html?scale=1000&live=0#/services/a?scale=10&tab=b')).toBe('http://x/index.html?live=0#/services/a?tab=b');
  });
  // the class check: no page or kit part draws a loading line of its own; it draws Waiting. RATCHET lists the files of the
  // other fix lanes (unified audit round 1) still drawing their own; it may only shrink.
  const RATCHET = ['map/FleetMap.svelte', 'map/FleetTable.svelte', 'views/arrives/ServiceBuilder.svelte', 'views/entity/DataStores.svelte', 'views/entity/ViewService.svelte'];
  it('is the one loading line of the app', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') && f !== 'Waiting.svelte' ? [p] : []; });
    const bad = walk(join(__dirname, '..')).filter((p) => /role="status"[^>]*>\s*(<span[^>]*spin[^>]*>[^<]*<\/span>\s*)?(Loading|Starting|Reading)[^<]*…/.test(readFileSync(p, 'utf8')));
    expect(bad.map((p) => p.slice(join(__dirname, '..').length + 1)).filter((p) => !RATCHET.includes(p))).toEqual([]);
  }, 30_000);
});

// R18-23 V33: the skeleton says "first visit" only on a first visit
import HomeSkel from '../HomeSkel.svelte';
it('says "the first visit" only before the engine first answered in this browser', async () => {
  const { mount: m, unmount: u } = await import('svelte');
  const w = window as unknown as { __pactoReady?: unknown; __pactoServe?: unknown };
  w.__pactoReady = Promise.resolve(); delete w.__pactoServe;
  localStorage.removeItem('pacto-engine-started');
  let a = m(HomeSkel, { target: document.body });
  expect(document.body.textContent).toContain('the first visit');
  u(a); document.body.innerHTML = '';
  localStorage.setItem('pacto-engine-started', '1');
  a = m(HomeSkel, { target: document.body });
  expect(document.body.textContent).toContain('Starting Pacto in your browser');
  expect(document.body.textContent).not.toContain('first visit');
  u(a); document.body.innerHTML = ''; delete w.__pactoReady; localStorage.removeItem('pacto-engine-started');
});
