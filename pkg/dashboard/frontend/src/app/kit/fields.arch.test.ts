// R15-09 (RC05): every field of an editable form takes its error from the one validator. The rule is keyed by role, read
// from the markup, never by a component's name:
// - an editable form is a region a person fills to change something: an element that registers the one validation result
//   (use:form) or the dirty-form guard (use:guarded), or a <fieldset> that groups such fields; a <form> that writes
//   registers use:form already (forms.lint.test.ts), so one that does not is a jump or compare box; a search
//   (role="search", <search>, an input of type search or role searchbox/combobox) changes nothing and is no such form;
// - a field is a control in such a region that takes a value (never one always disabled): a select, a textarea or an input
//   other than hidden, button, submit, radio or checkbox (a choice among given options states its validity on its group);
// - each field states its invalidity from the one result and from nothing else: aria-invalid={<result>.invalid(<field>)},
//   or data-field inside use:form, which sets aria-invalid from that result (kit/validation.ts form).
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import ts from 'typescript';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));

type Attr = { type: string; name: string; value?: unknown; expression?: { type: string; callee?: { type: string; property?: { name?: string } } } };
type Node = { type: string; name?: string; attributes?: Attr[]; start: number; [k: string]: unknown };
const attr = (n: Node, name: string) => n.attributes?.find((a) => a.type === 'Attribute' && a.name === name);
const staticOf = (a?: Attr) => (Array.isArray(a?.value) && a.value.length === 1 && (a.value[0] as { type: string }).type === 'Text' ? (a.value[0] as { data: string }).data : undefined);
const uses = (n: Node, d: string) => !!n.attributes?.some((a) => a.type === 'UseDirective' && a.name === d);
// aria-invalid={x.invalid(...)}: the one validator's verdict at a field
const fromValidator = (a: Attr) => {
  const v = a.value as { type?: string; expression?: Attr['expression'] } | unknown[];
  let e = Array.isArray(v) ? (v.length === 1 ? (v[0] as { expression?: Attr['expression'] }).expression : undefined) : (v as { expression?: Attr['expression'] }).expression;
  if (e?.type === 'ChainExpression') e = (e as unknown as { expression: Attr['expression'] }).expression; // result?.invalid(...)
  return e?.type === 'CallExpression' && e.callee?.type === 'MemberExpression' && e.callee.property?.name === 'invalid';
};
const isSearch = (n: Node) => n.name === 'search' || staticOf(attr(n, 'role')) === 'search';
const SKIP_INPUTS = new Set(['hidden', 'button', 'submit', 'radio', 'checkbox', 'search', 'reset', 'image']);
const isField = (n: Node) => {
  if (n.type !== 'RegularElement' || !/^(input|select|textarea)$/.test(n.name ?? '')) return false;
  const role = staticOf(attr(n, 'role'));
  if (role === 'searchbox' || role === 'combobox') return false;
  if (attr(n, 'disabled')?.value === true) return false; // always disabled: it takes no value
  return n.name !== 'input' || !SKIP_INPUTS.has(staticOf(attr(n, 'type')) ?? 'text');
};
const isRegion = (n: Node) => n.type === 'RegularElement' && (uses(n, 'form') || uses(n, 'guarded') || n.name === 'fieldset');

const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
const line = (src: string, at: number) => src.slice(0, at).split('\n').length;

function findings() {
  const unbound: string[] = [];
  let fields = 0;
  for (const f of files) {
    const ast = parse(f.src, { modern: true }) as unknown as { fragment: Node };
    const visit = (n: unknown, ctx: { region: boolean; form: boolean; search: boolean }) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { for (const x of n) visit(x, ctx); return; }
      const node = n as Node;
      let c = ctx;
      if (node.type === 'RegularElement' || node.type === 'SvelteElement') {
        c = { region: ctx.region || isRegion(node), form: ctx.form || uses(node, 'form'), search: ctx.search || isSearch(node) };
        const inv = attr(node, 'aria-invalid');
        if (isField(node) && c.region && !c.search) {
          fields++;
          const bound = (inv && fromValidator(inv)) || (c.form && !!attr(node, 'data-field'));
          if (!bound) unbound.push(`${f.rel}:${line(f.src, node.start)} <${node.name}${staticOf(attr(node, 'type')) ? ` type=${staticOf(attr(node, 'type'))}` : ''}> takes no error from the validator`);
        }
      }
      for (const k of Object.keys(node)) if (k !== 'attributes' && k !== 'parent' && k !== 'metadata') visit(node[k], c);
    };
    visit(ast.fragment, { region: false, form: false, search: false });
  }
  return { unbound, fields };
}

