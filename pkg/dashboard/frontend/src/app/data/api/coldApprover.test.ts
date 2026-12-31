// W9 cold approver: the decision page and its confirm step say what a person signs past. A gate judged only once the
// version runs is said as such (afterSaid), never left as an unaccepted "Not run yet"; an Unknown is said in words beside
// its gate (checksOf); what the change itself is reads the promoter's diff (changeSaid); a reason never ends in two stops.
import { describe, it, expect } from 'vitest';
import { checksOf, type StepEvaluation } from './steps.ts';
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
  it('says what the change is against the served base, links the compare page only when both versions can be compared, or says nothing runs to compare it with', () => {
    const versions = { 'sha256:a': '1.7.0', 'sha256:b': '1.8.0' };
    expect(changeSaid(op('delivery.pacto.trianalab.io/promote', { from: 'sha256:a', to: 'sha256:b', verdicts: [{ gate: 'pacto.diff', message: 'Non-breaking: 1 contract change' }] }), versions, 'payments-webhooks', 'prod', { version: '1.7.0', source: 'plan', comparable: true }))
      .toEqual({ said: 'payments-webhooks 1.7.0 → 1.8.0: Non-breaking: 1 contract change', href: '#/services/payments-webhooks/changes?compare=1.7.0..1.8.0' });
    const first = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b' }), versions, 'payments-service', 'prod');
    expect(first?.href).toBe('');
    expect(first?.said).toContain('first version Pacto reads running in prod');
    // W9 cold approver M3: a version read running there (what the Changes page says runs) is what it is compared with,
    // and the promoter's 'first version on this Stage' is never said beside it
    const running = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b', verdicts: [{ gate: 'pacto.diff', message: 'first version on this Stage' }] }), versions, 'payments-service', 'prod', { version: '1.7.0', source: 'running', comparable: true });
    expect(running).toEqual({ said: 'payments-service 1.7.0 → 1.8.0: 1.7.0 runs in prod now', href: '#/services/payments-service/changes?compare=1.7.0..1.8.0' });
    // W9 cold approver M2: with nothing read running there, the last promotion the Audit log records is compared with
    const recorded = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b', verdicts: [{ gate: 'pacto.diff', message: 'first version on this Stage' }] }), versions, 'payments-service', 'prod', { version: '1.7.0', source: 'recorded', at: '2026-10-19T10:00:00Z', comparable: true });
    expect(recorded?.href).toBe('#/services/payments-service/changes?compare=1.7.0..1.8.0');
    expect(recorded?.said).toMatch(/^payments-service 1\.7\.0 → 1\.8\.0: Pacto reads nothing running in prod, so this compares with 1\.7\.0, the last version the Audit log records as promoted there/);
    expect(recorded?.said).not.toContain('first version');
    // W9 cold approver M1: a version the catalog holds no contract of is never linked to a compare page that cannot compare it
    const missing = changeSaid(op('delivery.pacto.trianalab.io/promote', { to: 'sha256:b' }), versions, 'payments-service', 'prod', { version: '1.7.0', source: 'running', comparable: false, missing: '1.8.0' });
    expect(missing?.href).toBe('');
    expect(missing?.said).toContain('the contract catalog holds no contract of 1.8.0');
    expect(changeSaid(op('delivery.pacto.trianalab.io/restart', {}), versions, 'x', 'prod')).toBeNull();
  });
  // W9 cold approver m5, M2: a gate's reason names who decided as the banner does (actorWord), and the reasons it lists
  // one per line are taken out of its sentence, never one run-on list
  it('words a gate reason with the person\'s name and its reasons apart', () => {
    (globalThis as unknown as { __pactoPeople?: unknown }).__pactoPeople = [['alice@example.com', 'Alice', 'person', 'alice@example.com']];
    expect(checksOf(step([gate({ type: 'person', result: 'fail', verdict: 'Fail', reason: 'Rejected by alice@example.com' })]))[0].text).toBe('Approval: Rejected by Alice');
    expect(checksOf(step([gate({ type: 'person', result: 'fail', verdict: 'Fail', reason: 'Rejected by alice@example.com: the notes are missing.' })]))[0].text).toBe('Approval: Rejected by Alice: the notes are missing.');
    delete (globalThis as unknown as { __pactoPeople?: unknown }).__pactoPeople;
    const reasons = ['callers in the clusters it could not read are not seen', 'a source of callers answered only in part'];
    const c = checksOf(step([gate({ result: 'unknown', verdict: 'Unknown', reason: `Unknown: Pacto could not check every caller: ${reasons.join(', ')}`, reasons })]))[0];
    expect(c.text).toBe('Impact check: Unknown: Pacto could not check every caller');
    expect(c.reasons).toEqual(reasons);
  });
  it('drops a reason\'s own closing stop, since every surface ends the sentence itself', () => {
    expect(reasonSaid('wait until after the contract check runs.')).toBe('Reason: wait until after the contract check runs');
    expect(reasonSaid('  ')).toBe('No reason given');
  });
});
