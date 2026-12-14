// The catalog's data (#600, phase M7): the OFFERINGS and GOLDEN, read from the generated SDK. Offerings are
// fleet-entities kinds=offering (their shape from the consumable providers' closed parameters, the inferred ones from
// declaration=inferred); golden paths are fleet-entities template=only (the inferred ones a catalog holds come with the
// same answer). A golden path's detail is fleet-entity-detail. Nothing is seeded: what the API does not answer stays
// absent, and the page says so.
import { readCost, type Cost } from './ops.ts';
import { readAuditAbout } from './audit.ts';
import { api, type AuditPage, type OfferingEntityDetail, type ProductEntityList, type ProductEntityRef, type ProvidersResult, type RevisionEntityDetail, type ServiceEntityDetail } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached, kept } from '../core.ts';
import type { CodeFile, CodeSpec } from '../../ui.svelte.ts';
import { srcKind, complianceTone, fmt, andList } from '../../kit/kit.ts';
import { PLATFORM } from '../../../lib/session.svelte.ts';
import type { JsonSchema, Refusal } from '../../kit/SchemaForm.svelte';
import type { Iface } from './canonical.ts';

type Param = components['schemas']['Fleet.OfferingParameter'];
// p is the schema field the parameter comes from (bounds, pattern, tier, sensitive); an inferred offering's classes have none
export type Tune = { k: string; kind: 'enum' | 'range' | 'any'; vals?: string[]; range?: [number, number]; def?: string; type?: string; p?: Param };
export type Off = {
  n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; src: string; xrd: boolean;
  // an inferred offering's producer and summary, as the fleet read them
  producer?: string; summary?: string;
  // a declared offering's owner team (Edit starts from it and its summary); owners: each team its providers claim when
  // they disagree, and owner is then absent (the fleet's 'N owners claim it' label is no team)
  owner?: string; owners?: string[];
  fixed: string[]; tune: Tune[]; life: string; consumers: number; hidden: number; requestable: boolean; ref?: string;
  // the catalogs its providers' current revisions were imported from
  from?: string[];
  // what a service adds to its contract to consume it, as the server writes it
  snippet?: { yaml: string; ref: string; digest: string; entries?: components['schemas']['Fleet.ConsumeEntries'] };
  // its own pacto.yaml, as its provider's current revision publishes it (read with its detail, for Code)
  decl?: { text: string; digest?: string };
  // the services that use it, each in its state, as the card's squares draw them (a preview: at most USERS_SHOWN)
  cs?: { n: string; st: string }[];
  // the environment labels where it is available, from its detail; undefined when Pacto did not read it. envsPartial:
  // some environment's state is unknown, so a label missing from envs is unknown, never unavailable
  envs?: string[]; envsPartial?: boolean;
  // the canonical interface it implements, and that interface's category and family (the catalog's groups and filters)
  iface?: string; cat?: string; fam?: string;
  _muted?: boolean;
};
export type Gp = { n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; sig: string; created: number; url?: string; acceptable?: boolean; _muted?: boolean };
export type Catalog = {
  offerings: Off[]; offTotal: number; inferredOff: number;
  golden: Gp[]; gpTotal: number;
  // the canonical interfaces, null when Pacto could not read them (unknown, never none)
  ifaces?: Iface[] | null;
  asOf: string; partial: boolean; limits: string[];
};

// ponytail: one page of 100 per list; the page says how many more there are, a paged catalog when a fleet needs it
export const LIMIT = 100;
export const USERS_SHOWN = 48;

// The services that use an offering, once each, in their state: its detail's consumer preview, read again now. Not
// read: undefined.
export async function usersOf(key: string): Promise<{ n: string; st: string }[] | undefined> {
  return (await readFacts(key))?.cs;
}
// What an offering's detail says beyond the list: its users and the environments where it is available (its
// availability by environment label, available or degraded). Not read: null, so both stay unknown.
// total: how many services use it, as its page counts them, so the card and the page say the same Used by
export type Facts = { cs: { n: string; st: string }[]; envs: string[]; envsPartial: boolean; total: number; hidden: number };
const readFacts = (key: string): Promise<Facts | null> => Promise.resolve().then(() => api.fleetEntityDetail('offering', key)).then(factsFrom, () => null);
// The facts of some offerings by key, each read once per snapshot: a page asks only for the cards it draws (the catalog
// list carries none, so a catalog of hundreds never costs a detail read per offering).
export async function factsOf(keys: readonly string[]): Promise<Map<string, Facts | null>> {
  return new Map(await Promise.all(keys.map(async (k) => [k, await cached(`offerings:facts:${k}`, () => readFacts(k))] as const)));
}
// An offering with its facts: its users only when it has some, so a card draws no squares for an unread preview.
export const withFacts = (o: Off, f: Facts | null | undefined): Off => (f ? { ...o, consumers: f.total, hidden: f.hidden, cs: f.total ? f.cs : undefined, envs: f.envs, envsPartial: f.envsPartial } : o);
function factsFrom(d: Awaited<ReturnType<typeof api.fleetEntityDetail>>): Facts | null {
  if (d?.entity.kind !== 'offering') return null;
  const o = (d as OfferingEntityDetail).offering;
  const seen = new Map<string, string>();
  for (const u of o.consumers?.items ?? []) if (!seen.has(u.consumer.label)) seen.set(u.consumer.label, complianceTone(u.consumer.status));
  const by = o.availability?.byEnvironment ?? [];
  const envs = by.filter((e) => e.environment && (e.state === 'available' || e.state === 'degraded')).map((e) => e.environment);
  const envsPartial = by.some((e) => !e.environment || e.state === 'unknown' || e.partial || e.targetsHidden);
  // one count, read after the fold: a whole list counts the services it names, once each (the server's total can lag a
  // request just made); a paged list keeps the server's total
  const items = o.consumers?.items ?? [], total = o.consumers?.total;
  return { cs: [...seen].slice(0, USERS_SHOWN).map(([n, st]) => ({ n, st })), envs, envsPartial, total: total == null || items.length >= total ? seen.size : total, hidden: (d as OfferingEntityDetail).offering.hiddenConsumers ?? 0 };
}

