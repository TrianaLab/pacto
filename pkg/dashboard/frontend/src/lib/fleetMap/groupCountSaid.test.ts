// R17-01 (rule 7): a domain disc that a team's Showing narrows says how many of the domain's served services it shows.
import { it, expect } from 'vitest';
import { groupCountSaid } from './render';

it('says part of a population as "N of M shown", and the count alone otherwise', () => {
  expect(groupCountSaid({ kind: 'domain' }, 29, 32)).toBe('29 of 32 services shown');
  expect(groupCountSaid({ kind: 'domain' }, 32, 32)).toBe('32 services');
  expect(groupCountSaid({ kind: 'domain' }, 1)).toBe('1 service');
});

// text diet (2026-12-29): a group's match is Metrics' figure; a bubble says only its mode's state in words
it('says a group\'s mode line by one rule at every level, never its match', async () => {
  const { groupThird } = await import('./render');
  const g = (percent: number | null, kind = 'domain', key = 'payments') => ({ key, kind, match: { percent } }) as never;
  expect(groupThird(g(30), null)).toBe('');
  expect(groupThird(g(null), null)).toBe('');
  expect(groupThird(g(30, 'external', 'external'), null)).toBe('');
});
