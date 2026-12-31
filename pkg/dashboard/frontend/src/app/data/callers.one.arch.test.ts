// RC10: who calls a service is ONE served set (pkg/facts Callers: service.callers, external.callers), the declared
// dependents, the callers a source observed and the routes through it, each once, and each row carries how its caller
// reads (callerOfRow: its state, domain, range and how the call is known). A page that joins its own (declared dependents
// plus the fleet map's hop -1, the edges into a focus, a dress map by name) says a second set beside it. Two guards hold
// it, keyed by what the code does, never by a name:
// - the compiler: the service model carries no caller list and no dress of its own, and the client's service detail has
//   no declared dependents to read (checked with the real types, so no spelling, alias or destructuring reaches them);
// - every module and component (tests too): a served relation's endpoint (its to or its from, an entity reference read by
//   key, label or name, however the relation is reached: a parameter, a loop variable, an element, a destructured to) is
//   picked by: compared (===, !==), looked up (Set.has, includes, Map.get, an index or a computed key), switched on or
//   grouped by (groupBy). Picking relations by the endpoint they go TO with no pick on the endpoint they come FROM in the
//   same condition (an if's, a ternary's, a loop's) or the same callback is a read of who calls that endpoint, a caller
//   set of its own, whether it is a filter, a for-of loop, a reduce, a forEach or Object.groupBy;
// - the compiler again: the service detail always serves the callers it hides (hiddenDependents, 0 when none), so no
//   page stands in a count of its own for an omitted one.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { join } from 'node:path';
import { sources, parsed, lineOf, unwrap, SRC } from '../arch.testkit.ts';

const IDS = new Set(['key', 'label', 'name']);
const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken, ts.SyntaxKind.InKeyword]);
const LOOKUPS = new Set(['has', 'includes', 'get', 'indexOf', 'startsWith', 'endsWith', 'localeCompare']);

