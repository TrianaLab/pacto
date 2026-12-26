// R14-11 (RC98, unified audit round 14, lane facts): property. Every list a create wizard keys its cards by (Found,
// Starters, Interface, for every goal) names each pick once by cfPickKey, however many found kinds start from the same
// start (two XRDs both start from {}) and whatever the catalog reads twice, so no keyed list meets a duplicate key.
import { describe, it, expect } from 'vitest';
import { cfFound, cfPickKey, cfStarters, cfIfaces, CF_FLOWS } from './arrives.ts';
import type { FoundCatalog } from './offerings.ts';

const off = (n: string, extra: Record<string, unknown> = {}) => ({ n, key: `ghcr.io/x/${n}`, prov: 'inferred', xrd: true, ...extra });
const CAT = { offerings: [off('redis'), off('postgres'), off('bucket'), off('redis')], golden: [{ n: 'web', key: 'template:default/web', prov: 'inferred', acceptable: true }, { n: 'web', key: 'template:default/web', prov: 'inferred', acceptable: true }] } as unknown as FoundCatalog;
const RUNNING = [{ name: 'redis', ns: 'cache', kind: 'helm', found: true }, { name: 'redis', ns: 'cache', kind: 'helm', found: true }] as never[];
const IF = [{ n: 'cache', key: 'catalog/cache', v: '1.0.0', cat: '', fam: '', adapters: ['a'], offerings: [] }, { n: 'cache', key: 'catalog/cache@2', v: '2.0.0', cat: '', fam: '', adapters: ['b'], offerings: [] }];

describe('every wizard list keys each pick once (R14-11)', () => {
  for (const goal of CF_FLOWS) it(goal, () => {
    for (const [what, xs] of [['found', cfFound(goal, CAT, RUNNING)], ['starters', cfStarters(goal)], ['interfaces', cfIfaces(IF)]] as const) {
      const keys = xs.map(cfPickKey), ids = xs.map((x) => x.id);
      expect(new Set(keys).size, `${goal} ${what}: ${keys.join(', ')}`).toBe(keys.length);
      if (what !== 'found') expect(new Set(ids).size, `${goal} ${what} by id`).toBe(ids.length);
    }
  });
  it('two found XRDs are two picks, though both start from {}', () => {
    const xs = cfFound('offer', CAT, []);
    expect(xs.map((x) => x.id)).toEqual(['redis', 'postgres', 'bucket']);
  });
});
