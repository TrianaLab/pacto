// The facts layer's selectors (unified audit round 5, lane sources). One exported selector per domain fact, each backed by
// the one store it is read from; views and components read a fact here (or in the data/ module named beside it) and
// never re-derive it (facts.arch.test.ts). The lanes that consume a fact import it from this file.
import { pendingOf, pendingAll, pendingSaid, type Pending } from './write.ts';
import { read as readDraft, type DraftRec } from './draftStore.ts';
export { complianceTally, tallySaid, type Tally } from './verdict.ts';
// ── a count (RC12, round 9 M-S3) ── the one shape every count selector answers: the rows a surface draws with their
// total (the server's when the list pages at the 10k-service scale), what one row is (unit) and whose rows they are
// (scope). Every heading, chip, badge, tab and to-do sum reads total from the same selector that gives the rows it opens,
// so a heading never counts one predicate and its list another (data/sources.ts is the model; data/figures.ts registers
// the figure). Conventions every lane follows: one exported selector per fact over one server read (data/core.ts
// cached, memoized per revision); aggregates computed server-side; a lane adds its selectors under data/<lane>/ and
// registers them (FACT/FACTS, discovered by data/factRegistry.ts); facts.arch.test.ts fails a view that counts or infers.
export type Figure<T> = { rows: T[]; total: number; unit: string; scope: 'fleet' | 'object' | 'view' | 'person' };
// ── owner (RC56) ── the one key a team name reads as, so a Showing chip, an owner line and the palette name one team alike
export { teamKey, teamSaid, teamsSaid } from './api/identity.ts';
// ── permission (RC02) ── one answer per person, object and operation, for every write and Stage operation
export { canAct, OP_VERB, may, accessNow, canEdit, type May } from '../kit/acting.ts';

// ── pending operations (RC03, RC51) ── what waits on an object, from the one write path's registry (data/write.ts): a
// change sent and not read back yet, or one that waits for a person. Reactive in a view.
export const pendingOps = (key: string): Pending[] => pendingOf(key);
// pendingOfKind: every pending change to an object of kind that is not live yet (a publish that waits, or not visible yet),
// so a list of that kind shows it as pending with who accepts it, never as live and never as missing
export const pendingOfKind = (kind: string): Pending[] => pendingAll().filter((p) => p.kind === kind && p.state !== 'sending');
export { pendingSaid };

// ── draft against live (RC03, RC46) ── what a drawing, a list or Code shows for an object: the live revision, and apart
// from it the person's draft (the one draft store) and what waits to be accepted. live is false for an object that only
// exists as a pending change.
export type DraftVsLive = { pending: Pending[]; draft: DraftRec<unknown> | null; waits: string };
export function draftVsLive(kind: string, name: string, draftKind = kind): DraftVsLive {
  const pending = pendingOf(`${kind}:${name}`).filter((p) => p.state !== 'sending');
  const w = pending.find((p) => p.state === 'waits');
  return { pending, draft: readDraft(draftKind, name), waits: w ? pendingSaid(w) : pending[0] ? pendingSaid(pending[0]) : '' };
}

// ── drafts asked of someone (RC03) ── the server's one drafts store: a change a person asked to publish (Ask to publish)
// or an agent planned, waiting for the people who publish its kind. Shared by every tab and person, unlike the write
// path's registry, so the one who accepts it sees it too. null: Pacto could not read the drafts (unknown, never none).
import { readDrafts } from './api/drafts.ts';
import { cached } from './core.ts';
import { PLATFORM } from '../../lib/session.svelte.ts';
export type AskedDraft = { id: string; kind: string; name: string; said: string };
const PLATFORM_KINDS = new Set(['offering', 'golden-path', 'ladder', 'environment', 'gate', 'producer', 'cluster', 'source', 'catalog', 'settings', 'adapter', 'interface']);
export async function draftsAsked(kind: string, name = ''): Promise<AskedDraft[] | null> {
  const l = await cached('drafts:pending', readDrafts).catch(() => null);
  if (!l) return null;
  return (l.drafts ?? []).filter((d) => d.kind === kind && (!name || d.name === name) && d.name)
    .map((d) => ({ id: d.id, kind: d.kind, name: d.name ?? '', said: `${d.name}: waits for ${PLATFORM_KINDS.has(d.kind) ? teamSaid(PLATFORM) : 'the owning team'} to accept it` }));
}

// ── removing a draft (RC46) ── the one way a draft is thrown away: it goes at once with a 10 s Undo (the one undo window
// every removal offers, kit/acting.ts), and a proposal it produced that still waits is named, never left waiting unsaid.
// Answers what the toast said, so a caller shows nothing of its own.
import { clear as clearDraft, restore as restoreDraft, DRAFT_KINDS } from './draftStore.ts';
import { toastAct } from '../kit/acting.ts';
// undone: what the caller draws again once Undo put the draft back (a builder holding it in the page, R6-10)
export function removeDraft(kind: string, name: string, label = name, undone?: () => void): string {
  const r = readDraft(kind, name);
  if (!r) return '';
  const target = r.target ?? DRAFT_KINDS[kind]?.(name, r.value) ?? { kind, name };
  const waits = pendingOf(`${target.kind}:${target.name}`).find((p) => p.state === 'waits');
  clearDraft(kind, name);
  const said = `Removed the draft of ${label}.${waits ? ` Its proposal still waits: ${pendingSaid(waits)}; withdraw it where it waits.` : r.proposal ? ' Its proposal still waits under Pending drafts; withdraw it there.' : ''}`;
  toastAct(said, `draft-remove:${kind}:${name}`, { undo: async () => { restoreDraft(r); undone?.(); } });
  return said;
}

// ── names and keys a page links by, the problems and findings a to-do lists, the drafts store's boot ──
export { teamHref } from './api/identity.ts';
export { clusterNames } from './api/fleet.ts';
export { findingKey } from './api/findings.ts';
export { installDrafts } from './api/drafts.ts';

// ── state words (unified audit round 10, S0: data/ax/figures.ts and data/shell/figures.ts collapsed here) ── a state word or
// tone a view draws comes from the one map of its state, never a condition in the view (facts.arch.test.ts 'derive').
import { plural } from '../kit/kit.ts';
import { teamSaid } from './api/identity.ts';
// scanTone: a vulnerability scan that answered is fine; any other state (too old, failed) warns
export const scanTone = (status?: string): 'ok' | 'warn' => (status === 'scanned' ? 'ok' : 'warn');
// seenTone: a data source that answered observed it; any other reads as inferred
export const seenTone = (status?: string): 'ok' | 'inferred' => (status === 'available' ? 'ok' : 'inferred');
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

// sourceTone: a data source's status as its tone, the one rule (rounds 6 and 7 kept two: stale read unknown on the shell
// pages and warn on the ax pages): available is fine, partial or stale warns, unavailable is unknown
export const sourceTone = (status?: string): 'ok' | 'warn' | 'unknown' => (status === 'available' ? 'ok' : status === 'unavailable' || !status ? 'unknown' : 'warn');
// registryRead: one registry of the Audit log, in words: how many events it holds, or Unknown
export const registryRead = (r: { registry: string; state: string; events: number }) => `${r.registry}: ${r.state === 'read' ? plural(r.events, 'event') : 'Unknown'}`;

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
export const regsDown = <T extends { state: string }>(regs: readonly T[] | null | undefined): T[] => (regs ?? []).filter((r) => r.state === 'unknown');
export const regRead = <T extends { state: string }>(regs: readonly T[] | null | undefined): T | undefined => (regs ?? []).find((r) => r.state === 'read');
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
