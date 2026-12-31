// The address keys are namespaced (W05, RC52): a page key never changes who the tab acts as, the scale or a demo switch.
// This walks every source file under src/, so a new page that reads or writes a host key fails here.
import { describe, it, expect, vi } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { HOST_KEYS, SHELL_KEYS, unknownParams } from './data/urlParams.ts';
import { bootParam } from './data/bootParam.ts';
import { withQ } from './kit/kit.ts';
import { PARAMS } from './router.ts';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// the readers of the host's keys: the boot switches themselves, nothing else
const HOST_READERS = new Set(['app/data/frame.svelte.ts', 'app/data/live.svelte.ts', 'app/Frame.svelte', 'app/data/bootParam.ts', 'app/data/urlParams.ts', 'story/StoryApp.svelte']);
const keys = HOST_KEYS.join('|');
const READ = new RegExp(`\\.(?:get|has|getAll)\\('(${keys})'\\)|bootParam\\('(${keys})'\\)`, 'g');
const FIELD = new RegExp(`data-f="(${keys})"`, 'g');
const WRITE = new RegExp(`withQ\\([^\\n]*?\\{[^}\\n]*\\b(${keys})\\s*:`, 'g');
// every page key a view reads: q.get('x'), p.get('x'), data-f="x"
const PAGE = /\.(?:get|has)\('([a-z][a-zA-Z0-9-]*)'\)|data-f="([a-z][a-zA-Z0-9-]*)"/g;

describe('the address keys are namespaced (W05, RC52)', () => {
  const all = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const);
  it('no source outside the boot switches reads or writes a host key', () => {
    const bad: string[] = [];
    for (const [f, s] of all) {
      if (HOST_READERS.has(f)) continue;
      for (const re of [READ, FIELD, WRITE]) for (const m of s.matchAll(re)) bad.push(`${f}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });
  it('every page key of every view, with any value, leaves who I am, the scale and the theme as they were', () => {
    const pageKeys = new Set<string>();
    for (const [f, s] of all) if (f.startsWith('app/views/')) for (const m of s.matchAll(PAGE)) pageKeys.add(m[1] ?? m[2]);
    expect(pageKeys.size).toBeGreaterThan(20);
    for (const k of pageKeys) {
      expect(HOST_KEYS, `a view reads the host key ${k}`).not.toContain(k);
      for (const v of ['alice', 'static', 'viewer', '1000', 'bogus']) {
        const loc = { search: '?as=sam&scale=10', hash: `#/x?${k}=${v}` };
        expect([bootParam('as', loc), bootParam('scale', loc), bootParam('theme', loc)]).toEqual(['sam', '10', null]);
      }
    }
  });
  it('every view area declares each page key it reads, and none is a host or shell key', () => {
    const missing: string[] = [];
    for (const [f, s] of all) {
      const area = f.match(/^app\/views\/([^/]+)\//)?.[1];
      if (!area) continue;
      for (const m of s.matchAll(PAGE)) { const k = m[1] ?? m[2]; if (!SHELL_KEYS.includes(k) && !PARAMS[area]?.includes(k)) missing.push(`${f}: ${k}`); }
    }
    expect(missing, 'add the key to PARAMS in router.ts').toEqual([]);
    for (const ks of Object.values(PARAMS)) for (const k of ks) { expect(HOST_KEYS).not.toContain(k); expect(SHELL_KEYS).not.toContain(k); }
  });
  it('withQ drops a page write of a host key, keeps shell and page keys', () => {
    const err = vi.spyOn(console, 'error').mockImplementation(() => {});
    expect(withQ('#/build/path/sources/connect?step=2', { as: 'static', auth: 'static', show: 'all' })).toBe('#/build/path/sources/connect?step=2&auth=static&show=all');
    expect(err).toHaveBeenCalledOnce();
    err.mockRestore();
  });
  it('a page key that only looks like a person is reported, never taken as one', () => {
    expect(unknownParams('#/build/path/sources/connect?as=static', true)).toEqual(['as']);
    expect(SHELL_KEYS.some((k) => HOST_KEYS.includes(k))).toBe(false);
  });
});

describe('a declared page value that the address does not hold is said, never applied silently (W05, RC52)', () => {
  it('badValues names each key whose value the page does not take', async () => {
    const { badValues } = await import('./router.ts');
    const values = { metric: ['changes', 'breaking'], window: ['7', '30'] };
    expect(badValues(values, new URLSearchParams('metric=bogus&window=30&other=x'))).toEqual([['metric', 'changes, breaking']]);
    expect(badValues(values, new URLSearchParams('metric=&window=7'))).toEqual([]);
    expect(badValues(undefined, new URLSearchParams('metric=bogus'))).toEqual([]);
  });
  it('the Run records page declares the values of metric and verdict', async () => {
    const { pages } = await import('./views/ops/area.ts');
    const runs = pages.find((p) => p.match({ path: '/metrics/runs', seg: ['metrics', 'runs'], query: new URLSearchParams() }));
    expect(runs?.values?.metric).toContain('changes');
    expect(runs?.values?.verdict).toContain('breaking');
  });
});
