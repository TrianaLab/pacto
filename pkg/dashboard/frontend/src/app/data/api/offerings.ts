// The catalog's data (#600, phase M7): the mockup's OFFERINGS and GOLDEN, read from the generated SDK. Offerings are
// fleet-entities kinds=offering (their shape from the consumable providers' closed parameters, the inferred ones from
// declaration=inferred); golden paths are fleet-entities template=only (the inferred ones a catalog holds come with the
// same answer). A golden path's detail is fleet-entity-detail. Nothing is seeded: what the API does not answer stays
// absent, and the page says so.
import { api, type AuditPage, type OfferingEntityDetail, type ProductEntityList, type ProductEntityRef, type ProvidersResult, type ServiceEntityDetail } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';

type Param = components['schemas']['Fleet.OfferingParameter'];
export type Tune = { k: string; kind: 'enum' | 'range' | 'any'; vals?: string[]; range?: [number, number]; def?: string; type?: string };
export type Off = {
  n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; src: string; xrd: boolean;
  fixed: string[]; tune: Tune[]; life: string; consumers: number; hidden: number; requestable: boolean; ref?: string;
  // what a service adds to its contract to consume it, as the server writes it
  snippet?: { yaml: string; ref: string; digest: string };
  _muted?: boolean;
};
export type Gp = { n: string; key: string; v: string; prov: 'declared' | 'inferred'; pub: string; sig: string; created: number; url?: string; acceptable?: boolean; _muted?: boolean };
export type Catalog = {
  offerings: Off[]; offTotal: number; inferredOff: number;
  golden: Gp[]; gpTotal: number;
  asOf: string; partial: boolean; limits: string[];
};

// ponytail: one page of 100 per list; the page says how many more there are, a paged catalog when a fleet needs it
export const LIMIT = 100;

// The shape of an offering: every field of its providers' closed configuration schemas is a parameter a consumer may
// set, with its values or range (contract tier: once for every environment; tunable: per environment). The API names no
// part the platform fixes beyond the schema, so fixed stays empty: the figure never claims one.
export function shapeOf(ps: readonly Param[] | null | undefined): { fixed: string[]; tune: Tune[] } {
  const tune: Tune[] = [];
  for (const p of ps ?? []) {
    const def = p.default == null ? undefined : String(p.default);
    const lo = p.minimum ?? p.exclusiveMinimum, hi = p.maximum ?? p.exclusiveMaximum;
    if (p.enum?.length) tune.push({ k: p.path, kind: 'enum', vals: [...new Set(p.enum.map(String))], def });
    else if (p.type === 'boolean') tune.push({ k: p.path, kind: 'enum', vals: ['true', 'false'], def });
    else if (lo != null && hi != null && hi > lo) tune.push({ k: p.path, kind: 'range', range: [lo, hi], def });
    else tune.push({ k: p.path, kind: 'any', type: p.type || 'any value', def });
  }
  return { fixed: [], tune };
}

// The signature of a golden path in the mockup's words: only a verified one is signed; anything else is not fine.
export const sigOf = (s?: string) => (s === 'verified' ? 'signed' : s === 'unsigned' ? 'unsigned' : 'signature Unknown');

export function offOf(r: ProductEntityRef, c?: ProductEntityRef): Off {
  const p = c?.consumable?.providers?.[0];
  const { fixed, tune } = shapeOf(p?.parameters);
  const by = (c?.consumable?.providers ?? []).map((x) => x.service.label).filter(Boolean);
  return {
    n: r.label, key: r.key, v: p?.version ?? r.version ?? '', prov: 'declared', pub: p?.publisher || r.owner || '',
    src: by.length ? `provided by ${by.join(', ')}` : r.summary || '', xrd: false, fixed, tune,
    life: r.lifecycle ?? 'unknown', consumers: r.consumers ?? 0, hidden: r.hiddenConsumers ?? 0, requestable: !!p,
    snippet: p?.snippet.yaml ? { yaml: p.snippet.yaml, ref: p.snippet.ref, digest: p.digest } : undefined,
  };
}

