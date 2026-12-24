// R10 S0 (d), RC12: a number in a heading, chip, badge, tab, tile, toast or live region comes from a registry fact: a <Num
// fact=..> or an element carrying data-fact / data-fig (figAttrs), so the static check knows which fact it shows and
// stress.spec.ts and facts.property.test.ts hold every surface of the fact to one number. This walks every component and
// fails a figure surface that draws a number (plural(), fmt(), a .total, .length or .size, a bare count) without a key.
// FIGURE_DEBT is the per-file count of keyless figure surfaces when the rule landed; it only shrinks, by owning lane.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { execFileSync } from 'node:child_process';
import { FIGURE_DEBT, FIGURE_DEBT_BY_LANE } from './facts.figures.debt.ts';
import { LANES, laneOf } from '../facts.allow.ts';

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

// a lane's debt sum at a ref; null when the ref has no split debt file yet
function debtAt(ref: string, l: string): number | null {
  try {
    const s = execFileSync('git', ['show', `${ref}:pkg/dashboard/frontend/src/app/data/facts.figures.debt.${l}.ts`], { cwd: __dirname, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
    return [...s.matchAll(/^ {2}'[^']+': (\d+),/gm)].reduce((n, m) => n + Number(m[1]), 0);
  } catch { return null; }
}

describe('every figure surface names its registry fact (R10 S0 d)', () => {
  const counts = Object.fromEntries(files(APP).map((f) => [relative(APP, f), keyless(readFileSync(f, 'utf8'))] as const).filter(([, n]) => n > 0));
  it('no component draws more keyless figures than its debt', () => {
    expect(Object.entries(counts).filter(([f, n]) => n > (FIGURE_DEBT[f] ?? 0)).map(([f, n]) => `${f}: ${n} keyless (debt ${FIGURE_DEBT[f] ?? 0}): draw it through <Num fact> or figAttrs`)).toEqual([]);
  });
  it('the debt only shrinks: lower an entry once its file draws fewer', () => {
    expect(Object.entries(FIGURE_DEBT).filter(([f, n]) => (counts[f] ?? 0) < n).map(([f, n]) => `${f}: debt ${n}, now ${counts[f] ?? 0}`)).toEqual([]);
  });
  // the per-lane ratchet (round 11 S0/S2): each entry sits in its owner lane's file, and a lane's sum never grows past the
  // committed cap (facts.figures.debt.count) nor past origin/main's once it carries the split
  it('every entry sits in its owner lane\'s file, once', () => {
    for (const l of LANES) for (const f of Object.keys(FIGURE_DEBT_BY_LANE[l])) expect(laneOf(f), `${f} sits in facts.figures.debt.${l}.ts`).toBe(l);
    expect(Object.keys(FIGURE_DEBT).length).toBe(LANES.reduce((n, l) => n + Object.keys(FIGURE_DEBT_BY_LANE[l]).length, 0));
  });
  it('the ratchet: no lane\'s figure debt grows (facts.figures.debt.count, and origin/main once it carries the split)', () => {
    const cap = JSON.parse(readFileSync(join(__dirname, 'facts.figures.debt.count'), 'utf8')) as Record<string, number>;
    const sum = (o: Record<string, number>) => Object.values(o).reduce((a, b) => a + b, 0);
    for (const l of LANES) {
      expect(sum(FIGURE_DEBT_BY_LANE[l]), `lane ${l}: adding debt fails, key the figure instead`).toBeLessThanOrEqual(cap[l] ?? 0);
      const main = debtAt('origin/main', l);
      if (main !== null) expect(sum(FIGURE_DEBT_BY_LANE[l]), `lane ${l}: more debt than origin/main`).toBeLessThanOrEqual(main);
    }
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
