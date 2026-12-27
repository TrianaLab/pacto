// RC10: who calls a service is ONE served set (pkg/facts Callers: service.callers, external.callers), the declared
// dependents, the callers a source observed and the routes through it, each once. A page that joins its own (declared
// dependents plus routedBy, the fleet map's hop -1 minus the declared ones, dependents.total as the count) says a second
// set beside it. Two guards hold it: the service model carries no caller list (only how each served caller is dressed),
// checked with the real types, and no module or component counts the declared dependents (dependents.total) itself.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { join } from 'node:path';
import { sources, parsed, lineOf, unwrap, SRC } from '../arch.testkit.ts';

export function offenders(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    // a count of the declared dependents: <x>.dependents.total, <x>.dependents?.total
    if (ts.isPropertyAccessExpression(n) && n.name.text === 'total') {
      const o = unwrap(n.expression);
      if (ts.isPropertyAccessExpression(o) && o.name.text === 'dependents') bad.push(lineOf(sf, n));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component counts the declared dependents as a service\'s consumers (RC10)', () => {
  const bad = sources().flatMap(({ sf }) => offenders(sf));
  expect(bad, 'say who calls a service with the served service.callers (ServiceModel callers), never a count of its own').toEqual([]);
});

it('the rule sees a count of the declared dependents however it is reached', () => {
  expect(offenders(parsed('x.ts', 'const a = svc?.dependents?.total ?? 0; const b = (s.dependents!).total; const c = s.dependents.items;'))).toHaveLength(2);
});

it('the service model carries no caller list of its own: a page reads the served callers (checked with the real types)', () => {
  const at = join(SRC, 'app', 'data', '__callers_one__.ts');
  const code = [
    "import type { ServiceModel } from './api/entity.ts';", 'declare const m: ServiceModel;',
    'export const a = m.consumers;', 'export const b = m.seenCallers;', 'export const c = m.routedBy;', 'export const d: string = m.callers.key;',
  ].join('\n');
  const opts: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true, types: [] };
  const host = ts.createCompilerHost(opts);
  const read = host.readFile.bind(host), exists = host.fileExists.bind(host), get = host.getSourceFile.bind(host);
  host.readFile = (f) => (f === at ? code : read(f));
  host.fileExists = (f) => f === at || exists(f);
  host.getSourceFile = (f, v, e, c) => (f === at ? ts.createSourceFile(f, code, v) : get(f, v, e, c));
  const program = ts.createProgram([at], opts, host);
  const errs = ts.getPreEmitDiagnostics(program, program.getSourceFile(at)).filter((d) => d.file?.fileName === at).map((d) => d.file!.getLineAndCharacterOfPosition(d.start!).line + 1);
  expect([...new Set(errs)].sort()).toEqual([3, 4, 5]);
});
