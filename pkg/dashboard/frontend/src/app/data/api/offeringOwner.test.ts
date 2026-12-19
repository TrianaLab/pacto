// cold test 11 C23: one ownership selector. The header, the YAML view and every control read offeringOwner; when the
// providers' claims disagree, the owner the published offering.yaml declares is the one team that changes it.
import { it, expect } from 'vitest';
import { offeringOwner } from './offerings.ts';

it('reads the owner, else the owner the published offering.yaml declares, else platform', () => {
  const decl = { text: 'pactoVersion: "2.4"\nservice:\n  name: postgresql\n  owner:\n    team: infra-data\n' };
  expect(offeringOwner({ owner: 'data', prov: 'declared' }, decl)).toBe('data');
  expect(offeringOwner({ prov: 'declared' }, decl)).toBe('infra-data');
  expect(offeringOwner({ prov: 'declared' })).toBe('platform');
  expect(offeringOwner({ prov: 'declared' }, { text: 'not: [yaml' })).toBe('platform');
  expect(offeringOwner({ prov: 'inferred' }, decl)).toBe('platform');
});
