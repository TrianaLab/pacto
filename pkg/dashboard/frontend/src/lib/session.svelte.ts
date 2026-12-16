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
export const TOKEN_DOCS = 'https://pacto.run/latest/integrations/kubernetes/dashboard-authentication/#token-sign-in';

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
export function actorOf(s: Session | null, c: DeliveryCaller | null = null): Actor {
  const groups = s?.groups ?? [];
  const agent = c ? c.class === 'agent' : !!s?.user?.startsWith('system:serviceaccount:') || groups.includes('pacto:agents');
  const teams = [...new Set(groups.filter((g) => !g.includes(':')).map((g) => g.replace(/^team-/, '')))];
  return { name: s?.name || s?.user || '', agent, teams };
}
export const actor = (): Actor => actorOf(session.data, session.caller);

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
export const canChange = (owner: string): boolean => canChangeOf(session.data, session.caller, owner);
