// The ax views' counts and state words (unified audit round 6, R6-04 RC12, R6-03 RC06, lane ax). A count a view shows of
// the rows it draws comes from here with the rows it heads (countOf, countWhere, sumOf, listSaid), and a state word or
// tone from the one map of its state (memberState, trustedPublisher, sourceTone, registryRead): no view in the Audit log,
// History, Metrics, Changes or Data sources counts model rows or infers one state from another itself
// (facts.arch.test.ts 'count' and 'derive').
import { plural } from '../../kit/kit.ts';

type Rows<T> = readonly T[] | null | undefined;
// countOf: how many rows a list holds (0 for an unread one, which its view says is unknown)
export const countOf = <T>(rows: Rows<T>) => rows?.length ?? 0;
// countWhere: how many rows hold p
export const countWhere = <T>(rows: Rows<T>, p: (x: T) => unknown) => (rows ?? []).filter(p).length;
// sumOf: the sum of f over the rows
export const sumOf = <T>(rows: Rows<T>, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);
// listSaid: the count heading a list, in words ("3 revisions")
export const listSaid = <T>(rows: Rows<T>, one: string, many?: string) => plural(countOf(rows), one, many);
// moreSaid: the rows past the first max, in words ("2 older versions"), '' when none
export const moreSaid = <T>(rows: Rows<T>, max: number, one: string, many?: string) => (countOf(rows) > max ? plural(countOf(rows) - max, one, many) : '');

// memberState: a producer's state on one member, as its word, its tone and its long sentence
export type MemberState = 'installed' | 'missing' | 'unread' | string;
export const memberState = (s: MemberState) =>
  s === 'installed' ? { word: 'installed', health: 'healthy', tone: 'ok', long: 'installed' }
  : s === 'missing' ? { word: 'missing, needed', health: 'missing, needed', tone: 'warn', long: 'missing: an offering here needs it' }
  : { word: 'not read', health: 'not read', tone: 'unknown', long: 'unknown: Pacto could not read what the member holds' };

// trustedPublisher: whether an event's signer is a trusted publisher, from its signature verdict
export const trustedPublisher = (v?: string) => (v === 'verified' ? 'yes' : v === 'untrusted' ? 'no: this signer is not in the trusted publishers (Settings)' : v === 'unsigned' ? 'not applicable' : 'Unknown');
// unsignedBlock: a chain block that reads as a problem: its signature is missing
export const unsignedBlock = (v?: string) => v === 'unsigned';

// sourceTone: a data source's status as its tone
export const sourceTone = (status?: string) => (status === 'available' ? 'ok' : status === 'unavailable' ? 'unknown' : 'warn');
// registryRead: one registry of the Audit log, in words: how many events it holds, or Unknown
export const registryRead = (r: { registry: string; state: string; events: number }) => `${r.registry}: ${r.state === 'read' ? plural(r.events, 'event') : 'Unknown'}`;
export const registriesRead = <T extends { state: string }>(regs: Rows<T>) => countWhere(regs, (r) => r.state === 'read');

// clusterPending: a member cluster that waits for a person to approve it
export const clusterPending = (c?: { state?: string } | null) => c?.state === 'pending';
// liveChannel: a cluster or source that answers now
export const liveChannel = (status?: string) => status === 'available';

// The contract page's state words (R6-03 RC06, migrated off the facts allowlist in round 8): each from the one map of its
// state, never a ternary in the view.
// signatureTone: a signature verdict as its tone
export const signatureTone = (status?: string) => (status === 'verified' ? 'ok' : status === 'unverified' ? 'err' : 'unknown');
// envCheckWord: an environment's values check as its word
export const envCheckWord = (status: string, findings: number) => (status === 'ok' ? 'valid' : status === 'err' ? plural(findings, 'finding') : status === 'warn' ? 'unverified' : 'skipped');
// acceptanceTone: an acceptance record counts when verified or counted; an accepted break only when counted
export const acceptanceTone = (state: string, breakOnly = false) => (state === 'counted' || (!breakOnly && state === 'verified') ? 'ok' : 'err');
// checkStage: a validation stage's word and tone
export const checkStage = (status: string) => (status === 'pass' ? { word: 'passed', tone: 'ok' } : status === 'skip' ? { word: 'skipped', tone: 'unknown' } : { word: 'failed', tone: 'err' });

// The Audit log's and Timeline's state words (round 9, M-A1, migrated off the facts allowlist): each from the one map of
// its state, never a condition in the view.
// regsDown: the registries Pacto could not read, whose events are unknown; regRead: the first one it read
export const regsDown = <T extends { state: string }>(regs: Rows<T>): T[] => (regs ?? []).filter((r) => r.state === 'unknown');
export const regRead = <T extends { state: string }>(regs: Rows<T>): T | undefined => (regs ?? []).find((r) => r.state === 'read');
// untrustedSigner: an event signed by a key that is not a trusted publisher
export const untrustedSigner = (v?: string) => v === 'untrusted';
// badSignature: a chain block whose signature fails (invalid) or whose signer is not trusted
export const badSignature = (v?: string) => v === 'invalid' || v === 'untrusted';
// chainProblem: an event the chain draws as a problem: a dangling referrer, a bad signature, or an unsigned subject
export const chainProblem = (e: { dangling?: boolean | null; verdict?: string; subject?: string | null }) => !!e.dangling || badSignature(e.verdict) || (!e.subject && unsignedBlock(e.verdict));
// signerSaid: who signed an event, as the record card says it: none (unsigned), the signer (verified or untrusted), or unknown
export const signerSaid = (v?: string): 'none' | 'named' | 'unknown' => (v === 'unsigned' ? 'none' : v === 'verified' || v === 'untrusted' ? 'named' : 'unknown');
// costSourceRead: a cost source that answered (available now, or a figure with its date)
export const costSourceRead = (s: { status?: string; asOf?: string | null }) => s.status === 'available' || !!s.asOf;
// verifiedOn: per environment, the promotions History lists as verified into it on one day (yyyy-mm-dd)
export const verifiedOn = (h: readonly { env: string; outcome: string; at: string }[], day: string): Record<string, number> => {
  const out: Record<string, number> = {};
  for (const e of h) if (e.outcome === 'verified' && e.at.slice(0, 10) === day) out[e.env] = (out[e.env] || 0) + 1;
  return out;
};
// chainBadge: a chain block's signature in words: a tag (verified, unsigned) and a break (a bad signature), one map
export type ChainBadge = { tag?: { tone: 'ok' | 'warn'; word: string; signedOk?: true }; brk?: { tone: 'err' | 'warn'; glyph: string; word: string } };
export function chainBadge(v?: string): ChainBadge {
  switch (v) {
    case 'verified': return { tag: { tone: 'ok', word: 'verified', signedOk: true } };
    case 'unsigned': return { tag: { tone: 'warn', word: 'unsigned: no signature referrer' } };
    case 'invalid': return { brk: { tone: 'err', glyph: '✕', word: 'broken link: the signature does not match the content' } };
    case 'untrusted': return { brk: { tone: 'warn', glyph: '▲', word: 'signed by a signer that is not a trusted publisher' } };
    default: return {};
  }
}

// changeTone: a compared change's chip, by its own classification (R8-18, RC56): red only for a breaking change, amber for
// one that may break, the section's own mark (an addition, an unknown) or none for the rest, so 10 breaking rows of 27
// never read as 27
export const changeTone = (c: { classification?: string }, section: string) =>
  c.classification === 'BREAKING' ? 'del' : c.classification === 'POTENTIAL_BREAKING' ? 'warn' : section === 'add' || section === 'unk' ? section : 'same';
