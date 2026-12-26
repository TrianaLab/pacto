// The Audit log vocabulary and the one read of an object's events (frontend-01): what an event is in words, when, who,
// where its object lives and its signature, shared by the Audit log page and every page's Audit log section.
import { identity, operationName, dayTwo, opPast, isClusterSource } from '../../kit/human.ts';
import { eventSignature } from '../flows/states.ts';
import { api, type AuditQuery } from '../../../lib/api.ts';
import { auditFilters } from './ops.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { sigOf } from '../../kit/vocab.ts';
import { withQ, localStamp } from '../../kit/kit.ts';
import { recordHref } from '../ax/events.ts';
import { zoneName } from '../../../lib/format.ts';

export type AuditPage = components['schemas']['Auditlog.Page'];
export type AuditEvent = components['schemas']['Auditlog.Event'];

// What an event is, in words, from its artifact type: the media types Pacto stores, else the media type itself.
const KIND_WORDS: [RegExp, string][] = [[/vnd\.pacto\.bundle/, 'contract'], [/vnd\.pacto\.block\.offering/, 'block · offering'], [/vnd\.pacto\.block\.golden/, 'block · golden path'], [/vnd\.pacto\.block\.ladder/, 'block · ladder'], [/vnd\.pacto\.block\.gate/, 'block · gate'], [/vnd\.pacto\.block\./, 'block'], [/vnd\.pacto\.decision/, 'decision'], [/vnd\.pacto\.conformance/, 'evidence'], [/sigstore/, 'signature'], [/vnd\.pacto\.settings/, 'settings'], [/vnd\.pacto\.source/, 'data source'], [/helm/, 'installation chart'], [/cyclonedx|spdx/, 'SBOM'], [/sarif|vnd\.pacto\.scan|vnd\.osv/, 'scan'], [/openvex/, 'VEX statement'], [/vnd\.pacto\.run/, 'run record'], [/image\.(manifest|index)|docker\.distribution/, 'image']];
export const kindWord = (mt: string) => KIND_WORDS.find(([re]) => re.test(mt))?.[1] ?? mt;
// The action ids the registry index writes for vulnerability evidence, in its words; any other action reads as written.
// R4-18 (RC33): every delivery operation type reads as a verb ("Alice set who approves pay-agent · prod", never
// "Alice autonomy pay-agent"); audit.test.ts iterates every operation type pkg/delivery declares
const ACT_WORDS: Record<string, string> = { held: 'waiting', sbomAttached: 'SBOM attached', scanAttached: 'scan attached', vexAttached: 'VEX statement recorded',
  autonomy: 'set who approves', 'autonomy-ramp': 'raised who approves', trust: 'approved a new signer for', override: 'overrode a gate for', acknowledge: 'acknowledged',
  provision: 'provisioned', 'delete-data': 'deleted the data of', adopt: 'adopted', release: 'released', 'break-glass': 'took emergency access to', 'unplanned-change': 'recorded an unplanned change to' };
// A change made outside a plan (the change recorder, io.pacto.action outsidePlan<Outcome>): its outcome in plain words.
const OUTSIDE_PLAN: Record<string, string> = { outsidePlanAttempted: 'tried a change', outsidePlanApplied: 'changed', outsidePlanNotRecorded: 'made changes Pacto could not record on', outsidePlanDelayed: 'made changes not yet recorded on' };
// audOutcome (R14-12, RC33): how the operation an event decides ended, when it did not succeed, in the words its run
// reads, so a failed run's record never reads "promoted" alone; '' for a success or a record that names none
const OUTCOME_WORDS: Record<string, string> = { Failed: 'failed', Errored: 'errored', Cancelled: 'cancelled', Rejected: 'refused', Expired: 'expired', Superseded: 'superseded' };
export const audOutcome = (e: { outcome?: string }) => (!e.outcome || e.outcome === 'Succeeded' || e.outcome === 'Witnessed' ? '' : OUTCOME_WORDS[e.outcome] ?? e.outcome.toLowerCase());
export const outsidePlan = (a?: string) => !!a && a.startsWith('outsidePlan');
export const actWord = (a?: string) => (a ? ACT_WORDS[a] ?? OUTSIDE_PLAN[a] ?? (opPast(a) || (outsidePlan(a) ? 'changed' : a)) : 'stored');
// sameDecision: the other decision records on the same version as e (its approvals, rejections and promotion share the
// revision they refer to), oldest first, so a promotion links the approval behind it and an approval the promotion it let
// through (unified audit round 1, U38, RC33). Empty for a record that is no decision or refers to nothing.
// sameDecision: the other decision records of the same decision: the ones on the same subject, and the ones that name each
// other as subject (a promotion that names its approval, round 3 W10), so either side links the other
export const sameDecision = <T extends { kind: string; digest: string; subject?: string; time: string }>(e: T, events: T[]) =>
  !/vnd\.pacto\.decision/.test(e.kind) ? [] : events.filter((x) => x.digest !== e.digest && /vnd\.pacto\.decision/.test(x.kind) && ((!!e.subject && x.subject === e.subject) || x.digest === e.subject || x.subject === e.digest)).sort((a, b) => a.time.localeCompare(b.time));
