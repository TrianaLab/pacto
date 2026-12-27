// The approval rule in words (cold test 10 B5): one sentence generated from the rule itself, never a fixed policy line.
// The operation dialog, its toast, the decision page and its confirm dialog all say who approves through approvalLine, and
// list who can through approversOf. The rule: a person in one of the teams asked approves, never the person who asked
// (OwnChange) and, for an agent's request, never the agent or the person it acts for.
import { sameTeam, teamOwnerKey } from '../../lib/team.ts';
import { possessive } from '../kit/words.ts';
import { api } from '../../lib/api.ts';
import { cached } from './core.ts';
import { samePerson } from '../../lib/format.ts';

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
// id: the person's id in the host's people directory, when they come from it (the browser demo's Switch person)
export type Approver = { name: string; email?: string; id?: string };
// The people directory of a host that signs people in itself (the browser demo): [id, name, who they are, email, teams].
// Switch person lists it and the approvers come from it, so every approver named is someone a person can reach (cold
// test 11 B4). Empty on a cluster, where the team's members are the directory.
export type HostPerson = [id: string, name: string, who: string, email?: string, teams?: string[]];
export const hostPeople = (): HostPerson[] => (globalThis as unknown as { __pactoPeople?: HostPerson[] }).__pactoPeople ?? [];
// who can approve: the people of the teams asked, but the person asking (me): from the host's people directory when it has
// one, else every member Pacto reads of those teams
export async function approversOf(teams: readonly string[], me = ''): Promise<Approver[]> {
  const dir = hostPeople().filter((p) => p[3]);
  if (dir.length) return dir.filter(([id, , , email, ts]) => !samePerson(id, me) && !samePerson(email, me) && (ts ?? []).some((t) => teams.some((x) => sameTeam(x, t)))).map(([id, name, , email]) => ({ name, email, id }));
  const seen = new Map<string, Approver>();
  for (const t of teams) {
    // the entity layer loads with the first ask: the frame reads hostPeople from here, and stays out of it (first-load budget)
    const r = await import('./api/entity.ts').then((e) => e.resolve('owner', t)).catch(() => null);
    const key = r && !('candidates' in r) ? r.key : t;
    const team = await cached(teamOwnerKey(key), () => api.fleetTeam(key)).catch(() => null);
    for (const m of team?.members ?? []) if (!samePerson(m.identity, me) && !samePerson(m.email, me)) seen.set(m.identity, { name: m.identity, ...(m.email ? { email: m.email } : {}) });
  }
  return [...seen.values()];
}
// Ask them, in the product (cold test 11 B4): the request already waits in each approver's To decide; the link to its
// decision is copied so it can be sent, and the toast says both. Never a mail client that may not open.
// cold test 16 C8: the loop is closed before anyone clicks: the request already waits on each approver's Home, the toast
// says how long it can wait, and the action names the people it asks (Ask Sam), else them
export const askWaits = (people: readonly Approver[]) => `It already waits on ${people.length === 1 ? `${possessive(people[0].name)}` : 'their'} Home, under To decide.`;
export const askSaid = (people: readonly Approver[], until = '') => `Link copied. The request waits in To decide for ${people.map((p) => p.name).join(' and ')}, on their Home${until ? `, until ${until}, when it expires if nobody decides` : ', until someone decides'}: send them the link.`;
// cold test 17: the request is already on the approver's Home, so the button says the one thing it does: copy the link
export const askLabel = (people: readonly Approver[]) => (people.length && people.length <= 2 ? `Copy the link for ${people.map((p) => p.name).join(' or ')}` : 'Copy the link for them');
