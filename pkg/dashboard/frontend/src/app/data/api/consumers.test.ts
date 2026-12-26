// cold test 11 C6: one rule for who calls a change's service. The board's popover, the decision page and its confirm step
// read consumersOf: the consumers the change names, else the fleet's callers, the served service.callers (pkg/facts), never
// "no service calls it" on one surface while another says 1.
import { it, expect, vi } from 'vitest';

vi.mock('../fact.svelte.ts', async (orig) => ({ ...(await orig<typeof import('../fact.svelte.ts')>()), factNow: async (key: string) => ({ state: 'known', key, total: 1, more: false, rows: ['payments-router'], unit: 'caller', scope: {}, asOf: '' }) }));
import { withAsk, planOf, setHeld, consumersOf } from './delivery.ts';

it('counts a change\'s consumers the same on the popover and the confirm step', async () => {
  const h = { namespace: 'prod', name: 'pay', service: 'payments-webhooks', stage: 'pay', consumers: [] };
  expect(consumersOf('payments-webhooks', [])).toBeUndefined();
  await vi.waitFor(() => expect(consumersOf('payments-webhooks', [])).toEqual({ names: ['payments-router'], said: '1 caller' }));
  const pop = withAsk([{ st: 'waiting', key: 'prod/pay', lad: '', from: '', pi: 0, pv: [] }] as never, [h] as never, [])[0].pv[0];
  setHeld([h] as never);
  const dlg = planOf('approve:prod/pay')!.facts!.find(([k]) => k === 'Consumers');
  expect(pop).toEqual(['Consumers', 'payments-router']);
  expect(dlg).toEqual(pop);
});
