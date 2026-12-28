// R11-11 (RC60): the read decides its state. Every combination of rows, error, filters and partial maps to one state, a
// list with no rows is "no match" only while a filter is set, and every component that draws a no-match empty state
// decides it through listState or filtered (no component reuses the no-match text for a truly empty read).
import { describe, it, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { listState, filtered } from './readState.ts';

describe('listState', () => {
  for (const rows of [null, 0, 3]) for (const error of [false, true]) for (const f of [false, true]) for (const partial of [false, true]) {
    it(`rows ${rows} error ${error} filtered ${f} partial ${partial}`, () => {
      const s = listState({ rows, error, filtered: f, partial });
      if (error) expect(s).toBe('error');
      else if (rows == null) expect(s).toBe('loading');
      else if (rows === 0) expect(s).toBe(f ? 'nomatch' : 'empty');
      else expect(s).toBe(partial ? 'partial' : 'rows');
    });
  }
  it('filtered reads only the filter keys', () => {
    expect(filtered(new URLSearchParams('hp=2&focus=x'), ['env', 'q'])).toBe(false);
    expect(filtered(new URLSearchParams('env=prod'), ['env', 'q'])).toBe(true);
    expect(filtered(new URLSearchParams('q=%20'), ['env', 'q'])).toBe(false);
  });
});

// the components that still draw a no-match empty state with no read decision; it only shrinks
const RATCHET = new Set(['views/changes/HistorySection.svelte', 'views/ops/TouchedLens.svelte', 'views/ops/ViewAudit.svelte', 'views/ops/SrcRepos.svelte', 'views/ops/AudChain.svelte']);
describe('a no-match empty state is decided by the read', () => {
  it('every component drawing one decides it through listState or filtered', () => {
    const root = path.resolve(__dirname, '..');
    const files = (fs.readdirSync(root, { recursive: true }) as string[]).filter((f) => f.endsWith('.svelte'));
    const bad = files.filter((f) => { const s = fs.readFileSync(path.join(root, f), 'utf8'); return /<Empty[^>]*title="[^"]*\bmatch/.test(s) && !/\b(listState|filtered)\(/.test(s); });
    expect(bad.filter((f) => !RATCHET.has(f))).toEqual([]);
    expect([...RATCHET].filter((f) => !bad.includes(f)), 'a ratchet entry that adopted the rule: delete it').toEqual([]);
  });
});

// R11-11 (RC60): the demo's stand-in app page (examples/demo/preview-app.html, opened by Open app) is no dead end: it links
// back into the service's builder, where Publish and Discard are, and the route scans read it (paths-lib STANDINS)
describe('the preview app page links back to its builder', () => {
  it('carries a data-pa-back link the page points at the service builder', () => {
    const demo = path.resolve(__dirname, '../../../../../../examples/demo');
    expect(fs.readFileSync(path.join(demo, 'preview-app.html'), 'utf8')).toMatch(/<a data-pa-back href="index\.html#\/">/);
    expect(fs.readFileSync(path.join(demo, 'preview-app.js'), 'utf8')).toContain("#/services/${encodeURIComponent(q.get('service'))}?edit=1");
    expect(fs.readFileSync(path.resolve(__dirname, '../../../e2e-functional/paths-lib.mjs'), 'utf8')).toMatch(/STANDINS = \[\{ id: 'preview-app', page: 'preview-app\.html' \}\]/);
  });
});
