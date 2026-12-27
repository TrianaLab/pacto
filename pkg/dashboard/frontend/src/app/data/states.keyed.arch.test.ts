// RC06: what a state word means (the word a reader sees, its tone, its glyph) is the server's, decided once in Go
// (pkg/facts States) and read through data/states.ts (wordOf, toneOf, is). A lookup table indexed by a record's state
// (STL[v.state], TARGET_ST[r.state], ENV_TONE[e.state], GL[n.tone]) is a second vocabulary: each page words and tones the
// same state its own way, and a state the table does not list reads as nothing, or as ok. This walks every module and
// component under src (tests too) and fails any element access keyed by a .state, .status, .phase or .tone, whatever the
// table is named or where it lives, outside data/states.ts. STATES_SRC points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = process.env.STATES_SRC ? resolve(process.env.STATES_SRC) : resolve(__dirname, '..', '..');
const STATES = join(SRC, 'app', 'data', 'states.ts');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const KEYS = new Set(['state', 'status', 'phase', 'tone']);

// a key that is a record's state: x.state, x?.tone, x!.phase, (x.status), x.state ?? '', x.tone as T
const isStateKey = (e: ts.Expression): boolean => {
  for (;;) {
    if (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e)) e = e.expression;
    else if (ts.isBinaryExpression(e) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(e.operatorToken.kind)) e = e.left;
    else break;
  }
  return ts.isPropertyAccessExpression(e) && KEYS.has(e.name.text);
};

function offenders(rel: string, code: string): string[] {
  const sf = ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isElementAccessExpression(n) && isStateKey(n.argumentExpression)) bad.push(`${rel}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} ${n.getText(sf).slice(0, 90)}`);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

// a component's scripts and every template expression, as one TypeScript text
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
    if (o.test && typeof o.test.start === 'number') parts.push(`(${src.slice(o.test.start, o.test.end)});`);
    for (const v of Object.values(o)) if (v && typeof v === 'object') Array.isArray(v) ? v.forEach(seen) : seen(v);
  };
  seen(ast.fragment);
  return parts.join('\n');
}

it('no table is indexed by a record\'s state, status, phase or tone outside data/states.ts: every state reads the served words (RC06)', () => {
  const bad = walk(SRC).filter((f) => /\.(ts|svelte)$/.test(f) && f !== STATES && !f.includes(`${join('lib', 'generated')}`))
    .flatMap((f) => offenders(relative(SRC, f), codeOf(f, readFileSync(f, 'utf8'))));
  expect(bad, 'read the word, tone or glyph through data/states.ts (wordOf, toneOf), never a local table').toEqual([]);
});

it('the rule sees a table indexed by a state in a module and in a component\'s markup', () => {
  expect(offenders('x.ts', "const STL = { ok: 'Compliant' }; const w = STL[v.state] ?? 'Unknown'; const t = T[(r!.tone as string)];").length).toBe(2);
  expect(offenders('y.ts', codeOf('y.svelte', "<script>const G = {};</script><b>{G[n?.phase || '']}</b>"))).toHaveLength(1);
  expect(offenders('z.ts', "const w = wordOf('stage.state', v.state); const a = rows[i].state;")).toEqual([]);
});
