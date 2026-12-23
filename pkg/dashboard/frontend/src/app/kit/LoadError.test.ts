import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import LoadError from './LoadError.svelte';
import { failureOf, DROPPED_TEXT, UPDATED_TEXT } from '../data/errors.ts';

// U25 (RC23): one failure, one sentence with its real cause, one action whose label matches it
describe('LoadError', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.unstubAllGlobals(); });
  it('retries a dropped connection with Try again', () => {
    const retry = vi.fn();
    app = mount(LoadError, { target: document.body, props: { f: failureOf(new TypeError('Failed to fetch')), retry } });
    expect(document.querySelector('[data-load-error]')?.textContent).toBe(`${DROPPED_TEXT} Try again`);
    document.querySelector<HTMLButtonElement>('[data-load-error-act]')!.click(); flushSync();
    expect(retry).toHaveBeenCalledOnce();
  });
  it('reloads an update with Reload, never Try again', () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...location, reload });
    app = mount(LoadError, { target: document.body, props: { f: failureOf(null, 'updated'), retry: vi.fn() } });
    expect(document.querySelector('[data-load-error]')?.textContent).toBe(`${UPDATED_TEXT} Reload`);
    document.querySelector<HTMLButtonElement>('[data-load-error-act]')!.click();
    expect(reload).toHaveBeenCalledOnce();
  });
  it('a dropped connection and an update each name the action they carry', () => {
    expect(failureOf(null, 'dropped').text).toContain('try again');
    expect(failureOf(null, 'updated').text).toContain('Reload');
  });
  // the class check: no part draws a retry of its own beside a failure; it draws LoadError (or Waiting while it waits)
  it('is the one retry of a failed load', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') && !['LoadError.svelte', 'Waiting.svelte'].includes(f) ? [p] : []; });
    expect(walk(join(__dirname, '..')).filter((p) => /(Try again|>Reload)<\/button>/.test(readFileSync(p, 'utf8')))).toEqual([]);
  }, 30_000);
});
