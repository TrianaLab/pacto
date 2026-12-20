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

// knownAccounts (cold test 14 C18): the cloud accounts Pacto already knows from the producers' cloud identities, sorted, for a
// field that takes accounts to offer instead of free text; a producer whose install cannot be read adds none.
export async function knownAccounts(a: Pick<typeof api, 'blockList' | 'blockGet'> = api): Promise<string[]> {
  const ps = await Promise.resolve().then(() => a.blockList({ kind: 'producer' })).catch(() => null);
  const ids = await Promise.all((ps?.blocks ?? []).map((b) => a.blockGet({ ref: b.ref, detail: 'install' }).then((d) => d.install?.clusters ?? [], () => [])));
  return [...new Set(ids.flat().map((c) => c.identity?.account || accountOf(c.identity?.principal ?? '')).filter(Boolean))].sort();
}
