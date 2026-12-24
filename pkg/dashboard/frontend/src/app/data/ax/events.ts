// The one event and evidence store of a per-object section (unified audit round 6, R6-16, RC33, lane ax). Every Audit
// section (kit/AuditSection), History, a chain and an evidence notice ties each item to its exact object through
// about(): a section about payments-api lists payments-api's events, never the routine promotions of every service its
// page mentions, and a Changes tab lists the evidence about its own service, never a catalog mismatch of another. Each
// row opens its own record in the Audit log (focus= isolates it) with the way back to the object (from=).
import { drill } from '../../kit/drill.ts';
import { audVer, type AuditEvent } from '../api/audit.ts';

// Subject: what a section is about, from its ref as the CLI names it (pacto fleet audit --object <ref>). A group (team,
// domain, cluster, the platform) is about the objects the page names; every other kind is about one object.
export type Subject = { kind: string; name: string; version?: string; env?: string; group: boolean };
const GROUPS = new Set(['team', 'domain', 'cluster', 'platform', 'source', 'environment']);
export function subjectOf(ref: string, env = ''): Subject {
  const [kind, ...rest] = ref.includes('/') ? ref.split('/') : ['object', ref];
  const tail = rest.join('/');
  if (kind === 'stage') return { kind, name: rest[0] ?? '', env: rest[1] ?? env, group: false };
  if (kind === 'data') return { kind, name: tail, env, group: false };
  const [name, version] = tail.split('@');
  return { kind, name, version, env: env || undefined, group: GROUPS.has(kind) };
}

// sectionSubject: what an Audit section counts. A section that asks the log for several objects (Build's: the platform
// map, the team's services and the declared offerings) is about all of them, as its members, so its count is the
// server's total, never the events of its first object alone; members: true keeps its log on those objects, no scope chip
const OWN_MATCH = new Set(['vulnerability', 'environment', 'stage']);
// readFrom: what an own-match section read to find its rows (a vulnerability's: every event about the services it
// reaches, of which only those naming it are its rows), said beside them so the server's total is stated, never hidden
export function readFrom(s: Subject, objs: string[], total: number | undefined, kept: number): string {
  if (s.group || objs.length < 2 || total === undefined || total === kept) return '';
  return `Of the ${total.toLocaleString('en-US')} ${total === 1 ? 'event' : 'events'} about the services it reaches, ${kept.toLocaleString('en-US')} ${kept === 1 ? 'names' : 'name'} it.`;
}
export function sectionSubject(ref: string, env: string, objs: string[]): Subject & { members?: boolean } {
  const s = subjectOf(ref, env);
  // a vulnerability's, an environment's or a Stage's section keeps its own match (about), so its count stays its rows'
  return objs.length > 1 && !s.group && !OWN_MATCH.has(s.kind) ? { ...s, group: true, members: true } : s;
}

// words: every name an event carries (its object, subject, tags and code), lower-cased, for a vulnerability's own match
const words = (e: AuditEvent) => [e.object, e.subject, e.code, ...(e.tags ?? [])].filter(Boolean).map((x) => String(x).toLowerCase());

// about: whether event e is about the section's exact object. objs are the objects the page asked the log for: a
// group's members, or the one object (with its CLI aliases).
export function about(e: AuditEvent, s: Subject, objs: string[]): boolean {
  if (s.env && e.environment && e.environment !== s.env) return false;
  if (s.kind === 'environment') return e.environment === s.name;
  if (s.kind === 'vulnerability') return words(e).some((w) => w.includes(s.name.toLowerCase()));
  if (s.group) return !objs.length || objs.includes(e.object ?? '');
  if (s.kind === 'stage') return e.object === s.name && (!s.env || e.environment === s.env);
  const own = new Set([s.name, ...(objs.length === 1 ? objs : [])]);
  if (!own.has(e.object ?? '')) return false;
  return !s.version || audVer(e) === s.version;
}
export const eventsAbout = (events: readonly AuditEvent[], s: Subject, objs: string[]) => events.filter((e) => about(e, s, objs));

// recordHref: the event's own record in the Audit log, isolated (focus=, every team's events: an object's record is read
// whatever the Showing), carrying the way back to the object it was opened from
export const recordHref = (e: AuditEvent, from: { label: string; href?: string }) => drill(`#/audit?${new URLSearchParams({ focus: e.digest, ...(e.object ? { obj: e.object } : {}), show: 'all' })}`, from);

// objectAuditHref (R9-17, RC33): an object's events in the Audit log, by the exact object (obj=) and, when the page knows
// the record, its digest (focus=), never a free-text search (q=payments matched 129 events of every object naming it).
// Every "See in Audit log" link reads this, so a record opens itself and an object opens its own events only.
export const objectAuditHref = (object: string, o: { digest?: string; env?: string } = {}) =>
  `#/audit?${new URLSearchParams({ obj: object, ...(o.digest ? { focus: o.digest } : {}), ...(o.env ? { env: o.env } : {}), show: 'all' })}`;

// scopeChip: the one chip a group's log carries (a domain's 33 services are "domain payments", never 33 chips)
export const scopeChip = (s: Subject, label: string) => (s.group ? `${s.kind} ${label}` : label);

// evidenceAbout: the limitations and notices a service's Changes tab shows, about that service only: one that names
// another service's revision (name@sha256:...) belongs to that service's page
export function evidenceAbout<T extends { message?: string }>(svc: string, items: readonly T[]): T[] {
  return items.filter((x) => { const named = [...(x.message ?? '').matchAll(/([a-z0-9][a-z0-9._-]*)@sha256:/gi)].map((m) => m[1]); return !named.length || named.includes(svc); });
}
