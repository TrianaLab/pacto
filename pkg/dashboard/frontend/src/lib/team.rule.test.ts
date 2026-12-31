// The one client team module (RC38): a team (an owner key, a team label, a list of them) is read, normalised, compared
// and keyed by the functions of lib/team.ts only, the twin of pkg/contract team.go. Anywhere else a team cut, sliced,
// case-folded, compared as a raw string (==, ===, !=, !==), looked up in a list (includes, indexOf) or keyed by hand
// (`team:${x}`, 'team:' + x) is a second resolver: "commerce-team" beside "commerce". This reads every TypeScript,
// JavaScript module and Svelte source of the repository (scripts and template expressions, tests included) with the
// TypeScript compiler, and follows a team through what the code does with it: a value named as one (team, owner,
// ownerKey, teams), a variable, destructured name or field it is assigned to, an element of a list of them, a closure or
// callback parameter it is handed to. A rename never hides a team. pkg/contract TestNoLocalTeamTrim holds the Go code.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const ROOT = resolve(__dirname, '..', '..', '..', '..', '..');
const TEAM_LIB = join(ROOT, 'pkg', 'dashboard', 'frontend', 'src', 'lib', 'team.ts');
const SKIP = new Set(['node_modules', '.git']);
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => {
  if (SKIP.has(f)) return [];
  const p = join(d, f);
  return statSync(p).isDirectory() ? walk(p) : [p];
});

// the word team, spelled so this file never reads as a resolver itself
const T = 'te' + 'am';
// a value that holds one team (or owner key) by its role: team, owner, ownerKey, teamKey, ownerTeam, stackTeamName
const ONE = new RegExp(`^(?:(?:${T}|owner)(?:Key|Name|Ref|Label)?|[a-z]\\w*${T[0].toUpperCase()}${T.slice(1)}(?:Key|Name|Ref|Label)?)$`);
// a value that holds a list (or set) of teams by its role: teams, owners, ownerKeys, myTeams
const MANY = new RegExp(`^(?:${T}s|owners|ownerKeys|${T}Keys|[a-z]\\w*${T[0].toUpperCase()}${T.slice(1)}s)$`);
// a team prefix or suffix on its own: team-, team:, team/, teams/, -team
const MARKER = new RegExp(`^(?:${T}s?[-/:]|[-/:]${T}s?)`, 'i');
// a regular expression that reads a team prefix or suffix: /^team-/, /^(team|dri):/, /\bteam:/, /-team$/, /(?:[-/\s]+team)+$/
const RX = new RegExp(`(?:\\^|\\\\b|\\(\\?:|\\()${T}s?(?:\\[|[-:])|\\((?:\\?:)?(?:\\w+\\|)*${T}s?(?:\\|\\w+)*\\)[-:]|(?:-|\\\\s|\\[(?:[^\\]\\\\]|\\\\.)*\\]\\+?)${T}s?\\)?[+*]?\\$`, 'i');
// the string methods that cut, search, test or case-fold a string
// (whitespace a person typed around a field is no spelling of a team, and a split on a comma takes a list of teams apart)
const SHAPE = new Set(['slice', 'substring', 'substr', 'split', 'replace', 'replaceAll', 'indexOf', 'lastIndexOf', 'startsWith', 'endsWith', 'match', 'matchAll', 'search', 'at', 'charAt', 'toLowerCase', 'toUpperCase', 'toLocaleLowerCase', 'toLocaleUpperCase', 'includes']);
// the functions whose result is a team or owner key: lib/team.ts's and every one named as a team reader (ownerKey, teamRef)
// the lib/team.ts functions whose result is a team in its one key form: a list or a map keyed by one dedupes teams right
const NORM = new RegExp(`^(?:${T}Key|${T}OwnerKey|ownerName)$`);
const READER = new RegExp(`^(?:${T}Key|${T}OwnerKey|ownerName|ownerKey|${T}Ref|${T}Name)$`);
// the list methods that look a value up as a raw string
const LOOKUP = new Set(['includes', 'indexOf', 'lastIndexOf']);
// the list methods whose callback's first parameter is an element, and the ones that return a list of the same elements
const EACH = new Set(['some', 'every', 'filter', 'find', 'findIndex', 'findLast', 'findLastIndex', 'map', 'flatMap', 'forEach', 'reduce', 'sort', 'toSorted']);
const SAME = new Set(['filter', 'slice', 'concat', 'sort', 'toSorted', 'toReversed', 'reverse']);

