/**
 * Who the dashboard acts as, and how people sign in to it. One read of
 * /api/session shared by the sign-in gate, the identity bar and every view:
 * the identity mode, whether the caller signed in and who they are. Where
 * delivery is served, the store also holds who delivery classifies the caller
 * as (their class and the published team rule).
 */
import type { DeliveryCaller, Session } from './api.ts';

export const session = $state<{
  data: Session | null;
  caller: DeliveryCaller | null;
  error: unknown;
  loaded: boolean;
}>({ data: null, caller: null, error: null, loaded: false });

/** How to get a Kubernetes token to sign in with. */

/**
 * signIn sends the person to sign in and back to `hash`; fresh makes them log
 * in again. A host with no /auth routes handles it itself: the browser demo
 * sets window.__pactoSignIn (beside __pactoServe) to its simulated sign-in,
 * because leaving the page would lose everything the tab simulated.
 */
export function signIn(hash: string, fresh = false): void {
  const hook = (window as unknown as { __pactoSignIn?: (hash: string, fresh: boolean) => void }).__pactoSignIn;
  if (typeof hook === 'function') hook(hash, fresh);
  else location.assign(loginUrl(hash, fresh));
}

/** hostSignsIn: the host handles sign-in itself (see signIn). */
export function hostSignsIn(): boolean {
  return typeof (window as unknown as { __pactoSignIn?: unknown }).__pactoSignIn === 'function';
}

/** loginUrl signs in and comes back to `hash`; fresh makes the person log in again. */
export function loginUrl(hash: string, fresh = false): string {
  const ret = '/' + (hash.startsWith('#') ? hash : `#${hash}`);
  return `/auth/login?return=${encodeURIComponent(ret)}${fresh ? '&fresh=1' : ''}`;
}

/**
 * Who acts, as every label reads it: the display name, whether it is an agent
 * and the teams its groups name ('team-payments' and 'payments' are team
 * payments). An agent is what delivery classifies as one, or a Kubernetes
 * service account or a member of pacto:agents when delivery is not served.
 */
export type Actor = { name: string; agent: boolean; teams: string[] };
// A group of Pacto's own (pacto-viewers, pacto:agents) names a role, never a team.
const ROLE_GROUP = /^pacto[-:]/;
export function actorOf(s: Session | null, c: DeliveryCaller | null = null): Actor {
  const groups = s?.groups ?? [];
  const agent = c ? c.class === 'agent' : !!s?.user?.startsWith('system:serviceaccount:') || groups.includes('pacto:agents');
  const teams = [...new Set(groups.filter((g) => !g.includes(':') && !ROLE_GROUP.test(g)).map((g) => g.replace(/^team-/, '')))];
  return { name: s?.name || s?.user || '', agent, teams };
}
export const actor = (): Actor => actorOf(session.data, session.caller);
// whoSaid writes an identity in full beside the person signed in (cold test 11 m11: alice@northwind.example read as the
// signed-in alice@example.com): '(you)' when it is them, '(not you)' when only its name before the @ matches theirs
export function whoSaidOf(id: string, me: string): string {
  if (!id || !me) return id;
  if (id.toLowerCase() === me.toLowerCase()) return `${id} (you)`;
  const local = (x: string) => x.toLowerCase().split('@')[0];
  return id.includes('@') && local(id) === local(me) ? `${id} (not you)` : id;
}
export const whoSaid = (id: string): string => whoSaidOf(id, session.data?.user ?? '');

/** The owner of every platform object (offering, golden path, ladder, environment, gate, producer, cluster, source,
 * catalog and settings): a person on team platform changes them. */
export const PLATFORM = 'platform';

/**
 * Whether who acts may change or remove what owner owns. An agent never may: it proposes and a person publishes. A
 * person may when their groups name the owner team. Only a shared dashboard tells people apart: a local dashboard (and a
 * session not read yet) acts as the one person running it, who may change everything, and the server refuses the rest.
 */
export function canChangeOf(s: Session | null, c: DeliveryCaller | null, owner: string): boolean {
  const a = actorOf(s, c);
  if (a.agent) return false;
  if (s?.mode !== 'shared') return true;
  return a.teams.includes(owner.replace(/^team-/, ''));
}
// Until the session answers, who acts is unknown and counts as restricted (unified audit round 1, U02): a page never
// offers a change, a draft or a decision it may take back once the identity loads.
export const canChange = (owner: string): boolean => session.loaded && canChangeOf(session.data, session.caller, owner);