// The shape of an offering: every field of its providers' closed configuration schemas is a parameter a consumer may
// set, with its values or range (contract tier: once for every environment; tunable: per environment). The API names no
// part the platform fixes beyond the schema, so fixed stays empty: the figure never claims one.
export function shapeOf(ps: readonly Param[] | null | undefined): { fixed: string[]; tune: Tune[] } {
  const tune: Tune[] = [];
  for (const p of ps ?? []) {
    const def = p.default == null ? undefined : String(p.default);
    const lo = p.minimum ?? p.exclusiveMinimum, hi = p.maximum ?? p.exclusiveMaximum;
    if (p.enum?.length) tune.push({ k: p.path, kind: 'enum', vals: [...new Set(p.enum.map(String))], def, p });
    else if (p.type === 'boolean') tune.push({ k: p.path, kind: 'enum', vals: ['true', 'false'], def, p });
    else if (lo != null && hi != null && hi > lo) tune.push({ k: p.path, kind: 'range', range: [lo, hi], def, p });
    else tune.push({ k: p.path, kind: 'any', type: p.type || 'any value', def, p });
  }
  return { fixed: [], tune };
}

// A parameter a team may not set from the request form, and why: a sensitive (writeOnly) field's value comes from a
// secret the platform supplies, so the form never sets or shows it.
export const lockedWhy = (t: Tune) => (t.p?.sensitive ? 'sensitive: its value comes from a secret the platform supplies, never from the request' : '');

// An offering's parameters as the input_schema SchemaForm draws (#600, M10b): every field of its providers' closed
// configuration schemas by dotted path, with its type, values, bounds, default, tier and writeOnly as the API reads them.
// The form judges nothing from it: POST /api/block/check does.
export function inputSchemaOf(tune: readonly Tune[]): JsonSchema {
  const root: JsonSchema = { type: 'object', additionalProperties: false, properties: {} };
  for (const t of tune) {
    const ks = t.k.split('.'); let m = root;
    for (const k of ks.slice(0, -1)) m = (m.properties![k] ??= { type: 'object', additionalProperties: false, properties: {} });
    const p = t.p, leaf: JsonSchema = {
      type: p?.type || (t.kind === 'range' ? 'number' : 'string'),
      ...(t.vals && p?.type !== 'boolean' ? { enum: t.vals } : {}),
      ...(p?.minimum != null ? { minimum: p.minimum } : {}), ...(p?.maximum != null ? { maximum: p.maximum } : {}),
      ...(p?.exclusiveMinimum != null ? { exclusiveMinimum: p.exclusiveMinimum } : {}), ...(p?.exclusiveMaximum != null ? { exclusiveMaximum: p.exclusiveMaximum } : {}),
      ...(t.def != null ? { default: t.def } : {}), ...(p?.sensitive ? { writeOnly: true } : {}), ...(p?.tier === 'tunable' || !p ? { 'x-pacto-tier': 'tunable' } : {}),
      ...(p?.description ? { description: p.description } : {}), ...(p?.example != null ? { examples: [p.example] } : {}), ...(p?.format ? { format: p.format } : {}),
      ...(p?.pattern ? { pattern: p.pattern } : {}), ...(p?.minLength != null ? { minLength: p.minLength } : {}), ...(p?.maxLength != null ? { maxLength: p.maxLength } : {}),
    };
    m.properties![ks.at(-1)!] = leaf;
    if (p?.required) (m.required ??= []).push(ks.at(-1)!);
  }
  return root;
}

// The configurations a request sets values on, each with the pinned reference POST /api/block/check judges them against
// and the parameters that belong to it; one with no pinned reference cannot be checked here.
export function configsOf(o: Pick<Off, 'tune' | 'snippet'>): { name: string; ref: string; tune: Tune[] }[] {
  const cfgs = o.snippet?.entries?.configurations ?? [];
  if (cfgs.length <= 1) return [{ name: cfgs[0]?.name ?? '', ref: cfgs[0]?.ref ?? '', tune: o.tune }];
  return cfgs.map((c) => ({ name: c.name, ref: c.ref ?? '', tune: o.tune.filter((t) => !t.p?.configuration || t.p.configuration === c.configuration) }));
}

// What POST /api/block/check answers for values set once on the block ref pins, and per environment when given.
export const checkValues = (ref: string, values: Record<string, unknown>, environments?: Record<string, Record<string, unknown>>): Promise<Refusal[]> =>
  api.blockCheck({ ref, values, ...(environments ? { environments } : {}) }).then((c) => (c.refusals ?? []).map((r) => ({ code: r.code, path: r.path, message: r.message })));

