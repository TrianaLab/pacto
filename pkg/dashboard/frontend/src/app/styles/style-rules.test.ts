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
