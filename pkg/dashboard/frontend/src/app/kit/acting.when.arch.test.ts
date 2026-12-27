// RC85: a permission answer (kit/acting.ts May: loading, allowed or refused; Access: loading, change, view or propose) is
// read through when(), whose handlers name every state, so tsc fails a caller that leaves loading out. A caller that
// compares the state itself (m.may === 'allowed', a.may !== 'change', switch (m.may)) collapses the states it does not
// name into the other branch: loading reads as refused (an ask drawn, a form read-only, a command dropped) or as allowed.
// This walks every module and component (tests too) and fails any comparison of a .may (or a bare may) with a string, and
// any switch on one, anywhere outside acting.ts, whatever the value is named or wherever it came from (a prop, a derived
// value, an array element). PERM_SRC points it at another checkout (the pre-fix tree) to show it fails there.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';
import { when, type May } from './acting.ts';

const SRC = process.env.PERM_SRC ? resolve(process.env.PERM_SRC) : resolve(__dirname, '..', '..');
const ACTING = join(SRC, 'app', 'kit', 'acting.ts');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });

// the state of an answer: x.may, x?.may, x!.may, (x).may, or a bare may (a destructured one)
const isState = (e: ts.Expression): boolean => {
  while (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e)) e = e.expression;
  return (ts.isPropertyAccessExpression(e) && e.name.text === 'may') || (ts.isIdentifier(e) && e.text === 'may');
};
const isText = (e: ts.Expression) => ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e);
const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken]);

function offenders(rel: string, code: string): string[] {
  const sf = ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const bad: string[] = [];
  const at = (n: ts.Node) => `${rel}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} ${n.getText(sf).slice(0, 90)}`;
  const visit = (n: ts.Node) => {
    if (ts.isBinaryExpression(n) && EQ.has(n.operatorToken.kind) && ((isState(n.left) && isText(n.right)) || (isState(n.right) && isText(n.left)))) bad.push(at(n));
    if (ts.isSwitchStatement(n) && isState(n.expression)) bad.push(at(n.expression));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

// a component's scripts and every template expression, as one TypeScript text (an @const is a declaration too, and an
// {#if} condition is read with the rest)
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

it('no permission state is compared or switched on outside acting.ts: every caller reads it through when() (RC85)', () => {
  const files = walk(SRC).filter((p) => /\.(ts|svelte)$/.test(p) && !p.endsWith('.d.ts') && p !== ACTING && !p.includes(join('lib', 'generated')));
  const bad = files.flatMap((f) => offenders(relative(SRC, f), codeOf(f, readFileSync(f, 'utf8'))));
  expect(bad, "read the answer with when(m, { loading, allowed, refused }), never m.may === '…'").toEqual([]);
}, 120_000);

// the compiler half: when() takes a value or a handler for every state, so a caller that leaves loading out does not
// type-check (svelte-check runs tsc over this file; the expect-error fails it the day when() stops requiring the arm)
it('when() answers every state, and tsc refuses a caller that leaves one out (RC85)', () => {
  const reading = { may: 'loading', why: 'Pacto is still reading who may act on it.', who: '' } as May;
  const refusedM = { may: 'refused', why: 'Only team payments can publish it.', who: 'payments', ask: 'draft' } as May;
  expect(when(reading, { loading: 'busy', allowed: 'go', refused: (r) => r.ask })).toBe('busy');
  expect(when(refusedM, { loading: 'busy', allowed: 'go', refused: (r) => r.ask })).toBe('draft');
  // @ts-expect-error loading is left out
  expect(when(reading, { allowed: true, refused: false })).toBeUndefined();
});
