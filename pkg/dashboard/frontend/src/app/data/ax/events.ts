// The one event and evidence store of a per-object section (unified audit round 6, R6-16, RC33, lane ax). Every Audit
// section (kit/AuditSection), History, a chain and an evidence notice ties each item to its exact object through
// about(): a section about payments-api lists payments-api's events, never the routine promotions of every service its
// page mentions, and a Changes tab lists the evidence about its own service, never a catalog mismatch of another. Each
// row opens its own record in the Audit log (focus= isolates it) with the way back to the object (from=).
import { hrefFor } from '../../router.ts';
import { drill } from '../../kit/drill.ts';
import { audVer, type AuditEvent } from '../api/audit.ts';
import { referrerOfRow } from '../factRows.ts';
import type { FactRow } from '../fact.svelte.ts';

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
// R17-24 (RC33): newest first, whatever order the read answered in, so "the newest three" a section shows are the newest
export const eventsAbout = (events: readonly AuditEvent[], s: Subject, objs: string[]) => events.filter((e) => about(e, s, objs)).sort((a, b) => (Date.parse(b.time ?? '') || 0) - (Date.parse(a.time ?? '') || 0));

// recordHref (RC33): the one link to one Audit log record, by its exact id: an event's digest or the run id its decision
// records name (io.pacto.run). The log opens that record alone (focus=, every team's events: a record is read whatever the
// Showing), carrying the way back to where it was opened from when from is given; o.chain opens it in the chain view (its
// signatures and what it points to), o.obj and o.env keep the object and environment the log was narrowed to. Never a
// free-text search. auditLinks.arch.test.ts fails any Audit log address with a q key, and any that opens a record (a focus
// with a value) built anywhere but here.
// R18-10 (RC52): opening a record keeps the reader's Showing: the record is looked up by its id whatever the Showing
// (ops/area.ts reads it outside the filtered view), so the link never switches the log to Everything under the reader
export const recordHref = (id: string, from?: { label: string; href?: string }, o: { chain?: boolean; obj?: string; env?: string } = {}) => {
  const h = hrefFor('/audit', { view: o.chain ? 'chain' : '', focus: id, obj: o.obj, env: o.env });
  return from ? drill(h, from) : h;
};

// objectAuditHref (R9-17, RC33): an object's events in the Audit log, by the exact object (obj=) and, when the page knows
// the record, its digest (focus=), never a free-text search (q=payments matched 129 events of every object naming it).
// Every "See in Audit log" link reads this, so a record opens itself and an object opens its own events only.
export const objectAuditHref = (object: string, o: { digest?: string; env?: string } = {}) => (o.digest ? recordHref(o.digest, undefined, { obj: object, env: o.env }) : hrefFor('/audit', { obj: object, env: o.env, show: 'all' }));

// scopeChip: the one chip a group's log carries (a domain's 33 services are "domain payments", never 33 chips)
export const scopeChip = (s: Subject, label: string) => (s.group ? `${s.kind} ${label}` : label);

// evidenceAbout: the limitations and notices a service's Changes tab shows, about that service only: one whose revision
// is another service's (its served service field, pkg/fleet Limitation.service, R15-fields) belongs to that service's page
export function evidenceAbout<T extends { service?: string }>(svc: string, items: readonly T[]): T[] {
  return items.filter((x) => !x.service || x.service === svc);
}

// referrersOf (RC12): the referrers a figure counts are the served registry.referrers rows ('<kind> <digest>'), each dressed
// by the event the page read for it, else drawn by its kind and digest: the list is the figure's rows, never another read's
export const referrersOf = (rows: readonly FactRow[], events: readonly AuditEvent[]): AuditEvent[] => rows.map((r) => {
  const { kind, digest } = referrerOfRow(r);
  return events.find((e) => e.digest === digest) ?? ({ kind, digest } as AuditEvent);
});
