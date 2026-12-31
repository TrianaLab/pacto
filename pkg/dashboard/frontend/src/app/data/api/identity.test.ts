// M6 (RC38): ownership is resolved once and changed only through the one OwnerEdit; a team reads one way.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { teamKey, teamSaid } from './identity.ts';

it('reads a team one way whatever spelling names it', () => {
  for (const t of ['team-bookings', 'team bookings', 'Team Bookings', 'team/bookings', 'bookings']) expect([teamKey(t), teamSaid(t)]).toEqual(['bookings', 'team bookings']);
});
const APP = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(n) && !/\.test\.ts$/.test(n) ? [p] : []; });
it('no control but the one OwnerEdit changes an owner', () => {
  const sets = /['"]service\.owner\.(team|dri)['"]\]?\s*(=[^=]|:)/;
  const bad = files(APP).map((f) => relative(APP, f).split('\\').join('/')).filter((rel) => rel !== 'views/entity/OwnerEdit.svelte' && sets.test(readFileSync(join(APP, rel), 'utf8')));
  expect(bad, 'change an owner through views/entity/OwnerEdit.svelte').toEqual([]);
});
