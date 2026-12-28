// A fact Pacto cannot tell, or one still on its way, is never an empty or default value (survivor 5): loadExternal read
// object.owner as `own.state === 'known' ? own.rows[0] ?? '' : ''`, so a failed read of the owner was "no owner" and the
// page offered Take ownership of an object Pacto simply did not know the owner of. fact.typetest.ts makes `f.total ?? 0`
// fail to compile; this is the same collapse written through the narrowing: a conditional whose test reads a fact's
// discriminant (`<x>.state === 'known'` / `!== 'known'`, the state 'known' every fact union is discriminated by: the Fact of
// data/fact.svelte.ts, delivery.ts StepGatesRead, any union of that shape) and whose not-known branch is an empty or
// default literal: a string (empty or constant), a number, [], {} or false. The not-known value is null or undefined (or the
// state itself), which a consumer words as unknown or loading (factSaid), never as nothing, 0 or "nobody".
// A `(known && v) || lit` / `?? lit` chain is the same conditional written with operators and is judged the same way, and
// so are the statement forms (`if (x.state !== 'known') return ''`, a return after the known branch, an else, a default
// written first and assigned only when known). A default is a literal or a const bound to one (WORD_LINES = 1 hid the
// collapse in stationHeight): naming it never evades the rule. A nullable fact selector (the null or undefined this rule
// asks for, carried on by a name, a typed property, a function or an optional chain) collapsed by `?? []`, `|| 0`, a test of
// it with a default branch or a destructuring default is the same collapse one step later (attention's `i.previews ?? []`).
// One shape is a filter, not a collapse: `x.state === 'known' ? [x] : []` (a flatMap keeping the known facts, each the fact
// itself): it draws no value for the unknown one, it hands its consumer the facts that are known, whose list is about facts.
// Every .ts and .svelte under src/app and src/lib (component scripts and template expressions), tests, typetests and
// testkits left out. ARCH_SRC points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import ts from 'typescript';
import { posix } from 'node:path';
import { sources, parsed, codeOf, lineOf } from '../arch.testkit.ts';

