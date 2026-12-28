// One reader per fact row (RC12, lane factunion debt): a fact's row is read by data/factRows.ts alone, so a row format
// changes in one place. The compiler holds it: FactKnown.rows and kit/FactList's row and list snippets are FactRow, an
// opaque type with no string method, so a split, slice, search or URLSearchParams of a row anywhere but data/factRows.ts
// does not compile, whatever wraps the row (a ternary, soft(), a function taking rows, a callback). fact.typetest.ts holds
// that type. Two ways out remain, and this rule closes both on the syntax tree of every source under src/app and src/lib
// (the Svelte compiler's parse; a module is parsed as a component's script), no folder and no file left out:
//   whole  rowText(r) hands a row over whole, as one key, label or href part: its value (rowText(r), a name bound to it, an
//          element of rows.map(rowText), a callback's or an {#each}'s item over one) is never cut, split or searched;
//   cast   no source but the fact client (the one module declaring FactRow) and the readers (the one module exporting
//          rowText) casts to or from FactRow; both are found by what their code declares, never by their path.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

type N = { type: string; start: number; end: number; [k: string]: unknown };
const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
const PARSE = new Set(['split', 'slice', 'substring', 'substr', 'indexOf', 'lastIndexOf', 'includes', 'match', 'matchAll', 'replace', 'replaceAll', 'startsWith', 'endsWith', 'search', 'charAt', 'at', 'trim', 'padStart', 'padEnd']);
// owns: the fact client declares the opaque FactRow and the readers export rowText, the two modules that may hold a row's text
const owns = (src: string) => /^export type FactRow\b/m.test(src) || /^export const rowText\b/m.test(src);

function walk(n: unknown, at: (n: N) => void) {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { for (const x of n) walk(x, at); return; }
  const o = n as N;
  if (typeof o.type === 'string') at(o);
  for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata' && v && typeof v === 'object') walk(v, at);
}
const isId = (n: unknown, name?: string): n is N & { name: string } => !!n && (n as N).type === 'Identifier' && (name == null || (n as { name: string }).name === name);
const prop = (n: N) => (n.type === 'MemberExpression' && !n.computed && isId(n.property) ? (n.property as { name: string }).name : '');
// wholeCall: rowText(..)
const wholeCall = (n: unknown) => !!n && (n as N).type === 'CallExpression' && isId((n as N).callee, 'rowText');
// wholeList: an expression whose elements are whole rows: X.map(rowText), and anything chained after it that keeps the
// elements (filter, sort, slice, ...), or a name bound to one
function wholeList(n: unknown, lists: Set<string>): boolean {
  const e = n as N;
  if (!e) return false;
  if (isId(e)) return lists.has(e.name);
  if (e.type === 'ConditionalExpression') return wholeList(e.consequent, lists) || wholeList(e.alternate, lists);
  if (e.type === 'LogicalExpression') return wholeList(e.left, lists) || wholeList(e.right, lists);
  if (e.type === 'CallExpression' && isId(e.callee, '$derived')) return wholeList((e.arguments as N[])[0], lists);
  if (e.type === 'CallExpression' && (e.callee as N).type === 'MemberExpression') {
    const m = prop(e.callee as N), args = e.arguments as N[];
    if (m === 'map' && isId(args[0], 'rowText')) return true;
    if (['filter', 'sort', 'toSorted', 'slice', 'reverse', 'concat'].includes(m)) return wholeList((e.callee as N).object, lists);
  }
  return false;
}

