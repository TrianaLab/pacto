// envName: one name for an environment on every page (unified audit round 1, U11, RC10). Sources name one environment
// two ways (a target's label says production, the platform map says prod); Pacto counts them one environment
// (fleet.CanonicalEnvironment: prod is production, stage is staging, dev is development, served as the state words
// environment.canonical, R15-fields), so a page writes the platform map's name for it. Until the platform map is read, a
// name stays as its source wrote it.
import { wordOf } from './states.ts';
const canon = (n: string) => wordOf('environment.canonical', n, n);
const known = $state<{ envs: string[] }>({ envs: [] }); // reactive: a page drawn before the read lands renames once it does
// knowPlatform: the platform map's environments, from the one unscoped environments read (data/api/entity.ts platformOrder)
export const knowPlatform = (envs: readonly string[]) => { known.envs = [...envs]; };
export function envName(n: string): string {
  if (!n || known.envs.includes(n)) return n;
  return known.envs.find((p) => canon(p) === canon(n)) ?? n;
}
