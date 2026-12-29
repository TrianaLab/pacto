// Access between services (#452 composable blocks): who may send to a service through a use (a served use slot), every
// fact the server's. servingServices lists the services that serve a name (GET /api/fleet/entities?serves). askForAccess
// stores a person's draft on the named service with the edit a UseNotAllowed refusal's next step serves, which that
// service's owner reviews and publishes; accessAsks finds those drafts on a service by the entries each one's plan adds.
import { api, type BlockDraftList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { propose } from '../../kit/propose.ts';
import type { SendsHere } from './entity.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];
// a UseNotAllowed refusal's next step as the server serves it (refusal.Call): the service, the entry and the edit
export type AccessNext = { service?: string; edit?: string };

// The services that serve name, by the server's one rule (fleet serves: a configuration of their newest revision whose
// interface serves it), in name order; null when the fleet could not be read.
export async function servingServices(name: string): Promise<string[] | null> {
  const l = await cached(`serves:${name}`, () => api.fleetEntities({ kinds: ['service'], serves: name, sort: 'name', limit: 500 })).catch(() => null);
  return l ? (l.entities ?? []).map((e) => e.label) : null;
}

// Ask for access: a draft on the named service that adds the entry to its allow list, kept for its owner to review
// (POST /api/block/drafts/ask). The edit is the server's (the refusal's next step, as JSON: its configuration written
// again with the entry appended), proposed as served; a next step that names no such edit asks nothing.
export async function askForAccess(next: AccessNext): Promise<string> {
  if (!next.service || !next.edit) throw new Error('the refusal names no allow entry to ask for');
  return propose([{ kind: 'service', name: next.service, edit: JSON.parse(next.edit) }]);
}

// The asks for access waiting on service svc: each pending draft on it whose plan adds an allow entry (plan.admits) for a
// service that sends to it and is not admitted yet, matched by the label the server serves both under. One plan per
// draft on svc, as Pending drafts' See the changes reads it.
export type Ask = { id: string; entry: string; notPublishable?: string };
export async function accessAsks(svc: string, sends: readonly SendsHere[], drafts: readonly Draft[]): Promise<Ask[]> {
  const waiting = new Set(sends.filter((s) => s.admitted !== true).map((s) => s.label));
  const mine = drafts.filter((d) => d.kind === 'service' && d.name === svc);
  if (!waiting.size || !mine.length) return [];
  const out: Ask[] = [];
  for (const d of mine) {
    const admits = await cached(`access:plan:${d.id}`, () => api.blockDraftPlan(d.id).then((p) => p.admits ?? [])).catch(() => []);
    for (const a of admits) if (waiting.has(a.admits)) out.push({ id: d.id, entry: a.entry, ...(d.notPublishable ? { notPublishable: d.notPublishable } : {}) });
  }
  return out;
}
