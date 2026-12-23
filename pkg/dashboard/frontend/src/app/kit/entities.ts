// The values a field that names an entity picks from, read from the fleet (maintainer finding, same class as audit U04):
// an owner team, a cluster, an environment, a service or an offering. One read per kind, shared with every page through
// the core cache. null when Pacto could not read them, so a field never rejects a value on a guess.
import { W } from './words.ts';
import { ask, soft } from '../data/core.ts';
import { readTeams, readClusters, readEnvironments } from '../data/shell/entity.ts';
import { builderHref } from './doors.ts';

export type EntityKind = 'team' | 'cluster' | 'environment' | 'service' | 'offering';
// how a message names one, and where a person creates one where creating is allowed (none for a team: a team is named by
// the contracts it owns, so it is picked, never typed into being)
export const ENTITY: Record<EntityKind, { noun: string; create?: [href: string, label: string] }> = {
  team: { noun: 'team' },
  cluster: { noun: 'cluster', create: ['#/sources/add-cluster', 'Add a cluster'] },
  environment: { noun: 'environment', create: ['#/build/path?focus=new:env', W.newEnvironment] },
  service: { noun: 'service', create: [builderHref(), 'Build a service'] },
  offering: { noun: 'offering', create: ['#/build/new?goal=offer&step=1', 'Offer something new'] },
};
const labels = (kinds: ['service'] | ['offering']) => soft(ask('fleetEntities', { kinds, sort: 'name', limit: 500 }).then((l) => [...new Set((l.entities ?? []).map((e) => e.label).filter(Boolean))]));
export function entityValues(kind: EntityKind): Promise<string[] | null> {
  switch (kind) {
    case 'team': return readTeams();
    case 'cluster': return soft(readClusters().then((j) => [j?.hub?.name, ...(j?.clusters ?? []).filter((c) => c.state === 'approved').map((c) => c.name)].filter((x): x is string => !!x)));
    case 'environment': return soft(readEnvironments({}).then((e) => e.environmentNames ?? []));
    case 'service': return labels(['service']);
    case 'offering': return labels(['offering']);
  }
}
// unknownEntity is why value cannot name one of vals ('' when it can, when it is empty or when vals were not read)
export const unknownEntity = (kind: EntityKind, value: string, vals: readonly string[] | null): string => {
  const v = value.trim();
  if (!v || !vals || vals.includes(v)) return '';
  return `No ${ENTITY[kind].noun} is called ${v}: pick one of the ${vals.length} Pacto reads.`;
};

// A version field suggests the next valid version and reads semver (MAJOR.MINOR.PATCH, an optional pre-release)
const SEMVER = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/;
export const semverWhy = (v: string): string => (SEMVER.test(v.trim()) ? '' : `${v.trim() || 'An empty version'} is not a version: write MAJOR.MINOR.PATCH, such as 1.0.0.`);
// the version after newest (a minor step), or 1.0.0 when there is none
export const nextVersion = (newest?: string | null): string => { const m = newest?.trim().match(SEMVER); return m ? `${m[1]}.${Number(m[2]) + 1}.0` : '1.0.0'; };

// versionHref (R4-32, RC26): the level record of a version: a service's version opens its contract at that version; an
// offering's opens the offering at its own level (its History), never the service page of the contract behind it
export const versionHref = (kind: 'service' | 'offering', name: string, v = ''): string =>
  kind === 'offering' ? `#/offerings/${encodeURIComponent(name)}?tab=history` : `#/services/${encodeURIComponent(name)}${v ? `/v/${encodeURIComponent(v)}` : ''}`;
