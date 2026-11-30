// Home's data (#600, phase M4): the getters the mockup's Home, feed and drill builders read, filled from the generated SDK
// and cached per fleet snapshot. A figure the host does not answer stays unknown; nothing is seeded.
import { api, type FeedAnswer, type FeedEvent } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { SCOPE, scope } from '../../kit/scope.ts';

// The entity pages of the mockup scheme: the API's /fleet/<kind>/<key> hrefs land on #/<kind>/<key>, as REDIRECTS would.
export const hrefOf = (h?: string) => (!h ? '' : '#' + h.replace(/^#/, '').replace(/^\/fleet\/(services|externals|owners|domains|offerings|sources|changes)\//, '/$1/'));

// The scope a read asks for: the reader's team (me), the teams they chose (teams) or everything (fleet).
export function scopeQuery(): { scope?: 'me' | 'teams' | 'fleet'; teams?: string } {
  const s = SCOPE.get();
  if (s === 'fleet') return {};
  if (s === 'me') return { scope: 'me' };
  const sh = new URLSearchParams(location.hash.split('?')[1] || '').get('show') || '';
  const teams = sh.split(',').filter((t) => t && !t.startsWith('inst:'));
  return teams.length ? { scope: 'teams', teams: teams.join(',') } : scope.teams.length ? { scope: 'me' } : {};
}

export const FEED_TYPES = ['publish', 'promotion', 'approval', 'ownership', 'status'] as const;
export const FEED_WINDOWS = ['1h', '24h', '7d'] as const;
export type FeedWindow = (typeof FEED_WINDOWS)[number];
export type FeedRow = { at: string; type: string; text: string; href: string; key: string };
export type FeedPage = { rows: FeedRow[]; total: number; counts: Record<string, number>; hidden: number; complete: boolean; since: string; asOf: string; completeness: string; limitations: string[] };

// two changes of one entity can share a second and a type, so the position keeps every row's key distinct
const row = (e: FeedEvent, i: number): FeedRow => ({ at: e.at, type: e.type, text: e.text, href: hrefOf(e.entity?.href), key: `${e.at}|${e.type}|${e.entity?.key ?? ''}|${i}` });

// feedPage reads the change feed far enough to show page p of per rows: the API pages by cursor, so the pages before it
// are read once (200 at a time) and cached with the snapshot. The total, the counts and what is hidden are the server's.
// ponytail: walks cursors from the start for page p; a server offset param would make deep pages O(1).
export async function feedPage(window: FeedWindow, type: string, p: number, per: number): Promise<FeedPage> {
  const sq = scopeQuery();
  const ask = (cursor: string) => cached(`feed:${window}:${type}:${sq.scope ?? ''}:${sq.teams ?? ''}:${cursor}`, () => api.fleetFeed({ window, type: (type || undefined) as FeedEvent['type'] | undefined, cursor: cursor || undefined, pageSize: 200, ...sq }));
  let a: FeedAnswer = await ask('');
  const first = a;
  const evs = [...(a.events ?? [])];
  while (evs.length < p * per && a.nextCursor) {
    a = await ask(a.nextCursor);
    evs.push(...(a.events ?? []));
  }
  return {
    rows: evs.map((e, i) => row(e, i)), total: first.total, counts: first.counts ?? {}, hidden: first.hidden ?? 0, complete: first.complete, since: first.since,
    asOf: first.meta?.asOf ?? '', completeness: first.meta?.completeness ?? '', limitations: (first.meta?.limitations ?? []).map((l) => l.message ?? l.code ?? '').filter(Boolean),
  };
}
