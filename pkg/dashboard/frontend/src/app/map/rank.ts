// The find box's order: what you typed, read as a name. A service or external system named exactly that comes first,
// then a team or domain named exactly that, then names that start with it (services first), then every other match.
// Within one rank the server's order stands, so Enter on a full service name focuses that service.
type Named = { kind: string; name: string };
const isGroup = (k: string) => k === 'domain' || k === 'owner';
export function rankOf(h: Named, text: string): number {
  const n = h.name.toLowerCase(), t = text.trim().toLowerCase();
  const g = isGroup(h.kind) ? 1 : 0;
  if (n === t) return g;
  if (n.startsWith(t)) return 2 + g;
  return 4;
}
export const rankHits = <T extends Named>(hits: T[], text: string): T[] => hits.map((h, i) => [rankOf(h, text), i, h] as const).sort((a, b) => a[0] - b[0] || a[1] - b[1]).map((x) => x[2]);