// The contract change a request makes, previewed from the server's snippet: its text up to the configurations block, then
// each configuration entry with the server's values skeleton and the chosen values set at their paths. Pacto writes
// nothing from it; the block plan (510-S10) is what checks and publishes a request.
// ponytail: scalar values only (the request form sets scalars); a list or object parameter keeps the server's skeleton.
// envs: the environments that get their own values, each written to the values file its environments[] entry names,
// keyed by configuration name as that file is; one the contract does not declare yet (added) gets its environments[] entry.
export type EnvValues = { name: string; file: string; added?: boolean; values: Record<string, Record<string, unknown>> };

// The request as the change to a service's contract (#600 M16 phase 10): pacto_edit's arguments a published service's
// next version takes (block.ServiceEditPaths), the same the server's snippet would write. A service that already uses the
// offering keeps its dependency and gets its configurations again with the new values (Changing settings); each
// environment picked that the contract does not declare yet is added with its values file, and each environment's own
// values go to it.
export type RequestEdit = Record<string, unknown>;
export function requestEdit(o: Pick<Off, 'tune' | 'snippet'>, vals: Record<string, string>, envs: EnvValues[] = [], already = false): RequestEdit {
  const e = o.snippet?.entries;
  const out: RequestEdit = {};
  const dep = e?.dependency;
  if (!already && dep) out.add_dependencies = [{ name: dep.name, ...(dep.ref ? { ref: dep.ref } : {}), required: dep.required ?? true, ...(dep.compatibility ? { compatibility: dep.compatibility } : {}) }];
  const cfgs = e?.configurations ?? [];
  if (cfgs.length) {
    if (already) out.remove_configuration_refs = cfgs.map((c) => c.name);
    out.add_configuration_refs = cfgs.map((c) => { const values = valuesFor(o, c, vals, cfgs.length > 1); return { name: c.name, ref: c.ref, required: !!c.required, ...(c.configuration ? { configuration: c.configuration } : {}), ...(Object.keys(values).length ? { values } : {}) }; });
  }
  const added = envs.filter((x) => x.added && Object.keys(x.values).length);
  if (added.length) out.add_environments = added.map((x) => ({ name: x.name, file: x.file }));
  const set = envs.flatMap((x) => Object.entries(x.values).filter(([, v]) => Object.keys(v).length).map(([configuration, values]) => ({ environment: x.name, configuration, values })));
  if (set.length) out.set_environment_values = set;
  return out;
}
// The values one configuration of the snippet takes: its proposed values, then each tunable value the request sets
// (a sensitive one never: its value comes from a secret the platform supplies)
type CfgEntry = components['schemas']['Fleet.ConsumeConfiguration'];
function valuesFor(o: Pick<Off, 'tune'>, c: CfgEntry, vals: Record<string, string>, many: boolean): Record<string, unknown> {
  const values: Record<string, unknown> = JSON.parse(JSON.stringify(c.values ?? {}));
  const scalar = (t: Tune, v: string): unknown => (t.p?.type === 'boolean' ? v === 'true' : t.p?.type === 'integer' || t.p?.type === 'number' || t.kind === 'range' ? Number(v) : v);
  for (const t of o.tune) {
    if (lockedWhy(t) || (many && t.p?.configuration && t.p.configuration !== c.configuration)) continue;
    const v = (vals[t.k] ?? t.def ?? '').trim(); if (!v) continue;
    const ks = t.k.split('.'); let m = values;
    for (const k of ks.slice(0, -1)) m = (m[k] && typeof m[k] === 'object' ? m[k] : (m[k] = {})) as Record<string, unknown>;
    m[ks.at(-1)!] = scalar(t, v);
  }
  return values;
}
// The request in one plain sentence, as Review and publish lists it: who gets what, with which values, where
export function requestSentence(svc: string, o: Pick<Off, 'n' | 'v' | 'tune' | 'snippet'>, vals: Record<string, string>, envs: string[], already: boolean): string {
  // a value the contract fixes reads only when the request changes it
  const set = o.tune.flatMap((t) => { const v = (vals[t.k] ?? t.def ?? '').trim(); return !v || lockedWhy(t) || (t.p && t.p.tier !== 'tunable' && v === String(t.def ?? '')) ? [] : [`${t.k} ${v}`]; });
  const where = envs.length ? `in ${envs.join(' and ')}` : 'wherever it runs';
  const accepts = o.snippet?.entries?.dependency?.compatibility;
  return already
    ? `${svc} keeps ${o.n} and changes its settings${set.length ? ` to ${set.join(', ')}` : ''}, ${where}`
    : `${svc} will get ${o.n}${o.v ? ` ${o.v}` : ''}${set.length ? `, ${set.join(', ')}` : ''}, ${where}${accepts ? `; accepts ${accepts}` : ''}`;
}