const EQ_OPS = [ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken];
const nameOf = (n: ts.Node): string => (ts.isIdentifier(n) || ts.isPrivateIdentifier(n) ? n.text : ts.isPropertyAccessExpression(n) ? n.name.text : ts.isElementAccessExpression(n) && ts.isStringLiteralLike(n.argumentExpression) ? n.argumentExpression.text : '');
const strip = (e: ts.Expression): ts.Expression => {
  for (;;) {
    if (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isTypeAssertionExpression(e)) e = e.expression;
    else return e;
  }
};
// a value that names nobody: compared to it, a team is asked whether it is set
const unset = (e: ts.Expression): boolean => {
  e = strip(e);
  return (ts.isStringLiteralLike(e) && (e.text === '' || e.text === '\u0000')) || e.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(e) && e.text === 'undefined') || ts.isTypeOfExpression(e);
};
const bindingIds = (b: ts.BindingName, out: ts.Identifier[] = []): ts.Identifier[] => {
  if (ts.isIdentifier(b)) out.push(b);
  else for (const el of b.elements) if (!ts.isOmittedExpression(el)) bindingIds(el.name, out);
  return out;
};

// programOf: one program over sources (path to code), with no library and no imports followed: the compiler binds each
// name to its declaration, so a team is followed by the variable it is, never by a name another function reuses
function programOf(files: Map<string, string>): ts.Program {
  const opts: ts.CompilerOptions = { noLib: true, noResolve: true, allowJs: true, target: ts.ScriptTarget.Latest, types: [] };
  const host = ts.createCompilerHost(opts);
  host.getSourceFile = (f) => (files.has(f) ? ts.createSourceFile(f, files.get(f)!, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS) : undefined);
  host.fileExists = (f) => files.has(f);
  host.readFile = (f) => files.get(f);
  return ts.createProgram([...files.keys()], opts, host);
}

