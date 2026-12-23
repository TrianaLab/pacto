// R7-04 (RC10): the property test of the one step evaluation. For every gate type a step can carry and every hold the To
// do can read on it, the Stage's list (stepChecks) reads the held gate as a Problem naming the candidate, the gates the
// hold does not name stay as the step reads them, and with no hold the list is the step's own (changeGates).
import { describe, it, expect } from 'vitest';
import { stepChecks, waitOf } from './gates.ts';
import { changeGates, type StepGate } from '../verdict.ts';

const STEP: StepGate[] = [
  { type: 'contract', state: 'pass', stages: 1 },
  { type: 'readiness', state: 'pass', stages: 1, min: 80, has: 90 },
  { type: 'runtime', state: 'pass', stages: 1 },
  { type: 'health', state: 'pass', stages: 1 },
  { type: 'person', state: 'pass', stages: 1 },
];

describe('one evaluation per step and candidate (R7-04)', () => {
  for (const dim of ['contract', 'readiness', 'runtime', 'health']) {
    it(`a hold on ${dim} reads that gate as the Problem that holds the candidate, and leaves the others`, () => {
      const wait = { svc: 'payments-batch', ver: '1.9.0', env: 'prod', dim, why: `${dim}: needs 80, has 50` };
      const cs = stepChecks(STEP, wait);
      const held = cs.find((c) => c.gate === dim)!;
      expect(held.tri).toBe('Problem');
      expect(held.text).toContain('keeps 1.9.0 waiting');
      expect(held.text).not.toMatch(/: OK/);
      const plain = changeGates(STEP);
      for (const c of cs.filter((x) => x.gate !== dim)) expect(c).toEqual(plain.find((p) => p.gate === c.gate));
    });
  }
  it('with no hold the list is the step\'s own', () => {
    expect(stepChecks(STEP, null)).toEqual(changeGates(STEP));
  });
  it('finds the hold of one service and environment only', () => {
    const ws = [{ svc: 'a', ver: '1', env: 'prod', dim: 'readiness' }, { svc: 'b', ver: '2', env: 'prod', dim: 'health' }];
    expect(waitOf(ws, 'b', 'prod')?.dim).toBe('health');
    expect(waitOf(ws, 'b', 'staging')).toBeNull();
  });
});
