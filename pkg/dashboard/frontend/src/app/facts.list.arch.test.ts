// The fact union's callers (RC12, RC13, RC60, lane factunion), judged on the syntax tree of every source under src/app and
// src/lib (the Svelte compiler's parse; a .ts module is parsed as a component's script), no folder and no file left out:
//   list      an {#each} under a heading that draws a fact (<FactFig f={X}> or factSaid(X) in an h1 to h6) iterates that
//             fact's rows (X.rows) or sits in a kit/FactList, which pages the very answer the figure counts. A list read
//             from another answer under a figure is the heading and its rows from two reads (31 above 32 rows);
//   collapse  no reader turns a fact it narrowed into a 0: `X.state === 'known' ? X.total : 0` (or its mirror) draws a
//             fact read or unknown as none. fact.typetest.ts holds the type that makes `f?.total ?? 0` not compile.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

type N = { type: string; start: number; end: number; [k: string]: unknown };
const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$|\.d\.ts$/.test(f) ? [p] : []; });

// tree: a component, or a module parsed as a component's script (offsets then start after the wrapper)
function tree(f: string, src: string): { ast: N; code: string } {
  const code = f.endsWith('.svelte') ? src : `<script lang="ts">${src}</script>`;
  return { ast: parse(code, { modern: true }) as unknown as N, code };
}
// walk: every node under n, with the chain of nodes above it
function walk(n: unknown, at: (n: N, up: N[]) => void, up: N[] = []) {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { for (const x of n) walk(x, at, up); return; }
  const o = n as N;
  if (typeof o.type === 'string') at(o, up);
  for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata' && v && typeof v === 'object') walk(v, at, typeof o.type === 'string' ? [...up, o] : up);
}
const text = (code: string, n: N) => code.slice(n.start, n.end);

// the fact a heading draws: FactFig's f, or factSaid's first argument
function headingFact(code: string, h: N): string | null {
  let got: string | null = null;
  walk(h, (n) => {
    if (got) return;
    if (n.type === 'Component' && n.name === 'FactFig') {
      const f = (n.attributes as N[]).find((a) => a.type === 'Attribute' && a.name === 'f');
      const v = f?.value as N | N[] | undefined;
      const e = Array.isArray(v) ? (v[0] as N)?.expression as N : (v as N)?.expression as N;
      if (e) got = text(code, e);
    }
    if (n.type === 'CallExpression' && (n.callee as N).type === 'Identifier' && (n.callee as { name: string }).name === 'factSaid') got = text(code, (n.arguments as N[])[0]);
  });
  return got;
}

// defsOf: each name the component binds (a const or let in its script, an {@const} in markup) to the source of its value,
// so a list derived from the fact's rows (const list = F.rows.map(..)) is judged by what it derives from
function defsOf(code: string, ast: N): Map<string, string> {
  const d = new Map<string, string>();
  walk(ast, (n) => {
    if (n.type === 'VariableDeclarator' && (n.id as N).type === 'Identifier' && n.init) d.set((n.id as { name: string }).name, text(code, n.init as N));
  });
  return d;
}
// reads: the source of an expression with the names it uses replaced by their values, three bindings deep
// keep: the fact's own name, never replaced, so `F.rows` reads as F's rows however deep it was bound
function reads(src: string, defs: Map<string, string>, keep: string, depth = 3): string {
  if (!depth) return src;
  return src.replace(/(?<![.\w$])[A-Za-z_$][\w$]*/g, (w) => (w !== keep && defs.has(w) ? `(${reads(defs.get(w)!, defs, keep, depth - 1)})` : w));
}