export function inferredOf(r: ProductEntityRef): Off {
  const f = r.inferredOffering;
  const from = f?.from ?? '';
  return {
    n: f?.offering || r.label, key: r.key, v: '', prov: 'inferred', pub: f?.producer ?? '',
    src: /^CompositeResourceDefinition /.test(from) ? from.replace(/^CompositeResourceDefinition /, '') : from,
    xrd: /^CompositeResourceDefinition /.test(from), fixed: [], tune: (f?.classes ?? []).length ? [{ k: 'class', kind: 'enum', vals: f!.classes! }] : [],
    life: 'unknown', consumers: 0, hidden: 0, requestable: false, ref: f?.ref, _muted: true,
  };
}

export function goldenOf(list: ProductEntityList): Gp[] {
  const out: Gp[] = (list.entities ?? []).map((r) => ({ n: r.label, key: r.key, v: r.version ?? '', prov: 'declared', pub: r.owner ?? '', sig: sigOf(r.signature), created: r.created ?? 0 }));
  for (const t of list.inferredTemplates?.items ?? []) out.push({ n: t.name, key: t.entity, v: '', prov: 'inferred', pub: t.from, sig: 'signature Unknown', created: 0, url: t.url || undefined, acceptable: t.acceptable && !t.nameTaken, _muted: true });
  return out;
}

// The Audit log about some objects (an offering, a golden path, the whole catalog): its newest five events and how many
// there are, or null when Pacto could not read it, so the section says the events are unknown and never "none".
export const AUD_NEWEST = 5;
export function auditOf(objs: string[]): Promise<AuditPage | null> {
  if (!objs.length) return Promise.resolve(null);
  return cached(`offerings:audit:${objs.join(',')}`, () => api.audit({ object: objs, limit: AUD_NEWEST }).catch(() => null));
}
// The catalog's own history: the catalog artifact and every offering and golden path in it, by name.
export const catalogObjects = (c: Catalog) => [...new Set(['platform-catalog', ...c.offerings.map((o) => o.n), ...c.golden.map((g) => g.n)])];

// The catalog both tabs of Offerings read: one answer per snapshot.
export function catalog(): Promise<Catalog> {
  return cached('offerings:catalog', async () => {
    const [all, cons, inf, gps] = await Promise.all([
      api.fleetEntities({ kinds: ['offering'], limit: LIMIT }),
      api.fleetEntities({ kinds: ['offering'], consumable: true, limit: LIMIT }).catch(() => null),
      api.fleetEntities({ kinds: ['offering'], declaration: 'inferred', limit: LIMIT }).catch(() => null),
      api.fleetEntities({ kinds: ['service'], template: 'only', limit: LIMIT }),
    ]);
    const byKey = new Map((cons?.entities ?? []).map((r) => [r.key, r]));
    // an inferred offering a person already accepted is the declared one: listed once, as declared
    const waiting = (inf?.entities ?? []).filter((r) => !r.inferredOffering?.acceptedAs).map(inferredOf);
    const offerings = (all.entities ?? []).map((r) => offOf(r, byKey.get(r.key))).concat(waiting);
    const answers = [all, gps, cons, inf].filter((x): x is ProductEntityList => !!x);
    const limits = answers.flatMap((a) => (a.meta?.limitations ?? []).map((l) => l.message || l.code)).concat((gps.inferredTemplates?.limitations ?? []).map((l) => l.message || l.code));
    return {
      offerings, offTotal: all.total, inferredOff: waiting.length,
      golden: goldenOf(gps), gpTotal: gps.total,
      asOf: all.meta?.asOf ?? '',
      // a list Pacto could not read whole (or one it did not answer) makes a missing item unknown
      partial: !cons || !inf || answers.some((a) => a.meta?.completeness === 'partial' || a.truncated) || gps.inferredTemplates?.completeness === 'partial',
      limits: [...new Set(limits.filter(Boolean))],
    };
  });
}

