// The catalog's data (#600, phase M7): the OFFERINGS and GOLDEN, read from the generated SDK. Offerings are
// fleet-entities kinds=offering (their shape from the consumable providers' closed parameters, the inferred ones from
// declaration=inferred); golden paths are fleet-entities template=only (the inferred ones a catalog holds come with the
// same answer). A golden path's detail is fleet-entity-detail. Nothing is seeded: what the API does not answer stays
// absent, and the page says so.
import { claimOfRow, rowText } from '../factRows.ts';
import { servicesQ } from '../population.ts';
import { readAuditAbout } from './audit.ts';
import { contactsOf } from './entity.ts';
import { api, type AuditPage, type BlockDetail, type OfferingEntityDetail, type ProductEntityList, type ProductEntityRef, type ProvidersResult, type RevisionEntityDetail, type ServiceEntityDetail } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { ask, cached, kept } from '../core.ts';
import { is, toneOf, wordOf } from '../states.ts';
import { factNow, type Fact } from '../fact.svelte.ts';
import type { CodeFile, CodeSpec } from '../../ui.svelte.ts';
import { srcKind, fmt, andList, plural } from '../../kit/kit.ts';
import { PLATFORM } from '../../../lib/session.svelte.ts';
import { ownTeam } from '../../kit/scope.ts';
import { envName } from '../envName.svelte.ts';
import type { FormSlot, JsonSchema, Refusal } from '../../kit/SchemaForm.svelte';
import type { Iface } from './canonical.ts';
// @ts-expect-error — a raw import has no declaration file
import starterSrc from '../../../../../../../catalog/starter/catalog.yaml?raw';
// the starter catalog's pack name (catalog/starter/catalog.yaml): an offering imported from it is the Pacto starter catalog's
export const STARTER_CATALOG = (starterSrc as string).match(/^name: ([a-z0-9-]+)$/m)?.[1] ?? 'starter-catalog';

type Param = components['schemas']['Fleet.OfferingParameter'];
// p is the schema field the parameter comes from (bounds, pattern, tier, sensitive); an inferred offering's classes have none
export type Tune = { k: string; kind: 'enum' | 'range' | 'any'; vals?: string[]; range?: [number, number]; def?: string; type?: string; p?: Param };
export type Off = {
  n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; src: string; xrd: boolean;
  // an inferred offering's producer and summary, as the fleet read them
  producer?: string; summary?: string;
  // an inferred offering's served source object "<kind> <name>" and the canonical interfaces it may implement, best first
  source?: string; candidates?: string[];
  // W3 P3: an XRD's composite kind (spec.names.kind) and a Helm release's chart, as served
  defines?: string; chart?: string;
  // a declared offering's owner team (Edit starts from it and its summary); owners: each team its providers claim when
  // they disagree, and owner is then absent (the fleet's 'N owners claim it' label is no team)
  owner?: string; owners?: string[];
  fixed: string[]; tune: Tune[]; life: string; consumers: number; hidden: number | undefined; requestable: boolean; ref?: string;
  // the catalogs its providers' current revisions were imported from
  from?: string[];
  // what a service adds to its contract to consume it, as the server writes it
  snippet?: { yaml: string; ref: string; digest: string; entries?: components['schemas']['Fleet.ConsumeEntries'] };
  // the environment labels where it is available, from its detail; undefined when Pacto did not read it. envsPartial:
  // some environment's state is unknown, so a label missing from envs is unknown, never unavailable
  envs?: string[]; envsPartial?: boolean;
  // where its bindings place it, from the list row's implementation: every: a default adapter serves every environment;
  // envs: the environments an adapter binds. Absent when it implements no interface.
  // failing: the environments whose binding failed its conformance test ('' the default binding), never said to work
  // unknown: the environments whose adapter's conformance Pacto cannot tell ('' the default adapter's)
  bound?: { every: boolean; envs: string[]; failing?: string[]; unknown?: string[] };
  // the canonical interface it implements, and that interface's category and family (the catalog's groups and filters)
  iface?: string; cat?: string; fam?: string;
  _muted?: boolean;
};
export type Gp = { n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; summary?: string; shape?: 'http' | 'worker' | 'agent'; url?: string; acceptable?: boolean; _muted?: boolean };
// cold test 15 M15 and 16 M13: Offerings said 18 while the catalog said 25. One count per set, read by both pages: every
// offering the platform offers (all) and the ones this reader may add to a service (mine), said with its unit and scope
// the counts read the figure registry's offering selector (W12 RC12): what you can add plus what you cannot is every
// declared offering, and what Pacto found running is counted apart, so the sentence and the fold always sum
// the catalog figures are the served facts offerings.* (figures.ts offeringFacts); kit/OfferingCount says their sentence
export { offeringFacts } from '../figures.ts';
// cold test 15 C14: what an adapter change moves, counted: "64 services move, in test and prod"; a count Pacto did not read
// never shows
// cold test 17 C16: the count is over the scope the dialog states: with every environment in scope, every user moves; with
// some, the users are counted over every environment, so the line says which of them move and leaves the number to the plan
// (it counts the services in those environments), never a fleet-wide count beside a narrower scope
export const movesSaid = (users: number, envs: readonly string[], all: readonly string[] = envs) => {
  if (!users) return 'No service uses it yet, so nothing moves now.';
  const n = plural(users, 'service uses it', 'services use it');
  if (envs.length && all.some((e) => !envs.includes(e))) return `${n}; those that run in ${andList([...envs])} move, and the plan lists each.`; // never promise a count the plan does not show (R18-13)
  return `${plural(users, 'service moves', 'services move')}${envs.length ? `, in ${andList([...envs])}` : ''}.`;
};
export type Catalog = {
  offerings: Off[]; offTotal: number; inferredOff: number;
  golden: Gp[]; gpTotal: number;
  // the canonical interfaces, null when Pacto could not read them (unknown, never none)
  ifaces?: Iface[] | null;
  // the page of offerings the viewer may request that Offerings draws as cards; absent: the requestable ones read here
  req?: ReqPage | null;
  asOf: string; partial: boolean; limits: string[];
};

