// RC10 (debt): a test fixture that feeds a client model a field the model no longer has looks like it exercises that field
// and feeds nothing: the caller dress a service model carried before its callers became the served set, the phase an
// outcome is never read from. A cast to never hides it from the compiler, so this reads every module and test the
// compiler would (the real program over src) and fails any object literal cast to never (or built by a function of the
// same module, or bound to a name cast to never) whose properties the model it is handed to, wherever it lands (a
// parameter, a mock's answer, a variable used as one), does not declare. It is keyed by the type it lands in, a model of
// the data layer (a type declared by a module of src/app/data), never by the fixture's name or the test's file.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { readdirSync, statSync } from 'node:fs';
import { join, sep } from 'node:path';
import { SRC } from '../arch.testkit.ts';

const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const DATA = `${sep}app${sep}data${sep}`;

// literalOf: the object literal a value is: itself, the literal a same-module function returns, or none
function literalOf(e: ts.Expression, ch: ts.TypeChecker): ts.ObjectLiteralExpression | null {
  let u = e;
  while (ts.isParenthesizedExpression(u) || ts.isAsExpression(u) || ts.isSatisfiesExpression(u)) u = u.expression;
  if (ts.isObjectLiteralExpression(u)) return u;
  if (ts.isCallExpression(u) && ts.isIdentifier(u.expression)) {
    const d = ch.getSymbolAtLocation(u.expression)?.valueDeclaration;
    const fn = d && ts.isVariableDeclaration(d) && d.initializer && ts.isArrowFunction(d.initializer) ? d.initializer : d && ts.isFunctionDeclaration(d) ? d : null;
    if (fn?.body && !ts.isBlock(fn.body)) return literalOf(fn.body, ch);
    const r = fn?.body && ts.isBlock(fn.body) ? fn.body.statements.find(ts.isReturnStatement) : undefined;
    if (r?.expression) return literalOf(r.expression, ch);
  }
  return null;
}

// landsIn: the type a cast lands in: where it is written, else (a name bound to it) where that name is used
function landsIn(n: ts.AsExpression, ch: ts.TypeChecker, sf: ts.SourceFile): ts.Type | undefined {
  const at = ch.getContextualType(n);
  const v = n.parent;
  if (at || !ts.isVariableDeclaration(v) || !ts.isIdentifier(v.name)) return at;
  const name = v.name, sym = ch.getSymbolAtLocation(name);
  let found: ts.Type | undefined;
  const use = (x: ts.Node) => { if (!found && ts.isIdentifier(x) && x !== name && ch.getSymbolAtLocation(x) === sym) found = ch.getContextualType(x); if (!found) ts.forEachChild(x, use); };
  use(sf);
  return found;
}

export function deadFields(files: string[]): string[] {
  const program = ts.createProgram(files, { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true, resolveJsonModule: true, types: [] });
  const ch = program.getTypeChecker();
  const bad: string[] = [];
  for (const sf of program.getSourceFiles()) {
    if (!files.includes(sf.fileName)) continue;
    const visit = (n: ts.Node) => {
      if (ts.isAsExpression(n) && n.type.kind === ts.SyntaxKind.NeverKeyword) {
        const lit = literalOf(n.expression, ch), to = landsIn(n, ch, sf);
        const model = to && ch.getNonNullableType(to);
        const decl = model && (model.aliasSymbol ?? model.getSymbol())?.declarations?.[0]?.getSourceFile().fileName;
        if (lit && model && decl && decl.includes(DATA) && !/\.test\.ts$|testkit/.test(decl) && model.getProperties().length && !ch.getIndexInfosOfType(model).length) {
          const has = new Set(model.getProperties().map((p) => p.name));
          const extra = lit.properties.flatMap((p) => (p.name && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) && !has.has(p.name.text) ? [p.name.text] : []));
          if (extra.length) bad.push(`${sf.fileName.slice(SRC.length + 1)}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} feeds ${ch.typeToString(model).slice(0, 40)} ${extra.join(', ')}, which it does not declare`);
        }
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  return bad;
}

it('no fixture feeds a client model a field it does not declare behind a cast to never (RC10)', { timeout: 300000 }, () => {
  const files = walk(SRC).filter((f) => f.endsWith('.ts') && !f.includes(`${sep}generated${sep}`));
  expect(deadFields(files), 'build the fixture from the fields the model declares: a field it lost is a test of nothing').toEqual([]);
});
