// cold test 11 C6, RC10: one set for who a change reaches. The board's popover, the decision page and its confirm step
// all say the consumers the server serves on the change (pkg/dashboard changeConsumers: its impact floor joined with the
// fleet's callers), never a set joined here: none read is unknown, never "no service calls it".
import { it, expect } from 'vitest';
import { withAsk, planOf, setHeld } from './delivery.ts';

it('says a change\'s consumers the same on the popover and the confirm step, from the served set', () => {
  const h = { namespace: 'prod', name: 'pay', service: 'payments-webhooks', stage: 'pay', consumers: ['payments-router'] };
  const pop = withAsk([{ st: 'waiting', key: 'prod/pay', lad: '', from: '', pi: 0, pv: [] }] as never, [h] as never, [])[0].pv[0];
  setHeld([h] as never);
  const dlg = planOf('approve:prod/pay')!.facts!.find(([k]) => k === 'Consumers');
  expect(pop).toEqual(['Consumers', 'payments-router']);
  expect(dlg).toEqual(pop);
});

it('says an unread set as unknown and a known empty one as none', () => {
  const row = (consumers: unknown) => withAsk([{ st: 'waiting', key: 'prod/pay', lad: '', from: '', pi: 0, pv: [] }] as never, [{ namespace: 'prod', name: 'pay', consumers }] as never, [])[0].pv[0][1];
  expect(row(null)).toMatch(/^unknown/);
  expect(row([])).toBe('no service calls it');
});