// A request's result (#600 M16 phase 10) has its own address: the service and the offering it asked for, with the
// reference the request wrote and whether it waits as a draft, so a reload or a shared link still shows it.
// settings: the service used the offering already, so the request changes its settings
export function requestResultHref(svc: string, offering: string, ref = '', draft = false, settings = false): string {
  const q = new URLSearchParams({ ...(ref ? { ref } : {}), ...(draft ? { draft: '1' } : {}), ...(settings ? { settings: '1' } : {}) });
  return `#/offerings/requests/${encodeURIComponent(`${svc}.${offering}`)}${q.size ? `?${q}` : ''}`;
}
// What the fleet says of one service's use of an offering: whether it uses it, and what its provider reports in each
// environment (phase, the resource's name and the Secret its keys are in). null: Pacto could not read it.
type Prov = NonNullable<NonNullable<OfferingEntityDetail['offering']['consumers']['items']>[number]['provisioning']>[number];
// owner: who owns the offering in words, 'team platform' or 'teams platform and data' (teamOf)
export type RequestStatus = { uses: boolean; provisioning: Prov[]; owner: string };
// Who runs an offering in words: 'team data', 'teams platform and data' when its providers disagree, else team platform.
export const teamOf = (o: Pick<Off, 'owner' | 'owners'>) => (o.owners?.length ? `teams ${andList(o.owners)}` : `team ${o.owner || PLATFORM}`);
export async function requestStatus(name: string, svc: string): Promise<RequestStatus | null> {
  const o = await offering(name).catch(() => null);
  if (!o) return null;
  const d = await Promise.resolve().then(() => api.fleetEntityDetail('offering', o.key)).catch(() => null);
  if (d?.entity.kind !== 'offering') return null;
  const use = ((d as OfferingEntityDetail).offering.consumers?.items ?? []).filter((u) => u.consumer.label === svc);
  return { uses: use.length > 0, provisioning: use.flatMap((u) => u.provisioning ?? []), owner: teamOf(o) };
}
// The four states a request shows, and the one it is at: Requested, Approved (published, or the service already reads it),
// Creating (until its provider reports Ready) and Ready. A draft stays at Requested until a person approves it.
export const REQUEST_STATES = ['Requested', 'Approved', 'Creating', 'Ready'] as const;
export function requestAt(draft: boolean, published: boolean, st: RequestStatus | null): number {
  if (st?.provisioning.some((p) => p.phase === 'Ready')) return 3;
  if (draft && !st?.uses) return 0;
  return published || st?.uses ? 2 : 0;
}

// The services a person may request an offering for, as they type: their own teams' first, then any other declared
// service they may change, prefix matches before the rest. A failed read of their own is only a shorter list.
export type SvcChoice = { n: string; team: string; mine: boolean };
// total: how many services match in all, so a field that lists the first ones says how many it holds back.
export async function serviceChoices(text: string): Promise<SvcChoice[] & { total?: number; mineTotal?: number }> {
  const q = { kinds: ['service' as const], declaration: 'declared' as const, template: 'exclude' as const, text: text.trim() || undefined, limit: 20 };
  // yours: the services of your teams. A server that cannot narrow to them answers the whole fleet (meta.scope says so):
  // then none is marked yours, rather than every service
  const [me0, all] = await Promise.all([api.fleetEntities({ ...q, viewScope: 'teams' }).catch(() => null), api.fleetEntities({ ...q, viewScope: 'fleet' })]);
  const me = me0?.meta?.scope?.scope === 'teams' ? me0 : null;
  const t = text.trim().toLowerCase(), seen = new Set<string>(), out: SvcChoice[] = [];
  for (const [l, mine] of [[me, true], [all, false]] as const) for (const r of l?.entities ?? []) if (!seen.has(r.label)) { seen.add(r.label); out.push({ n: r.label, team: r.owner ?? '', mine }); }
  const rank = (c: SvcChoice) => (c.mine ? 0 : 2) + (c.n.toLowerCase().startsWith(t) ? 0 : 1);
  return Object.assign(out.sort((a, b) => rank(a) - rank(b) || a.n.localeCompare(b.n)), { total: all.total, mineTotal: me?.total });
}

// The signature of a golden path in its words: only a verified one is signed; anything else is not fine.
export const sigOf = (s?: string) => (s === 'verified' ? 'signed' : s === 'unsigned' ? 'unsigned' : 'signature Unknown');

