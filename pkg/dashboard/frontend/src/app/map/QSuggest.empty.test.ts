// R8-25 (RC15): a find box with no match draws no empty dropdown: its suggestion list hides once it holds no option, and
// the one no-match line (kit/NoMatch) offers Clear. The class: every combobox's listbox that is shown by a hidden={..}
// binding hides on an empty list too.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
describe('no empty dropdown (R8-25)', () => {
  it('every combobox listbox toggled by hidden={..} hides when it lists nothing', () => {
    const bad = files(APP).flatMap((f) => { const s = readFileSync(f, 'utf8'); if (!s.includes('role="combobox"')) return []; return [...s.matchAll(/<ul[^>]*role="listbox"[^>]*hidden=\{([^}]*)\}/g)].filter((m) => !/\.length|\.some\(/.test(m[1])).map(() => relative(APP, f)); });
    expect(bad).toEqual([]);
  });
  it('the map find box ends a search with no match on the one no-match line and Clear', () => {
    const s = readFileSync(join(__dirname, 'QSuggest.svelte'), 'utf8');
    expect(s).toMatch(/hidden=\{!open \|\| !hits\.length\}/);
    expect(s).toMatch(/<NoMatch [^>]*\/><button[^>]*data-find-clear/);
  });
});
