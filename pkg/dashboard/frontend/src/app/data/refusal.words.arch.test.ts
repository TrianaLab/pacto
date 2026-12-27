// R15-fields: what a person reads for a refusal (its cause, the next step, where it leads) is the server's words for the
// code (pkg/refusal Persons, served by GET /api/refusal-words and kept by data/refusalWords.svelte.ts), the same words MCP
// serves in pacto://refusals. A client table of words keyed by refusal catalog codes is a second copy that drifts from
// the catalog, says one thing for codes that mean another and never reaches the CLI or an agent. This fails every module
// and component (tests left out) that keeps one: an object keyed by a catalog code whose value is words, a row of a table
// whose key is a regular expression anchored on a catalog code beside words, or a switch case on a catalog code that
// gives words.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

const CODES = new Set(readFileSync(join(__dirname, '..', '..', '..', '..', '..', 'refusal', 'testdata', 'codes.txt'), 'utf8').split('\n').map((l) => l.trim()).filter((l) => l && !l.startsWith('#')));
const textOf = (e?: ts.Node) => (e && (ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e)) ? e.text : undefined);
// words: a sentence or a phrase a person reads (a string or template with a space in it), or a function that gives one
const words = (e?: ts.Node): boolean => {
  if (!e) return false;
  const u = ts.isExpression(e) ? unwrap(e) : e;
  if (ts.isStringLiteral(u) || ts.isNoSubstitutionTemplateLiteral(u)) return /[a-z] [a-z]/i.test(u.text);
  if (ts.isTemplateExpression(u)) return /[a-z] [a-z]/i.test(u.head.text + u.templateSpans.map((s) => s.literal.text).join(' '));
  if (ts.isArrowFunction(u) || ts.isFunctionExpression(u)) { let hit = false; const v = (n: ts.Node) => { if (!hit && ts.isExpression(n) && n !== u && words(n)) hit = true; else ts.forEachChild(n, v); }; ts.forEachChild(u, v); return hit; }
  if (ts.isObjectLiteralExpression(u)) return u.properties.some((p) => ts.isPropertyAssignment(p) && words(p.initializer));
  return false;
};
const isCode = (e?: ts.Node) => { const t = e && ts.isExpression(e) ? textOf(unwrap(e)) : undefined; return !!t && CODES.has(t); };
const keyOf = (p: ts.ObjectLiteralElementLike) => (p.name && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) ? p.name.text : '');
// a pattern keyed by a code: anchored at its start (^NoRegistry$, ^Interface[A-Z]), never a suffix every code of a kind
// shares (_UNREAD$, the limitation words of kit/kit.ts)
const reMatchesCode = (e: ts.Node) => { if (!ts.isRegularExpressionLiteral(e)) return false; const m = /^\/(\^.*)\/([a-z]*)$/s.exec(e.text); if (!m) return false; try { const re = new RegExp(m[1], m[2]); return [...CODES].some((c) => re.test(c)); } catch { return false; } };

export function tables(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isObjectLiteralExpression(n) && n.properties.some((p) => ts.isPropertyAssignment(p) && CODES.has(keyOf(p)) && words(p.initializer))) bad.push(lineOf(sf, n));
    else if (ts.isArrayLiteralExpression(n) && n.elements.length > 1 && reMatchesCode(n.elements[0]) && n.elements.slice(1).some((e) => words(e))) bad.push(lineOf(sf, n));
    else if (ts.isCaseClause(n) && isCode(n.expression) && n.statements.some((s) => { let hit = false; const v = (x: ts.Node) => { if (!hit && ts.isExpression(x) && words(x)) hit = true; else ts.forEachChild(x, v); }; v(s); return hit; })) bad.push(lineOf(sf, n));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component keeps words keyed by refusal catalog codes: it reads the served words (R15-fields)', () => {
  const bad = sources((rel) => /\.test\.ts$|testkit|typetest|test-/.test(rel)).flatMap(({ sf }) => tables(sf));
  expect(bad, "read the code's words from data/refusalWords.svelte.ts (GET /api/refusal-words, pkg/refusal Persons); add a code's words in pkg/refusal").toEqual([]);
});

it('the rule sees each shape of a table of words keyed by a refusal code', () => {
  const hits = (code: string) => tables(parsed('x.ts', code)).length;
  // the pre-fix table of data/refusal.ts (R15-fields S7): a row is [a pattern of codes, the cause, the next step]
  expect(hits("const WORDS = [[/^NoRegistry$/, 'This dashboard has no registry to publish to.', () => CONNECT], [/^PlanStale$/, 'The plan changed after you reviewed it.', () => ({ text: 'Review the new plan, then confirm again' })]];")).toBe(2);
  expect(hits("const REFUSAL = { OwnChange: 'You asked for this change, so someone else decides it.' }; switch (r.code) { case 'NotYourTeam': return 'Ask your team'; }")).toBe(2);
  // a code used as data (a set of codes, a code compared to act on it) and words keyed by anything else are no table
  expect(hits("const ROLE = new Set(['NotYourTeam']); if (r.code === 'NoRegistry') drop(); const M = { connect: 'Connect a registry' }; const T = [[/_UNREAD$/, ' not read']];")).toBe(0);
});