// offences: each place a source cuts a whole row, or casts to or from FactRow, with its line
export function offences(f: string, src: string): string[] {
  if (owns(src)) return [];
  const code = f.endsWith('.svelte') ? src : `<script lang="ts">${src}</script>`;
  const ast = parse(code, { modern: true }) as unknown as N;
  const at = (n: N) => `${f}:${code.slice(0, n.start).split('\n').length}: ${code.slice(n.start, n.end).slice(0, 80)}`;
  // the names bound to a whole row and to a list of them, to a fixpoint (a callback's or an {#each}'s item over a list,
  // a const or {@const} of rowText(..) or of an element of a list)
  const rows = new Set<string>(), lists = new Set<string>();
  for (let grew = true; grew;) {
    grew = false;
    const add = (s: Set<string>, n: unknown) => { if (isId(n) && !s.has(n.name)) { s.add(n.name); grew = true; } };
    walk(ast, (n) => {
      if (n.type === 'VariableDeclarator') {
        const init = n.init as N;
        const v = init?.type === 'CallExpression' && isId(init.callee, '$derived') ? (init.arguments as N[])[0] : init;
        if (wholeCall(v) || v?.type === 'ConditionalExpression' && (wholeCall(v.consequent) || wholeCall(v.alternate)) || init?.type === 'MemberExpression' && init.computed && wholeList(init.object, lists)) add(rows, n.id);
        if (wholeList(init, lists)) add(lists, n.id);
      }
      if (n.type === 'CallExpression' && (n.callee as N).type === 'MemberExpression' && wholeList((n.callee as N).object, lists)) {
        const fn = (n.arguments as N[])[0];
        if (fn && /ArrowFunctionExpression|FunctionExpression/.test(fn.type)) add(rows, (fn.params as N[])[0]);
      }
      if (n.type === 'EachBlock' && wholeList(n.expression, lists)) add(rows, n.context);
    });
  }
  const isRow = (o: N): boolean => wholeCall(o) || isId(o) && rows.has(o.name) || o.type === 'MemberExpression' && !!o.computed && wholeList(o.object, lists) || o.type === 'ChainExpression' && isRow(o.expression as N);
  const out: string[] = [];
  walk(ast, (n) => {
    if (n.type === 'CallExpression' && (n.callee as N).type === 'MemberExpression' && PARSE.has(prop(n.callee as N)) && isRow((n.callee as N).object as N)) out.push(`${at(n)} (a whole row cut outside data/factRows.ts)`);
    if (n.type === 'NewExpression' && isId(n.callee, 'URLSearchParams') && isRow((n.arguments as N[])[0] ?? ({} as N))) out.push(`${at(n)} (a whole row parsed outside data/factRows.ts)`);
    if ((n.type === 'TSAsExpression' || n.type === 'TSTypeAssertion') && /\bFactRow\b/.test(code.slice(n.start, n.end))) out.push(`${at(n)} (a cast to or from FactRow outside the fact client and its readers)`);
  });
  return [...new Set(out)];
}

describe('one reader per fact row (RC12)', () => {
  it('no source cuts a whole row or casts a fact row', () => {
    const every = files(APP).concat(files(join(APP, '..', 'lib'))).map((p) => [relative(APP, p), readFileSync(p, 'utf8')] as const);
    expect(every.length).toBeGreaterThan(400);
    // one fact client and one reader module: a second module declaring FactRow or exporting rowText is a second reader
    expect(every.filter(([, s]) => owns(s))).toHaveLength(2);
    expect(every.flatMap(([f, s]) => offences(f, s))).toEqual([]);
  });
  it('the rule catches the shapes it names', () => {
    expect(offences('data/a.ts', `const n = rowText(r); n.split(' ');`)).toHaveLength(1);
    expect(offences('data/a.ts', `rowText(r).slice(1);`)).toHaveLength(1);
    expect(offences('data/a.ts', `const xs = f.rows.map(rowText); xs[0].indexOf('/');`)).toHaveLength(1);
    expect(offences('data/a.ts', `f.rows.map(rowText).filter((x) => x.startsWith('preview:'));`)).toHaveLength(1);
    expect(offences('data/a.ts', `const xs = (F.state === 'known' ? F.rows : []).map(rowText); const ys = xs.filter(Boolean); ys.map((y) => y.split('\\t'));`)).toHaveLength(1);
    expect(offences('data/a.ts', `new URLSearchParams(rowText(r));`)).toHaveLength(1);
    expect(offences('data/a.ts', `const s = r as unknown as string;`)).toHaveLength(0);
    expect(offences('data/a.ts', `const s = (r as unknown as FactRow);`)).toHaveLength(1);
    expect(offences('views/x/A.svelte', `<FactList k="x">{#snippet row(r)}{@const n = rowText(r)}{n.split(' ')[0]}{/snippet}</FactList>`)).toHaveLength(1);
    expect(offences('views/x/A.svelte', `<script>const F = $derived(fact('x'));</script>{#each F.state === 'known' ? F.rows.map(rowText) : [] as e (e)}{e.slice(0, 16)}{/each}`)).toHaveLength(1);
    // a whole row used whole: a key, a label, an href part
    expect(offences('views/x/A.svelte', `<FactList k="x">{#snippet row(r)}{@const n = rowText(r)}<a href="#/{n}" title={n}>{n}</a>{/snippet}</FactList>`)).toEqual([]);
    expect(offences('data/b.ts', `export const rowText = (r: FactRow): string => r as unknown as string; const n = rowText(r); n.split(' ');`)).toEqual([]);
  });
});
