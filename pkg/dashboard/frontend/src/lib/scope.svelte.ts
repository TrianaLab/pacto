/**
 * Who is looking, and the per-page "Showing" filter (amendment 26g): Home, Delivery and
 * Metrics narrow to a team through the URL key `showing`; no other page filters. With no
 * key the page shows the role default: the teams of a person who has one, else
 * everything. `showing=all` is everything, `showing=mine` your teams, any other value a
 * comma list of canonical owner keys, `mine` among them or not. A team picked here only filters, it never identifies the reader.
 * Teams come from GET /api/me (contracts, owner policy, session groups).
 */
import { api, type MeAnswer } from './api.ts';

export const scope = $state<{ me: MeAnswer | null; loaded: boolean }>({ me: null, loaded: false });

/** myTeams says whether the person looking belongs to a team. */
export function myTeams(me: MeAnswer | null = scope.me): boolean {
  return (me?.teams?.length ?? 0) > 0;
}

/** showingOf resolves the URL value to all, or a comma list of mine and owner keys (the
 *  filter picks several, amendment 26i); absent or unusable is the role default. */
export function showingOf(v: string | undefined, me: MeAnswer | null = scope.me): string {
  if (v === 'all' || (v && v !== 'mine')) return v;
  return myTeams(me) ? 'mine' : 'all';
}

/** showingKeys is the owner keys a showing value names, `mine` read as your teams; none for everything. */
export function showingKeys(showing: string, me: MeAnswer | null = scope.me): string[] {
  if (showing === 'all') return [];
  const keys = showing.split(',').filter(Boolean).flatMap((k) => (k === 'mine' ? (me?.teams ?? []).map((t) => t.ownerKey) : [k]));
  return [...new Set(keys)];
}

/** showingQuery is what a read appends for a showing value: nothing for everything. */
export function showingQuery(showing: string, me: MeAnswer | null = scope.me): { scope?: 'teams'; teams?: string } {
  if (showing === 'all') return {};
  // Your teams alone leave the server to name them from who is signed in.
  if (showing === 'mine') return { scope: 'teams' };
  return { scope: 'teams', teams: showingKeys(showing, me).join(',') };
}

let inflight: Promise<MeAnswer | null> | null = null;

/** loadMe reads who is looking once, again when forced (a sign-in or a person switch); a failure is no team. */
export function loadMe(force = false): Promise<MeAnswer | null> {
  if (force) inflight = null;
  inflight ??= Promise.resolve().then(() => api.me()).catch(() => null).then((m) => { scope.me = m; scope.loaded = true; return m; });
  return inflight;
}

/** teamNames is the set of owner names a held change's owners are matched against: keys without "team:", lower case. */
export function teamNames(keys: string[]): Set<string> {
  return new Set(keys.map((k) => k.replace(/^team:/, '').toLowerCase()));
}

/** heldFor keeps the held changes one of these teams may answer; a held change no team may answer is nobody's. */
export function heldFor<T extends { owners?: string[] | null }>(held: T[], names: Set<string>): T[] {
  return held.filter((d) => (d.owners ?? []).some((o) => names.has(o.toLowerCase())));
}
