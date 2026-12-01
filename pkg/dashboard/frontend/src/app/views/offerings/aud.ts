// The Audit log helpers the catalog's pages need for their Audit log section (the mockup's audRow and audSig).
// ponytail: a private copy of the ops area's helpers (views/ops/ops.ts, phase M9) while both areas port in sibling
// worktrees; M12's dead-code sweep keeps one.
import type { AuditPage } from '../../../lib/api.ts';
export type AuditEvent = NonNullable<AuditPage['events']>[number];

const KIND_WORDS: [RegExp, string][] = [[/vnd\.pacto\.bundle/, 'contract'], [/vnd\.pacto\.block\.offering/, 'block · offering'], [/vnd\.pacto\.block\./, 'block'], [/vnd\.pacto\.decision/, 'decision'], [/vnd\.pacto\.conformance/, 'evidence'], [/sigstore/, 'signature']];
export const kindWord = (mt: string) => KIND_WORDS.find(([re]) => re.test(mt))?.[1] ?? mt;
export const audWhen = (t: string) => t.slice(0, 16).replace('T', ' ');
export const actorShort = (a?: string) => (a || 'unknown').replace(/ on behalf of .*/, '');
export const onBehalf = (a?: string) => (a && / on behalf of /.test(a) ? a.split(' on behalf of ')[1] : '');
// Where an event's object lives on the dashboard: a contract's page, an offering, else the service it is about.
export function audObjHref(e: AuditEvent): string {
  const o = encodeURIComponent(e.object || '');
  if (!e.object) return '#/audit';
  if (/vnd\.pacto\.bundle/.test(e.kind)) return `#/services/${o}/contract`;
  if (/vnd\.pacto\.block\.offering/.test(e.kind)) return `#/offerings/${o}`;
  return `#/services/${o}`;
}
// The status word of an event's signature: only a verified one is fine.
export function audSigOf(e: AuditEvent): [tone: string, word: string] {
  if (e.dangling) return ['err', 'dangling: the subject is not in its repository'];
  if (e.verdict === 'verified') return ['ok', `verified by ${/^(repo|project_path):/.test(e.actor || '') ? e.actor : 'keyless ' + actorShort(e.actor)}`];
  if (e.verdict === 'unsigned') return ['unknown', 'unsigned'];
  if (e.verdict === 'untrusted') return ['warn', 'signed, but the signer is not a trusted publisher'];
  if (e.verdict === 'invalid') return ['err', 'invalid: the signature does not match the content'];
  return ['unknown', 'unknown: Pacto could not check the signature'];
}
