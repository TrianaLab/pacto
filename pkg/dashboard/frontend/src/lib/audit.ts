/**
 * The Audit log (#600 P31b, amendment 26i): what the page derives from the URL and from
 * /api/audit. Pure, no runes, so every rule here has a Vitest.
 */
import type { AuditPage, AuditQuery } from './api.ts';
import { timeBounds, isoMinute } from './timeRange.ts';

/** An instant as RFC 3339, the form /api/audit and pacto fleet audit read. */
const rfc = (ms: number) => isoMinute(ms).replace('Z', ':00Z');

export type AuditEvent = NonNullable<AuditPage['events']>[number];

/** The multi-select filters, URL key to /api/audit query key. */
export const AUDIT_FILTERS = [
  { key: 'registry', label: 'Registry', everything: 'Every registry' },
  { key: 'kind', label: 'Object type', everything: 'Every type' },
  { key: 'action', label: 'Action', everything: 'Every action' },
  { key: 'actor', label: 'Actor', everything: 'Everyone' },
  { key: 'object', label: 'Service or block', everything: 'Every service and block' },
  { key: 'verdict', label: 'Signature', everything: 'Every signature state' },
] as const;
export type AuditFilterKey = (typeof AUDIT_FILTERS)[number]['key'];

/** The facet list of each filter in the answer. */
export const FACET_OF: Record<AuditFilterKey, keyof AuditPage['facets']> = {
  registry: 'registries', kind: 'kinds', action: 'actions', actor: 'actors', object: 'objects', verdict: 'verdicts',
};

/** A comma-separated URL value as a list; empty is every value. */
export const listOf = (v: string | undefined): string[] => (v ? v.split(',').filter(Boolean) : []);

/** The /api/audit query of the page's URL params, the time range included (default 30 days). */
export function auditQuery(params: Record<string, string>, now: number = Date.now()): AuditQuery {
  const q: AuditQuery = {};
  for (const f of AUDIT_FILTERS) {
    const l = listOf(params[f.key]);
    if (l.length) (q as Record<string, unknown>)[f.key] = l;
  }
  const b = timeBounds(params.range, now, '30d');
  if (b.from !== undefined) q.since = rfc(b.from);
  if (b.to !== undefined) q.until = rfc(b.to);
  if (params.match) q.match = params.match;
  if (params.cursor) q.cursor = params.cursor;
  return q;
}

/** Words for each verdict, never colour alone: tone and glyph go with them. */
export const VERDICT: Record<string, { label: string; tone: 'ok' | 'warn' | 'err' | 'neutral'; glyph: string }> = {
  verified: { label: 'verified by a trusted publisher', tone: 'ok', glyph: '✓' },
  unsigned: { label: 'unsigned', tone: 'neutral', glyph: '?' },
  invalid: { label: 'invalid: the signature does not match the content', tone: 'err', glyph: '✕' },
  untrusted: { label: 'signed, but the signer is not a trusted publisher', tone: 'warn', glyph: '▲' },
  unknown: { label: 'unknown: Pacto could not judge the signature', tone: 'neutral', glyph: '?' },
  dangling: { label: 'dangling: the subject is gone', tone: 'err', glyph: '✕' },
};

/** The filter labels of the verdict facet values. */
export const VERDICT_OPTION: Record<string, string> = {
  verified: 'verified', unsigned: 'unsigned', invalid: 'invalid', untrusted: 'signer not trusted', unknown: 'unknown', dangling: 'dangling (subject missing)',
};

/** A short name for an artifact type: the word Pacto writes it under, or the type itself. */
export function kindLabel(kind: string): string {
  const m = kind.match(/^application\/vnd\.pacto\.(?:block\.)?([a-z-]+)\./);
  if (m) return m[1] === 'bundle' ? 'contract' : m[1];
  if (kind.includes('sigstore')) return 'signature';
  return kind;
}

/** The version an event names: its first tag that reads like one, or its short digest. */
export function versionOf(e: AuditEvent): string {
  return (e.tags ?? []).find((t) => /^v?\d/.test(t)) ?? shortDigest(e.digest);
}

export const shortDigest = (d: string): string => d.replace(/^sha256:/, '').slice(0, 12);

/** An actor as two parts: who acted, and the person an agent acted on behalf of. */
export function actorParts(actor: string): { who: string; onBehalfOf: string } {
  const [who, onBehalfOf = ''] = (actor || 'unknown actor').split(' on behalf of ');
  return { who, onBehalfOf };
}

