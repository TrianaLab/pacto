// R10-10, R11-18 (RC38): one display name per team and per person. A team is said by the identity record (data/api/identity.ts teamSaid: "team
// payments" whatever spelling the record carries), never composed by hand ("payments team", "team commerce-team",
// "commerce-team team"). This walks every source under src/app and counts each hand-made team name; TEAM_BY_HAND holds what
// each file still writes, by its owner lane, and it only shrinks.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { teamSaid } from './api/identity.ts';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// (R11-18, RC38, lane ax) widened: a team written inline ("Only team ${x}", "Owned by team {m.team}") and a person a record
// names written raw ({w.by}, ${c.user}, {e.actor}) count too: a team goes through teamSaid / teamsSaid, a person through
// actorWord (alice@example.com and Alice are one person)
const HAND = /`[Tt]eam \$\{|\$\{[^}`]*\} team\b|'team ' \+ |\+ ' team'|(?<![`\w])[Tt]eam \$\{(?!teamSaid|teamsSaid)|(?<![\w-])[Tt]eam \{(?!teamSaid|teamsSaid|@render)|(?<!actorWord\(`\$?)(?:\{|\$\{)[\w.?!]*\.(?:actor|by|author|user|startedBy|requester)\}/g;
export const teamsByHand = (s: string): number => (s.replace(/^\s*\/\/.*$/gm, '').match(HAND) ?? []).length;
// by owner lane: shell (kit/, Root, views/entity, views/home), flows (data/flows, views/offerings, EnvCreate, kit/Declare),
// builder (views/arrives), sources (views/ops)
const TEAM_BY_HAND: Record<string, number> = {
  'Root.svelte': 1,
  'data/api/offerings.ts': 1,
  'data/attention.svelte.ts': 1,
  'data/draftWords.ts': 1,
  'data/flows/decisionKind.ts': 1,
  'data/flows/declareFlow.svelte.ts': 1,
  'data/flows/mapPatch.ts': 1,
  'kit/Approvers.svelte': 1,
  'kit/ChainOne.svelte': 2,
  'kit/ChangeFlow.svelte': 3,
  'kit/Declare.svelte': 3,
  'kit/OwnerLine.svelte': 1,
  'kit/PendingDrafts.svelte': 1,
  'kit/WhoCan.svelte': 11,
  'kit/acting.ts': 3,
  'kit/kit.ts': 1,
  'kit/propose.ts': 4,
  'views/arrives/ImplEdit.svelte': 2,
  'views/arrives/ServiceBuilder.svelte': 1,
  'views/arrives/ViewSettings.svelte': 1,
  'views/delivery/EnvCreate.svelte': 2,
  'views/entity/OpsGroup.svelte': 1,
  'views/entity/OwnerEdit.svelte': 4,
  'views/entity/ViewOwner.svelte': 3,
  'views/entity/ViewService.svelte': 1,
  'views/offerings/ViewOffering.svelte': 1,
  'views/offerings/ViewOfferings.svelte': 2,
  'views/ops/ViewConnect.svelte': 2,
  'views/ops/ViewMetrics.svelte': 1,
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
    // R11-18: inline teams and raw people
    expect(teamsByHand('const a = `Only team ${x} decides`;')).toBe(1);
    expect(teamsByHand('<p>Owned by team {m.team}</p>')).toBe(1);
    expect(teamsByHand('<dd>{w.by}</dd>')).toBe(1);
    expect(teamsByHand('const a = `${c.user} signs`;')).toBe(1);
    expect(teamsByHand('`Only ${teamSaid(x)}` {actorWord(w.by)} actorWord(`${op.spec.actor.user}`)')).toBe(0);
  });
  it('several teams read once each, under one key (teamsSaid)', async () => {
    const { teamsSaid } = await import('./api/identity.ts');
    expect(teamsSaid(['team-bookings', 'bookings', 'payments-team'], ' or ')).toBe('team bookings or payments');
    expect(teamsSaid([])).toBe('');
  });
});
