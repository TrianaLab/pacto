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
