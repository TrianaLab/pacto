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
// matched over what Pacto can observe, as the server rounds it (Fleet.MatchTally percent)
const matchOf = (m: Group['match'] | undefined) => {
  if (!m) return null;
  const s = m.services, d = m.dependencies;
  const ok = s.matched + d.matched, obs = ok + s.expectedOnly + d.expectedOnly + s.observedOnly + d.observedOnly;
  return obs ? Math.floor((ok * 100) / obs) : null;
};

// figServices: the served facts services and its parts (pkg/facts) of the address's Showing, never the map answer's own
// tally: Home, its Metrics section, a team page and `pacto fleet facts --team` read one number (R11-01, RC12)
export function figServices(_map?: unknown): Fig {
  const sc = homeScope();
  const [all, d, i, x] = (['services', 'services.declared', 'services.inferred', 'services.external'] as const).map((k) => fact(k, sc, 0));
  if (!all || !d || !i || !x) return { value: '…', label: 'services: reading' };
  if (!all.known) return { value: 'Unknown', label: 'services: Pacto read no fleet' };
  // W08 W12 RC12: the unit says what the number counts: services and the outside systems they call, so it never reads as the
  // service count a list beside it holds (11,095 against 11,059 services)
  return { value: fmt(all.total), label: `${x.total ? 'services and outside systems' : 'services'}: ${fmt(d.total)} declared, ${fmt(i.total)} inferred, ${fmt(x.total)} external` };
}

export function figMatch(map: Pick<FleetMapAnswer, 'match'> | null | undefined): Fig {
  const p = map?.match?.percent;
  return p != null ? { value: `${p}%`, label: 'of what Pacto can observe matches its contract' } : { value: 'Unknown', label: 'match: Pacto observes nothing it can match yet' };
}

export function figComplete(map: Pick<FleetMapAnswer, 'knowledge'> | null | undefined): Fig {
  const C = map?.knowledge?.contractCompleteness;
  return C?.judged ? { value: `${pct(C.fullyDescribed, C.judged)}%`, label: 'of judged services fully described' } : { value: 'Unknown', label: 'completeness: Pacto judges no contract yet' };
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
    const n = fig === 'match' ? matchOf(g.match) : pct(g.fullyDescribed ?? 0, g.judged ?? 0);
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
