// The facts client (unified audit round 12, lane facts, RC12 RC13): the ONE reader of every figure the dashboard shows.
// fact(key, scope) answers the server's fact (GET /api/facts, pkg/facts: one Go function per key, the same one
// `pacto fleet facts` and pacto_fleet_facts read) for the key in that scope: the rows it counts, their total, its unit
// and the scope, window and environment it was taken over. It takes no rows and no total: nothing in the client counts an
// API list for a figure (facts.arch.test.ts). state loading while the answer is on its way, unknown when Pacto cannot
// tell: neither carries a total (never 0). Reads of one tick and one scope go in one request.
// R12-01 (RC85, stale-while-revalidate): a snapshot change or a write (data/core.ts forget, the live poll, follow()) never
// empties the store. Every answer is marked stale and asked again under the new generation; fact() keeps returning the
// last value until the new one lands, and a refresh that fails keeps the last known value with stale: true, never known:
// false over a known answer. So person.may, the owner facts and every figure resolve once and stay resolved: only the very
// first read of a key is loading, which every guard words as loading (kit/acting.ts), never as a refusal or a 0.
// Only resetCore (a test starting over) empties it.
import { api, type FactsAnswer } from '../../lib/api.ts';
import { onClear } from './core.ts';
import { plural } from '../../lib/format.ts';
import { untrack } from 'svelte';
import type { REGISTRY } from './facts.registry.ts';
import { saysOf } from './facts.says.ts';

// RC13 RC60 (lane factunion): a fact is a discriminated union. Loading and unknown carry no total and no rows, so a reader
// that would draw either as 0 (`f?.total ?? 0`, `f.known ? f.total : 0`) does not compile (fact.typetest.ts): it narrows
// on state and words loading and unknown as such. stale: a refresh is on its way or failed over this known answer.
export type Wire = NonNullable<FactsAnswer['facts']>[number];
// says: the words the registry counts the key by (FactDef.says), which every figure and sentence of it says over its unit
type Head = Pick<Wire, 'key' | 'unit' | 'many' | 'scope' | 'asOf' | 'env' | 'window'> & { says?: readonly [string, string] };
export type FactLoading = { state: 'loading'; key: string };
export type FactUnknown = Head & { state: 'unknown'; failed?: boolean };
// FactRow (RC12): a fact's row is opaque to every page; only data/factRows.ts reads it (a split, slice or search of a
// row elsewhere does not compile)
declare const ROW: unique symbol;
export type FactRow = { readonly [ROW]: 'a fact row: read it with data/factRows.ts' };
export type FactKnown = Head & { state: 'known'; total: number; rows: FactRow[]; more: boolean; value?: number; stale?: boolean };
export type FactAnswered = FactUnknown | FactKnown;
export type Fact = FactLoading | FactAnswered;
// fromWire: the wire answer as the union: known false is unknown, whatever total it carries (the client's one adapter;
// a test hands a server answer through it)
export const fromWire = (w: Wire, failed = false): FactAnswered => {
  const says = saysOf(w.key);
  const head: Head = { key: w.key, unit: w.unit, many: w.many, scope: w.scope, asOf: w.asOf, env: w.env, window: w.window, ...(says ? { says } : {}) };
  return w.known ? { ...head, state: 'known', total: w.total, rows: (w.rows ?? []) as unknown as FactRow[], more: !!w.more, value: w.value } : { ...head, state: 'unknown', ...(failed ? { failed } : {}) };
};
// a fact's scope: Home's Showing teams (owner keys, comma-separated), a business domain, an environment, a cluster, the one object an
// object fact is about (a team's owner key, a domain, a cluster) and a metric's window
// offset and rows: one page of the answer's rows (kit/FactList), the total still counting them all
export type FactScope = { team?: string; domain?: string; env?: string; cluster?: string; object?: string; service?: string; configuration?: string; window?: FactWindow; offset?: number; rows?: number };
// RC32 (unified audit round 16, rule 6 scope is honoured): a fact whose population a page's Showing narrows (registry scope
// 'view') takes the page scope as a required input, so a read that omits it does not compile. PageScope is the page's Showing
// (data/api/home.ts homeScope(), the one page scope store's answer; every team on a page that does not scope) and may be
// narrowed further ({ ...homeScope(), env }); a read about one team, domain, cluster or service names it instead (an entity page).
// Nothing but kit/scope.ts factScopeOf() and EVERY_TEAM mint a PageScope (facts.registry.test.ts).
declare const SHOWN: unique symbol;
export type PageScope = FactScope & { readonly [SHOWN]: 'the page scope: data/api/home.ts homeScope()' };
export type ViewScope = PageScope | (FactScope & ({ team: string } | { domain: string } | { cluster: string } | { service: string }));
type ViewKey = { [K in keyof typeof REGISTRY]: (typeof REGISTRY)[K]['scope'] extends 'view' ? K : never }[keyof typeof REGISTRY];
// ScopeArg: the scope argument a read of keys K takes: required and the page's when any of them is a view key (a key the
// compiler cannot see, a string, is checked where it is named: kit/FactList, factsSettled's callers)
export type ScopeArg<K extends string> = [Extract<K, ViewKey>] extends [never] ? [scope?: FactScope] : [scope: ViewScope];
// AtOf: the same rule as a component's at prop (kit/FactList: a list of a view fact's rows is the page's rows)
export type AtOf<K extends string> = [Extract<K, ViewKey>] extends [never] ? { at?: FactScope } : { at: ViewScope };
// EVERY_TEAM: a view fact read over every team on purpose, whatever the page shows (a proposal built from every team's
// Stages, a fleet object's metric); kit/scope.ts re-exports it beside the page scope
export const EVERY_TEAM = {} as PageScope;
// a metric's window, or its n-th bucket (<window>/<n>, oldest first: a day of 7d, else a week; pkg/facts metricWindow)
type Win = '1d' | '7d' | '30d' | '90d' | 'month';
export type FactWindow = Win | `${Win}/${number}`;

