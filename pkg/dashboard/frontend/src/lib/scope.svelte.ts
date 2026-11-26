/**
 * Whose work Home shows (Decision 8): the person looking (me), their teams (teams) or
 * the whole fleet. The choice is kept in this browser. Every read that narrows to it
 * appends scopeQuery(), so the server does the filtering. Teams come from GET /api/me
 * (contracts, owner policy, session groups). With nobody signed in, the reader may
 * choose teams: they are kept here, labelled "chosen by you" and sent only as a filter,
 * never as an identity.
 */
import { api, type MeAnswer } from './api.ts';

export type Scope = 'me' | 'teams' | 'fleet';

const KEY = 'pacto.scope';
const TEAMS_KEY = 'pacto.teams';

function read(key: string): string | null {
  try { return localStorage.getItem(key); } catch { return null; }
}
function write(key: string, v: string): void {
  try { localStorage.setItem(key, v); } catch { /* private mode: the choice lasts this page */ }
}

function storedScope(): Scope | null {
  const v = read(KEY);
  return v === 'me' || v === 'teams' || v === 'fleet' ? v : null;
}

export const scope = $state<{ value: Scope; chosen: string[]; me: MeAnswer | null }>({
  value: storedScope() ?? 'fleet',
  chosen: (read(TEAMS_KEY) ?? '').split(',').filter(Boolean),
  me: null,
});

export function setScope(v: Scope): void {
  scope.value = v;
  write(KEY, v);
}

/** setChosenTeams keeps the teams a reader with no sign-in chose (canonical owner keys). */
export function setChosenTeams(keys: string[]): void {
  scope.chosen = [...new Set(keys)];
  write(TEAMS_KEY, scope.chosen.join(','));
}

/** canScope says whether a scope can be resolved: me needs a signed-in person, teams one with a team or a choice. */
export function canScope(v: Scope, me: MeAnswer | null = scope.me, chosen: string[] = scope.chosen): boolean {
  if (v === 'fleet') return true;
  if (!me?.signedIn) return v === 'teams' && chosen.length > 0;
  return v === 'me' || (me.teams?.length ?? 0) > 0 || chosen.length > 0;
}

/**
 * scopeQuery is what a read appends: nothing for the fleet; scope=me; scope=teams with
 * the chosen teams when the reader chose any (the server derives them otherwise). A
 * scope this reader cannot resolve reads the fleet.
 */
export function scopeQuery(): { scope?: Scope; teams?: string } {
  const v = scope.value;
  if (v === 'fleet' || !canScope(v)) return {};
  if (v === 'teams' && scope.chosen.length && !scope.me?.teams?.length) return { scope: v, teams: scope.chosen.join(',') };
  return { scope: v };
}

let inflight: Promise<MeAnswer | null> | null = null;

/** loadMe reads who is looking once, again when forced (a sign-in or a person switch); a failure is no team. */
export function loadMe(force = false): Promise<MeAnswer | null> {
  if (force) inflight = null;
  inflight ??= Promise.resolve().then(() => api.me()).catch(() => null).then((m) => { scope.me = m; return m; });
  return inflight;
}

