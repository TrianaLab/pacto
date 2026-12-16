// WCAG 2.2 AA over every token pair the palette can make, in both themes (visual direction A, section 6.2). The rendered
// axe runs prove the pages use the pairs the palette intends; this proves every intended pair passes before a page
// draws it. Every colour token carries a role below, so a new colour forces a contrast decision.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { colour, contrast, over, parse, themeMaps, type Theme } from './wcag';

const TEXT_FLOOR = 4.5; // WCAG 1.4.3
const MARK_FLOOR = 3; // WCAG 1.4.11
const SRC = 'src/app/styles/contrast.test.ts';

const css = readFileSync(`${process.cwd()}/src/app/styles/tokens.css`, 'utf8');
const maps = themeMaps(css);

const TEXT = ['--c-text', '--c-text-2', '--c-text-3', '--c-neutral', '--c-ok', '--c-warn', '--c-err', '--c-info', '--c-accent'];
const GROUND = ['--c-bg', '--c-surface', '--c-surface-raised', '--c-surface-hover', '--c-surface-inset', '--c-canvas', '--c-rail'];
const KINDS = ['svc', 'db', 'cache', 'queue', 'bucket', 'model', 'edge', 'att', 'ground'];
const STATES = ['ok', 'warn', 'err', 'unk'];
const CODE = ['--c-code-fg', '--c-code-comment', '--c-code-key', '--c-code-str', '--c-code-num', '--c-code-del'];
// text on its own fill: [text, fill]
const ON_FILL: [string, string][] = [
  ['--c-ok', '--c-ok-bg'], ['--c-warn', '--c-warn-bg'], ['--c-err', '--c-err-bg'], ['--c-info', '--c-info-bg'],
  ['--c-on-accent', '--c-accent'], ['--c-accent-ink', '--c-accent-bg'], ['--c-primary-ink', '--c-primary-bg'],
  ...['--c-ok-bg', '--c-warn-bg', '--c-err-bg', '--c-info-bg', '--c-neutral-bg', '--c-accent-bg'].map((f) => ['--c-text', f] as [string, string]),
  ...KINDS.map((k) => ['--c-text', `--k-${k}-t`] as [string, string]),
  ...STATES.map((s) => ['--c-text', `--s-${s}-t`] as [string, string]),
  ...['--iso-label-bg', '--iso-top', '--iso-plat-top', '--iso-note-bg', '--c-av-a', '--c-av-b'].map((f) => ['--c-text', f] as [string, string]),
  ...CODE.map((c) => [c, '--c-code-bg'] as [string, string]),
  // the demo switcher, dark in both themes
  ['--c-raw-hc7d2fe', '--c-raw-h1e1b4b'], ['--c-raw-hfff', '--c-raw-h4f46e5'],
];
// marks that carry meaning without text: fields, the main button, focus, edges, flow dots, status dots, lines, series
const MARK = ['--c-field-line', '--c-primary-line', '--c-accent', '--c-edge', '--c-flow-1', '--c-flow-2', '--c-ok', '--c-warn', '--c-err', '--c-info', '--iso-edge',
  '--line-0', '--line-1', '--line-2', '--line-3', '--line-4', '--line-5', '--chart-1', '--chart-2'];
const MARK_GROUND = ['--c-surface', '--c-surface-raised', '--c-canvas'];
// No contrast duty: rules, tints behind outlined shapes, shading of a face's sides, scrims and masks. A ratchet against
// the base branch: a token can leave this list, never join it without a reviewer editing the base.
const DECORATION = [
  '--c-border', '--c-border-strong', '--c-ok-border', '--c-warn-border', '--c-err-border', '--c-info-border', '--c-accent-border',
  '--iso-grid', '--iso-chan', '--iso-l', '--iso-r', '--iso-plat-l', '--iso-plat-r', '--iso-plate', '--iso-plate-line', '--iso-label-line',
  ...KINDS.flatMap((k) => [`--k-${k}-l`, `--k-${k}-r`]), ...STATES.flatMap((s) => [`--s-${s}-l`, `--s-${s}-r`]),
  '--chart-grid', '--chart-axis', '--c-av-a-line', '--c-av-b-line',
  '--c-raw-h000', '--c-raw-h111827', '--c-raw-h334155', '--c-raw-h4338ca', '--c-raw-he0e7ff', '--c-raw-rgba-0-0-0-45',
  '--iso-qta', '--iso-qla', '--iso-qra', '--iso-lamp-edge', '--iso-plat-edge', '--iso-flat',
  '--iso-plat-top-7', '--iso-plat-top-14', '--iso-plat-top-20', '--iso-plat-top-30', '--iso-plat-top-36',
  '--iso-plat-l-14', '--iso-plat-l-20', '--iso-plat-r-10', '--iso-plat-r-14',
];