// ponytail: one page of 100 per list; the page says how many more there are, a paged catalog when a fleet needs it
export const LIMIT = 100;
export const USERS_SHOWN = 48;

// The services that use an offering, once each: its detail's consumer preview, read again now. Not
// read: undefined.
export async function usersOf(key: string): Promise<{ n: string }[] | undefined> {
  return (await readFacts(key))?.cs;
}
// What an offering's detail says beyond the list: its users and the environments where it is available (its
// availability by environment label, available or degraded). Not read: null, so both stay unknown.
// total: how many services use it, as its page counts them, so the card and the page say the same Used by
// total: its served users, null when Pacto cannot tell (the card keeps the catalog's own count, never a 0)
// envs: undefined when Pacto cannot tell where its resources run (never none)
export type Facts = { cs: { n: string }[]; envs: string[] | undefined; envsPartial: boolean; total: number | null; hidden: number | undefined };
// the counts and the environments are served (pkg/facts offering.consumers, .runsIn, .uncertain), read beside the detail
const readFacts = (key: string): Promise<Facts | null> => Promise.resolve().then(() => api.fleetEntityDetail('offering', key)).then((d) => servedFacts(key, d), () => null);
const servedFacts = async (key: string, d: Awaited<ReturnType<typeof api.fleetEntityDetail>>): Promise<Facts | null> => {
  const o = { object: key };
  const [U, E, P] = await Promise.all([factNow('offering.consumers', o), factNow('offering.runsIn', o), factNow('offering.uncertain', o)]);
  return factsFrom(d, U, E, P);
};
// The facts of some offerings by key, each read once per snapshot: a page asks only for the cards it draws (the catalog
// list carries none, so a catalog of hundreds never costs a detail read per offering).
export async function factsOf(keys: readonly string[]): Promise<Map<string, Facts | null>> {
  return new Map(await Promise.all(keys.map(async (k) => [k, await cached(`offerings:facts:${k}`, () => readFacts(k))] as const)));
}
// An offering with its facts: its served user count, else the catalog's own (never a 0 for an unread preview).
export const withFacts = (o: Off, f: Facts | null | undefined): Off => (f ? { ...o, ...(f.total != null ? { consumers: f.total } : {}), hidden: f.hidden, envs: f.envs, envsPartial: f.envsPartial } : o);
function factsFrom(d: Awaited<ReturnType<typeof api.fleetEntityDetail>>, U: Fact, E: Fact, P: Fact): Facts | null {
  if (d?.entity.kind !== 'offering') return null;
  const o = (d as OfferingEntityDetail).offering;
  const seen = new Set((o.consumers?.items ?? []).map((u) => u.consumer.label));
  // its users (offering.consumers, served: every one, each service once), the environments its resources run in and whether
  // that answer is partial; an unread fact leaves them unknown
  return { cs: [...seen].slice(0, USERS_SHOWN).map((n) => ({ n })), envs: E.state === 'known' ? E.rows.map(rowText) : undefined, envsPartial: E.state !== 'known' || P.state !== 'known' || P.total > 0, total: U.state === 'known' ? U.total : null, hidden: (d as OfferingEntityDetail).offering.hiddenConsumers };
}

