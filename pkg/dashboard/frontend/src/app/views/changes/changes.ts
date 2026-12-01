// The changes area's helpers (#600, phase M6): the mockup's chgHref and the words a change and a verdict read as. The
// words come from the answer's own fields (a change's type and path, the gate, an effect), never invented.
import type { ProductImpact } from '../../../lib/api.ts';

export const chgHref = (n: string) => `#/services/${encodeURIComponent(n)}/changes`;

type Change = NonNullable<ProductImpact['changes']['items']>[number];
export const changeText = (c: Change) => (c.type === 'added' ? `adds ${c.path}` : c.type === 'removed' ? `removes ${c.path}` : c.oldValue || c.newValue ? `${c.path} ${c.oldValue || '∅'} → ${c.newValue || '∅'}` : `changes ${c.path}`);
// One line for a set of changes: the first, and how many more.
export const changesLine = (cs: Change[], total = cs.length) => (cs[0] ? changeText(cs[0]) + (total > 1 ? ` and ${total - 1} more` : '') : '');
export const isBreaking = (c: Change) => /^(breaking|potential)/i.test(c.classification);

export const GATE: Record<string, [string, string]> = { blocked: ['Blocked', 'err'], unverified: ['Unverified', 'unk'], clear: ['Clear', 'ok'] };
export const EFFECT: Record<string, string> = { breaks: 'Breaks', 'may-degrade': 'May degrade', attention: 'Needs attention', unknown: 'Unknown' };
