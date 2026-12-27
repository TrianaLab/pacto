// RC06: what a state word means for a reader (its word, its tone, its glyph, its colour, its rank) is the server's,
// decided once in Go (pkg/facts States) and read through data/states.ts (wordOf, toneOf, rankOf, glyphOf, toneColor).
// A lookup table of state words anywhere else is a second vocabulary: each page words, tones or orders the same state
// its own way, and a state the table does not list reads as nothing, or as ok. This rule is keyed by what a table IS,
// never by how it is reached: every object literal (and every new Map of pairs) in every module and component (tests
// too) whose keys are mostly (two or more, over half) values of one served state field, whose values are words or numbers, and out of which
// a value is looked up by a key worked out at run time (T[x], T.get(x)) is such a table, however it is named, aliased,
// indexed (by a parameter, another field, a call result) or written inline.
import { it, expect } from 'vitest';
import ts from 'typescript';
import STATES from '../../lib/generated/states.json';
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

// each served field's state words (its keys, the record's "" and the server's "*" left out)
const FIELDS = Object.entries(STATES as Record<string, Record<string, unknown>>).map(([f, m]) => [f, new Set(Object.keys(m).filter((k) => k && k !== '*'))] as const);
const keyOf = (n: ts.PropertyName | ts.Expression): string | null =>
  ts.isIdentifier(n) || ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) || ts.isNumericLiteral(n) ? n.text : null;
const isWord = (e: ts.Expression): boolean => ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e) || ts.isNumericLiteral(e) || ts.isTemplateExpression(e)
  || (ts.isPrefixUnaryExpression(e) && ts.isNumericLiteral(e.operand));
// fieldOf: the served field whose state words are two or more of keys, and most of them (a table of other things that
// shares a word or two with a field, a dimension's name or a category, is no table of its states); '' when none
const fieldOf = (keys: string[]) => FIELDS.find(([, ws]) => { const n = keys.filter((k) => ws.has(k)).length; return n >= 2 && 2 * n > keys.length; })?.[0] ?? '';

// tableOf: the served field an object literal (or a new Map of pairs) is a table of: two or more of its keys are words of
// one field and each value is a word or a number; '' for any other value
function tableOf(n: ts.Node): string {
  let pairs: [string | null, ts.Expression][] | null = null;
  if (ts.isObjectLiteralExpression(n)) pairs = n.properties.map((p) => (ts.isPropertyAssignment(p) ? [keyOf(p.name), p.initializer] : [null, p as unknown as ts.Expression]));
  if (ts.isNewExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'Map' && n.arguments?.[0] && ts.isArrayLiteralExpression(n.arguments[0]))
    pairs = n.arguments[0].elements.map((el) => (ts.isArrayLiteralExpression(el) && el.elements.length === 2 ? [keyOf(el.elements[0]), el.elements[1]] : [null, el]));
  return pairs && pairs.length >= 2 && pairs.every(([k, v]) => k !== null && isWord(v)) ? fieldOf(pairs.map(([k]) => k!)) : '';
}

// a table is a lookup: a value read out of it by a key worked out at run time (T[x], T.get(x)), the table reached through
// any alias of it or written inline; a record read by its names (summary.affected) is no lookup
// exportedTables: the tables a module exports, by name (a page that imports one indexes it as its own)
export function exportedTables(sfs: readonly ts.SourceFile[]): Map<string, string> {
  const out = new Map<string, string>();
  for (const sf of sfs) for (const st of sf.statements)
    if (ts.isVariableStatement(st) && st.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword))
      for (const d of st.declarationList.declarations) if (ts.isIdentifier(d.name) && d.initializer && tableOf(unwrap(d.initializer))) out.set(d.name.text, tableOf(unwrap(d.initializer)));
  return out;
}

export function offenders(sf: ts.SourceFile, exported: ReadonlyMap<string, string> = new Map()): string[] {
  const tables = new Map<string, string>(); // a name bound to a table, and the field it is a table of
  // a table another module exports, under the name this one imports it by
  for (const st of sf.statements) if (ts.isImportDeclaration(st) && st.importClause?.namedBindings && ts.isNamedImports(st.importClause.namedBindings))
    for (const el of st.importClause.namedBindings.elements) { const f = exported.get((el.propertyName ?? el.name).text); if (f) tables.set(el.name.text, f); }
  const of = (x: ts.Expression): string => { const e = unwrap(x); return ts.isIdentifier(e) ? tables.get(e.text) ?? '' : tableOf(e); };
  for (let grew = true; grew;) {
    const before = tables.size;
    const bind = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && of(n.initializer)) tables.set(n.name.text, of(n.initializer)); ts.forEachChild(n, bind); };
    bind(sf);
    grew = tables.size > before;
  }
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    const computed = (k: ts.Expression) => !ts.isStringLiteral(k) && !ts.isNoSubstitutionTemplateLiteral(k) && !ts.isNumericLiteral(k);
    if (ts.isElementAccessExpression(n) && computed(n.argumentExpression) && of(n.expression)) bad.push(`${lineOf(sf, n)} (the served ${of(n.expression)})`);
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'get' && n.arguments[0] && computed(n.arguments[0]) && of(n.expression.expression))
      bad.push(`${lineOf(sf, n)} (the served ${of(n.expression.expression)})`);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no table of state words outside the server\'s States: every word, tone, glyph, colour and rank reads data/states.ts (RC06)', () => {
  const all = sources().map(({ sf }) => sf), exported = exportedTables(all);
  const bad = all.flatMap((sf) => offenders(sf, exported));
  expect(bad, 'read the served meaning through data/states.ts (wordOf, toneOf, rankOf, glyphOf, toneColor); a meaning it lacks is added to pkg/facts States').toEqual([]);
});

it('the rule sees a table of state words however it is named, reached or written', () => {
  const hits = (code: string) => offenders(parsed('x.ts', code)).length;
  expect(hits("const WORD: Record<string, string> = { ok: 'fine', warn: 'warning', err: 'problem' }; const w = WORD[tone];")).toBe(1);
  expect(hits("const t = ({ err: 'var(--c-err)', ok: 'var(--c-ok)' } as Record<string, string>)[x];")).toBe(1);
  expect(hits("const RANK = { breaking: 0, attention: 1, unknown: 2, ok: 3 }; const s = [...l].sort((a, b) => RANK[st(a)] - RANK[st(b)]);")).toBe(2);
  expect(hits("const T = { err: '✕', warn: '▲' }; const G = T; const g = G[(x.tone as string)] ?? '';")).toBe(1);
  expect(hits("const M = new Map([['Compliant', 'ok'], ['NonCompliant', 'err']]); M.get(c);")).toBe(1);
  expect(hits("const r = { ok: true, err: null }; const o = { name: 'a', state: s }; const w = wordOf('tone.said', t);")).toBe(0);
  // a table another module exports, indexed where it is imported
  const lib = parsed('lib.ts', "export const SEV_WORD = { ok: 'OK', warn: 'Problem', err: 'Problem' };");
  expect(offenders(parsed('y.ts', "import { SEV_WORD as W } from './lib.ts'; const w = W[x.s];"), exportedTables([lib]))).toHaveLength(1);
  // a record of counts read by its names is no lookup
  expect(hits("const sum = { affected: 1, notAffected: 0, unknown: 2 }; const n = sum.affected + sum['unknown'];")).toBe(0);
});
