// A cloud identity's derived preview (builder round 9, B6): the generated policy re-renders from the form's current values,
// never from the read it opened with. An AWS role ARN names its account, and the policy's resources follow it.
import { api } from '../../../lib/api.ts';

// accountOf: the account an AWS ARN names (arn:aws:iam::<12 digits>:...), '' for any other principal
export const accountOf = (principal: string): string => /^arn:aws[\w-]*:iam::(\d{12}):/.exec(principal.trim())?.[1] ?? '';

// withAccount: the policy with every mention of the account it was generated for moved to the account now named
export function withAccount<T>(policy: T, from: string, to: string): T {
  if (!from || !to || from === to) return policy;
  return JSON.parse(JSON.stringify(policy).split(from).join(to)) as T;
}

// knownAccounts (cold test 14 C18, 15 C15, 16 C19): the cloud accounts Pacto already knows from the producers' cloud
// identities, sorted, each with what names it (the producer and the cluster it runs on), so a person picks an account by
// what it is, never by a bare ID; a producer whose install cannot be read adds none.
export type KnownAccount = { id: string; of: string };
export async function knownAccounts(a: Pick<typeof api, 'blockList' | 'blockGet'> = api): Promise<KnownAccount[]> {
  const ps = await Promise.resolve().then(() => a.blockList({ kind: 'producer' })).catch(() => null);
  const ids = await Promise.all((ps?.blocks ?? []).map((b) => a.blockGet({ ref: b.ref, detail: 'install' }).then((d) => (d.install?.clusters ?? []).map((c) => ({ id: c.identity?.account || accountOf(c.identity?.principal ?? ''), of: `${b.name}${c.member ? ` on ${c.member}` : ''}` })), () => [])));
  const by = new Map<string, Set<string>>();
  for (const x of ids.flat()) if (x.id) by.set(x.id, (by.get(x.id) ?? new Set()).add(x.of));
  return [...by].sort(([x], [y]) => x.localeCompare(y)).map(([id, of]) => ({ id, of: [...of].join(', ') }));
}
// an account in words: its ID with what Pacto knows names it ("123456789012 (crossplane-aws on prod-eu)"), else the ID
export const accountWords = (id: string, known: readonly KnownAccount[]) => { const k = known.find((x) => x.id === id); return k ? `${id} (${k.of})` : id; };

// ── the one identity record of a team and of an owner (unified audit round 3, M6, RC38) ──
// A team is read under one key whatever spelling names it (team-bookings, team bookings, team/commerce, Team Bookings) and
// said one way (team bookings); an owner is resolved once from whatever an object carries (its owner, its owners when
// they disagree, a claim), so every page, the owner line and the one OwnerEdit say the same owner.
// (R4-23: a '-team' suffix too, so payments-team, team/payments and payments are one team)
// (R8-19: an owner reference, team:payments, is the same team too)
export const teamKey = (t: string): string => t.trim().toLowerCase().replace(/^team[-/:\s]+/, '').replace(/[-/\s]+team$/, '').replace(/\s+/g, '-');
export const teamSaid = (t: string): string => (teamKey(t) ? `team ${teamKey(t)}` : '');
// teamsSaid (R11-18, RC38): several teams said once, each under its one key ("team payments or orders"); '' for none.
// Every "team <name>" a page, dialog, toast or CSV writes goes through teamSaid or teamsSaid (identity.names.test.ts)
export const teamsSaid = (ts: readonly string[], sep = ', '): string => { const ks = [...new Set(ts.map(teamKey).filter(Boolean))]; return ks.length ? `team ${ks.join(sep)}` : ''; };
export type Owned = { owner?: string | null; owners?: readonly string[] | null; team?: string | null; claim?: { owner?: string | null } | null };
export type Owner = { team: string; claims: string[]; said: string };
export function resolveOwner(o: Owned | null | undefined): Owner {
  const claims = [...new Set((o?.owners ?? []).map(teamKey).filter(Boolean))];
  const team = claims.length > 1 ? '' : teamKey(o?.claim?.owner || o?.owner || o?.team || claims[0] || '');
  return { team, claims: claims.length > 1 ? claims : team ? [team] : [], said: claims.length > 1 ? `claimed by ${claims.map((c) => `team ${c}`).join(' and ')}` : team ? `team ${team}` : 'no owner' };
}
// ── one URL shape and one role word for every team and person (R4-23, RC38) ──
// Every link to a team or a person is built here, so a team page and a person page have one address whatever links them
// (identity.test.ts fails a '#/teams/' or '#/people/' written anywhere else); a team nobody is named opens Home's
// unowned lens, a person is their identity, trimmed and lower-cased (an address in any letter case is one page).
export const teamHref = (t: string | null | undefined): string => { const n = (t ?? '').trim(); return !n || n === '(no owner)' || !teamKey(n) ? '#/?group=team&lens=unowned' : `#/teams/${encodeURIComponent(teamKey(n))}`; };
export const personHref = (id: string): string => `#/people/${encodeURIComponent(id.trim().toLowerCase())}`;
// the role a person holds in a team, in one word set (TeamCard and the person page said 'leads the team' and 'directly
// responsible' for the same dri)
export const ROLE_SAID: Record<string, string> = { dri: 'directly responsible', lead: 'leads the team', owner: 'owns it', approver: 'approves changes', member: 'member' };
export const roleSaid = (r: string): string => ROLE_SAID[r] ?? r;
