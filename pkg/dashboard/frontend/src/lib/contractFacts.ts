/**
 * The words and views of the contract page's last folds (#600 P20): the signing chain,
 * the licence bars, announced-break expiry, the field provenance rows and the metadata
 * and extensions search. Pure, so each is tested without a page.
 */
import type { components } from './generated/schema.ts';
import { clientPage } from './paging.ts';
import { signatureState } from './distributions.ts';
import { formatCount } from './format.ts';
import { formatWhen } from './dateFormat.ts';
import { ownerProvenanceText } from './entityLabels.ts';

type S = components['schemas'];
export type State = 'ok' | 'warn' | 'err' | 'unknown';
export interface Station { name: string; words: string; state: State }

const SIG_STATE: Record<string, State> = { verified: 'ok', unverified: 'err', unsigned: 'warn' };

/** signPolicy is the declared publish.sign in words, '' when none is declared. */
export function signPolicy(sign: S['Contract.PublishSign'] | undefined | null): string {
  if (!sign) return '';
  const how = sign.keyless ? ['keyless', sign.issuer && `issuer ${sign.issuer}`, sign.identity && `identity ${sign.identity}`]
    : sign.kms ? [`KMS ${sign.kms}`] : sign.key ? [`key ${sign.key}`] : ['no method'];
  return [...how, sign.transparencyLog === false ? 'no transparency log' : 'transparency log'].filter(Boolean).join(' · ');
}

/** expectedSigner is who should have signed: the installation's rule, else the
 *  identity the contract declares. */
function expectedSigner(publish: S['Contract.Publish'] | undefined | null, bundle: S['Fleet.BundleProvenance'] | undefined | null): string {
  return bundle?.signature?.expectedSigner || publish?.sign?.identity || '';
}

/** signChain is publish.sign policy › signature › signer › expected signer › owner
 *  right, each station in words with a state. What Pacto never checked is unknown. */
export function signChain(publish: S['Contract.Publish'] | undefined | null, bundle: S['Fleet.BundleProvenance'] | undefined | null): Station[] {
  const sig = bundle?.signature ?? null;
  const st = signatureState(bundle ? sig : null);
  const policy = signPolicy(publish?.sign);
  const expected = expectedSigner(publish, bundle);
  const right = bundle?.ownerRight;
  return [
    { name: 'Sign policy', words: policy || 'not declared', state: policy ? 'ok' : 'unknown' },
    { name: 'Signature', words: st.label, state: SIG_STATE[st.value] ?? 'unknown' },
    { name: 'Signer', words: sig?.signer ? [sig.signer, sig.issuer].filter(Boolean).join(' · ') : 'none', state: sig?.signer ? (st.value === 'verified' ? 'ok' : 'unknown') : 'unknown' },
    { name: 'Expected signer', words: expected || 'none named', state: !expected ? 'unknown' : st.value === 'verified' ? 'ok' : sig?.signer && sig.signer !== expected ? 'err' : 'unknown' },
    { name: 'Owner right', words: !right ? 'not checked' : right.allowed ? 'the signer may publish for this owner' : right.message || right.code || 'the signer lacks the owner right', state: !right ? 'unknown' : right.allowed ? 'ok' : 'err' },
  ];
}

export interface Bar { label: string; value: number; tone: 'warn' | 'info' | 'neutral' }

/** licenceBars draws the top licences and folds the rest, with the tail the server
 *  already counted, into one "other" bar. */
export function licenceBars(sbom: S['Fleet.SBOMSummary'] | undefined | null, top = 8): { bars: Bar[]; rest: S['Fleet.LicenseCount'][] } {
  const all = sbom?.licenses ?? [];
  const rest = all.slice(top);
  const other = rest.reduce((n, l) => n + l.count, 0) + (sbom?.otherLicensed ?? 0);
  const bars: Bar[] = all.slice(0, top).map((l) => ({ label: l.license, value: l.count, tone: l.license === 'unspecified' ? 'warn' : 'info' }));
  if (other) bars.push({ label: rest.length ? `${formatCount(rest.length)} other ${rest.length === 1 ? 'licence' : 'licences'}` : 'Less common licences', value: other, tone: 'neutral' });
  return { bars, rest };
}

