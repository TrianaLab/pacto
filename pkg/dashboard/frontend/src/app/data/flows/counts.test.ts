// R6-04 (RC12), the property: the count sentence counts the scope the grid shows; under a filter it never counts the
// whole catalog
import { it, expect } from 'vitest';
import { offeringCountsIn } from '../facts.registry.ts';

const off = (n: string, cat: string, prov = 'declared') => ({ n, cat, prov }) as never;
const catalog = { offerings: [], req: { offerings: [], total: 1 }, golden: [] } as never;
it('under a filter it counts what the filter keeps, and names the filter', () => {
  const can = [off('redis', 'cache'), off('pg', 'database')], cannot = [off('memcached', 'cache'), off('found', 'cache', 'inferred'), off('mysql', 'database')];
  const keep = (o: { cat: string }) => o.cat === 'cache';
  const c = offeringCountsIn(catalog, can, cannot, keep as never, 'cache');
  expect([c.mine, c.all]).toEqual([1, 2]);
  expect(c.said).toBe('In cache, you can add 1 of the 2 offerings the platform offers; the rest are under Not available to you.');
});
