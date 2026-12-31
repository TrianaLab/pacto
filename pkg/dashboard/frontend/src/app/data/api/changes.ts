// The changes area's data (#600, phase M6): Check a change, a service's or an external system's Changes, the version
// history and the compare of two revisions. Every answer comes from the generated SDK through the facade: fleet-entities
// resolves a name and lists revisions, fleet-impact (POST) answers who a change reaches, fleet-history and fleet-compare
// answer the history and the compare. The recent services the picker offers stay in this browser (a UI preference).
import { newestFirst } from '../versions.ts';
import { servicesQ } from '../population.ts';
import { resolve as resolveEntity, detail } from './entity.ts';
import { api, isServiceDetail, type ProductImpact, type HistoryWindow, type RevisionCompare, type FeedAnswer } from '../../../lib/api.ts';
import { readRecent, rememberRecent, landedOf } from '../../../lib/changeCheck.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { toneOf } from '../states.ts';
import { lastVisit } from '../../../lib/lastVisit.ts';

type Ref = components['schemas']['ProductRef'];
// version: the oldest version its targets run (runningVersion), else the version its contract declares when no target names
// one; running: what each target runs, where (unified audit round 1, U07: Running now reads the targets, never the contract)
export type Svc = { key: string; name: string; version: string; owner: string; running?: { v: string; env: string }[] };
export type Rev = { key: string; v: string; tag?: string };
export type Suggestion = { name: string; key: string; ver?: string; from?: string; why: string };
export type Consumer = ProductImpact['consumers']['items'] extends (infer C)[] | null | undefined ? C : never;

const svcOf = (r: Ref): Svc => ({ key: r.key, name: r.label || r.key, version: r.version || '', owner: r.owner || '' });

// The service or external system an address names, resolved as the entity pages resolve it (entity.resolve): several
// entities answer 'ambiguous' (the caller opens the search list); none answers null.
export async function resolve(kind: 'service' | 'external', seg: string): Promise<Svc | 'ambiguous' | null> {
  const r = await resolveEntity(kind, seg, { withRef: true });
  if (!r) return null;
  if ('candidates' in r) return 'ambiguous';
  if (!r.ref) return null;
  const s = svcOf(r.ref);
  // what runs now is what its targets run, read as its page reads them; the contract's declared version answers only when
  // no target names one (U07: a declared 2.0.0 never reads as running while targets run 1.3.0)
  if (kind === 'service') {
    const d = await detail('service', s.key).catch(() => null);
    s.running = d && isServiceDetail(d) ? (d.service.deployments?.items ?? []).filter((t) => t.running?.version).map((t) => ({ v: t.running!.version!, env: t.environment || t.label })) : [];
    s.version = (await runningVersion(s.running.map((x) => x.v))) || s.version;
  }
  return s;
}

// runningVersion: the oldest version its targets run in the server's semver order (data/versions.ts, R15-fields), so the
// next change is what has not reached every target yet; '' when no target names one the server orders (then the next
// change is the newest against the one before it)
export const runningVersion = async (vs: readonly string[]): Promise<string> => (await newestFirst(vs).catch(() => [])).at(-1) ?? '';

// The service's revisions, newest first: the newest is tagged newest, the one the service reads as current running.
// At most 200: a picker never lists the whole universe of a long history (the history strip pages it instead).
export async function revisionsOf(svc: Svc): Promise<Rev[]> {
  const page = await cached(`chg:revs:${svc.key}`, () => api.fleetEntities({ kinds: ['revision'], service: svc.key, limit: 200 }));
  const revs = (page.entities ?? []).map((e) => ({ key: e.key, v: e.version || e.label }));
  // newest first in the server's semver order (a prerelease before its release); one it cannot order goes last
  const order = await newestFirst(revs.map((r) => r.v)).catch(() => [] as string[]), rank = (v: string) => { const i = order.indexOf(v); return i < 0 ? order.length : i; };
  const out = revs.sort((a, b) => rank(a.v) - rank(b.v));
  // W9 cold approver m6: a version that runs says where ("running in test"), so a version running only in test never reads
  // as if it ran everywhere beside one in prod
  const where = (v: string) => [...new Set((svc.running ?? []).filter((x) => x.v === v && x.env).map((x) => x.env))];
  return out.map((r, i) => { const envs = where(r.v); return { ...r, tag: envs.length ? `running in ${envs.join(', ')}` : r.v === svc.version || (svc.running ?? []).some((x) => x.v === r.v) ? 'running' : i === 0 ? 'newest' : undefined }; });
}

