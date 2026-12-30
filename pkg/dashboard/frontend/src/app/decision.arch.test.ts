// W9 (B5, D9): which gates a decision accepts, its warnings and who it is signed as are the server's (the step
// evaluation's verdict, accept and accepts; the operation's warnings and signAs). This parses the decision page, every
// Delivery view, the confirm step and the decision model and fails on a client judgement of them:
//   1. a binding or property named for acceptance (accept, accepts, doubt, toAccept...) whose value reads a gate's state
//      (tri, result, state, wait, na, notRun, verdict, kind) instead of the served accept: a Fail or a Not applicable gate
//      asked to "accept the risk" was the client's own rule;
//   2. a helper named toAccept anywhere under src;
//   3. the confirm step's accept list read from anything but the served accept, and the decision model's warnings and
//      signAs read from anything but the operation the server answered (A).
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, lineOf, unwrap } from './arch.testkit.ts';

const SCOPE = (rel: string) => rel.startsWith('app/views/delivery/') || rel === 'app/kit/ActionConfirm.svelte' || rel === 'app/data/api/decision.ts';
const STATE = new Set(['tri', 'result', 'state', 'wait', 'na', 'notRun', 'verdict', 'kind']);
const ACCEPT = /^(accept|accepts|doubt|toAccept|accepted)$/i;
const all = sources((rel) => /\.(test|spec)\.ts$/.test(rel));

// reads: whether e reads a gate state property anywhere inside it
const reads = (e: ts.Node, props: Set<string>): boolean => {
  let hit = false;
  const v = (n: ts.Node) => { if (ts.isPropertyAccessExpression(n) && props.has(n.name.text)) hit = true; if (!hit) ts.forEachChild(n, v); };
  v(e);
  return hit;
};
const nameOf = (n: ts.Node): string => (ts.isIdentifier(n) || ts.isStringLiteral(n) ? n.text : '');

it('no decision surface judges which gate a decision accepts', () => {
  const bad: string[] = [];
  for (const { rel, sf } of all.filter((x) => SCOPE(x.rel))) {
    const v = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n) && n.initializer && ACCEPT.test(nameOf(n.name)) && reads(n.initializer, STATE)) bad.push(lineOf(sf, n));
      if (ts.isPropertyAssignment(n) && ACCEPT.test(nameOf(n.name)) && reads(n.initializer, STATE)) bad.push(lineOf(sf, n));
      ts.forEachChild(n, v);
    };
    v(sf);
    void rel;
  }
  expect(bad).toEqual([]);
});

it('no helper named toAccept judges acceptance anywhere', () => {
  const bad: string[] = [];
  for (const { sf } of all) {
    const v = (n: ts.Node) => { if (ts.isIdentifier(n) && n.text === 'toAccept') bad.push(lineOf(sf, n)); ts.forEachChild(n, v); };
    v(sf);
  }
  expect(bad).toEqual([]);
});

it('the confirm step lists the served accept, and the decision reads the served warnings and signAs', () => {
  const at = (rel: string) => all.find((x) => x.rel === rel)!.sf;
  const confirm = at('app/kit/ActionConfirm.svelte');
  let doubt = '';
  const v = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && nameOf(n.name) === 'doubt' && n.initializer) doubt = n.initializer.getText(confirm); ts.forEachChild(n, v); };
  v(confirm);
  expect(doubt).toMatch(/\.filter\(\(c\) => c\.accept\)/);
  const model = at('app/data/api/decision.ts');
  const bad: string[] = [];
  const w = (n: ts.Node) => {
    if ((ts.isPropertyAssignment(n) && /^(warnings|signAs)$/.test(nameOf(n.name)))) {
      const e = unwrap(n.initializer);
      if (!(ts.isPropertyAccessExpression(e) && e.expression.getText(model) === 'A' && e.name.text === nameOf(n.name))) bad.push(lineOf(model, n));
    }
    ts.forEachChild(n, w);
  };
  w(model);
  expect(bad).toEqual([]);
});
