// RC38: the dashboard's one team normaliser (teamKey) reads every team the way the server's (pkg/contract TeamName)
// does, over the one table both are held to (pkg/contract/testdata/team-names.json, TestTeamNameCases).
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { teamKey } from './identity.ts';
import { externalVendor, ownerKind, sameOwner, sameTeam, teamOwnerKey, uniqueOwners, uniqueTeams } from '../../../lib/team.ts';

const { cases, vendors } = JSON.parse(readFileSync(join(__dirname, '../../../../../../contract/testdata/team-names.json'), 'utf8')) as { cases: [string, string][]; vendors: [string, string][] };

it('teamKey is contract.TeamName on every case', () => {
  expect(cases.length).toBeGreaterThan(5);
  for (const [in_, want] of cases) expect(teamKey(in_), in_).toBe(want);
});

// the one comparison and the one key are the same table read: a team in any spelling, label or key, is one team, so a
// scope arriving as team:payments-team is the reader's payments and a gate rule never offers a team it already holds
it('sameTeam and teamOwnerKey read every case as its one team', () => {
  for (const [in_, want] of cases) {
    if (!want) { expect(sameTeam(in_, want), in_).toBe(false); continue; }
    expect(sameTeam(in_, want), in_).toBe(true);
    expect(sameTeam(teamOwnerKey(in_), want), in_).toBe(true);
    expect(sameTeam(teamOwnerKey(in_), teamOwnerKey(want)), in_).toBe(true);
    expect(teamOwnerKey(in_), in_).toBe(teamOwnerKey(want));
  }
  expect(sameTeam('team:payments', 'team:checkout')).toBe(false);
});

// the vendor an owner team names is read through the one form on both sides (ExternalVendorID): External/Stripe and
// external/stripe-team are Stripe's on the server and in every page alike
it('externalVendor is contract.ExternalVendorID on every case', () => {
  expect(vendors.length).toBeGreaterThan(3);
  for (const [in_, want] of vendors) expect(externalVendor(in_), in_).toBe(want);
});

// the one owner comparison (SameOwnerKey): a team key in any spelling is one owner, a DRI is its own value, and a team and
// a DRI spelled alike are two owners
it('sameOwner reads every team case as its one owner key', () => {
  for (const [in_, want] of cases) if (want) expect(sameOwner(teamOwnerKey(in_), teamOwnerKey(want)), in_).toBe(true);
  expect([sameOwner('team:payments-team', 'team:Team Payments'), sameOwner('dri:alice', 'dri:alice'), sameOwner('dri:alice', 'team:alice'), sameOwner('team:payments', 'team:checkout'), sameOwner('', ''), sameOwner('payments', 'payments')]).toEqual([true, true, false, false, false, true]);
});

// RC38 debt 3: a list of owners or teams names each once in its first spelling, by the same comparison; an owner key's kind
// is read by the one module, never cut on its colon
it('uniqueOwners, uniqueTeams and ownerKind read owners the one way', () => {
  for (const [in_, want] of cases) if (want) expect(uniqueOwners([teamOwnerKey(want), teamOwnerKey(in_)]), in_).toEqual([teamOwnerKey(want)]);
  expect(uniqueOwners(['team:payments', 'team:payments-team', 'dri:alice', 'team:alice'])).toEqual(['team:payments', 'dri:alice', 'team:alice']);
  expect(uniqueTeams(['payments', 'payments-team', 'team/payments', 'checkout'])).toEqual(['payments', 'checkout']);
  expect([ownerKind('team:payments'), ownerKind('dri:alice'), ownerKind('payments')]).toEqual(['team', 'dri', '']);
});
