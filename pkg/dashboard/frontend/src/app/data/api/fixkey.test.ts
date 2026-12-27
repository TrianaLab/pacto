// RC02: the key of a Fix is the server's (pkg/fleet fixKey, served as AttentionItem.fixKey). A page that holds an attention
// item reads it.fixKey; a page that names a service's findings without an item (a status tile, a palette entry, a blocked
// Stage) builds the key with findings.ts drillKey, and every key is read back by findings.ts parseDrill. Two rules hold it:
// over every attention item of the demo and scale fixtures, the builders write the served key and the parser reads it back
// to the item; and no client source but findings.ts spells the key grammar (a 'checks:', 'range:' or 'ent:' string), so
// no page makes up a key of its own.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative, resolve } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';
import { drillKey, entPk, parseDrill, svcOf, dimOf } from './findings.ts';
import { drillItems } from './home.ts';
import type { ProductAttentionList } from '../../../lib/api.ts';

type AttItem = NonNullable<ProductAttentionList['items']>[number];
const fx = JSON.parse(readFileSync(join(__dirname, '..', 'testdata', 'todo-demo.json'), 'utf8')) as Record<'demo' | 'scale', { team: string; attention: AttItem[] | null }[]>;

describe('the client writes and reads the server Fix key (RC02)', () => {
  it('the fixtures hold every kind of key', () => {
    const keys = Object.values(fx).flat().flatMap((s) => (s.attention ?? []).map((it) => it.fixKey));
    for (const k of ['checks', 'range', 'ent']) expect(keys.some((x) => parseDrill(x).type === k), k).toBe(true);
  });
  it('an entity key holding the grammar\'s separator or an escape reads back whole', () => {
    for (const key of ['ext/stripe:api', 'a%3Ab', '50%:x/y']) expect(parseDrill(entPk('external', key)).ent).toEqual({ kind: 'external', key });
  });
  for (const name of ['demo', 'scale'] as const) for (const s of fx[name]) it(`${name} ${s.team || 'fleet'}: every served key is built by the builders and read back to its item`, () => {
    const items = s.attention ?? [];
    expect(items.length, 'attention items').toBeGreaterThan(0);
    for (const it of items) {
      const d = parseDrill(it.fixKey);
      if (d.ent) expect(entPk(it.entity!.kind!, it.entity!.key), it.fixKey).toBe(it.fixKey);
      else if (d.type === 'checks') expect(drillKey(svcOf(it), dimOf(it.category)), it.fixKey).toBe(it.fixKey);
      // the drill opens the item its key names
      expect(drillItems(it.fixKey, items)?.items, it.fixKey).toContain(it);
    }
  });
});

const SRC = resolve(__dirname, '..', '..', '..');
const ONE = join(SRC, 'app', 'data', 'api', 'findings.ts');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const KEY = /^(?:checks|range|ent):/;
function scriptOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
  const scripts = [ast.module, ast.instance].flatMap((s) => (s ? [src.slice(s.content.start, s.content.end)] : []));
  // a template expression is code too ({x.pk || `checks:${name}`})
  const exprs: string[] = [];
  const seen = new Set<unknown>();
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object' || seen.has(n)) return;
    seen.add(n);
    if (Array.isArray(n)) return void n.forEach(visit);
    const o = n as Record<string, unknown>;
    if (o.type === 'Script' || o.type === 'StyleSheet') return;
    const e = o.expression as { start?: number; end?: number } | undefined;
    if (e && typeof e.start === 'number' && typeof e.end === 'number') exprs.push(`(${src.slice(e.start, e.end)});`);
    for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata') visit(v);
  };
  visit(ast.fragment);
  return [...scripts, ...exprs].join('\n');
}
// fixKeySpellings: every string of a source that spells the Fix key grammar
export function fixKeySpellings(code: string): string[] {
  const sf = ts.createSourceFile('x.ts', code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const out: string[] = [];
  const visit = (n: ts.Node) => {
    const texts = ts.isStringLiteralLike(n) ? [n.text] : ts.isTemplateExpression(n) ? [n.head.text] : [];
    if (texts.some((t) => KEY.test(t))) out.push(`${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1}: ${n.getText().slice(0, 120)}`);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

it('no client source but findings.ts spells a Fix key', () => {
  const files = walk(SRC).filter((f) => /\.(ts|svelte)$/.test(f) && !/\.(test|spec)\.ts$|\.d\.ts$|\/generated\//.test(f) && f !== ONE);
  expect(files.length).toBeGreaterThan(300);
  const bad = files.flatMap((f) => fixKeySpellings(scriptOf(f, readFileSync(f, 'utf8'))).map((b) => `${relative(SRC, f)}:${b}`));
  expect(bad, 'a Fix key spelled outside findings.ts: read it.fixKey, or build and read it with drillKey, entPk and parseDrill').toEqual([]);
  // the rule reads what it must: a key built, cut or tested by hand anywhere
  for (const c of ['const k = `checks:${s}:runtime`;', "const k = 'checks:' + s;", "if (k.startsWith('range:')) go();", "k.startsWith('ent:')"]) expect(fixKeySpellings(c), c).not.toEqual([]);
}, 120_000);