// The shape of an offering: every field of its providers' closed configuration schemas is a parameter a consumer may
// set, with its values or range (contract tier: once for every environment; tunable: per environment). The API names no
// part the platform fixes beyond the schema, so fixed stays empty: the figure never claims one.
export function shapeOf(ps: readonly Param[] | null | undefined): { fixed: string[]; tune: Tune[] } {
  const tune: Tune[] = [];
  // a field the schema deprecates is left out: no form offers it (cold test 2, C10)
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
    // an installation list the fleet read (cold test 2 C4): the issuers it allows are a choice, the domains a host
    // must be under are checked as the host is typed (the plan judges each installation's own list)
    const p = t.p, al = p?.allowed?.length ? [...new Set(p.allowed.flatMap((a) => a.values))] : null;
    const leaf: JsonSchema = {
      type: p?.type || (t.kind === 'range' ? 'number' : 'string'),
      ...(t.vals && p?.type !== 'boolean' ? { enum: t.vals } : al && p?.allowedList !== 'domains' ? { enum: al } : {}),
      ...(al && p?.allowedList === 'domains' ? { 'x-pacto-allowed': 'domains', 'x-pacto-domains': al } : p?.allowedList ? { 'x-pacto-allowed': p.allowedList } : {}),
      ...(p?.minimum != null ? { minimum: p.minimum } : {}), ...(p?.maximum != null ? { maximum: p.maximum } : {}),
      ...(p?.exclusiveMinimum != null ? { exclusiveMinimum: p.exclusiveMinimum } : {}), ...(p?.exclusiveMaximum != null ? { exclusiveMaximum: p.exclusiveMaximum } : {}),
      ...(t.def != null ? { default: t.def } : {}), ...(p?.sensitive ? { writeOnly: true } : {}), ...(p?.tier === 'tunable' || !p ? { 'x-pacto-tier': 'tunable' } : {}),
      ...(p?.description ? { description: p.description } : {}), ...(p?.example != null ? { examples: [p.example] } : {}), ...(p?.format ? { format: p.format } : {}),
      ...(p?.labels ? { 'x-pacto-labels': p.labels } : {}),
      ...(p?.pattern ? { pattern: p.pattern } : {}), ...(p?.minLength != null ? { minLength: p.minLength } : {}), ...(p?.maxLength != null ? { maxLength: p.maxLength } : {}),
    };
    m.properties![ks.at(-1)!] = leaf;
    if (p?.required) (m.required ??= []).push(ks.at(-1)!);
  }
  return root;
}

// The fields of an offering's form that name another block, as the server serves each parameter (its dependency: a need,
// its service: a use), for SchemaForm's slots
export const slotsOf = (tune: readonly Tune[]): FormSlot[] => tune.flatMap((t): FormSlot[] => (t.p?.dependency ? [{ path: t.k, kind: 'need', offering: t.p.dependency }] : t.p?.service ? [{ path: t.k, kind: 'use', serves: t.p.service }] : []));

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
  const added = envs.filter((x) => x.added && hasValues(x.values));
  if (added.length) out.add_environments = added.map((x) => ({ name: x.name, file: x.file }));
  const set = envs.flatMap((x) => Object.entries(x.values).filter(([, v]) => hasValues(v)).map(([configuration, values]) => ({ environment: x.name, configuration, values })));
  if (set.length) out.set_environment_values = set;
  return out;
}
// hasValues: whether a values map sets anything (a predicate, never a figure)
const hasValues = (v: object) => Object.keys(v).length > 0;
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
// claim (R12-05, RC06): the served phase of the service's claim on the offering (pkg/facts service.claims: requested,
// provisioning, ready, failed, deleting or unknown), the one status the Data box and Your requests read too; '' unread
export type RequestStatus = { uses: boolean; provisioning: Prov[]; owner: string; claim?: string };
// Who runs an offering in words: 'team data', 'teams platform and data' when its providers disagree, else team platform.
// offeringOwner (builder round 10 C23): the one team that changes an offering, read by its header, its Edit in Build, its
// How it is built editors and its to do rail alike: its owner, else platform (an offering found running, or one whose
// providers disagree, which the header names as claims until they agree). Cold test 11 C23: Change owner reads it too, so
// no control of the page names another team; the team that changes it is the one the server lets publish it.
export const offeringOwner = (o: Pick<Off, 'owner' | 'prov'>): string => (o.prov === 'inferred' ? PLATFORM : o.owner || PLATFORM);
// offeringDecides: why offeringOwner decides an offering whose providers' owners disagree: its contract's owner, else the
// platform team, which owns the catalog until one owner is agreed (U43, RC38: one resolved owner, disputes apart)
export const offeringDecides = (o: Pick<Off, 'owner' | 'prov'>): string => (o.owner && o.prov !== 'inferred' ? '' : 'the platform team owns the catalog until one owner is agreed');
export const teamOf = (o: Pick<Off, 'owner' | 'owners'>) => (o.owners?.length ? `teams ${andList(o.owners)}` : `team ${o.owner || PLATFORM}`);
export async function requestStatus(name: string, svc: string): Promise<RequestStatus | null> {
  // R5-13 (RC60): only an answer that names no such offering is "not found" (null); a read that failed throws, so the page
  // says it could not load and offers Try again instead of "may have been removed"
  const o = await offering(name);
  if (!o) return null;
  // the service's own uses (its consumedOfferings), never the offering's consumer preview: that preview is bounded, so a
  // service past its first page (an offering a thousand services use) read as not using it, and its request page said
  // Requested beside the list's Claimed, not created (fact-divergence rule 7 at scale 1000)
  const l = await cached(`databox:svc:${svc}`, () => api.fleetEntities({ kinds: ['service'], name: svc, limit: 5 }));
  const key = l.entities?.find((e) => e.label === svc)?.key;
  const d = key ? await cached(`det:service:${key}`, () => api.fleetEntityDetail('service', key)) : null;
  const use = d?.entity.kind === 'service' ? ((d as ServiceEntityDetail).service.consumedOfferings?.items ?? []).filter((u) => u.offering === o.n) : [];
  return { uses: use.length > 0, provisioning: use.flatMap((u) => u.provisioning ?? []), owner: teamOf(o), claim: await claimPhase(svc, name) };
}
// claimPhase: the served phase of svc's claim on offering (service.claims rows: <offering>\t<phase>\t<tone>\t<word>)
// '' when it has no claim on it; undefined when Pacto cannot tell (never no claim)
export async function claimPhase(svc: string, offering: string): Promise<string | undefined> {
  const f = await factNow('service.claims', { object: svc }).catch(() => null);
  return f?.state === 'known' ? f.rows.map(claimOfRow).find((c) => c.offering === offering)?.phase ?? '' : undefined;
}
// The four states a request shows, and the one it is at: Requested, Approved (published, or the service already reads it),
// Creating (until its provider reports Ready) and Ready. A draft stays at Requested until a person approves it.
export const REQUEST_STATES = ['Requested', 'Approved', 'Creating', 'Ready'] as const;
// cold test 12 C13: the step follows delivery: a published version no environment runs yet, with nothing created, waits at
// Approved (its approval into an environment), never at Creating
export function requestAt(draft: boolean, published: boolean, st: RequestStatus | null, undelivered = false): number {
  // a resource that is Ready reads Ready only for a version that is delivered: while the version asking for it waits for
  // delivery, a Ready resource belongs to an earlier version (unified audit round 1, U06: never Ready to use for an
  // undelivered, unapproved version)
  if (!undelivered && st?.provisioning.some((p) => is('provisioning.phase', p.phase, 'ready'))) return 3;
  // R12-05 (RC06): a claim its provider has only requested is "Claimed, not created" (the Data box's word): it waits at
  // Approved, never Creating; only provisioning creates it. The server's claim phase is the one word for it on every page
  // (the person's requests, the Data section, this page), so it is read before this page's own reads (rule 7 oneword, R18)
  if (st?.claim === 'requested') return 1;
  if (draft && !st?.uses) return 0;
  if (!(published || st?.uses)) return 0;
  return undelivered && !st?.provisioning.length ? 1 : 2;
}
// cold test 12 C13: the facts a request page lists are the ones its offering's family produces: a backup or a route has
// no connection Secret, so none is listed as unknown
const NO_SECRET = ['backup', 'route'];
export const producesSecret = (family: string) => !NO_SECRET.includes(family);