// teamResolvers: every local team resolver of one source of a program, as line: text
function teamResolvers(sf: ts.SourceFile, checker: ts.TypeChecker, lineOf: (pos: number) => number): string[] {
  const syms = new Map<ts.Symbol, number>();
  // keyOf: the variable a name is (its declaration), or a field of one (w.v); '' for any other expression
  const keyOf = (e: ts.Node): string => {
    if (ts.isIdentifier(e)) {
      const s = checker.getSymbolAtLocation(e);
      if (!s) return `?${e.text}`;
      if (!syms.has(s)) syms.set(s, syms.size);
      return `#${syms.get(s)}`;
    }
    if (ts.isPropertyAccessExpression(e) && ts.isIdentifier(e.expression)) return `${keyOf(e.expression)}.${e.name.text}`;
    return '';
  };
  const one = new Set<string>(), many = new Set<string>(); // the variables that hold a team, a list of teams
  // the records whose field the code names as an owner field (f.field === 'service.owner'): their value is an owner key
  const ownerRec = new Set<string>();
  const OWNER_FIELD = /^(?:service\.)?owner(?:\.team)?$/;
  const namesOwnerField = (n: ts.Node, rec?: (x: ts.Expression) => void): boolean => {
    let hit = false;
    const v = (x: ts.Node) => {
      if (ts.isBinaryExpression(x) && EQ_OPS.includes(x.operatorToken.kind)) {
        for (const [a, b] of [[x.left, x.right], [x.right, x.left]] as const) {
          const l = strip(b);
          if (ts.isStringLiteralLike(l) && OWNER_FIELD.test(l.text) && ts.isPropertyAccessExpression(strip(a)) && (strip(a) as ts.PropertyAccessExpression).name.text === 'field') {
            hit = true;
            rec?.((strip(a) as ts.PropertyAccessExpression).expression);
          }
        }
      }
      ts.forEachChild(x, v);
    };
    v(n);
    return hit;
  };
  // a callback's body: what an arrow returns, or every value its block returns
  const returnsOf = (f: ts.ArrowFunction | ts.FunctionExpression): ts.Expression[] => {
    if (!ts.isBlock(f.body)) return [f.body];
    const out: ts.Expression[] = [];
    const v = (n: ts.Node) => { if (ts.isReturnStatement(n) && n.expression) out.push(n.expression); if (!ts.isFunctionLike(n)) ts.forEachChild(n, v); };
    ts.forEachChild(f.body, v);
    return out;
  };
  const fns = new Map<string, ts.SignatureDeclaration>(); // the closures and functions a variable is bound to
  const results = new Set<string>(); // the functions every value returned of is a team
  const norm = new Set<string>(), normFns = new Set<string>(); // the variables and functions that hold a team in its key form
  const isOne = (e: ts.Expression): boolean => {
    e = strip(e);
    if (ts.isIdentifier(e)) return one.has(keyOf(e)) || ONE.test(e.text);
    if (ts.isPropertyAccessExpression(e)) {
      if (ONE.test(e.name.text) || one.has(keyOf(e))) return true;
      // the value of an owner field: f.value where f.field === 'service.owner', or fields.find((f) => f.field === 'service.owner')?.value
      if (e.name.text === 'value') {
        const r = strip(e.expression);
        if (ownerRec.has(keyOf(r))) return true;
        if (ts.isCallExpression(r) && ts.isPropertyAccessExpression(strip(r.expression)) && ['find', 'findLast'].includes((strip(r.expression) as ts.PropertyAccessExpression).name.text)) {
          return r.arguments.some((a) => namesOwnerField(a));
        }
      }
      return false;
    }
    if (ts.isElementAccessExpression(e)) return isMany(e.expression) || (ts.isStringLiteralLike(e.argumentExpression) && ONE.test(e.argumentExpression.text));
    if (ts.isConditionalExpression(e)) return isOne(e.whenTrue) || isOne(e.whenFalse);
    if (ts.isBinaryExpression(e) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(e.operatorToken.kind)) return isOne(e.left) || isOne(e.right);
    if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && ['find', 'findLast', 'at', 'pop', 'shift'].includes(e.expression.name.text)) return isMany(e.expression.expression);
    if (ts.isCallExpression(e)) return READER.test(nameOf(strip(e.expression))) || results.has(keyOf(strip(e.expression)));
    return false;
  };
  const isMany = (e: ts.Expression): boolean => {
    e = strip(e);
    if (ts.isIdentifier(e)) return many.has(keyOf(e)) || MANY.test(e.text);
    if (ts.isPropertyAccessExpression(e)) return MANY.test(e.name.text) || many.has(keyOf(e));
    // a list literal of teams: each element a team, or a spread of a list of them (or of none: ...(cur ? [cur] : []))
    if (ts.isArrayLiteralExpression(e)) return e.elements.some((x) => (ts.isSpreadElement(x) ? isMany(x.expression) : isOne(x)));
    if (ts.isConditionalExpression(e)) return isMany(e.whenTrue) || isMany(e.whenFalse);
    if (ts.isBinaryExpression(e) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(e.operatorToken.kind)) return isMany(e.left);
    if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && SAME.has(e.expression.name.text)) return isMany(e.expression.expression);
    // a list mapped to a team each: A.map((it) => it.owner)
    if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && ['map', 'flatMap'].includes(e.expression.name.text)) {
      const cb = e.arguments[0] && strip(e.arguments[0]);
      if (cb && (ts.isArrowFunction(cb) || ts.isFunctionExpression(cb))) { const rs = returnsOf(cb); return rs.length > 0 && rs.every((r) => ((e.expression as ts.PropertyAccessExpression).name.text === 'map' ? isOne(r) && !isNorm(r) : isMany(r))); }
    }
    if (ts.isNewExpression(e) && ts.isIdentifier(e.expression) && e.expression.text === 'Set') return !!e.arguments?.[0] && isMany(e.arguments[0]);
    // [...new Set(teams)], Array.from(teams)
    if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && ts.isIdentifier(e.expression.expression) && e.expression.expression.text === 'Array' && e.expression.name.text === 'from') return !!e.arguments[0] && isMany(e.arguments[0]);
    return false;
  };
  // isNorm: a team in its one key form (teamKey(x), a variable or a function result that is one), or a choice whose every
  // team is one: the key a Set or a Map of teams is keyed by
  const isNorm = (x: ts.Expression): boolean => {
    const u = strip(x);
    if (ts.isCallExpression(u)) return NORM.test(nameOf(strip(u.expression))) || normFns.has(keyOf(strip(u.expression)));
    if (ts.isIdentifier(u)) return norm.has(keyOf(u));
    const side = (y: ts.Expression) => isNorm(y) || !isOne(y);
    if (ts.isConditionalExpression(u)) return side(u.whenTrue) && side(u.whenFalse) && (isNorm(u.whenTrue) || isNorm(u.whenFalse));
    if (ts.isBinaryExpression(u) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(u.operatorToken.kind)) return side(u.left) && side(u.right) && (isNorm(u.left) || isNorm(u.right));
    return false;
  };
  // noneOf: a list that holds no team at all, an empty literal
  const noneOf = (x: ts.Expression): boolean => { const u = strip(x); return ts.isArrayLiteralExpression(u) && u.elements.length === 0; };
  const collect = (n: ts.Node) => {
    if (ts.isFunctionDeclaration(n) && n.name) fns.set(keyOf(n.name), n);
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) {
      const v = strip(n.initializer);
      if (ts.isArrowFunction(v) || ts.isFunctionExpression(v)) fns.set(keyOf(n.name), v);
    }
    ts.forEachChild(n, collect);
  };
  collect(sf);
  const params = (f: ts.SignatureDeclaration): ts.Identifier[][] => f.parameters.map((p) => bindingIds(p.name));
  // flow: mark what a team reaches, to a fixed point
  for (let changed = true; changed;) {
    changed = false;
    const mark = (set: Set<string>, k: string) => { if (k && !set.has(k)) { set.add(k); changed = true; } };
    const bind = (target: ts.Node, value: ts.Expression) => {
      value = strip(value);
      const key = keyOf(target);
      if (key && isOne(value)) mark(one, key);
      if (key && isMany(value)) mark(many, key);
      if (key && isNorm(value)) mark(norm, key);
      // a field set from a team: const w = { v: team } makes w.v a team
      if (ts.isIdentifier(target) && ts.isObjectLiteralExpression(value)) {
        for (const p of value.properties) {
          if (ts.isPropertyAssignment(p) && isOne(p.initializer)) mark(one, `${keyOf(target)}.${nameOf(p.name)}`);
          if (ts.isPropertyAssignment(p) && isMany(p.initializer)) mark(many, `${keyOf(target)}.${nameOf(p.name)}`);
        }
      }
      // a team destructured under another name: const { owner: o } = it
      if (ts.isObjectBindingPattern(target)) {
        for (const el of target.elements) {
          const prop = el.propertyName ? nameOf(el.propertyName) : ts.isIdentifier(el.name) ? el.name.text : '';
          if (ts.isIdentifier(el.name) && ONE.test(prop)) mark(one, keyOf(el.name));
          if (ts.isIdentifier(el.name) && MANY.test(prop)) mark(many, keyOf(el.name));
        }
      }
      if (ts.isArrayBindingPattern(target) && isMany(value)) for (const n of bindingIds(target)) mark(one, keyOf(n));
    };
    const handTo = (f: ts.SignatureDeclaration | undefined, args: readonly ts.Expression[]) => {
      if (!f) return;
      params(f).forEach((names, j) => {
        if (j < args.length && names.length === 1 && isOne(args[j])) mark(one, keyOf(names[0]));
        if (j < args.length && names.length === 1 && isMany(args[j])) mark(many, keyOf(names[0]));
      });
    };
    // a function whose every result is a team returns a team: const who = (o) => o.owner
    for (const [k, f] of fns) {
      const body = (f as ts.ArrowFunction).body;
      const rets: ts.Expression[] = [];
      if (body && !ts.isBlock(body)) rets.push(body as ts.Expression);
      else if (body) { const v = (n: ts.Node) => { if (ts.isReturnStatement(n) && n.expression) rets.push(n.expression); if (!ts.isFunctionLike(n)) ts.forEachChild(n, v); }; ts.forEachChild(body, v); }
      if (rets.length && rets.every(isOne)) mark(results, k);
      if (rets.length && rets.every((r) => isNorm(r) || !isOne(r)) && rets.some(isNorm)) mark(normFns, k);
    }
    const visit = (n: ts.Node) => {
      namesOwnerField(n, (rec) => mark(ownerRec, keyOf(rec)));
      if (ts.isVariableDeclaration(n) && n.initializer) bind(n.name, n.initializer);
      if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken) bind(n.left, n.right);
      if (ts.isForOfStatement(n) && isMany(n.expression) && ts.isVariableDeclarationList(n.initializer)) {
        for (const d of n.initializer.declarations) for (const id of bindingIds(d.name)) mark(one, keyOf(id));
      }
      if (ts.isCallExpression(n)) {
        const f = strip(n.expression);
        if (ts.isIdentifier(f)) handTo(fns.get(keyOf(f)), n.arguments);
        if (ts.isArrowFunction(f) || ts.isFunctionExpression(f)) handTo(f, n.arguments);
        // a callback a list method calls on the teams of a list reads each as its first parameter
        if (ts.isPropertyAccessExpression(f) && EACH.has(f.name.text) && isMany(f.expression)) {
          for (const a of n.arguments) {
            const cb = strip(a);
            if (ts.isArrowFunction(cb) || ts.isFunctionExpression(cb)) {
              const ps = params(cb);
              const el = f.name.text === 'reduce' ? ps[1] : f.name.text === 'sort' || f.name.text === 'toSorted' ? [...(ps[0] ?? []), ...(ps[1] ?? [])] : ps[0];
              for (const id of el ?? []) mark(one, keyOf(id));
            }
          }
        }
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  // mapOfTeams: entries keyed by a team, [[team, v], ...] or teams.map((t) => [t, v])
  const mapOfTeams = (x: ts.Expression): boolean => {
    const u = strip(x);
    const pairKey = (p: ts.Expression) => { const q = strip(p); return ts.isArrayLiteralExpression(q) && !!q.elements[0] && !ts.isSpreadElement(q.elements[0]) && isOne(q.elements[0]) && !isNorm(q.elements[0]); };
    if (ts.isArrayLiteralExpression(u)) return u.elements.length > 0 && u.elements.every((el) => !ts.isSpreadElement(el) && pairKey(el));
    if (ts.isCallExpression(u) && ts.isPropertyAccessExpression(u.expression) && u.expression.name.text === 'map') {
      const cb = u.arguments[0] && strip(u.arguments[0]);
      if (cb && (ts.isArrowFunction(cb) || ts.isFunctionExpression(cb))) {
        if (isMany(u.expression.expression)) for (const id of params(cb)[0] ?? []) one.add(keyOf(id));
        const rs = returnsOf(cb);
        return rs.length > 0 && rs.every(pairKey);
      }
    }
    return false;
  };
  // collection: a Set or a Map the code built (const s = new Set(...)), or one it names as such by its type
  const collection = (x: ts.Expression): boolean => {
    const u = strip(x);
    const d = ts.isIdentifier(u) ? checker.getSymbolAtLocation(u)?.valueDeclaration : undefined;
    const init = d && ts.isVariableDeclaration(d) && d.initializer ? strip(d.initializer) : undefined;
    if (init && ts.isNewExpression(init) && ts.isIdentifier(init.expression) && ['Set', 'Map', 'WeakMap', 'WeakSet'].includes(init.expression.text)) return true;
    const ty = d && (ts.isVariableDeclaration(d) || ts.isParameter(d) || ts.isPropertyDeclaration(d)) ? d.type : undefined;
    return !!ty && ts.isTypeReferenceNode(ty) && ts.isIdentifier(ty.typeName) && ['Set', 'Map', 'ReadonlySet', 'ReadonlyMap'].includes(ty.typeName.text);
  };
  const out: string[] = [];
  // a test's assertion holds what the code made to the value it expects, which decides no identity
  const test = /\.(?:test|spec)\.[cm]?[jt]s\.ts$/.test(sf.fileName);
  const at = (n: ts.Node) => out.push(`${lineOf(n.getStart())}: ${n.getText().replace(/\s+/g, ' ').slice(0, 160)}`);
  const visit = (n: ts.Node): void => {
    // two teams compared as raw strings, or a team compared to anything but nobody: sameTeam, sameOwner
    if (ts.isBinaryExpression(n) && [ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken].includes(n.operatorToken.kind)) {
      if (!test && ((isOne(n.left) && !unset(n.right)) || (isOne(n.right) && !unset(n.left)))) return void at(n);
    }
    // an owner key built by hand: 'team:' + x (teamOwnerKey)
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.PlusToken && ts.isStringLiteralLike(strip(n.left)) && new RegExp(`(?:^|[^\\w-])${T}s?:$`, 'i').test((strip(n.left) as ts.StringLiteralLike).text)) return void at(n);
    // `team:${x}`
    if (ts.isTemplateExpression(n) && [n.head, ...n.templateSpans.slice(0, -1).map((s) => s.literal)].some((l) => new RegExp(`(?:^|[^\\w-])${T}s?:$`, 'i').test(l.text))) return void at(n);
    // the team key prefix spelled on its own: { team: 'team:' }
    if (ts.isStringLiteralLike(n) && new RegExp(`^${T}:$`, 'i').test(n.text) && !(ts.isPropertyAssignment(n.parent) && n.parent.name === n)) return void at(n);
    // a regular expression that reads a team prefix or suffix
    if (n.kind === ts.SyntaxKind.RegularExpressionLiteral && RX.test(n.getText())) return void at(n);
    // teams deduplicated or keyed as raw strings: new Set(owners), new Map(teams.map(...)), byTeam.get(owner), seen.add(team)
    // (team:payments and team:payments-team become two entries): key them by teamKey through lib/team.ts
    if (!test && ts.isNewExpression(n) && ts.isIdentifier(n.expression) && ['Set', 'Map'].includes(n.expression.text) && n.arguments?.[0] && (n.expression.text === 'Set' ? isMany(n.arguments[0]) : mapOfTeams(n.arguments[0]))) return void at(n);
    if (!test && ts.isCallExpression(n) && ts.isPropertyAccessExpression(strip(n.expression)) && ['add', 'has', 'set', 'get', 'delete'].includes((strip(n.expression) as ts.PropertyAccessExpression).name.text) && n.arguments[0] && isOne(n.arguments[0]) && !isNorm(n.arguments[0]) && collection((strip(n.expression) as ts.PropertyAccessExpression).expression)) return void at(n);
    if (ts.isPropertyAccessExpression(n) && n.name.text === 'length' && ts.isStringLiteralLike(strip(n.expression)) && new RegExp(`^${T}s?[-/:]?$`, 'i').test((strip(n.expression) as ts.StringLiteralLike).text)) return void at(n);
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(strip(n.expression))) {
      const f = strip(n.expression) as ts.PropertyAccessExpression;
      const m = f.name.text;
      // a team marker tested, found, cut or replaced: x.startsWith('team:')
      if (SHAPE.has(m) && n.arguments[0] && ts.isStringLiteralLike(strip(n.arguments[0])) && MARKER.test((strip(n.arguments[0]) as ts.StringLiteralLike).text)) return void at(n);
      // a team looked up in a list as a raw string: teams.includes(owner) misses team:payments-team among team:payments
      if (!test && LOOKUP.has(m) && (isMany(f.expression) || (n.arguments[0] && isOne(n.arguments[0]) && !isOne(f.expression)))) return void at(n);
      // a team cut, sliced, searched or case-folded
      const list = m === 'split' && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0]) && n.arguments[0].text === ',';
      if (SHAPE.has(m) && isOne(f.expression) && !list) return void at(n);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

