/**
 * The publisher mark's words: who signed an offering's providers, the same way for
 * every publisher. Acceptance is a separate check: the consumable list.
 */
import { formatCount } from './format.ts';

type Signature = { status?: string; signer?: string; issuer?: string } | null | undefined;

/** The publisher labels of an offering row, with how many more a cut list leaves out. */
export function publishersLine(names: string[] | undefined, more = 0): string {
  const line = (names ?? []).join(', ');
  return more > 0 ? `${line} +${formatCount(more)} more` : line;
}

/** The row mark's tip: the labels and the worst signature status among them. */
export function rowPublisherTip(names: string[] | undefined, more: number | undefined, status: string | undefined): string {
  return `Signed by ${publishersLine(names, more ?? 0)}. Signature ${status || 'unknown'}: checked against the installation's publisher rule, pin or policy. The consumable list says whether you may use it.`;
}

/** A provider mark's tip: signer, issuer and the signature status. */
export function publisherTip(sig: Signature): string {
  const who = [sig?.signer ? `Signed by ${sig.signer}` : 'No signer read', sig?.issuer ? `issuer ${sig.issuer}` : ''].filter(Boolean).join(', ');
  return `${who}. Signature ${sig?.status || 'unknown'}: checked against the installation's publisher rule, pin or policy. The consumable list says whether you may use it.`;
}
