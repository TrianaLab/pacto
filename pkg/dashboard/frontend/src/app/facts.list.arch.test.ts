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

// factsOf: the facts a node draws (FactFig's f, factSaid's first argument), the names it uses read through their values,
// so a caption bound once (const runs = `${factSaid(F)} run here`) draws F
function factsOf(code: string, n: N | N[], defs: Map<string, string>): string[] {
  const got = new Set<string>();
  // the facts a source says, and those the names it uses say (a caption bound to a const), two bindings deep
  const said = (src: string, depth = 2) => {
    for (const m of src.matchAll(/factSaid\(\s*((?:fact\([^)]*\))|[A-Za-z_$][\w$]*)/g)) got.add(m[1].replace(/\s/g, ''));
    if (depth) for (const w of src.match(/(?<![.\w$])[A-Za-z_$][\w$]*/g) ?? []) if (defs.has(w) && /factSaid\(/.test(defs.get(w)!)) said(defs.get(w)!, depth - 1);
  };
  walk(n, (x) => {
    if (x.type === 'Component' && x.name === 'FactFig') {
      const f = (x.attributes as N[]).find((a) => a.type === 'Attribute' && a.name === 'f');
      const v = f?.value as N | N[] | undefined;
      const e = Array.isArray(v) ? (v[0] as N)?.expression as N : (v as N)?.expression as N;
      if (e) got.add(text(code, e).replace(/\s/g, ''));
    }
    if (x.type === 'ExpressionTag' || x.type === 'CallExpression' && (x.callee as N).type === 'Identifier' && (x.callee as { name: string }).name === 'factSaid') said(text(code, x));
  });
  return [...got];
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
  // a spread (...pageAt(p)) names its binding too
  return src.replace(/\.\.\./g, '… ').replace(/(?<![.\w$])[A-Za-z_$][\w$]*/g, (w) => (w !== keep && defs.has(w) ? `(${reads(defs.get(w)!, defs, keep, depth - 1)})` : w));
}

// listProps: the props of each component that are lists: a prop its type declares an array (readonly T[], T[] or
// Array<T>), or one the component iterates ({#each prop} or {#each prop.part}). The role a list has, wherever it is passed:
// a Treemap's items, a Table's rows, a Focus drawing's spec and a ProbRows' list are lists, whatever the caller names them
export function listPropsOf(src: string): Set<string> {
  const { ast, code } = tree('x.svelte', src);
  const lists = new Set<string>();
  const props = new Set<string>(), plain = new Set<string>();
  walk(ast, (n) => {
    if (n.type !== 'VariableDeclarator' || (n.id as N).type !== 'ObjectPattern' || !/\$props\(\)/.test(text(code, n.init as N))) return;
    for (const p of ((n.id as N).properties as N[])) if (p.type === 'Property') props.add(text(code, p.key as N));
    const ann = (n.id as N).typeAnnotation as N | undefined;
    // the annotation's members, a named Props type's when it names one
    let t = ann ? text(code, ann) : '';
    const named = /^:\s*([A-Z]\w*)\s*$/.exec(t);
    if (named) t = /type\s+(\w+)\s*=\s*([\s\S]*?);\n/.exec(code.slice(code.indexOf(`type ${named[1]}`)))?.[2] ?? '';
    for (const m of t.matchAll(/(?:^|[;{,]\s*)([A-Za-z_$][\w$]*)\??\s*:\s*((?:readonly\s+)?(?:[\w$.<>\[\], |'"()]+?)\[\]|Array<|ReadonlyArray<)/g)) if (props.has(m[1])) lists.add(m[1]);
    for (const m of t.matchAll(/(?:^|[;{,]\s*)([A-Za-z_$][\w$]*)\??\s*:\s*(string|number|boolean|'[^']*')\s*(?=[;},|])/g)) plain.add(m[1]);
  });
  // an {#each} over a prop, or over a value the component derives from a prop that is no plain string, number or flag (a
  // Focus drawing's layout of its spec)
  const defs = defsOf(code, ast);
  walk(ast.fragment, (n) => {
    if (n.type !== 'EachBlock') return;
    const root = /^[(\s]*([A-Za-z_$][\w$]*)/.exec(text(code, n.expression as N))?.[1];
    if (!root) return;
    if (props.has(root)) lists.add(root);
    else if (defs.has(root)) for (const p of props) if (!plain.has(p) && new RegExp(`(?<![.\\w$])${p.replace(/\$/g, '\\$')}(?![\\w$])`).test(defs.get(root)!)) lists.add(p);
  });
  return lists;
}

// a fixed set of controls, no rows: an array written out in the source
const fixed = (src: string) => /^\(*\[/.test(src.trim());
// the caption a container's body answers to: a Fold's summary, a Fig's answer
const CAPTION = new Set(['summary', 'answer']);
const isHeading = (x: N) => x.type === 'RegularElement' && /^h[1-6]$/.test(x.name as string);
const attrKey = (code: string, e: N): string => {
  const v = (e.attributes as N[]).find((a) => a.type === 'Attribute' && a.name === 'k')?.value as N | N[] | true | undefined;
  return Array.isArray(v) ? (v[0].type === 'Text' ? `'${String(v[0].data)}'` : text(code, v[0].expression as N)) : v && v !== true ? text(code, (v as N).expression as N) : '';
};

// listOffences: every list under a figure is that figure's rows, paged (kit/FactList), and a fact's rows are listed only
// by FactList. A figure is a heading that draws a fact (its block: every sibling after it up to the next heading of its
// level or any other) or a container whose caption draws one (a Fold's summary, a Fig's answer: the whole container). Under
// it: no {#each} and no list a component draws (listProps) outside a FactList, and a FactList lists one of the facts the
// figure draws. Anywhere: no {#each} and no component list over a fact's rows outside a FactList (an unpaged list of 100
// rows under a figure that counts 3000).
export function listOffences(f: string, src: string, lists: Map<string, Set<string>> = new Map(), pagers: Set<string> = new Set(['FactList'])): string[] {
  if (!f.endsWith('.svelte')) return [];
  const { ast, code } = tree(f, src);
  const defs = defsOf(code, ast);
  const out: string[] = [];
  // a fact read with a page of its rows (rows: in its scope, kit/FactList's own read) is that page; any other read is the
  // server's default page, which a list under its figure must not draw unpaged
  const factNames = new Set([...defs].filter(([, v]) => /(?<![\w$])fact\(/.test(v) && !/\brows:/.test(reads(v, defs, '', 2))).map(([k]) => k));
  // what a list iterates, the bodies of its callbacks that take an argument left out (a thunk, $derived.by(() => ..), stays): rows a predicate reads (left = offs.filter((o) => !rows.includes(o)))
  // are not the list
  const outer = (src: string) => { let out = '', depth = 0, skip = -1; for (let i = 0; i < src.length; i++) { const c = src[i]; if (skip < 0 && c === '=' && src[i + 1] === '>' && !/\(\s*\)\s*$/.test(src.slice(0, i))) { skip = depth; i++; continue; } if (c === '(' || c === '[' || c === '{') depth++; if (c === ')' || c === ']' || c === '}') { depth--; if (skip >= 0 && depth < skip) skip = -1; } if (skip >= 0 && c === ',' && depth === skip) skip = -1; if (skip < 0) out += c; } return out; };
  const ofRows = (src0: string) => { const src = outer(src0); return /(?<![\w$])fact\([^)]*\)\s*\.rows(?!\s*\[|\.(?:length|includes|some|every|indexOf|find)\b)/.test(src) || [...factNames].some((k) => new RegExp(`(?<![.\\w$])${k.replace(/\$/g, '\\$')}\\??\\.rows(?!\\s*\\[|\\.(?:length|includes|some|every|indexOf|find)\\b)`).test(outer(reads(src0, defs, k)))); };
  // a FactList, or a component that hands its own k to one (kit/Waffle): it pages the fact k names
  const isList = (u: N) => u.type === 'Component' && pagers.has(u.name as string);
  const inList = (up: N[]) => up.some(isList);
  const listAttrs = (e: N) => (e.type === 'Component' && !isList(e) && e.name !== 'FactFig' ? (e.attributes as N[]).filter((a) => (a.type === 'Attribute' && lists.get(e.name as string)?.has(a.name as string)) || a.type === 'SpreadAttribute') : []);
  const attrSrc = (a: N) => { const v = a.value as N | N[] | true | undefined; return a.type === 'SpreadAttribute' ? text(code, a.expression as N) : Array.isArray(v) ? v.map((x) => (x.type === 'Text' ? '' : text(code, x.expression as N))).join(' ') : v && v !== true ? text(code, (v as N).expression as N) : ''; };
  // pageOf: whether a list iterates one page of a figure's own fact (a fact() of one of its keys read with offset and rows,
  // as FactList reads it) and the component draws that page's Pager: the rows the figure counts, paged, in a layout the
  // component keeps (a To do's keyboard order across its three lists)
  // the key a fact() reads, as written: a literal ('todo.fix') or the one binding that names it (FIX, the reader's Fix fact)
  const keyOf = (src: string) => {
    const at = /(?<![\w$])fact\(/.exec(src);
    if (!at) return undefined;
    let depth = 0, i = at.index + at[0].length;
    for (const start = i; i < src.length; i++) { const c = src[i]; if ('([{'.includes(c)) depth++; else if (')]}'.includes(c)) { if (!depth) return src.slice(start, i).trim(); depth--; } else if (c === ',' && !depth) return src.slice(start, i).trim(); }
    return undefined;
  };
  const pager = /<Pager\b/.test(code);
  const pageOf = (src: string, Xs: string[]) => {
    const r = reads(src, defs, '', 4);
    return pager && /\boffset:/.test(r) && /\brows:/.test(r) && /\.rows\b/.test(r) && Xs.some((X) => [keyOf(reads(X, defs, '')), keyOf(defs.get(X) ?? '')].some((k) => !!k && r.includes(`fact(${k}`)));
  };
  // judge: the lists in nodes, under a figure drawing Xs
  const judge = (nodes: N[], Xs: string[], what: string) => {
    walk(nodes, (e, up) => {
      if (inList(up)) return;
      // a list a nested heading heads (one inside the block, before it) is that heading's, never this one's
      const chain = [...up, e];
      if (chain.some((u, k) => u.type === 'Fragment' && k + 1 < chain.length && ((u as { nodes?: N[] }).nodes ?? []).slice(0, ((u as { nodes?: N[] }).nodes ?? []).indexOf(chain[k + 1])).some(isHeading))) return;
      if (isList(e)) {
        const kt = attrKey(code, e).replace(/\s/g, ''), kx = reads(kt, defs, '').replace(/\s/g, '');
        // the key the figure's fact() reads, written as the FactList writes it (a literal, or the one binding both name)
        // a helper that builds the key from its argument (C = (k) => fact(`contract.${k}`, o)) draws each key under that prefix
        const prefix = (X: string) => /fact\(`([^`$]+)\$\{/.exec(defs.get(X) ?? '')?.[1];
        const same = (X: string) => { const fx = reads(X, defs, '').replace(/\s/g, ''), f1 = reads(X, defs, '', 1).replace(/\s/g, ''), px = prefix(X); return fx.includes(kx) || fx.includes(kx.replace(/'/g, '"')) || new RegExp(`fact\\(\\(?${kt.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\)?[,)]`).test(f1) || (!!px && (kx.includes(`'${px}`) || kx.includes('`' + px))); };
        if (!kx || !Xs.some(same)) out.push(`${f}: <${e.name} k=${attrKey(code, e)}> under ${what} that draws ${Xs.join(', ')}`);
        return;
      }
      if (e.type === 'EachBlock') {
        let ex = e.expression as N;
        while (ex.type === 'TSAsExpression' || ex.type === 'TSSatisfiesExpression') ex = ex.expression as N;
        if (ex.type !== 'ArrayExpression' && !fixed(reads(text(code, ex), defs, '')) && !pageOf(text(code, ex), Xs)) out.push(`${f}: {#each ${text(code, ex)}} under ${what} that draws ${Xs.join(', ')}`);
        return;
      }
      for (const a of listAttrs(e)) if (a.type === 'Attribute' && !fixed(reads(attrSrc(a), defs, ''))) out.push(`${f}: <${e.name} ${a.name}={${attrSrc(a)}}> under ${what} that draws ${Xs.join(', ')}`);
    }, []);
  };
  walk(ast.fragment, (n) => {
    const nodes = (n as { nodes?: N[] }).nodes;
    if (n.type === 'Fragment' && nodes) nodes.forEach((h, i) => {
      if (!isHeading(h)) return;
      const Xs = factsOf(code, h, defs);
      if (!Xs.length) return;
      // its block: the siblings after it up to the next heading (a nested heading heads its own block)
      const end = nodes.slice(i + 1).findIndex(isHeading);
      judge(nodes.slice(i + 1, end < 0 ? undefined : i + 1 + end), Xs, 'a heading');
    });
    if (n.type !== 'Component') return;
    const caps = (n.attributes as N[]).filter((a) => a.type === 'Attribute' && CAPTION.has(a.name as string));
    const snips = (((n.fragment as N)?.nodes ?? []) as N[]).filter((x) => x.type === 'SnippetBlock' && CAPTION.has(text(code, x.expression as N)));
    const Xs = [...new Set([...caps.flatMap((a) => { const v = a.value as N | N[] | true; return v === true ? [] : factsOf(code, v, defs); }), ...snips.flatMap((x) => factsOf(code, x, defs))])];
    if (!Xs.length) return;
    const what = `a ${n.name} whose ${caps[0]?.name ?? text(code, snips[0].expression as N)}`;
    judge((((n.fragment as N)?.nodes ?? []) as N[]).filter((x) => !snips.includes(x)), Xs, what);
    // the container's own lists (a Fig whose drawing is passed as a prop)
    for (const a of listAttrs(n)) if (a.type === 'Attribute' && !fixed(reads(attrSrc(a), defs, ''))) out.push(`${f}: <${n.name} ${a.name}={${attrSrc(a)}}> under ${what} that draws ${Xs.join(', ')}`);
  });
  // anywhere: a fact's rows are listed by FactList alone
  walk(ast.fragment, (e, up) => {
    if (inList(up)) return;
    if (e.type === 'EachBlock' && ofRows(text(code, e.expression as N))) out.push(`${f}: {#each ${text(code, e.expression as N)}} lists a fact's rows outside a FactList`);
    for (const a of listAttrs(e)) if (a.type === 'Attribute' && ofRows(attrSrc(a))) out.push(`${f}: <${e.name} ${a.name}={${attrSrc(a)}}> lists a fact's rows outside a FactList`);
  }, []);
  return [...new Set(out)];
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
// the list props of every component, by its name (the file's base name, as it is imported)
const LISTS = new Map(every.filter(([f]) => f.endsWith('.svelte')).map(([f, s]) => [f.replace(/^.*\//, '').replace(/\.svelte$/, ''), listPropsOf(s)] as const));
// the components that page a fact: FactList, and each that hands the k it is given to a FactList (kit/Waffle)
const PAGERS = new Set(['FactList', ...every.filter(([f, s]) => f.endsWith('.svelte') && /<FactList\s+(?:\{k\}|k=\{k\})/.test(s)).map(([f]) => f.replace(/^.*\//, '').replace(/\.svelte$/, ''))]);

describe('fact readers (RC12, RC13, RC60)', () => {
  it('every list under a figure is that figure\'s rows, paged (kit/FactList), and a fact\'s rows are listed only paged', () => {
    expect(every.flatMap(([f, s]) => listOffences(f, s, LISTS, PAGERS))).toEqual([]);
  });
  it('no reader turns a fact it narrowed into a 0', () => {
    expect(every.flatMap(([f, s]) => collapseOffences(f, s))).toEqual([]);
  });
  it('the rules catch the shapes they name', () => {
    const sec = `<script lang="ts">const FA = fact('security.advisories');</script><h2>Open advisories <FactFig f={FA} /></h2><ul>{#each V.advisories as a (a.id)}<li>{a.id}</li>{/each}</ul>`;
    expect(listOffences('x/SecLens.svelte', sec)).toHaveLength(1);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x'));</script><h2>Unpaged <FactFig f={FA} /></h2><ul>{#each FA.rows as r (r)}<li>{r}</li>{/each}</ul>`), 'the default page of 100 under a figure that counts every row').toHaveLength(2);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x'));</script><p>{#each FA.rows as r (r)}<i>{r}</i>{/each}</p>`), 'a fact\'s rows unpaged, under no figure at all').toHaveLength(1);
    // RC12-guard-first-sibling-only: every list in the heading's block, never only the block right after it
    expect(listOffences('x/SecLens.svelte', `<script lang="ts">const FX = $derived(fact('security.exceptions'));</script><h2>Exceptions in force <FactFig f={FX} /></h2><p class="chips">filters</p><FactList k="security.advisories" />`), 'a FactList of another key after a chip bar').toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Said {factSaid(S)}</h2><p>intro</p>{#each m.services as v (v)}<i>{v}</i>{/each}`), 'a model list after a paragraph').toHaveLength(1);
    // RC12-fold-and-model-lists: a Fold's summary and a Fig's answer head their body; a component's list prop is a list
    const lists = new Map([['Treemap', new Set(['items'])], ['Focus', new Set(['spec'])], ['ProbRows', new Set(['list'])]]);
    expect(listOffences('x/ViewOwner.svelte', `<script lang="ts">const OW = $derived(fact('todo.decide'));</script><Fold title="Delivery" summary="{factSaid(OW)} waiting">{#each m.team.pending as x (x)}<a>{x}</a>{/each}</Fold>`), 'a Fold whose summary counts one read over chips of another').toHaveLength(1);
    expect(listOffences('x/ViewOwner.svelte', `<script lang="ts">const P = $derived(fact('findings.open'));</script><Fold title="Problems" summary="{factSaid(P)}"><ProbRows list={m.problems} /></Fold>`, lists), 'a component list under a Fold').toHaveLength(1);
    expect(listOffences('x/ViewDomain.svelte', `<script lang="ts">const CB = $derived(fact('domain.calledBy'));</script><Fig question="q" answer="{factSaid(CB)} call it"><Focus spec={{ left: m.calledBy }} /></Fig>`, lists), 'a drawing under a Fig answer from another read').toHaveLength(1);
    expect(listOffences('x/ViewDomain.svelte', `<Fold title="Teams" summary={factSaid(fact('teams.attention'))}><Treemap items={m.teams} /></Fold>`, lists), 'a Treemap under a Fold').toHaveLength(1);
    expect(listOffences('x/ViewDomain.svelte', `<script lang="ts">const TA = $derived(fact('teams.attention'));</script><Fold title="Teams" summary={factSaid(TA)}><FactList k="teams.attention">{#snippet list(rows)}<Treemap items={rows} />{/snippet}</FactList></Fold>`, lists), 'the figure\'s own rows, paged').toEqual([]);
    // a page of the figure's own key, read with offset and rows, under its Pager (a To do's three lists)
    expect(listOffences('x/A.svelte', `<script lang="ts">const F = $derived(fact('todo.fix', sc)); const Fp = $derived(fact('todo.fix', { ...sc, offset: 0, rows: 3 })); const v = $derived(Fp.state === 'known' ? Fp.rows : []);</script><h3>Fix <FactFig f={F} /></h3><ol>{#each v as x (x)}<li>{x}</li>{/each}</ol><Pager k="p" n={3} per={3} p={1} label="x" />`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const K = $derived(k()); const F = $derived(fact(K, sc)); const Fp = $derived(fact(K, { ...sc, offset: 0, rows: 3 })); const v = $derived(Fp.state === 'known' ? Fp.rows : []);</script><h3>Fix <FactFig f={F} /></h3><ol>{#each v as x (x)}<li>{x}</li>{/each}</ol><Pager k="p" n={3} per={3} p={1} label="x" />`), 'one key binding read whole and paged').toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const F = $derived(fact(K, sc)); const Fp = $derived(fact(J, { ...sc, offset: 0, rows: 3 })); const v = $derived(Fp.state === 'known' ? Fp.rows : []);</script><h3>Fix <FactFig f={F} /></h3><ol>{#each v as x (x)}<li>{x}</li>{/each}</ol><Pager k="p" n={3} per={3} p={1} label="x" />`), 'a page of another key binding').toHaveLength(1);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x'));</script><h2>Ok <FactFig f={FA} /></h2><FactList k="x">{#snippet list(rows)}{#each rows as r (r)}<i>{r}</i>{/each}{/snippet}</FactList>`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('y'));</script><h2>No <FactFig f={FA} /></h2><FactList k="x" />`), 'a FactList of another fact than the heading draws').toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Said {factSaid(S)}</h2>{#each m.services as v (v)}<i>{v}</i>{/each}`)).toHaveLength(1);
    expect(listOffences('x/A.svelte', `<h2>Ok <FactFig f={FA} /></h2><div><h3>Links</h3>{#each links as l (l)}<i>{l}</i>{/each}</div>`), 'a list its own nested heading heads').toEqual([]);
    expect(listOffences('x/A.svelte', `<h2>Ok <FactFig f={FA} /></h2>{#each [['a', 'A']] as [v, l] (v)}<a>{l}</a>{/each}`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x')); const list = $derived(FA.state === 'known' ? FA.rows.map((r) => r) : []);</script><h2>No <FactFig f={FA} /></h2>{#each list as r (r)}<i>{r}</i>{/each}`), 'a list derived from the fact\'s default page').toHaveLength(2);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : 0;`)).toHaveLength(1);
    expect(collapseOffences('x/A.svelte', `<p>{F.state !== 'known' ? 0 : F.total}</p>`)).toHaveLength(1);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : null;`)).toEqual([]);
  });
});
