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

/** The row mark's tip: the real signers, the providers without one, and the worst signature status. */
export function rowPublisherTip(names: string[] | undefined, more: number | undefined, status: string | undefined): string {
  const all = names ?? [];
  const signers = all.filter((n) => !NO_SIGNER.includes(n));
  const parts = [signers.length ? `Signed by ${publishersLine(signers, more ?? 0)}` : ''];
  for (const n of NO_SIGNER) if (all.includes(n)) parts.push(signers.length ? `some providers ${n}` : `Providers ${n}`);
  if (!signers.length && more) parts.push(`+${formatCount(more)} more`);
  return `${parts.filter(Boolean).join('; ')}. ${statusLine(status)} The consumable list says whether you may use it.`;
}

/** A provider mark's tip: signer, issuer and the signature status. */
export function publisherTip(sig: Signature): string {
  const who = [sig?.signer ? `Signed by ${sig.signer}` : 'No signer read', sig?.issuer ? `issuer ${sig.issuer}` : ''].filter(Boolean).join(', ');
  return `${who}. ${statusLine(sig?.status)} The consumable list says whether you may use it.`;
}
