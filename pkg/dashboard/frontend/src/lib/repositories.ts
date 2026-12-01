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

/** One caller segment of a repository tally. */
export interface RepositorySegment { key: string; label: string; n: number; tone: RepositoryTone }

/** repositorySegments partitions a repository tally by caller. */
export function repositorySegments(tally: Pick<Tally, 'byCaller'> | undefined): RepositorySegment[] {
  const by = tally?.byCaller;
  // No caller is the ok tone: the certificate of the v5 action names the caller's own
  // workflow, so it never proves the current action (Amendment 515-S13a).
  return (['old', 'workflow', 'none', 'unknown'] as const).map((key) => ({
    key, label: callerWord(key), n: by?.[key] ?? 0, tone: key === 'old' || key === 'none' ? 'warn' : 'neutral',
  }));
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
