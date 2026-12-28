// R17-01 (rule 7): a domain disc that a team's Showing narrows says how many of the domain's served services it shows.
import { it, expect } from 'vitest';
import { groupCountSaid, captionText } from './render';

it('says part of a population as "N of M shown", and the count alone otherwise', () => {
  expect(groupCountSaid({ kind: 'domain' }, 29, 32)).toBe('29 of 32 services shown');
  expect(groupCountSaid({ kind: 'domain' }, 32, 32)).toBe('32 services');
  expect(groupCountSaid({ kind: 'domain' }, 1)).toBe('1 service');
  expect(captionText({ label: 'payments', kind: 'domain' }, 29, 32)).toBe('payments · 29 of 32 services shown');
});
