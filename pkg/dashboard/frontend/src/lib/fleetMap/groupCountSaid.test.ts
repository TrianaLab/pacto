// R17-01 (rule 7): a domain disc that a team's Showing narrows says how many of the domain's served services it shows.
import { it, expect } from 'vitest';
import { groupCountSaid, captionText } from './render';

it('says part of a population as "N of M shown", and the count alone otherwise', () => {
  expect(groupCountSaid({ kind: 'domain' }, 29, 32)).toBe('29 of 32 services shown');
  expect(groupCountSaid({ kind: 'domain' }, 32, 32)).toBe('32 services');
  expect(groupCountSaid({ kind: 'domain' }, 1)).toBe('1 service');
  expect(captionText({ label: 'payments', kind: 'domain' }, 29, 32)).toBe('payments · 29 of 32 services shown');
});

it('says a group\'s match by one rule at every level (R17-21: "30% match" read only at Everything)', async () => {
  const { groupThird } = await import('./render');
  const g = (percent: number | null, kind = 'domain', key = 'payments') => ({ key, kind, match: { percent } }) as never;
  expect(groupThird(g(30), null)).toBe('30% match');
  expect(groupThird(g(null), null)).toBe('no evidence');
  expect(groupThird(g(30, 'external', 'external'), null)).toBe('');
});
