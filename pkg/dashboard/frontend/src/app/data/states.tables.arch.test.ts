// RC06: what a state word means for a reader (its word, its tone, its glyph, its colour, its rank) is the server's,
// decided once in Go (pkg/facts States) and read through data/states.ts (wordOf, toneOf, markOf, rankOf, glyphOf).
// A lookup table of state words anywhere else is a second vocabulary: each page words, tones or orders the same state
// its own way, and a state the table does not list reads as nothing, or as ok. This rule is keyed by what a table DOES,
// never by its name, its values' shape or how it is reached: every object literal (and every new Map of pairs) in every
// module and component (tests too) out of which a value is looked up by a key worked out at run time (T[x], T.get(x)),
// and that either is keyed by one served state field (two or more of its keys, over half, are that field's values),
// whatever its values are (a word, a number, a [tone, word] tuple, a { label, tone } record), or assigns a status tone
// to whatever key it is looked up by (a vocabulary of states the server never served is still one), is such a table,
// however it is named, aliased, indexed (by a parameter, another field, a call result) or written inline.
// The same vocabulary written as code is the same table (RC06 debt): a ternary chain, an if chain or a switch that
// compares a value to two or more state words (string literals that are no tone themselves) and answers a tone (or a
// class named after one) on two or more of its branches tones those states on the client, whatever the value is called
// or where it came from (a served field, a parameter, an alias), so it fails here too (branchOffenders).
import { it, expect } from 'vitest';
import ts from 'typescript';
import STATES from '../../lib/generated/states.json' with { type: 'json' };
import OPENAPI from '../../lib/generated/openapi.json' with { type: 'json' };
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

// each served field's state words (its keys, the record's "" and the server's "*" left out)
const WORDED = Object.entries(STATES as Record<string, Record<string, unknown>>).map(([f, m]) => [f, new Set(Object.keys(m).filter((k) => k && k !== '*'))] as const);
// RC06 debt 2: every enum the API serves (lib/generated/openapi.json, the server's own contract), by where it is served. A
// served field is known by its values, never by whether States words it yet: a table keyed by consumer.effect's four
// values is a table of that field even when States words only one of them
export const ENUMS: (readonly [string, Set<string>])[] = [];
const seenEnum = (n: unknown, at: string): void => {
  if (!n || typeof n !== 'object') return;
  const o = n as Record<string, unknown>;
  if (Array.isArray(o.enum) && o.enum.length >= 2 && o.enum.every((v) => typeof v === 'string')) ENUMS.push([`API field ${at}`, new Set(o.enum as string[])]);
  for (const [k, v] of Object.entries(o)) if (v && typeof v === 'object') seenEnum(v, k === 'properties' || k === 'items' ? at : at ? `${at}.${k}` : k);
};
seenEnum((OPENAPI as { components?: unknown }).components, '');
// FIELDS: a state field, one whose values the server tones (a States key that gives one a tone), and every served enum
// that holds two or more of such a key's words and all of them: a table of its values, whatever it holds, is the same
// field's second vocabulary. A field the server only words (a kind, a source) is a vocabulary of words: a table of reader
// words for it is one (READER), a table of pages per kind is no state
const TONED = WORDED.filter(([f]) => Object.values((STATES as Record<string, Record<string, { tone?: string }>>)[f]).some((m) => m.tone));
const FIELDS = [...TONED, ...ENUMS.filter(([, e]) => TONED.some(([, ws]) => ws.size >= 2 && [...ws].every((w) => e.has(w))))];
const READER = [...WORDED, ...ENUMS];
// SERVED: every state word the server serves or words
const SERVED = new Set(FIELDS.flatMap(([, ws]) => [...ws]));
const keyOf = (n: ts.PropertyName | ts.Expression): string | null =>
  ts.isIdentifier(n) || ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) || ts.isNumericLiteral(n) ? n.text : null;
