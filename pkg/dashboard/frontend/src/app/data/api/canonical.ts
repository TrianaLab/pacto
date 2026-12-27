// Canonical interfaces and their adapters (#600 M15a, CI11): the interfaces the catalog groups by category and family, an
// interface's or an adapter's facts and the conformance of every binding. An interface or an adapter is fleet-entities
// kinds=interface|adapter (its canonical facts); the bindings and their conformance are on the offerings that implement
// it (fleet-entity-detail offering, implementation.adapters), read once each. Nothing is seeded: an offering whose detail
// does not answer leaves its bindings unknown, never none.
import { wordOf, markOf } from '../states.ts';
import { api, type ProductEntityRef } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { newestFirst } from '../versions.ts';
import { LIMIT } from './offerings.ts';
import { andList } from '../../kit/kit.ts';

export type Binding = components['schemas']['Fleet.AdapterBinding'];
export type Implementation = components['schemas']['Fleet.OfferingImplementation'];
export type Iface = { n: string; key: string; v: string; cat: string; fam: string; adapters: string[]; offerings: string[] };
export type CanonicalPage = {
  kind: 'interface' | 'adapter'; n: string; key: string; v: string; cat: string; fam: string; summary: string; owner: string;
  facts: components['schemas']['Fleet.CanonicalFacts'];
  // every binding of the interface's implementing offerings, or of this adapter, with the offering that binds it
  bindings: { offering: string; b: Binding }[];
  // the offerings whose detail did not answer: their bindings are unknown
  unread: string[];
  asOf: string; partial: boolean;
};

export const ifaceOf = (r: ProductEntityRef): Iface => ({
  n: r.label, key: r.key, v: r.canonical?.version ?? r.version ?? '', cat: r.category ?? '', fam: r.family ?? '',
  adapters: r.canonical?.adapters ?? [], offerings: r.canonical?.offerings ?? [],
});

// The interfaces the catalog lists, or null when Pacto could not read them (unknown, never none).
export const readInterfaces = (): Promise<Iface[] | null> =>
  cached('canonical:interfaces', () => api.fleetEntities({ kinds: ['interface'], limit: LIMIT }).then((l) => (l.entities ?? []).map(ifaceOf), () => null));

// confOf: an adapter's conformance state as its tone and word, the server's (pkg/facts States conformance.state, RC06):
// only conformant is fine, notConformant is a contradiction and anything else is unknown, never fine
export const confOf = (s?: string) => markOf('conformance.state', s);
// cold test 14 M23: what an adapter writes by its kind's name (PostgreSQL), never its API group and version
// ('catalog.pacto.trianalab.io/v1 PostgreSQL'), which stays in the row's title
export const kindLabel = (target: string) => target.trim().split(/[\s/]+/).pop() ?? '';
// cold test 14 M23: an offering's settings in words: what teams can change, and what its owner fixed
export const settingsWords = (fixed: number, tune: number) => [tune ? `${tune} ${tune > 1 ? 'settings' : 'setting'} teams can change` : 'nothing teams can change', fixed ? `${fixed} fixed by its owner` : ''].filter(Boolean).join(', ');

// The bindings of the offerings named, keep()-filtered, and the offerings whose detail did not answer.
export async function bindingsOf(offerings: readonly string[], keep: (b: Binding) => boolean): Promise<{ bindings: CanonicalPage['bindings']; unread: string[] }> {
  const out: CanonicalPage['bindings'] = []; const unread: string[] = [];
  await Promise.all(offerings.map(async (o) => {
    const d = await cached(`canonical:off:${o}`, () => Promise.resolve().then(() => api.fleetEntityDetail('offering', o)).catch(() => null));
    const impl = d?.entity.implementation;
    if (!impl || impl.unread) { unread.push(o); return; }
    for (const b of impl.adapters) if (keep(b)) out.push({ offering: o, b });
  }));
  out.sort((x, y) => x.offering.localeCompare(y.offering) || (x.b.environment ?? '').localeCompare(y.b.environment ?? '') || (x.b.class ?? '').localeCompare(y.b.class ?? ''));
  return { bindings: out, unread: unread.sort() };
}