// endsIn: each read of a relation's endpoint by its reference in sf (<x>.to.key, <x>?.from?.label, and a destructured to
// read as to.name), with the end it reads
function endsIn(sf: ts.SourceFile): Map<ts.Node, 'to' | 'from'> {
  const bound = new Map<string, 'to' | 'from'>(); // a name a destructuring binds to an endpoint ({ to }, { from: f })
  const bind = (n: ts.Node) => {
    if (ts.isBindingElement(n) && ts.isIdentifier(n.name)) { const p = (n.propertyName && ts.isIdentifier(n.propertyName) ? n.propertyName : n.name).text; if (p === 'to' || p === 'from') bound.set(n.name.text, p); }
    ts.forEachChild(n, bind);
  };
  bind(sf);
  const out = new Map<ts.Node, 'to' | 'from'>();
  const visit = (n: ts.Node) => {
    if (ts.isPropertyAccessExpression(n) && IDS.has(n.name.text)) {
      const end = unwrap(n.expression);
      if (ts.isPropertyAccessExpression(end) && (end.name.text === 'to' || end.name.text === 'from')) out.set(n, end.name.text);
      else if (ts.isIdentifier(end) && bound.has(end.text)) out.set(n, bound.get(end.text)!);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

// pickScope: where an endpoint read picks relations, the condition or callback it picks in; null when the read is no pick
// (a value shown, drawn or passed on)
function pickScope(read: ts.Node): ts.Node | null {
  let picks = false;
  for (let c: ts.Node = read, p = read.parent; p; c = p, p = p.parent) {
    if (ts.isBinaryExpression(p) && EQ.has(p.operatorToken.kind)) picks = true;
    if (ts.isCallExpression(p) && ts.isPropertyAccessExpression(p.expression) && LOOKUPS.has(p.expression.name.text) && (p.arguments.includes(c as ts.Expression) || p.expression.expression === c)) picks = true;
    if (ts.isElementAccessExpression(p) && p.argumentExpression === c) picks = true;
    if (ts.isComputedPropertyName(p) || (ts.isSwitchStatement(p) && p.expression === c) || (ts.isCaseClause(p) && p.expression === c)) picks = true;
    // a callback grouping by it (Object.groupBy, Map.groupBy): what it answers is the key relations are grouped by
    if (ts.isArrowFunction(p) && p.body === c && ts.isCallExpression(p.parent) && ts.isPropertyAccessExpression(p.parent.expression) && p.parent.expression.name.text === 'groupBy') picks = true;
    if (((ts.isIfStatement(p) || ts.isWhileStatement(p) || ts.isConditionalExpression(p)) && (p as { expression?: ts.Node; condition?: ts.Node }).expression === c) || (ts.isConditionalExpression(p) && p.condition === c)) return picks ? c : null;
    if (ts.isFunctionLike(p) || ts.isSourceFile(p)) return picks ? p : null;
  }
  return null;
}

export function offenders(sf: ts.SourceFile): string[] {
  const ends = endsIn(sf);
  const scopes = new Map<ts.Node, Set<'to' | 'from'>>(), first = new Map<ts.Node, ts.Node>();
  for (const [read, end] of ends) {
    const s = pickScope(read);
    if (!s) continue;
    if (!scopes.has(s)) { scopes.set(s, new Set()); first.set(s, read); }
    scopes.get(s)!.add(end);
  }
  return [...scopes].filter(([, e]) => e.has('to') && !e.has('from')).map(([s]) => lineOf(sf, first.get(s)!));
}

it('no module or component picks the relations into a service as its callers: the served callers are the one set (RC10)', { timeout: 60000 }, () => {
  const bad = sources().flatMap(({ sf }) => offenders(sf));
  expect(bad, 'say who calls a service with the served service.callers rows (callerOfRow), never the relations into it').toEqual([]);
});

it('the rule sees the relations into a focus however they are picked', () => {
  const hits = (code: string) => offenders(parsed('x.ts', code)).length;
  expect(hits("const c = (nb?.edges ?? []).filter((e) => e.relation === 'dependency' && (e.to?.label === svc || e.to?.key === k)).map((e) => e.from);")).toBe(1);
  expect(hits('const d = Object.fromEntries(nb.edges.filter((e) => e.to?.key === x.key && e.from).map((e) => [e.from!.label, 1]));')).toBe(1);
  expect(hits('const n = rels.some(function (r) { return key === r.to.name; });')).toBe(1);
  // however the set is rebuilt: a for-of loop, a reduce, a forEach, a destructured to, a lookup, a switch, Object.groupBy
  expect(hits('const out = []; for (const e of edges) if (e.to.key === k) out.push(e.from);')).toBe(1);
  expect(hits('const m = edges.reduce((acc, e) => { (acc[e.to.key] ??= []).push(e.from); return acc; }, {});')).toBe(1);
  expect(hits('const m = edges.reduce((acc, e) => ({ ...acc, [e.to.label]: e.from }), {});')).toBe(1);
  expect(hits('edges.forEach((e) => { if (keys.has(e.to.key)) out.add(e.from); });')).toBe(1);
  expect(hits('const c = edges.filter(({ to }) => to.key === k); const d = rels.filter(({ to: t, from }) => t.name === k && !!from);')).toBe(2);
  expect(hits('const g = Object.groupBy(edges, (e) => e.to.key); switch (r.to.name) { case k: out.push(r.from); }')).toBe(2);
  // a relation picked by both of its ends is one relation, never a caller set; a drawing's own edges name no reference
  expect(hits('const r = rel.find((x) => x.from?.key === me && x.to?.key === key); const e = c.edges.filter((y) => y.to === id);')).toBe(0);
  // an endpoint shown or drawn picks nothing: its links, its label, its length
  expect(hits('const l = edges.map((e) => [nm.get(e.from.key), nm.get(e.to.key)]); const p = it.provider?.label || e?.to.label; xs.sort((a, b) => b.to.label.length - a.to.label.length);')).toBe(0);
});

it('the service model carries no caller list or dress of its own, and the service detail no declared dependents (checked with the real types)', () => {
  const at = join(SRC, 'app', 'data', '__callers_one__.ts');
  const code = [
    "import type { ServiceModel } from './api/entity.ts'; import type { ServiceEntityDetail } from '../../lib/api.ts';", 'declare const m: ServiceModel; declare const d: ServiceEntityDetail;',
    'export const a = m.consumers;', 'export const b = m.seenCallers;', 'export const c = m.routedBy;', 'export const e = m.callerDress;',
    'export const f = d.service.dependents;', 'export const { dependentsStatus: g } = d.service;', 'export const h: string = m.callers.key;',
    // the callers it hides are always served (0 when none): this line compiles, so no reader stands in a count for an omitted one
    'export const i: number = d.service.hiddenDependents;',
  ].join('\n');
  const opts: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true, types: [] };
  const host = ts.createCompilerHost(opts);
  const read = host.readFile.bind(host), exists = host.fileExists.bind(host), get = host.getSourceFile.bind(host);
  host.readFile = (f) => (f === at ? code : read(f));
  host.fileExists = (f) => f === at || exists(f);
  host.getSourceFile = (f, v, e, c) => (f === at ? ts.createSourceFile(f, code, v) : get(f, v, e, c));
  const program = ts.createProgram([at], opts, host);
  const errs = ts.getPreEmitDiagnostics(program, program.getSourceFile(at)).filter((d) => d.file?.fileName === at).map((d) => d.file!.getLineAndCharacterOfPosition(d.start!).line + 1);
  expect([...new Set(errs)].sort()).toEqual([3, 4, 5, 6, 7, 8]);
});
