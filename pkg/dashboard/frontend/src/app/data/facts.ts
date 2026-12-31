// The facts layer's selectors (unified audit round 5, lane sources). One exported selector per domain fact, each backed by
// the one store it is read from; views and components read a fact here (or in the data/ module named beside it) and
// never re-derive it (facts.arch.test.ts). The lanes that consume a fact import it from this file.
import { pendingOf, pendingAll, pendingSaid, waits, sending, type Pending } from './write.ts';
import { registryRead as isRead } from './flows/states.ts';
import { read as readDraft, type DraftRec } from './draftStore.ts';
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
export { canAct, OP_VERB, may, accessNow, type May } from '../kit/acting.ts';

// ── pending operations (RC03, RC51) ── what waits on an object, from the one write path's registry (data/write.ts): a
// change sent and not read back yet, or one that waits for a person. Reactive in a view.
export const pendingOps = (key: string): Pending[] => pendingOf(key);
// pendingOfKind: every pending change to an object of kind that is not live yet (a publish that waits, or not visible yet),
// so a list of that kind shows it as pending with who accepts it, never as live and never as missing
export const pendingOfKind = (kind: string): Pending[] => pendingAll().filter((p) => p.kind === kind && !sending(p));
export { pendingSaid };

// ── draft against live (RC03, RC46) ── what a drawing, a list or Code shows for an object: the live revision, and apart
// from it the person's draft (the one draft store) and what waits to be accepted. live is false for an object that only
// exists as a pending change.
export type DraftVsLive = { pending: Pending[]; draft: DraftRec<unknown> | null; waits: string };
export function draftVsLive(kind: string, name: string, draftKind = kind): DraftVsLive {
  const pending = pendingOf(`${kind}:${name}`).filter((p) => !sending(p));
  const w = pending.find(waits);
  return { pending, draft: readDraft(draftKind, name), waits: w ? pendingSaid(w) : pending[0] ? pendingSaid(pending[0]) : '' };
}

// ── drafts asked of someone (RC03) ── the server's one drafts store: a change a person asked to publish (Ask to publish)
// or an agent planned, waiting for the people who publish its kind. Shared by every tab and person, unlike the write
// path's registry, so the one who accepts it sees it too. null: Pacto could not read the drafts (unknown, never none).
import { readDrafts } from './api/drafts.ts';
import { cached } from './core.ts';
import { draftOwner } from './draftWords.ts';
export type AskedDraft = { id: string; kind: string; name: string; said: string };
export async function draftsAsked(kind: string, name = ''): Promise<AskedDraft[] | null> {
  const l = await cached('drafts:pending', readDrafts).catch(() => null);
  if (!l) return null;
  return (l.drafts ?? []).filter((d) => d.kind === kind && (!name || d.name === name) && d.name)
    .map((d) => ({ id: d.id, kind: d.kind, name: d.name ?? '', said: `${d.name}: waits for ${draftOwner(d) ? teamSaid(draftOwner(d)) : 'the owning team'} to accept it` }));
}

