// R15-fields: a served sentence is words for a reader, never a record. A figure it states (a readiness score and its
// minimum) or who it asks (the teams a promoter's question names) is served as a field of the same answer; a page that
// mines it out of the words is a second, guessing source that breaks as soon as the words change. This fails any such
// mining of a value that is served prose, over every module and component (tests left out): a capture group of a match,
// matchAll or exec that takes a figure (it captures digits) or who is asked (the expression names who is asked, a team,
// an owner or an approver, or splits what it captured into a list). Served prose is a property of any record named as a
// served sentence (message, reason, why, rule, question, detail, nextStep, remedy, cause), a name bound to one (an
// alias, a destructured sentence, a parameter named as one) or a parameter every call in its file hands one. The sibling
// rule data/rule.words.arch.test.ts holds a gate's rule to its threshold fields.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

const PROSE = new Set(['message', 'reason', 'why', 'rule', 'question', 'detail', 'nextStep', 'remedy', 'cause']);
// the capturing groups of a regular expression's source, never (?:…) or a lookaround
const groups = (re: string) => { const out: string[] = []; for (let i = 0; i < re.length; i++) { if (re[i] === '\\') { i++; continue; } if (re[i] === '(' && re[i + 1] !== '?') { let d = 1, j = i + 1; for (; j < re.length && d; j++) { if (re[j] === '\\') j++; else if (re[j] === '(') d++; else if (re[j] === ')') d--; } out.push(re.slice(i + 1, j - 1)); } } return out; };
const WHO = /\b(?:asked|teams?|owners?|approv\w*)\b/i;
// a regex that takes a figure (a group captures digits) or who is asked (it names them, or what it captured is split
// into a list where it is read)
const takes = (re: string, at: ts.Node) => groups(re).some((g) => /\\d|\[0-9/.test(g)) || (groups(re).length > 0 && (WHO.test(re) || splitAfter(at)));
// splitAfter: the capture is split into a list in the same statement or by the name it is bound to
function splitAfter(at: ts.Node): boolean {
  let n: ts.Node = at;
  while (n.parent && !ts.isVariableDeclaration(n.parent) && !ts.isStatement(n.parent)) n = n.parent;
  const d = n.parent;
  if (!d || !ts.isVariableDeclaration(d) || !ts.isIdentifier(d.name)) return false;
  const name = d.name.text;
  let hit = false;
  const scope = d.parent?.parent?.parent ?? d;
  const v = (x: ts.Node) => { if (ts.isCallExpression(x) && ts.isPropertyAccessExpression(x.expression) && x.expression.name.text === 'split' && ts.isIdentifier(x.expression.expression) && x.expression.expression.text === name) hit = true; ts.forEachChild(x, v); };
  v(scope);
  return hit;
}

export function mined(sf: ts.SourceFile): string[] {
  const bound = new Set<string>();
  // the regular expressions this file names: const RE = /…(…)/
  const regex = new Map<string, string>();
  const isProse = (x: ts.Expression): boolean => {
    let e = unwrap(x);
    if (ts.isCallExpression(e) && ts.isIdentifier(e.expression) && e.expression.text === 'String' && e.arguments[0]) e = unwrap(e.arguments[0]);
    if (ts.isPropertyAccessExpression(e)) return PROSE.has(e.name.text);
    if (ts.isElementAccessExpression(e)) return ts.isStringLiteral(e.argumentExpression) && PROSE.has(e.argumentExpression.text);
    if (ts.isTemplateExpression(e)) return e.templateSpans.some((s) => isProse(s.expression));
    return ts.isIdentifier(e) && bound.has(e.text);
  };
  const bind = (n: ts.BindingName, from?: ts.Expression) => {
    if (ts.isIdentifier(n)) { if (PROSE.has(n.text) || (from && isProse(from))) bound.add(n.text); return; }
    for (const el of n.elements) if (ts.isBindingElement(el)) {
      const key = el.propertyName && ts.isIdentifier(el.propertyName) ? el.propertyName.text : ts.isIdentifier(el.name) ? el.name.text : '';
      if (PROSE.has(key) && ts.isIdentifier(el.name)) bound.add(el.name.text); else bind(el.name);
    }
  };
  // the parameters of each named function, so a parameter every call of it in this file hands prose is prose
  const fns = new Map<string, ts.NodeArray<ts.ParameterDeclaration>>();
  const calls: ts.CallExpression[] = [];
  const index = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) {
      const i = unwrap(n.initializer);
      if (ts.isArrowFunction(i) || ts.isFunctionExpression(i)) fns.set(n.name.text, i.parameters);
      if (ts.isRegularExpressionLiteral(i)) regex.set(n.name.text, i.text);
    }
    if (ts.isFunctionDeclaration(n) && n.name) fns.set(n.name.text, n.parameters);
    if (ts.isCallExpression(n)) calls.push(n);
    ts.forEachChild(n, index);
  };
  index(sf);
  for (let grew = true; grew;) {
    const before = bound.size;
    const visit = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n)) bind(n.name, n.initializer);
      else if (ts.isParameter(n)) bind(n.name);
      ts.forEachChild(n, visit);
    };
    visit(sf);
    for (const [name, ps] of fns) ps.forEach((p, i) => {
      const at = calls.filter((c) => ts.isIdentifier(c.expression) && c.expression.text === name && c.arguments[i]);
      if (ts.isIdentifier(p.name) && at.length && at.every((c) => isProse(c.arguments[i]))) bound.add(p.name.text);
    });
    grew = bound.size > before;
  }
  const reOf = (e?: ts.Expression) => { const u = e && unwrap(e); return !u ? '' : ts.isRegularExpressionLiteral(u) ? u.text : ts.isIdentifier(u) ? regex.get(u.text) ?? '' : ''; };
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression)) {
      const m = n.expression.name.text, on = n.expression.expression;
      if ((['match', 'matchAll'].includes(m) && isProse(on) && takes(reOf(n.arguments[0]), n))
        || (m === 'exec' && n.arguments.some(isProse) && takes(reOf(on), n))) bad.push(lineOf(sf, n));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component mines a served sentence for a figure or for who is asked: it reads the served field (R15-fields)', () => {
  const bad = sources((rel) => /\.test\.ts$|testkit|typetest|test-/.test(rel)).flatMap(({ sf }) => mined(sf));
  expect(bad, 'serve what the page needs as a field of the answer that carries the sentence, and read that field').toEqual([]);
});

it('the rule sees a figure or who is asked mined through a record, an alias, a parameter and a regex named once', () => {
  const hits = (code: string) => mined(parsed('x.ts', code)).length;
  // the pre-fix mining the rule was written for (R15-fields S8), as data/attention.svelte.ts and data/approvalRule.ts
  // held it: the readiness minimum out of an attention item's reason, the teams out of a promoter's question
  expect(hits("const minOf = (s = '') => s.match(/minimum of (\\d+)/)?.[1]; const t = minOf(it.reason);")).toBe(1);
  expect(hits("export function teamsOf(owners: string[], question = '') { const asked = question.match(/Asked of: ([^.?]+)/)?.[1] ?? ''; return asked.split(/,\\s*/); }")).toBe(1);
  expect(hits("const RE = /now (\\d+) of/; const m = RE.exec(r.message); const { why } = x; const l = why.match(/by ([a-z, ]+)$/)?.[1]; l.split(',');")).toBe(2);
  // rewriting a sentence for a reader, or testing it, takes nothing out of it
  expect(hits("r.message.replace(/(\\d+)/g, ''); /^Failed (\\d)/.test(e.message); r.message.match(/^(?:no|none)$/); const n = item.count;")).toBe(0);
});
