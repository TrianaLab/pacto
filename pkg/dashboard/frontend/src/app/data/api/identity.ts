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