// The signature of a golden path in the server's words (pkg/facts States signature.verdict): an inferred one names none,
// so it reads as unknown, never as signed.
export const sigWord = (s?: string | null) => wordOf('signature.verdict', s);

export function offOf(r: ProductEntityRef, c?: ProductEntityRef): Off {
  const p = c?.consumable?.providers?.[0];
  const { fixed, tune } = shapeOf(p?.parameters);
  // a provider's service is left off the consumable list's wire (its budget): the consume snippet's ref names its repository
  const by = (c?.consumable?.providers ?? []).map((x) => (x.snippet?.ref ?? '').replace(/^oci:\/\//, '').split(/[@:]/)[0].split('/').pop() ?? '').filter(Boolean);
  return {
    n: r.label, key: r.key, v: p?.version ?? r.version ?? '', prov: 'declared', pub: p?.publisher || (r.ownerClaims?.length ? '' : r.owner) || '',
    src: by.length ? `provided by ${by.join(', ')}` : r.summary || '', xrd: false, fixed, tune,
    // hidden: the offering list counts it (0 included); undefined where nothing counted it, never read as none
    life: r.lifecycle ?? 'unknown', consumers: r.consumers ?? 0, hidden: r.hiddenConsumers, requestable: !!p,
    snippet: p?.snippet.yaml ? { yaml: p.snippet.yaml, ref: p.snippet.ref, digest: p.digest } : undefined, from: r.importedFrom ?? undefined,
    summary: r.summary || undefined, owner: (!r.ownerClaims?.length && r.owner) || undefined, owners: r.ownerClaims?.length ? r.ownerClaims : undefined,
    iface: r.implementation?.interface.name || undefined, cat: r.category || undefined, fam: r.family || undefined,
    bound: r.implementation ? { every: r.implementation.adapters.some((b) => !b.environment), envs: [...new Set(r.implementation.adapters.map((b) => b.environment ?? '').filter(Boolean))], failing: [...new Set(r.implementation.adapters.filter((b) => !b.class && is('conformance.state', b.conformance?.state, 'fails')).map((b) => b.environment ?? ''))], unknown: [...new Set(r.implementation.adapters.filter((b) => !b.class && toneOf('conformance.state', b.conformance?.state) === 'unknown').map((b) => b.environment ?? ''))] } : undefined,
  };
}

// What a block needs and serves, and the services created from a golden path, as the rows its card and page read (spec
// 7.1): the server's words (block get's rows, a golden path's template rows), never worked out here.
// A card's rows, read once per snapshot: a golden path's from its detail, an offering's from
// block get's summary of the reference it is consumed by. null: not read, so the card says nothing.
// rowSaid: a block's summary row as a page draws it: a list the server cut short ends "and more", never a count of what
// it left out (one figure, one place: the block's own page lists them)
export const rowSaid = (r: string): string => r.replace(/(·\s*)?and \d+ more$/, '$1and more');
// block get takes a pinned reference: the consume reference with its version and the digest its provider publishes
const refWith = (ref: string, v: string, digest = '') => { if (!ref) return ''; const r = /:[^/]*$/.test(ref.replace(/^oci:\/\//, '')) || !v ? ref : `${ref}:${v}`; return r.includes('@') || !digest ? r : `${r}@${digest}`; };
export const blockOf = (ref: string): Promise<BlockDetail | null> => (ref ? cached(`offerings:block:${ref}`, () => Promise.resolve().then(() => api.blockGet({ ref }))).catch(() => null) : Promise.resolve(null));

// Where an offering works, in one wording for its card and its page: its bindings first (a default adapter serves every
// environment), then the environments where it was seen available; 'unknown' when neither is read.
export function worksIn(o0: Pick<Off, 'bound' | 'envs' | 'envsPartial'>): string {
  // R11-04 (RC06): every environment once, in the platform map's name (data/envName.svelte.ts: a target's prod and the map's
  // production are one), so Works in never repeats an environment nor names one the rest of the page does not
  const one = (xs: readonly string[]) => [...new Set(xs.map((e) => (e ? envName(e) : e)))];
  const o = { ...o0, envs: o0.envs && one(o0.envs), bound: o0.bound && { ...o0.bound, envs: one(o0.bound.envs), failing: one(o0.bound.failing ?? []), unknown: one(o0.bound.unknown ?? []) } };
  // each environment's conformance is its adapter's, read through the resolved status (round 3 W06, RC06): a failed test
  // is said where resources still run there, and a test Pacto cannot read is said as unknown, never as proven
  // each environment said once (R11-04: a failed test read "test failed its conformance test" twice in one sentence)
  const fail = [...new Set(o.bound?.failing ?? [])], named = fail.filter(Boolean), unk = [...new Set(o.bound?.unknown ?? [])].filter((e) => !fail.includes(e));
  // observed and conformant are two facts: a failed test where resources run says both, and where Pacto cannot tell
  // whether resources run (envs unread) it says that, never that none run
  const runs = (e: string) => (!o.envs ? 'whether resources still run there is unknown' : o.envs.includes(e) ? 'resources still run there' : '');
  const failSaid = (es: string[]) => es.map((e) => `${e} failed its conformance test${!o.envs ? `, and ${runs(e)}` : runs(e) ? ', though resources run there' : ''}`).join('; ');
  const unkSaid = !unk.length ? '' : unk.includes('') ? (o.bound?.every ? (named.length ? '; elsewhere its conformance is unknown' : ', its conformance unknown') : '; its default adapter\'s conformance is unknown') : `; ${unk.join(' · ')}: conformance unknown`;
  if (o.bound?.every && fail.includes('')) return 'no environment proven: its default adapter failed its conformance test';
  const except = named.map((e) => (runs(e) ? `${e} (${runs(e)})` : e)).join(' · ');
  if (o.bound?.every) return (named.length ? `every environment except ${except}, where its adapter failed its conformance test` : 'every environment') + unkSaid;
  if (o.bound?.envs.length) { const ok = o.bound.envs.filter((e) => !named.includes(e)); return (ok.length ? ok.join(' · ') + (named.length ? `; ${failSaid(named)}` : '') : 'no environment proven: every adapter failed its conformance test') + unkSaid; }
  if (!o.envs) return 'unknown';
  if (o.envs.length) return o.envs.join(' · ') + (o.envsPartial ? '; elsewhere unknown' : '');
  return o.envsPartial ? 'unknown' : 'no environment yet';
}
// read and empty, though partial, is what Pacto sees (settled means known): only an unread environment list is unknown
export const worksInText = (o: Pick<Off, 'bound' | 'envs' | 'envsPartial'>) => { const w = worksIn(o); return w !== 'unknown' ? `Works in ${w}` : o.envs ? 'Pacto sees it working in no environment yet' : 'Where it works is unknown'; };

export function inferredOf(r: ProductEntityRef): Off {
  const f = r.inferredOffering;
  const from = f?.from ?? '';
  return {
    n: f?.offering || r.label, key: r.key, v: '', prov: 'inferred', pub: srcKind(f?.producer ?? ''),
    src: /^CompositeResourceDefinition /.test(from) ? from.replace(/^CompositeResourceDefinition /, '') : from,
    xrd: /^CompositeResourceDefinition /.test(from), fixed: [], tune: (f?.classes ?? []).length ? [{ k: 'class', kind: 'enum', vals: f!.classes! }] : [],
    life: 'unknown', consumers: 0, hidden: undefined, requestable: false, ref: f?.ref, producer: f?.producer, summary: r.summary || undefined, _muted: true,
    source: from || undefined, candidates: f?.candidates ?? undefined, defines: f?.defines || undefined, chart: f?.chart || undefined,
  };
}

export function goldenOf(list: ProductEntityList): Gp[] {
  const out: Gp[] = (list.entities ?? []).map((r) => ({ n: r.label, key: r.key, v: r.version ?? '', prov: 'declared', pub: r.owner ?? '', summary: r.summary || undefined, shape: r.skeleton }));
  for (const t of list.inferredTemplates?.items ?? []) out.push({ n: t.name, key: t.entity, v: '', prov: 'inferred', pub: t.from, url: t.url || undefined, acceptable: t.acceptable && !t.nameTaken, _muted: true });
  return out;
}

// The Audit log about some objects (an offering, a golden path, the whole catalog): its newest events (the section shows
// five and draws the newest object's chain) and how many there are, or null when Pacto could not read it, so the section says the events are unknown and never "none".
export function auditOf(objs: string[]): Promise<AuditPage | null> {
  if (!objs.length) return Promise.resolve(null);
  return readAuditAbout(objs);
}

// The inferred offerings Pacto found, as the catalog and Build's pages read them: one answer per snapshot.
const inferredList = () => cached('offerings:inferred', () => api.fleetEntities({ kinds: ['offering'], declaration: 'inferred', limit: LIMIT }));
// an inferred offering a person already accepted is the declared one: listed once, as declared
const waitingOf = (inf: ProductEntityList | null) => (inf?.entities ?? []).filter((r) => !r.inferredOffering?.acceptedAs).map(inferredOf);
// What Pacto found and nobody accepted yet, for the pages that start from it (Build's New offering, Welcome) without
// reading the whole catalog. null: Pacto could not read it, so it is unknown, never none.
export type FoundCatalog = Pick<Catalog, 'offerings' | 'golden'>;
export const foundOfferings = (): Promise<FoundCatalog | null> => inferredList().then((inf) => ({ offerings: waitingOf(inf), golden: [] }), () => null);

// wholeList: every row of an offering list, read in the server's largest pages (500) until its total is read. The
// catalog's lists are joined, never listed: a row is looked up (is it requestable, is it declared, who offers it) for the
// cards and folds the served facts page, so a lookup past a first page would miss an offering and a page of rows would
// be a list whose total no label states (stress offerings at x1000: 100 of 327 declared offerings read as one page).
const WHOLE_PAGE = 500;
async function wholeList(q: Omit<Parameters<typeof api.fleetEntities>[0], 'limit' | 'offset'>): Promise<ProductEntityList> {
  const first = await api.fleetEntities({ ...q, limit: WHOLE_PAGE });
  const rows = [...(first.entities ?? [])];
  while (rows.length < first.total) {
    const next = await api.fleetEntities({ ...q, limit: WHOLE_PAGE, offset: rows.length });
    if (!next.entities?.length) break;
    rows.push(...next.entities);
  }
  return { ...first, entities: rows, truncated: rows.length < first.total };
}
// The consumable rows that mark an offering requestable, for the catalog and the picker's pages: one read per snapshot,
// whole, so an offering past the first page is requestable too.
const consumableList = () => cached('offerings:consumable', () => wholeList({ kinds: ['offering'], consumable: true }));

// One page of the offerings the viewer may request (the consumable rows, read whole once per snapshot), of one interface
// category and family when the address names them. How many there are is the served offerings.requestable over the same
// category and family (the tab and the pager read it), never a count of these rows.
export type ReqPage = { offerings: Off[] };
export async function requestablePage(page: number, cat = '', fam = '', src = ''): Promise<ReqPage> {
  // src: Offerings' Source filter, as pkg/fleet originMatches keeps them (imported from the starter catalog, or the platform's own)
  const starter = (r: { importedFrom?: string[] | null }) => (r.importedFrom ?? []).some((c) => c.includes(STARTER_CATALOG));
  const rows = ((await consumableList()).entities ?? []).filter((r) => (!cat || r.category === cat) && (!fam || r.family === fam) && (!src || starter(r) === (src === 'starter')));
  return { offerings: rows.slice((page - 1) * LIMIT, page * LIMIT).map((r) => offOf(r, r)) };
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
    wholeList({ kinds: ['offering'] }),
    consumableList().catch(() => null),
    inferredList().catch(() => null),
    api.fleetEntities({ kinds: ['service'], template: 'only', limit: LIMIT }).catch(() => null),
  ]);
  // golden paths Pacto could not read are unknown: none listed, the catalog partial, the ones known before kept
  const gps: ProductEntityList = gps0 ?? ({ entities: [], total: 0 } as unknown as ProductEntityList);
  const byK = new Map((cons?.entities ?? []).map((r) => [r.key, r]));
  const waiting = waitingOf(inf);
  const offerings = (all.entities ?? []).map((r) => offOf(r, byK.get(r.key))).concat(waiting);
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

// The catalog with every declared offering's facts, when one page (LIMIT) holds them all (the catalog's own fleets); past
// one page it carries none, and a page reads the facts of the cards it draws.
// The family of the offering name names (relational, keyValue...), read by that name alone so a catalog past its first
// page still answers; '' when no offering of that name is read.
// strict: a failed read rejects instead of answering '' (cold test 13 B6: a block whose kind could not be read is never
// classified as a use; the service page reads it again)
export async function familyOf(name: string, strict = false): Promise<string> {
  const page = await cached(`off:fam:${name}`, () => api.fleetEntities({ kinds: ['offering'], text: name, limit: 50 })).catch((e) => { if (strict) throw e; return null; });
  return (page?.entities ?? []).find((x) => x.label === name && x.family)?.family ?? '';
}
export async function catalogWithFacts(): Promise<Catalog> {
  const c = await catalog();
  const ds = c.offerings.filter((o) => o.prov === 'declared');
  if (c.offTotal > ds.length || ds.length > LIMIT) return c;
  const f = await factsOf(ds.map((o) => o.key));
  return { ...c, offerings: c.offerings.map((o) => withFacts(o, f.get(o.key))) };
}


// Request: the service builder with the offering added (cold test 1, R3); the router keeps the old request address
export { requestHref } from '../../router.ts';
// Used by N: the same count on the card and the page.
export function usedByText(o: Pick<Off, 'consumers' | 'hidden'>, mine: ReadonlySet<string> | null): string {
  // 'all yours' when every user is the reader's, never '1 yours' (copy-lint plural)
  // R5-39: the one usage sentence: nobody using it reads the same on every surface, never "Used by 0"
  if (!o.consumers && !o.hidden) return 'Nobody uses it yet';
  // R9-39: the count names what it counts ('Used by 64 services', never 'Used by 64.')
  return `Used by ${plural(o.consumers, 'service')}${o.hidden ? `, ${fmt(o.hidden)} more you cannot see` : ''}`;
}
// The services of your teams, by name, for Used by's yours: null when Pacto could not read them (nothing is counted).
// the reader's services: their own team's (kit/scope.ts ownTeam, the team Home's badge counts), else the ones that name them
export const myServices = (): Promise<Set<string> | null> => { const t = ownTeam(); return cached(`offerings:mine:${t}`, () => api.fleetEntities({ ...servicesQ('declared'), ...(t ? { viewScope: 'teams' as const, teams: t } : { viewScope: 'me' as const }), limit: 500 }))
  .then((l) => new Set((l.entities ?? []).map((r) => r.label)), () => null); };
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
    const [doc, rd] = rev ? await Promise.all([ask('fleetRevisionDocument', rev, 'pacto.yaml').catch(() => null), cached(`det:revision:${rev}`, () => api.fleetEntityDetail('revision', rev)).catch(() => null)]) : [null, null];
    // the bundle's documents the revision lists (the only files beside pacto.yaml the fleet serves), for Code
    const refs = rd?.entity.kind === 'revision' ? (((rd as RevisionEntityDetail).revision as { docs?: { items?: { path: string }[] } }).docs?.items ?? []).map((x) => x.path) : [];
    const files = (await Promise.all(refs.map((path) => ask('fleetRevisionDocument', rev!, path).catch(() => null)))).flatMap((x) => (x ? [{ name: x.document.path, kind: 'document', text: x.document.content }] : []));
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
  const f = withFacts(o, await servedFacts(o.key, d));
  return { ...f, ...(c ? { snippet: { ...f.snippet!, entries: c.entries } } : {}), ...(decl ? { decl } : {}) };
}

// The Code view of an offering: its own declaration and what a service adds to its
// contract to request it, the snippet the server writes. Either one alone when the other is not read.
export function offeringCode(o: Off, decl: OfferingPage['decl'], cmd: string, mcp: string): CodeSpec | null {
  const files: CodeFile[] = [...(decl ? [{ name: 'offering.yaml', kind: 'the offering, as its platform team publishes it', text: decl.text }] : []), ...(o.snippet ? [{ name: 'pacto.yaml', kind: 'what a service adds to its contract', text: o.snippet.yaml }] : [])];
  return files.length ? { title: o.n, ref: o.snippet?.ref ?? o.ref ?? o.n, digest: o.snippet?.digest ?? decl?.digest, cmd, mcp, files } : null;
}

// What provisions an offering's resources: the provisioning engines the clusters run (Crossplane, a producer), as the
// fleet's provider detection reports them. null when Pacto could not read them: the page then names no engine.
export type Engine = { name: string };
export function engines(): Promise<Engine[] | null> {
  return cached('offerings:engines', async () => {
    const r: ProvidersResult | null = await cached('providers', () => api.fleetProviders()).catch(() => null);
    if (!r) return null;
    return (r.providers ?? []).filter((p) => (p.usedFor ?? []).some((u) => /^provisioning engine/.test(u))).map((p) => ({ name: p.name }));
  });
}

// An offering's own page: the catalog card it is (declared or inferred), its detail when it is declared (consumers,
// where its resources run, its providers), the engines that provision it and its Audit log. null when no offering in the
// catalog has the name. An inferred offering has no offering detail: Pacto read it from a cluster and nobody accepted it,
// so its page shows the record it was read from (record: that revision's pacto.yaml, as the server serves it).
// decl is a declared offering's own pacto.yaml (its provider's current revision), the Code view's offering.yaml.
// owner: the contact routes its provider's current revision declares (Change owner starts from them, as on a service)
export type OfferingPage = { o: Off; d: OfferingEntityDetail | null; record?: string; decl?: { text: string; digest?: string }; owner?: ReturnType<typeof contactsOf>; engines: Engine[] | null; audit: AuditPage | null; facts?: Facts | null; block?: BlockDetail | null };
// The declaration of a declared offering: its provider's current revision's pacto.yaml, with the digest the key pins.
export async function offeringDecl(d: OfferingEntityDetail | null): Promise<{ text: string; digest?: string } | undefined> {
  const rev = d?.offering?.providers?.items?.[0]?.currentRevision?.key;
  const doc = rev ? await ask('fleetRevisionDocument', rev, 'pacto.yaml').catch(() => null) : null;
  return doc ? { text: doc.document.content, digest: rev!.includes('@') ? rev!.slice(rev!.indexOf('@') + 1) : undefined } : undefined;
}
// The contact routes a declared offering's provider's current revision declares; unknown (none) when it is not read.
async function offeringContacts(d: OfferingEntityDetail | null): Promise<ReturnType<typeof contactsOf> | undefined> {
  const rev = d?.offering?.providers?.items?.[0]?.currentRevision?.key;
  const rd = rev ? await cached(`det:revision:${rev}`, () => api.fleetEntityDetail('revision', rev)).catch(() => null) : null;
  return rd?.entity.kind === 'revision' ? contactsOf((rd as RevisionEntityDetail).revision.ownership?.contacts) : undefined;
}
async function inferredRecord(key: string): Promise<string | undefined> {
  const d = await api.fleetEntityDetail('service', key).catch(() => null);
  const rev = d?.entity.kind === 'service' ? (d as ServiceEntityDetail).service.currentRevision?.key : undefined;
  return rev ? (await ask('fleetRevisionDocument', rev, 'pacto.yaml').catch(() => null))?.document.content : undefined;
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
    // what it needs and serves: block get's summary of the reference a service consumes it by, as its card reads it
    const [decl, owner, block] = await Promise.all([offeringDecl(d), offeringContacts(d), blockOf(refWith(o.snippet?.ref ?? '', o.v, o.snippet?.digest))]);
    return { o, d, record, decl, owner, engines: en, audit, facts: d ? await servedFacts(o.key, d) : null, block };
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

// myRequests (round 3 W19, RC49): the one list of the offerings the reader's services asked for, each with where it stands
// and its request page, so a request is found again after a reload without its data box's link.
// ponytail: the first 40 of the reader's services; a reader owning more reads the first 40, paging if that ever matters
export type MyRequest = { svc: string; offering: string; name: string; status: string; tone: string; href: string };
export async function myRequests(): Promise<MyRequest[] | null> {
  const mine = await myServices().catch(() => null);
  if (!mine) return null;
  const { storesOf, claimedData, dataOfferings } = await import('./databox.ts');
  // each store, and each data offering it claims with no store yet (the service page's Data section, U08)
  const rows = await Promise.all([...mine].slice(0, 40).map(async (svc) => {
    const [stores, claimed] = await Promise.all([storesOf(svc).catch(() => null).then((x) => x ?? []), claimedData(svc)]);
    const has = dataOfferings(stores);
    return [...stores.map((b): MyRequest => ({ svc, offering: b.offering, name: b.name, status: b.status, tone: b.tone, href: requestResultHref(svc, b.offering) })),
      ...claimed.filter((o) => !has.has(o)).map((o): MyRequest => ({ svc, offering: o, name: o, status: 'Claimed, not created', tone: 'wait', href: requestResultHref(svc, o) }))];
  }));
  return rows.flat().sort((a, b) => a.svc.localeCompare(b.svc) || a.name.localeCompare(b.name));
}
