// RC10: a count of what the viewer may not see is always served where it is counted (tests/architecture
// TestHiddenCountsAlwaysServed), so an absent one means "not counted", never "none hidden". A client that reads an absent
// count as 0 (r.breaks?.hidden ?? 0, env.hiddenClusters || 0) says nothing is hidden where nothing was counted. The rule is
// keyed by the served field's role, never by a client name: every integer the API serves (lib/generated/openapi.json, the
// server's own contract) whose name, record or description says it counts what the viewer may not see is a hidden count,
// and every module and component (tests too) that defaults one to 0 with ?? or || fails here.
import { it, expect } from 'vitest';
import ts from 'typescript';
import OPENAPI from '../../lib/generated/openapi.json' with { type: 'json' };
import { sources, lineOf, unwrap, parsed } from '../arch.testkit.ts';

// the same role words the Go guard reads (tests/architecture hidden_counts_served_test.go hidesWords)
const HIDES = /hidden|may not (see|read|list)|cannot (see|read|list)|permissions? hides?\b/i;
type Prop = { type?: string | string[]; description?: string; $ref?: string; allOf?: { $ref?: string }[] };
const SCHEMAS = (OPENAPI as { components: { schemas: Record<string, { properties?: Record<string, Prop> }> } }).components.schemas;
const ints = (rec: string) => Object.entries(SCHEMAS[rec]?.properties ?? {}).filter(([, v]) => [v.type].flat().includes('integer'));
// a count the server nulls when some of what it counts are hidden ("null when ... some are hidden from this caller") is a
// count of what the viewer sees, never one of what they may not
const role = (rec: string, p: string, v: Prop) => HIDES.test(`${p} ${rec}`) || (HIDES.test(v.description ?? '') && !/\bnull when\b[^.;]*\bhidden\b/i.test(v.description ?? ''));
// HIDDEN: a property name that is a hidden count wherever the API serves an integer of that name (hidden, hiddenClusters)
const named = new Map<string, boolean>();
for (const rec of Object.keys(SCHEMAS)) for (const [p, v] of ints(rec)) named.set(p, (named.get(p) ?? true) && role(rec, p, v));
const HIDDEN = new Set([...named].filter(([, all]) => all).map(([p]) => p));
// WITHIN: a name another record shares (services, otherClusters) is a hidden count when it is reached through the property
// that holds a record of hidden counts (team.hidden.services, stats.hidden.otherClusters): parent name -> its counts
const WITHIN = new Map<string, Set<string>>();
for (const s of Object.values(SCHEMAS)) for (const [parent, v] of Object.entries(s.properties ?? {})) {
  const rec = (v.$ref ?? v.allOf?.[0]?.$ref ?? '').replace('#/components/schemas/', '');
  const counts = ints(rec).filter(([p, x]) => role(rec, p, x)).map(([p]) => p);
  if (counts.length) WITHIN.set(parent, new Set([...(WITHIN.get(parent) ?? []), ...counts]));
}

const nameOf = (e: ts.Expression): string | null => {
  const u = unwrap(e);
  if (ts.isPropertyAccessExpression(u)) return u.name.text;
  if (ts.isElementAccessExpression(u) && ts.isStringLiteral(u.argumentExpression)) return u.argumentExpression.text;
  return null;
};
const hiddenCount = (e: ts.Expression): boolean => {
  const u = unwrap(e);
  const k = nameOf(u);
  if (!k) return false;
  if (HIDDEN.has(k)) return true;
  const parent = ts.isPropertyAccessExpression(u) || ts.isElementAccessExpression(u) ? nameOf(u.expression) : null;
  return !!parent && !!WITHIN.get(parent)?.has(k);
};

it('the served hidden counts are known', () => {
  for (const k of ['hidden', 'hiddenClusters', 'hiddenBreaks', 'hiddenDependencies']) expect(HIDDEN.has(k), k).toBe(true);
  expect(WITHIN.get('hidden')?.has('otherClusters')).toBe(true);
});

const isZero = (e: ts.Expression) => { const u = unwrap(e); return ts.isNumericLiteral(u) && u.text === '0'; };
const keyText = (n: ts.PropertyName) => (ts.isIdentifier(n) || ts.isStringLiteral(n) ? n.text : null);
// modelKeys (RC10 debt 3): the fields of the client's own models that hold a served hidden count, by what the code does:
// every object literal property set from one (hiddenDeps: r.hiddenDependencies). A field named so in one model holds the
// same role in every model that names it
export function modelKeys(sfs: readonly ts.SourceFile[]): Set<string> {
  const out = new Set<string>();
  for (const sf of sfs) {
    const visit = (n: ts.Node): void => {
      if (ts.isPropertyAssignment(n) && hiddenCount(n.initializer)) { const k = keyText(n.name); if (k) out.add(k); }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  return out;
}
// zeroHidden: every place sf reads an absent hidden count as 0 (r.breaks?.hidden ?? 0), and, outside a test (a fixture
// is a served answer), every field that holds a served hidden count somewhere (modelKeys) written as a literal 0 into a
// model (hiddenDeps: 0): a model built where nothing counted says none hidden. Nothing counted is null.
export function zeroHidden(sf: ts.SourceFile, model: Set<string>, test = /\.test\.ts$/.test(sf.fileName)): string[] {
  const out: string[] = [];
  const visit = (n: ts.Node): void => {
    if (ts.isBinaryExpression(n) && (n.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken || n.operatorToken.kind === ts.SyntaxKind.BarBarToken)) {
      if (hiddenCount(n.left) && isZero(n.right)) out.push(lineOf(sf, n));
    }
    if (!test && ts.isPropertyAssignment(n) && isZero(n.initializer)) {
      const k = keyText(n.name);
      if (k && model.has(k)) out.push(lineOf(sf, n));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

it('no client reads an absent hidden count as 0, nor writes one as 0 where nothing counted it', { timeout: 120000 }, () => {
  const all = sources().map(({ sf }) => sf);
  const model = modelKeys(all);
  expect(model.has('hiddenDeps'), 'the contract model holds the served hiddenDependencies').toBe(true);
  expect(all.flatMap((sf) => zeroHidden(sf, model))).toEqual([]);
});

it('the hidden-count rule sees a literal 0 written into a model, by the role of its field', () => {
  const model = modelKeys([parsed('m.ts', 'const m = { hiddenDeps: r.hiddenDependencies, hidden: x.hidden };')]);
  expect(zeroHidden(parsed('offline.ts', 'const m = { hiddenDeps: 0, hiddenConsumers: null };'), model)).toHaveLength(1);
  expect(zeroHidden(parsed('x.ts', 'const a = { hidden: 0 }; const b = r.hidden ?? 0;'), model)).toHaveLength(2);
  // a field no served hidden count is ever set into is no hidden count, whatever the API calls its own (live.pending)
  expect(zeroHidden(parsed('x.ts', 'const live = { pending: 0 };'), model)).toEqual([]);
  // a test's fixture is a served answer
  expect(zeroHidden(parsed('fixture.ts', 'const served = { hidden: 0 };'), model, true)).toEqual([]);
  expect(zeroHidden(parsed('x.ts', 'const m = { hiddenDeps: null, deps: 0 };'), model)).toEqual([]);
});