// An interface's or an adapter's page by its name, key or (an adapter) its adapter key, the name an offering's binding
// links it by, or null when none has it.
export function readCanonical(kind: 'interface' | 'adapter', name: string): Promise<CanonicalPage | null> {
  return cached(`canonical:${kind}:${name}`, async () => {
    const l = await api.fleetEntities({ kinds: [kind], text: name, limit: 20 });
    const rs = l.entities ?? [];
    const r = rs.find((x) => x.label === name) ?? rs.find((x) => x.key === name) ?? rs.find((x) => kind === 'adapter' && x.canonical?.adapter === name);
    if (!r) return null;
    const d = await api.fleetEntityDetail(kind, r.key).catch(() => null);
    const e = d?.entity ?? r;
    const facts = e.canonical ?? {};
    const key = facts.adapter ?? '';
    const { bindings, unread } = await bindingsOf(facts.offerings ?? [], (b) => kind === 'interface' || (!!key && b.adapter === key));
    return {
      kind, n: e.label, key: e.key, v: facts.version ?? e.version ?? '', cat: e.category ?? '', fam: e.family ?? '', summary: e.summary ?? '', owner: e.owner ?? '', facts,
      bindings, unread, asOf: d?.meta.asOf ?? l.meta?.asOf ?? '', partial: !d || unread.length > 0 || d.meta.completeness === 'partial',
    };
  });
}

