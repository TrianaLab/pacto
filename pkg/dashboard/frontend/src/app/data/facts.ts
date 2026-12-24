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
export { teamKey } from './api/identity.ts';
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
    .map((d) => ({ id: d.id, kind: d.kind, name: d.name ?? '', said: `${d.name}: waits for ${PLATFORM_KINDS.has(d.kind) ? `team ${PLATFORM}` : 'the owning team'} to accept it` }));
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
