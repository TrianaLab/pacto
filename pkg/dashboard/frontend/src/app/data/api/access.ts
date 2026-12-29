// Access between services (#452 composable blocks): who may send to a service through a use (a served use slot), read from
// data only. servingServices lists the services that serve a name: the catalog offerings whose block get names it among
// what they serve, then the services that use one of them. askForAccess stores a person's draft on the named service
// with the edit a UseNotAllowed refusal's next step serves, which that service's owner reviews and publishes; accessAsks finds those drafts on a service and who each one admits.
import { api, type BlockDraftList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { catalog, usersOf } from './offerings.ts';
import { planDeltas } from '../changeFlow.ts';
import { propose } from '../../kit/propose.ts';
import type { SendsHere } from './entity.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];
// a UseNotAllowed refusal's next step as the server serves it (refusal.Call): the service, the entry and the edit
export type AccessNext = { service?: string; edit?: string };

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

// Ask for access: a draft on the named service that adds the entry to its allow list, kept for its owner to review
// (POST /api/block/drafts/ask). The edit is the server's (the refusal's next step, as JSON: its configuration written
// again with the entry appended), proposed as served; a next step that names no such edit asks nothing.
export async function askForAccess(next: AccessNext): Promise<string> {
  if (!next.service || !next.edit) throw new Error('the refusal names no allow entry to ask for');
  return propose([{ kind: 'service', name: next.service, edit: JSON.parse(next.edit) }]);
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
