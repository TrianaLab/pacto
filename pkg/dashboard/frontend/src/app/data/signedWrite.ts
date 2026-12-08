// One signed write for every page that publishes a declaration as the person (frontend-08). After a plan, the write it
// allows: where the host signs with a fresh login the inputs are kept for that intent and the page leaves for the sign-in,
// coming back to an address that carries ?signed=<intent>; elsewhere it writes a draft, or says why it saves none.
import { hostSignsIn, signIn } from '../../lib/session.svelte.ts';

export type SignablePlan = { plan?: { intentDigest?: string } | null; write: { available: boolean; reason?: string }; signing: { mode: string; reason?: string }; noDraft?: string; signTicket?: string };
export type Replanned = { signedIn?: boolean; plan?: { intentDigest?: string } | null };

// runSignedWrite returns the sentence that stops the write, or null when it wrote the draft or left for the sign-in.
export async function runSignedWrite<K>(p: SignablePlan, o: { verb: string; key: (intent: string) => string; keep: K; back: (intent: string) => string; draft: (intent: string) => Promise<void> }): Promise<string | null> {
  const intent = p.plan?.intentDigest;
  if (!intent) return `Pacto returned no plan to ${o.verb}`;
  if (!p.write.available) return p.write.reason || `This dashboard cannot write it; run the command instead`;
  if (p.signing.mode !== 'fresh-login') { if (p.noDraft) return p.noDraft; await o.draft(intent); return null; }
  try { sessionStorage.setItem(o.key(intent), JSON.stringify(o.keep)); } catch { /* the person fills the form again */ }
  const back = o.back(intent);
  if (hostSignsIn()) signIn(back, true);
  else if (p.signTicket) location.assign(`/auth/sign?ticket=${encodeURIComponent(p.signTicket)}&return=${encodeURIComponent(location.pathname + back)}`);
  else return p.signing.reason || 'Signing needs a sign-in with the identity provider';
  return null;
}

// resumeSignedWrite is the way back from the sign-in: the inputs kept for that intent, planned again and signed only when
// the person is signed in and the plan still matches. It returns the sentence that stops it, or null (nothing kept: the
// address was opened without leaving for the sign-in, so there is nothing to sign).
export async function resumeSignedWrite<K>(signed: string, o: { verb: string; key: (intent: string) => string; replan: (kept: K) => Promise<Replanned>; sign: () => Promise<void> }): Promise<string | null> {
  let kept: K | null = null;
  try { kept = JSON.parse(sessionStorage.getItem(o.key(signed)) || 'null'); } catch { kept = null; }
  if (kept == null) return null;
  const p = await o.replan(kept);
  if (!p.signedIn) return `Your signing login expired or was used: ${o.verb} and sign again`;
  if (p.plan?.intentDigest !== signed) return `The plan changed while you signed in, so ${o.verb} and sign again`;
  await o.sign();
  try { sessionStorage.removeItem(o.key(signed)); } catch { /* nothing kept */ }
  return null;
}