// audKind: what an event is, in words: a decision record whose action is a day-2 operation is an operation record (U12)
export const audKind = (e: { kind: string; action?: string }) => (/vnd\.pacto\.decision/.test(e.kind) && dayTwo(e.action) ? 'operation' : kindWord(e.kind));
// Where an event happened: its environment and the cluster it was seen on, when it names them.
export const audWhere = (e: { environment?: string; cluster?: string }) => [e.environment, e.cluster && e.cluster !== e.environment ? `on ${e.cluster}` : ''].filter(Boolean).join(' ');
// The version an event names: its first tag, without the action a record of the same version may append to keep its tag
// apart from the artifact's ("0.2.0-refused" names 0.2.0; the action already says refused). A prerelease stays.
const ACT_SUFFIX = /^(\d+\.\d+\.\d+)-(?:refused|requested|signed|approved|rejected|today)(?:-[\w.-]+)?$/;
// A declaration tagged '<object>-<n>' (a gate or placement document, 'readiness-6') reads as its revision, never the record
// name (round 3 W10, RC33); any other tag is a record name ('run-0012-promoted'), never a version, so it reads as none
export const audVer = (e: { tags?: string[] | null; object?: string }) => { const t = (e.tags?.[0] ?? '').replace(ACT_SUFFIX, '$1'); const n = e.object && t.startsWith(e.object + '-') ? t.slice(e.object.length + 1) : ''; return /^\d+$/.test(n) ? `revision ${n}` : /^v?\d+\.\d+/.test(t) ? t : ''; };
// When, on the reader's clock, written as every page writes a time (localStamp, cold test 5 M10).
// R12-37 (RC34): with the zone named on the row (an Audit row read "02:08" while the header said GMT+1), as evidence is quoted
export const audWhen = (t: string) => { const s = localStamp(t); return Number.isNaN(Date.parse(t)) ? s : `${s} ${zoneName()}`; };
// who did it and on whose behalf, through the one humanizer (kit/human.ts identity, U24): never oidc: or agent: prefixes
export const actorShort = (a?: string) => identity((a || 'unknown').replace(/ on behalf of .*/, ''));
export const onBehalf = (a?: string) => (a && / on behalf of /.test(a) ? identity(a.split(' on behalf of ')[1]) : '');
// what an event is about, in words: a day-2 operation's generated name reads "Restart of payments" (U24)
// a cluster's UUID in an object's name (a data source catalog-<uid>) reads as its first 8 hex, as the cluster commands name it
export const audObject = (e: { object?: string; repository: string }) => operationName(e.object || e.repository).replace(/\b([0-9a-f]{8})-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/g, '$1');
// Where an event's object lives on the dashboard: a contract's page, an offering, the settings, a data source, else the
// service it is about.
export function audObjHref(e: AuditEvent): string {
  const o = encodeURIComponent(e.object || '');
  if (!e.object) return '#/audit';
  if (/vnd\.pacto\.bundle/.test(e.kind)) return `#/services/${o}/contract`;
  if (/vnd\.pacto\.block\.offering/.test(e.kind)) return `#/offerings/${o}`;
  if (/vnd\.pacto\.settings|helm/.test(e.kind)) return '#/settings';
  // a referrer of a settings declaration (its signature, an approval) is a record of the Audit log, not of the page
  if (/(^|\/)pacto-settings$/.test(e.repository)) return recordHref(e.digest, undefined, { chain: true });
  // so is the evidence of a cluster (a temporary environment's vcluster, under <registry>/.../clusters/<name>): it is no
  // service, and a temporary cluster is gone once its environment ends
  if (/(^|\/)clusters\/[^/]+$/.test(e.repository)) return recordHref(e.digest, undefined, { chain: true });
  if (/vnd\.pacto\.source/.test(e.kind)) return `#/sources/${o}`;
  if (isClusterSource(e.object)) return '#/sources/clusters';
  return `#/services/${o}`;
}
// A proposed contract (a draft no fleet source names yet: no subject, a bundle) opens on its service's Changes, compared
// with what runs by its digest-pinned reference; '' for any other event.
export function proposalHref(e: AuditEvent): string {
  if (e.action !== 'proposed' || e.subject || !e.object || !/vnd\.pacto\.bundle/.test(e.kind)) return '';
  return withQ(`#/services/${encodeURIComponent(e.object)}/changes`, { proposal: `oci://${e.registry}/${e.repository}@${e.digest}` });
}
// The status word of an event's signature: only a verified one is fine.
export function audSigOf(e: AuditEvent): [tone: string, word: string] {
  // R6-16: in plain words, who signed it, never "verified by keyless"
  if (eventSignature(e) === 'verified') return ['ok', `verified: signed by ${/^(repo|project_path):/.test(e.actor || '') ? e.actor : actorShort(e.actor)}`];
  return sigOf(e);
}
// The chain objects: per registry repository and object, its revisions (events with no subject) oldest first and
// its referrers, newest object first. The Audit log's Chain view draws them all; a page's Audit log section the first.
export type ChainObj = { k: string; name: string; reg: string; kind: string; subj: AuditEvent[]; refs: AuditEvent[]; last: string };
export function chainObjs(events: AuditEvent[]): ChainObj[] {
  const by = new Map<string, ChainObj>();
  // R5-16 (RC33): a referrer belongs to the chain of the artifact it refers to (its subject's digest), never to whatever
  // else shares its repository: one shared repository (the approvals stream) mixed one object's blocks under another
  const sorted = [...events].sort((a, b) => a.time.localeCompare(b.time));
  const own = (e: AuditEvent) => `${e.registry}/${e.repository}|${e.object || ''}`;
  const ofDigest = new Map(sorted.filter((e) => !e.subject).map((e) => [e.digest, own(e)]));
  for (const e of sorted) {
    const k = (e.subject && ofDigest.get(e.subject)) || own(e);
    const o = by.get(k) ?? by.set(k, { k, name: e.object || e.repository, reg: `${e.registry}/${e.repository}`, kind: '', subj: [], refs: [], last: '' }).get(k)!;
    (e.subject ? o.refs : o.subj).push(e);
    if (!e.subject && !o.kind) o.kind = kindWord(e.kind);
    o.last = e.time;
  }
  return [...by.values()].sort((a, b) => b.last.localeCompare(a.last));
}