/** breakExpiry marks an announced break expired or near its expiry (30 days). */
export function breakExpiry(expires: string | undefined, asOf: string): '' | 'near' | 'expired' {
  const end = Date.parse(expires ?? '');
  const now = Date.parse(asOf) || Date.now();
  if (!end) return '';
  if (end < now) return 'expired';
  return end - now < 30 * 864e5 ? 'near' : '';
}

export type Provenance = 'declared' | 'accepted' | 'attested' | 'inferred';
/** The letter of each provenance: four letters, so greyscale reads them apart. */
export const PROVENANCE_LETTER: Record<Provenance, string> = { declared: 'D', accepted: 'A', attested: 'T', inferred: 'I' };

// A `repository:` source is a file read from the repository root, outside the folder
// and the bundle (only CODEOWNERS). An ownerFile row is an owner read from CODEOWNERS
// or catalog-info.yaml: a source marker, never a trust word, unless the revision's
// signature attests it (`attested`), and then it says so as the owner mark does.
const where = (s: string) => (s.startsWith('repository:') ? `${s.slice('repository:'.length)} (repository file, not in the bundle)` : s);
// The server lists the first outranked sources and counts them all.
const more = (f: S['Fleet.InferredField']) => ((f.outranksTotal ?? 0) > (f.outranks?.length ?? 0) ? ` and ${formatCount((f.outranksTotal ?? 0) - (f.outranks?.length ?? 0))} more` : '');

/** inferredNote is the tip of one inferred value: its source, confidence, attestation,
 *  what it outranks, when the cluster was read and how completely. */
export function inferredNote(f: S['Fleet.InferredField']): string {
  return `Inferred, not declared. Source: ${where(f.source)}.`
    + (f.confidence ? ` Confidence: ${f.confidence}.` : '')
    + (f.class === 'ownerFile' && f.attested ? ` Attested: ${ownerProvenanceText('attested')}.` : '')
    + (f.class === 'ownerFile' && !f.attested ? ` Read from ${where(f.source)}; not verified; never clears a gate.` : '')
    + (f.outranks?.length ? ` Outranks ${f.outranks.map(where).join(', ')}${more(f)}.` : '')
    + (formatWhen(f.asOf) ? ` Read from the cluster ${formatWhen(f.asOf)}.` : '')
    + (f.completeness === 'partial' ? ' Partial: some nodes, pods or supporting sources were not observed.' : '')
    + (f.proposed ? ` Proposed ${f.proposed}, not declared.` : '');
}

export interface AcceptedRow { field: string; value: string; note: string }

/** acceptedRows are the proposed ranges a declaration accepted ("<field> <range>"),
 *  each with who accepted it and whether its signature was checked. */
export function acceptedRows(d: S['Fleet.DeclarationView'] | undefined | null): AcceptedRow[] {
  const by = d?.signer?.subject || d?.claimedSubject || 'an unknown signer';
  const checked = d?.notAccepted ? `not accepted: ${d.notAccepted}` : d?.signatureChecked ? 'signature checked' : 'signature not checked';
  return (d?.accepted ?? []).map((a) => {
    const at = a.lastIndexOf(' ');
    return { field: at > 0 ? a.slice(0, at) : a, value: at > 0 ? a.slice(at + 1) : '', note: `Accepted by ${by} in its declaration; ${checked}.` };
  });
}

export interface MetaRow { key: string; value: string; group: string }

/** metadataView is the metadata and extensions keys searched by key or value and paged
 *  at fifty. */
export function metadataView(metadata: S['Fleet.RuntimePreview'] | undefined, extensions: S['Fleet.RuntimePreview'] | undefined, q: string, offset: number) {
  const rows: MetaRow[] = [
    ...(metadata?.items ?? []).map((m) => ({ ...m, group: 'Metadata' })),
    ...(extensions?.items ?? []).map((m) => ({ ...m, group: 'Extensions' })),
  ];
  const needle = q.trim().toLowerCase();
  const hits = needle ? rows.filter((m) => `${m.key} ${m.value}`.toLowerCase().includes(needle)) : rows;
  return { all: rows.length, ...clientPage(hits, offset, 50) };
}
