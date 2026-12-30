import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import Waiting, { LOAD_BOUND_MS, usualHref, waitingFor } from './Waiting.svelte';

type W = Window & { __pactoReady?: unknown; __pactoServe?: unknown; __pactoFixture?: { id: string; scale: string; usual: string } };
describe('Waiting (U01: every load has a time bound)', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.useRealTimers(); const w = window as W; delete w.__pactoReady; delete w.__pactoServe; delete w.__pactoFixture; });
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
  // every part still read is busy, so a page that draws through Waiting never says it has drawn while a part will still grow
  // under its reader (stress build-catalog: the offerings' cards landed after drawn and moved Bring in out of view)
  it('marks its part busy while it reads', () => {
    app = mount(Waiting, { target: document.body, props: { say: 'Reading offerings…' } }); flushSync();
    expect(document.querySelector('[data-waiting]')?.getAttribute('aria-busy')).toBe('true');
  });
  it('names the large fleet while the engine builds it and offers the usual one', () => {
    vi.useFakeTimers();
    const w = window as W; w.__pactoReady = Promise.resolve(); w.__pactoFixture = { id: 'scale=1000', scale: '1000', usual: '?live=0' };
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
    expect(document.querySelector('[data-waiting-load]')?.textContent).toBe('(40% downloaded)');
    w.__pactoLoad = { got: 30 * 1048576, total: 30 * 1048576, done: true }; dispatchEvent(new Event('pacto:load-progress')); flushSync();
    expect(document.querySelector('[data-waiting-load]')?.textContent).toBe('(starting Pacto)');
    delete w.__pactoLoad;
  });
  // R16-12: the progress is said once, on the status line, and the line it follows drops its ellipsis
  it('says the download once, never after an ellipsis and never again in the late notice', () => {
    vi.useFakeTimers();
    const w = window as W & { __pactoLoad?: { got: number; total: number; done?: boolean } };
    w.__pactoReady = Promise.resolve(); w.__pactoLoad = { got: 1, total: 1, done: true };
    app = mount(Waiting, { target: document.body, props: { say: 'Loading this page…' } }); flushSync();
    vi.advanceTimersByTime(LOAD_BOUND_MS); flushSync();
    const text = document.querySelector('[data-waiting]')?.textContent ?? '';
    expect(text.split('starting Pacto').length - 1).toBe(1);
    expect(document.querySelector('[role="status"]')?.textContent).toContain('Loading this page (starting Pacto)');
    delete w.__pactoLoad;
  });
  it('opens the same page on the usual fleet, the address boot.js names without any fixture switch', () => {
    history.replaceState(null, '', '/index.html?state=large&live=0#/services/a?tab=b');
    (window as W).__pactoFixture = { id: 'scale=1000&state=large', scale: '1000', usual: '?live=0' };
    expect(usualHref()).toBe('/index.html?live=0#/services/a?tab=b');
  });
  // the class check: no page or kit part draws a loading line of its own (a status line that reads, or a spinner of its
  // own); it draws Waiting, the one loading state the behavioural detector waits on (data-waiting)
  it('is the one loading line of the app', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') && f !== 'Waiting.svelte' ? [p] : []; });
    const bad = walk(join(__dirname, '..')).filter((p) => /role="status"[^>]*>\s*(<span[^>]*spin[^>]*>[^<]*<\/span>\s*)?(Loading|Starting|Reading)\b|class="spin"/.test(readFileSync(p, 'utf8')));
    expect(bad.map((p) => p.slice(join(__dirname, '..').length + 1))).toEqual([]);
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
