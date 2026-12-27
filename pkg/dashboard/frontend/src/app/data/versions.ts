// The one version order (R15-fields): the server's semver precedence (POST /api/versions/order, pkg/semver, what the CLI's
// resolver and every fleet read sort by), never a comparison made here. Which version is newer, the oldest a service runs,
// a draft's base behind the newest and the versions a delivery carries all read it.
import { api } from '../../lib/api.ts';
import { cached } from './core.ts';

// newestFirst: each distinct semver version of vs, newest first; a version that is not semver is left out (its order is
// unknown). One read per set of versions, however many readers ask.
export const newestFirst = (vs: readonly string[]): Promise<string[]> => {
  const set = [...new Set(vs.filter(Boolean))];
  return set.length ? cached(`vorder:${JSON.stringify(set)}`, () => api.versionOrder(set).then((r) => r.versions ?? [])) : Promise.resolve([]);
};
// newerIn: whether a is newer than b in an order newestFirst answered; null when either is outside it (not semver)
export const newerIn = (order: readonly string[], a: string, b: string): boolean | null => {
  const i = order.indexOf(a), j = order.indexOf(b);
  return i < 0 || j < 0 ? null : i < j;
};
