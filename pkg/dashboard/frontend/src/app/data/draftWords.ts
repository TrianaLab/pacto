// A draft's words, one rule for every surface that lists one (Needs you, Home's Review, Pending drafts, the review dialog).
import type { BlockDraftList } from '../../lib/api.ts';
import { andList } from '../kit/kit.ts';
import { labelOf, inSentence } from '../kit/labels.ts';
import { whoSaid } from '../../lib/session.svelte.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];
const what = (d: Pick<Draft, 'kind' | 'name'>) => `${d.kind}${d.name ? ' ' + d.name : ''}`;
// A draft's title says what it changes, from the fields the server lists (cold test 12 C18: two drafts read the same);
// its credit names who planned it, and says agent only when an agent did.
const fieldWord = (f: string) => inSentence(labelOf(f.replace(/^service\./, '').split('.')[0]));
// A draft planned on no published revision (no baseDigest) starts its block: it is named new, per instance (audit r2 V05, RC47).
// R5-02 (RC08): a new service started from a golden path lists as the service it makes (the server's kind and origin)
export function draftTitle(d: Pick<Draft, 'kind' | 'name' | 'fields' | 'baseDigest'> & { origin?: string }): string {
  if (d.origin) return `New ${what(d)} from the golden path ${d.origin}`;
  const ws = [...new Set((d.fields ?? []).map(fieldWord))];
  if (ws.length && !d.baseDigest) return `New ${what(d)}`; // a create shows its fields in its review, never as an edit's
  return ws.length ? `Change ${andList(ws)} of ${what(d)}` : what(d);
}
export const draftCredit = (d: Pick<Draft, 'author' | 'actorClass'>) => (d.actorClass === 'agent' ? `an agent's draft, planned by ${d.author}` : `proposed by ${whoSaid(d.author)}`);
