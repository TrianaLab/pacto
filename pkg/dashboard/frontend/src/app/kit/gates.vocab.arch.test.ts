// RC10: the gate vocabulary is the server's one record (pkg/facts GateKinds, mirrored as lib/generated/gates.json): which
// step type a gate block type draws as, which gate types are one gate (waves and an error budget are one Progressive
// rollout) and each one's name. A client table that says so again is a second rule that drifts from it. The rule is keyed
// by what a table SAYS, never by its name: every object literal in every module and component (tests too) that gives two
// gate types of one served group the same value (a name, a label, a record of words), or maps a gate block type to the
// step type it draws as, restates the server's record and fails here.
import { it, expect } from 'vitest';
import ts from 'typescript';
import GATES from '../../lib/generated/gates.json' with { type: 'json' };
import { sources, lineOf, unwrap } from '../arch.testkit.ts';

const GK = GATES as { drawnAs: Record<string, string>; groups: Record<string, string> };
const groupOf = (t: string): string => { const d = GK.drawnAs[t] ?? t; return GK.groups[d] ?? d; };
// the gate types the server groups with another (waves, budget, errorBudget and the block types that draw as one)
const GROUPED = new Set([...Object.keys(GK.groups), ...Object.keys(GK.drawnAs).filter((k) => GK.groups[GK.drawnAs[k]])]);
const keyOf = (n: ts.PropertyName): string | null => (ts.isIdentifier(n) || ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) ? n.text : null);

it('no client table restates which gate types are one gate or what a gate block type draws as', { timeout: 120000 }, () => {
  const offenders: string[] = [];
  for (const { sf } of sources()) {
    const visit = (n: ts.Node): void => {
      if (ts.isObjectLiteralExpression(n)) {
        const byGroup = new Map<string, Set<string>>();
        for (const p of n.properties) {
          if (!ts.isPropertyAssignment(p)) continue;
          const k = keyOf(p.name);
          if (!k) continue;
          const v = unwrap(p.initializer);
          // a gate block type mapped to the step type the server draws it as
          if (GK.drawnAs[k] && (ts.isStringLiteral(v) || ts.isNoSubstitutionTemplateLiteral(v)) && v.text === GK.drawnAs[k]) offenders.push(lineOf(sf, p));
          if (!GROUPED.has(k)) continue;
          const g = groupOf(k);
          const vals = byGroup.get(g) ?? new Set<string>();
          const text = v.getText(sf);
          // two gate types of one group given the same value: the table says they are one gate
          if (vals.has(text)) offenders.push(lineOf(sf, p));
          byGroup.set(g, vals.add(text));
        }
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  expect(offenders).toEqual([]);
});
