// RC85: a permission answer is a union (kit/acting.ts May: loading, allowed or refused) with no boolean, so no caller reads
// "not allowed yet" as a refusal. tsc fails a typed .allowed read; this walks every module and component (tests too) and
// fails any .allowed read on a permission answer the compiler cannot see through (an any, a cast, a JSON row): a read of
// the call itself (may(...).allowed), or of a name bound to one (const m = $derived(canAct(...)); m.allowed). The answers
// are every function acting.ts exports that returns May, read from acting.ts itself, so a new one is covered at once.
// PERM_SRC points it at another checkout (the pre-fix tree) to show it fails there.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = process.env.PERM_SRC ? resolve(process.env.PERM_SRC) : resolve(__dirname, '..', '..');
const ACTING = join(SRC, 'app', 'kit', 'acting.ts');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });

// the permission answers: every function (declared, or a const arrow) whose return type names May, or whose body is
// another answer (permOf = (id) => canAct(ref, id)), over every file to a fixpoint: acting.ts's own and every wrapper
function answers(files: [string, string][]): Set<string> {
  const out = new Set<string>();
  const sfs = files.map(([rel, code]) => ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS));
  const returnsMay = (sf: ts.SourceFile, t: ts.TypeNode | undefined) => !!t && /\bMay\b/.test(t.getText(sf));
  for (let grew = true; grew;) {
    grew = false;
    const add = (n: string) => { if (!out.has(n)) { out.add(n); grew = true; } };
    for (const sf of sfs) {
      const visit = (n: ts.Node) => {
        if (ts.isFunctionDeclaration(n) && n.name && returnsMay(sf, n.type)) add(n.name.text);
        if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && (ts.isArrowFunction(n.initializer) || ts.isFunctionExpression(n.initializer))) {
          const f = n.initializer;
          if (returnsMay(sf, f.type) || (ts.isArrowFunction(f) && !ts.isBlock(f.body) && isCall(f.body, out))) add(n.name.text);
        }
        ts.forEachChild(n, visit);
      };
      visit(sf);
    }
  }
  return out;
}
const isCall = (e: ts.Expression, names: Set<string>) => { const u = unwrap(e); return ts.isCallExpression(u) && ts.isIdentifier(u.expression) && names.has(u.expression.text); };

// the calls a value comes through on its way from an answer: $derived(x), await x, (x), x as T, x!
const unwrap = (e: ts.Expression): ts.Expression => {
  for (;;) {
    if (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isNonNullExpression(e) || ts.isAwaitExpression(e) || ts.isSatisfiesExpression(e)) e = e.expression;
    else if (ts.isCallExpression(e) && ts.isIdentifier(e.expression) && /^\$derived/.test(e.expression.text) && e.arguments.length === 1) e = e.arguments[0];
    else return e;
  }
};

function offenders(rel: string, code: string, names: Set<string>): string[] {
  const sf = ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const isAnswer = (e: ts.Expression) => isCall(e, names);
  const bound = new Set<string>();
  const bind = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && isAnswer(n.initializer)) bound.add(n.name.text); ts.forEachChild(n, bind); };
  bind(sf);
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isPropertyAccessExpression(n) && n.name.text === 'allowed') {
      const r = unwrap(n.expression);
      if (isAnswer(r) || (ts.isIdentifier(r) && bound.has(r.text))) bad.push(`${rel}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} ${n.getText(sf).slice(0, 80)}`);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

// a component's scripts and every template expression, as one TypeScript text (an @const is a declaration too)
function codeOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
  const parts = [ast.module, ast.instance].filter(Boolean).map((s) => src.slice(s!.content.start, s!.content.end));
  const seen = (n: unknown): void => {
    if (!n || typeof n !== 'object') return;
    type Span = { start: number; end: number };
    const o = n as { type?: string; expression?: Span; test?: Span; declaration?: Span };
    if (o.type === 'ConstTag' && o.declaration) parts.push(`const ${src.slice(o.declaration.start, o.declaration.end)};`);
    else if (o.expression && typeof o.expression.start === 'number') parts.push(`(${src.slice(o.expression.start, o.expression.end)});`);
    // an {#if} or {:else if} condition is its test
    if (o.test && typeof o.test.start === 'number') parts.push(`(${src.slice(o.test.start, o.test.end)});`);
    for (const v of Object.values(o)) if (v && typeof v === 'object') Array.isArray(v) ? v.forEach(seen) : seen(v);
  };
  seen(ast.fragment);
  return parts.join('\n');
}

it('no .allowed is read on a permission answer anywhere outside acting.ts (RC85)', () => {
  const files = walk(SRC).filter((p) => /\.(ts|svelte)$/.test(p) && !p.endsWith('.d.ts') && !p.includes(join('lib', 'generated'))).map((f): [string, string] => [relative(SRC, f), codeOf(f, readFileSync(f, 'utf8'))]);
  const names = answers(files);
  // the answers every control reads: the rule holds over them, not over nothing
  for (const f of ['may', 'mayNow', 'canAct', 'actMay', 'mayOf', 'mayWithdraw', 'mayDraft', 'mayDel']) expect(names.has(f), f).toBe(true);
  const bad = files.filter(([rel]) => join(SRC, rel) !== ACTING).flatMap(([rel, code]) => offenders(rel, code, names));
  expect(bad, 'read the answer\'s m.may (loading, allowed or refused), never a boolean').toEqual([]);
}, 120_000);
