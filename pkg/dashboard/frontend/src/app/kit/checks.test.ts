// One count rule for a step's release checks (#600 M16 phase 5, convergence round 2 item 13): the platform's checks, then
// '+N added by services', SERVED (pkg/facts ladder.checks*, step.checks*: TestStepFacts holds the rule, each gate once by
// name, soak and verify apart). The client partitions a step's rows (splitChecks) and words the served counts.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { splitChecks } from '../data/verdict.ts';

const g = (type: string, stages: number, block?: string) => ({ type, label: type, state: 'clear', rule: type, stages, ...(block ? { block } : {}) });
const STEP = [g('check', 3), g('impact', 3), g('readiness', 3, 'readiness-prod'), g('vuln', 3), g('person', 3, 'approval-prod'), g('waves', 3), g('budget', 1), g('soak', 3)];

describe('the check count rule', () => {
  it('partitions the rows a step draws, one gate per name, the platform\'s first, soak and verify apart', () => {
    const sp = splitChecks(STEP);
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
