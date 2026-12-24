// R10-26 (RC63): a filter chip is a toggle button (aria-pressed) that writes the page state, never a link marked with
// aria-current (a reader hears "current page" on a filter). This walks every component; DEBT names the files still drawing
// one, by owning lane, and only shrinks.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : f.endsWith('.svelte') ? [p] : []; });
const CHIP_LINK = /<a class="chip\b[^"]*"[^>]*aria-current/g;
// ponytail: sources lane's saved-view chip moves onto a toggle in its lane
const DEBT: Record<string, number> = { 'views/ops/AudSaved.svelte': 1 };
it('no filter chip is a link marked current', () => {
  const n = Object.fromEntries(files(APP).map((f) => [relative(APP, f), (readFileSync(f, 'utf8').match(CHIP_LINK) ?? []).length] as const).filter(([, k]) => k));
  expect(Object.entries(n).filter(([f, k]) => k > (DEBT[f] ?? 0)).map(([f, k]) => `${f}: ${k}`), 'draw <button class="chip" aria-pressed>').toEqual([]);
  expect(Object.entries(DEBT).filter(([f, k]) => (n[f] ?? 0) < k).map(([f]) => f), 'lower these in DEBT').toEqual([]);
  expect('<a class="chip" href="#/" aria-current="true">All</a>'.match(CHIP_LINK)).not.toBeNull();
});