const store: Record<string, FactAnswered> = $state({});
const asked = new Set<string>();
// fresh: the ids whose answer landed under the current generation; any other stored answer is stale and is being asked again
const fresh = new Set<string>();
let queue = new Map<string, { scope: FactScope; keys: Set<string> }>();
let flushing = false;
// gen: the snapshot generation an answer belongs to; an answer asked before the last clear is dropped, never kept
let gen = 0;
// waiting: the async readers (factNow) of an answer on its way, settled when it lands
const waiting = new Map<string, { key: string; scope: FactScope; ws: ((f: FactAnswered) => void)[] }>();
// landers: what runs once any answer lands outside Svelte's reactivity (kit/acting.ts decides its data-act controls again)
const landers = new Set<() => void>();
export const onLand = (f: () => void) => { landers.add(f); return () => { landers.delete(f); }; };
// a failed or unknown answer over a known one keeps the known one, marked stale (R12-01, R13-01): a refresh never turns a
// known fact unknown, whether the read failed or the server answered it could not tell this time (a session read mid-poll)
// movers (R14-20, RC34): what runs when a known answer lands with another total than the known one it replaces (the live
// poll's announcement of a move nobody on the page made)
const movers = new Set<(key: string, scope: FactScope, was: number, now: number) => void>();
export const onMoved = (f: (key: string, scope: FactScope, was: number, now: number) => void) => { movers.add(f); return () => { movers.delete(f); }; };
const scopeOfId = (id: string): FactScope => {
  const [team, domain, env, cluster, object, service, window, configuration, offset, rows] = JSON.parse(id.slice(id.indexOf('|') + 1)) as (string | number)[];
  return Object.fromEntries(Object.entries({ team, domain, env, cluster, object, service, window, configuration, offset, rows }).filter(([, v]) => v !== '' && v != null)) as FactScope;
};
// reader: who the answers are for. Every answer is the reader's (person.may, the To do, a team's figures), and the person
// is in no fact's id: a switch of person (pacto:identity, the browser demo's Switch person) starts a new reader, and an
// answer for the new one replacing the last one's is no move (R16: "19 things left your to-do" on switching to Val). An
// answer belongs to the reader it was asked for, so one asked before the switch and landing after it moves nothing either.
let reader = 0;
const readerOf = new Map<string, number>();
globalThis.addEventListener?.('pacto:identity', () => { reader++; });
// one population: a figure's answer (fact(k, s)) and its list's pages (fact(k, {...s, offset, rows}), kit/FactList) count the
// same rows, so they are one answer read at one moment. Each id remembers when it was asked (seq); an answer that lands
// newer than a sibling's known answer with another total asks that sibling again, so a heading and its list never draw two
// moments of the demo's clock ("Moving now 3" over 6 rows). A sibling asked again that way chases no further (one round,
// never a loop while the clock keeps moving).
let seq = 0;
const askedAt = new Map<string, number>();
const chased = new Set<string>();
const popOf = (id: string) => id.replace(/,("[^"]*"|-?\d+),("[^"]*"|-?\d+)\]$/, ',"",""]');
const pops = new Map<string, Set<string>>();
// landedAt (rule 5, the slow-read toast): the ask an id's stored answer came from. An answer asked BEFORE the one already
// stored is an older moment of the clock landing late (a slow read overtaken by its refresh): it replaces nothing and moves
// nothing, so the To do never says "1 new thing" for a read that is already out of date.
const landedAt = new Map<string, number>();
const land = (id: string, f: FactAnswered, seat = reader, at = askedAt.get(id) ?? 0) => {
  if (at < (landedAt.get(id) ?? 0)) return;
  landedAt.set(id, at);
  const was = store[id];
  store[id] = f.state !== 'known' && was?.state === 'known' ? { ...was, stale: true } : f; fresh.add(id);
  if (was?.state === 'known' && f.state === 'known' && was.total !== f.total && readerOf.get(id) === seat) for (const m of movers) m(f.key, scopeOfId(id), was.total, f.total);
  readerOf.set(id, seat);
  const pop = popOf(id), sibs = pops.get(pop) ?? pops.set(pop, new Set()).get(pop)!; sibs.add(id);
  if (f.state === 'known' && !chased.delete(id)) for (const s of sibs) {
    const o = store[s];
    if (s === id || o?.state !== 'known' || o.total === f.total || (askedAt.get(s) ?? 0) > (askedAt.get(id) ?? 0) || !fresh.has(s)) continue;
    chased.add(s); fresh.delete(s); asked.delete(s); read(o.key, scopeOfId(s));
  }
  for (const w of waiting.get(id)?.ws ?? []) w(f); waiting.delete(id); for (const l of landers) l();
};

