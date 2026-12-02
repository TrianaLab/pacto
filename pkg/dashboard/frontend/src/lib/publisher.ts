/**
 * The publisher mark's words: who signed an offering's providers, the same way for
 * every publisher. Acceptance is a separate check: the consumable list.
 */
import { formatCount } from './format.ts';

type Signature = { status?: string; signer?: string; issuer?: string } | null | undefined;

/** The publisher labels that name no signer: what the backend says when it read none. */
const NO_SIGNER = ['unsigned', 'not checked', 'signature invalid'];

/** The publisher labels of an offering row, with how many more a cut list leaves out. */
export function publishersLine(names: string[] | undefined, more = 0): string {
  const line = (names ?? []).join(', ');
  return more > 0 ? `${line} +${formatCount(more)} more` : line;
}

/** How the signature status was reached: only verified or unverified were checked against a rule. */
function statusLine(status: string | undefined): string {
  switch (status) {
    case 'verified':
    case 'unverified':
      return `Signature ${status}: checked against the installation's publisher rule, pin or policy.`;
    case 'unsigned':
      return 'No signature attached.';
    default:
      return 'Signature unknown: no source checked these signatures.';
  }
}

/**
 * A key hint the backend labels "claims key:<12 hex>, not verified": the bundle's own
 * claim, which anyone can write, so it is never said as "Signed by".
 */
const claimed = (n: string) => n.startsWith('claims ');

/** The 64 hex digits of a public key's hint, as the signer of a key signature. */
const KEY_HINT = /^[0-9a-f]{64}$/;

/** The row mark's tip: the real signers, the claimed keys, the providers without one, and the worst signature status. */
export function rowPublisherTip(names: string[] | undefined, more: number | undefined, status: string | undefined): string {
  const all = names ?? [];
  const signers = all.filter((n) => !NO_SIGNER.includes(n) && !claimed(n));
  const parts = [signers.length ? `Signed by ${publishersLine(signers, more ?? 0)}` : '', ...all.filter(claimed).map((n) => `${signers.length ? 'some providers ' : 'Providers '}${n}`)];
  for (const n of NO_SIGNER) if (all.includes(n)) parts.push(signers.length ? `some providers ${n}` : `Providers ${n}`);
  if (!signers.length && more) parts.push(`+${formatCount(more)} more`);
  return `${parts.filter(Boolean).join('; ')}. ${statusLine(status)} The consumable list says whether you may use it.`;
}

/** A provider mark's tip: signer, issuer and the signature status. */
export function publisherTip(sig: Signature): string {
  if (sig?.signer && KEY_HINT.test(sig.signer) && sig.status !== 'verified') {
    return `Claims a signature by the public key ${sig.signer.slice(0, 12)}, not verified: anyone can write that claim, and this installation does not hold the key. ${statusLine(sig.status)} The consumable list says whether you may use it.`;
  }
  const who = [sig?.signer ? `Signed by ${sig.signer}` : 'No signer read', sig?.issuer ? `issuer ${sig.issuer}` : ''].filter(Boolean).join(', ');
  return `${who}. ${statusLine(sig?.status)} The consumable list says whether you may use it.`;
}