// A section shows its newest five events and draws its newest object's chain from this many.
// ponytail: one window for the chain; a section whose object has more events says the chain's oldest are outside the view
export const AUD_CHAIN = 50;
// readAuditAbout is the Audit log about some objects (match: a digest or name@version; env: one environment), read once
// per snapshot. A failed read is null, which the section says is unknown; never an empty log.
export function readAuditAbout(objs: string[], o: { match?: string; env?: string } = {}): Promise<AuditPage | null> {
  const q = auditAbout(objs, o);
  return cached(`aud:${(q.object ?? []).join(',')}:${o.match ?? ''}:${o.env ?? ''}`, () => api.audit({ ...q, limit: AUD_CHAIN })).catch(() => null);
}
// auditAbout: the filters of readAuditAbout's read, page left out
const auditAbout = (objs: string[], o: { match?: string; env?: string }): AuditQuery => {
  const ob = [...new Set(objs)].filter(Boolean).slice(0, 50);
  return { ...(ob.length ? { object: ob } : {}), ...(o.match ? { match: o.match } : {}), ...(o.env ? { environment: [o.env] } : {}) };
};
// auditAboutFilters: readAuditAbout's filters as the object of the fact audit.events, so a section states the served total
// of the very read it lists the newest of (every audit list states its served total)
export const auditAboutFilters = (objs: string[], o: { match?: string; env?: string } = {}) => auditFilters(auditAbout(objs, o));
// What the Audit search looks through, in words: pkg/auditlog MatchCovers, the same text (audit.covers.test.ts), so a
// search that finds nothing says what it searched (R12-12, RC60)
export const AUD_SEARCH_COVERS = 'digest, run id, name@version, environment, who did it, action and object';
// The signature states the Audit log filters by, as the reader reads them.
export const AUD_SIGS: [string, string][] = [['verified', 'verified'], ['unsigned', 'unsigned'], ['invalid', 'invalid'], ['untrusted', 'signer not trusted'], ['dangling', 'dangling (subject missing)'], ['unknown', 'unknown (registry unreachable)']];