// fieldOf: the served field whose state words are two or more of keys, and most of them (a table of other things that
// shares a word or two with a field, a dimension's name or a category, is no table of its states); '' when none
const majority = (keys: string[]) => ([, ws]: readonly [string, Set<string>]) => { const n = keys.filter((k) => ws.has(k)).length; return n >= 2 && 2 * n > keys.length; };
const fieldOf = (keys: string[]) => FIELDS.find(majority(keys))?.[0] ?? '';
// readerText: a value a reader reads (words, never a route or an identifier): a table of reader words keyed by the values
// of any served field (a States key or an API enum) words that field on the client (CALLER, KIND, EFFECT)
const readerText = (e: ts.Expression): boolean => { const u = unwrap(e); return (ts.isStringLiteral(u) || ts.isNoSubstitutionTemplateLiteral(u)) && /^[A-Z]| /.test(u.text) && !/^[#/]/.test(u.text); };

// TONES: the status tones the server ranks a state by (pkg/facts States tone.rank, tone.check, and the tones tone.chip
// gives): ok, warn, err, wait, unknown; a table value that carries one assigns a state its meaning
const S = STATES as Record<string, Record<string, { tone?: string }>>;
const TONES = new Set([...Object.keys(S['tone.rank']), ...Object.keys(S['tone.check']), ...Object.values(S['tone.chip']).map((v) => v.tone ?? '')].filter((t) => t && t !== '*'));
// toneWord: a tone itself, or a class or colour named after one (h-err, g-warn, var(--c-ok)): a CSS class per state is a tone
const toneWord = (t: string): boolean => TONES.has(t) || (/^[a-z(-]+[-(][a-z-]+\)?$/.test(t) && t.split(/[-()]+/).slice(1).some((w) => TONES.has(w)));
// toneIn: whether a table's value assigns a tone, as itself, inside a tuple or as a property of a record ({ label, tone })
const toneIn = (e: ts.Expression): boolean => {
  const u = unwrap(e);
  if (ts.isStringLiteral(u) || ts.isNoSubstitutionTemplateLiteral(u)) return toneWord(u.text);
  if (ts.isArrayLiteralExpression(u)) return u.elements.some((x) => toneIn(x));
  if (ts.isObjectLiteralExpression(u)) return u.properties.some((p) => ts.isPropertyAssignment(p) && toneIn(p.initializer));
  return false;
};

// tableOf: what an object literal (or a new Map of pairs) of two or more named entries is a table of, by what it does:
// the served field two or more (and most) of its keys are state words of, whatever its values are (a word, a number, a
// [tone, word] tuple, a { label, tone } record); or, keyed by anything, a table whose values assign a tone (a state
// vocabulary of words the server never served is still one); '' for any other object
function tableOf(n: ts.Node): string {
  let pairs: [string | null, ts.Expression][] | null = null;
  if (ts.isObjectLiteralExpression(n)) pairs = n.properties.map((p) => (ts.isPropertyAssignment(p) ? [keyOf(p.name), p.initializer] : [null, p as unknown as ts.Expression]));
  if (ts.isNewExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'Map' && n.arguments?.[0] && ts.isArrayLiteralExpression(n.arguments[0]))
    pairs = n.arguments[0].elements.map((el) => (ts.isArrayLiteralExpression(el) && el.elements.length === 2 ? [keyOf(el.elements[0]), el.elements[1]] : [null, el]));
  if (!pairs || pairs.length < 2 || pairs.some(([k]) => k === null)) return '';
  const keys = pairs.map(([k]) => k!);
  return fieldOf(keys) || (pairs.every(([, v]) => readerText(v)) ? READER.find(majority(keys))?.[0] ?? '' : '') || (pairs.some(([, v]) => toneIn(v)) ? 'tones' : '');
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

const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken]);
const litOf = (e: ts.Expression): string | null => { const u = unwrap(e); return ts.isStringLiteral(u) || ts.isNoSubstitutionTemplateLiteral(u) ? u.text : null; };
// wordsIn: the string literals a condition compares a value to (x === 'a', 'b' !== y, ['a', 'b'].includes(x))
const wordsIn = (c: ts.Node): string[] => {
  const out: string[] = [];
  const v = (x: ts.Node) => {
    if (ts.isBinaryExpression(x) && EQ.has(x.operatorToken.kind)) for (const e of [x.left, x.right]) { const l = litOf(e); if (l !== null) out.push(l); }
    if (ts.isCallExpression(x) && ts.isPropertyAccessExpression(x.expression) && x.expression.name.text === 'includes' && ts.isArrayLiteralExpression(x.expression.expression))
      for (const e of x.expression.expression.elements) { const l = litOf(e); if (l !== null) out.push(l); }
    ts.forEachChild(x, v);
  };
  v(c);
  return out;
};
const toneLit = (e: ts.Expression | undefined) => { const l = e && litOf(e); return l != null && toneWord(l); };
// a vocabulary: one branch that answers a tone on a comparison to a state word the server serves (a tone compared to a
// tone is the served tone passed on). RC06 debt 2: keyed by what the branch does, toning a served state, never by how
// many words it compares: sev === 'error' ? 'err' : 'warn' tones severity on the client as much as a three-word chain
const vocabulary = (words: string[], tones: number) => tones >= 1 && words.some((w) => !TONES.has(w) && SERVED.has(w));
// SAID: each States key and the values it words. RC06 debt 3: a chain that answers only words (string literals, never a
// fact key) on comparisons to two or more values one States key words is that key's words written again on the client
// (offerings' sigOf said 'signed' for a verdict States words 'signature verified'), however its value is named: the
// words belong in States (a word-only key when the reader needs other words), read through wordOf
const SAID = Object.entries(STATES as Record<string, Record<string, { word?: string }>>).map(([f, m]) => [f, new Set(Object.entries(m).filter(([k, v]) => k && k !== '*' && v.word).map(([k]) => k))] as const);
// RC06 debt 3: keyed by what the branch does, never only by how many values it compares. A chain that answers words on
// comparisons to two or more values one States key words is that key's words written again (offerings' sigOf), however its
// value is named; and one comparison of a served field (the compared value's name is a segment of the key) whose answers
// say a value of that key, as itself or as a word of a sentence (f.provenance === 'attested' ? 'attested by a signed
// report' : 'inferred from what Pacto read'), re-judges the field on the client: its else branch names a value the field
// may not hold (an unknown provenance reads inferred). Both read the words through wordOf.
const wordTable = (words: string[], pairs: (readonly [string, string])[], answers: (string | null)[]) => {
  if (answers.length < 2 || !answers.every((a) => a !== null && !/^[a-z]+(\.[a-zA-Z]+)+$/.test(a)) || new Set(answers).size < 2) return false;
  if (SAID.some(([, ws]) => new Set(words.filter((w) => ws.has(w) && !TONES.has(w))).size >= 2)) return true;
  const says = (a: string, ws: Set<string>) => [...ws].some((v) => !TONES.has(v) && new RegExp(`(?:^|[^\\w-])${v.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?:$|[^\\w-])`, 'i').test(a));
  // reader words: an answer a person reads (a sentence, a capitalised word), never an identifier the code passes on
  const read = answers.filter((a) => /^[A-Z]|\s/.test(a!));
  return SAID.some(([k, ws]) => pairs.some(([name, w]) => k.split('.').includes(name) && ws.has(w) && !TONES.has(w)) && read.some((a) => says(a!, ws)));
};
// pairsIn: each value a condition compares to a string literal, by the compared value's name (f.provenance: provenance),
// with the literal; a value with no name (a call) pairs nothing
const nameOfValue = (e: ts.Expression): string => { const u = unwrap(e); return ts.isIdentifier(u) ? u.text : ts.isPropertyAccessExpression(u) ? u.name.text : ''; };
const pairsIn = (c: ts.Node): (readonly [string, string])[] => {
  const out: (readonly [string, string])[] = [];
  const v = (x: ts.Node) => {
    if (ts.isBinaryExpression(x) && EQ.has(x.operatorToken.kind)) for (const [a, b] of [[x.left, x.right], [x.right, x.left]] as const) { const l = litOf(b); const n = nameOfValue(a); if (l !== null && n) out.push([n, l]); }
    if (ts.isCallExpression(x) && ts.isPropertyAccessExpression(x.expression) && x.expression.name.text === 'includes' && ts.isArrayLiteralExpression(x.expression.expression) && x.arguments[0])
      for (const e of x.expression.expression.elements) { const l = litOf(e); const n = nameOfValue(x.arguments[0]); if (l !== null && n) out.push([n, l]); }
    ts.forEachChild(x, v);
  };
  v(c);
  return out;
};

export function branchOffenders(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    // a ternary chain, from its outermost conditional: its conditions and the values its branches answer
    if (ts.isConditionalExpression(n) && !ts.isConditionalExpression(unwrapParent(n))) {
      const leaves: ts.Expression[] = [], conds: ts.Expression[] = [];
      const walk = (c: ts.Expression) => { const u = unwrap(c); if (ts.isConditionalExpression(u)) { conds.push(u.condition); walk(u.whenTrue); walk(u.whenFalse); } else leaves.push(u); };
      walk(n);
      if (vocabulary(conds.flatMap(wordsIn), leaves.filter((l) => toneLit(l)).length)) bad.push(`${lineOf(sf, n)} (a ternary that tones state words)`);
      else if (wordTable(conds.flatMap(wordsIn), conds.flatMap(pairsIn), leaves.map(litOf))) bad.push(`${lineOf(sf, n)} (a ternary that words state words)`);
    }
    // an if chain or a switch in one function body: each branch that returns a tone, and the words its condition compares
    if (ts.isFunctionLike(n) && 'body' in n && n.body && ts.isBlock(n.body)) {
      const words: string[] = [], answers: (string | null)[] = [], said: string[] = [], pairs: (readonly [string, string])[] = [];
      let tones = 0;
      const returned = (st: ts.Statement | undefined): ts.Expression | undefined => {
        if (st && ts.isReturnStatement(st)) return st.expression;
        if (st && ts.isBlock(st) && st.statements.length === 1) return returned(st.statements[0]);
        return undefined;
      };
      const own = (x: ts.Node) => {
        if (ts.isFunctionLike(x)) return;
        if (ts.isIfStatement(x) && toneLit(returned(x.thenStatement))) { tones++; words.push(...wordsIn(x.expression)); }
        if (ts.isCaseClause(x) && litOf(x.expression) !== null && toneLit(x.statements.map(returned).find(Boolean))) { tones++; words.push(litOf(x.expression)!); }
        // every branch that returns on a comparison, and the words it compares (a word table needs every answer a word)
        const r = ts.isIfStatement(x) ? returned(x.thenStatement) : ts.isCaseClause(x) ? x.statements.map(returned).find(Boolean) : undefined;
        if (r) {
          answers.push(litOf(r));
          if (ts.isIfStatement(x)) { said.push(...wordsIn(x.expression)); pairs.push(...pairsIn(x.expression)); } else {
            const l = litOf((x as ts.CaseClause).expression), sw = x.parent.parent, nm = ts.isSwitchStatement(sw) ? nameOfValue(sw.expression) : '';
            if (l !== null) said.push(l);
            if (l !== null && nm) pairs.push([nm, l]);
          }
        }
        ts.forEachChild(x, own);
      };
      ts.forEachChild(n.body, own);
      if (vocabulary(words, tones)) bad.push(`${lineOf(sf, n)} (an if chain or switch that tones state words)`);
      else if (wordTable(said, pairs, answers)) bad.push(`${lineOf(sf, n)} (an if chain or switch that words state words)`);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}
// unwrapParent: the node a conditional sits in, past parentheses (a chain written (a ? 'x' : (b ? 'y' : 'z')))
const unwrapParent = (n: ts.Node): ts.Node => { let p = n.parent; while (p && ts.isParenthesizedExpression(p)) p = p.parent; return p; };

it('no table of state words outside the server\'s States: every word, tone, glyph, colour and rank reads data/states.ts (RC06)', { timeout: 60000 }, () => {
  const all = sources().map(({ sf }) => sf), exported = exportedTables(all);
  const bad = all.flatMap((sf) => [...offenders(sf, exported), ...branchOffenders(sf)]);
  expect(bad, 'read the served meaning through data/states.ts (wordOf, toneOf, rankOf, glyphOf, toneColor); a meaning it lacks is added to pkg/facts States').toEqual([]);
});

// duplicateKeys (RC06 debt 2, debt 3): two States keys that tone one served field. Each key is of the field it serves:
// the smallest served enums that hold every word it words (its own words, never the words of another key beside it).
// Two keys of one field fail; two keys that only share words are of two fields (a contract check's validation stage,
// pass/fail/skip, and an environment's values check, pass/fail/unverified/skip), and stay two keys. One field, one
// meaning: two keys that both give its values a tone are two vocabularies of one state even when every tone agrees
// (impact.gate toned the CI plan's verdict as ciPlan.state did, beside words of its own). A second wording a reader needs
// is a word-only key; the tone stays on the one key.
export function duplicateKeys(states: Record<string, Record<string, { tone?: string }>>, enums: readonly (readonly [string, Set<string>])[]): string[] {
  const words = (k: string) => Object.keys(states[k]).filter((w) => w && w !== '*');
  const tone = (k: string, v: string) => (v in states[k] ? states[k][v] : states[k]['*'])?.tone ?? '';
  // a key keyed by tones that gives each its own tone (tone.tri: err reads err) words a tone and tones no field
  const toned = Object.keys(states).filter((k) => words(k).length && words(k).some((w) => tone(k, w) && tone(k, w) !== w));
  // fieldsOf: the smallest served enums that hold every word of one key
  const fieldsOf = (ws: string[]) => { const holds = enums.filter(([, e]) => ws.every((w) => e.has(w))); const min = Math.min(...holds.map(([, e]) => e.size)); return holds.filter(([, e]) => e.size === min).map(([at]) => at); };
  const of = new Map(toned.map((k) => [k, fieldsOf(words(k))]));
  const bad: string[] = [];
  for (const [i, a] of toned.entries()) for (const b of toned.slice(i + 1)) {
    if (words(a).filter((w) => states[b][w]).length < 2) continue;
    for (const at of of.get(a)!) if (of.get(b)!.includes(at)) bad.push(`${a} and ${b} both tone ${at}`);
  }
  return [...new Set(bad)];
}

it('one served field is toned by one States key: no two keys give its values two tones (RC06 debt 2)', () => {
  expect(duplicateKeys(S, ENUMS), 'keep one key per served field (pkg/facts States); a second word for a value is a word-only key').toEqual([]);
});

it('the duplicate-key rule sees two keys that tone one field', () => {
  const en = [['API field Plan.state', new Set(['clear', 'blocked', 'unverified', 'none'])]] as const;
  expect(duplicateKeys({ 'a.state': { clear: { tone: 'ok' }, blocked: { tone: 'err' }, unverified: {} }, 'a.verdict': { clear: { tone: 'ok' }, blocked: { tone: 'err' }, '*': { tone: 'unknown' } } }, en)).toHaveLength(1);
  expect(duplicateKeys({ 'a.state': { clear: { tone: 'ok' }, blocked: { tone: 'err' } }, 'a.said': { clear: {}, blocked: {} } }, en)).toEqual([]);
  // RC06 debt 3: two keys that tone one field the same way are still two vocabularies of it (the pre-fix impact.gate)
  expect(duplicateKeys({ 'a.state': { clear: { tone: 'ok' }, blocked: { tone: 'err' } }, 'a.gate': { clear: { tone: 'ok' }, blocked: { tone: 'err' } } }, en)).toHaveLength(1);
  // root-cause debt 3: two keys that share words but serve two fields are two keys (the deleted envCheck.status beside
  // checkStage.status), each of the field its own words fit, never merged into one
  const two = [['API field ValidationStage.status', new Set(['pass', 'fail', 'skip'])], ['API field EnvironmentResult.status', new Set(['pass', 'fail', 'unverified', 'skip'])]] as const;
  expect(duplicateKeys({ 'checkStage.status': { pass: { tone: 'ok' }, fail: { tone: 'err' }, skip: { tone: 'unknown' } }, 'environment.status': { pass: { tone: 'ok' }, fail: { tone: 'err' }, unverified: { tone: 'warn' }, skip: { tone: 'unknown' } } }, two)).toEqual([]);
  expect(duplicateKeys({ 'checkStage.status': { pass: { tone: 'ok' }, fail: { tone: 'err' }, skip: { tone: 'unknown' } }, 'stage.check': { pass: { tone: 'ok' }, fail: { tone: 'err' } } }, two)).toHaveLength(1);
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
  // RC06 debt: a table is a table whatever its values are and whatever its keys are, once it assigns a tone
  expect(hits("const CONF = { conformant: ['ok', '✓', 'yes'], notConformant: ['err', '✗', 'no'] }; const c = CONF[s ?? ''];")).toBe(1);
  expect(hits("const META = { Compliant: { label: 'Compliant', tone: 'ok' }, Warning: { label: 'Warning', tone: 'warn' } }; META[s]?.tone;")).toBe(1);
  expect(hits("const DIM = { 'non-compliant': ['runtime', 'Runtime conforms'], invalid: ['contract', 'Contract valid'] }; DIM[it.category];")).toBe(1);
  expect(hits("const V = { pass: ['ok', 'passes'], blocked: ['err', 'blocked'], hmm: ['unknown', 'wait'] }; const t = V[g.v][0];")).toBe(1);
  expect(hits("const TKG = { zooming: ['wait', '⧗'], cruising: ['ok', '→'] }; TKG[t.st];")).toBe(1);
  expect(hits("const ALIASES = { pg: ['postgres'], db: ['database'] }; ALIASES[w];")).toBe(0);
  // RC06 debt 2: a table of words for a served field's values is that field's second vocabulary, whatever States words of
  // it yet (the pre-fix EFFECT: consumer.effect worded only breaks) and whatever the field (a repository's CI caller)
  expect(hits("export const EFFECT: Record<string, string> = { breaks: 'Breaks', 'may-degrade': 'May degrade', attention: 'Problem', unknown: 'Unknown' }; EFFECT[c.effect || 'unknown'];")).toBe(1);
  expect(hits("const CALLER: Record<string, string> = { old: 'CI on an old version (pacto-actions)', workflow: 'CI from its own workflow', none: 'No CI run' }; CALLER[c ?? ''];")).toBe(1);
  // a record of counts read by its names is no lookup
  expect(hits("const sum = { affected: 1, notAffected: 0, unknown: 2 }; const n = sum.affected + sum['unknown'];")).toBe(0);
});

it('the rule sees a state vocabulary written as a ternary, an if chain or a switch, however its value is reached', () => {
  const hits = (code: string) => branchOffenders(parsed('x.ts', code)).length;
  // the pre-fix outcomeTone and storeTone (RC06 debt): the client toned promotion.outcome and provisioning.phase itself
  expect(hits("export const outcomeTone = (o: Outcome): string => (o === 'verified' ? 'ok' : o === 'unverified' ? 'warn' : o === 'failed' || o === 'refused' ? 'err' : 'unknown');")).toBe(1);
  expect(hits("const storeTone = (lw, s) => (lw === 'Problem' || s.tone === 'err' ? 'err' : s.tone === 'warn' ? 'warn' : lw === 'Creating' ? 'wait' : lw === 'Ready' ? 'ok' : s.status ? s.tone : 'wait');")).toBe(1);
  expect(hits("function t(p) { if (p === 'Ready') return 'ok'; if (p.phase === 'Problem') { return 'err'; } return 'wait'; }")).toBe(1);
  expect(hits("function t(p) { switch (p) { case 'clear': return 'ok'; case 'blocked': return 'err'; default: return 'unknown'; } }")).toBe(1);
  expect(hits("const cls = (o) => (['failed', 'refused'].includes(o) ? 'h-err' : o === 'unverified' ? 'h-warn' : '');")).toBe(1);
  // RC06 debt 2: one served word toned is a vocabulary (the pre-fix TONE_OF in home/cause.ts)
  expect(hits("const TONE_OF = (sev: string) => (sev === 'error' ? 'err' : 'warn');")).toBe(1);
  expect(hits("function t(sev) { if (sev === 'error') return 'err'; return 'warn'; }")).toBe(1);
  // a word the server never serves (a fetch's own kind), a served tone passed on, a fact's read state or values that are
  // no tones are no vocabulary
  expect(hits("const t = f.kind === 'slow' ? 'warn' : 'err'; const u = s.tone === 'err' ? 'err' : s.tone === 'warn' ? 'warn' : 'ok';")).toBe(0);
  expect(hits("const n = f.state !== 'known' ? 'unknown' : String(f.total); const w = r.mode === 'auto' ? 'Auto' : r.mode === 'manual' ? 'Manual' : '';")).toBe(0);
  // RC06 debt 3: words for the values a States key words (the pre-fix offerings sigOf, checkTri), as a ternary or a switch
  expect(hits("export const sigOf = (s?: string) => (s === 'verified' ? 'signed' : s === 'unsigned' ? 'unsigned' : 'signature Unknown');")).toBe(1);
  expect(hits("const t = (r) => (r === 'Pass' ? 'OK' : r === 'Fail' ? 'Problem' : \"Can't tell\");")).toBe(1);
  expect(hits("function w(s) { switch (s) { case 'verified': return 'signed'; case 'unsigned': return 'unsigned'; default: return 'unknown'; } }")).toBe(1);
  // root-cause debt 3: one comparison of a served field whose answers say a value of its key (the pre-fix ViewRepo), and a
  // sentence chosen by a value that names none of the field's values is no wording of it
  expect(hits("const p = f.provenance === 'attested' ? 'attested by a signed report' : 'inferred from what Pacto read';")).toBe(1);
  expect(hits("const m = f.kind === 'interface' ? 'Interface' : 'Adapter';")).toBe(1);
  // an identifier chosen by a value (a route's group) is no reader word
  expect(hits("const g = h.kind === 'domain' ? 'domain' : 'team';")).toBe(0);
  expect(hits("const g = goal === 'golden-path' ? 'in your portals' : 'in your clusters';")).toBe(0);
  // fact keys answered per state are no words
  expect(hits("const k = d === 'optional' ? 'contract.dependenciesOptional' : d === 'unresolved' ? 'contract.dependencies' : 'contract.dependencies';")).toBe(0);
});
