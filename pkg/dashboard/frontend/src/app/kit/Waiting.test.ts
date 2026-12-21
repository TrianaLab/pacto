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
