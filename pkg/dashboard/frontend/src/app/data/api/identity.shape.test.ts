// H9 (R4-23, RC38): every team and person link has one URL shape, built by the identity record (teamHref, personHref),
// and one team under any of its spellings is one key. This walks every source, so a link written by hand fails here.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { teamKey, teamHref, personHref, roleSaid } from './identity.ts';
import { detailHref } from '../../kit/kit.ts';
import { breakdown } from '../../kit/homeFigs.ts';

const SRC = join(__dirname, '../../..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['generated', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.(test|spec)\.ts$/.test(f) ? [p] : []; });

describe('one identity record for teams and people (H9, RC38)', () => {
  // (the router's redirect table names the old addresses it moves)
  it('no source but the identity record writes a team or person address', () => {
    const bad = files(SRC).filter((f) => !f.endsWith('data/api/identity.ts') && !f.endsWith('app/router.ts')).flatMap((f) => { const s = readFileSync(f, 'utf8'); return [...s.matchAll(/#\/(teams|people|owners)\//g)].map(() => relative(SRC, f)); });
    expect(bad).toEqual([]);
  });
  it('every builder of a team link agrees with teamHref', () => {
    for (const t of ['payments', 'team/payments', '']) { expect(detailHref('team', t)).toBe(teamHref(t)); }
    expect(breakdown('services', 'team', [{ kind: 'team', key: 'team/payments', services: 1 }] as never)[0].href).toBe(teamHref('team/payments'));
  });
  it('a team is one key whatever spelling names it, a person one page whatever case', () => {
    expect(new Set(['payments', 'payments-team', 'team/payments', 'Team Payments', 'team-payments'].map(teamKey))).toEqual(new Set(['payments']));
    expect(personHref('Alice@Example.com ')).toBe(personHref('alice@example.com'));
    expect(roleSaid('dri')).toBe('directly responsible');
  });
});

// R4-23: a picked chip (Change owner's team, a lens) looks picked: every chip that marks itself aria-current has a style
it('every chip state a component sets has a look in the styles', () => {
  const css = readFileSync(join(SRC, 'app/styles/shell.css'), 'utf8');
  expect(css).toMatch(/\.chip\[aria-current="true"\]\s*\{[^}]*background/);
});

// R9-16 (RC38): one team, one page: every spelling that names a team (commerce, commerce-team, team/commerce, team:commerce,
// Team Commerce) links to the same address, so no page reads "Team team/commerce" with nobody in it
import { it as it2, expect as expect2 } from 'vitest';
import { teamHref as th, teamSaid as ts } from './identity.ts';
it2('every spelling of a team opens one page and reads one way', () => {
  const spellings = ['commerce', 'commerce-team', 'team/commerce', 'team:commerce', 'team-commerce', 'Team Commerce', ' commerce '];
  expect2(new Set(spellings.map(th))).toEqual(new Set(['#/teams/commerce']));
  expect2(new Set(spellings.map(ts))).toEqual(new Set(['team commerce']));
});
