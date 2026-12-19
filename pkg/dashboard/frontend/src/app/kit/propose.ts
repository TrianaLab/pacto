// Propose this change (cold test 11 B5): ONE rule for any control a person may not use. It is never disabled: it reads
// Propose this change, says why in visible text and opens the same form, and what the form would publish goes to the
// owning team as a draft they review (POST /api/block/drafts/ask, the request OwnerLine's asks send). Change adapter,
// Change allowed cloud accounts, Change owner and every other owner-only editor read it from here. An agent keeps its own
// rule: it proposes, a person publishes (changeBlocked).
import { api, type BlockChangeBody } from '../../lib/api.ts';
import { actor, canChange } from '../../lib/session.svelte.ts';

export type Proposal = { team: string; why: string };
export const PROPOSE = 'Propose this change';
// null: the person may change it themselves (or is an agent, whose rule is changeBlocked)
export function proposalOf(owner: string, what = 'it'): Proposal | null {
  if (!owner || actor().agent || canChange(owner)) return null;
  const team = owner.replace(/^team-/, '');
  return { team, why: `Only team ${team} changes ${what}: your change goes to them as a draft they review.` };
}
export const proposeVerb = (p: Proposal) => `Send to team ${p.team} for review`;
export const proposedSaid = (p: Proposal) => `Proposed. It waits in team ${p.team}'s Review.`;
// sends each change as a draft asked of the owning team
export async function propose(changes: BlockChangeBody[]): Promise<void> {
  for (const c of changes) await api.blockDraftAsk(c);
  window.dispatchEvent(new Event('pacto:refresh'));
}
