// One search rule (W20, RC15): every search box reads the one index (palette.ts: its normalization, aliases and ranking,
// directly or through map/rank.ts), opens the palette, or is a list filter whose no-match state is the one NoMatch, which
// offers a search of everything for the same words. This walks every component, so a new search box that is none of
// these fails here.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const SEARCH = /type="search"|role="search"|role="combobox"/;
const WIRED = /from '(?:[./]*\/)?(?:kit\/)?match\.ts'|from '[./]*\/?(?:\.\.\/)*palette\.ts'|from '\.\/palette\.ts'|from '[./]*map\/rank\.ts'|from '\.\/rank\.ts'|\bopenSearch\b|\bsearchFor\b|\bNoMatch\b/;
// ponytail: the list filters that still draw a no-match of their own, each to move onto NoMatch; the list only shrinks
const UNWIRED = new Set(['app/kit/TimelineFilters.svelte', 'app/map/FleetTable.svelte', 'app/views/arrives/BuildAdvanced.svelte', 'app/views/arrives/CfView.svelte',
  'app/views/arrives/ServiceBuilder.svelte', 'app/views/changes/HistorySection.svelte', 'app/views/changes/ViewCheckChange.svelte', 'app/views/delivery/EnvGrid.svelte', 'app/views/entity/Filt.svelte',
  'app/views/entity/ViewOwner.svelte', 'app/views/ops/SrcHub.svelte', 'app/views/ops/TouchedLens.svelte']);

describe('every search box reads the one index or offers it (W20, RC15)', () => {
  const boxes = files(SRC).map((f) => [relative(SRC, f), readFileSync(f, 'utf8')] as const).filter(([, s]) => SEARCH.test(s));
  it('finds the search boxes', () => expect(boxes.length).toBeGreaterThan(10));
  it('each is wired to the index, opens the palette or ends on NoMatch', () => {
    const bad = boxes.filter(([f, s]) => !WIRED.test(s) && !UNWIRED.has(f)).map(([f]) => f);
    expect(bad).toEqual([]);
  });
  it('the debt list only shrinks: a box wired since leaves it', () => {
    const wired = boxes.filter(([f, s]) => UNWIRED.has(f) && WIRED.test(s)).map(([f]) => f);
    expect(wired, 'remove these from UNWIRED').toEqual([]);
  });
  it('no two search boxes share a placeholder', () => {
    const seen = new Map<string, string>();
    const dup: string[] = [];
    for (const [f, s] of boxes) for (const m of s.matchAll(/type="search"[^>]*?placeholder="([^"]+)"|placeholder="([^"]+)"[^>]*?type="search"/g)) { const p = m[1] ?? m[2]; if (seen.has(p) && seen.get(p) !== f) dup.push(`${p}: ${seen.get(p)} and ${f}`); seen.set(p, f); }
    expect(dup).toEqual([]);
  });
});
