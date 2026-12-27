// RC10: who calls a service is ONE served set (pkg/facts Callers: service.callers, external.callers), the declared
// dependents, the callers a source observed and the routes through it, each once, and each row carries how its caller
// reads (callerOfRow: its state, domain, range and how the call is known). A page that joins its own (declared dependents
// plus the fleet map's hop -1, the edges into a focus, a dress map by name) says a second set beside it. Two guards hold
// it, keyed by what the code does, never by a name:
// - the compiler: the service model carries no caller list and no dress of its own, and the client's service detail has
//   no declared dependents to read (checked with the real types, so no spelling, alias or destructuring reaches them);
// - every module and component (tests too): a served relation (its endpoints are entity references, read by key, label
//   or name) picked by the endpoint it goes TO without the endpoint it comes FROM being fixed in the same predicate is a
//   read of who calls that endpoint, a caller set of its own.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { join } from 'node:path';
import { sources, parsed, lineOf, unwrap, SRC } from '../arch.testkit.ts';

const PREDICATES = new Set(['filter', 'find', 'findIndex', 'findLast', 'some', 'every']);
const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken]);
// endOf: the endpoint (to or from) of param an expression reads by its reference: <param>.to.key, <param>?.from?.label
const endOf = (e: ts.Expression, param: string): string => {
  const u = unwrap(e);
  if (!ts.isPropertyAccessExpression(u) || !['key', 'label', 'name'].includes(u.name.text)) return '';
  const end = unwrap(u.expression);
  return ts.isPropertyAccessExpression(end) && ts.isIdentifier(unwrap(end.expression)) && (unwrap(end.expression) as ts.Identifier).text === param ? end.name.text : '';
};

export function offenders(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && PREDICATES.has(n.expression.name.text)) {
      const a0 = n.arguments[0];
      const f = a0 && (ts.isArrowFunction(a0) || ts.isFunctionExpression(a0)) ? a0 : undefined;
      const p = f?.parameters[0]?.name;
      if (f && p && ts.isIdentifier(p)) {
        const ends = new Set<string>();
        const scan = (x: ts.Node) => { if (ts.isBinaryExpression(x) && EQ.has(x.operatorToken.kind)) [x.left, x.right].forEach((s) => ends.add(endOf(s, p.text))); ts.forEachChild(x, scan); };
        scan(f.body);
        if (ends.has('to') && !ends.has('from')) bad.push(lineOf(sf, n));
      }
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component picks the relations into a service as its callers: the served callers are the one set (RC10)', () => {
  const bad = sources().flatMap(({ sf }) => offenders(sf));
  expect(bad, 'say who calls a service with the served service.callers rows (callerOfRow), never the relations into it').toEqual([]);
});

it('the rule sees the relations into a focus however they are picked', () => {
  const hits = (code: string) => offenders(parsed('x.ts', code)).length;
  expect(hits("const c = (nb?.edges ?? []).filter((e) => e.relation === 'dependency' && (e.to?.label === svc || e.to?.key === k)).map((e) => e.from);")).toBe(1);
  expect(hits('const d = Object.fromEntries(nb.edges.filter((e) => e.to?.key === x.key && e.from).map((e) => [e.from!.label, 1]));')).toBe(1);
  expect(hits('const n = rels.some(function (r) { return key === r.to.name; });')).toBe(1);
  // a relation picked by both of its ends is one relation, never a caller set; a drawing's own edges name no reference
  expect(hits('const r = rel.find((x) => x.from?.key === me && x.to?.key === key); const e = c.edges.filter((y) => y.to === id);')).toBe(0);
});

it('the service model carries no caller list or dress of its own, and the service detail no declared dependents (checked with the real types)', () => {
  const at = join(SRC, 'app', 'data', '__callers_one__.ts');
  const code = [
    "import type { ServiceModel } from './api/entity.ts'; import type { ServiceEntityDetail } from '../../lib/api.ts';", 'declare const m: ServiceModel; declare const d: ServiceEntityDetail;',
    'export const a = m.consumers;', 'export const b = m.seenCallers;', 'export const c = m.routedBy;', 'export const e = m.callerDress;',
    'export const f = d.service.dependents;', 'export const { dependentsStatus: g } = d.service;', 'export const h: string = m.callers.key;',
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