const paren = (e: ts.Expression): ts.Expression => { while (ts.isParenthesizedExpression(e)) e = e.expression; return e; };
const EQ = [ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken];
const NE = [ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken];
const isKnownWord = (e: ts.Expression) => ts.isStringLiteralLike(paren(e)) && (paren(e) as ts.StringLiteral).text === 'known';
const isState = (e: ts.Expression) => { const u = paren(e); return (ts.isPropertyAccessExpression(u) && u.name.text === 'state') ? u.expression : undefined; };
// the fact a test reads the discriminant of, and whether the test is true when the fact is known
function knownTest(e: ts.Expression): { fact: ts.Expression; whenKnown: boolean } | undefined {
  const u = paren(e);
  if (ts.isPrefixUnaryExpression(u) && u.operator === ts.SyntaxKind.ExclamationToken) { const t = knownTest(u.operand); return t && { fact: t.fact, whenKnown: !t.whenKnown }; }
  if (!ts.isBinaryExpression(u)) return undefined;
  const op = u.operatorToken.kind;
  if (EQ.includes(op) || NE.includes(op)) {
    const fact = isKnownWord(u.right) ? isState(u.left) : isKnownWord(u.left) ? isState(u.right) : undefined;
    return fact && { fact, whenKnown: EQ.includes(op) };
  }
  // A && known: false covers not-known; A || !known: true covers not-known
  if (op === ts.SyntaxKind.AmpersandAmpersandToken) { const t = knownTest(u.left) ?? knownTest(u.right); return t?.whenKnown ? t : undefined; }
  if (op === ts.SyntaxKind.BarBarToken) { const t = knownTest(u.left) ?? knownTest(u.right); return t && !t.whenKnown ? t : undefined; }
  return undefined;
}
// a string that words the state itself ('unknown', 'gates unknown', the unknown tone, 'Pacto cannot tell', '…' while it is
// read) is what the consumer says for it (factSaid's words): it is the not-known value worded, never a default
const wordsState = (t: string) => /\bunknown\b|cannot tell|can't tell|…/i.test(t);
// an empty or default literal: '', a constant string, a number, [], {}, false; or a const bound to one (WORD_LINES = 1), in
// the file or imported by name from another, so naming the default never hides it
export type Consts = ReadonlyMap<string, ts.Expression>;
function isDefault(e: ts.Expression, k: Consts = new Map(), seen = new Set<string>()): boolean {
  const u = paren(e);
  if (ts.isIdentifier(u) && k.has(u.text) && !seen.has(u.text)) return isDefault(k.get(u.text)!, k, new Set([...seen, u.text]));
  if (ts.isStringLiteralLike(u)) return !wordsState(u.text);
  if (ts.isNumericLiteral(u) || u.kind === ts.SyntaxKind.FalseKeyword) return true;
  if (ts.isPrefixUnaryExpression(u) && u.operator === ts.SyntaxKind.MinusToken && ts.isNumericLiteral(u.operand)) return true;
  return (ts.isArrayLiteralExpression(u) && u.elements.length === 0) || (ts.isObjectLiteralExpression(u) && u.properties.length === 0);
}
// the filter: known ? [x] : [] with every element the fact itself
const isFilter = (fact: ts.Expression, kept: ts.Expression, sf: ts.SourceFile) => { const k = paren(kept); return ts.isArrayLiteralExpression(k) && k.elements.length > 0 && k.elements.every((el) => el.getText(sf) === fact.getText(sf)); };
const isNullish = (e: ts.Expression) => { const u = paren(e); return u.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(u) && u.text === 'undefined') || ts.isVoidExpression(u); };
const strip = (e: ts.Expression): ts.Expression => { for (;;) { if (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isAwaitExpression(e)) e = e.expression; else return e; } };

