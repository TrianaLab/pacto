// R14-23 (RC40) class property: every relation an isometric legend lists (IsoStage ISO_EDGES) is drawn with a line
// pattern of its own, so no two series read alike by colour alone (a person who cannot tell the colours apart, or a
// printout, still tells calls from delivers). Read from the stylesheets the drawings use, in cascade order.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const css = ['iso.css', 'views.css'].map((f) => readFileSync(join(__dirname, '../styles', f), 'utf8')).join('\n');
const stage = readFileSync(join(__dirname, 'IsoStage.svelte'), 'utf8');
const series = [...(/const ISO_EDGES = \[(.*?)\] as const/s.exec(stage)?.[1] ?? '').matchAll(/\['([^']+)', '/g)].map((m) => m[1]);
// the dash pattern a class list resolves to: the base rule, then every `.iso-e.<word> .flw` rule whose words it has, in order
function dashOf(cls: string): string {
  const words = new Set(cls.split(' '));
  let dash = /\.iso-e \.flw \{[^}]*stroke-dasharray: ([^;]+);/.exec(css)?.[1] ?? '';
  for (const m of css.matchAll(/((?:\.iso-e(?:\.[\w-]+)+ \.flw,? ?)+)\{([^}]*)\}/g)) {
    const d = /stroke-dasharray: ([^;]+);/.exec(m[2])?.[1]; if (!d) continue;
    for (const sel of m[1].split(',').map((x) => x.trim()).filter(Boolean)) {
      const ws = sel.replace(/ \.flw$/, '').split('.').slice(2);
      if (ws.length && !ws.includes('on') && !ws.includes('hot') && ws.every((w) => words.has(w))) dash = d.trim();
    }
  }
  return dash;
}

it('reads the legend\'s relations', () => { expect(series.length).toBeGreaterThanOrEqual(8); expect(dashOf('calls')).toBe('7 5'); expect(dashOf('calls inferred')).toBe('4 2 1 2 1 2'); expect(dashOf('track')).toBe('none'); });
it('draws every relation the legend lists with a line pattern no other relation shares', () => {
  const pats = series.map((s) => [s, dashOf(s)] as const);
  const seen = new Map<string, string>();
  for (const [s, d] of pats) { expect(seen.get(d), `${s} and ${seen.get(d)} share the pattern ${d}`).toBeUndefined(); seen.set(d, s); }
});
