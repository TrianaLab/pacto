// Repositories (508-S9): the words and tones every repository surface reads, so the
// detail page, the Services lens and the Data sources figure say a caller or a plan
// the same way. Unknown is never connected and never the ok tone; the plan words
// follow D9 ("checked", never "compliant").
import { fleetEntityUrl } from './router.ts';
import type { components } from './generated/schema.ts';
import type { WireDef } from './figure.ts';
import { countOf } from './format.ts';

type Tally = components['schemas']['Fleet.RepositoryTally'];
export type RepositoryTone = 'ok' | 'err' | 'warn' | 'neutral';

const CALLER_WORD: Record<string, string> = {
  old: 'CI on an old version (pacto-actions)',
  workflow: 'CI from its own workflow',
  none: 'No CI run',
};

/** The next step of a repository on the retired pacto-actions. */
export const CALLER_OLD_NEXT_STEP = 'Move to trianalab/pacto@v5';

/** callerWord is what calls Pacto in a repository's CI, in words. */
export function callerWord(caller: string | undefined): string {
  return CALLER_WORD[caller ?? ''] ?? 'CI unknown';
}

const PLAN: Record<string, [string, RepositoryTone]> = {
  clear: ['checked', 'ok'],
  blocked: ['blocked', 'err'],
  unverified: ['unverified', 'warn'],
  none: ['no CI run', 'neutral'],
};

/** planWord is a last CI plan's state in the D9 words. */
export function planWord(state: string | undefined): string {
  return PLAN[state ?? '']?.[0] ?? 'unknown';
}

/** planTone is a plan state's tone: ok only for a clear plan. */
export function planTone(state: string | undefined): RepositoryTone {
  return PLAN[state ?? '']?.[1] ?? 'neutral';
}

/** The metrics GET /badge/<service>/<metric>.svg serves. */
export const BADGE_METRICS = ['ci-plan', 'completeness', 'match'] as const;

/**
 * badgeSnippet is the Markdown a README pastes: the badge image of one service and
 * metric, linked to the repository page on the same dashboard.
 */
export function badgeSnippet(origin: string, service: string, metric: string, repository: string): string {
  const base = origin.replace(/\/+$/, '');
  const text = `Pacto ${metric} for ${service}`.replace(/([[\]\\])/g, '\\$1');
  return `[![${text}](${base}/badge/${encodeURIComponent(service)}/${metric}.svg)](${base}/${fleetEntityUrl('repository', repository)})`;
}

/** One segment of the Services repository lens: its URL value, words, count and query. */
export interface RepositorySegment { key: string; label: string; n: number; tone: RepositoryTone; query: RepositoryQuery }
/** The repository filters of GET /api/fleet/entities a lens segment sets. */
export interface RepositoryQuery { caller?: 'old' | 'workflow' | 'none' | 'unknown'; plan?: 'blocked' | 'unverified'; noCi?: boolean }

/**
 * repositorySegments is the lens's segmented filter over a repository tally: the
 * callers, the adoption gap (the one gap predicate the aggregate counts) and the
 * plans worth a look. No segment is the ok tone: the certificate of the v5 action
 * names the caller's own workflow, so it never proves the current action
 * (Amendment 515-S13a), and unknown is never connected.
 */
export function repositorySegments(tally: Pick<Tally, 'byCaller' | 'byPlan' | 'gaps'> | undefined): RepositorySegment[] {
  const c = tally?.byCaller, p = tally?.byPlan;
  return [
    { key: 'workflow', label: callerWord('workflow'), n: c?.workflow ?? 0, tone: 'neutral', query: { caller: 'workflow' } },
    { key: 'old', label: `${callerWord('old')}: move to v5`, n: c?.old ?? 0, tone: 'warn', query: { caller: 'old' } },
    { key: 'gap', label: '▲ No CI run', n: tally?.gaps ?? 0, tone: 'warn', query: { noCi: true } },
    { key: 'blocked', label: '✕ Last plan blocked', n: p?.blocked ?? 0, tone: 'err', query: { plan: 'blocked' } },
    { key: 'unverified', label: '? Last plan unverified', n: p?.unverified ?? 0, tone: 'neutral', query: { plan: 'unverified' } },
    { key: 'unknown', label: '? CI unknown', n: c?.unknown ?? 0, tone: 'neutral', query: { caller: 'unknown' } },
  ];
}

/** repositoryQuery is the filter a lens segment URL value stands for; none for an unknown value. */
export function repositoryQuery(rf: string): RepositoryQuery {
  return repositorySegments(undefined).find((s) => s.key === rf)?.query ?? {};
}

/**
 * repositoryKeyOf is the repository key of a URL, as the fleet writes it: no scheme,
 * no .git, no trailing slash and a lowercase host (fleet.RepositoryKey).
 */
export function repositoryKeyOf(url: string): string {
  const s = url.replace(/^https?:\/\//, '').replace(/\/$/, '').replace(/\.git$/, '');
  const i = s.indexOf('/');
  return i < 0 ? s.toLowerCase() : s.slice(0, i).toLowerCase() + s.slice(i);
}

/** The owners and services a repository figure names on each side; the rest is "N more". */
// ponytail: four a side keeps the figure under the 20-mark rule (nodes plus wires).
export const MAX_REPOSITORY_MARKS = 4;

interface NamedRef { key: string; label?: string; href?: string; status?: string }

/**
 * repositoryFigureModel is the related figure of a repository page: its owners wired
 * into it and it wired into the services it publishes, at most MAX_REPOSITORY_MARKS a
 * side, with the wires and the drawing's words. The vertical layout draws no wires.
 */
export function repositoryFigureModel(name: string, owners: NamedRef[], services: NamedRef[], servicesTotal: number) {
  const own = owners.slice(0, MAX_REPOSITORY_MARKS);
  const svc = services.slice(0, MAX_REPOSITORY_MARKS);
  const when: WireDef['when'] = ['wide', 'mid', 'narrow'];
  const wires: WireDef[] = [
    ...own.map((_, k): WireDef => ({ id: `wo${k}`, from: `o${k}`, fs: 'r', to: 'hub', ts: 'l', style: 'obs', tone: 'neutral', when })),
    ...svc.map((_, k): WireDef => ({ id: `ws${k}`, from: 'hub', fs: 'r', to: `s${k}`, ts: 'l', style: 'obs', tone: 'neutral', when })),
  ];
  const total = Math.max(servicesTotal, services.length);
  const ownerWords = owners.length ? `owned by ${countOf(owners.length, 'owner')}` : 'with no known owner';
  return {
    owners: own, ownersMore: owners.length - own.length,
    services: svc, servicesMore: total - svc.length,
    wires, alt: `${name} publishes ${countOf(total, 'service')}, ${ownerWords}.`,
  };
}
