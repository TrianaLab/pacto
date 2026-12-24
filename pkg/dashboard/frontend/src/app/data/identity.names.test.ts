// R10-10 (RC38): one display name per team. A team is said by the identity record (data/api/identity.ts teamSaid: "team
// payments" whatever spelling the record carries), never composed by hand ("payments team", "team commerce-team",
// "commerce-team team"). This walks every source under src/app and counts each hand-made team name; TEAM_BY_HAND holds what
// each file still writes, by its owner lane, and it only shrinks.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { teamSaid } from './api/identity.ts';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const HAND = /`team \$\{|\$\{[^}`]*\} team\b|'team ' \+ |\+ ' team'/g;
export const teamsByHand = (s: string): number => (s.replace(/^\s*\/\/.*$/gm, '').match(HAND) ?? []).length;
const TEAM_BY_HAND: Record<string, number> = {
  'kit/WhoCan.svelte': 2, // shell
  'kit/OwnerLine.svelte': 1, // shell
  'kit/kit.ts': 1, // shell
  'views/entity/ViewOwner.svelte': 1, // shell
  'data/api/offerings.ts': 1, // flows
  'data/api/delivery.ts': 1, // ax
};

describe('one display name per team (R10-10, RC38)', () => {
  const now = Object.fromEntries(files(APP).map((f) => [relative(APP, f), teamsByHand(readFileSync(f, 'utf8'))] as const).filter(([f, n]) => n > 0 && f !== 'data/api/identity.ts'));
  it('no file composes a team name by hand beyond its list: say it with teamSaid', () => {
    expect(Object.entries(now).filter(([f, n]) => n > (TEAM_BY_HAND[f] ?? 0)).map(([f, n]) => `${f}: ${n}`)).toEqual([]);
  });
  it('the list only shrinks', () => {
    expect(Object.entries(TEAM_BY_HAND).filter(([f, n]) => (now[f] ?? 0) < n).map(([f, n]) => `${f}: listed ${n}, now ${now[f] ?? 0}`)).toEqual([]);
  });
  it('every spelling of one team reads one name', () => {
    for (const s of ['team commerce', 'commerce team', 'commerce-team', 'team commerce-team', 'team/commerce', 'Team Commerce', 'team:commerce']) expect(teamSaid(s), s).toBe('team commerce');
  });
  it('the detector catches each form', () => {
    expect(teamsByHand('const a = `team ${x}`;')).toBe(1);
    expect(teamsByHand('const a = `${x} team`;')).toBe(1);
    expect(teamsByHand("const a = 'team ' + x;")).toBe(1);
    expect(teamsByHand("const a = x + ' team';")).toBe(1);
    expect(teamsByHand('const a = teamSaid(x);')).toBe(0);
  });
});
