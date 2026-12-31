// The builder's pending proposals (unified audit round 7, lane builder; R7-09, RC46): which of the server's pending drafts
// a page lists beside what it changes, and how many, from the one drafts read (data/api/drafts.ts readDrafts, cached as
// drafts:pending). Build is the home of every build-area proposal: the platform map and its gates, and every offering,
// golden path, interface, adapter or new service a person sent from a Build page, so a proposal sent from Offer something
// is never missing from Build's Pending drafts while the offering page lists it.
import { readDrafts, draftHref, draftKindsAt, draftTitle, draftCredit, draftChanges, isFiled, BUILD_DRAFTS } from '../api/drafts.ts';
import { draftOwner } from '../draftWords.ts';
import { cached } from '../core.ts';
import { cfHref } from '../api/arrives.ts';
import * as store from '../draftStore.ts';
import { resolve, detail } from '../api/entity.ts';
import { builderHref } from '../../kit/doors.ts';
import { session } from '../../../lib/session.svelte.ts';
import { api, isRevisionDetail, type BlockDraftList } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { samePerson, keptFor } from '../../../lib/format.ts';
import type { Fact } from '../factRegistry.ts';
import { hrefFor } from '../../router.ts';
import { newestFirst, newerIn } from '../versions.ts';

export { draftTitle, draftCredit, draftChanges, draftHref, readDrafts, isFiled, draftOwner };
export type PendingDraft = NonNullable<BlockDraftList['drafts']>[number];
export const readPending = (): Promise<BlockDraftList | null> => cached('drafts:pending', readDrafts);