/** A problem the Chain view steps between: a dangling referrer or a signature that does not hold. */
export const isProblem = (e: AuditEvent): boolean => !!e.dangling || e.verdict === 'invalid' || e.verdict === 'untrusted' || (!e.subject && e.verdict === 'unsigned');

export interface Chain {
  key: string;
  object: string;
  kind: string;
  registry: string;
  /** Artifacts oldest first, each with the referrers on this page that refer to it. */
  blocks: { event: AuditEvent; referrers: AuditEvent[] }[];
  /** Referrers whose subject is not on this page: gone (dangling) or outside the filters. */
  loose: AuditEvent[];
}

/**
 * chains groups a page of events per object and repository: each artifact is a block
 * addressed by its digest, the referrers hang under their subject, and a referrer whose
 * subject is not among them is loose (dangling when the registry says it is gone).
 */
export function chains(events: AuditEvent[], onlyProblems = false): Chain[] {
  const by = new Map<string, Chain>();
  const sorted = [...events].sort((a, b) => Date.parse(a.time) - Date.parse(b.time));
  for (const e of sorted) {
    const key = `${e.registry}/${e.repository}|${e.object ?? ''}`;
    const c = by.get(key) ?? { key, object: e.object || e.repository, kind: '', registry: e.registry, blocks: [], loose: [] };
    by.set(key, c);
    if (!e.subject) {
      c.blocks.push({ event: e, referrers: [] });
      c.kind ||= kindLabel(e.kind);
    }
  }
  for (const e of sorted) {
    if (!e.subject) continue;
    const c = by.get(`${e.registry}/${e.repository}|${e.object ?? ''}`)!;
    const subject = c.blocks.find((b) => b.event.digest === e.subject);
    if (subject) subject.referrers.push(e);
    else c.loose.push(e);
  }
  const out = [...by.values()].map((c) => ({ ...c, kind: c.kind || kindLabel(c.loose[0]?.kind ?? '') }));
  const last = (c: Chain) => Math.max(...[...c.blocks.map((b) => b.event), ...c.loose].map((e) => Date.parse(e.time)));
  return out
    .filter((c) => !onlyProblems || c.blocks.some((b) => isProblem(b.event) || b.referrers.some(isProblem)) || c.loose.some(isProblem))
    .sort((a, b) => last(b) - last(a));
}

const slug = (x: string) => x.toLowerCase().replace(/^agent:/, 'agent-').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 24);

/** The export file name: every applied filter and the time range, so the file says what it holds. */
export function exportName(params: Record<string, string>, ext: 'ndjson' | 'csv', now: number = Date.now()): string {
  const parts = AUDIT_FILTERS.flatMap((f) => {
    const l = listOf(params[f.key]);
    return l.length ? [`${f.key}-${l.map(slug).join('+')}`] : [];
  });
  if (params.match) parts.push(`match-${slug(params.match)}`);
  const b = timeBounds(params.range, now, '30d');
  const day = (ms: number | undefined) => (ms === undefined ? 'start' : new Date(ms).toISOString().slice(0, 10));
  parts.push(`${day(b.from)}..${day(b.to ?? now)}`);
  return `pacto-audit_${parts.join('_')}.${ext}`;
}

/** The pacto fleet audit command of the applied filters, for the Code affordance. */
export function auditCommand(params: Record<string, string>): string {
  const flags = AUDIT_FILTERS.flatMap((f) => (params[f.key] ? [`--${f.key} ${params[f.key]}`] : []));
  if (params.match) flags.push(`--match ${params.match}`);
  const b = timeBounds(params.range, Date.now(), '30d');
  if (b.custom) {
    if (b.from !== undefined) flags.push(`--since ${rfc(b.from)}`);
    if (b.to !== undefined) flags.push(`--until ${rfc(b.to)}`);
  } else if (b.preset && b.preset !== 'all') flags.push(`--since ${b.preset}`);
  return ['pacto fleet audit', ...flags, '--format ndjson'].join(' ');
}

/**
 * The action groups the volume strip stacks, in drawing order (bottom first). An
 * action Pacto does not name here, or none, counts as the last group.
 */
export const ACTION_GROUPS = [
  { key: 'pub', label: 'published, signed, imported or evidence', tone: 'info', actions: ['published', 'signed', 'imported', 'evidence recorded', 'exported', 'proposed'] },
  { key: 'ok', label: 'approved, promoted or provisioned', tone: 'ok', actions: ['approved', 'promoted', 'provisioned', 'operated', 'gate verdict'] },
  { key: 'warn', label: 'held', tone: 'warn', actions: ['held', 'changed without a plan'] },
  { key: 'err', label: 'refused', tone: 'err', actions: ['refused'] },
  { key: 'neutral', label: 'retired, deleted or anything else', tone: 'neutral', actions: [] as string[] },
] as const;

