// The builder's pending proposals (unified audit round 7, lane builder; R7-09, RC46): which of the server's pending drafts
// a page lists beside what it changes, and how many, from the one drafts read (data/api/drafts.ts readDrafts, cached as
// drafts:pending). Build is the home of every build-area proposal: the platform map and its gates, and every offering,
// golden path, interface, adapter or new service a person sent from a Build page, so a proposal sent from Offer something
// is never missing from Build's Pending drafts while the offering page lists it.
import { readDrafts, draftHref, draftKindsAt, draftTitle, draftCredit, draftChanges } from '../api/drafts.ts';
import { cached } from '../core.ts';
import type { BlockDraftList } from '../../../lib/api.ts';
import type { Fact } from '../factRegistry.ts';

export { draftTitle, draftCredit, draftChanges, draftHref, readDrafts };
export type PendingDraft = NonNullable<BlockDraftList['drafts']>[number];
export const readPending = (): Promise<BlockDraftList | null> => cached('drafts:pending', readDrafts);

// where: an object's own drafts (kind and name), Build's (build), or a page that owns kinds of its own (page)
export type Where = { kind?: string; name?: string; build?: boolean; page?: string };
// listsOn: whether a draft is listed on that page. Build lists every draft whose page is under #/build (the build-area
// pages: the platform map, an offering's, a golden path's) and every draft with no page of its own.
export function listsOn(d: Pick<PendingDraft, 'kind' | 'name'> & { origin?: string }, w: Where): boolean {
  if (w.build) return draftHref(d).startsWith('#/build');
  if (w.page) return draftKindsAt(w.page).includes(d.kind);
  return d.kind === w.kind && d.name === w.name;
}
// pendingAt: the page's drafts and their count, the one figure its heading says. more: the server holds a next page.
export type PendingAt = { rows: PendingDraft[]; total: number; more: boolean; unit: 'draft'; scope: string };
export function pendingAt(l: BlockDraftList | null, w: Where): PendingAt | null {
  if (!l) return null;
  const rows = (l.drafts ?? []).filter((d) => listsOn(d, w));
  return { rows, total: rows.length, more: !!l.nextCursor, unit: 'draft', scope: w.build ? 'build' : w.page || `${w.kind}:${w.name}` };
}
// mineOf: the person's own open drafts, newest first, at most n (Build's Continue where you left off)
export function mineOf(l: BlockDraftList | null, me: string, n = 3): PendingDraft[] {
  const who = me.toLowerCase();
  return who ? (l?.drafts ?? []).filter((d) => d.author?.toLowerCase() === who).slice(0, n) : [];
}

export const FACT: Fact = { id: 'pending-drafts', kind: 'pending', selector: 'data/builder/drafts.ts#pendingAt', read: 'blockDrafts', surfaces: ['data-draft'] };
