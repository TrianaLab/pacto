// R16 (the behavioural detector's rule 4, one status per object): a service listed on a cluster's or a team's page reads
// the status its worst open finding gives it (services.error, services.warning: the map's mark and the Problems list's),
// never its compliance word beside it: eu-prod listed billing-cycles Compliant while Problems marked it ✕.
import { it, expect, afterEach, vi } from 'vitest';
import { serveFacts, settle } from './facts.testkit.ts';
import { serviceMarks } from './facts.ts';

afterEach(() => { vi.restoreAllMocks(); });

it('a marked service reads its mark, an unmarked one its own tone, and nothing reads ok while the marks are read', async () => {
  serveFacts({ 'services.error': { total: 1, known: true, rows: ['reg/billing-cycles'], unit: 'service' }, 'services.warning': { total: 1, known: true, rows: ['reg/api-gateway'], unit: 'service' } });
  expect(serviceMarks({ cluster: 'eu-prod' }), 'while read').toBeNull();
  await settle();
  const m = serviceMarks({ cluster: 'eu-prod' })!;
  expect(['billing-cycles', 'api-gateway', 'orders'].map((n) => m(n, 'ok'))).toEqual(['err', 'warn', 'ok']);
});
