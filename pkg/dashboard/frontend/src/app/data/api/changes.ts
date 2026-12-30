// The changes area's data (#600, phase M6): Check a change, a service's or an external system's Changes, the version
// history and the compare of two revisions. Every answer comes from the generated SDK through the facade: fleet-entities
// resolves a name, the served service.versionStates is the one version list (B7), fleet-impact (POST) answers who a change reaches, fleet-history and fleet-compare
// answer the history and the compare. The recent services the picker offers stay in this browser (a UI preference).
import { newestFirst } from '../versions.ts';
import { servicesQ } from '../population.ts';
import { resolve as resolveEntity, detail } from './entity.ts';
import { api, isServiceDetail, type ProductImpact, type HistoryWindow, type RevisionCompare, type FeedAnswer } from '../../../lib/api.ts';
import { readRecent, rememberRecent, landedOf } from '../../../lib/changeCheck.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { toneOf, wordOf, is } from '../states.ts';
import { fact, factNow, type FactRow } from '../fact.svelte.ts';
import { versionOfRow } from '../factRows.ts';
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

// B7 (#706): a service's one version list is the served fact service.versionStates (pkg/facts versionStates), newest
// first, each version with its one state (running, next, older or unpublished), where it runs and the key of its newest
// revision ('' for an unpublished one, which no compare can name). This module is its only reader (versions.arch.test):
// the Versions list, the compare pickers, the default pair, the builder's run words and every approval link read it here.
export type VerRow = Rev & { envs: string[]; state: 'running' | 'next' | 'older' | 'unpublished' };
export const VERSIONS = 'service.versionStates';
export const verRowOf = (x: FactRow): VerRow => {
  const { v, state, envs, key } = versionOfRow(x);
  const st = state as VerRow['state'];
  // a picker's tag: where a running version runs, else the server's word for its state
  const tag = is('versionState.state', st, 'runs') && envs.length ? `runs in ${envs.join(', ')}` : wordOf('versionState.state', st);
  return { v, key, envs, state: st, ...(tag ? { tag } : {}) };
};
// versionFact: the list as a reactive answer, for a component (the builder's run words)
export const versionFact = (name: string) => fact(VERSIONS, { object: name });
// versionList: the list as a loader awaits it. At most 200 rows: a picker never lists a whole long history (the
// Versions list and the history strip page it instead). null: Pacto cannot tell them (a failed read), never none.
// ponytail: 200-row cap, as the revision picker had; page the pickers if a running version can sit beyond it
export async function versionList(name: string): Promise<VerRow[] | null> {
  const f = await factNow(VERSIONS, { object: name, rows: 200 });
  return f.state === 'known' ? f.rows.map(verRowOf) : null;
}
// the versions a compare can name: the published ones (the server's flag, each with its revision key)
export function comparable<R extends Rev & { state?: string }>(list: readonly R[]): R[];
export function comparable<R extends Rev & { state?: string }>(list: readonly R[] | null): R[] | null;
export function comparable<R extends Rev & { state?: string }>(list: readonly R[] | null): R[] | null { return list && list.filter((r) => r.key && (!r.state || is('versionState.state', r.state, 'published'))); }
// the next candidate of a list, as the server flags it
export const nextOf = <R extends Rev & { state?: string }>(list: readonly R[] | null): R | null => comparable(list)?.find((r) => !!r.state && is('versionState.state', r.state, 'next')) ?? null;

// fromOf: the side a change is compared from: the running version whose environments hold production (isProd, the
// server's predicate: data/states.ts prodEnv), else the oldest running one; with nothing running, the newest older one
export function fromOf(list: readonly VerRow[] | null, isProd: (env: string) => boolean): VerRow | null {
  if (!list) return null;
  const pub = comparable(list), runs = pub.filter((r) => is('versionState.state', r.state, 'runs'));
  return runs.find((r) => r.envs.some(isProd)) ?? runs.at(-1) ?? pub.find((r) => !is('versionState.state', r.state, 'next')) ?? null;
}
// defaultPair (B7): what the Changes tab opens on: running in production → the next candidate (the newest version that
// runs nowhere yet and is newer than what runs, a version waiting for approval included); null with no next candidate
export function defaultPair(list: readonly VerRow[] | null, isProd: (env: string) => boolean): [VerRow, VerRow] | null {
  const to = nextOf(list), from = fromOf(list, isProd);
  return to && from && from.key !== to.key ? [from, to] : null;
}

// askedPair: the pair an address names (compare=a..b), by version or key, else by the pair fleet-compare resolved its words
// to (latest, running:production, last-breaking, a digest), so every door may name a pair as the compare form does and the
// Changes tab opens on that pair (R13-28, RC94); null when either side names no revision, never another pair
export function askedPair<R extends Rev>(revs: readonly R[] | null, compare: string | null, served?: { a: string; b: string } | null): [R, R] | null {
  if (!revs) return null;
  const find = (v: string) => revs.find((r) => r.key && (r.v === v || r.key === v));
  const [a, b] = (compare ?? '').split('..');
  if (!a || !b) return null;
  const fa = find(a) ?? (served ? find(served.a) : undefined), fb = find(b) ?? (served ? find(served.b) : undefined);
  return fa && fb ? [fa, fb] : null;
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
// An unpublished contract (B7, #706 4.1): pacto.yaml text pasted or uploaded on the Changes tab, compared with the running
// revision as a published one would be, over that revision's other files; the answer names the version it declares
export function impactContract(svc: Svc, from: Rev, yaml: string, offset = 0): Promise<ProductImpact> {
  return cached(`chg:imp:${from.key}..yaml:${hashOf(yaml)}:${offset}`, () =>
    api.fleetImpactByIdentity({ serviceKey: svc.key, fromRevisionKey: from.key, toContract: yaml, limit: IMPACT_PAGE, offset }));
}
// The pasted contract of a service stays in this page's memory, never in the address or in storage: the tab's ?contract=1
// reads it back, so a shared link never carries a draft and nothing outlives the page
// ponytail: a reload forgets the paste (the tab then opens on its default pair); keep it in the draft store if that matters
const PASTED = new Map<string, string>();
export const pastedContract = (name: string): string => PASTED.get(name) ?? '';
export const pasteContract = (name: string, yaml: string) => { PASTED.set(name, yaml); };
// hashOf: a short cache key for a text (FNV-1a), never sent anywhere
const hashOf = (t: string) => { let h = 2166136261; for (let i = 0; i < t.length; i++) h = Math.imul(h ^ t.charCodeAt(i), 16777619); return (h >>> 0).toString(36); };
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
  // name@version lists that service's published versions; versions Pacto cannot tell list the service itself
  const vs = ver != null && hit[0] ? comparable(await versionList(hit[0].name)) : null;
  if (vs) return vs.filter((r) => r.v.startsWith(ver!)).slice(0, 8).map((r) => ({ name: hit[0].name, key: hit[0].key, ver: r.v, from: hit[0].version, why: r.tag || 'revision' }));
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
