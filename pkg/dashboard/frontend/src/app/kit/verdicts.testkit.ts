// The verdict detector (R15-forms, RC05), test-only: shared by kit/fields.arch.test.ts (no form judges a field itself) and
// kit/fieldCheck.parity.test.ts (every editable form it finds shows the server's verdict). It reads the TypeScript program
// of every module and component script, never a name.
import { readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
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
export function verdictHits(files: { path: string; src: string }[]): { hits: Hit[]; sites: number; unproven: Hit[]; forms: string[] } {
  const virt = new Map<string, string>();
  const aria = new Map<string, { start: number; end: number }[]>();
  const useForm = new Map<string, { start: number; end: number }[]>();
  // what a component hands a child component (<Child prop={expr}>), by the child's tag and the prop's name
  const handed = new Map<string, { start: number; end: number; tag: string; prop: string }[]>();
  const origin = new Map<string, { src: string; segs: [number, number][] }>();
  for (const f of files) {
    if (!f.path.endsWith('.svelte')) { virt.set(f.path, f.src); continue; }
    const ast = parse(f.src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
    // segs: where each piece of the virtual file starts, and where it came from in the component, for the line a hit names
    const segs: [number, number][] = [];
    let text = RUNE_TYPES;
    for (const s of [ast.module, ast.instance].filter(Boolean)) { segs.push([text.length, s!.content.start]); text += f.src.slice(s!.content.start, s!.content.end) + '\n;\n'; }
    const exprs: { text: string; at: number }[] = [], consts: { text: string; at: number }[] = [], forms: { text: string; at: number }[] = [], props: { text: string; at: number; tag: string; prop: string }[] = [];
    const walkT = (n: unknown) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { for (const x of n) walkT(x); return; }
      const o = n as { type?: string; name?: string; value?: unknown; [k: string]: unknown };
      if (o.type === 'ConstTag') { const d = o.declaration as { start: number; end: number }; consts.push({ text: f.src.slice(d.start, d.end), at: d.start }); }
      if (o.type === 'UseDirective' && o.name === 'form' && o.expression) { const e = o.expression as { start: number; end: number }; forms.push({ text: f.src.slice(e.start, e.end), at: e.start }); }
      if (o.type === 'Attribute' && o.name === 'aria-invalid') {
        const parts = Array.isArray(o.value) ? o.value : o.value && typeof o.value === 'object' ? [o.value] : [];
        for (const p of parts as { type: string; expression?: { start: number; end: number } }[]) if (p.type === 'ExpressionTag' && p.expression) exprs.push({ text: f.src.slice(p.expression.start, p.expression.end), at: p.expression.start });
      }
      if (o.type === 'Component' && Array.isArray(o.attributes)) {
        for (const a of o.attributes as { type: string; name: string; value?: unknown }[]) {
          if (a.type !== 'Attribute') continue;
          const parts = Array.isArray(a.value) ? a.value : a.value && typeof a.value === 'object' ? [a.value] : [];
          for (const p of parts as { type: string; expression?: { start: number; end: number } }[]) if (p.type === 'ExpressionTag' && p.expression) props.push({ text: f.src.slice(p.expression.start, p.expression.end), at: p.expression.start, tag: o.name ?? '', prop: a.name });
        }
      }
      for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata' && v && typeof v === 'object') walkT(v);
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
    virt.set(f.path + '.ts', text); aria.set(f.path + '.ts', marks); useForm.set(f.path + '.ts', fmarks); handed.set(f.path + '.ts', pmarks); origin.set(f.path + '.ts', { src: f.src, segs });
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
  // ── provenance (R15-forms, adversarial review): every field's verdict comes from the one validator. A verdict site (an
  // aria-invalid, a use:form result, every validation()/formResult() a module builds) is allowed only when it is made of:
  // a FieldCheck (its result, rules, invalid, of, at), a validation()/formResult() whose every rule is the presence-only
  // required() or a spread of a FieldCheck's rules, a fieldResult() of a FieldCheck's refusals, or nothing (null, an empty
  // validation). The producers are known by declaration (kit/fieldCheck.svelte.ts, kit/validation.ts), never by a
  // variable's or a component's name; anything else (equality, includes, some, a taken or overlap helper, a hand tuple)
  // is unproven.
  const declIn = (n: ts.Node, file: string, name: string) => { let sy = symOf(ts.isCallExpression(n) ? (ts.isPropertyAccessExpression(n.expression) ? n.expression.name : n.expression) : n); if (!sy) return false; return !!sy.declarations?.some((d) => d.getSourceFile().fileName.endsWith(file) && (d as ts.NamedDeclaration).name?.getText() === name); };
  const isFieldCheck = (e: ts.Expression) => { const t = checker.getTypeAtLocation(e); return !!(t.getSymbol() ?? t.aliasSymbol)?.declarations?.some((d) => d.getSourceFile().fileName.endsWith('kit/fieldCheck.svelte.ts') && ts.isClassDeclaration(d) && d.name?.text === 'FieldCheck'); };
  const MECH = ['kit/fieldCheck.svelte.ts', 'kit/validation.ts'];
  const unproven = new Map<string, Hit>();
  const formFiles = new Set<string>();
  const strip = (e: ts.Expression): ts.Expression => (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isNonNullExpression(e) || ts.isSatisfiesExpression(e) ? strip(e.expression) : e);
  const nothing = (e: ts.Expression) => e.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(e) && e.text === 'undefined');
  // a FieldCheck's own answer, or a part of it: a property, an index, or a call that only reads or narrows it (its own
  // at, of, invalid; filter, slice, find); a call that makes new values from it (map, flatMap, concat) can carry a verdict
  // of the form's own, so it is unproven
  const NARROWS = new Set(['at', 'of', 'invalid', 'filter', 'slice', 'find']);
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
  // X.map(cb) whose callback is one required() call: presence of each of a list of fields
  const mapsRequired = (e: ts.Expression) => { const x = strip(e); if (!ts.isCallExpression(x) || !ts.isPropertyAccessExpression(x.expression) || x.expression.name.text !== 'map') return false; const cb = x.arguments[0]; return !!cb && ts.isArrowFunction(cb) && !ts.isBlock(cb.body) && isRequired(strip(cb.body)); };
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
      if (isRequired(el)) continue;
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
    if (ts.isCallExpression(e) && declIn(e, 'kit/fieldCheck.svelte.ts', 'fieldResult')) { if (!e.arguments[1] || !fromFieldCheck(e.arguments[1])) bad(e); return; }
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
  const isPlanSource = (n: ts.Expression) => ts.isCallExpression(n) && declIn(n, 'data/blockFlow.svelte.ts', 'createBlockFlow');
  const inPlan = new Set<ts.Node>();
  const planAnswer = (e0: ts.Expression): boolean => {
    const e = strip(e0);
    if (nothing(e) || fromFieldCheck(e) || isPlanSource(e)) return true;
    if (ts.isArrayLiteralExpression(e)) return e.elements.every((el) => planAnswer(ts.isSpreadElement(el) ? el.expression : el));
    if (ts.isCallExpression(e) && ts.isIdentifier(e.expression) && RUNES.has(e.expression.text)) return !!e.arguments[0] && planAnswer(e.arguments[0]);
    if (ts.isCallExpression(e) || ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e)) return planAnswer(e.expression);
    if (!ts.isIdentifier(e)) return false;
    const sym = symOf(e), ds = (sym?.declarations ?? []).filter((d) => ours(d.getSourceFile()));
    if (!ds.length) return false;
    return ds.every((d) => {
      if (inPlan.has(d)) return true;
      inPlan.add(d);
      const init = ts.isVariableDeclaration(d) ? d.initializer : undefined;
      const ok = !!init && planAnswer(init) && (assigned.get(sym!) ?? []).every(planAnswer);
      inPlan.delete(d);
      return ok;
    });
  };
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
      }
      ts.forEachChild(n, v);
    };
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
  return { hits: [...hits.values()], sites, unproven: [...unproven.values()], forms: [...formFiles].sort() };
}

// every module and component of the app, never a test, a test kit or a declaration
export const allSrc = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? allSrc(join(d, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.(test|typetest|spec|testkit)\.ts$|\.d\.ts$/.test(e.name) ? [join(d, e.name)] : []));
