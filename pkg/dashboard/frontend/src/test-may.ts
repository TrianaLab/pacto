// The unit run's person.may (kit/acting.ts reads it through globalThis.__pactoTestMay): what the server would answer for
// the test's session, by a port of pkg/facts MayOf over the caller pkg/dashboard factCaller reads. It is test code only:
// data/may.golden.test.ts holds it to the table TestPersonMayGolden writes from the Go rule, so it never drifts from it.
import { session } from './lib/session.svelte.ts';

export type Caller = { mode: string; agent: boolean; teams: string[]; user?: string };
export type MayRow = { allowed: boolean; ask: string; who: string; why: string };
const DRAFTS = new Set(['publish', 'edit', 'own', 'declare', 'create', 'grant', 'remove']);

export function mayOfCaller(c: Caller, owner: string, verb: string): MayRow {
  const teams = owner.split(',');
  if (teams.length > 1) { for (const t of teams) { const m = mayOfCaller(c, t.trim(), verb); if (m.allowed) return m; } owner = teams[0].trim(); }
  const who = owner.replace(/^team-/, ''), r = (allowed: boolean, ask: string, w: string, why: string): MayRow => ({ allowed, ask, who: w, why });
  if (verb === 'local') return r(true, '', '', 'change');
  const shared = c.mode === 'shared', viewOnly = shared && !c.agent && !c.teams.length;
  if (verb === 'withdraw') {
    if (!shared || (owner && owner.toLowerCase() === (c.user ?? '').toLowerCase())) return r(true, '', '', 'change');
    return viewOnly ? r(false, 'access-request', '', 'view') : r(false, '', owner, 'author');
  }
  if (owner === '' || owner === '\u0000') {
    if (viewOnly) return r(false, 'access-request', '', 'view');
    if (owner === '' && verb === 'own' && shared && !c.agent) return r(true, '', '', 'change');
    if (shared || c.agent) return r(false, '', '', 'noowner');
    return r(true, '', '', 'change');
  }
  if (!c.agent && (!shared || c.teams.includes(who))) return r(true, '', who, 'change');
  if (viewOnly) return r(false, 'access-request', who, 'view');
  const why = c.agent ? 'agent' : 'propose';
  if (verb === 'request' && !c.agent) return r(true, '', who, 'request');
  if (DRAFTS.has(verb)) return r(false, 'draft', who, why);
  return r(false, 'contact', who, why);
}

// callerOf: the test session as pkg/dashboard factCaller reads it; null while nobody is signed in on a shared dashboard
export function callerOf(): Caller | null {
  const s = session.data;
  if (s?.mode === 'shared' && !s.signedIn) return null;
  const groups = s?.groups ?? [];
  const agent = !!s?.user?.startsWith('system:serviceaccount:') || groups.includes('pacto:agents');
  const teams = [...new Set(groups.filter((g) => !g.includes(':') && !g.startsWith('pacto-')).map((g) => g.replace(/^team-/, '')))];
  return { mode: s?.mode ?? 'local', agent, teams, user: s?.user ?? '' };
}

export const encodeMay = (m: MayRow) => new URLSearchParams({ allowed: String(m.allowed), ask: m.ask, who: m.who, why: m.why }).toString();

// installed by test-setup.ts: null while the session is read, undefined when Pacto cannot tell (no caller)
export function testMay(owner: string, verb: string, _object = ""): string | null | undefined {
  if (!session.loaded) return null;
  const c = callerOf();
  // withdraw is answered by the draft's author, the object's fifth part (pkg/facts personMay)
  const by = verb === 'withdraw' ? _object.split('|')[4] : '';
  return c ? encodeMay(mayOfCaller(c, by || owner, verb)) : undefined;
}