const scopeId = (s: FactScope) => JSON.stringify([s.team ?? '', s.domain ?? '', s.env ?? '', s.cluster ?? '', s.object ?? '', s.service ?? '', s.window ?? '', s.configuration ?? '', s.offset ?? '', s.rows ?? '']);
const idOf = (key: string, s: FactScope) => `${key}|${scopeId(s)}`;

// epoch: a clear every reader depends on, so a fact asked before the clear and dropped with it is asked again
const clears = $state({ epoch: 0 });
// untracked: a clear an effect asks for (a publish that forgets the cache) never makes that effect read the store it refreshes.
// soft (every snapshot change and write): every answer goes stale and is asked again when read; hard (resetCore): emptied
// ponytail: the store keeps one answer per key and scope ever read, no eviction; bounded by the keys and scopes the pages ask
// moved (core.ts): a host's move asks again only what has answered; a fact still being asked keeps its request and lands
onClear((hard, moved) => untrack(() => { if (moved) { for (const id of fresh) asked.delete(id); fresh.clear(); clears.epoch++; return; } gen++; asked.clear(); fresh.clear(); chased.clear(); queue = new Map(); queueMicrotask(() => { for (const w of waiting.values()) read(w.key, w.scope); }); if (hard) { for (const k of Object.keys(store)) delete store[k]; pops.clear(); } clears.epoch++; }));

// dropFacts: a test serving a new server (facts.testkit serveFacts) empties the answers of the old one, so a key it
// leaves unknown reads unknown rather than the last server's known value (the app never calls it: it keeps its answers)
export function dropFacts() { for (const k of Object.keys(store)) delete store[k]; }

