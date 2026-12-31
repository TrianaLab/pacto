// W9 cold approver: the decision page and its confirm step say what a person signs past. A gate judged only once the
// version runs is said as such (afterSaid), never left as an unaccepted "Not run yet"; an Unknown is said in words beside
// its gate (checksOf); what the change itself is reads the promoter's diff (changeSaid); a reason never ends in two stops.
import { describe, it, expect } from 'vitest';
import type { StepEvaluation } from './steps.ts';
import { afterSaid, changeSaid } from './decision.ts';
import { reasonSaid } from '../flows/outcome.ts';
import type { DeliveryOperation } from '../../../lib/api.ts';

type Gate = NonNullable<StepEvaluation['gates']>[number];
const gate = (g: Partial<Gate>) => ({ type: 'impact', platform: true, rule: 'r', result: 'pass', verdict: 'Pass', in: true, ...g }) as Gate;
const step = (gates: Gate[]) => ({ gates }) as StepEvaluation;
const op = (type: string, plan: Record<string, unknown>) => ({ spec: { type }, status: { plan } }) as unknown as NonNullable<DeliveryOperation['operation']>;

describe('what a decision signs past, in words', () => {
  it('says the gates judged once the version runs, and nothing when the step judges none after release', () => {
    expect(afterSaid(step([gate({ type: 'check', result: 'notrun', verdict: 'Unknown', after: true, in: false }), gate({ type: 'soak', result: 'notrun', verdict: 'Unknown', after: true, in: false })]), 'prod'))
      .toBe('Checked once it runs in prod: Contract check and Soak time. Approving does not skip them: if one fails, Pacto marks the change failed');
    expect(afterSaid(step([gate({})]), 'prod')).toBe('');
    // an after-release gate that failed is listed on the way in already, so it is not said twice
    expect(afterSaid(step([gate({ type: 'verify', result: 'fail', verdict: 'Fail', after: true, in: true })]), 'prod')).toBe('');
  });
  it('says what the change is from the promoter diff, with the compare page, or that nothing runs to compare it with', () => {
    const versions = { 'sha256:a': '1.7.0', 'sha256:b': '1.8.0' };
    expect(changeSaid(op('delivery.pacto.trianalab.io/promote', { from: 'sha256:a', to: 'sha256:b', verdicts: [{ gate: 'pacto.diff', message: 'Non-breaking: 1 contract change' }] }), versions, 'payments-webhooks', 'prod'))
      .toEqual({ said: 'payments-webhooks 1.7.0 → 1.8.0: Non-breaking: 1 contract change', href: '#/services/payments-webhooks/changes?compare=1.7.0..1.8.0' });
    const first = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b' }), versions, 'payments-service', 'prod');
    expect(first?.href).toBe('');
    expect(first?.said).toContain('first version Pacto reads running in prod');
    // W9 cold approver M2: with nothing read running there, the last promotion the Audit log records is compared with
    const recorded = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b', verdicts: [{ gate: 'pacto.diff', message: 'first version on this Stage' }] }), versions, 'payments-service', 'prod', { version: '1.7.0', at: '2026-10-19T10:00:00Z' });
    expect(recorded?.href).toBe('#/services/payments-service/changes?compare=1.7.0..1.8.0');
    expect(recorded?.said).toMatch(/^payments-service 1\.7\.0 → 1\.8\.0: Pacto reads nothing running in prod, so this compares with 1\.7\.0, the last version the Audit log records as promoted there/);
    expect(recorded?.said).not.toContain('first version');
    expect(changeSaid(op('delivery.pacto.trianalab.io/restart', {}), versions, 'x', 'prod')).toBeNull();
  });
  it('drops a reason\'s own closing stop, since every surface ends the sentence itself', () => {
    expect(reasonSaid('wait until after the contract check runs.')).toBe('Reason: wait until after the contract check runs');
    expect(reasonSaid('  ')).toBe('No reason given');
  });
});
