// The changes area's helpers (#600, phase M6): the mockup's chgHref and the words a change and a verdict read as. The
// words come from the answer's own fields (a change's type and path, the gate, an effect), never invented.
import type { ProductImpact } from '../../../lib/api.ts';

export const chgHref = (n: string) => `#/services/${encodeURIComponent(n)}/changes`;

type Change = NonNullable<ProductImpact['changes']['items']>[number];
// pathWords names an OpenAPI change the way a reader says it ("GET /payments/{id} response 200 field currency"); any
// other path stays as the diff names it
export const pathWords = (p: string) => {
  const m = /paths\[([^\]]+)\]\.methods\[(\w+)\](.*)$/.exec(p);
  if (!m) return p;
  const [, path, method, rest] = m;
  const resp = /responses\[(\w+)\]/.exec(rest)?.[1], body = /requestBody/.test(rest);
  const field = [...rest.matchAll(/properties\.([^.[]+)/g)].map((x) => x[1]).join('.');
  const param = /parameters\[([^\]]+)\]/.exec(rest)?.[1];
  return `${method} ${path}${resp ? ` response ${resp}` : body ? ' request body' : param ? ` parameter ${param}` : ''}${field ? ` field ${field}` : ''}`;
};
export const changeText = (c: Change) => { const p = pathWords(c.path); return c.type === 'added' ? `adds ${p}` : c.type === 'removed' ? `removes ${p}` : c.oldValue || c.newValue ? `${p} ${c.oldValue || '∅'} → ${c.newValue || '∅'}` : `changes ${p}`; };
// One line for a set of changes: the first, and how many more.
export const changesLine = (cs: Change[], total = cs.length) => (cs[0] ? changeText(cs[0]) + (total > 1 ? ` and ${total - 1} more` : '') : '');
export const isBreaking = (c: Change) => /^(breaking|potential)/i.test(c.classification);

export const GATE: Record<string, [string, string]> = { blocked: ['Blocked', 'err'], unverified: ['Unverified', 'unk'], clear: ['Clear', 'ok'] };
export const EFFECT: Record<string, string> = { breaks: 'Breaks', 'may-degrade': 'May degrade', attention: 'Needs attention', unknown: 'Unknown' };
