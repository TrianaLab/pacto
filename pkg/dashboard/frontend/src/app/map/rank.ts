// The find box's order: what you typed, read as a name. A service or external system named exactly that comes first,
// then a team or domain named exactly that, then names that start with it (services first), then every other match.
// Within one rank the server's order stands, so Enter on a full service name focuses that service.
// It reads names as the palette does (W20, RC15: one index rule for every search input): a hyphen joins words either way,
// and a kind word ('payments team', 'checkout domain') asks for that kind.
import { norm, searchWords } from '../palette.ts';
type Named = { kind: string; name: string };
const KIND_WORD: Record<string, string> = { team: 'owner', teams: 'owner', domain: 'domain', domains: 'domain', service: 'service', services: 'service' };
const isGroup = (k: string) => k === 'domain' || k === 'owner';
// a trailing kind word counts only when no name holds the words as typed ('orders service' names a service)
export function rankOf(h: Named, text: string, kinds = true): number {
  const words = norm(text).split(' ');
  const kind = kinds && words.length > 1 ? KIND_WORD[words.at(-1)!] : undefined;
  const n = norm(h.name), t = kind ? words.slice(0, -1).join(' ') : words.join(' ');
  if (kind && h.kind !== kind) return 5;
  // a repository or any other kind of the index named the same (R7-11 added repositories) follows the service and the
  // group: payments-service the repository never shadows payments-service the service
  const g = isGroup(h.kind) ? 1 : h.kind === 'service' || h.kind === 'external' ? 0 : 2;
  if (n === t) return g;
  if (n.startsWith(t)) return 2 + g;
  return 4;
}
export const rankHits = <T extends Named>(hits: T[], text: string): T[] => { const kinds = !hits.some((h) => norm(h.name).startsWith(norm(text))); return hits.map((h, i) => [rankOf(h, text, kinds), i, h] as const).sort((a, b) => a[0] - b[0] || a[1] - b[1]).map((x) => x[2]); };
// searchText: what the server searches for, the palette's one rule (searchWords: no verb, no kind word)
export const searchText = searchWords;
