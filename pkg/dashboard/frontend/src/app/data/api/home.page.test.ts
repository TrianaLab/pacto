// R9-22 (RC23, fact findings.open): the open findings page past 500, and the figure is the server's total, never the page
import { it, expect, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { readAttentionPage, openFindings, ATTENTION_PAGE } from './home.ts';
it('reads the page at an offset and says the server total, so 500 is first N of M', async () => {
  const spy = vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: Array.from({ length: 3 }, (_, i) => ({ key: `k${i}` })), total: 1203, nextOffset: 1000 } as never);
  const p = await readAttentionPage(ATTENTION_PAGE * 2);
  expect(spy).toHaveBeenCalledWith(expect.objectContaining({ offset: 1000, limit: ATTENTION_PAGE }));
  const F = openFindings(p);
  expect([F.rows.length, F.total, F.unit]).toEqual([3, 1203, 'finding']);
});