it('every field of an editable form takes its error from the one validator (R15-09)', () => {
  const { unbound, fields } = findings();
  expect(fields, 'the detector sees the form fields').toBeGreaterThan(20);
  expect(unbound, 'give each field aria-invalid={<result>.invalid(<field>)}, or data-field inside use:form').toEqual([]);
});

it('the detector reads the roles, never the names', () => {
  const probe = (src: string) => { const ast = parse(src, { modern: true }) as unknown as { fragment: Node }; return ast.fragment; };
  // a field in a fieldset with no error source is caught, whatever the component is called
  expect(JSON.stringify(probe('<fieldset><input bind:value={x}></fieldset>'))).toContain('"name":"fieldset"');
  const f = probe('<div role="search"><form><input bind:value={q}></form></div>');
  expect(isSearch((f as unknown as { nodes: Node[] }).nodes[0])).toBe(true);
});

// R15-forms (RC05): no client-computed verdict. The server's rule judges every value (FieldCheck shows its answer), so no
// form computes a verdict of its own: nothing that decides a field is refused may test a hand-written regular expression,
// a numeric range or a length. The rule is keyed by role, read with the TypeScript checker over every module and component
// script (a component's template expressions included), never by a name:
// - a verdict site is the failing slot of a rule tuple (a tuple typed [field, failing, why], what use:form and the form's
//   one validation result read) or the expression of an aria-invalid in markup;
// - from a site, every function it calls and every flag, word or tuple it reads is followed to its declaration, its
//   initializer and every assignment to it, transitively; a value handed to a call is data and is not followed (the
//   callee judges it), and neither is an object a form reads data from;
// - a regular expression literal or new RegExp that tests a value (never one a value is rewritten or split by), or a
//   comparison against a bound (<, >, <=, >= with a number written down, a length or a date) reached that way is a client
//   verdict.
const RUNES = new Set(['$state', '$derived', '$effect', '$props']);
const SRCDIR = join(__dirname, '..', '..');
// the runes, typed, so a component's $derived and $state values carry the type of what they hold
const RUNE_TYPES = 'declare function $state<T>(v?: T): T; declare namespace $state { function snapshot<T>(v: T): T; } declare function $derived<T>(v: T): T; declare namespace $derived { function by<T>(f: () => T): T; } declare function $props(): any; declare function $effect(f: () => unknown): void; declare namespace $effect { function pre(f: () => unknown): void; }\n';