function flush() {
  flushing = false;
  const q = queue;
  queue = new Map();
  for (const { scope, keys } of q.values()) ask([...keys], scope, gen);
}
// inflight: the fact reads on their way. The behavioural detector (e2e-functional/fact-divergence.mjs) reads two hooks, over
// every copy of this module the page loaded (the story chunk carries its own): __pactoFactsBusy, true while a read is on its
// way or queued, so "settled" means every figure asked has its answer; and __pactoFactsAnswers, the answers the page holds
// (key, the scope the server took it over, state and total), the served facts every surface is held to at the moment the
// page read them (the demo's clock moves time-windowed facts between two reads)
let inflight = 0;
// factsBusy: a read is queued or on its way in this copy of the client (facts.testkit's factsIdle waits on it)
export const factsBusy = () => inflight > 0 || queue.size > 0;
{ type Answer = { key: string; scope: unknown; state: string; total?: number; rows?: readonly unknown[] };
  type Said = { key: string; scope: unknown; total: number; text: string };
  const g = globalThis as { __pactoFactsHooks?: Set<{ busy: () => boolean; answers: () => Answer[]; said: () => Said[] }>; __pactoFactsBusy?: () => boolean; __pactoFactsAnswers?: () => Answer[]; __pactoFactsSaid?: () => Said[] };
  (g.__pactoFactsHooks ??= new Set()).add({ busy: factsBusy, answers: () => Object.values(store).map((f) => ({ key: f.key, scope: f.scope ?? {}, state: f.state, total: f.state === 'known' ? f.total : undefined, rows: f.state === 'known' ? f.rows.slice(0, 1) : undefined })), said: () => [...saids.values()] });
  g.__pactoFactsBusy = () => [...g.__pactoFactsHooks!].some((h) => h.busy());
  g.__pactoFactsAnswers = () => [...g.__pactoFactsHooks!].flatMap((h) => h.answers());
  g.__pactoFactsSaid = () => [...g.__pactoFactsHooks!].flatMap((h) => h.said()); }
// asked: the scope a read was asked over, without its page (offset and rows), which an unknown answer names as its own: a
// figure Pacto cannot tell over a team is that team's unknown, never an unscoped one (rule 6 reads data-fact-at)
const askedOver = (s: FactScope): Wire['scope'] => { const { offset: _o, rows: _r, ...rest } = s; return rest as Wire['scope']; };
const failed = (k: string, s: FactScope): FactUnknown => ({ key: k, state: 'unknown', failed: true, unit: '', scope: askedOver(s), asOf: '' });
const answered = (f: Wire, s: FactScope): FactAnswered => fromWire({ ...f, scope: Object.values(f.scope ?? {}).some(Boolean) ? f.scope : askedOver(s) });
// ask reads ks in one request. A refused batch (one key that takes no field of this scope answers 422 for all of them)
// is asked again key by key, so one key's refusal leaves only that key unknown, never every figure it was batched with
function ask(ks: string[], scope: FactScope, g: number, seat = reader) {
  inflight++;
  // the moment each key was asked, so an answer that lands after a newer one replaces nothing (land's order guard)
  const at = new Map(ks.map((k) => [k, askedAt.get(idOf(k, scope)) ?? 0]));
  // a read that throws (a test's mock that lacks it) is a failed read: unknown, never 0
  Promise.resolve().then(() => api.facts({ keys: ks.join(','), ...scope })).finally(() => { inflight--; }).then(
    // a key the answer leaves out is unknown, never left waiting (a reader that awaits it settles)
    (a) => { if (g !== gen) return; const got = new Set<string>(); for (const f of a?.facts ?? []) { got.add(f.key); land(idOf(f.key, scope), answered(f, scope), seat, at.get(f.key)); } for (const k of ks) if (!got.has(k)) land(idOf(k, scope), failed(k, scope), seat, at.get(k)); },
    () => { if (g !== gen) return; if (ks.length > 1) for (const k of ks) ask([k], scope, g, seat); else land(idOf(ks[0], scope), failed(ks[0], scope), seat, at.get(ks[0])); },
  );
}

// fact: key's figure in scope, with the server's default page of the rows it counts (more says a drill has more to page;
// total counts every one). It takes no rows argument: one key and scope is one answer on every surface.
export function fact<K extends string>(key: K, ...[scope = {}]: ScopeArg<K>): Fact { return read(key, scope); }
function read(key: string, scope: FactScope): Fact {
  void clears.epoch;
  const id = idOf(key, scope);
  const f = store[id];
  if (f && fresh.has(id)) return f;
  if (!asked.has(id)) {
    asked.add(id); askedAt.set(id, ++seq);
    const sid = scopeId(scope);
    const b = queue.get(sid) ?? { scope, keys: new Set<string>() };
    b.keys.add(key);
    queue.set(sid, b);
    if (!flushing) { flushing = true; queueMicrotask(flush); }
  }
  // the last answer while the new one is asked (stale-while-revalidate); loading only before the key's first answer
  return f ?? { state: 'loading', key };
}

