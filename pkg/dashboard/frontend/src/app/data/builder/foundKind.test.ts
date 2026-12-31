// W3 P3 (#706 step 5): a found row is named by the kind the server read it from (Fleet.InferredOfferingFacts.from,
// "<kind> <name>"), never a word the client picks: a Helm release reads as one, a CompositeResourceDefinition as one.
import { it, expect } from 'vitest';
import { foundItems, foundKindOf } from './catalog.ts';

const off = (n: string, from: string, candidates?: string[]) => ({ n, key: `k:${n}`, v: '', prov: 'inferred', pub: '', src: '', xrd: false, source: from, candidates } as never);

it('a found row is labelled by its served kind and names the interface it becomes', () => {
  expect(foundKindOf('Helm release payments/redis')).toBe('Helm release');
  expect(foundKindOf('CompositeResourceDefinition xpostgresqlinstances.acme.io')).toBe('CompositeResourceDefinition');
  expect(foundKindOf('XPostgreSQLInstance')).toBe('XPostgreSQLInstance');
  expect(foundKindOf('')).toBe('');
  const items = foundItems({ found: [off('redis', 'Helm release payments/redis', ['cache']), off('pg', 'CompositeResourceDefinition xpg.acme.io')], foundGp: [] });
  expect(items.map((x) => [x.n, x.said, x.becomes])).toEqual([['redis', 'Helm release', 'cache'], ['pg', 'CompositeResourceDefinition', '']]);
});

it('thousands of found rows with long names keep their served kind', () => {
  const long = 'x'.repeat(200);
  const items = foundItems({ found: Array.from({ length: 3000 }, (_, i) => off(`${long}${i}`, `Helm release ns/${long}${i}`)), foundGp: [] });
  expect(items).toHaveLength(3000);
  expect(new Set(items.map((x) => x.said))).toEqual(new Set(['Helm release']));
});

it('a found row reads its real kind: an XRD the composite kind it defines, a Helm release its chart, in the glossary words', async () => {
  const { realKindSaid, FOUND_WORDS } = await import('./catalog.ts');
  const NAMES = (await import('../../../lib/generated/names.json', { with: { type: 'json' } })).default as { labels: string[] };
  for (const w of Object.values(FOUND_WORDS)) expect(NAMES.labels, `${w} is a glossary label (found-item)`).toContain(w);
  expect(realKindSaid({ n: 'pg', xrd: true, source: 'CompositeResourceDefinition xpg.acme.io', defines: 'XPostgreSQLInstance' })).toBe('Defines XPostgreSQLInstance');
  expect(realKindSaid({ n: 'redis', xrd: false, source: 'Helm release payments/redis', chart: 'bitnami-redis' })).toBe('Helm release payments/redis (chart bitnami-redis)');
  expect(realKindSaid({ n: 'x', xrd: true })).toBe('');
  const items = foundItems({ found: [{ ...(off('pg', 'CompositeResourceDefinition xpg.acme.io') as object), xrd: true, defines: 'XPostgreSQLInstance' } as never], foundGp: [] });
  expect(items[0].real).toBe('Defines XPostgreSQLInstance');
});
