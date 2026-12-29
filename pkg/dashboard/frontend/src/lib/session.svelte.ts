/**
 * Who the dashboard acts as, and how people sign in to it. One read of
 * /api/session shared by the sign-in gate, the identity bar and every view:
 * the identity mode, whether the caller signed in and who they are. Where
 * delivery is served, the store also holds who delivery classifies the caller
 * as (their class and the published team rule).
 */
import type { DeliveryCaller, Session } from './api.ts';
import { samePerson } from './format.ts';
import { teamKey } from './team.ts';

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
 * and their teams. RC38: the teams and the agent class are the server's one
 * person.self record (GET /api/session self, pkg/dashboard personSelf), the
 * caller every permission is decided for and the teams /api/me names; the
 * client derives none of it from the session's groups. owner is the team what they make is owned by unless they
 * choose another (self.owner: their one team, '' when they have none or several, so they choose).
 */
export type Actor = { name: string; agent: boolean; teams: string[]; owner: string };
export const actor = (): Actor => ({ name: session.data?.name || session.data?.user || '', agent: !!session.data?.self?.agent, teams: session.data?.self?.teams ?? [], owner: session.data?.self?.owner ?? '' });
// whoSaid writes an identity in full beside the person signed in (cold test 11 m11: alice@northwind.example read as the
// signed-in alice@example.com): '(you)' when it is them, '(not you)' when only its name before the @ matches theirs
export function whoSaidOf(id: string, me: string): string {
  if (!id || !me) return id;
  if (samePerson(id, me)) return `${id} (you)`;
  const local = (x: string) => x.toLowerCase().split('@')[0];
  return id.includes('@') && local(id) === local(me) ? `${id} (not you)` : id;
}
export const whoSaid = (id: string): string => whoSaidOf(id, session.data?.user ?? '');

/** The owner of every platform object (offering, golden path, ladder, environment, gate, producer, cluster, source,
 * catalog and settings): a person on team platform changes them. */
export const PLATFORM = 'platform';

/** What who acts may do with what one team owns, in words: the server's answer (pkg/facts MayOf, person.may), which
 * kit/acting.ts accessNow reads. why is '' for change; who names the team that may. */
export type Access = { may: 'loading' | 'change' | 'propose' | 'view'; why: string; who: string };
// the dashboard's words for what a flow publishes, as the block kind it publishes (words only: who owns a kind is the server's)
const BLOCK_KIND: Record<string, string> = { 'golden path': 'golden-path', environment: 'ladder', gate: 'policy', cluster: 'cluster-member', xrd: 'offering', canvas: 'service', 'external system': 'service' };
// ownerOfKind (R11-16, RC02): the team that reviews and publishes a change of kind, the server's one rule (pkg/dashboard
// block_drafts.go draftOwner, served as the session's kindOwners): a service's change, the owner it names; every other
// kind, the kind's owner, whatever team the change names as the block's own (an offering team storage runs is published
// by the platform); '' when the session has not answered, which kit/acting answers by its no-owner rule.
// owner.kinds.test.ts runs it on the fixture TestSessionKindOwners writes from the session and the drafts listing.
export const ownerOfKind = (kind: string, owner = ''): string => { const k = BLOCK_KIND[kind] ?? kind; return teamKey((k === 'service' ? owner : session.data?.kindOwners?.[k]) || ''); };

// draftAuthors: who proposed each draft a listing named (id → author, filled by lib/api.ts blockDrafts), the one place
// kit/acting.ts reads a Withdraw's author from when its control names none (R12-10, RC02: a draft is withdrawn by its
// author, never by its object's owning team)
export const draftAuthors = new Map<string, string>();