// One version of the versions list (unified audit round 1, U07, RC06), as the server's service.versionStates rows say it
// (pkg/facts: running, next, older or unpublished, and where it runs); views/changes/Versions.svelte draws them.
export type VerRow = { v: string; key: string; envs: string[]; state: 'running' | 'next' | 'older' | 'unpublished' };

// The pair a Changes page compares: the address's compare=a..b (versions), else what runs against the newest. A service
// with one revision has nothing to compare (null).
// askedPair: the pair an address names (compare=a..b), by version or key, else by the pair fleet-compare resolved its words
// to (latest, running:production, last-breaking, a digest), so every door may name a pair as the compare form does and the
// Changes tab opens on that pair (R13-28, RC94); null when either side names no revision, never another pair
export function askedPair(revs: Rev[], compare: string | null, served?: { a: string; b: string } | null): [Rev, Rev] | null {
  const find = (v: string) => revs.find((r) => r.v === v || r.key === v);
  const [a, b] = (compare ?? '').split('..');
  if (!a || !b) return null;
  const fa = find(a) ?? (served ? find(served.a) : undefined), fb = find(b) ?? (served ? find(served.b) : undefined);
  return fa && fb ? [fa, fb] : null;
}
export function pairOf(revs: Rev[], svc: Svc, compare: string | null, served?: { a: string; b: string } | null): [Rev, Rev] | null {
  const find = (v: string) => revs.find((r) => r.v === v);
  const asked = askedPair(revs, compare, served);
  if (asked) return asked;
  // the next change is the newest revision when it does not run yet; with the newest running there is none
  if (revs.length < 2 || (svc.version && revs[0].v === svc.version)) return null;
  const from = (svc.version && find(svc.version)) || revs[1];
  return [from, revs[0]];
}

const IMPACT_PAGE = 50;
export function impactPair(svc: Svc, from: Rev, to: Rev, offset = 0): Promise<ProductImpact> {
  return cached(`chg:imp:${from.key}..${to.key}:${offset}`, () =>
    api.fleetImpactByIdentity({ serviceKey: svc.key, fromRevisionKey: from.key, toRevisionKey: to.key, limit: IMPACT_PAGE, offset }));
}
// A proposal: contract content no fleet source names yet (a draft an agent or a person proposed), by its digest-pinned
// reference (oci://registry/repo@sha256:...). It is compared with the revision that runs, as a published one would be,
// and the answer names the version its contract declares (newRevision).
export function impactProposal(svc: Svc, from: Rev, ref: string, offset = 0): Promise<ProductImpact> {
  return cached(`chg:imp:${from.key}..${ref}:${offset}`, () =>
    api.fleetImpactByIdentity({ serviceKey: svc.key, fromRevisionKey: from.key, toRef: ref, limit: IMPACT_PAGE, offset }));
}
// The revision a proposal is compared with: the one the service runs, else the newest.
export const runningOf = (revs: Rev[], svc: Svc): Rev | null => revs.find((r) => r.v === svc.version) ?? revs[0] ?? null;
// What a Changes page asks instead of comparing two revisions: the service (or, with offering, every provider of a platform
// offering) becomes unavailable or is removed, or one revision of it regressed (a version or an artifact digest).
export type EventKind = 'unavailable' | 'removed' | 'regressed';
export const EVENTS: EventKind[] = ['unavailable', 'removed', 'regressed'];
export const eventOf = (q: URLSearchParams): EventKind | '' => (EVENTS as string[]).includes(q.get('event') ?? '') ? (q.get('event') as EventKind) : '';
export function impactEvent(svc: Svc, event: EventKind, o: { revision?: string; offering?: boolean } = {}, offset = 0): Promise<ProductImpact> {
  const subject = o.offering ? { offeringKey: svc.key } : { serviceKey: svc.key };
  return cached(`chg:imp:${event}:${o.offering ? 'o' : 's'}:${svc.key}:${o.revision ?? ''}:${offset}`, () => api.fleetImpactByIdentity({ ...subject, event, ...(o.revision ? { revision: o.revision } : {}), limit: IMPACT_PAGE, offset }));
}
// The platform offering an address names (#/changes?offering=<name>), as the offering list keys it; null when none does.
export async function resolveOffering(name: string): Promise<Svc | null> {
  const page = await cached(`chg:off:${name}`, () => api.fleetEntities({ kinds: ['offering'], text: name, limit: 50 })).catch(() => null);
  const e = (page?.entities ?? []).find((x) => x.label === name || x.key === name);
  return e ? { key: e.key, name: e.label || e.key, version: e.version || '', owner: e.owner || '' } : null;
}
export function impactExternal(ext: Svc, offset = 0): Promise<ProductImpact> {
  return cached(`chg:imp:ext:${ext.key}:${offset}`, () => api.fleetImpactByIdentity({ externalKey: ext.key, event: 'changed', limit: IMPACT_PAGE, offset }));
}