export function listOffences(f: string, src: string): string[] {
  if (!f.endsWith('.svelte')) return [];
  const { ast, code } = tree(f, src);
  const defs = defsOf(code, ast);
  const out: string[] = [];
  walk(ast.fragment, (n) => {
    const nodes = (n as { nodes?: N[] }).nodes;
    if (n.type !== 'Fragment' || !nodes) return;
    nodes.forEach((h, i) => {
      if (h.type !== 'RegularElement' || !/^h[1-6]$/.test(h.name as string)) return;
      const X = headingFact(code, h);
      if (!X) return;
      // the list the heading heads: the block right after it (a list, a paragraph, an {#if} around them), a FactList's own
      // rows left to it
      const sib = nodes.slice(i + 1).find((x) => !(x.type === 'Text' && !String(x.data).trim()) && x.type !== 'Comment');
      for (const _ of sib ? [sib] : []) {
        walk(sib, (e, up) => {
          // a FactList under the heading pages the heading's own fact: its key is the key the heading's figure reads
          if (e.type === 'Component' && e.name === 'FactList') {
            const ka = (e.attributes as N[]).find((a) => a.type === 'Attribute' && a.name === 'k');
            const v = ka?.value as N | N[] | true | undefined;
            const kt = Array.isArray(v) ? (v[0].type === 'Text' ? `'${String(v[0].data)}'` : text(code, v[0].expression as N)) : v && v !== true ? text(code, (v as N).expression as N) : '';
            const fx = reads(X, defs, '').replace(/\s/g, ''), kx = reads(kt, defs, '').replace(/\s/g, '');
            if (!kx || !(fx.includes(kx) || fx.includes(kx.replace(/'/g, '"')))) out.push(`${f}: <FactList k=${kt}> under a heading that draws ${X}`);
            return;
          }
          if (e.type !== 'EachBlock' || up.some((u) => u.type === 'Component' && u.name === 'FactList')) return;
          // a list a nested heading heads (an h3 inside the block, before it) is judged by that heading, never this one
          const chain = [...up, e];
          if (chain.some((u, k) => u.type === 'Fragment' && k + 1 < chain.length && ((u as { nodes?: N[] }).nodes ?? []).slice(0, ((u as { nodes?: N[] }).nodes ?? []).indexOf(chain[k + 1])).some((x) => x.type === 'RegularElement' && /^h[1-6]$/.test(x.name as string)))) return;
          let ex = e.expression as N;
          while (ex.type === 'TSAsExpression' || ex.type === 'TSSatisfiesExpression') ex = ex.expression as N;
          if (ex.type === 'ArrayExpression') return; // a fixed set of controls, no rows
          const x0 = X.replace(/\s/g, '');
          const it = reads(text(code, ex), defs, x0).replace(/\s/g, '');
          if (!it.includes(`${x0}.rows`)) out.push(`${f}: {#each ${text(code, ex)}} under a heading that draws ${X}`);
        }, []);
      }
    });
  });
  return out;
}

export function collapseOffences(f: string, src: string): string[] {
  const { ast, code } = tree(f, src);
  const out: string[] = [];
  const zero = (n: N) => n.type === 'Literal' && (n as unknown as { value: unknown }).value === 0;
  const total = (n: N) => n.type === 'MemberExpression' && ((n.property as { name?: string }).name === 'total');
  walk(ast, (n) => {
    if (n.type !== 'ConditionalExpression') return;
    const t = text(code, n.test as N);
    if (!/\.state\s*[!=]==?\s*'(known|unknown|loading)'/.test(t)) return;
    const [a, b] = [n.consequent as N, n.alternate as N];
    if ((total(a) && zero(b)) || (zero(a) && total(b))) out.push(`${f}: ${text(code, n)}`);
  });
  return out;
}

const every = files(APP).concat(files(join(APP, '..', 'lib'))).map((p) => [relative(APP, p), readFileSync(p, 'utf8')] as const);

describe('fact readers (RC12, RC13, RC60)', () => {
  it('every {#each} under a figure\'s heading lists that figure\'s rows (kit/FactList)', () => {
    expect(every.flatMap(([f, s]) => listOffences(f, s))).toEqual([]);
  });
  it('no reader turns a fact it narrowed into a 0', () => {
    expect(every.flatMap(([f, s]) => collapseOffences(f, s))).toEqual([]);
  });
  it('the rules catch the shapes they name', () => {
    const sec = `<script lang="ts">const FA = fact('security.advisories');</script><h2>Open advisories <FactFig f={FA} /></h2><ul>{#each V.advisories as a (a.id)}<li>{a.id}</li>{/each}</ul>`;
    expect(listOffences('x/SecLens.svelte', sec)).toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Ok <FactFig f={FA} /></h2><ul>{#each FA.rows as r (r)}<li>{r}</li>{/each}</ul>`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x'));</script><h2>Ok <FactFig f={FA} /></h2><FactList k="x">{#snippet list(rows)}{#each rows as r (r)}<i>{r}</i>{/each}{/snippet}</FactList>`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('y'));</script><h2>No <FactFig f={FA} /></h2><FactList k="x" />`), 'a FactList of another fact than the heading draws').toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Said {factSaid(S)}</h2>{#each m.services as v (v)}<i>{v}</i>{/each}`)).toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Ok <FactFig f={FA} /></h2><div><h3>Links</h3>{#each links as l (l)}<i>{l}</i>{/each}</div>`), 'a list its own nested heading heads').toEqual([]);
    expect(listOffences('x/A.svelte', `<h2>Ok <FactFig f={FA} /></h2>{#each [['a', 'A']] as [v, l] (v)}<a>{l}</a>{/each}`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x')); const list = $derived(FA.state === 'known' ? FA.rows.map((r) => r) : []);</script><h2>Ok <FactFig f={FA} /></h2>{#each list as r (r)}<i>{r}</i>{/each}`), 'a list derived from the fact\'s rows').toEqual([]);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : 0;`)).toHaveLength(1);
    expect(collapseOffences('x/A.svelte', `<p>{F.state !== 'known' ? 0 : F.total}</p>`)).toHaveLength(1);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : null;`)).toEqual([]);
  });
});
