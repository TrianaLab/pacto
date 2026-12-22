// The platform's one environment order (cold test 5 C6), apart from the delivery reads so a page that only orders
// environments (the service page) loads none of them on the first page load (TestFirstLoadBudget).
import type { DeliveryEnvironments } from '../../../lib/api.ts';

// envOrder is the platform's one environment order, which every list of environments follows (cold test 5 C6). Each
// environment stands at its place along its ladder (the first at 0, the last at 1), so parallel ladders line up from
// first to last step instead of one ladder after another; at the same place a longer ladder's environment comes first,
// then the order the platform lists them. One no ladder passes through goes last. byEnvOrder sorts any list of
// environment names by it, a name the order does not know last, in the order given.
// ponytail: an environment on several ladders takes its latest place; a graph rank replaces this if ladders branch.
export function envOrder(ladders: { path: string[] }[], more: string[] = []): string[] {
  const ids = [...new Set([...ladders.flatMap((l) => l.path), ...more].filter(Boolean))];
  const at = new Map<string, [number, number]>();
  for (const l of ladders) l.path.forEach((e, i) => { const p = l.path.length > 1 ? i / (l.path.length - 1) : 0; const o = at.get(e); if (!o || p > o[0]) at.set(e, [p, -l.path.length]); });
  const key = (e: string) => at.get(e) ?? [2, 0];
  return [...ids].sort((a, b) => key(a)[0] - key(b)[0] || key(a)[1] - key(b)[1]);
}
// envOrderOf is envOrder on one environments read (its ladders' stations, then the environments it lists)
export const envOrderOf = (env: Pick<DeliveryEnvironments, 'ladders' | 'environments'> | null): string[] => envOrder((env?.ladders ?? []).map((l) => ({ path: l.stations ?? [] })), (env?.environments ?? []).map((r) => r.environment));
export const byEnvOrder = (names: string[], order: string[]): string[] => { const at = (e: string) => { const i = order.indexOf(e); return i < 0 ? order.length : i; }; return [...names].sort((a, b) => at(a) - at(b)); };
