// Every publish asks for a fresh sign-in (cold test 2, M10; frontend-08): the one rule every publish site routes through,
// loaded lazily with the first publish. A host that signs people in itself (the browser demo) draws its simulated
// sign-in over the page and the publish waits for it; elsewhere the plan's ticket starts the signing login, and the page
// comes back to where it was.
import { hostSignsIn, signIn } from '../../lib/session.svelte.ts';

// what a cancelled sign-in leaves
export const NOT_SIGNED = 'You did not sign in again, so nothing was published.';

// leaveToSignIn sends the person to sign in again and back to the address back: the host's own sign-in, else the signing
// login the plan's ticket starts. False when this dashboard has neither (a local one signs nothing).
export function leaveToSignIn(back: string, ticket?: string): boolean {
  if (hostSignsIn()) signIn(back, true);
  else if (ticket) location.assign(`/auth/sign?ticket=${encodeURIComponent(ticket)}&return=${encodeURIComponent(location.pathname + back)}`);
  else return false;
  return true;
}

type Signable = { intentDigest?: string; signTicket?: string } | null | undefined;
const KEPT = 'pacto-signed:';
const kept = (i = '') => { try { return !!sessionStorage.getItem(KEPT + i); } catch { return false; } };
const keep = (i = '', on: boolean) => { try { if (on) sessionStorage.setItem(KEPT + i, '1'); else sessionStorage.removeItem(KEPT + i); } catch { /* signs again */ } };

// freshSignIn is true once the person signed in again for the publish of plans, false when they cancelled or the page
// left for the sign-in (nothing is published then). why: what the sign-in signs, in the caller's words ('this removal');
// the host draws its sign-in inside the dialog or drawer whose control asked (cold test 5 C10).
// ponytail: on a host with a signing login each plan's intent needs its own; the page leaves for the first one not signed
// yet and the person publishes again on the way back, one round trip per plan. A host that signs a whole change set at
// once would need one ticket for the set.
export function freshSignIn(plans: Signable[], why = 'this change'): Promise<boolean> {
  if (hostSignsIn()) { const from = document.activeElement; return new Promise((done) => window.dispatchEvent(new CustomEvent('pacto:signin', { detail: { hash: '', fresh: true, done, why, from } }))); }
  const next = plans.find((p) => p?.signTicket && !kept(p.intentDigest));
  if (!next) { plans.forEach((p) => keep(p?.intentDigest, false)); return Promise.resolve(true); }
  keep(next.intentDigest, true);
  leaveToSignIn(location.hash, next.signTicket);
  return Promise.resolve(false);
}

// publishSigned runs publish once the person signed in again; null when they did not, and nothing was published.
export async function publishSigned<T>(plans: Signable[], publish: () => Promise<T>, why?: string): Promise<T | null> {
  return (await freshSignIn(plans, why)) ? publish() : null;
}
