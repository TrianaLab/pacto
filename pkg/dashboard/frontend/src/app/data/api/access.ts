// Access between services (#452 composable blocks): who may send to a service through a use (x-pacto-service), read from
// data only. servingServices lists the services that serve a name: the catalog offerings whose block get names it among
// what they serve, then the services that use one of them. askForAccess stores a person's draft on the named service
// that adds the allow entry a UseNotAllowed refusal names (its next step), which that service's owner reviews and
// publishes; accessAsks finds those drafts on a service and who each one admits.
import { api, type BlockDraftList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { catalog, usersOf } from './offerings.ts';
import { publishedOf, planDeltas } from '../deltaWords.ts';
import { parseYaml } from '../../yaml.ts';
import { propose } from '../../kit/propose.ts';
import type { SendsHere } from './entity.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];
export type AccessNext = { draft?: string; set?: string };

// A service key as a person reads it: <domain>/<name>, or the name alone in the default domain
export const keyLabel = (key: string) => key.split('/').map(decodeURIComponent).join('/');
const nameOfKey = (key: string) => decodeURIComponent(key.split('/').pop() ?? key);
// Each service key as an allow entry names it, <business domain>/<name>, for the keys Pacto reads a business domain of;
// any other keeps keyLabel. ponytail: one lookup per key, so a page asks only for the rows it draws.
export async function domainLabels(keys: readonly string[]): Promise<Record<string, string>> {
  const out: Record<string, string> = {};
  await Promise.all(keys.map(async (k) => {
    const n = nameOfKey(k), l = await cached(`svc-key:${n}`, () => api.fleetEntities({ kinds: ['service'], name: n, limit: 5 })).catch(() => null);
    const bd = l?.entities?.find((e) => e.key === k)?.businessDomain;
    if (bd) out[k] = `${bd}/${n}`;
  }));
  return out;
}

// The services that serve name, sorted; null when the catalog could not be read.
// ponytail: one block get per declared offering of the catalog, cached per reference; a server query of who serves a
// name when catalogs grow to hundreds of offerings.
export async function servingServices(name: string): Promise<string[] | null> {
  const c = await catalog().catch(() => null);
  if (!c) return null;
  const offs = c.offerings.filter((o) => o.prov === 'declared' && o.ref);
  const hit = await Promise.all(offs.map((o) => cached(`block:serves:${o.ref}`, () => api.blockGet({ ref: o.ref! })).then((d) => (d.serves ?? []).some((s) => s.name === name), () => false)));
  const users = await Promise.all(offs.filter((_, i) => hit[i]).map((o) => usersOf(o.key).catch(() => undefined)));
  return [...new Set(users.flatMap((u) => (u ?? []).map((x) => x.n)))].sort();
}

// What a UseNotAllowed refusal's next step says: the service whose allow list is missing the entry, the configuration
// and path of that list and the entry; null when next names no such change.
export function accessOf(next: AccessNext | undefined): { named: string; cfg: string; path: string; entry: string; who: string } | null {
  const m = /^([^.]+)\.(.+)\+=(.+)$/.exec(next?.set ?? '');
  const named = (next?.draft ?? '').replace(/^service\//, '');
  if (!m || !named) return null;
  // the entry is <domain>/<service>, with @<environment> when it reaches another one: the service is what a person names
  return { named, cfg: m[1], path: m[2], entry: m[3], who: m[3].split('@')[0].split('/').pop() ?? m[3] };
}

// Ask for access: a draft on the named service that adds the entry to its allow list, kept for its owner to review
// (POST /api/block/drafts/ask). The configuration is written again whole (remove, then add), with its published values
// and the entry added; an entry the list already holds is not added twice. Throws when Pacto cannot read the published
// service or the configuration.
export async function askForAccess(next: AccessNext): Promise<string> {
  const a = accessOf(next);
  if (!a) throw new Error('the refusal names no allow entry to ask for');
  const text = (await publishedOf('service', a.named)) || (await (await import('./composed.ts')).contractOf(a.named));
  const doc = text ? (parseYaml(text) as { configurations?: { name: string; ref?: string; configuration?: string; required?: boolean; values?: Record<string, unknown> }[] }) : null;
  const cfg = doc?.configurations?.find((c) => c.name === a.cfg);
  if (!cfg) throw new Error(`Pacto could not read the configuration ${a.cfg} of ${a.named}`);
  const values = structuredClone(cfg.values ?? {});
  const keys = a.path.split('.');
  let at: Record<string, unknown> = values;
  for (const k of keys.slice(0, -1)) at = (at[k] && typeof at[k] === 'object' ? at[k] : (at[k] = {})) as Record<string, unknown>;
  const list = Array.isArray(at[keys.at(-1)!]) ? (at[keys.at(-1)!] as unknown[]) : [];
  at[keys.at(-1)!] = list.includes(a.entry) ? list : [...list, a.entry];
  return propose([{ kind: 'service', name: a.named, edit: { remove_configuration_refs: [cfg.name], add_configuration_refs: [{ name: cfg.name, ...(cfg.ref ? { ref: cfg.ref } : {}), ...(cfg.configuration ? { configuration: cfg.configuration } : {}), ...(cfg.required != null ? { required: cfg.required } : {}), values }] } }]);
}

// The asks for access waiting on service svc: each pending draft on it whose changes add an entry naming a service that
// sends to it (sendsHere) and is not admitted yet. One plan per draft on svc, as Pending drafts' See the changes reads it.
export type Ask = { id: string; entry: string; notPublishable?: string };
const ENTRY = /^[a-z0-9-]+\/([a-z0-9-]+)(@[a-z0-9-]+)?$/;
export async function accessAsks(svc: string, sends: readonly SendsHere[], drafts: readonly Draft[]): Promise<Ask[]> {
  const waiting = new Set(sends.filter((s) => s.admitted !== true).map((s) => nameOfKey(s.service)));
  const mine = drafts.filter((d) => d.kind === 'service' && d.name === svc);
  if (!waiting.size || !mine.length) return [];
  const tokens = (v: string) => v.split(/[\s,[\]"']+/).filter((t) => ENTRY.test(t));
  const out: Ask[] = [];
  for (const d of mine) {
    const deltas = await cached(`access:plan:${d.id}`, () => api.blockDraftPlan(d.id).then(planDeltas)).catch(() => []);
    for (const x of deltas) {
      const was = new Set(tokens(x.from));
      for (const t of tokens(x.to)) if (!was.has(t) && waiting.has(ENTRY.exec(t)![1]) && !out.some((o) => o.id === d.id && o.entry === t)) out.push({ id: d.id, entry: t, ...(d.notPublishable ? { notPublishable: d.notPublishable } : {}) });
    }
  }
  return out;
}
