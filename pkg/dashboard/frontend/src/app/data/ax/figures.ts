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
