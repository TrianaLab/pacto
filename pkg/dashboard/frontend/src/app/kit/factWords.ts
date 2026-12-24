// The words a figure always carries (arch lane B, RC12 RC13): its count in its unit, then its scope and its window or
// as-of, in plain words: "8 services · team payments · prod, 30 days". <Num> renders a figure only from a fact result
// (the facts lane's shape: {key, rows, total, unit, scope, window, env, asOf}); a result missing a key, a unit, a scope in
// words or both a window and an as-of has no honest words, so it throws instead of drawing a number nobody can place.
import { plural } from './kit.ts';
import { asOfText } from './kit.ts';

export type FactResult = {
  key: string;
  rows: readonly unknown[];
  total: number;
  unit: string;
  // the plural when it is not unit + 's' ('people', 'repositories')
  many?: string;
  // the scope in words ('team payments', 'payments-service'); the registry's abstract scopes read as words below
  scope: string;
  // the window the figure counts over (7d, 30d, 90d, month), or asOf, when it is a level read at one instant
  window?: string;
  env?: string;
  asOf?: string;
  // some sources did not answer: the count is a floor
  partial?: boolean;
};

const WINDOW: Record<string, string> = { '7d': '7 days', '30d': '30 days', '90d': '90 days', month: 'this month' };
const SCOPE: Record<string, string> = { fleet: 'the whole fleet', person: 'yours' };

// factCount: the count in its unit ("8 services", "at least 8 services")
export function factCount(f: FactResult): string {
  if (!f.key) throw new Error('a figure needs its fact key');
  if (!f.unit) throw new Error(`fact ${f.key}: a figure needs its unit`);
  return (f.partial ? 'at least ' : '') + plural(f.total, f.unit, f.many);
}

// factContext: the scope, then the environment and the window or as-of ("team payments · prod, 30 days")
export function factContext(f: FactResult): string {
  const scope = SCOPE[f.scope] ?? f.scope;
  if (!scope || scope === 'view' || scope === 'object') throw new Error(`fact ${f.key}: a figure needs its scope in words, not "${f.scope}"`);
  const when = f.window ? WINDOW[f.window] ?? f.window : f.asOf ? `as of ${asOfText(f.asOf)}` : '';
  if (!when) throw new Error(`fact ${f.key}: a figure needs its window or as-of`);
  return `${scope} · ${f.env ? `${f.env}, ` : ''}${when}`;
}

// factWords: the whole figure in words, as a screen reader and a tooltip read it
export const factWords = (f: FactResult) => `${factCount(f)} · ${factContext(f)}`;
