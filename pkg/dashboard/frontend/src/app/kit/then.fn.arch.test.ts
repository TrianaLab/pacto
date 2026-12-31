// A promise handler is a function written at the call: `.then(f)`, `.then((x) => g(x))`, never `.then(g(x))`. A call in
// that place runs at once, outside the promise, so whatever it throws escapes as a page error, and what it returns (a
// promise, an array, undefined) is no handler: the promise ignores it and the chain passes its value through unhandled.
// LadderPanel's cycle check wrote `Promise.resolve().then(mapRefusals(m, x))`, and the paths walk met its throw as
// "Cannot read properties of null (reading 'id')". This fails every module and component (tests too) that passes a call
// (or a `new`) as the handler of then, catch or finally.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

const HANDLERS = new Set(['then', 'catch', 'finally']);

export function calledHandlers(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && HANDLERS.has(n.expression.name.text)
      && n.arguments.some((a) => { const u = unwrap(a); return ts.isCallExpression(u) || ts.isNewExpression(u); })) bad.push(lineOf(sf, n));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('a promise handler is a function, never a call made at once (then, catch, finally)', () => {
  const bad = sources((rel) => rel.endsWith('then.fn.arch.test.ts')).flatMap(({ sf }) => calledHandlers(sf));
  expect(bad, 'write the handler as a function: .then(() => g(x)) runs g inside the promise, where its throw is the chain\'s').toEqual([]);
});

it('the rule sees a call passed as a handler, and passes a function', () => {
  const hits = (code: string) => calledHandlers(parsed('x.ts', code)).length;
  // the pre-fix cycle check of views/delivery/LadderPanel.svelte
  expect(hits('const cycles = (x) => Promise.resolve().then(mapRefusals(m, x)).then((rs) => rs, () => []);')).toBe(1);
  expect(hits('p.then(ok, fail()); p.catch(new Handler()); p.finally((done)!());')).toBe(3);
  expect(hits('p.then(f).then((x) => g(x), onErr).catch(async (e) => h(e)).finally(() => done()); p.then(a.b);')).toBe(0);
});
