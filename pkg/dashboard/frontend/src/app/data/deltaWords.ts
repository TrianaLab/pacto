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