/** The index in ACTION_GROUPS of an action. */
export function groupOf(action: string | undefined): number {
  const i = ACTION_GROUPS.findIndex((g) => (g.actions as readonly string[]).includes(action ?? ''));
  return i < 0 ? ACTION_GROUPS.length - 1 : i;
}

export interface StripDay { day: number; count: number; groups: number[] }

/** The day buckets of the volume strip, oldest first, each split by action group, with a zero for a day without events. */
export function stripDays(buckets: AuditPage['buckets'] | null | undefined, days = 30, now: number = Date.now()): StripDay[] {
  const end = Math.floor(now / 86_400_000);
  const by = new Map((buckets ?? []).map((b) => [Math.floor(Date.parse(b.day) / 86_400_000), b]));
  return Array.from({ length: days }, (_, i) => {
    const d = end - days + 1 + i;
    const b = by.get(d);
    const groups = ACTION_GROUPS.map(() => 0);
    let split = 0;
    for (const a of b?.actions ?? []) { groups[groupOf(a.value)] += a.count; split += a.count; }
    groups[groups.length - 1] += Math.max(0, (b?.count ?? 0) - split); // the actions past the facet cap
    return { day: d * 86_400_000, count: b?.count ?? 0, groups };
  });
}

/**
 * The revisions next to an event inside its chain on this page: the artifact before
 * and after it, and for a referrer the artifact it refers to. A Chain zoom steps
 * through them without going back to the chain.
 */
export function neighbours(events: AuditEvent[], e: AuditEvent): { prev?: AuditEvent; next?: AuditEvent; up?: AuditEvent } {
  const c = chains(events).find((x) => x.blocks.some((b) => b.event.digest === (e.subject || e.digest)) || x.loose.some((r) => r.digest === e.digest));
  if (!c) return {};
  const i = c.blocks.findIndex((b) => b.event.digest === (e.subject || e.digest));
  if (i < 0) return {};
  return { prev: c.blocks[i - 1]?.event, next: c.blocks[i + 1]?.event, up: e.subject ? c.blocks[i].event : undefined };
}

export interface SavedView { name: string; hash: string }
const SAVED_KEY = 'pacto-audit-views';
const MAX_SAVED = 6;

/** A saved view's name: its filters and range in words, or Everything. */
export function viewName(params: Record<string, string>): string {
  const parts = AUDIT_FILTERS.flatMap((f) => listOf(params[f.key]).map((v) => (f.key === 'verdict' ? VERDICT_OPTION[v] ?? v : f.key === 'kind' ? kindLabel(v) : v)));
  if (params.match) parts.push(params.match);
  const b = timeBounds(params.range, Date.now(), '30d');
  parts.push(b.custom ? `${new Date(b.from ?? 0).toISOString().slice(0, 10)} to ${b.to === undefined ? 'now' : new Date(b.to).toISOString().slice(0, 10)}` : b.preset === 'all' ? 'all time' : `last ${b.preset ?? '30d'}`);
  return parts.join(' · ');
}

/** The saved views of this browser, newest first; a store that cannot be read is none. */
export function readSavedViews(store: Pick<Storage, 'getItem'> | null = globalThis.localStorage ?? null): SavedView[] {
  try {
    const v: unknown = JSON.parse(store?.getItem(SAVED_KEY) ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is SavedView => typeof x?.name === 'string' && typeof x?.hash === 'string' && x.hash.startsWith('#/audit')).slice(0, MAX_SAVED) : [];
  } catch {
    return [];
  }
}

/** Saves a view first, replacing one of the same name; returns the list it kept. */
export function saveView(view: SavedView, store: Pick<Storage, 'getItem' | 'setItem'> | null = globalThis.localStorage ?? null): SavedView[] {
  const out = [view, ...readSavedViews(store).filter((v) => v.name !== view.name)].slice(0, MAX_SAVED);
  try { store?.setItem(SAVED_KEY, JSON.stringify(out)); } catch { /* a private window: the view lasts this page only */ }
  return out;
}

/** The most objects an entity's Audit log section asks about: the object and its first children. */
export const AUDIT_SECTION_OBJECTS = 20;

