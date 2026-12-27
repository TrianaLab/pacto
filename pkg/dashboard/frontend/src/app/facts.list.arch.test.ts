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
import ts from 'typescript';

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

// unquoted: a source with its plain string literals cut, so a word in a sentence ('The blocks that match') never reads as a name
// (a string that is a call's argument, C('keys'), stays: it names the key the call reads). One scan, left to right, so a
// closing quote never opens a string of its own
const unquoted = (src: string) => {
  let out = '';
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (c !== "'" && c !== '"') { out += c; continue; }
    let j = i + 1;
    while (j < src.length && src[j] !== c && src[j] !== '\n') j += src[j] === '\\' ? 2 : 1;
    const arg = /\(\s*$/.test(out) && /^\s*[,)]/.test(src.slice(j + 1));
    out += arg ? src.slice(i, j + 1) : "''";
    i = j;
  }
  return out;
};
// factsOf: the facts a node draws (FactFig's f, factSaid's first argument), the names it uses read through their values,
// so a caption bound once (const runs = `${factSaid(F)} run here`) draws F
function factsOf(code: string, n: N | N[], defs: Map<string, string>): string[] {
  const got = new Set<string>();
  // the facts a source says, and those the names it uses say (a caption bound to a const), two bindings deep
  const said = (src: string, depth = 2) => {
    for (const m of src.matchAll(/factSaid\(\s*((?:fact\([^)]*\))|[A-Za-z_$][\w$]*)/g)) got.add(m[1].replace(/\s/g, ''));
    if (depth) for (const w of unquoted(src).match(/(?<![.\w$])[A-Za-z_$][\w$]*/g) ?? []) if (defs.has(w) && /factSaid\(/.test(defs.get(w)!)) said(defs.get(w)!, depth - 1);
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
    // the first binding of a name wins: the component's own (its script comes first), never a callback's local of the same name
    if (n.type === 'VariableDeclarator' && (n.id as N).type === 'Identifier' && n.init && !d.has((n.id as { name: string }).name)) d.set((n.id as { name: string }).name, text(code, n.init as N));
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
  // an {#each} inside an element hidden from assistive technology (aria-hidden="true": a sparkline's points) is decoration,
  // never rows a reader is told about
  const hidden = (u: N) => u.type === 'RegularElement' && ((u.attributes as N[]) ?? []).some((a) => a.type === 'Attribute' && a.name === 'aria-hidden' && Array.isArray(a.value) && (a.value as N[])[0]?.type === 'Text' && String((a.value as N[])[0].data) === 'true');
  walk(ast.fragment, (n, up) => {
    if (n.type !== 'EachBlock' || up.some(hidden)) return;
    const root = /^[(\s]*([A-Za-z_$][\w$]*)/.exec(text(code, n.expression as N))?.[1];
    if (!root) return;
    if (props.has(root)) lists.add(root);
    // ... that the value walks (p.map(..), p.filter(..), f(p), [...p]), never one it only reads a field of (lead.prog.done)
    else if (defs.has(root)) for (const p of props) { const q = esc(p); if (!plain.has(p) && new RegExp(`(?<![.\\w$])${q}\\??\\.(?:map|filter|flatMap|slice|reduce|forEach|entries|keys|values|sort|find)\\(|[(,]\\s*${q}\\s*[,)]|\\.\\.\\.${q}(?![\\w$])|(?<![.\\w$])${q}\\s*\\?\\?`).test(defs.get(root)!)) lists.add(p); }
  });
  return lists;
}

// a fixed set of controls, no rows: an array written out in the source
const fixed = (src: string) => /^\(*\[/.test(src.trim());
// the caption a container's body answers to: a Fold's summary, a Fig's answer
const CAPTION = new Set(['summary', 'answer']);
const isHeadingEl = (x: N) => x.type === 'RegularElement' && /^h[1-6]$/.test(x.name as string);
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
  // a heading is any element that renders as one: an h1 to h6, or a <svelte:element this={x}> whose x is only ever one
  // (subH = place === 'card' ? 'h4' : 'h3')
  const isHeading = (x: N) => isHeadingEl(x) || (x.type === 'SvelteElement' && ((t) => { const d = defs.get(t) ?? t, lits = [...d.matchAll(/(?:^|[?:(]\s*)'([^']*)'/g)].map((m) => m[1]); return lits.length > 0 && lits.every((l) => /^h[1-6]$/.test(l)); })(text(code, x.tag as N).trim()));
  // a fact read with a page of its rows (rows: in its scope, kit/FactList's own read) is that page; any other read is the
  // server's default page, which a list under its figure must not draw unpaged
  const factNames = new Set([...defs].filter(([, v]) => /(?<![\w$])fact\(/.test(v) && !/\brows:/.test(reads(v, defs, '', 2))).map(([k]) => k));
  // what a list iterates, the bodies of its callbacks that take an argument left out (a thunk, $derived.by(() => ..), stays): rows a predicate reads (left = offs.filter((o) => !rows.includes(o)))
  // are not the list
  const outer = (src: string) => { let out = '', depth = 0, skip = -1; for (let i = 0; i < src.length; i++) { const c = src[i]; if (skip < 0 && c === '=' && src[i + 1] === '>' && !/\(\s*\)\s*$/.test(src.slice(0, i))) { skip = depth; i++; continue; } if (c === '(' || c === '[' || c === '{') depth++; if (c === ')' || c === ']' || c === '}') { depth--; if (skip >= 0 && depth < skip) skip = -1; } if (skip >= 0 && c === ',' && depth === skip) skip = -1; if (skip < 0) out += c; } return out; };
  const ofRows = (src0: string) => { const src = outer(src0); return /(?<![\w$])fact\([^)]*\)\s*\.rows(?!\s*\[|\.(?:length|includes|some|every|indexOf|find)\b)/.test(src) || [...factNames].some((k) => new RegExp(`(?<![.\\w$])${esc(k)}\\??\\.rows(?!\\s*\\[|\\.(?:length|includes|some|every|indexOf|find)\\b)`).test(outer(reads(src0, defs, k)))); };
  // a FactList, or a component that hands its own k to one (kit/Waffle): it pages the fact k names
  const isList = (u: N) => u.type === 'Component' && pagers.has(u.name as string);
  const inList = (up: N[]) => up.some(isList);
  const listAttrs = (e: N) => (e.type === 'Component' && !isList(e) && e.name !== 'FactFig' ? (e.attributes as N[]).filter((a) => (a.type === 'Attribute' && lists.get(e.name as string)?.has(a.name as string)) || a.type === 'SpreadAttribute') : []);
  const attrSrc = (a: N) => { const v = a.value as N | N[] | true | undefined; return a.type === 'SpreadAttribute' ? text(code, a.expression as N) : Array.isArray(v) ? v.map((x) => (x.type === 'Text' ? '' : text(code, x.expression as N))).join(' ') : v && v !== true ? text(code, (v as N).expression as N) : ''; };
  // constList: a name bound, in this file or in the module it is imported from, to an array written out in the source (the
  // map's level names): a fixed set of controls, no rows
  const constList = (src: string) => {
    const name = /^\s*([A-Za-z_$][\w$]*)\s*$/.exec(src)?.[1];
    if (!name) return false;
    if (defs.has(name)) return fixed(defs.get(name)!);
    const from = new RegExp(`import\\s*\\{[^}]*\\b${name}\\b[^}]*\\}\\s*from\\s*'([^']+)'`).exec(code)?.[1];
    if (!from || !from.startsWith('.')) return false;
    const base = join(APP, f.replace(/[^/]*$/, ''), from);
    const mod = [base, `${base}.ts`, `${base}.svelte.ts`].find((x) => { try { return statSync(x).isFile(); } catch { return false; } });
    return !!mod && new RegExp(`export\\s+const\\s+${name}\\b[^=]*=\\s*(?:Object\\.freeze\\()?\\[`).test(readFileSync(mod, 'utf8'));
  };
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
  // figures: every node that draws a fact, wherever it sits (a FactFig, or any markup expression or attribute that reads
  // a fact: factSaid(F), a segment's count kn(S('x')), a tile's {F.total}), each with the facts it draws; a figure inside a
  // FactList draws its own row and stays out
  const FACT = /(?<![\w$])fact\(/;
  // drawn: the facts an expression draws as a number: a fact (a fact() call, a name bound to one, a helper's call that
  // returns one) whose total it reads, directly (F.total) or through a helper that reads its argument's total (kn(F))
  const drawn = (src: string, caption = false): string[] => {
    const got = new Set<string>(), cands = new Set<string>();
    for (const m of src.matchAll(/(?<![\w$.])fact\([^()]*(?:\([^()]*\)[^()]*)*\)/g)) cands.add(m[0]);
    for (const m of unquoted(src).matchAll(/(?<![.\w$])([A-Za-z_$][\w$]*)(\s*\(\s*(?:'[^']*'|`[^`]*`|"[^"]*")\s*\))?/g)) {
      const d = defs.get(m[1]) ?? '';
      if (!FACT.test(reads(d, defs, '', 2))) continue;
      // a helper that reads a fact and returns its total (n = (k) => { const f = C(k); return .. f.total .. }): its call is a figure
      if (m[2] && /\.total\b/.test(d)) got.add(m[0].replace(/\s/g, ''));
      else cands.add(m[0]);
    }
    for (const X of cands) {
      const x = esc(X);
      if (new RegExp(`${x}\\s*\\??\\.\\s*total\\b`).test(src) || [...src.matchAll(new RegExp(`([A-Za-z_$][\\w$]*)\\(\\s*${x}\\s*[,)]`, 'g'))].some((m) => /\.total\b/.test(defs.get(m[1]) ?? ''))) got.add(X.replace(/\s/g, ''));
    }
    // a caption's count worded by the one count wording (plural(n, unit)) is a figure too, whatever it counts: a heading,
    // a Fold's summary or a Fig's answer that counts its body must count it with that body's fact, so a model's own total
    // (plural(m.limitationsTotal, 'limitation')) over its rows never passes
    if (caption) for (const m of src.matchAll(/(?<![\w$.])plural\(/g)) got.add(src.slice(m.index, src.indexOf(')', m.index) + 1).replace(/\s/g, ''));
    return [...got];
  };
  // a figure inside a list's row ({#each} body, a list component's row snippet) words that row, never the list
  const inRow = (up: N[]) => up.some((u, i) => u.type === 'EachBlock' || (u.type === 'SnippetBlock' && i >= 2 && up[i - 2].type === 'Component' && listAttrs(up[i - 2]).length > 0));
  const CAPTIONS = new Set(['title', 'summary', 'question', 'answer']);
  const isCaption = (up: N[], e: N) => [...up, e].some((u) => isHeading(u) || (u.type === 'Attribute' && CAPTIONS.has(u.name as string)) || (u.type === 'SnippetBlock' && CAPTIONS.has(text(code, u.expression as N))));
  const isFigure = (e: N, up: N[]): string[] => {
    if (inRow(up)) return [];
    if (e.type === 'Component' && e.name === 'FactFig') return factsOf(code, e, defs);
    if (up.some((u) => u.type === 'Component' && u.name === 'FactFig')) return [];
    if (e.type === 'ExpressionTag') return [...new Set([...factsOf(code, e, defs), ...drawn(text(code, e.expression as N), isCaption(up, e))])];
    const owner = up[up.length - 1];
    if (e.type === 'Attribute' && owner && !(owner.type === 'Component' && isList(owner)) && e.value !== true) {
      const v = e.value as N | N[];
      const xs = (Array.isArray(v) ? v : [v]).filter((x) => x.type === 'ExpressionTag');
      return [...new Set(xs.flatMap((x) => [...factsOf(code, x, defs), ...drawn(text(code, x.expression as N), CAPTIONS.has(e.name as string) || isCaption(up, e))]))];
    }
    return [];
  };
  // regionOf: the part of the page a figure heads, found by walking up from it: the block a heading heads (the heading
  // and its siblings up to the next heading) when the figure sits in a heading's block; else the first enclosing
  // fragment whose nodes hold a list (the figure's siblings: the facet counts beside the list they filter, the tile row
  // beside its chips); never past a container of its own (a component given a title, a summary, a question or an
  // answer: a Fold, a Fig; a sectioning element), which is the region when nothing nearer holds a list. Where a figure
  // sits (a heading, a caption, a tile, a filter bar) does not matter: a list beside it is the population it counts
  const CAPTIONED = new Set(['title', 'summary', 'question', 'answer']);
  const SECTION = new Set(['section', 'article', 'aside', 'nav', 'form', 'fieldset', 'details', 'dialog', 'table', 'figure']);
  // a grouping role (role=group, region, figure, dialog, tabpanel) bounds a part as its element does
  const ROLES = new Set(['group', 'region', 'figure', 'dialog', 'tabpanel', 'complementary', 'navigation']);
  const roleOf = (u: N) => { const a = ((u.attributes as N[] | undefined) ?? []).find((x) => x.type === 'Attribute' && x.name === 'role')?.value as N[] | undefined; return Array.isArray(a) && a[0]?.type === 'Text' ? String(a[0].data) : ''; };
  const isScope = (u: N) => (u.type === 'RegularElement' && (SECTION.has(u.name as string) || ROLES.has(roleOf(u)))) || (u.type === 'Component' && !isList(u) && ((u.attributes as N[]).some((a) => a.type === 'Attribute' && CAPTIONED.has(a.name as string)) || (((u.fragment as N)?.nodes ?? []) as N[]).some((x) => x.type === 'SnippetBlock' && CAPTIONED.has(text(code, x.expression as N)))));
  // a list a nested heading heads (one inside the region, before it) is that heading's, never this one's
  const nested = (chain: N[]) => chain.some((u, k) => u.type === 'Fragment' && k + 1 < chain.length && ((u as { nodes?: N[] }).nodes ?? []).slice(0, ((u as { nodes?: N[] }).nodes ?? []).indexOf(chain[k + 1])).some(isHeading));
  // a list of rows: a pager, an {#each} or a component's list prop over anything but a set written out in the source (a
  // facet bar's own options) or the figure itself
  const isListNode = (e: N) => isList(e) || (e.type === 'EachBlock' && !fixed(reads(text(code, e.expression as N), defs, '')) && !constList(text(code, e.expression as N))) || listAttrs(e).some((a) => a.type === 'Attribute' && !fixed(reads(attrSrc(a), defs, '')) && !isFigure(a, [e]).length);
  // an element that is one image (role=img: its parts are not exposed, its label words it) draws no list: a stacked bar's
  // segments, an environment's target dots
  const isImage = (u: N) => u.type === 'RegularElement' && roleOf(u) === 'img';
  const hasList = (nodes: N[]) => { let got = false; walk(nodes, (e, up) => { if (!got && !inList(up) && !nested([...up, e]) && !up.some(isImage) && isListNode(e)) got = true; }, []); return got; };
  // a control-flow block bounds a figure too: what it draws is drawn under that condition, beside that block's lists only
  const BLOCK = new Set(['IfBlock', 'EachBlock', 'AwaitBlock', 'KeyBlock', 'SnippetBlock']);
  const holdsFigure = (n: N) => { let got = false; walk(n, (e, up) => { if (!got && !inList(up) && isFigure(e, up).length) got = true; }, []); return got; };
  const regionOf = (chain: N[]): { at: unknown; nodes: N[]; what: string } => {
    for (let k = chain.length - 2; k >= 0; k--) {
      const u = chain[k], c = chain[k + 1], nodes = (u as { nodes?: N[] }).nodes;
      if (u.type === 'Fragment' && nodes) {
        const i = nodes.indexOf(c);
        let j = i;
        while (j >= 0 && !isHeading(nodes[j])) j--;
        if (j >= 0) { const end = nodes.slice(j + 1).findIndex(isHeading); return { at: nodes[j], nodes: nodes.slice(j + 1, end < 0 ? undefined : j + 1 + end), what: `the block of the heading ${text(code, nodes[j]).slice(0, 50).replace(/\s+/g, ' ')}` }; }
        // what follows it, up to the next heading or the next sibling that draws a figure of its own (which heads what follows it)
        const nx = nodes.slice(i + 1).findIndex((x) => isHeading(x) || holdsFigure(x));
        const after = nodes.slice(i, nx < 0 ? undefined : i + 1 + nx);
        if (hasList(after)) return { at: c, nodes: after, what: `the list beside a figure at line ${code.slice(0, c.start).split('\n').length}` };
      }
      // a caption written as a snippet inside its container ({#snippet summary()}..{/snippet} in a Fold, an answer in a Fig)
      // heads that container, as the attribute form does: the walk goes on up to it, never stopping at the snippet
      if (u.type === 'SnippetBlock' && CAPTIONED.has(text(code, u.expression as N)) && chain[k - 2]?.type === 'Component') continue;
      if (BLOCK.has(u.type) && !isScope(u)) break;
      if (isScope(u)) return { at: u, nodes: [...(((u.fragment as N)?.nodes ?? []) as N[]), u], what: `the ${u.name} at line ${code.slice(0, u.start).split('\n').length}` };
    }
    return { at: null, nodes: [], what: 'the component' };
  };
  // own: a list over the rows of a fact the region's figure draws: one answer, its count and its rows (whether it is
  // paged is the rule below's: a fact's rows are listed by FactList alone, or as the one page a read with rows: asked for)
  const own = (src: string, Xs: string[]) => Xs.some((X) => /^[A-Za-z_$][\w$]*$/.test(X) && new RegExp(`(?<![.\\w$])${esc(X)}\\??\\.rows\\b`).test(reads(src, defs, X)));
  const regions = new Map<unknown, { nodes: N[]; what: string; Xs: Set<string> }>();
  walk(ast.fragment, (e, up) => {
    if (inList(up)) return;
    const xs = isFigure(e, up);
    if (!xs.length) return;
    const r = regionOf([...up, e]);
    if (!r.at) return;
    const was = regions.get(r.at);
    regions.set(r.at, { nodes: r.nodes, what: r.what, Xs: new Set([...(was?.Xs ?? []), ...xs]) });
  });
  // the key a figure's fact reads: a FactList lists one of them, written as the FactList writes it (a literal, or the one
  // binding both name); a helper that builds the key from its argument (C = (k) => fact(`contract.${k}`, o)) draws each key
  // under that prefix
  const prefix = (X: string) => /fact\(`([^`$]+)\$\{/.exec(reads(defs.get(/^([A-Za-z_$][\w$]*)/.exec(X)?.[1] ?? '') ?? '', defs, '', 2))?.[1];
  for (const [at, { nodes, what: where, Xs: xs }] of regions) {
    const Xs = [...xs], what = `${where}, whose figures draw ${Xs.join(', ')}`;
    walk(nodes, (e, up) => {
      // a container of its own inside the region (a Fold, a Fig, a details, a section) heads its own lists, as a nested heading does
      if (inList(up) || nested([...up, e]) || up.some((u) => u !== at && isScope(u)) || up.some(isImage)) return;
      if (isList(e)) {
        const kt = attrKey(code, e).replace(/\s/g, ''), kx = reads(kt, defs, '').replace(/\s/g, '');
        const same = (X: string) => { const fx = reads(X, defs, '').replace(/\s/g, ''), f1 = reads(X, defs, '', 1).replace(/\s/g, ''), px = prefix(X); return fx.includes(kx) || fx.includes(kx.replace(/'/g, '"')) || new RegExp(`fact\\(\\(?${kt.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\)?[,)]`).test(f1) || (!!px && (kx.includes(`'${px}`) || kx.includes('`' + px))); };
        if (!kx || !Xs.some(same)) out.push(`${f}: <${e.name} k=${attrKey(code, e)}> in ${what}`);
        return;
      }
      if (e.type === 'EachBlock') {
        let ex = e.expression as N;
        while (ex.type === 'TSAsExpression' || ex.type === 'TSSatisfiesExpression') ex = ex.expression as N;
        if (ex.type !== 'ArrayExpression' && !fixed(reads(text(code, ex), defs, '')) && !constList(text(code, ex)) && !pageOf(text(code, ex), Xs) && !own(text(code, ex), Xs)) out.push(`${f}: {#each ${text(code, ex)}} in ${what}`);
        return;
      }
      // a drawing's spec that words a fact itself (its labels) is that figure, not a list beside it; a component handed a figure
      // (ChangeFlow's sentences, a Focus spec's labels) composes its other props with it in its own file, judged there
      if (e === at && (e.attributes as N[] | undefined)?.some((a) => isFigure(a, [e]).length)) return;
      for (const a of listAttrs(e)) if (a.type === 'Attribute' && !fixed(reads(attrSrc(a), defs, '')) && !own(attrSrc(a), Xs) && !isFigure(a, [...up, e]).length) out.push(`${f}: <${e.name} ${a.name}={${attrSrc(a)}}> in ${what}`);
    }, []);
  }
  // a dress is never a population (RC12-unpaged-rows): a model list a FactList's rows are dressed from (a Map or a find over
  // it, read inside the FactList: the service page's targets by key) is that read's first page, so no list outside a
  // FactList walks it, whatever it draws (the By Stage and cluster counts, the By cluster options, the observed
  // environments, a table of it): the rows the fact pages are the population, the model only dresses those it holds
  const dress = new Set<string>();
  const MODEL = /^[A-Za-z_$][\w$]*(?:\??\.[A-Za-z_$][\w$]*)+$/;
  walk(ast.fragment, (e, up) => {
    if (!inList(up) || e.type !== 'Identifier') return;
    const d = defs.get((e as unknown as { name: string }).name) ?? '';
    const m = /^\$?(?:derived\()?\s*new Map\(\s*\(?\s*([^()]+?)\s*\)?\s*\.map\(/.exec(d.replace(/^\$derived\(/, ''));
    if (m && MODEL.test(m[1].replace(/\s*\?\?\s*\[\]$/, ''))) dress.add(m[1].replace(/\s*\?\?\s*\[\]$/, '').replace(/\?\./g, '.'));
  });
  // walks: the dress a list iterates (d.map(..), d.filter(..), for (const x of d), [...d], or d itself), in its own source or
  // in the binding its root names (byStage.slice(0, 12) walks what byStage is bound to), three bindings deep; never a dress
  // it only hands on inside an object
  const walks = (src: string, depth = 3): string | undefined => {
    if (fixed(src)) return undefined;
    const r = src.replace(/\?\./g, '.').trim();
    // an object handed on (a map's model: { rungs, toks: .. }) is no list of the dress, whatever its fields hold
    if (/^\$derived(?:<[^>]*>)?\(\s*\{/.test(r) || r.startsWith('{')) return undefined;
    const hit = [...dress].find((d) => { const x = esc(d); return new RegExp(`(?<![\\w$.])${x}\\s*\\.\\s*(?:map|filter|flatMap|forEach|reduce|slice|sort|toSorted|some|every|entries|values|keys)\\(|\\bof\\s+\\(*${x}(?![\\w$])|\\.\\.\\.\\(*${x}(?![\\w$])|^\\(*${x}\\)*$`).test(r); });
    if (hit || !depth) return hit;
    const root = /^(?:\$derived(?:\.by)?\(|\(|\[|\.\.\.|new\s+(?:Set|Map)\(|\s)*([A-Za-z_$][\w$]*)/.exec(r)?.[1];
    return root && defs.has(root) ? walks(defs.get(root)!, depth - 1) : undefined;
  };
  walk(ast.fragment, (e, up) => {
    if (inList(up)) return;
    if (e.type === 'EachBlock') { const d = walks(text(code, e.expression as N)); if (d) out.push(`${f}: {#each ${text(code, e.expression as N)}} walks ${d}, which only dresses a FactList's rows`); }
    for (const a of listAttrs(e)) if (a.type === 'Attribute') { const d = walks(attrSrc(a)); if (d) out.push(`${f}: <${e.name} ${a.name}={${attrSrc(a)}}> walks ${d}, which only dresses a FactList's rows`); }
  }, []);
  // anywhere: a fact's rows are listed by FactList alone
  walk(ast.fragment, (e, up) => {
    if (inList(up)) return;
    if (e.type === 'EachBlock' && ofRows(text(code, e.expression as N))) out.push(`${f}: {#each ${text(code, e.expression as N)}} lists a fact's rows outside a FactList`);
    for (const a of listAttrs(e)) if (a.type === 'Attribute' && ofRows(attrSrc(a))) out.push(`${f}: <${e.name} ${a.name}={${attrSrc(a)}}> lists a fact's rows outside a FactList`);
  }, []);
  return [...new Set(out)];
}

// dressOffences (RC12, lane factunion debt, debt 2): a FactList row the page dresses from another read (a lookup of the row
// in it: {@const e = E.get(key)}, {@const l = m.limitations.find(..)}, or a helper that looks one up) says so when that read
// does not hold the row, past its first page. Judged by what the code does with the dress, wherever it reads it: a dress
// that may miss is read only in the {#if dress} branch of a block whose {:else} words the undressed row, so no field of it
// drops to a blank, a 0 or a made-up word outside that branch (a?.package ? ` in ${a.package}` : '' past row 100); and a
// lookup that stands in for the row it misses (find(..) ?? {..}) stands in with words and unknown states, never with a
// blank, a 0, a null, a flag or a cast that hides the fields it leaves out (?? { consumers: 0, owner: '' } reads as
// nobody's, consumed by none).
export function dressOffences(f: string, src: string, pagers: Set<string> = new Set(['FactList'])): string[] {
  if (!f.endsWith('.svelte')) return [];
  const { ast, code } = tree(f, src);
  const out: string[] = [];
  const unwrap = (e: N): N => (e.type === 'TSAsExpression' || e.type === 'TSNonNullExpression' || e.type === 'ChainExpression' ? unwrap(e.expression as N) : e);
  const isLookupCall = (e0: N | undefined): boolean => { if (!e0) return false; const e = unwrap(e0); return e.type === 'CallExpression' && unwrap(e.callee as N).type === 'MemberExpression' && ['get', 'find'].includes(((unwrap(e.callee as N).property as { name?: string }).name ?? '')); };
  // blank: what an undressed row would draw instead of words: '', a template with no text, 0, null or undefined
  const blank = (e: N) => { const u = unwrap(e); return (u.type === 'Literal' && ((u as unknown as { value: unknown }).value === '' || (u as unknown as { value: unknown }).value === 0 || (u as unknown as { value: unknown }).value === null)) || (u.type === 'TemplateLiteral' && !((u.quasis as N[]) ?? []).some((q) => String(((q as unknown as { value: { cooked: string } }).value.cooked) ?? '').trim())) || (u.type === 'Identifier' && (u as unknown as { name: string }).name === 'undefined'); };
  // a stand-in: what a lookup answers when it misses (find(..) ?? x, get(..) || x)
  const standIn = (e: N) => e.type === 'LogicalExpression' && ['??', '||'].includes(e.operator as string) && isLookupCall(e.left as N);
  // an invented stand-in holds a blank anywhere, or a cast that hides the fields it leaves out
  // (a flag is a claim too: a stand-in says no `unclaimed: false` or `acceptable: true` of a row it never read)
  const invented = (e: N) => { let bad = blank(e.right as N); walk(e.right, (x) => { if (blank(x) || x.type === 'TSAsExpression' || (x.type === 'Literal' && typeof (x as unknown as { value: unknown }).value === 'boolean')) bad = true; }); return bad; };
  // the answers a function gives (its body, or each return)
  const answers = (fn: N): N[] => { const rets: N[] = []; if ((fn.body as N).type !== 'BlockStatement') rets.push(fn.body as N); else walk(fn.body, (x) => { if (x.type === 'ReturnStatement' && x.argument) rets.push(x.argument as N); }); return rets.map(unwrap); };
  // helpers: a function the component binds whose answer is a lookup, bare (it may miss) or with a stand-in
  const helpers = new Map<string, { fn: N; misses: boolean }>();
  walk(ast, (n) => {
    if (n.type !== 'VariableDeclarator' || (n.id as N).type !== 'Identifier' || !n.init) return;
    const fn = unwrap(n.init as N);
    if (fn.type !== 'ArrowFunctionExpression' && fn.type !== 'FunctionExpression') return;
    const rs = answers(fn);
    if (rs.some((r) => isLookupCall(r) || standIn(r))) helpers.set((n.id as unknown as { name: string }).name, { fn, misses: rs.some((r) => isLookupCall(r)) });
  });
  const inPager = (up: N[]) => up.some((u) => u.type === 'Component' && pagers.has(u.name as string));
  const used = new Set<string>();
  walk(ast.fragment, (n, up) => {
    if (!inPager(up)) return;
    // a helper called on a row (probOf(r)) or handed the rows (rows.map(probOf)), anywhere in a pager's markup
    if (n.type === 'Identifier' && helpers.has((n as unknown as { name: string }).name)) used.add((n as unknown as { name: string }).name);
  });
  for (const h of used) walk(helpers.get(h)!.fn, (x) => { if (standIn(x) && invented(x)) out.push(`${f}: ${h} stands in for a row it does not hold with ${code.slice((x.right as N).start, (x.right as N).end).slice(0, 60)}`); });
  walk(ast.fragment, (n, up) => {
    if (n.type !== 'ConstTag' || !inPager(up)) return;
    const d = ((n.declaration as N).declarations as N[])[0];
    if (!d || (d.id as N).type !== 'Identifier' || !d.init) return;
    const init = unwrap(d.init as N);
    const callee = init.type === 'CallExpression' && unwrap(init.callee as N).type === 'Identifier' ? (unwrap(init.callee as N) as unknown as { name: string }).name : '';
    if (standIn(init)) { if (invented(init)) out.push(`${f}: ${code.slice(d.start, d.end).slice(0, 80)} stands in for a row it does not hold`); return; }
    // only a dress that may miss is read under its branch
    if (!isLookupCall(init) && !helpers.get(callee)?.misses) return;
    const name = (d.id as unknown as { name: string }).name;
    // the dress's scope: the snippet or {#each} body the {@const} sits in; every read of the dress is in its {#if} branch
    const body = [...up].reverse().find((u) => u.type === 'SnippetBlock' || u.type === 'EachBlock') ?? ast;
    const isN = (e: N | undefined) => !!e && unwrap(e).type === 'Identifier' && (unwrap(e) as unknown as { name: string }).name === name;
    const notN = (e: N | undefined) => !!e && e.type === 'UnaryExpression' && e.operator === '!' && isN(e.argument as N);
    walk(body, (x, xu) => {
      if (x.type !== 'Identifier' || (x as unknown as { name: string }).name !== name || x === d.id) return;
      const chain = [...xu, x];
      const parent = xu[xu.length - 1], above = xu[xu.length - 2];
      // the test of a branch on the dress: a block needs both branches, a ternary words the miss
      const test = parent?.type === 'IfBlock' && parent.test === x ? parent : parent?.type === 'UnaryExpression' && above?.type === 'IfBlock' && above.test === parent ? above : null;
      if (test) { if (!test.alternate) out.push(`${f}: {#if ${code.slice((test.test as N).start, (test.test as N).end)}} with no {:else} for a row ${code.slice(d.start, d.end).slice(0, 60)} does not dress`); return; }
      if (parent?.type === 'ConditionalExpression' && parent.test === x) { if (blank(parent.alternate as N)) out.push(`${f}: ${code.slice(parent.start, parent.end).slice(0, 90)} draws an undressed row blank`); return; }
      // (a branch with no {:else} is said once, of its test)
      const guarded = chain.some((u, i) => (u.type === 'IfBlock' && ((isN(u.test as N) && chain[i + 1] === u.consequent) || (notN(u.test as N) && chain[i + 1] === u.alternate))) || (u.type === 'ConditionalExpression' && isN(u.test as N) && chain[i + 1] === u.consequent && !blank(u.alternate as N))
        // a miss that falls back to the row's own field (o?.n ?? e.name), never to a word or a blank of the page's own
        || (u.type === 'LogicalExpression' && u.operator === '??' && chain[i + 1] === u.left && !['Literal', 'TemplateLiteral'].includes(unwrap(u.right as N).type)));
      if (!guarded) { const st = [...xu].reverse().find((u) => /Expression$|Tag$/.test(u.type) && u.type !== 'MemberExpression' && u.type !== 'ChainExpression') ?? x; out.push(`${f}: ${code.slice(st.start, st.end).slice(0, 90)} reads the dress ${name} outside its {#if ${name}} branch, so a row it does not hold draws blank`); }
    });
  });
  return [...new Set(out)];
}

// collapseOffences (RC13, RC60, lane factunion debt 2): no reader invents a number for a fact it narrowed. The branch a
// state test leaves to a fact read or unknown (the alternate of `X.state === 'known' ? ..`, the consequent of `!== 'known'`)
// holds no number of its own, however deep: `F.state === 'known' ? F.total : 0`, and a bucket whose facts are not all
// known drawn as `{ c: 0, u: 0, b: 0, t: 0 }`, the very bars of an empty week
export function collapseOffences(f: string, src: string): string[] {
  const { ast, code } = tree(f, src);
  const out: string[] = [];
  walk(ast, (n) => {
    if (n.type !== 'ConditionalExpression') return;
    const t = text(code, n.test as N);
    if (!/\.state\s*[!=]==?\s*'(known|unknown|loading)'/.test(t)) return;
    const notKnown = /!==?\s*'known'|===?\s*'(unknown|loading)'/.test(t) ? (n.consequent as N) : (n.alternate as N);
    let num: N | null = null;
    walk(notKnown, (x) => { if (!num && x.type === 'Literal' && typeof (x as unknown as { value: unknown }).value === 'number') num = x; });
    if (num) out.push(`${f}: ${text(code, n).slice(0, 140)}`);
  });
  return out;
}

// rowReaderOffences (RC60, lane factunion debt 2): a reader of a fact's rows never makes a number up. A row reader is judged by
// its role, wherever it sits: a function that takes a row (a parameter typed FactRow, or an alias of it), a callback or a
// named helper a list of rows is walked through (F.rows.map(..), rows.flatMap(extOf) in a FactList's list snippet), and the
// body of a snippet a pager (kit/FactList, and each that hands its k to one) draws its rows with ({#snippet row(r)},
// {#snippet list(rows)}). In it, no number of its own stands in when the row writes none there (Number(ttl) || 0 read a
// preview with no seconds left as expired now), and no local parser reads one (Number(''), parseInt, +x turn an empty or
// missing count into 0 or NaN): a count is read by the one reader in data/factRows (num), absent when the row writes none
export function rowReaderOffences(f: string, src: string, pagers: ReadonlySet<string> = new Set(['FactList'])): string[] {
  const { ast, code } = tree(f, src);
  const out: string[] = [];
  const id = (n: N | undefined) => (n && n.type === 'Identifier' ? (n as unknown as { name: string }).name : '');
  // the aliases of a row this file declares (type Row = FactRow | string)
  const aliases = new Set(['FactRow']);
  for (const m of code.matchAll(/type\s+([A-Za-z_$][\w$]*)\s*=\s*([^;\n]*)/g)) if (/\bFactRow\b/.test(m[2])) aliases.add(m[1]);
  const typed = (p: N) => { const a = (p.typeAnnotation as N | undefined) ?? ((p.left as N | undefined)?.typeAnnotation as N | undefined); return !!a && [...aliases].some((x) => new RegExp(`\\b${x}\\b`).test(text(code, a))); };
  const FN = new Set(['ArrowFunctionExpression', 'FunctionExpression', 'FunctionDeclaration']);
  const inPager = (up: N[]) => { const c = [...up].reverse().find((u) => u.type === 'Component'); return !!c && pagers.has(c.name as string); };
  // the snippets a pager draws its rows with, and the names their parameters bind (a row, or a page of rows)
  const snippets: N[] = [], rowNames = new Set<string>();
  walk(ast, (n, up) => { if (n.type === 'SnippetBlock' && inPager(up)) { snippets.push(n); for (const p of (n.parameters as N[]) ?? []) walk(p, (x) => { if (x.type === 'Identifier') rowNames.add(id(x)); }); } });
  // a list of rows: a fact's rows member (F.rows) or a pager snippet's parameter
  const rowsList = (o: N | undefined) => !!o && ((o.type === 'MemberExpression' && (o.property as { name?: string }).name === 'rows') || rowNames.has(id(o)));
  const fns = new Map<string, N>();
  walk(ast, (n) => {
    if (n.type === 'FunctionDeclaration' && id(n.id as N)) fns.set(id(n.id as N), n);
    if (n.type === 'VariableDeclarator' && id(n.id as N) && n.init && FN.has((n.init as N).type)) fns.set(id(n.id as N), n.init as N);
  });
  const readers = new Set<N>(snippets);
  walk(ast, (n) => {
    if (FN.has(n.type) && ((n.params as N[]) ?? []).some(typed)) readers.add(n);
    if (n.type !== 'CallExpression' || (n.callee as N).type !== 'MemberExpression' || !rowsList((n.callee as N).object as N)) return;
    for (const a of n.arguments as N[]) { if (FN.has(a.type)) readers.add(a); else if (fns.has(id(a))) readers.add(fns.get(id(a))!); }
  });
  const num = (x: N) => x.type === 'Literal' && typeof (x as unknown as { value: unknown }).value === 'number';
  const PARSERS = /^(?:Number|parseInt|parseFloat|Number\.parseInt|Number\.parseFloat)$/;
  for (const r of readers) walk(r.body, (x) => {
    if ((x.type === 'LogicalExpression' && ['??', '||'].includes(x.operator as string) && num(x.right as N)) || (x.type === 'ConditionalExpression' && (num(x.consequent as N) || num(x.alternate as N)))) out.push(`${f}: ${text(code, x).slice(0, 120)} stands in a number the row does not write`);
    if ((x.type === 'CallExpression' && PARSERS.test(text(code, x.callee as N))) || (x.type === 'UnaryExpression' && x.operator === '+' && !num(x.argument as N))) out.push(`${f}: ${text(code, x).slice(0, 120)} parses a count of its own; read it with the row reader in data/factRows`);
  });
  return [...new Set(out)];
}

// toneOffences (RC06, lane factunion debt): a tone chosen by a condition over a value that may be unread (an optional read,
// x?.err) or over the absence of a row in a list (rows.some(..), a helper that walks one) has an unknown branch of its own:
// its last word is never a fine tone ('ok', 'accent', 'pass') that unread or not-yet-listed reads as (a list the expression
// walks itself, complete by construction, is its own business). Judged by what the
// expression does (picks tone words), wherever it sits: a drawing's node, a strip's dot, a Sw's status
const TONES = new Set(['ok', 'warn', 'err', 'accent', 'unknown', 'pass', 'fail', 'wait', 'info', 'none', 'current', 'held']);
const FINE = new Set(['ok', 'accent', 'pass', 'current']);
export function toneOffences(f: string, src: string): string[] {
  const { ast, code } = tree(f, src);
  const defs = defsOf(code, ast);
  const out: string[] = [];
  const lit = (n: N): string | null => (n.type === 'Literal' && typeof (n as unknown as { value: unknown }).value === 'string' ? String((n as unknown as { value: string }).value) : null);
  walk(ast, (n, up) => {
    if (n.type !== 'ConditionalExpression' || up[up.length - 1]?.type === 'ConditionalExpression') return;
    const leaves: string[] = [], tests: string[] = [];
    const chain = (x: N) => { if (x.type === 'ConditionalExpression') { tests.push(text(code, x.test as N)); chain(x.consequent as N); chain(x.alternate as N); } else leaves.push(lit(x) ?? '\u0000'); };
    chain(n);
    const last = leaves[leaves.length - 1];
    if (!leaves.some((l) => TONES.has(l)) || !FINE.has(last) || leaves.includes('unknown') || /'unknown'|'loading'|"unknown"/.test(tests.join(' '))) return;
    const t = tests.join(' ');
    const absent = (s: string) => /\.(?:some|find|includes|every|has)\(/.test(s);
    const helper = [...t.matchAll(/(?<![.\w$])([A-Za-z_$][\w$]*)\(/g)].some((m) => absent(defs.get(m[1]) ?? ''));
    if (/\?\./.test(t) || helper) out.push(`${f}: ${text(code, n)}`);
  });
  return out;
}

// asTs: a component as the TypeScript a checker reads (its scripts, then its markup as statements in the scope it binds: an
// {#if} an if, an {#each} a for over its items, a snippet an arrow over its parameters, an {@const} a const), so a read in
// markup (m.envs, t.name in an {#each} of m.targets) resolves to the member of the type it reads
const TPL = new Set(['Fragment', 'Text', 'Comment', 'ExpressionTag', 'HtmlTag', 'ConstTag', 'DebugTag', 'RenderTag', 'AttachTag', 'RegularElement', 'Component', 'SvelteElement', 'SvelteComponent', 'SvelteSelf', 'SlotElement', 'TitleElement', 'SvelteHead', 'SvelteBody', 'SvelteWindow', 'SvelteDocument', 'SvelteFragment', 'SvelteBoundary', 'SvelteOptions', 'IfBlock', 'EachBlock', 'AwaitBlock', 'KeyBlock', 'SnippetBlock', 'Attribute', 'SpreadAttribute', 'BindDirective', 'ClassDirective', 'StyleDirective', 'OnDirective', 'UseDirective', 'TransitionDirective', 'AnimateDirective', 'LetDirective']);
// esc: a name read into a RegExp, every metacharacter escaped (a $ in an identifier included), never only its $
const esc = (x: string) => x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
// quoted: a string written into the TypeScript text asTs builds, as a literal that ends nowhere but at its own quote (JSON's
// quoting, with <, >, / and the two line separators escaped too)
const quoted = (x: unknown) => JSON.stringify(String(x)).replace(/[<>/\u2028\u2029]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, '0')}`);
function asTs(src: string): string {
  const ast = parse(src, { modern: true }) as unknown as N;
  const t = (n: N) => src.slice(n.start, n.end);
  const emit = (n: unknown): string => {
    if (!n || typeof n !== 'object') return '';
    if (Array.isArray(n)) return n.map(emit).join('\n');
    const o = n as N;
    switch (o.type) {
      case 'Text': case 'Comment': case 'SvelteOptions': return '';
      case 'IfBlock': return `if (${t(o.test as N)}) {\n${emit(o.consequent)}\n} else {\n${emit(o.alternate)}\n}`;
      case 'EachBlock': return `for (const ${o.context ? t(o.context as N) : '__x'} of __each(${t(o.expression as N)})) {\n${o.index ? `const ${o.index} = 0;` : ''}${o.key ? `(${t(o.key as N)});` : ''}\n${emit(o.body)}\n}\n${emit(o.fallback)}`;
      case 'AwaitBlock': return `(async () => { const __v = await (${t(o.expression as N)}); { ${o.value ? `const ${t(o.value as N)} = __v;` : ''} ${emit(o.then)} } ${emit(o.pending)} { const ${o.error ? t(o.error as N) : '__e'}: any = null; ${emit(o.catch)} } })();`;
      case 'SnippetBlock': return `const ${t(o.expression as N)} = (${((o.parameters as N[]) ?? []).map(t).join(', ')}) => {\n${emit(o.body)}\n};`;
      case 'ConstTag': return `const ${t(((o.declaration as N).declarations as N[])[0])};`;
      // a component is a call of its props: a value handed to one flows into the type its props declare, a snippet it is
      // handed is typed by the props it fills ({#snippet row(t)} in a PagedList of m.targets reads a target)
      case 'Component': {
        const val = (v: unknown) => (v === true ? 'true' : Array.isArray(v) ? (v.length === 1 && (v[0] as N).type === 'ExpressionTag' ? `(${t((v[0] as N).expression as N)})` : `[${(v as N[]).map((x) => (x.type === 'Text' ? quoted(x.data) : `(${t(x.expression as N)})`)).join(', ')}].join('')`) : `(${t((v as N).expression as N)})`);
        const props: string[] = [], rest: string[] = [];
        for (const a of o.attributes as N[]) {
          if (a.type === 'Attribute') props.push(`${quoted(a.name)}: ${val(a.value)}`);
          else if (a.type === 'SpreadAttribute') props.push(`...(${t(a.expression as N)})`);
          else if (a.type === 'BindDirective') props.push(`${quoted(a.name)}: (${t(a.expression as N)})`);
          else rest.push(emit(a));
        }
        const kids = ((o.fragment as N).nodes as N[]);
        for (const k of kids) if (k.type === 'SnippetBlock') props.push(`${quoted(t(k.expression as N))}: (${((k.parameters as N[]) ?? []).map(t).join(', ')}) => {\n${emit(k.body)}\n}`);
        const other = kids.filter((k) => k.type !== 'SnippetBlock' && !(k.type === 'Text' && !String(k.data).trim()));
        if (other.length) props.push(`children: () => {\n${emit(other)}\n}`);
        return `${rest.join('\n')}\n${o.name}(null as any, { ${props.join(',\n')} });`;
      }
    }
    if (typeof o.type === 'string' && !TPL.has(o.type)) return `(${t(o)});`;
    return Object.entries(o).filter(([k]) => k !== 'metadata' && k !== 'parent').map(([, v]) => emit(v)).join('\n');
  };
  const inst = (ast.instance as N | undefined)?.content as N | undefined;
  const body = (inst?.body as N[]) ?? [];
  const gen = ((ast.instance as N | undefined)?.attributes as N[] | undefined)?.find((x) => x.name === 'generics');
  const g = gen && Array.isArray(gen.value) ? String(((gen.value as N[])[0]).data) : '';
  // the generics' names, the parameters at depth 0 (R extends { id: string; name: string }, L extends ..)
  let depth = 0, cur = '';
  const names: string[] = [];
  for (const c of g + ',') { if ('{[(<'.includes(c)) depth++; if ('}])>'.includes(c)) depth--; if (c === ',' && !depth) { names.push(cur.trim().split(/\s/)[0]); cur = ''; } else cur += c; }
  // the props: the type the $props() binding declares
  // (one type, named __P, so a read in the component and a value handed to it meet on the same members)
  let P: N | null = null;
  walk(inst, (n) => { if (n.type === 'VariableDeclarator' && (n.init as N | undefined)?.type === 'CallExpression' && t(((n.init as N).callee) as N) === '$props' && ((n.id as N).typeAnnotation as N | undefined)) P = ((n.id as N).typeAnnotation as N).typeAnnotation as N; });
  const p = P as N | null;
  const tt = (n: N) => (p && p.start >= n.start && p.end <= n.end ? `type __P = ${t(p)};\n${src.slice(n.start, p.start)}__P${src.slice(p.end, n.end)}` : t(n));
  const mod = (ast.module as N | undefined)?.content as N | undefined;
  const imports = body.filter((x) => x.type === 'ImportDeclaration').map(t), code = body.filter((x) => x.type !== 'ImportDeclaration').map(tt);
  return [mod ? t(mod) : '', ...imports, ...(g
    ? [`function __render<${g}>() {`, ...code, emit(ast.fragment), `return null as unknown as ${p ? '__P' : 'any'}; }`, `export default function <${g}>(__i: any, __p: ReturnType<typeof __render<${names.join(', ')}>>): any { void __p; }`]
    : [...code, 'function __markup() {', emit(ast.fragment), '}', `export default function (__i: any, __p: ${p ? '__P' : 'any'}): any { void __p; }`])].join('\n');
}

// deadFieldOffences (RC12, lane factunion debt 2): a page model carries no field no page reads. A model is an object type (an
// exported type alias or interface) a reader declares in data/api (what a page draws from); a member of it is read when a
// source outside the tests reads that member, judged by the TypeScript checker over every module and every component (its
// markup too, asTs): a read whose symbol is the member (.f, ?.f, ['f'], a destructuring), or the object that holds it walked
// whole (open[k], Object.entries(open), a spread). A read of another type's member of the same name (a fact's total beside a
// model's total) is not a read of it; a read the checker cannot type (an untyped snippet parameter) is a read of each member
// of its name. A dead count kept beside the fact that counts the same thing (envTotal beside service.environmentsDeclared,
// problemsTotal beside findings.open) is a second source waiting for a page to read it again, and it collapses a missing
// answer to 0
const SVELTE_TYPES = join(APP, '..', '..', 'node_modules', 'svelte', 'types', 'index.d.ts');
export function deadFieldOffences(sources: readonly (readonly [string, string])[]): string[] {
  // the program: each module as written, each component as asTs reads it (Foo.svelte imported as Foo.svelte.ts)
  const mem = new Map<string, string>(sources.map(([f, s]) => (f.endsWith('.svelte') ? [join(APP, f) + '.ts', asTs(s)] : [join(APP, f), s])));
  mem.set(join(APP, '__each.d.ts'), 'declare function __each<T>(x: ArrayLike<T> | Iterable<T> | null | undefined): T[];');
  const options: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true, types: [] };
  const host = ts.createCompilerHost(options, true);
  const { getSourceFile, fileExists, readFile } = host;
  host.fileExists = (p) => mem.has(p) || fileExists(p);
  host.readFile = (p) => mem.get(p) ?? readFile(p);
  host.getSourceFile = (p, v, ...r) => (mem.has(p) ? ts.createSourceFile(p, mem.get(p)!, v, true) : getSourceFile(p, v, ...r));
  const program = ts.createProgram([...mem.keys(), SVELTE_TYPES], options, host);
  const ck = program.getTypeChecker();
  // the members of every model, nested object types too
  const members = new Map<ts.Declaration, string>();
  for (const [f] of sources) {
    if (!f.startsWith('data/api/') || !f.endsWith('.ts')) continue;
    const sf = program.getSourceFile(join(APP, f))!;
    const lit = (n: ts.Node, at: string) => {
      const k = ts.isPropertySignature(n) && n.name && ts.isIdentifier(n.name) ? `${at}.${n.name.text}` : at;
      if (k !== at) members.set(n as ts.PropertySignature, `${f}: ${k}`);
      ts.forEachChild(n, (c) => lit(c, k));
    };
    sf.forEachChild((n) => { if ((ts.isTypeAliasDeclaration(n) || ts.isInterfaceDeclaration(n)) && n.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword)) lit(n, n.name.text); });
  }
  const read = new Set<ts.Declaration>(), untyped = new Set<string>();
  const declsOf = (sym: ts.Symbol) => ck.getRootSymbols(sym).flatMap((r) => r.declarations ?? []);
  const mark = (sym: ts.Symbol | undefined) => { for (const d of sym ? declsOf(sym) : []) read.add(d); };
  // a value handed on: a read of the member of the type it flows into (a parameter, a component's props, a typed binding,
  // a return) is a read of the member it came from (counts.ts persistenceSaid(st) reads the model's state.criticality)
  const from = new Map<ts.Declaration, Set<ts.Declaration>>(), linked = new Set<string>();
  const each = (ty: ts.Type) => (ty.isUnion() || ty.isIntersection() ? ty.types : [ty]).map((u) => ck.getApparentType(u));
  const link = (S: ts.Type, C: ts.Type, depth = 0) => {
    const key = `${(S as unknown as { id: number }).id}>${(C as unknown as { id: number }).id}`;
    if (depth > 4 || linked.has(key)) return;
    linked.add(key);
    for (const s of each(S)) for (const c of each(C)) {
      if (c.flags & (ts.TypeFlags.Any | ts.TypeFlags.Unknown)) continue;
      for (const p of ck.getPropertiesOfType(s)) {
        const q = ck.getPropertyOfType(c, p.name);
        if (!q || q === p) continue;
        // a value handed to a library or sent to the server (a type the generated schema or a package declares) is read whole
        if (declsOf(q).some((d) => /\/node_modules\/|\/lib\/generated\//.test(d.getSourceFile().fileName))) for (const a of declsOf(p)) read.add(a as ts.Declaration);
        for (const b of declsOf(q)) { const set = from.get(b) ?? new Set(); for (const a of declsOf(p)) set.add(a); from.set(b, set); }
        link(ck.getTypeOfSymbol(p), ck.getTypeOfSymbol(q), depth + 1);
      }
      const se = ck.getIndexTypeOfType(s, ts.IndexKind.Number), ce = ck.getIndexTypeOfType(c, ts.IndexKind.Number);
      if (se && ce) link(se, ce, depth + 1);
      // a function handed where another is expected (a view in a map of Components) is called with what that one is called
      // with: a read of its parameter is a read of the parameter it stands for
      const [ss] = ck.getSignaturesOfType(s, ts.SignatureKind.Call), [cs] = ck.getSignaturesOfType(c, ts.SignatureKind.Call);
      if (ss && cs) ss.parameters.forEach((x, i) => { if (cs.parameters[i]) link(ck.getTypeOfSymbol(cs.parameters[i]), ck.getTypeOfSymbol(x), depth + 1); });
    }
  };
  const flows = (e: ts.Node) => { const p = e.parent; return !!p && (ts.isCallLikeExpression(p) && !ts.isTaggedTemplateExpression(p) && (p as ts.CallExpression).arguments?.includes(e as ts.Expression) || ts.isPropertyAssignment(p) && p.initializer === e || ts.isVariableDeclaration(p) && p.initializer === e && !!p.type || ts.isReturnStatement(p) || ts.isArrowFunction(p) && p.body === e || ts.isArrayLiteralExpression(p) || ts.isShorthandPropertyAssignment(p)); };
  // a read by name: the member it resolves to, or each member of its name when the checker cannot type the object
  const byName = (obj: ts.Expression | ts.BindingPattern, name: string, at?: ts.Node) => {
    const ty = ck.getTypeAtLocation(obj);
    // a generic reader (R extends { _muted?: boolean }) reads that member of every type it is handed
    if (ty.flags & (ts.TypeFlags.Any | ts.TypeFlags.Unknown | ts.TypeFlags.TypeParameter)) { untyped.add(name); return; }
    const s = at && ck.getSymbolAtLocation(at);
    if (s) return mark(s);
    for (const u of ty.isUnion() ? ty.types : [ty]) mark(ck.getPropertyOfType(ck.getApparentType(u), name));
  };
  // an object walked whole: every member of its type
  const whole = (e: ts.Expression) => { const ty = ck.getTypeAtLocation(e); for (const u of ty.isUnion() ? ty.types : [ty]) for (const p of ck.getPropertiesOfType(ck.getApparentType(u))) mark(p); };
  const visit = (n: ts.Node) => {
    if (ts.isPropertyAccessExpression(n) && !(ts.isBinaryExpression(n.parent) && n.parent.left === n && n.parent.operatorToken.kind === ts.SyntaxKind.EqualsToken)) byName(n.expression, n.name.text, n.name);
    if (ts.isElementAccessExpression(n)) { if (ts.isStringLiteralLike(n.argumentExpression)) byName(n.expression, n.argumentExpression.text, n.argumentExpression); else whole(n.expression); }
    if (ts.isObjectBindingPattern(n)) for (const el of n.elements) { const k = el.propertyName ?? el.name; if (!el.dotDotDotToken && (ts.isIdentifier(k) || ts.isStringLiteral(k))) byName(n, k.text); }
    // a spread copies: its members flow into the object or list it builds ({ ...base, ...c }), a for-in walks it whole
    if ((ts.isSpreadElement(n) || ts.isSpreadAssignment(n)) && (ts.isObjectLiteralExpression(n.parent) || ts.isArrayLiteralExpression(n.parent))) link(ck.getTypeAtLocation(n.expression), ck.getTypeAtLocation(n.parent));
    else if (ts.isSpreadElement(n) || ts.isSpreadAssignment(n)) whole(n.expression);
    if (ts.isForInStatement(n)) whole(n.expression);
    if (ts.isCallExpression(n) && /^Object\.(?:entries|keys|values)$/.test(n.expression.getText()) && n.arguments[0]) whole(n.arguments[0]);
    // a value that becomes the value of an expression around it (a ?? b, c ? a : b, a return): the checker folds a member
    // whose type matches another's into one (a ?? b of two { version } is the first's), so each operand flows into the whole
    if (ts.isBinaryExpression(n) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken, ts.SyntaxKind.AmpersandAmpersandToken].includes(n.operatorToken.kind)) for (const x of [n.left, n.right]) link(ck.getTypeAtLocation(x), ck.getTypeAtLocation(n));
    if (ts.isConditionalExpression(n)) for (const x of [n.whenTrue, n.whenFalse]) link(ck.getTypeAtLocation(x), ck.getTypeAtLocation(n));
    if ((ts.isReturnStatement(n) && n.expression) || (n.parent && ts.isArrowFunction(n.parent) && n.parent.body === n && ts.isExpression(n))) {
      const fn = ts.isReturnStatement(n) ? ts.findAncestor(n, ts.isFunctionLike) : n.parent, e = ts.isReturnStatement(n) ? n.expression! : (n as ts.Expression);
      const sig = fn && ck.getSignatureFromDeclaration(fn as ts.SignatureDeclaration);
      if (sig) { const rt = ck.getReturnTypeOfSignature(sig); link(ck.getTypeAtLocation(e), ck.getAwaitedType(rt) ?? rt); }
    }
    if ((ts.isExpression(n) || ts.isShorthandPropertyAssignment(n)) && flows(n)) { const e = ts.isShorthandPropertyAssignment(n) ? n.name : n, c = ck.getContextualType(e); if (c) link(ck.getTypeAtLocation(e), c); }
    ts.forEachChild(n, visit);
  };
  for (const p of mem.keys()) visit(program.getSourceFile(p)!);
  // a read reaches each member it was handed from, however many hands
  const todo = [...read];
  while (todo.length) for (const a of from.get(todo.pop()!) ?? []) if (!read.has(a)) { read.add(a); todo.push(a); }
  return [...members].filter(([d]) => !read.has(d) && !untyped.has(((d as ts.PropertySignature).name as ts.Identifier).text)).map(([, l]) => l);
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
  it('no tone reads an unread value or an unlisted row as fine (RC06)', () => {
    expect(every.flatMap(([f, s]) => toneOffences(f, s))).toEqual([]);
    expect(toneOffences('x/ViewOwner.svelte', `<script lang="ts">const c = { tone: sev?.err ? 'err' : 'accent' };</script>`), 'a severity still read').toHaveLength(1);
    expect(toneOffences('x/ViewTarget.svelte', `<script lang="ts">const has = (c: string) => m.findings.some((f) => f.code === c); const t = r.key === 'image' && has('X') ? 'err' : 'ok';</script>`), 'a finding never read').toHaveLength(1);
    expect(toneOffences('x/A.svelte', `<script lang="ts">const c = { tone: !sev ? 'unknown' : sev.err ? 'err' : 'accent' };</script>`)).toEqual([]);
    expect(toneOffences('x/A.svelte', `<script lang="ts">const c = exact ? 'ok' : 'unknown';</script>`)).toEqual([]);
  });
  it('a FactList row the page dresses from another read words the row that read does not hold (RC12)', () => {
    expect(every.flatMap(([f, s]) => dressOffences(f, s, PAGERS))).toEqual([]);
    expect(dressOffences('x/SecLens.svelte', `<FactList k="security.exceptions" label="x">{#snippet row(key)}{@const e = E.get(rowText(key))}<li>{#if e}<span>{e.expires}</span>{/if}</li>{/snippet}</FactList>`), 'an expiry that vanishes past the first page').toHaveLength(1);
    expect(dressOffences('x/ViewService.svelte', `<FactList k="service.limitations" label="x">{#snippet row(r)}{@const l = m.limitations.find((y) => y.code === r)}<li>{l?.source ?? ''}</li>{/snippet}</FactList>`), 'a source drawn blank').toHaveLength(1);
    expect(dressOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet row(r)}{@const e = E.get(rowText(r))}<li>{#if e}{e.a}{:else}open it for its expiry{/if}</li>{/snippet}</FactList>`)).toEqual([]);
    expect(dressOffences('x/A.svelte', `{#each xs as r (r)}{@const e = E.get(r)}{#if e}{e.a}{/if}{/each}`), 'no FactList row').toEqual([]);
    // debt 2: a field read off the dress outside its branch, the ternary that falls back to a blank (SecLens past row 100)
    expect(dressOffences('x/SecLens.svelte', `<FactList k="security.advisories" label="x">{#snippet row(r)}{@const a = A.get(rowText(r))}<li>{a?.package ? \` in \${a.package}\` : ''}{#if a}{a.severity}{:else}open it{/if}</li>{/snippet}</FactList>`), 'a package that drops to blank').toHaveLength(1);
    // a stand-in that makes the row up: a 0, a blank, a flag, a cast; a helper handed the rows counts as a dress
    expect(dressOffences('x/OvFolds.svelte', `<script lang="ts">const extOf = (r: FactRow) => X.find((e) => e.key === r) ?? { key: r, consumers: 0, owner: '', unclaimed: false };</script><FactList k="x" label="x">{#snippet list(rows)}{@const ext = rows.map(extOf)}{#each ext as e (e.key)}<i>{e.owner}</i>{/each}{/snippet}</FactList>`), 'nobody\'s, consumed by none').toHaveLength(1);
    expect(dressOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet row(r)}{@const s = S.get(rowText(r)) ?? 'unknown'}<i>{s}</i>{/snippet}</FactList>`), 'an unknown state stands in honestly').toEqual([]);
  });
  it('no reader turns a fact it narrowed into a 0', () => {
    expect(every.flatMap(([f, s]) => collapseOffences(f, s))).toEqual([]);
    expect(collapseOffences('x/ViewMetrics.svelte', `<script lang="ts">const wk = fs.map(([c, u], i) => (c.state === 'known' && u.state === 'known' ? { i, c: c.total, u: u.total } : { i, c: 0, u: 0, none: true }));</script>`), 'a bucket not known drawn as an empty week').toHaveLength(1);
    expect(collapseOffences('x/A.svelte', `<script lang="ts">const wk = fs.map(([c], i) => (c.state === 'known' ? { i, state: 'known', c: c.total } : { i, state: c.state }));</script>`)).toEqual([]);
  });
  it('no reader of a fact\'s rows invents a number the row does not write (RC60)', () => {
    expect(every.flatMap(([f, s]) => rowReaderOffences(f, s, PAGERS))).toEqual([]);
    expect(rowReaderOffences('x/factRows.ts', `type Row = FactRow | string; export const previewOfRow = (r0: Row) => { const [k, ttl] = txt(r0).split(' '); return { k, ttlLeft: Number(ttl) || 0 }; };`), 'a preview with no seconds left read as expired').toHaveLength(2);
    expect(rowReaderOffences('x/A.svelte', `<script lang="ts">const xs = $derived(F.rows.map((r) => Number(rowText(r)) ?? 0));</script>`), 'a row mapped through a callback').toHaveLength(2);
    expect(rowReaderOffences('x/factRows.ts', `type Row = FactRow | string; export const ok = (r0: Row) => num(txt(r0));`)).toEqual([]);
    // the shapes beside it: a FactList's page of rows walked in its list snippet, a row snippet's body, a named helper the rows
    // are mapped through, and a local parser with no fallback at all (Number('') is 0, the same expired now; parseInt is NaN)
    expect(rowReaderOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet list(rows)}{@const xs = rows.map((r) => Number(rowText(r)) || 0)}<i>{xs}</i>{/snippet}</FactList>`), 'a page of rows in a list snippet').toHaveLength(2);
    expect(rowReaderOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet row(r)}{@const n = Number(rowText(r)) || 0}<i>{n}</i>{/snippet}</FactList>`), 'a row snippet').toHaveLength(2);
    expect(rowReaderOffences('x/A.svelte', `<Waffle k="x">{#snippet row(r)}<i>{parseInt(rowText(r))}</i>{/snippet}</Waffle>`, new Set(['FactList', 'Waffle'])), 'a pager that hands its k to a FactList').toHaveLength(1);
    expect(rowReaderOffences('x/A.svelte', `<script lang="ts">const ttlOf = (s: string) => ({ ttl: Number(s.split(' ')[1]) });</script><FactList k="x" label="x">{#snippet list(rows)}{@const xs = rows.map(ttlOf)}<i>{xs}</i>{/snippet}</FactList>`), 'a named helper the rows are mapped through').toHaveLength(1);
    expect(rowReaderOffences('x/factRows.ts', `type Row = FactRow | string; export const p = (r0: Row) => ({ ttlLeft: Number(txt(r0).split(' ')[1]) });`), 'a bare Number on a row').toHaveLength(1);
    expect(rowReaderOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet list(rows)}{@const xs = rows.map(countedRow)}{#each xs as x (x.id)}<i style="inline-size:{(x.n ?? 0) * 10}%"></i>{/each}{/snippet}</FactList>`), 'an unknown count drawn as an empty bar').toHaveLength(1);
    expect(rowReaderOffences('x/A.svelte', `<FactList k="x" label="x">{#snippet list(rows)}{@const xs = rows.map(countedRow)}{#each xs as x (x.id)}<i>{x.n ?? 'unknown'}</i>{/each}{/snippet}</FactList>`)).toEqual([]);
    expect(rowReaderOffences('x/A.svelte', `<PagedList items={m.xs} key="k">{#snippet row(x)}<i>{Number(x.n) || 0}</i>{/snippet}</PagedList>`), 'a model list, no fact\'s rows').toEqual([]);
  });
  it('a page model carries no field no page reads (RC12)', () => {
    expect(deadFieldOffences(every)).toEqual([]);
    const M = (src: string, ...rest: [string, string][]) => deadFieldOffences([['data/api/x.ts', src], ...rest]);
    expect(M('export type M = { envs: string[]; envTotal: number }; export const m: M = { envs: [], envTotal: 0 }; m.envs.map((e) => e);'), 'a count no page reads').toEqual(['data/api/x.ts: M.envTotal']);
    // a read of another type's member of the same name is not a read of the model's (a dead total beside a fact's total)
    expect(M('export type M = { envs: string[]; total: number }; export type Fact = { total: number };', ['views/A.svelte', `<script lang="ts">import type { M, Fact } from '../data/api/x.ts'; let { m, f }: { m: M; f: Fact } = $props();</script>{#each m.envs as e (e)}<i>{e}</i>{/each}<b>{f.total}</b>`]), 'a total beside a fact\'s total').toEqual(['data/api/x.ts: M.total']);
    expect(M('export interface M { envs: string[]; envTotal: number }', ['views/a.ts', `import type { M } from '../data/api/x.ts'; export const n = (m: M) => m.envs.length;`]), 'an interface model').toEqual(['data/api/x.ts: M.envTotal']);
    expect(M('export type M = { open: { low: number; high: number }; svcs: { name: string; n: number }[] };', ['views/A.svelte', `<script lang="ts">import type { M } from '../data/api/x.ts'; let { m }: { m: M } = $props(); const SEV = ['low', 'high'] as const;</script>{#each SEV as k (k)}<i>{m.open[k]}</i>{/each}{#each m.svcs as { name, n } (name)}<i>{name} {n}</i>{/each}`])).toEqual([]);
    // a value handed on is read where it lands (a component's props, a helper's parameter of its own shape); a copy is not a read
    expect(M('export type M = { name: string; total: number };', ['views/Card.svelte', `<script lang="ts">let { m }: { m: { name: string } } = $props();</script><b>{m.name}</b>`], ['views/A.svelte', `<script lang="ts">import Card from './Card.svelte'; import type { M } from '../data/api/x.ts'; let { m }: { m: M } = $props(); const c = { ...m };</script><Card m={c} />`]), 'a total copied and handed on, read nowhere').toEqual(['data/api/x.ts: M.total']);
    // the checker folds two members of one shape into one (a ?? b): each operand is read where the whole is
    expect(M('export type R = { pub?: { version?: string }; cur?: { version?: string } }; export const v = (r: R) => (r.pub ?? r.cur)?.version;')).toEqual([]);
  }, 180_000);
  it('the rules catch the shapes they name', () => {
    const sec = `<script lang="ts">const FA = fact('security.advisories');</script><h2>Open advisories <FactFig f={FA} /></h2><ul>{#each V.advisories as a (a.id)}<li>{a.id}</li>{/each}</ul>`;
    expect(listOffences('x/SecLens.svelte', sec)).toHaveLength(1);
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x'));</script><h2>Unpaged <FactFig f={FA} /></h2><ul>{#each FA.rows as r (r)}<li>{r}</li>{/each}</ul>`), 'the default page of 100 under a figure that counts every row: its own rows, unpaged').toHaveLength(1);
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
    expect(listOffences('x/A.svelte', `<script lang="ts">const FA = $derived(fact('x')); const list = $derived(FA.state === 'known' ? FA.rows.map((r) => r) : []);</script><h2>No <FactFig f={FA} /></h2>{#each list as r (r)}<i>{r}</i>{/each}`), 'a list derived from the fact\'s default page').toHaveLength(1);
    // factunion debt (RC12): a figure anywhere heads the list beside it, whatever markup holds it, and a count a caption words
    // over its body is that body's fact. The service page's environments: three counts in a tile row over chips of the model
    const S = `<script lang="ts">const so = { object: 'x' }; const S = (k: string) => fact(\`service.\${k}\`, so); const kn = (f: Fact) => (f.state === 'known' ? f.total : undefined);</script>`;
    expect(listOffences('x/ViewService.svelte', `${S}<Fold title="Environments" summary="where it runs">{#if m.envs}<div class="agg"><span>persistent <b><FactFig f={S('environmentsPersistent')} bare /></b></span></div><div class="chips">{#each E.slice(0, 8) as e (e.name)}<a>{e.name}</a>{/each}{#if m.envTotal > 8}<a>{m.envTotal - 8} more</a>{/if}</div>{/if}</Fold>`), 'a tile row over chips of another read').toHaveLength(1);
    // the facet counts over a client-paged list of the model (PagedList, a second pager)
    expect(listOffences('x/ViewService.svelte', `${S}<p class="rowlab">By state</p><Fsegs key="tgf" opts={[['NonCompliant', 'not compliant', kn(S('targetsNonCompliant'))]]} /><PagedList items={Ts} key="tgp" per={12} label="targets">{#snippet row(t)}<li>{t.name}</li>{/snippet}</PagedList>`, new Map([['PagedList', new Set(['items'])], ['Fsegs', new Set(['opts'])]])), 'facet counts over a client-paged model list').toHaveLength(1);
    expect(listOffences('x/ViewService.svelte', `${S}<Fsegs key="tgf" opts={[['NonCompliant', 'not compliant', kn(S('targetsNonCompliant'))]]} /><FactList k={tf ? \`service.targets\${tf}\` : 'service.targets'} at={so} label="targets" />`, new Map([['Fsegs', new Set(['opts'])]])), 'the facet\'s own fact, paged').toEqual([]);
    // a placeholder that counts the list under it
    expect(listOffences('x/ViewContract.svelte', `<script lang="ts">const C = (k: string) => fact(\`contract.\${k}\`, o);</script><div class="bar"><Filt key="mdq" ph="Search {factSaid(C('metadata'))}" /></div><PagedList items={metaF} key="mdp" label="keys">{#snippet row(x)}<li>{x.key}</li>{/snippet}</PagedList>`, new Map([['PagedList', new Set(['items'])]])), 'a search box that counts over a client-filtered list').toHaveLength(1);
    // a caption's count that is not a fact, over a truncated list (the contract page's limitations)
    expect(listOffences('x/ViewContract.svelte', `<Fold id="c-lim" title="What Pacto cannot see" summary={plural(m.limitationsTotal, 'limitation')}>{#if m.limitations.length}<ul>{#each m.limitations as l, i (i)}<li>{l.code}</li>{/each}</ul>{/if}</Fold>`), 'a model total in a caption over its rows').toHaveLength(1);
    // the same count written as a caption snippet heads the Fold too (the source page's namespaces over its capped list)
    expect(listOffences('x/ViewSource.svelte', `<Fold id="src-ns" title="Namespaces">{#snippet summary()}{plural(nsN, 'namespace')} read{/snippet}<ul>{#each s.namespaces as n (n)}<li>{n}</li>{/each}</ul></Fold>`), 'a caption snippet over a capped list').toHaveLength(1);
    expect(listOffences('x/ViewSource.svelte', `<script lang="ts">const NS = $derived(fact('source.namespaces', { object: id }));</script><Fold id="src-ns" title="Namespaces">{#snippet summary()}<FactFig f={NS} bare /> you may see{/snippet}<FactList k="source.namespaces" at={{ object: id }} label="namespaces" /></Fold>`)).toEqual([]);
    // a figure in one branch and a list in another never head each other; a list in a role=group of its own is its own part
    expect(listOffences('x/A.svelte', `<p>{#if r}{factSaid(F)} call it{:else}Pick one{/if}</p>{#each doms as d (d)}<i>{d}</i>{/each}`)).toEqual([]);
    expect(listOffences('x/A.svelte', `<h3>Prod</h3><div role="group" aria-label="changes">{#each toks as t (t)}<i>{t}</i>{/each}</div><p><FactFig f={fact('delivery.targets')} /></p>`)).toEqual([]);
    // RC12-unpaged-rows: a list the model read derives beside the paged rows of the same part, no figure in its row (the service
    // page's Targets fold: By Stage and cluster counted from the first page of targets, the By cluster options from it)
    const fs = new Map([['Fsegs', new Set(['opts'])]]);
    const dressed = `<script lang="ts">const tOf = $derived(new Map(m.targets.map((t) => [t.key, t] as const)));</script>`, rows = `<FactList k="service.targets" label="targets">{#snippet row(k)}{@const t = tOf.get(rowText(k))}<li>{t?.name}</li>{/snippet}</FactList>`;
    expect(listOffences('x/ViewService.svelte', `${dressed.replace('</script>', 'const byStage = $derived.by(() => { const g = new Map(); for (const t of m.targets) g.set(t.env, t); return [...g]; });</script>')}<Fold title="Targets"><div class="agg">{#each byStage.slice(0, 12) as [k, g] (k)}<a>{g.n}</a>{/each}</div>${rows}</Fold>`), 'counts beside the paged rows').toHaveLength(1);
    expect(listOffences('x/ViewService.svelte', `${dressed.replace('</script>', 'const clusters = $derived([...new Set(m.targets.map((t) => t.cluster))]);</script>')}<Fold title="Targets"><Fsegs key="tgc" opts={clusters.map((c) => [c, c])} />${rows}</Fold>`, fs), 'facet options beside the paged rows').toHaveLength(1);
    expect(listOffences('x/ViewService.svelte', `${dressed.replace('</script>', 'const obs = $derived(m.targets.filter((t) => t.env));</script>')}<Fold title="Targets">${rows}</Fold><Fold title="Environments">{#each obs as t (t.env)}<i>{t.env}</i>{/each}</Fold>`), 'another part of the page walks the dress too').toHaveLength(1);
    expect(listOffences('x/ViewService.svelte', `${dressed}<Fold title="Targets"><FactList k="service.clusters" label="clusters">{#snippet list(rs)}<Fsegs key="tgc" opts={rs.map(rowText)} />{/snippet}</FactList><FactList k="service.placements" label="places" /><Fsegs key="tgf" opts={[['a', 'A']]} />${rows}</Fold>`, fs)).toEqual([]);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : 0;`)).toHaveLength(1);
    expect(collapseOffences('x/A.svelte', `<p>{F.state !== 'known' ? 0 : F.total}</p>`)).toHaveLength(1);
    expect(collapseOffences('x/a.ts', `const n = F.state === 'known' ? F.total : null;`)).toEqual([]);
  });
});
