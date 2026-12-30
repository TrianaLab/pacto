// One figure, one place (maintainer 2026-12-29), for the fleet's service populations Home counts (services.declared,
// services.inferred and the rest homed at #/ by pkg/facts homes.go): no page but Home draws one of their figures. A picker
// that holds the first page of the fleet's services (the service builder's, New offering's running releases, Check
// impact's) links to Home with no number (homeOf, data-home-of), and a page that needs only some services reads only those
// (Build's Audit log reads the reader's team's, myServices). The stress spec (e2e/stress.spec.ts READ_KEY) holds the
// rendered pages to the same rule; this holds every view's source to it, so a new picker cannot draw the count again.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import { HOMES } from './data/facts.registry.ts';

const VIEWS = resolve(__dirname, 'views');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

// homeFigures: the services.* keys homed at Home that a source reads over the whole fleet (EVERY_TEAM, or no scope at all)
// as a figure; one team's, domain's or cluster's is counted on that object's page (pkg/facts scopeHomes) and is not this rule's
export const homeFigures = (src: string): string[] =>
  [...src.matchAll(/\bfact\(\s*['"`](services(?:\.[A-Za-z]+)?)['"`]\s*(?:\)|,\s*(?:EVERY_TEAM|\{\s*\})\s*\))/g)].map((m) => m[1]).filter((k) => HOMES[k] === '#/');

it('no view outside Home draws a figure of a service population Home counts', () => {
  const bad = walk(VIEWS).filter(isSrc).filter((f) => !relative(VIEWS, f).startsWith('home/'))
    .flatMap((f) => homeFigures(readFileSync(f, 'utf8')).map((k) => `${relative(VIEWS, f)}: draws ${k}, link to ${HOMES[k]} with no number`));
  expect(bad).toEqual([]);
});

it('the detector catches a picker that counts the fleet (seeded)', () => {
  expect(homeFigures(`(type to find one of <FactFig f={fact('services.declared', EVERY_TEAM)} />)`)).toEqual(['services.declared']);
  expect(homeFigures(`<FactFig f={fact("services.inferred", EVERY_TEAM)} />`)).toEqual(['services.inferred']);
  // a key homed elsewhere (fleet size is Metrics') is not Home's, and one team's figure is that team's page's
  expect(homeFigures(`fact('services', {})`)).toEqual([]);
  expect(homeFigures(`fact('services.error', { team: t })`)).toEqual([]);
  expect(homeFigures(`fact('services.unowned', {})`)).toEqual(['services.unowned']);
});