// where: an object's own drafts (kind and name), Build's (build), or a page that owns kinds of its own (page)
export type Where = { kind?: string; name?: string; build?: boolean; page?: string };
// listsOn: whether a draft is listed on that page. Build lists every draft whose page is under #/build (the build-area
// pages: the platform map, an offering's, a golden path's) and every draft with no page of its own.
export function listsOn(d: Pick<PendingDraft, 'kind' | 'name'> & { origin?: string }, w: Where): boolean {
  // a kind another page owns (agent access and data sources, on The platform's parts since W5 P2) is that page's, not Build's
  if (w.build) return draftHref(d).startsWith('#/build') && !draftKindsAt(draftHref(d)).includes(d.kind);
  if (w.page) return draftKindsAt(w.page).includes(d.kind);
  return d.kind === w.kind && d.name === w.name;
}
// pendingAt: the page's drafts, the server's proposals it lists and those of this browser's sends the server does not list
// yet (filed), and what it does not list, named with its page. It counts nothing (R12, RC46): a page's figure is the served
// drafts.pending over draftObject(w), the one answer the bar, the drawer, the palette, Settings, Offerings and Build read.
export type PendingAt = { rows: PendingDraft[]; filed: PendingDraft[]; more: boolean; scope: string; elsewhere: Elsewhere[] };
export type Elsewhere = { key: string; title: string; href: string };
export function pendingAt(l: BlockDraftList | null, w: Where, local: LocalDraft[] = localAt(w), me = session.data?.user ?? ''): PendingAt | null {
  if (!l) return null;
  const here = (l.drafts ?? []).filter((d) => listsOn(d, w));
  const keys = new Set(local.map((x) => x.key));
  const elsewhere: Elsewhere[] = [
    // R16-07 (RC46): elsewhere names the person's own drafts of other objects (another author's draft is listed on its own
    // object's page, under its author, never as one of yours here)
    ...(l.drafts ?? []).filter((d) => !listsOn(d, w) && (!me || samePerson(d.author, me))).map((d) => ({ key: d.id, title: draftTitle(d), href: draftHref(d) })),
    ...allLocal(me).filter((x) => !keys.has(x.key)),
  ];
  return { rows: here.filter((d) => !isFiled(d)), filed: here.filter(isFiled), more: !!l.nextCursor, scope: draftObject(w), elsewhere };
}
// draftObject: the served drafts.pending scope of the drafts a page lists (listsOn, the same rule): one object's, the kinds
// a page owns, or Build's (every kind no other page lists)
export const draftObject = (w: Where): string => (w.build ? BUILD_DRAFTS : w.page ? draftKindsAt(w.page).join(',') : `${w.kind}/${w.name}`);
// R8-06 (RC46): the drafts in this browser not sent yet, listed on the page of the object they edit beside its proposals,
// so leaving the builder (or a wizard) never hides one. EDIT_AT: where each registered draft kind is edited again; a new
// object (made on no revision, no page yet) is listed on Build. drafts.test.ts fails a registered kind missing here.
// key: the record's identity (object, source, base: draftStore.recId), the one Discard removes (data/facts removeDraft);
// at: when the draft started (draftStore.startedAt)
export type LocalDraft = { key: string; kind: string; name: string; title: string; href: string; at: number };
type Rec = store.DraftRec<unknown>;
const nameOf = (r: Rec) => r.target.name || r.name;
type CanvasV = { scope?: string; by?: string; nodes?: { kind?: string; name?: string; pub?: boolean }[] };
// a canvas draft of a new service (its service node not published): it has no page yet, so Build lists it
const isNew = (r: Rec) => r.kind === 'canvas' && !!(r.value as CanvasV)?.nodes?.some((n) => n.kind === 'service' && n.name === (r.value as CanvasV).scope && !n.pub);
// a canvas draft is one person's (cold test 8 C3): another person signed in to this browser never sees it as theirs
// R13-10 (RC46): every kind, never the canvas alone: a draft whose value names its author (by) is listed only for that author
const theirs = (r: Rec, me: string) => keptFor((r.value as CanvasV)?.by, me);
export const EDIT_AT: Record<string, (r: Rec) => LocalDraft['href']> = {
  canvas: (r) => (isNew(r) ? builderHref({}) : builderHref({ svc: nameOf(r) })),
  wizard: (r) => cfHref(r.name, 1),
  'platform-map': () => hrefFor('/build/path'),
  'platform-map-code': () => hrefFor('/build/path'),
};
const localTitle = (r: Rec) => (r.kind === 'canvas' ? (!isNew(r) ? `Your changes to ${nameOf(r)}, not sent yet` : `Your new service ${nameOf(r)}, not published yet`) : r.kind.startsWith('platform-map') ? 'Your changes to the platform map, not sent yet' : `Your draft ${r.target.kind.replace(/-/g, ' ')}${r.target.name ? ` ${r.target.name}` : ', not named yet'}, not sent yet`);
// R9-10 (RC46): a draft in this browser is listed where a proposal of its object is (listsOn, the one rule): a published
// object's on its page, a new service's and a new offering's or golden path's (the in-progress offer draft, named or not)
// on Build, an agent access on Settings
const asDraft = (r: Rec) => (isNew(r) ? { kind: 'service', name: nameOf(r), origin: 'new' } : { kind: r.target.kind, name: r.target.name });
// R12-06 (RC46): a canvas draft is listed only by the service it edits (its scope, or the service it draws), never by the
// canvas id an older page filed it under ("Your changes to cvmw98bt2dh", whose link opened Service not found)
const drawsService = (r: Rec) => r.kind !== 'canvas' || !!(r.value as CanvasV)?.scope || !!(r.value as CanvasV)?.nodes?.some((n) => n.kind === 'service' && !!n.name);
const listable = (r: Rec, me: string) => !!EDIT_AT[r.kind] && store.unsent(r) && theirs(r, me) && drawsService(r) && (!!r.target?.name || r.kind === 'wizard');
const toLocal = (r: Rec): LocalDraft => ({ key: store.recId(r), kind: r.kind, name: r.name, title: localTitle(r), href: EDIT_AT[r.kind](r), at: store.startedAt(r) });
const allLocal = (me: string): LocalDraft[] => store.all().filter((r) => listable(r, me)).sort((a, b) => b.at - a.at).map(toLocal);
export function localAt(w: Where, me = session.data?.user ?? ''): LocalDraft[] {
  return store.all().filter((r) => listable(r, me) && listsOn(asDraft(r), w)).sort((a, b) => b.at - a.at).map(toLocal);
}
// mineOf: the person's own open drafts, newest first, at most n (Build's Continue where you left off)
export function mineOf(l: BlockDraftList | null, me: string, n = 3): PendingDraft[] {
  return (l?.drafts ?? []).filter((d) => samePerson(d.author, me)).slice(0, n);
}

