// The verdict detector (R15-forms, RC05), test-only: shared by kit/fields.arch.test.ts (no form judges a field itself) and
// kit/fieldCheck.parity.test.ts (every editable form it finds shows the server's verdict). It reads the TypeScript program
// of every module and component script, never a name.
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { parse } from 'svelte/compiler';
import ts from 'typescript';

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
export const SRCDIR = join(__dirname, '..', '..');
// the runes, typed, so a component's $derived and $state values carry the type of what they hold
const RUNE_TYPES = 'declare function $state<T>(v?: T): T; declare namespace $state { function snapshot<T>(v: T): T; } declare function $derived<T>(v: T): T; declare namespace $derived { function by<T>(f: () => T): T; } declare function $props(): any; declare function $effect(f: () => unknown): void; declare namespace $effect { function pre(f: () => unknown): void; }\n';

export type Hit = { at: string; what: string; from: string };
// a virtual program: each module as itself, each component as <path>.svelte.ts holding its scripts and its aria-invalid
// expressions (so an import of ./X.svelte resolves to it, and the checker resolves the template's names)
// PARSED: each source file a verdict run reads, parsed once (by name, language version and text)
const PARSED = new Map<string, ts.SourceFile>();
let last: ts.Program | undefined;

export function verdictHits(files: { path: string; src: string }[]): { hits: Hit[]; sites: number; unproven: Hit[]; forms: string[]; regions: { at: string; what: string; bound: boolean }[]; findings: Hit[] } {
  const virt = new Map<string, string>();
  const aria = new Map<string, { start: number; end: number }[]>();
  const useForm = new Map<string, { start: number; end: number }[]>();
  // what a component hands a child component (<Child prop={expr}>), by the child's tag and the prop's name
  const handed = new Map<string, { start: number; end: number; tag: string; prop: string }[]>();
  const origin = new Map<string, { src: string; segs: [number, number][] }>();
  // what each component draws as a refusal (its marks in the virtual file), and the input each of its fields writes into
  const drawn = new Map<string, { start: number; end: number }[]>();
  const inputs = new Map<string, { start: number; end: number; at: number; tag: string; bound: boolean }[]>();
  for (const f of files) {
    if (!f.path.endsWith('.svelte')) { virt.set(f.path, f.src); continue; }
    const ast = parse(f.src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
    // segs: where each piece of the virtual file starts, and where it came from in the component, for the line a hit names
    const segs: [number, number][] = [];
    let text = RUNE_TYPES;
    for (const s of [ast.module, ast.instance].filter(Boolean)) { segs.push([text.length, s!.content.start]); text += f.src.slice(s!.content.start, s!.content.end) + '\n;\n'; }
    const exprs: { text: string; at: number }[] = [], consts: { text: string; at: number }[] = [], forms: { text: string; at: number }[] = [], props: { text: string; at: number; tag: string; prop: string }[] = [];
    // what a component draws as a refusal (R15-forms, H3): the expressions an element drawn as one holds as its own text (a
    // field's error line: class ferr, or an element marked data-ferr), with the each-blocks around each one (so the item
    // it reads resolves to the list it comes from)
    const refs: { text: string; at: number; each: string[] }[] = [];
    const src = (x: { start: number; end: number }) => f.src.slice(x.start, x.end);
    const refusalEl = (o: { attributes?: { type: string; name: string; value?: unknown }[] }) => (o.attributes ?? []).some((a) => a.type === 'Attribute' && (a.name === 'data-ferr' || (a.name === 'class' && Array.isArray(a.value) && (a.value as { type: string; data?: string }[]).some((p) => p.type === 'Text' && /(^|\s)ferr(\s|$)/.test(p.data ?? '')))));
    // the fields a person fills (H4): every input, select or textarea that takes a value, with what its input writes into
    // (bind:value, bind:group, bind:checked, and the names its input handlers assign) and whether it states its invalidity
    // from the one validator (aria-invalid={x.invalid(...)}, or data-field inside use:form)
    const flds: { at: number; tag: string; bound: boolean; into: string[]; scope: string[] }[] = [];
    const SKIP = new Set(['hidden', 'button', 'submit', 'radio', 'checkbox', 'search', 'reset', 'image']);
    type El = { name?: string; attributes?: { type: string; name: string; value?: unknown; expression?: { start: number; end: number; type?: string; callee?: { type: string; property?: { name?: string } }; expression?: unknown } }[]; start: number };
    const attrOf = (o: El, name: string) => o.attributes?.find((a) => a.type === 'Attribute' && a.name === name);
    const staticOf = (a?: { value?: unknown }) => (Array.isArray(a?.value) && a.value.length === 1 && (a.value[0] as { type: string }).type === 'Text' ? (a.value[0] as { data: string }).data : undefined);
    const field = (o: El, inForm: boolean, scope: string[]) => {
      if (!/^(input|select|textarea)$/.test(o.name ?? '')) return;
      const role = staticOf(attrOf(o, 'role'));
      if (role === 'searchbox' || role === 'combobox' || attrOf(o, 'disabled')?.value === true) return;
      if (o.name === 'input' && SKIP.has(staticOf(attrOf(o, 'type')) ?? 'text')) return;
      const inv = attrOf(o, 'aria-invalid'), v = inv?.value as { expression?: { type?: string; callee?: { type: string; property?: { name?: string } }; expression?: { type?: string; callee?: { type: string; property?: { name?: string } } } } } | { expression?: unknown }[] | undefined;
      let e = (Array.isArray(v) ? (v.length === 1 ? (v[0] as { expression?: unknown }).expression : undefined) : (v as { expression?: unknown } | undefined)?.expression) as { type?: string; callee?: { type: string; property?: { name?: string } }; expression?: unknown } | undefined;
      if (e?.type === 'ChainExpression') e = e.expression as typeof e;
      const bound = (e?.type === 'CallExpression' && e.callee?.type === 'MemberExpression' && e.callee.property?.name === 'invalid') || (inForm && !!attrOf(o, 'data-field'));
      const into: string[] = [];
      for (const a of o.attributes ?? []) {
        if (a.type === 'BindDirective' && ['value', 'group', 'checked'].includes(a.name) && a.expression) into.push(src(a.expression));
        // an input handler writes into what it assigns (typed = e.currentTarget.value), never into what it only reads
        if (a.type === 'Attribute' && /^on(input|change)$/.test(a.name)) {
          const p = (Array.isArray(a.value) ? a.value[0] : a.value) as { expression?: unknown } | undefined;
          const targets = (x: unknown): void => { if (!x || typeof x !== 'object') return; if (Array.isArray(x)) { x.forEach(targets); return; } const o2 = x as { type?: string; left?: { start: number; end: number }; [k: string]: unknown }; if (o2.type === 'AssignmentExpression' && o2.left) into.push(src(o2.left)); for (const [k, v] of Object.entries(o2)) if (k !== 'parent' && k !== 'metadata' && k !== 'loc') targets(v); };
          targets(p?.expression);
        }
      }
      flds.push({ at: o.start, tag: o.name ?? '', bound, into, scope });
    };
    const isSearchEl = (o: El & { name?: string }) => o.name === 'search' || staticOf(attrOf(o, 'role')) === 'search';
    const walkT = (n: unknown, ref = false, each: string[] = [], inForm = false, inSearch = false) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { for (const x of n) walkT(x, ref, each, inForm, inSearch); return; }
      const o = n as { type?: string; name?: string; value?: unknown; [k: string]: unknown };
      if (o.type === 'RegularElement') { const el = o as unknown as El; inForm ||= !!el.attributes?.some((a) => a.type === 'UseDirective' && a.name === 'form'); inSearch ||= isSearchEl(el); if (!inSearch) field(el, inForm, each); }
      if (o.type === 'ConstTag') { const d = o.declaration as { start: number; end: number }; consts.push({ text: src(d), at: d.start }); }
      if (o.type === 'UseDirective' && o.name === 'form' && o.expression) { const e = o.expression as { start: number; end: number }; forms.push({ text: src(e), at: e.start }); }
      if (o.type === 'Attribute' && o.name === 'aria-invalid') {
        const parts = Array.isArray(o.value) ? o.value : o.value && typeof o.value === 'object' ? [o.value] : [];
        for (const p of parts as { type: string; expression?: { start: number; end: number } }[]) if (p.type === 'ExpressionTag' && p.expression) exprs.push({ text: src(p.expression), at: p.expression.start });
      }
      if (o.type === 'Component' && Array.isArray(o.attributes)) {
        for (const a of o.attributes as { type: string; name: string; value?: unknown }[]) {
          if (a.type !== 'Attribute') continue;
          const parts = Array.isArray(a.value) ? a.value : a.value && typeof a.value === 'object' ? [a.value] : [];
          for (const p of parts as { type: string; expression?: { start: number; end: number } }[]) if (p.type === 'ExpressionTag' && p.expression) props.push({ text: src(p.expression), at: p.expression.start, tag: o.name ?? '', prop: a.name });
        }
      }
      if (o.type === 'ExpressionTag' && ref && o.expression) { const e = o.expression as { start: number; end: number }; refs.push({ text: src(e), at: e.start, each }); }
      // an element marked as a refusal draws one, and so does every element inside it; a component inside it draws its own
      const isComp = o.type === 'Component' || o.type === 'SvelteComponent' || o.type === 'SvelteSelf';
      const inner = isComp ? false : o.type === 'RegularElement' || o.type === 'SvelteElement' ? ref || refusalEl(o as never) : ref;
      // the names in scope where a refusal is drawn: an each-block's item, a snippet's parameters and the {@const}s of the
      // fragment it sits in, each declared in its own block so two blocks' names never meet
      let scope = each;
      if (o.type === 'Fragment' && Array.isArray(o.nodes)) scope = [...each, ...(o.nodes as { type: string; declaration?: { start: number; end: number } }[]).filter((x) => x.type === 'ConstTag' && x.declaration).map((x) => `${src(x.declaration!)};`)];
      if (o.type === 'SnippetBlock' && Array.isArray(o.parameters)) scope = [...each, ...(o.parameters as { start: number; end: number }[]).map((x) => `let ${src(x)};`)];
      for (const [k, v] of Object.entries(o)) {
        if (k === 'parent' || k === 'metadata' || !v || typeof v !== 'object') continue;
        if (o.type === 'EachBlock' && k === 'body' && o.context) walkT(v, inner, [...scope, `const ${src(o.context as { start: number; end: number })} = (${src(o.expression as { start: number; end: number })})[0];`], inForm, inSearch);
        else walkT(v, k === 'attributes' ? false : inner, scope, inForm, inSearch);
      }
    };
    walkT(ast.fragment);
    // the template's {@const} declarations, so a name an aria-invalid reads resolves
    for (const c of consts) { segs.push([text.length, c.at]); text += `${c.text};\n`; }
    const marks: { start: number; end: number }[] = [];
    for (const e of exprs) { const s = text.length + 'void ('.length; segs.push([s, e.at]); text += `void (${e.text});\n`; marks.push({ start: s, end: s + e.text.length }); }
    const fmarks: { start: number; end: number }[] = [];
    for (const e of forms) { const s = text.length + 'void ('.length; segs.push([s, e.at]); text += `void (${e.text});\n`; fmarks.push({ start: s, end: s + e.text.length }); }
    const pmarks: { start: number; end: number; tag: string; prop: string }[] = [];
    for (const e of props) { const s = text.length + 'void ('.length; segs.push([s, e.at]); text += `void (${e.text});\n`; pmarks.push({ start: s, end: s + e.text.length, tag: e.tag, prop: e.prop }); }
    const rmarks: { start: number; end: number }[] = [];
    for (const e of refs) { const head = `{ ${e.each.join(' ')} void (`; const s = text.length + head.length; segs.push([s, e.at]); text += `${head}${e.text}); }\n`; rmarks.push({ start: s, end: s + e.text.length }); }
    drawn.set(f.path + '.ts', rmarks);
    // each field's input, as the names it writes into: one statement per field, so the checker resolves them
    const fmarks2: { start: number; end: number; at: number; tag: string; bound: boolean }[] = [];
    for (const x of flds) { if (!x.into.length) continue; const head = `{ ${x.scope.join(' ')} `, body = x.into.map((t) => `void (${t});`).join(' '); const s = text.length + head.length; segs.push([s, x.at]); text += `${head}${body} }\n`; fmarks2.push({ start: s, end: s + body.length, at: x.at, tag: x.tag, bound: x.bound }); }
    inputs.set(f.path + '.ts', fmarks2);
    virt.set(f.path + '.ts', text); aria.set(f.path + '.ts', marks); useForm.set(f.path + '.ts', fmarks); handed.set(f.path + '.ts', pmarks); origin.set(f.path + '.ts', { src: f.src, segs });
  }
  const options: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, allowImportingTsExtensions: true, noEmit: true, strict: true, skipLibCheck: true, noLib: false, types: [] };
  const host = ts.createCompilerHost(options);
  const getSF = host.getSourceFile.bind(host);
  // every run parses the same library declarations and most of the same app files: each is parsed once per worker, by its
  // name and text (a probe changes only its own file), so a rule's many probes pay for their own checking, never the parse
  host.getSourceFile = (n, l, ...r) => {
    const text = virt.get(n), key = `${n}\0${typeof l === 'object' ? l.languageVersion : l}\0${text ?? ''}`;
    let sf = PARSED.get(key);
    if (!sf) { sf = text !== undefined ? ts.createSourceFile(n, text, l, true, ts.ScriptKind.TS) : getSF(n, l, ...r); if (sf) PARSED.set(key, sf); }
    return sf;
  };
  const fe = host.fileExists.bind(host), rf = host.readFile.bind(host);
  host.fileExists = (n) => virt.has(n) || (!n.startsWith(SRCDIR) && fe(n));
  host.readFile = (n) => virt.get(n) ?? rf(n);
  // the last run's program hands this one every file it can reuse unchanged
  const program = (last = ts.createProgram([...virt.keys()], options, host, last));
  const checker = program.getTypeChecker();
  const ours = (sf: ts.SourceFile) => virt.has(sf.fileName);
  const rel = (sf: ts.SourceFile) => relative(SRCDIR, sf.fileName).replace(/\.svelte\.ts$/, (m) => (aria.has(sf.fileName) ? '.svelte' : m));
  const lineOf = (sf: ts.SourceFile, pos: number) => { const o = origin.get(sf.fileName); if (!o) return sf.getLineAndCharacterOfPosition(pos).line + 1; const [v, at] = o.segs.filter(([x]) => x <= pos).at(-1) ?? [0, 0]; return o.src.slice(0, at + pos - v).split('\n').length; };
  const where = (n: ts.Node) => `${rel(n.getSourceFile())}:${lineOf(n.getSourceFile(), n.getStart())}`;
  // every assignment to a symbol, for the variables a site reads
  const assigned = new Map<ts.Symbol, ts.Expression[]>();
  // a shorthand property ({ to }) reads the variable it names, never the property it makes
  const symOf = (n: ts.Node) => { let s = ts.isShorthandPropertyAssignment(n.parent) && n.parent.name === n ? checker.getShorthandAssignmentValueSymbol(n.parent) : checker.getSymbolAtLocation(n); if (s && s.flags & ts.SymbolFlags.Alias) s = checker.getAliasedSymbol(s); return s; };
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
  // a value a verdict is made of: a flag, words, nothing or a tuple of them (never an object a form reads data from)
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
  const declIn = (n: ts.Node, file: string, name: string) => { let sy = symOf(ts.isCallExpression(n) ? (ts.isPropertyAccessExpression(n.expression) ? n.expression.name : n.expression) : n); if (!sy) return false; return !!sy.declarations?.some((d) => d.getSourceFile().fileName.endsWith(file) && (d as ts.NamedDeclaration).name?.getText() === name); };
  const isFieldCheck = (e: ts.Expression) => { const t = checker.getTypeAtLocation(e); return !!(t.getSymbol() ?? t.aliasSymbol)?.declarations?.some((d) => d.getSourceFile().fileName.endsWith('kit/fieldCheck.svelte.ts') && ts.isClassDeclaration(d) && d.name?.text === 'FieldCheck'); };
  // the validator itself (kit/fieldCheck.svelte.ts, kit/validation.ts): the mechanism every verdict goes through
  const MECH = ['kit/fieldCheck.svelte.ts', 'kit/validation.ts'];
  // the one refusal renderer (data/refusal.ts, SchemaForm's plainRefusal): it words a refusal it is handed, never judges one
  const isRenderer = (n: ts.CallExpression) => { const sy = symOf(ts.isPropertyAccessExpression(n.expression) ? n.expression.name : n.expression); return !!sy?.declarations?.some((d) => d.getSourceFile().fileName.endsWith('data/refusal.ts') || (d.getSourceFile().fileName.endsWith('kit/SchemaForm.svelte.ts') && (d as ts.NamedDeclaration).name?.getText() === 'plainRefusal')); };
  const follow = (root: ts.Node, from: string) => {
    const into = (s: ts.Symbol | undefined) => {
      for (const d of s?.declarations ?? []) {
        if (!ours(d.getSourceFile()) || seen.has(d) || MECH.some((m) => d.getSourceFile().fileName.endsWith(m))) continue;
        seen.add(d);
        if ((ts.isVariableDeclaration(d) || ts.isPropertyAssignment(d) || ts.isBindingElement(d) || ts.isPropertyDeclaration(d)) && d.initializer) go(d.initializer);
        else if ((ts.isFunctionDeclaration(d) || ts.isMethodDeclaration(d) || ts.isGetAccessorDeclaration(d)) && d.body) go(d.body);
        else if (ts.isParameter(d) && ts.isIdentifier(d.name)) { const fn = d.parent, i = fn.parameters.indexOf(d); for (const c of calls.get(fn) ?? []) { const a = c.arguments[i]; if (a && ts.isIdentifier(a)) into(symOf(a)); if (a) go(a); } }
        for (const r of assigned.get(s!) ?? []) go(r);
      }
    };
    const go = (n: ts.Node): void => {
      if (ts.isTypeNode(n) || ts.isTypeAliasDeclaration(n) || ts.isInterfaceDeclaration(n)) return;
      // a FieldCheck is the server's verdict: its job (the call to the server) is never a rule of the form
      if (ts.isNewExpression(n) && isFieldCheck(n)) return;
      // a rule tuple's verdict is its failing slot: its field and its words are no verdict
      if (isRule(n)) { go(n.elements[1]); return; }
      const hit = (what: string) => { const at = where(n); if (!hits.has(at)) hits.set(at, { at, what, from }); };
      if (ts.isRegularExpressionLiteral(n) && !rewrites(n)) hit(n.getText());
      else if (ts.isNewExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'RegExp' && !rewrites(n)) hit('new RegExp');
      else if (ts.isBinaryExpression(n) && REL.has(n.operatorToken.kind) && bound(n)) hit(n.getText().slice(0, 80));
      if (ts.isCallExpression(n) && isRenderer(n)) { for (const a of n.arguments) go(a); return; }
      if (ts.isIdentifier(n) && callee(n)) into(symOf(n));
      else if (ts.isPropertyAccessExpression(n) && callee(n)) into(symOf(n.name));
      else if (ts.isPropertyAccessExpression(n) && !callee(n) && !isArg(n) && !compared(n) && n.name.text !== 'length' && verdictLike(checker.getTypeAtLocation(n))) { let o: ts.Expression = n; while (ts.isPropertyAccessExpression(o)) o = o.expression; if (ts.isIdentifier(o)) into(symOf(o)); }
      else if (ts.isIdentifier(n) && !isArg(n) && !compared(n) && !ts.isPropertyAccessExpression(n.parent) && !(ts.isPropertyAssignment(n.parent) && n.parent.name === n) && verdictLike(checker.getTypeAtLocation(n))) into(symOf(n));
      ts.forEachChild(n, go);
    };
    go(root);
  };
  // ── a finding built on the client (R15-fields, third and fourth adversarial reviews): every finding, check, verdict and
  // refusal a person reads is the server's, so none is made here. Known by role (shape and type), never by a name:
  // - an object literal that carries a code the refusal catalog holds (pkg/refusal, pinned in its testdata/codes.txt),
  //   whatever else it holds ({code, why}, {code, message}, {v, code, why});
  // - an object literal with a server code word (it starts with a capital, never a step's lowercase key) and words a person
  //   reads under any key (text, why, message, ...);
  // - an object literal with a verdict word (pass, blocked, unknown, ok, err) beside a code: a verdict made here, with the
  //   code an agent would get ({v, code, why});
  // - a tuple with a catalog code, or a code word the tuple's type names code (EdErr's) beside words;
  // - a cast to the served Finding (data/served.ts) anywhere but data/served.ts, and a Finding made by fromServer of
  //   anything not traced to a served answer (an object or a list built here, under any name, at any depth).
  const CODE_WORD = /^[A-Z][A-Za-z0-9_]+$/;
  // the refusal catalog's codes (pkg/refusal, pinned append-only in its testdata/codes.txt)
  const CATALOG = new Set(readFileSync(join(SRCDIR, '..', '..', '..', 'refusal', 'testdata', 'codes.txt'), 'utf8').split('\n').filter(Boolean));
  const VERDICT_WORDS = new Set(['pass', 'blocked', 'unknown', 'ok', 'err']);
  const lit = (e?: ts.Expression): e is ts.StringLiteral | ts.NoSubstitutionTemplateLiteral => !!e && (ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e));
  const codeLit = (e?: ts.Expression) => lit(e) && CODE_WORD.test(e.text);
  // a literal in any branch of a choice (v ? 'pass' : 'blocked'); with defaults, a fallback too (r.code ?? 'Refused'): a code
  // made here when the server's is missing, while a served word's display default (x.severity ?? 'unknown') is no verdict
  const branches = (e: ts.Expression | undefined, f: (x: ts.Expression) => boolean, defaults: boolean): boolean => {
    if (!e) return false;
    const x = bare(e);
    if (ts.isConditionalExpression(x)) return branches(x.whenTrue, f, defaults) || branches(x.whenFalse, f, defaults);
    if (defaults && ts.isBinaryExpression(x) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken, ts.SyntaxKind.AmpersandAmpersandToken].includes(x.operatorToken.kind)) return branches(x.left, f, defaults) || branches(x.right, f, defaults);
    return f(x);
  };
  const catalogLit = (e?: ts.Expression) => branches(e, (x) => lit(x) && CATALOG.has(x.text), true);
  const verdictLit = (e?: ts.Expression) => branches(e, (x) => lit(x) && VERDICT_WORDS.has(x.text), false);
  // words a person reads: a sentence (it holds a space) or one composed here, in any branch of a choice; never a second code
  const wordsLit = (e?: ts.Expression): boolean => {
    if (!e) return false;
    const x = bare(e);
    if (ts.isConditionalExpression(x)) return wordsLit(x.whenTrue) || wordsLit(x.whenFalse);
    if (ts.isBinaryExpression(x) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken, ts.SyntaxKind.AmpersandAmpersandToken].includes(x.operatorToken.kind)) return wordsLit(x.left) || wordsLit(x.right);
    return (ts.isStringLiteralLike(x) && /\s/.test(x.text)) || ts.isTemplateExpression(x);
  };
  const fallbackCode = (e: ts.Expression): boolean => {
    const x = bare(e);
    // a choice whose one branch is a code word and the other a served value (rest.length ? code : 'Rejected') defaults it too
    if (ts.isConditionalExpression(x)) return fallbackCode(x.whenTrue) || fallbackCode(x.whenFalse) || [[x.whenTrue, x.whenFalse], [x.whenFalse, x.whenTrue]].some(([a, b]) => codeLit(bare(a)) && !ts.isStringLiteralLike(bare(b)));
    return ts.isBinaryExpression(x) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(x.operatorToken.kind) && (codeLit(bare(x.right)) || fallbackCode(x.right));
  };
  const findingLit = (n: ts.Node): boolean => {
    if (ts.isObjectLiteralExpression(n)) {
      const props = n.properties.filter((p): p is ts.PropertyAssignment => ts.isPropertyAssignment(p));
      const key = (p: ts.PropertyAssignment) => (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name) ? p.name.text : '');
      const code = props.find((p) => key(p) === 'code');
      const words = props.some((p) => p !== code && wordsLit(p.initializer)) || n.properties.some((p) => ts.isShorthandPropertyAssignment(p) && p.name.text === 'text');
      if (props.some((p) => catalogLit(p.initializer))) return true;
      if (codeLit(code?.initializer) && words) return true;
      // a code word written here beside a message of any value (r.note, messageOf(e)): a refusal the client made (R15-fields)
      if (codeLit(code?.initializer) && props.some((p) => p !== code && key(p) === 'message')) return true;
      // a code made here when the served one is missing (r.code ?? 'NoPlan', bad.code || 'Unknown'): the server always sends
      // the code it means, so a fallback code word is the client inventing one, catalog or not (R15-fields)
      if (code && fallbackCode(code.initializer)) return true;
      return props.some((p) => verdictLit(p.initializer)) && !!code;
    }
    if (!ts.isArrayLiteralExpression(n) || n.elements.length < 2) return false;
    // a pair is a refusal when its code is one the refusal catalog holds, or its type names the slot code (EdErr's)
    const labelled = () => { const t = checker.getContextualType(n); const tt = t && checker.isTupleType(t) ? ((t as ts.TypeReference).target as ts.TupleType) : undefined; const d = tt?.labeledElementDeclarations?.[0]; return !!d && ts.isNamedTupleMember(d) && d.name.text === 'code'; };
    // a list of codes alone names codes, never a refusal
    return (n.elements.some((e) => catalogLit(e)) && n.elements.some((e) => !codeLit(e))) || (codeLit(n.elements[0]) && n.elements.some((e) => wordsLit(e)) && labelled());
  };
  const isServedFinding = (t: ts.Type): boolean => (t.isUnion() ? t.types.some(isServedFinding) : !!(t.aliasSymbol ?? t.getSymbol())?.declarations?.some((d) => d.getSourceFile().fileName.endsWith('data/served.ts') && ts.isTypeAliasDeclaration(d) && d.name.text === 'Finding'))
    || (checker.isArrayType(t) && (checker.getTypeArguments(t as ts.TypeReference) ?? []).some(isServedFinding));
  const bare = (e: ts.Expression): ts.Expression => (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isNonNullExpression(e) || ts.isAwaitExpression(e) ? bare(e.expression) : e);
  // (G2) served: whether a value is traced to a served answer (a lib/api.ts operation's answer, or a part of one), following
  // every name to its declaration, every parameter to the arguments its calls hand it (a callback's to the list it walks),
  // every call to what it returns and every property read into the object it reads (path: the properties still to read).
  // Built here (an object or a list literal, a literal) is no served answer; nothing (null, undefined, []) is. Where the
  // program shows no source (a component prop, a parameter no call reaches) the declared type decides: a type the server's
  // schema declares (lib/generated/schema.ts, lib/api.ts).
  const fromSchema = (t: ts.Type): boolean => (t.isUnion() ? t.types.filter((x) => !(x.flags & (ts.TypeFlags.Null | ts.TypeFlags.Undefined))).every(fromSchema) : checker.isArrayType(t) ? (checker.getTypeArguments(t as ts.TypeReference) ?? []).every(fromSchema) : !!(t.aliasSymbol ?? t.getSymbol())?.declarations?.some((d) => /lib\/(generated\/schema|api)\.ts$/.test(d.getSourceFile().fileName)));
  // the type a path reads out of a value of type t (an element of a list, a property), for the type that decides at a dead end
  const typeAt = (t: ts.Type, path: string[], at: ts.Node): ts.Type | undefined => {
    let x: ts.Type | undefined = t;
    for (const k of path) {
      if (!x) return undefined;
      x = checker.getNonNullableType(x);
      if (k === '[]') x = checker.getIndexTypeOfType(x, ts.IndexKind.Number) ?? (x.isUnion() ? undefined : undefined);
      else { const sy = checker.getPropertyOfType(x, k); x = sy ? checker.getTypeOfSymbolAtLocation(sy, at) : undefined; }
    }
    return x;
  };
  const decides = (t: ts.Type, path: string[], at: ts.Node) => { const x = typeAt(t, path, at); return !!x && fromSchema(checker.getNonNullableType(x)); };
  // every assignment to a property (s.plans = ...), by the property's symbol
  const setProp = new Map<ts.Symbol, ts.Expression[]>();
  for (const sf of program.getSourceFiles().filter(ours)) {
    const v = (n: ts.Node) => { if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isPropertyAccessExpression(n.left)) { const sy = checker.getSymbolAtLocation(n.left.name); if (sy) setProp.set(sy, [...(setProp.get(sy) ?? []), n.right]); } ts.forEachChild(n, v); };
    v(sf);
  }
  const WALKS = new Set(['map', 'flatMap', 'filter', 'find', 'findLast', 'forEach', 'some', 'every']);
  const PARTS = new Set(['filter', 'find', 'findLast', 'at', 'slice', 'flat', 'concat', 'toSorted', 'toReversed', 'reverse', 'sort']);
  const tracing = new Set<string>();
  const served = (e0: ts.Expression, path: string[] = []): boolean => {
    const e = bare(e0);
    const id = `${e.getSourceFile().fileName}:${e.getStart()}:${e.getEnd()}:${path.join('.')}`;
    if (tracing.has(id)) return true; // a cycle adds nothing built here
    tracing.add(id);
    try {
      if (e.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(e) && e.text === 'undefined') || (ts.isArrayLiteralExpression(e) && !e.elements.length)) return true;
      if (ts.isConditionalExpression(e)) return served(e.whenTrue, path) && served(e.whenFalse, path);
      if (ts.isBinaryExpression(e) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(e.operatorToken.kind)) return served(e.left, path) && served(e.right, path);
      if (ts.isObjectLiteralExpression(e)) {
        if (!path.length) return false;
        for (const p of e.properties) {
          // a property, and every later assignment to it (s.plans = ...)
          if (ts.isPropertyAssignment(p) && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) && p.name.text === path[0]) { const sy = checker.getSymbolAtLocation(p.name); return served(p.initializer, path.slice(1)) && (setProp.get(sy!) ?? []).every((r) => served(r, path.slice(1))); }
          if ((ts.isGetAccessorDeclaration(p) || ts.isMethodDeclaration(p)) && p.name.getText() === path[0]) return returns(p, path.slice(1));
          if (ts.isShorthandPropertyAssignment(p) && p.name.text === path[0]) { const d = checker.getShorthandAssignmentValueSymbol(p)?.valueDeclaration; return !!d && servedDecl(d, path.slice(1)); }
        }
        const spreads = e.properties.filter(ts.isSpreadAssignment);
        return spreads.length > 0 && spreads.every((p) => served(p.expression, path));
      }
      if (ts.isArrayLiteralExpression(e)) return path.length > 0 && e.elements.every((x) => served(ts.isSpreadElement(x) ? x.expression : x, ts.isSpreadElement(x) ? path : path.slice(1)));
      if (ts.isPropertyAccessExpression(e)) return served(e.expression, [e.name.text, ...path]);
      if (ts.isElementAccessExpression(e)) return served(e.expression, ['[]', ...path]);
      if (ts.isCallExpression(e)) {
        const callee = e.expression;
        const decls = symOf(ts.isPropertyAccessExpression(callee) ? callee.name : callee)?.declarations ?? [];
        if (decls.some((d) => /lib\/api\.ts$/.test(d.getSourceFile().fileName))) return true;
        if (ts.isPropertyAccessExpression(callee) && callee.name.text === 'then' && e.arguments[0] && ts.isFunctionLike(e.arguments[0])) return returns(e.arguments[0] as ts.SignatureDeclaration, path);
        if (ts.isPropertyAccessExpression(callee) && PARTS.has(callee.name.text)) return served(callee.expression, path);
        // an element of map's answer is what its callback returns; an element of flatMap's, an element of what it returns
        if (ts.isPropertyAccessExpression(callee) && callee.name.text === 'map' && e.arguments[0] && ts.isFunctionLike(e.arguments[0])) return returns(e.arguments[0] as ts.SignatureDeclaration, path[0] === '[]' ? path.slice(1) : path);
        if (ts.isPropertyAccessExpression(callee) && callee.name.text === 'flatMap' && e.arguments[0] && ts.isFunctionLike(e.arguments[0])) return returns(e.arguments[0] as ts.SignatureDeclaration, path);
        const fn = decls.map((d) => (ts.isVariableDeclaration(d) && d.initializer && ts.isFunctionLike(d.initializer) ? d.initializer : d)).find((d) => ts.isFunctionLike(d) && ours(d.getSourceFile()) && (d as ts.FunctionLikeDeclaration).body);
        if (fn) return returns(fn as ts.SignatureDeclaration, path);
        return decides(checker.getTypeAtLocation(e0), path, e0);
      }
      if (ts.isIdentifier(e)) { const d = symOf(e)?.valueDeclaration ?? symOf(e)?.declarations?.[0]; return !!d && servedDecl(d, path, e0); }
      return false;
    } finally { tracing.delete(id); }
  };
  // what a function returns, every return of it (an expression body is its one return)
  const returns = (fn: ts.SignatureDeclaration, path: string[]): boolean => {
    const body = (fn as ts.FunctionLikeDeclaration).body;
    if (!body) return false;
    if (!ts.isBlock(body)) return served(body, path);
    const rs: ts.Expression[] = [];
    const v = (n: ts.Node) => { if (ts.isFunctionLike(n) && n !== fn) return; if (ts.isReturnStatement(n) && n.expression) rs.push(n.expression); ts.forEachChild(n, v); };
    v(body);
    return rs.length > 0 && rs.every((r) => served(r, path));
  };
  const servedDecl = (d: ts.Declaration, path: string[], at?: ts.Expression): boolean => {
    if (!ours(d.getSourceFile())) return decides(checker.getTypeAtLocation((d as ts.NamedDeclaration).name ?? d), path, d);
    if (ts.isVariableDeclaration(d) && d.initializer && !(ts.isCallExpression(d.initializer) && ts.isIdentifier(d.initializer.expression) && RUNES.has(d.initializer.expression.text) && !d.initializer.arguments.length)) {
      const init = ts.isCallExpression(d.initializer) && ts.isIdentifier(d.initializer.expression) && RUNES.has(d.initializer.expression.text) ? d.initializer.arguments[0] : d.initializer;
      const sy = checker.getSymbolAtLocation(d.name);
      return served(init, path) && (assigned.get(sy!) ?? []).every((r) => served(r, path));
    }
    if (ts.isVariableDeclaration(d) && ts.isForOfStatement(d.parent.parent)) return served(d.parent.parent.expression, ['[]', ...path]);
    if (ts.isBindingElement(d)) {
      const key = d.propertyName ? d.propertyName.getText() : d.name.getText();
      const parent = d.parent.parent;
      if (ts.isVariableDeclaration(parent) && parent.initializer && !(ts.isCallExpression(parent.initializer) && ts.isIdentifier(parent.initializer.expression) && RUNES.has(parent.initializer.expression.text))) return served(parent.initializer, [key, ...path]);
      if (ts.isParameter(parent)) return servedParam(parent, [key, ...path], d);
      return decides(checker.getTypeAtLocation(d), path, d);
    }
    if (ts.isParameter(d)) return servedParam(d, path, d);
    return at ? decides(checker.getTypeAtLocation(at), path, at) : false;
  };
  const servedParam = (p: ts.ParameterDeclaration, path: string[], typed: ts.Node): boolean => {
    const fn = p.parent, i = fn.parameters.indexOf(p);
    // a callback's parameter is an element of the list it walks
    if (ts.isCallExpression(fn.parent) && fn.parent.arguments.includes(fn as ts.Expression) && ts.isPropertyAccessExpression(fn.parent.expression) && (WALKS.has(fn.parent.expression.name.text) || fn.parent.expression.name.text === 'then')) return fn.parent.expression.name.text === 'then' ? served(fn.parent.expression.expression, path) : i === 0 ? served(fn.parent.expression.expression, ['[]', ...path]) : true;
    const cs = calls.get(fn) ?? [];
    if (cs.length) return cs.every((c) => !c.arguments[i] || served(c.arguments[i], path));
    return decides(checker.getTypeAtLocation(typed), path, typed);
  };
  const findings = new Map<string, Hit>();
  const found = (n: ts.Node, what: string) => { const at = where(n); if (!findings.has(at)) findings.set(at, { at, what: `${what}: ${n.getText().slice(0, 90)}`, from: at }); };
  for (const sf of program.getSourceFiles().filter(ours)) {
    if (sf.fileName.endsWith('data/served.ts')) continue;
    const v = (n: ts.Node) => {
      if (findingLit(n)) found(n, 'a finding built here');
      if ((ts.isAsExpression(n) || ts.isTypeAssertionExpression(n)) && isServedFinding(checker.getTypeFromTypeNode(n.type))) found(n, 'a cast to the served Finding');
      if (ts.isCallExpression(n) && declIn(n, 'data/served.ts', 'fromServer') && n.arguments[0] && !served(n.arguments[0])) found(n, 'a Finding made of words written here');
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  let sites = 0;
  const site = (n: ts.Node) => { sites++; follow(n, where(n)); };
  for (const sf of program.getSourceFiles().filter(ours)) {
    const marks = aria.get(sf.fileName) ?? [];
    const v = (n: ts.Node) => {
      // the failing slot of a rule tuple
      if (isRule(n)) site(n.elements[1]);
      // an aria-invalid expression, or what is drawn as a refusal
      if (marks.some((m) => m.start === n.getStart() && ts.isExpression(n) && m.end === n.getEnd())) site(n);
      else if ((drawn.get(sf.fileName) ?? []).some((m) => m.start === n.getStart() && ts.isExpression(n) && m.end === n.getEnd())) site(n);
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  // ── provenance (R15-forms, adversarial review): every field's verdict comes from the one validator. A verdict site (an
  // aria-invalid, a use:form result, every validation()/formResult() a module builds) is allowed only when it is made of:
  // a FieldCheck (its result, rules, invalid, of, at), a validation()/formResult() whose every rule is the presence-only
  // required() or a spread of a FieldCheck's rules, a fieldResult() of a FieldCheck's refusals, or nothing (null, an empty
  // validation). The producers are known by declaration (kit/fieldCheck.svelte.ts, kit/validation.ts), never by a
  // variable's or a component's name; anything else (equality, includes, some, a taken or overlap helper, a hand tuple)
  // is unproven.
  const unproven = new Map<string, Hit>();
  const formFiles = new Set<string>();
  const strip = (e: ts.Expression): ts.Expression => (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isNonNullExpression(e) || ts.isSatisfiesExpression(e) ? strip(e.expression) : e);
  const nothing = (e: ts.Expression) => e.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(e) && e.text === 'undefined');
  // a FieldCheck's own answer, or a part of it: a property, an index, or its own narrowing to one field (at, of, invalid).
  // Any other call on it is unproven (H1, H2): one that makes new values (map, flatMap, concat) can carry a verdict of the
  // form's own, and one that drops values (filter, find, slice) can drop a refusal, so something unchecked reads ready
  const NARROWS = new Set(['at', 'of', 'invalid']);
  const fromFieldCheck = (e: ts.Expression): boolean => {
    let x = strip(e);
    while (ts.isCallExpression(x) || ts.isPropertyAccessExpression(x) || ts.isElementAccessExpression(x)) {
      if (ts.isCallExpression(x) && !(ts.isPropertyAccessExpression(x.expression) && NARROWS.has(x.expression.name.text))) return false;
      if (ts.isCallExpression(x)) x = strip(x.expression);
      if (isFieldCheck((x as ts.PropertyAccessExpression | ts.ElementAccessExpression).expression)) return true;
      x = strip((x as ts.PropertyAccessExpression | ts.ElementAccessExpression).expression);
    }
    return isFieldCheck(x);
  };
  const seenV = new Set<ts.Node>();
  // a rule list: each element required() or a spread of a FieldCheck's rules
  const isRequired = (e: ts.Node) => ts.isCallExpression(e) && declIn(e, 'kit/validation.ts', 'required');
  // required() is presence of a value a person gives (survivor 3): its value is that value as held (a name, a property,
  // an element, either of two), never one made here (a flag turned into words, a comparison, a literal), which would hide
  // a verdict of the form's own behind the presence rule
  const given = (e0: ts.Expression): boolean => { const e = strip(e0); return ts.isIdentifier(e) || ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e) || (ts.isBinaryExpression(e) && (e.operatorToken.kind === ts.SyntaxKind.BarBarToken || e.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken) && given(e.left) && given(e.right)); };
  const presence = (e: ts.Node) => isRequired(e) && !!(e as ts.CallExpression).arguments[1] && given((e as ts.CallExpression).arguments[1]);
  // X.map(cb) whose callback is one required() call: presence of each of a list of fields
  const mapsRequired = (e: ts.Expression) => { const x = strip(e); if (!ts.isCallExpression(x) || !ts.isPropertyAccessExpression(x.expression) || x.expression.name.text !== 'map') return false; const cb = x.arguments[0]; return !!cb && ts.isArrowFunction(cb) && !ts.isBlock(cb.body) && presence(strip(cb.body)); };
  // a rule list read from a declaration (a local list, or a local function's returned list): the list it is
  const listOf = (e: ts.Expression): ts.Expression | undefined => { const x = strip(e), id = ts.isCallExpression(x) ? x.expression : x; if (!ts.isIdentifier(id)) return undefined; for (const d of symOf(id)?.declarations ?? []) { if (!ours(d.getSourceFile()) || !ts.isVariableDeclaration(d) || !d.initializer || inList.has(d)) continue; const init = strip(d.initializer); if (ts.isArrowFunction(init) && ts.isCallExpression(x)) return ts.isBlock(init.body) ? undefined : init.body; if (!ts.isCallExpression(x)) return init; } return undefined; };
  // the lists being read now, so a list that spreads itself ends
  const inList = new Set<ts.Node>();
  const rulesOk = (arr: ts.Expression, bad: (n: ts.Node) => void): void => {
    const a = strip(arr);
    const sub = (l: ts.Expression, at: ts.Node) => { let d: ts.Node = l; while (!ts.isVariableDeclaration(d)) d = d.parent; inList.add(d); let ok = true; rulesOk(l, () => (ok = false)); inList.delete(d); if (!ok) bad(at); };
    if (!ts.isArrayLiteralExpression(a)) { const l = listOf(a); if (l) sub(l, a); else bad(a); return; }
    for (const el of a.elements) {
      if (ts.isSpreadElement(el)) { if (fromFieldCheck(el.expression) || mapsRequired(el.expression)) continue; const l = listOf(el.expression); if (l) sub(l, el); else bad(el); continue; }
      if (presence(el)) continue;
      bad(el);
    }
  };
  const validationOk = (e0: ts.Expression, bad: (n: ts.Node) => void): void => {
    const e = strip(e0);
    if (nothing(e) || fromFieldCheck(e)) return;
    if (ts.isConditionalExpression(e)) { validationOk(e.whenTrue, bad); validationOk(e.whenFalse, bad); return; }
    if (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken) { validationOk(e.left, bad); validationOk(e.right, bad); return; }
    if (ts.isCallExpression(e) && (ts.isIdentifier(e.expression) && RUNES.has(e.expression.text))) { if (e.arguments[0]) validationOk(e.arguments[0], bad); return; }
    if (ts.isCallExpression(e) && (declIn(e, 'kit/validation.ts', 'validation') || declIn(e, 'kit/validation.ts', 'formResult'))) { if (e.arguments[0]) rulesOk(e.arguments[0], bad); else bad(e); return; }
    if (ts.isCallExpression(e) && declIn(e, 'kit/fieldCheck.svelte.ts', 'fieldResult')) { if (!e.arguments[1] || !planAnswer(e.arguments[1])) bad(e); return; }
    // a value read from a declaration: its initializer is the verdict (a local function: what it returns)
    const id = ts.isCallExpression(e) ? e.expression : e;
    if (ts.isIdentifier(id)) {
      for (const d of symOf(id)?.declarations ?? []) {
        if (!ours(d.getSourceFile()) || seenV.has(d)) { if (seenV.has(d)) return; continue; }
        seenV.add(d);
        const init = ts.isVariableDeclaration(d) ? d.initializer : undefined;
        if (init && ts.isArrowFunction(init) && ts.isCallExpression(e)) { if (ts.isBlock(init.body)) bad(e); else validationOk(init.body, bad); return; }
        if (init) { validationOk(init, bad); return; }
      }
    }
    bad(e);
  };
  // the plan flows a submit plans with (createBlockFlow, the declaration flow over it, and the signature flow, whose only
  // refusal is the write's): what they answer is the plan's
  const isPlanSource = (n: ts.Expression) => ts.isCallExpression(n) && (declIn(n, 'data/blockFlow.svelte.ts', 'createBlockFlow') || declIn(n, 'data/flows/declareFlow.svelte.ts', 'createDeclareFlow') || declIn(n, 'data/flows/signFlow.svelte.ts', 'createSignFlow'));
  const inPlan = new Set<ts.Node>();
  // the argument a followed call hands each parameter of the function it calls
  const handedTo = new Map<ts.Node, ts.Expression>();
  // planAnswer (R15-forms, H1): a value made only of the server's answer: a FieldCheck's, the plan flow's, a validation
  // result whose every rule is proven, or nothing; read by property, index or its own narrowing (at, of, invalid), chosen
  // between (a ? b : c, a || b, a ?? b, a && b) or worded by the one refusal renderer. A call that makes or drops values
  // (map, concat, filter, find, slice) and any words written here are no answer of the server.
  const planAnswer = (e0: ts.Expression): boolean => {
    const e = strip(e0);
    if (nothing(e) || fromFieldCheck(e) || isPlanSource(e)) return true;
    // no words: an empty string, or one of spaces and punctuation that joins words drawn beside it
    if ((ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e)) && !/\p{L}/u.test(e.text)) return true;
    if (e.kind === ts.SyntaxKind.FalseKeyword) return true;
    if (ts.isArrayLiteralExpression(e)) return e.elements.every((el) => planAnswer(ts.isSpreadElement(el) ? el.expression : el));
    if (ts.isConditionalExpression(e)) return planAnswer(e.whenTrue) && planAnswer(e.whenFalse);
    if (ts.isBinaryExpression(e) && (e.operatorToken.kind === ts.SyntaxKind.BarBarToken || e.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken)) return planAnswer(e.left) && planAnswer(e.right);
    if (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken) return planAnswer(e.right);
    if (ts.isCallExpression(e)) {
      if (ts.isIdentifier(e.expression) && RUNES.has(e.expression.text)) return !!e.arguments[0] && planAnswer(e.arguments[0]);
      if (ts.isPropertyAccessExpression(e.expression) && ts.isIdentifier(e.expression.expression) && RUNES.has(e.expression.expression.text)) return !!e.arguments[0] && planAnswer(e.arguments[0]);
      if (declIn(e, 'kit/validation.ts', 'validation') || declIn(e, 'kit/validation.ts', 'formResult')) { let ok = !!e.arguments[0]; if (e.arguments[0]) rulesOk(e.arguments[0], () => (ok = false)); return ok; }
      if (declIn(e, 'kit/fieldCheck.svelte.ts', 'fieldResult')) return !!e.arguments[1] && planAnswer(e.arguments[1]);
      // the one refusal renderer, and the validator's own helpers (shown, unchecked): they word or time the answer handed in
      if (isRenderer(e) || (ts.isIdentifier(e.expression) && MECH.some((m) => (symOf(e.expression)?.declarations ?? []).some((d) => d.getSourceFile().fileName.endsWith(m))))) return !!e.arguments[0] && planAnswer(e.arguments[0]);
      if (ts.isPropertyAccessExpression(e.expression) && NARROWS.has(e.expression.name.text)) return planAnswer(e.expression.expression);
      // a local function: what it returns, when it returns one expression, each parameter the argument this call hands it
      if (ts.isIdentifier(e.expression)) return (symOf(e.expression)?.declarations ?? []).some((d) => {
        const init = ts.isVariableDeclaration(d) ? d.initializer && strip(d.initializer) : undefined;
        if (!init || !ts.isArrowFunction(init) || ts.isBlock(init.body) || inPlan.has(d)) return false;
        inPlan.add(d); init.parameters.forEach((p, i) => { const a = e.arguments[i]; if (a) handedTo.set(p, a); else handedTo.delete(p); });
        const ok = planAnswer(init.body); inPlan.delete(d); return ok;
      });
      return false;
    }
    if (ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e)) return planAnswer(e.expression);
    if (!ts.isIdentifier(e)) return false;
    const sym = symOf(e), ds = (sym?.declarations ?? []).filter((d) => ours(d.getSourceFile()));
    if (!ds.length) return false;
    return ds.every((d) => {
      if (handedTo.has(d)) return planAnswer(handedTo.get(d)!);
      if (inPlan.has(d)) return true;
      inPlan.add(d);
      const init = ts.isVariableDeclaration(d) ? d.initializer : undefined;
      const ok = !!init && planAnswer(init) && (assigned.get(sym!) ?? []).every(planAnswer);
      inPlan.delete(d);
      return ok;
    });
  };
  for (const sf of program.getSourceFiles().filter(ours)) {
    if (MECH.some((m) => sf.fileName.endsWith(m))) continue;
    const marks = aria.get(sf.fileName) ?? [], fmarks = useForm.get(sf.fileName) ?? [];
    const isMark = (n: ts.Node, ms: { start: number; end: number }[]) => ts.isExpression(n) && ms.some((m) => m.start === n.getStart() && m.end === n.getEnd());
    const v = (n: ts.Node) => {
      const flag = (at: ts.Node) => { const w = where(at), key = `${sf.fileName}:${at.getStart()}`; if (!unproven.has(key)) unproven.set(key, { at: w, what: at.getText().slice(0, 90), from: where(n) }); };
      if (isMark(n, marks)) {
        formFiles.add(rel(sf));
        const e = strip(n as ts.Expression);
        // aria-invalid: X.invalid(...), X the one validator or a proven validation result
        if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && e.expression.name.text === 'invalid') validationOk(ts.isPropertyAccessExpression(e.expression) ? e.expression.expression : e, flag);
        else flag(e);
      } else if (isMark(n, fmarks)) { formFiles.add(rel(sf)); validationOk(n as ts.Expression, flag); }
      else if (ts.isCallExpression(n) && (declIn(n, 'kit/validation.ts', 'validation') || declIn(n, 'kit/validation.ts', 'formResult'))) { formFiles.add(rel(sf)); if (n.arguments[0]) rulesOk(n.arguments[0], flag); }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  // ── a verdict handed to a child (R15-forms, adversarial review): a prop the child turns into a verdict (what a FieldCheck's
  // job resolves with, the refusals of a fieldResult(), a rule of a validation()/formResult() other than required(), what an
  // aria-invalid reads, never the field it names) carries one, whatever it is called. What a parent hands such a prop is a
  // verdict site: it is proven when it is a FieldCheck's answer, a plan's answer (what the block flow the submit plans with,
  // createBlockFlow, answers) or nothing. A value handed to a call is data and is not followed (the callee judges it), and a
  // FieldCheck is itself the verdict, so neither is read past.
  const isNewFieldCheck = (n: ts.Node) => ts.isNewExpression(n) && isFieldCheck(n);
  // the props a component declares ($props() destructured), by the symbol each binds
  const propsOf = (sf: ts.SourceFile) => {
    const out = new Map<ts.Symbol, string>();
    const v = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n) && n.initializer && ts.isCallExpression(n.initializer) && ts.isIdentifier(n.initializer.expression) && n.initializer.expression.text === '$props' && ts.isObjectBindingPattern(n.name)) {
        for (const el of n.name.elements) { const s = symOf(el.name); if (s) out.set(s, (el.propertyName ?? el.name).getText()); }
      }
      ts.forEachChild(n, v);
    };
    v(sf);
    return out;
  };
  // the props whose value reaches one of the component's verdicts
  const verdictProps = new Map<string, Set<string>>();
  const carried = (sf: ts.SourceFile): Set<string> => {
    const have = verdictProps.get(sf.fileName);
    if (have) return have;
    const found = new Set<string>();
    verdictProps.set(sf.fileName, found);
    const props = propsOf(sf);
    if (!props.size) return found;
    const reachSeen = new Set<ts.Node>();
    const reach = (n: ts.Node): void => {
      if (isNewFieldCheck(n)) return; // a FieldCheck is the verdict itself
      if (ts.isIdentifier(n) && !(ts.isPropertyAccessExpression(n.parent) && n.parent.name === n)) {
        const s = symOf(n);
        if (s && props.has(s)) found.add(props.get(s)!);
        for (const d of s?.declarations ?? []) {
          if (!ours(d.getSourceFile()) || reachSeen.has(d) || props.has(s!)) continue;
          reachSeen.add(d);
          if ((ts.isVariableDeclaration(d) || ts.isBindingElement(d)) && d.initializer) reach(d.initializer);
          else if (ts.isFunctionDeclaration(d) && d.body) reach(d.body);
          for (const r of assigned.get(s!) ?? []) reach(r);
        }
      }
      // a value handed to a call is data (the callee judges it), but untrack() and the runes only read it
      if ((ts.isCallExpression(n) || ts.isNewExpression(n)) && !(ts.isIdentifier(n.expression) && (RUNES.has(n.expression.text) || n.expression.text === 'untrack'))) { reach(n.expression); return; }
      // a choice's condition picks which value is the verdict, and is none itself (a ? b : c, a && b)
      if (ts.isConditionalExpression(n)) { reach(n.whenTrue); reach(n.whenFalse); return; }
      if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken) { reach(n.right); return; }
      ts.forEachChild(n, reach);
    };
    const marks = aria.get(sf.fileName) ?? [];
    const v = (n: ts.Node) => {
      if (isNewFieldCheck(n)) {
        // what the job resolves with: Promise.resolve(x) in it
        const w = (m: ts.Node) => { if (ts.isCallExpression(m) && ts.isPropertyAccessExpression(m.expression) && m.expression.name.text === 'resolve' && ts.isIdentifier(m.expression.expression) && m.expression.expression.text === 'Promise' && m.arguments[0]) reach(m.arguments[0]); ts.forEachChild(m, w); };
        for (const a of (n as ts.NewExpression).arguments ?? []) w(a);
      } else if (ts.isCallExpression(n) && declIn(n, 'kit/fieldCheck.svelte.ts', 'fieldResult') && n.arguments[1]) reach(n.arguments[1]);
      else if (ts.isCallExpression(n) && (declIn(n, 'kit/validation.ts', 'validation') || declIn(n, 'kit/validation.ts', 'formResult')) && n.arguments[0]) {
        const a = strip(n.arguments[0]);
        if (ts.isArrayLiteralExpression(a)) { for (const el of a.elements) if (!isRequired(el)) reach(el); } else reach(a);
      } else if (ts.isExpression(n) && marks.some((m) => m.start === n.getStart() && m.end === n.getEnd())) {
        const e = strip(n);
        reach(ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && e.expression.name.text === 'invalid' ? e.expression.expression : e);
      } else if (ts.isExpression(n) && rmarks.some((m) => m.start === n.getStart() && m.end === n.getEnd())) reach(n); // drawn as a refusal
      // the reason a control is off (offWhy's [blocks, why] rules, what kit/Act shows beside a disabled confirm): its words
      else if (ts.isCallExpression(n) && declIn(n, 'kit/kit.ts', 'offWhy')) { for (const a of n.arguments) { const r = strip(a); if (ts.isArrayLiteralExpression(r) && r.elements[1]) reach(r.elements[1]); } }
      // a value handed to a child that carries it is carried here too
      else if (ts.isExpression(n)) { const m = pm.find((x) => x.start === n.getStart() && x.end === n.getEnd()); const child = m && childOf(sf, m.tag); if (m && child && child !== sf && carried(child).has(m.prop)) reach(n); }
      ts.forEachChild(n, v);
    };
    const rmarks = drawn.get(sf.fileName) ?? [], pm = handed.get(sf.fileName) ?? [];
    v(sf);
    return found;
  };
  // the child component a tag names: the component the parent imports under that name
  const childOf = (sf: ts.SourceFile, tag: string): ts.SourceFile | undefined => {
    for (const st of sf.statements) {
      if (!ts.isImportDeclaration(st) || st.importClause?.name?.text !== tag || !ts.isStringLiteral(st.moduleSpecifier) || !st.moduleSpecifier.text.endsWith('.svelte')) continue;
      return program.getSourceFile(join(sf.fileName.replace(/[^/]+$/, ''), st.moduleSpecifier.text) + '.ts');
    }
    return undefined;
  };
  for (const sf of program.getSourceFiles().filter(ours)) {
    const pm = handed.get(sf.fileName) ?? [];
    if (!pm.length) continue;
    const v = (n: ts.Node) => {
      const m = ts.isExpression(n) ? pm.find((x) => x.start === n.getStart() && x.end === n.getEnd()) : undefined;
      const child = m && childOf(sf, m.tag);
      if (m && child && carried(child).has(m.prop) && !planAnswer(n as ts.Expression)) {
        const key = `${sf.fileName}:${n.getStart()}`;
        if (!unproven.has(key)) unproven.set(key, { at: where(n), what: `${m.tag} ${m.prop}={${n.getText().slice(0, 80)}}`, from: where(n) });
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  // ── a verdict drawn as a refusal (R15-forms, H3): what a field's error line (class ferr, or an element marked data-ferr)
  // draws is a verdict site whatever its shape (a hand error list, a step's mistakes): it is proven when it is the server's
  // answer (planAnswer); one read from a prop is the parent's to prove (the prop is carried, above)
  const rootOf = (e0: ts.Expression): ts.Expression => { let e = strip(e0); for (;;) { if (ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e)) e = strip(e.expression); else if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression)) e = strip(e.expression.expression); else return e; } };
  for (const sf of program.getSourceFiles().filter(ours)) {
    const rmarks = drawn.get(sf.fileName) ?? [];
    if (!rmarks.length) continue;
    const props = propsOf(sf);
    const v = (n: ts.Node) => {
      if (ts.isExpression(n) && rmarks.some((m) => m.start === n.getStart() && m.end === n.getEnd())) {
        const r = rootOf(n), s0 = ts.isIdentifier(r) ? symOf(r) : undefined;
        if (!planAnswer(n) && !(s0 && props.has(s0))) { formFiles.add(rel(sf)); const key = `${sf.fileName}:${n.getStart()}`; if (!unproven.has(key)) unproven.set(key, { at: where(n), what: `drawn as a refusal: ${n.getText().slice(0, 80)}`, from: where(n) }); }
        return;
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  // ── a verdict bound out of a component (R15-forms, H3): a $bindable prop the component sets from something made of a
  // verdict (a FieldCheck, a validation result, a required() rule) and changed on the way (a presence of its own, a flag
  // or words beside it) hands its host a second verdict path beside the check itself. What it binds out is the check's own
  // answer unchanged (planAnswer), or nothing of it; a host that needs the verdict hands the FieldCheck in (check=).
  const reachesVerdict = (root: ts.Node): boolean => {
    const seenR = new Set<ts.Node>();
    const go = (n: ts.Node): boolean => {
      if (isNewFieldCheck(n)) return true;
      if (ts.isCallExpression(n) && (declIn(n, 'kit/validation.ts', 'validation') || declIn(n, 'kit/validation.ts', 'formResult') || declIn(n, 'kit/validation.ts', 'required') || declIn(n, 'kit/fieldCheck.svelte.ts', 'fieldResult'))) return true;
      if (ts.isExpression(n) && !ts.isIdentifier(n.parent) && isFieldCheck(n) && !ts.isTypeNode(n)) return true;
      if (ts.isIdentifier(n) && !(ts.isPropertyAccessExpression(n.parent) && n.parent.name === n) && !(ts.isPropertyAssignment(n.parent) && n.parent.name === n)) {
        const sy = symOf(n);
        for (const d of sy?.declarations ?? []) {
          if (!ours(d.getSourceFile()) || seenR.has(d)) continue;
          seenR.add(d);
          if ((ts.isVariableDeclaration(d) || ts.isBindingElement(d)) && d.initializer && go(d.initializer)) return true;
          if (ts.isFunctionDeclaration(d) && d.body && go(d.body)) return true;
          for (const r of assigned.get(sy!) ?? []) if (go(r)) return true;
        }
      }
      return !!ts.forEachChild(n, (c) => (go(c) ? true : undefined));
    };
    return go(root);
  };
  for (const sf of program.getSourceFiles().filter(ours)) {
    if (!drawn.has(sf.fileName)) continue; // a component
    const v = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n) && n.initializer && ts.isCallExpression(n.initializer) && ts.isIdentifier(n.initializer.expression) && n.initializer.expression.text === '$props' && ts.isObjectBindingPattern(n.name)) {
        for (const el of n.name.elements) {
          const init = el.initializer && strip(el.initializer);
          if (!init || !ts.isCallExpression(init) || !ts.isIdentifier(init.expression) || init.expression.text !== '$bindable') continue;
          const sy = symOf(el.name);
          for (const r of (sy && assigned.get(sy)) ?? []) if (reachesVerdict(r) && !planAnswer(r)) { const key = `${sf.fileName}:${r.getStart()}`; if (!unproven.has(key)) unproven.set(key, { at: where(r), what: `bound out: ${el.name.getText()} = ${r.getText().slice(0, 80)}`, from: where(r) }); }
        }
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  // ── editable regions by role (R15-forms, H4): a field whose input reaches a write or a plan is a field of an editable
  // form, whatever wraps it (a use:form, a fieldset, or only bind:value beside a ChangeFlow). The writes and plans are
  // known by declaration: the one write path (data/write.ts write, send), the plan flows (createBlockFlow, createDeclareFlow)
  // and every lib/api.ts operation data/write.ts lists as a write (WRITE) or a plan or check (READ_ONLY); a function of the
  // app that calls one is one too. What a field writes into reaches one when that name is read, at any depth (a derived, a
  // local function, the change a flow plans), by such a call. Each such field states its invalidity from the one validator.
  const ops = new Set<string>();
  for (const sf of program.getSourceFiles().filter((x) => ours(x) && x.fileName.endsWith('data/write.ts'))) {
    const v = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) {
        const init = strip(n.initializer);
        if (n.name.text === 'WRITE' && ts.isObjectLiteralExpression(init)) for (const p of init.properties) if (p.name && ts.isIdentifier(p.name)) ops.add(p.name.text);
        if (n.name.text === 'READ_ONLY' && ts.isArrayLiteralExpression(init)) for (const e of init.elements) if (ts.isStringLiteral(e)) ops.add(e.text);
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  const isApi = (e: ts.Expression) => ts.isPropertyAccessExpression(e) && !!symOf(e.expression)?.declarations?.some((d) => d.getSourceFile().fileName.endsWith('lib/api.ts'));
  // (R15-fields) a draft edit is a write too: what a person types into a draft (data/draftStore.ts save, replace) is planned
  // and published from there, so a field whose input reaches one states its invalidity from the one validator, inside a
  // use:form or not
  const rootCall = (c: ts.CallExpression) => declIn(c, 'data/write.ts', 'write') || declIn(c, 'data/write.ts', 'send') || declIn(c, 'data/draftStore.ts', 'save') || declIn(c, 'data/draftStore.ts', 'replace') || isPlanSource(c) || (isApi(c.expression) && ops.has((c.expression as ts.PropertyAccessExpression).name.text));
  // the app's functions that call a write or a plan, to a fixed point
  const fnOf = (n: ts.Node): ts.Node | undefined => { for (let p = n.parent; p; p = p.parent) if (ts.isFunctionLike(p)) return p.parent && ts.isVariableDeclaration(p.parent) ? p.parent : p; return undefined; };
  const writers = new Set<ts.Node>();
  const calleeDecls = (c: ts.CallExpression) => symOf(ts.isPropertyAccessExpression(c.expression) ? c.expression.name : c.expression)?.declarations ?? [];
  const allCalls: ts.CallExpression[] = [];
  for (const sf of program.getSourceFiles().filter(ours)) { const v = (n: ts.Node) => { if (ts.isCallExpression(n)) allCalls.push(n); ts.forEachChild(n, v); }; v(sf); }
  const isWriteCall = (c: ts.CallExpression) => rootCall(c) || calleeDecls(c).some((d) => writers.has(d));
  for (let grew = true; grew;) { grew = false; for (const c of allCalls) if (isWriteCall(c)) { const f = fnOf(c); if (f && ours(f.getSourceFile()) && !writers.has(f)) { writers.add(f); grew = true; } } }
  // every name a write or a plan reads, at any depth
  const reached = new Set<ts.Symbol>();
  const seenW = new Set<ts.Node>();
  const readAll = (n: ts.Node): void => {
    if (ts.isIdentifier(n)) {
      const sy = symOf(n);
      if (sy && !reached.has(sy)) {
        reached.add(sy);
        for (const d of sy.declarations ?? []) {
          if (!ours(d.getSourceFile()) || seenW.has(d)) continue;
          seenW.add(d);
          if ((ts.isVariableDeclaration(d) || ts.isBindingElement(d) || ts.isPropertyAssignment(d)) && d.initializer) readAll(d.initializer);
          else if ((ts.isFunctionDeclaration(d) || ts.isMethodDeclaration(d)) && d.body) readAll(d.body);
          for (const r of assigned.get(sy) ?? []) readAll(r);
        }
      }
    }
    ts.forEachChild(n, readAll);
  };
  for (const c of allCalls) if (isWriteCall(c)) for (const a of c.arguments) readAll(a);
  for (const f of writers) readAll(f);
  const regions: { at: string; what: string; bound: boolean }[] = [];
  for (const sf of program.getSourceFiles().filter(ours)) {
    const marks = inputs.get(sf.fileName) ?? [];
    if (!marks.length) continue;
    const o = origin.get(sf.fileName)!;
    const v = (n: ts.Node) => {
      const m = ts.isBlock(n) ? marks.find((x) => n.getStart() <= x.start && x.end <= n.getEnd() && n.getEnd() <= x.end + 2) : undefined;
      if (m) {
        let hit = false;
        // an each-block's item reaches a write when the list it comes from does (a contact route of the list a change sets)
        const inScope = (d: ts.Node) => d.getStart() >= n.getStart() && d.getEnd() <= m.start;
        const look = (x: ts.Node) => { if (hit) return; if (ts.isIdentifier(x) && !(ts.isPropertyAccessExpression(x.parent) && x.parent.name === x)) { const sy = symOf(x); if (sy && reached.has(sy) && !!sy.declarations?.some((d) => ours(d.getSourceFile()) && !ts.isParameter(d))) hit = true; for (const d of sy?.declarations ?? []) if (ts.isVariableDeclaration(d) && d.initializer && inScope(d)) look(d.initializer); } ts.forEachChild(x, look); };
        for (const st of (n as ts.Block).statements) if (st.getStart() >= m.start) look(st);
        if (hit) { formFiles.add(rel(sf)); regions.push({ at: `${rel(sf)}:${o.src.slice(0, m.at).split('\n').length}`, what: `<${m.tag}>`, bound: m.bound }); }
        return;
      }
      ts.forEachChild(n, v);
    };
    v(sf);
  }
  return { hits: [...hits.values()], sites, unproven: [...unproven.values()], forms: [...formFiles].sort(), regions, findings: [...findings.values()] };
}

// every module and component of the app, never a test, a test kit or a declaration
export const allSrc = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? allSrc(join(d, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.(test|typetest|spec|testkit)\.ts$|\.d\.ts$/.test(e.name) ? [join(d, e.name)] : []));

// appVerdicts: verdictHits over every module and component of the app, read and checked once per worker: every rule over
// the whole app reads this one answer
let app: ReturnType<typeof verdictHits> | undefined;
export const appVerdicts = () => (app ??= verdictHits(allSrc(SRCDIR).map((p) => ({ path: p, src: readFileSync(p, 'utf8') }))));

// kitOf: the app's modules a probe needs to type-check, found by what its code imports (transitively), never named: every
// relative import of each given source that resolves to a file of the app, read once; the given sources themselves are
// never added again
export function kitOf(given: { path: string; src: string }[]): { path: string; src: string }[] {
  const out = new Map<string, string>(), have = new Set(given.map((g) => g.path));
  const visit = (path: string, src: string) => {
    for (const m of src.matchAll(/(?:from|import)\s*['"](\.{1,2}\/[^'"]+)['"]/g)) {
      const f = resolve(dirname(path), m[1]);
      if (have.has(f) || out.has(f) || !f.startsWith(SRCDIR) || !existsSync(f) || !/\.(ts|svelte)$/.test(f)) continue;
      const text = readFileSync(f, 'utf8');
      out.set(f, text);
      visit(f, text);
    }
  };
  for (const g of given) visit(g.path, g.src);
  return [...out].map(([path, src]) => ({ path, src }));
}