// scriptOf: the code of a source, a Svelte component's scripts and template expressions (an {#each xs as x} reads as
// for (const x of xs)), with a map from its offsets back to the component's lines
function scriptOf(file: string, src: string): { code: string; lineOf: (p: number) => number } {
  const lineAt = (p: number) => src.slice(0, p).split('\n').length;
  if (!file.endsWith('.svelte')) return { code: src, lineOf: lineAt };
  const ast = parse(src, { modern: true }) as unknown as Record<string, unknown>;
  const parts: { at: number; from: number; text: string }[] = [];
  let code = '';
  const add = (from: number, text: string) => { parts.push({ at: code.length, from, text }); code += text + '\n'; };
  type R = { start: number; end: number };
  const slice = (r: R) => src.slice(r.start, r.end);
  for (const s of [ast.module, ast.instance] as ({ content: R } | null)[]) if (s) add(s.content.start, slice(s.content));
  const seen = new Set<unknown>();
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object' || seen.has(n)) return;
    seen.add(n);
    if (Array.isArray(n)) return void n.forEach(visit);
    const o = n as Record<string, unknown>;
    if (o.type === 'Script' || o.type === 'StyleSheet') return;
    if (o.type === 'EachBlock' && o.expression && o.context) {
      const e = o.expression as R, c = o.context as R;
      add(c.start, `for (const ${slice(c)} of (${slice(e)}));`);
    } else {
      for (const k of ['expression', 'test', 'tag']) {
        const e = o[k] as R | undefined;
        if (e && typeof e === 'object' && typeof e.start === 'number' && typeof e.end === 'number' && !('type' in e && (e as { type: string }).type === 'Identifier' && k === 'tag')) add(e.start, `(${slice(e)});`);
      }
    }
    for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata' && v && typeof v === 'object') visit(v);
  };
  visit(ast.fragment);
  const lineOf = (p: number) => {
    let part = parts[0];
    for (const x of parts) if (x.at <= p) part = x;
    return part ? lineAt(part.from) + code.slice(part.at, p).split('\n').length - 1 : 1;
  };
  return { code, lineOf };
}

