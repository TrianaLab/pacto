// Changes field by field in words, split from changeFlow.ts so the first load carries none of it: the review dialogs,
// the Pending drafts card and the ask preview load it when they draw a change.
import { labelOf } from '../kit/labels.ts';
import { api, type BlockPlan } from '../../lib/api.ts';
import { parseYaml } from '../yaml.ts';
import type { Delta } from './changeFlow.ts';

const word = (v: unknown): string => (v == null ? '' : typeof v === 'string' ? v : Array.isArray(v) && v.every((x) => typeof x !== 'object' || x == null) ? v.join(', ') : JSON.stringify(v));
function flat(v: unknown, at: string, out: Map<string, string>) {
  if (v && typeof v === 'object' && !Array.isArray(v)) { for (const [k, x] of Object.entries(v)) flat(x, at ? `${at}.${k}` : k, out); return; }
  if (at) out.set(at, word(v));
}
const tree = (y: unknown): unknown => { if (typeof y !== 'string') return y ?? {}; try { return parseYaml(y) ?? {}; } catch { return {}; } };
// beforeAfter lists every field that differs between two documents (YAML text or parsed), in the order the new one names them.
export function beforeAfter(before: unknown, after: unknown): Delta[] {
  const a = new Map<string, string>(), b = new Map<string, string>();
  flat(tree(before), '', a); flat(tree(after), '', b);
  const keys = [...new Set([...b.keys(), ...a.keys()])];
  return keys.filter((k) => (a.get(k) ?? '') !== (b.get(k) ?? '')).map((k) => ({ key: k, from: a.get(k) ?? '', to: b.get(k) ?? '' }));
}
// publishedOf reads the declarations the block publishes now: '' for a block not published yet or a read that failed.
export async function publishedOf(kind: string, name: string, a: Pick<typeof api, 'blockList' | 'blockGet'> = api): Promise<string> {
  const l = await Promise.resolve().then(() => a.blockList({ kind, q: name, pageSize: 50 })).catch(() => null);
  const b = l?.blocks?.find((x) => x.name === name);
  if (!b) return '';
  return (await Promise.resolve().then(() => a.blockGet({ ref: b.ref, detail: 'code' })).catch(() => null))?.declarations ?? '';
}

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
// planDeltas is every field plan p changes against what is published (the revision a draft was planned on, which the
// server answers as base, else what the block publishes now), the files beside its declarations included (an offering's
// producers file, where its adapter and accounts live); a field both name is said once. A draft's review, its card and the
// ask preview read it, so all three show the same change.
export async function planDeltas(p: BlockPlan, read = publishedOf): Promise<Delta[]> {
  const all = [...beforeAfter(p.base ?? (p.name ? await read(p.kind, p.name) : ''), p.declarations ?? ''),
    ...Object.keys(p.files ?? {}).filter((f) => p.baseFiles && f in p.baseFiles).flatMap((f) => beforeAfter(p.baseFiles![f], p.files![f]))];
  return all.filter((x, i) => all.findIndex((y) => y.key === x.key) === i);
}
