// R7-06 (RC56): a compare page describes the revisions in its address. The contract page's model (its status tags, its
// map and its "What does X offer") is the compare's to revision, never the newest whatever the address says; every
// compare route goes through the one entity loader, so this holds for each of them.
import { it, expect, vi } from 'vitest';

const sh = vi.hoisted(() => ({
  loadContract: vi.fn(async (name: string, ver?: string) => ({ model: { name, version: ver ?? '2.0.0' } })),
  compareOf: vi.fn(async () => ({ changes: [] })),
  loadHistory: vi.fn(async () => null),
}));
vi.mock('../../data/shell/entity.ts', async (orig) => ({ ...(await orig<typeof import('../../data/shell/entity.ts')>()), ...sh }));

import { pages } from '../entity/entity.ts';
// R13-28 (RC94): the contract page's ?compare= address is a legacy door the page redirects to the Changes tab; its loader
// still reads the pair it names, so the redirect lands on the same revisions
const compareHref = (svc: string, a: string, b: string) => `#/services/${svc}/contract?compare=${a}..${b}`;
import type { Route } from '../../router.ts';

const route = (h: string): Route => { const [path, qs = ''] = h.slice(1).split('?'); return { path, seg: path.split('/').filter(Boolean), query: new URLSearchParams(qs) }; };

it('loads the compare\'s to revision for every compare address', async () => {
  for (const [a, b] of [['1.1.0', '1.2.0'], ['0.1.0', '0.2.0'], ['2.0.0', '1.0.0']]) {
    const r = route(compareHref('payments-reconciler', a, b));
    const got = (await pages[0].load!(r)) as { model: { version: string } };
    expect(got.model.version, `${a}..${b}`).toBe(b);
    expect(sh.compareOf).toHaveBeenLastCalledWith('payments-reconciler', a, b);
  }
  // the plain contract page keeps the newest revision
  const plain = (await pages[0].load!(route('#/services/payments-reconciler/contract'))) as { model: { version: string } };
  expect(plain.model.version).toBe('2.0.0');
});

it('loads the revision the compare resolved when B is a word (latest, running in prod, last breaking)', async () => {
  sh.compareOf.mockResolvedValueOnce({ changes: [], b: { key: 'k', version: '1.4.0' } } as never);
  const got = (await pages[0].load!(route(compareHref('payments-reconciler', '1.0.0', 'latest')))) as { model: { version: string } };
  expect(got.model.version).toBe('1.4.0');
});
