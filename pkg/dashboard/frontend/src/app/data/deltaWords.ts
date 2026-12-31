// Changes field by field in words, split from changeFlow.ts so the first load carries none of it: the review dialogs,
// the Pending drafts card and the ask preview load it when they draw a change.
import { labelOf } from '../kit/labels.ts';

// A delta in words (cold test 14 B1), one rule for every surface that shows a change field by field: a binding path names
// its adapter and environment ('Default adapter', 'Adapter in prod', 'Region in prod'), any other path its parts in plain
// words, and a block reference its name and version, never its digest ('awsRds 1.1.0').
export function keyWords(k: string): string {
  if (k === 'adapter') return 'Default adapter';
  if (k === 'allowedAccounts') return 'Allowed cloud accounts';
  const env = /^adapters\.([^.]+)\.(?:ref|values\.(.+))$/.exec(k);
  if (env) return env[2] ? `${labelOf(env[2])} in ${env[1]}` : `Adapter in ${env[1]}`;
  const dv = /^adapterValues\.(.+)$/.exec(k);
  if (dv) return `${labelOf(dv[1])}, default adapter`;
  return k.replace(/^service\./, '').split('.').map((x) => labelOf(x)).join(' › ');
}
const REF = /^oci:\/\/(?:[^/]+\/)*([^/:@]+)(?::([^@]+))?(?:@sha256:[0-9a-f]+)?$/;
export const valueWords = (v: string) => v.split(', ').map((x) => { const m = REF.exec(x); return m ? `${m[1]}${m[2] ? ' ' + m[2] : ''}` : x; }).join(', ');

// R10-06 (RC64): a value in words, one rule for every Review, side card and settings change: a list by its items, a map by
// its fields in words ('Bootstrap: team platform'), a yes/no for a boolean, 'none' for nothing; never raw JSON braces.
export function valueSaid(v: unknown): string {
  if (v === undefined || v === null || v === '') return 'none';
  if (typeof v === 'boolean') return v ? 'yes' : 'no';
  if (Array.isArray(v)) return v.length ? v.map(valueSaid).join(', ') : 'none';
  // R17-17 (RC22): an identity record (who signs in, by issuer and subject pattern) is said by its name, as its chip is,
  // never by its issuer URL and subject regex
  if (typeof v === 'object' && typeof (v as { name?: unknown }).name === 'string' && ('subject' in (v as object) || 'issuer' in (v as object))) return String((v as { name: string }).name);
  if (typeof v === 'object') { const e = Object.entries(v as Record<string, unknown>).filter(([, x]) => x !== undefined); return e.length ? e.map(([k, x]) => `${keyWords(k)} ${valueSaid(x)}`).join(', ') : 'none'; }
  return valueWords(String(v));
}
// leafChanges: the fields that differ between two values, each as its path in words and its new value (only what changed;
// a removed field reads 'removed'), so a nested change ('limits.maxReplicas') is said field by field, never as a document
export function leafChanges(was: unknown, now: unknown, at = ''): { path: string; said: string }[] {
  const obj = (x: unknown): x is Record<string, unknown> => !!x && typeof x === 'object' && !Array.isArray(x);
  if (JSON.stringify(was ?? null) === JSON.stringify(now ?? null)) return [];
  if (obj(was) || obj(now)) {
    const a = obj(was) ? was : {}, b = obj(now) ? now : {};
    return [...new Set([...Object.keys(a), ...Object.keys(b)])].flatMap((k) => leafChanges(a[k], b[k], at ? `${at}.${k}` : k));
  }
  return [{ path: at, said: now === undefined ? 'removed' : valueSaid(now) }];
}
