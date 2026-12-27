// RC06: what a state word means (the word a reader sees, its tone, its glyph) is the server's, decided once in Go
// (pkg/facts States) and read through data/states.ts (wordOf, toneOf, is). A lookup table indexed by a record's state
// (STL[v.state], TARGET_ST[r.state], ENV_TONE[e.state], GL[n.tone]) is a second vocabulary: each page words and tones the
// same state its own way, and a state the table does not list reads as nothing, or as ok. This walks every module and
// component under src (tests too) and fails any element access keyed by a .state, .status, .phase or .tone, whatever the
// table is named or where it lives (data/states.ts reads the server's table by field and value, never by a record's state).
// ARCH_SRC points it at another checkout (the pre-fix tree).
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, parsed, codeOf, unwrap } from '../arch.testkit.ts';

const KEYS = new Set(['state', 'status', 'phase', 'tone']);

// a key that is a record's state: x.state, x?.tone, x!.phase, (x.status), x.state ?? '', x.tone as T (the tables of the
// served state words, however they are indexed, are states.tables.arch.test.ts's)
const isStateKey = (e: ts.Expression): boolean => { const u = unwrap(e); return ts.isPropertyAccessExpression(u) && KEYS.has(u.name.text); };

function offenders(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isElementAccessExpression(n) && isStateKey(n.argumentExpression)) bad.push(`${sf.fileName}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} ${n.getText(sf).slice(0, 90)}`);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no table is indexed by a record\'s state, status, phase or tone outside data/states.ts: every state reads the served words (RC06)', () => {
  const bad = sources().flatMap(({ sf }) => offenders(sf));
  expect(bad, 'read the word, tone or glyph through data/states.ts (wordOf, toneOf), never a local table').toEqual([]);
});

it('the rule sees a table indexed by a state in a module and in a component\'s markup', () => {
  expect(offenders(parsed('x.ts', "const STL = { ok: 'Compliant' }; const w = STL[v.state] ?? 'Unknown'; const t = T[(r!.tone as string)];")).length).toBe(2);
  expect(offenders(parsed('y.ts', codeOf('y.svelte', "<script>const G = {};</script><b>{G[n?.phase || '']}</b>")))).toHaveLength(1);
  expect(offenders(parsed('z.ts', "const w = wordOf('stage.state', v.state); const a = rows[i].state;"))).toEqual([]);
});
