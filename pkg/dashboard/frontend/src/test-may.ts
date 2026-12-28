// The unit run's person.may (kit/acting.ts reads it through globalThis.__pactoTestMay): what the server would answer for
// the test's session, by a port of pkg/facts MayOf over the caller pkg/dashboard factCaller reads. It is test code only:
// data/may.golden.test.ts holds it to the table TestPersonMayGolden writes from the Go rule, so it never drifts from it.
import { session } from './lib/session.svelte.ts';
import { sameTeam, teamKey as teamName } from './lib/team.ts';
import { samePerson } from './lib/format.ts';

export type Caller = { mode: string; agent: boolean; teams: string[]; user?: string };
export type MayRow = { allowed: boolean; ask: string; who: string; why: string };
const CLAIMS = new Set(['own', 'declare', 'publish', 'edit', 'create']);
const DRAFTS = new Set(['publish', 'edit', 'own', 'declare', 'create', 'grant', 'remove']);

// mayOfCaller: the answer for one person.may object head (an owner, '@' for an object nobody owns, or a withdraw's author)
export function mayOfCaller(c: Caller, object: string, verb: string): MayRow {
  if (object === '@') return mayOfObject(c, verb);
  return verb === 'withdraw' ? authorMay(c, object) : ownerMay(c, object, verb);
}

// '@': an object Pacto read nobody owns (pkg/facts MayOfObject): claimable by a person on a team, never noowner
function mayOfObject(c: Caller, verb: string): MayRow {
  const r = (allowed: boolean, ask: string, why: string): MayRow => ({ allowed, ask, who: '', why });
  const shared = c.mode === 'shared';
  if (verb === 'local' || (!shared && !c.agent)) return r(true, '', 'change');
  if (shared && !c.agent && !c.teams.length) return r(false, 'access-request', 'view');
  if (c.agent) return r(false, 'draft', 'agent');
  return CLAIMS.has(verb) ? r(true, '', 'change') : r(false, '', 'unowned');
}

// withdraw is its author's (pkg/facts mayWithdraw), never a team's: the author is a person
function authorMay(c: Caller, author: string): MayRow {
  const r = (allowed: boolean, ask: string, w: string, why: string): MayRow => ({ allowed, ask, who: w, why });
  if (c.mode !== 'shared' || (author && samePerson(author, c.user))) return r(true, '', '', 'change');
  return !c.agent && !c.teams.length ? r(false, 'access-request', '', 'view') : r(false, '', author, 'author');
}

// pkg/facts MayOf: what c may do with verb on what owner owns
function ownerMay(c: Caller, owner: string, verb: string): MayRow {
  const teams = owner.split(',');
  if (teams.length > 1) { for (const t of teams) { const m = ownerMay(c, t.trim(), verb); if (m.allowed) return m; } owner = teams[0].trim(); }
  const who = teamName(owner), r = (allowed: boolean, ask: string, w: string, why: string): MayRow => ({ allowed, ask, who: w, why });
  if (verb === 'local') return r(true, '', '', 'change');
  const shared = c.mode === 'shared', viewOnly = shared && !c.agent && !c.teams.length;
  if (owner === '' || owner === '\u0000') {
    if (viewOnly) return r(false, 'access-request', '', 'view');
    if (owner === '' && verb === 'own' && shared && !c.agent) return r(true, '', '', 'change');
    if (shared || c.agent) return r(false, '', '', 'noowner');
    return r(true, '', '', 'change');
  }
  if (!c.agent && (!shared || c.teams.some((t) => sameTeam(t, who)))) return r(true, '', who, 'change');
  if (viewOnly) return r(false, 'access-request', who, 'view');
  const why = c.agent ? 'agent' : 'propose';
  if (verb === 'request' && !c.agent) return r(true, '', who, 'request');
  if (DRAFTS.has(verb)) return r(false, 'draft', who, why);
  return r(false, 'contact', who, why);
}

// callerOf: the test session as pkg/dashboard factCaller reads it, its served person.self record (RC38); null while nobody
// is signed in on a shared dashboard
export function callerOf(): Caller | null {
  const s = session.data;
  if (s?.mode === 'shared' && !s.signedIn) return null;
  return { mode: s?.mode ?? 'local', agent: !!s?.self?.agent, teams: s?.self?.teams ?? [], user: s?.user ?? '' };
}

export const encodeMay = (m: MayRow) => new URLSearchParams({ allowed: String(m.allowed), ask: m.ask, who: m.who, why: m.why }).toString();

// testOwners: the unit run's fleet for pkg/facts ObjectOwner: each service's owning teams by name ([] nobody owns it); a
// service it does not name is a new one, its maker's. A test sets the owners its objects have.
export const testOwners: Record<string, string[]> = {};
const SERVICE_KINDS = new Set(['service', 'external', 'canvas', 'stage', 'databox', 'external system']);
export function objectOwner(c: Caller | null, ref: string): string[] {
  const i = ref.indexOf(':'), kind = i < 0 ? ref : ref.slice(0, i), name = i < 0 ? '' : ref.slice(i + 1);
  if (ref === 'mine') return [c?.teams[0] ? teamName(c.teams[0]) : 'platform'];
  if (kind === 'team') return [teamName(name)];
  const catalog = kind === 'offering' || kind === 'golden-path' || kind === 'golden path';
  if (!SERVICE_KINDS.has(kind) && !catalog) return ['platform'];
  const svc = name.split('/')[0];
  if (catalog) return testOwners[svc]?.length ? testOwners[svc].map(teamName) : ['platform'];
  return svc in testOwners ? testOwners[svc].map(teamName) : objectOwner(c, 'mine');
}

// pkg/facts MayWithdraw: the author withdraws; a draft an agent proposed (agent:<name>, a service account) also by the
// person accountable for its target, who may remove what its owner owns
export const agentActor = (a: string) => a.startsWith('agent:') || a.startsWith('system:serviceaccount:');
export function withdrawOf(c: Caller, author: string, target: MayRow): MayRow {
  const m = mayOfCaller(c, author, 'withdraw');
  if (m.allowed || m.why !== 'author' || !agentActor(author)) return m;
  return target.allowed && target.why === 'change' ? { allowed: true, ask: '', who: target.who, why: 'change' } : { allowed: false, ask: '', who: target.who, why: 'agentdraft' };
}

// installed by test-setup.ts: null while the session is read, undefined when Pacto cannot tell (no caller)
// object: the head of the person.may object asked (an owner, @<ref> for an object whose owner the server reads, or a
// withdraw's author)
export function testMay(object: string, verb: string, _object = ""): string | null | undefined {
  if (!session.loaded) return null;
  const c = callerOf();
  // withdraw is answered by the draft's author, the object's fifth part (pkg/facts personMay)
  const by = verb === 'withdraw' ? _object.split('|')[4] : '';
  if (!c) return undefined;
  // @<ref>: the object, whose owner the server reads (pkg/facts personMay, R13-01)
  const on = (v: string) => { if (!object.startsWith('@')) return mayOfCaller(c, object, v); const t = objectOwner(c, object.slice(1)); return mayOfCaller(c, t.length ? t.join(',') : '@', v); };
  // <author>|withdraw (a confirm whose plan names the author as its owner) names no target
  if (verb === 'withdraw') return encodeMay(by || object.startsWith('@') ? withdrawOf(c, by ?? '', on('remove')) : mayOfCaller(c, object, 'withdraw'));
  return encodeMay(on(verb));
}
