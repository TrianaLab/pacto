// A draft's words, one rule for every surface that lists one (Needs you, Home's Review, Pending drafts, the review dialog).
import type { BlockDraftList } from '../../lib/api.ts';
import { andList } from '../kit/kit.ts';
import { samePerson } from '../../lib/format.ts';
import { labelOf, inSentence } from '../kit/labels.ts';
import { whoSaid, session } from '../../lib/session.svelte.ts';
import { teamSaid } from '../../lib/team.ts';

type Draft = NonNullable<BlockDraftList['drafts']>[number];
// what a draft changes; on its object's own page (here) it is "this <kind>", never the page's name again
const what = (d: Pick<Draft, 'kind' | 'name'>, here = '') => (here && d.name === here ? `this ${d.kind}` : `${d.kind}${d.name ? ' ' + d.name : ''}`);
// A draft's title says what it changes, from the fields the server lists (cold test 12 C18: two drafts read the same);
// its credit names who planned it, and says agent only when an agent did.
// R17-06 (RC46): an edit operation names the part it changes (add_dependencies changes the dependencies, attach the
// attachments), never the operation's own key: "Change the dependencies and attachments of service subscriptions"
const OP_PART: Record<string, string> = { attach: 'attachments', detach: 'attachments', add_configuration_refs: 'configurations' };
const fieldWord = (f: string) => { const k = f.replace(/^service\./, '').split('.')[0]; return inSentence(OP_PART[k] ?? labelOf(k.replace(/^(add|remove|set|reset)_/, ''))); };
// draftOwner (R11-16, RC02): the team that owns what a draft changes, exactly as the server lists it (pkg/dashboard
// block_drafts.go draftOwner: the change's named owner, platform for every kind but service, a service's team from the
// fleet): the one rule, never guessed again here. '' when the server reads no owner, so Review and publish and Withdraw
// say Pacto has not read which team owns it rather than ask another team
export const draftOwner = (d: { owner?: string }): string => d.owner ?? '';
// draftDue (R16-07, RC46): what a pending draft's expiry asks, and of whom: the owning team publishes it before then, or it
// lapses. The person who just signed and sent it is never told "a person signs it": their own sign-in already did
export const draftDue = (d: { owner?: string }, when: string): string =>
  `it lapses on ${when} unless ${teamSaid(draftOwner(d)) || 'a person who may publish it'} publishes it`;
// A draft planned on no published revision (no baseDigest) starts its block: it is named new, per instance (audit r2 V05, RC47).
// R5-02 (RC08): a new service started from a golden path lists as the service it makes (the server's kind and origin)
export function draftTitle(d: Pick<Draft, 'kind' | 'name' | 'fields' | 'baseDigest'> & { origin?: string }, here = ''): string {
  if (d.origin) return `New ${what(d, here)} from the golden path ${d.origin}`;
  // R6-10: the platform map is the platform's one map, never a new ladder: a gate edit names the gates it changes
  if (d.kind === 'ladder' && d.name === 'platform-map') return (d.fields ?? []).some((f) => /\bgates?\b/.test(f)) ? 'Change the gates of the platform map' : 'Change the platform map';
  const ws = [...new Set((d.fields ?? []).map(fieldWord))];
  if (ws.length && !d.baseDigest) return `New ${what(d, here)}`; // a create shows its fields in its review, never as an edit's
  return ws.length ? `Change ${andList(ws)} of ${what(d, here)}` : what(d, here);
}
// R14-32 (RC89): an agent's draft names the person it was written for (onBehalfOf), the same words pacto block drafts and
// pacto_block_drafts print (pkg/blockdraft Byline): a draft never loses the person it is for
export const draftCredit = (d: Pick<Draft, 'author' | 'actorClass'> & { onBehalfOf?: string }) => (d.actorClass === 'agent' ? `an agent's draft, planned by ${d.author}${d.onBehalfOf ? ` for ${whoSaid(d.onBehalfOf)}` : ''}` : `proposed by ${whoSaid(d.author)}`);
// R8-36: what a withdrawal tells the draft's author, per person: your own draft says nobody is told, never "its author"
export const withdrawnSaid = (author: string | undefined, me = session.data?.user ?? ''): string =>
  !author ? 'Whoever proposed it sees it withdrawn by you' : samePerson(author, me) ? 'It is your own draft: nobody else is told' : `${whoSaid(author)} sees it withdrawn by you`;