/** What an entity's Audit log section reads: the objects (io.pacto.object) and, for a revision, its name@version. */
export interface AuditScope { objects: string[]; total: number; match?: string; label: string }

interface Ref { label?: string; key?: string; version?: string }
interface Detail {
  entity?: Ref & { kind?: string };
  revision?: { service?: Ref } | null;
  target?: { service?: Ref } | null;
  owner?: { services?: { items?: Ref[] | null; total?: number } } | null;
  domain?: { services?: { items?: Ref[] | null; total?: number } } | null;
}

/**
 * auditScope is the Audit log section of an entity view (#600 amendment 2026-11-29): the
 * events about the object and its children. A service, offering, external system or data
 * source is its own object; a revision is its service at its version; a target is its
 * service; an owner and a domain are their services, the first AUDIT_SECTION_OBJECTS of
 * `total`. Null when the view names no object.
 */
export function auditScope(d: Detail): AuditScope | null {
  const e = d.entity;
  if (!e) return null;
  const one = (name: string | undefined, label = name, match?: string): AuditScope | null =>
    name ? { objects: [name], total: 1, label: label ?? name, ...(match ? { match } : {}) } : null;
  const many = (p: { items?: Ref[] | null; total?: number } | undefined): AuditScope | null => {
    const names = (p?.items ?? []).map((r) => r.label ?? '').filter(Boolean).slice(0, AUDIT_SECTION_OBJECTS);
    return names.length ? { objects: names, total: Math.max(p?.total ?? 0, names.length), label: e.label ?? e.key ?? '' } : null;
  };
  if (d.revision) {
    const svc = d.revision.service?.label;
    return one(svc, e.label, svc && e.version ? `${svc}@${e.version}` : undefined);
  }
  if (d.target) return one(d.target.service?.label, e.label);
  if (d.owner) return many(d.owner.services);
  if (d.domain) return many(d.domain.services);
  return one(e.kind === 'service' || e.kind === 'external' ? e.label : e.key, e.label);
}

/**
 * An actor as the dashboard names it (Decision 12 of #640): an agent reads "an agent",
 * its name in the title, followed by the person it acted for.
 */
export function actorLabel(actor: string): { who: string; title: string; onBehalfOf: string } {
  const { who, onBehalfOf } = actorParts(actor);
  const agent = who.match(/^agent:(.+)$/);
  return agent ? { who: 'an agent', title: agent[1], onBehalfOf } : { who, title: who, onBehalfOf };
}

/** The time of day of an event, 24-hour: "09:41". */
export function clockOf(iso: string): string {
  const t = Date.parse(iso);
  return Number.isNaN(t) ? '' : new Date(t).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
}

/** The verb an actor line starts with: the event's action, capitalized ("Proposed"). */
export const actionVerb = (e: AuditEvent): string => {
  const a = e.action || kindLabel(e.kind);
  return a.charAt(0).toUpperCase() + a.slice(1);
};

/**
 * The proposed versions of an object that nothing published since, newest first
 * (Decision 9): a proposal whose version a published event names is no longer pending.
 */
export function pendingProposals(events: AuditEvent[]): AuditEvent[] {
  const published = new Set(events.filter((e) => e.action === 'published').map(versionOf));
  return events.filter((e) => e.action === 'proposed' && !e.subject && !published.has(versionOf(e)))
    .sort((a, b) => Date.parse(b.time) - Date.parse(a.time));
}

/** The OCI reference of an artifact event, the form the impact read takes. */
export const refOf = (e: AuditEvent): string => `oci://${e.registry}/${e.repository}@${e.digest}`;

/**
 * The revision a published event's revision changed from: the one just below it among
 * the service's revisions ({key, label}, label a version). Empty when the list does
 * not hold it or it is the first.
 */
export function changedFrom(revisions: { key: string; label?: string }[], key: string): string {
  const sorted = [...revisions].sort((a, b) => String(b.label ?? '').localeCompare(String(a.label ?? ''), undefined, { numeric: true }));
  const i = sorted.findIndex((r) => r.key === key);
  return i < 0 ? '' : sorted[i + 1]?.key ?? '';
}

/**
 * The refused approval an agent made on a change that delivers the artifact `to` names:
 * the newest refused event citing AgentsMayNotApprove whose subject is that digest.
 */
export function agentRefusal(events: AuditEvent[], to: string): AuditEvent | null {
  return events.find((e) => e.action === 'refused' && e.code === 'AgentsMayNotApprove' && !!e.subject && to.endsWith(e.subject)) ?? null;
}