/**
 * The one permission check (unified audit round 1, U02, RC02): what who acts may do with what owner owns, and why, read
 * by every permission-dependent sentence, action and to-do count.
 *   change   they change it themselves
 *   propose  their change goes to the owner as a draft the owner reviews (an agent, or a person on another team)
 *   view     they read it and change nothing: a signed-in person on no team of a shared dashboard, or anyone while the
 *            session has not answered yet
 * why is '' for change; else one sentence a disabled control shows beside it. who names the team that may.
 */
export type Access = { may: 'change' | 'propose' | 'view'; why: string; who: string };
export function accessOf(s: Session | null, c: DeliveryCaller | null, owner: string, loaded = true): Access {
  const who = owner.replace(/^team-/, '');
  if (!loaded) return { may: 'view', why: 'Pacto is still reading who you are.', who };
  if (canChangeOf(s, c, owner)) return { may: 'change', why: '', who };
  const a = actorOf(s, c);
  if (!a.agent && !a.teams.length) return { may: 'view', why: `You have view-only access. Team ${who} changes it: ask them.`, who };
  return { may: 'propose', why: a.agent ? 'Agents propose changes; a person publishes them.' : `Only team ${who} changes it: your change goes to them as a draft they review.`, who };
}
export const access = (owner: string): Access => accessOf(session.data, session.caller, owner, session.loaded);
/**
 * decide (unified audit round 4, R4-04, RC02): the one answer per person, object and change, decided before a flow
 * starts, that every page sentence, Add list, Review 'Who publishes', verb and done state renders from:
 *   publish  the person publishes it themselves
 *   draft    it goes to team who as a draft they review (a person on another team, or an agent)
 *   denied   the person changes nothing (view-only, or Pacto is still reading who they are): who can act, and the ask
 * owner: the team that owns the object ('' when Pacto reads none: the server decides, publish). A platform object's
 * owner is team platform (ownerOfKind).
 */
export type Decision = { mode: 'publish' | 'draft' | 'denied'; who: string; why: string };
// every block kind but service is team platform's, as the server's draftOwner (pkg/dashboard/block_drafts.go) answers; the
// dashboard's own words for a few (environment, gate, cluster, golden path, xrd) too. owner.kinds.test.ts reads pkg/block/block.go
export const PLATFORM_KINDS = ['offering', 'golden-path', 'golden path', 'environment-offering', 'ladder', 'environment', 'gate', 'policy', 'producer', 'cluster', 'cluster-member', 'source', 'catalog', 'settings', 'adapter', 'interface', 'agent-access', 'adoption', 'placement', 'stage', 'xrd'] as const;
export const ownerOfKind = (kind: string, owner = '') => owner || ((PLATFORM_KINDS as readonly string[]).includes(kind) ? PLATFORM : '');
export function decideOf(s: Session | null, c: DeliveryCaller | null, owner: string, loaded = true): Decision {
  if (!owner) return { mode: 'publish', who: '', why: '' };
  const a = accessOf(s, c, owner, loaded);
  return { mode: a.may === 'change' ? 'publish' : a.may === 'propose' ? 'draft' : 'denied', who: a.who, why: a.why };
}
export const decide = (owner: string): Decision => decideOf(session.data, session.caller, owner, session.loaded);
/** viewOnly: who acts may change nothing anywhere (the shell's one "You have view-only access" line, the to-do counts). */
export const viewOnlyOf = (s: Session | null, c: DeliveryCaller | null, loaded = true): boolean => accessOf(s, c, '\u0000', loaded).may === 'view';
export const viewOnly = (): boolean => viewOnlyOf(session.data, session.caller, session.loaded);
/**
 * Why who acts may not change what owner owns, in words, '' when they may (builder round 10 C23): the one ownership rule
 * every control reads, so a control the person cannot use is disabled with this reason or becomes a request.
 */
export function changeBlockedOf(s: Session | null, c: DeliveryCaller | null, owner: string, what = 'it', loaded = true): string {
  const a = accessOf(s, c, owner, loaded);
  if (a.may === 'change') return '';
  if (a.may === 'view') return a.why.replace(/changes it: ask them/, `changes ${what}: ask them`);
  if (actorOf(s, c).agent) return `Agents propose ${what === 'it' ? 'changes' : `changes to ${what}`}; a person publishes them.`;
  return `Only team ${a.who} changes ${what}.`;
}
export const changeBlocked = (owner: string, what?: string): string => changeBlockedOf(session.data, session.caller, owner, what, session.loaded);