// The newest publishes the feed reads, for the Just landed strip; a feed that does not answer lands nothing.
export async function landed(): Promise<ReturnType<typeof landedOf>> {
  try {
    return landedOf(await cached<FeedAnswer>('chg:feed', () => api.fleetFeed({})));
  } catch {
    return [];
  }
}

// The consumers by verdict for the lanes and the sankey: incompatible, unknown and compatible, from the answer's tallies
// (the whole population, not the page). An event answer counts breaks as incompatible; may-degrade and attention count
// as unknown (never as compatible).
export type Tally = { inc: number; unk: number; ok: number };
export function tallyOf(imp: ProductImpact): Tally {
  // an outcome the served tally lists no row for counts no consumer
  const by = new Map((imp.consumers.byOutcome ?? []).map((b) => [b.key, b.count])), n = (k: string) => by.get(k) ?? 0;
  if (imp.event) return { inc: n('breaks'), unk: n('may-degrade') + n('attention') + n('unknown'), ok: 0 };
  return { inc: n('incompatible'), unk: n('unknown') + n('unclassified'), ok: n('compatible') };
}
// One consumer's lane: what the answer says about it, with unknown for anything it cannot affirm.
export function verdictOf(c: Consumer, event: boolean): 'inc' | 'unk' | 'ok' {
  // the lane is the server's (pkg/facts States consumer.effect, consumer.compatibilityVerdict, RC06)
  return (event ? toneOf('consumer.effect', c.effect) : toneOf('consumer.compatibilityVerdict', c.compatibilityVerdict)) as 'inc' | 'unk' | 'ok';
}

// The Check a change list: with nothing typed, the services this browser checked lately; with a name, the services whose
// name holds it (prefix matches first, shortest first); with name@version, that service's revisions starting with it.
export async function suggest(text: string): Promise<Suggestion[]> {
  const t = text.trim().toLowerCase();
  if (!t) return readRecent().slice(0, 8).map((r) => ({ name: r.label, key: r.key, why: 'recent' }));
  const [nm, ver] = t.split('@');
  if (!nm) return [];
  const page = await cached(`chg:sug:${nm}`, () => api.fleetEntities({ ...servicesQ('declared'), text: nm, limit: 50 }));
  const hit = rank((page.entities ?? []).map(svcOf), nm);
  if (ver != null && hit[0]) return (await revisionsOf(hit[0])).filter((r) => r.v.startsWith(ver)).slice(0, 8).map((r) => ({ name: hit[0].name, key: hit[0].key, ver: r.v, from: hit[0].version, why: r.tag || 'revision' }));
  return hit.map(sugOf);
}
const rank = (vs: Svc[], nm: string) => vs.filter((v) => v.name.toLowerCase().includes(nm))
  .sort((a, b) => (a.name.toLowerCase().startsWith(nm) ? 0 : 1) - (b.name.toLowerCase().startsWith(nm) ? 0 : 1) || a.name.length - b.name.length).slice(0, 8);