// ── removing a draft (RC46) ── the one way a draft is thrown away: it goes at once with a 10 s Undo (the one undo window
// every removal offers, kit/acting.ts), and a proposal it produced that still waits is named, never left waiting unsaid.
// Answers what the toast said, so a caller shows nothing of its own.
import { recordOf, clearKey, restore as restoreDraft, DRAFT_KINDS } from './draftStore.ts';
import { toastAct } from '../kit/acting.ts';
// key: the one record's identity (object, source, base: draftStore.recId), so Discard removes exactly the draft its row
// shows, never another source's draft of the same object
// undone: what the caller draws again once Undo put the draft back (a builder holding it in the page, R6-10)
export function removeDraft(key: string, label?: string, undone?: () => void): string {
  const r = recordOf(key);
  if (!r) return '';
  const target = r.target ?? DRAFT_KINDS[r.kind]?.(r.name, r.value) ?? { kind: r.kind, name: r.name };
  const waiting = pendingOf(`${target.kind}:${target.name}`).find(waits);
  clearKey(key);
  const said = `Removed the draft of ${label ?? r.name}.${waiting ? ` Its proposal still waits: ${pendingSaid(waiting)}; withdraw it where it waits.` : r.proposal ? ' Its proposal still waits under Pending drafts; withdraw it there.' : ''}`;
  toastAct(said, `draft-remove:${key}`, { undo: async () => { restoreDraft(r); undone?.(); } });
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
import { is, toneOf, wordOf, glyphOf } from './states.ts';
import { teamSaid } from './api/identity.ts';
// scanTone: a vulnerability scan that answered is fine; any other state (too old, failed) warns
export const scanTone = (status?: string) => toneOf('scan.status', status) as 'ok' | 'warn';
// seenTone: a data source that answered observed it; any other reads as inferred
export const seenTone = (status?: string) => toneOf('seen.status', status) as 'ok' | 'inferred';
// memberState: a producer's state on one member, as its word, its tone and its long sentence
export const memberState = (s?: string) => ({ word: wordOf('member.state', s), health: wordOf('memberHealth.state', s), tone: toneOf('member.state', s) });

// trustedPublisher: whether an event's signer is a trusted publisher, from its signature verdict
export const trustedPublisher = (v?: string) => wordOf('signer.verdict', v, 'Unknown');
// unsignedBlock: a chain block that reads as a problem: its signature is missing
export const unsignedBlock = (v?: string) => is('signer.verdict', v, 'unsigned');

// serviceMarks (R16, RC06): each service's one status in a scope: the mark its worst open finding gives it (the served
// services.error and services.warning, every row: pkg/fleet MarkOf), the rule the map's node, a heading's ✕ ▲ and the
// Problems list draw by, so a list row never reads Compliant beside its own page's ✕. A service with no open error or
// warning keeps otherwise (its compliance tone). null while either is read or Pacto cannot tell: a row then reads unknown.
import { fact, type ViewScope } from './fact.svelte.ts';
import { svcKeyOfRow } from './factRows.ts';
export function serviceMarks(scope: ViewScope): ((name: string, otherwise: string) => string) | null {
  const e = fact('services.error', { ...scope, rows: -1 }), w = fact('services.warning', { ...scope, rows: -1 });
  if (e.state !== 'known' || w.state !== 'known') return null;
  const err = new Set(e.rows.map((r) => svcKeyOfRow(r).name)), warn = new Set(w.rows.map((r) => svcKeyOfRow(r).name));
  return (name, otherwise) => (err.has(name) ? 'err' : warn.has(name) ? 'warn' : otherwise);
}
// sourceTone: a data source's status as its tone, the one rule (rounds 6 and 7 kept two: stale read unknown on the shell
// pages and warn on the ax pages): available is fine, partial or stale warns, unavailable is unknown
export const sourceTone = (status?: string) => toneOf('source.status', status) as 'ok' | 'warn' | 'unknown';
// registryRead: one registry of the Audit log, in words: how many events it holds, or Unknown
export const registryRead = (r: { registry: string; state: string; events: number }) => `${r.registry}: ${isRead(r) ? plural(r.events, 'event') : 'Unknown'}`;

// clusterPending: a member cluster that waits for a person to approve it
export { clusterPending } from './flows/states.ts';
// liveChannel: a cluster or source that answers now
export const liveChannel = (status?: string) => is('source.status', status, 'available');

// The contract page's state words (R6-03 RC06, migrated off the facts allowlist in round 8): each from the one map of its
// state, never a ternary in the view.
// signatureTone: a signature verdict as its tone
export const signatureTone = (status?: string) => toneOf('signature.status', status);
// envCheck: an environment's values check (EnvironmentResult.status) as its word and tone, from its one States key
export const envCheck = (status: string, findings: number) => ({ word: is('environment.status', status, 'findings') ? plural(findings, 'finding') : wordOf('environment.status', status), tone: toneOf('environment.status', status) });
// acceptanceTone: an acceptance record counts when verified or counted; an accepted break only when counted
export const acceptanceTone = (state: string, breakOnly = false) => toneOf(breakOnly ? 'acceptedBreak.state' : 'acceptance.state', state);
// checkStage: a validation stage's word and tone
export const checkStage = (status: string) => ({ word: wordOf('checkStage.status', status), tone: toneOf('checkStage.status', status) });

// The Audit log's and Timeline's state words (round 9, M-A1, migrated off the facts allowlist): each from the one map of
// its state, never a condition in the view.
// regsDown: the registries Pacto could not read, whose events are unknown; regRead: the first one it read
export const regsDown = <T extends { state: string }>(regs: readonly T[] | null | undefined): T[] => (regs ?? []).filter((r) => is('registry.state', r.state, 'unknown'));
export const regRead = <T extends { state: string }>(regs: readonly T[] | null | undefined): T | undefined => (regs ?? []).find(isRead);
// untrustedSigner: an event signed by a key that is not a trusted publisher
export const untrustedSigner = (v?: string) => is('signer.verdict', v, 'untrusted');
// badSignature: a chain block whose signature fails (invalid) or whose signer is not trusted
export const badSignature = (v?: string) => is('signer.verdict', v, 'bad');
// chainProblem: an event the chain draws as a problem: a dangling referrer, a bad signature, or an unsigned subject
export const chainProblem = (e: { dangling?: boolean | null; verdict?: string; subject?: string | null }) => !!e.dangling || badSignature(e.verdict) || (!e.subject && unsignedBlock(e.verdict));
// signerSaid: who signed an event, as the record card says it: none (unsigned), the signer (verified or untrusted), or unknown
export const signerSaid = (v?: string): 'none' | 'named' | 'unknown' => (['none', 'named'] as const).find((w) => is('signer.verdict', v, w)) ?? 'unknown';
// costSourceRead: a cost source that answered (available now, or a figure with its date)
export const costSourceRead = (s: { status?: string; asOf?: string | null }) => is('source.status', s.status, 'available') || !!s.asOf;
// (the promotions verified into an environment today are the served environment.verifiedToday, pkg/facts)
// chainBadge: a chain block's signature in words: a tag (verified, unsigned) and a break (a bad signature), one map
export type ChainBadge = { tag?: { tone: 'ok' | 'warn'; word: string; signedOk?: true }; brk?: { tone: 'err' | 'warn'; glyph: string; word: string } };
export function chainBadge(v?: string): ChainBadge {
  // its tone is the signer verdict's (one tone for one state, RC06); chain.badge words it for the chain
  const tone = toneOf('signer.verdict', v), word = wordOf('chain.badge', v);
  if (is('chain.badge', v, 'tag')) return { tag: { tone: tone as 'ok' | 'warn', word, ...(is('chain.badge', v, 'signedOk') ? { signedOk: true as const } : {}) } };
  if (is('chain.badge', v, 'break')) return { brk: { tone: tone as 'err' | 'warn', glyph: glyphOf(tone, '▲'), word } };
  return {};
}

// changeTone: a compared change's chip, by its own classification (R8-18, RC56): red only for a breaking change, amber for
// one that may break, the section's own mark (an addition, an unknown) or none for the rest, so 10 breaking rows of 27
// never read as 27
export const changeTone = (c: { classification?: string }, section: string) =>
  toneOf('change.classification', c.classification, ['add', 'unk'].includes(section) ? section : 'same');
