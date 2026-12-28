// The Home key figures (maintainer feedback 12, 2026-12-18): one selector per figure, read by Home and by the figure's
// own section on Metrics, so the two always say the same number. Each figure drills to its Metrics section
// (figSection), which breaks it down by team, environment and domain, draws its trend and links the list it counts.
// Unknown is never a number.
import { teamHref } from '../data/shell/identity.ts';
import type { FleetMapAnswer } from '../../lib/api.ts';
import { fact } from '../data/facts.registry.ts';
import { homeScope } from '../data/shell/home.ts';

type Group = NonNullable<FleetMapAnswer['groups']>[number];
type Fig = { value: string; label: string };
export const HOME_FIGS = ['services', 'match', 'complete'] as const;
export type HomeFig = (typeof HOME_FIGS)[number];

const fmt = (n: number) => n.toLocaleString('en-US');
const pct = (a: number, b: number) => (b ? Math.round((a * 100) / b) : null);

// figServices: the served facts services and its parts (pkg/facts) of the address's Showing, never the map answer's own
// tally: Home, its Metrics section, a team page and `pacto fleet facts --team` read one number (R11-01, RC12)
export function figServices(_map?: unknown): Fig {
  const sc = homeScope();
  const [all, d, i, x] = (['services', 'services.declared', 'services.inferred', 'services.external'] as const).map((k) => fact(k, sc));
  if ([all, d, i, x].some((f) => f.state === 'loading')) return { value: '…', label: 'services: reading' };
  if (all.state !== 'known') return { value: 'Unknown', label: 'services: Pacto read no fleet' };
  // a part Pacto cannot tell is said unknown, never 0
  if (d.state !== 'known' || i.state !== 'known') return { value: fmt(all.total), label: 'services: Pacto cannot tell how many are declared or inferred' };
  // RC12: services is the services in scope, declared and inferred, the number a team's or a domain's list holds; the outside
  // systems they call are their own figure beside it, never counted in
  const ext = x.state === 'known' ? (x.total ? `; they call ${fmt(x.total)} outside ${x.total === 1 ? 'system' : 'systems'}` : '') : '; the outside systems they call are unknown';
  return { value: fmt(all.total), label: `services: ${fmt(d.total)} declared, ${fmt(i.total)} inferred${ext}` };
}

// figMatch, figComplete: the served match and complete (pkg/facts, a percent of the fleet map's tallies over the Showing's
// teams), never a share the client works out from the map's counts
const homeTeam = () => { const sc = homeScope(); return sc.team ? { team: sc.team } : {}; };
export function figMatch(_map?: unknown): Fig {
  const F = fact('match', homeTeam());
  if (F.state === 'loading') return { value: '…', label: 'match: reading' };
  // a share of nothing is no share: known and empty says so (settled means known), unknown only when the read failed
  if (F.state !== 'known') return { value: 'Unknown', label: 'match: Pacto could not read it' };
  return F.value != null ? { value: `${F.value}%`, label: 'of what Pacto can observe matches its contract' } : { value: 'None yet', label: 'match: Pacto observes nothing it can match yet' };
}

export function figComplete(_map?: unknown): Fig {
  const F = fact('complete', homeTeam());
  if (F.state === 'loading') return { value: '…', label: 'completeness: reading' };
  if (F.state !== 'known') return { value: 'Unknown', label: 'completeness: Pacto could not read it' };
  return F.value != null ? { value: `${F.value}%`, label: 'of judged services fully described' } : { value: 'None yet', label: 'completeness: Pacto judges no contract yet' };
}

export const FIG: Record<HomeFig, (m: FleetMapAnswer | null | undefined) => Fig> = { services: figServices, match: figMatch, complete: figComplete };

// One row of a figure's breakdown: a group of the fleet map grouped by team, environment or domain, with the figure's
// value for that group (null: unknown for it) and the list it opens.
export type Row = { key: string; label: string; n: number | null; text: string; href: string };
// a team or a domain opens its own page; an environment opens Home grouped by environment, where it is one area
const groupHref = (by: string, key: string) => (by === 'team' ? teamHref(key) : by === 'domain' ? `#/domains/${encodeURIComponent(key)}` : '#/?group=environment');

export function breakdown(fig: HomeFig, by: 'team' | 'environment' | 'domain', groups: Group[] | null | undefined): Row[] {
  return (groups ?? []).filter((g) => g.kind === by).map((g) => {
    const href = groupHref(by, g.key);
    if (fig === 'services') { const n = g.services + (g.externals ?? 0); return { key: g.key, label: g.label || g.key, n, text: fmt(n), href }; }
    // R7-03 (RC13): a group's completeness is its share fully described, the headline's own measure and denominator, so the
    // fleet's figure sits within its breakdown (it was the group's mean section completeness: 89-95 % beside 58 %)
    // the group's match is its own server figure (Fleet.MatchTally percent), never recounted from its tallies
    const n = fig === 'match' ? (g.match?.percent ?? null) : pct(g.fullyDescribed ?? 0, g.judged ?? 0);
    return { key: g.key, label: g.label || g.key, n, text: n == null ? 'Unknown' : `${n}%`, href };
  }).sort((a, b) => (b.n ?? -1) - (a.n ?? -1) || a.label.localeCompare(b.label));
}

// the list each figure counts
export const LIST: Record<HomeFig, [string, string]> = {
  services: ['#/?group=domain', 'Every service it counts'],
  // R4-17 (RC52): Home's Problems lens is the list a gap opens; ?gap= named a filter no page reads
  match: ['#/?show=all&lens=problems&table=1', 'The services that do not match yet'],
  complete: ['#/?show=all&lens=problems&table=1', 'The services that are not fully described'],
};

// figSection: where a Home figure drills to, its section on Metrics (the drill() wrapper adds the way back)
export const figSection = (fig: HomeFig) => `#/metrics?fig=${fig}`;
