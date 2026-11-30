// The ops area's logic (#600, phase M9): helpers the Metrics, run records, Audit log and Data sources pages share.
import type { components } from '../../../lib/generated/schema';
export type { Stats, StatsRecords, RunRecord, AuditPage, AuditEvent } from '../../data/api/ops.ts';

type Bucket = components['schemas']['StatsBucket'];

// The label under each bucket, newest last: weeks for weekly buckets, days for daily ones.
export function bucketLabels(B: Bucket[]): string[] {
  const n = B.length;
  const weekly = B.some((b) => b.days >= 7);
  return B.map((_, i) => (weekly ? (i === n - 1 ? 'This week' : `${n - 1 - i}w ago`) : i === n - 1 ? 'Today' : `${n - 1 - i}d ago`));
}

// Seconds as hours, one decimal under ten.
export const hours = (s: number) => { const h = s / 3600; return h < 10 ? Math.round(h * 10) / 10 : Math.round(h); };

// The mockup's ago(): how long since an ISO time, in the largest whole unit.
export function ago(iso?: string, now = Date.now()): string {
  if (!iso) return 'never';
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  return s < 60 ? `${s}s ago` : s < 3600 ? `${Math.floor(s / 60)}m ago` : s < 86400 ? `${Math.floor(s / 3600)}h ago` : `${Math.floor(s / 86400)}d ago`;
}

// A run record's gate verdict as the mockup's status word key.
export const verdictTone = (v?: string) => (v === 'clear' ? 'ok' : v === 'blocked' ? 'err' : 'unknown');

// ── Audit log ──
type Ev = import('../../data/api/ops.ts').AuditEvent;
// What an event is, in words, from its artifact type: the media types Pacto stores, else the media type itself.
const KIND_WORDS: [RegExp, string][] = [[/vnd\.pacto\.bundle/, 'contract'], [/vnd\.pacto\.block\.offering/, 'block · offering'], [/vnd\.pacto\.block\.golden/, 'block · golden path'], [/vnd\.pacto\.block\.ladder/, 'block · ladder'], [/vnd\.pacto\.block\.gate/, 'block · gate'], [/vnd\.pacto\.block\./, 'block'], [/vnd\.pacto\.decision/, 'decision'], [/vnd\.pacto\.conformance/, 'evidence'], [/sigstore/, 'signature'], [/vnd\.pacto\.settings/, 'settings'], [/helm/, 'installation chart'], [/cyclonedx|spdx/, 'SBOM'], [/sarif/, 'scan'], [/openvex/, 'VEX'], [/vnd\.pacto\.run/, 'run record']];
export const kindWord = (mt: string) => KIND_WORDS.find(([re]) => re.test(mt))?.[1] ?? mt;
// The mockup's AUD_ACTS colour groups for the volume strip.
const ACT_GROUP: Record<string, string> = { published: 'pub', signed: 'pub', imported: 'pub', 'evidence recorded': 'pub', proposed: 'pub', exported: 'pub', 'SBOM attached': 'pub', 'scan attached': 'pub', 'VEX recorded': 'pub', approved: 'ok', promoted: 'ok', provisioned: 'ok', 'gate verdict': 'ok', operated: 'ok', 'exception approved': 'ok', held: 'warn', 'changed without a plan': 'warn', 'break-glass requested': 'warn', 'break-glass approved': 'warn', refused: 'err', retired: 'neutral', deleted: 'neutral', 'break-glass revoked': 'neutral', 'break-glass expired': 'neutral' };
export const actGroup = (a?: string) => ACT_GROUP[a || ''] ?? 'neutral';
export const AUD_GROUPS: [string, string][] = [['pub', 'published, signed, imported or evidence'], ['ok', 'approved, promoted or provisioned'], ['warn', 'held'], ['err', 'refused'], ['neutral', 'retired or deleted']];
export const AUD_SIGS: [string, string][] = [['verified', 'verified'], ['unsigned', 'unsigned'], ['invalid', 'invalid'], ['untrusted', 'signer not trusted'], ['dangling', 'dangling (subject missing)'], ['unknown', 'unknown (registry unreachable)']];
export const audWhen = (t: string) => t.slice(0, 16).replace('T', ' ');
export const audIso = (d: Date) => d.toISOString().slice(0, 16);
export const actorShort = (a?: string) => (a || 'unknown').replace(/ on behalf of .*/, '');
export const onBehalf = (a?: string) => (a && / on behalf of /.test(a) ? a.split(' on behalf of ')[1] : '');
// Where an event's object lives on the dashboard: a contract's page, an offering, else the service it is about.
export function audObjHref(e: Ev): string {
  const o = encodeURIComponent(e.object || '');
  if (!e.object) return '#/audit';
  if (/vnd\.pacto\.bundle/.test(e.kind)) return `#/services/${o}/contract`;
  if (/vnd\.pacto\.block\.offering/.test(e.kind)) return `#/offerings/${o}`;
  if (/vnd\.pacto\.settings|helm/.test(e.kind)) return '#/settings';
  return `#/services/${o}`;
}
// The status word of an event's signature, as the mockup's audSig().
export function audSigOf(e: Ev): [tone: string, word: string] {
  if (e.dangling) return ['err', 'dangling: the subject is not in its repository'];
  if (e.verdict === 'verified') return ['ok', `verified by ${/^(repo|project_path):/.test(e.actor || '') ? e.actor : 'keyless ' + actorShort(e.actor)}`];
  if (e.verdict === 'unsigned') return ['unknown', 'unsigned'];
  if (e.verdict === 'untrusted') return ['warn', 'signed, but the signer is not a trusted publisher'];
  if (e.verdict === 'invalid') return ['err', 'invalid: the signature does not match the content'];
  return ['unknown', 'unknown: Pacto could not check the signature'];
}
// The export's file name from the filters, as the mockup's audFile().
export function audFile(p: URLSearchParams, ext: string, now = new Date()): string {
  const slug = (x: string) => x.toLowerCase().replace(/^agent:/, 'agent-').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '').slice(0, 24);
  const lst = (k: string, n: string, f = slug) => { const v = (p.get(k) || '').split(',').filter(Boolean); return v.length ? `${n}-${v.map(f).join('+')}` : ''; };
  const s = (p.get('q') || '').trim();
  const parts = [lst('reg', 'registry', (r) => slug(r.split(/[./]/)[0])), lst('type', 'type'), lst('act', 'action'), lst('actor', 'actor'), lst('obj', 'object'), lst('sig', 'signature'), s && `match-${slug(s)}`].filter(Boolean);
  return `pacto-audit_${parts.concat([audIso(now).slice(0, 10)]).join('_')}.${ext}`;
}