const sugOf = (v: Svc): Suggestion => ({ name: v.name, key: v.key, why: `${v.version || 'no version'} · ${v.owner || 'no owner'}` });
// The first page of declared services, read with the page, so a typed name lists matches at once while the server's answer for the text is on its way. A version (name@…) waits for the server.
// total: how many declared services there are in all, which the field states.
export const suggestPool = (): Promise<Svc[] & { total?: number }> => cached('chg:pool', () => api.fleetEntities({ ...servicesQ('declared'), limit: 200 })).then((p) => Object.assign((p.entities ?? []).map(svcOf), { total: p.total }));
export function suggestNow(pool: Svc[], text: string): Suggestion[] | null {
  const t = text.trim().toLowerCase();
  return !t || t.includes('@') ? null : rank(pool, t).map(sugOf);
}
export const remember = (s: Suggestion) => rememberRecent(s.key, s.name);

// The version history window and the compare of two revisions, as the contract page's history section reads them.
export function historyOf(svc: string, params: Omit<Parameters<typeof api.fleetHistory>[0], 'service'> = {}): Promise<HistoryWindow> {
  return cached(`chg:hist:${svc}:${JSON.stringify(params)}`, () => api.fleetHistory({ service: svc, ...params }));
}
export function compareOf(svc: string, a: string, b: string): Promise<RevisionCompare> {
  return cached(`chg:cmp:${svc}:${a}..${b}`, () => api.fleetCompare({ service: svc, a, b }));
}

// The history section's read for an address: the whole span first (its bins draw the strip and place the brushed
// window), then the window the address asks for. hw=a-b is a span of bins; fb keeps the not-compatible revisions, fs
// one signer, j jumps to a version, digest, signer or date, hc is the page cursor. The window defaults to everything.
// The whole span carries this browser's last visit, so the server can anchor "Since my last visit".
export type HistoryRead = { full: HistoryWindow; win: HistoryWindow; a: number; b: number };
export async function loadHistory(svc: string, query: URLSearchParams, visit: string = lastVisit): Promise<HistoryRead> {
  const full = await historyOf(svc, visit ? { lastVisit: visit } : {});
  const bins = full.bins ?? [];
  const n = bins.length;
  let [a, b] = (query.get('hw') || '').split('-').map(Number);
  if (!(b >= 0) || !n) { a = 0; b = Math.max(0, n - 1); }
  a = Math.max(0, Math.min(a, n - 1)); b = Math.max(a, Math.min(b, n - 1));
  const p: Omit<Parameters<typeof api.fleetHistory>[0], 'service'> = {};
  if (n && (a > 0 || b < n - 1)) { p.since = bins[a].start; p.until = bins[b].end; }
  if (query.get('fb') === '1') p.breaking = true;
  if (query.get('fs')) p.signer = query.get('fs')!;
  if (query.get('j')) p.jump = query.get('j')!;
  if (query.get('hc')) p.cursor = query.get('hc')!;
  const win = Object.keys(p).length ? await historyOf(svc, p) : full;
  return { full, win, a, b };
}
// The compare form's words as fleet-compare reads them: running in <environment>, latest, last breaking, first, a version.
export const compareToken = (x: string) => {
  const s = x.trim().toLowerCase();
  const run = /^running in (.+)$/.exec(s);
  return run ? `running:${run[1]}` : s === 'last breaking' ? 'last-breaking' : s === 'first version' ? 'first' : s;
};


// RC56 (audit r3 W37, B7): the one compare view and its links live in kit/doors.ts
export { COMPARE_VIEW, compareHref } from '../../kit/doors.ts';
