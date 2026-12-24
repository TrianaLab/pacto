// The changes area's helpers (#600, phase M6): chgHref and the words a change and a verdict read as. The
// words come from the answer's own fields (a change's type and path, the gate, an effect), never invented.
import type { ProductImpact } from '../../../lib/api.ts';
import type { Tally } from '../../data/api/changes.ts';
import { endpointWords } from '../../kit/human.ts';
import { possessive } from '../../kit/words.ts';

export const chgHref = (n: string) => `#/services/${encodeURIComponent(n)}/changes`;
// svcTabs: a service page's tabs (#600 M16 phase 7), Overview | Changes | History | Cost; Changes is its own address
export type SvcTab = 'overview' | 'changes' | 'history' | 'cost';
export const svcTabs = (n: string, cur: SvcTab): { items: [string, string, null, string][]; cur: string } => {
  const h = `#/services/${encodeURIComponent(n)}`;
  return { items: [['Overview', h, null, 'overview'], ['Changes', chgHref(n), null, 'changes'], ['History', `${h}?tab=history`, null, 'history'], ['Cost', `${h}?tab=cost`, null, 'cost']], cur };
};

type Change = NonNullable<ProductImpact['changes']['items']>[number];
// pathWords names an OpenAPI change the way a reader says it ("GET /payments/{id} response 200 field currency"); any
// other path stays as the diff names it
export const pathWords = (p: string) => {
  // an AsyncAPI message's payload reads as the channel's message and the field it names, as an endpoint's body does
  const a = /channels\[([^\]]+)\]\.(?:publish|subscribe)\.message\.payload(.*)$/.exec(p);
  if (a) { const req = /required\[([^\]]+)\]/.exec(a[2])?.[1], f = req ?? [...a[2].matchAll(/properties\.([^.[]+)/g)].map((x) => x[1]).join('.'); return `the ${a[1]} message${f ? ` ${req ? 'required field' : 'field'} ${f}` : ''}`; }
  const m = /paths\[([^\]]+)\]\.methods\[(\w+)\](.*)$/.exec(p);
  // a contract path names its keys in words (flow audit B6): pactoVersion reads "contract format", minScore "min score"
  // (R8-18) a contract key reads as the field it names: service.version is version, schema.properties.backupBucket the
  // field backup bucket, never the raw path
  if (!m) return endpointWords(p.replace(/^service\./, '').replace(/^(?:(schema|core)\.)?(description|title|summary)$/, (_, o: string | undefined, k: string) => `the ${o ? `${possessive(o)} ` : ''}${k}`).replace(/^(?:schema|core)\.properties\./, 'field ').replace(/\.properties\./g, '.')).replace(/\bpactoVersion\b/g, 'contract format').replace(/\b[a-z][a-z0-9]*[A-Z][A-Za-z0-9]*\b/g, (k) => k.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase());
  const [, path, method, rest] = m;
  const resp = /responses\[(\w+)\]/.exec(rest)?.[1], body = /requestBody/.test(rest);
  const field = [...rest.matchAll(/properties\.([^.[]+)/g)].map((x) => x[1]).join('.');
  const param = /parameters\[([^\]]+)\]/.exec(rest)?.[1];
  return `${method} ${path}${resp ? ` response ${resp}` : body ? ' request body' : param ? ` parameter ${param}` : ''}${field ? ` field ${field}` : ''}`;
};
// fieldSplit: path words and the field name they end on, which a page draws as a value (.mono), never as prose
export const fieldSplit = (s: string): [string, string] => { const m = /^(.*\bfield )(\S+)$/.exec(s); return m ? [m[1], m[2]] : [s, '']; };
// R9-23 (RC56): a change names what it changes: an added or removed list names its entries when the diff carries them, and
// the contract format reads as the format it moves to, never "contract format : 2.4 → 2.6"
export const changeText = (c: Change) => {
  const p = pathWords(c.path);
  if (c.path === 'pactoVersion') return `moves to contract format ${c.newValue || 'unknown'}${c.oldValue ? ` from ${c.oldValue}` : ''}`;
  // an entry's value is named; a schema object's raw JSON never is (round 10 CI copy-lint: '{ "additionalProperties":…')
  // R11-31 (RC56): a list or map of entries (added dependencies) names each entry by its name, never "adds dependencies"
  const said = (v?: string) => { if (!v) return ''; const n = entryNames(v); return n ? `: ${n}` : /^\s*[[{]/.test(v) ? '' : `: ${v}`; };
  if (c.type === 'added') return `adds ${p}${said(c.newValue)}`;
  if (c.type === 'removed') return `removes ${p}${said(c.oldValue)}`;
  return c.oldValue || c.newValue ? `${p} ${c.oldValue || '∅'} → ${c.newValue || '∅'}` : `changes ${p}`;
};
// entryNames: the names a JSON list or map of entries carries (a list's name/ref fields, a map's keys), '' for none or a
// schema object (its keys are keywords, never entries)
export function entryNames(v: string): string {
  let x: unknown; try { x = JSON.parse(v); } catch { return ''; }
  const nm = (e: unknown) => (typeof e === 'string' ? e : e && typeof e === 'object' ? String((e as Record<string, unknown>).name ?? (e as Record<string, unknown>).ref ?? '') : '');
  if (Array.isArray(x)) return x.map(nm).filter(Boolean).join(', ');
  if (x && typeof x === 'object') { const ks = Object.keys(x); return ks.some((k) => /^(type|properties|additionalProperties|required|items|\$ref|description)$/.test(k)) ? '' : ks.join(', '); }
  return '';
}
// One line for a set of changes: the first, and how many more.
export const changesLine = (cs: Change[], total = cs.length) => (cs[0] ? changeText(cs[0]) + (total > 1 ? ` and ${total - 1} more` : '') : '');
export const isBreaking = (c: Change) => /^(breaking|potential)/i.test(c.classification);

export const GATE: Record<string, [string, string]> = { blocked: ['Blocked', 'err'], unverified: ['Unverified', 'unk'], clear: ['Clear', 'ok'] };
// gateOf: the verdict a reader sees, counted on the consumers the answer lists: an incompatible one blocks whatever the
// gate says, so the page never reads Clear beside a caller it breaks; otherwise the gate's own word
export const gateOf = (gate: string, n: Pick<Tally, 'inc'>): [string, string] => (n.inc ? GATE.blocked : GATE[gate] ?? ['Unknown', 'unk']);
export const EFFECT: Record<string, string> = { breaks: 'Breaks', 'may-degrade': 'May degrade', attention: 'Problem', unknown: 'Unknown' };
