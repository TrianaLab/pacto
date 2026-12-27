import { describe, it, expect, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { createDeclareFlow } from './declareFlow.svelte.ts';

// R15-fields: a declare answer with no plan carries the server's refusal (pkg/dashboard planOrRefusal), shown as served:
// no code or words of the page's own
describe('a declaration with no plan', () => {
  it('shows the refusal the answer carries, code and words unchanged', async () => {
    const refusal = { code: 'Unplannable', message: 'Pacto built no declaration plan for service:pay and named no reason: plan it again', path: 'request', cli: '' };
    vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ refusal } as never);
    const f = createDeclareFlow({ kind: 'service', name: 'pay', body: () => ({ serviceKey: 'service:pay' }) as never });
    await f.preview();
    expect(f.errs).toEqual([refusal]);
    expect(f.ready).toBe(false);
  });
});
