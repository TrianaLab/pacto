// One count rule for a step's release checks (#600 M16 phase 5, convergence round 2 item 13): the platform's checks, then
// '+N added by services', SERVED (pkg/facts ladder.checks*, step.checks*: TestStepFacts holds the rule, each gate once by
// name, soak and verify apart; GateGroups groups each gate, TestGateGroups). The client only reads the served group (byGroup).
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { byGroup } from '../data/delivery.ts';

// the step as the environments read serves it: each gate with its group (pkg/facts GateGroups, held by TestGateGroups)
const g = (type: string, group: string, block?: string) => ({ type, label: type, state: 'clear', rule: type, stages: 3, group, ...(block ? { block } : {}) });
const STEP = [g('check', 'services'), g('impact', 'services'), g('readiness', 'platform', 'readiness-prod'), g('vuln', 'services'), g('person', 'platform', 'approval-prod'), g('waves', 'services'), g('budget', ''), g('soak', 'after')];

describe('the check count rule', () => {
  it('draws each gate in the list the server grouped it in, a gate another stands for in none', () => {
    const sp = byGroup(STEP);
    expect(sp.platform.map((x) => x.type)).toEqual(['readiness', 'person']);
    // waves and the error budget are one gate, Progressive rollout, as the rows draw it (cold test 7 C1)
    expect(sp.services.map((x) => x.type)).toEqual(['check', 'impact', 'vuln', 'waves']);
    expect(sp.after.map((x) => x.type)).toEqual(['soak']);
  });
  it('the strip, its popover and the panels say the served count, never a length or a sum of the rows', () => {
    const lm = readFileSync(join(__dirname, '../views/delivery/LmMap.svelte'), 'utf8');
    const sg = readFileSync(join(__dirname, '../views/delivery/StepGates.svelte'), 'utf8');
    expect(lm).toMatch(/fold\(ladderChecks\(l\.name, a, b\)/);
    expect(lm).toMatch(/@const cc = ladderChecks\(/);
    expect(sg).toMatch(/ladderChecks\(ladder, from, r\.id/);
    expect(lm + sg).not.toMatch(/\$\{n\} gates|◆\{gs\.length|◆\{tg\}|checkCount\(/);
  });
});
