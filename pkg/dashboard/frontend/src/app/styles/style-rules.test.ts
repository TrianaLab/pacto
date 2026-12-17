// Tokens only, in the markup stylelint does not see (visual direction A, section 6.1): no hex or colour function in an SVG
// presentation attribute, a style: directive or a canvas fillStyle/strokeStyle. A drawing reads its colours from the
// tokens (a class, var() or getComputedStyle as lib/fleetMap/render.ts does). A file that still needs a literal is listed
// in ALLOW with its count, a list that only shrinks, like stylelint-allowlist.json.
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { expect, it } from 'vitest';

const ALLOW: Record<string, number> = {};

const SRC = join(process.cwd(), 'src');
const LIT = String.raw`(?:#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\()`;
const RULES: [string, RegExp][] = [
  ['presentation attribute', new RegExp(String.raw`\b(?:fill|stroke|stop-color|flood-color)\s*=\s*\{?\s*["'\x60]\s*${LIT}`, 'g')],
  ['setAttribute', new RegExp(String.raw`setAttribute\(\s*["'](?:fill|stroke|stop-color|flood-color)["']\s*,\s*["'\x60]\s*${LIT}`, 'g')],
  ['style: directive', new RegExp(String.raw`\bstyle:[a-z-]+\s*=\s*\{?\s*["'\x60][^"'\x60]*${LIT}`, 'g')],
  ['canvas style', new RegExp(String.raw`\.(?:fillStyle|strokeStyle|shadowColor)\s*=\s*[^;\n]*["'\x60]\s*${LIT}`, 'g')],
];

function files(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return p.endsWith(join('lib', 'generated')) ? [] : files(p);
    return /\.(svelte|ts)$/.test(e.name) && !/\.(test|spec)\.ts$|fixture|testkit/.test(e.name) ? [p] : [];
  });
}

it('keeps raw colours out of drawings, style: directives and canvas styles', () => {
  const found: Record<string, number> = {};
  const where: string[] = [];
  for (const f of files(SRC)) {
    const src = readFileSync(f, 'utf8'), rel = relative(process.cwd(), f);
    for (const [what, re] of RULES) {
      for (const m of src.matchAll(re)) {
        found[rel] = (found[rel] ?? 0) + 1;
        where.push(`${rel}:${src.slice(0, m.index).split('\n').length} ${what}: ${m[0]}`);
      }
    }
  }
  const grown = Object.keys(found).filter((f) => found[f] > (ALLOW[f] ?? 0));
  expect(grown.map((f) => where.filter((w) => w.startsWith(`${f}:`)).join('\n')), 'raw colours: use a token').toEqual([]);
  const stale = Object.keys(ALLOW).filter((f) => (found[f] ?? 0) < ALLOW[f]);
  expect(stale, 'fewer than listed: lower ALLOW').toEqual([]);
}, 30_000); // it reads every source file, which takes seconds on a busy runner

it('catches each form it looks for', () => {
  const hits = (s: string) => RULES.filter(([, re]) => s.match(re));
  for (const s of ['<rect fill="#fff"/>', "<path stroke={'rgba(0,0,0,.4)'}/>", "el.setAttribute('fill', '#123')", '<i style:color="#abc">', "ctx.fillStyle = '#000';", 'ctx.strokeStyle = dark ? `rgb(1 2 3)` : x;']) {
    expect(hits(s).length, s).toBe(1);
  }
  for (const s of ['<rect fill="var(--c-ok)"/>', "ctx.fillStyle = palette.ok;", '<i style:color={tone}>', '<a href="#top">']) expect(hits(s), s).toEqual([]);
});

// Focus rings get room (maintainer feedback 8, L5 of the layout baseline): every ring is inset (outline-offset -2px with
// the 2px --focus-ring), so it needs no space around the control and never paints over a neighbour or a fold's open body.
it('draws every focus ring inset', () => {
  const css = readdirSync(join(SRC, 'app', 'styles')).filter((f) => f.endsWith('.css')).map((f) => readFileSync(join(SRC, 'app', 'styles', f), 'utf8')).join('\n');
  const offsets = [...css.matchAll(/outline-offset:\s*([^;}]+)/g)].map((m) => m[1].trim());
  expect(offsets.length).toBeGreaterThan(0);
  expect(offsets.filter((o) => o !== '-2px'), 'an outset ring needs room it does not have: use outline-offset: -2px').toEqual([]);
  expect(css).toMatch(/(^|\n):focus-visible \{ outline: var\(--focus-ring\); outline-offset: -2px; \}/);
});

// The spacing rule (maintainer feedback 8 and 10, L1 of the layout baseline): the items of a list keep at least --sp-2
// between them, so every gap in the stylesheets is 0 or at least 8px; only the drawn bars (segments, cells, dots, the
// joined tabs and zoom stack), whose items carry no text, sit closer.
const DRAWN = /\.(segbar|strip|cells|wsq|vl-bar|sev-strip|pring|inl-dots|msd|cov|bub|wave|tabs|tmt|seg|zoom|sp-bars|spark)\b/;
function tightGaps(css: string): string[] {
  const out: string[] = [];
  for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const sel = m[1].trim().split('\n').pop()!;
    if (DRAWN.test(sel)) continue;
    for (const g of m[2].matchAll(/(?<![-\w])((?:row-|column-)?gap):\s*([^;}]+)/g)) if (/(?<![\w-])(?:[1-7](?:\.\d+)?px|0\.\d+rem|var\(--sp-1\))/.test(g[2]) || /^\S+\s+\S+$/.test(g[2].trim()) && g[2].trim().split(/\s+/).includes('0')) out.push(`${sel} { ${g[1]}: ${g[2].trim()} }`);
  }
  return out;
}
it('keeps list items at least --sp-2 apart', () => {
  const dir = join(SRC, 'app', 'styles');
  const tight = readdirSync(dir).filter((f) => f.endsWith('.css') && f !== 'tokens.css').flatMap((f) => tightGaps(readFileSync(join(dir, f), 'utf8')).map((x) => `${f}: ${x}`));
  expect(tight, 'a list gap under --sp-2 runs its items together: use var(--sp-2) or more').toEqual([]);
  expect(tightGaps('.a { gap: 4px 12px } .b { row-gap: var(--sp-1) } .c { gap: 0 } .d { gap: var(--sp-2) } .segbar { gap: 2px } .e { gap: 0 var(--sp-3) }')).toEqual(['.a { gap: 4px 12px }', '.b { row-gap: var(--sp-1) }', '.e { gap: 0 var(--sp-3) }']);
});
