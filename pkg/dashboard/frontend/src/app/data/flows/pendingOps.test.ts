// R8-15 (RC51): an operation is part of its object's state from the moment it is asked: a Back up now asked on the
// database's page names the backup configuration (nightly), yet waits on the database, and every pending row names its
// verb (Backup of subscriptions), so the Audit section never lists an operation as its object alone.
import { it, expect, afterEach, vi } from 'vitest';
import { write, boxOf, pendingOf, pendingSaid, resetPending, alreadySaid } from '../write.ts';
import { api } from '../../../lib/api.ts';

afterEach(() => { vi.restoreAllMocks(); resetPending(); });
const body = { namespace: 'subscriptions', stage: 'subscriptions-production', service: 'subscriptions', type: 'delivery.pacto.trianalab.io/backup', restore: { configuration: 'nightly' }, intentDigest: 'sha256:i' };
it('a backup asked on a box waits on that box, named by its verb, and a second ask links to it', async () => {
  boxOf('subscriptions', 'nightly', 'database');
  let answer!: (v: unknown) => void;
  vi.spyOn(api, 'deliveryPropose').mockImplementation(() => new Promise((ok) => (answer = ok)) as never);
  vi.spyOn(api, 'deliveryOperation').mockResolvedValue({ operation: { metadata: { name: 'op-1' }, status: { phase: 'Running' } } } as never);
  const w = write('deliveryPropose', body as never);
  await Promise.resolve();
  const [p] = pendingOf('databox:subscriptions/database');
  expect(p, 'pending on the box from the moment it is asked').toBeDefined();
  expect(pendingSaid(p)).toBe('Backup of subscriptions: being sent');
  // the same request again is refused, naming the one that waits and linking to it
  await expect(write('deliveryPropose', body as never)).rejects.toMatchObject({ code: 'AlreadyWaiting', message: alreadySaid(p), href: expect.stringContaining('#/') });
  answer({ operation: { metadata: { name: 'op-1' }, status: { phase: 'Running' } } });
  await w;
  const [after] = pendingOf('databox:subscriptions/database');
  expect(pendingSaid(after)).toMatch(/^Backup of subscriptions: running/);
});