/** A token's colour, a translucent one laid over the surface it sits on. */
function solid(theme: Theme, name: string) {
  const c = colour(maps[theme], name);
  if (!c) throw new Error(`${name} is no colour in ${theme}`);
  return c[3] < 1 ? over(c, colour(maps[theme], '--c-surface')!) : c;
}
function expectPair(theme: Theme, fg: string, bg: string, floor: number) {
  const r = contrast(solid(theme, fg), solid(theme, bg));
  expect(r, `${fg} on ${bg} in ${theme}: ${r.toFixed(2)}:1, floor ${floor}:1`).toBeGreaterThanOrEqual(floor);
}

describe('wcag maths', () => {
  const r = (a: string, b: string) => contrast(parse(a)!, parse(b)!);
  it('matches the section 4.4 tables', () => {
    expect(r('#2b2722', '#f3eee3')).toBeCloseTo(12.82, 2); // light text on bg
    expect(r('#665d53', '#ebe3d3')).toBeCloseTo(5.06, 2); // light text-3 on hover
    expect(r('#6a52c4', '#ebe3d3')).toBeCloseTo(4.55, 2); // the violet accent on hover
    expect(r('#f1ebe0', '#1e1b17')).toBeCloseTo(14.46, 2); // dark text on bg
    expect(r('#f29a8c', '#2e2923')).toBeCloseTo(6.71, 2); // the first dark err on raised
  });
  it('mixes in oklab and resolves var() chains', () => {
    expect(parse('color-mix(in oklab, #000 50%, #fff)')!.slice(0, 3).map((c) => Math.round(c * 255))).toEqual([99, 99, 99]);
    expect(parse('color-mix(in oklab, #9e4a24 100%, #fff)')!.slice(0, 3).map((c) => Math.round(c * 255))).toEqual([158, 74, 36]);
    expect(colour({ '--a': 'var(--b)', '--b': 'var(--c, #fff)' }, '--a')).toEqual([1, 1, 1, 1]);
  });
});

for (const theme of ['light', 'dark'] as Theme[]) {
  describe(`${theme} theme`, () => {
    it('sets every text token on every ground at 4.5:1', () => {
      for (const t of TEXT) for (const g of GROUND) expectPair(theme, t, g, TEXT_FLOOR);
    });
    it('sets every text on its own fill at 4.5:1', () => {
      for (const [t, f] of ON_FILL) expectPair(theme, t, f, TEXT_FLOOR);
    });
    it('draws every meaningful mark at 3:1 on surface, raised and canvas', () => {
      for (const m of MARK) for (const g of MARK_GROUND) expectPair(theme, m, g, MARK_FLOOR);
    });
  });
}

describe('the palette', () => {
  const roles = new Set([...TEXT, ...GROUND, ...MARK, ...DECORATION, ...ON_FILL.flat()]);
  it('gives every colour token a role', () => {
    const colours = Object.keys(maps.dark).filter((n) => colour(maps.light, n) || colour(maps.dark, n));
    expect(colours.filter((n) => !roles.has(n)), 'colour tokens with no role: add each to TEXT, GROUND, ON_FILL, MARK or DECORATION').toEqual([]);
    expect([...roles].filter((n) => !colours.includes(n)), 'roles for tokens that are gone').toEqual([]);
  });

  it('keeps the accent apart from the error red in both themes', () => {
    // hue in oklch, degrees: the terracotta stays toward rust, at least 20° from err, so it never reads as an error
    const hue = (theme: Theme, n: string) => {
      const [r, g, b] = solid(theme, n).map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
      const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b), m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b), s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
      return (Math.atan2(0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s, 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s) * 180) / Math.PI;
    };
    for (const theme of ['light', 'dark'] as Theme[]) expect(hue(theme, '--c-accent') - hue(theme, '--c-err'), theme).toBeGreaterThanOrEqual(20);
  });

  it('keeps a blue tint out of the dark grounds and greys', () => {
    // warm: red at or above blue in every ground, grey and ink
    for (const n of [...GROUND, '--c-text', '--c-text-2', '--c-text-3', '--c-neutral', '--c-border', '--c-border-strong', '--c-field-line', '--c-edge']) {
      const [r, , b] = solid('dark', n);
      expect(r, `${n} leans blue in dark`).toBeGreaterThanOrEqual(b);
    }
  });

  it('never adds a decoration token the base branch does not list', () => {
    let base = '';
    try {
      base = execFileSync('git', ['show', `${process.env.STYLE_BASE ?? 'origin/main'}:pkg/dashboard/frontend/${SRC}`], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
    } catch { return; } // the base predates this test, or the checkout has no base ref
    const listed = /const DECORATION = \[([\s\S]*?)\n\];/.exec(base)?.[1] ?? '';
    const baseOwn = new Set([...listed.matchAll(/'(--[a-z0-9-]+)'/g)].map((m) => m[1]));
    // the generated -l/-r names follow KINDS and STATES, which the same rule holds
    const own = DECORATION.filter((n) => !/^--[ks]-[a-z]+-[lr]$/.test(n));
    expect(own.filter((n) => !baseOwn.has(n)), 'new decoration tokens: give them a contrast role instead').toEqual([]);
  });
});
