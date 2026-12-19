// The approval rule in words (cold test 10 B5): one sentence generated from the rule itself, never a fixed policy line.
// The operation dialog, its toast, the decision page and its confirm dialog all say who approves through approvalLine, and
// list who can through approversOf. The rule: a person in one of the teams asked approves, never the person who asked
// (OwnChange) and, for an agent's request, never the agent or the person it acts for.
import { api } from '../../lib/api.ts';
import { cached } from './core.ts';
import { resolve } from './api/entity.ts';

// the teams a change is asked of: the plan's floor, else the promoter's question ("… Asked of: payments, payments-leads")
export function teamsOf(owners?: readonly string[] | null, question = ''): string[] {
  if (owners?.length) return [...owners];
  const asked = question.match(/Asked of: ([^.?]+)/)?.[1] ?? '';
  // 'any person, because no team is declared' and 'nobody. …' name no team
  return /^(any person|nobody)\b/.test(asked) ? [] : asked.split(/,\s*/).map((t) => t.trim()).filter(Boolean);
}
// 'someone in team payments other than you approves'. agent: the request is an agent's; asker: who asked, in words, when
// the reader is not the one who asked ('you' by default). Pacto itself (the promoter) excludes nobody, so a request it
// made reads '… approves' with no 'other than' (cold test r11 lane agent)
export function approvalLine(teams: readonly string[], o: { agent?: boolean; asker?: string } = {}): string {
  const who = teams.length ? `someone in team ${teams.join(' or ')}` : 'a person';
  if (!o.agent && o.asker === 'Pacto') return `${who} approves`;
  return `${who} other than ${o.agent ? 'the agent and the person it acts for' : o.asker || 'you'} approves`;
}
export type Approver = { name: string; email?: string };
// who can approve: every member Pacto reads of the teams asked, but the person asking (me)
export async function approversOf(teams: readonly string[], me = ''): Promise<Approver[]> {
  const seen = new Map<string, Approver>();
  for (const t of teams) {
    const r = await resolve('owner', t).catch(() => null);
    const key = r && !('candidates' in r) ? r.key : t;
    const team = await cached(`team:${key}`, () => api.fleetTeam(key)).catch(() => null);
    for (const m of team?.members ?? []) if (m.identity !== me && m.email !== me) seen.set(m.identity, { name: m.identity, ...(m.email ? { email: m.email } : {}) });
  }
  return [...seen.values()];
}
// Ask them: a message to every approver with an address, naming what waits and linking its decision
export const askHref = (people: readonly Approver[], what: string, link: string) =>
  `mailto:${people.map((p) => p.email).filter(Boolean).join(',')}?subject=${encodeURIComponent(`Please approve: ${what}`)}&body=${encodeURIComponent(`${what} waits for your approval in Pacto: ${link}`)}`;
