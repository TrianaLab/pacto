// cold test 11 C23: one ownership selector. The header, Change owner and every How it is built control read offeringOwner,
// so no control of an offering's page names another team.
import { it, expect } from 'vitest';
import { offeringOwner } from './offerings.ts';

it('reads the owner, else platform (an inferred offering, or providers whose claims disagree)', () => {
  expect(offeringOwner({ owner: 'data', prov: 'declared' })).toBe('data');
  expect(offeringOwner({ prov: 'declared' })).toBe('platform');
  expect(offeringOwner({ owner: 'data', prov: 'inferred' })).toBe('platform');
});