// A name in the address resolves to its key: a segment with ':' is a key, otherwise an exact name.
async function keyOf(kind: 'offering' | 'service', name: string, extra: Record<string, unknown> = {}): Promise<string | null> {
  if (name.includes(':')) return name;
  const l = await api.fleetEntities({ kinds: [kind], text: name, limit: 20, ...extra });
  return (l.entities ?? []).find((r) => r.label === name)?.key ?? null;
}

// A declared golden path for Create service: its detail (template, requirements, signature) and its own pacto.yaml when
// the revision serves it, or null when no golden path has the name.
export type GoldenPath = { d: ServiceEntityDetail; contract: string };
export function goldenPath(name: string): Promise<GoldenPath | null> {
  return cached(`offerings:gp:${name}`, async () => {
    const key = await keyOf('service', name, { template: 'only' });
    if (!key) return null;
    const d = await api.fleetEntityDetail('service', key);
    if (d.entity.kind !== 'service' || !d.entity.template) return null;
    const rev = (d as ServiceEntityDetail).service.currentRevision?.key;
    const doc = rev ? await api.fleetRevisionDocument(rev, 'pacto.yaml').catch(() => null) : null;
    return { d: d as ServiceEntityDetail, contract: doc?.document.content ?? '' };
  });
}

// A declared offering for the request preview: its shape from the providers the viewer may consume, or null.
export function offering(name: string): Promise<Off | null> {
  return cached(`offerings:off:${name}`, async () => {
    const [all, cons] = await Promise.all([
      api.fleetEntities({ kinds: ['offering'], text: name, limit: 20 }),
      api.fleetEntities({ kinds: ['offering'], text: name, consumable: true, limit: 20 }).catch(() => null),
    ]);
    const r = (all.entities ?? []).find((x) => x.label === name || x.key === name);
    return r ? offOf(r, (cons?.entities ?? []).find((x) => x.key === r.key)) : null;
  });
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
export type OfferingPage = { o: Off; d: OfferingEntityDetail | null; record?: string; engines: Engine[] | null; audit: AuditPage | null; catalog: Catalog };
async function inferredRecord(key: string): Promise<string | undefined> {
  const d = await api.fleetEntityDetail('service', key).catch(() => null);
  const rev = d?.entity.kind === 'service' ? (d as ServiceEntityDetail).service.currentRevision?.key : undefined;
  return rev ? (await api.fleetRevisionDocument(rev, 'pacto.yaml').catch(() => null))?.document.content : undefined;
}
export function offeringPage(name: string): Promise<OfferingPage | null> {
  return cached(`offerings:page:${name}`, async () => {
    const c = await catalog();
    const o = c.offerings.find((x) => x.n === name && x.prov === 'declared') ?? c.offerings.find((x) => x.n === name || x.key === name);
    if (!o) return null;
    const [d, record, en, audit] = await Promise.all([
      o.prov === 'declared' ? api.fleetEntityDetail('offering', o.key).then((x) => (x.entity.kind === 'offering' ? (x as OfferingEntityDetail) : null)) : Promise.resolve(null),
      o.prov === 'inferred' ? inferredRecord(o.key) : Promise.resolve(undefined),
      engines(),
      auditOf([o.n]),
    ]);
    return { o, d, record, engines: en, audit, catalog: c };
  });
}

// A golden path's own page: its detail and contract (goldenPath) with its Audit log, or null when none has the name.
export type GoldenPathPage = GoldenPath & { audit: AuditPage | null };
export async function goldenPathPage(name: string): Promise<GoldenPathPage | null> {
  const [g, audit] = await Promise.all([goldenPath(name), auditOf([name])]);
  return g ? { ...g, audit } : null;
}

// A fleet answer's status as the mockup's state word: only Compliant is fine, a contradiction is a problem and anything
// Pacto did not judge is unknown, never fine.
export const toneOf = (status?: string) => (status === 'Compliant' ? 'ok' : status === 'NonCompliant' || status === 'Invalid' ? 'err' : 'unknown');