// factsSettled: whether keys of one scope (a sum and its parts: Decide + Fix + Review = To do) are drawn from one answer.
// A key another surface keeps fresh (the badge's To do) and keys read again only when their page comes back would otherwise
// draw a total and parts of two moments: when one of them is not fresh and none is on its way, every one is asked again in
// one request, and the answer is not settled until it lands
export function factsSettled<K extends string>(keys: readonly K[], ...[scope = {}]: ScopeArg<K>): boolean {
  void clears.epoch;
  const ids = keys.map((k) => idOf(k, scope));
  for (const id of ids) void store[id];
  if (ids.every((id) => store[id] && fresh.has(id))) return true;
  if (!ids.some((id) => asked.has(id) && !fresh.has(id))) for (const id of ids) { asked.delete(id); fresh.delete(id); }
  for (const k of keys) read(k, scope);
  return false;
}

// factNow: fact(key, scope) for a reader that awaits it (a section's tiles, a page's loader): the same store, the same
// request batch and the same snapshot cache, settled when the answer lands
export function factNow<K extends string>(key: K, ...[scope = {}]: ScopeArg<K>): Promise<FactAnswered> {
  const id = idOf(key, scope);
  // an awaiting reader (a loader that decides once) waits for the answer of this generation, never a stale one
  const f = untrack(() => read(key, scope));
  if (f.state !== 'loading' && fresh.has(id)) return Promise.resolve(f);
  return new Promise((ok) => { const w = waiting.get(id) ?? { key, scope, ws: [] }; w.ws.push(ok); waiting.set(id, w); });
}

// refreshFacts: ask again for every fact whose key starts with prefix (a To do after the reader acted on one of its items):
// the answer stays drawn until the new one lands, so the figure never blinks to …
export function refreshFacts(prefix: string) {
  for (const id of [...asked]) {
    if (!id.startsWith(prefix)) continue;
    asked.delete(id);
    fresh.delete(id);
    read(id.slice(0, id.indexOf('|')), scopeOfId(id));
  }
}

// factSaid: a fact in words by its unit ("3 services"), "unknown" when Pacto cannot tell, "…" while it is read
// one: the word a sentence counts the rows by when the fact's unit reads wrong there ("6 services call it", never "6 callers call it")
// R16: a fact said in words carries its key the way a FactFig does, through the one sentence helper: every known fact said is
// noted (key, the scope the server took it over, total, the words), the latest words per key and scope, and the behavioural
// detector reads the notes (__pactoFactsSaid) and holds the words it finds on the page to that fact like any figure.
// ponytail: one note per key, scope and wording ever said, bounded like the store by the keys and scopes the pages ask
// The notes are the words the page on screen says: moving to another address forgets them all and bumps sayGen, which every
// factSaid read depends on, so each sentence still drawn says itself again and a sentence of a page the reader left (or of
// a scope the address no longer shows) is never noted as said here.
const saids = new Map<string, { key: string; scope: Wire['scope']; total: number; text: string }>();
let sayGen = $state(0);
if (typeof window !== 'undefined') window.addEventListener('hashchange', () => { saids.clear(); sayGen++; });
export const factSaid = (f: Fact, many?: string, one?: string): string => {
  void sayGen;
  if (f.state !== 'known') return f.state === 'loading' ? '…' : 'unknown';
  // a key the registry counts by its own words (says) is said in them, whatever word the sentence asked for
  const text = f.says ? plural(f.total, ...f.says) : plural(f.total, one ?? f.unit, many ?? f.many), at = `${f.key}|${JSON.stringify(f.scope ?? {})}`;
  for (const [k, v] of saids) if (k.startsWith(at + '|') && v.total !== f.total) saids.delete(k);
  saids.set(`${at}|${text}`, { key: f.key, scope: f.scope ?? {}, total: f.total, text });
  return text;
};
// factMore: how many rows of a known fact a list folded after shown leaves under Show more (a fact read or unknown has no
// rows to fold: the caller words it as such)
export const factMore = (f: FactKnown, shown: number): number => Math.max(0, f.total - shown);