it('a team is read, compared and keyed by lib/team.ts only (RC38)', () => {
  const files = walk(ROOT).filter((f) => /\.(ts|mjs|svelte)$/.test(f) && !f.endsWith('.d.ts') && f !== TEAM_LIB);
  expect(files.length, 'sources read').toBeGreaterThan(500);
  const read = new Map(files.map((f) => [f + '.ts', scriptOf(f, readFileSync(f, 'utf8'))]));
  const prog = programOf(new Map([...read].map(([f, s]) => [f, s.code])));
  const checker = prog.getTypeChecker();
  const bad: string[] = [];
  for (const [f, s] of read) for (const b of teamResolvers(prog.getSourceFile(f)!, checker, s.lineOf)) bad.push(`${relative(ROOT, f.slice(0, -3))}:${b}`);
  expect(bad, 'a team read outside lib/team.ts: read, normalise, compare and key it through sameTeam, sameOwner, teamKey and teamOwnerKey').toEqual([]);
}, 180_000);

it('the rule catches every shape a local team resolver has taken, and passes the one module', () => {
  // @T stands for the word, so this file never reads as a resolver itself
  const w = (s: string) => s.replaceAll('@T', T);
  const resolvers = (src: string) => {
    const prog = programOf(new Map([['/x.ts', src]]));
    return teamResolvers(prog.getSourceFile('/x.ts')!, prog.getTypeChecker(), (p) => src.slice(0, p).split('\n').length);
  };
  const caught = [
    'const k = `@T:${v}`;', "who.includes(`@T:${t}`)", "if (k.startsWith('@T:')) return k.slice(5);", "const n = '@T-'.length;",
    "x.replace(/^@T-/, '')", "x.replace(/^(@T|dri|service):/, '')", "w.replace(/^(@T|role|user):/, '$1 ')", '/^(@T|dri):/.test(label)',
    "s.replace(/\\b@T:([a-z0-9][\\w-]*)/g, '@T $1')", "x.replace(/-@T$/, '')", "x.replace(/(?:[-/\\s]+@T)+$/, '')",
    "l.owner?.startsWith('@T:external/')", "@T.split('/')[1]", "@TKey.slice(@TKey.indexOf(':') + 1)", "if (gw.owner !== model?.@T) go();",
    "const k = '@T:' + v;", "const SK = { domain: 'dom:', @T: '@T:' };", 'f.affected.rows.filter((it) => it.owner === owner)',
    'if (a.ownerKey !== b.owner) go();',
    // RC38 (second review): a loose comparison, an alias, a list lookup, a cut, a callback over a list of teams
    'if (a.owner == b.owner) go();', 'const o = it.owner; if (o === me) go();', 'owners.includes(it.owner)', 'x.owner.slice(5)',
    'const mine = scope.@Ts.includes(e.owner);', '(ts ?? []).some((t) => @Ts.includes(t))', 'const t = actor().@Ts; t.includes(PLATFORM);',
    'const w = { v: it.owner }; w.v.toLowerCase();', 'const { owner: o } = it; o === me;', 'const g = (s) => s.toLowerCase(); g(it.@T);',
    'for (const t of row.@Ts) if (t === me) go();', 'const ks = [a.owner, b.owner]; ks.includes(x);', "if (owner === 'external/stripe') go();",
    'if (@TKey(a) === @TKey(b)) go();', 'const who = (o) => o.owner; if (who(x) === me) go();', "const ws = owner.split('/');",
    // RC38 debt 3: teams deduplicated or keyed as raw strings, and an owner field's value parsed by hand
    'const owners = [...new Set(A.map((it) => it.owner).filter((o) => !!o))];', 'const c = [...new Set([...@Ts, ...(cur ? [cur] : [])])];',
    'const seen = new Set(); seen.add(it.owner);', 'const by = new Map(rows.map((r) => [r.owner, r]));', 'const m: Map<string, number> = x; m.get(it.@T);',
    "const own = plan.fields.find((f) => f.field === 'service.owner')?.value ?? ''; const o = own.includes(':') ? own.split(/:(.*)/s)[1] : own;",
    "const r = fields.filter((f) => f.field === field).map((f) => f.field === 'service.owner' && f.value.includes(':') ? f.value.split(/:(.*)/s) : ['', f.value]);",
  ];
  for (const c of caught) expect(resolvers(w(c)), w(c)).not.toEqual([]);
  const clean = [
    'const own = sameTeam(t, @T);', '@TKey(owner)', 'sameOwner(it.owner, owner)', '// a \'-@T\' suffix',
    '/^(services|@Ts|people)$/.test(s)', "r.replace(/(owners|@Ts)\\/x/, '')", "'@T-' + i", '`@T-${i}`', 'const t = a / @T.length / b;',
    "if (owner === '') go();", "const ts = owner.split(',');", 'const o = owner.trim();', "const f = ['@Ts:'];", 'if (it.owner == null) go();', '@Ts.some((t) => sameTeam(t, owner))',
    'const s = new Set(names); s.add(name);', 'const by = new Map(); for (const t of @Ts) { const k = @TKey(t); by.set(k, t); }', 'const u = new Set(@Ts.map((t) => @TKey(t)));',
    "const kf = (x) => x.group ?? (b ? @TKey(x.@T || x.owner || '') : x.domain); const g = new Map(); const k = kf(x); g.set(k, []);", "const v = fields.find((f) => f.field === 'service.domain')?.value; v.split('.');", 'const ks = new Set(rows.map((r) => r.id));',
  ];
  for (const c of clean) expect(resolvers(w(c)), w(c)).toEqual([]);
});
