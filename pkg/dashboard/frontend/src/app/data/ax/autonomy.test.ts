// R11-27 (RC58): agent autonomy has one home (the Stage's Who approves) and its plan names no new term: its own check reads
// as Who approves, never "Autonomy gate", and its title names the step (the Stage when no row names it).
import { it, expect } from 'vitest';
import { raisePlan } from '../api/delivery.ts';

it('the autonomy plan reads its check as Who approves and names its step', async () => {
  const P = await raisePlan('raise:prod/pay-agent-prod:auto-nonbreaking', (async () => ({ predicted: 'Held', next: ['A person approves it'], verdicts: [{ gate: 'pacto.autonomy', result: 'Pass' }, { gate: 'pacto.readiness', result: 'Pass' }] })) as never);
  const keys = P!.facts!.map(([k]) => k);
  expect(keys).toContain('Who approves');
  expect(keys.join(' ')).not.toMatch(/autonomy/i);
  expect(P!.title).toMatch(/^Ask that pay-agent-prod /);
  expect(P!.done).toMatch(/^Asked that pay-agent-prod /);
});