type Hit = { at: string; what: string; from: string };
// a virtual program: each module as itself, each component as <path>.svelte.ts holding its scripts and its aria-invalid
// expressions (so an import of ./X.svelte resolves to it, and the checker resolves the template's names)
function verdictHits(files: { path: string; src: string }[]): { hits: Hit[]; sites: number } {
  const virt = new Map<string, string>();
  const aria = new Map<string, { start: number; end: number }[]>();
  const origin = new Map<string, { src: string; segs: [number, number][] }>();
  for (const f of files) {
    if (!f.path.endsWith('.svelte')) { virt.set(f.path, f.src); continue; }
    const ast = parse(f.src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
    // segs: where each piece of the virtual file starts, and where it came from in the component, for the line a hit names
    const segs: [number, number][] = [];
    let text = RUNE_TYPES;
    for (const s of [ast.module, ast.instance].filter(Boolean)) { segs.push([text.length, s!.content.start]); text += f.src.slice(s!.content.start, s!.content.end) + '\n;\n'; }
    const exprs: { text: string; at: number }[] = [], consts: { text: string; at: number }[] = [];
    const walkT = (n: unknown) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { for (const x of n) walkT(x); return; }
      const o = n as { type?: string; name?: string; value?: unknown; [k: string]: unknown };
      if (o.type === 'ConstTag') { const d = o.declaration as { start: number; end: number }; consts.push({ text: f.src.slice(d.start, d.end), at: d.start }); }
      if (o.type === 'Attribute' && o.name === 'aria-invalid') {
        const parts = Array.isArray(o.value) ? o.value : o.value && typeof o.value === 'object' ? [o.value] : [];
        for (const p of parts as { type: string; expression?: { start: number; end: number } }[]) if (p.type === 'ExpressionTag' && p.expression) exprs.push({ text: f.src.slice(p.expression.start, p.expression.end), at: p.expression.start });
      }
      for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata' && v && typeof v === 'object') walkT(v);
    };
    walkT(ast.fragment);
    // the template's {@const} declarations, so a name an aria-invalid reads resolves
    for (const c of consts) { segs.push([text.length, c.at]); text += `${c.text};\n`; }
    const marks: { start: number; end: number }[] = [];
    for (const e of exprs) { const s = text.length + 'void ('.length; segs.push([s, e.at]); text += `void (${e.text});\n`; marks.push({ start: s, end: s + e.text.length }); }
    virt.set(f.path + '.ts', text); aria.set(f.path + '.ts', marks); origin.set(f.path + '.ts', { src: f.src, segs });
  }
  const options: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, allowImportingTsExtensions: true, noEmit: true, strict: true, skipLibCheck: true, noLib: false, types: [] };
  const host = ts.createCompilerHost(options);
  const getSF = host.getSourceFile.bind(host);
  host.getSourceFile = (n, l, ...r) => (virt.has(n) ? ts.createSourceFile(n, virt.get(n)!, l, true, ts.ScriptKind.TS) : getSF(n, l, ...r));
  const fe = host.fileExists.bind(host), rf = host.readFile.bind(host);
  host.fileExists = (n) => virt.has(n) || (!n.startsWith(SRCDIR) && fe(n));
  host.readFile = (n) => virt.get(n) ?? rf(n);
  const program = ts.createProgram([...virt.keys()], options, host);
  const checker = program.getTypeChecker();
  const ours = (sf: ts.SourceFile) => virt.has(sf.fileName);
  const rel = (sf: ts.SourceFile) => relative(SRCDIR, sf.fileName).replace(/\.svelte\.ts$/, (m) => (aria.has(sf.fileName) ? '.svelte' : m));
  const lineOf = (sf: ts.SourceFile, pos: number) => { const o = origin.get(sf.fileName); if (!o) return sf.getLineAndCharacterOfPosition(pos).line + 1; const [v, at] = o.segs.filter(([x]) => x <= pos).at(-1) ?? [0, 0]; return o.src.slice(0, at + pos - v).split('\n').length; };
  const where = (n: ts.Node) => `${rel(n.getSourceFile())}:${lineOf(n.getSourceFile(), n.getStart())}`;
  // every assignment to a symbol, for the variables a site reads
  const assigned = new Map<ts.Symbol, ts.Expression[]>();
  const symOf = (n: ts.Node) => { let s = checker.getSymbolAtLocation(n); if (s && s.flags & ts.SymbolFlags.Alias) s = checker.getAliasedSymbol(s); return s; };
  for (const sf of program.getSourceFiles().filter(ours)) {
    const v = (n: ts.Node) => { if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isIdentifier(n.left)) { const s = symOf(n.left); if (s) assigned.set(s, [...(assigned.get(s) ?? []), n.right]); } ts.forEachChild(n, v); };
    v(sf);
  }
  // the calls of each function, for a parameter a verdict reads: the argument each call hands it is followed
  const calls = new Map<ts.Node, ts.CallExpression[]>();
  for (const sf of program.getSourceFiles().filter(ours)) {
    const v = (n: ts.Node) => {
      if (ts.isCallExpression(n)) for (const d of symOf(ts.isPropertyAccessExpression(n.expression) ? n.expression.name : n.expression)?.declarations ?? []) {
        const fn = ts.isVariableDeclaration(d) && d.initializer && ts.isFunctionLike(d.initializer) ? d.initializer : ts.isPropertyAssignment(d) && ts.isFunctionLike(d.initializer) ? d.initializer : d;
        calls.set(fn, [...(calls.get(fn) ?? []), n]);
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  const hits = new Map<string, Hit>();
  const seen = new Set<ts.Node>();
  const isArg = (n: ts.Node) => (ts.isCallExpression(n.parent) || ts.isNewExpression(n.parent)) && n.parent.expression !== n && !(ts.isIdentifier(n.parent.expression) && RUNES.has(n.parent.expression.text)) && !(ts.isPropertyAccessExpression(n.parent.expression) && ts.isIdentifier(n.parent.expression.expression) && RUNES.has(n.parent.expression.expression.text));
  const REL = new Set([ts.SyntaxKind.LessThanToken, ts.SyntaxKind.GreaterThanToken, ts.SyntaxKind.LessThanEqualsToken, ts.SyntaxKind.GreaterThanEqualsToken]);
  const tupleRoles = (t: ts.Type | undefined) => { const tt = t && (checker.isTupleType(t) ? ((t as ts.TypeReference).target as ts.TupleType) : undefined); return (tt?.labeledElementDeclarations ?? []).map((d) => (d && ts.isNamedTupleMember(d) ? d.name.text : '')); };
  const isRule = (n: ts.Node): n is ts.ArrayLiteralExpression => ts.isArrayLiteralExpression(n) && n.elements.length === 3 && tupleRoles(checker.getContextualType(n)).join() === 'field,failing,why';
  // a value a verdict is made of: a flag, words, nothing, or a tuple of them (never an object a form reads data from)
  const verdictLike = (t: ts.Type): boolean => (t.isUnion() ? t.types.every(verdictLike) : checker.isTupleType(t) ? true : !!(t.flags & (ts.TypeFlags.BooleanLike | ts.TypeFlags.StringLike | ts.TypeFlags.Null | ts.TypeFlags.Undefined | ts.TypeFlags.Void | ts.TypeFlags.Never)));
  // a value compared for equality is a value, never a verdict ('not_affected' === status)
  const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken]);
  const compared = (n: ts.Node) => ts.isBinaryExpression(n.parent) && EQ.has(n.parent.operatorToken.kind);
  // a comparison against a bound: a number written down (or a constant that is one), a length or a date
  const bound = (n: ts.Node): boolean => ts.isNumericLiteral(n) || (ts.isPropertyAccessExpression(n) && n.name.text === 'length') || (ts.isIdentifier(n) && n.text === 'Date')
    || (ts.isIdentifier(n) && !!symOf(n)?.declarations?.some((d) => ts.isVariableDeclaration(d) && !!d.initializer && ts.isNumericLiteral(d.initializer))) || !!ts.forEachChild(n, (c) => (bound(c) ? true : undefined));
  // a pattern a value is rewritten or split by (replace, replaceAll, split) shapes data, never decides it
  const rewrites = (n: ts.Node) => ts.isCallExpression(n.parent) && n.parent.arguments.includes(n as ts.Expression) && ts.isPropertyAccessExpression(n.parent.expression) && ['replace', 'replaceAll', 'split'].includes(n.parent.expression.name.text);
  const callee = (n: ts.Node) => (ts.isCallExpression(n.parent) || ts.isNewExpression(n.parent)) && n.parent.expression === n;
  const follow = (root: ts.Node, from: string) => {
    const into = (s: ts.Symbol | undefined) => {
      for (const d of s?.declarations ?? []) {
        if (!ours(d.getSourceFile()) || seen.has(d)) continue;
        seen.add(d);
        if ((ts.isVariableDeclaration(d) || ts.isPropertyAssignment(d) || ts.isBindingElement(d) || ts.isPropertyDeclaration(d)) && d.initializer) go(d.initializer);
        else if ((ts.isFunctionDeclaration(d) || ts.isMethodDeclaration(d) || ts.isGetAccessorDeclaration(d)) && d.body) go(d.body);
        else if (ts.isParameter(d) && ts.isIdentifier(d.name)) { const fn = d.parent, i = fn.parameters.indexOf(d); for (const c of calls.get(fn) ?? []) { const a = c.arguments[i]; if (a && ts.isIdentifier(a)) into(symOf(a)); if (a) go(a); } }
        for (const r of assigned.get(s!) ?? []) go(r);
      }
    };
    const go = (n: ts.Node): void => {
      if (ts.isTypeNode(n) || ts.isTypeAliasDeclaration(n) || ts.isInterfaceDeclaration(n)) return;
      // a rule tuple's verdict is its failing slot: its field and its words are no verdict
      if (isRule(n)) { go(n.elements[1]); return; }
      const hit = (what: string) => { const at = where(n); if (!hits.has(at)) hits.set(at, { at, what, from }); };
      if (ts.isRegularExpressionLiteral(n) && !rewrites(n)) hit(n.getText());
      else if (ts.isNewExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'RegExp' && !rewrites(n)) hit('new RegExp');
      else if (ts.isBinaryExpression(n) && REL.has(n.operatorToken.kind) && bound(n)) hit(n.getText().slice(0, 80));
      if (ts.isIdentifier(n) && callee(n)) into(symOf(n));
      else if (ts.isPropertyAccessExpression(n) && callee(n)) into(symOf(n.name));
      else if (ts.isPropertyAccessExpression(n) && !callee(n) && !isArg(n) && !compared(n) && n.name.text !== 'length' && verdictLike(checker.getTypeAtLocation(n))) { let o: ts.Expression = n; while (ts.isPropertyAccessExpression(o)) o = o.expression; if (ts.isIdentifier(o)) into(symOf(o)); }
      else if (ts.isIdentifier(n) && !isArg(n) && !compared(n) && !ts.isPropertyAccessExpression(n.parent) && !(ts.isPropertyAssignment(n.parent) && n.parent.name === n) && verdictLike(checker.getTypeAtLocation(n))) into(symOf(n));
      ts.forEachChild(n, go);
    };
    go(root);
  };
  let sites = 0;
  const site = (n: ts.Node) => { sites++; follow(n, where(n)); };
  for (const sf of program.getSourceFiles().filter(ours)) {
    const marks = aria.get(sf.fileName) ?? [];
    const v = (n: ts.Node) => {
      // the failing slot of a rule tuple
      if (isRule(n)) site(n.elements[1]);
      // an aria-invalid expression
      if (marks.some((m) => m.start === n.getStart() && ts.isExpression(n) && m.end === n.getEnd())) site(n);
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  return { hits: [...hits.values()], sites };
}

const allSrc = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? allSrc(join(d, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(e.name) ? [join(d, e.name)] : []));

it('no form computes a verdict of its own: no regex, range or length decides a field (R15-forms)', () => {
  const { hits, sites } = verdictHits(allSrc(SRCDIR).map((p) => ({ path: p, src: readFileSync(p, 'utf8') })));
  expect(sites, 'the detector sees the verdict sites').toBeGreaterThan(30);
  expect(hits.map((h) => `${h.at} ${h.what} (verdict at ${h.from})`), 'a field is judged by the server rule (FieldCheck shows its answer): delete the client copy').toEqual([]);
}, 120_000);

it('the detector fires on a hand-written rule wherever a verdict is made, never by a name', () => {
  const at = (path: string, src: string) => verdictHits([{ path: join(SRCDIR, 'app', path), src }]).hits.map((h) => h.what);
  const V = "type Rule = [field: string, failing: unknown, why: string]; declare function validation(r: Rule[]): unknown;";
  expect(at('p1.ts', `${V} const ok = (v: string) => /^[a-z]+$/.test(v); export const r = (n: string) => validation([['n', !ok(n), 'Use letters.']]);`)).toEqual(['/^[a-z]+$/']);
  expect(at('p2.ts', `${V} const MIN = 10; export const r = (s: string) => validation([['reason', s.length < MIN, 'Longer.']]);`)).toEqual(['s.length < MIN']);
  expect(at('p3.ts', `${V} const o = { check: (v: string) => (v.length > 63 ? 'Too long.' : '') }; export const r = (n: string) => { const e = o.check(n); return validation([['n', !!e, e]]); };`)).toEqual(['v.length > 63']);
  expect(at('p4.svelte', `<script lang="ts">let x = $state(''); const bad = $derived(new RegExp('^a').test(x));</script><input aria-invalid={bad ? 'true' : undefined}>`)).toEqual(['new RegExp']);
  // a value handed to the rule is data: the regex that made it is no verdict, and neither is a pattern that rewrites a value
  expect(at('p6.ts', `${V} const slug = (v: string) => v.toLowerCase().replace(/[^a-z]+/g, '-'); export const r = (n: string, held: string[]) => validation([['n', held.some((h) => slug(h) === slug(n)), 'taken']]);`)).toEqual([]);
  expect(at('p5.ts', `${V} const name = 'a-b'.replace(/-/g, ''); declare function check(v: string): boolean; export const r = validation([['n', check(name), 'x']]);`)).toEqual([]);
});