// pendingNames (R14-08, RC46): the names the pending drafts of kind hold, the server's and this tab's sends alike, so a
// default name a page proposes for a new object (a source's argocd) never collides with a draft already waiting
export const pendingNames = (l: BlockDraftList | null, kind: string): string[] => (l?.drafts ?? []).filter((d) => d.kind === kind && !!d.name).map((d) => d.name as string);
// RC46: who published a version is the server's record of it, never this browser's memory: the verified signers the
// server reads on that revision's bundle (provenance.bundle.signers, the subjects whose signature of its digest verified,
// each with its class), read here. A Served is only made by publishedVersion (its brand is this module's own symbol, so the
// compiler refuses one written anywhere else), so staleBase cannot be answered from a guess: another tab, a cleared
// storage or a publish answer without a reference all read the same server record. read true: the server answered (signers
// empty when it names nobody: an unsigned bundle, or one signed by a key); read false: a read of it failed, which says
// nothing about who signed it.
declare const SERVED: unique symbol;
type Signer = Pick<components['schemas']['Fleet.VerifiedSigner'], 'subject' | 'class'>;
// newer: whether version is newer than the draft's base (base) in the server's semver order (data/versions.ts), null when
// no base was given or the server cannot order them (one is not semver)
export type Served = ({ readonly read: true; readonly signers: readonly Signer[] } | { readonly read: false }) & { readonly version: string; readonly newer: boolean | null; readonly [SERVED]: true };
export async function publishedVersion(service: string, version: string, base = ''): Promise<Served> {
  const newer = base && version ? newerIn(await newestFirst([version, base]).catch(() => []), version, base) : null;
  const unread = { read: false, version, newer } as unknown as Served;
  if (!version) return { read: true, version, signers: [], newer } as unknown as Served;
  try {
    const r = await resolve('service', service);
    const key = r && 'key' in r ? r.key : '';
    if (!key) return unread;
    const hist = await cached(`hist:${key}:${version}`, () => api.fleetHistory({ service: key, jump: version }));
    const rev = hist?.jumped?.version === version ? hist.jumped.key : '';
    if (!rev) return unread;
    const d = await detail('revision', rev);
    if (!d || !isRevisionDetail(d)) return unread;
    return { read: true, version, newer, signers: (d.revision.provenance?.bundle?.signers ?? []).map((x) => ({ subject: x.subject, class: x.class })) } as unknown as Served;
  } catch {
    return unread;
  }
}
// staleBase (R14-08, RC46): the one answer of a builder whose draft (its record: the base revision it was made on) now
// reads served as the newest published version, for the person signed in, by the identity their signature names (the
// session's signsAs, which the server derives from their login). same: nothing moved (or the draft names no base yet,
// which it takes silently); behind: the server's semver order puts the read no newer than the draft's base (served.newer,
// R15-fields: never a comparison made here), a read taken before the person's own
// publish landed: the draft keeps its base, nothing re-bases and nothing is said; own: a person among the version's
// verified signers is the person signed in (samePerson): re-based without a word; other: a person signed it and none is
// them: re-based, and said; unknown: no person signed it (unsigned, a key, a CI or agent identity: the installation's own
// signature on a person's publish names no person): re-based, and said in words that claim no one; unread: who signed it
// could not be read: re-based, and said so.
export type StaleBase = 'same' | 'behind' | 'own' | 'other' | 'unknown' | 'unread';
const bare = (v: string) => v.replace(/^v/, '');
export function staleBase(draft: { rev?: string }, served: Served, signsAs: string): StaleBase {
  const from = draft.rev, to = served.version;
  if (!from || !to || bare(from) === bare(to)) return 'same';
  if (served.newer === false) return 'behind';
  if (!served.read) return 'unread';
  const people = served.signers.filter((x) => x.class === 'human');
  if (!people.length) return 'unknown';
  return people.some((x) => samePerson(x.subject, signsAs)) ? 'own' : 'other';
}
// publisherOf: the person a served version names as its signer, for the words that say someone else published it
export const publisherOf = (served: Served): string => (served.read ? served.signers.find((x) => x.class === 'human')?.subject ?? '' : '');

export const FACT: Fact = { id: 'pending-drafts', kind: 'pending', selector: 'data/builder/drafts.ts#pendingAt', read: 'blockDrafts', surfaces: ['data-draft'] };
