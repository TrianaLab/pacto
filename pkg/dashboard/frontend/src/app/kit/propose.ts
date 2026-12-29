// Propose this change (cold test 11 B5): ONE rule for any control a person may not use. It is never disabled: it keeps
// its action's name (cold test 12 C23), says why in visible text and opens the same form, and what the form would publish goes to the
// owning team as a draft they review (POST /api/block/drafts/ask, the request OwnerLine's asks send). Change adapter,
// Change allowed cloud accounts, Change owner and every other owner-only editor read it from here. An agent keeps its own
// rule: it proposes, a person publishes (changeBlocked).
import { possessive } from './words.ts';
import { teamSaid } from '../data/api/identity.ts';
import { planChange, type BlockChangeBody, type BlockPlan } from '../data/flows/reads.ts';
import { actor } from '../../lib/session.svelte.ts';
import { may, when, type May } from '../data/flows/perm.ts';

export type Proposal = { team: string; why: string };
// null: the person may change it themselves, the answer is still loading (RC85: never a proposal before it lands), or
// they are an agent, whose rule is changeBlocked
export function proposalOf(owner: string, what = 'it'): Proposal | null {
  if (!owner || actor().agent) return null;
  return when(may({ owner, verb: 'publish' }), { loading: null, allowed: null, refused: (r) => ({ team: r.who || owner, why: `Only ${teamSaid(r.who || owner)} changes ${what}: your change goes to them as a draft they review.` }) });
}
// draftSaid (R17-04, RC02): the reason beside a control that does send the change to the owning team as a draft (Settings'
// Add agent): the one refusal's words (kit/acting.ts mayOf) and that the change goes to them; a disabled control reads the
// refusal alone, which never says a change goes anywhere
export const draftSaid = (m: May, verb: string, what: string): string => when(m, { loading: '', allowed: '', refused: (r) => (r.ask === 'draft' && r.who ? `Only ${teamSaid(r.who)} can ${verb} ${what}: your change goes to them as a draft they review.` : r.why) });
export const proposeVerb = (p: Proposal) => `Send to ${teamSaid(p.team)} for review`;
// joined: the id of the person's open draft on the same object this change joined (cold test 12 B4: one draft per person
// and object, every new change planned on top of it), '' for a new draft. The id is never said (cold test 14 B2): the
// draft keeps it, and its card names it by its title
export const proposedSaid = (p: Pick<Proposal, 'team'>, joined = '') => (joined
  ? `Added to your open draft: it now holds every change you proposed for it, and it waits in ${possessive(teamSaid(p.team))} Review.`
  : `Proposed. It waits in ${possessive(teamSaid(p.team))} Review.`);
// The one plan of a change (cold test 14 B1): a proposal is planned as the ask stores it, on top of the person's open draft
// on the same object, with the published revision it diffs against; any other change as it publishes
export const planAs = (c: BlockChangeBody, proposing: boolean): Promise<BlockPlan> => planChange(c, proposing);
// sends each change as a draft asked of the owning team, and answers the open draft the changes joined ('' for none)
export async function propose(changes: BlockChangeBody[]): Promise<string> {
  let joined = '';
  const { write } = await import('../data/write.ts');
  for (const c of changes) joined = (await write('blockDraftAsk', c)).result.joined || joined;
  return joined;
}