export function offOf(r: ProductEntityRef, c?: ProductEntityRef): Off {
  const p = c?.consumable?.providers?.[0];
  const { fixed, tune } = shapeOf(p?.parameters);
  // a provider's service is left off the consumable list's wire (its budget): the consume snippet's ref names its repository
  const by = (c?.consumable?.providers ?? []).map((x) => (x.snippet?.ref ?? '').replace(/^oci:\/\//, '').split(/[@:]/)[0].split('/').pop() ?? '').filter(Boolean);
  return {
    n: r.label, key: r.key, v: p?.version ?? r.version ?? '', prov: 'declared', pub: p?.publisher || (r.ownerClaims?.length ? '' : r.owner) || '',
    src: by.length ? `provided by ${by.join(', ')}` : r.summary || '', xrd: false, fixed, tune,
    life: r.lifecycle ?? 'unknown', consumers: r.consumers ?? 0, hidden: r.hiddenConsumers ?? 0, requestable: !!p,
    snippet: p?.snippet.yaml ? { yaml: p.snippet.yaml, ref: p.snippet.ref, digest: p.digest } : undefined, from: r.importedFrom ?? undefined,
    summary: r.summary || undefined, owner: (!r.ownerClaims?.length && r.owner) || undefined, owners: r.ownerClaims?.length ? r.ownerClaims : undefined,
    iface: r.implementation?.interface.name || undefined, cat: r.category || undefined, fam: r.family || undefined,
  };
}

export function inferredOf(r: ProductEntityRef): Off {
  const f = r.inferredOffering;
  const from = f?.from ?? '';
  return {
    n: f?.offering || r.label, key: r.key, v: '', prov: 'inferred', pub: srcKind(f?.producer ?? ''),
    src: /^CompositeResourceDefinition /.test(from) ? from.replace(/^CompositeResourceDefinition /, '') : from,
    xrd: /^CompositeResourceDefinition /.test(from), fixed: [], tune: (f?.classes ?? []).length ? [{ k: 'class', kind: 'enum', vals: f!.classes! }] : [],
    life: 'unknown', consumers: 0, hidden: 0, requestable: false, ref: f?.ref, producer: f?.producer, summary: r.summary || undefined, _muted: true,
  };
}

export function goldenOf(list: ProductEntityList): Gp[] {
  const out: Gp[] = (list.entities ?? []).map((r) => ({ n: r.label, key: r.key, v: r.version ?? '', prov: 'declared', pub: r.owner ?? '', sig: sigOf(r.signature), created: r.created ?? 0 }));
  for (const t of list.inferredTemplates?.items ?? []) out.push({ n: t.name, key: t.entity, v: '', prov: 'inferred', pub: t.from, sig: 'signature Unknown', created: 0, url: t.url || undefined, acceptable: t.acceptable && !t.nameTaken, _muted: true });
  return out;
}

// The Audit log about some objects (an offering, a golden path, the whole catalog): its newest events (the section shows
// five and draws the newest object's chain) and how many there are, or null when Pacto could not read it, so the section says the events are unknown and never "none".
export function auditOf(objs: string[]): Promise<AuditPage | null> {
  if (!objs.length) return Promise.resolve(null);
  return readAuditAbout(objs);
}
// The catalog's own history: the catalog artifact and every offering and golden path in it, by name.
export const catalogObjects = (c: Catalog) => [...new Set(['platform-catalog', ...c.offerings.map((o) => o.n), ...c.golden.map((g) => g.n)])];

// The inferred offerings Pacto found, as the catalog and Build's pages read them: one answer per snapshot.
const inferredList = () => cached('offerings:inferred', () => api.fleetEntities({ kinds: ['offering'], declaration: 'inferred', limit: LIMIT }));
// an inferred offering a person already accepted is the declared one: listed once, as declared
const waitingOf = (inf: ProductEntityList | null) => (inf?.entities ?? []).filter((r) => !r.inferredOffering?.acceptedAs).map(inferredOf);
// What Pacto found and nobody accepted yet, for the pages that start from it (Build's New offering, Welcome) without
// reading the whole catalog. null: Pacto could not read it, so it is unknown, never none.
export type FoundCatalog = Pick<Catalog, 'offerings' | 'golden'>;
export const foundOfferings = (): Promise<FoundCatalog | null> => inferredList().then((inf) => ({ offerings: waitingOf(inf), golden: [] }), () => null);

// The consumable rows that mark an offering requestable, for the catalog and the picker's pages: one read per snapshot.
// Read in the server's largest pages (500) until the total is read, so an offering past the first page is requestable too.
const CONS_LIMIT = 500;
const consumableList = () => cached('offerings:consumable', async () => {
  const first = await api.fleetEntities({ kinds: ['offering'], consumable: true, limit: CONS_LIMIT });
  const rows = [...(first.entities ?? [])];
  while (rows.length < first.total) {
    const next = await api.fleetEntities({ kinds: ['offering'], consumable: true, limit: CONS_LIMIT, offset: rows.length });
    if (!next.entities?.length) break;
    rows.push(...next.entities);
  }
  return { ...first, entities: rows };
});

// One page of the catalog's offerings: its own offerings on page 1 (with what Pacto found), the declared offerings at that
// page's offset after it, with the catalog's total so Offerings states it and pages.
export type PickPage = { offerings: Off[]; total: number; page: number };
export async function pickPage(page: number): Promise<PickPage> {
  if (page <= 1) return catalog().then((c) => ({ offerings: c.offerings, total: c.offTotal, page: 1 }));
  return cached(`offerings:pick:${page}`, async () => {
    const [all, cons] = await Promise.all([api.fleetEntities({ kinds: ['offering'], limit: LIMIT, offset: (page - 1) * LIMIT }), consumableList().catch(() => null)]);
    const byKey = new Map((cons?.entities ?? []).map((r) => [r.key, r]));
    return { offerings: (all.entities ?? []).map((r) => offOf(r, byKey.get(r.key))), total: all.total, page };
  });
}

// mergeCatalog folds catalog c into the one known before it (cold test 1 B9). A partial answer that lists none of a kind
// (a source it could not read, right after a publish say) keeps the ones known before, so Start a new service and Build
// never empty; any answer that lists some replaces them, so a removed offering or golden path leaves and an accepted one
// is listed once.
// ponytail: all or nothing per kind; a per-item merge would keep stale items forever on a host that is always partial.
export function mergeCatalog(was: Catalog | undefined, c: Catalog): Catalog {
  if (!was || !c.partial) return c;
  const out = { ...c };
  if (!c.golden.some((g) => g.prov === 'declared') && was.golden.length) Object.assign(out, { golden: was.golden, gpTotal: was.gpTotal });
  if (!c.offerings.some((o) => o.prov === 'declared') && was.offerings.length) Object.assign(out, { offerings: was.offerings, offTotal: was.offTotal, inferredOff: was.inferredOff });
  return out;
}

// The catalog both tabs of Offerings read: one answer per snapshot, merged into the one before (mergeCatalog). Its
// offerings carry no detail facts (factsOf).
export function catalog(): Promise<Catalog> {
  return cached('offerings:catalog', async () => {
    const c = mergeCatalog(kept.get('offerings:catalog') as Catalog | undefined, await readWholeCatalog());
    kept.set('offerings:catalog', c);
    return c;
  });
}
async function readWholeCatalog(): Promise<Catalog> {
  const [all, cons, inf, gps0] = await Promise.all([
    api.fleetEntities({ kinds: ['offering'], limit: LIMIT }),
    consumableList().catch(() => null),
    inferredList().catch(() => null),
    api.fleetEntities({ kinds: ['service'], template: 'only', limit: LIMIT }).catch(() => null),
  ]);
  // golden paths Pacto could not read are unknown: none listed, the catalog partial, the ones known before kept
  const gps: ProductEntityList = gps0 ?? ({ entities: [], total: 0 } as unknown as ProductEntityList);
  const byKey = new Map((cons?.entities ?? []).map((r) => [r.key, r]));
  const waiting = waitingOf(inf);
  const offerings = (all.entities ?? []).map((r) => offOf(r, byKey.get(r.key))).concat(waiting);
  const answers = [all, gps, cons, inf].filter((x): x is ProductEntityList => !!x);
  const limits = answers.flatMap((a) => (a.meta?.limitations ?? []).map((l) => l.message || l.code)).concat((gps.inferredTemplates?.limitations ?? []).map((l) => l.message || l.code));
  return {
    offerings, offTotal: all.total, inferredOff: waiting.length,
    golden: goldenOf(gps), gpTotal: gps.total,
    asOf: all.meta?.asOf ?? '',
    // a list Pacto could not read whole (or one it did not answer) makes a missing item unknown
    partial: !cons || !inf || !gps0 || answers.some((a) => a.meta?.completeness === 'partial' || a.truncated) || gps.inferredTemplates?.completeness === 'partial',
    limits: [...new Set(limits.filter(Boolean))],
  };
}

// The catalog's offerings of one interface category and family (fleet-entities category, family): the server keeps them
// over every page, so a filter never narrows one page only.
export function filteredOfferings(cat: string, fam: string): Promise<{ offerings: Off[]; total: number }> {
  return cached(`offerings:filter:${cat}:${fam}`, async () => {
    const [all, cons] = await Promise.all([api.fleetEntities({ kinds: ['offering'], category: cat || undefined, family: fam || undefined, limit: LIMIT }), consumableList().catch(() => null)]);
    const byKey = new Map((cons?.entities ?? []).map((r) => [r.key, r]));
    return { offerings: (all.entities ?? []).map((r) => offOf(r, byKey.get(r.key))), total: all.total };
  });
}

// The catalog with every declared offering's facts, when its one page holds them all (the catalog's own fleets); past one
// page it carries none, and a page reads the facts of the cards it draws.
export async function catalogWithFacts(): Promise<Catalog> {
  const c = await catalog();
  const ds = c.offerings.filter((o) => o.prov === 'declared');
  if (c.offTotal > ds.length) return c;
  const f = await factsOf(ds.map((o) => o.key));
  return { ...c, offerings: c.offerings.map((o) => withFacts(o, f.get(o.key))) };
}

// The environments a request can name for a service, as the (the environments of the service's ladder): the ones
// its current revision declares, each with the values file it names, then the ones its ladder places it in (the delivery
// members) that the contract does not declare yet, in ladder order, each with the values file environments/<env>.yaml the
// request adds. null when Pacto could not read the contract (unknown, never none); a delivery read that fails adds none.
// ponytail: the first page of environments, every one of them: where an offering is available arrives with 515-S13.
export type SvcEnv = { name: string; file: string; added?: boolean };
export function serviceEnvs(name: string): Promise<SvcEnv[] | null> {
  return cached(`offerings:envs:${name}`, async () => {
    const key = await keyOf('service', name, { template: 'exclude' });
    const [d, dlv] = await Promise.all([key ? api.fleetEntityDetail('service', key) : null, Promise.resolve().then(() => api.deliveryEnvironments({ service: name })).catch(() => null)]);
    const rev = d?.entity.kind === 'service' ? (d as ServiceEntityDetail).service.currentRevision?.key : undefined;
    const r = rev ? await api.fleetEntityDetail('revision', rev) : null;
    if (r?.entity.kind !== 'revision') return null;
    const own: SvcEnv[] = ((r as RevisionEntityDetail).revision.environments?.items ?? []).map((e) => ({ name: e.name, file: e.file }));
    const order = (dlv?.ladders ?? []).flatMap((l) => l.stations ?? []);
    const at = (e: string) => { const i = order.indexOf(e); return i < 0 ? order.length : i; };
    const placed = [...new Set((dlv?.members ?? []).filter((m) => m.service?.name === name).map((m) => m.environment))].filter((e) => e && !own.some((o) => o.name === e)).sort((a, b) => at(a) - at(b));
    return [...own, ...placed.map((e) => ({ name: e, file: `environments/${e}.yaml`, added: true }))];
  }).catch(() => null);
}

// Request (#600 M16 phase 10): an offering's request screen, for a service when one is named
export const requestHref = (offering: string, svc = '') => `#/offerings/${encodeURIComponent(offering)}/request${svc ? `?for=${encodeURIComponent(svc)}` : ''}`;
// Used by N (M yours): the same count on the card and the page. Yours counts only when every user is in the preview, so
// a number that cannot be counted is left out rather than guessed.
export function usedByText(o: Pick<Off, 'consumers' | 'hidden' | 'cs'>, mine: ReadonlySet<string> | null): string {
  const m = mine && o.cs && o.cs.length >= o.consumers ? o.cs.filter((c) => mine.has(c.n)).length : 0;
  return `Used by ${fmt(o.consumers)}${m ? ` (${fmt(m)} yours)` : ''}${o.hidden ? `, ${fmt(o.hidden)} more you cannot see` : ''}`;
}
// The services of your teams, by name, for Used by's yours: null when Pacto could not read them (nothing is counted).
export const myServices = (): Promise<Set<string> | null> => cached('offerings:mine', () => api.fleetEntities({ kinds: ['service'], declaration: 'declared', viewScope: 'me', limit: 500 }))
  .then((l) => new Set((l.entities ?? []).map((r) => r.label)), () => null);
// Whether a declared offering (goal offer) or golden path holds the name, read for the name alone.
export const isDeclared = (goal: string, name: string): Promise<boolean> =>
  goal === 'offer' ? offering(name).then((o) => o?.prov === 'declared') : keyOf('service', name, { template: 'only' }).then((k) => !!k);

// A name in the address resolves to its key: a segment with ':' is a key, otherwise an exact name.
async function keyOf(kind: 'offering' | 'service', name: string, extra: Record<string, unknown> = {}): Promise<string | null> {
  if (name.includes(':')) return name;
  const l = await api.fleetEntities({ kinds: [kind], text: name, limit: 20, ...extra });
  return (l.entities ?? []).find((r) => r.label === name)?.key ?? null;
}

// A declared golden path for Create service: its detail (template, requirements, signature) and its own pacto.yaml when
// the revision serves it, or null when no golden path has the name.
// files are the bundle's other documents (its docs) and digest the one its revision key pins, for Code.
export type GoldenPath = { d: ServiceEntityDetail; contract: string; files?: CodeFile[]; digest?: string };
export function goldenPath(name: string): Promise<GoldenPath | null> {
  return cached(`offerings:gp:${name}`, async () => {
    const key = await keyOf('service', name, { template: 'only' });
    if (!key) return null;
    // the detail reads entity.ts detail() and the golden path's bundled offerings keep (det:<kind>:<key>): read once a page
    const d = await cached(`det:service:${key}`, () => api.fleetEntityDetail('service', key));
    if (d.entity.kind !== 'service' || !d.entity.template) return null;
    const rev = (d as ServiceEntityDetail).service.currentRevision?.key;
    const [doc, rd] = rev ? await Promise.all([api.fleetRevisionDocument(rev, 'pacto.yaml').catch(() => null), cached(`det:revision:${rev}`, () => api.fleetEntityDetail('revision', rev)).catch(() => null)]) : [null, null];
    // the bundle's documents the revision lists (the only files beside pacto.yaml the fleet serves), for Code
    const refs = rd?.entity.kind === 'revision' ? (((rd as RevisionEntityDetail).revision as { docs?: { items?: { path: string }[] } }).docs?.items ?? []).map((x) => x.path) : [];
    const files = (await Promise.all(refs.map((path) => api.fleetRevisionDocument(rev!, path).catch(() => null)))).flatMap((x) => (x ? [{ name: x.document.path, kind: 'document', text: x.document.content }] : []));
    return { d: d as ServiceEntityDetail, contract: doc?.document.content ?? '', files, digest: rev?.includes('@') ? rev.slice(rev.indexOf('@') + 1) : undefined };
  });
}

// One offering by name or key, as its catalog card: a declared one with its shape from the providers the viewer may
// consume, else an inferred one nobody accepted yet, or null. It reads the matches of the name, never the whole catalog.
export function offering(name: string): Promise<Off | null> {
  return cached(`offerings:off:${name}`, async () => {
    const q = { kinds: ['offering' as const], text: name, limit: 20 };
    const [all, cons, inf] = await Promise.all([
      api.fleetEntities(q),
      api.fleetEntities({ ...q, consumable: true }).catch(() => null),
      api.fleetEntities({ ...q, declaration: 'inferred' }).catch(() => null),
    ]);
    const is = (x: ProductEntityRef) => x.label === name || x.key === name;
    const r = (all.entities ?? []).find(is);
    if (r) return offOf(r, (cons?.entities ?? []).find((x) => x.key === r.key));
    return waitingOf(inf).find((o) => o.n === name || o.key === name) ?? null;
  });
}

// The request form's offering with its consume entries and its facts: a consumable list row carries the snippet's yaml
// only, so the entries come from the offering's detail, from the provider whose snippet pins the same reference. A failed
// read keeps the offering without them: the form then checks one configuration, as for a snippet with none.
export async function withEntries(o: Off | null): Promise<Off | null> {
  if (!o || o.prov === 'inferred') return o;
  const d = await Promise.resolve().then(() => api.fleetEntityDetail('offering', o.key)).catch(() => null);
  if (d?.entity.kind !== 'offering') return o;
  const od = d as OfferingEntityDetail;
  const ps = od.offering.providers?.items ?? [];
  const c = o.snippet && ps.find((p) => p.consume?.ref === o.snippet!.ref)?.consume;
  const decl = await offeringDecl(od);
  const f = withFacts(o, factsFrom(d));
  return { ...f, ...(c ? { snippet: { ...f.snippet!, entries: c.entries } } : {}), ...(decl ? { decl } : {}) };
}

// The Code view of an offering: its own declaration and what a service adds to its
// contract to request it, the snippet the server writes. Either one alone when the other is not read.
export function offeringCode(o: Off, decl: Off['decl'], cmd: string, mcp: string): CodeSpec | null {
  const files: CodeFile[] = [...(decl ? [{ name: 'offering.yaml', kind: 'the offering, as its platform team publishes it', text: decl.text }] : []), ...(o.snippet ? [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: o.snippet.yaml }] : [])];
  return files.length ? { title: o.n, ref: o.snippet?.ref ?? o.ref ?? o.n, digest: o.snippet?.digest ?? decl?.digest, cmd, mcp, files } : null;
}

// What provisions an offering's resources: the provisioning engines the clusters run (Crossplane, a producer), as the
// fleet's provider detection reports them. null when Pacto could not read them: the page then names no engine.
export type Engine = { name: string; cluster: string; status: string; inferred: boolean };
export function engines(): Promise<Engine[] | null> {
  return cached('offerings:engines', async () => {
    const r: ProvidersResult | null = await api.fleetProviders().catch(() => null);
    if (!r) return null;
    return (r.providers ?? []).filter((p) => (p.usedFor ?? []).some((u) => /^provisioning engine/.test(u))).map((p) => ({ name: p.name, cluster: p.cluster ?? '', status: p.status, inferred: p.provenance === 'inferred' }));
  });
}

// An offering's own page: the catalog card it is (declared or inferred), its detail when it is declared (consumers,
// where its resources run, its providers), the engines that provision it and its Audit log. null when no offering in the
// catalog has the name. An inferred offering has no offering detail: Pacto read it from a cluster and nobody accepted it,
// so its page shows the record it was read from (record: that revision's pacto.yaml, as the server serves it).
// decl is a declared offering's own pacto.yaml (its provider's current revision), the Code view's offering.yaml.
export type OfferingPage = { o: Off; d: OfferingEntityDetail | null; record?: string; decl?: { text: string; digest?: string }; engines: Engine[] | null; audit: AuditPage | null; cost?: Cost | null; facts?: Facts | null };
// The declaration of a declared offering: its provider's current revision's pacto.yaml, with the digest the key pins.
export async function offeringDecl(d: OfferingEntityDetail | null): Promise<{ text: string; digest?: string } | undefined> {
  const rev = d?.offering?.providers?.items?.[0]?.currentRevision?.key;
  const doc = rev ? await api.fleetRevisionDocument(rev, 'pacto.yaml').catch(() => null) : null;
  return doc ? { text: doc.document.content, digest: rev!.includes('@') ? rev!.slice(rev!.indexOf('@') + 1) : undefined } : undefined;
}
async function inferredRecord(key: string): Promise<string | undefined> {
  const d = await api.fleetEntityDetail('service', key).catch(() => null);
  const rev = d?.entity.kind === 'service' ? (d as ServiceEntityDetail).service.currentRevision?.key : undefined;
  return rev ? (await api.fleetRevisionDocument(rev, 'pacto.yaml').catch(() => null))?.document.content : undefined;
}
export function offeringPage(name: string): Promise<OfferingPage | null> {
  return cached(`offerings:page:${name}`, async () => {
    const o = await offering(name);
    if (!o) return null;
    const [d, record, en, audit] = await Promise.all([
      o.prov === 'declared' ? api.fleetEntityDetail('offering', o.key).then((x) => (x.entity.kind === 'offering' ? (x as OfferingEntityDetail) : null)) : Promise.resolve(null),
      o.prov === 'inferred' ? inferredRecord(o.key) : Promise.resolve(undefined),
      engines(),
      auditOf([o.n]),
    ]);
    // what its resources cost over 30 days (fleet-cost by offering; a failed read is unknown, never zero)
    const cost = o.prov === 'declared' ? await readCost('offering', '30d').catch(() => null) : null;
    return { o, d, record, decl: await offeringDecl(d), engines: en, audit, cost, facts: d ? factsFrom(d) : null };
  });
}

// A golden path's own page: its detail and contract (goldenPath) with its Audit log, or null when none has the name.
// An inferred golden path (a portal's template) has no detail: its page is its catalog card (catalog-19).
export type GoldenPathPage = GoldenPath & { audit: AuditPage | null };
export type InferredGoldenPath = { inferred: Gp; audit: AuditPage | null };
export async function goldenPathPage(name: string): Promise<GoldenPathPage | InferredGoldenPath | null> {
  const [g, audit] = await Promise.all([goldenPath(name), auditOf([name])]);
  if (g) return { ...g, audit };
  const inferred = (await catalog().catch(() => null))?.golden.find((x) => x.prov === 'inferred' && x.n === name);
  return inferred ? { inferred, audit } : null;
}

// A fleet answer's status as the state word: only Compliant is fine, a contradiction is a problem and anything
// Pacto did not judge is unknown, never fine.
