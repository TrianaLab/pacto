// RC38: the reader's teams are one list, each team's label beside the owner key /api/me pairs it with, so a scope of the
// reader's own team is the fleet's key however a contract spells the team (carol's commerce is team:commerce-team), and
// any other team goes out through the one team normaliser (teamRef), which the server matches in every spelling.
import { describe, it, expect, afterEach } from 'vitest';
import { scope, ownerKey, ownTeam } from './scope.ts';

afterEach(() => { scope.mine = []; });

describe('one list of the reader’s teams', () => {
  it('reads the reader’s own team by the key /api/me pairs with its label, and any other team through teamRef', () => {
    scope.mine = [{ label: 'commerce', key: 'team:commerce-team' }, { label: 'orders', key: 'team:orders' }, { label: 'ana', key: 'dri:ana' }];
    expect(scope.teams).toEqual(['commerce', 'orders', 'ana']);
    expect(ownTeam()).toBe('team:commerce-team');
    expect(ownerKey('commerce')).toBe('team:commerce-team');
    expect(ownerKey('ana')).toBe('dri:ana');
    expect(ownerKey('Team Bookings')).toBe('team:bookings');
    expect(ownerKey('team:x-team')).toBe('team:x-team');
  });
});
