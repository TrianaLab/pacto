// R10 S0 (d), RC12: a number in a heading, chip, badge, tab, tile, toast or live region comes from a registry fact: a <Num
// fact=..> or an element carrying data-fact / data-fig (figAttrs), so the static check knows which fact it shows and
// stress.spec.ts and facts.property.test.ts hold every surface of the fact to one number. This walks every component and
// fails a figure surface that draws a number (plural(), fmt(), a .total, .length or .size, a bare count) without a key.
// FIGURE_DEBT is the per-file count of keyless figure surfaces when the rule landed; it only shrinks, by owning lane.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { FIGURE_DEBT } from './facts.figures.debt.ts';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : f.endsWith('.svelte') ? [p] : []; });
const uncommented = (s: string) => { let t = s, u = ''; while (u !== t) { u = t; t = t.replace(/<!--[\s\S]*?-->/g, ''); } return t; };
// a figure surface: a heading, a toast or live region, or an element whose class names a chip, badge, tab, tile or key figure
const SURFACE = /<(h[1-6])\b([^>]*)>([\s\S]*?)<\/\1>|<(\w+)\b([^>]*(?:class="[^"]*\b(?:chip|chipl|badge|tab|tile|kpi|count)\b[^"]*"|aria-live=|role="(?:status|alert)")[^>]*)>([^<]*?)<\/\4>/g;
// a number drawn in it
const NUMBER = /\{[^{}]*(?:\bplural\(|\bfmt\(|\.total\b|\.length\b|\.size\b|\bcount\b)[^{}]*\}/;
const KEYED = /data-fact|data-fig|figAttrs\(|<Num\b[^>]*\bfact=/;
export function keyless(src: string): number {
  let n = 0;
  for (const m of uncommented(src).matchAll(SURFACE)) {
    const attrs = m[2] ?? m[5] ?? '', body = m[3] ?? m[6] ?? '';
    if (NUMBER.test(body.replace(/<Num\b[^>]*>/g, '')) && !KEYED.test(attrs) && !KEYED.test(body)) n++;
  }
  return n;
}

describe('every figure surface names its registry fact (R10 S0 d)', () => {
  const counts = Object.fromEntries(files(APP).map((f) => [relative(APP, f), keyless(readFileSync(f, 'utf8'))] as const).filter(([, n]) => n > 0));
  it('no component draws more keyless figures than its debt', () => {
    expect(Object.entries(counts).filter(([f, n]) => n > (FIGURE_DEBT[f] ?? 0)).map(([f, n]) => `${f}: ${n} keyless (debt ${FIGURE_DEBT[f] ?? 0}): draw it through <Num fact> or figAttrs`)).toEqual([]);
  });
  it('the debt only shrinks: lower an entry once its file draws fewer', () => {
    expect(Object.entries(FIGURE_DEBT).filter(([f, n]) => (counts[f] ?? 0) < n).map(([f, n]) => `${f}: debt ${n}, now ${counts[f] ?? 0}`)).toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(keyless('<h2 class="h4">Clusters <span class="more">{plural(n, \'cluster\')}</span></h2>')).toBe(1);
    expect(keyless('<span class="chip">{rows.length}</span>')).toBe(1);
    expect(keyless('<p aria-live="polite">{fmt(total)} shown</p>')).toBe(1);
    expect(keyless('<h2>Clusters <span {...figAttrs(\'clusters.fleet\')}>{plural(n, \'cluster\')}</span></h2>')).toBe(0);
    expect(keyless('<h2>Services <Num n={F} one="service" to="#/" fact="services" /></h2>')).toBe(0);
    expect(keyless('<h2>{name}</h2>')).toBe(0);
  });
});