// A nullable fact selector: a value that is null or undefined exactly when its fact is not known (`f.state === 'known' ?
// f.rows : undefined`, the shape this rule asks for), and what carries it on: a name bound to one, an optional chain or a
// `&&` off one, a conditional on one that keeps it in a branch, a function that returns one (in its file and where it is
// imported by name) and a property of a declared type an object literal of that type fills with one (AttInput.previews,
// read as `i.previews` off anything declared AttInput, or Pick<AttInput, ...>). `sel ?? []`, `sel || 0` and a destructuring
// default on it collapse the unknown it carries into a value the same way the conditional does.
// props: type name -> its selector properties; fns: the selector functions a file sees
export type Selectors = { props: ReadonlyMap<string, ReadonlySet<string>>; fns: ReadonlySet<string> };
const NONE: Selectors = { props: new Map(), fns: new Set() };
// every type name a type annotation mentions (Promise<AttInput> | null: Promise, AttInput)
const typeNames = (t: ts.Node | undefined): string[] => { const out: string[] = []; const v = (n: ts.Node): void => { if (ts.isTypeReferenceNode(n)) out.push(ts.isIdentifier(n.typeName) ? n.typeName.text : n.typeName.right.text); ts.forEachChild(n, v); }; if (t) v(t); return out; };
// the declared type of what a name holds where it is read: the parameter or variable of that name in the file, annotated
// the declaration a name reads where it is read: the nearest parameter of an enclosing function, or variable of an enclosing
// block (a for-of's, or a destructuring's, is no selector and shadows one)
function declOf(id: ts.Identifier): ts.Node | undefined {
  const named = (b: ts.BindingName): boolean => (ts.isIdentifier(b) ? b.text === id.text : b.elements.some((e) => !ts.isOmittedExpression(e) && named(e.name)));
  for (let n: ts.Node | undefined = id.parent; n; n = n.parent) {
    if (ts.isFunctionLike(n)) { const p = n.parameters.find((x) => named(x.name)); if (p) return p; }
    if ((ts.isForOfStatement(n) || ts.isForInStatement(n) || ts.isForStatement(n)) && n.initializer && ts.isVariableDeclarationList(n.initializer)) { const d = n.initializer.declarations.find((x) => named(x.name)); if (d) return d; }
    if (ts.isCatchClause(n) && n.variableDeclaration && named(n.variableDeclaration.name)) return n.variableDeclaration;
    if (ts.isBlock(n) || ts.isSourceFile(n) || ts.isCaseClause(n) || ts.isDefaultClause(n)) for (const st of n.statements) if (ts.isVariableStatement(st)) { const d = st.declarationList.declarations.find((x) => named(x.name)); if (d) return d; }
  }
  return undefined;
}
function declaredOf(id: ts.Identifier): string[] {
  const d = declOf(id);
  return d && (ts.isParameter(d) || ts.isVariableDeclaration(d)) && ts.isIdentifier(d.name) ? typeNames(d.type) : [];
}
// the declared type an object literal is made as: its function's return type, its variable's annotation, its cast
function madeAs(l: ts.ObjectLiteralExpression): string[] {
  let x: ts.Node = l;
  while (ts.isParenthesizedExpression(x.parent) || ts.isAwaitExpression(x.parent) || (ts.isConditionalExpression(x.parent) && x.parent.condition !== x)) x = x.parent;
  const p = x.parent;
  if (ts.isAsExpression(p) || ts.isSatisfiesExpression(p)) return typeNames(p.type);
  if (ts.isVariableDeclaration(p)) return typeNames(p.type);
  if (ts.isArrowFunction(p)) return typeNames(p.type);
  if (ts.isReturnStatement(p)) { let f: ts.Node | undefined = p; while (f && !ts.isFunctionLike(f)) f = f.parent; return f ? typeNames((f as ts.SignatureDeclaration).type) : []; }
  return [];
}
const propRead = (u: ts.PropertyAccessExpression, s: Selectors) => ts.isIdentifier(u.expression) && declaredOf(u.expression).some((t) => s.props.get(t)?.has(u.name.text));
// read: the selector read off a typed object (`i.previews`) or through a call counts where it is used (`?? []`) and where
// a typed object literal is filled with it, never to bind another local name
function nullableIn(e: ts.Expression, s: Selectors, local: Local, read = false): boolean {
  const u = strip(e);
  if (ts.isConditionalExpression(u)) {
    const t = knownTest(u.condition);
    if (t) return isNullish(t.whenKnown ? u.whenFalse : u.whenTrue);
    // a conditional on a selector that keeps it in a branch (rows?.length ? f(rows) : rows && [])
    return mentions(u.condition, local) && (nullableIn(u.whenTrue, s, local, read) || nullableIn(u.whenFalse, s, local, read));
  }
  if (ts.isBinaryExpression(u) && u.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken) return nullableIn(u.left, s, local, read);
  if (ts.isIdentifier(u)) return isLocal(u, local);
  if (ts.isPropertyAccessExpression(u) || ts.isElementAccessExpression(u) || ts.isCallExpression(u)) {
    if (chainRoot(u, s, local, read)) return true;
    if (!read) return false;
    if (ts.isPropertyAccessExpression(u)) return propRead(u, s);
    return ts.isCallExpression(u) && ts.isIdentifier(u.expression) && s.fns.has(u.expression.text);
  }
  return false;
}
type Local = ReadonlySet<ts.Node>;
const isLocal = (id: ts.Identifier, local: Local) => { const d = declOf(id); return !!d && local.has(d); };
const mentions = (e: ts.Node, local: Local): boolean => (ts.isIdentifier(e) && isLocal(e, local)) || !!ts.forEachChild(e, (c) => mentions(c, local) || undefined);
// an optional chain is nullable when the value its first ?. reads is
function chainRoot(e: ts.Expression, s: Selectors, local: Local, read = false): boolean {
  let x: ts.Expression = e;
  while (ts.isPropertyAccessExpression(x) || ts.isElementAccessExpression(x) || ts.isCallExpression(x)) {
    if (x.questionDotToken) return nullableIn(x.expression, s, local, read);
    x = x.expression;
  }
  return false;
}
// the names a file binds to a nullable fact selector, to a fixpoint (a name bound to another such name is one too)
function localSelectors(sf: ts.SourceFile, s: Selectors): Set<ts.Node> {
  const local = new Set<ts.Node>();
  const decls: ts.VariableDeclaration[] = [];
  const visit = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) decls.push(n); ts.forEachChild(n, visit); };
  visit(sf);
  for (let grew = true; grew;) { grew = false; for (const d of decls) if (!local.has(d) && nullableIn(d.initializer!, s, local)) { local.add(d); grew = true; } }
  return local;
}
// what every file defines: the selector functions (a declaration or a const arrow returning one) and, to a fixpoint, the
// properties of each declared type its object literals fill with one (Off.envs filled from Facts.envs); then what each
// file sees: its own functions and those it imports by name from the file that defines them
export function selectorsOf(files: readonly ts.SourceFile[]): (sf: ts.SourceFile) => Selectors {
  const fnDefs = new Map<string, Set<string>>();
  const props = new Map<string, Set<string>>();
  const all: Selectors = { props, fns: new Set() };
  for (let grew = true; grew;) {
    grew = false;
    for (const sf of files) {
      const fns = fnDefs.get(sf.fileName) ?? new Set<string>(), local = localSelectors(sf, NONE), seen: Selectors = { props, fns };
      fnDefs.set(sf.fileName, fns);
      const ret = (body: ts.ConciseBody | undefined) => { if (!body) return false; if (!ts.isBlock(body)) return nullableIn(body, NONE, local); let hit = false; const v = (n: ts.Node): void => { if (ts.isReturnStatement(n) && n.expression && nullableIn(n.expression, NONE, local)) hit = true; if (!ts.isFunctionLike(n)) ts.forEachChild(n, v); }; ts.forEachChild(body, v); return hit; };
      const add = (l: ts.ObjectLiteralExpression, p: string) => { for (const t of madeAs(l)) { const m = props.get(t) ?? new Set<string>(); if (!m.has(p)) { m.add(p); props.set(t, m); grew = true; } } };
      const visit = (n: ts.Node) => {
        if (ts.isPropertyAssignment(n) && (ts.isIdentifier(n.name) || ts.isStringLiteral(n.name)) && nullableIn(n.initializer, seen, local, true)) add(n.parent as ts.ObjectLiteralExpression, n.name.text);
        if (ts.isShorthandPropertyAssignment(n) && isLocal(n.name, local)) add(n.parent as ts.ObjectLiteralExpression, n.name.text);
        if (ts.isFunctionDeclaration(n) && n.name && ret(n.body) && !fns.has(n.name.text)) { fns.add(n.name.text); grew = true; }
        if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && (ts.isArrowFunction(n.initializer) || ts.isFunctionExpression(n.initializer)) && ret(n.initializer.body) && !fns.has(n.name.text)) { fns.add(n.name.text); grew = true; }
        ts.forEachChild(n, visit);
      };
      visit(sf);
    }
  }
  void all;
  return (sf) => {
    const fns = new Set(fnDefs.get(sf.fileName));
    for (const st of sf.statements) {
      if (!ts.isImportDeclaration(st) || !ts.isStringLiteral(st.moduleSpecifier) || !st.moduleSpecifier.text.startsWith('.')) continue;
      const g = fnDefs.get(posix.join(posix.dirname(sf.fileName), st.moduleSpecifier.text));
      const nb = st.importClause?.namedBindings;
      if (g && nb && ts.isNamedImports(nb)) for (const el of nb.elements) if (g.has((el.propertyName ?? el.name).text)) fns.add(el.name.text);
    }
    return { props, fns };
  };
}
// the const bindings to a literal each file declares, by name: the file's own, then those it imports from another file
export function constsOf(files: readonly ts.SourceFile[]): (sf: ts.SourceFile) => Consts {
  const own = new Map<ts.SourceFile, Map<string, ts.Expression>>();
  const exported = new Map<string, ts.Expression>();
  for (const sf of files) {
    const m = new Map<string, ts.Expression>();
    const visit = (n: ts.Node) => {
      if (ts.isVariableStatement(n) && n.declarationList.flags & ts.NodeFlags.Const) for (const d of n.declarationList.declarations) if (ts.isIdentifier(d.name) && d.initializer) {
        m.set(d.name.text, d.initializer);
        if (n.parent === sf && n.modifiers?.some((x) => x.kind === ts.SyntaxKind.ExportKeyword)) exported.set(d.name.text, d.initializer);
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
    own.set(sf, m);
  }
  return (sf) => {
    const m = new Map(own.get(sf) ?? []);
    for (const st of sf.statements) if (ts.isImportDeclaration(st) && st.importClause?.namedBindings && ts.isNamedImports(st.importClause.namedBindings)) for (const el of st.importClause.namedBindings.elements) {
      const from = exported.get((el.propertyName ?? el.name).text);
      if (from && !m.has(el.name.text)) m.set(el.name.text, from);
    }
    return m;
  };
}

// the not-known branch of an if on a fact's state: the else (or, with none, the statement after an if whose known branch
// returns) when the test is true for a known fact, the then branch otherwise
const returns = (st: ts.Statement | undefined): ts.Expression | undefined => {
  if (!st) return undefined;
  if (ts.isReturnStatement(st)) return st.expression ?? ts.factory.createIdentifier('undefined');
  if (ts.isBlock(st) && st.statements.length === 1) return returns(st.statements[0]);
  return undefined;
};
const exits = (st: ts.Statement): boolean => ts.isReturnStatement(st) || ts.isThrowStatement(st) || (ts.isBlock(st) && st.statements.length > 0 && exits(st.statements[st.statements.length - 1]));
const assigned = (st: ts.Statement, name: string): boolean => { let hit = false; const v = (n: ts.Node): void => { if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isIdentifier(paren(n.left)) && (paren(n.left) as ts.Identifier).text === name) hit = true; if (!ts.isFunctionLike(n)) ts.forEachChild(n, v); }; v(st); return hit; };

export function collapses(sf: ts.SourceFile, s: Selectors = NONE, k: Consts = new Map()): string[] {
  const bad: string[] = [];
  const local = localSelectors(sf, s);
  const visit = (n: ts.Node) => {
    if (ts.isConditionalExpression(n)) {
      const t = knownTest(n.condition);
      if (t) {
        const [kept, other] = t.whenKnown ? [n.whenTrue, n.whenFalse] : [n.whenFalse, n.whenTrue];
        if (isDefault(other, k) && !isFilter(t.fact, kept, sf)) bad.push(lineOf(sf, n));
      } else {
        // a test of a selector itself (rows ? f(rows) : [], !rows?.length ? 0 : ...): its falsy branch is the unknown too
        let c = paren(n.condition), neg = false;
        while (ts.isPrefixUnaryExpression(c) && c.operator === ts.SyntaxKind.ExclamationToken) { neg = !neg; c = paren(c.operand); }
        if (nullableIn(c, s, local, true) && isDefault(neg ? n.whenTrue : n.whenFalse, k)) bad.push(lineOf(sf, n));
      }
    } else if (ts.isBinaryExpression(n) && [ts.SyntaxKind.BarBarToken, ts.SyntaxKind.QuestionQuestionToken].includes(n.operatorToken.kind) && isDefault(n.right, k)) {
      const l = paren(n.left);
      if ((ts.isBinaryExpression(l) && l.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken && knownTest(l)?.whenKnown) || nullableIn(n.left, s, local, true)) bad.push(lineOf(sf, n));
    } else if (ts.isIfStatement(n)) {
      // the statement form: if (f.state !== 'known') return ''; / if (known) return v; return 0; / if (known) {...} else return []
      const t = knownTest(n.expression);
      if (t) {
        const sibs = ts.isBlock(n.parent) || ts.isSourceFile(n.parent) || ts.isCaseClause(n.parent) ? (n.parent as ts.Block).statements : undefined;
        const next = sibs?.[sibs.indexOf(n) + 1];
        const other = t.whenKnown ? (n.elseStatement ?? (exits(n.thenStatement) ? next : undefined)) : n.thenStatement;
        const r = returns(other);
        if (r && isDefault(r, k)) bad.push(lineOf(sf, n));
        // the default written first: let v = ''; if (f.state === 'known') v = f.total; (the unknown keeps the default)
        if (t.whenKnown && !n.elseStatement && sibs) for (const st of sibs.slice(0, sibs.indexOf(n))) if (ts.isVariableStatement(st)) for (const d of st.declarationList.declarations)
          if (ts.isIdentifier(d.name) && d.initializer && isDefault(d.initializer, k) && assigned(n.thenStatement, d.name.text)) bad.push(lineOf(sf, n));
      }
    } else if (ts.isBindingElement(n) && n.initializer && isDefault(n.initializer, k) && ts.isObjectBindingPattern(n.parent)) {
      // a destructuring default on a selector's property: const { previews = [] } = input
      const key = n.propertyName ?? n.name, decl = n.parent.parent;
      if (ts.isIdentifier(key) && (ts.isParameter(decl) || ts.isVariableDeclaration(decl)) && typeNames(decl.type).some((t) => s.props.get(t)?.has(key.text))) bad.push(lineOf(sf, n));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

const judged = (rel: string) => !/^(app|lib)\//.test(rel) || /\.(test|typetest)\.ts$|testkit\.ts$|\.testkit\./.test(rel);

it('no fact Pacto cannot tell, or one still read, is collapsed into an empty or default value', () => {
  const all = sources(judged);
  expect(all.length).toBeGreaterThan(100);
  const sfs = all.map(({ sf }) => sf), sel = selectorsOf(sfs), consts = constsOf(sfs);
  const bad = sfs.flatMap((sf) => collapses(sf, sel(sf), consts(sf)));
  expect(bad, 'keep the not-known value null or undefined (or the state itself) and word it as unknown or loading').toEqual([]);
}, 60_000);

it('the rule fires on a collapse and passes the filter and a null or undefined not-known value', () => {
  const hit = (code: string) => collapses(parsed('p.ts', code)).length;
  expect(hit("const o = own?.state === 'known' ? own.rows[0] ?? '' : '';")).toBe(1);
  expect(hit("const n = f.state !== 'known' ? 0 : f.total;")).toBe(1);
  expect(hit("const r = ok && g.state === 'known' ? g.gates : [];")).toBe(1);
  expect(hit("const r = !(g.state === 'known') ? {} : g.x; const w = 'known' === f.state ? f.total : 'none';")).toBe(2);
  expect(hit("const b = f.state !== 'known' || f.total === 0 ? false : true;")).toBe(1);
  expect(hit("const s = (f.state === 'known' && f.rows[0]) || '';")).toBe(1);
  expect(hit("const s = f.state === 'known' ? f.total : undefined; const t = f.state !== 'known' ? null : f.rows;")).toBe(0);
  expect(hit("const k = fs.flatMap((x) => x.state === 'known' ? [x] : []);")).toBe(0);
  expect(hit("const k = fs.flatMap((x) => x.state === 'known' ? [x.total] : []);")).toBe(1);
  expect(hit("const s = v.state === 'ok' ? '' : 'bad';")).toBe(0);
  expect(hit("const s = f.state !== 'known' ? 'unknown' : f.total; const t = f.state === 'known' ? f.total : 'where it runs is unknown'; const l = f.state === 'known' ? f.total : '…';")).toBe(0);
  expect(hit("const s = f.state === 'known' && f.total === 1 ? 'gate' : 'gates';")).toBe(1);
  expect(collapses(parsed('c.ts', codeOf('c.svelte', "<script>let f;</script><b>{f.state === 'known' ? f.total : 0}</b>")))).toHaveLength(1);
});

it('the rule follows the statement forms, a named default and a nullable fact selector', () => {
  const hit = (code: string) => { const sf = parsed('p.ts', code); return collapses(sf, selectorsOf([sf])(sf), constsOf([sf])(sf)).length; };
  // statements: an early return of a default, a return after the known branch, an else, the default written first
  expect(hit("function a(x) { if (x.state !== 'known') return ''; return x.total; }")).toBe(1);
  expect(hit("function a(x) { if (x.state === 'known') { return x.total; } return 0; }")).toBe(1);
  expect(hit("function a(x) { if (x.state === 'known') return x.rows; else { return []; } }")).toBe(1);
  expect(hit("function a(x) { let v = ''; if (x.state === 'known') v = x.rows[0]; return v; }")).toBe(1);
  expect(hit("function a(x) { if (x.state !== 'known') return undefined; return x.total; } function b(x) { if (x.state !== 'known') return 'unknown'; return x.total; }")).toBe(0);
  // a const bound to a default, here or imported by name, is that default
  expect(hit("const WORD_LINES = 1; const h = (c) => (c.state === 'known' ? c.total : WORD_LINES) * 50;")).toBe(1);
  const lib = parsed('lib.ts', "export const NONE = '';"), use = parsed('use.ts', "import { NONE } from './lib.ts'; const s = f.state === 'known' ? f.rows[0] : NONE;");
  expect(collapses(use, selectorsOf([lib, use])(use), constsOf([lib, use])(use))).toHaveLength(1);
  // a selector function counts in its file and where it is imported by name, a typed property wherever its type is declared
  const def = parsed('a/sel.ts', "export const rowsOf = (r) => (r.state === 'known' ? r.rows : undefined); export const mk = (x): In => ({ previews: x.state === 'known' ? x.rows : undefined });");
  const near = parsed('a/b/near.ts', "import { rowsOf } from '../sel.ts'; const a = rowsOf(f) ?? []; const b = (i: In) => i.previews ?? [];"), far = parsed('far.ts', "const a = rowsOf(f) ?? []; const b = (i: Other) => i.previews ?? [];");
  const all = selectorsOf([def, near, far]);
  expect(collapses(near, all(near))).toHaveLength(2);
  expect(collapses(far, all(far))).toHaveLength(0);
  // a selector: a name, a property an object fills with one, a function returning one, an optional chain off one
  expect(hit("const rows = r.state === 'known' ? r.rows : undefined; const n = rows ?? [];")).toBe(1);
  expect(hit("type In = { previews?: X[] }; function read(): Promise<In> { const rows = r.state === 'known' ? r.rows : undefined; const p = rows?.length ? rows : rows && []; return { previews: p }; } function build(i: In) { for (const x of i.previews ?? []) use(x); } function other(i: Out) { return i.previews ?? []; }")).toBe(1);
  expect(hit("const sel = (r) => (r.state === 'known' ? r.rows : undefined); const n = sel(f) || [];")).toBe(1);
  expect(hit("const rows = r.state === 'known' ? r.rows : null; const n = rows?.length ?? 0; const o: F = { rows }; function f({ rows: kept = [] }: Pick<F, 'rows'>) { return kept; }")).toBe(2);
  expect(hit("const rows = r.state === 'known' ? r.rows : undefined; const n = rows ? rows.length : 0; const m = !rows?.length ? [] : rows;")).toBe(2);
  // the selector worded as unknown, or kept nullable, is no collapse
  expect(hit("const rows = r.state === 'known' ? r.rows : undefined; const said = rows ? rows.join(', ') : 'unknown'; const k = rows ?? null;")).toBe(0);
});