// The adapters an offering may bind for an interface (#600 M15l D6), as the binding editor offers them: each adapter the
// interface names, with the reference of its newest block, and every other reference a binding of it already uses.
// Empty when Pacto could not read them: the editor then takes a reference typed by hand.
// conf: its conformance where the offering binds it, the same state its How it is built row reads ('' when none binds it)
export type AdapterChoice = { label: string; ref: string; version: string; conf?: string };
// the version a reference names (repo:1.1.0@sha256:…), '' when it names none
export const refVersion = (ref: string) => /:([^:@/]+)@sha256:/.exec(ref)?.[1] ?? '';
// choicesOf (builder round 10 C21): one entry per adapter identity, its digest, labelled with its name and version, in
// name then version order; a reference seen twice (a block and a binding of it) is one entry, and two versions of one
// adapter are two entries that say which is which.
// R15-fields: the version order is the served one (order: newestFirst over POST /api/versions/order, pkg/semver), oldest
// first; a version outside it (not semver) after every ordered one. Never a comparison made here.
export function choicesOf(xs: readonly { name: string; ref: string; version?: string; conf?: string }[], order: readonly string[]): AdapterChoice[] {
  const digest = (r: string) => r.slice(r.indexOf('@sha256:') + 1) || r;
  const by = new Map<string, AdapterChoice>();
  for (const x of xs) {
    const v = x.version || refVersion(x.ref), k = digest(x.ref), had = by.get(k), conf = x.conf || had?.conf;
    if (!had || (!had.version && v)) by.set(k, { label: v ? `${x.name} ${v}` : x.name, ref: had?.ref ?? x.ref, version: v, ...(conf ? { conf } : {}) });
    else if (conf && !had.conf) had.conf = conf;
  }
  const at = (c: AdapterChoice) => { const i = order.indexOf(c.version); return i < 0 ? Infinity : -i; };
  const name = (c: AdapterChoice) => (c.version ? c.label.slice(0, -c.version.length - 1) : c.label);
  return [...by.values()].sort((a, b) => name(a).localeCompare(name(b)) || at(a) - at(b) || 0);
}
export function adapterChoices(iface: string): Promise<AdapterChoice[]> {
  return cached(`canonical:choices:${iface}`, async () => {
    const [c, l] = await Promise.all([readCanonical('interface', iface).catch(() => null), api.blockList({ kind: 'adapter' }).catch(() => null)]);
    const tail = (k: string) => k.slice(k.lastIndexOf('/') + 1);
    const xs: { name: string; ref: string; version?: string; conf?: string }[] = [];
    // one name per adapter repository: the adapter key its bindings use, else its block's name
    const repo = (r: string) => r.replace(/^oci:\/\//, '').replace(/[:@].*$/, ''), named = new Map<string, string>();
    for (const x of c?.bindings ?? []) if (x.b.ref && x.b.adapter) named.set(repo(x.b.ref), tail(x.b.adapter));
    for (const k of c?.facts.adapters ?? []) { const b = (l?.blocks ?? []).find((x) => x.name === tail(k)); if (b) xs.push({ name: named.get(repo(b.ref)) ?? tail(k), ref: b.ref }); }
    for (const x of c?.bindings ?? []) if (x.b.ref) xs.push({ name: named.get(repo(x.b.ref)) ?? x.b.ref, ref: x.b.ref, version: x.b.version, conf: x.b.conformance?.state });
    // an order Pacto could not read leaves the versions of one adapter in the order read, never one judged here
    return choicesOf(xs, await newestFirst(xs.map((x) => x.version || refVersion(x.ref))).catch(() => []));
  }).catch(() => []);
}

// What a new offering built on interface n needs (#600 M16 phase 13b-2, From an interface): the interface's reference
// pinned by digest, as an offering that implements it binds it, and the adapters it may bind. null when no offering Pacto
// reads implements it yet, so its pinned reference is unknown.
export async function interfaceStart(n: string): Promise<{ ref: string; adapters: AdapterChoice[] } | null> {
  const c = await readCanonical('interface', n).catch(() => null);
  for (const o of c?.facts.offerings ?? []) {
    const d = await cached(`canonical:off:${o}`, () => Promise.resolve().then(() => api.fleetEntityDetail('offering', o)).catch(() => null));
    const ref = d?.entity.implementation?.interface.ref ?? '';
    if (ref.includes('@sha256:')) return { ref, adapters: await adapterChoices(n) };
  }
  // R10-06 (RC64): an interface no offering implements yet is still published: its own block, pinned by digest
  const b = (await api.blockList({ kind: 'interface' }).catch(() => null))?.blocks?.find((x) => x.name === n);
  if (b?.ref?.includes('@sha256:')) return { ref: b.ref.startsWith('oci://') ? b.ref : `oci://${b.ref}`, adapters: await adapterChoices(n) };
  return null;
}

// An interface family as a person reads it: the schema's camelCase in words ('keyValue' -> 'key value').
export const famLabel = (f: string) => f.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase();

// The categories and families the filters offer, from the interfaces read, sorted.
export function facetsOf(ifaces: readonly Iface[] | null): { cats: string[]; fams: string[] } {
  const s = (xs: string[]) => [...new Set(xs.filter(Boolean))].sort();
  return { cats: s((ifaces ?? []).map((i) => i.cat)), fams: s((ifaces ?? []).map((i) => i.fam)) };
}

// The offerings grouped by their interface's category and family, in that order; the ones that implement no interface
// last, under ''. One group when none implements an interface.
export function groupsOf<T extends { cat?: string; fam?: string }>(os: readonly T[]): { label: string; items: T[] }[] {
  const by = new Map<string, T[]>();
  for (const o of os) { const k = o.cat ? `${o.cat}${o.fam ? ` · ${o.fam}` : ''}` : ''; by.set(k, [...(by.get(k) ?? []), o]); }
  return [...by].sort(([a], [b]) => (a === '' ? 1 : b === '' ? -1 : a.localeCompare(b))).map(([label, items]) => ({ label, items }));
}

// The binding edit per environment (OfferingEditPaths through block-plan): the adapter reference an environment binds, or
// the default one with no environment. An empty ref drops the environment's override.
// platformFields (builder round 10 B6): the form an offering's binding fills for one adapter, from that adapter's input
// schema: its platform-owned fields (x-pacto-owner: platform), each with no default required, as the plan judges them
// (validation.BindingValueFindings). A consumer-owned field is the consumer's, never the binding's.
export type FieldSchema = { type?: string | string[]; properties?: Record<string, FieldSchema>; required?: string[]; default?: unknown; 'x-pacto-owner'?: string; [k: string]: unknown };
export function platformFields(s: FieldSchema | null | undefined): FieldSchema {
  const props = Object.fromEntries(Object.entries(s?.properties ?? {}).filter(([, p]) => p['x-pacto-owner'] === 'platform'));
  const required = Object.keys(props).filter((k) => props[k].default === undefined || (s?.required ?? []).includes(k)).sort();
  return { type: 'object', properties: props, ...(required.length ? { required } : {}) };
}
// bindingValues: the form's values as edit paths, at adapters.<env>.values.<field> or adapterValues.<field>
export const bindingValues = (env: string, values: Record<string, unknown>): Record<string, unknown> =>
  Object.fromEntries(Object.entries(values).map(([k, v]) => [`${env ? `adapters.${env}.values.` : 'adapterValues.'}${k}`, v]));

export function bindingEdit(env: string, ref: string): Record<string, unknown> {
  return env ? { [`adapters.${env}.ref`]: ref.trim() || null } : { adapter: ref.trim() };
}

// How it is provided (#600 M16 phase 10; builder round 10 C26): one row per binding the producers file holds, so each
// environment override and class override is its own row (test on cloudnativepg 1.1.1 is never folded into the default
// on 1.1.0). The default binding serves every environment no override takes ('every environment, except prod'), an
// override names its environment ('prod only'). envs holds the environments the row's Change adapter edits ('' for the
// default binding; none for a class override); values is the platform values set beside it.
export type Provided = { key: string; adapter: string; version: string; ref: string; where: string; envs: string[]; target: string; conf: Binding['conformance']; values: Record<string, unknown> };
// scopeWords is the one scope formatter (cold test 13 C23, 14 C16) a binding row and its Change adapter dialog both read:
// the default binding says it is the default and which environments override it, an override names its environment.
export function scopeWords(impl: Pick<Implementation, 'adapters'>, env: string): string {
  if (env) return `Override for ${env}`;
  const named = [...new Set(impl.adapters.filter((b) => !b.class).map((b) => b.environment ?? '').filter(Boolean))];
  return `Default, every environment${named.length ? ` except ${andList(named)}` : ''}`;
}
export function providedBy(impl: Pick<Implementation, 'adapters'>): Provided[] {
  const seen = new Set<string>(), out: Provided[] = [];
  for (const b of impl.adapters) {
    const env = b.environment ?? '', key = `${env}|${b.class ?? ''}|${b.adapter || b.ref}`;
    if (seen.has(key)) continue;
    seen.add(key);
    const scope = scopeWords(impl, env);
    out.push({ key, adapter: b.adapter || '', version: b.version ?? '', ref: b.ref, where: b.class ? `class ${b.class}, ${env ? `in ${env}` : 'every environment'}` : scope,
      envs: b.class ? [] : [env], target: b.target ?? '', conf: b.conformance, values: (b.values ?? {}) as Record<string, unknown> });
  }
  return out;
}

// confWords: a binding's conformance in plain words, never the kit's own (builder round 10 C26: "render or live leg failed")
// choiceWord (cold test 15 C14, r14 C17): an adapter option in the dropdown says whether it is proven, in the How it is built
// row's words, so a non-conformant one is never offered as if it were fine
// (pkg/facts States conformance.choice, conformance.row, RC06)
export const choiceWord = (c: Pick<AdapterChoice, 'label' | 'conf'>): string => `${c.label} · ${wordOf('conformance.choice', c.conf)}`;
export const confWords = (s?: string): string => wordOf('conformance.row', s);
