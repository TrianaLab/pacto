// A fact Pacto cannot tell, or one still on its way, is never an empty or default value (survivor 5): loadExternal read
// object.owner as `own.state === 'known' ? own.rows[0] ?? '' : ''`, so a failed read of the owner was "no owner" and the
// page offered Take ownership of an object Pacto simply did not know the owner of. fact.typetest.ts makes `f.total ?? 0`
// fail to compile; this is the same collapse written through the narrowing: a conditional whose test reads a fact's
// discriminant (`<x>.state === 'known'` / `!== 'known'`, the state 'known' every fact union is discriminated by: the Fact of
// data/fact.svelte.ts, delivery.ts StepGatesRead, any union of that shape) and whose not-known branch is an empty or
// default literal: a string (empty or constant), a number, [], {} or false. The not-known value is null or undefined (or the
// state itself), which a consumer words as unknown or loading (factSaid), never as nothing, 0 or "nobody".
// A `(known && v) || lit` / `?? lit` chain is the same conditional written with operators and is judged the same way.
// One shape is a filter, not a collapse: `x.state === 'known' ? [x] : []` (a flatMap keeping the known facts, each the fact
// itself): it draws no value for the unknown one, it hands its consumer the facts that are known, whose list is about facts.
// Every .ts and .svelte under src/app and src/lib (component scripts and template expressions), tests, typetests and
// testkits left out. ARCH_SRC points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import ts from 'typescript';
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
// an empty or default literal: '', a constant string, a number, [], {}, false
function isDefault(e: ts.Expression): boolean {
  const u = paren(e);
  if (ts.isStringLiteralLike(u)) return !wordsState(u.text);
  if (ts.isNumericLiteral(u) || u.kind === ts.SyntaxKind.FalseKeyword) return true;
  if (ts.isPrefixUnaryExpression(u) && u.operator === ts.SyntaxKind.MinusToken && ts.isNumericLiteral(u.operand)) return true;
  return (ts.isArrayLiteralExpression(u) && u.elements.length === 0) || (ts.isObjectLiteralExpression(u) && u.properties.length === 0);
}
// the filter: known ? [x] : [] with every element the fact itself
const isFilter = (fact: ts.Expression, kept: ts.Expression, sf: ts.SourceFile) => { const k = paren(kept); return ts.isArrayLiteralExpression(k) && k.elements.length > 0 && k.elements.every((el) => el.getText(sf) === fact.getText(sf)); };

export function collapses(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isConditionalExpression(n)) {
      const t = knownTest(n.condition);
      if (t) {
        const [kept, other] = t.whenKnown ? [n.whenTrue, n.whenFalse] : [n.whenFalse, n.whenTrue];
        if (isDefault(other) && !isFilter(t.fact, kept, sf)) bad.push(lineOf(sf, n));
      }
    } else if (ts.isBinaryExpression(n) && [ts.SyntaxKind.BarBarToken, ts.SyntaxKind.QuestionQuestionToken].includes(n.operatorToken.kind) && isDefault(n.right)) {
      const l = paren(n.left);
      if (ts.isBinaryExpression(l) && l.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken && knownTest(l)?.whenKnown) bad.push(lineOf(sf, n));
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
  const bad = all.flatMap(({ sf }) => collapses(sf));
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
