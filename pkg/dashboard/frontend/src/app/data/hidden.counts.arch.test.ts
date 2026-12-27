// RC10: a count of what the viewer may not see is always served where it is counted (tests/architecture
// TestHiddenCountsAlwaysServed), so an absent one means "not counted", never "none hidden". A client that reads an absent
// count as 0 (r.breaks?.hidden ?? 0, env.hiddenClusters || 0) says nothing is hidden where nothing was counted. The rule is
// keyed by the served field's role, never by a client name: every integer the API serves (lib/generated/openapi.json, the
// server's own contract) whose name, record or description says it counts what the viewer may not see is a hidden count,
// and every module and component (tests too) that defaults one to 0 with ?? or || fails here.
import { it, expect } from 'vitest';
import ts from 'typescript';
import OPENAPI from '../../lib/generated/openapi.json' with { type: 'json' };
import { sources, lineOf, unwrap } from '../arch.testkit.ts';

// the same role words the Go guard reads (tests/architecture hidden_counts_served_test.go hidesWords)
const HIDES = /hidden|may not (see|read|list)|cannot (see|read|list)|permissions? hides?\b/i;
type Prop = { type?: string | string[]; description?: string; $ref?: string; allOf?: { $ref?: string }[] };
const SCHEMAS = (OPENAPI as { components: { schemas: Record<string, { properties?: Record<string, Prop> }> } }).components.schemas;
const ints = (rec: string) => Object.entries(SCHEMAS[rec]?.properties ?? {}).filter(([, v]) => [v.type].flat().includes('integer'));
const role = (rec: string, p: string, v: Prop) => HIDES.test(`${p} ${rec} ${v.description ?? ''}`);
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

it('no client reads an absent hidden count as 0', { timeout: 120000 }, () => {
  const offenders: string[] = [];
  for (const { sf } of sources()) {
    const visit = (n: ts.Node): void => {
      if (ts.isBinaryExpression(n) && (n.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken || n.operatorToken.kind === ts.SyntaxKind.BarBarToken)) {
        const r = unwrap(n.right);
        if (hiddenCount(n.left) && ts.isNumericLiteral(r) && r.text === '0') offenders.push(lineOf(sf, n));
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  expect(offenders).toEqual([]);
});
